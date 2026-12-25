package common

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/qianfree/team-api/relaykit/dispatch"
)

func TestExtractTaskCapabilities_NormalizedVideoBody(t *testing.T) {
	// /v1/videos 与 /v1/video/generations 归一化后的通用任务体
	body := []byte(`{
		"model": "wan-video",
		"prompt": "a cat",
		"seconds": "12",
		"size": "1280x720",
		"ratio": "16:9",
		"sound": "on",
		"references": [
			{"role": "first_frame", "url": "https://x/1.png"},
			{"role": "reference_video", "url": "https://x/2.mp4"}
		]
	}`)
	caps := ExtractTaskCapabilities(body)
	assert.Equal(t, "720P", caps.Resolution, "size 短边归一为档位")
	assert.Equal(t, 12, caps.Duration)
	assert.Equal(t, "16:9", caps.AspectRatio)
	assert.True(t, caps.NeedAudio)
	assert.Equal(t, []string{"first_frame", "reference_video"}, caps.RefRoles)
	assert.Equal(t, 1, caps.RefImageCount)
	assert.Equal(t, 1, caps.RefVideoCount)
	assert.False(t, caps.IsEmpty())
}

func TestExtractTaskCapabilities_ResolutionTierPreferred(t *testing.T) {
	// resolution 档位优先于 size；厂商原生词汇大小写不敏感
	body := []byte(`{"resolution": "2k", "size": "1920x1080", "duration": 30}`)
	caps := ExtractTaskCapabilities(body)
	assert.Equal(t, "2K", caps.Resolution)
	assert.Equal(t, 30, caps.Duration)

	// metadata / parameters 层级
	body = []byte(`{"metadata": {"resolution": "1080P", "duration": 8}, "parameters": {"aspect_ratio": "9:16"}}`)
	caps = ExtractTaskCapabilities(body)
	assert.Equal(t, "1080P", caps.Resolution)
	assert.Equal(t, 8, caps.Duration)
	assert.Equal(t, "9:16", caps.AspectRatio)
}

func TestExtractTaskCapabilities_SmartDuration(t *testing.T) {
	// -1 智能时长显式识别（ExtractTaskRequestMeta 会跳过 <=0，此处必须命中）
	caps := ExtractTaskCapabilities([]byte(`{"duration": -1}`))
	assert.Equal(t, -1, caps.Duration)
	caps = ExtractTaskCapabilities([]byte(`{"seconds": -1}`))
	assert.Equal(t, -1, caps.Duration)
	caps = ExtractTaskCapabilities([]byte(`{"metadata": {"duration": -1}}`))
	assert.Equal(t, -1, caps.Duration)
	// 未传 = 0（不过滤）
	caps = ExtractTaskCapabilities([]byte(`{"prompt": "x"}`))
	assert.Equal(t, 0, caps.Duration)
}

func TestExtractTaskCapabilities_NativeVendorBody(t *testing.T) {
	// Seedance / wan3.0 风格原生体：content[] 带 role + 首尾帧原生字段
	body := []byte(`{
		"model": "seedance",
		"content": [
			{"type": "text", "text": "prompt"},
			{"type": "image", "image_url": "https://x/a.png", "role": "last_frame"}
		],
		"first_frame_image": "https://x/first.png",
		"resolution": "1080P",
		"duration": 10,
		"generate_audio": true
	}`)
	caps := ExtractTaskCapabilities(body)
	assert.Equal(t, "1080P", caps.Resolution)
	assert.Equal(t, 10, caps.Duration)
	assert.True(t, caps.NeedAudio, "generate_audio=true")
	assert.Equal(t, []string{"first_frame", "last_frame"}, caps.RefRoles)
	assert.Equal(t, 2, caps.RefImageCount)

	// 数组形态参考图计数
	body = []byte(`{"images": ["https://x/1.png", "https://x/2.png", ""]}`)
	caps = ExtractTaskCapabilities(body)
	assert.Equal(t, []string{"reference_image"}, caps.RefRoles)
	assert.Equal(t, 2, caps.RefImageCount, "空串元素不计入")

	// 无显式 role 的 media 数组按 type 归类
	body = []byte(`{"input": {"media": [{"type": "video", "video_url": "https://x/v.mp4"}]}}`)
	caps = ExtractTaskCapabilities(body)
	assert.Equal(t, []string{"reference_video"}, caps.RefRoles)
	assert.Equal(t, 1, caps.RefVideoCount)
}

func TestExtractTaskCapabilities_AudioVariants(t *testing.T) {
	assert.True(t, ExtractTaskCapabilities([]byte(`{"sound": "on"}`)).NeedAudio)
	assert.True(t, ExtractTaskCapabilities([]byte(`{"audio": true}`)).NeedAudio)
	assert.True(t, ExtractTaskCapabilities([]byte(`{"parameters": {"generate_audio": true}}`)).NeedAudio)
	assert.False(t, ExtractTaskCapabilities([]byte(`{"sound": "off"}`)).NeedAudio)
	assert.False(t, ExtractTaskCapabilities([]byte(`{"audio": false}`)).NeedAudio)
}

func TestExtractTaskCapabilities_EmptyAndImageBody(t *testing.T) {
	// 空体 / 非视频体：零值 = 不触发能力过滤
	caps := ExtractTaskCapabilities(nil)
	assert.True(t, caps.IsEmpty())
	caps = ExtractTaskCapabilities([]byte(`{}`))
	assert.True(t, caps.IsEmpty())
	// 异步图片体：size 归一参与过滤（若渠道声明了该维度则生效）
	caps = ExtractTaskCapabilities([]byte(`{"model": "gpt-image", "size": "1024x1024", "n": 1}`))
	assert.Equal(t, "1024P", caps.Resolution)
	assert.True(t, caps.IsEmpty() == false, "携带 size 的图片请求有分辨率规格")
}

func TestCapabilityMismatchErrorMessage(t *testing.T) {
	e := &CapabilityMismatchError{Model: "wan-video", Supported: "resolutions=[480P, 2K], duration=5-30s"}
	msg := e.Error()
	assert.Contains(t, msg, `"wan-video"`)
	assert.Contains(t, msg, "resolutions=[480P, 2K]")
	assert.Contains(t, msg, "combinations may be further restricted")
	assert.NotContains(t, msg, "channel", "不得暴露渠道内部信息")
}

func TestExtractTaskCapabilities_ImageDimensions(t *testing.T) {
	// OpenAI 风格图片体：size 短边归档 / n / quality 全提取
	caps := ExtractTaskCapabilities([]byte(`{
		"model": "gpt-image", "prompt": "a cat",
		"size": "1792x1024", "quality": "HD", "n": 4
	}`))
	assert.Equal(t, "1024P", caps.Resolution, "像素尺寸经短边归一入档位")
	assert.Equal(t, "hd", caps.Quality)
	assert.Equal(t, 4, caps.Count)

	// Gemini 风格 quality=2K：进 resolution 不进 quality
	caps = ExtractTaskCapabilities([]byte(`{"quality": "2k"}`))
	assert.Equal(t, "2K", caps.Resolution)
	assert.Equal(t, "", caps.Quality, "档位词不进质量维度")

	// "auto" 尺寸经归一原样大写（档位白名单可显式声明）；n 缺省 0
	caps = ExtractTaskCapabilities([]byte(`{"size": "auto"}`))
	assert.Equal(t, "AUTO", caps.Resolution)
	assert.Equal(t, 0, caps.Count)

	// parameters 层级 + 星号分隔符（短边归档同样生效）
	caps = ExtractTaskCapabilities([]byte(`{"parameters": {"size": "1024*1024", "sample_count": 6}}`))
	assert.Equal(t, "1024P", caps.Resolution)
	assert.Equal(t, 6, caps.Count)
}

func TestExtractTaskCapabilities_FormatTransparent(t *testing.T) {
	// output_format 优先 + jpg→jpeg 归一 + 透明背景
	caps := ExtractTaskCapabilities([]byte(`{
		"output_format": "JPG", "format": "png", "background": "Transparent"
	}`))
	assert.Equal(t, "jpeg", caps.Format, "output_format 优先，jpg 归一为 jpeg")
	assert.True(t, caps.Transparent)

	// 通用 format 兜底（output_format 缺失）+ transparent_background 真值
	caps = ExtractTaskCapabilities([]byte(`{"parameters": {"format": "WebP", "transparent_background": true}}`))
	assert.Equal(t, "webp", caps.Format)
	assert.True(t, caps.Transparent)

	// background=opaque 不构成透明约束
	caps = ExtractTaskCapabilities([]byte(`{"background": "opaque"}`))
	assert.False(t, caps.Transparent)
	assert.True(t, caps.IsEmpty())
}

func TestCapsFromRequestMeta(t *testing.T) {
	// nil 安全
	assert.True(t, CapsFromRequestMeta(nil).IsEmpty())

	// 常规映射 + 参考图存在性 → 数量与角色
	meta := &RequestMeta{
		Resolution: "1024P", AspectRatio: "16:9",
		Quality: "hd", Count: 2, HasRefImage: true,
		Format: "png", Transparent: true,
	}
	caps := CapsFromRequestMeta(meta)
	assert.Equal(t, "1024P", caps.Resolution)
	assert.Equal(t, "16:9", caps.AspectRatio)
	assert.Equal(t, "hd", caps.Quality)
	assert.Equal(t, 2, caps.Count)
	assert.Equal(t, "png", caps.Format)
	assert.True(t, caps.Transparent)
	assert.Equal(t, 1, caps.RefImageCount)
	assert.Equal(t, []string{"reference_image"}, caps.RefRoles)

	// 新维度与渠道声明联动：formats 白名单 / support_transparent=false 均可拦截
	ok2, dim2 := dispatch.MatchCapabilities(
		&dispatch.ChannelCapabilities{Formats: []string{"jpeg"}},
		CapsFromRequestMeta(&RequestMeta{Format: "png"}))
	assert.False(t, ok2)
	assert.Equal(t, dispatch.DimFormat, dim2)
	ok2, dim2 = dispatch.MatchCapabilities(
		&dispatch.ChannelCapabilities{SupportTransparent: boolPtr(false)},
		CapsFromRequestMeta(&RequestMeta{Transparent: true}))
	assert.False(t, ok2)
	assert.Equal(t, dispatch.DimTransparent, dim2)

	// support_references=false 可拦截图生图请求
	ok, _ := dispatch.MatchCapabilities(
		&dispatch.ChannelCapabilities{SupportReferences: boolPtr(false)},
		CapsFromRequestMeta(&RequestMeta{HasRefImage: true}))
	assert.False(t, ok, "仅文生渠道应拦图生图请求")
}

func boolPtr(b bool) *bool { return &b }
