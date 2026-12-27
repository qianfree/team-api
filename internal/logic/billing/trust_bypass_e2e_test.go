//go:build integration

// 预扣信任旁路 + 估算降额端到端验证（进程内直调 logic，连真实 DB/Redis）：
// 建 token 定价模型 → 布景钱包余额 → PreDeductWithTrust 各分支
// （旁路命中 / 低余额冻结 / 非文本模式不旁路 / 余额不足拒绝）→ 清理。
// 覆盖估算新口径（输入全额 + 输出上限 ×20%）与双金额返回契约。
package billing_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"

	"github.com/qianfree/team-api/api/admin/v1"
	"github.com/qianfree/team-api/internal/dao"
	_ "github.com/qianfree/team-api/internal/logic"
	"github.com/qianfree/team-api/internal/logic/billing"
	"github.com/qianfree/team-api/internal/service"
	rcommon "github.com/qianfree/team-api/relay/common"
)

func TestPreDeductWithTrustE2E(t *testing.T) {
	ctx := context.Background()
	modelName := fmt.Sprintf("test-trust-bypass-%d", time.Now().UnixNano()/1e6)

	// 1. 建临时模型（token 计费、max_output_tokens=8192，测后删除）
	result, err := dao.MdlModels.Ctx(ctx).Data(g.Map{
		"model_id":           modelName,
		"model_name":         "信任旁路E2E测试",
		"category":           "chat",
		"status":             "active",
		"max_context_tokens": 128000,
		"max_output_tokens":  8192,
	}).Insert()
	if err != nil {
		t.Fatalf("建模型失败: %v", err)
	}
	modelDBID, _ := result.LastInsertId()
	defer func() {
		_, _ = dao.MdlModels.Ctx(ctx).Where("id", modelDBID).Delete()
	}()

	// 2. 保存 token 定价（input 3 / output 15 每 1M token）
	_, err = service.Admin().SetModelPricing(ctx, &v1.PricingSetReq{
		ModelID: modelDBID,
		Items: []v1.PricingItem{{
			BillingMode: "token",
			MinTokens:   0,
			InputPrice:  3,
			OutputPrice: 15,
		}},
	})
	if err != nil {
		t.Fatalf("保存 token 定价失败: %v", err)
	}
	defer func() {
		_, _ = dao.MdlPricing.Ctx(ctx).Where("model_id", modelDBID).Delete()
	}()

	// 假租户（不落库）：无租户独立价/折扣，定价走平台锚点，乘数链可从 PricingResult 精确复算。
	// 钱包 hash 由测试直接布景/清理，不触碰任何真实租户资金。
	const tenantID int64 = 880001
	walletKey := fmt.Sprintf("wallet:v2:%d", tenantID)
	activeSetKey := fmt.Sprintf("prededuct_active:%d", tenantID)
	cleanup := func() {
		_, _ = g.Redis().Do(ctx, "DEL", walletKey, activeSetKey)
		_, _ = g.Redis().Do(ctx, "SREM", "wallet_dirty_tenants", tenantID)
	}
	defer cleanup()

	seedWallet := func(balanceMicro int64) {
		cleanup()
		if _, err := g.Redis().Do(ctx, "HSET", walletKey,
			"balance", balanceMicro, "frozen_balance", 0, "total_consumed", 0, "ver", 0); err != nil {
			t.Fatalf("seed wallet: %v", err)
		}
	}
	walletFrozenMicro := func() int64 {
		v, err := g.Redis().Do(ctx, "HGET", walletKey, "frozen_balance")
		if err != nil {
			t.Fatalf("read frozen: %v", err)
		}
		return v.Int64()
	}

	pricing, err := billing.GetModelPrice(ctx, tenantID, modelName)
	if err != nil {
		t.Fatalf("读取定价失败: %v", err)
	}
	mul := pricing.TenantMultiplier * pricing.TimeMultiplier
	if pricing.TimeMultiplier <= 0 {
		mul = pricing.TenantMultiplier
	}

	// 3. 估算口径：输入 10000 全额 + 模型上限 8192 输出 ×20%（未传 max_tokens 按模型上限）
	//    全额输出 = 8192×15/1e6 = 0.12288；估算 = (10000×3 + 8192×15×0.2)/1e6 × mul
	estimated, err := billing.EstimatePreDeductAmount(ctx, tenantID, modelName, 1, 10000, 0, false, nil, nil)
	if err != nil {
		t.Fatalf("预扣估算失败: %v", err)
	}
	expected := math.Ceil((10000*3.0+8192*15.0*0.2)/1e6*mul*1e6) / 1e6
	if estimated <= 0 || math.Abs(estimated-expected) > 1e-9 {
		t.Fatalf("估算金额异常: got %v want %v（mul=%v）", estimated, expected, mul)
	}

	provider := billing.NewBillingProvider()

	// 4. 旁路命中：余额 50 > 默认阈值 30 → 不冻结，返回 (估算额, 0)
	seedWallet(50_000_000)
	est, frozen, err := provider.PreDeductWithTrust(ctx, tenantID, modelName, 1, 10000, 0, "trust-e2e-bypass", nil, nil, true)
	if err != nil {
		t.Fatalf("旁路放行失败: %v", err)
	}
	if frozen != 0 {
		t.Fatalf("旁路时冻结额应为 0，got %v", frozen)
	}
	if math.Abs(est-estimated) > 1e-9 {
		t.Fatalf("旁路时估算额应等于估算值: got %v want %v", est, estimated)
	}
	if f := walletFrozenMicro(); f != 0 {
		t.Fatalf("旁路时钱包 frozen 不得变化，got %d micro", f)
	}
	if n, _ := g.Redis().Do(ctx, "EXISTS", "prededuct:v2:trust-e2e-bypass"); n.Int64() != 0 {
		t.Fatal("旁路时不得写预扣 hash")
	}

	// 5. 低余额（20 < 30）：不旁路，正常冻结，返回 (估算额, 估算额)
	seedWallet(20_000_000)
	est, frozen, err = provider.PreDeductWithTrust(ctx, tenantID, modelName, 1, 10000, 0, "trust-e2e-freeze", nil, nil, true)
	if err != nil {
		t.Fatalf("低余额冻结失败: %v", err)
	}
	if frozen <= 0 || math.Abs(frozen-estimated) > 1e-9 {
		t.Fatalf("低余额应全额冻结: frozen=%v estimated=%v", frozen, estimated)
	}
	if f := walletFrozenMicro(); billing.FromMicro(f).Sub(billing.NewFromFloat(frozen)).Abs().GreaterThan(billing.NewFromFloat(0.000001)) {
		t.Fatalf("钱包 frozen 与返回冻结额不一致: %d micro vs %v", f, frozen)
	}
	_ = est

	// 6. 非文本模式（trustEligible=false）：余额充足也不旁路
	seedWallet(50_000_000)
	_, frozen, err = provider.PreDeductWithTrust(ctx, tenantID, modelName, 1, 10000, 0, "trust-e2e-notext", nil, nil, false)
	if err != nil {
		t.Fatalf("非文本模式冻结失败: %v", err)
	}
	if frozen <= 0 {
		t.Fatal("非文本模式（图片/音频等）不得旁路，必须冻结")
	}

	// 7. 余额低于估算额：拒绝（ErrInsufficientBalance），不动资金
	seedWallet(10_000) // 0.01 < 估算 0.054...
	_, _, err = provider.PreDeductWithTrust(ctx, tenantID, modelName, 1, 10000, 0, "trust-e2e-poor", nil, nil, true)
	if !errors.Is(err, rcommon.ErrInsufficientBalance) {
		t.Fatalf("余额不足应返回 ErrInsufficientBalance，got %v", err)
	}
	if f := walletFrozenMicro(); f != 0 {
		t.Fatalf("拒绝时不得冻结，got %d micro", f)
	}
}
