package common

import (
	"encoding/json"
	"strings"

	"github.com/qianfree/team-api/relay/dto"
)

// usage JSONB 文档版本
const UsageDetailVersion = 1

// UsageDetailDoc bil_usage_logs.usage JSONB 的统一通用用量明细结构。
//
// 设计原则：
//   - 与内存态 common.Usage.Dialect 侧车解耦：侧车继续服务在线跨协议转换与结算；
//     落库态只保留一份精简通用结构，避免标量列 / normalized / snapshot / raw 多重冗余
//   - 输入核心三字段（tokens / uncached / cache_read）与 output.tokens 不加 omitempty，
//     为 0 也显式输出，前端展示与报表读取无需做减法或判空
//   - 缓存写入按原生 4 桶 TTL（ttl_5m / ttl_30m / ttl_1h / ttl_12h）保真留存（零值省略）
//   - 模态（modalities）、工具计数（tools）与观测字段（meta）为开放 map，后续厂商新增字段无需再改表加列
//   - 工具附加费不入本计量文档：合计在 tool_surcharge_cost 列、单价/分项明细在
//     billing_snapshot.tool_surcharges（计量与费用分离，金额不进 JSONB float64）
type UsageDetailDoc struct {
	V         int                `json:"v"`
	Semantic  string             `json:"semantic,omitempty"`
	Source    string             `json:"source,omitempty"`
	Estimated bool               `json:"estimated,omitempty"`
	Input     *UsageDetailInput  `json:"input,omitempty"`
	Output    *UsageDetailOutput `json:"output,omitempty"`
	// Tools 服务端工具调用次数（如 {"web_search": 3}，与 tool_usage 列同源）
	Tools map[string]int     `json:"tools,omitempty"`
	Facts map[string]float64 `json:"facts,omitempty"`
	Meta  map[string]any     `json:"meta,omitempty"`
}

// UsageDetailInput 通用输入用量明细。
// 核心展示字段（tokens / uncached / cache_read）恒输出，其余按需 omitempty。
type UsageDetailInput struct {
	// Tokens 总输入 token（含缓存与 Gemini tool_loop，与 bil_usage_logs.input_tokens 同口径）
	Tokens int `json:"tokens"`
	// UncachedTokens 不含缓存的纯输入 token（= tokens - cache_read - cache_write.total，下限 0）
	UncachedTokens int `json:"uncached"`
	// CacheRead 缓存读取 token
	CacheRead int `json:"cache_read"`
	// CacheWrite 缓存写入明细（无写入时整个对象省略；有写入时保留原生 4 桶 TTL）
	CacheWrite *UsageDetailCacheWrite `json:"cache_write,omitempty"`
	// ToolLoop Gemini toolUsePromptTokenCount（工具调用轮回灌输入，已计入 tokens 与 uncached）
	ToolLoop int `json:"tool_loop,omitempty"`
	// Modalities 输入模态细分（开放枚举小写键：text / image / audio / video / document ...）
	Modalities map[string]int `json:"modalities,omitempty"`
	// CachedModalities 缓存命中模态细分（仅上游上报时存在）
	CachedModalities map[string]int `json:"cached_modalities,omitempty"`
}

// UsageDetailCacheWrite 缓存写入明细（保留原生 4 桶 TTL：Claude 5m/1h 与 OpenAI 30m/12h）
type UsageDetailCacheWrite struct {
	Total  int `json:"total"`
	TTL5m  int `json:"ttl_5m,omitempty"`
	TTL30m int `json:"ttl_30m,omitempty"`
	TTL1h  int `json:"ttl_1h,omitempty"`
	TTL12h int `json:"ttl_12h,omitempty"`
}

// UsageDetailOutput 通用输出用量明细
type UsageDetailOutput struct {
	// Tokens 总输出 token（三家口径统一为含推理）
	Tokens int `json:"tokens"`
	// Reasoning 推理/思考 token（OpenAI reasoning / Gemini thoughts / Claude thinking_tokens）
	Reasoning int `json:"reasoning,omitempty"`
	// Modalities 输出模态细分（开放枚举小写键）
	Modalities map[string]int `json:"modalities,omitempty"`
	// AcceptedPrediction / RejectedPrediction 预测输出细分（OpenAI）
	AcceptedPrediction int `json:"accepted_prediction,omitempty"`
	RejectedPrediction int `json:"rejected_prediction,omitempty"`
}

// UsageDetailTenantView usage 的租户端可见视图（白名单结构）：只透出统一后的用量信息
// （input / output / tools / facts）。上游方言标识（semantic / source）、厂商观测字段（meta）与
// 估算标志（estimated）属平台内部信息，仅管理端全量可见——与 billing_snapshot 同原则禁下发租户。
// 刻意用独立结构而非从完整文档剔除字段：UsageDetailDoc 后续新增字段默认不会泄露给租户
type UsageDetailTenantView struct {
	V      int                `json:"v"`
	Input  *UsageDetailInput  `json:"input,omitempty"`
	Output *UsageDetailOutput `json:"output,omitempty"`
	// Tools 工具调用次数（tool_usage 列本就对租户可见，同步透出；费用明细不下发）
	Tools map[string]int     `json:"tools,omitempty"`
	Facts map[string]float64 `json:"facts,omitempty"`
}

// TenantView 提取租户端可见的统一结构。nil 接收方或缺少 input/output 的文档
// （旧格式 / 空文档）返回 nil，调用方据此省略该字段
func (d *UsageDetailDoc) TenantView() *UsageDetailTenantView {
	if d == nil || (d.Input == nil && d.Output == nil) {
		return nil
	}
	return &UsageDetailTenantView{
		V:      d.V,
		Input:  d.Input,
		Output: d.Output,
		Tools:  d.Tools,
		Facts:  d.Facts,
	}
}

// BuildUsageDetailDoc 从归一 Usage（与可选的 Dialect 侧车）组装精简通用用量文档。
// 所有计量项均为空/零时返回 nil（不产生空文档占用存储）。
func BuildUsageDetailDoc(u *Usage) *UsageDetailDoc {
	if u == nil {
		return nil
	}

	doc := &UsageDetailDoc{
		V: UsageDetailVersion,
	}
	if u.Dialect != nil {
		doc.Semantic = u.Dialect.Semantic
		doc.Source = u.Dialect.Source
		doc.Estimated = u.Dialect.Estimated
	}

	inputTotal := u.TotalInputTokens()
	cacheRead := extractCacheRead(u)
	cacheWrite := buildUsageDetailCacheWrite(u)
	cacheWriteTotal := 0
	if cacheWrite != nil {
		cacheWriteTotal = cacheWrite.Total
	}
	uncached := inputTotal - cacheRead - cacheWriteTotal
	if uncached < 0 {
		// OpenAI cache_write 报未调整前缀数，cached + write 可超 prompt：钳 0 不出负数
		uncached = 0
	}

	input := &UsageDetailInput{
		Tokens:         inputTotal,
		UncachedTokens: uncached,
		CacheRead:      cacheRead,
		CacheWrite:     cacheWrite,
	}
	output := &UsageDetailOutput{
		Tokens: u.CompletionTokens,
	}

	// 从归一明细填充推理 / 预测 / 模态
	if d := u.CompletionTokenDetails; d != nil {
		output.Reasoning = d.ReasoningTokens
		output.AcceptedPrediction = d.AcceptedPredictionTokens
		output.RejectedPrediction = d.RejectedPredictionTokens
		output.Modalities = addScalarModalities(output.Modalities, d)
	}
	if d := u.PromptTokensDetails; d != nil {
		input.Modalities = addScalarModalities(input.Modalities, d)
		if cd := d.CachedTokensDetails; cd != nil {
			input.CachedModalities = addCachedScalarModalities(input.CachedModalities, cd)
		}
	}

	// 用 Dialect 侧车补齐原生专属字段（Gemini tool_loop/模态数组/serviceTier、
	// Claude thinking_tokens/inference_geo/speed 等）
	enrichFromDialect(doc, input, output, u.Dialect)

	// Tools 深拷贝（避免调用方后续修改影响已构建文档）
	if len(u.ToolCalls) > 0 {
		doc.Tools = make(map[string]int, len(u.ToolCalls))
		for k, v := range u.ToolCalls {
			doc.Tools[k] = v
		}
	}

	// Facts 深拷贝（避免调用方后续修改影响已构建文档）
	if len(u.Facts) > 0 {
		doc.Facts = make(map[string]float64, len(u.Facts))
		for k, v := range u.Facts {
			doc.Facts[k] = v
		}
	}

	// 全零且无扩展信息 → 不落空文档（工具计数也计入守卫：
	// 「只有工具附加费、token 全零」的行不得整文档丢弃）
	if input.Tokens == 0 && input.CacheRead == 0 && input.CacheWrite == nil && input.ToolLoop == 0 &&
		output.Tokens == 0 && output.Reasoning == 0 &&
		len(input.Modalities) == 0 && len(output.Modalities) == 0 &&
		len(doc.Tools) == 0 && len(doc.Facts) == 0 && len(doc.Meta) == 0 {
		return nil
	}

	doc.Input = input
	doc.Output = output
	return doc
}

func extractCacheRead(u *Usage) int {
	if u.PromptTokensDetails != nil && u.PromptTokensDetails.CachedTokens > 0 {
		return u.PromptTokensDetails.CachedTokens
	}
	if u.Dialect != nil && u.Dialect.Claude != nil && u.Dialect.Claude.CacheReadInputTokens > 0 {
		return u.Dialect.Claude.CacheReadInputTokens
	}
	return 0
}

// buildUsageDetailCacheWrite 构造缓存写入明细并保留上游原生 TTL（5m/30m/1h/12h 四桶，零值省略）。
// 若上游 TTL 细分和超出总量（官方不变式被打破），丢弃不可信细分并回退合并总量，
// 与 NormalizeCacheWriteTTL 保持同一防御口径
func buildUsageDetailCacheWrite(u *Usage) *UsageDetailCacheWrite {
	// 1. Claude 原生方言：优先 cache_creation 子对象（5m/1h）
	if u.Dialect != nil && u.Dialect.Semantic == DialectSemanticAnthropic && u.Dialect.Claude != nil {
		cu := u.Dialect.Claude
		if cu.CacheCreation != nil &&
			(cu.CacheCreation.Ephemeral5mInputTokens > 0 || cu.CacheCreation.Ephemeral1hInputTokens > 0) {
			cw := &UsageDetailCacheWrite{
				TTL5m: cu.CacheCreation.Ephemeral5mInputTokens,
				TTL1h: cu.CacheCreation.Ephemeral1hInputTokens,
				Total: cu.CacheCreation.Ephemeral5mInputTokens + cu.CacheCreation.Ephemeral1hInputTokens,
			}
			return cw
		}
		if cu.CacheCreationInputTokens > 0 {
			return &UsageDetailCacheWrite{Total: cu.CacheCreationInputTokens}
		}
		return nil
	}

	// 2. OpenAI 方言快照：读未经宿主归一的 dto 原值（max 防双报）
	if u.Dialect != nil && u.Dialect.Semantic == DialectSemanticOpenAI &&
		u.Dialect.OpenAI != nil && u.Dialect.OpenAI.PromptTokensDetails != nil {
		od := u.Dialect.OpenAI.PromptTokensDetails
		return resolveCacheWriteTTL(max(od.CachedCreationTokens, od.CacheWriteTokens),
			od.CachedCreationTokens, od.CachedCreation5mTokens, od.CachedCreation1hTokens,
			(*CacheWriteTokensDetail)(od.CacheWriteTokensDetails))
	}

	// 3. 无方言侧车 / Gemini / 兜底：从归一 Usage 提取
	if d := u.PromptTokensDetails; d != nil {
		return resolveCacheWriteTTL(max(u.CacheCreationTokens, max(d.CachedCreationTokens, d.CacheWriteTokens)),
			d.CachedCreationTokens, d.CachedCreation5mTokens, d.CachedCreation1hTokens, d.CacheWriteTokensDetails)
	}
	if u.CacheCreationTokens > 0 {
		return &UsageDetailCacheWrite{Total: u.CacheCreationTokens}
	}
	return nil
}

// resolveCacheWriteTTL 从同一份用量的候选字段里选出上游原生 TTL 分桶。
// 同一份用量可能两套 TTL 键并存（数值相同、字面 TTL 不同），按来源判定哪套是原生报数：
//   - Claude 系（details.cached_creation 与 cache_write 同值并存，见 relaykit
//     claudeUsageToTokenDetails）：cached_creation_5m/1h 是字面 TTL 真相，
//     cache_write_tokens_details 的 30m/12h 只是为兼容 OpenAI SDK 做的归一映射
//   - 其余来源（OpenAI 原生 / Responses→Chat 转换回灌）：cache_write_tokens_details 是
//     上游原生报数，5m/1h 是宿主 NormalizeCacheWriteTTL 的归一产物
//
// total 为写入合并总量（max 防双报），claudeCreation 即 details.cached_creation_tokens
func resolveCacheWriteTTL(total, claudeCreation, cc5m, cc1h int, ttl *CacheWriteTokensDetail) *UsageDetailCacheWrite {
	hasBuckets := cc5m > 0 || cc1h > 0
	if hasBuckets && claudeCreation > 0 {
		return &UsageDetailCacheWrite{TTL5m: cc5m, TTL1h: cc1h, Total: cc5m + cc1h}
	}
	if ttl != nil && (ttl.TTL30mTokens > 0 || ttl.TTL12hTokens > 0) {
		ttlSum := ttl.TTL30mTokens + ttl.TTL12hTokens
		if total > 0 && ttlSum > total {
			// 官方不变式 ttl_30m + ttl_12h = cache_write 被打破：细分不可信，回退合并总量
			return &UsageDetailCacheWrite{Total: total}
		}
		return &UsageDetailCacheWrite{TTL30m: ttl.TTL30mTokens, TTL12h: ttl.TTL12hTokens, Total: ttlSum}
	}
	if hasBuckets {
		return &UsageDetailCacheWrite{TTL5m: cc5m, TTL1h: cc1h, Total: cc5m + cc1h}
	}
	if total > 0 {
		return &UsageDetailCacheWrite{Total: total}
	}
	return nil
}

func enrichFromDialect(doc *UsageDetailDoc, input *UsageDetailInput, output *UsageDetailOutput, snap *DialectSnapshot) {
	if snap == nil {
		return
	}
	if cu := snap.Claude; cu != nil {
		if output.Reasoning == 0 && cu.OutputTokensDetails != nil && cu.OutputTokensDetails.ThinkingTokens > 0 {
			output.Reasoning = cu.OutputTokensDetails.ThinkingTokens
		}
		doc.setMeta("service_tier", cu.ServiceTier)
		doc.setMeta("inference_geo", cu.InferenceGeo)
		doc.setMeta("speed", cu.Speed)
	}
	if um := snap.Gemini; um != nil {
		if um.ToolUsePromptTokenCount > 0 {
			input.ToolLoop = um.ToolUsePromptTokenCount
		}
		if len(um.PromptTokensDetails) > 0 || len(um.ToolUsePromptTokensDetails) > 0 {
			input.Modalities = nil
			input.Modalities = addGeminiModalities(input.Modalities, um.PromptTokensDetails)
			input.Modalities = addGeminiModalities(input.Modalities, um.ToolUsePromptTokensDetails)
		}
		if len(um.CacheTokensDetails) > 0 {
			input.CachedModalities = addGeminiModalities(input.CachedModalities, um.CacheTokensDetails)
		}
		if len(um.CandidatesTokensDetails) > 0 {
			output.Modalities = nil
			output.Modalities = addGeminiModalities(output.Modalities, um.CandidatesTokensDetails)
		}
		doc.setMeta("service_tier", um.ServiceTier)
	}
}

func (doc *UsageDetailDoc) setMeta(key, val string) {
	if val == "" {
		return
	}
	if doc.Meta == nil {
		doc.Meta = make(map[string]any)
	}
	doc.Meta[key] = val
}

func addScalarModalities(m map[string]int, d *TokenDetails) map[string]int {
	if d == nil {
		return m
	}
	if d.TextTokens > 0 {
		m = setModality(m, "text", d.TextTokens)
	}
	if d.ImageTokens > 0 {
		m = setModality(m, "image", d.ImageTokens)
	}
	if d.AudioTokens > 0 {
		m = setModality(m, "audio", d.AudioTokens)
	}
	return m
}

func addCachedScalarModalities(m map[string]int, cd *CachedTokenDetails) map[string]int {
	if cd == nil {
		return m
	}
	if cd.TextTokens != nil && *cd.TextTokens > 0 {
		m = setModality(m, "text", *cd.TextTokens)
	}
	if cd.ImageTokens != nil && *cd.ImageTokens > 0 {
		m = setModality(m, "image", *cd.ImageTokens)
	}
	if cd.AudioTokens != nil && *cd.AudioTokens > 0 {
		m = setModality(m, "audio", *cd.AudioTokens)
	}
	return m
}

func addGeminiModalities(m map[string]int, items []dto.GeminiModalityTokenCount) map[string]int {
	for _, it := range items {
		if it.TokenCount <= 0 || it.Modality == "" {
			continue
		}
		key := strings.ToLower(it.Modality)
		if m == nil {
			m = make(map[string]int)
		}
		m[key] += it.TokenCount
	}
	return m
}

func setModality(m map[string]int, key string, val int) map[string]int {
	if m == nil {
		m = make(map[string]int)
	}
	m[key] = val
	return m
}

// ParseUsageDetail 从落库的 usage JSONB 值反序列化统一用量明细结构。
// 输入可为 string / []byte / nil，解析失败返回 nil
func ParseUsageDetail(raw any) *UsageDetailDoc {
	var data []byte
	switch v := raw.(type) {
	case string:
		data = []byte(v)
	case []byte:
		data = v
	default:
		return nil
	}
	var doc UsageDetailDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	return &doc
}

// BuildTaskUsageDetailDoc 构造异步任务（视频/音乐/图片生成等）的统一用量明细文档。
// 任务族计量形态与对话族不同：无缓存/模态/方言概念，用量 = token 三元组（部分
// 任务上游才上报，如火山视频）+ 素材计量（时长/张数，任务族真正的计量主体）。
// 与对话族共用 UsageDetailDoc 结构：token 落 input/output，素材落 facts，
// semantic/source 留空（非对话方言），全零时返回 nil（落库 NULL，与对话族守卫一致）。
func BuildTaskUsageDetailDoc(promptTokens, completionTokens int, material *TaskMaterialUsage, facts map[string]float64) *UsageDetailDoc {
	if promptTokens <= 0 && completionTokens <= 0 && material == nil && len(facts) == 0 {
		return nil
	}
	doc := &UsageDetailDoc{V: UsageDetailVersion}
	if promptTokens > 0 || completionTokens > 0 {
		// 任务无缓存概念：uncached = tokens（全裸输入）
		doc.Input = &UsageDetailInput{Tokens: promptTokens, UncachedTokens: promptTokens}
		doc.Output = &UsageDetailOutput{Tokens: completionTokens}
	}

	// 素材计量进 facts：结构化字段转标准键，上游 facts 透传合并（JS 插件上报的
	// 计费用量事实已在 MaterialUsage.Facts，兜底防重复键）
	if material != nil {
		doc.Facts = make(map[string]float64, 8)
		if material.InputVideoSeconds > 0 {
			doc.Facts["input_video_seconds"] = material.InputVideoSeconds
		}
		if material.OutputSeconds > 0 {
			doc.Facts["output_seconds"] = material.OutputSeconds
		}
		if material.InputAudioSeconds > 0 {
			doc.Facts["input_audio_seconds"] = material.InputAudioSeconds
		}
		if material.InputImageCount > 0 {
			doc.Facts["input_image_count"] = float64(material.InputImageCount)
		}
		for k, v := range material.Facts {
			if _, dup := doc.Facts[k]; !dup {
				doc.Facts[k] = v
			}
		}
	}
	for k, v := range facts {
		if doc.Facts == nil {
			doc.Facts = make(map[string]float64, len(facts))
		}
		if _, dup := doc.Facts[k]; !dup {
			doc.Facts[k] = v
		}
	}
	return doc
}
