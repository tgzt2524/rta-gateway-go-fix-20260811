package customer

import (
	"encoding/binary"
	"fmt"
)

// ─── 手写 Protobuf 编解码 (proto2, 微博 RTA) ──────────
// 轻量实现，不依赖 protoc-gen-go

// ─── 数据结构 ──────────────────────────────────────

type weiboRequest struct {
	id     string
	os     int32
	device weiboDevice
	adInfo []weiboAdInfo
}

type weiboDevice struct {
	imei, imeiMd5, oaid, oaidMd5, idfa, idfaMd5, caid, ip, ua string
}

type weiboAdInfo struct {
	deliverID, pvTrackURL, fid string
	price                      int32 // v1.8 新增，fid出价（单位：分）
}

type weiboResponse struct {
	id            string
	idPresent     bool
	code          int
	codePresent   bool
	msg           string
	msgPresent    bool
	resultType    int
	resultPresent bool
	adInfo        []weiboAdInfo
}

// ─── Wire helpers ─────────────────────────────────

const (
	wireVarint = 0
	wireBytes  = 2
)

func makeTag(fieldNum int, wireType int) uint64 {
	return uint64(fieldNum<<3 | wireType)
}

// readVarint reads a varint from buf, returns (value, bytes consumed)
func readVarint(buf []byte) (uint64, int) {
	return binary.Uvarint(buf)
}

// readLengthDelimited reads a length-delimited field: returns (payload, total bytes consumed)
func readLengthDelimited(buf []byte, minLen int) ([]byte, int, error) {
	l, n := binary.Uvarint(buf)
	if n <= 0 {
		return nil, 0, fmt.Errorf("invalid length varint")
	}
	total := n + int(l)
	if total > len(buf) {
		return nil, 0, fmt.Errorf("length %d exceeds buffer size %d (at %d)", l, len(buf), n)
	}
	return buf[n:total], total, nil
}

// ─── Marshal: struct → protobuf bytes ──────────────

func (r *weiboRequest) marshal() []byte {
	var buf []byte

	// field 1: id (string, required)
	buf = append(buf, encodeString(1, r.id)...)

	// field 2: os (varint, optional, skip if 0)
	if r.os != 0 {
		buf = append(buf, encodeVarint(2, uint64(r.os))...)
	}

	// field 3: device (message)
	dev := r.device.marshal()
	if len(dev) > 0 {
		buf = append(buf, encodeMessage(3, dev)...)
	}

	// field 4: adInfo (repeated)
	for _, ad := range r.adInfo {
		buf = append(buf, encodeMessage(4, ad.marshal())...)
	}

	return buf
}

func (d *weiboDevice) marshal() []byte {
	var buf []byte
	buf = optStr(buf, 1, d.imei)
	buf = optStr(buf, 2, d.imeiMd5)
	buf = optStr(buf, 3, d.oaid)
	buf = optStr(buf, 4, d.oaidMd5)
	buf = optStr(buf, 5, d.idfa)
	buf = optStr(buf, 6, d.idfaMd5)
	buf = optStr(buf, 7, d.caid)
	buf = optStr(buf, 8, d.ip)
	buf = optStr(buf, 9, d.ua)
	return buf
}

func (ad *weiboAdInfo) marshal() []byte {
	var buf []byte
	buf = optStr(buf, 1, ad.deliverID)
	buf = optStr(buf, 2, ad.pvTrackURL)
	buf = optStr(buf, 3, ad.fid)
	// v1.8 新增 price 字段（field 4, int32）
	if ad.price > 0 {
		buf = append(buf, encodeVarint(4, uint64(ad.price))...)
	}
	return buf
}

func encodeVarint(field int, val uint64) []byte {
	tag := binary.AppendUvarint(nil, makeTag(field, wireVarint))
	return binary.AppendUvarint(tag, val)
}

func encodeString(field int, val string) []byte {
	tag := binary.AppendUvarint(nil, makeTag(field, wireBytes))
	lenBytes := binary.AppendUvarint(nil, uint64(len(val)))
	return append(append(tag, lenBytes...), []byte(val)...)
}

func encodeMessage(field int, msg []byte) []byte {
	tag := binary.AppendUvarint(nil, makeTag(field, wireBytes))
	lenBytes := binary.AppendUvarint(nil, uint64(len(msg)))
	return append(append(tag, lenBytes...), msg...)
}

func optStr(buf []byte, field int, val string) []byte {
	if val == "" {
		return buf
	}
	return append(buf, encodeString(field, val)...)
}

// ─── Unmarshal: protobuf bytes → weiboResponse ────

func parseWeiboResponse(raw []byte) (*weiboResponse, error) {
	resp := &weiboResponse{}

	for len(raw) > 0 {
		tag, n := binary.Uvarint(raw)
		if n <= 0 {
			return nil, fmt.Errorf("invalid varint tag at offset")
		}
		raw = raw[n:]
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x7)

		switch {
		case fieldNum == 1 && wireType == wireBytes:
			payload, consumed, err := readLengthDelimited(raw, 0)
			if err != nil {
				return nil, fmt.Errorf("field 1(id): %w", err)
			}
			resp.id = string(payload)
			resp.idPresent = true
			raw = raw[consumed:]

		case fieldNum == 2 && wireType == wireVarint:
			v, m := binary.Uvarint(raw)
			if m <= 0 {
				return nil, fmt.Errorf("invalid code varint")
			}
			resp.code = int(int32(v))
			resp.codePresent = true
			raw = raw[m:]

		case fieldNum == 3 && wireType == wireBytes:
			payload, consumed, err := readLengthDelimited(raw, 0)
			if err != nil {
				return nil, fmt.Errorf("field 3(msg): %w", err)
			}
			resp.msg = string(payload)
			resp.msgPresent = true
			raw = raw[consumed:]

		case fieldNum == 4 && wireType == wireVarint:
			v, m := binary.Uvarint(raw)
			if m <= 0 {
				return nil, fmt.Errorf("invalid result_type varint")
			}
			resp.resultType = int(int32(v))
			resp.resultPresent = true
			raw = raw[m:]

		case fieldNum == 5 && wireType == wireBytes:
			payload, consumed, err := readLengthDelimited(raw, 0)
			if err != nil {
				return nil, fmt.Errorf("field 5(adInfo): %w", err)
			}
			ad, err := parseWeiboAdInfo(payload)
			if err != nil {
				return nil, fmt.Errorf("field 5(adInfo): %w", err)
			}
			resp.adInfo = append(resp.adInfo, *ad)
			raw = raw[consumed:]

		default:
			// skip unknown field
			switch wireType {
			case wireVarint:
				_, m := binary.Uvarint(raw)
				if m <= 0 {
					return nil, fmt.Errorf("skip varint failed at field %d", fieldNum)
				}
				raw = raw[m:]
			case wireBytes:
				_, consumed, err := readLengthDelimited(raw, 0)
				if err != nil {
					return nil, fmt.Errorf("skip bytes failed at field %d: %w", fieldNum, err)
				}
				raw = raw[consumed:]
			default:
				return nil, fmt.Errorf("unknown wire type %d at field %d", wireType, fieldNum)
			}
		}
	}
	if !resp.idPresent || !resp.codePresent || !resp.msgPresent || !resp.resultPresent {
		return nil, fmt.Errorf("missing required response field: id=%t code=%t msg=%t result_type=%t",
			resp.idPresent, resp.codePresent, resp.msgPresent, resp.resultPresent)
	}
	return resp, nil
}

func parseWeiboAdInfo(raw []byte) (*weiboAdInfo, error) {
	ad := &weiboAdInfo{}
	for len(raw) > 0 {
		tag, n := binary.Uvarint(raw)
		if n <= 0 {
			return nil, fmt.Errorf("invalid adInfo tag")
		}
		raw = raw[n:]
		fn := int(tag >> 3)
		wt := int(tag & 0x7)

		if wt == wireVarint && fn == 4 {
			v, m := binary.Uvarint(raw)
			if m <= 0 {
				return nil, fmt.Errorf("invalid adInfo price")
			}
			ad.price = int32(v)
			raw = raw[m:]
			continue
		}
		if wt != wireBytes {
			return nil, fmt.Errorf("unsupported adInfo wire type %d", wt)
		}

		payload, consumed, err := readLengthDelimited(raw, 0)
		if err != nil {
			return nil, fmt.Errorf("read adInfo field %d: %w", fn, err)
		}

		switch fn {
		case 1:
			ad.deliverID = string(payload)
		case 2:
			ad.pvTrackURL = string(payload)
		case 3:
			ad.fid = string(payload)
		case 4:
			v, _ := binary.Uvarint(payload)
			ad.price = int32(v)
		}
		raw = raw[consumed:]
	}
	return ad, nil
}
