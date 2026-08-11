package admin

import (
	"database/sql"
	"encoding/json"
	"log"
	"strconv"

	"github.com/gin-gonic/gin"

	"rta-gateway/internal/db"
)

// Product 产品响应结构
type Product struct {
	ID         int             `json:"id"`
	CustomerID int             `json:"customer_id"`
	Name       string          `json:"name"`
	Config     json.RawMessage `json:"config"`
	Enabled    bool            `json:"enabled"`
	CreatedAt  string          `json:"created_at"`
}

// productRequest 产品请求结构
type productRequest struct {
	CustomerID int             `json:"customer_id"`
	Name       string          `json:"name"`
	Config     json.RawMessage `json:"config"`
	Enabled    *bool           `json:"enabled"`
}

// GET /api/products — 产品列表 (可选 customer_id 筛选)
func handleListProducts(c *gin.Context) {
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	customerID := c.Query("customer_id")
	var (
		rows *sql.Rows
		err  error
	)
	if customerID != "" {
		rows, err = d.Query(
			`SELECT id, customer_id, name, config, enabled, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM products WHERE customer_id=? ORDER BY id`,
			customerID,
		)
	} else {
		rows, err = d.Query(
			`SELECT id, customer_id, name, config, enabled, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s') FROM products ORDER BY id`,
		)
	}
	if err != nil {
		apiError(c, "查询失败")
		return
	}
	defer rows.Close()
	var list []Product
	for rows.Next() {
		var p Product
		var cfg sql.NullString
		if err := rows.Scan(&p.ID, &p.CustomerID, &p.Name, &cfg, &p.Enabled, &p.CreatedAt); err != nil {
			log.Printf("[admin] scan product: %v", err)
			continue
		}
		p.Config = toJSONRaw(cfg)
		list = append(list, p)
	}
	if list == nil {
		list = []Product{}
	}
	apiSuccess(c, list)
}

// POST /api/products — 新增产品
func handleCreateProduct(c *gin.Context) {
	var req productRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	if req.Name == "" || req.CustomerID == 0 {
		apiError(c, "名称和广告主ID不能为空")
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
	result, err := d.Exec(
		`INSERT INTO products (customer_id, name, config, enabled) VALUES (?, ?, ?, ?)`,
		req.CustomerID, req.Name, toJSONString(req.Config), enabled,
	)
	if err != nil {
		apiError(c, "创建失败: "+err.Error())
		return
	}
	id, _ := result.LastInsertId()
	logOperation(getUserID(c), "create_product", req.Name, req)
	apiSuccess(c, gin.H{"id": id, "name": req.Name})
}

// PUT /api/products/:id — 编辑产品
func handleUpdateProduct(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		apiError(c, "无效的ID")
		return
	}
	var req productRequest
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
	_, err = d.Exec(
		`UPDATE products SET customer_id=?, name=?, config=?, enabled=? WHERE id=?`,
		req.CustomerID, req.Name, toJSONString(req.Config), enabled, id,
	)
	if err != nil {
		apiError(c, "更新失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "update_product", strconv.Itoa(id), req)
	apiSuccess(c, gin.H{"id": id})
}

// DELETE /api/products/:id — 删除产品
func handleDeleteProduct(c *gin.Context) {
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
	_, err = d.Exec("DELETE FROM products WHERE id=?", id)
	if err != nil {
		apiError(c, "删除失败: "+err.Error())
		return
	}
	logOperation(getUserID(c), "delete_product", strconv.Itoa(id), nil)
	apiSuccess(c, gin.H{"id": id})
}
