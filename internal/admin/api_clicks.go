package admin

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
)

// ===== 点击列表 =====
func handleClicksList(c *gin.Context) {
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
	planID := c.Query("plan_id")
	start := c.Query("start")
	end := c.Query("end")
	if end == "" {
		end = time.Now().Format("2006-01-02 15:04:05")
	}
	if start == "" {
		start = time.Now().Add(-24 * time.Hour).Format("2006-01-02 15:04:05")
	}

	// 确定查询的表 (可能跨天)
	tables := getClicksTablesForRange(start, end)
	if len(tables) == 0 {
		apiSuccess(c, gin.H{"list": []interface{}{}, "total": 0, "page": page, "page_size": pageSize})
		return
	}

	// 构建查询 (UNION 多天表)
	where := "WHERE created_at BETWEEN ? AND ?"
	args := []interface{}{start, end}
	if planID != "" {
		where += " AND plan_id = ?"
		args = append(args, planID)
	}
	if clickID := c.Query("click_id"); clickID != "" {
		where += " AND click_id = ?"
		args = append(args, clickID)
	}

	// 查总数
	var total int64
	for _, t := range tables {
		var cnt int64
		d.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s %s", t, where), args...).Scan(&cnt)
		total += cnt
	}

	// 查数据 (从最后一张表取, 简化处理)
	lastTable := tables[len(tables)-1]
	query := fmt.Sprintf(`
		SELECT click_id, plan_id, callback_url, device_id, req_id, matched, weibo_status, weibo_ms, client_ip, created_at
		FROM %s %s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, lastTable, where)
	args2 := append(args, pageSize, offset)

	rows, err := d.Query(query, args2...)
	if err != nil {
		apiError(c, "查询点击失败")
		return
	}
	defer rows.Close()

	type clickRow struct {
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
	var list []clickRow
	for rows.Next() {
		var r clickRow
		rows.Scan(&r.ClickID, &r.PlanID, &r.CallbackURL, &r.DeviceID, &r.ReqID, &r.Matched, &r.WeiboStatus, &r.WeiboMs, &r.ClientIP, &r.CreatedAt)
		list = append(list, r)
	}
	if list == nil {
		list = []clickRow{}
	}
	apiSuccess(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// ===== 点击详情 =====
func handleClickDetail(c *gin.Context) {
	clickID := c.Param("click_id")
	record, err := db.FindClickByID(clickID)
	if err != nil {
		apiError(c, "点击记录未找到")
		return
	}
	apiSuccess(c, record)
}

// getClicksTablesForRange 根据时间范围返回涉及的 clicks 表名
func getClicksTablesForRange(start, end string) []string {
	startT, err := time.Parse("2006-01-02 15:04:05", start)
	if err != nil {
		startT = time.Now()
	}
	endT, err := time.Parse("2006-01-02 15:04:05", end)
	if err != nil {
		endT = time.Now()
	}

	var tables []string
	t := startT
	for t.Before(endT) || t.Equal(endT) {
		tables = append(tables, db.GetClicksTableName(t.Format("20060102")))
		t = t.AddDate(0, 0, 1)
		if len(tables) > 7 {
			break // 最多查7天
		}
	}
	return tables
}
