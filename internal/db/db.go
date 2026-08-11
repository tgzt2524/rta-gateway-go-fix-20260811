package db

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

var pool *sql.DB

// Init 初始化 MySQL 连接池
func Init(dsn string) error {
	var err error
	pool, err = sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("mysql open: %w", err)
	}
	pool.SetMaxOpenConns(50)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(5 * time.Minute)
	pool.SetConnMaxIdleTime(5 * time.Minute)

	if err := pool.Ping(); err != nil {
		return fmt.Errorf("mysql ping: %w", err)
	}
	// 显式设置 MySQL 会话时区为北京时间, 确保所有连接一致
	pool.Exec("SET time_zone = '+08:00'")
	log.Printf("[db] connected to MySQL (timezone: Asia/Shanghai)")
	return nil
}

// Get 获取数据库连接池
func Get() *sql.DB {
	return pool
}

// Close 关闭连接池
func Close() {
	if pool != nil {
		pool.Close()
	}
}
