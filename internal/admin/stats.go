package admin

import (
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"
)

type Stats struct {
	TotalRequests  int64
	BidSuccess     int64
	BidFail        int64
	Errors         int64
	Timeouts       int64
	TotalLatencyMs int64
	MaxLatencyMs   int64
	MinLatencyMs   int64

	// QPS
	lastSec   time.Time
	lastCount int64
	curQPS    int64
}

// ─── 实时统计持久化 ──────────────────────────────────
// 服务重启后内存统计会清零，持久化到文件以便恢复

var realtimeStatsFile = "/opt/rta-gateway/realtime_stats.json"

type realtimeSnapshot struct {
	Global   Stats            `json:"global"`
	Routes   map[string]Stats `json:"routes"`
	Clicks   clickSnapshot    `json:"clicks"`
	SavedAt  string           `json:"saved_at"`
}

type clickSnapshot struct {
	ClickTotal     int64 `json:"click_total"`
	ClickWeiboOk   int64 `json:"click_weibo_ok"`
	ClickWeiboErr  int64 `json:"click_weibo_err"`
	CallbackTotal  int64 `json:"callback_total"`
	CallbackQttOk  int64 `json:"callback_qtt_ok"`
	CallbackQttErr int64 `json:"callback_qtt_err"`
	SupplementPv  int64 `json:"supplement_pv"`
}

func saveRealtimeStats() {
	mu.RLock()
	globalCopy := *global
	routesCopy := make(map[string]Stats, len(perRoute))
	for k, v := range perRoute {
		routesCopy[k] = *v
	}
	mu.RUnlock()

	clickMu.Lock()
	clickCopy := clickSnapshot{
		ClickTotal:     clickTotal,
		ClickWeiboOk:   clickWeiboOk,
		ClickWeiboErr:  clickWeiboErr,
		CallbackTotal:  callbackTotal,
		CallbackQttOk:  callbackQttOk,
		CallbackQttErr: callbackQttErr,
		SupplementPv:  supplementPv,
	}
	clickMu.Unlock()

	snap := realtimeSnapshot{
		Global:  globalCopy,
		Routes:  routesCopy,
		Clicks:  clickCopy,
		SavedAt: time.Now().Format("2006-01-02 15:04:05"),
	}

	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmpFile := realtimeStatsFile + ".tmp"
	if err := os.WriteFile(tmpFile, data, 0644); err != nil {
		return
	}
	os.Rename(tmpFile, realtimeStatsFile)
}

func restoreRealtimeStats() {
	data, err := os.ReadFile(realtimeStatsFile)
	if err != nil {
		log.Printf("realtime: no saved stats (fresh start)")
		return
	}
	var snap realtimeSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		log.Printf("realtime: failed to parse saved stats: %v", err)
		return
	}

	mu.Lock()
	g := snap.Global
	g.lastSec = time.Now()
	g.lastCount = g.TotalRequests
	// 防止恢复出 MinLatencyMs=0 这种非法哨兵值（应为 999999 表示"尚未记录"）
	if g.MinLatencyMs == 0 && g.TotalRequests > 0 {
		g.MinLatencyMs = 999999
	}
	*global = g
	for name, s := range snap.Routes {
		s.lastSec = time.Now()
		s.lastCount = s.TotalRequests
		if s.MinLatencyMs == 0 && s.TotalRequests > 0 {
			s.MinLatencyMs = 999999
		}
		perRoute[name] = &s
	}
	mu.Unlock()

	clickMu.Lock()
	clickTotal = snap.Clicks.ClickTotal
	clickWeiboOk = snap.Clicks.ClickWeiboOk
	clickWeiboErr = snap.Clicks.ClickWeiboErr
	callbackTotal = snap.Clicks.CallbackTotal
	callbackQttOk = snap.Clicks.CallbackQttOk
	callbackQttErr = snap.Clicks.CallbackQttErr
	supplementPv = snap.Clicks.SupplementPv
	clickMu.Unlock()

	log.Printf("realtime: restored stats (total=%d, routes=%d, clicks=%d) from %s",
		snap.Global.TotalRequests, len(snap.Routes), snap.Clicks.ClickTotal, realtimeStatsFile)
}

func startStatsPersistLoop() {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			saveRealtimeStats()
		}
	}()
	log.Printf("realtime: stats persist loop started (interval=10s, file=%s)", realtimeStatsFile)
}

// ClickStats 点击和转化回调统计
var (
	clickMu        sync.Mutex
	clickTotal     int64
	clickWeiboOk   int64
	clickWeiboErr  int64
	callbackTotal  int64
	callbackQttOk  int64
	callbackQttErr int64
	supplementPv   int64
	// per-route click/callback stats
	routeClickStats map[string]*RouteClickStats
)

// RouteClickStats 每路由的点击和转化统计
type RouteClickStats struct {
	ClickTotal      int64          `json:"click_total"`
	ClickWeiboOk    int64          `json:"click_weibo_ok"`
	ClickWeiboErr   int64          `json:"click_weibo_err"`
	CallbackTotal   int64          `json:"callback_total"`
	CallbackQttOk   int64          `json:"callback_qtt_ok"`
	CallbackQttErr  int64          `json:"callback_qtt_err"`
	SupplementPv    int64          `json:"supplement_pv"`
	CallbackTypes   map[string]int `json:"callback_types"` // action_type → count
}

func init() {
	routeClickStats = make(map[string]*RouteClickStats)
}

func getOrCreateRouteClickStats(routeName string) *RouteClickStats {
	if s, ok := routeClickStats[routeName]; ok {
		return s
	}
	s := &RouteClickStats{CallbackTypes: make(map[string]int)}
	routeClickStats[routeName] = s
	return s
}

func RecordClick(weiboOk bool) {
	clickMu.Lock()
	defer clickMu.Unlock()
	clickTotal++
	if weiboOk {
		clickWeiboOk++
	} else {
		clickWeiboErr++
	}
}

func RecordClickByRoute(routeName string, weiboOk bool) {
	clickMu.Lock()
	defer clickMu.Unlock()
	clickTotal++
	if weiboOk {
		clickWeiboOk++
	} else {
		clickWeiboErr++
	}
	s := getOrCreateRouteClickStats(routeName)
	s.ClickTotal++
	if weiboOk {
		s.ClickWeiboOk++
	} else {
		s.ClickWeiboErr++
	}
}

func RecordSupplementPv(count int) {
	clickMu.Lock()
	defer clickMu.Unlock()
	supplementPv += int64(count)
}

func RecordSupplementPvByRoute(routeName string, count int) {
	clickMu.Lock()
	defer clickMu.Unlock()
	supplementPv += int64(count)
	s := getOrCreateRouteClickStats(routeName)
	s.SupplementPv += int64(count)
}

func GetSupplementStats() (clicks int64, supPv int64) {
	clickMu.Lock()
	defer clickMu.Unlock()
	return clickTotal, supplementPv
}

func RecordCallback(qttOk bool) {
	clickMu.Lock()
	defer clickMu.Unlock()
	callbackTotal++
	if qttOk {
		callbackQttOk++
	} else {
		callbackQttErr++
	}
}

func RecordCallbackByRoute(routeName string, actionType string, qttOk bool) {
	clickMu.Lock()
	defer clickMu.Unlock()
	callbackTotal++
	if qttOk {
		callbackQttOk++
	} else {
		callbackQttErr++
	}
	s := getOrCreateRouteClickStats(routeName)
	s.CallbackTotal++
	if qttOk {
		s.CallbackQttOk++
	} else {
		s.CallbackQttErr++
	}
	if actionType != "" {
		s.CallbackTypes[actionType]++
	}
}

func ClickStats() map[string]interface{} {
	clickMu.Lock()
	defer clickMu.Unlock()
	ctr := 0.0
	totalImp := clickTotal + supplementPv
	if totalImp > 0 {
		ctr = float64(clickTotal) / float64(totalImp) * 100
	}
	return map[string]interface{}{
		"click_total":      clickTotal,
		"click_weibo_ok":   clickWeiboOk,
		"click_weibo_err":  clickWeiboErr,
		"callback_total":   callbackTotal,
		"callback_qtt_ok":  callbackQttOk,
		"callback_qtt_err": callbackQttErr,
		"supplement_pv":    supplementPv,
		"ctr":              ctr,
		"route_click_stats": routeClickStatsCopy(),
	}
}

func routeClickStatsCopy() []map[string]interface{} {
	result := make([]map[string]interface{}, 0)
	for name, s := range routeClickStats {
		ctr := 0.0
		totalImp := s.ClickTotal + s.SupplementPv
		if totalImp > 0 {
			ctr = float64(s.ClickTotal) / float64(totalImp) * 100
		}
		typesCopy := make(map[string]int)
		for k, v := range s.CallbackTypes {
			typesCopy[k] = v
		}
		result = append(result, map[string]interface{}{
			"route":            name,
			"click_total":      s.ClickTotal,
			"click_weibo_ok":   s.ClickWeiboOk,
			"click_weibo_err":  s.ClickWeiboErr,
			"callback_total":   s.CallbackTotal,
			"callback_qtt_ok":  s.CallbackQttOk,
			"callback_qtt_err": s.CallbackQttErr,
			"supplement_pv":    s.SupplementPv,
			"ctr":              ctr,
			"callback_types":   typesCopy,
		})
	}
	return result
}

var (
	mu        sync.RWMutex
	global    = &Stats{MinLatencyMs: 999999}
	perRoute  = make(map[string]*Stats)
	startTime = time.Now()
)

func getOrCreate(name string) *Stats {
	if s, ok := perRoute[name]; ok {
		return s
	}
	s := &Stats{MinLatencyMs: 999999}
	perRoute[name] = s
	return s
}

// RTA delta 计数器（每 60 秒由 legacy 同步 goroutine 读取并重置）
var (
	deltaMu     sync.Mutex
	deltaByRoute = make(map[string]*DeltaStats)
)

type DeltaStats struct {
	Total     int64
	BidYes    int64
	BidNo     int64
	Errors    int64
	LatencySum int64
}

func Record(routeName string, bid bool, isErr bool, isTimeout bool, latencyMs int64) {
	mu.Lock()
	update(global, bid, isErr, isTimeout, latencyMs)
	update(getOrCreate(routeName), bid, isErr, isTimeout, latencyMs)
	mu.Unlock()
	RecordDailyDelta(bid, isErr, isTimeout) // 每日统计

	// 更新 delta
	deltaMu.Lock()
	d := deltaByRoute[routeName]
	if d == nil {
		d = &DeltaStats{}
		deltaByRoute[routeName] = d
	}
	d.Total++
	if isErr {
		d.Errors++
	} else if bid {
		d.BidYes++
	} else {
		d.BidNo++
	}
	if !isErr {
		d.LatencySum += latencyMs
	}
	deltaMu.Unlock()
}

// FlushDelta 读取并重置 delta 计数器，返回各路由的增量统计
func FlushDelta() map[string]DeltaStats {
	deltaMu.Lock()
	defer deltaMu.Unlock()
	result := make(map[string]DeltaStats, len(deltaByRoute))
	for k, v := range deltaByRoute {
		result[k] = *v
		*v = DeltaStats{}
	}
	return result
}

func update(s *Stats, bid bool, isErr bool, isTimeout bool, latencyMs int64) {
	s.TotalRequests++
	if isErr {
		s.Errors++
		if isTimeout {
			s.Timeouts++
		}
		return
	}
	if bid {
		s.BidSuccess++
	} else {
		s.BidFail++
	}
	s.TotalLatencyMs += latencyMs
	if latencyMs > s.MaxLatencyMs {
		s.MaxLatencyMs = latencyMs
	}
	if latencyMs < s.MinLatencyMs {
		s.MinLatencyMs = latencyMs
	}

	// QPS
	now := time.Now()
	if now.Sub(s.lastSec) >= time.Second {
		s.curQPS = s.TotalRequests - s.lastCount
		s.lastCount = s.TotalRequests
		s.lastSec = now
	}
}

func snapshot(s *Stats) map[string]interface{} {
	total := s.TotalRequests
	if total == 0 {
		total = 1
	}
	avg := s.TotalLatencyMs / total
	minL := s.MinLatencyMs
	if minL == 999999 {
		minL = 0
	}
	uptime := int(time.Since(startTime).Seconds())
	if uptime == 0 {
		uptime = 1
	}
	validTotal := s.TotalRequests - s.Timeouts
	if validTotal < 1 {
		validTotal = 1
	}
	return map[string]interface{}{
		"total":        s.TotalRequests,
		"bid_yes":      s.BidSuccess,
		"bid_no":       s.BidFail,
		"errors":       s.Errors,
		"timeouts":     s.Timeouts,
		"timeout_rate": float64(s.Timeouts) / float64(total) * 100,
		"avg_ms":       avg,
		"max_ms":       s.MaxLatencyMs,
		"min_ms":       minL,
		"bid_rate":     float64(s.BidSuccess) / float64(validTotal) * 100,
		"qps":          s.curQPS,
		"avg_qps":      int(float64(s.TotalRequests) / float64(uptime)),
	}
}

func AllStats() map[string]interface{} {
	mu.RLock()
	defer mu.RUnlock()

	routes := make([]map[string]interface{}, 0)
	for name, s := range perRoute {
		m := snapshot(s)
		m["name"] = name
		routes = append(routes, m)
	}

	result := snapshot(global)
	result["routes"] = routes
	result["uptime_sec"] = int(time.Since(startTime).Seconds())

	// 合并 click/callback 统计
	for k, v := range ClickStats() {
		result[k] = v
	}

	return result
}
