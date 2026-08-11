package customer

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

// 优优(YouYou) RTA 适配器 — JSON 协议 + HMAC-SHA256 签名
// RTA URL: https://rta-gzqy.rtaserve.com/rta/router/V100/open/common?channel=1105&token=xxx&rtaId=1152
// Click URL: https://ocpx.mktad.cn/ocpx/router/V100/monitor/media?reportType=6&dispatchCenterId=61633&...

type YouYouConfig struct {
	Channel     int               `json:"channel"`      // 渠道标识, 如 1105
	Token       string            `json:"token"`        // 秘钥(用于HMAC签名), 如 "v7s6h84c3avgrqu20fssu9xbrx7qq2t4"
	RtaIDList   []int             `json:"rta_id_list"`  // RTA任务ID列表, 如 [1152]
	TestOAIDMap map[string]string `json:"test_oaid_map"`
}

type YouYouAdapter struct {
	cfg YouYouConfig
}

func NewYouYouAdapter(cfg YouYouConfig) *YouYouAdapter {
	return &YouYouAdapter{cfg: cfg}
}

// youyouDeviceInfo 设备信息 (嵌套对象, camelCase)
type youyouDeviceInfo struct {
	IMEI    string `json:"imei,omitempty"`
	IMEIMd5 string `json:"imeiMd5,omitempty"`
	OAID    string `json:"oaid,omitempty"`
	OAIDMd5 string `json:"oaidMd5,omitempty"`
	IDFA    string `json:"idfa,omitempty"`
	IDFAMd5 string `json:"idfaMd5,omitempty"`
}

// youyouRTARequest 优优 RTA 请求体
type youyouRTARequest struct {
	RequestID    string          `json:"requestId"`
	RequestTime int64           `json:"requestTime"`
	Channel     int             `json:"channel"`
	RtaIDList   []int           `json:"rtaIdList"`
	DeviceInfo  youyouDeviceInfo `json:"deviceInfo"`
	Sign        string          `json:"sign"`
	IP          string          `json:"ip,omitempty"`
	UA          string          `json:"ua,omitempty"`
}

// youyouRTAResponse 优优 RTA 响应
type youyouRTAResponse struct {
	Code      int    `json:"code"`       // 1=成功, 2=失败, 3=鉴权失败, 4=QPS限流, 5=服务不可用
	Msg       string `json:"msg"`
	Result    string `json:"result"`     // "yes"=参竞, "no"=不参竞
	RtaIDList []int  `json:"rtaIdList"`  // 命中的RTA ID列表
}

// BuildRequest 构建优优 RTA JSON 请求 (含 HMAC-SHA256 签名)
func (a *YouYouAdapter) BuildRequest(canonical *model.CanonicalRequest) ([]byte, string, error) {
	// 联调 oaid 映射
	oaid := canonical.Device.OAID
	oaidMD5 := strings.ToLower(canonical.Device.OAIDMD5)
	if mapped, ok := a.cfg.TestOAIDMap[oaid]; ok {
		oaid = mapped
	}
	if mapped, ok := a.cfg.TestOAIDMap[oaidMD5]; ok {
		oaidMD5 = strings.ToLower(mapped)
	}

	// 文档要求: 设备信息 N选一, "传一即可：原值 > MD5值"
	// 优先 oaid 原值, 其次 oaidMd5, 再其次 imei/idfa
	// 不能同时传多个设备字段, 否则优优Java端 JSONUtil.toJsonStr 与 Go json.Marshal 格式不一致导致签名不匹配
	var deviceInfo youyouDeviceInfo
	if oaid != "" {
		deviceInfo.OAID = oaid
	} else if oaidMD5 != "" {
		deviceInfo.OAIDMd5 = oaidMD5
	} else if canonical.Device.IMEI != "" {
		deviceInfo.IMEI = canonical.Device.IMEI
	} else if strings.ToLower(canonical.Device.IMEIMD5) != "" {
		deviceInfo.IMEIMd5 = strings.ToLower(canonical.Device.IMEIMD5)
	} else if canonical.Device.IDFA != "" {
		deviceInfo.IDFA = canonical.Device.IDFA
	} else if strings.ToLower(canonical.Device.IDFAMD5) != "" {
		deviceInfo.IDFAMd5 = strings.ToLower(canonical.Device.IDFAMD5)
	}

	requestTime := canonical.RequestTime
	if requestTime == 0 {
		requestTime = time.Now().UnixMilli()
	}

	req := youyouRTARequest{
		RequestID:    canonical.RequestID,
		RequestTime:  requestTime,
		Channel:     a.cfg.Channel,
		RtaIDList:    a.cfg.RtaIDList,
		DeviceInfo:   deviceInfo,
		IP:           canonical.Device.IP,
		UA:           canonical.Device.UA,
	}

	// 生成签名: sign = sha256HMAC(requestId + requestTime + channel + JSON(deviceInfo), token)
	deviceInfoJSON, _ := json.Marshal(deviceInfo)
	signStr := fmt.Sprintf("%s%d%d%s", req.RequestID, req.RequestTime, req.Channel, string(deviceInfoJSON))
	h := hmac.New(sha256.New, []byte(a.cfg.Token))
	h.Write([]byte(signStr))
	req.Sign = hex.EncodeToString(h.Sum(nil))

	body, err := json.Marshal(req)
	return body, "application/json", err
}

// ParseResponse 解析优优 RTA JSON 响应
func (a *YouYouAdapter) ParseResponse(raw []byte) (*model.CanonicalResponse, error) {
	var resp youyouRTAResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("youyou parse: %w", err)
	}

	// result="yes" → 参竞(Bid=true), result="no" → 不参竞(Bid=false)
	canonical := &model.CanonicalResponse{
		Bid:  resp.Code == 1 && resp.Result == "yes",
		Code: resp.Code,
	}

	// 如果命中, 返回 rtaIdList
	if canonical.Bid && len(resp.RtaIDList) > 0 {
		for _, id := range resp.RtaIDList {
			canonical.RTAInfoList = append(canonical.RTAInfoList, model.RTAInfo{
				RTAId: fmt.Sprintf("%d", id),
			})
		}
	}

	return canonical, nil
}

// 优优转化类型映射 (OCPX transformType → QTT op2)
// OCPX文档: 1=激活, 2=新登, 3=唤醒, 4=次日回访, 5=下单, 6=购买, 7=首唤, 8=首购
var youyouActionMap = map[int]int{
	1: 0, // 激活 → op2=0
	2: 1, // 新登 → op2=1 (注册)
	4: 6, // 次日回访 → op2=6 (次留)
	6: 2, // 购买 → op2=2 (付费)
}

func YouYouToQTTAction(actionType int) (int, bool) {
	op2, ok := youyouActionMap[actionType]
	return op2, ok
}

var _ adapter.CustomerAdapter = (*YouYouAdapter)(nil)
