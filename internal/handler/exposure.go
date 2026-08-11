package handler

import (
	"fmt"
	"log"
	"net/url"
	"time"

	"rta-gateway/internal/admin"
	"rta-gateway/internal/config"
)

// ExposureHandler 曝光补发处理器
type ExposureHandler struct {
	client *fasthttpClient
}

// NewExposureHandler 创建曝光补发处理器
func NewExposureHandler(cfg config.ExposureConfig) *ExposureHandler {
	return &ExposureHandler{
		client: newFastHttpClient(3000),
	}
}

// CheckAndSupplement 检查CTR并按需补发曝光
// 在每次点击到达后调用，根据当前CTR决定是否补发PV
// 使用每路由独立的曝光配置，回退到全局配置
func (e *ExposureHandler) CheckAndSupplement(route config.RouteConfig, reqID string, params ClickParams, clientIP string) {
	// 优先使用路由级配置，回退到全局配置
	enabled := route.ExposureEnabled
	targetCTR := route.ExposureTargetCTR
	maxPerReq := route.ExposureMaxSupplementPerReq
	minClicks := route.ExposureMinClicksBeforeStart

	// 如果路由未配置，使用全局配置
	if targetCTR == 0 {
		cfg := admin.GetExposureConfig()
		enabled = cfg.Enabled
		targetCTR = cfg.TargetCTR
		maxPerReq = cfg.MaxSupplementPerReq
		minClicks = cfg.MinClicksBeforeStart
	}

	if !enabled || targetCTR == 0 {
		return
	}

	clicks, supPv := admin.GetSupplementStats()

	// 冷启动保护：积累足够点击后才开始补发
	if clicks < int64(minClicks) {
		return
	}

	// 计算当前CTR
	// CTR = clicks / (clicks + supPv)
	// 需要 CTR ≤ target_ctr/100
	// supPv ≥ clicks * (100/target_ctr - 1)
	targetRate := targetCTR / 100.0
	neededPv := int64(float64(clicks) * (1.0/targetRate - 1.0))
	supplementNeeded := neededPv - supPv

	if supplementNeeded <= 0 {
		return
	}

	// 限制单次补发量
	maxReq := int64(maxPerReq)
	if supplementNeeded > maxReq {
		supplementNeeded = maxReq
	}

	// 构建PV URL并发送
	weiboFID := fmt.Sprint(route.CustomerConfig["fid"])
	rtaID := fmt.Sprint(route.CustomerConfig["rta_id"])

	for i := int64(0); i < supplementNeeded; i++ {
		goAsync(func() {
			pvURL := buildWeiboPVURL(weiboFID, rtaID, reqID, params, clientIP)
			resp, status, err := e.client.get(pvURL)
			if err != nil {
				log.Printf("[exposure] PV ERR %v url=%s", err, pvURL[:min(100, len(pvURL))])
				return
			}
			log.Printf("[exposure] PV %d %dms resp=%s", status, 0, string(resp[:min(100, len(resp))]))
		})
	}

	admin.RecordSupplementPvByRoute(route.Name, int(supplementNeeded))
	log.Printf("[exposure] supplemented %d PVs (clicks=%d, supPv=%d→%d, CTR=%.1f%%→%.1f%%)",
		supplementNeeded, clicks, supPv, supPv+supplementNeeded,
		float64(clicks)/float64(clicks+supPv)*100,
		float64(clicks)/float64(clicks+supPv+supplementNeeded)*100)
}

// buildWeiboPVURL 构建微博曝光上报URL
func buildWeiboPVURL(fid, rtaID, reqID string, params ClickParams, clientIP string) string {
	ip := params.IP
	if ip == "" {
		ip = clientIP
	}

	ts := params.TS
	if ts == "" {
		ts = fmt.Sprintf("%d", time.Now().UnixMilli())
	}

	q := url.Values{}
	q.Set("fid", fid)
	q.Set("a", "84672")
	q.Set("mi", "")
	q.Set("si", rtaID)
	if reqID != "" {
		q.Set("uniq_id", reqID)
	}
	q.Set("os", params.OS)
	q.Set("os_ver", params.OSVer)
	q.Set("ip", ip)
	if params.IDFAMD5 != "" {
		q.Set("idfa_md5", params.IDFAMD5)
	}
	if params.CAID != "" {
		q.Set("caid", params.CAID)
	}
	if params.IMEIMD5 != "" {
		q.Set("imei_md5", params.IMEIMD5)
	}
	if params.OAIDMD5 != "" {
		q.Set("oaid_md5", params.OAIDMD5)
	}
	if params.AndroidIDMD5 != "" {
		q.Set("android_id_md5", params.AndroidIDMD5)
	}
	if params.UA != "" {
		q.Set("ua", params.UA)
	}
	q.Set("brand", params.Brand)
	q.Set("language", params.Language)
	if params.Model != "" {
		q.Set("model", params.Model)
	}
	q.Set("ts", ts)

	return fmt.Sprintf("https://e.picself.cn/x/pv?%s", q.Encode())
}
