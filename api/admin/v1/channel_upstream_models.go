package v1

import "github.com/gogf/gf/v2/frame/g"

// ChannelUpstreamModelsReq 拉取渠道上游可用模型列表请求。
// 只读探测：用渠道自身的 base_url + 有效 Key 请求上游的模型列表接口，
// 供管理后台「添加模型能力」时挑选，不写入任何状态。
type ChannelUpstreamModelsReq struct {
	g.Meta    `path:"/channels/{channel_id}/upstream_models" method:"get" mime:"json" tags:"管理后台-渠道" summary:"获取上游可用模型列表"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	// KeyID 指定按哪个 Key 拉取（多 Key 渠道各分组可见模型不同）；0=对全部 active Key
	// 各拉一次并按 Key 分组返回（priority DESC, id ASC），单 Key 失败不影响其他 Key
	KeyID int64 `json:"key_id" d:"0" dc:"指定渠道 Key；0=全部 active Key 各拉一次"`
}

// ChannelUpstreamModelsRes 上游模型列表响应。
// 单 Key 请求时填充顶层 List/Protocol 兼容字段；多 Key 遍历时按 Key 分组返回 Groups
// （顶层 List 取首个成功组，供未适配分组的前端兜底展示）。
type ChannelUpstreamModelsRes struct {
	List      []UpstreamModelItem  `json:"list"`
	Total     int                  `json:"total"`
	Protocol  string               `json:"protocol" dc:"实际使用的列表协议：openai/claude/gemini"`
	ElapsedMs int64                `json:"elapsed_ms" dc:"上游响应耗时（毫秒）"`
	Groups    []UpstreamModelGroup `json:"groups" dc:"按 Key 分组的结果（多 Key 遍历时返回；失败组 List 为空、Error 给原因）"`
}

// UpstreamModelGroup 单个 Key 的拉取结果
type UpstreamModelGroup struct {
	KeyID     int64               `json:"key_id"`
	KeyName   string              `json:"key_name"`
	List      []UpstreamModelItem `json:"list"`
	Protocol  string              `json:"protocol"`
	Error     string              `json:"error,omitempty" dc:"该 Key 拉取失败的原因（空=成功）"`
	ElapsedMs int64               `json:"elapsed_ms"`
}

// UpstreamModelItem 上游模型条目
type UpstreamModelItem struct {
	ID      string `json:"id" dc:"上游模型 ID（可直接作为映射来源名）"`
	OwnedBy string `json:"owned_by,omitempty" dc:"归属方，部分供应商返回"`
}
