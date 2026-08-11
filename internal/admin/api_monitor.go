package admin

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
	redislib "rta-gateway/internal/redis"
)

// 全局 Redis 客户端引用 (由 main.go 调用 SetRedisClient 设置)
var monitorRedis *redislib.Client

// SetRedisClient 供 main.go 注入 Redis 客户端
func SetRedisClient(rdb *redislib.Client) {
	monitorRedis = rdb
}

// 阈值定义
var thresholds = gin.H{
	"goroutines": gin.H{"warn": 1000, "critical": 3000},
	"mem_mb":     gin.H{"warn": 2048, "critical": 4096},
	"fd":         gin.H{"warn": 5000, "critical": 20000},
	"qps":        gin.H{"warn": 15000, "critical": 20000},
	"load":       gin.H{"warn": 3.0, "critical": 3.8},
	"mysql_conn": gin.H{"warn": 40, "critical": 48},
}

// handleSystemMonitor 返回实时系统监控指标
func handleSystemMonitor(c *gin.Context) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	// Goroutine 数
	goroutines := runtime.NumGoroutine()

	// 内存
	memAllocMB := float64(mem.HeapAlloc) / 1024 / 1024
	memSysMB := float64(mem.Sys) / 1024 / 1024

	// GC 暂停时间 (最近一次)
	gcPauseMs := float64(mem.PauseNs[(mem.NumGC+255)%256]) / 1e6

	// FD 数量
	fdCount := countFDs()

	// Load average
	load1, load5, load15 := readLoadAvg()

	// 当前 QPS (从 stats 获取)
	stats := AllStats()
	qps := 0
	if v, ok := stats["qps"]; ok {
		if n, ok := v.(int64); ok {
			qps = int(n)
		} else if n, ok := v.(int); ok {
			qps = n
		}
	}

	// Redis 状态
	redisInfo := gin.H{"connected_clients": 0, "used_memory_mb": 0, "pool_size": 0, "pool_hits": 0, "pool_misses": 0}
	if monitorRedis != nil {
		redisInfo = getRedisMonitorInfo()
	}

	// MySQL 连接池状态
	mysqlInfo := gin.H{"open_conns": 0, "in_use": 0, "max_open": 0, "idle": 0}
	if d := db.Get(); d != nil {
		st := d.Stats()
		mysqlInfo = gin.H{
			"open_conns": st.OpenConnections,
			"in_use":     st.InUse,
			"max_open":   50,
			"idle":       st.Idle,
		}
	}

	// Nginx 状态
	nginxWorkers, nginxWorkerFds := readNginxStats()

	// 计算整体状态
	status := "ok"
	warnings := []string{}

	if goroutines >= thresholds["goroutines"].(gin.H)["critical"].(int) {
		status = "critical"
		warnings = append(warnings, fmt.Sprintf("Goroutine 数量过高: %d", goroutines))
	} else if goroutines >= thresholds["goroutines"].(gin.H)["warn"].(int) && status != "critical" {
		status = "warning"
		warnings = append(warnings, fmt.Sprintf("Goroutine 数量偏高: %d", goroutines))
	}

	if memAllocMB >= float64(thresholds["mem_mb"].(gin.H)["critical"].(int)) {
		status = "critical"
		warnings = append(warnings, fmt.Sprintf("内存使用过高: %.0fMB", memAllocMB))
	} else if memAllocMB >= float64(thresholds["mem_mb"].(gin.H)["warn"].(int)) && status != "critical" {
		status = "warning"
		warnings = append(warnings, fmt.Sprintf("内存使用偏高: %.0fMB", memAllocMB))
	}

	if fdCount >= thresholds["fd"].(gin.H)["critical"].(int) {
		status = "critical"
		warnings = append(warnings, fmt.Sprintf("FD 数量过高: %d", fdCount))
	} else if fdCount >= thresholds["fd"].(gin.H)["warn"].(int) && status != "critical" {
		status = "warning"
		warnings = append(warnings, fmt.Sprintf("FD 数量偏高: %d", fdCount))
	}

	if load1 >= thresholds["load"].(gin.H)["critical"].(float64) {
		status = "critical"
		warnings = append(warnings, fmt.Sprintf("系统负载过高: %.2f", load1))
	} else if load1 >= thresholds["load"].(gin.H)["warn"].(float64) && status != "critical" {
		status = "warning"
		warnings = append(warnings, fmt.Sprintf("系统负载偏高: %.2f", load1))
	}

	if qps >= thresholds["qps"].(gin.H)["critical"].(int) {
		status = "critical"
		warnings = append(warnings, fmt.Sprintf("QPS 超过容量: %d", qps))
	} else if qps >= thresholds["qps"].(gin.H)["warn"].(int) && status != "critical" {
		status = "warning"
		warnings = append(warnings, fmt.Sprintf("QPS 接近容量上限: %d", qps))
	}

	apiSuccess(c, gin.H{
		"status":       status,
		"warnings":     warnings,
		"qps":          qps,
		"goroutines":   goroutines,
		"mem_alloc_mb": round2(memAllocMB),
		"mem_sys_mb":   round2(memSysMB),
		"gc_pause_ms":  round2(gcPauseMs),
		"gc_count":     mem.NumGC,
		"fd_count":     fdCount,
		"load_avg_1":   load1,
		"load_avg_5":   load5,
		"load_avg_15":  load15,
		"cpu_cores":    runtime.NumCPU(),
		"redis":        redisInfo,
		"mysql":        mysqlInfo,
		"nginx": gin.H{
			"workers":     nginxWorkers,
			"worker_fds":  nginxWorkerFds,
		},
		"thresholds":   thresholds,
		"timestamp":    fmt.Sprintf("%d", os.Getpid()),
	})
}

// handleSystemHealth 轻量健康检查 (无认证, 供负载均衡器使用)
func handleSystemHealth(c *gin.Context) {
	components := gin.H{}
	allOk := true

	// Redis
	if monitorRedis != nil {
		if err := monitorRedis.Ping(); err != nil {
			components["redis"] = "fail"
			allOk = false
		} else {
			components["redis"] = "ok"
		}
	} else {
		components["redis"] = "n/a"
	}

	// MySQL
	if d := db.Get(); d != nil {
		if err := d.Ping(); err != nil {
			components["mysql"] = "fail"
			allOk = false
		} else {
			components["mysql"] = "ok"
		}
	} else {
		components["mysql"] = "n/a"
	}

	status := "ok"
	if !allOk {
		status = "degraded"
	}

	c.JSON(200, gin.H{
		"code":       0,
		"status":     status,
		"components": components,
	})
}

// countFDs 统计当前进程的 FD 数量
func countFDs() int {
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		return 0
	}
	return len(entries)
}

// readLoadAvg 读取系统负载
func readLoadAvg() (float64, float64, float64) {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	parts := strings.Fields(string(data))
	if len(parts) < 3 {
		return 0, 0, 0
	}
	load1, _ := strconv.ParseFloat(parts[0], 64)
	load5, _ := strconv.ParseFloat(parts[1], 64)
	load15, _ := strconv.ParseFloat(parts[2], 64)
	return load1, load5, load15
}

// readNginxStats 读取 Nginx worker 进程数和每个 worker 的 FD 数
func readNginxStats() (int, int) {
	// 读取 /proc 找 nginx worker 进程
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, 0
	}

	workerCount := 0
	totalFds := 0

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		// 读取 cmdline 检查是否是 nginx worker
		cmdlineData, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err != nil {
			continue
		}
		cmdline := strings.ReplaceAll(string(cmdlineData), "\x00", " ")
		if !strings.Contains(cmdline, "nginx") {
			continue
		}

		// worker process 有 "nginx: worker" in cmdline
		if strings.Contains(cmdline, "worker") {
			workerCount++
			// 统计 FD (可能因权限不足无法读取 www-data 进程的 /proc)
			fdEntries, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
			if err == nil {
				totalFds += len(fdEntries)
			}
			// err != nil 时静默跳过 (Go 进程以 ubuntu 用户运行, 无权读 www-data 的 /proc)
		}
	}

	avgFds := 0
	if workerCount > 0 {
		avgFds = totalFds / workerCount
	}
	// 如果所有 worker 的 FD 都读取失败 (权限不足), 返回 -1 表示未知
	if workerCount > 0 && totalFds == 0 {
		avgFds = -1
	}
	return workerCount, avgFds
}

// getRedisMonitorInfo 获取 Redis 监控信息
func getRedisMonitorInfo() gin.H {
	result := gin.H{
		"connected_clients": 0,
		"used_memory_mb":    0,
		"pool_size":         0,
		"pool_hits":         0,
		"pool_misses":       0,
	}

	if monitorRedis == nil {
		return result
	}

	redisInfo := monitorRedis.GetInfo()
	if redisInfo != nil {
		if v, ok := redisInfo["connected_clients"]; ok {
			n, _ := strconv.Atoi(v)
			result["connected_clients"] = n
		}
		if v, ok := redisInfo["used_memory"]; ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			result["used_memory_mb"] = round2(float64(n) / 1024 / 1024)
		}
	}

	pool := monitorRedis.PoolStats()
	result["pool_size"] = pool.TotalConns
	result["pool_hits"] = pool.Hits
	result["pool_misses"] = pool.Misses

	return result
}

func round2(v float64) float64 {
	return float64(int(v*100)) / 100
}
