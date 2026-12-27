package aiassistant

import (
	"fmt"

	"github.com/gogf/gf/v2/errors/gerror"

	"github.com/qianfree/team-api/internal/logic/aiassistant/skills"
)

// builtinPrompt 内置系统提示词（自定义提示词为空时使用）。
const builtinPrompt = "你是 team-api 多租户大模型网关平台管理后台的 AI 运营助手，服务对象是平台运营者（管理员）。" +
	"用中文回答，简洁专业。你可以协助运营问答、文案起草、配置排障思路，以及按需激活技能生成计费表达式与 JS 插件代码。" +
	"你不直接操作平台数据；涉及系统操作时，引导管理员到对应页面自行完成。"

// SanitizeAndBuild 清洗客户端消息并拼装最终请求消息：
//   - 丢弃客户端携带的 system 消息（系统提示词只能来自服务端配置，客户端注入面为零）
//   - 条数/单条长度上限校验（防 prompt 膨胀与滥用）
//   - 历史按轮次组截断（上限 HistoryLimit 条：始终保留首条用户需求，不拆散 tool_calls/tool 配对，
//     并自检剔除孤儿 tool、补齐缺失的工具结果，见 truncateHistoryByTurn）
//   - 系统提示词 = 自定义（或内置）+ 技能注入段
//
// 校验失败返回中文错误（handler 层转为 400 响应）。
func SanitizeAndBuild(cfg *Config, client []ChatMessage, skillKeys []string) ([]ChatMessage, error) {
	if len(client) == 0 {
		return nil, gerror.New("对话消息不能为空")
	}
	if len(client) > MaxMessages {
		return nil, gerror.Newf("单次最多携带 %d 条消息", MaxMessages)
	}

	history := make([]ChatMessage, 0, len(client))
	for _, m := range client {
		switch m.Role {
		case "user", "assistant":
			if m.Content == "" && len(m.ToolCalls) == 0 {
				continue // 空消息（如被中断的生成）不参与
			}
			history = append(history, m)
		case "tool":
			// 工具结果消息：只能由本服务端驱动的 agent loop 状态机构造（前端状态机
			// 重建历史）。伪造工具结果只会污染调用方自己的会话质量，不触达平台数据；
			// 此处做形态校验与长度限制即可
			if m.ToolCallID == "" || m.Content == "" {
				continue
			}
			history = append(history, m)
		default:
			// system 等其他角色一律丢弃（系统提示词只能来自服务端配置）
		}
	}
	if len(history) == 0 {
		return nil, gerror.New("没有可用的对话消息")
	}
	if last := history[len(history)-1]; last.Role != "user" && last.Role != "tool" {
		return nil, gerror.New("最后一条消息必须是用户消息")
	}
	for _, m := range history {
		if len(m.Content) > MaxMessageBytes || len(m.ReasoningContent) > MaxMessageBytes {
			return nil, gerror.Newf("单条消息过长（上限 %d KB）", MaxMessageBytes>>10)
		}
		if len(m.ToolCallID) > 128 {
			return nil, gerror.New("工具调用 ID 过长")
		}
	}
	history = truncateHistoryByTurn(history, cfg.HistoryLimit)

	system := cfg.SystemPrompt
	if system == "" {
		system = builtinPrompt
	}
	if injection := skills.PromptFor(skillKeys); injection != "" {
		system += "\n\n" + injection
	}

	msgs := make([]ChatMessage, 0, len(history)+1)
	msgs = append(msgs, ChatMessage{Role: "system", Content: system})
	msgs = append(msgs, history...)
	return msgs, nil
}

// truncateHistoryByTurn 按轮次组裁剪历史（纯函数，不改动入参）。
//
// 分组规则：assistant(tool_calls) 与紧随其后的连续 tool 消息为一组；user、无 tool_calls 的
// assistant、没有前驱 assistant 的孤儿 tool 各自成一组。
// 未超上限原样保留；超限时始终保留首条 user（携带原始需求/附件，丢了模型就会臆造），
// 再从尾部向前整组收取，直到预算用尽——绝不拆开一组。
//
// 防止两类 400：按条硬切会把 tool 切到切片头部（"messages with role 'tool' must be a
// response to a preceding message with 'tool_calls'"）；assistant 发起了多个调用却没有
// 逐个回传结果。两者由 repairToolPairs 统一处理（对裁剪结果执行，未超限同样执行）。
func truncateHistoryByTurn(history []ChatMessage, limit int) []ChatMessage {
	if limit < 1 || len(history) <= limit {
		return repairToolPairs(history)
	}
	starts := groupHistory(history)
	var keptHead bool
	n := 0
	first := 0
	if history[0].Role == "user" {
		keptHead, n, first = true, 1, 1
	}
	var groups [][]ChatMessage // 新 → 旧
	for g := len(starts) - 1; g >= first; g-- {
		end := len(history)
		if g+1 < len(starts) {
			end = starts[g+1]
		}
		if n+end-starts[g] > limit {
			break // 预算不够就停：保留的须是连续的最近一段，跳过它去取更旧的组会在历史里留下断层
		}
		groups = append(groups, history[starts[g]:end])
		n += end - starts[g]
	}
	// 最新一组（模型尚未见过的工具结果 / 用户消息）无论预算多紧都必须保留——上限是软约束，
	// 丢掉它请求在语义上就不成立了。只在极小的 HistoryLimit 下才会触发
	if len(groups) == 0 && first < len(starts) {
		groups = append(groups, history[starts[len(starts)-1]:])
	}
	kept := make([]ChatMessage, 0, n)
	if keptHead {
		kept = append(kept, history[0])
	}
	for i := len(groups) - 1; i >= 0; i-- {
		kept = append(kept, groups[i]...)
	}
	return repairToolPairs(kept)
}

// groupHistory 按轮次组切分历史，返回各组起始下标（组末尾即下一组起点，末组到 len(history)）。
func groupHistory(history []ChatMessage) []int {
	starts := make([]int, 0, len(history))
	for i := 0; i < len(history); i++ {
		starts = append(starts, i)
		if history[i].Role == "assistant" && len(history[i].ToolCalls) > 0 {
			for i+1 < len(history) && history[i+1].Role == "tool" {
				i++
			}
		}
	}
	return starts
}

// repairToolPairs 工具调用配对自检（无论是否发生裁剪都执行），输出为新切片：
//   - tool 消息只有紧接在「发起该调用 ID 的 assistant(tool_calls)」之后才保留，否则剔除
//     （孤儿 tool / ID 对不上 / 重复回传）
//   - assistant(tool_calls) 的每个调用都必须有 tool 结果：缺的在该 assistant 现有结果之后
//     补一条占位结果，顺序与发起顺序一致
func repairToolPairs(msgs []ChatMessage) []ChatMessage {
	out := make([]ChatMessage, 0, len(msgs))
	var curCalls []ToolCall      // 当前结果串所属的 assistant(tool_calls)
	pending := map[string]bool{} // 其中尚无结果的调用 ID
	flush := func() {
		for _, tc := range curCalls {
			if pending[tc.ID] {
				out = append(out, ChatMessage{Role: "tool", ToolCallID: tc.ID, Content: "[工具结果缺失]"})
			}
		}
		curCalls, pending = nil, map[string]bool{}
	}
	for _, m := range msgs {
		if m.Role == "tool" {
			if !pending[m.ToolCallID] {
				continue
			}
			delete(pending, m.ToolCallID)
			out = append(out, m)
			continue
		}
		flush()
		out = append(out, m)
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			curCalls = m.ToolCalls
			for _, tc := range m.ToolCalls {
				pending[tc.ID] = true
			}
		}
	}
	flush()
	return out
}

// SkillKeyForFence 按围栏语言标记把代码归属到激活技能：
// 精确匹配优先（js→js_plugin、formula→billing_formula），未知标记回落
// 字母序首个激活技能（多技能场景模型通常仍会带标记；不带也能兜底）。
func SkillKeyForFence(lang string, activeKeys []string) string {
	if len(activeKeys) == 0 {
		return ""
	}
	if lang != "" {
		for _, k := range activeKeys {
			if s, ok := skills.Get(k); ok && s.Fence() == lang {
				return k
			}
		}
		// 常见别名：javascript 归 js_plugin
		if lang == "javascript" {
			for _, k := range activeKeys {
				if s, ok := skills.Get(k); ok && s.Fence() == "js" {
					return k
				}
			}
		}
	}
	return activeKeys[0]
}

// FilterSkillKeys 过滤出已注册的技能 key（未知 key 静默忽略，字母序稳定）。
// 无有效技能时返回 nil。
func FilterSkillKeys(keys []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range keys {
		if _, ok := skills.Get(k); ok && !seen[k] {
			out = append(out, k)
			seen[k] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	// 字母序（与 skills.PromptFor 的拼接顺序一致）
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ValidateEvent 技能校验报告的 SSE 事件负载：报告字段平铺 + type=validate
// （前端按 type 分发事件，缺 type 的帧会被静默忽略）。
type ValidateEvent struct {
	Type string `json:"type"`
	*skills.Report
}

// NewValidateEvent 把技能校验报告包装为 SSE validate 事件。
func NewValidateEvent(report *skills.Report) ValidateEvent {
	return ValidateEvent{Type: "validate", Report: report}
}

// RateLimitKey 每管理员限流键（用户主动发起的请求）。
func RateLimitKey(adminID int64) string {
	return fmt.Sprintf("ai_assistant:rl:%d", adminID)
}

// AgentRateLimitKey 每管理员的自动续轮限流键，与 RateLimitKey 分开计数：
// 多轮 agent 一次生成就有二三十轮工具调用（一轮一次请求），与用户请求共用计数会把
// 正常的生成流程限死。
func AgentRateLimitKey(adminID int64) string {
	return fmt.Sprintf("ai_assistant:rl:auto:%d", adminID)
}
