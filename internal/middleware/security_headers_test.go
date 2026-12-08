package middleware

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

func TestSecurityHeaders_AllowsMediaPlayback(t *testing.T) {
	s := g.Server("security-headers-media-src-test")
	s.Use(SecurityHeaders)
	s.BindHandler("/ping", func(r *ghttp.Request) {
		r.Response.Write("ok")
	})
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	if err := s.Start(); err != nil {
		t.Fatalf("start test server failed: %v", err)
	}
	defer s.Shutdown()

	client := g.Client()
	client.SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))

	resp, err := client.Get(context.Background(), "/ping")
	if err != nil {
		t.Fatalf("GET /ping failed: %v", err)
	}
	defer resp.Close()

	csp := resp.Header.Get("Content-Security-Policy")
	wantDirective := "media-src 'self' data: blob: https: http:;"
	if !strings.Contains(csp, wantDirective) {
		t.Fatalf("CSP missing media-src directive %q, got: %q", wantDirective, csp)
	}
}
