package admin

import (
	"database/sql"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
)

// ===== 回调列表 =====
func handleCallbacksList(c *gin.Context) {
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

	where := "WHERE 1=1"
	args := []interface{}{}
	if planID := c.Query("plan_id"); planID != "" {
		where += " AND plan_id = ?"
		args = append(args, planID)
	}
	if actionType := c.Query("action_type"); actionType != "" {
		where += " AND action_type = ?"
		args = append(args, actionType)
	}
	if op2 := c.Query("op2"); op2 != "" {
		where += " AND op2 = ?"
		args = append(args, op2)
	}
	if start := c.Query("start"); start != "" {
		where += " AND created_at >= ?"
		args = append(args, start)
	}
	if end := c.Query("end"); end != "" {
		where += " AND created_at <= ?"
		args = append(args, end)
	}

	// 查总数
	var total int64
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	d.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM conversions %s", where), countArgs...).Scan(&total)

	// 查数据
	query := fmt.Sprintf(`
		SELECT id, click_id, callback_url, plan_id, customer, product, channel,
			action_type, op2, cost_price, qtt_status, qtt_response, weibo_ip, click_time, created_at
		FROM conversions %s
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, where)
	args = append(args, pageSize, offset)

	rows, err := d.Query(query, args...)
	if err != nil {
		apiError(c, "查询回调失败")
		return
	}
	defer rows.Close()

	type cbRow struct {
		ID           int64   `json:"id"`
		ClickID      string  `json:"click_id"`
		CallbackURL  string  `json:"callback_url"`
		PlanID       int     `json:"plan_id"`
		Customer     string  `json:"customer"`
		Product      string  `json:"product"`
		Channel      string  `json:"channel"`
		ActionType   int     `json:"action_type"`
		Op2          int     `json:"op2"`
		CostPrice    float64 `json:"cost_price"`
		QTTStatus    int     `json:"qtt_status"`
		QTTResponse  string  `json:"qtt_response"`
		WeiboIP      string  `json:"weibo_ip"`
		ClickTime    string  `json:"click_time"`
		CreatedAt    string  `json:"created_at"`
	}
	var list []cbRow
	for rows.Next() {
		var r cbRow
		var clickTime, qttResp sql.NullString
		rows.Scan(&r.ID, &r.ClickID, &r.CallbackURL, &r.PlanID, &r.Customer, &r.Product, &r.Channel,
			&r.ActionType, &r.Op2, &r.CostPrice, &r.QTTStatus, &qttResp, &r.WeiboIP, &clickTime, &r.CreatedAt)
		r.QTTResponse = qttResp.String
		r.ClickTime = clickTime.String
		list = append(list, r)
	}
	if list == nil {
		list = []cbRow{}
	}
	apiSuccess(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// ===== 回调详情 =====
func handleCallbackDetail(c *gin.Context) {
	clickID := c.Param("click_id")
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rows, err := d.Query(`
		SELECT id, click_id, callback_url, plan_id, customer, product, channel,
			action_type, op2, cost_price, qtt_status, qtt_response, weibo_ip, click_time, created_at
		FROM conversions WHERE click_id = ?
		ORDER BY created_at ASC
	`, clickID)
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()

	type cbRow struct {
		ID           int64   `json:"id"`
		ClickID      string  `json:"click_id"`
		CallbackURL  string  `json:"callback_url"`
		PlanID       int     `json:"plan_id"`
		Customer     string  `json:"customer"`
		Product      string  `json:"product"`
		Channel      string  `json:"channel"`
		ActionType   int     `json:"action_type"`
		Op2          int     `json:"op2"`
		CostPrice    float64 `json:"cost_price"`
		QTTStatus    int     `json:"qtt_status"`
		QTTResponse  string  `json:"qtt_response"`
		WeiboIP      string  `json:"weibo_ip"`
		ClickTime    string  `json:"click_time"`
		CreatedAt    string  `json:"created_at"`
	}
	var list []cbRow
	for rows.Next() {
		var r cbRow
		var clickTime, qttResp sql.NullString
		rows.Scan(&r.ID, &r.ClickID, &r.CallbackURL, &r.PlanID, &r.Customer, &r.Product, &r.Channel,
			&r.ActionType, &r.Op2, &r.CostPrice, &r.QTTStatus, &qttResp, &r.WeiboIP, &clickTime, &r.CreatedAt)
		r.QTTResponse = qttResp.String
		r.ClickTime = clickTime.String
		list = append(list, r)
	}
	if list == nil {
		list = []cbRow{}
	}
	apiSuccess(c, list)
}
