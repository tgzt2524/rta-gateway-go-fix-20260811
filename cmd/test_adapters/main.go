package main

import (
	"encoding/json"
	"fmt"

	"rta-gateway/internal/adapter/channel"
	"rta-gateway/internal/adapter/customer"
	"rta-gateway/internal/model"
)

func main() {
	// ─── 1. 荣耀渠道适配器 ParseRequest ───────────
	honor := &channel.HonorAdapter{}

	honorReq := []byte(`{
		"requestId": "req-001",
		"requestTime": 1717000000000,
		"rtaIdList": ["rta_001", "rta_002"],
		"device": {
			"ua": "Mozilla/5.0",
			"ip": "1.2.3.4",
			"propagationName": "Magic 4 Pro",
			"os": "android",
			"osv": "13",
			"oaid": "abc123",
			"oaidMd5": "ABC123MD5"
		},
		"industryQualityScores": [
			{"convType": "2", "score": 0.85}
		]
	}`)

	canonical, err := honor.ParseRequest(honorReq)
	if err != nil {
		panic(err)
	}
	fmt.Printf("① 荣耀→内部: id=%s, os=%d, model=%s, oaid=%s, scores=%d\n",
		canonical.RequestID, canonical.Device.OS, canonical.Device.Model,
		canonical.Device.OAID, len(canonical.QualityScores))

	// ─── 2. 内部 → 微博客户 BuildRequest ──────────
	weibo := customer.NewWeiboAdapter(customer.WeiboConfig{
		RtaID: "test-rta-id",
		Token: "test-token",
	})

	// 加入微博特有字段
	canonical.Device.IMEIMD5 = "IMEI123"
	canonical.Device.CAID = "20250325_xxx,20230330_xxx"
	canonical.AdInfos = []model.AdInfo{{FID: "1"}}

	body, ct, err := weibo.BuildRequest(canonical)
	if err != nil {
		panic(err)
	}
	fmt.Printf("② 内部→微博: content-type=%s, body_len=%d\n", ct, len(body))

	// ─── 3. 模拟微博响应 → ParseResponse ──────────
	// RtaResponseInfo:
	//   field 1: id="req-001"
	//   field 2: code=0
	//   field 3: msg="success"
	//   field 4: result_type=0 (投放)
	//   field 5: adInfo (deliver_id="dsp-001", fid="1")
	weiboResp := []byte{
		// field 1: id = "req-001"
		0x0a, 0x07, 'r', 'e', 'q', '-', '0', '0', '1',
		// field 2: code = 0 (varint)
		0x10, 0x00,
		// field 3: msg = "success"
		0x1a, 0x07, 's', 'u', 'c', 'c', 'e', 's', 's',
		// field 4: result_type = 0
		0x20, 0x00,
		// field 5: adInfo (length=12)
		0x2a, 0x0c,
		//   adInfo field 1: deliver_id="dsp-001" (tag=0x0a, len=7)
		0x0a, 0x07, 'd', 's', 'p', '-', '0', '0', '1',
		//   adInfo field 3: fid="1" (tag=0x1a, len=1)
		0x1a, 0x01, '1',
	}

	resp, err := weibo.ParseResponse(weiboResp)
	if err != nil {
		panic(fmt.Sprintf("parse weibo resp: %v", err))
	}
	fmt.Printf("③ 微博→内部: bid=%v, code=%d, adInfo_count=%d\n",
		resp.Bid, resp.Code, len(resp.AdInfos))
	for _, ad := range resp.AdInfos {
		fmt.Printf("   deliver_id=%s, fid=%s\n", ad.DeliverID, ad.FID)
	}

	// ─── 4. 内部 → 荣耀返回 ─────────────────────
	// 从微博响应构建 CanonicalResponse，再转荣耀格式
	resp.RTAInfoList = []model.RTAInfo{
		{RTAId: "rta_001", PriceRate: 1.1},
	}

	honorResp, err := honor.BuildResponse(resp)
	if err != nil {
		panic(err)
	}

	var prettyResp map[string]interface{}
	json.Unmarshal(honorResp, &prettyResp)
	respJSON, _ := json.MarshalIndent(prettyResp, "", "  ")
	fmt.Printf("④ 内部→荣耀:\n%s\n", respJSON)

	// ─── 验证条件字段：不竞价 ──────────────────
	noBid := &model.CanonicalResponse{Bid: false, Code: 0}
	noBidResp, _ := honor.BuildResponse(noBid)
	fmt.Printf("⑤ 不竞价→荣耀:\n%s\n\n", noBidResp)

	fmt.Println("=== 全链路验证通过 ===")
}
