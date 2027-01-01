package response_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	common "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/middleware"
	apiresponse "github.com/qianfree/team-api/internal/response"
	"github.com/qianfree/team-api/internal/testutil"
)

// TestErrorI18nExitBehavior 锁定出口翻译的接线行为：
//   - 中文请求：消息与改造前逐字一致（D6）
//   - 英文请求：词典命中出真译文；未命中的文案回落中文原文
func TestErrorI18nExitBehavior(t *testing.T) {
	s := g.Server(guid.S())
	s.Use(middleware.Locale)
	s.BindHandler("/api/business", func(r *ghttp.Request) {
		apiresponse.Error(r, common.NewBusinessError(10001, "用户名或密码错误"))
	})
	s.BindHandler("/api/internal", func(r *ghttp.Request) {
		apiresponse.Error(r, errInternalBoom())
	})
	s.BindHandler("/api/msg", func(r *ghttp.Request) {
		// 回落探针必须用词典中永不存在的串：词典 key 为中文，故用英文串保证永远未命中。
		// （原探针串「IP 已被列入黑名单，禁止访问」在 T4.1 起已入词典，不再适合充当未命中样本）
		apiresponse.ErrorMsg(r, http.StatusForbidden, "fallback probe: no dictionary entry")
	})
	s.BindHandler("/api/dynamic", func(r *ghttp.Request) {
		apiresponse.Error(r, common.NewBusinessErrorf(10420, "账号已被锁定，%d 分钟后重试", 5))
	})
	s.BindHandler("/api/notfound", func(r *ghttp.Request) {
		apiresponse.Error(r, common.NewNotFoundError("用户"))
	})

	baseURL := testutil.StartGFServer(t, s)

	get := func(path, lang string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, baseURL+path, nil)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var body struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("decode response %s: %v", path, err)
		}
		return res.StatusCode, body.Message
	}

	// 中文请求（带头 zh-CN 与不带头）逐字一致
	for _, lang := range []string{"", "zh-CN", "zh-TW"} {
		if _, msg := get("/api/business", lang); msg != "用户名或密码错误" {
			t.Fatalf("lang=%q business message = %q, want 中文原文", lang, msg)
		}
	}

	// 英文请求：词典命中 → 真译文
	if _, msg := get("/api/business", "en-US"); msg != "Incorrect username or password" {
		t.Fatalf("en-US business message = %q, want English translation", msg)
	}

	// 带 Message detail 的动态模板（NewBusinessErrorf）：Term 参数参与翻译
	if _, msg := get("/api/dynamic", "en-US"); msg != "The account is locked. Try again in 5 minutes" {
		t.Fatalf("en-US dynamic message = %q, want translated template", msg)
	}
	if _, msg := get("/api/dynamic", ""); msg != "账号已被锁定，5 分钟后重试" {
		t.Fatalf("zh dynamic message = %q, want 中文原文", msg)
	}

	// NewNotFoundError（模板 + Term）
	if _, msg := get("/api/notfound", "en-US"); msg != "user not found" {
		t.Fatalf("en-US notfound message = %q, want \"user not found\"", msg)
	}
	if _, msg := get("/api/notfound", ""); msg != "用户不存在" {
		t.Fatalf("zh notfound message = %q, want 中文原文", msg)
	}

	// 内部错误脱敏：中英文各自固定文案
	if status, msg := get("/api/internal", "en-US"); status != 500 || msg != "Internal server error" {
		t.Fatalf("en-US internal = (%d, %q), want (500, English)", status, msg)
	}
	for _, lang := range []string{"", "zh-CN"} {
		if status, msg := get("/api/internal", lang); status != 500 || msg != "服务器内部错误" {
			t.Fatalf("lang=%q internal = (%d, %q), want (500, 服务器内部错误)", lang, status, msg)
		}
	}

	// ErrorMsg 出口：无词条的文案回落原文（词典 keys 为中文，英文串必未命中）
	if _, msg := get("/api/msg", "en-US"); msg != "fallback probe: no dictionary entry" {
		t.Fatalf("en-US msg = %q, want 回落原文", msg)
	}
}

func errInternalBoom() error {
	return errBoom{}
}

type errBoom struct{}

func (errBoom) Error() string { return "boom: raw internal detail" }
