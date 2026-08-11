# KNOWN-01 至 KNOWN-04 P0 修复设计

日期：2026-08-11

## 目标

按 KNOWN-01 → KNOWN-04 的顺序修复 QTT 协议解析崩溃、微博错误竞价、适配器注册与 DB 路由映射不一致，以及默认认证和明文凭据风险。正常协议路径保持兼容，坏输入必须安全降级或拒绝。

## 设计

### KNOWN-01：边界安全的 QTT Protobuf 解析

保留当前手写 decoder，统一使用带错误返回的 varint、length-delimited 和 unknown-field skip 辅助函数。每次切片前检查长度、整数转换和 wire type；嵌套 device/device_id 解析失败时向上返回错误。fasthttp handler 增加请求级 panic recovery 作为最后防线，记录脱敏错误并返回渠道可接受的 no-bid/错误响应。增加截断、超长长度、非法 wire type 和 fuzz 测试入口。

### KNOWN-02：微博响应严格判定

微博 response 解析结果增加字段 presence。只有 HTTP 2xx、Protobuf 解码成功、必填字段 id/code/msg/result_type 均存在、code 为成功值且 result_type 明确为 0 时才生成 bid；缺失字段、错误 code、未知 result_type、空 body 和坏 Protobuf 均 no-bid。handler 不再把解析失败归一成成功竞价。

### KNOWN-03：适配器注册和配置原子校验

registry 覆盖代码中实际支持的 channel/customer adapter。DB loader 使用 `channels.adapter_name` 作为 route 的 channel adapter key，channel name 仅作为展示元数据。加载及热加载前统一校验启用路由的适配器是否存在；任一项失败则拒绝新配置并继续使用上一版有效配置。

### KNOWN-04：移除认证回退和明文凭据

JWT secret 必须由 `JWT_SECRET` 注入且满足最小长度，缺失或过弱时启动失败。管理员不再使用固定默认口令；只有显式提供初始化密码时才创建，且密码不写入日志。仓库配置和运维文档中的真实 token、secret、DSN 改为环境变量占位符，并增加认证配置测试。

## 验证

- `go test ./...`
- KNOWN-01：恶意 QTT 输入不 panic，解析返回错误，服务仍可处理后续请求。
- KNOWN-02：表驱动响应测试覆盖所有非 bid 分支和合法 bid。
- KNOWN-03：配置/DB 映射测试覆盖 adapter_name、未知 adapter 和热加载失败回退。
- KNOWN-04：认证测试确认缺少 secret 或初始化密码时拒绝启动，旧默认凭据和仓库真实凭据扫描无命中。
