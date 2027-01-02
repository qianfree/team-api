package gemini

import (
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/qianfree/team-api/relay/common"
)

// buildBody 解析 BuildRequestBody 产物为 map（参数映射断言用）
func buildBody(t *testing.T, body string) map[string]any {
	t.Helper()
	a := &GeminiAdaptor{}
	info := &common.RelayInfo{ChannelMeta: &common.ChannelMeta{}}
	reader, err := a.BuildRequestBody(context.Background(), info, []byte(body))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	raw, _ := io.ReadAll(reader)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

// params 取上游 parameters 子对象
func params(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	p, ok := out["parameters"].(map[string]any)
	if !ok {
		t.Fatalf("expected parameters object: %v", out["parameters"])
	}
	return p
}

// TestParseResolution 档位词归一小写通过（/v1/videos 的 size 直接承载档位词），
// WxH 像素串折算档位
func TestParseResolution(t *testing.T) {
	cases := map[string]string{
		"1920x1080": "1080p",
		"1080x1920": "1080p",
		"1280x720":  "720p",
		"854x480":   "480p",
		"3840x2160": "4k",
		"720p":      "720p",
		"1080P":     "1080p",
		"4K":        "4k",
		" 480p ":    "480p",
		"":          "",
		"1024x768":  "",
	}
	for in, want := range cases {
		if got := parseResolution(in); got != want {
			t.Errorf("parseResolution(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestResolveMetaResolution metadata.resolution 优先，/v1/videos 入站的
// metadata.size 回退
func TestResolveMetaResolution(t *testing.T) {
	parse := func(body string) openAIVideoRequest {
		var req openAIVideoRequest
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatalf("unmarshal %s: %v", body, err)
		}
		return req
	}
	cases := []struct{ name, body, want string }{
		{"resolution wins", `{"metadata":{"resolution":"1080p","size":"720p"}}`, "1080p"},
		{"size fallback", `{"metadata":{"size":"720p"}}`, "720p"},
		{"none", `{}`, ""},
	}
	for _, c := range cases {
		req := parse(c.body)
		if got := resolveMetaResolution(&req); got != c.want {
			t.Errorf("%s: resolveMetaResolution = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestBuildRequestBody_SizeFallback /v1/videos 入站（分辨率承载在 metadata.size）：
// 档位词与 WxH 像素串均映射进 parameters.resolution，竖屏像素串仍推 aspectRatio。
func TestBuildRequestBody_SizeFallback(t *testing.T) {
	// 档位词：直接进 parameters.resolution，无 aspectRatio 推断
	out := buildBody(t, `{"model":"veo-3.1-generate-001","prompt":"hi","metadata":{"size":"1080p"}}`)
	p := params(t, out)
	if p["resolution"] != "1080p" {
		t.Fatalf("tier size: resolution = %v, want 1080p", p["resolution"])
	}
	if _, has := p["aspectRatio"]; has {
		t.Fatalf("tier size should not infer aspectRatio: %v", p)
	}

	// WxH 像素串：折算档位 + 竖屏推 aspectRatio
	out = buildBody(t, `{"model":"veo-3.1-generate-001","prompt":"hi","metadata":{"size":"720x1280"}}`)
	p = params(t, out)
	if p["resolution"] != "720p" || p["aspectRatio"] != "9:16" {
		t.Fatalf("portrait size: %v", p)
	}

	// metadata.resolution 优先于 size
	out = buildBody(t, `{"model":"veo-3.1-generate-001","prompt":"hi","metadata":{"resolution":"4k","size":"720p"}}`)
	p = params(t, out)
	if p["resolution"] != "4k" {
		t.Fatalf("resolution should win: %v", p)
	}
}

// TestEstimateBilling_SizeFallback 计费规格从 size 回退提取，1080p 档乘数联动
func TestEstimateBilling_SizeFallback(t *testing.T) {
	a := &GeminiAdaptor{}
	ratios := a.EstimateBilling(context.Background(), nil,
		[]byte(`{"model":"veo-3.1-generate-001","prompt":"hi","metadata":{"size":"1080p"}}`))
	if ratios["spec.resolution"] != "1080p" {
		t.Fatalf("spec.resolution = %v, want 1080p", ratios["spec.resolution"])
	}
	if ratios["resolution"] != 1.5 {
		t.Fatalf("1080p multiplier = %v, want 1.5", ratios["resolution"])
	}
}
