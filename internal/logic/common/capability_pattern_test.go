package common

import "testing"

func TestLooksLikeCapabilityMismatch(t *testing.T) {
	cases := []struct {
		name       string
		statusCode int
		message    string
		want       bool
	}{
		{"分辨率不支持", 400, "unsupported resolution: 2K", true},
		{"时长不支持", 400, "duration 30s is not allowed for this model", true},
		{"宽高比不支持", 400, "invalid aspect_ratio 21:9", true},
		{"上游透传体含关键词", 400, `{"error":{"message":"size not supported"}}`, true},
		{"中文提示", 400, "不支持的分辨率档位", true},
		{"4xx 但非规格词", 400, "invalid api key format", false},
		{"鉴权错误不命中", 401, "unauthorized", false},
		{"5xx 不参与", 500, "unsupported resolution", false},
		{"200 不参与", 200, "unsupported resolution", false},
		{"空消息", 400, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := LooksLikeCapabilityMismatch(c.statusCode, c.message); got != c.want {
				t.Fatalf("LooksLikeCapabilityMismatch(%d, %q) = %v, want %v", c.statusCode, c.message, got, c.want)
			}
		})
	}
}
