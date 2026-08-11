# 易拓广告召回查询接口文档补充
## 1. 接口使用
召回查询接口是一个为广告主提供流量选择的机制。

## 2. 接口说明 请求参数说明
### 基础信息
- 请求地址：`http://xxx.com/vita`
- 请求方式：GET
- 同步开发：对接期与客户同步沟通
- 异常处理：由客户在易拓广告投放平台，自行选择召回询问失效（未取到结果）时是否过滤
- 缓存有效期：对接期与客户沟通
- 定义变更描述：以下字段作为在url参数的值会被替换

### 请求参数表
|参数名称|描述|是否必填|参数取值说明|
| ---- | ---- | ---- | ---- |
|OAD|Open Anonymous device Identifier，匿名设备标识|Android投放计划中，IMEI、HASH_IMEI、HASH_OAD、OAD至少必填一个，可填多个|OAD原始字段|
|HASH_OAD|oad的MD5值|Android投放计划中，IMEI、HASH_IMEI、HASH_OAD、OAD至少必填一个，可填多个|md5原始字段，仅支持小写 `lower(md5(lower(oad)))`|
|IMEI|International Mobile Equipment Identity，国际移动设备识别码|Android投放计划中，IMEI、HASH_IMEI、HASH_OAD、OAD至少必填一个，可填多个|IMEI原始字段|
|HASH_IMEI|imei的MD5值|Android投放计划中，IMEI、HASH_IMEI、HASH_OAD、OAD至少必填一个，可填多个|md5原始字段，仅支持小写 `lower(md5(lower(imei)))`|
|IDFA|Identifier for Advertisers, D广告标识|iOS投放计划中HASH_IDFA、IDFA至少必填一个，可填多个|IDFA原始字段，仅支持小写|
|HASH_IDFA|IDFA的MD5值|iOS投放计划中HASH_IDFA、IDFA至少必填一个，可填多个|IDFA原始字段转大写后md5加密，然后转小写|
|SID|流量检索ID|选填|流量标记ID|
|IP|访问地址|选填| - |
|UA|浏览器信息|选填| - |
|CAID|iOS设备标识|iOS投放计划中必填|CAID原始值|
|CAID_VERSION|CAID版本号|iOS投放计划中必填|CAID版本号原值|
|LAST_CAID|上个版本CAID|选填|CAID原值|
|LAST_CAID_VERSION|上个CAID版本号|选填|CAID版本原值|
|OS_VERSION|系统版本号|选填| - |
|MODEL|机型|选填| - |
|其他参数|-|选填|广告主可以自定义任意参数，请求透传给对方系统|

### url拼接与缓存说明
url前端进行完整后缀的拼接，代理商需要注意之前版本的url后缀不要完全一致
- 老版示例：`http://xxx/mob/vita?__IMEI__&__HASH_OAD__&__HASH_IDFA__&__SID__`
- 新版示例：`http://xxx/mob/vita2?__IMEI__&__HASH_OAD__&__HASH_IDFA__&__SID__`

### 参数过滤规则
1. 若所有出现在实际投放的召回链接的设备标识字段(HASH_IMEI/HASH_OAD/OAD,HASH_IDFA/IDFA)，在流量中均没有，则自动过滤该流量。
    - a例：假设链接为 `http://xxx/example.com/realTime?__IMEI__&__OAD__`，若流量中没有IMEI字段，则自动过滤流量；
    - b例：假设链接为 `http://xxx/example.com/realTime?__HASH_IDFA__&__CAID__`，若流量中HASH_IDFA字段不存在，则自动过滤流量；若这二者存在任意一个，则会按照询问结果处理。
2. 内部产品应用ID时，您忽略上述规则，使用DID访问结果，处理后置逻辑。

### json返回结构
```json
{
    "errno": 0,
    "errmsg": "success",
    "result": true,
    "ts_ua_list": ["123456789", "234567890"]
}
```

### 返回参数说明
|响应参数|类型|示例值|是否必填|描述|
| ---- | ---- | ---- | ---- | ---- |
|errno|Number|0|必填|错误码 0:结果正确|
|errmsg|字符串|success|选填|错误信息,错误的原因正确时可不填|
|result|boolean|TRUE|errno=0时必填|true目标用户/false非目标用户|
|ts_ua_list|list|["123456789","234567890"]|选填|设备命中的ua列表,ua列表和落页的ua列表保持一致|

### 示例
|广告组投放链接|发起询问链接|返回值|
| ---- | ---- | ---- |
|http://xxx.a.com/vita?__HASH_IDFA__&__SID__&__caid__&__caid_version__&__last_caid__&__last_caid_version__&__os__&__MODEL__&__IP__&__UA__|outpu-xxx&md5idfa=123456789&sid=111|1|
|http://xxx.a.com/vita?__HASH_IDFA__&__SID__&__caid__&__caid_version__&__last_caid__&__last_caid_version__&__os__&__MODEL__&__IP__&__UA__|outpu-xxx&md5idfa=123456789&sid=112|0|

## 3. 召回询问处理流程说明（重要）
### 配置方式
1. 若需要md5后缀，均需要由我们服务端转发，即__SYS__模式；向我司商务或运营同事申请落地配置权限，授权后在创意单元页面下方出现配置框，注意__SYS__方式只支持md5格式。
2. 若不需要md5后缀，均可由客户前端直接上报。此时不需要申请落地配置权限，建议将点击监测地址配置在创意层的落地页地址上，且此地址可以301跳转到实际目标落地页地址，采用这种方式可以避免由于落地站跳转过快导致的漏报。
3. 若客户前端上报方式，链接必须支持http和https。
4. 若使用服务端转发，仅支持http。

## 3. 事件回调接口流程图说明
流程节点：
1. 触发广告曝光
2. 2次点击上报
3. 3.mget查询
4. 4.201
5. 5.写入缓存，定时加入队列，客服侧拉取
- 主体链路：曝光/点击 → 易拓服务器 → mget查询缓存 → 命中/未命中分支 → 写入缓存队列 → 第三方广告主服务

## 关于缓存key的设置
1. 剔除各回调链接自定义文本，hash后得到hashValue。
2. 缓存key = hwav+device_id+md5(hash_value)。
3. 示例：
    - 召回链接：`https://www.xyz.com/api/app?xxxxx&__IMEI__&__IMI__&__os__&__MODEL__`
    - 用户imei：`123456789`
    - hash值：`88888888888888888888888888888888`
    - 缓存key：`hwav123456789abcdef`

## 4、Q&A
### a. 为什么url、自定义参数个数的键值对一旦确定，不能轻易修改？
答：易拓广告投放系统用链接做产品唯一标识，并写入缓存，当链接发生更改，将大大降低缓存命中率。

### b. 易拓广告投放系统在缓存未查到情况如何处理当前流量？
答：rta召回服务会将当前召回询问发送给广告主，快速建立缓存，供后续流量使用；当前流量是否过滤，由广告主自行选择。

### c. 缓存ttl最少可以设置多长时间？
答：根据广告主投放产品属性确定，可以做到分钟级别。