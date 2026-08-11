package admin

import (
	"database/sql"
	"encoding/json"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"rta-gateway/internal/db"
)

// Channel 媒体响应结构
type Channel struct {
	ID             int             `json:"id"`
	Name           string          `json:"name"`
	DisplayName    string          `json:"display_name"`
	Protocol       string          `json:"protocol"`
	Method         string           `json:"method"`
	ClickParamMap  json.RawMessage `json:"click_param_map"`
	CallbackParams json.RawMessage `json:"callback_params"`
	AdapterName    string          `json:"adapter_name"`
	Enabled        bool            `json:"enabled"`
	CreatedAt      string          `json:"created_at"`
}

// channelRequest 媒体请求结构
type channelRequest struct {
	Name           string          `json:"name"`
	DisplayName    string          `json:"display_name"`
	Protocol       string          `json:"protocol"`
	Method         string          `json:"method"`
	ClickParamMap  json.RawMessage `json:"click_param_map"`
	CallbackParams json.RawMessage `json:"callback_params"`
	AdapterName    string          `json:"adapter_name"`
	Enabled        *bool           `json:"enabled"`
}

// GET /api/channels — 媒体列表
func handleListChannels(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rows, err := d.Query(
		`SELECT id, name, display_name, protocol, method, click_param_map, callback_params, adapter_name, enabled, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM channels ORDER BY id`,
	)
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()
	var list []Channel
	for rows.Next() {
		var ch Channel
		var clickMap, cbParams sql.NullString
		if err := rows.Scan(&ch.ID, &ch.Name, &ch.DisplayName, &ch.Protocol, &ch.Method, &clickMap, &cbParams, &ch.AdapterName, &ch.Enabled, &ch.CreatedAt); err != nil {
			log.Printf("[admin] scan channel: %v", err)
			continue
		}
		ch.ClickParamMap = toJSONRaw(clickMap)
		ch.CallbackParams = toJSONRaw(cbParams)
		list = append(list, ch)
	}
	if list == nil {
		list = []Channel{}
	}
	apiSuccess(c, list)
}

// POST /api/channels — 新增媒体
func handleCreateChannel(c *gin.Context) {
	var req channelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	if req.Name == "" || req.Protocol == "" {
		apiError(c, "名称和协议不能为空")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	method := req.Method
	if method == "" {
		method = "POST"
	}
	result, err := d.Exec(
		`INSERT INTO channels (name, display_name, protocol, method, click_param_map, callback_params, adapter_name, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		req.Name, req.DisplayName, req.Protocol, method, toJSONString(req.ClickParamMap), toJSONString(req.CallbackParams), req.AdapterName, enabled,
	)
	if err != nil {
		apiError(c, "创建失败: "+err.Error())
		return
	}
	id, _ := result.LastInsertId()
	logOperation(getUserID(c), "create_channel", req.Name, req)
	apiSuccess(c, gin.H{"id": id, "name": req.Name})
}

// PUT /api/channels/:id — 编辑媒体
func handleUpdateChannel(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	var req channelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	method := req.Method
	if method == "" {
		method = "POST"
	}
	_, err = d.Exec(
		`UPDATE channels SET name=?, display_name=?, protocol=?, method=?, click_param_map=?, callback_params=?, adapter_name=?, enabled=? WHERE id=?`,
		req.Name, req.DisplayName, req.Protocol, method, toJSONString(req.ClickParamMap), toJSONString(req.CallbackParams), req.AdapterName, enabled, id,
	)
	if err != nil {
		apiError(c, "更新失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "update_channel", strconv.Itoa(id), req)
	apiSuccess(c, gin.H{"id": id})
}

// DELETE /api/channels/:id — 删除媒体
func handleDeleteChannel(c *gin.Context) {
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
	_, err = d.Exec("DELETE FROM channels WHERE id=?", id)
	if err != nil {
		apiError(c, "删除失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "delete_channel", strconv.Itoa(id), nil)
	apiSuccess(c, gin.H{"id": id})
}
