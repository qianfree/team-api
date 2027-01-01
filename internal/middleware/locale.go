package middleware

import (
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"github.com/qianfree/team-api/internal/i18n"
)

// Locale 解析 Accept-Language 并写入请求 ctx，供 response 出口按请求语言翻译文案。
//
// 范围约束：
//   - 仅 /api/ 前缀且排除 /api/open/（开放平台契约固定中文）；
//     /v1 等代理端点、SPA、静态资源不设置语言，FromCtx 自然返回中文
//   - 响应内容随 Accept-Language 变化，需带 Vary 头（已有则追加不覆盖）
func Locale(r *ghttp.Request) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/api/open/") {
		lang := i18n.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
		r.SetCtx(i18n.WithLang(r.Context(), lang))
		if v := r.Response.Header().Get("Vary"); v != "" {
			r.Response.Header().Set("Vary", v+", Accept-Language")
		} else {
			r.Response.Header().Set("Vary", "Accept-Language")
		}
	}
	r.Middleware.Next()
}
