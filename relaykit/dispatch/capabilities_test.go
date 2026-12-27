package dispatch

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// MatchCapabilities 纯匹配语义
// ---------------------------------------------------------------------------

func TestMatchCapabilities_UnrestrictedAlwaysPasses(t *testing.T) {
	req := &RequestCapabilities{Resolution: "2K", Duration: 30, AspectRatio: "16:9", NeedAudio: true}
	// 渠道未声明（nil）/ 声明为空结构 / 请求无规格：全部放行
	assert.True(t, mustMatch(t, nil, req))
	assert.True(t, mustMatch(t, &ChannelCapabilities{}, req))
	assert.True(t, mustMatch(t, &ChannelCapabilities{Resolutions: []string{"1080P"}}, &RequestCapabilities{}))
	assert.True(t, mustMatch(t, &ChannelCapabilities{Resolutions: []string{"1080P"}}, nil))
}

func TestMatchCapabilities_Resolution(t *testing.T) {
	cap := &ChannelCapabilities{Resolutions: []string{"768P", "1080P"}}
	// 大小写不敏感
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Resolution: "1080p"}))
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{Resolution: "2K"})
	assert.False(t, ok)
	assert.Equal(t, DimResolution, dim)
	// 未指定分辨率不过滤该维度
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Duration: 10}))
}

func TestMatchCapabilities_DurationRange(t *testing.T) {
	// 仅下界 / 仅上界 / 双边闭区间
	assert.True(t, mustMatch(t, &ChannelCapabilities{MinDuration: 5}, &RequestCapabilities{Duration: 5}))
	assert.False(t, mustMatch(t, &ChannelCapabilities{MinDuration: 5}, &RequestCapabilities{Duration: 4}))
	assert.True(t, mustMatch(t, &ChannelCapabilities{MaxDuration: 15}, &RequestCapabilities{Duration: 15}))
	assert.False(t, mustMatch(t, &ChannelCapabilities{MaxDuration: 15}, &RequestCapabilities{Duration: 16}))

	cap := &ChannelCapabilities{MinDuration: 3, MaxDuration: 15}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Duration: 3}), "闭区间端点 min 命中")
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Duration: 15}), "闭区间端点 max 命中")
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{Duration: 30})
	assert.False(t, ok)
	assert.Equal(t, DimDuration, dim)
}

func TestMatchCapabilities_SmartDuration(t *testing.T) {
	falseV, trueV := false, true
	// -1 智能时长：nil/true 放行，false 拦截
	assert.True(t, mustMatch(t, &ChannelCapabilities{}, &RequestCapabilities{Duration: -1}))
	assert.True(t, mustMatch(t, &ChannelCapabilities{SmartDuration: &trueV}, &RequestCapabilities{Duration: -1}))
	ok, dim := MatchCapabilities(&ChannelCapabilities{SmartDuration: &falseV}, &RequestCapabilities{Duration: -1})
	assert.False(t, ok)
	assert.Equal(t, DimSmartDuration, dim)
	// 正时长不受 smart_duration=false 影响
	assert.True(t, mustMatch(t, &ChannelCapabilities{SmartDuration: &falseV, MaxDuration: 10}, &RequestCapabilities{Duration: 8}))
}

func TestMatchCapabilities_AspectRatioAndAudio(t *testing.T) {
	cap := &ChannelCapabilities{AspectRatios: []string{"16:9", "9:16"}}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{AspectRatio: "16:9"}))
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{AspectRatio: "21:9"})
	assert.False(t, ok)
	assert.Equal(t, DimAspectRatio, dim)

	falseV := false
	assert.True(t, mustMatch(t, &ChannelCapabilities{SupportAudio: &falseV}, &RequestCapabilities{NeedAudio: false}))
	ok, dim = MatchCapabilities(&ChannelCapabilities{SupportAudio: &falseV}, &RequestCapabilities{NeedAudio: true})
	assert.False(t, ok)
	assert.Equal(t, DimAudio, dim)
	// 未声明音频能力 = 不限制
	assert.True(t, mustMatch(t, &ChannelCapabilities{}, &RequestCapabilities{NeedAudio: true}))
}

func TestMatchCapabilities_References(t *testing.T) {
	// support_references=false：仅文生视频，拦截任何参考素材形态
	falseV := false
	textOnly := &ChannelCapabilities{SupportReferences: &falseV}
	assert.True(t, mustMatch(t, textOnly, &RequestCapabilities{}))
	ok, dim := MatchCapabilities(textOnly, &RequestCapabilities{RefRoles: []string{"first_frame"}})
	assert.False(t, ok)
	assert.Equal(t, DimReferenceRole, dim)
	_, dim = MatchCapabilities(textOnly, &RequestCapabilities{RefImageCount: 1})
	assert.Equal(t, DimReferenceRole, dim)
	_, dim = MatchCapabilities(textOnly, &RequestCapabilities{RefVideoCount: 1})
	assert.Equal(t, DimReferenceRole, dim)
	_, dim = MatchCapabilities(textOnly, &RequestCapabilities{RefAudioCount: 1})
	assert.Equal(t, DimReferenceRole, dim)

	// 角色白名单：请求中每个角色都必须在白名单内
	cap := &ChannelCapabilities{ReferenceRoles: []string{"first_frame"}, MaxRefImages: 1}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{RefRoles: []string{"first_frame"}, RefImageCount: 1}))
	ok, dim = MatchCapabilities(cap, &RequestCapabilities{RefRoles: []string{"first_frame", "last_frame"}})
	assert.False(t, ok)
	assert.Equal(t, DimReferenceRole, dim)
	ok, dim = MatchCapabilities(cap, &RequestCapabilities{RefRoles: []string{"reference_image"}, RefImageCount: 2})
	if ok {
		t.Fatal("RefImageCount 超限应先命中角色不匹配")
	}
	_, dim = MatchCapabilities(&ChannelCapabilities{MaxRefImages: 1}, &RequestCapabilities{RefImageCount: 2})
	assert.Equal(t, DimRefCount, dim)
	_, dim = MatchCapabilities(&ChannelCapabilities{MaxRefVideos: 1}, &RequestCapabilities{RefVideoCount: 2})
	assert.Equal(t, DimRefCount, dim)
	_, dim = MatchCapabilities(&ChannelCapabilities{MaxRefAudios: 1}, &RequestCapabilities{RefAudioCount: 2})
	assert.Equal(t, DimRefCount, dim)
}

func TestMatchCapabilities_Profiles(t *testing.T) {
	// 组合约束（非笛卡尔积）：480P/720P 最长 30s，1080P 最长 15s
	cap := &ChannelCapabilities{
		Resolutions: []string{"480P", "720P", "1080P"},
		Profiles: []CapabilityProfile{
			{Resolutions: []string{"480P", "720P"}, MinDuration: 5, MaxDuration: 30},
			{Resolutions: []string{"1080P"}, MinDuration: 5, MaxDuration: 15},
		},
	}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Resolution: "480P", Duration: 30}))
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Resolution: "1080P", Duration: 15}))
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{Resolution: "1080P", Duration: 30})
	assert.False(t, ok)
	assert.Equal(t, DimProfile, dim)
	// 顶层白名单先拦截：2K 不在顶层 resolutions
	_, dim = MatchCapabilities(cap, &RequestCapabilities{Resolution: "2K"})
	assert.Equal(t, DimResolution, dim)
	// 未声明维度的请求仍需命中任一 profile（两条 profile 的非空维度都被满足即可）
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Resolution: "720P", Duration: 10}))
}

func mustMatch(t *testing.T, cap *ChannelCapabilities, req *RequestCapabilities) bool {
	t.Helper()
	ok, _ := MatchCapabilities(cap, req)
	return ok
}

// ---------------------------------------------------------------------------
// ValidateCapabilities 写库前校验与归一
// ---------------------------------------------------------------------------

func TestValidateCapabilities(t *testing.T) {
	assert.NoError(t, ValidateCapabilities(nil))
	assert.NoError(t, ValidateCapabilities(&ChannelCapabilities{}))

	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{MinDuration: 10, MaxDuration: 5}), "min > max 应拒绝")
	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{MinDuration: -1}), "负数下界应拒绝")
	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{MaxRefImages: -1}), "负数参考上限应拒绝")

	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{AspectRatios: []string{"0:9"}}), "宽高比边必须为正整数")
	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{AspectRatios: []string{"a:b"}}), "宽高比格式非法")
	assert.NoError(t, ValidateCapabilities(&ChannelCapabilities{AspectRatios: []string{"16:9"}}))

	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{ReferenceRoles: []string{"magic"}}), "未知参考角色应拒绝")
	assert.NoError(t, ValidateCapabilities(&ChannelCapabilities{ReferenceRoles: []string{"first_frame", "reference_video"}}))

	// 归一：去空白 + 大写 + 去重
	cap := &ChannelCapabilities{Resolutions: []string{"720p", " 1080P ", "720P"}}
	require.NoError(t, ValidateCapabilities(cap))
	assert.Equal(t, []string{"720P", "1080P"}, cap.Resolutions)

	// profile：空规则短路 + 条数上限
	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{Profiles: []CapabilityProfile{{}}}), "空 profile 应拒绝")
	big := &ChannelCapabilities{Profiles: make([]CapabilityProfile, maxProfiles+1)}
	for i := range big.Profiles {
		big.Profiles[i] = CapabilityProfile{Resolutions: []string{"1080P"}}
	}
	assert.Error(t, ValidateCapabilities(big), "profiles 超上限应拒绝")
	assert.NoError(t, ValidateCapabilities(&ChannelCapabilities{
		Profiles: []CapabilityProfile{{Resolutions: []string{"1080P"}, MaxDuration: 15}},
	}))
}

// ---------------------------------------------------------------------------
// 并集聚合 / 序列化 / 文案
// ---------------------------------------------------------------------------

func TestUnionChannelCapabilities(t *testing.T) {
	a := &ChannelCapabilities{Resolutions: []string{"768P", "1080P"}, MinDuration: 3, MaxDuration: 15}
	b := &ChannelCapabilities{Resolutions: []string{"480P", "2K"}, MinDuration: 5, MaxDuration: 30}
	u := UnionChannelCapabilities(a, b)
	assert.Equal(t, []string{"768P", "1080P", "480P", "2K"}, u.Resolutions)
	assert.Equal(t, 3, u.MinDuration, "区间并集取 min(min)")
	assert.Equal(t, 30, u.MaxDuration, "区间并集取 max(max)")

	// 任一来源未声明该维度 = 并集不限制
	u = UnionChannelCapabilities(a, &ChannelCapabilities{})
	assert.Empty(t, u.Resolutions)
	assert.Equal(t, 0, u.MinDuration)
	assert.Equal(t, 0, u.MaxDuration)

	// nil 传递
	assert.Equal(t, a, UnionChannelCapabilities(nil, a))
	assert.Equal(t, b, UnionChannelCapabilities(b, nil))

	// 三态布尔并集：任一 nil → nil；任一 true → true；否则 false
	falseV, trueV := false, true
	assert.Nil(t, UnionChannelCapabilities(&ChannelCapabilities{SupportAudio: &falseV}, &ChannelCapabilities{}).SupportAudio)
	v := UnionChannelCapabilities(&ChannelCapabilities{SupportAudio: &falseV}, &ChannelCapabilities{SupportAudio: &trueV})
	require.NotNil(t, v.SupportAudio)
	assert.True(t, *v.SupportAudio)
}

func TestMarshalUnmarshalCapabilities(t *testing.T) {
	s, err := MarshalCapabilities(nil)
	require.NoError(t, err)
	assert.Empty(t, s)
	s, err = MarshalCapabilities(&ChannelCapabilities{})
	require.NoError(t, err)
	assert.Empty(t, s, "空声明序列化为空串（NULL 语义）")

	cap := &ChannelCapabilities{Resolutions: []string{"480P", "2K"}, MinDuration: 5, MaxDuration: 30}
	s, err = MarshalCapabilities(cap)
	require.NoError(t, err)

	got, err := UnmarshalCapabilities(s)
	require.NoError(t, err)
	assert.Equal(t, cap, got)

	for _, in := range []string{"", "  ", "null", "{}"} {
		got, err := UnmarshalCapabilities(in)
		require.NoError(t, err)
		assert.Nil(t, got, "%q 应反序列化为 nil（不限制）", in)
	}
	_, err = UnmarshalCapabilities("{broken")
	assert.Error(t, err)
}

func TestFormatCapabilitiesUnion(t *testing.T) {
	assert.Empty(t, FormatCapabilitiesUnion(nil))
	assert.Empty(t, FormatCapabilitiesUnion(&ChannelCapabilities{}))
	s := FormatCapabilitiesUnion(&ChannelCapabilities{
		Resolutions: []string{"480P", "720P", "1080P"},
		MinDuration: 5, MaxDuration: 15,
		AspectRatios: []string{"16:9", "9:16"},
	})
	assert.Equal(t, "resolutions=[480P, 720P, 1080P], duration=5-15s, ratios=[16:9, 9:16]", s)
	assert.Equal(t, "duration>=5s", FormatCapabilitiesUnion(&ChannelCapabilities{MinDuration: 5}))
	assert.Equal(t, "duration<=15s", FormatCapabilitiesUnion(&ChannelCapabilities{MaxDuration: 15}))
}

// ---------------------------------------------------------------------------
// 图片维度：qualities 质量 / max_count 数量上限
// ---------------------------------------------------------------------------

func TestMatchCapabilities_ImageDimensions(t *testing.T) {
	// qualities：大小写不敏感；档位词不进此维度（请求侧归 resolution）
	cap := &ChannelCapabilities{Qualities: []string{"standard", "hd"}}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Quality: "HD"}))
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{Quality: "pro"})
	assert.False(t, ok)
	assert.Equal(t, DimQuality, dim)
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Resolution: "2K"}), "未指定质量不过滤")

	// max_count：上界语义，0/未指定永不违反；边界值命中
	cap = &ChannelCapabilities{MaxCount: 4}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Count: 4}), "边界值命中")
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Count: 0}), "未指定数量不过滤")
	ok, dim = MatchCapabilities(cap, &RequestCapabilities{Count: 8})
	assert.False(t, ok)
	assert.Equal(t, DimCount, dim)

	// profiles 组合约束内的图片维度
	cap = &ChannelCapabilities{Profiles: []CapabilityProfile{
		{Qualities: []string{"hd"}, MaxCount: 1},
		{Qualities: []string{"standard"}, MaxCount: 4},
	}}
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Quality: "hd", Count: 1}))
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Quality: "standard", Count: 4}))
	ok, dim = MatchCapabilities(cap, &RequestCapabilities{Quality: "hd", Count: 4})
	assert.False(t, ok, "高清档只允许 1 张的规则应拒绝 4 张")
	assert.Equal(t, DimProfile, dim)
}

func TestValidateCapabilities_ImageDimensions(t *testing.T) {
	// qualities 小写归一去重
	cap := &ChannelCapabilities{Qualities: []string{"HD", "hd", " Standard "}}
	require.NoError(t, ValidateCapabilities(cap))
	assert.Equal(t, []string{"hd", "standard"}, cap.Qualities)

	// max_count 非负
	assert.Error(t, ValidateCapabilities(&ChannelCapabilities{MaxCount: -1}))

	// 空声明语义保持：仅 qualities/max_count 均可独立成声明
	s, err := MarshalCapabilities(&ChannelCapabilities{MaxCount: 4})
	require.NoError(t, err)
	assert.NotEmpty(t, s, "仅数量上限也是有效声明")
	got, err := UnmarshalCapabilities(s)
	require.NoError(t, err)
	assert.Equal(t, 4, got.MaxCount)
}

func TestUnionAndFormat_ImageDimensions(t *testing.T) {
	a := &ChannelCapabilities{Qualities: []string{"standard"}, MaxCount: 4}
	b := &ChannelCapabilities{Qualities: []string{"hd"}, MaxCount: 10}
	u := UnionChannelCapabilities(a, b)
	assert.Equal(t, []string{"standard", "hd"}, u.Qualities)
	assert.Equal(t, 10, u.MaxCount, "数量上限并集取 max")

	s := FormatCapabilitiesUnion(a)
	assert.Contains(t, s, "qualities=[standard]")
	assert.Contains(t, s, "count<=4")
}

func TestMatchCapabilities_FormatAndTransparent(t *testing.T) {
	noTransparent := false
	cap := &ChannelCapabilities{Formats: []string{"png", "jpeg"}, SupportTransparent: &noTransparent}
	// 输出格式命中（大小写不敏感）
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Format: "png"}))
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Format: "JPEG"}))
	ok, dim := MatchCapabilities(cap, &RequestCapabilities{Format: "webp"})
	assert.False(t, ok)
	assert.Equal(t, DimFormat, dim)
	// 未指定格式不过滤该维度
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Count: 2}))

	// 透明背景：未声明（nil）/ 声明 true 放行；声明 false 时 transparent 请求被排除
	assert.True(t, mustMatch(t, &ChannelCapabilities{}, &RequestCapabilities{Transparent: true}))
	yesTransparent := true
	assert.True(t, mustMatch(t, &ChannelCapabilities{SupportTransparent: &yesTransparent}, &RequestCapabilities{Transparent: true}))
	ok, dim = MatchCapabilities(cap, &RequestCapabilities{Transparent: true})
	assert.False(t, ok)
	assert.Equal(t, DimTransparent, dim)
	// 未请求透明背景时 false 声明无影响
	assert.True(t, mustMatch(t, cap, &RequestCapabilities{Format: "png"}))

	// profiles 内同样生效
	pcap := &ChannelCapabilities{Profiles: []CapabilityProfile{{Formats: []string{"webp"}}}}
	assert.True(t, mustMatch(t, pcap, &RequestCapabilities{Format: "webp"}))
	assert.False(t, mustMatch(t, pcap, &RequestCapabilities{Format: "png"}))
}

func TestValidateCapabilities_FormatNormalization(t *testing.T) {
	// formats 小写归一 + jpg→jpeg 别名统一 + 去重
	cap := &ChannelCapabilities{Formats: []string{"PNG", "jpg", "jpeg"}}
	require.NoError(t, ValidateCapabilities(cap))
	assert.Equal(t, []string{"png", "jpeg"}, cap.Formats)

	// 空串剔除后全空：formats 维度视为未声明
	cap = &ChannelCapabilities{Formats: []string{"  "}}
	require.NoError(t, ValidateCapabilities(cap))
	assert.Empty(t, cap.Formats)
}

func TestUnionAndFormat_FormatTransparent(t *testing.T) {
	// formats 并集（case-fold 去重）；support_transparent 走 unionBoolPtr 三态
	f, tr := false, true
	a := &ChannelCapabilities{Formats: []string{"png"}, SupportTransparent: &f}
	b := &ChannelCapabilities{Formats: []string{"jpeg", "PNG"}, SupportTransparent: &tr}
	u := UnionChannelCapabilities(a, b)
	assert.Equal(t, []string{"png", "jpeg"}, u.Formats)
	require.NotNil(t, u.SupportTransparent)
	assert.True(t, *u.SupportTransparent, "任一 true → true")

	// 任一未声明 transparent → 不限制
	u = UnionChannelCapabilities(a, &ChannelCapabilities{Formats: []string{"webp"}})
	assert.Nil(t, u.SupportTransparent)

	// 提示文案
	s := FormatCapabilitiesUnion(&ChannelCapabilities{Formats: []string{"png", "jpeg"}, SupportTransparent: &f})
	assert.Contains(t, s, "formats=[png, jpeg]")
	assert.Contains(t, s, "transparent=unsupported")

	// 空判定：仅 formats / 仅 support_transparent 均可独立成声明
	s1, err := MarshalCapabilities(&ChannelCapabilities{Formats: []string{"png"}})
	require.NoError(t, err)
	assert.NotEmpty(t, s1)
	got, err := UnmarshalCapabilities(s1)
	require.NoError(t, err)
	assert.Equal(t, []string{"png"}, got.Formats)
	s2, err := MarshalCapabilities(&ChannelCapabilities{SupportTransparent: &f})
	require.NoError(t, err)
	assert.NotEmpty(t, s2)
	got, err = UnmarshalCapabilities(s2)
	require.NoError(t, err)
	require.NotNil(t, got.SupportTransparent)
	assert.False(t, *got.SupportTransparent)
}
