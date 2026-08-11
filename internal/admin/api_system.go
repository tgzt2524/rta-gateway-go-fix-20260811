package admin

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/config"
	"rta-gateway/internal/db"
)

// ===== 磁盘状态 =====
func handleSystemDisk(c *gin.Context) {
	usage := GetDiskUsage()
	d := db.Get()
	tables := []map[string]interface{}{}
	if d != nil {
		rows, err := d.Query(`
			SELECT table_name, table_rows,
				ROUND((data_length + index_length) / 1024 / 1024, 1) AS size_mb
			FROM information_schema.tables
			WHERE table_schema = 'rta_gateway'
			ORDER BY (data_length + index_length) DESC
		`)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var name string
				var rows_ int64
				var size float64
				rows.Scan(&name, &rows_, &size)
				tables = append(tables, map[string]interface{}{
					"table":  name,
					"rows":   rows_,
					"size_mb": size,
				})
			}
		}
	}

	status := "normal"
	if usage >= 90 {
		status = "emergency"
	} else if usage >= 85 {
		status = "critical"
	} else if usage >= 70 {
		status = "warning"
	}

	apiSuccess(c, gin.H{
		"usage_percent": usage,
		"status":       status,
		"tables":       tables,
	})
}

// ===== 手动磁盘检查 =====
func handleSystemDiskCheck(c *gin.Context) {
	usage := GetDiskUsage()
	apiSuccess(c, gin.H{"usage_percent": usage})
}

// ===== 手动清理 =====
func handleSystemDiskCleanup(c *gin.Context) {
	dm := NewDiskMonitor()
	level := "manual"
	usage := GetDiskUsage()
	if usage >= 90 {
		dm.emergencyCleanup()
		level = "emergency"
	} else if usage >= 85 {
		dm.criticalCleanup()
		level = "critical"
	} else if usage >= 70 {
		dm.warningCleanup()
		level = "warning"
	} else {
		db.DropOldClicksTables(3)
		db.CleanupOldStats()
		level = "daily"
	}
	usage = GetDiskUsage()
	apiSuccess(c, gin.H{"trigger_level": level, "usage_percent": usage})
}

// ===== Redis 状态 =====
func handleSystemRedis(c *gin.Context) {
	// 获取全量 INFO (包含 memory + clients + stats 等所有段)
	out, err := exec.Command("redis-cli", "info").Output()
	if err != nil {
		out, err = exec.Command("redis-cli", "-h", "127.0.0.1", "-p", "6379", "info").Output()
		if err != nil {
			apiError(c, "Redis 不可用")
			return
		}
	}
	result := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			result[parts[0]] = parts[1]
		}
	}
	apiSuccess(c, result)
}

// ===== 全局配置 =====
func handleSystemConfig(c *gin.Context) {
	cfg := getCurrentConfig()
	if cfg == nil {
		apiError(c, "配置未加载")
		return
	}
	apiSuccess(c, gin.H{
		"max_connections":       cfg.Global.MaxConnections,
		"max_connections_per_host": cfg.Global.MaxConnsPerHost,
		"keepalive_timeout":     cfg.Global.KeepaliveTimeout,
		"fallback_status_code":  cfg.Global.FallbackStatusCode,
	})
}

func handleSystemConfigUpdate(c *gin.Context) {
	var req map[string]interface{}
	if err := c.BindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	// 暂时只记录操作日志, 实际配置变更后续实现热加载
	logOperation(getUserID(c), "update_config", "global", req)
	apiSuccess(c, gin.H{"updated": true})
}

// ===== 曝光配置 =====
func handleSystemExposure(c *gin.Context) {
	cfg := GetExposureConfig()
	apiSuccess(c, gin.H{
		"enabled":                 cfg.Enabled,
		"target_ctr":              cfg.TargetCTR,
		"max_supplement_per_req":  cfg.MaxSupplementPerReq,
		"min_clicks_before_start": cfg.MinClicksBeforeStart,
	})
}

func handleSystemExposureUpdate(c *gin.Context) {
	var req struct {
		Enabled               bool    `json:"enabled"`
		TargetCTR             float64 `json:"target_ctr"`
		MaxSupplementPerReq   int     `json:"max_supplement_per_req"`
		MinClicksBeforeStart  int     `json:"min_clicks_before_start"`
	}
	if err := c.BindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	UpdateExposureConfig(req.Enabled, req.TargetCTR, req.MaxSupplementPerReq, req.MinClicksBeforeStart)
	logOperation(getUserID(c), "update_exposure", "exposure", req)
	apiSuccess(c, gin.H{"updated": true})
}

// ===== 操作日志 =====
func handleSystemLogs(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize

	var total int64
	d.QueryRow("SELECT COUNT(*) FROM operation_logs").Scan(&total)

	rows, err := d.Query(`
		SELECT id, user_id, action, target, detail, created_at
		FROM operation_logs
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, pageSize, offset)
	if err != nil {
		apiError(c, "查询日志失败")
		return
	}
	defer rows.Close()

	type logEntry struct {
		ID        int64  `json:"id"`
		UserID    int    `json:"user_id"`
		Action    string `json:"action"`
		Target    string `json:"target"`
		Detail    string `json:"detail"`
		CreatedAt string `json:"created_at"`
	}
	var logs []logEntry
	for rows.Next() {
		var l logEntry
		var detail []byte
		rows.Scan(&l.ID, &l.UserID, &l.Action, &l.Target, &detail, &l.CreatedAt)
		l.Detail = string(detail)
		logs = append(logs, l)
	}
	if logs == nil {
		logs = []logEntry{}
	}
	apiSuccess(c, gin.H{
		"list":  logs,
		"total": total,
		"page":  page,
		"page_size": pageSize,
	})
}

// getCurrentConfig 获取当前配置
func getCurrentConfig() *config.GatewayConfig {
	return currentConfig
}

// UpdateExposureConfig 更新曝光配置
func UpdateExposureConfig(enabled bool, targetCTR float64, maxSupp int, minClicks int) {
	if targetCTR > 0 {
		exposureCfg.TargetCTR = targetCTR
	}
	if maxSupp > 0 {
		exposureCfg.MaxSupplementPerReq = maxSupp
	}
	if minClicks > 0 {
		exposureCfg.MinClicksBeforeStart = minClicks
	}
	exposureCfg.Enabled = enabled
}

var _ = fmt.Sprintf
