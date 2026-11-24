//go:build integration

package admin_test

import (
	"fmt"
	"testing"

	"github.com/qianfree/team-api/tests/integration/admin/testinfra"
)

// TestChannelProtocolsSmoke 模型级协议配置链路冒烟（二期 P2 + M6 后端，真实服务 + 真实库）：
//
//	读写往返 → settings 其它键不被冲掉 → 模型协议逐条覆盖 → 非法配置被拒 →
//	类型白名单 → 单端点探测 → 清理
//
// 验收对应二期计划 §3 的 1/5：端点配置可读写、主协议端点缺失被拒、非白名单类型被拒。
func TestChannelProtocolsSmoke(t *testing.T) {
	client := testinfra.GetAuthedClient(t)
	suffix := randomSuffix()

	// ── 建临时渠道（type=1 OpenAI 兼容，在协议白名单内）并预设一个无关 settings 键 ──
	createResp := client.Post("/api/admin/channels", map[string]any{
		"name":      fmt.Sprintf("协议冒烟渠道 %s", suffix),
		"type":      1,
		"api_key":   "sk-smoke-" + suffix,
		"base_url":  "https://smoke.example.com",
		"use_proxy": false,
	})
	createResp.AssertSuccess(t)
	channelID := createResp.GetID(t)
	defer client.Delete(fmt.Sprintf("/api/admin/channels/%d", channelID))

	// 关闭调试日志（写入 debug_log_enabled 键，作为「其它 settings 键」的哨兵）
	upd := client.Put(fmt.Sprintf("/api/admin/channels/%d", channelID), map[string]any{
		"debug_log_enabled": true,
	})
	upd.AssertSuccess(t)

	// ── 1. 初始读取：未配置协议（惰性边界）──
	getResp := client.Get(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), nil)
	getResp.AssertSuccess(t)
	var initial struct {
		DefaultProtocol   string `json:"default_protocol"`
		ProtocolEndpoints map[string]struct {
			Mode string `json:"mode"`
		} `json:"protocol_endpoints"`
		Allowed bool `json:"allowed"`
	}
	getResp.DecodeData(t, &initial)
	if initial.DefaultProtocol != "" || len(initial.ProtocolEndpoints) != 0 {
		t.Fatalf("新建渠道不应有协议配置，实际 default=%q endpoints=%v", initial.DefaultProtocol, initial.ProtocolEndpoints)
	}
	if !initial.Allowed {
		t.Fatalf("type=1 应在协议配置白名单内")
	}

	// ── 2. 写入三端点 + 默认 chat ──
	setResp := client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), map[string]any{
		"default_protocol": "openai_chat",
		"protocol_endpoints": map[string]any{
			"openai_chat":     map[string]any{"mode": "default", "auth": "bearer"},
			"claude_messages": map[string]any{"mode": "path", "value": "/anthropic/v1/messages", "auth": "bearer"},
			"responses":       map[string]any{"mode": "default", "auth": "bearer"},
		},
	})
	setResp.AssertSuccess(t)

	// ── 3. 读回一致，且哨兵键未被冲掉 ──
	getResp = client.Get(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), nil)
	getResp.AssertSuccess(t)
	var after struct {
		DefaultProtocol   string `json:"default_protocol"`
		ProtocolEndpoints map[string]struct {
			Mode  string `json:"mode"`
			Value string `json:"value"`
			Auth  string `json:"auth"`
		} `json:"protocol_endpoints"`
	}
	getResp.DecodeData(t, &after)
	if after.DefaultProtocol != "openai_chat" {
		t.Errorf("default_protocol 读回不一致：%q", after.DefaultProtocol)
	}
	if len(after.ProtocolEndpoints) != 3 {
		t.Fatalf("端点数读回不一致：%d", len(after.ProtocolEndpoints))
	}
	if cm := after.ProtocolEndpoints["claude_messages"]; cm.Mode != "path" || cm.Value != "/anthropic/v1/messages" {
		t.Errorf("claude_messages 端点读回不一致：%+v", cm)
	}
	detailResp := client.Get(fmt.Sprintf("/api/admin/channels/%d", channelID), nil)
	detailResp.AssertSuccess(t)
	var detail struct {
		DebugLogEnabled bool `json:"debug_log_enabled"`
	}
	detailResp.DecodeData(t, &detail)
	if !detail.DebugLogEnabled {
		t.Errorf("写协议配置后 settings 的其它键被冲掉：debug_log_enabled 应保持 true")
	}

	// ── 4. 非法配置被拒：gemini 自定义地址缺 {model}；主协议端点缺失 ──
	bad := client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), map[string]any{
		"default_protocol": "openai_chat",
		"protocol_endpoints": map[string]any{
			"openai_chat": map[string]any{"mode": "default"},
			"gemini":      map[string]any{"mode": "url", "value": "https://x.example.com/v1beta/models"},
		},
	})
	if bad.Code == 0 {
		t.Errorf("gemini 自定义地址缺 {model} 应被拒绝")
	}
	bad = client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), map[string]any{
		"default_protocol":   "gemini",
		"protocol_endpoints": map[string]any{"openai_chat": map[string]any{"mode": "default"}},
	})
	if bad.Code == 0 {
		t.Errorf("主协议 gemini 但未配 gemini 端点应被拒绝")
	}

	// ── 5. 清空协议配置（全量替换为空 = 回到惰性边界）──
	clearResp := client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), map[string]any{
		"default_protocol":   "",
		"protocol_endpoints": map[string]any{},
	})
	clearResp.AssertSuccess(t)
	getResp = client.Get(fmt.Sprintf("/api/admin/channels/%d/protocols", channelID), nil)
	getResp.AssertSuccess(t)
	var cleared struct {
		DefaultProtocol   string              `json:"default_protocol"`
		ProtocolEndpoints map[string]struct{} `json:"protocol_endpoints"`
	}
	getResp.DecodeData(t, &cleared)
	if cleared.DefaultProtocol != "" || len(cleared.ProtocolEndpoints) != 0 {
		t.Errorf("清空后仍有协议配置：%q %v", cleared.DefaultProtocol, cleared.ProtocolEndpoints)
	}

	// ── 6. 准入按字段分层：非白名单类型（DeepSeek=8）端点可存、带主协议被拒 ──
	// 收编迁移给全部渠道类型写了端点，若端点也设白名单，这些渠道会落入
	// 「端点已生效但面板保存被拒」的矛盾（见迁移 000036）
	dsResp := client.Post("/api/admin/channels", map[string]any{
		"name":     fmt.Sprintf("协议冒烟渠道DS %s", suffix),
		"type":     8,
		"api_key":  "sk-smoke-ds-" + suffix,
		"base_url": "https://api.deepseek.com",
	})
	dsResp.AssertSuccess(t)
	dsID := dsResp.GetID(t)
	defer client.Delete(fmt.Sprintf("/api/admin/channels/%d", dsID))

	dsGet := client.Get(fmt.Sprintf("/api/admin/channels/%d/protocols", dsID), nil)
	dsGet.AssertSuccess(t)
	var dsMeta struct {
		Allowed                bool `json:"allowed"`
		DefaultProtocolAllowed bool `json:"default_protocol_allowed"`
	}
	dsGet.DecodeData(t, &dsMeta)
	if !dsMeta.Allowed {
		t.Errorf("非白名单类型应允许配置端点（allowed 应为 true）")
	}
	if dsMeta.DefaultProtocolAllowed {
		t.Errorf("DeepSeek 不在 default_protocol 白名单内，default_protocol_allowed 应为 false")
	}

	// 仅端点：应成功
	dsSet := client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", dsID), map[string]any{
		"protocol_endpoints": map[string]any{
			"responses": map[string]any{"mode": "default", "auth": "bearer"},
		},
	})
	dsSet.AssertSuccess(t)
	// 带主协议：应被拒（防短路其原生格式推导）
	dsBad := client.Put(fmt.Sprintf("/api/admin/channels/%d/protocols", dsID), map[string]any{
		"default_protocol":   "openai_chat",
		"protocol_endpoints": map[string]any{"openai_chat": map[string]any{"mode": "default"}},
	})
	if dsBad.Code == 0 {
		t.Errorf("非白名单类型配置 default_protocol 应被拒绝")
	}
}
