//go:build manual

// 协议端点配置读写的真实库验证：造临时渠道 → 走 sAdmin 方法 → 断言 JSONB → 清理。
//
//	go test -tags manual -run TestChannelProtocols ./internal/logic/admin/ -v
package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2" // InvalidateChannel 会 PublishInvalidate，缺 adapter 会 panic
	"github.com/gogf/gf/v2/frame/g"

	v1 "github.com/qianfree/team-api/api/admin/v1"
)

const protocolTestChannelID = int64(999996)

func seedProtocolChannel(t *testing.T, chType int) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx,
		`INSERT INTO chn_channels (id, name, type, base_url, settings, test_model)
		 VALUES (?, 'protocol-test', ?, 'https://upstream.test', '{}'::jsonb, 'glm-test')`,
		protocolTestChannelID, chType); err != nil {
		t.Fatalf("seed channel: %v", err)
	}
	if _, err := g.DB().Exec(ctx,
		`INSERT INTO chn_abilities (channel_id, model_name, upstream_model, enabled, cost_ratio, supports_responses, chat_via_responses)
		 VALUES (?, 'glm-5.3', 'glm-5.3', true, 1.0, false, false)`,
		protocolTestChannelID); err != nil {
		t.Fatalf("seed ability: %v", err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_abilities WHERE channel_id=?`, protocolTestChannelID)
		_, _ = g.DB().Exec(ctx, `DELETE FROM chn_channels WHERE id=?`, protocolTestChannelID)
	})
}

// settingsKey 读取 settings 里的原始 JSON（用于确认「写进去的就是这个值」）
func settingsRaw(t *testing.T) string {
	t.Helper()
	v, err := g.DB().GetValue(context.Background(),
		`SELECT settings::text FROM chn_channels WHERE id=?`, protocolTestChannelID)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	return v.String()
}

func TestChannelProtocols_ReadWrite(t *testing.T) {
	setupDB(t)
	seedProtocolChannel(t, 41)
	ctx := context.Background()
	s := &sAdmin{}

	// 初始：未配置
	got, err := s.ChannelProtocolsGet(ctx, &v1.ChannelProtocolsGetReq{ChannelID: protocolTestChannelID})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.DefaultProtocol != "" || len(got.ProtocolEndpoints) != 0 {
		t.Fatalf("初始应为空配置，实际 default=%q endpoints=%v", got.DefaultProtocol, got.ProtocolEndpoints)
	}
	if !got.Allowed {
		t.Errorf("type=41 应允许配置协议端点")
	}

	// 写入：默认 chat + messages 自定义路径
	setRes, err := s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:       protocolTestChannelID,
		DefaultProtocol: "openai_chat",
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{
			"openai_chat":     {Mode: "default", Auth: "bearer"},
			"claude_messages": {Mode: "path", Value: "/anthropic/v1/messages", Auth: "bearer"},
		},
	})
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if len(setRes.Warnings) != 0 {
		t.Errorf("这套配置不该有警告，实际 %v", setRes.Warnings)
	}

	// 读回：字段完整
	got, err = s.ChannelProtocolsGet(ctx, &v1.ChannelProtocolsGetReq{ChannelID: protocolTestChannelID})
	if err != nil {
		t.Fatalf("get after set: %v", err)
	}
	if got.DefaultProtocol != "openai_chat" {
		t.Errorf("default_protocol 应为 openai_chat，实际 %q", got.DefaultProtocol)
	}
	if ep := got.ProtocolEndpoints["claude_messages"]; ep.Mode != "path" || ep.Value != "/anthropic/v1/messages" {
		t.Errorf("messages 端点读回不正确：%+v", ep)
	}

	// settings 里其它字段必须还在（全量替换只作用于协议两个键）
	var raw map[string]any
	if err := json.Unmarshal([]byte(settingsRaw(t)), &raw); err != nil {
		t.Fatalf("settings 不是合法 JSON：%v", err)
	}
	if _, ok := raw["timeout_seconds"]; !ok {
		t.Errorf("settings 其它字段被冲掉了：%v", raw)
	}

	// 主协议端点缺失 ⇒ 400
	if _, err = s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:       protocolTestChannelID,
		DefaultProtocol: "claude_messages",
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{
			"openai_chat": {Mode: "default"},
		},
	}); err == nil {
		t.Errorf("default_protocol 指向未配置的端点时必须报错")
	}

	// 类型准入按字段分层：claude 原生类型（14）不在 default_protocol 白名单内
	if _, err = g.DB().Exec(ctx, `UPDATE chn_channels SET type=14 WHERE id=?`, protocolTestChannelID); err != nil {
		t.Fatalf("switch type: %v", err)
	}
	// 仅端点：允许（收编迁移给全部渠道类型写端点，端点须模型显式声明才生效）
	if _, err = s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:         protocolTestChannelID,
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{"responses": {Mode: "default", Auth: "bearer"}},
	}); err != nil {
		t.Errorf("非白名单类型（14）仅配置端点应允许，实际报错: %v", err)
	}
	if raw := settingsRaw(t); !strings.Contains(raw, `"responses"`) {
		t.Errorf("端点未落库: %s", raw)
	}
	// 带主协议：拒绝（default_protocol 会短路其原生格式推导）
	if _, err = s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:         protocolTestChannelID,
		DefaultProtocol:   "openai_chat",
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{"openai_chat": {Mode: "default"}},
	}); err == nil {
		t.Errorf("非白名单类型（14）配置 default_protocol 必须拒绝")
	}
	// GET 暴露分层标记
	got2, err := s.ChannelProtocolsGet(ctx, &v1.ChannelProtocolsGetReq{ChannelID: protocolTestChannelID})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !got2.Allowed || got2.DefaultProtocolAllowed {
		t.Errorf("分层标记错误: allowed=%v default_protocol_allowed=%v", got2.Allowed, got2.DefaultProtocolAllowed)
	}
}

func TestChannelModelProtocols_Set(t *testing.T) {
	setupDB(t)
	seedProtocolChannel(t, 41)
	ctx := context.Background()
	s := &sAdmin{}

	// 先配好 chat + messages 两端点
	if _, err := s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:       protocolTestChannelID,
		DefaultProtocol: "openai_chat",
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{
			"openai_chat":     {Mode: "default"},
			"claude_messages": {Mode: "default"},
		},
	}); err != nil {
		t.Fatalf("set protocols: %v", err)
	}

	res, err := s.ChannelModelProtocolsSet(ctx, &v1.ChannelModelProtocolsSetReq{
		ChannelID: protocolTestChannelID,
		ModelItems: []v1.ChannelModelProtocolItem{
			{ModelName: "glm-5.3", UpstreamProtocol: "openai_chat", NativeProtocols: []string{"claude_messages"}},
		},
	})
	if err != nil {
		t.Fatalf("set model protocols: %v", err)
	}
	if res.Updated != 1 {
		t.Errorf("应更新 1 行，实际 %d", res.Updated)
	}
	if len(res.Warnings) != 0 {
		t.Errorf("端点都配了，不该有警告，实际 %v", res.Warnings)
	}

	// JSONB 必须写成数组而不是空串
	var stored struct {
		Upstream string
		Native   string
	}
	if err := g.DB().GetScan(ctx, &stored,
		`SELECT upstream_protocol AS upstream, native_protocols::text AS native FROM chn_abilities WHERE channel_id=? AND model_name='glm-5.3'`,
		protocolTestChannelID); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if stored.Upstream != "openai_chat" {
		t.Errorf("upstream_protocol 应为 openai_chat，实际 %q", stored.Upstream)
	}
	if stored.Native != `["claude_messages"]` {
		t.Errorf("native_protocols 应为 [\"claude_messages\"]，实际 %q", stored.Native)
	}

	// 列表接口应带回协议字段
	list, err := s.GetChannelAbilities(ctx, &v1.ChannelAbilitiesGetReq{ChannelID: protocolTestChannelID})
	if err != nil {
		t.Fatalf("list abilities: %v", err)
	}
	if len(list.List) != 1 || list.List[0].UpstreamProtocol != "openai_chat" || len(list.List[0].NativeProtocols) != 1 {
		t.Errorf("能力列表未回传协议字段：%+v", list.List)
	}

	// 非法协议值
	if _, err = s.ChannelModelProtocolsSet(ctx, &v1.ChannelModelProtocolsSetReq{
		ChannelID:  protocolTestChannelID,
		ModelItems: []v1.ChannelModelProtocolItem{{ModelName: "glm-5.3", NativeProtocols: []string{"embeddings"}}},
	}); err == nil {
		t.Errorf("embeddings 不能作为原生对话协议，必须报错")
	}

	// 不在目录里的模型
	if _, err = s.ChannelModelProtocolsSet(ctx, &v1.ChannelModelProtocolsSetReq{
		ChannelID:  protocolTestChannelID,
		ModelItems: []v1.ChannelModelProtocolItem{{ModelName: "not-exist"}},
	}); err == nil {
		t.Errorf("模型不在目录里必须报错")
	}

	// 删掉 messages 端点后重设同一模型 ⇒ 应给出「原生协议未配端点」的警告
	protoRes, err := s.ChannelProtocolsSet(ctx, &v1.ChannelProtocolsSetReq{
		ChannelID:       protocolTestChannelID,
		DefaultProtocol: "openai_chat",
		ProtocolEndpoints: map[string]v1.ProtocolEndpointItem{
			"openai_chat": {Mode: "default"},
		},
	})
	if err != nil {
		t.Fatalf("set protocols again: %v", err)
	}
	if len(protoRes.Warnings) == 0 {
		t.Errorf("模型勾了 messages 原生但端点被删，应产生警告")
	}
}
