package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"rta-gateway/internal/adapter/customer"
	"rta-gateway/internal/model"
)

func main() {
	weibo := customer.NewWeiboAdapter(customer.WeiboConfig{
		RtaID: "200072", Token: os.Getenv("WEIBO_TOKEN_200072"), FID: "5775",
	})

	urls := []string{
		"https://rta.biz.weibo.com/rtaApi",
		"https://south-rta.biz.weibo.com/rtaApi",
	}

	for _, url := range urls {
		canonical := &model.CanonicalRequest{
			RequestID: fmt.Sprintf("t_%d", time.Now().UnixNano()),
			Device: model.DeviceInfo{OS: model.OSAndroid,
				OAIDMD5: "2e32a08025f0665d68f02dce5daae08d",
				IMEIMD5: "1b99af068b17f38e8f611d3d49459d67"},
		}
		body, _, _ := weibo.BuildRequest(canonical)
		headers := weibo.SignHeader()

		// 跑 3 次取平均
		var total time.Duration
		for i := 0; i < 3; i++ {
			req, _ := http.NewRequest("POST", url, strings.NewReader(string(body)))
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			start := time.Now()
			resp, _ := (&http.Client{Timeout: 5 * time.Second}).Do(req)
			elapsed := time.Since(start)
			total += elapsed
			if i == 0 {
				io.ReadAll(resp.Body)
				resp.Body.Close()
			}
		}
		avg := total / 3
		label := "北方"
		if strings.Contains(url, "south") {
			label = "南方"
		}
		fmt.Printf("[%s] 平均: %v\n", label, avg)
	}
}
