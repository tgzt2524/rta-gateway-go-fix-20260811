package admin

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
)

// ===== 实时统计 =====
func handleStatsRealtime(c *gin.Context) {
	stats := AllStats()
	clickStats := ClickStats()
	result := map[string]interface{}{}
	for k, v := range stats {
		result[k] = v
	}
	for k, v := range clickStats {
		if k != "route_click_stats" {
			result[k] = v
		}
	}
	apiSuccess(c, result)
}

// ===== 转化漏斗 =====
func handleStatsFunnel(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	date := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	planID := c.Query("plan_id")

	// 从 stats_minute 聚合当天 RTA 数据
	where := "WHERE DATE(minute_time) = ?"
	args := []interface{}{date}
	if planID != "" {
		where += " AND plan_id = ?"
		args = append(args, planID)
	}

	var rtaTotal, bidYes, clicks, callbacks sql.NullInt64
	d.QueryRow(fmt.Sprintf("SELECT COALESCE(SUM(rta_requests),0), COALESCE(SUM(bid_yes),0) FROM stats_minute %s", where), args...).Scan(&rtaTotal, &bidYes)

	// 点击数从 clicks 表
	clicksTable := db.GetClicksTableName(date)
	var clickCount int64
	d.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", clicksTable)).Scan(&clickCount)
	clicks = sql.NullInt64{Int64: clickCount, Valid: true}

	// 回调数及按 action_type 分组
	cbWhere := "WHERE DATE(created_at) = ?"
	cbArgs := []interface{}{date}
	if planID != "" {
		cbWhere += " AND plan_id = ?"
		cbArgs = append(cbArgs, planID)
	}
	d.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM conversions %s", cbWhere), cbArgs...).Scan(&callbacks)

	// 按 action_type 分组
	rows, err := d.Query(fmt.Sprintf("SELECT action_type, COUNT(*) FROM conversions %s GROUP BY action_type", cbWhere), cbArgs...)
	if err != nil {
		apiError(c, "查询回调分组失败")
		return
	}
	defer rows.Close()
	byType := map[int]int64{}
	for rows.Next() {
		var at int
		var cnt int64
		rows.Scan(&at, &cnt)
		byType[at] = cnt
	}

	apiSuccess(c, gin.H{
		"rta_total":          rtaTotal.Int64,
		"bid_yes":            bidYes.Int64,
		"clicks":             clicks.Int64,
		"callbacks":          callbacks.Int64,
		"callback_by_type":   byType,
	})
}

// ===== 趋势分析 =====
func handleStatsTrend(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	days := c.DefaultQuery("days", "7")
	planID := c.Query("plan_id")

	query := "SELECT date, COALESCE(SUM(rta_requests),0), COALESCE(SUM(bid_yes),0), COALESCE(SUM(clicks),0), COALESCE(SUM(callbacks),0), COALESCE(SUM(supplement_pv),0) FROM daily_stats WHERE date >= DATE_SUB(CURDATE(), INTERVAL ? DAY)"
	args := []interface{}{days}
	if planID != "" {
		query += " AND plan_id = ?"
		args = append(args, planID)
	}
	query += " GROUP BY date ORDER BY date"

	rows, err := d.Query(query, args...)
	if err != nil {
		apiError(c, "查询趋势失败")
		return
	}
	defer rows.Close()

	type dayData struct {
		Date         string `json:"date"`
		RTARequests  int64  `json:"rta_requests"`
		BidYes       int64  `json:"bid_yes"`
		Clicks       int64  `json:"clicks"`
		Callbacks    int64  `json:"callbacks"`
		SupplementPV int64  `json:"supplement_pv"`
	}
	var result []dayData
	for rows.Next() {
		var dd dayData
		var dt time.Time
		rows.Scan(&dt, &dd.RTARequests, &dd.BidYes, &dd.Clicks, &dd.Callbacks, &dd.SupplementPV)
		dd.Date = dt.Format("2006-01-02")
		result = append(result, dd)
	}
	if result == nil {
		result = []dayData{}
	}
	apiSuccess(c, result)
}

// ===== 路由对比 =====
func handleStatsCompare(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	dim := c.DefaultQuery("dim", "product")
	date := c.DefaultQuery("date", time.Now().Format("2006-01-02"))

	var groupCol string
	switch dim {
	case "product":
		groupCol = "p.name"
	case "channel":
		groupCol = "ch.name"
	case "customer":
		groupCol = "cu.name"
	case "plan":
		groupCol = "dp.name"
	default:
		groupCol = "p.name"
	}

	clicksTable := db.GetClicksTableName(date)
	query := fmt.Sprintf(`
		SELECT %s AS dim_name,
			COUNT(c.click_id) AS clicks,
			SUM(CASE WHEN c.weibo_status=200 THEN 1 ELSE 0 END) AS click_ok
		FROM %s c
		JOIN delivery_plans dp ON c.plan_id=dp.id
		JOIN products p ON dp.product_id=p.id
		JOIN customers cu ON p.customer_id=cu.id
		JOIN channels ch ON dp.channel_id=ch.id
		GROUP BY %s
	`, groupCol, clicksTable, groupCol)

	rows, err := d.Query(query)
	if err != nil {
		apiError(c, "查询对比失败")
		return
	}
	defer rows.Close()

	type compData struct {
		DimName string `json:"dim_name"`
		Clicks int64  `json:"clicks"`
		ClickOK int64 `json:"click_ok"`
	}
	var result []compData
	for rows.Next() {
		var cd compData
		rows.Scan(&cd.DimName, &cd.Clicks, &cd.ClickOK)
		result = append(result, cd)
	}
	if result == nil {
		result = []compData{}
	}
	apiSuccess(c, gin.H{"dimension": dim, "data": result})
}

// ===== 曝光分析 =====
func handleStatsExposure(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	date := c.DefaultQuery("date", time.Now().Format("2006-01-02"))

	query := `
		SELECT DATE_FORMAT(minute_time, '%%H:%%i') AS hour,
			SUM(clicks) AS clicks,
			SUM(supplement_pv) AS sup_pv
		FROM stats_minute
		WHERE DATE(minute_time) = ?
		GROUP BY hour
		ORDER BY hour
	`
	rows, err := d.Query(query, date)
	if err != nil {
		apiError(c, "查询曝光失败")
		return
	}
	defer rows.Close()

	type hourData struct {
		Hour       string `json:"hour"`
		Clicks     int64  `json:"clicks"`
		Supplement int64  `json:"supplement_pv"`
		CTR        float64 `json:"ctr"`
	}
	var result []hourData
	for rows.Next() {
		var hd hourData
		rows.Scan(&hd.Hour, &hd.Clicks, &hd.Supplement)
		total := hd.Clicks + hd.Supplement
		if total > 0 {
			hd.CTR = float64(hd.Clicks) / float64(total) * 100
		}
		result = append(result, hd)
	}
	if result == nil {
		result = []hourData{}
	}
	apiSuccess(c, gin.H{
		"target_ctr":   20.0,
		"hourly_data":  result,
	})
}
