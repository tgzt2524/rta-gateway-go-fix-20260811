package handler

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"rta-gateway/internal/config"
)

// ReportHandler 微博过滤报表查询
type ReportHandler struct {
	cfgMu  sync.RWMutex
	cfg    *config.GatewayConfig
	client *http.Client
	cache  *reportCache
}

type reportCache struct {
	mu       sync.RWMutex
	data     map[string]*FilterReport // key: ssp_id
	fetchedAt time.Time
}

// FilterReport 过滤报表数据
type FilterReport struct {
	SSPID       string            `json:"ssp_id"`
	FID         int               `json:"fid"`
	LastDate    string            `json:"last_date"`
	ClickStats  ClickFilterStats  `json:"click_stats"`
	PVStats     PVFilterStats     `json:"pv_stats"`
}

type ClickFilterStats struct {
	Total          int `json:"total"`
	Paused         int `json:"paused"`
	RTAMiss        int `json:"rta_miss"`
	RTAExpired     int `json:"rta_expired"`
	ParamErr       int `json:"param_err"`
}

type PVFilterStats struct {
	Total          int `json:"total"`
	Paused         int `json:"paused"`
	RTAMiss        int `json:"rta_miss"`
	RTAExpired     int `json:"rta_expired"`
	ParamErr       int `json:"param_err"`
}

// weiboFilterResponse 微博过滤报表API响应
type weiboFilterResponse struct {
	Code int                    `json:"code"`
	Data weiboFilterResponseData `json:"data"`
}

type weiboFilterResponseData struct {
	Page      int                       `json:"page"`
	PageSize  int                       `json:"page_size"`
	Total     int                       `json:"total"`
	TotalPage int                       `json:"total_page"`
	List      []weiboFilterItem         `json:"list"`
	Sum       weiboFilterItem           `json:"sum"`
}

type weiboFilterItem struct {
	LastDate           string `json:"last_date"`
	FID                int    `json:"fid"`
	ClickNum           int    `json:"click_num"`
	PauseClickNum      int    `json:"pause_click_num"`
	RTAMissClickNum    int    `json:"rta_miss_click_num"`
	RTAExpiredClickNum int    `json:"rta_expired_click_num"`
	ParamErrClickNum   int    `json:"param_err_click_num"`
	PVNum              int    `json:"pv_num"`
	PausePVNum         int    `json:"pause_pv_num"`
	RTAMissPVNum       int    `json:"rta_miss_pv_num"`
	RTAExpiredPVNum    int    `json:"rta_expired_pv_num"`
	ParamErrPVNum      int    `json:"param_err_pv_num"`
}

// weiboRouteConfig 从routes.yaml中提取的微博路由信息
type weiboRouteConfig struct {
	sspID   string
	token   string
	secret  string
	fid     string
}

const weiboReportBaseURL = "https://api.biz.weibo.com"
const reportCacheTTL = 30 * time.Minute

func NewReportHandler(cfg *config.GatewayConfig) *ReportHandler {
	return &ReportHandler{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
		cache:  &reportCache{data: make(map[string]*FilterReport)},
	}
}

// UpdateConfig 热加载时更新配置指针
func (h *ReportHandler) UpdateConfig(cfg *config.GatewayConfig) {
	h.cfgMu.Lock()
	h.cfg = cfg
	h.cfgMu.Unlock()
}

// getRoutes 返回当前路由配置快照副本
func (h *ReportHandler) getRoutes() []config.RouteConfig {
	h.cfgMu.RLock()
	defer h.cfgMu.RUnlock()
	if h.cfg == nil {
		return nil
	}
	cp := make([]config.RouteConfig, len(h.cfg.Routes))
	copy(cp, h.cfg.Routes)
	return cp
}

// collectWeiboRoutes 从配置中收集所有微博路由的ssp_id和token
func (h *ReportHandler) collectWeiboRoutes() []weiboRouteConfig {
	var routes []weiboRouteConfig
	seen := make(map[string]bool)
	for _, r := range h.getRoutes() {
		if r.CustomerAdapter != "weibo" {
			continue
		}
		sspID, _ := r.CustomerConfig["rta_id"].(string)
		if sspID == "" || seen[sspID] {
			continue
		}
		seen[sspID] = true
		token, _ := r.CustomerConfig["token"].(string)
		secret, _ := r.CustomerConfig["secret"].(string)
		fid, _ := r.CustomerConfig["fid"].(string)
		routes = append(routes, weiboRouteConfig{
			sspID:  sspID,
			token:  token,
			secret: secret,
			fid:    fid,
		})
	}
	return routes
}

// generateSign 生成微博签名: MD5(ssp_id + token + timestamp)
func generateSign(sspID, token, timestamp string) string {
	return fmt.Sprintf("%x", md5.Sum([]byte(sspID+token+timestamp)))
}

// FetchReport 从微博API拉取过滤报表
func (h *ReportHandler) FetchReport(route weiboRouteConfig) (*FilterReport, error) {
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sign := generateSign(route.sspID, route.token, timestamp)

	// 拉取所有页
	var allItems []weiboFilterItem
	var sumData weiboFilterItem

	for page := 1; page <= 10; page++ {
		url := fmt.Sprintf("%s/openapi/cpa-task/ad-union/get_filter_click_report?ssp_id=%s&timestamp=%s&salt=%s&page=%d&page_size=100",
			weiboReportBaseURL, route.sspID, timestamp, sign, page)

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("User-Agent", "rta-gateway-go/1.0")

		resp, err := h.client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request failed: %w", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read body: %w", err)
		}

		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body[:min(200, len(body))]))
		}

		var wbResp weiboFilterResponse
		if err := json.Unmarshal(body, &wbResp); err != nil {
			return nil, fmt.Errorf("parse json: %w (body: %s)", err, string(body[:min(200, len(body))]))
		}

		if wbResp.Code != 0 {
			return nil, fmt.Errorf("weibo code=%d", wbResp.Code)
		}

		allItems = append(allItems, wbResp.Data.List...)
		sumData = wbResp.Data.Sum

		if page >= wbResp.Data.TotalPage {
			break
		}
	}

	// 按fid查找当前产品的数据
	for _, item := range allItems {
		fidStr := strconv.Itoa(item.FID)
		if fidStr == route.fid {
			return &FilterReport{
				SSPID:    route.sspID,
				FID:      item.FID,
				LastDate: item.LastDate,
				ClickStats: ClickFilterStats{
					Total:      item.ClickNum,
					Paused:     item.PauseClickNum,
					RTAMiss:    item.RTAMissClickNum,
					RTAExpired: item.RTAExpiredClickNum,
					ParamErr:   item.ParamErrClickNum,
				},
				PVStats: PVFilterStats{
					Total:      item.PVNum,
					Paused:     item.PausePVNum,
					RTAMiss:    item.RTAMissPVNum,
					RTAExpired: item.RTAExpiredPVNum,
					ParamErr:   item.ParamErrPVNum,
				},
			}, nil
		}
	}

	// 如果没找到匹配fid的数据，返回汇总
	return &FilterReport{
		SSPID:    route.sspID,
		FID:      0,
		LastDate: sumData.LastDate,
		ClickStats: ClickFilterStats{
			Total:      sumData.ClickNum,
			Paused:     sumData.PauseClickNum,
			RTAMiss:    sumData.RTAMissClickNum,
			RTAExpired: sumData.RTAExpiredClickNum,
			ParamErr:   sumData.ParamErrClickNum,
		},
		PVStats: PVFilterStats{
			Total:      sumData.PVNum,
			Paused:     sumData.PausePVNum,
			RTAMiss:    sumData.RTAMissPVNum,
			RTAExpired: sumData.RTAExpiredPVNum,
			ParamErr:   sumData.ParamErrPVNum,
		},
	}, nil
}

// FetchAllReports 拉取所有微博路由的过滤报表并缓存
func (h *ReportHandler) FetchAllReports() map[string]*FilterReport {
	routes := h.collectWeiboRoutes()
	result := make(map[string]*FilterReport)

	for _, route := range routes {
		report, err := h.FetchReport(route)
		if err != nil {
			log.Printf("[report] ssp_id=%s fetch error: %v", route.sspID, err)
			continue
		}
		result[route.sspID] = report
		log.Printf("[report] ssp_id=%s fid=%s click_total=%d rta_miss=%d rta_expired=%d param_err=%d",
			route.sspID, route.fid, report.ClickStats.Total, report.ClickStats.RTAMiss, report.ClickStats.RTAExpired, report.ClickStats.ParamErr)
	}

	h.cache.mu.Lock()
	h.cache.data = result
	h.cache.fetchedAt = time.Now()
	h.cache.mu.Unlock()

	return result
}

// GetCachedReports 返回缓存的报表数据，如果过期则触发刷新
func (h *ReportHandler) GetCachedReports() (map[string]*FilterReport, time.Time) {
	h.cache.mu.RLock()
	defer h.cache.mu.RUnlock()
	// 返回副本
	result := make(map[string]*FilterReport, len(h.cache.data))
	for k, v := range h.cache.data {
		result[k] = v
	}
	return result, h.cache.fetchedAt
}

// IsCacheExpired 检查缓存是否过期
func (h *ReportHandler) IsCacheExpired() bool {
	h.cache.mu.RLock()
	defer h.cache.mu.RUnlock()
	return time.Since(h.cache.fetchedAt) > reportCacheTTL
}

// StartAutoFetch 启动定时拉取（每小时一次）
func (h *ReportHandler) StartAutoFetch() {
	// 启动时立即拉取一次
	go h.FetchAllReports()

	ticker := time.NewTicker(time.Hour)
	go func() {
		for range ticker.C {
			h.FetchAllReports()
		}
	}()
	log.Printf("[report] Auto-fetch started, interval=1h, cacheTTL=%v", reportCacheTTL)
}

// HandleReportRequest HTTP handler: GET /report/weibo/filter
func (h *ReportHandler) HandleReportRequest() ([]byte, int) {
	// 如果缓存过期，同步刷新
	if h.IsCacheExpired() {
		h.FetchAllReports()
	}

	data, fetchedAt := h.GetCachedReports()

	type reportResponse struct {
		FetchedAt  string                     `json:"fetched_at"`
		Reports    map[string]*FilterReport   `json:"reports"`
	}

	resp := reportResponse{
		FetchedAt: fetchedAt.Format("2006-01-02 15:04:05"),
		Reports:   data,
	}

	body, _ := json.Marshal(resp)
	return body, 200
}

// HandleReportRefresh HTTP handler: POST /report/weibo/refresh
func (h *ReportHandler) HandleReportRefresh() ([]byte, int) {
	data := h.FetchAllReports()

	type refreshResponse struct {
		FetchedAt string                    `json:"fetched_at"`
		Count     int                       `json:"count"`
		Reports   map[string]*FilterReport  `json:"reports"`
	}

	resp := refreshResponse{
		FetchedAt: time.Now().Format("2006-01-02 15:04:05"),
		Count:     len(data),
		Reports:   data,
	}

	body, _ := json.Marshal(resp)
	return body, 200
}

// 确保 strings 包被使用（避免编译错误）
var _ = strings.TrimSpace
