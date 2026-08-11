package convert

import (
	"fmt"
	"strings"
)

// ─── 微博 action_type → 趣头条 op2 映射表 ──────────
//
// 微博转化回调使用 action_type 字段，趣头条使用 op2 字段。
// 两个系统的枚举值不同，需要中间翻译。
//
// 微博 action_type 枚举（CPA采买监测接入文档 v3.0）：
//   1 或 空 = 激活
//   2       = 下单
//   3       = 注册
//   4       = 付费
//   7       = 次日留存
//   8       = APP内打开
//   9       = 三日留存
//   10      = 七日留存
//   21      = 表单提交
//   31      = 首日首次付费
//   32      = 首日非首次付费
//
// 趣头条 op2 枚举（API对接V4.4）：
//   0  = 激活
//   1  = 注册
//   2  = 付费
//   6  = 次留
//   26 = 表单提交
//   37 = 三留
//   41 = 七留

var weiboToQTTMap = map[int]int{
	1:  0,  // 激活 → 激活
	2:  2,  // 下单 → 付费（QTT无"下单"，降级为付费）
	3:  1,  // 注册 → 注册
	4:  2,  // 付费 → 付费
	7:  6,  // 次日留存 → 次留
	8:  0,  // APP内打开 → 激活（QTT无"APP内打开"，降级为激活）
	9:  37, // 三日留存 → 三留
	10: 41, // 七日留存 → 七留
	21: 26, // 表单提交 → 表单提交
	31: 2,  // 首日首次付费 → 付费
	32: 2,  // 首日非首次付费 → 付费
}

// WeiboToQTTAction 将微博 action_type 转换为趣头条 op2
// 返回 (op2, ok)，ok=false 表示无映射（未知类型）
func WeiboToQTTAction(actionType int) (int, bool) {
	op2, ok := weiboToQTTMap[actionType]
	return op2, ok
}

// YuanToFen 将微博金额（元）转换为趣头条金额（分）
// 微博 cost_price 单位为元，趣头条 amt 单位为分
func YuanToFen(yuan float64) int {
	return int(yuan * 100)
}

// FormatQTTCallbackURL 构建趣头条转化回调 URL
// 在原始 callback_url 后追加 op2 和 amt 参数
// QTT文档："在 decode 以后的值尾部，拼接&op2 参数"
// QTT 线上 callback_url 通常已包含 query 参数（如 ?t=active_third&iclicashsid=xxx），
// 所以直接拼接 &op2= 即可。但如果 callback_url 不包含 ?，则用 ?op2= 开头。
func FormatQTTCallbackURL(callbackURL string, op2 int, amt int) string {
	sep := "&"
	if !strings.Contains(callbackURL, "?") {
		sep = "?"
	}
	if amt > 0 {
		return fmt.Sprintf("%s%sop2=%d&amt=%d", callbackURL, sep, op2, amt)
	}
	return fmt.Sprintf("%s%sop2=%d", callbackURL, sep, op2)
}
