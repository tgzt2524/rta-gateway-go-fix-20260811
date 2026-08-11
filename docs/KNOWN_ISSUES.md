# 已知问题与修复优先级

> 审查基线：2026-08-11 的项目副本。优先级含义：P0 = 上线前必须处理，可能导致进程崩溃、错误竞价、大片路由不可用或凭据失守；P1 = 应在近期修复，影响归因可靠性、数据一致性或可运营性；P2 = 中期治理。

## 总览

| ID | 优先级 | 问题 | 主要影响 |
|---|---|---|---|
| KNOWN-01 | P0 | QTT 手写 Protobuf 越界可导致进程 panic | 单个坏请求可能打挂整个实时入口 |
| KNOWN-02 | P0 | 微博空/坏响应可能被判定为竞价 | 错误出价、流量和结算风险 |
| KNOWN-03 | P0 | 配置中的大量适配器未注册，DB 加载还忽略媒体 adapter_name | 启用路由运行时失败或错误路由 |
| KNOWN-04 | P0 | 默认管理员、JWT 回退和明文凭据 | 后台接管、合作方密钥与数据库泄漏 |
| KNOWN-05 | P1 | 关键异步任务队列满时静默丢弃 | 点击、回调、落库、Redis 映射丢失 |
| KNOWN-06 | P1 | 设备归因键没有路由/计划命名空间 | 同设备跨计划覆盖，归因串单 |
| KNOWN-07 | P1 | 设备→request_id TTL 仅 10 分钟 | 合法 10~60 分钟点击无法匹配 |
| KNOWN-08 | P1 | 转化回调缺少幂等 | 重复媒体回传和重复转化记录 |
| KNOWN-09 | P1 | MySQL 点击回退只查今日/昨日 | 设计为 3 天但第三天回调无法归因 |
| KNOWN-10 | P1 | Host Header 优先生成广告主 callback URL | Host 注入可把转化引向错误域名 |
| KNOWN-11 | P1 | FID 查找返回第一条，配置存在复用 | 点击可能落到错误计划/广告主 |
| KNOWN-12 | P1 | gzip 解压没有大小上限 | 压缩炸弹导致内存耗尽 |
| KNOWN-13 | P1 | MySQL 热加载丢失非路由配置语义 | 重载后配置与启动时不一致 |
| KNOWN-14 | P1 | 分钟统计没有生产写入调用链 | 趋势/漏斗面板空或误导 |
| KNOWN-15 | P1 | 曝光补发使用全局口径且提前计数 | 路由策略失真、成功量高估 |
| KNOWN-16 | P2 | 重复 channel_path 静默覆盖且 DB 无唯一约束 | 配置顺序决定实际生效计划 |
| KNOWN-17 | P2 | 系统配置 PUT 返回成功但未真正持久化/生效 | 运营误以为配置已修改 |
| KNOWN-18 | P2 | 多处共享状态存在数据竞态 | 指标不准、熔断/曝光状态不稳定 |
| KNOWN-19 | P2 | MySQL 时区只设置在一个池连接上 | 不同连接时间语义不一致 |
| KNOWN-20 | P2 | 自动化测试覆盖严重不足 | 协议回归和并发问题无法被 CI 阻断 |
| KNOWN-21 | P2 | 报表刷新入口无应用层鉴权 | 外部可触发资源消耗/访问报表能力 |
| KNOWN-22 | P2 | 前端生产域名硬编码 | 多环境部署产生错误链接和回调地址 |

## P0：上线前必须处理

### KNOWN-01：QTT Protobuf 越界可使实时服务崩溃

**证据**：`internal/adapter/channel/qtt.go` 的 `ParseRequest`、设备解析和 `skipWire` 手工读取 varint/length-delimited 字段，部分路径在使用 `raw[n:n+int(l)]` 前没有完整验证 `n+l <= len(raw)`。`cmd/server/main.go` 的 fasthttp Handler 没有请求级 panic recovery。

**触发**：媒体发来截断包、错误长度、随机数据，或公网攻击者向任一 QTT 路径发送构造包。

**影响**：panic 终止进程；同进程的所有 RTA、点击、回调和管理初始化能力一起受影响。systemd 重启也会形成可重复 DoS。

**建议修复**：

1. 优先使用由正式 `.proto` 生成的 decoder；若继续手写，所有 varint、长度相加和切片都做溢出/边界检查。
2. 对请求体和嵌套字段设明确上限。
3. 在适配器层返回可分类错误，并在最外层增加兜底 recovery 记录脱敏 trace；recovery 不是 parser 修复的替代品。
4. 增加 fuzz test：随机字节、逐字节截断、最大 varint、超大长度、未知 wire type。

**验收**：至少 10 万个 fuzz case 和所有合法协议样例无 panic；坏包返回媒体允许的 no-bid/4xx，进程和后续请求继续正常。

**修复记录（2026-08-11）**：已为 QTT 的 varint、length-delimited、unknown-field skip 和嵌套消息解析增加边界错误返回，并增加请求级 recovery、表驱动恶意输入测试和 fuzz target；`go test ./...` 通过。持续 10 万 case fuzz 由 CI/发布前压测执行。

### KNOWN-02：微博空响应或缺字段可能被错误判为竞价

**证据**：`internal/adapter/customer/weibo_proto.go` 解码空/缺失字段后可返回零值结构；`internal/adapter/customer/weibo.go` 用 `resultType == 0` 判断竞价，而协议中 0 恰好表示竞价；业务 `code` 和必填字段存在性没有形成竞价前置条件。`internal/handler/handler.go` 后续又把统一结果码规范为成功。

**触发**：微博返回 HTTP 200 空 body、截断但未显式报错的消息、缺少 `result_type`、或 `code != 0` 但 result_type 缺失。

**影响**：本应 no-bid 的流量被响应为竞价，造成错误流量承接、归因污染及潜在结算损失。

**建议修复**：解析结果携带字段存在位；只有 HTTP 2xx + Protobuf 解码成功 + id/code/msg/result_type 必填校验 + `code` 成功 + 明确 `result_type=0` 才竞价。其他全部 no-bid 并分类计数。

**验收**：表驱动测试覆盖空 body、只有 id、code 失败、未知 result_type、坏 protobuf、明确 bid/no-bid；除明确 bid 外均不竞价。

**修复记录（2026-08-11）**：已增加必填字段 presence 校验，要求 `code == 0 && result_type == 0` 才竞价，并将非 2xx 响应统一降级为 no-bid；微博响应测试覆盖空 body、缺字段、业务失败、未知 result_type 和坏 Protobuf，`go test ./...` 通过。

### KNOWN-03：配置和适配器注册表严重不一致

**证据**：`internal/registry/registry.go` 只注册媒体 `honor/qtt/qianyi` 和广告主 `weibo/youyou/zhijie`。当前 `configs/routes.yaml` 还使用 `jicheng/qy/yituo` 与 `yyocpx/qtt_delay/xy`；粗略核对约 13/19 条 YAML 路由至少有一侧适配器不存在。`docs/schema.sql` 的种子也包含不可用组合。`internal/db/config_loader.go` 虽读取 channel 的 `adapter_name`，但构建路由时使用 channel name，导致名称与注册键不同时失效。

**触发**：这些计划启用并收到 RTA 请求，或 DB 中媒体 name 与 adapter_name 不同。

**影响**：运行时 `adapter not found`、no-bid/错误；配置后台看似存在但不可用；热加载把问题带入生产。

**建议修复**：

1. 启动和每次热加载前做原子配置验证，任何启用路由适配器不存在则拒绝整批生效。
2. DB loader 使用 `adapter_name`，并明确 name/display_name 只用于展示。
3. 删除或禁用没有代码实现的历史路由和种子，或完成适配器后再启用。
4. 管理后台的适配器字段改为注册表枚举，不允许自由输入未知键。

**验收**：配置 lint 对当前脏配置给出全部错误；修复后每条启用计划都能实例化两侧适配器，热加载失败时继续使用上一版有效快照。

**修复记录（2026-08-11）**：已注册并校验源码实际支持的 adapter，DB loader 改用 `channels.adapter_name`；启动、DB 加载和热加载均拒绝启用的未知 adapter，失败时保留上一版配置；YAML/SQL 中未实现的历史路由已禁用，registry 测试通过。

### KNOWN-04：默认认证和明文密钥暴露

**证据**：认证代码/初始化资料存在默认管理员口令和固定 JWT secret 回退；`configs/routes.yaml`、`docs/schema.sql`、旧 `DEPLOY.md`/运维文档及若干脚本包含或曾包含广告主 token、secret、MySQL DSN、测试设备标识和生产信息。

**触发**：用默认值部署、仓库副本外泄、日志/聊天/备份被访问，或 JWT secret 未配置。

**影响**：管理后台被接管、路由篡改、合作方接口被冒用、数据库泄漏。即使后续从文件删除，已暴露密钥也不能视为安全。

**建议修复**：立即轮换所有出现过的凭据；启动时强制外部注入随机管理员密码和 `JWT_SECRET`；敏感配置迁移到 Secret Manager/环境文件；清理历史产物并限制副本访问；为后台开启最小权限、登录限流和审计。

**验收**：仓库 secret scan 无真实值；缺少必需 secret 时启动失败；默认账号不可登录；旧 token 全部失效；JWT 轮换和撤销流程有记录。

**修复记录（2026-08-11）**：已移除 JWT 内置 secret 和管理员固定初始口令，强制 `JWT_SECRET` 至少 32 字符；`ADMIN_PASSWORD` 未显式提供时不创建初始账号；路由/数据库/部署配置改为环境变量占位符，已知凭据扫描无命中，认证配置测试和 `go test ./...` 通过。历史已暴露凭据仍需在外部系统完成轮换和撤销。

## P1：可靠性与数据正确性

### KNOWN-05：关键异步任务可静默丢弃

`internal/handler/async.go` 使用容量 500 的进程内 channel，提交采用 `default` 分支丢弃。它承载广告主点击转发、媒体 postback、Redis/MySQL 写入和曝光等关键任务，而入口常已返回成功。队列满、任务 panic 或进程重启都会造成不可恢复丢失。

修复方向：按任务类别拆队列；非关键指标可采样，业务转发/落库使用持久 outbox 或消息队列；提供背压、重试、死信、幂等和队列深度/延迟/丢弃告警。验收需在压力下证明入口语义与实际交付一致。

### KNOWN-06：设备归因键跨计划覆盖

`internal/redis/redis.go` 使用类似 `oaid:{device}` 的全局键，没有 channel/plan/FID。一个设备同时命中多条计划时，后写覆盖前写；点击查询也不验证映射属于当前计划。

修复方向：键至少包含计划或路由版本，例如 `rta-map:{planID}:{idType}:{digest}`；点击按 FID 确定计划后只查该命名空间；如业务允许多命中，值应保存有序候选并按时间/策略选择。

### KNOWN-07：10 分钟 TTL 短于协议窗口

RTA 命中映射固定约 10 分钟，而 QTT/微博链路允许 RTA 到点击不超过 60 分钟。旧文档称“更严格”并不正确：它会丢弃仍有效的业务点击。

修复方向：TTL 由媒体/计划配置，至少覆盖协议窗口并留时钟余量；评估 Redis 容量后上线；监控按点击延迟桶统计命中率。

### KNOWN-08：转化回调没有幂等

广告主通常会重试回调。当前处理可重复请求媒体 callback_url，并向 `conversions` 重复 INSERT；表仅有普通 `click_id` 索引，没有事件级唯一键。

修复方向：规范化 `(customer, click_id, event, upstream_event_id)` 幂等键，数据库唯一约束和原子状态机；重复请求返回合作方成功但不重复 postback。

### KNOWN-09：第三天点击查找缺失

设计和运维资料描述点击分表保留 3 天，但 `FindClickByID` 回退只查今日和昨日。Redis 24 小时过期后，前日合法回调不能恢复 callback URL。

修复方向：基于 click_id 时间信息或索引表定位分表，至少覆盖配置保留期；不要在每次请求盲扫大量日表。

### KNOWN-10：Host Header 可影响广告主回调地址

点击入口读取原始 `Host` 并传入 Handler；回调 base URL 的选择优先使用请求 Host 而不是可信配置。若代理允许任意 Host，攻击者可生成指向其域名的广告主 callback URL。

修复方向：只用计划级受信 `callback_base_url` 或全局 allowlist；Nginx 拒绝未知 Host；完全忽略外部 Host 生成安全敏感 URL。

### KNOWN-11：重复 FID 导致点击路由歧义

`findRouteByFID` 线性扫描并返回第一条匹配。当前配置复用多个 FID（例如同一业务 ID 出现在多计划），结果依赖顺序，可能选择错误广告主、凭据和统计 plan_id。

修复方向：点击路径包含不可冲突的 delivery_fid/plan key；启动 lint 强制唯一；数据库加唯一约束或组合键并使用确定性索引。

### KNOWN-12：gzip 解压无上限

`cmd/server/main.go:gzipDecompress` 对请求体调用 `io.ReadAll`，没有压缩前/后大小和压缩比限制。

修复方向：fasthttp 请求体上限 + `io.LimitReader` + 最大解压比；超限返回 no-bid/413 并计数。用小压缩包解出大内容的测试验证内存稳定。

### KNOWN-13：热加载配置和启动配置语义不一致

启动时 `main.go` 把 YAML 的 Global/Redis/Exposure/MySQL/AI 合并到首次 DB 配置；`ConfigLoader.StartAutoReload` 后的回调直接给各 Handler 新配置，未在同一不可变快照层完整合并这些字段，管理模块还可能持有旧指针。

修复方向：建立单一 `BuildEffectiveConfig(yaml, db)`；校验后以原子快照发布给 routeMap、所有 Handler、admin、AI；不可热更字段明确要求重启。

### KNOWN-14：分钟统计未被写入

`stats_minute` 表、`InsertStatsMinute`/`FlushDelta` 等代码存在，但代码搜索没有发现生产调用者。管理 API 的趋势、漏斗等查询依赖该表，可能长期为空或陈旧。

修复方向：实现单实例定时 flush 或通过 durable stream 聚合；以 `(minute_time, plan_id)` 唯一键 upsert；补启停、重试和跨日测试；前端在数据源不可用时明确提示。

### KNOWN-15：曝光补发口径不按路由隔离且提前计成功

`internal/handler/exposure.go` 的策略判断使用全局 click/supplement PV 计数，而投放配置是路由级；任务提交/发送前即增加 sent 统计，队列丢弃或 HTTP 失败也会高估成功量。

修复方向：按 plan_id 维护窗口计数；区分 planned/enqueued/attempted/succeeded；只有媒体明确成功才计成功；失败可重试并幂等。

## P2：治理与维护性

### KNOWN-16：重复路径静默覆盖

当前 YAML 已出现重复 `/rta/qy/xy/p12385`。`routeMap[path] = route` 使后项静默覆盖前项；数据库也没有 `rta_path` 唯一约束。应在加载期报错并通过 DB migration 增加约束。

### KNOWN-17：系统配置更新是假成功

`PUT /api/system/config` 的 Handler 主要记录日志并返回 `updated: true`，没有可靠持久化或发布新配置。前端会显示“配置已保存”。应禁用该入口或实现事务持久化、验证、原子热更和审计，失败使用真实错误语义。

### KNOWN-18：共享状态存在数据竞态

已发现异步丢弃计数非原子、CircuitBreaker 可变字段无同步、曝光全局配置读写无一致锁。`go test -race ./...` 因缺少并发测试不一定触发。应使用 atomic/mutex/不可变快照，并写并发压力测试。

### KNOWN-19：MySQL 时区设置只作用于单连接

在连接池上执行一次 `SET time_zone` 只保证当次借出的连接，后续新连接可能仍使用服务器默认时区。应在 DSN 明确 `loc`/time_zone，或使用连接初始化钩子并统一数据库 UTC/业务时区策略。

### KNOWN-20：测试覆盖不足

当前自动化测试主要只有 `internal/convert/mapping_test.go`；RTA parser、签名、响应、点击、回调、Redis/MySQL、热加载和并发路径没有系统测试。应优先为 P0/P1 建回归，再建立六方 contract fixtures、fuzz、race 和 E2E。

### KNOWN-21：报表入口缺少鉴权和资源边界

`:8080` 的 `/report/weibo/filter` 和 `/report/weibo/refresh` 可直接调用，刷新可能触发外部请求或计算。应放到受认证管理端、限制来源/频率，并为外部依赖设缓存和熔断。

### KNOWN-22：前端生产域名硬编码

`web/src/pages/Products.tsx`、`DeliveryLinks.tsx`、`Plans.tsx` 等直接使用固定生产域名生成 RTA/click/callback 链接。测试、灾备或新域部署会生成错误地址。应由后端返回可信 public base URL，前端不自行拼接安全敏感链接。

## 推荐修复批次

```mermaid
flowchart LR
    A["批次 1\n密钥轮换 + KNOWN-01/02"] --> B["批次 2\n配置 lint + 适配器/路径/FID 唯一"] --> C["批次 3\n异步可靠性 + 幂等"] --> D["批次 4\n归因命名空间 + TTL + 3天查找"] --> E["批次 5\n统计/曝光/热加载"] --> F["批次 6\nAI 与维护性增强"]
```

每个批次都应先补失败测试，再修复，再运行 Go race/vet、前端构建和隔离环境 E2E。不要把多个协议行为修改与基础设施重构一次性推到生产。
