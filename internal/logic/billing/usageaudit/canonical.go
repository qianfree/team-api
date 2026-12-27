// Package usageaudit 用量对账（阶段 2）：扫描 bil_usage_logs.usage 统一用量明细文档，
// 校验其自身不变式与标量列的一致性，发现「上游报了但归一链路丢失/变形」的用量差异。
// canonical.go 保留从方言快照独立解码计费桶的能力，供后续对账轨切换复用。
//
// 设计约束（见《用量JSON字段改造开发计划》阶段 2）：
//   - 解码规则与 billing.resolveTokenCounts **独立实现**：对账的意义在于交叉验证，
//     共享同一实现会让同源 bug 双双漏过；两处口径必须按官方文档各自维护
//   - 口径规则（调研报告第五节）：anthropic 三项并列不扣减；openai/gemini 子集扣减；
//     写入桶 TTL 语义对位（Claude 5m/1h ↔ OpenAI ttl_30m/ttl_12h，短桶=短桶）
package usageaudit

import (
	"github.com/qianfree/team-api/relay/common"
	"github.com/qianfree/team-api/relay/dto"
)

// CanonicalCounts 从方言快照解码出的统一计费桶（与 resolveTokenCounts 输出对位）
type CanonicalCounts struct {
	// BaseInput 未含缓存的裸输入（按输入价计费）
	BaseInput int
	// CacheRead 缓存读取 token
	CacheRead int
	// CC5m / CC1h 写入桶（短 TTL = Claude 5m / GPT 30m；长 TTL = Claude 1h / GPT 12h）
	CC5m int
	CC1h int
	// CCTotal 写入总量（= CC5m + CC1h；无 TTL 细分时的合并桶，全按短桶计）
	CCTotal int
	// Output 输出 token（三家口径统一为含推理）
	Output int
	// HasTTLDetail 写入桶是否来自 TTL 细分（false = 合并桶按短桶兜底）
	HasTTLDetail bool
}

// Decode 从方言快照解码计费桶。ok=false 表示快照缺失/方言未知/全零，调用方跳过比对
func Decode(snapshot *common.DialectSnapshot) (CanonicalCounts, bool) {
	if snapshot == nil || !snapshot.HasTokens() {
		return CanonicalCounts{}, false
	}
	switch snapshot.Semantic {
	case common.DialectSemanticAnthropic:
		return decodeClaude(snapshot.Claude)
	case common.DialectSemanticOpenAI:
		return decodeOpenAI(snapshot.OpenAI)
	case common.DialectSemanticGemini:
		return decodeGemini(snapshot.Gemini)
	default:
		return CanonicalCounts{}, false
	}
}

// decodeClaude Claude 方言：三项并列互斥（总输入 = input + cc + cr），计费不扣减；
// 写入桶：cache_creation 子对象（5m/1h 双桶）优先，缺失时合并桶全按短桶兜底
func decodeClaude(u *dto.ClaudeUsage) (CanonicalCounts, bool) {
	if u == nil {
		return CanonicalCounts{}, false
	}
	c := CanonicalCounts{
		BaseInput: u.InputTokens,
		CacheRead: u.CacheReadInputTokens,
		Output:    u.OutputTokens,
	}
	if u.CacheCreation != nil &&
		(u.CacheCreation.Ephemeral5mInputTokens > 0 || u.CacheCreation.Ephemeral1hInputTokens > 0) {
		c.CC5m = u.CacheCreation.Ephemeral5mInputTokens
		c.CC1h = u.CacheCreation.Ephemeral1hInputTokens
		c.CCTotal = c.CC5m + c.CC1h
		c.HasTTLDetail = true
		// 官方不变式 cc = 5m + 1h 被打破时以子对象为准（总量列仅展示）
	} else {
		c.CC5m = u.CacheCreationInputTokens
		c.CCTotal = u.CacheCreationInputTokens
	}
	if c.BaseInput == 0 && c.CacheRead == 0 && c.CCTotal == 0 && c.Output == 0 {
		return CanonicalCounts{}, false
	}
	return c, true
}

// decodeOpenAI OpenAI 方言：子集扣减法（base = prompt − cached − write，下限 0）。
// 快照为原生报文（未经宿主 NormalizeCacheWriteTTL），TTL 归一在此独立执行：
// ttl_30m → 短桶、ttl_12h → 长桶；无细分时 max(cached_creation, cache_write)
// 合并桶全按短桶（互斥协议报法，max 防双报）。DeepSeek prompt_cache_hit_tokens
// 在 cached_tokens 缺失时回填（与归一层 ApplyPromptCacheHitFallback 同口径）
func decodeOpenAI(u *dto.UsageWithDetails) (CanonicalCounts, bool) {
	if u == nil {
		return CanonicalCounts{}, false
	}
	c := CanonicalCounts{
		Output: u.CompletionTokens,
	}
	prompt := u.PromptTokens
	cacheRead := 0
	// DeepSeek 回填在 details 之外执行：部分部署只报顶层 prompt_cache_hit_tokens，
	// details 整体缺失时同样需要回填
	if u.PromptCacheHitTokens > 0 {
		cacheRead = u.PromptCacheHitTokens
	}
	if d := u.PromptTokensDetails; d != nil {
		if d.CachedTokens > 0 {
			cacheRead = d.CachedTokens // 官方字段优先（双报防御）
		}
		if d.CachedCreation5mTokens > 0 || d.CachedCreation1hTokens > 0 {
			// 已是归一形态（bridge 转换产物 / 宿主回填）：双桶直接生效
			c.CC5m = d.CachedCreation5mTokens
			c.CC1h = d.CachedCreation1hTokens
			c.CCTotal = c.CC5m + c.CC1h
			c.HasTTLDetail = true
		} else if ttl := d.CacheWriteTokensDetails; ttl != nil &&
			(ttl.TTL30mTokens > 0 || ttl.TTL12hTokens > 0) {
			// 原生 TTL 细分：30m → 短桶、12h → 长桶（语义对位，非字面相等）
			c.CC5m = ttl.TTL30mTokens
			c.CC1h = ttl.TTL12hTokens
			c.CCTotal = c.CC5m + c.CC1h
			c.HasTTLDetail = true
		} else {
			// 无细分：Claude 旧协议扩展键与 OpenAI cache_write 合并取大，全按短桶
			c.CC5m = max(d.CachedCreationTokens, d.CacheWriteTokens)
			c.CCTotal = c.CC5m
		}
	}
	c.CacheRead = cacheRead
	c.BaseInput = prompt - cacheRead - c.CCTotal
	if c.BaseInput < 0 {
		// OpenAI cache_write 报未调整前缀数，cached+write 可超 prompt：钳 0
		c.BaseInput = 0
	}
	if prompt == 0 && c.CacheRead == 0 && c.CCTotal == 0 && c.Output == 0 {
		return CanonicalCounts{}, false
	}
	return c, true
}

// decodeGemini Gemini 方言：prompt + toolUse 为总输入（两桶并列，均按输入价），
// cached ⊆ prompt（子集扣减）；无缓存写入计量；completion = candidates + thoughts
func decodeGemini(um *dto.GeminiUsageMetadata) (CanonicalCounts, bool) {
	if um == nil {
		return CanonicalCounts{}, false
	}
	c := CanonicalCounts{
		CacheRead: um.CachedContentTokenCount,
		Output:    um.CandidatesTokenCount + um.ThoughtsTokenCount,
	}
	input := um.PromptTokenCount + um.ToolUsePromptTokenCount
	c.BaseInput = input - c.CacheRead
	if c.BaseInput < 0 {
		c.BaseInput = 0
	}
	if input == 0 && c.Output == 0 {
		return CanonicalCounts{}, false
	}
	return c, true
}
