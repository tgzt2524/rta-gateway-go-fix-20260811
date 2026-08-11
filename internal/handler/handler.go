package handler

import (
	"crypto/md5"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"rta-gateway/internal/adapter/customer"
	"rta-gateway/internal/admin"
	"rta-gateway/internal/config"
	"rta-gateway/internal/model"
	"rta-gateway/internal/proxy"
	redislib "rta-gateway/internal/redis"
	"rta-gateway/internal/registry"

	"golang.org/x/time/rate"
)

type Handler struct {
	reg      *registry.Registry
	proxy    *proxy.Pool
	cfg      *config.GatewayConfig
	redis    *redislib.Client
	mu       sync.Mutex
	limiters map[string]*rate.Limiter // route name → limiter
}

func New(reg *registry.Registry, proxy *proxy.Pool, cfg *config.GatewayConfig, rdb *redislib.Client) *Handler {
	return &Handler{
		reg:      reg,
		proxy:    proxy,
		cfg:      cfg,
		redis:    rdb,
		limiters: make(map[string]*rate.Limiter),
	}
}

// UpdateConfig 热加载时更新配置指针
func (h *Handler) UpdateConfig(cfg *config.GatewayConfig) {
	h.cfg = cfg
}

// getLimiter 返回路由对应的限流器（懒初始化）
func (h *Handler) getLimiter(route config.RouteConfig) *rate.Limiter {
	if route.MaxQPS <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if l, ok := h.limiters[route.Name]; ok {
		return l
	}
	l := rate.NewLimiter(rate.Limit(route.MaxQPS), route.MaxQPS) // burst = 1x QPS
	h.limiters[route.Name] = l
	return l
}

// Handle 处理一次 RTA 请求
func (h *Handler) Handle(route config.RouteConfig, channelBody []byte, clientIP string) ([]byte, int) {
	start := time.Now()

	// ① 渠道 → 内部标准
	ch, err := h.reg.GetChannel(route.ChannelAdapter)
	if err != nil {
		log.Printf("[%s] %s ERR adapter:%v", route.Name, clientIP, err)
		admin.Record(route.Name, false, true, false, 0)
		return errorJSON(err.Error()), 500
	}

	// 限流：MaxQPS > 0 时启用令牌桶（非阻塞，超量直接返回 BID_ABANDON）
	if l := h.getLimiter(route); l != nil {
		if !l.Allow() {
			elapsed := time.Since(start).Milliseconds()
			if route.LogLevel == "all" {
				log.Printf("[%s] %s RATE_LIMIT qps=%d %dms", route.Name, clientIP, route.MaxQPS, elapsed)
			}
			admin.Record(route.Name, false, true, false, elapsed)
			canonicalResp := &model.CanonicalResponse{Bid: false, Code: 0}
			canonicalResp.CostTimeMs = elapsed
			channelResp, _ := ch.BuildResponse(canonicalResp)
			return channelResp, 200
		}
	}
	canonicalReq, err := ch.ParseRequest(channelBody)
	if err != nil {
		log.Printf("[%s] %s ERR parse:%v", route.Name, clientIP, err)
		admin.Record(route.Name, false, true, false, 0)
		return errorJSON(err.Error()), 400
	}

	// 写入 Redis oaid→req_id 映射（供 Click Tracker 使用）
	// 只写 OAIDMD5（click 请求用 OAIDMD5 查找），避免写入过多 key 压垮 Redis
	// iOS 设备无 OAID，回退用 IDFAMD5（或从 IDFA 原值计算 MD5）
	redisKey := ""
	if oaidMd5 := strings.ToUpper(canonicalReq.Device.OAIDMD5); oaidMd5 != "" {
		redisKey = oaidMd5
	} else if canonicalReq.Device.OAID != "" {
		// QTT 可能只发原始 OAID 不发 MD5，计算 MD5 作为 key
		redisKey = fmt.Sprintf("%X", md5.Sum([]byte(canonicalReq.Device.OAID)))
	} else if idfaMd5 := strings.ToUpper(canonicalReq.Device.IDFAMD5); idfaMd5 != "" {
		// iOS 设备: 用 IDFAMD5 做 key
		redisKey = idfaMd5
	} else if canonicalReq.Device.IDFA != "" {
		// iOS 设备只传了 IDFA 原值没传 MD5，计算 MD5 作为 key
		redisKey = fmt.Sprintf("%X", md5.Sum([]byte(canonicalReq.Device.IDFA)))
	} else if caid := parseCAID(canonicalReq.Device.CAID, 0); caid != "" {
		// iOS LAT 设备(IDFA为空)回退用 CAID 做 key
		redisKey = caid
	}
	if h.redis != nil && redisKey != "" {
		m := &redislib.OaidMapping{
			ReqID:    canonicalReq.RequestID,
			Channel:  route.ChannelAdapter,
			Customer: route.CustomerAdapter,
			PID:      customerPID(route),
		}
		// 异步写入Redis，不阻塞RTA响应链路
		goAsync(func() {
			if err := h.redis.SetOaidMapping(redisKey, m); err != nil {
				log.Printf("[rta] REDIS_WRITE_ERR device=%s: %v", redisKey, err)
			}
		})
	}

	// 联调硬编码：匹配到 test_imei_map 时跳过客户调用，直接返回固定结果
	if testResult, isTest := getTestIMEIResult(route, canonicalReq.Device.IMEIMD5); isTest {
		canonicalResp := &model.CanonicalResponse{Bid: testResult, Code: 0}
		if testResult {
			if pid := customerPID(route); pid > 0 {
				canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(pid)})
			}
		}
		elapsed := time.Since(start).Milliseconds()
		canonicalResp.CostTimeMs = elapsed
		channelResp, _ := ch.BuildResponse(canonicalResp)
		tag := "N"
		if testResult {
			tag = "Y"
		}
		log.Printf("[%s] %s %s %dms | req=%s imei=%s pid=%d TEST", route.Name, clientIP, tag, elapsed,
			canonicalReq.RequestID, canonicalReq.Device.IMEIMD5, customerPID(route))
		admin.Record(route.Name, testResult, false, false, elapsed)
		return channelResp, 200
	}

	// 联调硬编码：匹配到 test_oaid_map 时跳过客户调用
	if testResult, isTest := getTestOAIDResult(route, canonicalReq.Device.OAIDMD5); isTest {
		canonicalResp := &model.CanonicalResponse{Bid: testResult, Code: 0}
		if testResult {
			// 优先返回 strategy_id，其次 pid
			if sid := route.CustomerConfig["strategy_id"]; sid != nil && fmt.Sprint(sid) != "" && fmt.Sprint(sid) != "0" {
				canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(sid)})
			} else if pid := customerPID(route); pid > 0 {
				canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(pid)})
			}
		}
		elapsed := time.Since(start).Milliseconds()
		canonicalResp.CostTimeMs = elapsed
		channelResp, _ := ch.BuildResponse(canonicalResp)
		tag := "N"
		if testResult {
			tag = "Y"
		}
		log.Printf("[%s] %s %s %dms | req=%s oaid=%s pid=%d TEST(OAID)", route.Name, clientIP, tag, elapsed,
			canonicalReq.RequestID, canonicalReq.Device.OAIDMD5, customerPID(route))
		admin.Record(route.Name, testResult, false, false, elapsed)
		return channelResp, 200
	}

	// 路由已禁用
	routeEnabled := true
	if route.Enabled != nil {
		routeEnabled = *route.Enabled
	}
	if v, ok := admin.GetEnabled(route.Name); ok {
		routeEnabled = v
	}
	if !routeEnabled {
		canonicalResp := &model.CanonicalResponse{Bid: false, Code: 0}
		channelResp, _ := ch.BuildResponse(canonicalResp)
		return channelResp, 200
	}

	// 测试模式
	if route.TestMode {
		bid := canonicalReq.Device.OAIDMD5 == "2e32a08025f0665d68f02dce5daae08d"
		canonicalResp := &model.CanonicalResponse{Bid: bid, Code: 0}
		if bid {
			for _, rid := range canonicalReq.RTAIdList {
				canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: rid})
			}
		}
		channelResp, _ := ch.BuildResponse(canonicalResp)
		elapsed := time.Since(start).Milliseconds()
		if bid {
			log.Printf("[%s] %s Y %dms", route.Name, clientIP, elapsed)
		} else {
			log.Printf("[%s] %s N %dms", route.Name, clientIP, elapsed)
		}
		return channelResp, 200
	}

	// 联调测试设备号: test_oaid_map / test_imei_map 中值为 "bid" 的设备强制竞价
	oaidMD5 := canonicalReq.Device.OAIDMD5
	imeiMD5 := canonicalReq.Device.IMEIMD5
	if testOaid, ok := route.CustomerConfig["test_oaid_map"]; ok {
		if m, ok := testOaid.(map[string]interface{}); ok {
			if v, ok := m[oaidMD5]; ok && fmt.Sprint(v) == "bid" {
				canonicalResp := &model.CanonicalResponse{Bid: true, Code: 0}
				// 联调测试也返回 strategy_id（如果有配置）
				if sid := route.CustomerConfig["strategy_id"]; sid != nil && fmt.Sprint(sid) != "" && fmt.Sprint(sid) != "0" {
					canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(sid)})
				}
				channelResp, _ := ch.BuildResponse(canonicalResp)
				log.Printf("[%s] %s Y(test_oaid=%s) %dms", route.Name, clientIP, oaidMD5, time.Since(start).Milliseconds())
				return channelResp, 200
			}
		}
	}
	if testImei, ok := route.CustomerConfig["test_imei_map"]; ok {
		if m, ok := testImei.(map[string]interface{}); ok {
			if v, ok := m[imeiMD5]; ok && fmt.Sprint(v) == "bid" {
				canonicalResp := &model.CanonicalResponse{Bid: true, Code: 0}
				channelResp, _ := ch.BuildResponse(canonicalResp)
				log.Printf("[%s] %s Y(test_imei=%s) %dms", route.Name, clientIP, imeiMD5, time.Since(start).Milliseconds())
				return channelResp, 200
			}
		}
	}

	// ② 内部标准 → 客户
	// 检查是否设置 rta_mode=bypass (跳过广告主 RTA 调用，直接返回参竞)
	if mode, ok := route.CustomerConfig["rta_mode"]; ok && fmt.Sprint(mode) == "bypass" {
		canonicalResp := &model.CanonicalResponse{Bid: true, Code: 0}
		canonicalResp.CostTimeMs = time.Since(start).Milliseconds()
		channelResp, _ := ch.BuildResponse(canonicalResp)
		log.Printf("[%s] %s BYPASS(bid) %dms", route.Name, clientIP, time.Since(start).Milliseconds())
		return channelResp, 200
	}

	cu, err := h.reg.GetCustomer(route)
	if err != nil {
		log.Printf("[%s] %s ERR adapter:%v", route.Name, clientIP, err)
		return errorJSON(err.Error()), 500
	}
	customerBody, contentType, err := cu.BuildRequest(canonicalReq)
	if err != nil {
		log.Printf("[%s] %s ERR build:%v", route.Name, clientIP, err)
		return errorJSON(err.Error()), 500
	}

	// ③ 转发
	debugOn := route.Debug
	if v, ok := admin.GetDebug(route.Name); ok {
		debugOn = v
	}
	if debugOn {
		log.Printf("[%s] req=%x", route.Name, customerBody)
	}
	respBody, statusCode, err := h.proxy.Forward(route, customerBody, contentType,
		h.getCustomerHeaders(route, canonicalReq))

	elapsed := time.Since(start).Milliseconds()

	// 降级/错误：返回 BID_ABANDON 给渠道（HTTP 200 + protobuf）
	if err != nil || statusCode < 200 || statusCode >= 300 {
		errMsg := "timeout"
		isTimeout := false
		if err != nil {
			errMsg = err.Error()
			isTimeout = strings.Contains(errMsg, "timeout") || strings.Contains(errMsg, "deadline")
		} else if statusCode == 429 {
			errMsg = "rate_limited"
		} else if statusCode >= 500 {
			errMsg = "server_error"
		} else {
			errMsg = "http_error"
		}
		if route.LogLevel != "off" {
			log.Printf("[%s] %s DEGRADE %s status=%d err=%v %dms", route.Name, clientIP, errMsg, statusCode, err, elapsed)
		}
		admin.Record(route.Name, false, true, isTimeout, elapsed)
		if debugOn && len(respBody) > 0 {
			log.Printf("[%s] raw=%x", route.Name, respBody)
		}
		canonicalResp := &model.CanonicalResponse{Bid: false, Code: 0}
		canonicalResp.CostTimeMs = elapsed
		channelResp, _ := ch.BuildResponse(canonicalResp)
		return channelResp, 200
	}

	// ④ 客户 → 内部标准
	canonicalResp, err := cu.ParseResponse(respBody)
	if err != nil {
		log.Printf("[%s] %s ERR parse %dms", route.Name, clientIP, elapsed)
		if debugOn {
			log.Printf("[%s] raw=%x", route.Name, respBody)
		}
		canonicalResp := &model.CanonicalResponse{Bid: false, Code: 0}
		canonicalResp.CostTimeMs = elapsed
		channelResp, _ := ch.BuildResponse(canonicalResp)
		return channelResp, 200
	}

	// 归一化 code: 客户 DSP 返回成功时统一为 0
	canonicalResp.Code = 0

	// 竞投时：回传策略 ID 给渠道（趣头条 strategy_id / 千易 products）
	// 优先级: 路由配置 strategy_id > 路由配置 pid > 广告主返回的 rta_ids
	if canonicalResp.Bid {
		if sid := route.CustomerConfig["strategy_id"]; sid != nil && fmt.Sprint(sid) != "" && fmt.Sprint(sid) != "0" {
			canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(sid)})
		} else if len(canonicalReq.RTAIdList) > 0 {
			for _, rid := range canonicalReq.RTAIdList {
				canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: rid})
			}
		} else if pid := customerPID(route); pid > 0 {
			canonicalResp.RTAInfoList = append(canonicalResp.RTAInfoList, model.RTAInfo{RTAId: fmt.Sprint(pid)})
		}
	}

	// ⑤ 内部标准 → 渠道
	canonicalResp.CostTimeMs = elapsed
	channelResp, err := ch.BuildResponse(canonicalResp)
	if err != nil {
		log.Printf("[%s] %s ERR build_resp:%v %dms", route.Name, clientIP, err, elapsed)
		return errorJSON(err.Error()), 500
	}

	if canonicalResp.Bid {
		if route.LogLevel != "warn" && route.LogLevel != "off" {
			log.Printf("[%s] %s Y %dms | req=%s oaid=%s pid=%d cust=%d",
				route.Name, clientIP, elapsed,
				canonicalReq.RequestID, canonicalReq.Device.OAIDMD5, customerPID(route), statusCode)
		}
		admin.Record(route.Name, true, false, false, elapsed)
	} else {
		if route.LogLevel != "warn" && route.LogLevel != "off" {
			log.Printf("[%s] %s N %dms | req=%s oaid=%s pid=%d cust=%d",
				route.Name, clientIP, elapsed,
				canonicalReq.RequestID, canonicalReq.Device.OAIDMD5, customerPID(route), statusCode)
		}
		admin.Record(route.Name, false, false, false, elapsed)
	}
	if debugOn {
		log.Printf("[%s] raw=%x", route.Name, respBody)
	}
	return channelResp, 200
}

func (h *Handler) getCustomerHeaders(route config.RouteConfig, canonicalReq *model.CanonicalRequest) map[string]string {
	if route.CustomerAdapter == "weibo" {
		cfg := customer.WeiboConfig{}
		if v, ok := route.CustomerConfig["rta_id"]; ok {
			cfg.RtaID = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["token"]; ok {
			cfg.Token = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["fid"]; ok {
			cfg.FID = fmt.Sprint(v)
		}
		return customer.NewWeiboAdapter(cfg).SignHeader()
	}
	if route.CustomerAdapter == "zhijie" {
		cfg := customer.ZhijieConfig{}
		if v, ok := route.CustomerConfig["ckey"]; ok {
			cfg.Ckey = fmt.Sprint(v)
		}
		if v, ok := route.CustomerConfig["secret_key"]; ok {
			cfg.SecretKey = fmt.Sprint(v)
		}
		return customer.NewZhijieAdapter(cfg).SignHeaders(canonicalReq.RequestID)
	}
	return nil
}

func errorJSON(msg string) []byte {
	return []byte(fmt.Sprintf(`{"error":"%s"}`, msg))
}

// customerPID extracts product id from customer_config
func customerPID(route config.RouteConfig) int {
	if v, ok := route.CustomerConfig["pid"]; ok {
		switch vv := v.(type) {
		case int:
			return vv
		case float64:
			return int(vv)
		case string:
			var i int
			fmt.Sscanf(vv, "%d", &i)
			return i
		}
	}
	return 0
}

// getTestIMEIResult checks if the IMEI MD5 is in the route's test_imei_map.
// Returns (bidResult, isTest). Only used for 趣头条联调 — production IMEIs won't match.
func getTestIMEIResult(route config.RouteConfig, imeiMD5 string) (bool, bool) {
	if imeiMD5 == "" {
		return false, false
	}
	raw, ok := route.CustomerConfig["test_imei_map"]
	if !ok {
		return false, false
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return false, false
	}
	result, ok := m[imeiMD5]
	if !ok {
		return false, false
	}
	return fmt.Sprint(result) == "bid", true
}

// getTestOAIDResult checks if the OAID MD5 is in the route's test_oaid_map.
func getTestOAIDResult(route config.RouteConfig, oaidMD5 string) (bool, bool) {
	if oaidMD5 == "" {
		return false, false
	}
	raw, ok := route.CustomerConfig["test_oaid_map"]
	if !ok {
		return false, false
	}
	m, ok := raw.(map[string]interface{})
	if !ok {
		return false, false
	}
	// 不区分大小写匹配
	key := strings.ToLower(oaidMD5)
	result, ok := m[key]
	if !ok {
		return false, false
	}
	return fmt.Sprint(result) == "bid", true
}
