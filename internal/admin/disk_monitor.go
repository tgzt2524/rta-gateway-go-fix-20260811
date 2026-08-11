package admin

import (
	"fmt"
	"log"
	"os/exec"
	"time"

	"rta-gateway/internal/db"
)

// DiskMonitor 磁盘监控器
type DiskMonitor struct {
	warningThreshold  float64 // 70%
	criticalThreshold float64 // 85%
	emergencyThreshold float64 // 90%
	checkInterval      time.Duration
}

// NewDiskMonitor 创建磁盘监控器
func NewDiskMonitor() *DiskMonitor {
	return &DiskMonitor{
		warningThreshold:  70.0,
		criticalThreshold: 85.0,
		emergencyThreshold: 90.0,
		checkInterval:     30 * time.Second,
	}
}

// Start 启动磁盘监控 (在 main.go goroutine 中调用)
func (dm *DiskMonitor) Start() {
	go func() {
		ticker := time.NewTicker(dm.checkInterval)
		defer ticker.Stop()
		for range ticker.C {
			dm.check()
		}
	}()

	// 每天凌晨 00:05 执行日常清理
	go func() {
		for {
			next := time.Now().Add(24 * time.Hour)
			next = time.Date(next.Year(), next.Month(), next.Day(), 0, 5, 0, 0, next.Location())
			time.Sleep(time.Until(next))
			dm.DailyCleanup()
		}
	}()

	log.Printf("[disk-monitor] 启动, 检查间隔=%s, 告警=%.0f%% 紧急=%.0f%% 熔断=%.0f%%",
		dm.checkInterval, dm.warningThreshold, dm.criticalThreshold, dm.emergencyThreshold)
}

// check 检查磁盘使用率并按级别触发清理
func (dm *DiskMonitor) check() {
	usage := GetDiskUsage()
	switch {
	case usage >= dm.emergencyThreshold:
		dm.emergencyCleanup()
	case usage >= dm.criticalThreshold:
		dm.criticalCleanup()
	case usage >= dm.warningThreshold:
		dm.warningCleanup()
	}
}

// DailyCleanup 日常清理 (每天 00:05)
func (dm *DiskMonitor) DailyCleanup() {
	usage := GetDiskUsage()
	log.Printf("[disk-monitor] 日常清理开始, 当前磁盘 %.1f%%", usage)

	// 删除3天前的 clicks 表
	if err := db.DropOldClicksTables(3); err != nil {
		log.Printf("[disk-monitor] 删除旧 clicks 表失败: %v", err)
	}

	// 清理30天前的 stats_minute
	if err := db.CleanupOldStats(); err != nil {
		log.Printf("[disk-monitor] 清理 stats 失败: %v", err)
	}

	// 确保今天的 clicks 表存在
	if err := db.EnsureClicksTable(); err != nil {
		log.Printf("[disk-monitor] 确保 clicks 表失败: %v", err)
	}

	// 强制 logrotate
	exec.Command("logrotate", "-f", "/etc/logrotate.d/rta-gateway").Run()
	exec.Command("logrotate", "-f", "/etc/logrotate.d/rta-gateway-nginx").Run()

	freedMB, _ := db.GetTableSizesMB("clicks_%")
	db.LogCleanup("daily", usage, "日常清理: 删3天前clicks + 清30天前stats + logrotate", freedMB)
	log.Printf("[disk-monitor] 日常清理完成, 释放 ~%dMB", freedMB)
}

// warningCleanup 告警级清理 (70%)
func (dm *DiskMonitor) warningCleanup() {
	usage := GetDiskUsage()
	log.Printf("[disk-monitor] 告警清理 (磁盘 %.1f%% > 70%%)", usage)

	// 删除2天前的 clicks 表
	db.DropOldClicksTables(2)

	// 清理15天前的 stats_minute
	d := db.Get()
	if d != nil {
		d.Exec("DELETE FROM stats_minute WHERE minute_time < DATE_SUB(NOW(), INTERVAL 15 DAY)")
		d.Exec("DELETE FROM operation_logs WHERE created_at < DATE_SUB(NOW(), INTERVAL 30 DAY)")
	}

	// 强制 logrotate
	exec.Command("logrotate", "-f", "/etc/logrotate.d/rta-gateway").Run()
	exec.Command("logrotate", "-f", "/etc/logrotate.d/rta-gateway-nginx").Run()

	freedMB, _ := db.GetTableSizesMB("clicks_%")
	db.LogCleanup("warning", usage, "告警清理: 删2天前clicks + 清15天前stats + logrotate", freedMB)
	log.Printf("[disk-monitor] 告警清理完成, 释放 ~%dMB", freedMB)
}

// criticalCleanup 紧急清理 (85%)
func (dm *DiskMonitor) criticalCleanup() {
	usage := GetDiskUsage()
	log.Printf("[disk-monitor] 紧急清理 (磁盘 %.1f%% > 85%%)", usage)

	// 删除1天前的 clicks 表
	db.DropOldClicksTables(1)

	// 清空 stats_minute
	d := db.Get()
	if d != nil {
		d.Exec("TRUNCATE TABLE stats_minute")
		d.Exec("DELETE FROM operation_logs WHERE created_at < DATE_SUB(NOW(), INTERVAL 7 DAY)")
	}

	// 清理 Redis click:* keys (保留 oaid:*)
	exec.Command("redis-cli", "--scan", "--pattern", "click:*").Run()

	// 清理日志
	exec.Command("truncate", "-s", "0", "/opt/rta-gateway/logs/stderr.log").Run()

	freedMB, _ := db.GetTableSizesMB("clicks_%")
	db.LogCleanup("critical", usage, "紧急清理: 删1天前clicks + TRUNCATE stats_minute + 清Redis click keys + 清日志", freedMB)
	log.Printf("[disk-monitor] 紧急清理完成, 释放 ~%dMB", freedMB)
}

// emergencyCleanup 熔断清理 (90%)
func (dm *DiskMonitor) emergencyCleanup() {
	usage := GetDiskUsage()
	log.Printf("[disk-monitor] 熔断清理 (磁盘 %.1f%% > 90%%)", usage)

	// 删除当天以外的所有 clicks 表
	today := time.Now().Format("20060102")
	d := db.Get()
	if d != nil {
		rows, _ := d.Query("SHOW TABLES LIKE 'clicks_%%'")
		var tables []string
		for rows.Next() {
			var table string
			rows.Scan(&table)
			if table != "clicks_"+today {
				tables = append(tables, table)
			}
		}
		rows.Close()
		for _, table := range tables {
			d.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
		}
		// 清空 stats_minute
		d.Exec("TRUNCATE TABLE stats_minute")
	}

	// 清空 Redis (RTA 热数据会丢失但服务不停)
	exec.Command("redis-cli", "FLUSHDB").Run()

	// 清理日志
	exec.Command("truncate", "-s", "0", "/opt/rta-gateway/logs/stderr.log").Run()

	freedMB, _ := db.GetTableSizesMB("clicks_%")
	db.LogCleanup("emergency", usage, "熔断清理: 删所有旧clicks + TRUNCATE stats + Redis FLUSHDB + 清日志", freedMB)
	log.Printf("[disk-monitor] 熔断清理完成, 释放 ~%dMB", freedMB)
}
