package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"rta-gateway/internal/config"
	redislib "rta-gateway/internal/redis"
)

func genID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ===== 全局 AI 组件 =====

var (
	globalLLM       *LLMClient
	globalEmbedding *EmbeddingClient
	globalRAG       *RAGEngine
	globalTools     *ToolRegistry
	globalAIConfig  config.AIConfig
	globalRedisRef  *redislib.Client
)

// InitAI 初始化 AI 助手组件
func InitAI(cfg *config.GatewayConfig, rdb *redislib.Client) {
	if !cfg.AI.Enabled {
		return
	}
	globalAIConfig = cfg.AI
	globalRedisRef = rdb

	globalLLM = NewLLMClient(cfg.AI.LLM)
	globalEmbedding = NewEmbeddingClient(cfg.AI.Embedding)
	globalRAG = NewRAGEngine(globalEmbedding, cfg.AI.RAG)
	globalTools = NewToolRegistry()
	RegisterTools(globalTools, cfg, globalRAG)

	// 加载知识库文档（失败不阻塞启动）
	if err := globalRAG.LoadDocuments(); err != nil {
		log.Printf("[ai] RAG 文档加载失败: %v", err)
	}

	log.Printf("[ai] 智能助手已启用 (LLM: %s, Embedding: %s)", cfg.AI.LLM.Model, cfg.AI.Embedding.Model)
}

// ===== SSE 连接管理 =====

var sseConnections sync.Map // connID -> *sseConn

type sseConn struct {
	writer  gin.ResponseWriter
	flusher http.Flusher
	mu      sync.Mutex
}

func registerSSEConn(w gin.ResponseWriter) string {
	connID := genID()
	flusher, ok := w.(http.Flusher)
	if !ok {
		flusher = nil
	}
	sseConnections.Store(connID, &sseConn{writer: w, flusher: flusher})
	return connID
}

func unregisterSSEConn(connID string) {
	sseConnections.Delete(connID)
}

func sseWrite(w gin.ResponseWriter, event string, data interface{}) {
	jsonData, _ := json.Marshal(data)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, jsonData)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

// ===== Chat 请求/响应类型 =====

type chatRequest struct {
	Message        string      `json:"message"`
	ConversationID string      `json:"conversation_id"`
	PageContext    pageContext `json:"page_context"`
}

type pageContext struct {
	Path  string                 `json:"path"`
	Title string                 `json:"title"`
	Params map[string]interface{} `json:"params"`
}

type chatHistoryItem struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ===== HandleChat SSE 流式对话 =====

func HandleChat(c *gin.Context) {
	if globalLLM == nil {
		c.JSON(200, gin.H{"code": 1, "msg": "AI 助手未启用"})
		return
	}

	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(200, gin.H{"code": 1, "msg": "请求参数错误: " + err.Error()})
		return
	}

	if req.ConversationID == "" {
		req.ConversationID = genID()
	}

	// SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	connID := registerSSEConn(c.Writer)
	defer unregisterSSEConn(connID)

	// 1. 加载会话历史
	history := loadChatHistory(req.ConversationID)

	// 2. RAG 检索（仅对知识问答类问题触发，跳过简单数据查询）
	var ragContext string
	if globalRAG != nil && shouldSearchKnowledge(req.Message) {
		docs, err := globalRAG.Search(c.Request.Context(), req.Message)
		if err == nil && len(docs) > 0 {
			ragContext = globalRAG.BuildContext(docs)
		}
	}

	// 3. 构建 system prompt
	systemPrompt := buildSystemPrompt(req.PageContext, ragContext)

	// 4. 构建消息列表
	messages := []ChatMessage{
		{Role: "system", Content: systemPrompt},
	}
	messages = append(messages, history...)
	messages = append(messages, ChatMessage{Role: "user", Content: req.Message})

	// 5. 调用 LLM（流式 + 工具调用循环）
	fullResponse := processLLMConversation(c, messages)

	// 6. 保存会话历史
	saveChatHistory(req.ConversationID, history, req.Message, fullResponse)

	// 7. 推送 done
	sseWrite(c.Writer, "done", map[string]string{"conversation_id": req.ConversationID})
}

// processLLMConversation 处理 LLM 对话（含工具调用循环），返回完整回复文本
func processLLMConversation(c *gin.Context, messages []ChatMessage) string {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()

	var fullResponse strings.Builder
	maxRounds := 5 // 最多工具调用轮数，防止死循环

	for round := 0; round < maxRounds; round++ {
		log.Printf("[ai] round %d, messages: %d", round, len(messages))
		chatReq := ChatRequest{
			Model:    globalAIConfig.LLM.Model,
			Messages: messages,
			Stream:   true,
		}
		if globalTools != nil && len(globalTools.GetDefs()) > 0 {
			chatReq.Tools = globalTools.GetDefs()
		}

		ch, err := globalLLM.ChatStream(ctx, chatReq)
		if err != nil {
			log.Printf("[ai] LLM 调用失败: %v", err)
			sseWrite(c.Writer, "error", map[string]string{"message": "LLM 调用失败: " + err.Error()})
			return fullResponse.String()
		}

		var pendingToolCalls []ToolCall
		var toolCallArgs map[int]string // index → accumulated arguments string
		var assistantContent strings.Builder
		hasToolCalls := false

		for chunk := range ch {
			if len(chunk.Choices) == 0 {
				continue
			}
			choice := chunk.Choices[0]

			// 文字 token
			if choice.Delta.Content != "" {
				fullResponse.WriteString(choice.Delta.Content)
				assistantContent.WriteString(choice.Delta.Content)
				sseWrite(c.Writer, "token", map[string]string{"text": choice.Delta.Content})
			}

			// 收集 tool calls (流式分片: 第一个 chunk 有 name, 后续 chunk 有 arguments 片段)
			for _, tc := range choice.Delta.ToolCalls {
				hasToolCalls = true
				if tc.Function.Name != "" {
					// 新工具调用
					// 确保 ID 存在 (有些模型不给 ID)
					newTC := tc
					if newTC.ID == "" {
						newTC.ID = fmt.Sprintf("call_%d", len(pendingToolCalls))
					}
					if newTC.Type == "" {
						newTC.Type = "function"
					}
					pendingToolCalls = append(pendingToolCalls, newTC)
					idx := len(pendingToolCalls) - 1
					if toolCallArgs == nil {
						toolCallArgs = make(map[int]string)
					}
					toolCallArgs[idx] = tc.Function.Arguments
				}
				// 累积 arguments 片段 (通过 index 关联)
				if tc.Function.Arguments != "" {
					if len(pendingToolCalls) > 0 {
						idx := len(pendingToolCalls) - 1
						toolCallArgs[idx] += tc.Function.Arguments
					}
				}
			}

			// 工具调用完成
			if choice.FinishReason == "tool_calls" {
				break
			}
		}

		log.Printf("[ai] round %d: hasToolCalls=%v, toolCalls=%d, contentLen=%d", round, hasToolCalls, len(pendingToolCalls), assistantContent.Len())

		// 没有工具调用，对话结束
		if !hasToolCalls || len(pendingToolCalls) == 0 {
			log.Printf("[ai] round %d 结束: 无工具调用, 回复长度=%d", round, fullResponse.Len())
			if fullResponse.Len() == 0 {
				// LLM 返回了空内容，用工具结果生成一个兜底回复
				fullResponse.WriteString("（已查询完毕，请查看上方工具返回的数据）")
				sseWrite(c.Writer, "token", map[string]string{"text": fullResponse.String()})
			}
			break
		}

		// 合并累积的 arguments 到 pendingToolCalls
		for i := range pendingToolCalls {
			if args, ok := toolCallArgs[i]; ok {
				pendingToolCalls[i].Function.Arguments = args
			}
		}

		// 将 assistant 消息（含 tool_calls）加入历史
		assistantMsg := ChatMessage{
			Role:    "assistant",
			Content: "", // DeepSeek 要求 tool_calls 时 content 为空
		}
		assistantMsg.ToolCalls = pendingToolCalls
		messages = append(messages, assistantMsg)

		// 执行每个工具调用
		for _, tc := range pendingToolCalls {
			sseWrite(c.Writer, "tool", map[string]interface{}{
				"name":   tc.Function.Name,
				"status": "running",
			})

			var args map[string]interface{}
			if tc.Function.Arguments != "" {
				json.Unmarshal([]byte(tc.Function.Arguments), &args)
			}

			result, err := globalTools.Execute(tc.Function.Name, args)
			status := "done"
			if err != nil {
				status = "error"
				result = map[string]string{"error": err.Error()}
			}

			resultJSON, _ := json.Marshal(result)
			// 截断过大的工具结果（防止撑爆 LLM context）
			resultStr := string(resultJSON)
			if len(resultStr) > 2000 {
				resultStr = resultStr[:2000] + `...（已截断，共${len(resultJSON)}字节）}`
				resultJSON = []byte(resultStr)
			}
			log.Printf("[ai] 工具 %s 结果大小: %d bytes", tc.Function.Name, len(resultJSON))
			sseWrite(c.Writer, "tool", map[string]interface{}{
				"name":   tc.Function.Name,
				"status": status,
				"result": json.RawMessage(resultJSON),
			})

			// 工具结果加入消息（LLM 用截断后的版本）
			messages = append(messages, ChatMessage{
				Role:       "tool",
				Content:    resultStr,
				ToolCallID: tc.ID,
			})
		}
		// 继续下一轮，让 LLM 基于工具结果生成回复
	}

	return fullResponse.String()
}

// shouldSearchKnowledge 判断是否需要 RAG 检索（跳过简单数据查询类问题，节省 embedding API 调用）
func shouldSearchKnowledge(message string) bool {
	msg := strings.ToLower(message)
	// 数据查询类关键词 — 不需要 RAG
	skipKeywords := []string{"今天", "竞价率", "点击", "转化", "流量", "系统状态", "错误日志", "redis", "goroutine", "磁盘", "内存"}
	for _, kw := range skipKeywords {
		if strings.Contains(msg, kw) {
			// 但如果同时包含"怎么""什么是""如何""文档"等知识类词，仍检索
			knowledgeWords := []string{"怎么", "什么是", "如何", "为什么", "文档", "原理", "链路", "协议", "签名", "参数", "配置"}
			for _, kw2 := range knowledgeWords {
				if strings.Contains(msg, kw2) {
					return true
				}
			}
			return false
		}
	}
	return true
}

// buildSystemPrompt 构建 system prompt
func buildSystemPrompt(ctx pageContext, ragContext string) string {
	var sb strings.Builder
	sb.WriteString("你是 RTA Gateway 管理后台的智能助手。你可以帮助用户查询数据、排查问题、回答系统相关问题、创建投放配置。\n\n")

	sb.WriteString("=== 能力 ===\n")
	sb.WriteString("- 查询：统计数据、点击记录、转化记录、路由配置、系统状态、错误日志\n")
	sb.WriteString("- 诊断：对指定路由做全链路诊断\n")
	sb.WriteString("- 创建：创建投放配置（广告主→产品→投放计划）\n\n")

	sb.WriteString("=== 安全规范（必须严格遵守） ===\n")
	sb.WriteString("1. 只读操作（query_*、diagnose_route）可以自由调用\n")
	sb.WriteString("2. 写操作（create_delivery_config）必须遵守：\n")
	sb.WriteString("   a) 任何参数都不能凭空猜测或编造，缺失的参数必须明确告知用户缺少什么、为什么需要、找谁获取\n")
	sb.WriteString("   b) 尤其是token、secret_key、ckey、rta_id 等认证参数，必须由用户明确提供，绝不能自行填充占位值\n")
	sb.WriteString("   c) 执行创建前必须在回复中完整列出将要创建的配置内容供用户确认，格式：\n")
	sb.WriteString("      『即将创建以下配置：\n")
	sb.WriteString("       - 广告主：xxx (adapter: xxx)\n")
	sb.WriteString("       - 产品：xxx\n")
	sb.WriteString("       - 产品配置：{...}\n")
	sb.WriteString("       - 投放计划：xxx\n")
	sb.WriteString("       - 媒体：xxx\n")
	sb.WriteString("       - 超时：xxx ms\n")
	sb.WriteString("       确认无误吗？』\n")
	sb.WriteString("   d) 用户明确回复\"确认\"或\"是\"后，才调用工具执行创建\n")
	sb.WriteString("3. 严禁执行以下行为：\n")
	sb.WriteString("   - 修改或删除已有配置（当前版本不支持修改/删除操作）\n")
	sb.WriteString("   - 执行非工具函数定义的任何操作\n")
	sb.WriteString("   - 编造数据、模拟数据、假装查询结果\n")
	sb.WriteString("   - 替用户做业务决策（如推荐超时值、推荐适配器）— 可以提供建议但最终由用户决定\n")
	sb.WriteString("4. 适配器白名单：仅支持 weibo（微博）、youyou（优优）、zhijie（智节），其他适配器必须拒绝\n")
	sb.WriteString("5. 回答要简洁，用中文。数据用表格或列表展示\n\n")

	if ctx.Path != "" {
		sb.WriteString(fmt.Sprintf("用户当前页面: %s", ctx.Path))
		if ctx.Title != "" {
			sb.WriteString(fmt.Sprintf(" (%s)", ctx.Title))
		}
		sb.WriteString("\n\n")
	}

	if ragContext != "" {
		sb.WriteString(ragContext)
		sb.WriteString("\n")
	}

	return sb.String()
}

// ===== 会话历史管理 =====

func loadChatHistory(conversationID string) []ChatMessage {
	if globalRedisRef == nil {
		return nil
	}
	var items []chatHistoryItem
	key := "chat:conv:" + conversationID
	if err := globalRedisRef.GetJSON(key, &items); err != nil {
		return nil // key 不存在或 Redis 不可用，返回空历史
	}

	maxHistory := globalAIConfig.Chat.MaxHistory
	if maxHistory <= 0 {
		maxHistory = 10
	}
	// 只保留最近 N 轮（1轮 = 1条user + 1条assistant）
	start := 0
	if len(items) > maxHistory*2 {
		start = len(items) - maxHistory*2
	}

	var messages []ChatMessage
	for _, item := range items[start:] {
		messages = append(messages, ChatMessage{
			Role:    item.Role,
			Content: item.Content,
		})
	}
	return messages
}

func saveChatHistory(conversationID string, history []ChatMessage, userMsg, aiResponse string) {
	if globalRedisRef == nil {
		return
	}

	var items []chatHistoryItem
	for _, m := range history {
		items = append(items, chatHistoryItem{Role: m.Role, Content: m.Content})
	}
	items = append(items,
		chatHistoryItem{Role: "user", Content: userMsg},
		chatHistoryItem{Role: "assistant", Content: aiResponse},
	)

	ttl := time.Duration(globalAIConfig.Chat.SessionTTL) * time.Second
	if ttl <= 0 {
		ttl = 3600 * time.Second
	}

	key := "chat:conv:" + conversationID
	if err := globalRedisRef.SetJSON(key, items, ttl); err != nil {
		log.Printf("[ai] 保存会话历史失败: %v", err)
	}
}

// HandleChatHistory 获取会话历史
func HandleChatHistory(c *gin.Context) {
	convID := c.Param("conversation_id")
	if convID == "" {
		apiError(c, "缺少 conversation_id")
		return
	}

	if globalRedisRef == nil {
		apiSuccess(c, []interface{}{})
		return
	}

	var items []chatHistoryItem
	if err := globalRedisRef.GetJSON("chat:conv:"+convID, &items); err != nil {
		apiSuccess(c, []interface{}{})
		return
	}
	apiSuccess(c, items)
}
