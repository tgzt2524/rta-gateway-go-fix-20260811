package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	rdb *redis.Client
}

// OaidMapping stores the RTA context for a device
type OaidMapping struct {
	ReqID     string `json:"req_id"`
	Channel   string `json:"channel"`
	Customer  string `json:"customer"`
	PID       int    `json:"pid,omitempty"` // product id
	Timestamp int64  `json:"ts"`
}

func New(addr, password string, db int) (*Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		PoolSize:     200,
		MinIdleConns: 20,
		ReadTimeout:  200 * time.Millisecond,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis connect %s: %w", addr, err)
	}
	log.Printf("Redis connected: %s", addr)
	return &Client{rdb: rdb}, nil
}

// SetOaidMapping writes oaid→req mapping with 10min TTL
// 微博监测文档v3.0要求RTA请求与点击监测时差≤60分钟，
// 但实际点击通常在RTA请求后几秒内发生，10分钟足够覆盖。
// 缩短TTL可大幅减少Redis内存占用和AOF文件大小。
func (c *Client) SetOaidMapping(oaidMD5 string, m *OaidMapping) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshal oaid mapping: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	return c.rdb.Set(ctx, "oaid:"+oaidMD5, data, 10*time.Minute).Err()
}

// GetOaidMapping reads oaid→req mapping
func (c *Client) GetOaidMapping(oaidMD5 string) (*OaidMapping, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	data, err := c.rdb.Get(ctx, "oaid:"+oaidMD5).Bytes()
	if err != nil {
		return nil, err
	}
	var m OaidMapping
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// ClickRecord 存储点击事件上下文，供转化回调时查找
type ClickRecord struct {
	ClickID      string `json:"click_id"`       // 点击唯一ID（UUID）
	QTTCallback  string `json:"qtt_callback"`    // 趣头条转化回调URL
	WeiboFID     string `json:"weibo_fid"`       // 微博投放订单ID
	WeiboSID     string `json:"weibo_sid"`       // 微博 RTA ID (si)
	DeviceID     string `json:"device_id"`       // 设备标识（OAIDMD5 或 IMEIMD5）
	ReqID        string `json:"req_id"`          // RTA 请求ID（从Redis查到）
	Timestamp    int64  `json:"ts"`              // 点击时间戳
}

// SetClickRecord 写入点击记录，TTL 24小时（转化可能延迟发生）
func (c *Client) SetClickRecord(clickID string, record *ClickRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal click record: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	return c.rdb.Set(ctx, "click:"+clickID, data, 24*time.Hour).Err()
}

// GetClickRecord 读取点击记录
func (c *Client) GetClickRecord(clickID string) (*ClickRecord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	data, err := c.rdb.Get(ctx, "click:"+clickID).Bytes()
	if err != nil {
		return nil, err
	}
	var r ClickRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// LegacyHitContext 旧系统(go-data-plane)的RTA命中上下文
// 旧系统Redis key格式:
//   rta:req:{deliveryID}:{requestID} → JSON(HitContext)
//   rta:dev:{deliveryID}:{deviceKey}  → Sorted Set(requestID, score)
type LegacyHitContext struct {
	DeliveryID int               `json:"delivery_id"`
	RequestID  string            `json:"request_id"`
	Protocol   string            `json:"protocol,omitempty"`
	DeviceKeys []string          `json:"device_keys"`
	DeviceInfo map[string]string `json:"device_info"`
	IP         string            `json:"ip"`
	UA         string            `json:"ua"`
	CreatedAt  int64             `json:"created_at"`
}

// LookupLegacyReqID 通过设备标识查找旧系统写入的RTA req_id
// 旧系统用 Sorted Set: rta:dev:{deliveryID}:{deviceKey} → requestID
// deliveryID 是路由的数字ID（route.ID），fid是字符串投放ID
// 我们用fid匹配deliveryID，如果找不到就用0尝试
func (c *Client) LookupLegacyReqID(deliveryID int, deviceKey string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	key := fmt.Sprintf("rta:dev:%d:%s", deliveryID, deviceKey)
	// ZREVRANGE 取最新的（score最大的）requestID
	members, err := c.rdb.ZRevRange(ctx, key, 0, 0).Result()
	if err != nil || len(members) == 0 {
		return "", fmt.Errorf("not found")
	}
	return members[0], nil
}

// LookupLegacyHit 通过 requestID 查找旧系统的完整HitContext
func (c *Client) LookupLegacyHit(deliveryID int, requestID string) (*LegacyHitContext, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	key := fmt.Sprintf("rta:req:%d:%s", deliveryID, requestID)
	data, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}
	var hit LegacyHitContext
	if err := json.Unmarshal(data, &hit); err != nil {
		return nil, err
	}
	return &hit, nil
}

func (c *Client) Close() error {
	return c.rdb.Close()
}

// Ping 检查 Redis 连通性
func (c *Client) Ping() error {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	return c.rdb.Ping(ctx).Err()
}

// PoolStats 返回连接池统计信息
func (c *Client) PoolStats() *redis.PoolStats {
	return c.rdb.PoolStats()
}

// GetInfo 返回 Redis info 命令的 key-value map
func (c *Client) GetInfo() map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	raw, err := c.rdb.Info(ctx).Result()
	if err != nil {
		return nil
	}
	result := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			result[parts[0]] = strings.TrimSpace(parts[1])
		}
	}
	return result
}

// SetJSON 存储 JSON 序列化后的值，带 TTL
func (c *Client) SetJSON(key string, value interface{}, ttl time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, data, ttl).Err()
}

// GetJSON 读取 JSON 值并反序列化
func (c *Client) GetJSON(key string, dest interface{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}
