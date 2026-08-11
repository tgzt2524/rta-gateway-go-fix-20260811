package customer

import (
	"crypto/md5"
	"fmt"
	"strconv"
	"strings"
	"time"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

// 微博 RTA 适配器 — Protobuf ↔ Canonical
//
// 使用手写 protobuf 编码，proto2 格式。
// 字段定义参考 CPA采买RTA投放接入文档v1.6

const weiboContentType = "application/x-protobuf"

type WeiboConfig struct {
	RtaID       string            `yaml:"rta_id"`
	Token       string            `yaml:"token"`
	FID         string            `yaml:"fid"`
	TestOAIDMap map[string]string `yaml:"test_oaid_map"` // 联调 oaid 映射
}

type WeiboAdapter struct {
	cfg WeiboConfig
}

func NewWeiboAdapter(cfg WeiboConfig) *WeiboAdapter {
	return &WeiboAdapter{cfg: cfg}
}

// BuildRequest 内部标准 → 微博 Protobuf 请求 + 签名 Header
func (a *WeiboAdapter) BuildRequest(canonical *model.CanonicalRequest) ([]byte, string, error) {
	// 联调 oaid 映射：把测试 oaid 换成微博认识的
	oaidMD5 := canonical.Device.OAIDMD5
	if mapped, ok := a.cfg.TestOAIDMap[oaidMD5]; ok {
		oaidMD5 = mapped
	}

	req := &weiboRequest{
		id: canonical.RequestID,
		os: osToWeibo(canonical.Device.OS),
		device: weiboDevice{
			imei:    canonical.Device.IMEI,
			imeiMd5: strings.ToUpper(canonical.Device.IMEIMD5),
			oaid:    canonical.Device.OAID,
			oaidMd5: strings.ToUpper(oaidMD5),
			idfa:    canonical.Device.IDFA,
			idfaMd5: strings.ToUpper(canonical.Device.IDFAMD5),
			caid:    canonical.Device.CAID,
			ip:      canonical.Device.IP,
			ua:      canonical.Device.UA,
		},
	}

	// 广告信息（渠道没传时用默认 fid）
	if len(canonical.AdInfos) > 0 {
		for _, ad := range canonical.AdInfos {
			req.adInfo = append(req.adInfo, weiboAdInfo{
				deliverID:  ad.DeliverID,
				pvTrackURL: ad.PVTrackURL,
				fid:        ad.FID,
			})
		}
	} else if a.cfg.FID != "" {
		req.adInfo = []weiboAdInfo{{fid: a.cfg.FID}}
	}

	return req.marshal(), weiboContentType, nil
}

// ParseResponse 微博 Protobuf 响应 → 内部标准
func (a *WeiboAdapter) ParseResponse(raw []byte) (*model.CanonicalResponse, error) {
	resp, err := parseWeiboResponse(raw)
	if err != nil {
		return nil, fmt.Errorf("weibo parse response: %w", err)
	}

	canonical := &model.CanonicalResponse{
		Code: resp.code,
		Bid:  resp.code == 0 && resp.resultType == 0, // code=0 且 result_type=0 才投放
	}

	// 竞价成功时, 把 rta_id 填入 RTAInfoList, 供 QTT BuildResponse 作为 strategy_id 返回
	if canonical.Bid && a.cfg.RtaID != "" {
		canonical.RTAInfoList = append(canonical.RTAInfoList, model.RTAInfo{
			RTAId: a.cfg.RtaID,
		})
	}

	for _, ad := range resp.adInfo {
		canonical.AdInfos = append(canonical.AdInfos, model.AdInfo{
			DeliverID:  ad.deliverID,
			PVTrackURL: ad.pvTrackURL,
			FID:        ad.fid,
		})
	}

	return canonical, nil
}

// SignHeader 生成微博 RTA 鉴权 Headers
func (a *WeiboAdapter) SignHeader() map[string]string {
	now := strconv.FormatInt(time.Now().Unix(), 10)
	sign := fmt.Sprintf("%x", md5.Sum([]byte(a.cfg.RtaID+a.cfg.Token+now)))
	return map[string]string{
		"Content-Type": weiboContentType,
		"RtaID":        a.cfg.RtaID,
		"Sign":         sign,
		"Time":         now,
	}
}

func osToWeibo(os int) int32 {
	switch os {
	case model.OSIOS:
		return 1
	case model.OSAndroid:
		return 2
	default:
		return 0
	}
}

var _ adapter.CustomerAdapter = (*WeiboAdapter)(nil)
