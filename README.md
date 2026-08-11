# RTA Gateway Go

RTA Gateway Go 是一个面向广告投放链路的实时网关。它把不同媒体的 RTA 请求转换为统一模型，再调用广告主 RTA；在后续点击与转化阶段保存归因上下文、转发广告主点击监测、接收广告主转化回调并回传媒体。仓库还包含管理 API、React 管理后台、统计查询和一个基于大模型的运维助手。

> 本副本创建于 2026-08-11，原项目目录 `E:\GPT55\rta-gateway-go` 未被修改。本文描述的是本副本代码在该日期的实际状态，不等同于历史设计文档中的目标状态。

## 先看这几份文档

| 文档 | 适合谁 | 内容 |
|---|---|---|
| [项目交接说明](docs/PROJECT_HANDOVER.md) | 新接手的开发、架构和运维人员 | 边界、架构、目录、数据流、配置、存储、后台与 AI 现状 |
| [合作方接入手册](docs/INTEGRATION_PLAYBOOK.md) | 负责新增媒体或广告主的开发、测试人员 | 接入步骤、代码位置、配置、联调和验收清单 |
| [协议实现矩阵](docs/PROTOCOL_MATRIX.md) | 对接、产品、测试人员 | 3 个媒体与 3 个广告主的协议要求、当前实现和差异 |
| [已知问题](docs/KNOWN_ISSUES.md) | 修复负责人和上线审批人 | 按 P0/P1/P2 排序的问题、影响、证据与建议顺序 |
| [参考资料索引](docs/REFERENCE_SOURCES.md) | 需要追溯结论的人 | 外部协议、历史设计、仓库资料及使用边界 |

## 系统边界

```mermaid
flowchart LR
    M["媒体平台\n趣头条 / 荣耀 / 千易"] -->|"RTA 请求"| G["RTA Gateway\nfasthttp :8080"]
    G -->|"统一请求转广告主协议"| A["广告主 RTA\n微博 / 优优 / 智节"]
    M -->|"点击监测"| C["点击与归因处理"]
    C -->|"广告主点击监测"| A
    A -->|"转化回调"| C
    C -->|"媒体 callback_url"| M
    G <--> R[(Redis)]
    G <--> D[(MySQL)]
    U["运营/开发"] --> W["React 管理后台"]
    W --> API["Gin 管理 API :9090"]
    API <--> D
    API <--> R
    API --> L["LLM / Embedding API"]
```

## 当前已实现能力

- 媒体 RTA 入口：`honor`、`qtt`、`qianyi`。
- 广告主 RTA 适配：`weibo`、`youyou`、`zhijie`。
- 点击入口：`/click/qtt/{fid}`、`/click/qianyi/{fid}`。
- 转化入口：`/callback/weibo/{click_id}`、`/callback/youyou/{click_id}`、`/callback/zhijie/{click_id}`。
- Redis 设备到 RTA 请求映射，以及 Redis/MySQL 点击归因记录。
- MySQL 四层配置：媒体、广告主、产品、投放计划；支持 60 秒轮询热加载。
- 管理后台：登录、配置 CRUD、投放计划、统计、点击、回调、系统监控。
- AI 助手：DeepSeek 兼容聊天接口、Qwen Embedding、本地 Markdown/TXT RAG、白名单查询/诊断工具、React 聊天面板。

## 当前不应视为已完成的能力

- 历史 AI 设计中的主动告警 SSE 广播和 Page Agent 页面自动操作未实现。
- 历史总体设计中列出的若干渠道/广告主适配器未进入当前注册表。
- `stats_minute` 有表结构和读写函数，但当前没有定时写入调用链，趋势/漏斗数据可能为空。
- 荣耀的点击与转化协议不在当前网关点击/回调实现范围内。
- 智节曝光上报未实现。

完整差异见 [协议实现矩阵](docs/PROTOCOL_MATRIX.md) 和 [已知问题](docs/KNOWN_ISSUES.md)。

## 技术栈

| 层 | 技术 |
|---|---|
| 实时入口 | Go 1.25、fasthttp |
| 管理 API | Gin、JWT、bcrypt |
| 数据 | MySQL 8、Redis 7 |
| 前端 | React 19、TypeScript、Vite 6、Ant Design 5、React Query、ECharts |
| AI | OpenAI 兼容 Chat Completions、DeepSeek 对话模型、Qwen Embedding |
| 部署 | 单 Go 进程双端口、Nginx、systemd；仓库另有 Docker Compose 基础设施配置 |

## 目录速览

```text
cmd/server/                 服务主入口，启动 :8080 与 :9090
cmd/genhash/                生成密码哈希的小工具
cmd/test_adapters/          适配器手工测试程序
cmd/test_weibo/             微博协议手工测试程序
internal/adapter/channel/   媒体请求解析与响应构建
internal/adapter/customer/  广告主请求构建与响应解析
internal/handler/           RTA、点击、回调、曝光、异步任务
internal/admin/             Gin API、统计、磁盘监控、AI/RAG
internal/db/                MySQL 初始化、业务数据和配置加载
internal/redis/             Redis 映射与点击缓存
internal/registry/          已注册适配器清单
internal/config/            YAML 配置结构与默认值
web/                        React 管理后台
configs/routes.yaml         当前示例/历史路由配置（含敏感信息，禁止直接复用）
docs/schema.sql             数据库结构与历史初始化数据
docs/                       项目、对接和运维文档
```

## 本地启动

### 1. 前置条件

- Go 1.25（以 `go.mod` 为准）。
- Node.js 与 npm（前端依赖已锁定在 `web/package-lock.json`）。
- Redis；如需管理后台完整数据和热加载，则还需要 MySQL。

### 2. 准备安全配置

不要直接使用仓库中的现存凭据。复制 `configs/routes.yaml` 到一个不提交的本地文件，至少替换：

- MySQL DSN、Redis 密码；
- 广告主 token、secret、ckey、RTA ID；
- 回调域名和测试设备标识；
- `DEEPSEEK_API_KEY`、`QWEN_API_KEY`；
- 管理员初始密码与 `JWT_SECRET`。

推荐用环境变量提供 AI Key：

```powershell
$env:DEEPSEEK_API_KEY = '<your-deepseek-key>'
$env:QWEN_API_KEY = '<your-qwen-key>'
$env:JWT_SECRET = '<long-random-secret>'
```

### 3. 启动后端

```powershell
go run ./cmd/server -config .\configs\routes.local.yaml -addr :8080
```

启动后：

- 实时网关监听 `:8080`；
- 管理 API 固定监听 `:9090`；
- 健康检查为 `GET http://127.0.0.1:8080/health`；
- MySQL 不可用且配置为启用时，当前程序会启动失败；Redis 不可用时程序继续运行，但归因能力会降级。

### 4. 启动前端

```powershell
Set-Location .\web
npm ci
npm run dev
```

生产构建：

```powershell
npm run build
```

## 验证命令

```powershell
go test ./...
go test -race ./...
go vet ./...
Set-Location .\web
npm run build
```

目前自动化测试主要集中在 `internal/convert`，所以“命令通过”不等于合作方全链路已验收。新增或修改适配器后，必须按 [合作方接入手册](docs/INTEGRATION_PLAYBOOK.md) 做协议样例、异常响应、超时、点击与重复回调测试。

## 上线前必读

当前副本保留了原项目的配置和历史脚本，因此仍可能包含明文凭据、测试设备号和生产信息。新文档没有复述这些值，但上线前仍必须：

1. 先处理 [P0 安全与正确性问题](docs/KNOWN_ISSUES.md#p0上线前必须处理)；
2. 将所有凭据迁移到密钥管理或环境变量并完成轮换；
3. 校验每条启用路由的媒体和广告主适配器确实存在；
4. 检查 `channel_path` 和业务 FID 唯一性；
5. 在隔离环境跑完整 RTA → 点击 → 回调 → 媒体 postback；
6. 用 Nginx 固定可信 Host，并限制报表与管理端口的访问面。

