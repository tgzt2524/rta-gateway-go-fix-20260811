package admin

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
	"context"

	"rta-gateway/internal/config"
	"rta-gateway/internal/db"
)

// ToolHandler 工具执行函数签名
type ToolHandler func(args map[string]interface{}) (interface{}, error)

// ToolRegistry 工具注册表
type ToolRegistry struct {
	tools map[string]ToolHandler
	defs  []ToolDef
}

// NewToolRegistry 创建工具注册表
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]ToolHandler),
	}
}

// Register 注册一个工具
func (r *ToolRegistry) Register(name, description string, params json.RawMessage, handler ToolHandler) {
	r.tools[name] = handler
	r.defs = append(r.defs, ToolDef{
		Type: "function",
		Function: ToolFunc{
			Name:        name,
			Description: description,
			Parameters:  params,
		},
	})
}

// GetDefs 获取工具定义列表 (传给通义千问)
func (r *ToolRegistry) GetDefs() []ToolDef {
	return r.defs
}

// Execute 执行工具
func (r *ToolRegistry) Execute(name string, args map[string]interface{}) (interface{}, error) {
	handler, ok := r.tools[name]
	if !ok {
		return nil, fmt.Errorf("未知工具: %s", name)
	}
	return handler(args)
}

// RegisterTools 注册所有工具
func RegisterTools(registry *ToolRegistry, cfg *config.GatewayConfig, ragEngine *RAGEngine) {
	// 1. query_stats — 查询统计数据
	registry.Register("query_stats", "查询RTA统计数据（竞价率、点击量、转化率等）。可按路由名称和日期范围筛选。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"route_name": {"type": "string", "description": "路由名称，如'微博'、'优优'、'智节'。不传则查所有路由汇总"},
				"date": {"type": "string", "description": "日期，格式 YYYY-MM-DD，默认今天"},
				"metric": {"type": "string", "description": "指定指标：bid_rate/clicks/callbacks/timeout_rate。不传则返回全部"}
			}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQueryStats(args)
		})

	// 2. query_clicks — 查询点击明细
	registry.Register("query_clicks", "查询点击明细记录。可按路由名称、日期筛选。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"route_name": {"type": "string", "description": "路由名称"},
				"date": {"type": "string", "description": "日期 YYYY-MM-DD，默认今天"},
				"limit": {"type": "integer", "description": "返回条数，默认20，最大100"}
			}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQueryClicks(args)
		})

	// 3. query_conversions — 查询转化明细
	registry.Register("query_conversions", "查询转化回调记录。可按路由名称、日期、转化类型筛选。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"route_name": {"type": "string", "description": "路由名称"},
				"date": {"type": "string", "description": "日期 YYYY-MM-DD，默认今天"},
				"action_type": {"type": "string", "description": "转化类型：激活/注册/付费/次留等"},
				"limit": {"type": "integer", "description": "返回条数，默认20"}
			}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQueryConversions(args)
		})

	// 4. query_routes — 查询路由配置
	registry.Register("query_routes", "查询所有投放路由配置（广告主、产品、媒体、投放计划信息）。",
		json.RawMessage(`{
			"type": "object",
			"properties": {}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQueryRoutes()
		})

	// 5. query_system_status — 查询系统状态
	registry.Register("query_system_status", "查询系统运行状态：Redis、MySQL、磁盘、Goroutine数量、内存等。",
		json.RawMessage(`{
			"type": "object",
			"properties": {}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQuerySystemStatus(cfg)
		})

	// 6. query_error_logs — 查询错误日志
	registry.Register("query_error_logs", "查询最近的错误日志。可按关键词筛选。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"keyword": {"type": "string", "description": "关键词筛选"},
				"limit": {"type": "integer", "description": "返回条数，默认20"}
			}
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolQueryErrorLogs(args)
		})

	// 7. search_knowledge — RAG 知识库检索
	registry.Register("search_knowledge", "搜索知识库文档（运维手册、对接文档等），返回相关文档片段。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"query": {"type": "string", "description": "搜索关键词或问题"}
			},
			"required": ["query"]
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolSearchKnowledge(args, ragEngine)
		})

	// 8. diagnose_route — 全链路诊断
	registry.Register("diagnose_route", "对指定路由做全链路诊断：检查路由配置、RTA请求、竞价、超时、点击、转化回调、错误日志，并给出诊断结论。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"route_name": {"type": "string", "description": "路由/投放计划名称，如'智节'、'优优'、'微博'、'趣头条-微博'等"},
				"date": {"type": "string", "description": "诊断日期，格式 YYYY-MM-DD，默认今天"}
			},
			"required": ["route_name"]
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolDiagnoseRoute(args)
		})

	// 9. create_delivery_config — 创建投放配置
	registry.Register("create_delivery_config", "创建完整的投放配置（广告主→产品→投放计划）。需要收集广告主信息、产品参数（token/secret等）、投放计划参数。如果缺少必要参数会返回需要哪些参数。",
		json.RawMessage(`{
			"type": "object",
			"properties": {
				"customer_name": {"type": "string", "description": "广告主名称，如'智节'、'优优'、'微博'"},
				"adapter": {"type": "string", "description": "适配器名称：weibo(微博)/youyou(优优)/zhijie(智节)"},
				"customer_url": {"type": "string", "description": "广告主RTA接口地址（含query参数）"},
				"product_name": {"type": "string", "description": "产品名称，如'大众点评'、'多闪安卓'"},
				"product_config": {"type": "object", "description": "产品配置JSON。微博需要: rta_id, token, fid, callback_base_url。优优需要: channel, token, rta_id_list, dispatch_id, callback_base_url。智节需要: ckey, secret_key, callback_base_url"},
				"plan_name": {"type": "string", "description": "投放计划名称，如'QTT-智节-大众点评'"},
				"channel_name": {"type": "string", "description": "媒体名称，如'QTT(趣头条)'、'千易'、'荣耀'"},
				"delivery_fid": {"type": "string", "description": "媒体后台投放计划ID/FID"},
				"timeout_ms": {"type": "integer", "description": "RTA超时时间(ms)，默认120"}
			},
			"required": ["customer_name", "adapter", "product_name", "plan_name", "channel_name"]
		}`),
		func(args map[string]interface{}) (interface{}, error) {
			return toolCreateDeliveryConfig(args)
		})
}

// ===== 工具实现 =====

func toolQueryStats(args map[string]interface{}) (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	date := getStringArg(args, "date", time.Now().Format("2006-01-02"))
	routeName := getStringArg(args, "route_name", "")

	where := "WHERE DATE(minute_time) = ?"
	params := []interface{}{date}

	if routeName != "" {
		// 通过 plan_id 关联 delivery_plans 查 route name
		where += " AND plan_id IN (SELECT id FROM delivery_plans WHERE name LIKE ?)"
		params = append(params, "%"+routeName+"%")
	}

	query := fmt.Sprintf(`
		SELECT 
			COALESCE(SUM(rta_requests), 0) as rta_requests,
			COALESCE(SUM(bid_yes), 0) as bid_yes,
			COALESCE(SUM(bid_no), 0) as bid_no,
			COALESCE(SUM(timeouts), 0) as timeouts,
			COALESCE(SUM(clicks), 0) as clicks,
			COALESCE(SUM(click_ok), 0) as click_ok,
			COALESCE(SUM(callbacks), 0) as callbacks,
			COALESCE(SUM(callback_ok), 0) as callback_ok,
			COALESCE(SUM(supplement_pv), 0) as supplement_pv
		FROM stats_minute %s`, where)

	var rtaReqs, bidYes, bidNo, timeouts, clicks, clickOk, callbacks, callbackOk, supplementPV int
	err := d.QueryRow(query, params...).Scan(&rtaReqs, &bidYes, &bidNo, &timeouts, &clicks, &clickOk, &callbacks, &callbackOk, &supplementPV)
	if err != nil {
		return nil, fmt.Errorf("查询统计失败: %w", err)
	}

	bidRate := 0.0
	if rtaReqs > 0 {
		bidRate = float64(bidYes) / float64(rtaReqs) * 100
	}
	timeoutRate := 0.0
	if rtaReqs > 0 {
		timeoutRate = float64(timeouts) / float64(rtaReqs) * 100
	}
	convRate := 0.0
	if clicks > 0 {
		convRate = float64(callbacks) / float64(clicks) * 100
	}

	return map[string]interface{}{
		"date":          date,
		"route_name":    ifEmpty(routeName, "全部"),
		"rta_requests":  rtaReqs,
		"bid_yes":       bidYes,
		"bid_no":        bidNo,
		"bid_rate":      fmt.Sprintf("%.1f%%", bidRate),
		"timeout_rate":  fmt.Sprintf("%.1f%%", timeoutRate),
		"clicks":        clicks,
		"click_ok":      clickOk,
		"callbacks":     callbacks,
		"callback_ok":   callbackOk,
		"conv_rate":     fmt.Sprintf("%.1f%%", convRate),
		"supplement_pv": supplementPV,
	}, nil
}

func toolQueryClicks(args map[string]interface{}) (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	date := getStringArg(args, "date", time.Now().Format("2006-01-02"))
	routeName := getStringArg(args, "route_name", "")
	limit := getIntArg(args, "limit", 20)
	if limit > 100 {
		limit = 100
	}

	tableName := db.GetClicksTableName(date)
	where := "WHERE 1=1"
	params := []interface{}{}

	if routeName != "" {
		where += " AND plan_id IN (SELECT id FROM delivery_plans WHERE name LIKE ?)"
		params = append(params, "%"+routeName+"%")
	}

	query := fmt.Sprintf(`
		SELECT click_id, plan_id, matched, weibo_status, client_ip, created_at
		FROM %s %s
		ORDER BY created_at DESC
		LIMIT ?`, tableName, where)
	params = append(params, limit)

	rows, err := d.Query(query, params...)
	if err != nil {
		return nil, fmt.Errorf("查询点击失败: %w", err)
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var clickID, status, ip string
		var planID int
		var matched bool
		var createdAt time.Time
		if err := rows.Scan(&clickID, &planID, &matched, &status, &ip, &createdAt); err != nil {
			continue
		}
		results = append(results, map[string]interface{}{
			"click_id":      clickID,
			"plan_id":       planID,
			"matched":       matched,
			"status":        status,
			"client_ip":     ip,
			"created_at":    createdAt.Format("15:04:05"),
		})
	}

	return map[string]interface{}{
		"date":   date,
		"total":  len(results),
		"clicks": results,
	}, nil
}

func toolQueryConversions(args map[string]interface{}) (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	date := getStringArg(args, "date", time.Now().Format("2006-01-02"))
	routeName := getStringArg(args, "route_name", "")
	actionType := getStringArg(args, "action_type", "")
	limit := getIntArg(args, "limit", 20)
	if limit > 100 {
		limit = 100
	}

	where := "WHERE DATE(created_at) = ?"
	params := []interface{}{date}

	if routeName != "" {
		where += " AND plan_id IN (SELECT id FROM delivery_plans WHERE name LIKE ?)"
		params = append(params, "%"+routeName+"%")
	}
	if actionType != "" {
		where += " AND action_type LIKE ?"
		params = append(params, "%"+actionType+"%")
	}

	query := fmt.Sprintf(`
		SELECT click_id, action_type, status, created_at
		FROM conversions %s
		ORDER BY created_at DESC
		LIMIT ?`, where)
	params = append(params, limit)

	rows, err := d.Query(query, params...)
	if err != nil {
		return nil, fmt.Errorf("查询转化失败: %w", err)
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var clickID, actionT, status string
		var createdAt time.Time
		if err := rows.Scan(&clickID, &actionT, &status, &createdAt); err != nil {
			continue
		}
		results = append(results, map[string]interface{}{
			"click_id":   clickID,
			"action":     actionT,
			"status":     status,
			"created_at": createdAt.Format("15:04:05"),
		})
	}

	return map[string]interface{}{
		"date":        date,
		"total":       len(results),
		"conversions": results,
	}, nil
}

func toolQueryRoutes() (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	query := `
		SELECT dp.id, dp.name, dp.rta_path, dp.timeout_ms, dp.enabled,
		       c.name as customer, p.name as product, ch.display_name as channel
		FROM delivery_plans dp
		JOIN products p ON dp.product_id = p.id
		JOIN customers c ON p.customer_id = c.id
		JOIN channels ch ON dp.channel_id = ch.id
		ORDER BY dp.id`

	rows, err := d.Query(query)
	if err != nil {
		return nil, fmt.Errorf("查询路由失败: %w", err)
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var id, timeout int
		var name, rtaPath, customer, product, channel string
		var enabled bool
		if err := rows.Scan(&id, &name, &rtaPath, &timeout, &enabled, &customer, &product, &channel); err != nil {
			continue
		}
		results = append(results, map[string]interface{}{
			"id":       id,
			"name":     name,
			"rta_path": rtaPath,
			"timeout":  timeout,
			"enabled":  enabled,
			"customer": customer,
			"product":  product,
			"channel":  channel,
		})
	}

	return map[string]interface{}{
		"total":  len(results),
		"routes": results,
	}, nil
}

func toolQuerySystemStatus(cfg *config.GatewayConfig) (interface{}, error) {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	result := map[string]interface{}{
		"goroutines":  runtime.NumGoroutine(),
		"memory_mb":   fmt.Sprintf("%.1f", float64(memStats.Alloc)/1024/1024),
		"gc_pause_ms": fmt.Sprintf("%.2f", float64(memStats.PauseNs[(memStats.NumGC+255)%256])/1e6),
	}

	// Redis 关键指标（精简，不返回完整 info）
	if monitorRedis != nil {
		info := monitorRedis.GetInfo()
		redisSummary := map[string]string{}
		// 只提取关键指标
		keys := []string{
			"used_memory_human", "maxmemory_human", "connected_clients",
			"used_cpu_sys", "total_commands_processed", "keyspace_hits",
			"keyscape_misses", "evicted_keys", "expired_keys",
		}
		for _, k := range keys {
			if v, ok := info[k]; ok {
				redisSummary[k] = v
			}
		}
		// 计算 Redis 内存使用率
		result["redis"] = redisSummary
	}

	result["disk"] = "请使用 /api/system/monitor 查看详细磁盘状态"

	return result, nil
}

func toolQueryErrorLogs(args map[string]interface{}) (interface{}, error) {
	keyword := getStringArg(args, "keyword", "")
	limit := getIntArg(args, "limit", 20)
	if limit > 100 {
		limit = 100
	}

	// 读 stderr.log 最后 5000 行，按关键词过滤
	logPath := "logs/stderr.log"
	if _, err := os.Stat(logPath); err != nil {
		return map[string]interface{}{
			"logs":  []string{},
			"total": 0,
		}, nil
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		return nil, fmt.Errorf("读取日志失败: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	// 从后往前找
	var results []string
	count := 0
	for i := len(lines) - 1; i >= 0 && count < limit; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if keyword == "" || strings.Contains(strings.ToLower(line), strings.ToLower(keyword)) {
			// 只取最近 500 字符
			if len(line) > 500 {
				line = "..." + line[len(line)-500:]
			}
			results = append(results, line)
			count++
		}
	}

	return map[string]interface{}{
		"total": len(results),
		"logs":  results,
	}, nil
}

func toolSearchKnowledge(args map[string]interface{}, ragEngine *RAGEngine) (interface{}, error) {
	query := getStringArg(args, "query", "")
	if query == "" {
		return nil, fmt.Errorf("query 参数必填")
	}

	if ragEngine == nil {
		return nil, fmt.Errorf("知识库未初始化")
	}

	docs, err := ragEngine.Search(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("知识库检索失败: %w", err)
	}

	var results []map[string]interface{}
	for _, doc := range docs {
		results = append(results, map[string]interface{}{
			"source": doc.Source,
			"chunk":  doc.Chunk,
		})
	}

	return map[string]interface{}{
		"total":    len(results),
		"documents": results,
	}, nil
}

// ===== 辅助函数 =====

func getStringArg(args map[string]interface{}, key, defaultVal string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return defaultVal
}

func getIntArg(args map[string]interface{}, key string, defaultVal int) int {
	if v, ok := args[key]; ok {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		}
	}
	return defaultVal
}

func ifEmpty(s, defaultVal string) string {
	if s == "" {
		return defaultVal
	}
	return s
}

// ===== 全链路诊断 =====

func toolDiagnoseRoute(args map[string]interface{}) (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	routeName := getStringArg(args, "route_name", "")
	if routeName == "" {
		return nil, fmt.Errorf("route_name 参数必填")
	}
	date := getStringArg(args, "date", time.Now().Format("2006-01-02"))

	diagnosis := map[string]interface{}{
		"route_name": routeName,
		"date":       date,
	}

	issues := []string{}
	healthy := []string{}

	// 1. 查路由配置
	var routeID, timeoutMs int
	var rtaPath, customer, product, channel string
	var enabled bool
	err := d.QueryRow(`
		SELECT dp.id, dp.name, dp.rta_path, dp.timeout_ms, dp.enabled,
		       c.name, p.name, ch.display_name
		FROM delivery_plans dp
		JOIN products p ON dp.product_id = p.id
		JOIN customers c ON p.customer_id = c.id
		JOIN channels ch ON dp.channel_id = ch.id
		WHERE dp.name LIKE ? LIMIT 1`, "%"+routeName+"%").
		Scan(&routeID, &routeName, &rtaPath, &timeoutMs, &enabled, &customer, &product, &channel)

	if err != nil {
		diagnosis["status"] = "❌ 路由不存在"
		diagnosis["issues"] = []string{fmt.Sprintf("未找到名称包含 '%s' 的路由", routeName)}
		return diagnosis, nil
	}

	diagnosis["config"] = map[string]interface{}{
		"id":       routeID,
		"name":     routeName,
		"rta_path": rtaPath,
		"timeout":  timeoutMs,
		"enabled":  enabled,
		"customer": customer,
		"product":  product,
		"channel":  channel,
	}

	if !enabled {
		issues = append(issues, "路由已禁用（enabled=false）")
	} else {
		healthy = append(healthy, "路由已启用")
	}

	if timeoutMs > 150 {
		issues = append(issues, fmt.Sprintf("超时设置 %dms 偏高（QTT要求<150ms）", timeoutMs))
	} else {
		healthy = append(healthy, fmt.Sprintf("超时设置 %dms 正常", timeoutMs))
	}

	// 2. 查 RTA 统计
	var rtaReqs, bidYes, bidNo, timeouts, clicks, clickOk, callbacks, callbackOk int
	d.QueryRow(`
		SELECT COALESCE(SUM(rta_requests),0), COALESCE(SUM(bid_yes),0),
		       COALESCE(SUM(bid_no),0), COALESCE(SUM(timeouts),0),
		       COALESCE(SUM(clicks),0), COALESCE(SUM(click_ok),0),
		       COALESCE(SUM(callbacks),0), COALESCE(SUM(callback_ok),0)
		FROM stats_minute
		WHERE DATE(minute_time) = ? AND plan_id = ?`, date, routeID).
		Scan(&rtaReqs, &bidYes, &bidNo, &timeouts, &clicks, &clickOk, &callbacks, &callbackOk)

	diagnosis["stats"] = map[string]interface{}{
		"rta_requests": rtaReqs,
		"bid_yes":      bidYes,
		"bid_no":       bidNo,
		"clicks":       clicks,
		"click_ok":     clickOk,
		"callbacks":    callbacks,
		"callback_ok":  callbackOk,
		"timeouts":     timeouts,
	}

	// 3. 诊断各环节
	if rtaReqs == 0 {
		issues = append(issues, "今天无 RTA 请求 — 媒体可能未配置RTA路径或无流量")
	} else {
		healthy = append(healthy, fmt.Sprintf("RTA请求 %d 次", rtaReqs))

		bidRate := float64(bidYes) / float64(rtaReqs) * 100
		if bidRate < 1 && bidYes == 0 {
			issues = append(issues, fmt.Sprintf("竞价率 0%% — 广告主API可能返回不参竞，检查广告主端配置", ))
		} else if bidRate < 10 {
			issues = append(issues, fmt.Sprintf("竞价率 %.1f%% 偏低", bidRate))
		} else {
			healthy = append(healthy, fmt.Sprintf("竞价率 %.1f%%", bidRate))
		}

		timeoutRate := float64(timeouts) / float64(rtaReqs) * 100
		if timeoutRate > 5 {
			issues = append(issues, fmt.Sprintf("超时率 %.1f%% 偏高（阈值5%%）", timeoutRate))
		} else {
			healthy = append(healthy, fmt.Sprintf("超时率 %.1f%%", timeoutRate))
		}
	}

	// 点击环节
	if rtaReqs > 0 && clicks == 0 {
		issues = append(issues, "有RTA请求但无点击 — QTT后台可能未配置点击监测URL")
	} else if clicks > 0 {
		matchRate := float64(clickOk) / float64(clicks) * 100
		if matchRate < 90 {
			issues = append(issues, fmt.Sprintf("点击匹配率 %.1f%% 偏低（Redis OAID映射可能丢失）", matchRate))
		} else {
			healthy = append(healthy, fmt.Sprintf("点击 %d 次，匹配率 %.1f%%", clicks, matchRate))
		}
	}

	// 转化环节
	if clicks > 0 && callbacks == 0 {
		issues = append(issues, "有点击但无转化回调 — 广告主可能未配置回调URL或产品未上线")
	} else if callbacks > 0 {
		convRate := float64(callbacks) / float64(clicks) * 100
		healthy = append(healthy, fmt.Sprintf("转化 %d 次，转化率 %.1f%%", callbacks, convRate))

		if callbackOk < callbacks {
			issues = append(issues, fmt.Sprintf("回调成功率 %d/%d — 部分回调失败", callbackOk, callbacks))
		}
	}

	// 4. 查错误日志
	tableName := db.GetClicksTableName(date)
	if _, err := d.Exec("SELECT 1 FROM "+tableName+" LIMIT 1"); err == nil {
		// 表存在，查匹配失败
		var unmatched int
		d.QueryRow("SELECT COUNT(*) FROM "+tableName+" WHERE plan_id = ? AND matched = 0", routeID).Scan(&unmatched)
		if unmatched > 0 && clicks > 0 {
			issues = append(issues, fmt.Sprintf("今日 %d 条点击未匹配到RTA req_id", unmatched))
		}
	}

	// 5. 汇总结论
	if len(issues) == 0 {
		diagnosis["status"] = "✅ 链路正常"
	} else if rtaReqs > 0 && clicks > 0 && callbacks > 0 {
		diagnosis["status"] = "⚠️ 链路部分异常"
	} else if rtaReqs > 0 {
		diagnosis["status"] = "⚠️ RTA正常但点击/转化缺失"
	} else {
		diagnosis["status"] = "❌ 无流量"
	}

	diagnosis["healthy"] = healthy
	diagnosis["issues"] = issues

	return diagnosis, nil
}

// ===== 创建投放配置 =====

// 各适配器需要的产品配置参数模板
var adapterRequiredConfigs = map[string][]string{
	"weibo":  {"rta_id", "token", "fid", "callback_base_url"},
	"youyou": {"channel", "token", "rta_id_list", "dispatch_id", "callback_base_url"},
	"zhijie": {"ckey", "secret_key", "callback_base_url"},
}

func toolCreateDeliveryConfig(args map[string]interface{}) (interface{}, error) {
	d := db.Get()
	if d == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	customerName := getStringArg(args, "customer_name", "")
	adapter := getStringArg(args, "adapter", "")
	productName := getStringArg(args, "product_name", "")
	planName := getStringArg(args, "plan_name", "")
	channelName := getStringArg(args, "channel_name", "")
	customerURL := getStringArg(args, "customer_url", "")
	deliveryFID := getStringArg(args, "delivery_fid", "")
	timeoutMs := getIntArg(args, "timeout_ms", 120)

	// 验证必填参数
	missing := []string{}
	if customerName == "" {
		missing = append(missing, "customer_name(广告主名称)")
	}
	if adapter == "" {
		missing = append(missing, "adapter(适配器: weibo/youyou/zhijie)")
	}
	if productName == "" {
		missing = append(missing, "product_name(产品名称)")
	}
	if planName == "" {
		missing = append(missing, "plan_name(投放计划名称)")
	}
	if channelName == "" {
		missing = append(missing, "channel_name(媒体名称)")
	}
	if len(missing) > 0 {
		return map[string]interface{}{
			"status":  "missing_params",
			"message": "缺少必要参数，请提供以下信息：",
			"missing": missing,
		}, nil
	}

	// 验证 adapter
	validAdapters := map[string]bool{"weibo": true, "youyou": true, "zhijie": true}
	if !validAdapters[adapter] {
		return map[string]interface{}{
			"status":  "error",
			"message": fmt.Sprintf("不支持的适配器 '%s'，目前支持: weibo(微博), youyou(优优), zhijie(智节)", adapter),
		}, nil
	}

	// 检查产品配置参数
	productConfigRaw, hasConfig := args["product_config"]
	var productConfig map[string]interface{}
	if hasConfig {
		if m, ok := productConfigRaw.(map[string]interface{}); ok {
			productConfig = m
		}
	}

	requiredConfigs := adapterRequiredConfigs[adapter]
	missingConfigs := []string{}
	if productConfig == nil {
		productConfig = map[string]interface{}{}
	}
	for _, key := range requiredConfigs {
		v, ok := productConfig[key]
		if !ok || v == nil {
			missingConfigs = append(missingConfigs, key)
			continue
		}
		s := fmt.Sprintf("%v", v)
		if s == "" {
			missingConfigs = append(missingConfigs, key)
			continue
		}
		// 禁止占位值（AI 不能自己编 token/secret）
		lower := strings.ToLower(s)
		for _, ph := range []string{"xxx", "todo", "placeholder", "your_token", "your_secret", "test", "example"} {
			if lower == ph || lower == ph+"..." {
				missingConfigs = append(missingConfigs, key+" (检测到占位值 '"+s+"'，必须提供真实值)")
				break
			}
		}
	}
	if len(missingConfigs) > 0 {
		hints := map[string]string{
			"rta_id":            "微博RTA ID，由微博运营提供",
			"token":             "签名Token，由广告主提供",
			"fid":               "微博投放ID，在微博后台获取",
			"callback_base_url": "回调基础URL，如 https://rta.putup.asia",
			"channel":           "优优channel ID，如 1105",
			"rta_id_list":        "优优RTA ID列表，如 [1152]",
			"dispatch_id":        "优优dispatchCenterId，如 61633",
			"ckey":              "智节链接唯一标识，由智节提供",
			"secret_key":        "智节签名密钥，由智节提供",
		}
		descriptions := []string{}
		for _, k := range missingConfigs {
			descriptions = append(descriptions, fmt.Sprintf("%s (%s)", k, hints[k]))
		}
		return map[string]interface{}{
			"status":          "missing_config",
			"message":         fmt.Sprintf("适配器 %s 需要以下产品配置参数，请提供：", adapter),
			"missing_configs": descriptions,
			"adapter":         adapter,
		}, nil
	}

	// 1. 查找或创建广告主
	var customerID int
	var existingAdapter string
	err := d.QueryRow("SELECT id, adapter FROM customers WHERE name = ?", customerName).Scan(&customerID, &existingAdapter)
	if err == nil {
		// 广告主已存在 — 不能改 adapter
		if existingAdapter != adapter {
			return nil, fmt.Errorf("广告主 '%s' 已存在且 adapter 为 '%s'，不能改为 '%s'（当前版本不支持修改）",
				customerName, existingAdapter, adapter)
		}
	} else {
		// 不存在，创建
		result, err := d.Exec("INSERT INTO customers (name, adapter, url) VALUES (?, ?, ?)",
			customerName, adapter, customerURL)
		if err != nil {
			return nil, fmt.Errorf("创建广告主失败: %w", err)
		}
		customerID64, _ := result.LastInsertId()
		customerID = int(customerID64)
	}

	// 2. 查找或创建产品
	configJSON, _ := json.Marshal(productConfig)
	var productID int
	err = d.QueryRow("SELECT id FROM products WHERE customer_id = ? AND name = ?", customerID, productName).Scan(&productID)
	if err != nil {
		result, err := d.Exec("INSERT INTO products (customer_id, name, config, enabled) VALUES (?, ?, ?, TRUE)",
			customerID, productName, string(configJSON))
		if err != nil {
			return nil, fmt.Errorf("创建产品失败: %w", err)
		}
		productID64, _ := result.LastInsertId()
		productID = int(productID64)
	}

	// 3. 查找媒体
	var channelID int
	err = d.QueryRow("SELECT id FROM channels WHERE display_name LIKE ? OR name LIKE ?",
		"%"+channelName+"%", "%"+channelName+"%").Scan(&channelID)
	if err != nil {
		return nil, fmt.Errorf("未找到媒体 '%s'，请先在媒体管理中创建", channelName)
	}

	// 4. 生成 rta_path
	rtaPath := fmt.Sprintf("/rta/%s/%s_%d", adapter, productName, productID)
	if deliveryFID != "" {
		rtaPath = fmt.Sprintf("/rta/%s/%s", adapter, deliveryFID)
	}

	// 5. 检查同名计划是否已存在
	var existingPlanID int
	err = d.QueryRow("SELECT id FROM delivery_plans WHERE name = ?", planName).Scan(&existingPlanID)
	if err == nil {
		return nil, fmt.Errorf("投放计划 '%s' 已存在 (id=%d)，不能重复创建（当前版本不支持修改）",
			planName, existingPlanID)
	}

	// 6. 创建投放计划
	result, err := d.Exec(
		`INSERT INTO delivery_plans (product_id, channel_id, name, delivery_fid, rta_path, method, timeout_ms, enabled) 
		 VALUES (?, ?, ?, ?, ?, 'POST', ?, TRUE)`,
		productID, channelID, planName, deliveryFID, rtaPath, timeoutMs)
	if err != nil {
		return nil, fmt.Errorf("创建投放计划失败: %w", err)
	}
	planID, _ := result.LastInsertId()

	return map[string]interface{}{
		"status":       "success",
		"message":       "投放配置创建成功！请等待60秒热加载生效。",
		"customer_id":   customerID,
		"customer_name": customerName,
		"product_id":    productID,
		"product_name":  productName,
		"plan_id":       planID,
		"plan_name":     planName,
		"rta_path":      rtaPath,
		"timeout_ms":    timeoutMs,
		"next_step":     "请在QTT后台配置RTA路径和点击监测URL",
	}, nil
}
