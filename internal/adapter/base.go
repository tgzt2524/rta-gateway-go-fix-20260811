package adapter

import "rta-gateway/internal/model"

// ChannelAdapter 渠道适配器 — 流量方（发起广告请求，接收竞价结果）
type ChannelAdapter interface {
	// ParseRequest 渠道请求 → 内部标准
	ParseRequest(raw []byte) (*model.CanonicalRequest, error)
	// BuildResponse 内部标准 → 渠道响应
	BuildResponse(canonical *model.CanonicalResponse) ([]byte, error)
}

// CustomerAdapter 客户适配器 — 竞价方（接收广告请求，返回出价/rtaIdList）
type CustomerAdapter interface {
	// BuildRequest 内部标准 → 客户请求
	BuildRequest(canonical *model.CanonicalRequest) ([]byte, string, error) // body, content-type, error
	// ParseResponse 客户响应 → 内部标准
	ParseResponse(raw []byte) (*model.CanonicalResponse, error)
}
