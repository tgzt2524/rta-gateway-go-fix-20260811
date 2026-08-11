package admin

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"

	"rta-gateway/internal/config"
	"rta-gateway/internal/db"
)

// ===== 统一响应 =====

// apiSuccess 返回成功响应
func apiSuccess(c *gin.Context, data interface{}) {
	c.JSON(200, gin.H{"code": 0, "data": data, "msg": "ok"})
}

// apiError 返回错误响应
func apiError(c *gin.Context, msg string) {
	c.JSON(200, gin.H{"code": 1, "msg": msg})
}

// getUserID 从上下文获取当前用户ID
func getUserID(c *gin.Context) int {
	if v, ok := c.Get("user_id"); ok {
		if uid, ok := v.(int); ok {
			return uid
		}
	}
	return 0
}

// toJSONString 将 json.RawMessage 转为字符串, 空值返回 "{}"
func toJSONString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	return string(raw)
}

// toJSONRaw 将 sql.NullString 转为 json.RawMessage
func toJSONRaw(ns sql.NullString) json.RawMessage {
	if !ns.Valid || ns.String == "" {
		return json.RawMessage("null")
	}
	return json.RawMessage(ns.String)
}

// ===== CORS 中间件 =====
// 允许来源可通过环境变量 ALLOWED_ORIGIN 配置（逗号分隔）。未配置时默认仅允许本服务同源请求
// （由 Nginx 反代，浏览器同域，无需跨域），并在开发环境放宽为 *。
var allowedOrigins = func() []string {
	env := os.Getenv("ALLOWED_ORIGIN")
	if env == "" {
		return []string{"https://rta.putup.asia"}
	}
	var out []string
	for _, o := range strings.Split(env, ",") {
		if o = strings.TrimSpace(o); o != "" {
			out = append(out, o)
		}
	}
	return out
}()

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			allow := origin == "null" // 本地 file:// 等
			for _, o := range allowedOrigins {
				if o == origin {
					allow = true
					break
				}
			}
			if allow {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}

// ===== 登录限流 =====
// 防止暴力破解。全局令牌桶: 每分钟最多 10 次登录尝试，突发 5 次。
var loginLimiter = rate.NewLimiter(rate.Every(6*time.Second), 5)

func loginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !loginLimiter.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{"code": 1, "msg": "登录尝试过于频繁, 请稍后再试"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// ===== JWT 认证中间件 =====

func jwtAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		// 非 API 路由不需要认证 (静态文件等)
		if !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		// 登录接口不需要认证
		if path == "/api/auth/login" {
			c.Next()
			return
		}
		// 健康检查不需要认证 (供负载均衡器使用)
		if path == "/api/system/health" {
			c.Next()
			return
		}
		// 验证 JWT token
		auth := c.GetHeader("Authorization")
		if auth == "" || !strings.HasPrefix(auth, "Bearer ") {
			apiError(c, "未登录, 请先登录")
			c.Abort()
			return
		}
		tokenStr := strings.TrimPrefix(auth, "Bearer ")
		claims, err := parseToken(tokenStr)
		if err != nil {
			apiError(c, "token无效或已过期")
			c.Abort()
			return
		}
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("role", claims.Role)
		c.Next()
	}
}

// ===== 操作日志 =====

// logOperation 记录操作日志到 operation_logs 表
func logOperation(userID int, action, target string, detail interface{}) {
	d := db.Get()
	if d == nil {
		return
	}
	detailJSON, _ := json.Marshal(detail)
	d.Exec(
		"INSERT INTO operation_logs (user_id, action, target, detail) VALUES (?, ?, ?, ?)",
		userID, action, target, string(detailJSON),
	)
}

// ===== 建表初始化 =====

// ensureAdminTables 确保管理后台所需的表存在, 并创建默认管理员
func ensureAdminTables() {
	d := db.Get()
	if d == nil {
		log.Printf("[admin] db 未初始化, 跳过建表")
		return
	}
	ddls := []string{
		`CREATE TABLE IF NOT EXISTS users (id INT AUTO_INCREMENT PRIMARY KEY, username VARCHAR(50) NOT NULL UNIQUE, password_hash VARCHAR(255) NOT NULL, role VARCHAR(20) DEFAULT 'admin', created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS operation_logs (id BIGINT AUTO_INCREMENT PRIMARY KEY, user_id INT, action VARCHAR(50), target VARCHAR(200), detail JSON, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP, INDEX idx_time (created_at)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS channels (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(50) NOT NULL, display_name VARCHAR(100), protocol VARCHAR(20) NOT NULL, method VARCHAR(10) DEFAULT 'POST', click_param_map JSON, callback_params JSON, adapter_name VARCHAR(50), enabled BOOLEAN DEFAULT TRUE, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS customers (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(100) NOT NULL, adapter VARCHAR(50) NOT NULL, url VARCHAR(500), created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS products (id INT AUTO_INCREMENT PRIMARY KEY, customer_id INT NOT NULL, name VARCHAR(100) NOT NULL, config JSON NOT NULL, enabled BOOLEAN DEFAULT TRUE, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY (customer_id) REFERENCES customers(id)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS delivery_plans (id INT AUTO_INCREMENT PRIMARY KEY, product_id INT NOT NULL, channel_id INT NOT NULL, name VARCHAR(100) NOT NULL, delivery_fid VARCHAR(200), rta_path VARCHAR(200), method VARCHAR(10) DEFAULT 'POST', timeout_ms INT DEFAULT 200, test_config JSON, enabled BOOLEAN DEFAULT TRUE, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP, FOREIGN KEY (product_id) REFERENCES products(id), FOREIGN KEY (channel_id) REFERENCES channels(id)) ENGINE=InnoDB`,
	}
	for _, ddl := range ddls {
		if _, err := d.Exec(ddl); err != nil {
			log.Printf("[admin] 建表警告: %v", err)
		}
	}
	// 仅在显式提供 ADMIN_PASSWORD 时初始化管理员，禁止固定默认密码。
	var count int
	adminUsername := os.Getenv("ADMIN_USERNAME")
	if adminUsername == "" {
		adminUsername = "admin"
	}
	d.QueryRow("SELECT COUNT(*) FROM users WHERE username = ?", adminUsername).Scan(&count)
	if count == 0 {
		adminPass := os.Getenv("ADMIN_PASSWORD")
		if adminPass == "" {
			log.Printf("[admin] no initial admin created: set ADMIN_PASSWORD explicitly")
			return
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
		if _, err := d.Exec("INSERT INTO users (username, password_hash, role) VALUES (?, ?, 'admin')", adminUsername, string(hash)); err != nil {
			log.Printf("[admin] create initial admin failed: %v", err)
			return
		}
		log.Printf("[admin] created initial admin account: %s", adminUsername)
	}
}

// ===== 静态文件 =====

const placeholderHTML = `<!DOCTYPE html><html><head><meta charset="UTF-8"><title>RTA Gateway</title></head><body><h1>RTA Gateway 管理后台</h1><p>前端尚未编译, 请运行 npm run build 后将产物放到 web/dist 目录</p></body></html>`

// setupStaticFiles 配置静态文件服务 (web/dist 为 React 编译产物)
func setupStaticFiles(r *gin.Engine) {
	distPath := "web/dist"
	if _, err := os.Stat(distPath); err == nil {
		// /assets/* → 静态文件 (JS/CSS/图片), 长缓存
		r.Static("/assets", distPath+"/assets")
		// 所有其他非 /api 路由 → SPA 回退 (NoRoute 处理), index.html 不缓存
		r.NoRoute(func(c *gin.Context) {
			if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.Header("Cache-Control", "no-cache, no-store, must-revalidate")
				c.Header("Pragma", "no-cache")
				c.File(distPath + "/index.html")
				return
			}
			apiError(c, "路由不存在")
		})
	} else {
		r.NoRoute(func(c *gin.Context) {
			if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.Data(200, "text/html; charset=utf-8", []byte(placeholderHTML))
				return
			}
			apiError(c, "路由不存在")
		})
	}
}

// ===== Gin 服务启动 =====

// GinServerStart 启动 Gin 管理 API 服务, 监听 :9090
func GinServerStart(cfg *config.GatewayConfig) {
	// 确保管理表存在
	ensureAdminTables()

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(corsMiddleware())
	r.Use(jwtAuthMiddleware())

	// 静态文件
	setupStaticFiles(r)

	// API 路由注册
	api := r.Group("/api")
	{
		// 认证
		auth := api.Group("/auth")
		{
			auth.POST("/login", loginRateLimit(), handleLogin)
			auth.POST("/logout", handleLogout)
			auth.GET("/me", handleMe)
		}
		// 媒体 CRUD
		ch := api.Group("/channels")
		{
			ch.GET("", handleListChannels)
			ch.POST("", handleCreateChannel)
			ch.PUT("/:id", handleUpdateChannel)
			ch.DELETE("/:id", handleDeleteChannel)
		}
		// 广告主 CRUD
		cu := api.Group("/customers")
		{
			cu.GET("", handleListCustomers)
			cu.POST("", handleCreateCustomer)
			cu.PUT("/:id", handleUpdateCustomer)
			cu.DELETE("/:id", handleDeleteCustomer)
		}
		// 产品 CRUD
		pd := api.Group("/products")
		{
			pd.GET("", handleListProducts)
			pd.POST("", handleCreateProduct)
			pd.PUT("/:id", handleUpdateProduct)
			pd.DELETE("/:id", handleDeleteProduct)
		}
		// 投放计划 CRUD
		pl := api.Group("/plans")
		{
			pl.GET("", handleListPlans)
			pl.POST("", handleCreatePlan)
			pl.PUT("/:id", handleUpdatePlan)
			pl.DELETE("/:id", handleDeletePlan)
			pl.POST("/:id/toggle", handleTogglePlan)
			pl.GET("/:id/detail", handlePlanDetail)
			pl.GET("/:id/hourly", handlePlanHourly)
			pl.GET("/:id/conversions", handlePlanConversions)
			pl.PUT("/:id/exposure", handlePlanExposureUpdate)
		}
		// 统计报表
		stats := api.Group("/stats")
		{
			stats.GET("/realtime", handleStatsRealtime)
			stats.GET("/funnel", handleStatsFunnel)
			stats.GET("/trend", handleStatsTrend)
			stats.GET("/compare", handleStatsCompare)
			stats.GET("/exposure", handleStatsExposure)
		}
		// 点击追踪
		clicks := api.Group("/clicks")
		{
			clicks.GET("", handleClicksList)
			clicks.GET("/:click_id", handleClickDetail)
		}
		// 转化回调
		cbs := api.Group("/callbacks")
		{
			cbs.GET("", handleCallbacksList)
			cbs.GET("/:click_id", handleCallbackDetail)
		}
		// 系统设置
		sys := api.Group("/system")
		{
			sys.GET("/disk", handleSystemDisk)
			sys.POST("/disk/check", handleSystemDiskCheck)
			sys.POST("/disk/cleanup", handleSystemDiskCleanup)
			sys.GET("/redis", handleSystemRedis)
			sys.GET("/config", handleSystemConfig)
			sys.PUT("/config", handleSystemConfigUpdate)
			sys.GET("/exposure", handleSystemExposure)
			sys.PUT("/exposure", handleSystemExposureUpdate)
			sys.GET("/logs", handleSystemLogs)
			sys.GET("/monitor", handleSystemMonitor)
			sys.GET("/health", handleSystemHealth)
		}
		// AI 助手
		chat := api.Group("/chat")
		{
			chat.POST("", HandleChat)
			chat.GET("/history/:conversation_id", HandleChatHistory)
		}
	}

	log.Printf("[admin] Gin 管理 API 启动于 :9090")
	if err := r.Run(":9090"); err != nil {
		log.Fatalf("[admin] Gin 启动失败: %v", err)
	}
}
