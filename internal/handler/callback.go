package handler

import (
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rta-gateway/internal/admin"
	"rta-gateway/internal/adapter/customer"
	"rta-gateway/internal/config"
	"rta-gateway/internal/convert"
	"rta-gateway/internal/db"
)

// HandleWeiboCallback 处理微博转化回调
//
// 三级回调匹配链路:
// ① Redis GET click:{click_id} → 命中 (24h内, ~95%)
// ② Redis miss → MySQL conversions SELECT → 命中(二次转化, 有 callback_url)
// ③ MySQL miss → MySQL clicks_当天 SELECT → 命中(首次转化, 3天内)
// ④ 全 miss → 返回 ok (避免微博重试)
func (h *ClickHandler) HandleWeiboCallback(clickID string, query url.Values) ([]byte, int) {
	start := time.Now()

	// ① Redis 查找点击记录
	var qttCallback, weiboFID, deviceID, reqID string
	var timestamp int64
	var route *config.RouteConfig
	var planID int
	var custName, prodName, chName string
	redisHit := false

	if h.redis != nil {
		if record, err := h.redis.GetClickRecord(clickID); err == nil {
			qttCallback = record.QTTCallback
			weiboFID = record.WeiboFID
			deviceID = record.DeviceID
			reqID = record.ReqID
			timestamp = record.Timestamp
			route = findRouteByFID(h.getRoutes(), record.WeiboFID)
			redisHit = true
		}
	}

	// ② Redis miss → 查 MySQL conversions (二次转化, 永久保存的 callback_url)
	if !redisHit && db.Get() != nil {
		if cbURL, err := db.FindConversionByClickID(clickID); err == nil && cbURL != "" {
			qttCallback = cbURL
			// plan_id 从 clicks 表补充
			if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
				planID = cr.PlanID
				deviceID = cr.DeviceID
				reqID = cr.ReqID
				timestamp = start.Unix()
				route = findRouteByPlanID(h.getRoutes(), planID)
			}
			log.Printf("[callback] click_id=%s MySQL conversions hit (二次转化)", clickID)
		}
	}

	// ③ MySQL conversions miss → 查 clicks_当天 (首次转化, 3天内)
	if qttCallback == "" && db.Get() != nil {
		if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
			qttCallback = cr.CallbackURL
			planID = cr.PlanID
			deviceID = cr.DeviceID
			reqID = cr.ReqID
			timestamp = start.Unix()
			route = findRouteByPlanID(h.getRoutes(), planID)
			log.Printf("[callback] click_id=%s MySQL clicks hit (首次转化, plan=%d)", clickID, planID)
		}
	}

	// ④ 全 miss → 返回 ok
	if qttCallback == "" {
		log.Printf("[callback] click_id=%s record not found (Redis+MySQL miss)", clickID)
		return []byte(`{"code":10000,"msg":"ok"}`), 200
	}

	// ② 解析微博回调参数
	actionTypeStr := query.Get("action_type")
	costPriceStr := query.Get("cost_price")
	actionType := 1
	if actionTypeStr != "" {
		if v, err := strconv.Atoi(actionTypeStr); err == nil {
			actionType = v
		}
	}

	// ③ 映射 action_type → op2
	op2, ok := convert.WeiboToQTTAction(actionType)
	if !ok {
		log.Printf("[callback] click_id=%s WARN unknown action_type=%d, skipping", clickID, actionType)
		return []byte(`{"code":10000,"msg":"ok"}`), 200
	}

	// ④ 转换金额 元→分
	amt := 0
	if costPriceStr != "" {
		if v, err := strconv.ParseFloat(costPriceStr, 64); err == nil {
			amt = convert.YuanToFen(v)
		}
	}

	// 路由元数据
	routeName := weiboFID
	if route != nil {
		routeName = route.Name
		planID, custName, prodName, chName = getRouteMetadata(route)
	}

	// ⑤ 构建趣头条回调 URL 并转发
	qttCallbackURL := convert.FormatQTTCallbackURL(qttCallback, op2, amt)

	// 异步转发到趣头条（不阻塞微博回调响应）
	goAsync(func() {
		resp, status, err := h.client.get(qttCallbackURL)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			log.Printf("[callback] click_id=%s QTT ERR %v %dms url=%s", clickID, err, elapsed, qttCallbackURL)
			admin.RecordCallbackByRoute(routeName, fmt.Sprintf("%d", actionType), false)
		} else {
			log.Printf("[callback] click_id=%s QTT %d %dms action_type=%d→op2=%d amt=%d resp=%s",
				clickID, status, elapsed, actionType, op2, amt, string(resp[:min(len(resp), 200)]))
			admin.RecordCallbackByRoute(routeName, fmt.Sprintf("%d", actionType), status == 200)
		}

		// 异步写入 MySQL conversions 表 (永久保存, 含 callback_url, 供后续二次转化)
		if d := db.Get(); d != nil {
			convErr := db.InsertConversion(db.ConversionRecord{
				ClickID:     clickID,
				CallbackURL: qttCallback,
				PlanID:      planID,
				Customer:    custName,
				Product:     prodName,
				Channel:     chName,
				ActionType:  actionType,
				Op2:         op2,
				CostPrice:   float64(amt) / 100.0,
				QTTStatus:   status,
				QTTResponse: string(resp),
				ClickTime:   time.Unix(timestamp, 0),
			})
			if convErr != nil {
				log.Printf("[callback] click_id=%s ERR mysql conversion: %v", clickID, convErr)
			}
		}
	})

	log.Printf("[callback] click_id=%s device=%s action_type=%d→op2=%d amt=%d %dms redis=%v",
		clickID, deviceID, actionType, op2, amt, time.Since(start).Milliseconds(), redisHit)
	_ = reqID

	// ⑥ 返回微博要求的响应格式
	return []byte(`{"code":10000,"msg":"ok"}`), 200
}

// HandleWeiboCallbackRaw 处理原始路径格式的微博回调
// 支持从路径中提取 click_id: /callback/weibo/{click_id}
func (h *ClickHandler) HandleWeiboCallbackRaw(path string, query url.Values) ([]byte, int) {
	// 路径格式: /callback/weibo/{click_id}
	parts := splitPath(path)
	if len(parts) < 3 || parts[0] != "callback" || parts[1] != "weibo" {
		return []byte(fmt.Sprintf(`{"code":400,"msg":"bad path: %s"}`, path)), 400
	}
	clickID := parts[2]
	return h.HandleWeiboCallback(clickID, query)
}

// HandleOCPXCallback 处理优优(OCPX平台) 转化回调
//
// 优优会调用我们设置在 callbackUrl 参数中的地址，格式如:
//   GET /callback/youyou/{click_id}?transformType=1
//
// OCPX 转化类型: 1=激活, 2=新登, 3=唤醒, 4=次日回访, 5=下单, 6=购买, 7=首唤, 8=首购
func (h *ClickHandler) HandleOCPXCallback(clickID string, query url.Values) ([]byte, int) {
	start := time.Now()

	// ① 查找点击记录 (复用微博的三级匹配链路)
	var qttCallback string
	var planID int
	var custName, prodName, chName string
	var timestamp int64
	var route *config.RouteConfig
	found := false

	if h.redis != nil {
		if record, err := h.redis.GetClickRecord(clickID); err == nil {
			qttCallback = record.QTTCallback
			route = findRouteByFID(h.getRoutes(), record.WeiboFID)
			timestamp = record.Timestamp
			found = true
		}
	}

	if !found && db.Get() != nil {
		if cbURL, err := db.FindConversionByClickID(clickID); err == nil && cbURL != "" {
			qttCallback = cbURL
			if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
				planID = cr.PlanID
				timestamp = time.Now().Unix()
				route = findRouteByPlanID(h.getRoutes(), planID)
			}
			found = true
		}
	}
	if !found && db.Get() != nil {
		if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
			qttCallback = cr.CallbackURL
			planID = cr.PlanID
			timestamp = time.Now().Unix()
			route = findRouteByPlanID(h.getRoutes(), planID)
			found = true
		}
	}

	if qttCallback == "" {
		log.Printf("[callback-ocpx] click_id=%s record not found", clickID)
		return []byte(`{"status":200,"message":"OK"}`), 200
	}

	// ② 解析 OCPX 回调参数 (transformType, 兼容旧 CONVERSION_EVENT)
	eventStr := query.Get("transformType")
	if eventStr == "" {
		eventStr = query.Get("CONVERSION_EVENT")
	}

	// OCPX 默认事件为激活(1)
	eventType := 1
	if eventStr != "" {
		if v, err := strconv.Atoi(eventStr); err == nil {
			eventType = v
		}
	}

	// ③ 映射 OCPX 事件 → QTT op2
	op2, ok := customer.YouYouToQTTAction(eventType)
	if !ok {
		log.Printf("[callback-ocpx] click_id=%s WARN unknown event=%d, skipping", clickID, eventType)
		return []byte(`{"status":200,"message":"OK"}`), 200
	}

	// ④ 付费金额 (OCPX 文档无此参数, 默认0)
	amt := 0

	// 路由元数据
	routeName := clickID
	if route != nil {
		routeName = route.Name
		planID, custName, prodName, chName = getRouteMetadata(route)
	}

	// ⑤ 构建 QTT 回调 URL 并转发
	qttCallbackURL := convert.FormatQTTCallbackURL(qttCallback, op2, amt)

	// 异步转发到 QTT
	goAsync(func() {
		resp, status, err := h.client.get(qttCallbackURL)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			log.Printf("[callback-ocpx] click_id=%s QTT ERR %v %dms", clickID, err, elapsed)
			admin.RecordCallbackByRoute(routeName, fmt.Sprintf("%d", eventType), false)
		} else {
			log.Printf("[callback-ocpx] click_id=%s QTT %d %dms event=%d→op2=%d amt=%d resp=%s",
				clickID, status, elapsed, eventType, op2, amt, string(resp[:min(len(resp), 200)]))
			admin.RecordCallbackByRoute(routeName, fmt.Sprintf("%d", eventType), status == 200)
		}

		// 异步写入 MySQL conversions 表
		if d := db.Get(); d != nil {
			db.InsertConversion(db.ConversionRecord{
				ClickID:     clickID,
				CallbackURL: qttCallback,
				PlanID:      planID,
				Customer:    custName,
				Product:     prodName,
				Channel:     chName,
				ActionType:  eventType,
				Op2:         op2,
				CostPrice:   float64(amt) / 100.0,
				QTTStatus:   status,
				QTTResponse: string(resp),
				ClickTime:   time.Unix(timestamp, 0),
			})
		}
	})

	log.Printf("[callback-ocpx] click_id=%s event=%d→op2=%d amt=%d %dms",
		clickID, eventType, op2, amt, time.Since(start).Milliseconds())

	// ⑥ 返回 OCPX 要求的响应格式
	return []byte(`{"code":0,"message":"OK"}`), 200
}

// HandleOCPXCallbackRaw 处理原始路径格式的优优回调
// 支持从路径中提取 click_id: /callback/youyou/{click_id}
func (h *ClickHandler) HandleOCPXCallbackRaw(path string, query url.Values) ([]byte, int) {
	parts := splitPath(path)
	if len(parts) < 3 || parts[0] != "callback" || parts[1] != "youyou" {
		return []byte(fmt.Sprintf(`{"status":400,"message":"bad path: %s"}`, path)), 400
	}
	clickID := parts[2]
	return h.HandleOCPXCallback(clickID, query)
}

// HandleZhijieCallback 处理智节转化回调
//
// 智节会调用我们设置在 callback 参数中的地址，格式如:
//   GET /callback/zhijie/{click_id}?conv_action=eventid_activate&pay_amount=15
//
// conv_action 值 (Android: eventid_xxx, iOS: ios_xxx):
//   eventid_activate/ios_activate=激活, eventid_register/ios_register=注册,
//   eventid_buy/ios_buy=购买(付费), eventid_next_day_retention/ios_next_day_retention=次日留存,
//   eventid_3days_retention/ios_3days_retention=3日留存, eventid_7days_retention/ios_7days_retention=7日留存
//
// pay_amount 单位为元, 需转换为分
func (h *ClickHandler) HandleZhijieCallback(clickID string, query url.Values) ([]byte, int) {
	start := time.Now()

	// ① 查找点击记录 (复用三级匹配链路)
	var qttCallback string
	var planID int
	var custName, prodName, chName string
	var timestamp int64
	var route *config.RouteConfig
	found := false

	if h.redis != nil {
		if record, err := h.redis.GetClickRecord(clickID); err == nil {
			qttCallback = record.QTTCallback
			route = findRouteByFID(h.getRoutes(), record.WeiboFID)
			timestamp = record.Timestamp
			found = true
		}
	}
	if !found && db.Get() != nil {
		if cbURL, err := db.FindConversionByClickID(clickID); err == nil && cbURL != "" {
			qttCallback = cbURL
			if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
				planID = cr.PlanID
				timestamp = time.Now().Unix()
				route = findRouteByPlanID(h.getRoutes(), planID)
			}
			found = true
		}
	}
	if !found && db.Get() != nil {
		if cr, err := db.FindClickByID(clickID); err == nil && cr != nil {
			qttCallback = cr.CallbackURL
			planID = cr.PlanID
			timestamp = time.Now().Unix()
			route = findRouteByPlanID(h.getRoutes(), planID)
			found = true
		}
	}

	if qttCallback == "" {
		log.Printf("[callback-zhijie] click_id=%s record not found", clickID)
		return []byte(`{"code":0,"message":"OK"}`), 200
	}

	// ② 解析智节回调参数
	convAction := query.Get("conv_action")

	// ③ 映射 conv_action → QTT op2
	op2, ok := customer.ZhijieToQTTAction(convAction)
	if !ok {
		log.Printf("[callback-zhijie] click_id=%s WARN unknown conv_action=%s, skipping", clickID, convAction)
		return []byte(`{"code":0,"message":"OK"}`), 200
	}

	// ④ 付费金额 (智节 pay_amount 单位为元, 转换为分)
	amt := 0
	payAmountStr := query.Get("pay_amount")
	if payAmountStr != "" {
		if v, err := strconv.ParseFloat(payAmountStr, 64); err == nil {
			amt = convert.YuanToFen(v)
		}
	}

	// 路由元数据
	routeName := clickID
	if route != nil {
		routeName = route.Name
		planID, custName, prodName, chName = getRouteMetadata(route)
	}

	// ⑤ 构建 QTT 回调 URL 并转发
	qttCallbackURL := convert.FormatQTTCallbackURL(qttCallback, op2, amt)

	// 异步转发到 QTT
	goAsync(func() {
		resp, status, err := h.client.get(qttCallbackURL)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			log.Printf("[callback-zhijie] click_id=%s QTT ERR %v %dms", clickID, err, elapsed)
			admin.RecordCallbackByRoute(routeName, convAction, false)
		} else {
			log.Printf("[callback-zhijie] click_id=%s QTT %d %dms action=%s→op2=%d amt=%d resp=%s",
				clickID, status, elapsed, convAction, op2, amt, string(resp[:min(len(resp), 200)]))
			admin.RecordCallbackByRoute(routeName, convAction, status == 200)
		}

		// 异步写入 MySQL conversions 表
		if d := db.Get(); d != nil {
			db.InsertConversion(db.ConversionRecord{
				ClickID:     clickID,
				CallbackURL: qttCallback,
				PlanID:      planID,
				Customer:    custName,
				Product:     prodName,
				Channel:     chName,
				Op2:         op2,
				CostPrice:   float64(amt) / 100.0,
				QTTStatus:   status,
				QTTResponse: string(resp),
				ClickTime:   time.Unix(timestamp, 0),
			})
		}
	})

	log.Printf("[callback-zhijie] click_id=%s action=%s→op2=%d amt=%d %dms",
		clickID, convAction, op2, amt, time.Since(start).Milliseconds())

	return []byte(`{"code":0,"message":"OK"}`), 200
}

// HandleZhijieCallbackRaw 处理原始路径格式的智节回调
// 支持从路径中提取 click_id: /callback/zhijie/{click_id}
func (h *ClickHandler) HandleZhijieCallbackRaw(path string, query url.Values) ([]byte, int) {
	parts := splitPath(path)
	if len(parts) < 3 || parts[0] != "callback" || parts[1] != "zhijie" {
		return []byte(fmt.Sprintf(`{"code":400,"message":"bad path: %s"}`, path)), 400
	}
	clickID := parts[2]
	return h.HandleZhijieCallback(clickID, query)
}

// getRouteCustomerProductChannel 从路由提取客户/产品/媒体信息
func getRouteCustomerProductChannel(route *config.RouteConfig) (string, string, string) {
	var customer, product, channel string
	if v, ok := route.CustomerConfig["_customer_name"]; ok {
		customer = fmt.Sprint(v)
	}
	if v, ok := route.CustomerConfig["_product_name"]; ok {
		product = fmt.Sprint(v)
	}
	if v, ok := route.CustomerConfig["_channel_name"]; ok {
		channel = fmt.Sprint(v)
	}
	return customer, product, channel
}

// splitPath 将 URL 路径拆分为部分（去除前导/和空段）
func splitPath(path string) []string {
	return strings.Split(strings.Trim(path, "/"), "/")
}
