package common

import "github.com/qianfree/team-api/relay/dto"

// TokenDetails Token 使用量细分
type TokenDetails struct {
	CachedTokens           int                 `json:"cached_tokens,omitempty"`
	CachedTokensDetails    *CachedTokenDetails `json:"cached_tokens_details,omitempty"`     // cached_tokens 的模态细分（OpenAI 新结构，观测字段）
	CachedCreationTokens   int                 `json:"cached_creation_tokens,omitempty"`    // Claude cache_creation_input_tokens
	CachedCreation5mTokens int                 `json:"cached_creation_5m_tokens,omitempty"` // 短 TTL 写入桶（Claude 5m / GPT 30m 归一）
	CachedCreation1hTokens int                 `json:"cached_creation_1h_tokens,omitempty"` // 长 TTL 写入桶（Claude 1h / GPT 12h 归一）
	// CacheWriteTokens 本次写入缓存的 token（OpenAI cache_write_tokens）。
	// 与 Claude 缓存创建是同一物理事件的不同协议报法（互斥出现）：
	// 计费侧 resolveTokenCounts 合并桶 max(cached_creation, cache_write) 统一按 CacheCreationPrice 计价
	CacheWriteTokens         int                     `json:"cache_write_tokens,omitempty"`
	CacheWriteTokensDetails  *CacheWriteTokensDetail `json:"cache_write_tokens_details,omitempty"` // OpenAI TTL 细分（观测保留；计费读归一双桶）
	AudioTokens              int                     `json:"audio_tokens,omitempty"`
	TextTokens               int                     `json:"text_tokens,omitempty"`
	ImageTokens              int                     `json:"image_tokens,omitempty"`
	ReasoningTokens          int                     `json:"reasoning_tokens,omitempty"`
	AcceptedPredictionTokens int                     `json:"accepted_prediction_tokens,omitempty"`
	RejectedPredictionTokens int                     `json:"rejected_prediction_tokens,omitempty"`
}

// CacheWriteTokensDetail OpenAI cache_write_tokens 的 TTL 细分（与 dto 同构，指针直转）。
// 官方语义：ttl_30m_tokens + ttl_12h_tokens = cache_write_tokens
type CacheWriteTokensDetail struct {
	TTL30mTokens int `json:"ttl_30m_tokens"`
	TTL12hTokens int `json:"ttl_12h_tokens"`
}

// NormalizeCacheWriteTTL 归一 OpenAI TTL 细分到 Claude 风格短/长双桶：
// ttl_30m → CachedCreation5mTokens（短桶，与 Claude 5m 同计价档）、
// ttl_12h → CachedCreation1hTokens（长桶，与 Claude 1h 同档）。
// 计费引擎、bil_usage_logs 分桶列、快照均只读双桶字段，本函数是 OpenAI 系
// 用量进入计费链路的统一归一口（DtoTokenDetailsToCommon 内部调用）。
// 防御：Claude 细分已存在（双报异常）不覆盖；细分和超出 cache_write_tokens
// 总量（上游异常报数）时丢弃细分，回退合并桶口径，避免重复计费
func (t *TokenDetails) NormalizeCacheWriteTTL() {
	if t == nil || t.CacheWriteTokensDetails == nil {
		return
	}
	if t.CachedCreation5mTokens > 0 || t.CachedCreation1hTokens > 0 {
		return // Claude 细分优先（互斥协议双报防御）
	}
	ttl := t.CacheWriteTokensDetails
	if ttl.TTL30mTokens <= 0 && ttl.TTL12hTokens <= 0 {
		return // 细分全 0：按无细分处理，回退合并桶
	}
	if t.CacheWriteTokens > 0 && ttl.TTL30mTokens+ttl.TTL12hTokens > t.CacheWriteTokens {
		return // 官方不变式 ttl30m+ttl12h=cache_write 被打破：不可信，回退
	}
	t.CachedCreation5mTokens = ttl.TTL30mTokens
	t.CachedCreation1hTokens = ttl.TTL12hTokens
}

// CachedTokenDetails cached_tokens 的模态细分（OpenAI 新 usage 结构，观测字段）。
// 指针字段区分「上游未报该模态」与「显式报 0」；计费引擎不读取，
// 为后续缓存图像/文本分价计费预留解析与透传口
type CachedTokenDetails struct {
	TextTokens  *int `json:"text_tokens,omitempty"`
	ImageTokens *int `json:"image_tokens,omitempty"`
	AudioTokens *int `json:"audio_tokens,omitempty"`
}

// Usage Token 使用量信息
type Usage struct {
	PromptTokens           int           `json:"prompt_tokens"`
	CompletionTokens       int           `json:"completion_tokens"`
	TotalTokens            int           `json:"total_tokens"`
	CacheCreationTokens    int           `json:"cache_creation_tokens,omitempty"` // 缓存创建 token 总量
	PromptTokensDetails    *TokenDetails `json:"prompt_tokens_details,omitempty"`
	CompletionTokenDetails *TokenDetails `json:"completion_token_details,omitempty"`
	// CacheIncludedInPrompt 标记 PromptTokens 是否包含 cache tokens。
	// true: PromptTokens 是总量，cache 是其子集，计费时需扣减避免重复计费（OpenAI 原生 API）
	// false（默认）: PromptTokens 与 cache 独立，不扣减（Claude API、第三方兼容 API）
	CacheIncludedInPrompt bool `json:"-"`
	// Facts 旁路计量事实（非 token 计量：音频秒数、响应字节数等），渠道 adaptor
	// 按需填充，公式计费经 u("key") 消费；key 注册表见 billing/formula.KnownFactKeys。
	// 新增填充点必须同步注册 key（保存烟测强校验），值单位随 key 语义固定
	Facts map[string]float64 `json:"-"`
	// Dialect 上游原生用量方言快照（计费真相侧车）：adaptor 在协议归一前捕获、
	// 转换桥原样透传；第一阶段只写不读（对账双轨），见 usage_dialect.go
	Dialect *DialectSnapshot `json:"-"`
	// ToolCalls 服务端/云端工具调用次数（工具名 → 次数），渠道 adaptor 从响应证据中
	// 填充（Claude usage.server_tool_use / Gemini grounding 查询数 / Responses
	// web_search_call 项等），结算层按全局工具价格表（billing/tool_pricing.go）
	// 计按次附加费。计数与价格解耦：渠道只管如实计数，未配价 = 免费。
	// 刻意不并入 Facts：Facts 是公式计费变量通道，混入会导致公式 u() 与附加费双重计费
	ToolCalls map[string]int `json:"-"`
}

// SetToolCount 记录工具调用次数（厂商报数替换语义：上游 usage 明确报告的累计次数
// 覆盖协议层逐条累计的结果，负数/零次忽略——零值可能是上游未统计而非确无调用）
func (u *Usage) SetToolCount(tool string, count int) {
	if u == nil || tool == "" || count <= 0 {
		return
	}
	if u.ToolCalls == nil {
		u.ToolCalls = make(map[string]int)
	}
	u.ToolCalls[tool] = count
}

// AddToolCalls 累加工具调用次数（协议层逐条计数语义）
func (u *Usage) AddToolCalls(tool string, delta int) {
	if u == nil || tool == "" || delta <= 0 {
		return
	}
	if u.ToolCalls == nil {
		u.ToolCalls = make(map[string]int)
	}
	u.ToolCalls[tool] += delta
}

// MergeToolCalls 并入他方工具计数（同名工具次数相加；用于流式多帧/转换桥汇聚）
func (u *Usage) MergeToolCalls(other map[string]int) {
	if u == nil || len(other) == 0 {
		return
	}
	for tool, count := range other {
		u.AddToolCalls(tool, count)
	}
}

// TotalInputTokens 返回「含缓存的总输入 token」：口径未包含缓存（Claude）时补加缓存读/写，
// 口径已包含（OpenAI/Gemini）时原样返回。bil_usage_logs.input_tokens 统一按此口径入库，
// 保证跨渠道 SUM 聚合语义一致（cache_read/cache_creation 列为其子集明细）。
func (u *Usage) TotalInputTokens() int {
	if u == nil {
		return 0
	}
	total := u.PromptTokens
	if !u.CacheIncludedInPrompt && u.PromptTokensDetails != nil {
		total += u.PromptTokensDetails.CachedTokens + u.PromptTokensDetails.CachedCreationTokens
	}
	return total
}

// ApplyPromptCacheHitFallback DeepSeek 兼容回填：上游未报 prompt_tokens_details.cached_tokens
// 但在 usage 顶层报了 prompt_cache_hit_tokens（DeepSeek 旧版/部分部署）时，以 hit 值回填
// 缓存读桶。官方口径 hit + miss = prompt_tokens（子集法），与 cached_tokens 同语义，
// 不影响 CacheIncludedInPrompt 判断。官方字段已存在时不覆盖（双报防御）。
func ApplyPromptCacheHitFallback(usage *Usage, hitTokens int) {
	if usage == nil || hitTokens <= 0 {
		return
	}
	if usage.PromptTokensDetails != nil && usage.PromptTokensDetails.CachedTokens > 0 {
		return
	}
	if usage.PromptTokensDetails == nil {
		usage.PromptTokensDetails = &TokenDetails{}
	}
	usage.PromptTokensDetails.CachedTokens = hitTokens
}

// DtoTokenDetailsToCommon 将 dto.TokenDetails 转换为 common.TokenDetails。
// 转换后执行 OpenAI TTL 细分归一（NormalizeCacheWriteTTL）：OpenAI 系上游的
// 30m/12h 写入落到 5m/1h 双桶，计费侧无需感知供应商差异
func DtoTokenDetailsToCommon(d *dto.TokenDetails) *TokenDetails {
	if d == nil {
		return nil
	}
	td := &TokenDetails{
		CachedTokens:             d.CachedTokens,
		CachedTokensDetails:      (*CachedTokenDetails)(d.CachedTokensDetails),
		CachedCreationTokens:     d.CachedCreationTokens,
		CachedCreation5mTokens:   d.CachedCreation5mTokens,
		CachedCreation1hTokens:   d.CachedCreation1hTokens,
		CacheWriteTokens:         d.CacheWriteTokens,
		CacheWriteTokensDetails:  (*CacheWriteTokensDetail)(d.CacheWriteTokensDetails),
		AudioTokens:              d.AudioTokens,
		TextTokens:               d.TextTokens,
		ImageTokens:              d.ImageTokens,
		ReasoningTokens:          d.ReasoningTokens,
		AcceptedPredictionTokens: d.AcceptedPredictionTokens,
		RejectedPredictionTokens: d.RejectedPredictionTokens,
	}
	td.NormalizeCacheWriteTTL()
	return td
}

// CommonTokenDetailsToDto 将 common.TokenDetails 转换为 dto.TokenDetails
// （common 侧已是归一后形态，直接映射不再归一）
func CommonTokenDetailsToDto(c *TokenDetails) *dto.TokenDetails {
	if c == nil {
		return nil
	}
	return &dto.TokenDetails{
		CachedTokens:             c.CachedTokens,
		CachedTokensDetails:      (*dto.CachedTokenDetails)(c.CachedTokensDetails),
		CachedCreationTokens:     c.CachedCreationTokens,
		CachedCreation5mTokens:   c.CachedCreation5mTokens,
		CachedCreation1hTokens:   c.CachedCreation1hTokens,
		CacheWriteTokens:         c.CacheWriteTokens,
		CacheWriteTokensDetails:  (*dto.CacheWriteTokensDetail)(c.CacheWriteTokensDetails),
		AudioTokens:              c.AudioTokens,
		TextTokens:               c.TextTokens,
		ImageTokens:              c.ImageTokens,
		ReasoningTokens:          c.ReasoningTokens,
		AcceptedPredictionTokens: c.AcceptedPredictionTokens,
		RejectedPredictionTokens: c.RejectedPredictionTokens,
	}
}
