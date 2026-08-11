package customer

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

// 智节(Zhijie) RTA 适配器 — JSON 协议 + MD5 签名(header)
// 正式文档: https://rta.izjie.cn/rta (POST JSON)
// 点击上报: https://zdex.izjie.cn/cpa/click?ckey=...
// 签名: sign = md5(req_id + "_" + ts + "_" + secretKey), 32位小写, 放在 header 中

type ZhijieConfig struct {
	Ckey        string            `json:"ckey"`        // 链接唯一标识, 由智节提供
	SecretKey   string            `json:"secret_key"`  // 签名密钥
	TestOAIDMap map[string]string `json:"test_oaid_map"`
}

type ZhijieAdapter struct {
	cfg ZhijieConfig
}

func NewZhijieAdapter(cfg ZhijieConfig) *ZhijieAdapter {
	return &ZhijieAdapter{cfg: cfg}
}

// zhijieRTARequest 智节 RTA 请求体
type zhijieRTARequest struct {
	ReqID     string   `json:"req_id"`
	Ckey      string   `json:"ckey"`
	Ckeys     []string `json:"ckeys,omitempty"`
	IP        string   `json:"ip"`
	UA        string   `json:"ua"`
	IMEI      string   `json:"imei,omitempty"`
	IMEIMd5   string   `json:"imei_md5,omitempty"`
	OAID      string   `json:"oaid,omitempty"`
	OAIDMd5   string   `json:"oaid_md5,omitempty"`
	IDFA      string   `json:"idfa,omitempty"`
	IDFAMd5   string   `json:"idfa_md5,omitempty"`
	CAID      string   `json:"caid,omitempty"`
	Mac       string   `json:"mac,omitempty"`
	AndroidID string   `json:"android_id,omitempty"`
	OS        int      `json:"os"`  // 1=iOS, 2=Android
	OSV       string   `json:"osv,omitempty"`
	Model     string   `json:"model,omitempty"`
}

// zhijieRTAResponse 智节 RTA 响应
type zhijieRTAResponse struct {
	ReqID   string   `json:"req_id"`
	IsTA    bool     `json:"is_ta"`    // true=参竞, false=不参竞
	Errno   int      `json:"errno"`    // 0=正常, 非0=异常
	Errmsg  string   `json:"errmsg"`
	RtaIDs  []string `json:"rta_ids"`  // 成功参竞的ckey集合
}

// BuildRequest 构建智节 RTA JSON 请求
func (a *ZhijieAdapter) BuildRequest(canonical *model.CanonicalRequest) ([]byte, string, error) {
	oaid := canonical.Device.OAID
	oaidMD5 := strings.ToLower(canonical.Device.OAIDMD5)
	if mapped, ok := a.cfg.TestOAIDMap[oaid]; ok {
		oaid = mapped
	}
	if mapped, ok := a.cfg.TestOAIDMap[oaidMD5]; ok {
		oaidMD5 = strings.ToLower(mapped)
	}

	// 智节 os: 1=iOS, 2=Android
	osVal := 2 // 默认 Android
	switch canonical.Device.OS {
	case model.OSIOS:
		osVal = 1
	case model.OSAndroid:
		osVal = 2
	}

	req := zhijieRTARequest{
		ReqID:     canonical.RequestID,
		Ckey:      a.cfg.Ckey,
		IP:        canonical.Device.IP,
		UA:        canonical.Device.UA,
		IMEI:      canonical.Device.IMEI,
		IMEIMd5:   strings.ToLower(canonical.Device.IMEIMD5),
		OAID:      oaid,
		OAIDMd5:   oaidMD5,
		IDFA:      canonical.Device.IDFA,
		IDFAMd5:   strings.ToLower(canonical.Device.IDFAMD5),
		CAID:      canonical.Device.CAID,
		AndroidID: canonical.Device.AndroidIDMD5,
		OS:        osVal,
		OSV:       canonical.Device.OSVersion,
		Model:     canonical.Device.Model,
	}

	body, err := json.Marshal(req)
	return body, "application/json", err
}

// ParseResponse 解析智节 RTA JSON 响应
func (a *ZhijieAdapter) ParseResponse(raw []byte) (*model.CanonicalResponse, error) {
	var resp zhijieRTAResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("zhijie parse: %w", err)
	}

	// errno != 0 视为异常, 不参竞
	canonical := &model.CanonicalResponse{
		Bid:  resp.Errno == 0 && resp.IsTA,
		Code: resp.Errno,
	}

	// 命中时, 返回 rta_ids 作为 strategy_id
	if canonical.Bid && len(resp.RtaIDs) > 0 {
		for _, id := range resp.RtaIDs {
			canonical.RTAInfoList = append(canonical.RTAInfoList, model.RTAInfo{
				RTAId: id,
			})
		}
	}

	return canonical, nil
}

// SignHeaders 生成智节 RTA 鉴权 Headers
// sign = md5(req_id + "_" + ts + "_" + secretKey), 32位小写
// ts 为秒级时间戳, 有效窗口 ±60秒
func (a *ZhijieAdapter) SignHeaders(reqID string) map[string]string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	signStr := reqID + "_" + ts + "_" + a.cfg.SecretKey
	sign := fmt.Sprintf("%x", md5.Sum([]byte(signStr)))
	return map[string]string{
		"Content-Type": "application/json",
		"ts":           ts,
		"sign":         sign,
	}
}

// 智节转化类型映射 (conv_action string → QTT op2)
// 智节 callback 使用 conv_action 字段, 值为字符串
// V1.9 (2026-07-30): Android 用 android_ 前缀, iOS 用 ios_ 前缀
// 旧版 V1.8 用 eventid_ 前缀, 保留兼容
// QTT op2: 0=激活, 1=注册, 2=付费, 6=次留, 37=三留, 41=七留
var zhijieActionMap = map[string]int{
	// Android (V1.9)
	"android_activate":            0,
	"android_register":            1,
	"android_buy":                 2,
	"android_next_day_retention":  6,
	"android_3days_retention":     37,
	"android_7days_retention":     41,
	// Android (旧版V1.8兼容)
	"eventid_activate":            0,
	"eventid_register":            1,
	"eventid_buy":                 2,
	"eventid_next_day_retention":  6,
	"eventid_3days_retention":     37,
	"eventid_7days_retention":     41,
	// iOS
	"ios_activate":            0,
	"ios_register":            1,
	"ios_buy":                 2,
	"ios_next_day_retention":  6,
	"ios_3days_retention":     37,
	"ios_7days_retention":     41,
}

// ZhijieToQTTAction 将智节 conv_action 转换为趣头条 op2
func ZhijieToQTTAction(convAction string) (int, bool) {
	op2, ok := zhijieActionMap[convAction]
	return op2, ok
}

var _ adapter.CustomerAdapter = (*ZhijieAdapter)(nil)
