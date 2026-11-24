// 渠道模型级协议配置（二期 P2，A 稿 §3.3）：端点面板的读写与单端点探测。
//
// 为什么单独成接口而不是塞进 PUT /channels/{id}：渠道 settings 是「读旧值 → 合并 → 回写」，
// 多个写入口各自读旧值会互相覆盖（项目已踩过一次：局部更新把未提交字段静默重置）。
// 协议配置是「全量替换」语义，独立成 PUT /channels/{id}/protocols 后语义清晰、互不干扰。
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	"github.com/qianfree/team-api/internal/dispatchadapter"
	"github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/internal/logic/relay"
	rcommon "github.com/qianfree/team-api/relay/common"
)

// protocolPanelOrder 面板行顺序（与前端一致）：对话族在前，embeddings 在后。
var protocolPanelOrder = []string{
	rcommon.ProtocolKeyOpenAIChat,
	rcommon.ProtocolKeyClaudeMessages,
	rcommon.ProtocolKeyGemini,
	rcommon.ProtocolKeyResponses,
	rcommon.ProtocolKeyEmbeddings,
}

var protocolKeyLabels = map[string]string{
	rcommon.ProtocolKeyOpenAIChat:     "chat-completions",
	rcommon.ProtocolKeyClaudeMessages: "messages",
	rcommon.ProtocolKeyGemini:         "gemini",
	rcommon.ProtocolKeyResponses:      "responses",
	rcommon.ProtocolKeyEmbeddings:     "embeddings",
}

func protocolLabel(key string) string {
	if s, ok := protocolKeyLabels[key]; ok {
		return s
	}
	return key
}

// ChannelProtocolsGet 读取渠道协议端点配置
func (s *sAdmin) ChannelProtocolsGet(ctx context.Context, req *v1.ChannelProtocolsGetReq) (*v1.ChannelProtocolsGetRes, error) {
	ch, err := loadChannelProtocolsTarget(ctx, req.ChannelID)
	if err != nil {
		return nil, err
	}
	settings := relay.ParseChannelSettings(ch.Settings)
	res := &v1.ChannelProtocolsGetRes{
		DefaultProtocol:        settings.DefaultProtocol,
		ProtocolEndpoints:      make(map[string]v1.ProtocolEndpointItem, len(settings.ProtocolEndpoints)),
		Allowed:                rcommon.ProtocolConfigAllowed(ch.Type),
		DefaultProtocolAllowed: rcommon.DefaultProtocolAllowed(ch.Type),
	}
	for key, ep := range settings.ProtocolEndpoints {
		res.ProtocolEndpoints[key] = v1.ProtocolEndpointItem{Mode: ep.Mode, Value: ep.Value, Auth: ep.Auth}
	}
	return res, nil
}

// ChannelProtocolsSet 全量替换渠道协议端点配置
func (s *sAdmin) ChannelProtocolsSet(ctx context.Context, req *v1.ChannelProtocolsSetReq) (*v1.ChannelProtocolsSetRes, error) {
	ch, err := loadChannelProtocolsTarget(ctx, req.ChannelID)
	if err != nil {
		return nil, err
	}
	// 类型准入按字段分层：端点对全部类型开放，default_protocol 的类型限制由
	// ValidateProtocolSettings 判定（非白名单类型带主协议才报错）
	if !rcommon.ProtocolConfigAllowed(ch.Type) {
		return nil, common.NewBusinessError(400, "该渠道类型不支持配置协议端点")
	}

	// 读旧值只是为了保留其它 settings 字段（timeout / 代理 / 调试开关等），
	// 协议相关两个键一律以本次请求为准（全量替换）。
	settings := relay.ParseChannelSettings(ch.Settings)
	settings.DefaultProtocol = strings.TrimSpace(req.DefaultProtocol)
	settings.ProtocolEndpoints = make(map[string]rcommon.ProtocolEndpoint, len(req.ProtocolEndpoints))
	for key, ep := range req.ProtocolEndpoints {
		settings.ProtocolEndpoints[key] = rcommon.ProtocolEndpoint{
			Mode:  strings.TrimSpace(ep.Mode),
			Value: strings.TrimSpace(ep.Value),
			Auth:  strings.TrimSpace(ep.Auth),
		}
	}

	if err := rcommon.ValidateProtocolSettings(ch.Type, settings); err != nil {
		return nil, common.NewBusinessError(400, "协议端点配置不合法："+err.Error())
	}

	warnings, err := protocolConfigWarnings(ctx, req.ChannelID, settings)
	if err != nil {
		return nil, err
	}

	raw, err := json.Marshal(settings)
	if err != nil {
		return nil, err
	}
	// 用 COALESCE 之外的直接赋值：settings 是整列 JSONB，本次已是「解析旧值 + 全量协议键」的结果
	if _, err = dao.ChnChannels.Ctx(ctx).
		Where("id", req.ChannelID).
		Data(g.Map{"settings": string(raw)}).
		Update(); err != nil {
		return nil, err
	}
	// 协议配置直接决定候选与端点选择，必须让调度目录立即重建
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)
	return &v1.ChannelProtocolsSetRes{Warnings: warnings}, nil
}

// ChannelEndpointProbe 按配置的端点逐个探测（复用 L2 探测，不写熔断/健康）
func (s *sAdmin) ChannelEndpointProbe(ctx context.Context, req *v1.ChannelEndpointProbeReq) (*v1.ChannelEndpointProbeRes, error) {
	ch, err := loadChannelProtocolsTarget(ctx, req.ChannelID)
	if err != nil {
		return nil, err
	}
	settings := relay.ParseChannelSettings(ch.Settings)
	res := &v1.ChannelEndpointProbeRes{Results: []v1.ChannelEndpointProbeItem{}}
	if len(settings.ProtocolEndpoints) == 0 {
		res.Message = "该渠道还没有配置协议端点"
		return res, nil
	}
	if ch.TestModel == "" {
		// 探测要靠测试模型构造最小请求体；没有就没法测（而不是返回「全部失败」误导运营）
		res.Message = "渠道未设置测试模型，无法按端点探测。请先在基本信息里填写测试模型"
		return res, nil
	}
	if len(req.Protocols) > 0 {
		hit := false
		for _, p := range req.Protocols {
			if _, ok := settings.ProtocolEndpoints[p]; ok {
				hit = true
				break
			}
		}
		if !hit {
			res.Message = "该协议未配置端点"
			return res, nil
		}
	}

	outcomes := ProbeChannelEndpointsFiltered(ctx, req.ChannelID, req.Protocols)
	if len(outcomes) == 0 {
		res.Message = "取不到可用的渠道 Key，无法探测"
		return res, nil
	}
	for _, o := range outcomes {
		res.Results = append(res.Results, v1.ChannelEndpointProbeItem{
			Protocol: o.Protocol,
			Success:  o.Success,
			Error:    o.Error,
		})
	}
	return res, nil
}

// ChannelModelProtocolsSet 逐模型覆盖协议配置（不影响定价 / 上架 / Key 绑定）
func (s *sAdmin) ChannelModelProtocolsSet(ctx context.Context, req *v1.ChannelModelProtocolsSetReq) (*v1.ChannelModelProtocolsSetRes, error) {
	// 先确认渠道存在，避免把「渠道 ID 写错」表现成「模型不在目录里」
	if _, err := loadChannelProtocolsTarget(ctx, req.ChannelID); err != nil {
		return nil, err
	}

	existing, err := dao.ChnAbilities.Ctx(ctx).
		Where("channel_id", req.ChannelID).
		Fields("model_name").
		Array()
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(existing))
	for _, m := range existing {
		known[m.String()] = true
	}

	type row struct {
		upstream string
		native   []string
	}
	updates := make(map[string]row, len(req.ModelItems))
	for _, item := range req.ModelItems {
		name := strings.TrimSpace(item.ModelName)
		if !known[name] {
			return nil, common.NewBusinessError(400, fmt.Sprintf("模型 %s 不在该渠道的模型目录里", name))
		}
		main := strings.TrimSpace(item.UpstreamProtocol)
		if main != "" && !rcommon.IsChatProtocolKey(main) {
			return nil, common.NewBusinessError(400, fmt.Sprintf("模型 %s 的主协议取值非法：%s", name, main))
		}
		natives := make([]string, 0, len(item.NativeProtocols))
		seen := map[string]bool{}
		for _, n := range item.NativeProtocols {
			n = strings.TrimSpace(n)
			if n == "" || seen[n] {
				continue
			}
			if !rcommon.IsChatProtocolKey(n) {
				return nil, common.NewBusinessError(400, fmt.Sprintf("模型 %s 的原生协议取值非法：%s", name, n))
			}
			seen[n] = true
			natives = append(natives, n)
		}
		updates[name] = row{upstream: main, native: natives}
	}

	updated := 0
	for name, u := range updates {
		// native_protocols 是 JSONB 列：必须传合法 JSON 文本，空数组写 "[]"（PG 不接受空串）
		nativeJSON, mErr := json.Marshal(u.native)
		if mErr != nil {
			return nil, mErr
		}
		res, uErr := dao.ChnAbilities.Ctx(ctx).
			Where("channel_id", req.ChannelID).
			Where("model_name", name).
			Data(g.Map{
				"upstream_protocol": u.upstream,
				"native_protocols":  string(nativeJSON),
			}).
			Update()
		if uErr != nil {
			return nil, uErr
		}
		if n, _ := res.RowsAffected(); n > 0 {
			updated++
		}
	}

	// 协议变了，调度目录必须重建（候选的原生匹配判据来自这些字段）
	dispatchadapter.InvalidateChannel(ctx, req.ChannelID)

	settings := rcommon.ChannelSettings{}
	if ch, cErr := loadChannelProtocolsTarget(ctx, req.ChannelID); cErr == nil {
		settings = relay.ParseChannelSettings(ch.Settings)
	}
	warnings, wErr := protocolConfigWarnings(ctx, req.ChannelID, settings)
	if wErr != nil {
		return nil, wErr
	}
	return &v1.ChannelModelProtocolsSetRes{Updated: updated, Warnings: warnings}, nil
}

// protocolConfigWarnings 计算「能保存但会让部分能力静默失效」的组合。
//
// 典型的静默退化：模型勾了 messages 原生直连，但渠道没配 messages 端点——
// 编号 ① 不命中，请求落回主协议转换，不报错但丢了原生保真度。
// 这类问题在日志里看不出来（请求照常 200），只能靠保存时提示。
func protocolConfigWarnings(ctx context.Context, channelID int64, settings rcommon.ChannelSettings) ([]string, error) {
	warnings := []string{}

	rows, err := dao.ChnAbilities.Ctx(ctx).
		Where("channel_id", channelID).
		Fields("model_name, upstream_protocol, native_protocols").
		All()
	if err != nil {
		return nil, err
	}

	has := func(key string) bool {
		_, ok := settings.ProtocolEndpoints[key]
		return ok
	}

	// 1) 模型声明了原生协议，但渠道没配该端点
	missingNative := map[string][]string{}
	// 2) 模型指定了主协议，但渠道没配该端点（会退到存量逻辑）
	missingMain := map[string][]string{}
	// 3) 有模型勾了 responses 原生（用于反查「配了端点却没人用」）
	nativeResponses := 0

	for _, r := range rows {
		name := r["model_name"].String()
		if name == "" {
			continue
		}
		var natives []string
		if raw := r["native_protocols"].String(); raw != "" {
			_ = json.Unmarshal([]byte(raw), &natives)
		}
		for _, key := range natives {
			if !has(key) {
				missingNative[key] = append(missingNative[key], name)
			}
			if key == rcommon.ProtocolKeyResponses {
				nativeResponses++
			}
		}
		if main := strings.TrimSpace(r["upstream_protocol"].String()); main != "" && !has(main) {
			missingMain[main] = append(missingMain[main], name)
		}
	}

	for _, key := range protocolPanelOrder {
		if list := missingNative[key]; len(list) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"%d 个模型勾选了 %s 原生直连，但该端点未配置：这些请求会退回主协议转换（不报错，但丢失原生保真）。例如 %s",
				len(list), protocolLabel(key), sampleNames(list)))
		}
		if list := missingMain[key]; len(list) > 0 {
			warnings = append(warnings, fmt.Sprintf(
				"%d 个模型指定主协议为 %s，但该端点未配置：这些模型会退回存量逻辑。例如 %s",
				len(list), protocolLabel(key), sampleNames(list)))
		}
	}

	// 4) 配了 responses 端点，但没有任何模型宣告 responses 原生：端点等于白配
	if has(rcommon.ProtocolKeyResponses) && nativeResponses == 0 {
		warnings = append(warnings, "已配置 responses 端点，但没有模型勾选 responses 原生协议：Codex 类请求仍会转成 chat，带 previous_response_id 的请求会直接失败")
	}

	// 5) 未设默认主协议但配了端点：只有勾了原生协议的入站才走新链，其余回落存量
	if settings.DefaultProtocol == "" && len(settings.ProtocolEndpoints) > 0 {
		warnings = append(warnings, "未设置默认主协议：只有勾选了原生协议的模型走新裁决链，其余请求仍按渠道类型推导")
	}

	return warnings, nil
}

// parseNativeProtocols JSONB 文本 → []string；脏数据按空处理（协议配置坏了不该 500）
func parseNativeProtocols(raw string) []string {
	out := []string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

func sampleNames(list []string) string {
	const max = 3
	if len(list) <= max {
		return strings.Join(list, "、")
	}
	return strings.Join(list[:max], "、") + fmt.Sprintf(" 等 %d 个", len(list))
}

// protocolTarget 协议配置读写所需的最小渠道字段
type protocolTarget struct {
	ID        int64  `json:"id"`
	Type      int    `json:"type"`
	Settings  string `json:"settings"`
	TestModel string `json:"test_model"`
}

func loadChannelProtocolsTarget(ctx context.Context, channelID int64) (*protocolTarget, error) {
	var ch *protocolTarget
	if err := dao.ChnChannels.Ctx(ctx).Where("id", channelID).
		Fields("id, type, settings, test_model").Scan(&ch); err != nil {
		return nil, err
	}
	if ch == nil {
		return nil, common.NewBusinessError(404, "渠道不存在")
	}
	return ch, nil
}
