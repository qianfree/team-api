package dispatch

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capabilityChannel 构造带能力声明的健康渠道。
func capabilityChannel(id int64, tier Tier, weight float64, caps *ChannelCapabilities) Channel {
	ch := healthyChannel(id, tier, weight)
	ch.Capabilities = caps
	return ch
}

// videoCapabilityFixture 典型双渠道能力差异：
// A(768P/1080P, 3-15s) vs B(480P/2K, 5-30s)。
func videoCapabilityFixture() (Channel, Channel) {
	a := capabilityChannel(1, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"768P", "1080P"}, MinDuration: 3, MaxDuration: 15,
	})
	b := capabilityChannel(2, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"480P", "2K"}, MinDuration: 5, MaxDuration: 30,
	})
	return a, b
}

func capsProfile(resolution string, duration int) RequestProfile {
	p := testProfile()
	p.Caps = &RequestCapabilities{Resolution: resolution, Duration: duration}
	return p
}

// TestCoordinator_CapabilityFilterRoutesBySpec 按请求规格精确分流：
// 1080P+15s 只能命中 A，2K+30s 只能命中 B，4K 无处可去。
func TestCoordinator_CapabilityFilterRoutesBySpec(t *testing.T) {
	ctx := context.Background()
	a, b := videoCapabilityFixture()
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	d := co.Route(ctx, capsProfile("1080P", 15)).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(1), d.Channel.ID, "1080P+15s 应命中渠道 A")

	d = co.Route(ctx, capsProfile("2K", 30)).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "2K+30s 应命中渠道 B")

	d = co.Route(ctx, capsProfile("2K", 15)).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "2K+15s 应命中渠道 B")

	// 无规格请求：两渠道均放行（不限制语义保持）
	d = co.Route(ctx, testProfile()).Next(ctx)
	require.NotNil(t, d)
}

// TestCoordinator_CapabilityMismatchNoChannel 规格全无处可去：
// 返回 nil 且诊断给出纯能力不匹配（可判 400），不产生任何健康上报。
func TestCoordinator_CapabilityMismatchNoChannel(t *testing.T) {
	ctx := context.Background()
	a, b := videoCapabilityFixture()
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	sess := co.Route(ctx, capsProfile("4K", 60))
	d := sess.Next(ctx)
	assert.Nil(t, d)

	diag := sess.NoChannelDiagnosis()
	assert.Equal(t, 2, diag.Snapshot)
	assert.Equal(t, 2, diag.CapabilityMismatch)
	assert.Equal(t, 2, diag.MismatchDims[DimResolution], "4K 先命中分辨率维度（首个不匹配维度语义）")
	assert.Equal(t, 0, diag.MismatchDims[DimDuration], "分辨率已拦截，不再累计时长维度")
	assert.True(t, diag.IsOnlyCapabilityMismatch(), "纯能力不匹配可判 400")
	assert.Contains(t, diag.Summary(), "能力不匹配×2")
	assert.Empty(t, state.outcomes, "能力不匹配不得产生健康上报")
}

// TestCoordinator_CapabilityDiagWithBreakerNot400 存在熔断渠道时：
// 其余渠道能力不匹配，但熔断渠道状态未知（可能支持该规格），不可判 400。
func TestCoordinator_CapabilityDiagWithBreakerNot400(t *testing.T) {
	ctx := context.Background()
	a, b := videoCapabilityFixture()
	a.Breaker = BreakerOpen
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	sess := co.Route(ctx, capsProfile("4K", 60))
	d := sess.Next(ctx)
	assert.Nil(t, d)
	diag := sess.NoChannelDiagnosis()
	assert.Equal(t, 1, diag.BreakerOpen)
	assert.Equal(t, 1, diag.CapabilityMismatch)
	assert.False(t, diag.IsOnlyCapabilityMismatch(), "存在熔断存疑渠道必须保守（503）")
}

// TestCoordinator_CapabilityExcludedNotInTierExpansion 能力被排除的渠道
// 不得被 zeroTier 扩组兜底复活（primary 层级因子为 0 的场景）。
func TestCoordinator_CapabilityExcludedNotInTierExpansion(t *testing.T) {
	ctx := context.Background()
	// primary 渠道能力不匹配；若无能力过滤，它会落入 zeroTier 并被扩组复活
	a := capabilityChannel(1, TierPrimary, 10, &ChannelCapabilities{Resolutions: []string{"1080P"}})
	b := capabilityChannel(2, TierReserve, 10, &ChannelCapabilities{Resolutions: []string{"1080P"}})
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	pol := DefaultRoutingPolicy()
	pol.TierFactors[TierPrimary] = 0 // primary 全部进 zeroTier
	pol.TierFactors[TierReserve] = 0
	p := capsProfile("2K", 0)
	p.Policy = pol

	sess := co.Route(ctx, p)
	d := sess.Next(ctx)
	assert.Nil(t, d, "两个渠道均不支持 2K，扩组兜底不得复活被能力排除的渠道")
	diag := sess.NoChannelDiagnosis()
	assert.Equal(t, 2, diag.CapabilityMismatch)
	assert.True(t, diag.IsOnlyCapabilityMismatch())
}

// TestCoordinator_CapabilityMismatchPrimaryExpandsToReserve primary 全部
// 能力不匹配时自然触发扩组兜底选中支持该规格的 reserve 渠道。
func TestCoordinator_CapabilityMismatchPrimaryExpandsToReserve(t *testing.T) {
	ctx := context.Background()
	a := capabilityChannel(1, TierPrimary, 10, &ChannelCapabilities{Resolutions: []string{"1080P"}})
	b := capabilityChannel(2, TierReserve, 10, &ChannelCapabilities{Resolutions: []string{"2K"}})
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	pol := DefaultRoutingPolicy()
	pol.TierFactors[TierReserve] = 0 // reserve 正常被 tierFactor 排除，等扩组兜底
	p := capsProfile("2K", 0)
	p.Policy = pol

	d := co.Route(ctx, p).Next(ctx)
	require.NotNil(t, d, "primary 不支持 2K 应扩组到 reserve 的 2K 渠道")
	assert.Equal(t, int64(2), d.Channel.ID)
}

// TestCoordinator_NoSessionBindingSkipsBinding 方案 B：异步任务不读不写
// 持久绑定（含成功后的 TouchBinding），仅依赖 HRW 确定性选路。
func TestCoordinator_NoSessionBindingSkipsBinding(t *testing.T) {
	ctx := context.Background()
	state := newFakeState()
	co, _ := newTestCoordinator(state,
		healthyChannel(1, TierPrimary, 10),
		healthyChannel(2, TierPrimary, 10),
	)
	// 预置绑定到渠道 2：NoSessionBinding 应跳过绑定守卫（Reason 不是 bind）
	state.bindings["pre"] = 2

	p := testProfile()
	p.NoSessionBinding = true
	sess := co.Route(ctx, p)
	// 让会话键命中预置绑定，验证读取也被跳过
	key := sess.SessionKey().Key
	state.bindings[key] = 2

	d := sess.Next(ctx)
	require.NotNil(t, d)
	assert.NotEqual(t, ReasonBind, d.Reason, "任务路径跳过绑定守卫")
	assert.Equal(t, 0, state.setBinds, "任务路径不写入绑定")

	sess.Finish(ctx, true, 100)
	assert.Equal(t, 0, state.touchBinds, "任务路径成功后不续期绑定")
	require.Len(t, state.outcomes, 1, "健康上报不受影响")
	assert.True(t, state.outcomes[0].Success)
}
