package admin

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
)

// actionTypeNames 转化类型枚举
var actionTypeNames = map[int]string{
	1: "激活", 2: "下单", 3: "注册", 4: "付费",
	7: "次留", 9: "三留", 10: "七留", 21: "表单",
}

// ===== GET /api/plans/:id/detail — 投放计划详情 =====
func handlePlanDetail(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "参数错误")
		return
	}

	// 计划基本信息
	var planName, rtaPath string
	var timeoutMs int
	var enabled bool
	var exposureConfigJSON sql.NullString
	err = d.QueryRow("SELECT name, rta_path, timeout_ms, enabled, exposure_config FROM delivery_plans WHERE id=?", id).Scan(&planName, &rtaPath, &timeoutMs, &enabled, &exposureConfigJSON)
	if err != nil {
		apiError(c, "计划不存在")
		return
	}

	// 解析曝光配置
	exposureConfig := gin.H{"enabled": true, "target_ctr": 20.0, "max_supplement_per_req": 5, "min_clicks_before_start": 10}
	if exposureConfigJSON.Valid && exposureConfigJSON.String != "" {
		var exp map[string]interface{}
		if e := json.Unmarshal([]byte(exposureConfigJSON.String), &exp); e == nil {
			exposureConfig = gin.H(exp)
		}
	}

	today := time.Now().Format("2006-01-02")

	// 今日 stats_minute 汇总
	var rtaReq, bidYes, clicks, clickOk, supPv sql.NullInt64
	d.QueryRow(`SELECT COALESCE(SUM(rta_requests),0), COALESCE(SUM(bid_yes),0), COALESCE(SUM(clicks),0), COALESCE(SUM(click_ok),0), COALESCE(SUM(supplement_pv),0)
		FROM stats_minute WHERE plan_id=? AND DATE(minute_time)=?`, id, today).Scan(&rtaReq, &bidYes, &clicks, &clickOk, &supPv)

	// 今日转化按 action_type 分组
	rows, err := d.Query("SELECT action_type, COUNT(*) FROM conversions WHERE plan_id=? AND DATE(created_at)=? GROUP BY action_type", id, today)
	if err != nil {
		apiError(c, "查询转化失败")
		return
	}
	defer rows.Close()

	convMap := gin.H{}
	for _, at := range []int{1, 2, 3, 4, 7, 9, 10, 21} {
		convMap[strconv.Itoa(at)] = gin.H{"name": actionTypeNames[at], "count": 0, "rate": 0.0}
	}
	for rows.Next() {
		var at, cnt int
		rows.Scan(&at, &cnt)
		rate := 0.0
		if clicks.Int64 > 0 {
			rate = math.Round(float64(cnt)/float64(clicks.Int64)*10000) / 100
		}
		convMap[strconv.Itoa(at)] = gin.H{"name": actionTypeNames[at], "count": cnt, "rate": rate}
	}

	// 总花费
	var totalCost sql.NullFloat64
	d.QueryRow("SELECT COALESCE(SUM(cost_price),0) FROM conversions WHERE plan_id=? AND DATE(created_at)=?", id, today).Scan(&totalCost)

	apiSuccess(c, gin.H{
		"plan":             gin.H{"id": id, "name": planName, "rta_path": rtaPath, "timeout_ms": timeoutMs, "enabled": enabled},
		"exposure_config":  exposureConfig,
		"summary": gin.H{
			"rta_requests":  rtaReq.Int64,
			"bid_yes":       bidYes.Int64,
			"clicks":        clicks.Int64,
			"click_ok":      clickOk.Int64,
			"supplement_pv": supPv.Int64,
			"conversions":   convMap,
			"total_cost":    totalCost.Float64,
		},
	})
}

// ===== GET /api/plans/:id/hourly?date= — 分时段转化数据 =====
func handlePlanHourly(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "参数错误")
		return
	}
	date := c.DefaultQuery("date", time.Now().Format("2006-01-02"))

	// 初始化 24 小时数组
	type hourData struct {
		Hour          string `json:"hour"`
		RTARequests   int64  `json:"rta_requests"`
		BidYes        int64  `json:"bid_yes"`
		Clicks        int64  `json:"clicks"`
		SupplementPV  int64  `json:"supplement_pv"`
		Activations   int64  `json:"activations"`
		Payments      int64  `json:"payments"`
		Registrations int64  `json:"registrations"`
		Cost          float64 `json:"cost"`
	}
	result := make([]hourData, 24)
	for i := 0; i < 24; i++ {
		result[i] = hourData{Hour: fmt.Sprintf("%02d:00", i)}
	}

	// stats_minute 按小时聚合
	rows, err := d.Query(`SELECT HOUR(minute_time), COALESCE(SUM(rta_requests),0), COALESCE(SUM(bid_yes),0), COALESCE(SUM(clicks),0), COALESCE(SUM(supplement_pv),0)
		FROM stats_minute WHERE plan_id=? AND DATE(minute_time)=? GROUP BY HOUR(minute_time)`, id, date)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var h int
			rows.Scan(&h, &result[h].RTARequests, &result[h].BidYes, &result[h].Clicks, &result[h].SupplementPV)
		}
	}

	// conversions 按小时聚合
	rows2, err := d.Query(`SELECT HOUR(created_at),
		SUM(CASE WHEN action_type=1 THEN 1 ELSE 0 END),
		SUM(CASE WHEN action_type=4 THEN 1 ELSE 0 END),
		SUM(CASE WHEN action_type=3 THEN 1 ELSE 0 END),
		COALESCE(SUM(CASE WHEN action_type IN (2,4) THEN cost_price ELSE 0 END),0)
		FROM conversions WHERE plan_id=? AND DATE(created_at)=? GROUP BY HOUR(created_at)`, id, date)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var h int
			var cost float64
			rows2.Scan(&h, &result[h].Activations, &result[h].Payments, &result[h].Registrations, &cost)
			result[h].Cost = cost
		}
	}

	apiSuccess(c, result)
}

// ===== GET /api/plans/:id/conversions — 转化明细列表 =====
func handlePlanConversions(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "参数错误")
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
	actionType := c.Query("action_type")

	where := "WHERE plan_id = ?"
	args := []interface{}{id}
	if actionType != "" {
		where += " AND action_type = ?"
		args = append(args, actionType)
	}

	var total int64
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	d.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM conversions %s", where), countArgs...).Scan(&total)

	query := fmt.Sprintf(`SELECT id, click_id, action_type, cost_price, qtt_status, created_at, click_time
		FROM conversions %s ORDER BY created_at DESC LIMIT ? OFFSET ?`, where)
	args = append(args, pageSize, offset)

	rows, err := d.Query(query, args...)
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()

	type convRow struct {
		ID         int64   `json:"id"`
		ClickID    string  `json:"click_id"`
		ActionType int     `json:"action_type"`
		ActionName string  `json:"action_name"`
		CostPrice  float64 `json:"cost_price"`
		QTTStatus  int     `json:"qtt_status"`
		CreatedAt  string  `json:"created_at"`
		ClickTime  string  `json:"click_time"`
	}
	var list []convRow
	for rows.Next() {
		var r convRow
		var clickTime sql.NullString
		rows.Scan(&r.ID, &r.ClickID, &r.ActionType, &r.CostPrice, &r.QTTStatus, &r.CreatedAt, &clickTime)
		r.ActionName = actionTypeNames[r.ActionType]
		r.ClickTime = clickTime.String
		list = append(list, r)
	}
	if list == nil {
		list = []convRow{}
	}
	apiSuccess(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// ===== PUT /api/plans/:id/exposure — 更新曝光配置 =====
func handlePlanExposureUpdate(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "参数错误")
		return
	}
	var req struct {
		Enabled              bool    `json:"enabled"`
		TargetCTR            float64 `json:"target_ctr"`
		MaxSupplementPerReq  int     `json:"max_supplement_per_req"`
		MinClicksBeforeStart int     `json:"min_clicks_before_start"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	expJSON, _ := json.Marshal(map[string]interface{}{
		"enabled":                 req.Enabled,
		"target_ctr":              req.TargetCTR,
		"max_supplement_per_req":  req.MaxSupplementPerReq,
		"min_clicks_before_start": req.MinClicksBeforeStart,
	})
	_, err = d.Exec("UPDATE delivery_plans SET exposure_config=? WHERE id=?", string(expJSON), id)
	if err != nil {
		apiError(c, "更新失败")
		return
	}
	logOperation(getUserID(c), "update_exposure", strconv.Itoa(id), req)
	apiSuccess(c, gin.H{"id": id, "updated": true})
}

// 需要在 gin_server.go 的 plans 路由组中添加:
// pl.GET("/:id/detail", handlePlanDetail)
// pl.GET("/:id/hourly", handlePlanHourly)
// pl.GET("/:id/conversions", handlePlanConversions)
// pl.PUT("/:id/exposure", handlePlanExposureUpdate)
