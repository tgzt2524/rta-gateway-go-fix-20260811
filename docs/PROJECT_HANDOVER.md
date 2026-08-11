# RTA Gateway 项目交接说明

> 基线：`E:\GPT55\rta-gateway-go-fix-20260811`，核对日期 2026-08-11。本文以当前代码为事实来源；外部协议说明业务约束；历史设计只代表设计意图。

## 1. 项目解决什么问题

不同媒体和广告主的 RTA、点击和回调协议在传输格式、设备字段、签名、返回码和事件枚举上都不一致。本项目在两者之间提供协议适配和归因连接：

1. 接收媒体 RTA 请求并解析为 `CanonicalRequest`；
2. 按投放计划找到广告主适配器，构建其协议请求；
3. 在路由超时内调用广告主并把结果归一为 `CanonicalResponse`；
4. 按媒体协议构建竞价/不竞价响应；
5. 竞价命中后保存设备标识到 `request_id` 的映射；
6. 接收媒体点击，恢复原 RTA `request_id`，转发广告主点击监测并保存 `click_id`；
7. 接收广告主转化，用 `click_id` 找回媒体 `callback_url`，映射事件后回传媒体；
8. 提供配置、统计、点击、回调、磁盘和 AI 查询后台。

核心不变量是：同一用户同一投放链路中的 `request_id` 必须尽量贯穿 RTA、点击和广告主归因；`click_id` 必须稳定定位到唯一投放计划及媒体回调上下文。

## 2. 运行时架构

```mermaid
flowchart TB
    subgraph P["同一 Go 进程"]
      F["fasthttp :8080\nRTA / click / callback / report / health"]
      G["Gin :9090\n管理 API / 静态后台 / AI Chat"]
      REG["适配器注册表"]
      H["RTA Handler"]
      CH["Click/Callback Handler"]
      ASYNC["异步队列\n容量 500"]
      F --> H
      F --> CH
      H --> REG
      H --> ASYNC
      CH --> ASYNC
      G --> AI["LLM + RAG + 工具"]
    end
    H --> DSP["广告主 HTTP API"]
    CH --> DSP
    CH --> MEDIA["媒体 postback"]
    P <--> REDIS[(Redis)]
    P <--> MYSQL[(MySQL)]
    AI --> LLM["DeepSeek / Qwen API"]
```

### 2.1 端口与入口

| 端口 | 框架 | 主要入口 | 鉴权现状 |
|---|---|---|---|
| `8080` | fasthttp | `/health`、动态 RTA 路径、`/click/...`、`/callback/...`、`/report/...` | 无应用层鉴权，依赖合作方协议和网络边界 |
| `9090` | Gin | `/api/auth/*`、配置 CRUD、统计、系统、`/api/chat`、前端静态资源 | 登录外的大部分 `/api` 使用 JWT；健康接口例外 |

Nginx 应负责 TLS、可信 Host、访问控制和两个端口的路径分流。不要把 `9090` 直接暴露到公网。

### 2.2 启动顺序

`cmd/server/main.go` 的实际顺序：

1. 读取 YAML；填充超时、曝光和 AI 默认值；从环境变量覆盖 AI Key。
2. 如启用 MySQL，初始化连接池、从四层配置表加载路由、确保当日点击分表存在，并启动 60 秒自动重载。
3. 初始化管理模块，在 goroutine 中启动磁盘监控和 Gin `:9090`。
4. 初始化适配器注册表、HTTP 连接池、Redis、AI 助手和业务 Handler。
5. 基于 `channel_path` 建立内存 `routeMap`。
6. 启动 fasthttp `:8080`，监听 SIGINT/SIGTERM 并优雅停止。

注意：MySQL 首次加载时会把 YAML 的全局、Redis、曝光、MySQL、AI 配置合并到 DB 路由上；后续热加载的配置保留逻辑不完全等价，见 `KNOWN-13`。

## 3. 核心数据模型

### 3.1 统一请求

`internal/model/canonical.go` 把媒体差异收敛到统一结构，重点字段包括：

- `RequestID`：媒体请求唯一标识；
- `RequestTime`：毫秒时间戳；
- `RTAIDList`：媒体请求的策略/RTA ID；
- `Device`：OS、IP、UA、IMEI/IDFA/AndroidID/OAID/CAID 及其哈希；
- `Channel`：媒体侧来源标识；
- `AdInfo`：广告/投放信息。

统一响应至少表达：是否竞价、结果码、消息、策略列表、价格信息和耗时。每个媒体适配器负责把它编码回自己的协议。

### 3.2 四层配置

```mermaid
flowchart LR
    CH["Channel\n媒体及入口协议"] --> PLAN["DeliveryPlan\n路径、超时、开关、测试配置"]
    CU["Customer\n广告主及适配器"] --> PR["Product\n凭据与业务配置"]
    PR --> PLAN
```

| 层 | 表 | 主要职责 |
|---|---|---|
| Channel | `channels` | 媒体名称、协议、HTTP 方法、适配器名 |
| Customer | `customers` | 广告主名称、适配器名、RTA URL |
| Product | `products` | 某广告主下的产品和 JSON 凭据/业务参数 |
| DeliveryPlan | `delivery_plans` | 媒体与产品组合、RTA 路径、FID、超时、测试与曝光配置 |

最终由 `internal/db/config_loader.go` 联表生成 `config.RouteConfig`。业务处理只认这个扁平路由结构。

### 3.3 路由配置字段

| 字段 | 含义 | 注意事项 |
|---|---|---|
| `name` | 人类可读路由名 | 应唯一，便于统计和排障 |
| `channel_path` | `:8080` 精确匹配的 RTA 路径 | 必须全局唯一；重复时后项静默覆盖前项 |
| `channel_adapter` | 媒体适配器键 | 当前仅 `honor`、`qtt`、`qianyi` |
| `customer_adapter` | 广告主适配器键 | 当前仅 `weibo`、`youyou`、`zhijie` |
| `customer_url` | 广告主 RTA 地址 | 应只允许 HTTPS 或受控内网地址 |
| `customer_config` | 凭据、策略 ID、FID 等 | 当前是弱类型 map，启动期校验不足 |
| `timeout_ms` | 广告主请求预算 | 必须小于媒体总超时并留出解析/编码余量 |
| `method` | 媒体入口方法 | 当前主入口仍按请求体/GET URI处理，需与适配器一致 |
| `enabled` | 是否启用 | 指针类型；缺省按启用处理 |
| `max_qps` | 路由限流 | 0 表示使用默认/不额外限制，具体见 Handler |
| `debug`、`log_level` | 调试与日志 | 高 QPS 下谨慎开启 |
| `exposure_*` | 路由补曝光策略 | 当前实现存在统计口径风险 |

## 4. 三条核心链路

### 4.1 RTA

```mermaid
sequenceDiagram
    participant M as 媒体
    participant G as Gateway
    participant A as 广告主
    participant R as Redis
    M->>G: 媒体协议请求
    G->>G: ChannelAdapter.ParseRequest
    G->>G: 限流/熔断/路由开关
    G->>A: CustomerAdapter.BuildRequest
    A-->>G: 广告主协议响应
    G->>G: CustomerAdapter.ParseResponse
    alt 竞价成功
        G-->>R: 异步保存设备标识 -> request_id
    end
    G-->>M: ChannelAdapter.BuildResponse
```

失败策略以媒体可接受的“不竞价/204”响应为主，但当前部分解析异常可能触发进程 panic，且微博空响应可能被误判为竞价，均列为 P0。

### 4.2 点击

1. 媒体请求 `/click/{media}/{fid}`，带设备宏和 `callback_url`。
2. `findRouteByFID` 在路由中找到投放计划。
3. 按 OAIDMD5、IMEIMD5、IDFAMD5、CAID 等尝试从 Redis 找原 RTA `request_id`。
4. 生成 `click_id` 和广告主点击 URL；把当前服务回调地址作为广告主回调参数。
5. 异步转发广告主点击，同时异步保存 Redis/MySQL 点击记录。
6. 入口立即向媒体返回接收结果。

这里的异步设计保护 RTA/点击入口延迟，但队列满时当前实现会静默丢任务，所以“入口成功”不能证明下游转发或落库成功。

### 4.3 转化

1. 广告主调用 `/callback/{customer}/{click_id}`。
2. 先从 Redis 点击记录找归因；失败后查 `conversions`，再查今日/昨日点击分表。
3. 把广告主事件映射为媒体 `op2`，必要时转换金额单位。
4. 异步请求媒体 `callback_url`，并写转化记录/统计。
5. 接口向广告主返回接收结果。

当前没有稳定的幂等键与唯一约束；广告主重试可能造成重复媒体回传。

## 5. 适配器设计

### 5.1 媒体适配器

接口位于 `internal/adapter/base.go`，实现位于 `internal/adapter/channel/`：

- `ParseRequest(raw, clientIP)`：媒体协议 → 统一请求；
- `BuildResponse(canonical)`：统一响应 → 媒体协议；
- `Name()`：注册键。

新增文件不会自动生效，必须在 `internal/registry/registry.go` 注册。

### 5.2 广告主适配器

实现位于 `internal/adapter/customer/`，职责包括：

- 基于 `RouteConfig.CustomerConfig` 构建签名和请求体；
- 解析 HTTP 状态和响应业务码；
- 明确区分竞价、不竞价、协议错误和上游失败；
- 将广告主策略 ID 放入统一响应，供媒体返回。

当前 `Registry.GetCustomer` 用 switch 动态实例化广告主适配器；配置键与代码分支必须完全一致。

## 6. 存储与数据生命周期

### 6.1 Redis

主要承担低延迟、短生命周期归因：

| 数据 | 当前键语义 | 当前 TTL | 用途 |
|---|---|---:|---|
| 设备 → RTA 请求 | `oaid:{设备标识}` 一类全局键 | 10 分钟 | 点击恢复 RTA request_id |
| 点击记录 | 按 `click_id` | 24 小时 | 转化快速归因 |
| AI 会话 | `chat:conv:{conversation_id}` | 默认 1 小时 | 最近若干轮对话 |

设备键没有路由/计划命名空间，且 10 分钟短于部分媒体允许的 60 分钟 RTA→点击窗口，是优先修复项。

### 6.2 MySQL

- `clicks_YYYYMMDD`：按日点击分表；设计目标保留 3 天。
- `conversions`：转化记录，设计为长期保留。
- `stats_minute`：分钟聚合，目标 30 天；当前没有可靠生产写入链路。
- `daily_stats`：日聚合，长期保留。
- 四层配置表、用户、操作日志和清理日志。

`docs/schema.sql` 是初始化参考，不是安全的生产迁移系统：它包含历史种子、缺少部分唯一约束，也没有版本化 migration。变更数据库时应引入可审计迁移并先备份。

## 7. 管理后台

### 7.1 后端 API

Gin 路由集中在 `internal/admin/gin_server.go`：

- `auth`：登录、登出、当前用户；
- `channels`、`customers`、`products`、`plans`：四层配置 CRUD；
- `stats`：实时、漏斗、趋势、对比、曝光；
- `clicks`、`callbacks`：明细与详情；
- `system`：磁盘、Redis、配置、曝光、日志、监控、健康；
- `chat`：SSE 聊天和会话历史。

API 通常用统一 JSON 包装 `{code, data, msg}`；业务错误也常以 HTTP 200 返回，前端必须检查 `code`。

### 7.2 前端

`web/src` 使用 React Router 和 React Query；页面覆盖仪表盘、媒体、广告主、产品、投放计划、投放链接、实时统计、点击、回调和系统设置。生产域名目前在多个页面中硬编码，迁移环境前应改成运行时配置。

## 8. AI 助手现状

### 8.1 已实现

- `/api/chat` SSE 流式对话；
- DeepSeek/OpenAI 兼容 LLM 客户端与 function calling；
- Qwen Embedding；
- 扫描指定目录第一层 `.md`/`.txt`，切片后内存向量检索；
- 查询统计、点击、转化、路由、系统状态、错误日志、知识库，以及诊断/受限配置工具；
- React 右下角聊天面板、工具结果卡片、本地会话缓存。

### 8.2 与 2026-08-08 设计的差异

| 设计项 | 当前状态 |
|---|---|
| Qwen 作为对话模型 | 已改为 DeepSeek 对话 + Qwen Embedding |
| Chat + 工具调用 | 已实现 |
| RAG | 已实现基础版；仅扫描目录第一层，启动/重载时需要在线 Embedding API |
| 主动告警引擎和 SSE 广播 | 未发现 `alert.go` 或对应启动链路 |
| Page Agent、字段映射、操作确认 | 未发现 `web/src/agent` 实现；聊天前端也未消费 action 事件 |
| 完整自动化测试 | 设计了但未落地 |

AI 工具可读取甚至修改部分业务配置，因此必须与普通管理 API 使用同等权限、审计和确认机制，不能把模型输出当作可信输入。

## 9. 配置与密钥

当前配置来源：

1. YAML 负责全局、Redis、MySQL、曝光、AI 和回退路由；
2. MySQL 启用后，四层配置生成的路由覆盖 YAML 路由；
3. `DEEPSEEK_API_KEY` 和 `QWEN_API_KEY` 覆盖 YAML 中对应 Key；
4. `JWT_SECRET` 控制管理 JWT；`ALLOWED_ORIGIN` 控制管理端 CORS。

禁止在新提交中写入真实 token、secret、DSN、测试设备 ID 或私钥路径。建议把所有敏感项改为 `${ENV_NAME}` 或外部 secret 文件，并在启动时拒绝默认凭据。

## 10. 可观测性和运维

当前可观测信号包括标准日志、管理统计、Redis/MySQL 状态、磁盘监控、点击/转化明细。关键限制：

- 高吞吐路径大量工作异步执行，队列丢弃只打日志且丢弃计数存在竞态；
- `/health` 只表示进程能响应，不验证 Redis、MySQL、适配器或上游；
- 分钟统计缺少稳定写入，趋势面板不能作为唯一事实来源；
- 旧运维文档包含过时服务器与凭据，不应直接执行。

建议健康检查分层：liveness 只看进程；readiness 校验配置、DB/Redis和注册表；业务 synthetic check 验证一条隔离的 no-bid 路由。

## 11. 开发约定

- 当前仓库没有 Git 元数据；在引入版本控制前保留本副本作为恢复点。
- 修改前先运行 `go test ./...`、`go vet ./...` 和前端 `npm run build` 建立基线。
- 新协议解析必须覆盖截断包、未知字段、超长字段、空响应、非 2xx 和业务码异常。
- 任何异步任务都必须有可观察的成功/失败/重试/丢弃指标。
- 配置加载时校验适配器存在、路径唯一、FID 唯一、凭据非占位、超时合理。
- 对点击和回调使用稳定幂等键及数据库唯一约束。
- 文档中引用外部协议时注明日期；协议变更后同时更新矩阵和测试样例。

## 12. 建议的接手顺序

1. 轮换仓库中出现过的全部凭据，关闭默认管理员与固定 JWT 回退。
2. 修复 QTT protobuf 越界 panic 和微博响应误竞价。
3. 为配置建立启动前 lint，清理不存在的适配器、重复路径和重复 FID。
4. 重做异步可靠性：有界背压、持久队列或可重试 outbox，明确入口响应语义。
5. 修复归因键命名空间、TTL、回调幂等和 3 天点击查找。
6. 补全核心协议单元测试和隔离环境 E2E，再处理统计/曝光和 AI 增强。

具体问题编号、证据和验收标准见 [已知问题](KNOWN_ISSUES.md)。
