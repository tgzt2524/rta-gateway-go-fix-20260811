package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"rta-gateway/internal/config"
	"rta-gateway/internal/registry"
)

// ConfigLoader 从 MySQL 加载配置并支持热加载
type ConfigLoader struct {
	mu       sync.RWMutex
	cfg      *config.GatewayConfig
	onChange func(*config.GatewayConfig)
}

func NewConfigLoader() *ConfigLoader {
	return &ConfigLoader{}
}

// Load 从 MySQL 加载完整配置
func (cl *ConfigLoader) Load() (*config.GatewayConfig, error) {
	if pool == nil {
		return nil, fmt.Errorf("db not initialized")
	}

	// 加载全局配置 (从 routes.yaml fallback, MySQL 中暂不存全局配置)
	global := config.GlobalConfig{
		MaxConnections:     2000,
		MaxConnsPerHost:    500,
		KeepaliveTimeout:   30,
		FallbackStatusCode: 204,
	}

	// 加载 Redis 配置 (从 routes.yaml fallback)
	redisCfg := config.RedisConfig{
		Addr: "127.0.0.1:6379",
	}

	// 加载曝光配置
	exposure := config.ExposureConfig{
		Enabled:              true,
		TargetCTR:            20.0,
		MaxSupplementPerReq:  5,
		MinClicksBeforeStart: 10,
	}

	// 从 MySQL 加载路由配置
	routes, err := cl.loadRoutes()
	if err != nil {
		return nil, fmt.Errorf("load routes: %w", err)
	}

	// 从 MySQL 加载曝光配置
	if expCfg, err := cl.loadExposureConfig(); err == nil && expCfg != nil {
		exposure = *expCfg
	}

	cfg := &config.GatewayConfig{
		Routes:   routes,
		Global:   global,
		Redis:    redisCfg,
		Exposure: exposure,
	}

	cl.mu.Lock()
	cl.cfg = cfg
	cl.mu.Unlock()

	return cfg, nil
}

// loadRoutes 从 MySQL 加载所有启用的投放计划并转换为 RouteConfig
func (cl *ConfigLoader) loadRoutes() ([]config.RouteConfig, error) {
	query := `
		SELECT
			dp.id, dp.name, dp.rta_path, dp.delivery_fid, dp.method,
			dp.timeout_ms, dp.test_config, dp.enabled, dp.exposure_config,
			c.name AS channel_name, c.protocol, c.adapter_name,
			cu.name AS customer_name, cu.adapter AS customer_adapter, cu.url AS customer_url,
			p.name AS product_name, p.config AS product_config
		FROM delivery_plans dp
		JOIN channels c ON dp.channel_id = c.id
		JOIN products p ON dp.product_id = p.id
		JOIN customers cu ON p.customer_id = cu.id
		WHERE dp.enabled = TRUE AND c.enabled = TRUE AND p.enabled = TRUE
		ORDER BY dp.id
	`

	rows, err := pool.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var routes []config.RouteConfig
	for rows.Next() {
		var (
			id                 int
			name               string
			rtaPath            string
			deliveryFID        sql.NullString
			method             string
			timeoutMs          int
			testConfigJSON     sql.NullString
			enabled            bool
			exposureConfigJSON sql.NullString
			channelName        string
			channelProtocol    string
			channelAdapter     sql.NullString
			customerName       string
			customerAdapter    string
			customerURL        string
			productName        string
			productConfigJSON  sql.NullString
		)

		if err := rows.Scan(
			&id, &name, &rtaPath, &deliveryFID, &method,
			&timeoutMs, &testConfigJSON, &enabled, &exposureConfigJSON,
			&channelName, &channelProtocol, &channelAdapter,
			&customerName, &customerAdapter, &customerURL,
			&productName, &productConfigJSON,
		); err != nil {
			return nil, err
		}

		// 构建路由配置
		route := config.RouteConfig{
			Name:            name,
			ChannelPath:     rtaPath,
			ChannelAdapter:  channelAdapter.String,
			CustomerAdapter: customerAdapter,
			CustomerURL:     customerURL,
			Method:          method,
			TimeoutMs:       timeoutMs,
			Enabled:         &enabled,
		}

		// 解析产品配置 (JSON)
		customerConfig := make(map[string]interface{})
		if productConfigJSON.Valid {
			if err := json.Unmarshal([]byte(productConfigJSON.String), &customerConfig); err != nil {
				log.Printf("[db] warn: failed to parse product config for plan %s: %v", name, err)
			}
		}

		// 如果有 delivery_fid, 加入 customer_config
		if deliveryFID.Valid && deliveryFID.String != "" {
			customerConfig["delivery_fid"] = deliveryFID.String
		}

		// 解析测试配置 (test_imei_map, test_oaid_map, strategy_id)
		if testConfigJSON.Valid && testConfigJSON.String != "" {
			var testCfg map[string]interface{}
			if err := json.Unmarshal([]byte(testConfigJSON.String), &testCfg); err == nil {
				if v, ok := testCfg["test_imei_map"]; ok {
					customerConfig["test_imei_map"] = v
				}
				if v, ok := testCfg["test_oaid_map"]; ok {
					customerConfig["test_oaid_map"] = v
				}
				if v, ok := testCfg["strategy_id"]; ok {
					customerConfig["strategy_id"] = v
				}
			}
		}

		// 添加内部元数据字段 (用于 MySQL 写入时获取 plan_id 等)
		customerConfig["_plan_id"] = id
		customerConfig["_customer_name"] = customerName
		customerConfig["_product_name"] = productName
		customerConfig["_channel_name"] = channelName

		route.CustomerConfig = customerConfig

		// 解析每路由独立的曝光配置
		if exposureConfigJSON.Valid && exposureConfigJSON.String != "" {
			var expCfg config.ExposureConfig
			if err := json.Unmarshal([]byte(exposureConfigJSON.String), &expCfg); err == nil {
				route.ExposureEnabled = expCfg.Enabled
				route.ExposureTargetCTR = expCfg.TargetCTR
				route.ExposureMaxSupplementPerReq = expCfg.MaxSupplementPerReq
				route.ExposureMinClicksBeforeStart = expCfg.MinClicksBeforeStart
			}
		}
		// 默认值: 如果未配置, 使用全局默认
		if route.ExposureTargetCTR == 0 {
			route.ExposureTargetCTR = 20.0
		}
		if route.ExposureMaxSupplementPerReq == 0 {
			route.ExposureMaxSupplementPerReq = 5
		}
		if route.ExposureMinClicksBeforeStart == 0 {
			route.ExposureMinClicksBeforeStart = 10
		}

		// 默认值
		if route.TimeoutMs == 0 {
			route.TimeoutMs = 200
		}
		if route.Method == "" {
			route.Method = "POST"
		}
		if route.LogLevel == "" {
			route.LogLevel = "warn"
		}

		routes = append(routes, route)
	}

	if err := registry.New().ValidateRoutes(routes); err != nil {
		return nil, err
	}
	log.Printf("[db] loaded %d routes from MySQL", len(routes))
	return routes, nil
}

// loadExposureConfig 从 MySQL 加载曝光配置 (暂用默认值，后续可加表)
func (cl *ConfigLoader) loadExposureConfig() (*config.ExposureConfig, error) {
	// TODO: 后续可从 MySQL 加载，目前用默认值
	return nil, nil
}

// GetConfig 获取当前配置 (线程安全)
func (cl *ConfigLoader) GetConfig() *config.GatewayConfig {
	cl.mu.RLock()
	defer cl.mu.RUnlock()
	return cl.cfg
}

// OnChange 注册配置变更回调
func (cl *ConfigLoader) OnChange(fn func(*config.GatewayConfig)) {
	cl.onChange = fn
}

// Reload 重新从 MySQL 加载配置
func (cl *ConfigLoader) Reload() (*config.GatewayConfig, error) {
	log.Printf("[db] reloading config from MySQL...")
	cfg, err := cl.Load()
	if err != nil {
		return nil, err
	}
	if cl.onChange != nil {
		cl.onChange(cfg)
	}
	log.Printf("[db] config reloaded: %d routes", len(cfg.Routes))
	return cfg, nil
}

// StartAutoReload 启动自动重载 (每 60s 检查一次)
func (cl *ConfigLoader) StartAutoReload() {
	go func() {
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := cl.Reload(); err != nil {
				log.Printf("[db] auto reload error: %v", err)
			}
		}
	}()
	log.Printf("[db] auto reload started, interval=60s")
}

// EnsureClicksTable 确保当天的 clicks 表存在
func EnsureClicksTable() error {
	today := time.Now().Format("20060102")
	return EnsureClicksTableForDate(today)
}

// EnsureClicksTableForDate 确保指定日期的 clicks 表存在
func EnsureClicksTableForDate(dateStr string) error {
	tableName := fmt.Sprintf("clicks_%s", dateStr)
	_, err := pool.Exec(fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS %s (
			id              BIGINT AUTO_INCREMENT PRIMARY KEY,
			click_id        VARCHAR(64) NOT NULL,
			plan_id         INT NOT NULL,
			callback_url    TEXT,
			device_id       VARCHAR(64),
			req_id          VARCHAR(128),
			matched         BOOLEAN DEFAULT FALSE,
			weibo_status    INT,
			weibo_ms        INT,
			client_ip       VARCHAR(50),
			created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uk_click_id (click_id),
			INDEX idx_created (created_at),
			INDEX idx_plan (plan_id)
		) ENGINE=InnoDB
	`, tableName))
	if err != nil {
		return fmt.Errorf("create %s: %w", tableName, err)
	}
	return nil
}

// DropOldClicksTables 删除 N 天前的 clicks 表
func DropOldClicksTables(keepDays int) error {
	cutoff := time.Now().AddDate(0, 0, -keepDays).Format("20060102")

	rows, err := pool.Query("SHOW TABLES LIKE 'clicks_%%'")
	if err != nil {
		return err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return err
		}
		// 提取日期部分: clicks_YYYYMMDD
		if len(table) > 7 {
			datePart := table[7:]
			if len(datePart) == 8 && datePart < cutoff {
				tables = append(tables, table)
			}
		}
	}

	for _, table := range tables {
		_, err := pool.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
		if err != nil {
			log.Printf("[db] warn: failed to drop %s: %v", table, err)
		} else {
			log.Printf("[db] dropped old table: %s", table)
		}
	}

	if len(tables) > 0 {
		freedMB, _ := GetTableSizesMB("clicks_%")
		log.Printf("[db] cleaned %d old clicks tables, freed ~%dMB", len(tables), freedMB)
	}

	return nil
}

// GetTableSizesMB 获取匹配表的总大小 (MB)
func GetTableSizesMB(pattern string) (int, error) {
	query := `
		SELECT COALESCE(SUM((DATA_LENGTH + INDEX_LENGTH) / 1024 / 1024), 0)
		FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME LIKE ?
	`
	var totalMB sql.NullFloat64
	err := pool.QueryRow(query, pattern).Scan(&totalMB)
	if err != nil {
		return 0, err
	}
	return int(totalMB.Float64), nil
}

// ClickRecord 点击记录 (用于写入和查询)
type ClickRecord struct {
	ClickID     string `json:"click_id"`
	PlanID      int    `json:"plan_id"`
	CallbackURL string `json:"callback_url"`
	DeviceID    string `json:"device_id"`
	ReqID       string `json:"req_id"`
	Matched     bool   `json:"matched"`
	WeiboStatus int    `json:"weibo_status"`
	WeiboMs     int    `json:"weibo_ms"`
	ClientIP    string `json:"client_ip"`
	CreatedAt   string `json:"created_at"`
}

// InsertClick 写入点击记录到当天的 clicks 表
func InsertClick(record ClickRecord) error {
	today := time.Now().Format("20060102")
	tableName := fmt.Sprintf("clicks_%s", today)

	_, err := pool.Exec(fmt.Sprintf(`
		INSERT INTO %s (click_id, plan_id, callback_url, device_id, req_id, matched, weibo_status, weibo_ms, client_ip)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE callback_url = VALUES(callback_url)
	`, tableName),
		record.ClickID, record.PlanID, record.CallbackURL, record.DeviceID,
		record.ReqID, record.Matched, record.WeiboStatus, record.WeiboMs, record.ClientIP,
	)
	return err
}

// FindClickByID 根据 click_id 查找点击记录 (先查当天, 再查前一天)
func FindClickByID(clickID string) (*ClickRecord, error) {
	// 尝试今天和昨天
	for _, dateStr := range []string{
		time.Now().Format("20060102"),
		time.Now().AddDate(0, 0, -1).Format("20060102"),
	} {
		tableName := fmt.Sprintf("clicks_%s", dateStr)
		row := pool.QueryRow(fmt.Sprintf(`
			SELECT click_id, plan_id, callback_url, device_id, req_id, matched, weibo_status, weibo_ms, client_ip, created_at
			FROM %s WHERE click_id = ?
		`, tableName), clickID)

		var r ClickRecord
		var createdRaw sql.NullTime
		err := row.Scan(&r.ClickID, &r.PlanID, &r.CallbackURL, &r.DeviceID, &r.ReqID, &r.Matched, &r.WeiboStatus, &r.WeiboMs, &r.ClientIP, &createdRaw)
		if err == nil {
			if createdRaw.Valid {
				r.CreatedAt = createdRaw.Time.Format("2006-01-02 15:04:05")
			}
			return &r, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

// ===== Conversions =====

// ConversionRecord 转化记录
type ConversionRecord struct {
	ClickID     string
	CallbackURL string
	PlanID      int
	Customer    string
	Product     string
	Channel     string
	ActionType  int
	Op2         int
	CostPrice   float64
	QTTStatus   int
	QTTResponse string
	WeiboIP     string
	ClickTime   time.Time
}

// InsertConversion 写入转化记录 (永久保存)
func InsertConversion(r ConversionRecord) error {
	_, err := pool.Exec(`
		INSERT INTO conversions (click_id, callback_url, plan_id, customer, product, channel, action_type, op2, cost_price, qtt_status, qtt_response, weibo_ip, click_time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, r.ClickID, r.CallbackURL, r.PlanID, r.Customer, r.Product, r.Channel,
		r.ActionType, r.Op2, r.CostPrice, r.QTTStatus, r.QTTResponse, r.WeiboIP, r.ClickTime)
	return err
}

// FindConversionByClickID 根据 click_id 查找已转化的记录 (用于二次转化获取 callback_url)
func FindConversionByClickID(clickID string) (string, error) {
	var callbackURL string
	err := pool.QueryRow(
		"SELECT callback_url FROM conversions WHERE click_id = ? ORDER BY created_at DESC LIMIT 1",
		clickID,
	).Scan(&callbackURL)
	if err != nil {
		return "", err
	}
	return callbackURL, nil
}

// ===== Stats =====

// StatsMinute 分钟聚合数据
type StatsMinute struct {
	MinuteTime   time.Time
	PlanID       int
	RTARequests  int64
	BidYes       int64
	BidNo        int64
	Timeouts     int64
	RateLimited  int64
	Clicks       int64
	ClickOK      int64
	Callbacks    int64
	CallbackOK   int64
	SupplementPV int64
}

// InsertStatsMinute 写入分钟聚合
func InsertStatsMinute(s StatsMinute) error {
	_, err := pool.Exec(`
		INSERT INTO stats_minute (minute_time, plan_id, rta_requests, bid_yes, bid_no, timeouts, rate_limited, clicks, click_ok, callbacks, callback_ok, supplement_pv)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			rta_requests = rta_requests + VALUES(rta_requests),
			bid_yes = bid_yes + VALUES(bid_yes),
			bid_no = bid_no + VALUES(bid_no),
			timeouts = timeouts + VALUES(timeouts),
			rate_limited = rate_limited + VALUES(rate_limited),
			clicks = clicks + VALUES(clicks),
			click_ok = click_ok + VALUES(click_ok),
			callbacks = callbacks + VALUES(callbacks),
			callback_ok = callback_ok + VALUES(callback_ok),
			supplement_pv = supplement_pv + VALUES(supplement_pv)
	`, s.MinuteTime, s.PlanID, s.RTARequests, s.BidYes, s.BidNo, s.Timeouts,
		s.RateLimited, s.Clicks, s.ClickOK, s.Callbacks, s.CallbackOK, s.SupplementPV)
	return err
}

// CleanupOldStats 删除过期的统计数据
func CleanupOldStats() error {
	_, err := pool.Exec("DELETE FROM stats_minute WHERE minute_time < DATE_SUB(NOW(), INTERVAL 30 DAY)")
	if err != nil {
		return fmt.Errorf("cleanup stats_minute: %w", err)
	}
	_, err = pool.Exec("DELETE FROM operation_logs WHERE created_at < DATE_SUB(NOW(), INTERVAL 90 DAY)")
	if err != nil {
		return fmt.Errorf("cleanup operation_logs: %w", err)
	}
	return nil
}

// LogCleanup 记录清理日志
func LogCleanup(level string, usage float64, detail string, freedMB int) {
	_, err := pool.Exec(
		"INSERT INTO cleanup_logs (trigger_level, disk_usage, action_detail, freed_mb) VALUES (?, ?, ?, ?)",
		level, usage, detail, freedMB,
	)
	if err != nil {
		log.Printf("[db] warn: failed to log cleanup: %v", err)
	}
}

// GetClicksTableName 获取指定日期的 clicks 表名
func GetClicksTableName(dateStr string) string {
	return fmt.Sprintf("clicks_%s", strings.ReplaceAll(dateStr, "-", ""))
}
