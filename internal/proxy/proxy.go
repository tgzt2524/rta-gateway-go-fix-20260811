package proxy

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/valyala/fasthttp"

	"rta-gateway/internal/config"
)

// CircuitBreaker 简单熔断器
type CircuitBreaker struct {
	failures  int
	lastFail  time.Time
	open      bool
	threshold int
	recovery  time.Duration
}

func (cb *CircuitBreaker) Success() {
	cb.failures = 0
	cb.open = false
}

func (cb *CircuitBreaker) Failure() {
	cb.failures++
	cb.lastFail = time.Now()
	if cb.failures >= cb.threshold {
		cb.open = true
	}
}

func (cb *CircuitBreaker) IsOpen() bool {
	// 禁用熔断器：RTA场景下超时降级是正常行为，不应熔断
	// 超时直接由 timeout_ms 控制，返回 BID_ABANDON
	return false
}

// Pool fasthttp 客户端连接池
type Pool struct {
	Client   *fasthttp.Client
	breakers map[string]*CircuitBreaker
	mu       sync.RWMutex
}

func NewPool(cfg config.GlobalConfig) *Pool {
	return &Pool{
		Client: &fasthttp.Client{
			MaxConnsPerHost:     cfg.MaxConnsPerHost,
			MaxIdleConnDuration: time.Duration(cfg.KeepaliveTimeout) * time.Second,
			MaxConnWaitTimeout:  50 * time.Millisecond,
			ReadTimeout:         1 * time.Second,
			WriteTimeout:        1 * time.Second,
			Dial: func(addr string) (net.Conn, error) {
				dialer := &net.Dialer{Timeout: 200 * time.Millisecond}
				conn, err := dialer.Dial("tcp", addr)
				if err != nil {
					return nil, err
				}
				return conn, nil
			},
		},
		breakers: make(map[string]*CircuitBreaker),
	}
}

func (p *Pool) getBreaker(url string) *CircuitBreaker {
	p.mu.RLock()
	cb, ok := p.breakers[url]
	p.mu.RUnlock()
	if ok {
		return cb
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	cb = &CircuitBreaker{threshold: 10000, recovery: 1 * time.Second}
	p.breakers[url] = cb
	return cb
}

// Forward 转发请求到客户，返回 (body, statusCode, error)
func (p *Pool) Forward(
	route config.RouteConfig,
	body []byte,
	contentType string,
	headers map[string]string,
) ([]byte, int, error) {
	cb := p.getBreaker(route.CustomerURL)
	if cb.IsOpen() {
		return nil, 503, fmt.Errorf("circuit breaker open: %s", route.CustomerURL)
	}

	req := fasthttp.AcquireRequest()
	resp := fasthttp.AcquireResponse()
	defer fasthttp.ReleaseRequest(req)
	defer fasthttp.ReleaseResponse(resp)

	// GET 适配器：body 是完整 URL
	if contentType == "text/url" {
		req.SetRequestURI(string(body))
		req.Header.SetMethod("GET")
	} else {
		req.SetRequestURI(route.CustomerURL)
		// 广告主侧固定 POST（微博/优优/智节均为 POST）
		// route.Method 是渠道入站协议（千易=GET, QTT=POST），不能用于广告主出站
		req.Header.SetMethod("POST")
	}

	// gzip 压缩请求体（GET 适配器跳过）
	reqBody := body
	if contentType != "text/url" {
		if route.Gzip {
			compressed, err := gzipCompress(body)
			if err == nil {
				reqBody = compressed
				req.Header.Set("Content-Encoding", "gzip")
			}
		}
		req.SetBody(reqBody)
		req.Header.Set("Accept-Encoding", "gzip")

		if contentType != "" {
			req.Header.SetContentType(contentType)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
	}

	timeout := time.Duration(route.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 80 * time.Millisecond
	}

	err := p.Client.DoTimeout(req, resp, timeout)
	if err != nil {
		cb.Failure()
		return nil, 0, fmt.Errorf("forward: %w", err)
	}

	statusCode := resp.StatusCode()

	// gzip 解压响应体
	respBody := resp.Body()
	if string(resp.Header.Peek("Content-Encoding")) == "gzip" {
		decompressed, err := gzipDecompress(respBody)
		if err == nil {
			respBody = decompressed
		}
	}

	bodyCopy := make([]byte, len(respBody))
	copy(bodyCopy, respBody)

	if statusCode >= 500 {
		cb.Failure()
	} else {
		cb.Success()
	}

	return bodyCopy, statusCode, nil
}

func gzipCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func gzipDecompress(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
