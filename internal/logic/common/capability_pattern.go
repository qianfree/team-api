package common

import "strings"

// 疑似「渠道能力缺失」判定（P2 能力漂移闭环，设计方案 §10.3）。
// 放在 logic/common：monitor（漂移检测 cron）与 admin（渠道错误列表行级打标）
// 都要消费，而 admin 不能反向 import monitor（会成环：monitor→middleware→admin）。

// capabilityMismatchPatterns 疑似能力缺失的消息关键词（小写子串匹配）。
// 上游错误原文异构（部分渠道整体透传响应体），关键词取规格词汇的公共子串，
// 宁可漏报不可误报：命中即视为「疑似」，最终由人工判断是否补配声明。
var capabilityMismatchPatterns = []string{
	"resolution", "duration", "aspect_ratio", "aspect ratio",
	"unsupported param", "not support", "invalid param", "parameter.*not",
	"size not", "unsupported resolution", "unsupported duration",
	"frame_rate", "fps", "watermark", "不支持的分辨率", "不支持时长",
}

// LooksLikeCapabilityMismatch 判定一条渠道错误是否疑似「能力缺失」
// （4xx + 规格/参数类关键词）。纯函数，无 I/O。
func LooksLikeCapabilityMismatch(statusCode int, message string) bool {
	if statusCode < 400 || statusCode >= 500 {
		return false
	}
	msg := strings.ToLower(message)
	for _, p := range capabilityMismatchPatterns {
		if strings.Contains(msg, p) {
			return true
		}
	}
	return false
}
