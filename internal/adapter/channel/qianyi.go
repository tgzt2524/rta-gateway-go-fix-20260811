package channel

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

// 千易渠道适配器 — GET URL 参数 → Canonical
// 与易拓类似但响应格式不同: {"code":0,"result":true,"products":["5774"]}
// 超时返回 HTTP 204

// normalizeCAID 解码 CAID 中可能残留的 URL 编码
// 千易媒体可能对逗号做双重编码 (%252c → q.Get解码一次 → %2c → 需再解码 → ,)
// 也可能只做单次编码 (%2c → q.Get解码一次 → ,) 或不编码 (,)
func normalizeCAID(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "__") && strings.HasSuffix(raw, "__") {
		return "" // 未展开的宏
	}
	for strings.Contains(raw, "%") {
		decoded, err := url.QueryUnescape(raw)
		if err != nil || decoded == raw {
			break
		}
		raw = decoded
	}
	return raw
}

type QianyiAdapter struct{}

func (a *QianyiAdapter) ParseRequest(raw []byte) (*model.CanonicalRequest, error) {
	rawStr := string(raw)
	if !strings.Contains(rawStr, "?") {
		rawStr = "?" + rawStr
	}

	u, err := url.Parse(rawStr)
	if err != nil {
		return nil, fmt.Errorf("qianyi parse url: %w", err)
	}

	q := u.Query()

	// sid / request_id 均可
	sid := q.Get("sid")
	if sid == "" {
		sid = q.Get("request_id")
	}

	// 参数名兼容: oad/oaid, hash_oad/hash_oaid/oaidmd5
	oaid := q.Get("oad")
	if oaid == "" {
		oaid = q.Get("oaid")
	}
	oaidMD5 := q.Get("hash_oad")
	if oaidMD5 == "" {
		oaidMD5 = q.Get("hash_oaid")
	}
	if oaidMD5 == "" {
		oaidMD5 = q.Get("oaidmd5")
	}

	// 参数名兼容: hash_imei/imei_md5
	imeiMD5 := q.Get("hash_imei")
	if imeiMD5 == "" {
		imeiMD5 = q.Get("imei_md5")
	}

	idfaMD5 := q.Get("idfa_md5")
	if idfaMD5 == "" {
		idfaMD5 = q.Get("hash_idfa")
	}

	canonical := &model.CanonicalRequest{
		RequestID: sid,
		Device: model.DeviceInfo{
			OS:           model.OSAndroid,
			OAID:         oaid,
			OAIDMD5:      oaidMD5,
			IMEI:         q.Get("imei"),
			IMEIMD5:      imeiMD5,
			IDFA:         q.Get("idfa"),
			IDFAMD5:      idfaMD5,
			CAID:         normalizeCAID(q.Get("caid")),
			AndroidIDMD5: q.Get("androidid"),
			IP:           q.Get("ip"),
			UA:           q.Get("ua"),
			OSVersion:    q.Get("os_version"),
			Model:        q.Get("model"),
		},
	}

	// os 参数
	osStr := strings.ToLower(q.Get("os"))
	if osStr == "ios" {
		canonical.Device.OS = model.OSIOS
	}

	return canonical, nil
}

func (a *QianyiAdapter) BuildResponse(canonical *model.CanonicalResponse) ([]byte, error) {
	resp := map[string]interface{}{
		"code": 0,
	}

	if canonical.Bid {
		resp["result"] = true
		// products: 返回策略ID列表 (从 RTAInfoList 中提取)
		products := make([]string, 0, len(canonical.RTAInfoList))
		for _, info := range canonical.RTAInfoList {
			if info.RTAId != "" {
				products = append(products, info.RTAId)
			}
		}
		if len(products) == 0 {
			// 没有策略ID时返回空数组
			products = []string{}
		}
		resp["products"] = products
	} else {
		resp["result"] = false
	}

	return json.Marshal(resp)
}

var _ adapter.ChannelAdapter = (*QianyiAdapter)(nil)
