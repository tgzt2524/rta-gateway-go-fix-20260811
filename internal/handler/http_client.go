package handler

import (
	"context"
	"io"
	"net/http"
	"time"
)

// 全局共享 HTTP Client — 复用 TCP 连接，避免每次请求新建 Client 导致 FD 飙升
var sharedHTTPClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 50,
		IdleConnTimeout:     30 * time.Second,
	},
}

// get 发送 GET 请求，返回 (body, statusCode, error)
func (c *fasthttpClient) get(rawURL string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

// getAsync 异步 GET 请求（fire-and-forget，受 goAsync 信号量保护）
func (c *fasthttpClient) getAsync(rawURL string) {
	goAsync(func() {
		c.get(rawURL)
	})
}
