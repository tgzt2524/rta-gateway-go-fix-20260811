package admin

import (
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"rta-gateway/internal/db"
)

// Customer 广告主响应结构
type Customer struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Adapter   string `json:"adapter"`
	URL       string `json:"url"`
	CreatedAt string `json:"created_at"`
}

// customerRequest 广告主请求结构
type customerRequest struct {
	Name    string `json:"name"`
	Adapter string `json:"adapter"`
	URL     string `json:"url"`
}

// GET /api/customers — 广告主列表
func handleListCustomers(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	rows, err := d.Query(
		`SELECT id, name, adapter, url, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM customers ORDER BY id`,
	)
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()
	var list []Customer
	for rows.Next() {
		var cu Customer
		if err := rows.Scan(&cu.ID, &cu.Name, &cu.Adapter, &cu.URL, &cu.CreatedAt); err != nil {
			log.Printf("[admin] scan customer: %v", err)
			continue
		}
		list = append(list, cu)
	}
	if list == nil {
		list = []Customer{}
	}
	apiSuccess(c, list)
}

// POST /api/customers — 新增广告主
func handleCreateCustomer(c *gin.Context) {
	var req customerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	if req.Name == "" || req.Adapter == "" {
		apiError(c, "名称和适配器不能为空")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	result, err := d.Exec(
		`INSERT INTO customers (name, adapter, url) VALUES (?, ?, ?)`,
		req.Name, req.Adapter, req.URL,
	)
	if err != nil {
		apiError(c, "创建失败: "+err.Error())
		return
	}
	id, _ := result.LastInsertId()
	logOperation(getUserID(c), "create_customer", req.Name, req)
	apiSuccess(c, gin.H{"id": id, "name": req.Name})
}

// PUT /api/customers/:id — 编辑广告主
func handleUpdateCustomer(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	var req customerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	_, err = d.Exec(
		`UPDATE customers SET name=?, adapter=?, url=? WHERE id=?`,
		req.Name, req.Adapter, req.URL, id,
	)
	if err != nil {
		apiError(c, "更新失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "update_customer", strconv.Itoa(id), req)
	apiSuccess(c, gin.H{"id": id})
}

// DELETE /api/customers/:id — 删除广告主
func handleDeleteCustomer(c *gin.Context) {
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
	_, err = d.Exec("DELETE FROM customers WHERE id=?", id)
	if err != nil {
		apiError(c, "删除失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "delete_customer", strconv.Itoa(id), nil)
	apiSuccess(c, gin.H{"id": id})
}
