package billing

import (
	"context"
	"net/http"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"github.com/qianfree/team-api/internal/consts"
	lcommon "github.com/qianfree/team-api/internal/logic/common"
	"github.com/qianfree/team-api/relay/common"
)

// BillingProviderImpl 实现 relay/common.BillingProvider 接口
type BillingProviderImpl struct{}

// NewBillingProvider 创建 BillingProvider 实例
func NewBillingProvider() common.BillingProvider {
	return &BillingProviderImpl{}
}

func (b *BillingProviderImpl) PreDeduct(ctx context.Context, tenantID int64, modelName string, count, inputTokens, maxTokens int, isStream bool, requestID string, headers http.Header, body []byte) (float64, error) {
	amount, err := EstimatePreDeductAmount(ctx, tenantID, modelName, count, inputTokens, maxTokens, isStream, headers, body)
	if err != nil {
		return 0, err
	}

	ok, err := PreDeduct(ctx, tenantID, amount, requestID, modelName)
	if !ok {
		return 0, err
	}

	// 预扣观测日志：估算输入与预扣金额一行打全，便于核对「预估费用为何这么大」——
	// input_tokens 为请求侧 tiktoken 估算值；max_tokens 为客户端传入上限（0=未传，
	// 此时按模型上限×80% 估算输出，见 EstimatePreDeductAmount）。Info 级每请求一条，
	// 排障期观察用，量大的部署可降级 Debug 或移除。
	g.Log().Infof(ctx, "[PreDeduct] tenant=%d model=%s request=%s input_tokens=%d max_tokens=%d count=%d stream=%t estimated=%.6f",
		tenantID, modelName, requestID, inputTokens, maxTokens, count, isStream, amount)

	return amount, nil
}

// PreDeductWithTrust 文本路径预扣（带信任旁路），见 relay/common.BillingProvider 接口注释。
// 双金额消费约定：估算额供额度预检（CheckApiKeyQuota/CheckMemberQuota），冻结额供
// 结算与退款（Settle/SettleFailed 的 preDeductAmount 参数语义即冻结额）——旁路放行时
// 冻结额为 0，结算走 settleClaimLua 无余额门槛的全额扣款（允许负余额，坏账上限由阈值控制）。
func (b *BillingProviderImpl) PreDeductWithTrust(ctx context.Context, tenantID int64, modelName string, count, inputTokens, maxTokens int, requestID string, headers http.Header, body []byte, trustEligible bool) (float64, float64, error) {
	estimated, err := EstimatePreDeductAmount(ctx, tenantID, modelName, count, inputTokens, maxTokens, false, headers, body)
	if err != nil {
		return 0, 0, err
	}

	if trustEligible && shouldTrustBypass(ctx, tenantID, modelName, estimated) {
		g.Log().Debugf(ctx,
			"[PRE-DEDUCT TRUST BYPASS] tenant=%d model=%s request_id=%s estimated=%.6f frozen=0: available balance above trust threshold, settlement will charge in full",
			tenantID, modelName, requestID, estimated)
		return estimated, 0, nil
	}

	ok, err := PreDeduct(ctx, tenantID, estimated, requestID, modelName)
	if !ok {
		return 0, 0, err
	}
	return estimated, estimated, nil
}

// shouldTrustBypass 信任旁路判定（全部满足才放行）：
//  1. 估算额为正（0/负值无意义）
//  2. 阈值开启（sys_options billing_trust_balance_threshold，<=0 = 显式禁用）
//  3. token/tiered 计费——formula（整体系数可能含按次高价组件）、per_request（按次定价
//     本就精确全额）、per_second/special（媒体任务）不旁路
//  4. 可用余额（余额-冻结）> 阈值（轻量读，失败/缺失不旁路，走正常冻结 fail-safe）
func shouldTrustBypass(ctx context.Context, tenantID int64, modelName string, estimated float64) bool {
	if estimated <= 0 {
		return false
	}
	threshold := lcommon.Config().GetFloat(ctx, consts.OptionKeyTrustBalanceThreshold)
	if threshold <= 0 {
		return false
	}
	pricing, err := GetModelPrice(ctx, tenantID, modelName) // 600s 定价缓存，二次读取开销可忽略
	if err != nil {
		return false
	}
	switch pricing.BillingMode {
	case "token", "tiered":
	default:
		return false
	}
	avail, ok := availableBalanceLight(ctx, tenantID)
	if !ok {
		return false
	}
	return avail.GreaterThan(NewFromFloat(threshold))
}

func (b *BillingProviderImpl) Settle(ctx context.Context, tenantID, userID, apiKeyID, channelID int64, modelName, requestID, relayMode string, usage *common.Usage, preDeductAmount float64, projectID int64, billAt time.Time) (*common.SettlementResult, error) {
	inputTokens, outputTokens := 0, 0
	if usage != nil {
		inputTokens = usage.PromptTokens
		outputTokens = usage.CompletionTokens
	}
	result, err := Settle(ctx, tenantID, userID, apiKeyID, channelID, modelName, requestID, relayMode, inputTokens, outputTokens, preDeductAmount, projectID, billAt)
	return toCommonSettlementResult(result), err
}

func (b *BillingProviderImpl) SettleWithUsage(ctx context.Context, tenantID, userID, apiKeyID, channelID int64,
	modelName, requestID, relayMode string,
	usage *common.Usage, preDeductAmount float64, relayInfo *common.RelayInfo) *common.SettlementResult {

	result, err := SettleWithUsage(ctx, tenantID, userID, apiKeyID, channelID, modelName, requestID, relayMode, usage, preDeductAmount, relayInfo)
	if err != nil {
		// 接口签名无 error 返回值，无法上抛；此处结算失败意味着预扣冻结金可能仍被冻结、
		// 未完成扣款/退款，必须记 Error 级日志告警，带上对账所需上下文以便人工/定时对账追回。
		g.Log().Errorf(ctx,
			"settle_with_usage failed, pre-deduct may be stuck frozen (needs reconciliation): request_id=%s tenant_id=%d model=%s pre_deduct=%.6f: %v",
			requestID, tenantID, modelName, preDeductAmount, err)
		return nil
	}
	return toCommonSettlementResult(result)
}

func (b *BillingProviderImpl) SettleFailed(ctx context.Context, tenantID int64, requestID string, preDeductAmount float64) error {
	return SettleFailed(ctx, tenantID, requestID, preDeductAmount)
}

func (b *BillingProviderImpl) SettleStreamInterrupted(ctx context.Context, tenantID, userID, apiKeyID, channelID int64, modelName, requestID, relayMode string, usage *common.Usage, preDeductAmount float64, projectID int64, imageCount int, billAt time.Time, headers http.Header, body []byte) (*common.SettlementResult, error) {
	// 直接透传完整 usage：流中断结算需计入 cache token（拆成 input/output 两数会丢 cache 明细）
	result, err := SettleStreamInterrupted(ctx, tenantID, userID, apiKeyID, channelID, modelName, requestID, relayMode, usage, preDeductAmount, projectID, imageCount, billAt, headers, body)
	return toCommonSettlementResult(result), err
}

func (b *BillingProviderImpl) CheckRateLimit(ctx context.Context, tenantID, userID, apiKeyID int64, keyQPS int) (bool, string, int, int, int64) {
	result := CheckRateLimitWithKeyLimit(ctx, LoadRateLimitConfig(ctx), tenantID, userID, apiKeyID, keyQPS)
	return result.Allowed, result.LimitLevel, result.Limit, result.Remaining, result.ResetAt
}

func (b *BillingProviderImpl) AcquireConcurrent(ctx context.Context, tenantID, userID, apiKeyID int64, modelName string) bool {
	return AcquireConcurrent(ctx, LoadRateLimitConfig(ctx), tenantID, userID, apiKeyID, modelName)
}

func (b *BillingProviderImpl) ReleaseConcurrent(ctx context.Context, tenantID, userID, apiKeyID int64, modelName string) {
	ReleaseConcurrent(ctx, tenantID, userID, apiKeyID, modelName)
}

func (b *BillingProviderImpl) AcquireApiKeyConcurrent(ctx context.Context, apiKeyID int64, limit int) bool {
	return AcquireApiKeyConcurrent(ctx, apiKeyID, limit)
}

func (b *BillingProviderImpl) ReleaseApiKeyConcurrent(ctx context.Context, apiKeyID int64) {
	ReleaseApiKeyConcurrent(ctx, apiKeyID)
}

func (b *BillingProviderImpl) CheckScope(scope string, relayMode string) bool {
	return CheckScope(scope, relayMode)
}

func (b *BillingProviderImpl) CheckIPWhitelist(whitelist string, clientIP string) bool {
	return CheckIPWhitelist(whitelist, clientIP)
}

func (b *BillingProviderImpl) CheckMemberQuota(ctx context.Context, tenantID, userID int64, preDeductAmount float64) error {
	return CheckMemberQuota(ctx, tenantID, userID, preDeductAmount)
}

func (b *BillingProviderImpl) CheckApiKeyQuota(ctx context.Context, apiKeyID int64, preDeductAmount float64) error {
	return CheckApiKeyQuota(ctx, apiKeyID, preDeductAmount)
}

func (b *BillingProviderImpl) IncrMemberQuotaUsed(ctx context.Context, tenantID, userID int64, amount float64) {
	IncrMemberQuotaUsed(ctx, tenantID, userID, amount)
}

func (b *BillingProviderImpl) IncrApiKeyQuotaUsed(ctx context.Context, apiKeyID int64, amount float64) {
	IncrApiKeyQuotaUsed(ctx, apiKeyID, amount)
}

func toCommonSettlementResult(result *SettlementResult) *common.SettlementResult {
	if result == nil {
		return nil
	}
	var inputCost, outputCost, cacheCreationCost, cacheReadCost float64
	if result.CostBreakdown != nil {
		inputCost = result.CostBreakdown.InputCost
		outputCost = result.CostBreakdown.OutputCost
		cacheCreationCost = result.CostBreakdown.CacheCreationCost
		cacheReadCost = result.CostBreakdown.CacheReadCost
	}
	return &common.SettlementResult{
		PreDeductAmount:   result.PreDeductAmount,
		BaseCost:          result.BaseCost,
		ActualCost:        result.ActualCost,
		RefundAmount:      result.RefundAmount,
		SupplementAmount:  result.SupplementAmount,
		BillingRecordID:   result.BillingRecordID,
		BillingSnapshot:   result.BillingSnapshot,
		BillingSummary:    result.BillingSummary,
		InputCost:         inputCost,
		OutputCost:        outputCost,
		CacheCreationCost: cacheCreationCost,
		CacheReadCost:     cacheReadCost,
		TotalCost:         result.ActualCost,
		ToolSurchargeCost: result.ToolSurchargeCost,
		BillingMode:       result.BillingMode,
		BillingSource:     result.BillingSource,
		RateMultiplier:    result.RateMultiplier,
		DuplicateSkip:     result.DuplicateSkip,
	}
}
