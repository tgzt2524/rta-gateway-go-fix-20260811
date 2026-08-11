package channel

import (
	"encoding/binary"
	"fmt"
	"strings"

	"rta-gateway/internal/adapter"
	"rta-gateway/internal/model"
)

type QTTAdapter struct{}

const maxQTTMessageSize = 1 << 20

func readQTTVarint(raw []byte) (uint64, int, error) {
	v, n := binary.Uvarint(raw)
	if n == 0 {
		return 0, 0, fmt.Errorf("truncated varint")
	}
	if n < 0 {
		return 0, 0, fmt.Errorf("varint overflow")
	}
	return v, n, nil
}

func readQTTBytes(raw []byte) ([]byte, int, error) {
	length, n, err := readQTTVarint(raw)
	if err != nil {
		return nil, 0, err
	}
	if length > maxQTTMessageSize {
		return nil, 0, fmt.Errorf("length %d exceeds limit %d", length, maxQTTMessageSize)
	}
	if length > uint64(len(raw)-n) {
		return nil, 0, fmt.Errorf("length %d exceeds remaining buffer %d", length, len(raw)-n)
	}
	end := n + int(length)
	return raw[n:end], end, nil
}

func (a *QTTAdapter) ParseRequest(raw []byte) (*model.CanonicalRequest, error) {
	if len(raw) > maxQTTMessageSize {
		return nil, fmt.Errorf("request body exceeds limit %d", maxQTTMessageSize)
	}
	req := &model.CanonicalRequest{}
	for len(raw) > 0 {
		tag, consumed, err := readQTTVarint(raw)
		if err != nil {
			return nil, fmt.Errorf("read field tag: %w", err)
		}
		raw = raw[consumed:]
		fn, wt := int(tag>>3), int(tag&7)
		if fn == 0 {
			return nil, fmt.Errorf("invalid field number 0")
		}

		switch {
		case fn == 1 && wt == 2: // req_id
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return nil, fmt.Errorf("read req_id: %w", err)
			}
			req.RequestID = string(payload)
			raw = raw[consumed:]

		case fn == 3 && wt == 2: // device
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return nil, fmt.Errorf("read device: %w", err)
			}
			if err := parseQTTDevice(payload, req); err != nil {
				return nil, fmt.Errorf("parse device: %w", err)
			}
			raw = raw[consumed:]

		default:
			var err error
			raw, err = skipWire(raw, wt)
			if err != nil {
				return nil, fmt.Errorf("skip field %d: %w", fn, err)
			}
		}
	}
	return req, nil
}

// caidEntry holds a CAID version+value pair parsed from QTT protobuf
type caidEntry struct {
	version string
	value   string
}

func parseQTTDevice(raw []byte, req *model.CanonicalRequest) error {
	var caidEntries []caidEntry
	for len(raw) > 0 {
		tag, n, err := readQTTVarint(raw)
		if err != nil {
			return fmt.Errorf("read field tag: %w", err)
		}
		raw = raw[n:]
		fn, wt := int(tag>>3), int(tag&7)
		if fn == 0 {
			return fmt.Errorf("invalid field number 0")
		}

		switch {
		case fn == 1 && wt == 0: // os
			v, n, err := readQTTVarint(raw)
			if err != nil {
				return fmt.Errorf("read os: %w", err)
			}
			req.Device.OS = int(v)
			raw = raw[n:]

		case fn == 2 && wt == 2: // dev_id (repeated)
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read device id: %w", err)
			}
			if err := parseQTTDeviceID(payload, req, &caidEntries); err != nil {
				return fmt.Errorf("parse device id: %w", err)
			}
			raw = raw[consumed:]

		case fn == 3 && wt == 2: // ip
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read ip: %w", err)
			}
			req.Device.IP = string(payload)
			raw = raw[consumed:]

		case fn == 4 && wt == 2: // useragent
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read useragent: %w", err)
			}
			req.Device.UA = string(payload)
			raw = raw[consumed:]

		case fn == 6 && wt == 2: // model
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read model: %w", err)
			}
			req.Device.Model = string(payload)
			raw = raw[consumed:]

		default:
			var err error
			raw, err = skipWire(raw, wt)
			if err != nil {
				return fmt.Errorf("skip field %d: %w", fn, err)
			}
		}
	}

	// Convert CAID entries to Weibo format: ver_caid,ver_caid
	// Weibo requires comma-separated version_caid pairs, new version first.
	// QTT sends CAID as repeated DeviceId entries with type=7 and optional ver field.
	if len(caidEntries) > 0 {
		var parts []string
		for _, e := range caidEntries {
			if e.version != "" && e.value != "" {
				parts = append(parts, e.version+"_"+e.value)
			}
		}
		if len(parts) > 0 {
			req.Device.CAID = strings.Join(parts, ",")
		}
	}
	return nil
}

func parseQTTDeviceID(raw []byte, req *model.CanonicalRequest, caidEntries *[]caidEntry) error {
	var idType, idVal string
	var isMD5 bool
	var ver string
	for len(raw) > 0 {
		tag, n, err := readQTTVarint(raw)
		if err != nil {
			return fmt.Errorf("read field tag: %w", err)
		}
		raw = raw[n:]
		fn, wt := int(tag>>3), int(tag&7)
		if fn == 0 {
			return fmt.Errorf("invalid field number 0")
		}

		switch {
		case fn == 1 && wt == 0: // type
			v, n, err := readQTTVarint(raw)
			if err != nil {
				return fmt.Errorf("read type: %w", err)
			}
			idType = qttDevTypeName(int(v))
			raw = raw[n:]
		case fn == 2 && wt == 2: // id
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read id: %w", err)
			}
			idVal = string(payload)
			raw = raw[consumed:]
		case fn == 3 && wt == 0: // is_md5
			v, n, err := readQTTVarint(raw)
			if err != nil {
				return fmt.Errorf("read is_md5: %w", err)
			}
			isMD5 = v == 1
			raw = raw[n:]
		case fn == 4 && wt == 2: // ver (CAID version, QTT v4.4+)
			payload, consumed, err := readQTTBytes(raw)
			if err != nil {
				return fmt.Errorf("read version: %w", err)
			}
			ver = string(payload)
			raw = raw[consumed:]
		default:
			var err error
			raw, err = skipWire(raw, wt)
			if err != nil {
				return fmt.Errorf("skip field %d: %w", fn, err)
			}
		}
	}

	switch idType {
	case "oaid":
		if isMD5 {
			req.Device.OAIDMD5 = idVal
		} else {
			req.Device.OAID = idVal
		}
	case "imei":
		if isMD5 {
			req.Device.IMEIMD5 = idVal
		} else {
			req.Device.IMEI = idVal
		}
	case "idfa":
		if isMD5 {
			req.Device.IDFAMD5 = idVal
		} else {
			req.Device.IDFA = idVal
		}
	case "androidid":
		if isMD5 {
			req.Device.AndroidIDMD5 = idVal
		}
	case "caid":
		*caidEntries = append(*caidEntries, caidEntry{version: ver, value: idVal})
	}
	return nil
}

func qttDevTypeName(t int) string {
	m := map[int]string{1: "imei", 2: "idfa", 3: "androidid", 5: "oaid", 7: "caid"}
	return m[t]
}

func (a *QTTAdapter) BuildResponse(canonical *model.CanonicalResponse) ([]byte, error) {
	var buf []byte
	sc := uint64(1) // BID_ABANDON
	if canonical.Bid {
		sc = 0 // BID_ALL
	}
	buf = append(buf, encodeVarint(1, sc)...) // status_code

	// cost_time (field 4): 广告主内部耗时 ms
	// 注意：proto 注释写"单位秒"是笔误，以 PDF 文档为准→单位毫秒
	buf = append(buf, encodeVarint(4, uint64(canonical.CostTimeMs))...)

	// strategy_id (field 5): 从 RTAInfoList 取 RTAId
	for _, info := range canonical.RTAInfoList {
		if info.RTAId != "" {
			buf = append(buf, encodeStr(5, info.RTAId)...)
		}
	}

	buf = append(buf, encodeVarint(10, 1)...) // success = true
	return buf, nil
}

func encodeStr(field int, s string) []byte {
	tag := binary.AppendUvarint(nil, uint64(field<<3|2))
	tag = binary.AppendUvarint(tag, uint64(len(s)))
	return append(tag, []byte(s)...)
}

func encodeVarint(field int, val uint64) []byte {
	tag := binary.AppendUvarint(nil, uint64(field<<3|0))
	return binary.AppendUvarint(tag, val)
}

func skipWire(raw []byte, wireType int) ([]byte, error) {
	switch wireType {
	case 0:
		_, n, err := readQTTVarint(raw)
		if err != nil {
			return nil, err
		}
		return raw[n:], nil
	case 1:
		if len(raw) < 8 {
			return nil, fmt.Errorf("truncated fixed64 field")
		}
		return raw[8:], nil
	case 2:
		_, consumed, err := readQTTBytes(raw)
		if err != nil {
			return nil, err
		}
		return raw[consumed:], nil
	case 5:
		if len(raw) < 4 {
			return nil, fmt.Errorf("truncated fixed32 field")
		}
		return raw[4:], nil
	default:
		return nil, fmt.Errorf("unsupported wire type %d", wireType)
	}
}

var _ adapter.ChannelAdapter = (*QTTAdapter)(nil)
