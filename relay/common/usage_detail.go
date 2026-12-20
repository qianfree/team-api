package common

import "encoding/json"

// usage_detail JSONB 文档版本
const UsageDetailVersion = 1

// NormalizedUsageJSON 归一层的可序列化形态（common.Usage 中 json:"-" 的
// 口径标志/工具计数/Facts 一并透出，对账重算需要完整上下文）
type NormalizedUsageJSON struct {
	PromptTokens           int               `json:"prompt_tokens"`
	CompletionTokens       int               `json:"completion_tokens"`
	TotalTokens            int               `json:"total_tokens"`
	CacheIncludedInPrompt  bool              `json:"cache_included_in_prompt"`
	CacheCreationTokens    int               `json:"cache_creation_tokens,omitempty"`
	PromptTokensDetails    *TokenDetails     `json:"prompt_tokens_details,omitempty"`
	CompletionTokenDetails *TokenDetails     `json:"completion_token_details,omitempty"`
	Tools                  map[string]int    `json:"tools,omitempty"`
	Facts                  map[string]float64 `json:"facts,omitempty"`
}

// UsageDetailDoc bil_usage_logs.usage_detail JSONB 的三明治文档：
//
//	{v, semantic, source, estimated, normalized(归一层), snapshot(方言快照), raw(原文)}
//
// 三层分工（见《用量JSON字段改造开发计划》）：
//   - normalized：现行计费引擎消费的归一口径（含缓存总输入 + 双桶 TTL + 模态），查询展示
//   - snapshot：上游原生方言快照（第一阶段对账双轨的真相源，canonical 重解码用）
//   - raw：上游 usage JSON 原样（截断保护），兜住方言 DTO 未定义的字段
type UsageDetailDoc struct {
	V         int                  `json:"v"`
	Semantic  string               `json:"semantic,omitempty"`
	Source    string               `json:"source,omitempty"`
	Estimated bool                 `json:"estimated,omitempty"`
	Normalized *NormalizedUsageJSON `json:"normalized,omitempty"`
	// Snapshot 方言快照序列化（DialectSnapshot 去 Raw 后的 JSON，raw 独立放顶层键）
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
	// Raw 上游 usage 原文（快照层截断保护后的同一份数据）
	Raw json.RawMessage `json:"raw,omitempty"`
}

// BuildUsageDetailDoc 从归一 Usage + 方言侧车组装三明治文档。
// 无快照且归一层全零时返回 nil（不产生空文档占用存储）。
func BuildUsageDetailDoc(u *Usage) *UsageDetailDoc {
	if u == nil {
		return nil
	}
	doc := &UsageDetailDoc{
		V: UsageDetailVersion,
		Normalized: &NormalizedUsageJSON{
			PromptTokens:           u.PromptTokens,
			CompletionTokens:       u.CompletionTokens,
			TotalTokens:            u.TotalTokens,
			CacheIncludedInPrompt:  u.CacheIncludedInPrompt,
			CacheCreationTokens:    u.CacheCreationTokens,
			PromptTokensDetails:    u.PromptTokensDetails,
			CompletionTokenDetails: u.CompletionTokenDetails,
			Tools:                  u.ToolCalls,
			Facts:                  u.Facts,
		},
	}
	if u.Dialect != nil {
		doc.Semantic = u.Dialect.Semantic
		doc.Source = u.Dialect.Source
		doc.Estimated = u.Dialect.Estimated
		// 快照序列化时剔除 Raw（独立放顶层 raw 键，避免两层重复存储）
		snap := u.Dialect.Clone()
		if snap != nil {
			snap.Raw = nil
			if data, err := json.Marshal(snap); err == nil {
				doc.Snapshot = data
			}
			if len(u.Dialect.Raw) > 0 {
				doc.Raw = append(json.RawMessage{}, u.Dialect.Raw...)
			}
		}
	}
	if doc.Semantic == "" && doc.Normalized.PromptTokens == 0 &&
		doc.Normalized.CompletionTokens == 0 && doc.Normalized.TotalTokens == 0 &&
		doc.Normalized.PromptTokensDetails == nil && len(doc.Normalized.Tools) == 0 &&
		len(doc.Normalized.Facts) == 0 {
		return nil
	}
	return doc
}

// ParseUsageDetailNormalized 从落库的 usage_detail JSONB 值中提取归一层
// （租户端详情接口专用：snapshot/raw 含上游原生报文与平台侧信息，与
// billing_snapshot 同原则禁止下发租户，仅透出归一后的用量明细）。
// 输入可为 string / []byte / nil，解析失败返回 nil
func ParseUsageDetailNormalized(raw any) *NormalizedUsageJSON {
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
	return doc.Normalized
}
