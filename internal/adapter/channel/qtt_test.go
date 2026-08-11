package channel

import (
	"encoding/binary"
	"testing"
)

func qttBytesField(field int, payload []byte) []byte {
	result := binary.AppendUvarint(nil, uint64(field<<3|2))
	result = binary.AppendUvarint(result, uint64(len(payload)))
	return append(result, payload...)
}

func qttVarintField(field int, value uint64) []byte {
	result := binary.AppendUvarint(nil, uint64(field<<3))
	return binary.AppendUvarint(result, value)
}

func TestQTTParseRequestRejectsMalformedInput(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
	}{
		{name: "truncated request id", raw: []byte{0x0a, 0x05, 'a'}},
		{name: "truncated device", raw: []byte{0x1a, 0x02, 0x0a, 0x05}},
		{name: "truncated nested varint", raw: []byte{0x28, 0x80}},
		{name: "unknown length exceeds buffer", raw: []byte{0x22, 0x04, 0x01}},
		{name: "invalid wire type", raw: []byte{0x0e}},
		{name: "invalid field number", raw: []byte{0x00}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("ParseRequest panicked: %v", recovered)
				}
			}()
			if _, err := (&QTTAdapter{}).ParseRequest(test.raw); err == nil {
				t.Fatal("ParseRequest returned nil error for malformed input")
			}
		})
	}
}

func TestQTTParseRequestValidMessage(t *testing.T) {
	deviceID := append(qttVarintField(1, 5), qttBytesField(2, []byte("oaid-value"))...)
	device := append(qttVarintField(1, 2), qttBytesField(2, deviceID)...)
	raw := append(qttBytesField(1, []byte("request-1")), qttBytesField(3, device)...)

	req, err := (&QTTAdapter{}).ParseRequest(raw)
	if err != nil {
		t.Fatalf("ParseRequest returned error: %v", err)
	}
	if req.RequestID != "request-1" {
		t.Fatalf("RequestID = %q, want request-1", req.RequestID)
	}
	if req.Device.OS != 2 || req.Device.OAID != "oaid-value" {
		t.Fatalf("unexpected device: %+v", req.Device)
	}
}

func FuzzQTTParseRequestNoPanic(f *testing.F) {
	f.Add([]byte{0x0a, 0x01, 'r'})
	f.Fuzz(func(t *testing.T, raw []byte) {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Fatalf("ParseRequest panicked: %v", recovered)
			}
		}()
		_, _ = (&QTTAdapter{}).ParseRequest(raw)
	})
}
