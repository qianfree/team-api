package dispatch

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCapsMatch_PureFunction capsMatch 纯函数：nil spec 通过、渠道未配置不收紧、
// 分辨率大小写不敏感、时长边界。
func TestCapsMatch_PureFunction(t *testing.T) {
	ch := healthyChannel(1, TierPrimary, 10)

	// 无规格（非任务路径）恒通过
	assert.True(t, capsMatch(nil, ch))
	// 渠道未配置能力（空 / <=0）= 不限制
	assert.True(t, capsMatch(&RequestSpec{Resolution: "1080P"}, ch))
	assert.True(t, capsMatch(&RequestSpec{MaxRefVideoSecs: 30}, ch))

	ch.ResolutionCaps = []string{"480P", "768P"}
	ch.MaxRefVideoSecs = 15

	// 分辨率精确匹配（归一后大小写不敏感）
	assert.True(t, capsMatch(&RequestSpec{Resolution: "768p"}, ch))
	assert.False(t, capsMatch(&RequestSpec{Resolution: "1080P"}, ch))
	// 请求未指定分辨率 → 该维度不判断
	assert.True(t, capsMatch(&RequestSpec{MaxRefVideoSecs: 10}, ch))

	// 时长：渠道上限 >= 请求声明值通过，< 拒绝
	assert.True(t, capsMatch(&RequestSpec{MaxRefVideoSecs: 15}, ch))
	assert.False(t, capsMatch(&RequestSpec{MaxRefVideoSecs: 15.1}, ch))
	// 请求未声明时长 → 该维度不判断
	assert.True(t, capsMatch(&RequestSpec{Resolution: "480P"}, ch))

	// 两维度叠加：一维不满足即拒绝
	assert.False(t, capsMatch(&RequestSpec{Resolution: "768P", MaxRefVideoSecs: 30}, ch))
	assert.True(t, capsMatch(&RequestSpec{Resolution: "768P", MaxRefVideoSecs: 15}, ch))
}

// TestCoordinator_CapabilityHardFilter 规格携带 1080P 时，只配置了 480P/768P 的渠道
// 被硬排除（100% 不命中，非软偏好），未配置能力的渠道不受影响。
func TestCoordinator_CapabilityHardFilter(t *testing.T) {
	ctx := context.Background()
	low := healthyChannel(1, TierPrimary, 10)
	low.ResolutionCaps = []string{"480P", "768P"}
	unrestricted := healthyChannel(2, TierPrimary, 10)

	for i := range 100 {
		state := newFakeState()
		co, _ := newTestCoordinator(state, low, unrestricted)
		p := testProfile()
		p.RequestID = fmt.Sprintf("req-%d", i)
		p.Signals = SessionSignals{HeaderSessionID: fmt.Sprintf("sess-%d", i)}
		p.Spec = &RequestSpec{Resolution: "1080P"}
		d := co.Route(ctx, p).Next(ctx)
		require.NotNil(t, d)
		assert.Equal(t, int64(2), d.Channel.ID, "1080P 请求必须全部落在未限制渠道")
		assert.Equal(t, 1, d.Excluded.Capability)
		assert.Equal(t, 1, d.CandidateCount, "不匹配渠道不进打分候选集")
	}
}

// TestCoordinator_CapabilityAllExcluded 全部候选都被能力过滤排除 → 无渠道可用，
// 诊断明细 CapabilityMismatch == Snapshot（调用方据此返回明确的规格错误而非泛化不可用）。
func TestCoordinator_CapabilityAllExcluded(t *testing.T) {
	ctx := context.Background()
	a := healthyChannel(1, TierPrimary, 10)
	a.ResolutionCaps = []string{"480P"}
	b := healthyChannel(2, TierSecondary, 10)
	b.ResolutionCaps = []string{"768P"}

	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)
	p := testProfile()
	p.Spec = &RequestSpec{Resolution: "2K"}
	sess := co.Route(ctx, p)
	d := sess.Next(ctx)
	assert.Nil(t, d)
	diag := sess.NoChannelDiagnosis()
	assert.Equal(t, 2, diag.Snapshot)
	assert.Equal(t, 2, diag.CapabilityMismatch)
	assert.Contains(t, diag.Summary(), "能力不匹配×2")
}

// TestCoordinator_CapabilityNoSpecRegression 对照组：Spec 为 nil 时能力配置不产生
// 任何影响（chat 等非任务路径零行为变化）。
func TestCoordinator_CapabilityNoSpecRegression(t *testing.T) {
	ctx := context.Background()
	a := healthyChannel(1, TierPrimary, 10)
	a.ResolutionCaps = []string{"480P"}
	b := healthyChannel(2, TierPrimary, 10)

	aWins, bWins := 0, 0
	for i := range 200 {
		state := newFakeState()
		co, _ := newTestCoordinator(state, a, b)
		p := testProfile()
		p.RequestID = fmt.Sprintf("req-%d", i)
		p.Signals = SessionSignals{HeaderSessionID: fmt.Sprintf("sess-%d", i)}
		d := co.Route(ctx, p).Next(ctx)
		require.NotNil(t, d)
		if d.Channel.ID == 1 {
			aWins++
		} else {
			bWins++
		}
	}
	assert.Less(t, aWins, bWins*4)
	assert.Less(t, bWins, aWins*4)
}

// TestCoordinator_CapabilityNotRescuedByTierOverflow 能力不匹配渠道即使处于
// tierFactor=0 的层级也不被扩组兜底复活（不可服务与层级无关）。
func TestCoordinator_CapabilityNotRescuedByTierOverflow(t *testing.T) {
	ctx := context.Background()
	// 唯一 primary 渠道不支持 1080P；secondary 支持。无论 secondary 是否需要扩组兜底，
	// 能力被排除的 primary 都不得复活——请求必须落在 secondary
	primary := healthyChannel(1, TierPrimary, 10)
	primary.ResolutionCaps = []string{"480P"}
	secondary := healthyChannel(2, TierSecondary, 10)
	secondary.ResolutionCaps = []string{"1080P"}

	state := newFakeState()
	co, _ := newTestCoordinator(state, primary, secondary)
	p := testProfile()
	p.Spec = &RequestSpec{Resolution: "1080P"}
	d := co.Route(ctx, p).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID)
	assert.Equal(t, 1, d.Excluded.Capability)
}

// TestCoordinator_CapabilityBindingRebind 会话绑定遇能力过滤：被绑渠道不支持本次
// 请求规格 → 绑定守卫不命中（渠道不在候选集），自动重绑到支持渠道。
func TestCoordinator_CapabilityBindingRebind(t *testing.T) {
	ctx := context.Background()
	a := healthyChannel(1, TierPrimary, 10)
	a.ResolutionCaps = []string{"480P"}
	b := healthyChannel(2, TierPrimary, 10)
	b.ResolutionCaps = []string{"1080P"}

	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	// 第一次无规格请求：按 HRW 绑定到其中之一（哈希确定性，但选中谁不可预知）
	p := testProfile()
	sess1 := co.Route(ctx, p)
	d1 := sess1.Next(ctx)
	require.NotNil(t, d1)
	sess1.Finish(ctx, true, 10)

	// 同会话键携带被绑渠道不支持的分辨率：被绑渠道被能力过滤排除 → 重绑到另一渠道
	wantRes, wantID := "1080P", int64(2)
	if d1.Channel.ID == 2 {
		wantRes, wantID = "480P", 1
	}
	p2 := testProfile()
	p2.RequestID = "req-2"
	p2.Spec = &RequestSpec{Resolution: wantRes}
	sess2 := co.Route(ctx, p2)
	d2 := sess2.Next(ctx)
	require.NotNil(t, d2)
	assert.Equal(t, wantID, d2.Channel.ID)
	assert.Equal(t, ReasonHRW, d2.Reason)
}
