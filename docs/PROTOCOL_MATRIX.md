# 合作方协议与当前实现矩阵

> 核对日期：2026-08-11。协议要求来自 `E:\Tuanjie Work\RTA-BJ\docs` 下的媒体/广告主对接记录；实现状态来自当前副本代码。表中不包含真实 token、测试设备号和服务器凭据。

## 1. 支持总览

| 合作方 | 角色 | RTA | 点击 | 转化/媒体回传 | 当前注册键 | 总体状态 |
|---|---|---|---|---|---|---|
| 趣头条 | 媒体 | POST Protobuf3 | 已实现入口 | 通过 callback_url 回传 | `qtt` | 部分可用；解析安全与 TTL 有 P0/P1 |
| 荣耀 | 媒体 | POST JSON，可 gzip | 未实现专用链路 | 未实现 | `honor` | 仅 RTA |
| 千易 | 媒体 | GET + JSON 响应 | 已实现入口 | 通过 callback_url 回传 | `qianyi` | 基础链路已实现 |
| 微博 | 广告主 | POST Protobuf2 + Header 签名 | 已实现 | 已实现回调入口及 QTT 回传 | `weibo` | 有误竞价 P0 |
| 优优 | 广告主 | POST JSON + HMAC | 已实现 | 已实现 OCPX 点击/回调 | `youyou` | 事件映射不完整 |
| 智节 | 广告主 | POST JSON + MD5 签名 | 已实现 | 已实现点击/回调 | `zhijie` | 曝光和部分事件未实现 |

注册表以 `internal/registry/registry.go` 为准。配置中出现的 `jicheng`、`qy`、`yituo`、`yyocpx`、`qtt_delay`、`xy` 当前没有注册实现，不能据此宣称支持。

## 2. 媒体协议

### 2.1 趣头条 QTT

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA 请求 | POST，Protobuf3；常规 2~5 万 QPS，可到 10 万以上；默认约 60ms 预算 |
| 关键请求 | `req_id`、device；OS 枚举 1 Android / 2 iOS；设备 ID type 包括 IMEI=1、IDFA=2、AndroidID=3、OAID=5、CAID=7 |
| 网络/设备 | IP、UA、model；CAID 新协议可能带版本 |
| RTA 响应 | `status_code`: 0 竞价、1 放弃、2 部分；`cost_time` 毫秒；`strategy_id`；`success` 必须 true |
| 点击 | GET `/click/qtt/{delivery_fid}`，携带设备宏和 `callback_url`；callback_url 是后续转化回传关键 |
| 媒体回传 | 请求 callback_url，并添加 `op2`；金额可用 `amt`，单位分 |
| 常用事件 | `op2=0` 激活、`1` 注册、`2` 付费、`6` 次日留存等；最终以媒体最新文档为准 |
| 归因窗口 | RTA 到点击不超过 60 分钟 |

#### 当前实现

- `internal/adapter/channel/qtt.go` 手写 wire parser，解析请求 ID、设备、IP/UA/model 和 CAID；构建 Protobuf 响应。
- RTA 命中后异步把设备标识映射到 request_id；点击时尝试恢复。
- `/click/qtt/{fid}` 解析 QTT 宏，转发相应广告主点击。
- 广告主转化后使用保存的 callback_url 回传 QTT。

#### 已知差异

- 手写 Protobuf parser 对截断 length-delimited 字段缺少边界检查，恶意或损坏请求可导致进程 panic，见 `KNOWN-01`。
- 设备→request_id TTL 为 10 分钟，短于协议允许的 60 分钟窗口，10~60 分钟点击会失配，见 `KNOWN-07`。
- 回调幂等缺失，媒体可能收到重复事件。

### 2.2 荣耀

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA 请求 | HTTPS POST JSON；Header `x-rta-version: 1.0`；可选 gzip |
| 关键请求 | `requestId`、`requestTime` 毫秒、`rtaIdList`、`device` |
| 设备 | OS 为 `android`/`ios`；propagationName；OAID/OAIDMD5；IPv4/IPv6 等 |
| RTA 响应 | `code=0`；`interested=Y/N`；竞价时 `userInfo.rtaInfoList`，可含价格信息 |
| 点击/转化 | 荣耀有独立宏与转化 API，不等同于 QTT callback_url 模式 |

#### 当前实现

- `internal/adapter/channel/honor.go` 实现 JSON 解析和 Y/N 响应；对 OAID 中看似 MD5 的值有兼容处理。
- 主入口支持 gzip，但采用无上限 `io.ReadAll` 解压。

#### 已知差异

- 只支持荣耀 RTA；没有荣耀专用点击入口、点击参数适配和荣耀转化 API。
- gzip 缺少解压大小限制，见 `KNOWN-12`。
- 是否强制校验 `x-rta-version` 应补协议测试确认。

### 2.3 千易

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA 请求 | GET URL 参数 |
| 关键参数 | `oad`、小写 `hash_oad`、`sid`、IP、UA、设备和系统信息 |
| RTA 响应 | JSON：业务成功码、`result` 布尔值、竞价产品列表；超时可 204 no-bid |
| 点击 | GET，携带设备宏与 callback URL |
| 媒体回传 | 调用 callback_url 并附加 `op2` |

#### 当前实现

- `internal/adapter/channel/qianyi.go` 从 GET URI 解析字段并规范 CAID，构建 JSON 响应。
- 主入口识别 `/click/qianyi/{fid}`，但复用名为 QTT 的点击参数/处理入口。

#### 已知差异

- 需要用千易最新样例确认所有宏名、URL 编码和响应字段是否完全一致。
- 共用点击解析器增加协议串扰风险，建议为千易建立独立类型与测试。

## 3. 广告主协议

### 3.1 微博

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA | POST Protobuf2 |
| Header | `RtaID`、秒级 `Time`、`Sign=md5(RtaID+Token+Time)`；时间窗口 30 分钟 |
| 请求 | id；OS 1 iOS / 2 Android；设备 MD5 大写；`AdInfo.fid` |
| 响应 | id/code/msg/result_type 均需按协议验证；`result_type=0` 竞价、`1` 不竞价 |
| 点击 | GET 点击监测；`uniq_id` 必须等于原 RTA id；RTA 到点击不超过 60 分钟 |
| 曝光 | 独立曝光地址 |
| 转化 | `action_type`、可选 `cost_price` 元；映射媒体事件，元转分 |

#### 当前实现

- `weibo.go` 构建签名和 Protobuf 请求；`weibo_proto.go` 手写/辅助解析响应。
- 点击转发携带原 request_id 作为 `uniq_id`；转化回调入口为 `/callback/weibo/{click_id}`。
- 回调事件映射后请求媒体 callback_url。

#### 关键差异

- 空 body 或缺失字段会得到零值 `resultType=0`，随后被当作竞价；上游业务 `code` 未被可靠拒绝，Handler 还会归一成成功码，见 `KNOWN-02`。
- 历史对接记录中“实现完全一致”的结论已经过时，应以当前问题清单为准。

### 3.2 优优

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA | POST JSON 到广告主接口 |
| 请求 | `requestId`、毫秒 `requestTime`、`channel`、`rtaIdList`、`deviceInfo`、`sign` |
| 设备 | 只传一种设备标识；原值优先于 MD5；MD5 小写 |
| 签名 | HMAC-SHA256，原文为 requestId + requestTime + channel + deviceInfo JSON，密钥为 token |
| 响应 | `code=1` 且 `result=yes/no` |
| 点击 | OCPX GET，包含 `reportType=6`、dispatchCenterId、OS 1 Android / 2 iOS、callbackUrl |
| 转化 | transformType 映射媒体事件：1→0、2→1、4→6、6→2 |

#### 当前实现

- `internal/adapter/customer/youyou.go` 实现设备优先级、HMAC 和 RTA 解析。
- 点击和 `/callback/youyou/{click_id}` 由 `internal/handler/click.go` 处理。

#### 已知差异

- transformType 3/5/7/8 等事件目前跳过，没有明确业务降级策略。
- 外部旧文档提到的 `yyocpx.go` 在当前代码不存在；注册键是 `youyou`，配置中的 `yyocpx` 无法运行。

### 3.3 智节

#### 协议要求

| 项目 | 要求 |
|---|---|
| RTA | POST JSON |
| Header | 秒级 `ts`，允许约 ±60 秒；`sign=md5(req_id+"_"+ts+"_"+secretKey)` |
| 请求 | `req_id`、ckey/ckeys、IP、UA、设备标识；OS 1 iOS / 2 Android |
| 响应 | `errno=0` 且 `is_ta=true`，返回 `rta_ids` |
| 点击 | GET；ckey/clickid/os/osv/ip/ua/设备/cb/rta_req_id；Android ID 参数名为 `anid` |
| 转化 | `conv_action`、`pay_amount` 元；Android/iOS/旧 eventid 枚举映射为媒体 op2 |
| 曝光 | 独立曝光地址 |

#### 当前实现

- `internal/adapter/customer/zhijie.go` 实现 RTA 签名、字段构建和响应判定。
- 点击转发与 `/callback/zhijie/{click_id}` 已接入。

#### 已知差异

- 智节曝光没有实现。
- 加购、授信、拉起和自定义等事件映射不完整，未知事件当前不能保证正确回传。

## 4. 跨协议统一规则

### 4.1 设备标识

- 永远记录“来源、是否哈希、大小写”，不能仅靠 32 字符猜测后跨协议复用。
- 同一协议要求只传一个标识时，必须在适配器边界做确定性优先级选择。
- 日志只记录掩码或不可逆短摘要，不记录完整设备 ID。
- Redis 键必须包含计划/路由命名空间，避免同设备并行计划覆盖。

### 4.2 时间与超时

- 内部统一用 `time.Time` 或明确单位的整数，字段名携带 `Sec`/`Ms`。
- 媒体预算 = Gateway 编解码 + 排队 + 广告主网络与处理 + 响应编码；`customer timeout` 不能等于媒体总预算。
- 签名使用合作方要求的秒/毫秒，测试固定时钟与边界窗口。

### 4.3 成功判定

竞价必须同时满足：HTTP 成功、解码成功、必填字段存在、业务码成功、竞价枚举明确。任何一项不满足都应 no-bid 或内部错误，绝不能利用结构体零值推断竞价。

### 4.4 转化幂等

推荐幂等键：合作方 + click_id + 规范化事件 + 业务事件 ID（如有）。数据库加唯一约束，状态机记录 `received → sending → succeeded/retryable/failed`，只有第一条有效事件触发媒体 postback。

## 5. 更新矩阵的规则

以下任一变化都要更新本文件：协议版本、字段或枚举、签名、超时、URL、适配器注册键、点击/回调支持状态、实现修复。更新时写核对日期并链接对应自动化测试，不能仅写“已对接”。

