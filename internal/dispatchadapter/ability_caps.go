package dispatchadapter

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
)

// AbilityCaps chn_abilities.capabilities 列的规范形状（渠道×模型级能力配置）。
// 空值语义 = 不限制：resolutions 空 → 不限分辨率档位；max_reference_video_seconds <=0 → 不限参考视频时长。
// 管理后台写入（internal/logic/admin/channel.go 校验归一后 marshal）与调度目录读取共用本定义。
type AbilityCaps struct {
	Resolutions     []string `json:"resolutions,omitempty"`                 // 支持的分辨率档位（厂商原生词汇，如 "480P"/"2K"）
	MaxRefVideoSecs float64  `json:"max_reference_video_seconds,omitempty"` // 参考视频最大时长（秒）
}

// Empty 是否未配置任何能力约束（两者均不限制）。
func (c AbilityCaps) Empty() bool {
	return len(c.Resolutions) == 0 && c.MaxRefVideoSecs <= 0
}

// ParseAbilityCaps 解析 capabilities JSONB 列。空串 / null 返回零值（未配置）；
// 非法 JSON 容错为未配置并 warn——能力配置损坏不应把整行渠道挡在调度目录外。
func ParseAbilityCaps(raw string) AbilityCaps {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return AbilityCaps{}
	}
	var caps AbilityCaps
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		g.Log().Warningf(context.Background(),
			"dispatchadapter: 解析 chn_abilities.capabilities 失败，按未配置处理: %v, raw=%s", err, raw)
		return AbilityCaps{}
	}
	return caps
}
