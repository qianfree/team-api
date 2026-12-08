package admin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNormalizeAbilityCaps 能力配置归一：档位去空白大写去重、空档位跳过、非法输入 400。
func TestNormalizeAbilityCaps(t *testing.T) {
	caps, err := normalizeAbilityCaps([]string{" 768p ", "1080P", "768P", ""}, 30)
	require.NoError(t, err)
	assert.Equal(t, []string{"768P", "1080P"}, caps.Resolutions)
	assert.Equal(t, 30.0, caps.MaxRefVideoSecs)
	assert.False(t, caps.Empty())

	// 全空 = 不限制
	caps, err = normalizeAbilityCaps(nil, 0)
	require.NoError(t, err)
	assert.True(t, caps.Empty())

	// 负时长拒绝；超长档位拒绝
	_, err = normalizeAbilityCaps(nil, -1)
	assert.Error(t, err)
	_, err = normalizeAbilityCaps([]string{"THIS-IS-A-VERY-LONG-RESOLUTION"}, 0)
	assert.Error(t, err)
}
