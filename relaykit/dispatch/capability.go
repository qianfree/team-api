package dispatch

import "strings"

// capsMatch 渠道规格能力是否满足请求规格（纯函数）。
//
// 过滤语义（只做减法，未配置不收紧）：
//   - spec 为 nil（非任务路径 / 无规格）→ 恒通过；
//   - 请求未指定该维度（分辨率空 / 时长 <=0）或渠道未配置该能力
//     （ResolutionCaps 空 / MaxRefVideoSecs <=0）→ 该维度不判断；
//   - 分辨率按归一后（去空白 + 大写）精确匹配档位词汇；时长要求渠道上限 >= 请求声明值。
//
// 能力不匹配是确定性的不可服务（选了必失败且视频提交类 ReplayUnsafe 无重试预算），
// 与熔断 / 健康无关——排除不计渠道健康、不喂熔断计数。
func capsMatch(spec *RequestSpec, ch Channel) bool {
	if spec == nil {
		return true
	}
	if spec.Resolution != "" && len(ch.ResolutionCaps) > 0 {
		req := normalizeResolution(spec.Resolution)
		matched := false
		for _, cap := range ch.ResolutionCaps {
			if normalizeResolution(cap) == req {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if spec.MaxRefVideoSecs > 0 && ch.MaxRefVideoSecs > 0 && ch.MaxRefVideoSecs < spec.MaxRefVideoSecs {
		return false
	}
	return true
}

// normalizeResolution 分辨率档位归一：去空白 + 大写（"768p" 与 "768P" 等价）。
func normalizeResolution(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}
