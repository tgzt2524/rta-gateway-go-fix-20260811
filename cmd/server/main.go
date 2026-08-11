package main

import (
	"bytes"
	"compress/gzip"
	"flag"
	"io"
	"log"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/valyala/fasthttp"

	"rta-gateway/internal/admin"
	"rta-gateway/internal/config"
	"rta-gateway/internal/db"
	"rta-gateway/internal/handler"
	"rta-gateway/internal/proxy"
	redislib "rta-gateway/internal/redis"
	"rta-gateway/internal/registry"
)

func main() {
	configPath := flag.String("config", "configs/routes.yaml", "path to routes config")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if err := admin.ValidateAuthConfig(); err != nil {
		log.Fatalf("validate auth config: %v", err)
	}

	reg := registry.New()
	if err := reg.ValidateRoutes(cfg.Routes); err != nil {
		log.Fatalf("validate config: %v", err)
	}

	// 如果启用了 MySQL，从数据库加载配置
	var configLoader *db.ConfigLoader
	if cfg.MySQL.Enabled && cfg.MySQL.DSN != "" {
		if err := db.Init(cfg.MySQL.DSN); err != nil {
			log.Fatalf("MySQL init: %v", err)
		}
		defer db.Close()

		configLoader = db.NewConfigLoader()
		if mysqlCfg, err := configLoader.Load(); err != nil {
			log.Printf("MySQL config load failed, using YAML: %v", err)
		} else {
			// MySQL 配置覆盖 YAML，但保留 YAML 中的 global/redis/exposure/mysql 配置
			mysqlCfg.Global = cfg.Global
			mysqlCfg.Redis = cfg.Redis
			mysqlCfg.Exposure = cfg.Exposure
			mysqlCfg.MySQL = cfg.MySQL
			mysqlCfg.AI = cfg.AI
			cfg = mysqlCfg
			if err := reg.ValidateRoutes(cfg.Routes); err != nil {
				log.Fatalf("validate MySQL config: %v", err)
			}
			log.Printf("Config loaded from MySQL: %d routes", len(cfg.Routes))
		}

		// 确保今天的 clicks 表存在
		if err := db.EnsureClicksTable(); err != nil {
			log.Printf("warn: ensure clicks table: %v", err)
		}

		// 启动自动重载
		configLoader.StartAutoReload()
	}

	admin.Init(cfg)

	// 管理后台 — Gin :9090 (替代旧 net/http admin)
	go func() {
		// 启动磁盘监控
		dm := admin.NewDiskMonitor()
		dm.Start()
		// 启动 Gin 管理 API (包含 JWT 认证、CRUD、统计、磁盘监控 API)
		admin.GinServerStart(cfg)
	}()

	proxyPool := proxy.NewPool(cfg.Global)

	// Redis（可选，用于 oaid→req_id 映射）
	var rdb *redislib.Client
	if cfg.Redis.Addr != "" {
		var err error
		rdb, err = redislib.New(cfg.Redis.Addr, cfg.Redis.Password, cfg.Redis.DB)
		if err != nil {
			log.Printf("Redis unavailable: %v (click tracking disabled)", err)
		}
	}
	if rdb != nil {
		defer rdb.Close()
		// 注入 Redis 客户端到 admin 包 (供监控 API 和 AI 助手使用)
		admin.SetRedisClient(rdb)
	}

	// 初始化 AI 助手（如果配置启用）
	admin.InitAI(cfg, rdb)

	h := handler.New(reg, proxyPool, cfg, rdb)
	clickH := handler.NewClickHandler(cfg, rdb)
	reportH := handler.NewReportHandler(cfg)
	reportH.StartAutoFetch()

	routeMap := make(map[string]config.RouteConfig, len(cfg.Routes))
	var routeMapMu sync.RWMutex
	for _, r := range cfg.Routes {
		routeMap[r.ChannelPath] = r
	}

	// 注册热加载回调: 重建 routeMap + 更新 handler cfg 指针
	if configLoader != nil {
		configLoader.OnChange(func(newCfg *config.GatewayConfig) {
			newRouteMap := make(map[string]config.RouteConfig, len(newCfg.Routes))
			for _, r := range newCfg.Routes {
				newRouteMap[r.ChannelPath] = r
			}
			routeMapMu.Lock()
			routeMap = newRouteMap
			routeMapMu.Unlock()
			h.UpdateConfig(newCfg)
			clickH.UpdateConfig(newCfg)
			reportH.UpdateConfig(newCfg)
			log.Printf("[db] routeMap rebuilt: %d routes", len(newRouteMap))
		})
	}

	log.Printf("RTA Gateway Go starting on %s, %d routes", *addr, len(cfg.Routes))

	// fasthttp 请求处理器
	handlerFn := func(ctx *fasthttp.RequestCtx) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("[http] recovered request panic: %v", recovered)
				ctx.SetContentType("application/json")
				ctx.SetStatusCode(500)
				ctx.SetBodyString(`{"error":"internal server error"}`)
			}
		}()

		path := string(ctx.Path())

		if path == "/health" {
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(200)
			ctx.WriteString(`{"status":"ok","version":"go-1.0"}`)
			return
		}

		// 提取客户端IP（点击和RTA路由共用）
		clientIP := string(ctx.Request.Header.Peek("X-Real-IP"))
		if clientIP == "" {
			clientIP = ctx.RemoteIP().String()
		}

		// 点击追踪: /click/{media}/{fid}  (qtt, qianyi 等媒体共用, fid 可能含斜杠)
		if strings.HasPrefix(path, "/click/qtt/") || strings.HasPrefix(path, "/click/qianyi/") {
			rest := strings.TrimPrefix(path, "/click/")
			slash := strings.Index(rest, "/")
			if slash < 0 {
				ctx.SetStatusCode(400)
				ctx.SetBodyString(`{"error":"bad click path"}`)
				return
			}
			media := rest[:slash]
			fid := rest[slash+1:]
			queryString := string(ctx.QueryArgs().QueryString())
			vals, _ := url.ParseQuery(queryString)
			params := handler.ParseQTTClickParams(vals)
			requestHost := string(ctx.Request.Header.Peek("Host"))
			resp, status := clickH.HandleQTTClick(fid, params, clientIP, requestHost)
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			_ = media
			return
		}

		// 微博过滤报表: GET /report/weibo/filter
		if path == "/report/weibo/filter" {
			resp, status := reportH.HandleReportRequest()
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			return
		}

		// 微博过滤报表刷新: POST /report/weibo/refresh
		if path == "/report/weibo/refresh" {
			resp, status := reportH.HandleReportRefresh()
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			return
		}

		// 微博转化回调: /callback/weibo/{click_id}
		if strings.HasPrefix(path, "/callback/weibo/") {
			queryString := string(ctx.QueryArgs().QueryString())
			vals, _ := url.ParseQuery(queryString)
			resp, status := clickH.HandleWeiboCallbackRaw(path, vals)
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			return
		}

		// 优优(OCPX) 转化回调: /callback/youyou/{click_id}
		if strings.HasPrefix(path, "/callback/youyou/") {
			queryString := string(ctx.QueryArgs().QueryString())
			vals, _ := url.ParseQuery(queryString)
			resp, status := clickH.HandleOCPXCallbackRaw(path, vals)
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			return
		}

		// 智节 转化回调: /callback/zhijie/{click_id}
		if strings.HasPrefix(path, "/callback/zhijie/") {
			queryString := string(ctx.QueryArgs().QueryString())
			vals, _ := url.ParseQuery(queryString)
			resp, status := clickH.HandleZhijieCallbackRaw(path, vals)
			ctx.SetContentType("application/json")
			ctx.SetStatusCode(status)
			ctx.Write(resp)
			return
		}

		routeMapMu.RLock()
		route, ok := routeMap[path]
		routeMapMu.RUnlock()
		if !ok {
			ctx.SetStatusCode(404)
			ctx.WriteString(`{"error":"no route"}`)
			return
		}

		body := ctx.PostBody()
		if len(body) == 0 && ctx.IsGet() {
			body = ctx.RequestURI()
		}

		if string(ctx.Request.Header.Peek("Content-Encoding")) == "gzip" {
			if decompressed, err := gzipDecompress(body); err == nil {
				body = decompressed
			}
		}

		resp, status := h.Handle(route, body, clientIP)
		ctx.SetContentType("application/json")
		ctx.SetStatusCode(status)
		ctx.Write(resp)
	}

	server := &fasthttp.Server{
		Handler:      handlerFn,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 5 * time.Second,
		IdleTimeout:  10 * time.Second,
	}

	// 优雅停机：监听 SIGINT/SIGTERM，收到信号后停止接受新请求，关闭 DB/Redis 连接后退出
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})

	go func() {
		if err := server.ListenAndServe(*addr); err != nil {
			log.Printf("server error: %v", err)
		}
		close(done)
	}()

	select {
	case <-stop:
		log.Printf("[main] 收到停止信号, 正在优雅退出...")
		// 关闭 fasthttp 监听, 停止接收新请求 (已有连接由进程退出时的 OS 回收)
		if err := server.Shutdown(); err != nil {
			log.Printf("[main] fasthttp shutdown: %v", err)
		}
		// 给在途 goroutine 短暂时间收尾
		time.Sleep(200 * time.Millisecond)
		// 返回 main → 其中 defer db.Close()/rdb.Close() 会被执行，关闭数据库/Redis 连接池
		return
	case <-done:
		return
	}
}

func gzipDecompress(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
