package channel

import (
	"encoding/json"
	"fmt"
	"strings"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

// 荣耀 RTA 请求格式（4.2.2 节）
type honorRTARequest struct {
	RequestID            string                  `json:"requestId"`
	RequestTime          int64                   `json:"requestTime"`
	RTAIdList            []string                `json:"rtaIdList"`
	Device               honorDevice             `json:"device"`
	IndustryQualityScores []honorQualityScore    `json:"industryQualityScores,omitempty"`
}

type honorDevice struct {
	UA               string `json:"ua"`
	IP               string `json:"ip"`
	IPv6             string `json:"ipv6,omitempty"`
	PropagationName  string `json:"propagationName"`
	OS               string `json:"os"`   // "android" / "ios"
	OSV              string `json:"osv"`
	OAID             string `json:"oaid"`
	OAIDMD5          string `json:"oaidMd5"`
}

type honorQualityScore struct {
	ConvType string  `json:"convType"`
	Score    float64 `json:"score"`
}

// 荣耀 RTA 响应格式（4.2.3 节 + 5.1.2）
type honorRTAResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Interested string `json:"interested"` // "Y" / "N"
	UserInfo *honorUserInfo `json:"userInfo"`
}

type honorUserInfo struct {
	RTAIdList     []string      `json:"rtaIdList,omitempty"`
	RTAInfoList   []honorRTAInfo `json:"rtaInfoList,omitempty"`
}

type honorRTAInfo struct {
	RTAId         string              `json:"rtaId"`
	RTAExpId      string              `json:"rtaExpId,omitempty"`
	PriceRate     *float64            `json:"priceRate,omitempty"`
	PriceInfo     map[string]float64  `json:"priceInfo,omitempty"`
	ConvPriceInfo map[string]float64  `json:"convPriceInfo,omitempty"`
}



type HonorAdapter struct{}

func (a *HonorAdapter) ParseRequest(raw []byte) (*model.CanonicalRequest, error) {
	var req honorRTARequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("honor parse: %w", err)
	}

	canonical := &model.CanonicalRequest{
		RequestID:   req.RequestID,
		RequestTime: req.RequestTime,
		RTAIdList:   req.RTAIdList,
		Device: model.DeviceInfo{
			OS:        osToInt(req.Device.OS),
			OSVersion: req.Device.OSV,
			Model:     req.Device.PropagationName,
			UA:        req.Device.UA,
			IP:        req.Device.IP,
			IPv6:      req.Device.IPv6,
			OAID:      req.Device.OAID,
			OAIDMD5:   req.Device.OAIDMD5,
		},
	}

	// 兼容处理：荣耀有时把 MD5 放在 oaid 字段
	if canonical.Device.OAIDMD5 == "" && looksLikeMD5(canonical.Device.OAID) {
		canonical.Device.OAIDMD5 = canonical.Device.OAID
	}

	// 质量分
	for _, qs := range req.IndustryQualityScores {
		canonical.QualityScores = append(canonical.QualityScores, model.QualityScore{
			ConvType: qs.ConvType,
			Score:    qs.Score,
		})
	}

	return canonical, nil
}

func (a *HonorAdapter) BuildResponse(canonical *model.CanonicalResponse) ([]byte, error) {
	resp := honorRTAResponse{
		Code:    0, // 荣耀规范：0=成功
		Message: "ok",
	}
	if canonical.Bid {
		resp.Interested = "Y"
	} else {
		resp.Interested = "N"
		// 荣耀规范：不参竞时 userInfo 为空对象
		resp.UserInfo = &honorUserInfo{}
	}

	// 参竞时返回 rtaInfoList
	if canonical.Bid && len(canonical.RTAInfoList) > 0 {
		info := &honorUserInfo{
			RTAInfoList: make([]honorRTAInfo, 0, len(canonical.RTAInfoList)),
		}
		for _, ri := range canonical.RTAInfoList {
			hri := honorRTAInfo{
				RTAId:         ri.RTAId,
				RTAExpId:      ri.RTAExpId,
				PriceInfo:     ri.PriceInfo,
				ConvPriceInfo: ri.ConvPriceInfo,
			}
			if ri.PriceRate != 0 {
				pr := ri.PriceRate
				hri.PriceRate = &pr
			}
			info.RTAInfoList = append(info.RTAInfoList, hri)
		}
		resp.UserInfo = info
	}

	return json.Marshal(resp)
}

func osToInt(os string) int {
	switch strings.ToLower(os) {
	case "ios":
		return model.OSIOS
	case "android":
		return model.OSAndroid
	default:
		return model.OSUnknown
	}
}

// looksLikeMD5 判断字符串是否像 32 位 hex MD5
func looksLikeMD5(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

var _ adapter.ChannelAdapter = (*HonorAdapter)(nil)
