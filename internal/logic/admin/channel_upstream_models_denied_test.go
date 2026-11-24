package admin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestUpstreamModelsDeniedMessage 上游拒绝模型列表时的提示文案。
// 用例的响应体取自真实中转站的返回（origingateway / 小木AI / 阿里百炼）。
func TestUpstreamModelsDeniedMessage(t *testing.T) {
	t.Run("403 分组无权访问：提取上游 message 并给出分组建议", func(t *testing.T) {
		body := []byte(`{"error":{"code":"","message":"无权访问 Nano Banana 分组 (request id: 202611241415231778557878268d9d6mbLVUqa9)","type":"new_api_error"}}`)
		got := upstreamModelsDeniedMessage(http.StatusForbidden, body)
		assert.Contains(t, got, "上游拒绝（HTTP 403）：无权访问 Nano Banana 分组")
		assert.Contains(t, got, "所属分组未开放此接口")
		assert.Contains(t, got, "手动填写模型名")
		assert.NotContains(t, got, "Key 无效或已过期", "403 不是 Key 本身的问题")
	})

	t.Run("401 令牌已过期", func(t *testing.T) {
		body := []byte(`{"error":{"code":"","message":"该令牌已过期 (request id: 20261124141345518835156AdgMSSKX)","type":"new_api_error"}}`)
		got := upstreamModelsDeniedMessage(http.StatusUnauthorized, body)
		assert.Contains(t, got, "上游拒绝（HTTP 401）：该令牌已过期")
		assert.Contains(t, got, "该 Key 无效或已过期")
		assert.NotContains(t, got, "分组", "401 不应把运营引向分组配置")
	})

	t.Run("403 通用 message 字段（非 OpenAI 信封）", func(t *testing.T) {
		body := []byte(`{"error":{"code":403,"message":"API Key 所属分组已删除","status":"PERMISSION_DENIED"}}`)
		got := upstreamModelsDeniedMessage(http.StatusForbidden, body)
		assert.Contains(t, got, "API Key 所属分组已删除")
	})

	t.Run("404 空响应体：不先入为主让运营改地址", func(t *testing.T) {
		got := upstreamModelsDeniedMessage(http.StatusNotFound, nil)
		assert.Contains(t, got, "上游返回 HTTP 404")
		assert.Contains(t, got, "该地址下没有模型列表接口")
	})

	t.Run("404 非信封响应体：不把原始正文当 message", func(t *testing.T) {
		// 阿里百炼专属实例返回 HTML/纯文本 404，没有 message 字段
		got := upstreamModelsDeniedMessage(http.StatusNotFound, []byte(`<html><body>404 Not Found</body></html>`))
		assert.NotContains(t, got, "<html>", "不应把非 JSON 正文拼进提示")
		assert.Contains(t, got, "可能是上游不提供")
	})

	t.Run("429 限流", func(t *testing.T) {
		got := upstreamModelsDeniedMessage(http.StatusTooManyRequests, []byte(`{"error":{"message":"rate limited"}}`))
		assert.Contains(t, got, "上游限流")
	})

	t.Run("超长 message 截断", func(t *testing.T) {
		long := make([]byte, 0, 600)
		for i := 0; i < 500; i++ {
			long = append(long, 'x')
		}
		body := []byte(`{"error":{"message":"` + string(long) + `"}}`)
		got := upstreamModelsDeniedMessage(http.StatusForbidden, body)
		assert.Less(t, len([]rune(got)), 500, "提示不应被上游超长 message 撑爆")
		assert.Contains(t, got, "…")
	})

	t.Run("message 含 HTML：提示为纯文本字段，原样返回由前端文本插值渲染", func(t *testing.T) {
		// 记录现状：message 原样进入文案，依赖前端以文本（非 v-html）渲染
		body := []byte(`{"error":{"message":"<b>bad</b> key"}}`)
		got := upstreamModelsDeniedMessage(http.StatusForbidden, body)
		assert.Contains(t, got, "<b>bad</b> key")
	})
}
