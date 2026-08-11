package customer

import "testing"

func weiboResponseBytes(id, msg string, code, resultType int, includeResult, includeMsg bool) []byte {
	var raw []byte
	raw = append(raw, encodeString(1, id)...)
	raw = append(raw, encodeVarint(2, uint64(int32(code)))...)
	if includeMsg {
		raw = append(raw, encodeString(3, msg)...)
	}
	if includeResult {
		raw = append(raw, encodeVarint(4, uint64(int32(resultType)))...)
	}
	return raw
}

func TestWeiboParseResponseRequiresRequiredFields(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
	}{
		{name: "empty body", raw: nil},
		{name: "id and code only", raw: weiboResponseBytes("req-1", "", 0, 0, false, false)},
		{name: "missing result type", raw: weiboResponseBytes("req-1", "success", 0, 0, false, true)},
		{name: "missing message", raw: weiboResponseBytes("req-1", "", 0, 0, true, false)},
		{name: "bad length", raw: []byte{0x0a, 0x05, 'x'}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseWeiboResponse(test.raw); err == nil {
				t.Fatal("parseWeiboResponse returned nil error")
			}
		})
	}
}

func TestWeiboParseResponseBidRequiresSuccessCode(t *testing.T) {
	tests := []struct {
		name       string
		code       int
		resultType int
		wantBid    bool
	}{
		{name: "valid bid", code: 0, resultType: 0, wantBid: true},
		{name: "explicit no bid", code: 0, resultType: 1, wantBid: false},
		{name: "unknown result type", code: 0, resultType: 2, wantBid: false},
		{name: "business failure", code: 10000, resultType: 0, wantBid: false},
	}

	adapter := NewWeiboAdapter(WeiboConfig{RtaID: "rta-1"})
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := adapter.ParseResponse(weiboResponseBytes("req-1", "success", test.code, test.resultType, true, true))
			if err != nil {
				t.Fatalf("ParseResponse returned error: %v", err)
			}
			if response.Bid != test.wantBid {
				t.Fatalf("Bid = %v, want %v", response.Bid, test.wantBid)
			}
		})
	}
}
