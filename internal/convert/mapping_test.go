package convert

import (
	"testing"
)

func TestWeiboToQTTAction(t *testing.T) {
	tests := []struct {
		name       string
		actionType int
		wantOp2    int
		wantOk     bool
	}{
		{"激活", 1, 0, true},
		{"注册", 3, 1, true},
		{"付费", 4, 2, true},
		{"次日留存", 7, 6, true},
		{"三日留存", 9, 37, true},
		{"七日留存", 10, 41, true},
		{"表单提交", 21, 26, true},
		{"下单→付费", 2, 2, true},
		{"APP内打开→激活", 8, 0, true},
		{"首日首次付费→付费", 31, 2, true},
		{"首日非首次付费→付费", 32, 2, true},
		{"未知类型", 999, 0, false},
		{"零值", 0, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op2, ok := WeiboToQTTAction(tt.actionType)
			if ok != tt.wantOk {
				t.Errorf("WeiboToQTTAction(%d) ok = %v, want %v", tt.actionType, ok, tt.wantOk)
			}
			if ok && op2 != tt.wantOp2 {
				t.Errorf("WeiboToQTTAction(%d) op2 = %d, want %d", tt.actionType, op2, tt.wantOp2)
			}
		})
	}
}

func TestYuanToFen(t *testing.T) {
	tests := []struct {
		yuan  float64
		wantF int
	}{
		{5.2, 520},
		{0.01, 1},
		{100, 10000},
		{0, 0},
		{1.5, 150},
		{99.99, 9999},
	}

	for _, tt := range tests {
		got := YuanToFen(tt.yuan)
		if got != tt.wantF {
			t.Errorf("YuanToFen(%f) = %d, want %d", tt.yuan, got, tt.wantF)
		}
	}
}

func TestFormatQTTCallbackURL(t *testing.T) {
	// 无金额
	got := FormatQTTCallbackURL("https://trace-api.aiclk.com/convert?aid=123", 0, 0)
	want := "https://trace-api.aiclk.com/convert?aid=123&op2=0"
	if got != want {
		t.Errorf("FormatQTTCallbackURL without amt = %s, want %s", got, want)
	}

	// 有金额
	got = FormatQTTCallbackURL("https://trace-api.aiclk.com/convert?aid=123", 2, 520)
	want = "https://trace-api.aiclk.com/convert?aid=123&op2=2&amt=520"
	if got != want {
		t.Errorf("FormatQTTCallbackURL with amt = %s, want %s", got, want)
	}
}
