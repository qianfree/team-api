package middleware

import (
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/test/gtest"

	"github.com/qianfree/team-api/internal/i18n"
)

// TestLocale_CtxAndVary 验证语言写入 ctx、Vary 头下发与路径范围过滤
func TestLocale_CtxAndVary(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		s := g.Server("mw-locale")
		s.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(Locale)
			group.ALL("/api/echo", func(r *ghttp.Request) {
				r.Response.WriteJson(g.Map{"lang": string(i18n.FromCtx(r.Context()))})
			})
			group.ALL("/v1/echo", func(r *ghttp.Request) {
				r.Response.WriteJson(g.Map{"lang": string(i18n.FromCtx(r.Context()))})
			})
			group.ALL("/api/open/echo", func(r *ghttp.Request) {
				r.Response.WriteJson(g.Map{"lang": string(i18n.FromCtx(r.Context()))})
			})
		})
		s.SetAddr("127.0.0.1:0")
		s.SetDumpRouterMap(false)
		s.Start()
		defer s.Shutdown()

		ctx := gctx.New()
		client := g.Client()
		client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

		// /api/*：解析请求头 + 下发 Vary
		resp, err := client.Header(g.MapStrStr{"Accept-Language": "en-GB"}).Get(ctx, "/api/echo")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `{"lang":"en-US"}`)
		t.Assert(resp.Header.Get("Vary"), "Accept-Language")

		// 中文与缺省
		resp, err = client.Header(g.MapStrStr{"Accept-Language": "zh-TW"}).Get(ctx, "/api/echo")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `{"lang":"zh-CN"}`)
		resp, err = client.Get(ctx, "/api/echo")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `{"lang":"zh-CN"}`)

		// 代理端点与开放平台不受影响（保持中文、不下发 Vary）
		resp, err = client.Header(g.MapStrStr{"Accept-Language": "en-US"}).Get(ctx, "/v1/echo")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `{"lang":"zh-CN"}`)
		t.Assert(resp.Header.Get("Vary"), "")
		resp, err = client.Header(g.MapStrStr{"Accept-Language": "en-US"}).Get(ctx, "/api/open/echo")
		t.AssertNil(err)
		t.Assert(resp.ReadAllString(), `{"lang":"zh-CN"}`)
	})
}
