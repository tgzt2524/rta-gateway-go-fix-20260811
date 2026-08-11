package handler

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"rta-gateway/internal/admin"
	"rta-gateway/internal/config"
	"rta-gateway/internal/db"
	redislib "rta-gateway/internal/redis"
)

// ClickHandler 处理点击追踪和转化回调
type ClickHandler struct {
	cfgMu   sync.RWMutex
	cfg     *config.GatewayConfig
	redis   *redislib.Client
	client  *fasthttpClient
	exposure *ExposureHandler
}

// UpdateConfig 热加载时更新配置指针
func (h *ClickHandler) UpdateConfig(cfg *config.GatewayConfig) {
	h.cfgMu.Lock()
	h.cfg = cfg
	h.cfgMu.Unlock()
}

// getRoutes 返回当前路由配置的快照副本（在 cfgMu 保护下拷贝，避免并发读写同一底层数组）
func (h *ClickHandler) getRoutes() []config.RouteConfig {
	h.cfgMu.RLock()
	defer h.cfgMu.RUnlock()
	if h.cfg == nil {
		return nil
	}
	cp := make([]config.RouteConfig, len(h.cfg.Routes))
	copy(cp, h.cfg.Routes)
	return cp
}

// fasthttpClient 轻量HTTP客户端，用于转发点击和回调
type fasthttpClient struct {
	timeout time.Duration
}

func newFastHttpClient(timeoutMs int) *fasthttpClient {
	return &fasthttpClient{timeout: time.Duration(timeoutMs) * time.Millisecond}
}

// ClickParams 从渠道点击请求中解析的参数
type ClickParams struct {
	CallbackURL string // 趣头条转化回调URL
	IMEI        string // IMEI 原值
	IMEIMD5     string
	OAID        string // OAID 原值
	OAIDMD5     string
	IDFA        string // IDFA 原值
	IDFAMD5     string
	IDFV        string // IDFV (iOS)
	CAID        string
	CAID2       string // CAID 第二版本
	AndroidIDMD5 string
	OS          string // "0"=Android, "1"=iOS
	OSVer       string
	IP          string
	UA          string
	Brand       string
	Model       string
	Language    string
	TS          string
	SID         string // 媒体传入的 RTA request_id（千易 sid / QTT 无此字段），用作 Redis 未命中时的回退
}

// cleanMacro 清理未展开的QTT宏参数（如 __IPV4__、__UA__ 等）
// QTT 在某些情况下不会替换宏参数，直接发送字面值，需要过滤掉
func cleanMacro(val string) string {
	if strings.HasPrefix(val, "__") && strings.HasSuffix(val, "__") {
		return ""
	}
	return val
}

// firstNonEmpty 返回第一个非空字符串 (用于支持多渠道多参数名)
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// normalizeCAID 解码 CAID 中可能残留的 URL 编码
// 千易媒体可能对逗号做双重编码 (%252c → q.Get解码一次 → %2c → 需再解码 → ,)
// 也可能只做单次编码 (%2c → q.Get解码一次 → ,) 或不编码 (,)
func normalizeCAID(raw string) string {
	raw = cleanMacro(raw)
	if raw == "" {
		return ""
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

// parseCAID 从逗号分隔的 caid 字符串中提取指定位置的单个 caid 值
// 千易等媒体传入格式: "版本_值,版本_值" (新版在前,旧版在后)
// index=0 取新版(CAID), index=1 取旧版(CAID2)
func parseCAID(raw string, index int) string {
	raw = normalizeCAID(raw)
	if raw == "" {
		return ""
	}
	parts := strings.SplitN(raw, ",", 2)
	if index < len(parts) {
		return strings.TrimSpace(parts[index])
	}
	return ""
}

// ParseQTTClickParams 从 query string 解析点击参数
// 兼容多媒体参数名: QTT主参数名 + 千易别名 + 常见变体
// 媒体后台可能填错宏名(如 hash_oaid vs hash_oad)，这里做最大兼容
func ParseQTTClickParams(query url.Values) ClickParams {
	return ClickParams{
		CallbackURL: cleanMacro(query.Get("callback_url")),
		IMEI:        cleanMacro(query.Get("imei")),
		IMEIMD5: strings.ToUpper(cleanMacro(firstNonEmpty(
			query.Get("imei_md5"), query.Get("hash_imei"), query.Get("imeimd5")))),
		OAID: cleanMacro(firstNonEmpty(
			query.Get("oaid"), query.Get("oad"))),
		OAIDMD5: strings.ToUpper(cleanMacro(firstNonEmpty(
			query.Get("oaid_md5"), query.Get("hash_oad"), query.Get("hash_oaid"), query.Get("oaidmd5")))),
		IDFA: cleanMacro(query.Get("idfa")),
		IDFAMD5: strings.ToUpper(cleanMacro(firstNonEmpty(
			query.Get("idfa_md5"), query.Get("hash_idfa"), query.Get("idfamd5")))),
		IDFV:         cleanMacro(query.Get("idfv")),
		CAID:         parseCAID(query.Get("caid"), 0),
		CAID2:        firstNonEmpty(normalizeCAID(query.Get("caid2")), parseCAID(query.Get("caid"), 1)),
		AndroidIDMD5: strings.ToUpper(cleanMacro(firstNonEmpty(
			query.Get("android_id_md5"), query.Get("androidid"), query.Get("anid"), query.Get("android_id")))),
		OS:       cleanMacro(query.Get("os")),
		OSVer:    cleanMacro(firstNonEmpty(query.Get("os_ver"), query.Get("os_version"), query.Get("osv"))),
		IP:       cleanMacro(firstNonEmpty(query.Get("ip"), query.Get("client_ip"))),
		UA:       cleanMacro(firstNonEmpty(query.Get("ua"), query.Get("user_agent"), query.Get("useragent"))),
		Brand:    cleanMacro(firstNonEmpty(query.Get("brand"), query.Get("make"))),
		Model:    cleanMacro(query.Get("model")),
		Language: cleanMacro(query.Get("language")),
		TS:       cleanMacro(query.Get("ts")),
		SID:      cleanMacro(firstNonEmpty(query.Get("sid"), query.Get("request_id"), query.Get("req_id"))),
	}
}

// findRouteByFID 在路由配置中查找指定 fid 的路由
// 优先匹配 delivery_fid（管理后台生成的投放ID），回退到 fid（微博广告主ID）
func findRouteByFID(routes []config.RouteConfig, fid string) *config.RouteConfig {
	for i := range routes {
		// 优先匹配 delivery_fid
		if v, ok := routes[i].CustomerConfig["delivery_fid"]; ok && fmt.Sprint(v) == fid {
			return &routes[i]
		}
	}
	for i := range routes {
		// 回退匹配 fid
		if v, ok := routes[i].CustomerConfig["fid"]; ok && fmt.Sprint(v) == fid {
			return &routes[i]
		}
	}
	return nil
}

// generateClickID 生成点击唯一ID
func generateClickID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// getRoutePlanID 从路由配置的 CustomerConfig 中提取 plan_id
func getRoutePlanID(route *config.RouteConfig) int {
	if route == nil {
		return 0
	}
	v, ok := route.CustomerConfig["_plan_id"]
	if !ok {
		return 0
	}
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	}
	return 0
}

// getRouteMetadata 从路由配置中提取元数据 (plan_id, customer, product, channel)
func getRouteMetadata(route *config.RouteConfig) (planID int, customer, product, channel string) {
	planID = getRoutePlanID(route)
	if v, ok := route.CustomerConfig["_customer_name"]; ok {
		customer = fmt.Sprint(v)
	}
	if v, ok := route.CustomerConfig["_product_name"]; ok {
		product = fmt.Sprint(v)
	}
	if v, ok := route.CustomerConfig["_channel_name"]; ok {
		channel = fmt.Sprint(v)
	}
	return
}

// findRouteByPlanID 通过 plan_id 查找路由
func findRouteByPlanID(routes []config.RouteConfig, planID int) *config.RouteConfig {
	for i := range routes {
		if getRoutePlanID(&routes[i]) == planID && planID != 0 {
			return &routes[i]
		}
	}
	return nil
}

// NewClickHandler 创建点击处理器
func NewClickHandler(cfg *config.GatewayConfig, rdb *redislib.Client) *ClickHandler {
	return &ClickHandler{
		cfg:      cfg,
		redis:    rdb,
		client:   newFastHttpClient(3000), // 点击转发超时3秒
		exposure: NewExposureHandler(cfg.Exposure),
	}
}

// getCfg 在锁保护下返回当前配置指针。UpdateConfig 整体替换指针、不原地修改，
// 因此捕获一次后旧对象内容保持不可变，可安全跨多个语句使用。
func (h *ClickHandler) getCfg() *config.GatewayConfig {
	h.cfgMu.RLock()
	defer h.cfgMu.RUnlock()
	return h.cfg
}

// HandleQTTClick 处理趣头条点击请求
//
// 流程:
// 1. 解析 QTT 点击参数（device info, callback_url）
// 2. 从 Redis 查找 RTA req_id（用 OAIDMD5 或 IMEIMD5）
// 3. 生成 click_id，存储点击记录到 Redis（含 QTT callback_url）
// 4. 构建微博点击监测 URL，替换宏参数，设置 cb 为我们的回调地址
// 5. 转发点击到微博
// 6. 返回 200
func (h *ClickHandler) HandleQTTClick(fid string, params ClickParams, clientIP string, requestHost string) ([]byte, int) {
	start := time.Now()

	// 查找路由配置 (用快照副本, 避免与热加载并发竞争)
	route := findRouteByFID(h.getRoutes(), fid)
	if route == nil {
		log.Printf("[click] fid=%s ERR route not found", fid)
		return []byte(`{"error":"route not found"}`), 404
	}

	// 获取微博配置
	rtaID := fmt.Sprint(route.CustomerConfig["rta_id"])
	token := fmt.Sprint(route.CustomerConfig["token"])
	_ = token // token 仅用于 RTA 签名，点击监测不需要

	// 从 Redis 查找 RTA req_id
	// 优先用 OAIDMD5 查，未命中再用 IMEIMD5，最后用 IDFAMD5 (iOS设备)
	// 如果只传了设备原值没传 MD5，从原值计算 MD5 作为查找 key
	var reqID string
	var lookupKeys []string
	if params.OAIDMD5 != "" {
		lookupKeys = append(lookupKeys, params.OAIDMD5)
	} else if params.OAID != "" {
		lookupKeys = append(lookupKeys, fmt.Sprintf("%X", md5.Sum([]byte(params.OAID))))
	}
	if params.IMEIMD5 != "" {
		lookupKeys = append(lookupKeys, params.IMEIMD5)
	}
	if params.IDFAMD5 != "" {
		lookupKeys = append(lookupKeys, params.IDFAMD5)
	} else if params.IDFA != "" {
		lookupKeys = append(lookupKeys, fmt.Sprintf("%X", md5.Sum([]byte(params.IDFA))))
	}
	if params.CAID != "" {
		lookupKeys = append(lookupKeys, params.CAID)
	}
	var matchedDeviceKey string
	for _, deviceKey := range lookupKeys {
		if h.redis == nil || deviceKey == "" {
			continue
		}
		// 新格式：oaid:{deviceKey}
		mapping, err := h.redis.GetOaidMapping(deviceKey)
		if err == nil && mapping.ReqID != "" {
			reqID = mapping.ReqID
			matchedDeviceKey = deviceKey
			break
		}
		if err != nil && err.Error() != "redis: nil" {
			log.Printf("[click] fid=%s device=%s REDIS_ERR: %v", fid, deviceKey, err)
		} else if mapping != nil && mapping.ReqID == "" {
			log.Printf("[click] fid=%s device=%s REDIS_EMPTY", fid, deviceKey)
		}
		// 旧格式回退：rta:dev:{deliveryID}:{deviceKey}
		var deliveryID int
		fmt.Sscanf(fid, "%d", &deliveryID)
		if legacyReqID, err := h.redis.LookupLegacyReqID(deliveryID, deviceKey); err == nil && legacyReqID != "" {
			reqID = legacyReqID
			matchedDeviceKey = deviceKey
			log.Printf("[click] fid=%s device=%s legacy match req_id=%s", fid, deviceKey, reqID)
			break
		}
	}
	if matchedDeviceKey == "" && len(lookupKeys) > 0 {
		matchedDeviceKey = lookupKeys[0]
	}

	// Redis 未命中时，回退使用媒体点击 URL 中的 sid (request_id)
	// 千易等媒体会在点击 URL 中带 sid 参数，即 RTA request_id
	if reqID == "" && params.SID != "" {
		reqID = params.SID
		log.Printf("[click] fid=%s sid_fallback req_id=%s", fid, reqID)
	}

	// 生成 click_id 并存储点击记录
	clickID := generateClickID()
	record := &redislib.ClickRecord{
		ClickID:     clickID,
		QTTCallback: params.CallbackURL,
		WeiboFID:    fid,
		WeiboSID:    rtaID,
		DeviceID:    matchedDeviceKey,
		ReqID:       reqID,
		Timestamp:   start.Unix(),
	}
	if h.redis != nil {
		if err := h.redis.SetClickRecord(clickID, record); err != nil {
			log.Printf("[click] fid=%s ERR redis set click: %v", fid, err)
		}
	}

	// 异步写入 MySQL (兜底回调匹配, 保留3天)
	goAsync(func() {
		if d := db.Get(); d != nil {
			if err := db.InsertClick(db.ClickRecord{
				ClickID:     clickID,
				PlanID:      getRoutePlanID(route),
				CallbackURL: params.CallbackURL,
				DeviceID:    matchedDeviceKey,
				ReqID:       reqID,
				Matched:     reqID != "",
				WeiboStatus: 0,
				WeiboMs:     0,
				ClientIP:    clientIP,
			}); err != nil {
				log.Printf("[click] fid=%s click_id=%s ERR mysql: %v", fid, clickID, err)
			}
		}
	})

	// 根据客户类型构建点击监测 URL
	// 微博: fid 必须用微博广告单元ID（不能按路由找微信的），通过 fid 关联 RTA竞价
	// Gmob: 使用 Gmob 特有的点击上报接口, 参数不同
	cfg := h.getCfg()
	var clickURL string
	var customerPrefix string
	switch route.CustomerAdapter {
	case "youyou":
		clickURL = buildOCPXClickURL(route, reqID, clickID, params, clientIP, cfg, requestHost)
		customerPrefix = "OCPX"
	case "zhijie":
		clickURL = buildZhijieClickURL(route, reqID, clickID, params, clientIP, cfg, requestHost)
		customerPrefix = "ZHIJIE"
	default: // weibo 等
		weiboFID := fmt.Sprint(route.CustomerConfig["fid"])
		if weiboFID == "" || weiboFID == "<nil>" {
			weiboFID = fid // 回退到 delivery_fid
		}
		clickURL = buildWeiboClickURL(weiboFID, rtaID, reqID, clickID, params, clientIP, cfg, requestHost)
		customerPrefix = "WEIBO"
	}

	// 转发点击给客户（异步不阻塞响应，但需确认客户收到）
	goAsync(func() {
		resp, status, err := h.client.get(clickURL)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			log.Printf("[click] fid=%s click_id=%s %s ERR %v %dms", fid, clickID, customerPrefix, err, elapsed)
			admin.RecordClickByRoute(route.Name, false)
			return
		}
		log.Printf("[click] fid=%s click_id=%s %s %d %dms resp=%s", fid, clickID, customerPrefix, status, elapsed, string(resp[:min(len(resp), 200)]))
		admin.RecordClickByRoute(route.Name, status == 200)
	})

	log.Printf("[click] fid=%s click_id=%s device=%s req_id=%s %dms", fid, clickID, matchedDeviceKey, reqID, time.Since(start).Milliseconds())

	// 异步检查CTR并补发曝光
	if h.exposure != nil {
		goAsync(func() { h.exposure.CheckAndSupplement(*route, reqID, params, clientIP) })
	}

	// 即时返回 200（点击不需要等待微博响应）
	return []byte(`{"status":0}`), 200
}

// buildWeiboClickURL 构建微博点击监测 URL
//
// 微博点击监测 URL 模板:
// https://e.picself.cn/x/bhv?fid={fid}&a={adv_id}&mi=&si={rta_id}&uniq_id={req_id}
//   &os={os}&os_ver={os_ver}&ip={ip}&idfa_md5={idfa_md5}&caid={caid}
//   &imei_md5={imei_md5}&oaid_md5={oaid_md5}&android_id_md5={android_id_md5}
//   &ua={ua}&brand={brand}&language={language}&model={model}&ts={ts}
//   &cb={our_callback_url}
func buildWeiboClickURL(fid, rtaID, reqID, clickID string, params ClickParams, clientIP string, cfg *config.GatewayConfig, requestHost string) string {
	// 构建我们的回调地址（微博转化回调会调这个 URL）
	// 回调地址优先用请求域名自动适配，兜底用配置
	callbackBase := getCallbackBaseURL(cfg, requestHost)
	ourCallbackURL := fmt.Sprintf("%s/callback/weibo/%s", callbackBase, clickID)

	// 如果 QTT 没传 IP 或传了未展开的宏，用客户端 IP
	ip := params.IP
	if ip == "" {
		ip = clientIP
	}

	// 如果 QTT 没传 TS，用当前时间戳
	ts := params.TS
	if ts == "" {
		ts = fmt.Sprintf("%d", time.Now().UnixMilli())
	}

	// 构建微博点击 URL
	q := url.Values{}
	q.Set("fid", fid)
	q.Set("a", "84672") // 广告主ID(微博投放链接中的值)
	q.Set("mi", "") // 留空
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
		q.Set("caid", convertQTTCAIDToWeibo(params.CAID))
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
	// 关键：设置转化回调地址为我们自己的端点
	q.Set("cb", ourCallbackURL)

	return fmt.Sprintf("https://e.picself.cn/x/bhv?%s", q.Encode())
}

// buildGmobClickURL 构建 Gmob 点击上报 URL
//
// Gmob 点击上报接口:
// https://ocpx.mktad.cn/ocpx/router/V100/monitor/media?reportType=6&dispatchCenterId=61633
//   &os={os}&imeiMd5={imeiMd5}&ip={ip}&oaid={oaid}&callbackUrl={our_callback_url}
//   &imei={imei}&oaidMd5={oaidMd5}&idfa={idfa}&idfaMd5={idfaMd5}&ua={ua}&caid={caid}
func buildOCPXClickURL(route *config.RouteConfig, reqID, clickID string, params ClickParams, clientIP string, cfg *config.GatewayConfig, requestHost string) string {
	// 构建我们的回调地址 (优优转化回调会调这个 URL)
	callbackBase := getCallbackBaseURL(cfg, requestHost)
	ourCallbackURL := fmt.Sprintf("%s/callback/%s/%s", callbackBase, route.CustomerAdapter, clickID)

	// 从路由配置获取 dispatchCenterId
	dispatchID := fmt.Sprint(route.CustomerConfig["dispatch_id"])
	if dispatchID == "" || dispatchID == "<nil>" {
		dispatchID = "61633"
	}

	// IP
	ip := params.IP
	if ip == "" {
		ip = clientIP
	}

	// OCPX 文档: os 参数 1=安卓 2=IOS
	// QTT 传 0=Android, 1=iOS; OCPX 需要 1/2
	osVal := params.OS
	switch osVal {
	case "0", "android", "":
		osVal = "1"
	case "1", "ios":
		osVal = "2"
	default:
		osVal = "1"
	}

	// 构建点击 URL (OCPX 公共服务平台协议)
	q := url.Values{}
	q.Set("reportType", "6")
	q.Set("dispatchCenterId", dispatchID)
	q.Set("os", osVal)
	q.Set("ip", ip)
	q.Set("callbackUrl", ourCallbackURL)
	// OCPX 文档要求 md5 值转小写，与优优 RTA 请求侧 (youyou.go ToLower) 保持一致
	if params.OAIDMD5 != "" {
		q.Set("oaidMd5", strings.ToLower(params.OAIDMD5))
	}
	if params.OAID != "" {
		q.Set("oaid", params.OAID)
	}
	if params.IMEIMD5 != "" {
		q.Set("imeiMd5", strings.ToLower(params.IMEIMD5))
	}
	if params.IMEI != "" {
		q.Set("imei", params.IMEI)
	}
	if params.IDFAMD5 != "" {
		q.Set("idfaMd5", strings.ToLower(params.IDFAMD5))
	}
	if params.IDFA != "" {
		q.Set("idfa", params.IDFA)
	}
	if params.UA != "" {
		q.Set("ua", params.UA)
	}
	if params.CAID != "" {
		q.Set("caid", params.CAID)
	}

	clickBase := "https://ocpx.mktad.cn/ocpx/router/V100/monitor/media"
	return fmt.Sprintf("%s?%s", clickBase, q.Encode())
}

// buildZhijieClickURL 构建智节点击上报 URL
//
// 智节点击上报接口 (广告主提供):
// https://zdex.izjie.cn/cpa/click?ckey=...&clickid=...&os=...&osv=...&ip=...&ua=...
//   &brand=...&model=...&idfa=...&idfa_md5=...&caid=...&caid2=...&cb=...&idfv=...&rta_req_id=...
//
// 参数名与文档截图不同, 以广告主实际提供的链接为准:
//   ckey (非key), clickid (非click_id), cb (非callback), rta_req_id (非rtb_param_id)
//   os 为小写字符串 "android"/"ios"
//   cb 为我们转化回调地址, 智节会调用此地址回传转化事件
//   rta_req_id 为 RTA request_id, 文档要求必传
func buildZhijieClickURL(route *config.RouteConfig, reqID, clickID string, params ClickParams, clientIP string, cfg *config.GatewayConfig, requestHost string) string {
	callbackBase := getCallbackBaseURL(cfg, requestHost)
	ourCallbackURL := fmt.Sprintf("%s/callback/zhijie/%s", callbackBase, clickID)

	ckey := fmt.Sprint(route.CustomerConfig["ckey"])

	ip := params.IP
	if ip == "" {
		ip = clientIP
	}

	// 智节点击 os 参数为小写字符串
	osVal := "android"
	switch params.OS {
	case "1", "ios":
		osVal = "ios"
	}

	q := url.Values{}
	q.Set("ckey", ckey)
	q.Set("clickid", clickID)
	q.Set("os", osVal)
	q.Set("osv", params.OSVer)
	q.Set("ip", ip)
	q.Set("ua", params.UA)
	q.Set("brand", params.Brand)
	q.Set("model", params.Model)
	// iOS 设备标识
	if params.IDFA != "" {
		q.Set("idfa", params.IDFA)
	}
	if params.IDFAMD5 != "" {
		q.Set("idfa_md5", strings.ToLower(params.IDFAMD5))
	}
	if params.IDFV != "" {
		q.Set("idfv", params.IDFV)
	}
	if params.CAID != "" {
		q.Set("caid", params.CAID)
	}
	if params.CAID2 != "" {
		q.Set("caid2", params.CAID2)
	}
	// Android 设备标识
	if params.OAID != "" {
		q.Set("oaid", params.OAID)
	}
	if params.OAIDMD5 != "" {
		q.Set("oaid_md5", strings.ToLower(params.OAIDMD5))
	}
	if params.IMEI != "" {
		q.Set("imei", params.IMEI)
	}
	if params.IMEIMD5 != "" {
		q.Set("imei_md5", strings.ToLower(params.IMEIMD5))
	}
	if params.AndroidIDMD5 != "" {
		q.Set("anid", params.AndroidIDMD5)
	}
	// 回调地址
	q.Set("cb", ourCallbackURL)
	// RTA request_id
	if reqID != "" {
		q.Set("rta_req_id", reqID)
	}

	clickBase := "https://zdex.izjie.cn/cpa/click"
	return fmt.Sprintf("%s?%s", clickBase, q.Encode())
}

// getCallbackBaseURL 从配置获取回调基础URL
// getCallbackBaseURL 获取回调基础URL
// 优先级：请求域名自动适配 > 路由配置 callback_base_url > 环境变量 > 默认值
func getCallbackBaseURL(cfg *config.GatewayConfig, requestHost string) string {
	// 优先用请求域名自动适配（支持多域名，用哪个域名进来就回哪个域名）
	if requestHost != "" {
		return "https://" + requestHost
	}
	// 兜底：从路由配置中读取 callback_base_url
	if cfg != nil {
		for _, r := range cfg.Routes {
			if v, ok := r.CustomerConfig["callback_base_url"]; ok {
				if s := fmt.Sprint(v); s != "" && s != "<nil>" {
					return s
				}
			}
		}
	}
	// 环境变量配置兜底
	if env := os.Getenv("CALLBACK_BASE_URL"); env != "" {
		return env
	}
	// 最终默认值（生产环境必须配置为实际域名）
	return "http://127.0.0.1:8080"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// convertQTTCAIDToWeibo converts QTT CAID_INFO JSON to Weibo's ver_caid,ver_caid format.
// QTT sends URL-encoded JSON: [{"version":"20230330","caid":"912..."},{"version":"20220111","caid":"e33..."}]
// Weibo expects: 20230330_912...,20220111_e33... (comma-separated, version_caid pairs)
// If the input is not valid JSON, returns it as-is (might already be in Weibo format or plain CAID).
func convertQTTCAIDToWeibo(caidStr string) string {
	if caidStr == "" {
		return ""
	}
	var entries []struct {
		Version string `json:"version"`
		CAID    string `json:"caid"`
	}
	if err := json.Unmarshal([]byte(caidStr), &entries); err != nil {
		// Not JSON, return as-is
		return caidStr
	}
	var parts []string
	for _, e := range entries {
		if e.Version != "" && e.CAID != "" {
			parts = append(parts, e.Version+"_"+e.CAID)
		}
	}
	if len(parts) == 0 {
		return caidStr
	}
	return strings.Join(parts, ",")
}

