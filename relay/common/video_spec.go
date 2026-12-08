package common

import (
	"encoding/json"
	"strings"
)

// VideoRequestSpec 从归一任务体提取的请求规格（调度能力过滤的输入，供任务入口
// 在选渠道前转换为 dispatch.RequestSpec）。
type VideoRequestSpec struct {
	Resolution      string  // 显式指定的分辨率档位（厂商原生词汇，如 "1080P"/"2K"）；空 = 未指定
	MaxRefVideoSecs float64 // references[] 中 reference_video 角色声明的最大时长（秒）；<=0 = 未声明
}

// Empty 是否无任何规格约束（两维度均未指定，能力过滤不生效）。
func (s VideoRequestSpec) Empty() bool {
	return s.Resolution == "" && s.MaxRefVideoSecs <= 0
}

// ExtractVideoRequestSpec 从通用任务体（BuildVideosTaskBody 产物，JSON 字节）提取规格。
//
// 只认显式字段、与厂商适配器的解析口径对齐：
//   - 分辨率：顶层 resolution > metadata.resolution（厂商原生档位词汇，不换算）；
//     未指定则不做判断——适配器默认档（模型级、与渠道无关）不进路由；
//   - 参考视频时长：仅 reference_video 角色的 duration 声明参与（网关不探测视频
//     元数据，客户端声明才有；图片/音频参考不计时长）。
//
// 解析失败/字段缺失一律返回零值（不过滤），防御性读取。
func ExtractVideoRequestSpec(body []byte) VideoRequestSpec {
	var req map[string]any
	if err := json.Unmarshal(body, &req); err != nil {
		return VideoRequestSpec{}
	}
	spec := VideoRequestSpec{}
	if res, _ := req["resolution"].(string); res != "" {
		spec.Resolution = strings.TrimSpace(res)
	}
	if md, _ := req["metadata"].(map[string]any); md != nil {
		if res, _ := md["resolution"].(string); res != "" && spec.Resolution == "" {
			spec.Resolution = strings.TrimSpace(res)
		}
	}
	if refs, ok := req["references"].([]any); ok {
		for _, item := range refs {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if role, _ := m["role"].(string); role != RefRoleReferenceVideo {
				continue
			}
			if d, ok := m["duration"].(float64); ok && d > spec.MaxRefVideoSecs {
				spec.MaxRefVideoSecs = d
			}
		}
	}
	return spec
}
