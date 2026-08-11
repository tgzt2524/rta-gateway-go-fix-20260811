# RTA 召回询问接口文档

## 一、接口用途

面向广告主提供流量筛选能力，通过接口判断设备是否为目标投放用户，控制广告下发。

### 基础信息

| 项目 | 说明                                          |
|---|---------------------------------------------|
| 接口地址 | `https://rta.qianyichuanmei.com.cn/rta/xxx` |
| 请求方式 | GET                                         |
| 并发上限 | 对接前与千易协商                                    |
| 缓存时效 | 对接前与千易协商                                    |
| 异常处理 | 召回查询失败时，广告主在**千易广告投放平台**自主选择是否过滤流量          |
| 宏替换规则 | URL 中 `__XXX__` 宏会自动替换为真实流量值                |

---

## 二、请求参数

### 完整宏参链接

```
https://rta.qianyichuanmei.com.cn/rta/xxx?oaid=__OAID__&hash_oaid=__HASH_OAID__&imei=__IMEI__&hash_imei=__HASH_IMEI__&idfa=__IDFA__&hash_idfa=__HASH_IDFA__&caid=__CAID__&caid_version=__CAID_VERSION__&last_caid=__LAST_CAID__&last_caid_version=__LAST_CAID_VERSION__&sid=__SID__&ip=__IP__&ua=__UA__&os_version=__OS_VERSION__&model=__MODEL__
```

### 设备标识必填规则

- **Android 投放**：`__IMEI__` / `__HASH_IMEI__` / `__OAID__` / `__HASH_OAID__` 至少传一个
- **iOS 投放**：`__IDFA__` / `__HASH_IDFA__` 至少传一个；`__CAID__`、`__CAID_VERSION__` 必填

### 加密规范

| 宏 | 加密方式 |
|---|---|
| `__HASH_OAID__` | OAID 小写后 MD5，再转小写 |
| `__HASH_IMEI__` | IMEI MD5 后小写 |
| `__HASH_IDFA__` | IDFA 大写后 MD5，再转小写 |

### 通用选填参数

`__SID__`、`__IP__`、`__UA__`、`__OS_VERSION__`、`__MODEL__`、`__LAST_CAID__`、`__LAST_CAID_VERSION__`

支持广告主自定义透传参数，键值对确定后不建议修改。

### 流量过滤规则

1. 链接中携带的全部设备标识字段在流量中均为空时，直接过滤该流量；存在任意一个有效标识则正常查询
2. URL 与自定义参数键值固定后不建议修改

---

## 三、响应格式（JSON）

### 命中

```json
{
    "errcode": 0,
    "result": true,
    "rta_id_list": ["177"]
}
```

### 未命中 / 异常

```json
{
    "errcode": 0,
    "result": false
}
```

### 字段说明

| 参数 | 必填 | 说明 |
|---|---|---|
| `errcode` | 是 | 0 = 正常，非 0 = 异常 |
| `result` | errcode=0 时必填 | true = 目标用户，false = 非目标 |
| `rta_id_list` | result=true 时必填 | 命中的投放 ID 列表 |

---

## 四、联调测试

| 项目 | 值 |
|---|---|
| 测试地址 | `https://rta.qianyichuanmei.com.cn/rta/xxx` |
| 命中 OAID | 由千易运营提供 |
| 不命中 OAID | 由千易运营提供 |

### 联调检查项

1. 命中 OAID → `result: true`
2. 不命中 OAID → `result: false`
3. 响应时间 < 200ms
