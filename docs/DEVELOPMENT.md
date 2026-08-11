# RTA 广告竞价网关系统 — 开发文档

> **版本**: v2.0 | **日期**: 2026-07-02 | **作者**: Hermes Agent  
> **语言**: Go 1.21+ | **框架**: fasthttp | **存储**: Redis + JSON 文件

---

## 目录

1. [系统概览](#1-系统概览)
2. [架构设计](#2-架构设计)
3. [RTA Gateway（竞价网关）](#3-rta-gateway竞价网关)
4. [Click Tracker（点击追踪）](#4-click-tracker点击追踪)
5. [Dashboard（管理面板）](#5-dashboard管理面板)
6. [配置说明](#6-配置说明)
7. [数据流详解](#7-数据流详解)
8. [关键映射表](#8-关键映射表)
9. [部署运维](#9-部署运维)
10. [常见问题与踩坑](#10-常见问题与踩坑)

---

## 1. 系统概览

### 1.1 业务背景

本系统是一个 **RTA（Real-Time API）广告竞价网关**，用于连接**广告渠道**（如趣头条、荣耀、极乘）和**广告客户 DSP**（如炫逸、微博、yyocpx）。

核心功能：
- 接收渠道的实时竞价请求（QPS ~3000-6000），转发给客户 DSP
- 接收渠道的点击回调，匹配到对应的竞价请求
- 接收客户 DSP 的转化回调，翻译格式后回传给渠道
- 提供实时数据面板

### 1.2 服务组件

| 服务 | 端口 | 功能 |
|---|---|---|
| RTA Gateway | :8082 | 竞价请求处理、转发、Redis 写入 |
| Click Tracker | :9091 | 点击接收、Redis 查询、转化回调 |
| Admin API | :9090 | 统计查询、路由管理、Debug |
| Nginx | :80/443 | 反向代理、SSL 终结 |
| Redis | :6379 | OAID→req_id 映射缓存 |

### 1.3 对接的外部系统

| 系统 | 角色 | 协议 | 端点 |
|---|---|---|---|
| 趣头条 | 渠道 | Protobuf (cpc_rta_v7.12) | 他们调我们 |
| 炫逸 | 客户 DSP | HTTP GET | `adrta.vigorousxy.com/rta` |
| 炫逸（点击） | 客户 DSP | HTTP GET | `adapi.himey.com.cn/click` |
| 趣头条（回调） | 渠道回调 | HTTP GET | `trace-api.aiclk.com/...` |

---

## 2. 架构设计

### 2.1 适配器模式（核心架构）

系统的核心设计是 **适配器模式（Adapter Pattern）**，分为两层：

```
渠道请求 → [渠道适配器] → 标准格式 → [客户适配器] → 客户请求
客户响应 → [客户适配器] → 标准格式 → [渠道适配器] → 渠道响应
```

**渠道适配器**（Channel Adapter）：解析各渠道的请求格式，构建渠道要求的响应格式。
**客户适配器**（Customer Adapter）：构建客户 DSP 要求的请求格式，解析客户的响应。

### 2.2 目录结构

```
rta-gateway-go/                     # 主项目
├── cmd/server/main.go              # 入口
├── configs/routes.yaml             # 路由配置（核心！）
├── internal/
│   ├── handler/handler.go          # 请求处理主流程
│   ├── proxy/proxy.go              # HTTP 代理 + 连接池 + 熔断
│   ├── config/config.go            # 配置加载
│   ├── model/canonical.go          # 标准数据模型
│   ├── registry/registry.go        # 适配器注册中心
│   ├── redis/redis.go              # Redis 客户端
│   ├── admin/                      # 管理 API + 统计
│   │   ├── handler.go              # API 端点
│   │   ├── stats.go                # 实时统计
│   │   └── daily.go                # 每日统计
│   └── adapter/
│       ├── base.go                 # 适配器接口定义
│       ├── channel/                # 渠道适配器
│       │   ├── qtt.go              # 趣头条 Protobuf
│       │   ├── honor.go            # 荣耀 JSON
│       │   └── jicheng.go          # 极乘 GET
│       └── customer/               # 客户适配器
│           ├── xuany.go            # 炫逸 GET
│           ├── weibo.go            # 微博 Protobuf
│           ├── weibo_proto.go      # 微博签名
│           └── yyocpx.go           # yyocpx JSON

click-tracker/                      # 点击追踪服务
├── cmd/server/main.go
├── configs/config.yaml
└── internal/
    ├── handler/
    │   ├── handler.go              # 点击/转化处理
    │   └── dashboard.go            # 面板 HTML
    ├── forwarder/forwarder.go      # 炫逸点击转发
    ├── store/store.go              # JSON 文件存储
    ├── redis/redis.go              # Redis 查询
    └── config/config.go            # 配置
```

### 2.3 适配器接口

```go
// 渠道适配器：解析渠道请求，构建渠道响应
type ChannelAdapter interface {
    ParseRequest(raw []byte) (*CanonicalRequest, error)
    BuildResponse(*CanonicalResponse) ([]byte, error)
}

// 客户适配器：构建客户请求，解析客户响应
type CustomerAdapter interface {
    BuildRequest(*CanonicalRequest) (body []byte, contentType string, err error)
    ParseResponse(raw []byte) (*CanonicalResponse, error)
}
```

---

## 3. RTA Gateway（竞价网关）

### 3.1 请求处理流程

```
1. 接收 HTTP 请求（Protobuf/JSON/GET 参数）
2. 根据 URL 路径匹配路由配置（routes.yaml）
3. 调用渠道适配器 ParseRequest → CanonicalRequest
4. 写入 Redis: OAID_MD5 → req_id（供 Click Tracker 使用）
5. 调用客户适配器 BuildRequest → 客户格式
6. 通过 proxy.Pool.Forward 转发到客户 DSP
7. 调用客户适配器 ParseResponse → CanonicalResponse
8. 调用渠道适配器 BuildResponse → 渠道格式
9. 返回响应给渠道
```

### 3.2 handler.go 关键代码路径

```go
func (h *Handler) Handle(route RouteConfig, channelBody []byte, clientIP string) ([]byte, int) {
    // ① 渠道 → 标准格式
    ch := h.reg.GetChannel(route.ChannelAdapter)
    canonicalReq, _ := ch.ParseRequest(channelBody)

    // ② 写 Redis（在转发之前！即使转发失败，Redis 已写入）
    redisKey := canonicalReq.Device.OAIDMD5
    if redisKey == "" {
        redisKey = canonicalReq.Device.IMEIMD5
    }
    if h.redis != nil && redisKey != "" {
        h.redis.SetOaidMapping(redisKey, &OaidMapping{
            ReqID: canonicalReq.RequestID,
            PID:   customerPID(route),
        })
    }

    // ③ 标准格式 → 客户格式
    cu := h.reg.GetCustomer(route)
    customerBody, contentType, _ := cu.BuildRequest(canonicalReq)

    // ④ 转发到客户 DSP
    respBody, statusCode, err := h.proxy.Forward(route, customerBody, contentType, headers)

    // ⑤ 客户格式 → 标准格式
    canonicalResp, _ := cu.ParseResponse(respBody)

    // ⑥ 标准格式 → 渠道格式
    channelResp, _ := ch.BuildResponse(canonicalResp)
    return channelResp, 200
}
```

### 3.3 proxy.go 连接池配置

```go
Client: &fasthttp.Client{
    MaxConnsPerHost:     2000,    // 每 host 最大连接数
    MaxIdleConnDuration: 30 * time.Second,
    ReadTimeout:         10 * time.Second,
}
```

**连接池大小计算**：
```
所需并发连接 = QPS × 平均延迟
例: 6400 QPS × 0.07s = 448 → 设 2000 安全
```

**熔断器**：阈值 20 次失败 → 熔断 10 秒后恢复。

### 3.4 炫逸适配器（xuany.go）

炫逸使用 HTTP GET 请求，参数全部放在 URL query string：

```
GET http://adrta.vigorousxy.com/rta?
  pid=12057&
  request_id=xxx&
  oaid_md5=xxx&
  imei_md5=xxx&
  ip=xxx&
  ua=xxx&
  model=xxx&
  os=android
```

响应格式：
```json
{
  "code": 200,
  "data": {
    "bid_type": 1,    // 0=不参竞, 1=参竞
    "request_id": "xxx"
  }
}
```

### 3.5 趣头条适配器（qtt.go）

**请求格式**：Protobuf，解析字段：
- field 1: req_id
- field 3: device
  - field 1: os
  - field 2: dev_id (repeated) — 含 oaid/imei/idfa
  - field 3: ip
  - field 4: useragent
  - field 6: model

**响应格式**：Protobuf，构建字段：

| Field | 内容 | 说明 |
|---|---|---|
| 1 (varint) | status_code | 1=放弃竞价, 0=参竞 |
| 4 (varint) | cost_time | 处理耗时毫秒 |
| 5 (string) | strategy_id | 产品 PID（如 "12057"） |
| 10 (varint) | success | 固定 1 |

**关键**：field 4 单位是毫秒（proto 注释写"秒"是错的，以 PDF 文档为准）。

---

## 4. Click Tracker（点击追踪）

### 4.1 点击处理流程

```
趣头条点击回调 → /click/qtt/{pid}
  ↓
1. 解析参数: oaid, oaidmd5, imeimd5, callback_url, ip, ua, model
  ↓
2. Redis 查询: oaidmd5 → req_id (或 imeimd5 兜底)
  ↓
3. 转发到炫逸点击接口:
   GET https://adapi.himey.com.cn/click?
     pid=12057&
     request_id=xxx&     ← 从 Redis 查到的
     oaid_md5=xxx&
     callback=...        ← 替换为我们的 xuany-callback 端点
  ↓
4. 存储点击事件到 JSON 文件
```

### 4.2 转化处理流程

```
炫逸转化回调 → /api/xuany-callback?oaid_md5=xxx&event_type=1
  ↓
1. 根据 oaid_md5 查找点击事件（JSON 文件）
  ↓
2. 翻译 event_type → op2:
   炫逸: 1=激活 2=注册 3=付费 4=次留
   → 趣头条: 0=激活 1=注册 2=付费 6=次留
  ↓
3. 转发到趣头条原始 callback_url?op2=0
  ↓
4. 记录转化统计
```

### 4.3 为什么需要翻译回调

炫逸和趣头条使用**不同的字段名和枚举值**来表示相同的事件：
- 炫逸用 `event_type=1`（激活），趣头条用 `op2=0`（激活）
- 直接透传不可行，必须中间翻译

这是对接不同系统时最容易出错的地方，**绝不能假设字段名相似就是同一种格式**。

### 4.4 存储设计

使用 JSON 文件（非 MySQL），两个文件：

**click_events.db**：点击事件数组
```json
[
  {
    "id": 1,
    "oaid": "...",
    "oaid_md5": "...",
    "req_id": "...",
    "channel": "qtt",
    "pid": 12057,
    "callback_url": "https://trace-api.aiclk.com/...",
    "forwarded_to": "https://adapi.himey.com.cn/click?...",
    "created_at": 1782974878
  }
]
```

**click_events.db.conv**：转化计数
```json
{"12057": {"1": 10, "2": 3}}
```
键：产品 PID，值：event_type → 次数。

### 4.5 Redis 映射

**写入**（RTA Gateway）：
```
Key:   oaid_md5 值（如 "b35d0d0b87bc53a9870f02fa3ecf5b5d"）
Value: {"req_id": "...", "pid": 12057, "channel": "qtt"}
TTL:   600 秒（10 分钟）
```

**读取**（Click Tracker）：
```
1. 用 oaidmd5 查 Redis
2. 如果没查到（用户没有 oaid）→ 用 imeimd5 查
3. 如果还查不到 → 点击事件 req_id 为空
```

**为什么有 4% 的点击匹配不到 req_id**：
- RTA Gateway 重启期间，RTA 请求被拒，Redis 未写入
- 网络丢包
- QTT 独立发送的点击（未经 RTA 竞价）
- 96% 匹配率属于正常范围

---

## 5. Dashboard（管理面板）

### 5.1 数据来源

面板是一个单页 HTML（Go const 字符串，不需要前端构建），通过 JS fetch 调用以下 API：

| API 端点 | 提供方 | 数据 |
|---|---|---|
| /api/stats | RTA Admin :9090 | 实时路由统计 |
| /api/cumul-stats | RTA Admin | 累计统计 |
| /api/daily-stats | RTA Admin | 今日统计 |
| /api/routes | RTA Admin | 路由配置+开关 |
| /api/click-stats | Click Tracker :9091 | 点击统计+转化 |
| /api/clicks | Click Tracker | 最近点击事件 |

### 5.2 面板功能

- 每日/累计 RTA 统计卡片
- 产品汇总表（RTA请求、竞价Y/N、超时率、点击、转化）
- 路由开关（投放中/已关闭）
- 点击事件列表（最近 30 条）
- 5 秒自动刷新

---

## 6. 配置说明

### 6.1 routes.yaml（RTA Gateway 核心配置）

```yaml
routes:
  - name: "趣头条-炫逸(红果)"         # 路由名（唯一）
    channel_path: "/rta/qtt/xy/hongguo" # 匹配的 URL 路径
    channel_adapter: "qtt"             # 渠道适配器
    customer_adapter: "xy"             # 客户适配器
    customer_url: "http://adrta.vigorousxy.com/rta"  # 客户 DSP URL
    customer_config:
      pid: 12057                       # 产品 ID
      test_imei_map:                   # 联调用，生产流量不受影响
        "0f46a54...": "bid"
    timeout_ms: 500                    # 转发超时（毫秒）
    debug: false                       # 调试模式（打印原始请求）
    method: "GET"                      # HTTP 方法
```

### 6.2 全局配置

```yaml
global:
  max_connections: 2000             # 总连接池上限
  max_connections_per_host: 2000    # 每 host 连接上限
  keepalive_timeout: 30             # 空闲连接保持（秒）
  fallback_status_code: 204         # 熔断时返回的状态码

redis:
  addr: "127.0.0.1:6379"
  password: ""
  db: 0
```

### 6.3 Click Tracker 配置

```yaml
xuany_products:
  - pid: 12057
    name: "红果漫剧"
    click_url: "https://adapi.himey.com.cn/click"
  - pid: 12056
    name: "番茄免费小说"
    click_url: "https://adapi.himey.com.cn/click"
```

---

## 7. 数据流详解

### 7.1 完整端到端流程

```
用户点击广告
  ↓
趣头条发起 RTA 竞价请求（Protobuf）
  ↓
Nginx → RTA Gateway (:8082)
  ↓ [渠道适配器] 解析 Protobuf → 标准格式
  ↓ [写 Redis] OAID_MD5 → req_id
  ↓ [客户适配器] 标准格式 → 炫逸 GET URL
  ↓ [HTTP 转发] → adrta.vigorousxy.com/rta
  ↓ [客户适配器] 解析炫逸 JSON → 标准格式
  ↓ [渠道适配器] 标准格式 → Protobuf
  ↓
返回趣头条（status_code + strategy_id + cost_time）
  ↓
--- 用户下载并打开 App ---
  ↓
趣头条发起点击回调（HTTP GET，无 req_id）
  ↓
Nginx → Click Tracker (:9091)
  ↓ [Redis 查询] OAID_MD5 → req_id（补全）
  ↓ [转发] → adapi.himey.com.cn/click
  ↓ [存储] 点击事件 → JSON 文件
  ↓
--- 用户激活 App ---
  ↓
炫逸转化回调（event_type=1）
  ↓
Click Tracker (:9091) /api/xuany-callback
  ↓ [翻译] event_type=1 → op2=0
  ↓ [查找] 点击事件 → callback_url
  ↓ [转发] → trace-api.aiclk.com?op2=0
  ↓ [记录] 转化统计
```

### 7.2 时序关系

```
T0:     RTA 竞价 → Redis 写入 oaid→req_id（TTL 10 分钟）
T1-T9:  用户点击广告 → Click Tracker 查询 Redis
T10-TN: 用户激活 → 炫逸回调 → Click Tracker 翻译回传
```

关键约束：**点击必须在 RTA 请求后 10 分钟内发生**，否则 Redis 映射过期。

---

## 8. 关键映射表

### 8.1 炫逸 ↔ 趣头条 转化事件映射

| 炫逸 event_type | 含义 | 趣头条 op2 |
|---|---|---|
| 1 | 激活 | 0 |
| 2 | 注册 | 1 |
| 3 | 付费 | 2 |
| 4 | 次留 | 6 |

### 8.2 炫逸 bid_type → 我们的处理

| bid_type | 含义 | Handler 行为 |
|---|---|---|
| 1 | 参竞 | Bid=true，返回 strategy_id |
| 0 | 不参竞 | Bid=false，仍返回 strategy_id（趣头条要求） |

### 8.3 趣头条 Protobuf 响应字段

| Field | 类型 | 内容 | 备注 |
|---|---|---|---|
| 1 | varint | status_code | 0=参竞 1=放弃 |
| 4 | varint | cost_time | **毫秒**（非秒） |
| 5 | string | strategy_id | 产品 PID |
| 10 | varint | success | 固定 1 |

---

## 9. 部署运维

### 9.1 服务器信息

| 项目 | 值 |
|---|---|
| 服务器 | 腾讯云上海 124.221.166.120 |
| OS | TencentOS 4 |
| 域名 | rta.qianyichuanmei.com.cn |
| SSH Key | ~/rta-gateway/RTA_BJ_Key.pem |

### 9.2 systemd 服务

```ini
# /etc/systemd/system/rta-gateway.service
ExecStart=/opt/rta-gateway/bin/rta-gateway -config /opt/rta-gateway/configs/routes.yaml -addr :8082
User=rta
Restart=always

# /etc/systemd/system/click-tracker.service
ExecStart=/opt/click-tracker/bin/click-tracker -config /opt/click-tracker/configs/config.yaml
User=rta
Restart=always
```

### 9.3 Nginx 配置原则

**只加不删不改**。添加新的 location 块时：
- 不修改已有的 upstream 和 location
- 新路由用新的 location + upstream

```nginx
# 趣头条 → 炫逸
location ~ ^/rta/qtt/xy/ {
    proxy_pass http://rta_gateway;
}
# 点击回调
location /click/ {
    proxy_pass http://click_tracker;
}
# 转化回调
location /api/xuany-callback {
    proxy_pass http://click_tracker;
}
# 管理面板
location /dashboard {
    proxy_pass http://click_tracker;
}
```

### 9.4 部署流程

```bash
# 1. 编译
cd /path/to/rta-gateway-go
go build -o bin/rta-gateway ./cmd/server/

# 2. 上传
scp bin/rta-gateway root@server:/opt/rta-gateway/bin/
scp configs/routes.yaml root@server:/opt/rta-gateway/configs/

# 3. 重启
ssh root@server "systemctl restart rta-gateway"

# 4. 验证
curl -sk https://rta.qianyichuanmei.com.cn/api/stats
```

### 9.5 日志

```bash
# 查看实时日志
journalctl -u rta-gateway -f
journalctl -u click-tracker -f

# 查看错误
journalctl -u rta-gateway --no-pager | grep ERR

# 日志格式
[路由名] 客户端IP Y/N 延迟ms | req=request_id oaid=oaid_md5 pid=产品ID cust=HTTP状态码
```

### 9.6 数据清理

每天定时清理点击事件文件（超过 100MB 时保留最近 50K 条）：
```bash
# crontab
0 3 * * * /opt/click-tracker/cleanup.sh
```

---

## 10. 常见问题与踩坑

### 10.1 连接池耗尽

**现象**：日志出现大量 `no free connections available to host`

**原因**：QPS 超过连接池容量。计算：`所需连接 = QPS × 平均延迟`

**解决**：增大 `max_connections_per_host`。当前 6400 QPS 需要 2000。

### 10.2 炫逸返回"广告计划不存在"

**现象**：所有 bid_type=0，日志显示 cust=200 但没有 Y

**原因**：炫逸侧未开通该产品的广告计划

**解决**：联系炫逸运营开通。代码没问题。

### 10.3 超时率偏高（~8%）

**现象**：timeout_rate 8-10%

**原因**：
- 绝大部分是炫逸服务器端过载（p50 正常但 p90 飙升）
- 我们的延迟分布 p50=66ms，不存在自身性能问题
- 跨城（上海→北京）骨干网偶发拥塞

**判断**：如果 p50 正常（<80ms），超时是下游问题。8-10% 在 RTA 行业可接受。

### 10.4 点击匹配率不高

**现象**：部分点击 req_id 为空

**原因**：
- RTA 请求超时时，Redis 已写入（代码在转发前写 Redis）
- 真正原因：RTA 请求根本没到（重启期间、网络丢包）
- 96% 匹配率正常

### 10.5 字段名陷阱

**对接不同系统时，绝不能因为字段名相似就假设是同一种格式。**

反例：
- 炫逸用 `event_type=1` 表示激活，趣头条用 `op2=0`
- 炫逸用 `androidid`（原值），趣头条只提供 `androidid_md5`（MD5）
- proto 注释写 cost_time 单位"秒"，实际 PDF 文档规定是"毫秒"

**必须拉出双方文档，逐字段对照。**

### 10.6 products 命名

注册客户适配器时用简短英文标识符：
- ✅ `"xy"`（炫逸）
- ❌ `"xuany"`（拼音，用户不接受）

---

## 附录：快速开发新适配器

### 添加新的渠道适配器

```go
// internal/adapter/channel/newchannel.go
type NewChannelAdapter struct{}

func (a *NewChannelAdapter) ParseRequest(raw []byte) (*model.CanonicalRequest, error) {
    // 解析渠道请求 → CanonicalRequest
    return &model.CanonicalRequest{
        RequestID: "...",
        Device: model.Device{
            OAIDMD5: "...",
            IMEIMD5: "...",
            IP:      "...",
            UA:      "...",
            Model:   "...",
        },
    }, nil
}

func (a *NewChannelAdapter) BuildResponse(cr *model.CanonicalResponse) ([]byte, error) {
    // CanonicalResponse → 渠道响应格式
    return []byte(`{"bid": true}`), nil
}
```

### 添加新的客户适配器

```go
// internal/adapter/customer/newcustomer.go
type NewCustomerAdapter struct {
    Config map[string]interface{}  // 来自 routes.yaml customer_config
}

func (a *NewCustomerAdapter) BuildRequest(cr *model.CanonicalRequest) ([]byte, string, error) {
    // CanonicalRequest → 客户请求格式
    url := fmt.Sprintf("%s?id=%s&oaid=%s", a.Config["base_url"], cr.RequestID, cr.Device.OAIDMD5)
    return []byte(url), "text/url", nil  // "text/url" 表示 GET 请求
}

func (a *NewCustomerAdapter) ParseResponse(raw []byte) (*model.CanonicalResponse, error) {
    // 客户响应 → CanonicalResponse
    return &model.CanonicalResponse{
        Bid:  true,
        Code: 200,
    }, nil
}
```

### 注册适配器

```go
// internal/registry/registry.go
func init() {
    // 渠道
    reg.RegisterChannel("newchannel", func() adapter.ChannelAdapter {
        return &channel.NewChannelAdapter{}
    })
    // 客户
    reg.RegisterCustomer("newcustomer", func(cfg map[string]interface{}) adapter.CustomerAdapter {
        return &customer.NewCustomerAdapter{Config: cfg}
    })
}
```

### 添加路由

```yaml
# configs/routes.yaml
- name: "新渠道-新客户"
  channel_path: "/rta/newchannel/newcustomer"
  channel_adapter: "newchannel"
  customer_adapter: "newcustomer"
  customer_url: "https://customer.example.com/api"
  customer_config:
    base_url: "https://customer.example.com/api"
    # 其他客户特定配置...
  timeout_ms: 500
  method: "GET"
```

---

> **文档维护**：本文档随系统演进更新。修改架构或新增功能后，请同步更新对应章节。
