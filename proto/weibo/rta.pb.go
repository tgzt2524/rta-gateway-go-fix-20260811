// Code generated manually (proto schema from docs). DO NOT EDIT.
package weibo

// OS 枚举 (proto2 enum)
type OS int32

const (
	OS_OS_UNKNOWN OS = 0
	OS_OS_IOS     OS = 1
	OS_OS_ANDROID OS = 2
	OS_OS_OTHER   OS = 3
)

// Device 设备信息
type Device struct {
	Imei    *string `protobuf:"bytes,1,opt,name=imei" json:"imei,omitempty"`
	ImeiMd5 *string `protobuf:"bytes,2,opt,name=imei_md5" json:"imei_md5,omitempty"`
	Oaid    *string `protobuf:"bytes,3,opt,name=oaid" json:"oaid,omitempty"`
	OaidMd5 *string `protobuf:"bytes,4,opt,name=oaid_md5" json:"oaid_md5,omitempty"`
	Idfa    *string `protobuf:"bytes,5,opt,name=idfa" json:"idfa,omitempty"`
	IdfaMd5 *string `protobuf:"bytes,6,opt,name=idfa_md5" json:"idfa_md5,omitempty"`
	Caid    *string `protobuf:"bytes,7,opt,name=caid" json:"caid,omitempty"`
	IP      *string `protobuf:"bytes,8,opt,name=ip" json:"ip,omitempty"`
	UA      *string `protobuf:"bytes,9,opt,name=ua" json:"ua,omitempty"`
}

// AdInfo 广告信息
type AdInfo struct {
	DeliverID  *string `protobuf:"bytes,1,opt,name=deliver_id" json:"deliver_id,omitempty"`
	PVTrackURL *string `protobuf:"bytes,2,opt,name=pv_track_url" json:"pv_track_url,omitempty"`
	FID        *string `protobuf:"bytes,3,opt,name=fid" json:"fid,omitempty"`
}

// RtaRequest 微博 RTA 请求
type RtaRequest struct {
	ID     *string   `protobuf:"bytes,1,req,name=id" json:"id,omitempty"`
	OS     *OS       `protobuf:"varint,2,opt,name=os,enum=weibo.OS" json:"os,omitempty"`
	Device *Device   `protobuf:"bytes,3,opt,name=device" json:"device,omitempty"`
	AdInfo []*AdInfo `protobuf:"bytes,4,rep,name=adInfo" json:"adInfo,omitempty"`
}

// RtaResponseInfo 微博 RTA 响应
type RtaResponseInfo struct {
	ID         *string   `protobuf:"bytes,1,req,name=id" json:"id,omitempty"`
	Code       *int32    `protobuf:"varint,2,req,name=code" json:"code,omitempty"`
	Msg        *string   `protobuf:"bytes,3,req,name=msg" json:"msg,omitempty"`
	ResultType *int32    `protobuf:"varint,4,req,name=result_type" json:"result_type,omitempty"`
	AdInfo     []*AdInfo `protobuf:"bytes,5,rep,name=adInfo" json:"adInfo,omitempty"`
}
