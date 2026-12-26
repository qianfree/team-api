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

// ---------------------------------------------------------------------------
// 图片规格分流（formats / transparent / max_count / 两套分辨率档位词汇）
// ---------------------------------------------------------------------------

// imageCapabilityFixture 典型图片双渠道能力差异：
// A(2K/4K · png/svg · 不支持透明 · ≤4张) vs B(1K · jpeg · 透明不限)。
func imageCapabilityFixture() (Channel, Channel) {
	noTransparent := false
	a := capabilityChannel(1, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"2K", "4K"}, Formats: []string{"png", "svg"},
		SupportTransparent: &noTransparent, MaxCount: 4,
	})
	b := capabilityChannel(2, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"1K"}, Formats: []string{"jpeg"},
	})
	return a, b
}

// imageCapsProfile 构造携带图片规格的请求画像（闭包就地填充，零值 = 未指定）。
func imageCapsProfile(mutate func(*RequestCapabilities)) RequestProfile {
	p := testProfile()
	caps := &RequestCapabilities{}
	mutate(caps)
	p.Caps = caps
	return p
}

// TestCoordinator_CapabilityFilterRoutesImageBySpec 图片规格分流：
// svg 为 A 独占格式，jpeg+1K 归 B；gif 两渠道均未声明无处可去（可判 400）；
// 张数超出 A 上限分流到未声明上限的 B；透明请求排除明确「不支持透明」的 A。
func TestCoordinator_CapabilityFilterRoutesImageBySpec(t *testing.T) {
	ctx := context.Background()
	a, b := imageCapabilityFixture()
	state := newFakeState()
	co, _ := newTestCoordinator(state, a, b)

	// svg + 2K：只有 A 同时满足分辨率与格式（大小写不敏感）
	d := co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) {
		c.Format, c.Resolution = "svg", "2K"
	})).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(1), d.Channel.ID, "svg+2K 应命中渠道 A")

	// jpeg + 1K：A 的分辨率白名单不含 1K，归 B
	d = co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) {
		c.Format, c.Resolution = "jpeg", "1K"
	})).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "jpeg+1K 应命中渠道 B")

	// gif 两渠道均未声明 → 无处可去，纯能力不匹配（可判 400），不产生健康上报
	sess := co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Format = "gif" }))
	assert.Nil(t, sess.Next(ctx))
	diag := sess.NoChannelDiagnosis()
	assert.Equal(t, 2, diag.CapabilityMismatch)
	assert.Equal(t, 2, diag.MismatchDims[DimFormat], "两渠道都先命中格式维度")
	assert.True(t, diag.IsOnlyCapabilityMismatch())
	assert.Empty(t, state.outcomes, "能力不匹配不得产生健康上报")

	// n=8 超出 A 的 4 张上限 → B 未声明数量上限，分流到 B
	d = co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Count = 8 })).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "n=8 超出 A 的上限应分流到 B")

	// png + 透明背景：A 命中透明维度（png 在 A 白名单内）、B 命中格式维度 → 无处可去
	sess = co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) {
		c.Format, c.Transparent = "png", true
	}))
	assert.Nil(t, sess.Next(ctx))
	diag = sess.NoChannelDiagnosis()
	assert.Equal(t, 1, diag.MismatchDims[DimTransparent], "渠道 A 先命中透明维度")
	assert.Equal(t, 1, diag.MismatchDims[DimFormat], "渠道 B 命中格式维度")
	assert.True(t, diag.IsOnlyCapabilityMismatch())
}

// TestCoordinator_ImageSpecSavedThroughValidateAndRoute 管理端保存口径 →
// 调度分流全链路：运营提交体混大小写与 jpg 别名（PNG/JPG/svg、2k），保存时
// ValidateCapabilities 归一落库，序列化/反序列化进调度目录后按归一白名单分流。
func TestCoordinator_ImageSpecSavedThroughValidateAndRoute(t *testing.T) {
	// 模拟前端表单 build 后提交的原始声明（归一前）
	saved := &ChannelCapabilities{
		Resolutions: []string{"2k", "4K"},
		Formats:     []string{"PNG", "JPG", "svg"},
	}
	require.NoError(t, ValidateCapabilities(saved))
	assert.Equal(t, []string{"2K", "4K"}, saved.Resolutions, "分辨率大写归一")
	assert.Equal(t, []string{"png", "jpeg", "svg"}, saved.Formats, "格式小写归一 + jpg→jpeg 别名统一")

	// 落库序列化 → 调度目录反序列化（dispatchadapter 装配口径）
	s, err := MarshalCapabilities(saved)
	require.NoError(t, err)
	caps, err := UnmarshalCapabilities(s)
	require.NoError(t, err)

	state := newFakeState()
	co, _ := newTestCoordinator(state,
		capabilityChannel(1, TierPrimary, 10, caps),
		capabilityChannel(2, TierPrimary, 10, &ChannelCapabilities{Formats: []string{"gif"}}),
	)
	ctx := context.Background()

	// svg / jpeg（jpg 请求侧已归一）/ SVG（大小写不敏感）命中 A，gif 命中 B
	for _, format := range []string{"svg", "jpeg", "SVG"} {
		d := co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Format = format })).Next(ctx)
		require.NotNil(t, d, "格式 %s 应命中渠道 A", format)
		assert.Equal(t, int64(1), d.Channel.ID)
	}
	d := co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Format = "gif" })).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "gif 应命中渠道 B")
}

// TestCoordinator_CapabilityTierVocabulary 前端两套分辨率档位词汇分流：
// 图片渠道声明像素级档位（1K~8K），视频渠道声明帧级档位（360P~4K），
// 互不越界——8K 只归图片渠道，768P 只归视频渠道，2K 两套档位表均有则正常放行。
func TestCoordinator_CapabilityTierVocabulary(t *testing.T) {
	ctx := context.Background()
	img := capabilityChannel(1, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"1K", "2K", "4K", "8K"},
	})
	vid := capabilityChannel(2, TierPrimary, 10, &ChannelCapabilities{
		Resolutions: []string{"360P", "480P", "720P", "768P", "1080P", "2K", "4K"},
	})
	state := newFakeState()
	co, _ := newTestCoordinator(state, img, vid)

	d := co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Resolution = "8K" })).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(1), d.Channel.ID, "8K 为图片像素档，只归图片渠道")

	d = co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Resolution = "768P" })).Next(ctx)
	require.NotNil(t, d)
	assert.Equal(t, int64(2), d.Channel.ID, "768P 为视频帧级档，只归视频渠道")

	// 2K 在两套档位表都存在：两渠道均放行（HRW 确定性选其一，不判失败）
	d = co.Route(ctx, imageCapsProfile(func(c *RequestCapabilities) { c.Resolution = "2K" })).Next(ctx)
	require.NotNil(t, d, "2K 两渠道都支持，应正常分流")
}
