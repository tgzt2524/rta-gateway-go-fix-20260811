package admin

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"rta-gateway/internal/db"
)

const minJWTSecretLength = 32

// ValidateAuthConfig validates secrets before the admin server is started.
func ValidateAuthConfig() error {
	secret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(secret) < minJWTSecretLength {
		return fmt.Errorf("JWT_SECRET must be set and contain at least %d characters", minJWTSecretLength)
	}
	return nil
}

func jwtSecretKey() ([]byte, error) {
	if err := ValidateAuthConfig(); err != nil {
		return nil, err
	}
	return []byte(os.Getenv("JWT_SECRET")), nil
}

// JWTClaims JWT 载荷
type JWTClaims struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// generateToken 生成 JWT token, 24小时过期
func generateToken(userID int, username, role string) (string, error) {
	secret, err := jwtSecretKey()
	if err != nil {
		return "", err
	}
	claims := JWTClaims{
		UserID:   userID,
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "rta-gateway",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// parseToken 解析并验证 JWT token
func parseToken(tokenString string) (*JWTClaims, error) {
	secret, err := jwtSecretKey()
	if err != nil {
		return nil, err
	}
	claims := &JWTClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("非预期的签名方法: %v", token.Header["alg"])
		}
		return secret, nil
	})
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("token无效")
	}
	return claims, nil
}

// ===== 认证接口 =====

// POST /api/auth/login — 用户登录, 返回 JWT token
func handleLogin(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		apiError(c, "参数错误")
		return
	}
	d := db.Get()
	if d == nil {
		apiError(c, "数据库未初始化")
		return
	}
	// 从 users 表查询用户
	var (
		userID       int
		passwordHash string
		role         string
	)
	err := d.QueryRow(
		"SELECT id, password_hash, role FROM users WHERE username = ?",
		req.Username,
	).Scan(&userID, &passwordHash, &role)
	if err != nil {
		if err == sql.ErrNoRows {
			apiError(c, "用户名或密码错误")
			return
		}
		apiError(c, "查询用户失败")
		return
	}
	// 验证 bcrypt 密码
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		apiError(c, "用户名或密码错误")
		return
	}
	// 生成 JWT token
	token, err := generateToken(userID, req.Username, role)
	if err != nil {
		apiError(c, "生成token失败")
		return
	}
	// 记录操作日志
	logOperation(userID, "login", req.Username, nil)
	apiSuccess(c, gin.H{
		"token":    token,
		"username": req.Username,
		"role":     role,
	})
}

// POST /api/auth/logout — 用户登出
func handleLogout(c *gin.Context) {
	uid := getUserID(c)
	username, _ := c.Get("username")
	logOperation(uid, "logout", username.(string), nil)
	apiSuccess(c, gin.H{"msg": "已登出"})
}

// GET /api/auth/me — 获取当前用户信息
func handleMe(c *gin.Context) {
	uid := getUserID(c)
	username, _ := c.Get("username")
	role, _ := c.Get("role")
	apiSuccess(c, gin.H{
		"user_id":  uid,
		"username": username,
		"role":     role,
	})
}
