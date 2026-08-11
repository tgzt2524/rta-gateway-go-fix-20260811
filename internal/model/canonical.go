package model

// ─── 操作系统枚举 ────────────────────────────────
// 统一为 int，兼容荣耀 (os=string "android") 和微博 (os=enum 0/1/2/3)

const (
	OSUnknown = 0
	OSAndroid = 1 // QTT: ANDROID=1
	OSIOS     = 2 // QTT: IOS=2
	OSOther   = 3
)

// ─── 内部标准请求 ──────────────────────────────────

type CanonicalRequest struct {
	// 请求标识
	RequestID   string `json:"request_id"`
	RequestTime int64  `json:"request_time"` // 毫秒时间戳

	// 设备信息
	Device DeviceInfo `json:"device"`

	// 渠道侧 RTA ID 列表（荣耀：rtaIdList）
	RTAIdList []string `json:"rta_id_list"`

	// 行业质量分（荣耀特有）
	QualityScores []QualityScore `json:"quality_scores,omitempty"`

	// 广告信息列表（微博：adInfo）
	AdInfos []AdInfo `json:"ad_infos,omitempty"`
}

type DeviceInfo struct {
	// 操作系统 (0=unknown, 1=iOS, 2=Android)
	OS int `json:"os"`

	// 设备传播名/机型，荣耀用 propagationName，微博用 model
	Model string `json:"model"`

	// 设备品牌，荣耀无此字段，微博有 BRAND
	Brand string `json:"brand"`

	// 系统版本号
	OSVersion string `json:"os_version"`

	// UA
	UA string `json:"ua"`

	// IP (v4)
	IP string `json:"ip"`
	// IPv6（荣耀 v1.0.7 新增）
	IPv6 string `json:"ipv6,omitempty"`

	// ─── 设备标识符 ───────────────────────────

	// OAID 原值
	OAID string `json:"oaid,omitempty"`
	// OAID MD5 大写
	OAIDMD5 string `json:"oaid_md5,omitempty"`

	// IMEI 原值（微博特有）
	IMEI string `json:"imei,omitempty"`
	// IMEI MD5 大写
	IMEIMD5 string `json:"imei_md5,omitempty"`

	// IDFA 原值（微博特有）
	IDFA string `json:"idfa,omitempty"`
	// IDFA MD5 大写
	IDFAMD5 string `json:"idfa_md5,omitempty"`

	// 中广协 CAID（微博特有）
	CAID string `json:"caid,omitempty"`

	// Android ID MD5（微博特有）
	AndroidIDMD5 string `json:"android_id_md5,omitempty"`
}

// 行业质量分（荣耀）
type QualityScore struct {
	ConvType string  `json:"conv_type"` // 转化意向类型
	Score    float64 `json:"score"`     // 质量分 [0,1]
}

// 广告信息（微博）
type AdInfo struct {
	DeliverID   string `json:"deliver_id,omitempty"`   // DSP 计划 ID
	PVTrackURL  string `json:"pv_track_url,omitempty"`  // 曝光监测 URL
	FID         string `json:"fid,omitempty"`           // 投放订单 ID
}

// ─── 内部标准响应 ──────────────────────────────────

type CanonicalResponse struct {
	// 是否参竞
	Bid bool `json:"bid"` // false=不投/不感兴趣

	// RTA 信息列表（荣耀用）
	RTAInfoList []RTAInfo `json:"rta_info_list,omitempty"`

	// 广告信息列表（微博用）
	AdInfos []AdInfo `json:"ad_infos,omitempty"`

	// 响应码
	Code int `json:"code"`

	// 内部耗时 ms（QTT RTA 必传）
	CostTimeMs int64 `json:"cost_time_ms,omitempty"`
}

// RTA 信息（荣耀）
type RTAInfo struct {
	RTAId    string  `json:"rta_id"`
	RTAExpId string  `json:"rta_exp_id,omitempty"` // 实验策略 ID
	PriceRate float64 `json:"price_rate,omitempty"`  // 调价比率，默认 1

	// 按计费类型出价（CPC/CPD/CPM，单位：元）
	PriceInfo map[string]float64 `json:"price_info,omitempty"`
	// 按转化目标出价（convType → CPA价格，单位：元）
	ConvPriceInfo map[string]float64 `json:"conv_price_info,omitempty"`
}
