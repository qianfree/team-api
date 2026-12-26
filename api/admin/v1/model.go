package v1

import (
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/relaykit/dispatch"
)

// ModelListReq 模型列表请求
type ModelListReq struct {
	g.Meta        `path:"/models" method:"get" mime:"json" tags:"管理后台-模型" summary:"模型列表"`
	Page          int    `json:"page" d:"1" v:"min:1" dc:"页码"`
	PageSize      int    `json:"page_size" d:"20" v:"min:1|max:100" dc:"每页数量"`
	Category      string `json:"category" dc:"模型分类筛选：chat/embedding/image/audio/rerank/video"`
	Vendor        string `json:"vendor" dc:"研发厂商筛选：openai/anthropic/google/alibaba/deepseek等，空=不过滤"`
	Status        string `json:"status" dc:"状态筛选：active/deprecated/offline"`
	Search        string `json:"search" dc:"搜索关键词（模型名或显示名）"`
	PricingStatus string `json:"pricing_status" dc:"定价状态筛选：priced/unpriced"`
	IsRecommended string `json:"is_recommended" dc:"广场推荐位筛选：true=在推荐位/false=不在，空=不过滤"`
	IsNew         string `json:"is_new" dc:"广场上新位筛选：true=在上新位/false=不在，空=不过滤"`
}

// ModelListRes 模型列表响应
type ModelListRes struct {
	List     []ModelItem `json:"list"`
	Total    int         `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

// ModelChannelInfo 模型关联的渠道信息
type ModelChannelInfo struct {
	ChannelID   int64  `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Type        int    `json:"type"`
}

// ModelItem 模型信息
type ModelItem struct {
	ID               int64           `json:"id"`
	ModelId          string          `json:"model_id"`
	ModelName        string          `json:"model_name"`
	Category         string          `json:"category"`
	Vendor           string          `json:"vendor"` // 研发厂商（空=未分类）
	Status           string          `json:"status"`
	MaxContext       int             `json:"max_context_tokens"`
	MaxOutput        int             `json:"max_output_tokens"`
	Capabilities     map[string]bool `json:"capabilities"`
	Description      string          `json:"description"`
	Tags             []string        `json:"tags"`
	CreatedAt        string          `json:"created_at"`
	UpdatedAt        string          `json:"updated_at"`
	DeprecatedAt     *string         `json:"deprecated_at"`
	SunsetDate       *string         `json:"sunset_date"`
	ReplacementModel string          `json:"replacement_model"`
	// 模型广场展示位（运营配置）
	IsRecommended bool `json:"is_recommended"` // 推荐位（true=进入广场推荐条）
	IsNew         bool `json:"is_new"`         // 上新位（true=进入广场新上线条）
	DisplayOrder  int  `json:"display_order"`  // 推荐条内排序（越小越靠前）
	// 定价摘要（来自 mdl_pricing 的 pricing JSONB）
	PricingMode     string             `json:"pricing_mode"`                // "" | "token" | "per_request" | "tiered" | "per_second"
	InputPrice      float64            `json:"input_price"`                 // $/1M tokens
	PerSecondPrices map[string]float64 `json:"per_second_prices,omitempty"` // 规格→$/秒（仅 per_second 模式）
	OutputPrice     float64            `json:"output_price"`                // $/1M tokens
	PerRequestPrice float64            `json:"per_request_price"`           // $/request（按次计费模式）
	// 可用渠道列表（来自 chn_abilities + chn_channels）
	Channels []ModelChannelInfo `json:"channels"`
	// CapabilityUnion 模型级规格能力并集（全部 active 渠道逐维度聚合；nil = 不限制）。
	// 逐维度聚合不保证跨维度组合可用，仅作提示性展示（同 400 提示口径）；
	// 渠道数=1 时前端应同时提示单点渠道风险。
	CapabilityUnion *dispatch.ChannelCapabilities `json:"capability_union,omitempty" dc:"模型规格能力并集（resolutions/min_duration/max_duration/...），null=不限制"`
}

// ModelCreateReq 创建模型请求
type ModelCreateReq struct {
	g.Meta       `path:"/models" method:"post" mime:"json" tags:"管理后台-模型" summary:"创建模型"`
	ModelId      string          `json:"model_id" v:"required|length:1,100#请输入模型标识|模型标识长度1-100" dc:"模型唯一标识"`
	ModelName    string          `json:"model_name" dc:"模型显示名称"`
	Category     string          `json:"category" v:"required|in:chat,embedding,image,audio,rerank,video#请选择分类|分类必须是 chat/embedding/image/audio/rerank/video" dc:"模型分类"`
	Vendor       string          `json:"vendor" v:"in:openai,anthropic,google,xai,mistral,cohere,meta,alibaba,bytedance,deepseek,zhipu,moonshot,minimax,baidu,tencent,xunfei,kuaishou,midjourney,suno#厂商值不合法" dc:"研发厂商（空=未分类）"`
	MaxContext   int             `json:"max_context_tokens" dc:"最大上下文 token 数"`
	MaxOutput    int             `json:"max_output_tokens" dc:"最大输出 token 数"`
	Capabilities map[string]bool `json:"capabilities" dc:"模型能力特性"`
	Description  string          `json:"description" dc:"模型描述"`
	Tags         []string        `json:"tags" dc:"标签列表"`
	// 模型广场展示位（创建时即可配置，默认全关）
	IsRecommended bool `json:"is_recommended" dc:"推荐位（true=进入广场推荐条）"`
	IsNew         bool `json:"is_new" dc:"上新位（true=进入广场新上线条）"`
	DisplayOrder  int  `json:"display_order" dc:"推荐条内排序（越小越靠前）"`
}

// ModelCreateRes 创建模型响应
type ModelCreateRes struct {
	ID int64 `json:"id"`
}

// ModelUpdateReq 更新模型请求
type ModelUpdateReq struct {
	g.Meta    `path:"/models/{id}" method:"put" mime:"json" tags:"管理后台-模型" summary:"更新模型"`
	ID        int64  `json:"id" in:"path" v:"required" dc:"模型ID"`
	ModelName string `json:"model_name" dc:"模型显示名称"`
	Category  string `json:"category" v:"in:chat,embedding,image,audio,rerank,video" dc:"模型分类"`
	// Vendor 研发厂商；指针语义：nil=不更新，空串=清空回未分类，非空=设置（枚举校验在 logic 层做）
	Vendor *string `json:"vendor" dc:"研发厂商"`
	// MaxContext/MaxOutput 指针语义：nil=不更新（支持广场展示位开关等局部更新
	// 不连带清零规格），非 nil=更新（含 0）
	MaxContext       *int            `json:"max_context_tokens" dc:"最大上下文 token 数"`
	MaxOutput        *int            `json:"max_output_tokens" dc:"最大输出 token 数"`
	Capabilities     map[string]bool `json:"capabilities" dc:"模型能力特性"`
	Description      string          `json:"description" dc:"模型描述"`
	Tags             []string        `json:"tags" dc:"标签列表"`
	Status           string          `json:"status" v:"in:active,deprecated,offline" dc:"状态"`
	SunsetDate       *string         `json:"sunset_date" dc:"下线日期（格式：YYYY-MM-DD，仅 deprecated 状态有效）"`
	ReplacementModel string          `json:"replacement_model" dc:"推荐替代模型名"`
	// 模型广场展示位；指针语义：nil=不更新（列表行内开关直调，只传单个字段）
	IsRecommended *bool `json:"is_recommended" dc:"推荐位（true=进入广场推荐条）"`
	IsNew         *bool `json:"is_new" dc:"上新位（true=进入广场新上线条）"`
	DisplayOrder  *int  `json:"display_order" dc:"推荐条内排序（越小越靠前）"`
}

// ModelDeleteReq 删除模型请求
type ModelDeleteReq struct {
	g.Meta `path:"/models/{id}" method:"delete" mime:"json" tags:"管理后台-模型" summary:"删除模型"`
	ID     int64 `json:"id" in:"path" v:"required" dc:"模型ID"`
}

// PricingItem 定价项（支持按次/按量/阶梯/按秒/表达式/特殊方案）
type PricingItem struct {
	BillingMode          string             `json:"billing_mode" v:"required|in:token,per_request,tiered,per_second,special,formula" dc:"计费模式（special 仅由特殊计费方案编辑器提交；formula 为表达式计费，公式存 formula 字段）"`
	MinTokens            int64              `json:"min_tokens" dc:"阶梯起始 token 数"`
	MaxTokens            *int64             `json:"max_tokens" dc:"阶梯结束 token 数（NULL=无上限）"`
	InputPrice           float64            `json:"input_price" dc:"每 1M input token 价格"`
	OutputPrice          float64            `json:"output_price" dc:"每 1M output token 价格"`
	PerRequestPrice      *float64           `json:"per_request_price" dc:"按次单价（仅 per_request）"`
	CacheReadPrice       float64            `json:"cache_read_price" dc:"缓存读取每 1M token 价格"`
	CacheCreationPrice   float64            `json:"cache_creation_price" dc:"缓存创建/写入每 1M token 价格（即 5 分钟 TTL 价；Claude cache_creation 与 OpenAI cache_write 合并计费）"`
	CacheCreation1hPrice float64            `json:"cache_creation_1h_price" dc:"1 小时 TTL 缓存创建价（仅 Claude ephemeral_1h；0=未配置，自动按 5 分钟价 ×1.6 推导）"`
	PerSecondPrices      map[string]float64 `json:"per_second_prices" dc:"按秒单价矩阵（仅 per_second）：分辨率规格→每秒单价（本位币），\"*\"为兜底价，如 {\"480p\":0.25,\"720p\":0.5,\"*\":0.5}"`
	Formula              string             `json:"formula" dc:"计费公式原文（仅 formula 模式）：如 ctx <= 128000 ? p*5+c*20 : p*10+c*40；系数=每 1M token 本位币，fixed(x)=每次 x 本位币；保存前强制烟测"`
	// FormulaRules 请求规则表达式（仅 formula 模式，可选）：header()/param()/时间条件倍率
	// 因子相乘，与基础公式正交，如 (header("tier") == "pro" ? 2 : 1) * (hour("Asia/Shanghai") >= 23 ? 0.8 : 1)
	FormulaRules string `json:"formula_rules" dc:"请求规则表达式（仅 formula 模式，可选）：请求头/请求体参数/时间条件倍率因子，与基础公式正交相乘"`
}

// TimeSegmentItem 时段定价项（mdl_pricing.pricing JSONB 顶层 time_segments 数组元素）。
// 语义：按数组顺序先命中先生效（促销时段放前面覆盖常驻时段），未命中=默认价（乘数 1.0）；
// 最终费用 = 各项小计 × 租户乘数 × 时段乘数。
type TimeSegmentItem struct {
	Name       string  `json:"name" v:"required" dc:"时段名（写入计费快照）"`
	Days       []int   `json:"days" dc:"适用星期 1=周一..7=周日；空=每天"`
	StartTime  string  `json:"start_time" dc:"每日开始时刻 HH:MM；与 end_time 均空=全天"`
	EndTime    string  `json:"end_time" dc:"每日结束时刻 HH:MM；end<start 表示跨零点（如 22:00~06:00）"`
	ValidFrom  string  `json:"valid_from" dc:"生效起始日期 YYYY-MM-DD（含端点）；空=长期，促销/定时调价用"`
	ValidTo    string  `json:"valid_to" dc:"生效结束日期 YYYY-MM-DD（含端点）"`
	Multiplier float64 `json:"multiplier" v:"required|min:0.0001|max:10" dc:"价格乘数，0.5=半价"`
}

// ParamConditionItem 参数倍率匹配条件（mdl_pricing.pricing JSONB 顶层 param_multipliers 数组元素）。
// 匹配对象为网关归一化后的任务体（{model, prompt, seconds, metadata{...}}），
// 支持数组通配（[*]，任一元素命中即命中），字符串数字自动强转参与比较。
type ParamConditionItem struct {
	Path  string `json:"path" v:"required" dc:"任务体 JSON 路径，如 metadata.image / seconds / metadata.content[*].video_url"`
	Match string `json:"match" v:"required|in:has_value,equals,gt,gte,lt,lte,between" dc:"匹配方式"`
	Value any    `json:"value,omitempty" dc:"比对值：equals/gt/gte/lt/lte 单值；between 为 [min,max]；has_value 不填"`
}

// ParamMultiplierItem 参数倍率规则：conditions 全部满足（隐式与）时倍率计入连乘；规则间连乘。
type ParamMultiplierItem struct {
	Conditions []ParamConditionItem `json:"conditions" v:"required" dc:"条件列表（全部满足才命中）"`
	Multiplier float64              `json:"multiplier" v:"required|min:0.0001|max:100" dc:"命中倍率，1.5=加价50%"`
	Note       string               `json:"note" dc:"命中说明（写入计费上下文供对账解释）"`
}

// PricingGetReq 获取模型定价
type PricingGetReq struct {
	g.Meta  `path:"/models/{model_id}/pricing" method:"get" mime:"json" tags:"管理后台-模型" summary:"获取模型定价"`
	ModelID int64 `json:"model_id" in:"path" v:"required" dc:"模型ID"`
}

type PricingGetRes struct {
	List             []PricingItem         `json:"list"`
	TimeSegments     []TimeSegmentItem     `json:"time_segments" dc:"时段定价列表（pricing JSONB 顶层）"`
	ParamMultipliers []ParamMultiplierItem `json:"param_multipliers" dc:"参数倍率规则（pricing JSONB 顶层，横切所有计费模式）"`
	// 官方参考定价（official_pricing JSONB 还原，结构与计费定价完全一致；OfficialItems nil=未配置）。
	// 非计费依据，管理端按官方价 × 折扣快速定价 / 计算现价几折以此为准
	OfficialItems            []PricingItem         `json:"official_items" dc:"官方参考定价项（tiered 展开为多行；nil=未配置）"`
	OfficialTimeSegments     []TimeSegmentItem     `json:"official_time_segments" dc:"官方参考-时段定价"`
	OfficialParamMultipliers []ParamMultiplierItem `json:"official_param_multipliers" dc:"官方参考-参数倍率规则"`
	// 以下为定价行展示字段
	PriceNote       string `json:"price_note" dc:"价格说明（仅管理后台可见的内部备注）"`
	DiscountLabel   string `json:"discount_label" dc:"折扣标签（对外展示，如 7折起）"`
	PriceChangeNote string `json:"price_change_note" dc:"价格调整说明（对外展示，提示价格有变动）"`
	// 计费方案：空 = 通用引擎（前端渲染内置通用表单）；非空时前端分发到方案专属编辑器
	Scheme string `json:"scheme" dc:"计费方案名（空=通用引擎）"`
	// 方案私有配置（不透明容器）：schema 由方案自定义，通用表单不理解其内容
	SchemeConfig json.RawMessage `json:"scheme_config,omitempty" dc:"计费方案私有配置（随方案编辑器解析）"`
}

// PricingSetReq 设置模型定价（全量替换）
type PricingSetReq struct {
	g.Meta           `path:"/models/{model_id}/pricing" method:"put" mime:"json" tags:"管理后台-模型" summary:"设置模型定价"`
	ModelID          int64                 `json:"model_id" in:"path" v:"required" dc:"模型ID"`
	Items            []PricingItem         `json:"items" v:"required" dc:"定价列表"`
	TimeSegments     []TimeSegmentItem     `json:"time_segments" dc:"时段定价（可选，全量替换；空数组清除时段配置）"`
	ParamMultipliers []ParamMultiplierItem `json:"param_multipliers" dc:"参数倍率规则（可选，全量替换；空数组清除）"`
	// 官方参考定价（可选，结构与计费定价完全一致，支持全部四种计费模式 + 时段/倍率）：
	// OfficialItems nil=本次不动库内官方定价；非 nil=全量替换（三个数组全空=清除）。金额本位币，非计费依据
	OfficialItems            []PricingItem         `json:"official_items" dc:"官方参考定价项（nil=不修改；非 nil=全量替换，与另两个官方数组全空=清除）"`
	OfficialTimeSegments     []TimeSegmentItem     `json:"official_time_segments" dc:"官方参考-时段定价（随 official_items 一并全量替换）"`
	OfficialParamMultipliers []ParamMultiplierItem `json:"official_param_multipliers" dc:"官方参考-参数倍率规则（随 official_items 一并全量替换）"`
	// 以下为定价行展示字段（全量替换语义：空=清除；price_note 不透出到租户端）
	PriceNote       string `json:"price_note" dc:"价格说明（仅内部可见）"`
	DiscountLabel   string `json:"discount_label" dc:"折扣标签（对外展示）"`
	PriceChangeNote string `json:"price_change_note" dc:"价格调整说明（对外展示）"`
	// 计费方案（全量替换语义：空串=回落通用引擎并清除 scheme_config）。
	// 必须是已注册方案（后端校验），自定义方案建议 custom: 前缀命名
	Scheme string `json:"scheme" dc:"计费方案名（空=通用引擎并清除私有配置）"`
	// 方案私有配置：仅 scheme 非空时允许携带，由方案实现的校验规则把关
	SchemeConfig json.RawMessage `json:"scheme_config,omitempty" dc:"计费方案私有配置（方案自定义 schema）"`
}

type PricingSetRes struct{}

// PricingFormulaValidateReq 计费公式校验并试算（dry-run，不落库）
type PricingFormulaValidateReq struct {
	g.Meta `path:"/models/pricing/validate-formula" method:"post" mime:"json" tags:"管理后台-模型" summary:"校验计费公式并试算"`
	// 公式语法：变量 p/c（纯文本输入/输出 token，ctx 完整上下文，cr/cc/cc1h 缓存读/写，
	// img/img_o 图片输入/输出，ai/ao 音频输入/输出，rt 推理，image_count 张数，
	// seconds 任务计费秒数——视频等时长类任务，同步请求恒 0）；
	// 函数 fixed(x)=每次 x 本位币、u("key") 取 usage 旁路计量（音频秒数等，key 见 known_fact_keys）、
	// min/max/abs/ceil/floor；三目/比较/逻辑运算原生支持。
	// 系数单位 = 每 1M token 本位币，金额 = 系数 / 1e6 × 租户乘数 × 时段乘数；
	// 任务路径同一系数语义（如视频每秒 0.4 写 fixed(0.4) * seconds，图片按张 fixed(0.04) * image_count）
	Formula string `json:"formula" v:"required" dc:"计费公式原文"`
	// FormulaRules 请求规则表达式（与基础公式正交相乘，组合为 (formula) * (formula_rules)）：
	// header("key") 请求头、param("path") 请求体路径（点分语法）、has(v,"s") 子串、
	// hour("tz")/minute/weekday/month/day 时间函数（时区参数可省略，默认平台计费时区）。
	// 规则三目形状「条件 ? 乘数 : 1」会被静态提取并随响应/快照留痕命中状态
	FormulaRules string `json:"formula_rules,omitempty" dc:"请求规则表达式（可选）"`
	// Samples 自定义试算样例（空 = 使用预置样例向量：空请求/常规对话/多模态满配/长上下文/多张图片/音频计量）
	Samples []PricingFormulaSample `json:"samples" dc:"自定义试算样例（可选）"`
	// Simulate 模拟请求（可选）：请求头/请求体/时间套用到全部预置样例（samples 为空时生效），
	// 用于试算请求规则在指定请求下的命中情况
	Simulate *PricingFormulaSimulate `json:"simulate,omitempty" dc:"模拟请求（可选，套用到预置样例）"`
}

// PricingFormulaSimulate 试算模拟请求上下文（header()/param()/时间函数探测）
type PricingFormulaSimulate struct {
	Headers map[string]string `json:"headers,omitempty" dc:"模拟请求头（header() 探测用）"`
	Body    json.RawMessage   `json:"body,omitempty" dc:"模拟请求体 JSON（param() 探测用）"`
	EvalAt  string            `json:"eval_at,omitempty" dc:"模拟请求时刻（RFC3339，可选，默认当前时刻）"`
}

// PricingFormulaSample 试算样例（公式变量取值；0 值字段按未上报处理）
type PricingFormulaSample struct {
	BaseInputTokens   int `json:"base_input_tokens" dc:"纯文本输入 token（不含缓存）"`
	OutputTokens      int `json:"output_tokens" dc:"输出 token（含推理/多模态）"`
	CacheReadTokens   int `json:"cache_read_tokens" dc:"缓存读取 token"`
	CacheCreation5m   int `json:"cache_creation_5m" dc:"缓存写入 5m token"`
	CacheCreation1h   int `json:"cache_creation_1h" dc:"缓存写入 1h token"`
	InputImageTokens  int `json:"input_image_tokens" dc:"图片输入 token"`
	InputAudioTokens  int `json:"input_audio_tokens" dc:"音频输入 token"`
	OutputImageTokens int `json:"output_image_tokens" dc:"图片输出 token"`
	OutputAudioTokens int `json:"output_audio_tokens" dc:"音频输出 token"`
	ReasoningTokens   int `json:"reasoning_tokens" dc:"推理输出 token"`
	ImageCount        int `json:"image_count" dc:"图片张数（默认 1）"`
	// Facts 旁路计量事实（公式 u() 取值，如 {"audio_seconds": 60}；key 见响应 known_fact_keys）
	Facts map[string]float64 `json:"facts" dc:"usage 旁路计量事实（公式 u(key) 取值）"`
	// OpenAISemantics 标记 prompt 是否含全部模态（决定引用 img/ai 时是否从 p 扣除）
	OpenAISemantics bool `json:"openai_semantics" dc:"OpenAI 原生口径（prompt_tokens 含缓存与全部模态）时为 true"`
	// Headers 试算请求头（公式 header() 探测取值；键大小写不敏感）
	Headers map[string]string `json:"headers,omitempty" dc:"试算请求头（header() 探测用）"`
	// Body 试算请求体 JSON（公式 param() 探测按点分路径从中取值）
	Body json.RawMessage `json:"body,omitempty" dc:"试算请求体 JSON（param() 探测用）"`
	// EvalAt 试算时间基准（RFC3339；时间函数在该时刻求值，默认当前时刻）
	EvalAt string `json:"eval_at,omitempty" dc:"时间函数基准时刻（RFC3339，可选）"`
}

type PricingFormulaValidateRes struct {
	// 编译是否通过且全部样例求值成功（false 时 error 带原因）
	Valid bool `json:"valid"`
	// 编译/求值错误原因（中文，可直接展示；Valid=true 时为空）
	Error string `json:"error,omitempty"`
	// 公式引用的变量列表（前端高亮提示）
	Vars []string `json:"vars,omitempty"`
	// 各样例试算结果（变量环境快照 + 命中系数；u() 取值以 u:key 键呈现）
	Results []PricingFormulaEvalResult `json:"results,omitempty"`
	// 公式引用的 u() facts key 列表（均须已注册，未注册时 Valid=false）
	FactKeys []string `json:"fact_keys,omitempty"`
	// 已注册的 usage facts key 注册表（key → 中文说明），前端速查展示
	KnownFactKeys map[string]string `json:"known_fact_keys,omitempty"`
}

// PricingFormulaEvalResult 单组试算结果
type PricingFormulaEvalResult struct {
	// 样例名（预置向量带名称，自定义样例为「样例 N」）
	Name string `json:"name"`
	// 求值时的变量环境快照（仅公式引用的变量，展示排除语义的实际取值；
	// u:key/header:key/param:path 为探针实际取值，header/param 值可能为字符串）
	Env map[string]any `json:"env,omitempty"`
	// 命中的价格系数（每 1M token 口径）；金额 = 系数 / 1e6（× 租户乘数 × 时段乘数）
	Factor float64 `json:"factor"`
	// 请求规则命中表（条件原文、乘数、是否命中）
	Rules []PricingFormulaRuleTrace `json:"rules,omitempty"`
	// 按系数换算的每 1M/每次参考金额（本位币，未乘租户/时段乘数）
	Amount float64 `json:"amount"`
}

// PricingFormulaRuleTrace 请求规则命中留痕（试算/快照共用结构）
type PricingFormulaRuleTrace struct {
	// Cond 条件原文（如 header("tier") == "pro"）
	Cond string `json:"cond"`
	// Desc 条件中文描述（如「周一至周五 且 09:00–18:00」；无法描述的手写条件为空）
	Desc string `json:"desc,omitempty"`
	// Multiplier 命中时应用的乘数
	Multiplier float64 `json:"multiplier"`
	// Matched 本次求值是否命中
	Matched bool `json:"matched"`
}

// ModelUpdateRes 更新模型响应
type ModelUpdateRes struct{}

// ModelDeleteRes 删除模型响应
type ModelDeleteRes struct{}

// ModelOptionsReq 模型选项列表请求（下拉选择专用，不分页）
type ModelOptionsReq struct {
	g.Meta   `path:"/models/options" method:"get" mime:"json" tags:"管理后台-模型" summary:"模型选项列表（不分页）"`
	Status   string `json:"status" in:"query" dc:"状态筛选：active/deprecated/offline，多个用英文逗号分隔（如 active,deprecated）；不传默认 active"`
	Category string `json:"category" in:"query" dc:"模型分类筛选：chat/embedding/image/audio/rerank/video"`
}

// ModelOptionsRes 模型选项列表响应
type ModelOptionsRes struct {
	List []ModelOptionItem `json:"list"`
}

// ModelOptionItem 模型选项项（精简字段）
type ModelOptionItem struct {
	ID        int64  `json:"id"`
	ModelId   string `json:"model_id"`
	ModelName string `json:"model_name"`
	Category  string `json:"category"`
	Status    string `json:"status" dc:"模型状态：active/deprecated/offline"`
}

// ModelExportReq 导出模型列表请求
type ModelExportReq struct {
	g.Meta   `path:"/models/export" method:"get" mime:"json" tags:"管理后台-模型" summary:"导出模型列表"`
	Format   string `json:"format" in:"query" d:"csv" v:"in:csv,xlsx" dc:"导出格式：csv / xlsx"`
	Category string `json:"category" in:"query" dc:"模型分类筛选：chat/embedding/image/audio/rerank"`
	Vendor   string `json:"vendor" in:"query" dc:"研发厂商筛选，空=不过滤"`
	Status   string `json:"status" in:"query" dc:"状态筛选：active/deprecated/offline"`
	Search   string `json:"search" in:"query" dc:"搜索关键词（模型名或显示名）"`
}

type ModelExportRes struct{}

// PricingFetchOfficialReq 拉取模型官方定价
type PricingFetchOfficialReq struct {
	g.Meta  `path:"/models/{model_id}/official-pricing" method:"get" mime:"json" tags:"管理后台-模型" summary:"拉取模型官方定价"`
	ModelID int64 `json:"model_id" in:"path" v:"required" dc:"模型ID"`
}

// PricingFetchOfficialRes 拉取官方定价响应
type PricingFetchOfficialRes struct {
	ModelName string                   `json:"model_name"` // 数据库中的模型名
	Sources   []*OfficialPricingSource `json:"sources"`    // 多来源定价数据
}

// OfficialPricingSource 单个来源的官方定价数据
type OfficialPricingSource struct {
	Source     string               `json:"source"`                       // 数据来源（"litellm" / "models.dev"）
	Found      bool                 `json:"found"`                        // 是否找到
	Error      string               `json:"error,omitempty"`              // 获取远程数据失败时的错误信息
	Provider   string               `json:"provider,omitempty"`           // 供应商（anthropic/openai/...）
	Mode       string               `json:"mode,omitempty"`               // 模型类型（chat/embedding/...）
	MaxContext int                  `json:"max_context_tokens,omitempty"` // 最大上下文
	MaxOutput  int                  `json:"max_output_tokens,omitempty"`  // 最大输出
	Pricing    *OfficialPricingItem `json:"pricing,omitempty"`            // 定价信息
}

// OfficialPricingItem 官方定价项
type OfficialPricingItem struct {
	InputPrice         float64 `json:"input_price"`          // $/1M tokens
	OutputPrice        float64 `json:"output_price"`         // $/1M tokens
	CacheReadPrice     float64 `json:"cache_read_price"`     // $/1M tokens
	CacheCreationPrice float64 `json:"cache_creation_price"` // $/1M tokens（含 OpenAI cache_write 口径）
	BillingMode        string  `json:"billing_mode"`         // 建议计费模式
}

// ModelFetchOfficialInfoReq 按名称拉取官方模型信息（上下文长度+能力特性）
type ModelFetchOfficialInfoReq struct {
	g.Meta    `path:"/models/official-info" method:"get" mime:"json" tags:"管理后台-模型" summary:"拉取官方模型信息"`
	ModelName string `json:"model_name" in:"query" v:"required" dc:"模型名称"`
}

// ModelFetchOfficialInfoRes 官方模型信息响应
type ModelFetchOfficialInfoRes struct {
	Found            bool            `json:"found"`
	Error            string          `json:"error,omitempty"` // 获取远程数据失败时的错误信息
	Provider         string          `json:"provider,omitempty"`
	MaxContextTokens int             `json:"max_context_tokens,omitempty"`
	MaxOutputTokens  int             `json:"max_output_tokens,omitempty"`
	Capabilities     map[string]bool `json:"capabilities,omitempty"`
}

// ModelExportJsonReq 导出模型配置（JSON，用于跨环境迁移）
type ModelExportJsonReq struct {
	g.Meta   `path:"/models/export-json" method:"post" mime:"json" tags:"管理后台-模型" summary:"导出模型配置JSON"`
	ModelIds []string `json:"model_ids" v:"required#请至少选择一个模型" dc:"要导出的model_id列表"`
}

// ModelExportJsonRes 导出模型配置JSON响应（直接写入响应流）
type ModelExportJsonRes struct{}

// ModelImportPreviewReq 导入模型预览请求
type ModelImportPreviewReq struct {
	g.Meta `path:"/models/import-preview" method:"post" tags:"管理后台-模型" summary:"导入模型预览"`
}

// ModelImportPreviewRes 导入模型预览响应
type ModelImportPreviewRes struct {
	Models []ModelImportPreviewItem `json:"models"`
}

// ModelImportPreviewItem 导入预览项（模型信息 + 冲突标记）。
// 前端确认导入时把 preview 返回的 models 原样回传，因此该结构必须携带
// 全量可还原字段（含参数倍率与计费方案声明），缺字段会在回传链路被静默丢弃
type ModelImportPreviewItem struct {
	ModelId          string                `json:"model_id"`
	ModelName        string                `json:"model_name"`
	Category         string                `json:"category"`
	Vendor           string                `json:"vendor"` // 研发厂商（空=未分类）
	Status           string                `json:"status"`
	MaxContextTokens int                   `json:"max_context_tokens"`
	MaxOutputTokens  int                   `json:"max_output_tokens"`
	Capabilities     map[string]bool       `json:"capabilities"`
	Description      string                `json:"description"`
	Tags             []string              `json:"tags"`
	SunsetDate       string                `json:"sunset_date"`
	ReplacementModel string                `json:"replacement_model"`
	Pricing          []PricingItem         `json:"pricing"`
	TimeSegments     []TimeSegmentItem     `json:"time_segments" dc:"时段定价列表"`
	ParamMultipliers []ParamMultiplierItem `json:"param_multipliers" dc:"参数倍率规则（可选）"`
	// 官方参考定价（official_pricing JSONB 还原）：nil=文件未携带（旧导出文件/null），
	// 导入时不动作库内人工核对值；非 nil=全量替换（三个官方数组全空=清除），与 PricingSetReq 同口径
	OfficialItems            []PricingItem         `json:"official_items" dc:"官方参考定价项（nil=导入时不动库内值）"`
	OfficialTimeSegments     []TimeSegmentItem     `json:"official_time_segments" dc:"官方参考-时段定价"`
	OfficialParamMultipliers []ParamMultiplierItem `json:"official_param_multipliers" dc:"官方参考-参数倍率规则"`
	// 定价行展示字段（全量替换语义：空串=清除）
	PriceNote       string          `json:"price_note" dc:"价格说明（仅内部可见）"`
	DiscountLabel   string          `json:"discount_label" dc:"折扣标签（对外展示）"`
	PriceChangeNote string          `json:"price_change_note" dc:"价格调整说明（对外展示）"`
	Scheme          string          `json:"scheme,omitempty" dc:"特殊计费方案名（特殊方案模型导出时携带）"`
	SchemeConfig    json.RawMessage `json:"scheme_config,omitempty" dc:"方案私有配置（scheme 非空时随方案透传）"`
	Conflict        string          `json:"conflict"` // "" 或 "exists"
}

// ModelImportReq 确认导入模型请求
type ModelImportReq struct {
	g.Meta `path:"/models/import" method:"post" mime:"json" tags:"管理后台-模型" summary:"确认导入模型"`
	Models []ModelImportItem `json:"models" v:"required#请至少导入一个模型"`
}

// ModelImportItem 导入模型项（含定价/时段/参数倍率，全量替换语义）
type ModelImportItem struct {
	ModelId          string                `json:"model_id" v:"required" dc:"模型唯一标识"`
	ModelName        string                `json:"model_name" dc:"模型显示名称"`
	Category         string                `json:"category" v:"required|in:chat,embedding,image,audio,rerank,video#请选择分类|分类无效" dc:"模型分类"`
	Vendor           string                `json:"vendor" v:"in:openai,anthropic,google,xai,mistral,cohere,meta,alibaba,bytedance,deepseek,zhipu,moonshot,minimax,baidu,tencent,xunfei,kuaishou,midjourney,suno#厂商值不合法" dc:"研发厂商（空=未分类）"`
	Status           string                `json:"status" dc:"状态"`
	MaxContextTokens int                   `json:"max_context_tokens" dc:"最大上下文 token 数"`
	MaxOutputTokens  int                   `json:"max_output_tokens" dc:"最大输出 token 数"`
	Capabilities     map[string]bool       `json:"capabilities" dc:"模型能力特性"`
	Description      string                `json:"description" dc:"模型描述"`
	Tags             []string              `json:"tags" dc:"标签列表"`
	SunsetDate       string                `json:"sunset_date" dc:"下线日期"`
	ReplacementModel string                `json:"replacement_model" dc:"推荐替代模型名"`
	Pricing          []PricingItem         `json:"pricing" dc:"定价列表"`
	TimeSegments     []TimeSegmentItem     `json:"time_segments" dc:"时段定价列表（可选）"`
	ParamMultipliers []ParamMultiplierItem `json:"param_multipliers" dc:"参数倍率规则（可选）"`
	// 官方参考定价（可选）：OfficialItems nil=本次不动库内官方定价（旧导出文件兼容）；
	// 非 nil=全量替换（三个官方数组全空=清除），与 PricingSetReq 同口径
	OfficialItems            []PricingItem         `json:"official_items" dc:"官方参考定价项（nil=不修改；非 nil=全量替换）"`
	OfficialTimeSegments     []TimeSegmentItem     `json:"official_time_segments" dc:"官方参考-时段定价（随 official_items 一并全量替换）"`
	OfficialParamMultipliers []ParamMultiplierItem `json:"official_param_multipliers" dc:"官方参考-参数倍率规则（随 official_items 一并全量替换）"`
	// 定价行展示字段（全量替换语义：空串=清除）
	PriceNote       string          `json:"price_note" dc:"价格说明（仅内部可见）"`
	DiscountLabel   string          `json:"discount_label" dc:"折扣标签（对外展示）"`
	PriceChangeNote string          `json:"price_change_note" dc:"价格调整说明（对外展示）"`
	Scheme          string          `json:"scheme,omitempty" dc:"特殊计费方案名（特殊方案模型导出时携带）"`
	SchemeConfig    json.RawMessage `json:"scheme_config,omitempty" dc:"方案私有配置（scheme 非空时随方案透传）"`
	ConflictAction  string          `json:"conflict_action" v:"in:skip,overwrite" dc:"冲突处理策略：skip/overwrite"`
}

// ModelImportRes 导入结果响应
type ModelImportRes struct {
	Imported int      `json:"imported"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors,omitempty"`
}

// ── 工具调用价格表（全局价格表，配置入口在模型管理页）──

// ModelToolPricingGetReq 读取工具调用价格表请求
type ModelToolPricingGetReq struct {
	g.Meta `path:"/models/tool-pricing" method:"get" mime:"json" tags:"管理后台-模型" summary:"读取工具调用价格表"`
}

// ModelToolPricingGetRes 工具调用价格表响应
type ModelToolPricingGetRes struct {
	// Prices key=工具名 或 工具名:模型前缀*（尾部 * 可省略，最长前缀优先），value=每次调用单价（本位币）
	// 未列出的工具不计费（免费）；这是唯一价源，程序不内置任何工具价格
	Prices map[string]float64 `json:"prices"`
}

// ModelToolPricingUpdateReq 更新工具调用价格表请求（全量覆盖）
type ModelToolPricingUpdateReq struct {
	g.Meta `path:"/models/tool-pricing" method:"put" mime:"json" tags:"管理后台-模型" summary:"更新工具调用价格表（全量覆盖）"`
	// Prices 传空对象=清空价格表（全部免费）；单价范围 0~100
	Prices map[string]float64 `json:"prices" dc:"key=工具名 或 工具名:模型前缀*；value=每次调用单价（本位币 0~100）"`
}

// ModelToolPricingUpdateRes 更新工具调用价格表响应
type ModelToolPricingUpdateRes struct{}
