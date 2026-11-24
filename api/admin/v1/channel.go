package v1

import "github.com/gogf/gf/v2/frame/g"

// ChannelListReq 渠道列表请求
type ChannelListReq struct {
	g.Meta   `path:"/channels" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道列表"`
	Page     int    `json:"page" d:"1" v:"min:1" dc:"页码"`
	PageSize int    `json:"page_size" d:"20" v:"min:1|max:100" dc:"每页数量"`
	Type     int    `json:"type" dc:"供应商类型筛选"`
	Status   string `json:"status" dc:"状态筛选：active/disabled/testing"`
	Search   string `json:"search" dc:"搜索关键词（渠道名称/备注）"`
	ID       int64  `json:"id" dc:"按渠道 ID 精确筛选"`
	Model    string `json:"model" dc:"按支持的模型名筛选（模糊匹配平台模型名/上游模型名）"`
	BaseURL  string `json:"base_url" dc:"按 API 地址筛选（模糊匹配）"`
}

// ChannelListRes 渠道列表响应
type ChannelListRes struct {
	List     []ChannelItem `json:"list"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

// ChannelItem 渠道信息
type ChannelItem struct {
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	Type            int      `json:"type"`
	TypeName        string   `json:"type_name"`
	BaseURL         string   `json:"base_url"`
	BaseURLType     string   `json:"base_url_type"` // base_url 填写形态：空=自动 root=站点根 versioned=已含版本前缀
	Status          string   `json:"status"`
	Priority        int      `json:"priority"`
	Weight          int      `json:"weight"`
	MaxConcurrency  int      `json:"max_concurrency"`
	Tier            string   `json:"tier"`
	StrictCapacity  bool     `json:"strict_capacity"`
	TestModel       string   `json:"test_model"`
	Remark          string   `json:"remark"`
	UseProxy        bool     `json:"use_proxy"`
	PluginKey       string   `json:"plugin_key,omitempty"` // 绑定的 JS 插件标识（仅 type=43 渠道）
	CreatedAt       string   `json:"created_at"`
	HealthScore     *float64 `json:"health_score"`
	BreakerState    int      `json:"breaker_state"`  // 调度熔断状态：0=正常 1=熔断中 2=半开探活
	BreakerModels   int      `json:"breaker_models"` // 处于熔断/半开的模型数量（渠道×模型级汇总）
	WorstModel      string   `json:"worst_model"`    // 健康度最低的模型名（空=渠道不在调度目录）
	KeyCount        int      `json:"key_count"`      // 渠道 Key 数量（多 Key 分组凭证）
	WorstModelScore float64  `json:"worst_model_score"`
}

// ChannelOptionsReq 渠道选项列表请求（下拉选择专用，不分页）
type ChannelOptionsReq struct {
	g.Meta `path:"/channels/options" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道选项列表（不分页）"`
}

// ChannelOptionsRes 渠道选项列表响应
type ChannelOptionsRes struct {
	List []ChannelOptionItem `json:"list"`
}

// ChannelOptionItem 渠道选项项（精简字段）
type ChannelOptionItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Type   int    `json:"type"`
	Status string `json:"status"`
}

// ChannelKeyInput 创建渠道时的 Key 入参（多 Key）
type ChannelKeyInput struct {
	Name       string `json:"name" dc:"Key 别名（建议填分组语义：官方 / 逆向 / 稳定F5），留空自动编号"`
	ApiKey     string `json:"api_key" v:"required#请输入 API Key" dc:"API Key 原值"`
	Priority   int    `json:"priority" d:"0" dc:"选取优先级：大者优先；相同则按创建顺序"`
	SourceKind string `json:"source_kind" d:"unknown" v:"in:official,reverse,unknown" dc:"来源标记（仅展示与筛选，不参与调度）"`
}

// ChannelCreateReq 创建渠道请求
type ChannelCreateReq struct {
	g.Meta                  `path:"/channels" method:"post" mime:"json" tags:"管理后台-渠道" summary:"创建渠道"`
	Name                    string            `json:"name" v:"required|length:1,100#请输入渠道名|渠道名长度1-100" dc:"渠道名称"`
	Type                    int               `json:"type" v:"required|min:1#请选择供应商类型" dc:"供应商类型"`
	BaseURL                 string            `json:"base_url" dc:"API 基础地址（留空使用供应商默认地址）"`
	BaseURLType             string            `json:"base_url_type" v:"in:,root,versioned" dc:"base_url 填写形态：留空=自动（以供应商已知版本段结尾时自动剥离）、root=域名站点根、versioned=已含版本前缀（如 /v1、/v1beta）"`
	ApiKey                  string            `json:"api_key" dc:"API Key（单 Key 快捷入参，与 keys 二选一）"`
	Keys                    []ChannelKeyInput `json:"keys" dc:"多 Key 入参（与 api_key 二选一，优先使用；每个 Key 可通过 Key 管理绑定模型子集）"`
	Priority                int               `json:"priority" d:"0" dc:"优先级"`
	Weight                  int               `json:"weight" d:"100" v:"between:0,100" dc:"权重"`
	MaxConcurrency          int               `json:"max_concurrency" d:"100" v:"min:0" dc:"最大并发请求数（0=按上游 429 水位自动估算）"`
	Tier                    string            `json:"tier" d:"primary" v:"in:primary,secondary,reserve" dc:"调度层级：primary=首选 secondary=备用 reserve=保底"`
	StrictCapacity          bool              `json:"strict_capacity" d:"false" dc:"严格容量：Redis 故障时实例级保守限额（fail-closed），用于高成本渠道"`
	TestModel               string            `json:"test_model" dc:"测试模型名"`
	Remark                  string            `json:"remark" dc:"备注"`
	UseProxy                bool              `json:"use_proxy" d:"false" dc:"启用代理"`
	WebSearchToGoogleSearch bool              `json:"web_search_to_google_search" d:"false" dc:"web_search→googleSearch 映射（Gemini 渠道，搜索按次另行计价）"`
	PluginKey               string            `json:"plugin_key" dc:"绑定的 JS 插件标识（type=43 JS 任务插件渠道必填，其余类型忽略）"`
}

// ChannelCreateRes 创建渠道响应
type ChannelCreateRes struct {
	ID int64 `json:"id"`
}

// ChannelUpdateReq 更新渠道请求
type ChannelUpdateReq struct {
	g.Meta                  `path:"/channels/{id}" method:"put" mime:"json" tags:"管理后台-渠道" summary:"更新渠道"`
	ID                      int64   `json:"id" in:"path" v:"required" dc:"渠道ID"`
	Name                    string  `json:"name" dc:"渠道名称"`
	Type                    *int    `json:"type" v:"min:1#请选择供应商类型" dc:"供应商类型（留空不修改）"`
	BaseURL                 string  `json:"base_url" dc:"API 基础地址（留空不更新；切换类型且旧地址为该类型默认值时自动跟随新类型默认地址）"`
	BaseURLType             *string `json:"base_url_type" v:"in:,root,versioned" dc:"base_url 填写形态：留空不更新，传空串=恢复自动；root=域名站点根、versioned=已含版本前缀（如 /v1、/v1beta）"`
	ApiKey                  *string `json:"api_key" dc:"更新 API Key（留空不更新）"`
	Priority                *int    `json:"priority" dc:"优先级（留空不更新）"`
	Weight                  *int    `json:"weight" dc:"权重（留空不更新）"`
	MaxConcurrency          *int    `json:"max_concurrency" v:"min:0" dc:"最大并发请求数（0=按上游 429 水位自动估算，留空不更新）"`
	TestModel               string  `json:"test_model" dc:"测试模型名"`
	Remark                  string  `json:"remark" dc:"备注"`
	Status                  string  `json:"status" v:"in:active,disabled,testing" dc:"状态"`
	Tier                    string  `json:"tier" v:"in:primary,secondary,reserve" dc:"调度层级（留空不更新）"`
	StrictCapacity          *bool   `json:"strict_capacity" dc:"严格容量（fail-closed）"`
	UseProxy                *bool   `json:"use_proxy" dc:"启用代理"`
	WebSearchToGoogleSearch *bool   `json:"web_search_to_google_search" dc:"web_search→googleSearch 映射（Gemini 渠道，留空不更新）"`
	DebugLogEnabled         *bool   `json:"debug_log_enabled" dc:"启用渠道调试日志（记录四段完整报文，排障用，用完及时关闭）"`
	DebugLogTenantID        *int64  `json:"debug_log_tenant_id" dc:"调试目标租户ID过滤（0=不限）"`
	DebugLogUserID          *int64  `json:"debug_log_user_id" dc:"调试目标成员ID过滤（0=不限）"`
	DebugLogApiKeyID        *int64  `json:"debug_log_api_key_id" dc:"调试目标密钥ID过滤（0=不限）"`
	PluginKey               *string `json:"plugin_key" dc:"绑定的 JS 插件标识（仅 type=43 渠道有效；传空串=清除绑定，留空不更新；JS 渠道不允许清空，需随类型切换一起改）"`
}

// ChannelDeleteReq 删除渠道请求
type ChannelDeleteReq struct {
	g.Meta `path:"/channels/{id}" method:"delete" mime:"json" tags:"管理后台-渠道" summary:"删除渠道"`
	ID     int64 `json:"id" in:"path" v:"required" dc:"渠道ID"`
}

// ChannelDetailReq 渠道详情请求
type ChannelDetailReq struct {
	g.Meta `path:"/channels/{id}" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道详情"`
	ID     int64 `json:"id" in:"path" v:"required" dc:"渠道ID"`
}

// ChannelDetailRes 渠道详情响应
type ChannelDetailRes struct {
	ID                      int64    `json:"id"`
	Name                    string   `json:"name"`
	Type                    int      `json:"type"`
	TypeName                string   `json:"type_name"`
	BaseURL                 string   `json:"base_url"`
	BaseURLType             string   `json:"base_url_type"` // base_url 填写形态：空=自动 root=站点根 versioned=已含版本前缀
	Status                  string   `json:"status"`
	Priority                int      `json:"priority"`
	Weight                  int      `json:"weight"`
	MaxConcurrency          int      `json:"max_concurrency"`
	Tier                    string   `json:"tier"`
	StrictCapacity          bool     `json:"strict_capacity"`
	TestModel               string   `json:"test_model"`
	Remark                  string   `json:"remark"`
	UseProxy                bool     `json:"use_proxy"`
	PluginKey               string   `json:"plugin_key,omitempty"` // 绑定的 JS 插件标识（仅 type=43 渠道）
	WebSearchToGoogleSearch bool     `json:"web_search_to_google_search"`
	DebugLogEnabled         bool     `json:"debug_log_enabled"`
	DebugLogTenantID        int64    `json:"debug_log_tenant_id"`
	DebugLogUserID          int64    `json:"debug_log_user_id"`
	DebugLogApiKeyID        int64    `json:"debug_log_api_key_id"`
	CreatedAt               string   `json:"created_at"`
	UpdatedAt               string   `json:"updated_at"`
	HealthScore             *float64 `json:"health_score"`
	BreakerState            int      `json:"breaker_state"`  // 调度熔断状态：0=正常 1=熔断中 2=半开探活
	BreakerModels           int      `json:"breaker_models"` // 处于熔断/半开的模型数量（渠道×模型级汇总）
	WorstModel              string   `json:"worst_model"`    // 健康度最低的模型名（空=渠道不在调度目录）
	WorstModelScore         float64  `json:"worst_model_score"`
	KeyType                 string   `json:"key_type"`
	KeyStatus               string   `json:"key_status"`
	KeyName                 string   `json:"key_name"`
	// KeyCooldownRemaining 凭证冷却剩余秒数（0=未冷却）。冷却期内该 Key 会被调度器
	// 整段跳过且不发起上游请求，渠道全部 Key 冷却即整体不可用——必须可见，否则
	// 表现为"健康分正常、探测也正常，但就是无可用渠道"。
	KeyCooldownRemaining int    `json:"key_cooldown_remaining"`
	TokenExpiresAt       string `json:"token_expires_at"`
	// Keys 渠道全部 Key（多 Key；顺序 = 调度选取顺序 priority DESC, id ASC）。
	// 兼容期保留上方单 Key 字段（取第一个 Key），前端切换到 Keys 后移除。
	Keys []ChannelKeyItem `json:"keys"`
}

// ChannelKeyCreateReq 添加渠道 Key 请求
type ChannelKeyCreateReq struct {
	g.Meta     `path:"/channels/{channel_id}/keys" method:"post" mime:"json" tags:"管理后台-渠道" summary:"添加渠道 Key"`
	ChannelID  int64  `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	Name       string `json:"name" dc:"Key 别名（建议填分组语义：官方 / 逆向 / 稳定F5），留空自动编号"`
	ApiKey     string `json:"api_key" v:"required#请输入 API Key" dc:"API Key 原值"`
	Priority   int    `json:"priority" d:"0" dc:"选取优先级：大者优先；相同则按创建顺序"`
	SourceKind string `json:"source_kind" d:"unknown" v:"in:official,reverse,unknown" dc:"来源标记（仅展示，不参与调度）"`
}

// ChannelKeyDeleteReq 删除渠道 Key 请求
type ChannelKeyDeleteReq struct {
	g.Meta    `path:"/channels/{channel_id}/keys/{key_id}" method:"delete" mime:"json" tags:"管理后台-渠道" summary:"删除渠道 Key"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID     int64 `json:"key_id" in:"path" v:"required" dc:"Key ID"`
}

// ChannelKeyDeleteRes 删除渠道 Key 响应
type ChannelKeyDeleteRes struct{}

// ChannelKeyCreateRes 添加渠道 Key 响应
type ChannelKeyCreateRes struct {
	ID int64 `json:"id"`
}

// ChannelKeyUpdateReq 更新渠道 Key 请求（改名 / 启停 / 调优先级 / 轮换密钥 / 重置冷却）
type ChannelKeyUpdateReq struct {
	g.Meta        `path:"/channels/{channel_id}/keys/{key_id}" method:"put" mime:"json" tags:"管理后台-渠道" summary:"更新渠道 Key"`
	ChannelID     int64   `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID         int64   `json:"key_id" in:"path" v:"required" dc:"Key ID"`
	Name          *string `json:"name" dc:"Key 别名（留空不更新）"`
	Status        *string `json:"status" v:"in:active,disabled" dc:"状态（留空不更新）"`
	Priority      *int    `json:"priority" dc:"选取优先级（留空不更新）"`
	SourceKind    *string `json:"source_kind" v:"in:official,reverse,unknown" dc:"来源标记（留空不更新）"`
	ApiKey        *string `json:"api_key" dc:"轮换密钥原值（留空不更新；轮换后自动清除该 Key 冷却）"`
	ResetCooldown bool    `json:"reset_cooldown" d:"false" dc:"重置该 Key 的凭证冷却"`
}

// ChannelKeyUpdateRes 更新渠道 Key 响应
type ChannelKeyUpdateRes struct{}

// ChannelKeyModelsItem Key 的模型范围行（一行 = 该 Key 可服务的一个平台模型）
type ChannelKeyModelsItem struct {
	ID            int64  `json:"id"`
	ModelName     string `json:"model_name" dc:"平台模型名；空串=拉取到但未映射的占位行（不参与调度）"`
	UpstreamModel string `json:"upstream_model" dc:"按 Key 覆盖上游模型名（同一平台模型在不同分组的上游名可能不同）；空=沿用 chn_abilities.upstream_model"`
	Enabled       bool   `json:"enabled" d:"true" dc:"该 Key 是否服务该模型"`
}

// ChannelKeyModelsSetReq 设置某 Key 的模型范围（整表替换该 Key 的已映射行）
type ChannelKeyModelsSetReq struct {
	g.Meta    `path:"/channels/{channel_id}/keys/{key_id}/models" method:"put" mime:"json" tags:"管理后台-渠道" summary:"设置 Key 模型范围"`
	ChannelID int64                  `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID     int64                  `json:"key_id" in:"path" v:"required" dc:"Key ID"`
	Models    []ChannelKeyModelsItem `json:"models" dc:"已映射行列表；空数组=清空该 Key 的全部绑定（变为通配，服务渠道全部模型）。未映射占位行不受影响"`
}

// ChannelKeyModelsSetRes 设置 Key 模型范围响应
type ChannelKeyModelsSetRes struct {
	// NoKeyModels 设置后渠道上「无任何 Key 服务」的模型（abilities 有、但所有 Key 都
	// 有显式绑定且不含它）——警告不阻止（允许预留未拉取的新模型），后台标黄展示
	NoKeyModels []string `json:"no_key_models"`
}

// ChannelKeyModelsGetReq 获取某 Key 的模型范围
type ChannelKeyModelsGetReq struct {
	g.Meta    `path:"/channels/{channel_id}/keys/{key_id}/models" method:"get" mime:"json" tags:"管理后台-渠道" summary:"获取 Key 模型范围"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID     int64 `json:"key_id" in:"path" v:"required" dc:"Key ID"`
}

// ChannelKeyModelsGetRes 获取 Key 模型范围响应
type ChannelKeyModelsGetRes struct {
	List     []ChannelKeyModelsItem `json:"list"`
	Wildcard bool                   `json:"wildcard"` // true=该 Key 无任何已映射行（通配，服务渠道全部模型）
}

// ChannelKeyModelDeleteReq 删除 Key 的单条模型绑定
type ChannelKeyModelDeleteReq struct {
	g.Meta    `path:"/channels/{channel_id}/keys/{key_id}/models/{model_id}" method:"delete" mime:"json" tags:"管理后台-渠道" summary:"删除 Key 模型绑定"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID     int64 `json:"key_id" in:"path" v:"required" dc:"Key ID"`
	ModelID   int64 `json:"model_id" in:"path" v:"required" dc:"key_models 行 ID"`
}

// ChannelKeyModelDeleteRes 删除 Key 模型绑定响应
type ChannelKeyModelDeleteRes struct{}

// ChannelModelMergeItem 单个模型名的归并项
type ChannelModelMergeItem struct {
	FromModel string `json:"from_model" v:"required#请输入归并前的模型名" dc:"原平台模型名（通常是带日期/版本后缀的上游原名）"`
	ToModel   string `json:"to_model" v:"required#请输入归并后的模型名" dc:"目标平台模型名（归一化后的标准名）"`
}

// ChannelModelMergeReq 归并渠道模型名（别名归一）
//
// 语义：把 FromModel 归并到 ToModel——
//  1. 该 Key（或全部 Key）的 key_models 绑定改指向 ToModel，原上游名降级为 upstream_model 保留；
//     绑定原本没有 upstream_model 时补成 FromModel，保证归并后仍能打到原来的上游模型。
//  2. abilities 里 ToModel 不存在时，继承 FromModel 的定价/上架/协议开关创建。
//  3. FromModel 不再被任何 Key 引用时，从 abilities 删除。
//
// 全过程单事务，避免「abilities 已改名、key_models 未改」导致子集校验失败、模型短暂不可用。
type ChannelModelMergeReq struct {
	g.Meta    `path:"/channels/{channel_id}/models/merge" method:"post" mime:"json" tags:"管理后台-渠道" summary:"归并渠道模型名"`
	ChannelID int64                   `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	KeyID     int64                   `json:"key_id" d:"0" dc:"仅归并指定 Key 的绑定；0=全部 Key"`
	Items     []ChannelModelMergeItem `json:"items" v:"required|min-length:1#请选择要归并的模型" dc:"归并项"`
}

// ChannelModelMergeItemResult 单项归并结果
type ChannelModelMergeItemResult struct {
	FromModel    string `json:"from_model"`
	ToModel      string `json:"to_model"`
	MovedKeys    int    `json:"moved_keys"`      // 改指向的绑定数
	MergedDup    int    `json:"merged_dup"`      // 与同 Key 已有目标绑定重复而被合并的数量
	AliasRemoved bool   `json:"alias_removed"`   // FromModel 已无引用并从 abilities 删除
	Error        string `json:"error,omitempty"` // 单项失败原因（其余项继续）
}

// ChannelModelMergeRes 归并渠道模型名响应
type ChannelModelMergeRes struct {
	Results []ChannelModelMergeItemResult `json:"results"`
	// NoKeyModels 归并后「abilities 有、但没有任何 Key 服务」的模型（前端据此标红）
	NoKeyModels []string `json:"no_key_models"`
}

// ProtocolEndpointItem 单个协议端点的配置（二期 P2）
//
// Mode/Auth 的取值与 relay/common.ValidateProtocolSettings 的校验口径一致；
// 这里显式声明而不是复用 relay 层类型，是为了让 api 层不依赖 relay 包。
type ProtocolEndpointItem struct {
	Mode  string `json:"mode" v:"in:,default,path,url" dc:"default=官方默认路径；path=相对渠道域名的路径；url=完整地址"`
	Value string `json:"value" dc:"path/url 模式下必填；支持 {model}/{method} 模板，gemini 必须含 {model}"`
	Auth  string `json:"auth" v:"in:,inherit,bearer,x-api-key,x-goog-api-key" dc:"鉴权方式：inherit/空=沿用渠道类型默认"`
}

// ChannelModelProtocolItem 单个模型的协议配置（二期 P2）
type ChannelModelProtocolItem struct {
	ModelName        string   `json:"model_name" v:"required#请指定模型" dc:"平台模型名（必须在渠道模型目录里）"`
	UpstreamProtocol string   `json:"upstream_protocol" dc:"主协议（转换目标）：空=继承渠道 default_protocol；openai_chat/claude_messages/gemini/responses"`
	NativeProtocols  []string `json:"native_protocols" dc:"可原生直连的协议集合：入站协议命中且端点已配则同协议直连，否则转主协议"`
}

// ChannelModelProtocolsSetReq 设置模型的协议配置（按模型逐条覆盖，不影响定价/上架/绑定）
//
// 独立于 PUT /abilities：那张表是整表替换语义（含定价与上架），多一个协议字段就会被
// 「某个不知道协议字段的老调用方」顺手清零。逐条覆盖把影响面限制在被改的那几个模型上。
type ChannelModelProtocolsSetReq struct {
	g.Meta     `path:"/channels/{channel_id}/model_protocols" method:"put" mime:"json" tags:"管理后台-渠道" summary:"设置模型协议配置"`
	ChannelID  int64                      `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	ModelItems []ChannelModelProtocolItem `json:"items" v:"required|min-length:1#请选择要设置的模型" dc:"逐模型的协议配置"`
}

type ChannelModelProtocolsSetRes struct {
	Updated int `json:"updated"`
	// Warnings 保存成功但会让部分能力静默失效的组合（如勾了 messages 原生但未配该端点）
	Warnings []string `json:"warnings"`
}

// ChannelProtocolsGetReq 读取渠道的模型级协议配置
//
// 单独成一个接口而不是塞进渠道详情：settings 的写入是「读旧值→合并→回写」，
// 多个写入口各自读旧值会互相覆盖，协议配置单独全量替换最安全。
type ChannelProtocolsGetReq struct {
	g.Meta    `path:"/channels/{channel_id}/protocols" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道协议端点配置"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
}

type ChannelProtocolsGetRes struct {
	// DefaultProtocol 渠道默认主协议（空=未启用新裁决链）
	DefaultProtocol string `json:"default_protocol"`
	// ProtocolEndpoints 已配置的协议端点（key 为 openai_chat/claude_messages/gemini/responses/embeddings）
	ProtocolEndpoints map[string]ProtocolEndpointItem `json:"protocol_endpoints"`
	// Allowed 该渠道类型是否允许配置协议端点（全部类型均允许；保留字段兼容前端）
	Allowed bool `json:"allowed"`
	// DefaultProtocolAllowed 该渠道类型是否允许配置渠道默认主协议
	//（白名单：OpenAI 兼容 / New API / Sub2API）。false 时前端应禁用「默认协议」下拉，
	// 但端点仍可编辑——准入按字段分层
	DefaultProtocolAllowed bool `json:"default_protocol_allowed"`
}

// ChannelProtocolsSetReq 全量替换渠道的模型级协议配置
//
// 语义是「替换」而不是「合并」：未列出的协议视为未配置。这样前端能表达「删掉 messages 端点」，
// 也不会因为漏传某个 key 而留下半截配置。
type ChannelProtocolsSetReq struct {
	g.Meta            `path:"/channels/{channel_id}/protocols" method:"put" mime:"json" tags:"管理后台-渠道" summary:"设置渠道协议端点"`
	ChannelID         int64                           `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	DefaultProtocol   string                          `json:"default_protocol" dc:"渠道默认主协议；空=未启用新裁决链（走存量逻辑）"`
	ProtocolEndpoints map[string]ProtocolEndpointItem `json:"protocol_endpoints" dc:"协议端点全量配置"`
}

type ChannelProtocolsSetRes struct {
	// Warnings 不会阻止保存、但会让部分能力静默失效的配置组合（如模型勾了 messages 原生但未配 messages 端点）
	Warnings []string `json:"warnings"`
}

// ChannelEndpointProbeReq 按协议端点逐个探测（复用 L2 探测逻辑，不写熔断/健康）
type ChannelEndpointProbeReq struct {
	g.Meta    `path:"/channels/{channel_id}/endpoint_probe" method:"post" mime:"json" tags:"管理后台-渠道" summary:"按协议端点探测"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	// Protocols 只探测这些协议（端点面板的行内「测试」）；空=探测全部已配置端点
	Protocols []string `json:"protocols" dc:"限定探测的协议 key；空=全部"`
}

// ChannelEndpointProbeItem 单协议探测结果
type ChannelEndpointProbeItem struct {
	Protocol string `json:"protocol"`
	Success  bool   `json:"success"`
	Error    string `json:"error,omitempty"`
}

type ChannelEndpointProbeRes struct {
	Results []ChannelEndpointProbeItem `json:"results"`
	// Message 无法探测时的原因（未配置端点 / 未设置测试模型 / 取不到可用 Key）
	Message string `json:"message,omitempty"`
}

// ChannelProbeModelsReq 创建渠道前探测上游模型列表（不落库）
//
// 创建向导第 3 步用：渠道还没创建、Key 还没有 ID，无法走 /channels/{id}/upstream_models，
// 这里直接用「类型 + 域名 + 明文 Key」探测，让运营在建渠道之前就能看到每个分组有哪些模型。
type ChannelProbeModelsReq struct {
	g.Meta  `path:"/channels/probe_models" method:"post" mime:"json" tags:"管理后台-渠道" summary:"创建前探测上游模型列表"`
	Type    int    `json:"type" v:"required|min:1#请选择供应商类型" dc:"供应商类型"`
	BaseURL string `json:"base_url" dc:"API 基础地址；留空使用供应商默认地址"`
	ApiKey  string `json:"api_key" v:"required#请输入 API Key" dc:"API Key 原值（仅本次探测使用，不落库）"`
	// UseProxy 是否经系统代理（sys_options channel_proxy_url）发起探测。
	// 渠道尚不存在、读不到其 settings.use_proxy，须由向导显式传入——否则国内环境访问
	// 官方域名（OpenAI / Anthropic / Gemini）直连不通，创建前探测必然失败。
	UseProxy bool `json:"use_proxy" d:"false" dc:"经系统代理探测（与向导的「启用代理」开关保持一致）"`
}

// ChannelProbeModelsRes 探测结果
//
// 失败通过 Error 字段返回而不是 HTTP 错误：批量探测时前端要按 Key 逐组展示失败原因，
// 抛业务错误会被 axios 拦截器统一弹 toast，反而盖掉其他组的成功结果。
type ChannelProbeModelsRes struct {
	List      []UpstreamModelItem `json:"list"`
	Total     int                 `json:"total"`
	Protocol  string              `json:"protocol"`
	ElapsedMs int64               `json:"elapsed_ms"`
	Error     string              `json:"error,omitempty" dc:"失败原因（空=成功）"`
}

// ChannelAbilityBatchReq 批量设置渠道模型能力
type ChannelAbilityBatchReq struct {
	g.Meta    `path:"/channels/{channel_id}/abilities" method:"put" mime:"json" tags:"管理后台-渠道" summary:"设置渠道模型能力"`
	ChannelID int64         `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
	Abilities []AbilityItem `json:"abilities" dc:"能力列表"`
	// MergeMode 合并模式（模型拉取后导入用）：upsert 不删除缺席行，已有行保留
	// cost_ratio / enabled / 协议标记，仅在传入 upstream_model 非空时更新映射名；
	// false=全量替换（管理后台手动编辑，删除即移除，缺席模型连带清理 key_models 绑定）
	MergeMode bool `json:"merge_mode" d:"false" dc:"合并导入模式：upsert 保留已有定价/上架状态"`
	// KeyID 来源渠道 Key（导入双写用）：>0 时把这批模型同步 upsert 为该 Key 的
	// key_models 已映射行（upstream_model 取各条入参）；0=不动 key_models
	KeyID int64 `json:"key_id" d:"0" dc:"导入来源 Key；>0 时双写 key_models 绑定"`
}

// AbilityItem 模型能力项
type AbilityItem struct {
	ID                int64   `json:"id"`
	ModelName         string  `json:"model_name" v:"required" dc:"平台标准模型名"`
	UpstreamModel     string  `json:"upstream_model" dc:"上游实际模型名"`
	Enabled           bool    `json:"enabled" d:"true" dc:"是否启用"`
	CostRatio         float64 `json:"cost_ratio" d:"1" v:"between:0,100" dc:"成本比例：上游实际价/平台基准价，1.0=等价（参与调度 costFactor）"`
	SupportsResponses bool    `json:"supports_responses" d:"false" dc:"支持 OpenAI Responses 协议（/v1/responses 原生直连，responses 入站软偏好）"`
	ChatViaResponses  bool    `json:"chat_via_responses" d:"false" dc:"上游仅有 Responses 协议（responses-only），chat 入站经桥接发送 /v1/responses"`
	// 模型级协议（二期 P2，只读输出）：写入口是 PUT /channels/{id}/model_protocols，
	// 不走本接口——本接口是整表替换，多一个字段就会被执行老调用的代码顺手清零。
	UpstreamProtocol string   `json:"upstream_protocol" dc:"主协议（转换目标）：空=继承渠道默认"`
	NativeProtocols  []string `json:"native_protocols" dc:"可原生直连的协议集合"`
	// 模型级健康状态（从 Redis 实时读取）
	HealthScore  *float64 `json:"health_score" dc:"健康分 0-100，null=无数据"`
	SuccEWMA     *float64 `json:"succ_ewma" dc:"成功率 EWMA 0-1"`
	LatencyEWMA  *float64 `json:"latency_ewma" dc:"延迟 EWMA (ms)"`
	BreakerState *int     `json:"breaker_state" dc:"熔断状态：0=正常 1=熔断 2=半开，null=无熔断器"`
}

// ProviderDefaultURLReq 获取供应商默认 URL
type ProviderDefaultURLReq struct {
	g.Meta `path:"/channels/provider-default-urls" method:"get" mime:"json" tags:"管理后台-渠道" summary:"供应商默认地址"`
}

type ProviderDefaultURLRes struct {
	URLs map[int]string `json:"urls"`
}

// ChannelUpdateRes 更新渠道响应
type ChannelUpdateRes struct{}

// ChannelDeleteRes 删除渠道响应
type ChannelDeleteRes struct{}

// ChannelAbilityBatchRes 批量设置渠道模型能力响应
type ChannelAbilityBatchRes struct{}

// ChannelKeyListReq 渠道 Key 列表请求
type ChannelKeyListReq struct {
	g.Meta    `path:"/channels/{channel_id}/keys" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道Key列表"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
}

type ChannelKeyListRes struct {
	List []ChannelKeyItem `json:"list"`
}

// ChannelKeyItem 渠道 Key 信息
type ChannelKeyItem struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	ApiKey         string `json:"api_key"`
	Status         string `json:"status"`
	KeyType        string `json:"key_type"`
	SourceKind     string `json:"source_kind" dc:"来源：official=官方直连 reverse=逆向/第三方聚合 unknown=未标注"`
	Priority       int    `json:"priority"`     // 选取优先级：大者优先，相同按 id 升序（列表顺序即调度选取顺序）
	LastUsedAt     string `json:"last_used_at"` // 最近使用时间（空=从未使用，冷备 Key 可见性）
	LastError      string `json:"last_error"`   // 最近一次错误（空=无记录）
	TokenExpiresAt string `json:"token_expires_at"`
	CreatedAt      string `json:"created_at"`
	// CooldownRemaining 凭证冷却剩余秒数（0=未冷却），含义见 ChannelDetailRes.KeyCooldownRemaining
	CooldownRemaining int `json:"cooldown_remaining"`
}

// ChannelAbilitiesGetReq 获取渠道模型能力请求
type ChannelAbilitiesGetReq struct {
	g.Meta    `path:"/channels/{channel_id}/abilities" method:"get" mime:"json" tags:"管理后台-渠道" summary:"获取渠道模型能力"`
	ChannelID int64 `json:"channel_id" in:"path" v:"required" dc:"渠道ID"`
}

type ChannelAbilitiesGetRes struct {
	List []AbilityItem `json:"list"`
}

// ChannelHealthTrendReq 渠道健康趋势请求
type ChannelHealthTrendReq struct {
	g.Meta `path:"/channels/{id}/health_trend" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道健康趋势"`
	ID     int64 `json:"id" in:"path" v:"required" dc:"渠道ID"`
	Hours  int   `json:"hours" d:"24" v:"between:1,168" dc:"查询时长(小时)"`
}

// ChannelHealthTrendRes 渠道健康趋势响应
type ChannelHealthTrendRes struct {
	Points []HealthTrendPoint `json:"points"`
}

// HealthTrendPoint 健康趋势数据点（健康度、延迟取整展示，不含小数）
type HealthTrendPoint struct {
	SnapshotAt  string  `json:"snapshot_at"`
	HealthScore int64   `json:"health_score"`
	SuccessRate float64 `json:"success_rate"`
	LatencyMs   int64   `json:"latency_ms"`
}

// ChannelKeyTrendReq 按渠道 Key 维度的请求质量趋势
//
// 与 GET /health_trend 的区别：那张表（chn_health_snapshots）只有渠道级快照，没有 Key/模型维度，
// 无法回溯历史。多 Key 场景下「哪个分组 Key 在恶化」是排障的第一问题，所以从用量日志按 Key 聚合。
type ChannelKeyTrendReq struct {
	g.Meta `path:"/channels/{id}/key_trend" method:"get" mime:"json" tags:"管理后台-渠道" summary:"渠道按 Key 的趋势"`
	ID     int64 `json:"id" in:"path" v:"required" dc:"渠道ID"`
	Hours  int   `json:"hours" d:"24" v:"between:1,168" dc:"查询时长(小时)"`
}

type ChannelKeyTrendRes struct {
	// BucketMinutes 聚合粒度（随时长自动选择，前端据此显示横轴刻度）
	BucketMinutes int              `json:"bucket_minutes"`
	Series        []KeyTrendSeries `json:"series"`
}

// KeyTrendSeries 单个 Key 的时序（KeyID=0 表示未归因的存量请求）
type KeyTrendSeries struct {
	KeyID   int64           `json:"key_id"`
	KeyName string          `json:"key_name"`
	Total   int64           `json:"total"`
	Success int64           `json:"success"`
	Points  []KeyTrendPoint `json:"points"`
}

type KeyTrendPoint struct {
	BucketAt    string  `json:"bucket_at"`
	Requests    int64   `json:"requests"`
	SuccessRate float64 `json:"success_rate" dc:"成功率 0-100"`
	LatencyMs   int64   `json:"latency_ms" dc:"平均延迟（仅成功请求）"`
}

// ChannelExportReq 导出渠道列表请求
type ChannelExportReq struct {
	g.Meta  `path:"/channels/export" method:"get" mime:"json" tags:"管理后台-渠道" summary:"导出渠道列表"`
	Format  string `json:"format" in:"query" d:"csv" v:"in:csv,xlsx" dc:"导出格式：csv / xlsx"`
	Type    int    `json:"type" in:"query" dc:"供应商类型筛选"`
	Status  string `json:"status" in:"query" dc:"状态筛选：active/disabled/testing"`
	Search  string `json:"search" in:"query" dc:"搜索关键词（渠道名称/备注）"`
	ID      int64  `json:"id" in:"query" dc:"按渠道 ID 精确筛选"`
	Model   string `json:"model" in:"query" dc:"按支持的模型名筛选（模糊匹配平台模型名/上游模型名）"`
	BaseURL string `json:"base_url" in:"query" dc:"按 API 地址筛选（模糊匹配）"`
}

type ChannelExportRes struct{}

// ChannelCloneReq 克隆渠道请求
type ChannelCloneReq struct {
	g.Meta `path:"/channels/{id}/clone" method:"post" mime:"json" tags:"管理后台-渠道" summary:"克隆渠道"`
	ID     int64  `json:"id" in:"path" v:"required" dc:"源渠道ID"`
	Name   string `json:"name" dc:"新渠道名称（留空使用默认）"`
	ApiKey string `json:"api_key" v:"required#请输入新渠道的 API Key" dc:"新渠道的 API Key"`
}

// ChannelCloneRes 克隆渠道响应
type ChannelCloneRes struct {
	ID int64 `json:"id"`
}

// ChannelResetHealthReq 重置渠道健康度请求
type ChannelResetHealthReq struct {
	g.Meta    `path:"/channels/{id}/reset-health" method:"post" mime:"json" tags:"管理后台-渠道" summary:"重置渠道健康度"`
	ID        int64  `json:"id" in:"path" v:"required" dc:"渠道ID"`
	ModelName string `json:"model_name" dc:"可选：指定模型名则只重置该模型的健康度，留空则重置整个渠道（含所有模型）"`
}

// ChannelResetHealthRes 重置渠道健康度响应
type ChannelResetHealthRes struct{}
