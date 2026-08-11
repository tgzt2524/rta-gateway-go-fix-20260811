package admin

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"
	"rta-gateway/internal/db"
)

// PlanTreeNode 广告主节点 (树根)
type PlanTreeNode struct {
	ID       int           `json:"id"`
	Name     string        `json:"name"`
	Adapter  string        `json:"adapter"`
	URL      string        `json:"url"`
	Products []ProductNode `json:"products"`
}
type ProductNode struct {
	ID      int             `json:"id"`
	Name    string          `json:"name"`
	Config  json.RawMessage `json:"config"`
	Enabled bool            `json:"enabled"`
	Plans   []PlanItem      `json:"plans"`
}
type PlanItem struct {
	ID          int             `json:"id"`
	Name         string          `json:"name"`
	ChannelID    int             `json:"channel_id"`
	ChannelName  string          `json:"channel_name"`
	DeliveryFID  string          `json:"delivery_fid"`
	RtaPath      string          `json:"rta_path"`
	Method       string          `json:"method"`
	TimeoutMs    int             `json:"timeout_ms"`
	TestConfig   json.RawMessage `json:"test_config"`
	Enabled      bool            `json:"enabled"`
}
type planRequest struct {
	ProductID    int             `json:"product_id"`
	ChannelID    int             `json:"channel_id"`
	Name         string          `json:"name"`
	DeliveryFID  string          `json:"delivery_fid"`
	Method       string          `json:"method"`
	TimeoutMs    int             `json:"timeout_ms"`
	TestConfig   json.RawMessage `json:"test_config"`
	Enabled      *bool           `json:"enabled"`
}

func planDefaults(req *planRequest) (method string, timeoutMs int, enabled bool) {
	enabled = true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	method = req.Method
	if method == "" {
		method = "POST"
	}
	timeoutMs = req.TimeoutMs
	if timeoutMs == 0 {
		timeoutMs = 200
	}
	return
}

func genRtaPath(d *sql.DB, channelID int, deliveryFID string) (string, error) {
	var channelName string
	if err := d.QueryRow("SELECT name FROM channels WHERE id=?", channelID).Scan(&channelName); err != nil {
		return "", fmt.Errorf("渠道不存在")
	}
	return fmt.Sprintf("/rta/%s/%s", channelName, deliveryFID), nil
}

// GET /api/plans — 返回树形结构 (广告主→产品→投放计划)
func handleListPlans(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rows, err := d.Query(`
		SELECT cu.id, cu.name, cu.adapter, cu.url,
		       p.id, p.name, p.config, p.enabled,
		       dp.id, dp.name, dp.channel_id, c.name,
		       dp.delivery_fid, dp.rta_path, dp.method, dp.timeout_ms, dp.test_config, dp.enabled
		FROM customers cu
		LEFT JOIN products p ON p.customer_id = cu.id
		LEFT JOIN delivery_plans dp ON dp.product_id = p.id
		LEFT JOIN channels c ON dp.channel_id = c.id
		ORDER BY cu.id, p.id, dp.id`)
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()
	custMap := make(map[int]int)
	prodMap := make(map[int]int)
	var tree []PlanTreeNode
	for rows.Next() {
		var (
			customerID                                                       int
			customerName, custAdapter, custURL                              string
			productID, planID, channelID, timeoutMs                         sql.NullInt64
			productName, productCfg, planName, channelName                   sql.NullString
			deliveryFID, rtaPath, method, testCfg                            sql.NullString
			productEn, planEn                                                sql.NullBool
		)
		if err := rows.Scan(
			&customerID, &customerName, &custAdapter, &custURL,
			&productID, &productName, &productCfg, &productEn,
			&planID, &planName, &channelID, &channelName,
			&deliveryFID, &rtaPath, &method, &timeoutMs, &testCfg, &planEn,
		); err != nil {
			log.Printf("[admin] scan plan tree: %v", err)
			continue
		}
		custIdx, ok := custMap[customerID]
		if !ok {
			custIdx = len(tree)
			tree = append(tree, PlanTreeNode{
				ID: customerID, Name: customerName, Adapter: custAdapter, URL: custURL, Products: []ProductNode{},
			})
			custMap[customerID] = custIdx
		}
		if productID.Valid {
			prodKey := int(productID.Int64)
			prodIdx, ok := prodMap[prodKey]
			if !ok {
				prodIdx = len(tree[custIdx].Products)
				tree[custIdx].Products = append(tree[custIdx].Products, ProductNode{
					ID: prodKey, Name: productName.String, Config: toJSONRaw(productCfg), Enabled: productEn.Bool, Plans: []PlanItem{},
				})
				prodMap[prodKey] = prodIdx
			}
			if planID.Valid {
				tree[custIdx].Products[prodIdx].Plans = append(tree[custIdx].Products[prodIdx].Plans, PlanItem{
					ID: int(planID.Int64), Name: planName.String, ChannelID: int(channelID.Int64),
					ChannelName: channelName.String, DeliveryFID: deliveryFID.String, RtaPath: rtaPath.String,
					Method: method.String, TimeoutMs: int(timeoutMs.Int64), TestConfig: toJSONRaw(testCfg), Enabled: planEn.Bool,
				})
			}
		}
	}
	if tree == nil {
		tree = []PlanTreeNode{}
	}
	apiSuccess(c, tree)
}

// POST /api/plans — 新增投放计划, 自动生成 rta_path
func handleCreatePlan(c *gin.Context) {
	var req planRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	if req.Name == "" || req.ProductID == 0 || req.ChannelID == 0 {
		apiError(c, "名称、产品ID、渠道ID不能为空")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rtaPath, err := genRtaPath(d, req.ChannelID, req.DeliveryFID)
	if err != nil {
		apiError(c, err.Error())
		return
	}
	method, timeoutMs, enabled := planDefaults(&req)
	result, err := d.Exec(
		`INSERT INTO delivery_plans (product_id, channel_id, name, delivery_fid, rta_path, method, timeout_ms, test_config, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		req.ProductID, req.ChannelID, req.Name, req.DeliveryFID, rtaPath, method, timeoutMs, toJSONString(req.TestConfig), enabled,
	)
	if err != nil {
		apiError(c, "创建失败: "+err.Error())
		return
	}
	id, _ := result.LastInsertId()
	logOperation(getUserID(c), "create_plan", req.Name, req)
	apiSuccess(c, gin.H{"id": id, "rta_path": rtaPath})
}

// PUT /api/plans/:id — 编辑投放计划
func handleUpdatePlan(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	var req planRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rtaPath, err := genRtaPath(d, req.ChannelID, req.DeliveryFID)
	if err != nil {
		apiError(c, err.Error())
		return
	}
	method, timeoutMs, enabled := planDefaults(&req)
	_, err = d.Exec(
		`UPDATE delivery_plans SET product_id=?, channel_id=?, name=?, delivery_fid=?, rta_path=?, method=?, timeout_ms=?, test_config=?, enabled=? WHERE id=?`,
		req.ProductID, req.ChannelID, req.Name, req.DeliveryFID, rtaPath, method, timeoutMs, toJSONString(req.TestConfig), enabled, id,
	)
	if err != nil {
		apiError(c, "更新失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "update_plan", strconv.Itoa(id), req)
	apiSuccess(c, gin.H{"id": id, "rta_path": rtaPath})
}

// DELETE /api/plans/:id — 删除投放计划
func handleDeletePlan(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	if _, err := d.Exec("DELETE FROM delivery_plans WHERE id=?", id); err != nil {
		apiError(c, "删除失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "delete_plan", strconv.Itoa(id), nil)
	apiSuccess(c, gin.H{"id": id})
}

// POST /api/plans/:id/toggle — 开关投放计划
func handleTogglePlan(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	var current bool
	if err := d.QueryRow("SELECT enabled FROM delivery_plans WHERE id=?", id).Scan(&current); err != nil {
		apiError(c, "计划不存在")
		return
	}
	newVal := !current
	if _, err := d.Exec("UPDATE delivery_plans SET enabled=? WHERE id=?", newVal, id); err != nil {
		apiError(c, "切换失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "toggle_plan", strconv.Itoa(id), gin.H{"enabled": newVal})
	apiSuccess(c, gin.H{"id": id, "enabled": newVal})
}
