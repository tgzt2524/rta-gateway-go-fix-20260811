package admin

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"rta-gateway/internal/config"
)

// Document 文档片段
type Document struct {
	ID        string
	Source    string    // 文件路径
	Chunk     string    // 文本片段
	Embedding []float32 // 向量
	chunkIdx  int       // 片段在文件中的序号
}

// RAGEngine RAG 检索引擎
type RAGEngine struct {
	embedding    *EmbeddingClient
	docsPath     string
	chunkSize    int
	topK         int
	mu           sync.RWMutex
	documents    []Document
	fileModTimes map[string]time.Time
}

// NewRAGEngine 创建 RAG 引擎
func NewRAGEngine(emb *EmbeddingClient, cfg config.RAGConfig) *RAGEngine {
	return &RAGEngine{
		embedding:    emb,
		docsPath:     cfg.DocsPath,
		chunkSize:    cfg.ChunkSize,
		topK:         cfg.TopK,
		fileModTimes: make(map[string]time.Time),
	}
}

// LoadDocuments 扫描文档目录，切片并生成 embedding
func (r *RAGEngine) LoadDocuments() error {
	if r.docsPath == "" {
		log.Printf("[rag] docs_path 为空，跳过文档加载")
		return nil
	}

	entries, err := os.ReadDir(r.docsPath)
	if err != nil {
		log.Printf("[rag] 文档目录不存在: %s, 错误: %v", r.docsPath, err)
		return nil // 不返回错误，文档目录可能尚未创建
	}

	var allChunks []Document
	var allTexts []string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".md" && ext != ".txt" {
			continue
		}

		filePath := filepath.Join(r.docsPath, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}

		// 记录文件修改时间
		r.fileModTimes[filePath] = info.ModTime()

		content, err := os.ReadFile(filePath)
		if err != nil {
			log.Printf("[rag] 读取文件失败 %s: %v", filePath, err)
			continue
		}

		chunks := chunkText(string(content), r.chunkSize)
		for i, chunk := range chunks {
			docID := fmt.Sprintf("%s#%d", entry.Name(), i)
			allChunks = append(allChunks, Document{
				ID:       docID,
				Source:   filePath,
				Chunk:    chunk,
				chunkIdx: i,
			})
			allTexts = append(allTexts, chunk)
		}
	}

	if len(allTexts) == 0 {
		log.Printf("[rag] 无可用文档")
		r.documents = nil
		return nil
	}

	// 批量生成 embedding
	embeddings, err := r.embedding.Embedding(context.Background(), allTexts)
	if err != nil {
		return fmt.Errorf("生成 embedding 失败: %w", err)
	}

	for i := range allChunks {
		if i < len(embeddings) {
			allChunks[i].Embedding = embeddings[i]
		}
	}

	r.mu.Lock()
	r.documents = allChunks
	r.mu.Unlock()

	log.Printf("[rag] 加载完成: %d 个文件, %d 个文档片段", len(r.fileModTimes), len(allChunks))
	return nil
}

// CheckAndReload 检查文档是否有更新，有则重新加载
func (r *RAGEngine) CheckAndReload() {
	if r.docsPath == "" {
		return
	}

	entries, err := os.ReadDir(r.docsPath)
	if err != nil {
		return
	}

	needReload := false
	currentFiles := make(map[string]bool)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".md" && ext != ".txt" {
			continue
		}

		filePath := filepath.Join(r.docsPath, entry.Name())
		currentFiles[filePath] = true

		info, err := entry.Info()
		if err != nil {
			continue
		}

		oldMod, exists := r.fileModTimes[filePath]
		if !exists || !info.ModTime().Equal(oldMod) {
			needReload = true
			break
		}
	}

	// 文件被删除
	for f := range r.fileModTimes {
		if !currentFiles[f] {
			needReload = true
			break
		}
	}

	if needReload {
		log.Printf("[rag] 检测到文档变更，重新加载...")
		if err := r.LoadDocuments(); err != nil {
			log.Printf("[rag] 重新加载失败: %v", err)
		}
	}
}

// Search 根据查询文本检索相关文档片段
func (r *RAGEngine) Search(ctx context.Context, query string) ([]Document, error) {
	r.mu.RLock()
	docs := r.documents
	r.mu.RUnlock()

	if len(docs) == 0 {
		return nil, nil
	}

	// 生成查询向量
	embeddings, err := r.embedding.Embedding(ctx, []string{query})
	if err != nil {
		return nil, fmt.Errorf("查询 embedding 失败: %w", err)
	}
	if len(embeddings) == 0 {
		return nil, nil
	}
	queryVec := embeddings[0]

	// 计算相似度并排序
	type scoredDoc struct {
		doc  Document
		score float64
	}
	var scored []scoredDoc
	for _, doc := range docs {
		score := cosineSimilarity(queryVec, doc.Embedding)
		scored = append(scored, scoredDoc{doc: doc, score: score})
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	// 返回 top-K
	k := r.topK
	if k > len(scored) {
		k = len(scored)
	}

	result := make([]Document, 0, k)
	for i := 0; i < k; i++ {
		if scored[i].score < 0.3 {
			break // 相似度太低不返回
		}
		result = append(result, scored[i].doc)
	}

	return result, nil
}

// chunkText 将文本按指定大小切片，重叠 50 字
func chunkText(text string, chunkSize int) []string {
	if chunkSize <= 0 {
		chunkSize = 500
	}

	// 按段落分割，尽量在段落边界切
	paragraphs := strings.Split(text, "\n\n")

	var chunks []string
	var current strings.Builder

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}

		if current.Len()+len(para) > chunkSize && current.Len() > 0 {
			chunks = append(chunks, current.String())
			// 保留最后 50 字作为重叠
			overlap := 50
			prev := current.String()
			if len(prev) > overlap {
				current.Reset()
				current.WriteString(prev[len(prev)-overlap:])
			} else {
				current.Reset()
			}
		}

		current.WriteString(para)
		current.WriteString("\n\n")
	}

	if current.Len() > 0 {
		chunks = append(chunks, current.String())
	}

	return chunks
}

// BuildContext 将检索到的文档片段拼接为 system prompt 上下文
func (r *RAGEngine) BuildContext(docs []Document) string {
	if len(docs) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("以下是相关知识库内容，供你回答问题时参考：\n\n")
	for i, doc := range docs {
		sb.WriteString(fmt.Sprintf("--- 知识片段 %d (来源: %s) ---\n", i+1, filepath.Base(doc.Source)))
		sb.WriteString(doc.Chunk)
		sb.WriteString("\n\n")
	}
	return sb.String()
}
