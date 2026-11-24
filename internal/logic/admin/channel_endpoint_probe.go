package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/logic/relay"
	rcommon "github.com/qianfree/team-api/relay/common"
)

// EndpointProbeOutcome 单协议端点探测结果（L2，A 稿 §4.6.3）
type EndpointProbeOutcome struct {
	Protocol string
	Success  bool
	Error    string
}

// ProbeChannelEndpoints L2 端点探测：渠道配了几个协议端点就各测一次（用 test_model 发
// 该协议的最小请求）。与 L1（渠道活性）分开：一条协议链路故障是局部问题，不触发自动
// 禁用/渠道级熔断（探测失败仅记日志——简化实现，写熔断待端点观测数据证明必要后接入）。
// 自由函数供探测 cron 调用（不入 service 接口）。
func ProbeChannelEndpoints(ctx context.Context, channelID int64) []EndpointProbeOutcome {
	return ProbeChannelEndpointsFiltered(ctx, channelID, nil)
}

// ProbeChannelEndpointsFiltered 只探测 protocols 指定的端点（空=全部已配置端点）。
// 端点面板的行内「测试」用它，避免点一行却把五个端点全打一遍（每个都是一次真实上游请求）。
func ProbeChannelEndpointsFiltered(ctx context.Context, channelID int64, protocols []string) []EndpointProbeOutcome {
	var ch *struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Type      int    `json:"type"`
		BaseURL   string `json:"base_url"`
		Settings  string `json:"settings"`
		TestModel string `json:"test_model"`
	}
	if err := dao.ChnChannels.Ctx(ctx).Where("id", channelID).
		Fields("id, name, type, base_url, settings, test_model").Scan(&ch); err != nil || ch == nil {
		return nil
	}
	settings := endpointProbeParseSettings(ch.Settings)
	if len(settings.ProtocolEndpoints) == 0 || ch.TestModel == "" {
		return nil
	}
	only := make(map[string]bool, len(protocols))
	for _, p := range protocols {
		only[p] = true
	}
	apiKey, err := testChannelMainKey(ctx, channelID)
	if err != nil {
		g.Log().Warningf(ctx, "[EndpointProbe] 渠道 %s (%d) 取主 Key 失败: %v", ch.Name, ch.ID, err)
		return nil
	}
	useProxy := settings.UseProxy

	outcomes := make([]EndpointProbeOutcome, 0, len(settings.ProtocolEndpoints))
	for key, ep := range settings.ProtocolEndpoints {
		if len(only) > 0 && !only[key] {
			continue
		}
		o := EndpointProbeOutcome{Protocol: key}
		var res testResult
		switch key {
		case rcommon.ProtocolKeyOpenAIChat, rcommon.ProtocolKeyResponses, rcommon.ProtocolKeyEmbeddings:
			res = probeByMode(ctx, ep, ch.BaseURL, apiKey, ch.TestModel, useProxy, probeBodyOpenAI, rcommon.ProtocolKeyOpenAIChat)
		case rcommon.ProtocolKeyClaudeMessages:
			res = probeByMode(ctx, ep, ch.BaseURL, apiKey, ch.TestModel, useProxy, probeBodyClaude, rcommon.ProtocolKeyClaudeMessages)
		case rcommon.ProtocolKeyGemini:
			res = probeByMode(ctx, ep, ch.BaseURL, apiKey, ch.TestModel, useProxy, probeBodyGemini, rcommon.ProtocolKeyGemini)
		default:
			continue
		}
		o.Success = res.Success
		if !res.Success {
			o.Error = res.Error
		}
		outcomes = append(outcomes, o)
		if res.Success {
			g.Log().Debugf(ctx, "[EndpointProbe] 渠道 %s (%d) 端点 %s 探测通过", ch.Name, ch.ID, key)
		} else {
			g.Log().Warningf(ctx, "[EndpointProbe] 渠道 %s (%d) 端点 %s 探测失败: %s", ch.Name, ch.ID, key, res.Error)
		}
	}
	return outcomes
}

// probeByMode 按端点模式探测：default = 官方路径（等价 testOpenAI/testClaude/testGemini
// 的路径口径）；path/url = 自定义地址 + 按端点 auth 注入鉴权头
func probeByMode(ctx context.Context, ep rcommon.ProtocolEndpoint, baseURL, apiKey, model string, useProxy bool, body func(model string) ([]byte, string), key string) testResult {
	bodyJSON, path := body(model)
	reqURL := baseURL + path
	switch ep.Mode {
	case "path":
		reqURL = strings.TrimSuffix(baseURL, "/") + "/" + strings.TrimPrefix(ep.Value, "/")
	case "url":
		reqURL = ep.Value
	}
	auth := ep.Auth
	if auth == "" || auth == "inherit" {
		auth = "bearer" // 端点机制目标场景（中转/官方多协议）默认 Bearer
	}
	headers := map[string]string{"Content-Type": "application/json"}
	switch auth {
	case "x-api-key":
		headers["x-api-key"] = apiKey
	case "x-goog-api-key":
		headers["x-goog-api-key"] = apiKey
	default:
		headers["Authorization"] = "Bearer " + apiKey
	}
	_ = key
	return executeTest(ctx, "POST", reqURL, headers, bodyJSON, useProxy)
}

func probeBodyOpenAI(model string) ([]byte, string) {
	b, _ := json.Marshal(map[string]any{
		"model": model, "max_tokens": 5,
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
	})
	return b, "/v1/chat/completions"
}

func probeBodyClaude(model string) ([]byte, string) {
	b, _ := json.Marshal(map[string]any{
		"model": model, "max_tokens": 5,
		"messages": []map[string]string{{"role": "user", "content": "hi"}},
	})
	return b, "/v1/messages"
}

func probeBodyGemini(model string) ([]byte, string) {
	b, _ := json.Marshal(map[string]any{
		"contents": []map[string]any{{"parts": []map[string]string{{"text": "hi"}}}},
	})
	return b, fmt.Sprintf("/v1beta/models/%s:generateContent", model)
}

// endpointProbeParseSettings 解析渠道 settings（本地实现，避免依赖 logic/relay 的封装）
func endpointProbeParseSettings(raw string) rcommon.ChannelSettings {
	var s rcommon.ChannelSettings
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &s)
	}
	return s
}

// endpointProbeMainKey 取渠道主 Key 明文（priority DESC, id ASC，与调度同源）
func testChannelMainKey(ctx context.Context, channelID int64) (string, error) {
	var key *struct {
		EncryptedKey string `json:"encrypted_key"`
	}
	if err := dao.ChnChannelKeys.Ctx(ctx).
		Where("channel_id", channelID).Where("status", "active").
		Order("priority DESC, id ASC").Limit(1).
		Fields("encrypted_key").Scan(&key); err != nil || key == nil {
		return "", fmt.Errorf("no active key")
	}
	return relay.DecryptChannelKey(relay.GetEncryptionKey(), key.EncryptedKey)
}
