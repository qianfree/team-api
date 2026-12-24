package billing

import (
	"fmt"
	"math"
	"testing"

	"github.com/shopspring/decimal"

	rcommon "github.com/qianfree/team-api/relay/common"
	rdto "github.com/qianfree/team-api/relay/dto"
)

const eps = 1e-10

func assertFloat(t *testing.T, got, want float64, label string) {
	t.Helper()
	if math.Abs(got-want) > eps {
		t.Errorf("%s: got %.15f, want %.15f (delta %.15e)", label, got, want, got-want)
	}
}

// assertDecimal 比较 decimal 结果与期望的 float 值（decimal 化后计算函数的断言辅助）。
func assertDecimal(t *testing.T, got decimal.Decimal, want float64, label string) {
	t.Helper()
	if math.Abs(got.InexactFloat64()-want) > eps {
		t.Errorf("%s: got %s, want %.15f", label, got.String(), want)
	}
}

// ─── AvailableBalance ────────────────────────────────────────────────

func TestAvailableBalance(t *testing.T) {
	tests := []struct {
		name    string
		balance float64
		frozen  float64
		want    float64
	}{
		{"normal", 100.0, 10.0, 90.0},
		{"no frozen", 50.0, 0.0, 50.0},
		{"all frozen", 50.0, 50.0, 0.0},
		{"over frozen", 50.0, 60.0, -10.0},
		{"zero balance", 0.0, 0.0, 0.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &WalletInfo{Balance: tt.balance, FrozenBalance: tt.frozen}
			got := AvailableBalance(w)
			assertFloat(t, got, tt.want, "AvailableBalance")
		})
	}
}

func TestAvailableBalance_NilPanic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("expected panic for nil WalletInfo, but did not panic")
		}
	}()
	_ = AvailableBalance(nil)
}

// ─── calculateTieredCostFromTiers ────────────────────────────────────
// 核心阶梯定价计算逻辑的单元测试

func ptrInt64(v int64) *int64 { return &v }

func ptrFloat64(v float64) *float64 { return &v }

func TestCalculateTieredCostFromTiers_EmptyTiers(t *testing.T) {
	got := calculateTieredCostFromTiers(nil, 1000, true)
	if got != 0 {
		t.Errorf("expected 0 for nil tiers, got %f", got)
	}
	got = calculateTieredCostFromTiers([]PricingTierRow{}, 1000, true)
	if got != 0 {
		t.Errorf("expected 0 for empty tiers, got %f", got)
	}
}

func TestCalculateTieredCostFromTiers_ZeroOrNegativeTokens(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
	}
	for _, tokens := range []int{0, -1, -1000} {
		got := calculateTieredCostFromTiers(tiers, tokens, true)
		if got != 0 {
			t.Errorf("expected 0 for tokens=%d, got %f", tokens, got)
		}
	}
}

func TestCalculateTieredCostFromTiers_SingleTier_WithMax(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
	}

	tests := []struct {
		tokens  int
		isInput bool
		want    float64
	}{
		{50_000, true, 50_000.0 / 1_000_000 * 5.0},
		{50_000, false, 50_000.0 / 1_000_000 * 15.0},
		{100_000, true, 100_000.0 / 1_000_000 * 5.0},
		{1, true, 1.0 / 1_000_000 * 5.0},
	}
	for _, tt := range tests {
		name := fmt.Sprintf("tokens=%d_isInput=%v", tt.tokens, tt.isInput)
		t.Run(name, func(t *testing.T) {
			got := calculateTieredCostFromTiers(tiers, tt.tokens, tt.isInput)
			assertFloat(t, got, tt.want, "cost")
		})
	}
}

func TestCalculateTieredCostFromTiers_SingleTier_NilMax(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: nil, InputPrice: 10.0, OutputPrice: 30.0},
	}

	got := calculateTieredCostFromTiers(tiers, 1_000_000, true)
	assertFloat(t, got, 10.0, "1M tokens")

	got = calculateTieredCostFromTiers(tiers, 100_000_000, true)
	assertFloat(t, got, 1000.0, "100M tokens")
}

func TestCalculateTieredCostFromTiers_TwoTiers(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: 100_000, MaxTokens: ptrInt64(500_000), InputPrice: 3.0, OutputPrice: 10.0},
	}

	// 50K: 命中第一档，全量按 $5/1M
	got := calculateTieredCostFromTiers(tiers, 50_000, true)
	assertFloat(t, got, 50_000.0/1_000_000*5.0, "50K input")

	// 200K: 命中第二档，全量按 $3/1M（非分段累进）
	got = calculateTieredCostFromTiers(tiers, 200_000, true)
	assertFloat(t, got, 200_000.0/1_000_000*3.0, "200K input")

	// 500K: 命中第二档，全量按 $3/1M
	got = calculateTieredCostFromTiers(tiers, 500_000, true)
	assertFloat(t, got, 500_000.0/1_000_000*3.0, "500K input")
}

func TestCalculateTieredCostFromTiers_ThreeTiers_WithOpenEnd(t *testing.T) {
	max128 := int64(128_000)
	max1M := int64(1_000_000)
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: &max128, InputPrice: 3.0, OutputPrice: 15.0},
		{MinTokens: max128, MaxTokens: &max1M, InputPrice: 2.0, OutputPrice: 10.0},
		{MinTokens: max1M, MaxTokens: nil, InputPrice: 1.0, OutputPrice: 5.0},
	}

	// 50K: 命中第一档，全量按 $3/1M
	got := calculateTieredCostFromTiers(tiers, 50_000, true)
	assertFloat(t, got, 50_000.0/1_000_000*3.0, "50K")

	// 500K: 命中第二档，全量按 $2/1M
	got = calculateTieredCostFromTiers(tiers, 500_000, true)
	assertFloat(t, got, 500_000.0/1_000_000*2.0, "500K")

	// 2M: 命中第三档，全量按 $1/1M
	got = calculateTieredCostFromTiers(tiers, 2_000_000, true)
	assertFloat(t, got, 2_000_000.0/1_000_000*1.0, "2M")
}

func TestCalculateTieredCostFromTiers_ExactBoundary(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(1000), InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: 1000, MaxTokens: ptrInt64(5000), InputPrice: 3.0, OutputPrice: 10.0},
	}

	// 恰好等于第二档 min_tokens=1000：区间 [min, max) 语义命中第二档，全量按 $3/1M
	got := calculateTieredCostFromTiers(tiers, 1000, true)
	assertFloat(t, got, 1000.0/1_000_000*3.0, "1000 boundary")

	// 5000: 命中第二档，全量按 $3/1M
	got = calculateTieredCostFromTiers(tiers, 5000, true)
	assertFloat(t, got, 5000.0/1_000_000*3.0, "5000 boundary")
}

func TestCalculateTieredCostFromTiers_InputVsOutput(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
	}

	inputCost := calculateTieredCostFromTiers(tiers, 50_000, true)
	outputCost := calculateTieredCostFromTiers(tiers, 50_000, false)

	expectedRatio := 15.0 / 5.0
	actualRatio := outputCost / inputCost
	if math.Abs(actualRatio-expectedRatio) > eps {
		t.Errorf("expected output/input ratio %.2f, got %.10f", expectedRatio, actualRatio)
	}
}

func TestCalculateTieredCostFromTiers_SkipDegenerateTier(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(1000), InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: 1000, MaxTokens: ptrInt64(1000), InputPrice: 99.0, OutputPrice: 99.0},
		{MinTokens: 1000, MaxTokens: ptrInt64(5000), InputPrice: 3.0, OutputPrice: 10.0},
	}

	// 3000: 命中第三档（同 min_tokens=1000 的退化档被后档覆盖），全量按 $3/1M
	got := calculateTieredCostFromTiers(tiers, 3000, true)
	assertFloat(t, got, 3000.0/1_000_000*3.0, "3000 tokens")
}

func TestCalculateTieredCostFromTiers_TokensExceedAllTiers(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(1000), InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: 1000, MaxTokens: ptrInt64(5000), InputPrice: 3.0, OutputPrice: 10.0},
	}

	// 10K 超出末档 max_tokens=5000（配置缺口）：仍按命中的最后一档全量计费，不漏计
	got := calculateTieredCostFromTiers(tiers, 10_000, true)
	assertFloat(t, got, 10_000.0/1_000_000*3.0, "10K exceeds all")
}

func TestCalculateTieredCostFromTiers_SingleToken(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 30.0, OutputPrice: 60.0},
	}
	got := calculateTieredCostFromTiers(tiers, 1, true)
	assertFloat(t, got, 1.0/1_000_000*30.0, "1 token")
}

func TestCalculateTieredCostFromTiers_ZeroPrice(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 0.0, OutputPrice: 0.0},
	}
	got := calculateTieredCostFromTiers(tiers, 50_000, true)
	if got != 0 {
		t.Errorf("expected 0 cost for zero-price tier, got %f", got)
	}
}

func TestCalculateTieredCostFromTiers_MixedZeroAndNonZeroTiers(t *testing.T) {
	// First tier free, second tier paid
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(10_000), InputPrice: 0.0, OutputPrice: 0.0},
		{MinTokens: 10_000, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
	}

	// 5K: 命中免费档，全量免费
	got := calculateTieredCostFromTiers(tiers, 5_000, true)
	assertFloat(t, got, 0.0, "5K all free")

	// 50K: 命中付费档，全量 50K 按 $5/1M（不再有 10K 免费部分）
	got = calculateTieredCostFromTiers(tiers, 50_000, true)
	assertFloat(t, got, 50_000.0/1_000_000*5.0, "50K mixed")
}

func TestCalculateTieredCostFromTiers_TableDriven(t *testing.T) {
	max1K := int64(1000)
	max5K := int64(5000)
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: &max1K, InputPrice: 10.0, OutputPrice: 30.0},
		{MinTokens: max1K, MaxTokens: &max5K, InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: max5K, MaxTokens: nil, InputPrice: 2.0, OutputPrice: 8.0},
	}

	tests := []struct {
		name    string
		tokens  int
		isInput bool
		want    float64
	}{
		{"1 token input", 1, true, 1.0 / 1e6 * 10},
		{"1K exactly input hits tier2", 1000, true, 1000.0 / 1e6 * 5},
		{"3K input hits tier2 all at tier2", 3000, true, 3000.0 / 1e6 * 5},
		{"5K boundary input hits tier3", 5000, true, 5000.0 / 1e6 * 2},
		{"20K input hits tier3 all at tier3", 20000, true, 20000.0 / 1e6 * 2},
		{"1K output hits tier2", 1000, false, 1000.0 / 1e6 * 15},
		{"3K output hits tier2 all at tier2", 3000, false, 3000.0 / 1e6 * 15},
		{"0 tokens", 0, true, 0},
		{"negative tokens", -100, true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateTieredCostFromTiers(tiers, tt.tokens, tt.isInput)
			assertFloat(t, got, tt.want, "cost")
		})
	}
}

// TestEffectiveCachePrices_Tiered 档内缓存价三元组的回退与推导：
// 档内重定 5m 基准价时 1h 未显式配置须按本档 5m ×1.6 推导（锚点 1h 价相对
// 新档基准无意义），锚点兜底仅在档内未配置时生效
func TestEffectiveCachePrices_Tiered(t *testing.T) {
	anchorRead, anchor5m, anchor1h := 0.1, 3.75, 6.0 // 锚点：显式 1h 价 6（≠ 3.75×1.6）

	tests := []struct {
		name     string
		tiers    []PricingTierRow
		wantRead float64
		want5m   float64
		want1h   float64
	}{
		{
			name: "档内配 5m 未配 1h，按本档 5m×1.6 推导而非锚点",
			tiers: []PricingTierRow{{
				MinTokens:          0,
				CacheCreationPrice: ptrFloat64(7.5),
			}},
			wantRead: anchorRead, want5m: 7.5, want1h: 12.0, // 7.5×1.6=12，不是锚点 6
		},
		{
			name: "档内显式 1h 价胜出",
			tiers: []PricingTierRow{{
				MinTokens:            0,
				CacheCreationPrice:   ptrFloat64(7.5),
				CacheCreation1hPrice: ptrFloat64(9.0),
			}},
			wantRead: anchorRead, want5m: 7.5, want1h: 9.0,
		},
		{
			name: "档内未配置回退锚点（存量阶梯数据口径不变）",
			tiers: []PricingTierRow{{
				MinTokens:   0,
				InputPrice:  5.0,
				OutputPrice: 15.0,
			}},
			wantRead: anchorRead, want5m: anchor5m, want1h: anchor1h,
		},
		{
			name:     "档内缓存读价覆盖",
			tiers:    []PricingTierRow{{MinTokens: 0, CacheReadPrice: ptrFloat64(0.05)}},
			wantRead: 0.05, want5m: anchor5m, want1h: anchor1h,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &PricingResult{
				BillingMode:          "tiered",
				CacheReadPrice:       anchorRead,
				CacheCreation5mPrice: anchor5m,
				CacheCreation1hPrice: anchor1h,
				CustomTiers:          tt.tiers,
			}
			read, c5m, c1h := effectiveCachePrices(p, 1_000_000)
			assertFloat(t, read, tt.wantRead, "read")
			assertFloat(t, c5m, tt.want5m, "creation5m")
			assertFloat(t, c1h, tt.want1h, "creation1h")
		})
	}

	// 非 tiered 模式恒用锚点价（档内字段不参与）
	p := &PricingResult{
		BillingMode:          "token",
		CacheReadPrice:       anchorRead,
		CacheCreation5mPrice: anchor5m,
		CacheCreation1hPrice: anchor1h,
		CustomTiers:          []PricingTierRow{{MinTokens: 0, CacheReadPrice: ptrFloat64(0.05), CacheCreationPrice: ptrFloat64(7.5)}},
	}
	read, c5m, c1h := effectiveCachePrices(p, 1_000_000)
	assertFloat(t, read, anchorRead, "token read")
	assertFloat(t, c5m, anchor5m, "token creation5m")
	assertFloat(t, c1h, anchor1h, "token creation1h")
}

// TestStripTierCacheAnchors 租户重定缓存价锚点时的平台档内缓存价剥离：
// 读/写体系独立剥离，创建体系任一键覆盖即整体系（5m+1h）剥离；
// 返回新切片不改入参（缓存共享安全）；无覆盖时原样返回
func TestStripTierCacheAnchors(t *testing.T) {
	read := 0.1
	c5m := 3.75
	c1h := 6.0
	tiers := []PricingTierRow{
		{MinTokens: 0, CacheReadPrice: &read, CacheCreationPrice: &c5m},
		{MinTokens: 100_000, CacheReadPrice: &read, CacheCreationPrice: &c5m, CacheCreation1hPrice: &c1h},
	}

	got := stripTierCacheAnchors(tiers, true, false)
	for i, tier := range got {
		if tier.CacheReadPrice != nil {
			t.Errorf("tier[%d] 读价未剥离: %+v", i, tier.CacheReadPrice)
		}
		if tier.CacheCreationPrice != &c5m {
			t.Errorf("tier[%d] 创建价不应剥离（仅读锚点）", i)
		}
	}
	if got[1].CacheCreation1hPrice != &c1h {
		t.Error("tier[1] 1h 价不应剥离（仅读锚点）")
	}

	got = stripTierCacheAnchors(tiers, false, true)
	for i, tier := range got {
		if tier.CacheReadPrice == nil {
			t.Errorf("tier[%d] 读价不应剥离（仅写锚点）", i)
		}
		if tier.CacheCreationPrice != nil || tier.CacheCreation1hPrice != nil {
			t.Errorf("tier[%d] 创建价未整体系剥离: %+v", i, tier)
		}
	}

	// 入参不被修改（剥离返回新切片）
	if tiers[0].CacheReadPrice == nil || tiers[1].CacheCreation1hPrice == nil {
		t.Error("入参 tiers 被就地修改")
	}
	// 无覆盖原样返回（同一切片，避免无谓分配）
	if same := stripTierCacheAnchors(tiers, false, false); &same[0] != &tiers[0] {
		t.Error("无覆盖时应原样返回入参切片")
	}
	if got := stripTierCacheAnchors(nil, true, true); got != nil {
		t.Error("nil tiers 应返回 nil")
	}
}

// TestCalculateTieredCostFromTiersByInput 选档依据与计费数量分离语义：
// 档位由完整输入长度（tierInputTokens）决定，计费按实际 token 数（tokens）。
func TestCalculateTieredCostFromTiersByInput(t *testing.T) {
	tiers := []PricingTierRow{
		{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
		{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3.0, OutputPrice: 10.0},
	}

	tests := []struct {
		name            string
		tokens          int
		tierInputTokens int
		isInput         bool
		want            float64
	}{
		// 长输入短输出：输出也按第二档计价（旧逻辑误按输出数命中第一档）
		{"200K prompt bills 50K output at tier2", 50_000, 200_000, false, 50_000.0 / 1e6 * 10.0},
		// 短输入长输出：输出长度不参与选档，仍按第一档计价
		{"10K prompt keeps 150K output at tier1", 150_000, 10_000, false, 150_000.0 / 1e6 * 15.0},
		// 缓存扣减后 baseInput 很小，选档仍按完整输入长度命中第二档
		{"50K base input within 200K prompt hits tier2", 50_000, 200_000, true, 50_000.0 / 1e6 * 3.0},
		// 选档依据恰好等于档位 min_tokens：[min, max) 区间语义命中该档
		{"tierInput exactly at tier2 min hits tier2", 100_000, 100_000, true, 100_000.0 / 1e6 * 3.0},
		// 计费数量为 0 不计费（即便选档依据命中高档）
		{"zero billed tokens costs nothing", 0, 200_000, false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateTieredCostFromTiersByInput(tiers, tt.tokens, tt.tierInputTokens, tt.isInput)
			assertFloat(t, got, tt.want, "cost")
		})
	}
}

// ─── EstimatePreDeductAmount 逻辑验证 ────────────────────────────────

func TestValidatePricingConfigured(t *testing.T) {
	tests := []struct {
		name    string
		pricing *PricingResult
		wantErr bool
	}{
		{
			name:    "per_request 零价拒绝",
			pricing: &PricingResult{BillingMode: "per_request", PerRequestPrice: 0},
			wantErr: true,
		},
		{
			name:    "per_request 有价放行",
			pricing: &PricingResult{BillingMode: "per_request", PerRequestPrice: 0.05},
			wantErr: false,
		},
		{
			name:    "token 双零无阶梯拒绝",
			pricing: &PricingResult{BillingMode: "token", InputPrice: 0, OutputPrice: 0},
			wantErr: true,
		},
		{
			name:    "token 仅 OutputPrice 放行（输入免费合法）",
			pricing: &PricingResult{BillingMode: "token", InputPrice: 0, OutputPrice: 8.0},
			wantErr: false,
		},
		{
			name:    "tiered 双零但有自定义阶梯放行",
			pricing: &PricingResult{BillingMode: "tiered", CustomTiers: []PricingTierRow{{MinTokens: 0, InputPrice: 1.0}}},
			wantErr: false,
		},
		{
			// 平台阶梯兜底使 CustomTiers 恒非空，全 0 价阶梯不得视为「已配置」放行（免费使用）
			name:    "tiered 双零且阶梯全 0 价拒绝",
			pricing: &PricingResult{BillingMode: "tiered", CustomTiers: []PricingTierRow{{MinTokens: 0, InputPrice: 0, OutputPrice: 0}, {MinTokens: 100, InputPrice: 0, OutputPrice: 0}}},
			wantErr: true,
		},
		{
			name:    "tiered 双零但阶梯任一档有正价放行",
			pricing: &PricingResult{BillingMode: "tiered", CustomTiers: []PricingTierRow{{MinTokens: 0, InputPrice: 0, OutputPrice: 0}, {MinTokens: 100, OutputPrice: 10.0}}},
			wantErr: false,
		},
		{
			// special 与 per_second 同走矩阵校验：token 价全 0 不构成「已配置」
			name:    "special 空矩阵拒绝（防 fail-closed 误放行）",
			pricing: &PricingResult{BillingMode: BillingModeSpecial},
			wantErr: true,
		},
		{
			name:    "special 有矩阵放行",
			pricing: &PricingResult{BillingMode: BillingModeSpecial, PerSecondPrices: map[string]float64{"*": 0.35}},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePricingConfigured(tt.pricing, "test-model")
			if (err != nil) != tt.wantErr {
				t.Errorf("validatePricingConfigured() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestPreDeductMinFloor(t *testing.T) {
	cost := 0.00001
	if cost < 0.001 {
		cost = 0.001
	}
	if cost != 0.001 {
		t.Errorf("expected floor at 0.001, got %f", cost)
	}
}

func TestPreDeductRounding(t *testing.T) {
	cost := 0.0012345
	rounded := math.Ceil(cost*1_000_000) / 1_000_000
	want := 0.001235
	assertFloat(t, rounded, want, "rounding")
}

func TestPreDeductRounding_ExactValue(t *testing.T) {
	cost := 0.0050000
	rounded := math.Ceil(cost*1_000_000) / 1_000_000
	assertFloat(t, rounded, 0.005, "exact")
}

func TestPreDeductRounding_AlreadyCeiled(t *testing.T) {
	cost := 0.123456
	rounded := math.Ceil(cost*1_000_000) / 1_000_000
	assertFloat(t, rounded, 0.123456, "already ceiled")
}

// estimateTokenModePreDeduct 预扣组合口径：输入侧全额 + 输出侧 × preDeductOutputRatio。
// InputCost/OutputCost 为 computeCost 产出的已乘租户×时段乘数分项，纯组合函数只验证比例。
func TestEstimateTokenModePreDeduct(t *testing.T) {
	tests := []struct {
		name string
		bd   *CostBreakdown
		want float64
	}{
		{"输入全额加输出两成", &CostBreakdown{InputCost: 1.0, OutputCost: 4.0}, 1.8},
		{"仅输入", &CostBreakdown{InputCost: 0.5}, 0.5},
		{"仅输出（零输入价合法）", &CostBreakdown{OutputCost: 5.0}, 1.0},
		{"全零", &CostBreakdown{}, 0},
		{"高输出价场景显著降额", &CostBreakdown{InputCost: 2.0, OutputCost: 60.0}, 14.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertFloat(t, estimateTokenModePreDeduct(tt.bd), tt.want, tt.name)
		})
	}
}

// ─── PricingResult 结构体验证 ────────────────────────────────────────

func TestPricingResult_Defaults(t *testing.T) {
	p := &PricingResult{}
	if p.Currency != "" {
		t.Errorf("expected empty currency, got %q", p.Currency)
	}
	if p.TenantMultiplier != 0 {
		t.Errorf("expected zero tenant multiplier, got %f", p.TenantMultiplier)
	}
}

// ─── CostBreakdown 结构体验证 ────────────────────────────────────────

func TestCostBreakdown_Fields(t *testing.T) {
	cb := &CostBreakdown{
		BaseCost:         0.5,
		InputCost:        0.3,
		OutputCost:       0.2,
		TotalCost:        0.5,
		InputTokens:      1000,
		OutputTokens:     500,
		BillingMode:      "token",
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}
	if cb.TotalCost != cb.BaseCost {
		t.Errorf("TotalCost %f != BaseCost %f when multiplier=1.0", cb.TotalCost, cb.BaseCost)
	}
	if cb.InputCost+cb.OutputCost != cb.TotalCost {
		t.Errorf("InputCost + OutputCost != TotalCost")
	}
}

func TestCostBreakdown_PerRequest(t *testing.T) {
	cb := &CostBreakdown{
		BaseCost:        0.05,
		TotalCost:       0.05,
		BillingMode:     "per_request",
		PerRequestPrice: 0.05,
		InputTokens:     100,
		OutputTokens:    50,
	}
	if cb.TotalCost != cb.PerRequestPrice {
		t.Errorf("per_request billing: TotalCost should equal PerRequestPrice")
	}
	if cb.InputTokens != 100 || cb.OutputTokens != 50 {
		t.Error("token counts should be recorded even in per_request mode")
	}
}

func TestCostBreakdown_CacheCosts(t *testing.T) {
	cb := &CostBreakdown{
		CacheCreationTokens: 500,
		CacheReadTokens:     2000,
		CacheCreationCost:   0.005,
		CacheReadCost:       0.002,
	}
	if cb.CacheCreationTokens+cb.CacheReadTokens != 2500 {
		t.Errorf("total cache tokens mismatch")
	}
	if cb.CacheCreationCost <= 0 || cb.CacheReadCost <= 0 {
		t.Error("cache costs should be positive when cache tokens > 0")
	}
}

func TestCostBreakdown_WithTenantMultiplier(t *testing.T) {
	baseCost := 0.5
	tenantMultiplier := 0.8 // 20% discount
	cb := &CostBreakdown{
		BaseCost:         baseCost,
		InputCost:        0.3 * tenantMultiplier,
		OutputCost:       0.2 * tenantMultiplier,
		TotalCost:        baseCost * tenantMultiplier,
		TenantMultiplier: tenantMultiplier,
	}
	assertFloat(t, cb.TotalCost, 0.4, "TotalCost with 0.8 multiplier")
	assertFloat(t, cb.InputCost, 0.24, "InputCost with 0.8 multiplier")
	assertFloat(t, cb.OutputCost, 0.16, "OutputCost with 0.8 multiplier")
}

// ─── computeCost — 完整计费计算单元测试 ──────────────────────────────
// 测试从 PricingResult 直接计算费用，覆盖三种计费模式、租户倍率、cache token 等

func TestComputeCost_TokenMode(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:       30.0, // $30/1M tokens
		OutputPrice:      60.0, // $60/1M tokens
		BillingMode:      "token",
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}

	cb := computeCost(pricing, 1000, 500, nil, 1)

	// 1000/1M * 30 = 0.03, 500/1M * 60 = 0.03, total = 0.06
	assertFloat(t, cb.InputCost, 0.03, "InputCost")
	assertFloat(t, cb.OutputCost, 0.03, "OutputCost")
	assertFloat(t, cb.TotalCost, 0.06, "TotalCost")
	assertFloat(t, cb.BaseCost, 0.06, "BaseCost")
	if cb.InputTokens != 1000 {
		t.Errorf("InputTokens = %d, want 1000", cb.InputTokens)
	}
	if cb.OutputTokens != 500 {
		t.Errorf("OutputTokens = %d, want 500", cb.OutputTokens)
	}
	if cb.Currency != "USD" {
		t.Errorf("Currency = %q, want USD", cb.Currency)
	}
}

func TestComputeCost_TokenMode_WithTenantMultiplier(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:       10.0,
		OutputPrice:      30.0,
		BillingMode:      "token",
		TenantMultiplier: 0.8, // 20% discount
		Currency:         "USD",
	}

	cb := computeCost(pricing, 100_000, 50_000, nil, 1)

	// input: 100K/1M * 10 = 1.0, output: 50K/1M * 30 = 1.5, base = 2.5
	// with 0.8 multiplier: total = 2.0
	assertFloat(t, cb.BaseCost, 2.5, "BaseCost (before multiplier)")
	assertFloat(t, cb.TotalCost, 2.0, "TotalCost (after 0.8 multiplier)")
	assertFloat(t, cb.InputCost, 0.8, "InputCost (1.0 * 0.8)")
	assertFloat(t, cb.OutputCost, 1.2, "OutputCost (1.5 * 0.8)")
}

func TestComputeCost_PerRequestMode(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "per_request",
		PerRequestPrice:  0.05,
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}

	cb := computeCost(pricing, 5000, 3000, nil, 1)

	// Per-request: cost is flat regardless of tokens
	assertFloat(t, cb.TotalCost, 0.05, "TotalCost (per_request)")
	assertFloat(t, cb.BaseCost, 0.05, "BaseCost")
	if cb.BillingMode != "per_request" {
		t.Errorf("BillingMode = %q, want per_request", cb.BillingMode)
	}
	if cb.InputTokens != 5000 {
		t.Errorf("InputTokens = %d, want 5000 (recorded even in per_request)", cb.InputTokens)
	}
}

func TestComputeCost_PerRequestMode_WithMultiplier(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "per_request",
		PerRequestPrice:  0.10,
		TenantMultiplier: 0.9,
		Currency:         "USD",
	}

	cb := computeCost(pricing, 100, 50, nil, 1)

	// BaseCost 保持折扣前单价，TotalCost = 单价 × 租户乘数 × 时段乘数
	// （此前按次计费不乘租户乘数，租户折扣对按次模型不生效，已对齐 token/tiered 口径）
	assertFloat(t, cb.TotalCost, 0.09, "per_request TotalCost")
	assertFloat(t, cb.BaseCost, 0.10, "per_request BaseCost")
}

func TestComputeCost_PerRequestMode_WithTimeMultiplier(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "per_request",
		PerRequestPrice:  0.10,
		TenantMultiplier: 0.9,
		TimeMultiplier:   0.5,
		Currency:         "USD",
	}

	cb := computeCost(pricing, 100, 50, nil, 1)
	assertFloat(t, cb.TotalCost, 0.045, "per_request TotalCost (tenant×time)")

	// 时段乘数零值兜底：视为 1.0，不得把费用清零
	pricing.TimeMultiplier = 0
	cb = computeCost(pricing, 100, 50, nil, 1)
	assertFloat(t, cb.TotalCost, 0.09, "per_request TotalCost (zero time multiplier fallback)")
}

func TestComputeCost_WithTimeMultiplier(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "token",
		InputPrice:       3.0,
		OutputPrice:      15.0,
		TenantMultiplier: 1.0,
		TimeMultiplier:   0.5,
		Currency:         "USD",
	}

	// 1M input + 1M output：默认价 18，闲时半价 9
	cb := computeCost(pricing, 1_000_000, 1_000_000, nil, 1)
	assertFloat(t, cb.InputCost, 1.5, "InputCost (time 0.5)")
	assertFloat(t, cb.OutputCost, 7.5, "OutputCost (time 0.5)")
	assertFloat(t, cb.TotalCost, 9.0, "TotalCost (time 0.5)")

	// 与租户乘数叠加：0.8 × 0.5 = 0.4
	pricing.TenantMultiplier = 0.8
	cb = computeCost(pricing, 1_000_000, 1_000_000, nil, 1)
	assertFloat(t, cb.TotalCost, 7.2, "TotalCost (tenant 0.8 × time 0.5)")

	// tiered 模式：阶梯小计 × 时段乘数
	tiered := &PricingResult{
		BillingMode:      "tiered",
		TenantMultiplier: 1.0,
		TimeMultiplier:   0.5,
		Currency:         "USD",
		CustomTiers: []PricingTierRow{
			{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
			{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3.0, OutputPrice: 10.0},
		},
	}
	// 输入 200K：命中第二档全量按 $3/1M = 0.6，半价 0.3
	cb = computeCost(tiered, 200_000, 0, nil, 1)
	assertFloat(t, cb.InputCost, 0.3, "tiered InputCost (time 0.5)")
	assertFloat(t, cb.TotalCost, 0.3, "tiered TotalCost (time 0.5)")
}

func TestComputeCost_TieredMode_WithCustomTiers(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "tiered",
		TenantMultiplier: 1.0,
		Currency:         "USD",
		CustomTiers: []PricingTierRow{
			{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
			{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3.0, OutputPrice: 10.0},
		},
	}

	cb := computeCost(pricing, 200_000, 50_000, nil, 1)

	// 输入长度 200K 使输入、输出都命中第二档；各自按实际 token 数计费。
	// Input: 200K × $3/1M = $0.6；Output: 50K × $10/1M = $0.5
	// Total: $1.1
	assertFloat(t, cb.InputCost, 0.6, "InputCost (tiered)")
	assertFloat(t, cb.OutputCost, 0.5, "OutputCost (tiered)")
	assertFloat(t, cb.TotalCost, 1.1, "TotalCost")
}

// TestComputeCost_TieredMode_CacheTokensCountTowardTier 阶梯选档按完整输入长度：
// 缓存 token 虽单独计价，但计入选档依据；两种协议口径下都应还原出完整 prompt 长度命中高档。
// 若选档漏加缓存 token（只按 baseInput），两协议都会误命中第一档（$5/$15），断言即失败。
func TestComputeCost_TieredMode_CacheTokensCountTowardTier(t *testing.T) {
	newTieredPricing := func() *PricingResult {
		return &PricingResult{
			BillingMode:      "tiered",
			TenantMultiplier: 1.0,
			Currency:         "USD",
			CacheReadPrice:   1.0,
			CustomTiers: []PricingTierRow{
				{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5.0, OutputPrice: 15.0},
				{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3.0, OutputPrice: 10.0},
			},
		}
	}

	// OpenAI 协议（CacheIncludedInPrompt=true）：prompt_tokens=200K 已含 150K 缓存读取，
	// baseInput 扣减为 50K，选档依据 = 50K + 150K = 200K 命中第二档
	usageOpenAI := &rcommon.Usage{
		PromptTokens:     200_000,
		CompletionTokens: 1_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens: 150_000,
		},
		CacheIncludedInPrompt: true,
	}
	cb := computeCost(newTieredPricing(), 200_000, 1_000, usageOpenAI, 1)
	// input: 50K × $3/1M（第二档）；output: 1K × $10/1M（第二档）
	assertFloat(t, cb.InputCost, 50_000.0/1e6*3.0, "InputCost (openai: tier by full prompt)")
	assertFloat(t, cb.OutputCost, 1_000.0/1e6*10.0, "OutputCost (openai: tier by full prompt)")

	// Claude 协议（CacheIncludedInPrompt=false）：input_tokens=50K 不含缓存，cacheRead=150K，
	// 选档依据 = 50K + 150K = 200K 同样命中第二档
	usageClaude := &rcommon.Usage{
		PromptTokens:     50_000,
		CompletionTokens: 1_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens: 150_000,
		},
		CacheIncludedInPrompt: false,
	}
	cb = computeCost(newTieredPricing(), 50_000, 1_000, usageClaude, 1)
	assertFloat(t, cb.InputCost, 50_000.0/1e6*3.0, "InputCost (claude: cache added to tier basis)")
	assertFloat(t, cb.OutputCost, 1_000.0/1e6*10.0, "OutputCost (claude: cache added to tier basis)")
}

func TestComputeCost_ZeroTokens(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:       30.0,
		OutputPrice:      60.0,
		BillingMode:      "token",
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}

	cb := computeCost(pricing, 0, 0, nil, 1)
	assertFloat(t, cb.TotalCost, 0.0, "zero tokens cost")
}

func TestComputeCost_WithCacheTokens(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:           10.0,
		OutputPrice:          30.0,
		CacheReadPrice:       1.0, // $1/1M cache read
		CacheCreationPrice:   2.5, // $2.5/1M cache creation（5m 基础价）
		CacheCreation5mPrice: 2.5, // 5m TTL 价格
		CacheCreation1hPrice: 4.0, // 1h TTL 价格（2.5 × 1.6）
		BillingMode:          "token",
		TenantMultiplier:     1.0,
		Currency:             "USD",
	}

	usage := &rcommon.Usage{
		PromptTokens:     10_000,
		CompletionTokens: 2_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:         5_000,
			CachedCreationTokens: 1_000,
		},
		CacheIncludedInPrompt: true,
	}

	cb := computeCost(pricing, 10_000, 2_000, usage, 1)

	// base input = 10K - 5K cache_read - 1K cache_creation = 4K
	// input cost: 4K/1M * 10 = 0.04
	assertFloat(t, cb.InputCost, 0.04, "InputCost (after cache deduction)")
	if cb.InputTokens != 4000 {
		t.Errorf("InputTokens = %d, want 4000 (after cache deduction)", cb.InputTokens)
	}

	// output cost: 2K/1M * 30 = 0.06
	assertFloat(t, cb.OutputCost, 0.06, "OutputCost")

	// cache read: 5K/1M * 1.0 = 0.005
	assertFloat(t, cb.CacheReadCost, 0.005, "CacheReadCost")

	// cache creation: 1K/1M * 2.5 = 0.0025
	assertFloat(t, cb.CacheCreationCost, 0.0025, "CacheCreationCost")

	// total = 0.04 + 0.06 + 0.005 + 0.0025 = 0.1075
	assertFloat(t, cb.TotalCost, 0.1075, "TotalCost (with cache)")
}

func TestComputeCost_CacheNotIncludedInPrompt(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:           10.0,
		OutputPrice:          30.0,
		CacheReadPrice:       1.0,
		CacheCreationPrice:   2.5,
		CacheCreation5mPrice: 2.5,
		CacheCreation1hPrice: 4.0,
		BillingMode:          "token",
		TenantMultiplier:     1.0,
		Currency:             "USD",
	}

	usage := &rcommon.Usage{
		PromptTokens:     10_000,
		CompletionTokens: 2_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:         5_000,
			CachedCreationTokens: 1_000,
		},
		CacheIncludedInPrompt: false,
	}

	cb := computeCost(pricing, 10_000, 2_000, usage, 1)

	// When cache NOT included in prompt, full prompt tokens are billed
	// input cost: 10K/1M * 10 = 0.10 (no deduction)
	assertFloat(t, cb.InputCost, 0.10, "InputCost (no cache deduction)")
	if cb.InputTokens != 10_000 {
		t.Errorf("InputTokens = %d, want 10000 (no cache deduction)", cb.InputTokens)
	}
}

func TestComputeCost_CacheWithTenantMultiplier(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:         10.0,
		OutputPrice:        0.0,
		CacheReadPrice:     2.0,
		CacheCreationPrice: 0.0,
		BillingMode:        "token",
		TenantMultiplier:   0.5, // 50% discount
		Currency:           "USD",
	}

	usage := &rcommon.Usage{
		PromptTokens:     10_000,
		CompletionTokens: 0,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens: 10_000,
		},
		CacheIncludedInPrompt: true,
	}

	cb := computeCost(pricing, 10_000, 0, usage, 1)

	// All input is cache, so base input tokens = 0
	// cache read: 10K/1M * 2.0 = 0.02, * 0.5 multiplier = 0.01
	assertFloat(t, cb.InputCost, 0.0, "InputCost (all cache)")
	assertFloat(t, cb.CacheReadCost, 0.01, "CacheReadCost (with 0.5 multiplier)")
	assertFloat(t, cb.TotalCost, 0.01, "TotalCost (cache only)")
}

// TestComputeCost_WithCacheWriteTokens OpenAI cache_write_tokens 独立计价：
// TestComputeCost_WithCacheWriteTokens OpenAI cache_write 并入创建桶计费（GPT-6 缓存写入场景）：
// 写 token 从 baseInput 扣减，按 CacheCreationPrice（5m 基础价）计价
func TestComputeCost_WithCacheWriteTokens(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:         10.0,
		OutputPrice:        0.0,
		CacheReadPrice:     1.0,
		CacheCreationPrice: 3.0, // $3/1M 创建/写入价（5m 基础价）
		BillingMode:        "token",
		TenantMultiplier:   1.0,
		Currency:           "USD",
	}
	pricing.CacheCreation5mPrice = pricing.CacheCreationPrice
	pricing.CacheCreation1hPrice = pricing.CacheCreationPrice * 1.6

	usage := &rcommon.Usage{
		PromptTokens:     10_000,
		CompletionTokens: 0,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:     4_000,
			CacheWriteTokens: 2_000,
		},
		CacheIncludedInPrompt: true,
	}

	cb := computeCost(pricing, 10_000, 0, usage, 1)

	// base input = 10K - 4K cache_read - 2K cache_write = 4K → 4K/1M×10 = 0.04
	assertFloat(t, cb.InputCost, 0.04, "InputCost (after cache write deduction)")
	if cb.InputTokens != 4000 {
		t.Errorf("InputTokens = %d, want 4000", cb.InputTokens)
	}
	// cache write 并入创建桶: 2K/1M × 3.0 = 0.006
	assertFloat(t, cb.CacheCreationCost, 0.006, "CacheCreationCost (merged write bucket)")
	if cb.CacheCreationTokens != 2000 {
		t.Errorf("CacheCreationTokens = %d, want 2000 (write merged)", cb.CacheCreationTokens)
	}
	// cache read: 4K/1M × 1.0 = 0.004
	assertFloat(t, cb.CacheReadCost, 0.004, "CacheReadCost")
	// total = 0.04 + 0.004 + 0.006 = 0.05
	assertFloat(t, cb.TotalCost, 0.05, "TotalCost (with cache write)")
}

// TestComputeCost_CacheWriteUnconfigured 未配置创建价（=0）时写 token 扣减后免费
// （与缓存读「未配置=扣减后免费」语义一致，用户选定口径）
func TestComputeCost_CacheWriteUnconfigured(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:         10.0,
		OutputPrice:        0.0,
		CacheReadPrice:     0.0,
		CacheCreationPrice: 0, // 未配置
		BillingMode:        "token",
		TenantMultiplier:   1.0,
		Currency:           "USD",
	}

	usage := &rcommon.Usage{
		PromptTokens: 10_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CacheWriteTokens: 2_000,
		},
		CacheIncludedInPrompt: true,
	}

	cb := computeCost(pricing, 10_000, 0, usage, 1)

	// base input = 10K - 2K = 8K → 0.08；写 token 免费
	assertFloat(t, cb.InputCost, 0.08, "InputCost (cache write deducted)")
	assertFloat(t, cb.CacheCreationCost, 0.0, "CacheCreationCost (unconfigured = free)")
	assertFloat(t, cb.TotalCost, 0.08, "TotalCost")
}

// TestComputeCost_CacheWriteWithMultiplier 写入（并入创建桶）同样乘租户乘数（与读/创建口径一致）
func TestComputeCost_CacheWriteWithMultiplier(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:         0.0,
		OutputPrice:        0.0,
		CacheCreationPrice: 2.0,
		BillingMode:        "token",
		TenantMultiplier:   0.5,
		Currency:           "USD",
	}
	pricing.CacheCreation5mPrice = pricing.CacheCreationPrice

	usage := &rcommon.Usage{
		PromptTokens: 5_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CacheWriteTokens: 5_000,
		},
		CacheIncludedInPrompt: true,
	}

	cb := computeCost(pricing, 5_000, 0, usage, 1)
	// 5K/1M × 2.0 × 0.5 = 0.005
	assertFloat(t, cb.CacheCreationCost, 0.005, "CacheCreationCost (with 0.5 multiplier)")
	assertFloat(t, cb.TotalCost, 0.005, "TotalCost")
}

// ─── resolveTokenCounts ─────────────────────────────────────────────

func TestResolveTokenCounts_NoUsage(t *testing.T) {
	baseIn, out, cr, cc5m, cc1h := resolveTokenCounts(&PricingResult{}, 1000, 500, nil)
	if baseIn != 1000 || out != 500 || cr != 0 || cc5m != 0 || cc1h != 0 {
		t.Errorf("expected (1000,500,0,0,0), got (%d,%d,%d,%d,%d)", baseIn, out, cr, cc5m, cc1h)
	}
}

func TestResolveTokenCounts_CacheIncluded(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens: 10_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:         3_000,
			CachedCreationTokens: 2_000,
		},
		CacheIncludedInPrompt: true,
	}
	baseIn, _, cr, cc5m, cc1h := resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	if baseIn != 5_000 {
		t.Errorf("baseInput = %d, want 5000 (10000 - 3000 - 2000)", baseIn)
	}
	if cr != 3_000 || cc5m != 2_000 || cc1h != 0 {
		t.Errorf("cache: read=%d creation5m=%d creation1h=%d, want 3000, 2000, 0", cr, cc5m, cc1h)
	}
}

func TestResolveTokenCounts_CacheIncluded_5m1hSplit(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens: 10_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:           3_000,
			CachedCreation5mTokens: 1_200,
			CachedCreation1hTokens: 800,
		},
		CacheIncludedInPrompt: true,
	}
	baseIn, _, cr, cc5m, cc1h := resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	if baseIn != 5_000 {
		t.Errorf("baseInput = %d, want 5000 (10000 - 3000 - 1200 - 800)", baseIn)
	}
	if cr != 3_000 || cc5m != 1_200 || cc1h != 800 {
		t.Errorf("cache: read=%d creation5m=%d creation1h=%d, want 3000, 1200, 800", cr, cc5m, cc1h)
	}
}

func TestResolveTokenCounts_CacheExceedsInput(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens: 100,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:         200,
			CachedCreationTokens: 50,
		},
		CacheIncludedInPrompt: true,
	}
	baseIn, _, _, _, _ := resolveTokenCounts(&PricingResult{}, 100, 50, usage)
	// 100 - 200 - 50 = -150 → clamped to 0
	if baseIn != 0 {
		t.Errorf("baseInput = %d, want 0 (clamped)", baseIn)
	}
}

func TestResolveTokenCounts_CacheNotIncluded(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens: 10_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens: 5_000,
		},
		CacheIncludedInPrompt: false,
	}
	baseIn, _, cr, _, _ := resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	// No deduction when cache not included
	if baseIn != 10_000 {
		t.Errorf("baseInput = %d, want 10000 (no deduction)", baseIn)
	}
	if cr != 5_000 {
		t.Errorf("cacheRead = %d, want 5000", cr)
	}
}

func TestResolveTokenCounts_NilTokenDetails(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens:          1000,
		CompletionTokens:      500,
		PromptTokensDetails:   nil,
		CacheIncludedInPrompt: true,
	}
	baseIn, out, cr, cc5m, cc1h := resolveTokenCounts(&PricingResult{}, 1000, 500, usage)
	if baseIn != 1000 || out != 500 || cr != 0 || cc5m != 0 || cc1h != 0 {
		t.Errorf("expected (1000,500,0,0,0), got (%d,%d,%d,%d,%d)", baseIn, out, cr, cc5m, cc1h)
	}
}

// TestResolveTokenCounts_CacheWriteMergedBucket OpenAI cache_write_tokens 合并桶：
// 写 token 并入 creation 桶（无 TTL 细分走 5m 兜底），CacheIncludedInPrompt=true 时参与扣减
func TestResolveTokenCounts_CacheWriteMergedBucket(t *testing.T) {
	usage := &rcommon.Usage{
		PromptTokens: 10_000,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:     3_000,
			CacheWriteTokens: 2_000,
		},
		CacheIncludedInPrompt: true,
	}
	baseIn, _, cr, cc5m, cc1h := resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	if baseIn != 5_000 {
		t.Errorf("baseInput = %d, want 5000 (10000 - 3000 - 2000)", baseIn)
	}
	// cache_write 并入 creation 5m 桶（按 CacheCreationPrice 计价的合并桶）
	if cr != 3_000 || cc5m != 2_000 || cc1h != 0 {
		t.Errorf("cache: read=%d creation5m=%d creation1h=%d, want 3000, 2000, 0", cr, cc5m, cc1h)
	}

	// 双报异常防御：cached_creation 与 cache_write 同时存在取大者，不重复计费
	usage.PromptTokensDetails.CachedCreationTokens = 1_500
	_, _, _, cc5m, _ = resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	if cc5m != 2_000 {
		t.Errorf("merged creation5m = %d, want 2000 (max(1500, 2000))", cc5m)
	}

	// Claude 口径（false）：不扣减（该口径下 input_tokens 不含缓存）
	usage.CacheIncludedInPrompt = false
	baseIn, _, _, _, _ = resolveTokenCounts(&PricingResult{}, 10_000, 500, usage)
	if baseIn != 10_000 {
		t.Errorf("baseInput = %d, want 10000 (no deduction)", baseIn)
	}
}

// TestHasTenantCustomPrice 一口价判定：存在实际生效的自定义绝对价时折扣乘数整体跳过（防折上折）。
// 判定按计费模式收窄——惰性字段（如 token 模式下遗留的按次单价）不构成跳过条件；
// per_second/special 下仅覆盖按秒矩阵（补丁 prices）才构成一口价，未覆盖时倍率仍是折扣唯一手段
func TestHasTenantCustomPrice(t *testing.T) {
	tests := []struct {
		name string
		tm   *tenantModelRow
		mode string
		want bool
	}{
		{"nil 行", nil, "token", false},
		{"空行", &tenantModelRow{}, "token", false},
		{"自定义输入价", &tenantModelRow{CustomPricing: `{"input_price":1.8}`}, "token", true},
		{"自定义输出价", &tenantModelRow{CustomPricing: `{"output_price":1.8}`}, "token", true},
		{"自定义缓存读价", &tenantModelRow{CustomPricing: `{"cache_read_price":0.1}`}, "token", true},
		{"自定义缓存写价", &tenantModelRow{CustomPricing: `{"cache_creation_price":0.3}`}, "token", true},
		{"自定义长时缓存创建价", &tenantModelRow{CustomPricing: `{"cache_creation_1h_price":0.4}`}, "token", true},
		{"零值自定义价不算", &tenantModelRow{}, "token", false},
		{"tiered 自定义阶梯", &tenantModelRow{CustomPricing: `{"tiers":[{"min_tokens":0}]}`}, "tiered", true},
		{"tiered 空阶梯", &tenantModelRow{}, "tiered", false},
		{"tiered null 阶梯", &tenantModelRow{}, "tiered", false},
		{"tiered 自定义缓存价仍算", &tenantModelRow{CustomPricing: `{"cache_read_price":0.1}`}, "tiered", true},
		{"per_request 自定义按次价", &tenantModelRow{CustomPricing: `{"price":0.5}`}, "per_request", true},
		{"per_request 遗留 token 价忽略", &tenantModelRow{CustomPricing: `{"input_price":2}`}, "per_request", false},
		{"token 遗留按次价忽略", &tenantModelRow{CustomPricing: `{"price":0.5}`}, "token", false},
		{"per_second 全部忽略", &tenantModelRow{CustomPricing: `{"input_price":2,"output_price":3,"cache_read_price":0.1,"price":0.5}`}, "per_second", false},
		{"special 全部忽略", &tenantModelRow{CustomPricing: `{"input_price":2}`}, BillingModeSpecial, false},
		{"per_second 矩阵覆盖一口价", &tenantModelRow{CustomPricing: `{"prices":{"720p":0.1,"*":0.2}}`}, "per_second", true},
		{"special 矩阵覆盖一口价", &tenantModelRow{CustomPricing: `{"prices":{"*":0.2}}`}, BillingModeSpecial, true},
		{"per_second 仅时段覆盖不算一口价", &tenantModelRow{CustomPricing: `{"time_segments":[{"name":"夜间"}]}`}, "per_second", false},
		{"blob 输入价（新存储形态）", &tenantModelRow{CustomPricing: `{"input_price":1.8}`}, "token", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasTenantCustomPrice(buildTenantOverrideView(tt.tm), tt.mode); got != tt.want {
				t.Errorf("hasTenantCustomPrice(%s) = %v, want %v", tt.mode, got, tt.want)
			}
		})
	}
}

// TestApplyTenantModelDiscount 租户×模型行折扣解析：优先级与屏蔽规则
func TestApplyTenantModelDiscount(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	tests := []struct {
		name                          string
		tm                            *tenantModelRow
		mode                          string
		wantMul, wantRatio            float64
		wantCustomPriced, wantRatioEx bool
	}{
		{"nil 行", nil, "token", 1, 1, false, false},
		{"未启用行", &tenantModelRow{DiscountRatio: f(0.9)}, "token", 1, 1, false, false},
		{"全空行", &tenantModelRow{Enabled: true}, "token", 1, 1, false, false},
		{"discount_ratio 0.9", &tenantModelRow{Enabled: true, DiscountRatio: f(0.9)}, "token", 0.9, 0.9, false, true},
		{"显式 discount_ratio=1.0（不打折）", &tenantModelRow{Enabled: true, DiscountRatio: f(1.0)}, "token", 1, 1, false, true},
		{"multiplier 1.2（加价）", &tenantModelRow{Enabled: true, Multiplier: f(1.2)}, "token", 1.2, 1.2, false, false},
		{"discount_ratio 优先于 multiplier", &tenantModelRow{Enabled: true, DiscountRatio: f(0.9), Multiplier: f(1.2)}, "token", 0.9, 0.9, false, true},
		{"一口价行跳过折扣", &tenantModelRow{Enabled: true, CustomPricing: `{"input_price":1.8}`, DiscountRatio: f(0.9)}, "token", 1, 1, true, false},
		{"blob 一口价行跳过折扣", &tenantModelRow{Enabled: true, CustomPricing: `{"input_price":1.8}`, DiscountRatio: f(0.9)}, "token", 1, 1, true, false},
		{"per_second 保留 multiplier（无逐格价）", &tenantModelRow{Enabled: true, CustomPricing: `{"input_price":2}`, Multiplier: f(0.8)}, "per_second", 0.8, 0.8, false, false},
		{"per_second 矩阵覆盖跳过折扣（一口价）", &tenantModelRow{Enabled: true, Multiplier: f(0.8), CustomPricing: `{"prices":{"*":0.2}}`}, "per_second", 1, 1, true, false},
		{"per_request 一口价（自定义按次价）", &tenantModelRow{Enabled: true, CustomPricing: `{"price":0.5}`, DiscountRatio: f(0.9)}, "per_request", 1, 1, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mul, ratio, customPriced, ratioEx := applyTenantModelDiscount(tt.tm, tt.mode, buildTenantOverrideView(tt.tm))
			if mul != tt.wantMul || ratio != tt.wantRatio || customPriced != tt.wantCustomPriced || ratioEx != tt.wantRatioEx {
				t.Errorf("applyTenantModelDiscount() = (mul=%v ratio=%v customPriced=%v ratioExplicit=%v), want (%v %v %v %v)",
					mul, ratio, customPriced, ratioEx, tt.wantMul, tt.wantRatio, tt.wantCustomPriced, tt.wantRatioEx)
			}
		})
	}
}

// TestLevelFallbackApplies 等级折扣 fallback 适用判定：
// 仅「完全未配置」的行才让等级折扣渗入
func TestLevelFallbackApplies(t *testing.T) {
	tests := []struct {
		name         string
		mul          float64
		customPriced bool
		ratioEx      bool
		want         bool
	}{
		{"完全未配置 → 适用", 1.0, false, false, true},
		{"已有折扣乘数 → 不适用", 0.9, false, false, false},
		{"已有加价乘数 → 不适用", 1.2, false, false, false},
		{"一口价 → 不适用", 1.0, true, false, false},
		{"显式 discount_ratio → 不适用", 1.0, false, true, false},
		{"一口价 + 显式 → 不适用", 1.0, true, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := levelFallbackApplies(tt.mul, tt.customPriced, tt.ratioEx); got != tt.want {
				t.Errorf("levelFallbackApplies(%v, %v, %v) = %v, want %v", tt.mul, tt.customPriced, tt.ratioEx, got, tt.want)
			}
		})
	}
}

// TestComputeCost_PerRequestImageCount 按次计费张数放大（图片协议顶层 n）：
// 费用 = 单价 × 张数 × 租户乘数 × 时段乘数；仅 per_request 生效，token 模式不受影响。
func TestComputeCost_PerRequestImageCount(t *testing.T) {
	pricing := &PricingResult{
		BillingMode:      "per_request",
		PerRequestPrice:  0.05,
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}

	// n=1（缺省口径）：不放大
	cb := computeCost(pricing, 0, 0, nil, 1)
	assertFloat(t, cb.TotalCost, 0.05, "TotalCost count=1")
	if cb.PerRequestCount != 1 {
		t.Errorf("PerRequestCount = %d, want 1", cb.PerRequestCount)
	}

	// n=4：0.05 × 4
	cb = computeCost(pricing, 0, 0, nil, 4)
	assertFloat(t, cb.TotalCost, 0.20, "TotalCost count=4")
	if cb.PerRequestCount != 4 {
		t.Errorf("PerRequestCount = %d, want 4", cb.PerRequestCount)
	}
	// BaseCost 保持单张单价，便于快照解释「单价 × 张数 = 费用」
	assertFloat(t, cb.BaseCost, 0.05, "BaseCost stays unit price")

	// count<=0 兜底为 1
	cb = computeCost(pricing, 0, 0, nil, 0)
	assertFloat(t, cb.TotalCost, 0.05, "TotalCost count<=0 fallback 1")

	// token 计费模型不乘 count（usage 已随 n 放大）
	token := &PricingResult{
		BillingMode:      "token",
		InputPrice:       3.0,
		OutputPrice:      10.0,
		TenantMultiplier: 1.0,
		Currency:         "USD",
	}
	cb1 := computeCost(token, 1000, 500, nil, 1)
	cb4 := computeCost(token, 1000, 500, nil, 4)
	if cb1.TotalCost != cb4.TotalCost {
		t.Errorf("token mode must ignore count: %f != %f", cb1.TotalCost, cb4.TotalCost)
	}
}

// ─── 缓存创建 TTL 分桶：1h 价显式配置与推导 ──────────────────────────────

func TestResolveCacheCreation1hPrice(t *testing.T) {
	base := 3.75 // 5m 基准价（官方 1.25× 输入价锚定语义）
	// 缺省：按基准 ×1.6 推导（官方 1h=2× ÷ 5m=1.25× = 1.6）
	assertFloat(t, resolveCacheCreation1hPrice(base, nil), 6.0, "derived 1h price")
	// 显式配置优先（第三方渠道非 1.25× 结构的自主定价场景）
	explicit := 5.0
	assertFloat(t, resolveCacheCreation1hPrice(base, &explicit), 5.0, "explicit 1h price")
	// 非正值视为未配置，回落推导
	zero := 0.0
	assertFloat(t, resolveCacheCreation1hPrice(base, &zero), 6.0, "zero explicit falls back to derived")
}

func TestComputeCost_CacheTTLBuckets(t *testing.T) {
	pricing := &PricingResult{
		InputPrice:           3.0,
		OutputPrice:          15.0,
		BillingMode:          "token",
		TenantMultiplier:     1.0,
		Currency:             "USD",
		CacheReadPrice:       0.3,
		CacheCreationPrice:   3.75,
		CacheCreation5mPrice: 3.75,
		CacheCreation1hPrice: 6.0, // 显式配置价
	}
	usage := &rcommon.Usage{
		PromptTokens:     1000,
		CompletionTokens: 200,
		PromptTokensDetails: &rcommon.TokenDetails{
			CachedTokens:           5000,
			CachedCreation5mTokens: 100_000,
			CachedCreation1hTokens: 200_000,
		},
	}

	cb := computeCost(pricing, 1000, 200, usage, 1)

	// 5m: 100000/1M × 3.75 = 0.375；1h: 200000/1M × 6.0 = 1.2；合并桶 = 两者之和
	assertFloat(t, cb.CacheCreation5mCost, 0.375, "5m bucket cost")
	assertFloat(t, cb.CacheCreation1hCost, 1.2, "1h bucket cost")
	assertFloat(t, cb.CacheCreationCost, 1.575, "merged creation cost")
	if cb.CacheCreation5mTokens != 100_000 || cb.CacheCreation1hTokens != 200_000 {
		t.Errorf("TTL tokens = 5m:%d 1h:%d, want 100000/200000", cb.CacheCreation5mTokens, cb.CacheCreation1hTokens)
	}
	if cb.CacheCreationTokens != 300_000 {
		t.Errorf("merged creation tokens = %d, want 300000", cb.CacheCreationTokens)
	}

	// 无 TTL 细分（OpenAI cache_write / Claude 旧协议）：全落 5m 桶，按基准价计
	usageNoTTL := &rcommon.Usage{
		PromptTokens:        1000,
		CompletionTokens:    200,
		PromptTokensDetails: &rcommon.TokenDetails{CachedTokens: 5000, CacheWriteTokens: 80_000},
	}
	cb2 := computeCost(pricing, 1000, 200, usageNoTTL, 1)
	// 80000/1M × 3.75 = 0.3
	assertFloat(t, cb2.CacheCreation5mCost, 0.3, "fallback 5m bucket cost")
	assertFloat(t, cb2.CacheCreation1hCost, 0, "fallback 1h bucket cost")
	if cb2.CacheCreation5mTokens != 80_000 || cb2.CacheCreation1hTokens != 0 {
		t.Errorf("fallback TTL tokens = 5m:%d 1h:%d, want 80000/0", cb2.CacheCreation5mTokens, cb2.CacheCreation1hTokens)
	}
}

// TestComputeCost_TieredMode_CacheCreation1hPerTier 1h 缓存创建价阶梯逐档生效：
// 命中档的档内价取代锚点价；档内未配置（nil）时回退锚点，保证存量阶梯数据价格口径不变
func TestComputeCost_TieredMode_CacheCreation1hPerTier(t *testing.T) {
	p20, p144 := 20.0, 14.4
	pricing := &PricingResult{
		BillingMode:          "tiered",
		TenantMultiplier:     1.0,
		Currency:             "USD",
		CacheCreationPrice:   18.75,
		CacheCreation5mPrice: 18.75,
		CacheCreation1hPrice: 6.0, // 锚点价：仅作档内缺省时的回退
		CustomTiers: []PricingTierRow{
			{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5, OutputPrice: 15, CacheCreation1hPrice: &p20},
			{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3, OutputPrice: 10, CacheCreation1hPrice: &p144},
		},
	}
	newUsage := func(prompt int) *rcommon.Usage {
		return &rcommon.Usage{
			PromptTokens:     prompt,
			CompletionTokens: 10,
			PromptTokensDetails: &rcommon.TokenDetails{
				CachedCreation1hTokens: 10_000,
			},
			CacheIncludedInPrompt: true,
		}
	}

	// 完整输入 200K 命中第二档 → 10K × 14.4/1M = 0.144
	cb := computeCost(pricing, 200_000, 10, newUsage(200_000), 1)
	assertFloat(t, cb.CacheCreation1hCost, 0.144, "1h cost (tier2 in-tier price)")

	// 低用量命中首档 → 10K × 20/1M = 0.2
	cbLow := computeCost(pricing, 1_000, 10, newUsage(1_000), 1)
	assertFloat(t, cbLow.CacheCreation1hCost, 0.2, "1h cost (tier1 in-tier price)")

	// 档内未配置 → 回退锚点 6.0：10K × 6/1M = 0.06
	pricing.CustomTiers[1].CacheCreation1hPrice = nil
	cbFallback := computeCost(pricing, 200_000, 10, newUsage(200_000), 1)
	assertFloat(t, cbFallback.CacheCreation1hCost, 0.06, "1h cost (anchor fallback)")
}

// TestComputeCost_TieredMode_CacheReadAnd5mPerTier 缓存读取价与 5m 缓存创建价阶梯逐档生效：
// 命中档的档内价取代锚点价（OpenAI cache_write 并入 5m 桶同样随档计价）；
// 档内未配置（nil）时回退锚点，保证存量阶梯数据（档内无缓存键）价格口径不变
func TestComputeCost_TieredMode_CacheReadAnd5mPerTier(t *testing.T) {
	read2, create2 := 0.4, 9.0
	pricing := &PricingResult{
		BillingMode:          "tiered",
		TenantMultiplier:     1.0,
		Currency:             "USD",
		CacheReadPrice:       0.1, // 锚点价：仅作档内缺省时的回退
		CacheCreationPrice:   3.75,
		CacheCreation5mPrice: 3.75,
		CustomTiers: []PricingTierRow{
			{MinTokens: 0, MaxTokens: ptrInt64(100_000), InputPrice: 5, OutputPrice: 15},
			{MinTokens: 100_000, MaxTokens: nil, InputPrice: 3, OutputPrice: 10, CacheReadPrice: &read2, CacheCreationPrice: &create2},
		},
	}
	newUsage := func(prompt int) *rcommon.Usage {
		return &rcommon.Usage{
			PromptTokens:     prompt,
			CompletionTokens: 10,
			PromptTokensDetails: &rcommon.TokenDetails{
				CachedTokens:     50_000,
				CacheWriteTokens: 20_000,
			},
			CacheIncludedInPrompt: true,
		}
	}

	// 完整输入 200K 命中第二档 → 读 50K×0.4/1M=0.02；写(5m) 20K×9/1M=0.18
	cb := computeCost(pricing, 200_000, 10, newUsage(200_000), 1)
	assertFloat(t, cb.CacheReadCost, 0.02, "cache read cost (tier2 in-tier price)")
	assertFloat(t, cb.CacheCreation5mCost, 0.18, "5m creation cost (tier2 in-tier price)")

	// 完整输入 80K 命中首档（档内未配置缓存价）→ 回退锚点：读 50K×0.1/1M=0.005；写 20K×3.75/1M=0.075
	cbLow := computeCost(pricing, 80_000, 10, newUsage(80_000), 1)
	assertFloat(t, cbLow.CacheReadCost, 0.005, "cache read cost (anchor fallback)")
	assertFloat(t, cbLow.CacheCreation5mCost, 0.075, "5m creation cost (anchor fallback)")

	// 非阶梯模式不受档内字段影响（token 模式恒用锚点价）
	pricing.BillingMode = "token"
	cbToken := computeCost(pricing, 200_000, 10, newUsage(200_000), 1)
	assertFloat(t, cbToken.CacheReadCost, 0.005, "cache read cost (token mode uses anchor)")
	assertFloat(t, cbToken.CacheCreation5mCost, 0.075, "5m creation cost (token mode uses anchor)")
}

// TestComputeCost_OpenAITTLDetailsNormalized GPT ttl_30m/ttl_12h 写入经归一双桶分档计价的
// 端到端验证（dto → common 归一 → resolveTokenCounts → 费用）。数值锚点取自 OpenAI 官方
// 文档示例：输入 $1/M、缓存读 $0.10/M、30m 写入 1.25×、12h 写入 2.5×，usage
// input=12000 / cached=4000 / cache_write=7000(30m:3000+12h:4000) → 输入费用 $0.01515
func TestComputeCost_OpenAITTLDetailsNormalized(t *testing.T) {
	// 上游报文经 dto 解析后进入 common（DtoTokenDetailsToCommon 为归一咽喉点）
	td := rcommon.DtoTokenDetailsToCommon(&rdto.TokenDetails{
		CachedTokens:     4000,
		CacheWriteTokens: 7000,
		CacheWriteTokensDetails: &rdto.CacheWriteTokensDetail{
			TTL30mTokens: 3000,
			TTL12hTokens: 4000,
		},
	})
	if td.CachedCreation5mTokens != 3000 || td.CachedCreation1hTokens != 4000 {
		t.Fatalf("归一双桶 = 5m:%d 1h:%d, want 3000/4000", td.CachedCreation5mTokens, td.CachedCreation1hTokens)
	}

	pricing := &PricingResult{
		InputPrice:         1.0, // $1/M（官方示例锚点）
		OutputPrice:        0.0,
		CacheReadPrice:     0.1,  // $0.10/M
		CacheCreationPrice: 1.25, // 短桶 = GPT 30m 官方 1.25× 输入价
		BillingMode:        "token",
		TenantMultiplier:   1.0,
		Currency:           "USD",
	}
	pricing.CacheCreation5mPrice = pricing.CacheCreationPrice
	pricing.CacheCreation1hPrice = 2.5 // 长桶 = GPT 12h 官方 2.5×（显式配置）

	usage := &rcommon.Usage{
		PromptTokens:          12000,
		CompletionTokens:      0,
		PromptTokensDetails:   td,
		CacheIncludedInPrompt: true, // OpenAI 口径：input_tokens 含 cache 子集
	}
	cb := computeCost(pricing, 12000, 0, usage, 1)

	// 未缓存输入 = 12000 − 4000 − 7000 = 1000 → 1000/1M×1.0 = 0.001
	assertFloat(t, cb.InputCost, 0.001, "InputCost (未缓存输入)")
	// 读 4000×0.1/1M = 0.0004；短桶(30m) 3000×1.25/1M = 0.00375；长桶(12h) 4000×2.5/1M = 0.01
	assertFloat(t, cb.CacheReadCost, 0.0004, "CacheReadCost")
	assertFloat(t, cb.CacheCreation5mCost, 0.00375, "CacheCreation5mCost (ttl_30m)")
	assertFloat(t, cb.CacheCreation1hCost, 0.01, "CacheCreation1hCost (ttl_12h)")
	// 官方示例总额：$0.01515
	assertFloat(t, cb.TotalCost, 0.01515, "TotalCost (OpenAI 官方文档示例锚点)")
	if cb.InputTokens != 1000 {
		t.Errorf("InputTokens = %d, want 1000", cb.InputTokens)
	}
}

// TestBuildTenantOverrideView 覆盖归一视图构造（blob-only：000030 已删扁平列）：
// 价格键解析、旧 TenantPricingPatch 三键同形兼容、显式关闭三态、空/nil 安全
func TestBuildTenantOverrideView(t *testing.T) {
	// 价格键 + 显式关闭时段
	tm := &tenantModelRow{
		CustomPricing: `{"input_price":1.5,"time_segments":[]}`,
	}
	v := buildTenantOverrideView(tm)
	if v.InputPrice == nil || *v.InputPrice != 1.5 {
		t.Errorf("InputPrice = %v, want 1.5（blob 键）", v.InputPrice)
	}
	if v.OutputPrice != nil {
		t.Errorf("OutputPrice = %v, want nil（未覆盖键）", v.OutputPrice)
	}
	if v.TimeSegments == nil || len(*v.TimeSegments) != 0 {
		t.Errorf("TimeSegments 应为非-nil 空切片（显式关闭）, got %v", v.TimeSegments)
	}

	// 旧 TenantPricingPatch 三键（prices/time_segments/param_multipliers）与 blob 键同形：
	// 直接消费（显式关闭空数组保留三态）
	tmPatch := &tenantModelRow{
		CustomPricing: `{"prices":{"*":0.2},"time_segments":[],"param_multipliers":[{"path":"x","multiplier":1.5}],"billing_mode":"tiered"}`,
	}
	v3 := buildTenantOverrideView(tmPatch)
	if len(v3.PerSecondPrices) != 1 || v3.PerSecondPrices["*"] != 0.2 {
		t.Errorf("PerSecondPrices = %v, want {*:0.2}", v3.PerSecondPrices)
	}
	if v3.TimeSegments == nil || len(*v3.TimeSegments) != 0 {
		t.Errorf("time_segments:[] 应保持显式关闭语义, got %v", v3.TimeSegments)
	}
	if v3.ParamMultipliers == nil || len(*v3.ParamMultipliers) != 1 {
		t.Errorf("ParamMultipliers 应解析 1 条, got %v", v3.ParamMultipliers)
	}
	if v3.BillingMode == nil || *v3.BillingMode != "tiered" {
		t.Errorf("billing_mode 键 = %v, want tiered", v3.BillingMode)
	}

	// 空行 / nil：无覆盖视图（零值）
	if v4 := buildTenantOverrideView(&tenantModelRow{}); v4 == nil || v4.InputPrice != nil {
		t.Errorf("空行视图应为零值, got %+v", v4)
	}
	if v5 := buildTenantOverrideView(nil); v5 != nil {
		t.Errorf("nil 行视图应为 nil, got %+v", v5)
	}
}
