package volcengine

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
	a := &VolcengineVideoAdaptor{}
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

// TestBuildRequestBody_SizeFallback /v1/videos 入站的分辨率承载在 metadata.size：
// 档位词回退消费（与 minimax 适配器 resolveResolution 同口径）；WxH 像素串等
// 非档位值不派生（上游只收档位词，维持默认档兜底）。
func TestBuildRequestBody_SizeFallback(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"size only", `{"model":"doubao-seedance-2-0-260128","prompt":"hi","seconds":"5","metadata":{"size":"720p"}}`, "720p"},
		{"size uppercase tier", `{"model":"doubao-seedance-2-0-260128","prompt":"hi","metadata":{"size":"1080P"}}`, "1080p"},
		{"resolution wins", `{"model":"doubao-seedance-2-0-260128","prompt":"hi","metadata":{"resolution":"1080p","size":"720p"}}`, "1080p"},
		{"size pixel form not derived", `{"model":"doubao-seedance-2-0-260128","prompt":"hi","metadata":{"size":"1792x1024"}}`, ""},
		{"size unknown tier not derived", `{"model":"doubao-seedance-2-0-260128","prompt":"hi","metadata":{"size":"2k"}}`, ""},
		{"none", `{"model":"doubao-seedance-2-0-260128","prompt":"hi"}`, ""},
	}
	for _, c := range cases {
		out := buildBody(t, c.body)
		if got, _ := out["resolution"].(string); got != c.want {
			t.Errorf("%s: resolution = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestExtractResolution_SizeFallback 计费规格提取与上游请求同口径（size 档位词回退）
func TestExtractResolution_SizeFallback(t *testing.T) {
	cases := []struct {
		name string
		req  map[string]any
		want string
	}{
		{"size fallback", map[string]any{"metadata": map[string]any{"size": "720p"}}, "720p"},
		{"resolution wins", map[string]any{"metadata": map[string]any{"resolution": "1080p", "size": "720p"}}, "1080p"},
		{"top-level wins", map[string]any{"resolution": "480p", "metadata": map[string]any{"size": "720p"}}, "480p"},
		{"pixel form not derived", map[string]any{"metadata": map[string]any{"size": "1792x1024"}}, "720p"},
		{"default", map[string]any{}, "720p"},
	}
	for _, c := range cases {
		if got := extractResolution(c.req); got != c.want {
			t.Errorf("%s: extractResolution = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestBillingBuildConsistency /v1/videos size 入站：计费规格键与上游请求的分辨率一致
func TestBillingBuildConsistency(t *testing.T) {
	a := &VolcengineVideoAdaptor{}
	body := `{"model":"doubao-seedance-2-0-260128","prompt":"hi","seconds":"5","metadata":{"size":"1080p"}}`
	ratios := a.EstimateBilling(context.Background(), nil, []byte(body))
	out := buildBody(t, body)
	if ratios["spec.resolution"] != out["resolution"] {
		t.Errorf("billing resolution %v != upstream %v", ratios["spec.resolution"], out["resolution"])
	}
}
