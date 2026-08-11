# RTA 竞价接口文档 v1.0

## 概述

本文档面向渠道（流量方）技术对接人员。渠道通过 RTA 接口询问广告平台是否参与竞价。

## 接口信息

| 项目 | 值 |
|---|---|
| 请求方式 | HTTPS POST |
| 接口地址 | `https://rta.qianyichuanmei.com.cn/rta/{渠道标识}` |
| 数据格式 | JSON |
| Content-Type | application/json |
| 超时建议 | 150ms |

## 请求参数

```json
{
    "requestId": "2062372283315736576",
    "requestTime": 1780542844023,
    "rtaIdList": ["rta_id_1", "rta_id_2"],
    "device": {
        "os": "android",
        "osv": "13",
        "ip": "1.2.3.4",
        "ua": "Mozilla/5.0...",
        "propagationName": "Magic 5 Pro",
        "oaid": "设备OAID原值",
        "oaidMd5": "设备OAID的MD5值（32位大写）",
        "imeiMd5": "设备IMEI的MD5值（可选）"
    }
}
```

### 字段说明

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| requestId | string | 是 | 请求唯一标识，需和曝光监测 `__IMPID__` 一致 |
| requestTime | long | 是 | 请求时间，毫秒时间戳 |
| rtaIdList | string[] | 是 | RTA ID 列表，竞价成功时原样返回 |
| device.os | string | 是 | 操作系统，android / ios |
| device.osv | string | 否 | 系统版本号 |
| device.ip | string | 否 | 用户 IP 地址 |
| device.ua | string | 否 | 用户 User-Agent |
| device.propagationName | string | 否 | 设备传播名称（机型） |
| device.oaid | string | 是 | 设备 OAID 原值（Android 必填） |
| device.oaidMd5 | string | 是 | OAID 的 MD5 值，32 位大写 |
| device.imeiMd5 | string | 否 | IMEI 的 MD5 值 |

## 响应参数

### 竞价成功

```json
{
    "code": 0,
    "message": "ok",
    "interested": "Y",
    "userInfo": {
        "rtaInfoList": [
            {"rtaId": "rta_id_1"}
        ]
    }
}
```

### 竞价失败 / 不参竞

```json
{
    "code": 0,
    "message": "ok",
    "interested": "N"
}
```

### 降级（超时/异常）

```json
{
    "error": "timeout"
}
```
HTTP 状态码：204

### 字段说明

| 字段 | 类型 | 说明 |
|---|---|---|
| code | int | 0=成功，其他=异常 |
| message | string | 响应描述 |
| interested | string | Y=参竞，N=不参竞 |
| userInfo.rtaInfoList | array | 参竞的 RTA ID 列表（仅 interested=Y 时返回） |
| rtaId | string | 与请求中 rtaIdList 对应的 RTA ID |

## 联调测试

### 测试环境

| 项目 | 值 |
|---|---|
| 测试地址 | `https://rta.qianyichuanmei.com.cn/rta/{渠道标识}` |
| 竞价成功 OAID | 由对接人提供 |
| 竞价失败 OAID | 由对接人提供 |

### 联调检查项

1. 竞价成功 OAID → `interested: Y`
2. 竞价失败 OAID → `interested: N`  
3. 响应时间 < 150ms
4. 曝光上报中 `__IMPID__` = RTA 请求的 `requestId`

## 注意事项

1. 曝光/点击监测链接需要单独配置，不经过 RTA 接口
2. `requestId` 必须全局唯一
3. 超时后不重试，按「不参竞」处理
