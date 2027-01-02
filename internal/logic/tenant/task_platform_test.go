package tenant

import "testing"

// TestPublicTaskPlatform JS 任务插件的 platform（js:{plugin_key}）对外折叠为 "js"，
// 不暴露插件 key（常与上游平台名一致）；其余平台原样返回。
func TestPublicTaskPlatform(t *testing.T) {
	cases := map[string]string{
		"js:veo":       "js",
		"js:kling-pro": "js",
		"js:":          "js",
		"sora":         "sora",
		"kling":        "kling",
		"":             "",
	}
	for in, want := range cases {
		if got := publicTaskPlatform(in); got != want {
			t.Errorf("publicTaskPlatform(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsJSPlatformFilter(t *testing.T) {
	for _, in := range []string{"js", "js:veo", "js:"} {
		if !isJSPlatformFilter(in) {
			t.Errorf("isJSPlatformFilter(%q) = false, want true", in)
		}
	}
	for _, in := range []string{"", "sora", "kling", "json"} {
		if isJSPlatformFilter(in) {
			t.Errorf("isJSPlatformFilter(%q) = true, want false", in)
		}
	}
}
