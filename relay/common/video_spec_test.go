package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtractVideoRequestSpec(t *testing.T) {
	// metadata.resolution + reference_video 时长取最大
	body := []byte(`{
		"model": "MiniMax-H3",
		"prompt": "p",
		"metadata": {"resolution": "1080P", "duration": 6},
		"references": [
			{"role": "reference_image", "url": "https://a.com/i.png", "duration": 99},
			{"role": "reference_video", "url": "https://a.com/v1.mp4", "duration": 12.5},
			{"role": "reference_video", "url": "https://a.com/v2.mp4", "duration": 20}
		]
	}`)
	spec := ExtractVideoRequestSpec(body)
	assert.Equal(t, "1080P", spec.Resolution)
	assert.Equal(t, 20.0, spec.MaxRefVideoSecs)
	assert.False(t, spec.Empty())

	// 顶层 resolution 优先于 metadata
	spec = ExtractVideoRequestSpec([]byte(`{"resolution": "2K", "metadata": {"resolution": "480P"}}`))
	assert.Equal(t, "2K", spec.Resolution)

	// 未指定分辨率、无 reference_video 声明 → 空
	spec = ExtractVideoRequestSpec([]byte(`{"model": "m", "metadata": {"size": "1920x1080"}}`))
	assert.True(t, spec.Empty())

	// duration 只认 reference_video；首帧图片不计
	spec = ExtractVideoRequestSpec([]byte(`{"references": [{"role": "first_frame", "url": "u", "duration": 30}]}`))
	assert.Equal(t, 0.0, spec.MaxRefVideoSecs)

	// 非法 JSON / 空体 → 零值
	assert.True(t, ExtractVideoRequestSpec([]byte(`{`)).Empty())
	assert.True(t, ExtractVideoRequestSpec(nil).Empty())
}
