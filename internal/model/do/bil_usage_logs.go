// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// BilUsageLogs is the golang structure of table bil_usage_logs for DAO operations like Where/Data.
type BilUsageLogs struct {
	g.Meta                `orm:"table:bil_usage_logs, do:true"`
	Id                    any         // 主键ID
	TenantId              any         // 租户ID
	UserId                any         // 用户ID
	ApiKeyId              any         // 使用的 API Key ID
	ChannelId             any         // 使用的渠道ID
	ModelName             any         // 调用的模型名
	RequestId             any         // 请求唯一ID
	RelayMode             any         // 代理模式：chat_completions / embeddings / images_generations 等
	InputTokens           any         // 输入 token 数（含缓存总输入：base + cache_read + cache_creation，跨渠道统一口径）
	OutputTokens          any         // 输出 token 数
	TotalCost             any         // 本次调用基础费用（不含租户/时段折扣；异步任务行含请求级附加乘数，与 bil_records 快照 BaseCost 同口径）
	Currency              any         // 货币（USD）
	LatencyMs             any         // 请求延迟（毫秒）
	Status                any         // 状态：success（成功）/ error（错误）/ timeout（超时）/ cancelled（取消）
	ErrorMessage          any         // 错误信息（成功时为 NULL）
	ClientIp              any         // 客户端 IP
	CreatedAt             *gtime.Time // 创建时间
	UpdatedAt             *gtime.Time // 更新时间
	CacheCreationTokens   any         // 写入缓存的 token 数（Claude cache_creation_input_tokens / OpenAI Responses cache_write_tokens）
	CacheReadTokens       any         // 缓存读取 token 数 (Claude/OpenAI)
	InputCost             any         // 输入 token 费用
	OutputCost            any         // 输出 token 费用
	CacheCreationCost     any         // 缓存创建费用
	CacheReadCost         any         // 缓存读取费用
	ActualCost            any         // 实际扣除费用（含折扣后，钱包真实扣减金额；报表聚合优先取本列，0/NULL 回退 total_cost）
	RequestedModel        any         // 用户请求的模型名
	UpstreamModel         any         // 上游实际模型名（模型映射后）
	RequestType           any         // 请求类型: 1=sync, 2=stream, 3=async, 4=websocket
	UserAgent             any         // 客户端 User-Agent
	FirstTokenMs          any         // 首 token 延迟（毫秒）
	ServiceTier           any         // 服务等级 (default/flex等)
	ReasoningEffort       any         // 推理力度 (low/medium/high)
	ChannelName           any         // 渠道名称
	ChannelType           any         // 渠道类型 (ProviderType)
	BillingMode           any         // 计费模式 (token/per_request/tiered)
	BillingSource         any         // 定价来源 (base/tenant/custom)
	RateMultiplier        any         // 费率倍率/折扣
	PreDeductAmount       any         // 预扣金额
	RefundAmount          any         // 退款金额
	SupplementAmount      any         // 补扣金额
	ImageCount            any         // 生成图片数量
	ImageSize             any         // 图片尺寸
	StreamEndReason       any         // 流结束原因 (done/timeout/client_gone/error/panic)
	RetryIndex            any         // 重试次数（0=首次成功）
	BillingSummary        any         // 计费快照文本（人类可读的计费过程描述）
	CacheCreation5MTokens any         // Claude 5分钟缓存创建 token 数
	CacheCreation1HTokens any         // Claude 1小时缓存创建 token 数
	AudioInputTokens      any         // 音频输入 token 数
	AudioOutputTokens     any         // 音频输出 token 数
	ImageOutputTokens     any         // 图像输出 token 数（DALL-E 等）
	ReasoningTokens       any         // 推理 token 数（O1/o3 等）
	AccountCost           any         // 上游账户成本（用于利润分析）
	InboundEndpoint       any         // 客户端请求路径（如 /v1/chat/completions）
	UpstreamEndpoint      any         // 上游实际请求路径
	BillingSnapshot       any         // 完整计费计算过程快照（JSONB）
	ProjectId             any         // 关联项目ID（通过API Key关联，NULL表示个人密钥无项目）
	TaskId                any         // 异步任务公开ID（task_xxxxx），关联 tsk_model_tasks.public_task_id，普通请求为空
	DurationSeconds       any         // 按秒计费任务的视频时长（秒），来自任务提交时的 spec.duration；非时长类任务为 NULL
	UpstreamRequestId     any         // 上游请求ID：对话=上游响应头请求ID（X-Oneapi-Request-Id等），任务=上游任务ID；排障反查用
	ToolUsage             any         // 服务端/云端工具调用计数（工具名→次数，如 {"web_search": 3}）；无工具调用为 NULL
	ToolSurchargeCost     any         // 工具调用附加费合计（按次收费，固定单次计费不乘租户/时段乘数，已含在 total_cost 中）
	RequestMeta           any         // 请求规格元数据 JSONB（resolution/size/aspect_ratio/quality/count/duration/has_ref_image/has_ref_video）；无规格时为 NULL
	Usage                 any         // 统一精简用量明细 JSONB：input{tokens,uncached,cache_read,cache_write,tool_loop,modalities} + output{tokens,reasoning,modalities} + tools + facts + meta；无可用用量明细时为 NULL
}
