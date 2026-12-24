package common

import (
	"regexp"
	"strconv"
	"strings"
)

// 分辨率归一（渠道能力调度与计费矩阵共用同一档位词表，防两处漂移）。
// 原实现位于 internal/jsplugin/contract/usage.go，随「规格能力调度」需求下沉到
// relay/common 供调度提取链复用，contract 侧改为委托调用。

var (
	resolutionWxH = regexp.MustCompile(`^(\d+)\s*[x*×]\s*(\d+)$`)
	resolutionNum = regexp.MustCompile(`^(\d+)\s*[pP]?$`)
)

// NormalizeResolution 分辨率归一为档位键：
//   - "720p"/"720P"/"720" → "720P"；"2k"/"4K" → "2K"/"4K"
//   - "1280x720" / "720*1280" → 按短边取档（720P）；短边 1440/2160 → 2K/4K
//   - 无法识别的值原样大写返回（矩阵查价仍可大小写不敏感命中自定义档位）
func NormalizeResolution(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" {
		return ""
	}
	upper := strings.ToUpper(v)
	switch upper {
	case "2K", "4K", "8K":
		return upper
	}
	if m := resolutionWxH.FindStringSubmatch(v); m != nil {
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		short := w
		if h < short {
			short = h
		}
		return shortEdgeTier(short)
	}
	if m := resolutionNum.FindStringSubmatch(v); m != nil {
		n, _ := strconv.Atoi(m[1])
		return shortEdgeTier(n)
	}
	return upper
}

// shortEdgeTier 短边像素映射档位：>=2160 → 4K，>=1440 → 2K，其余 NNN P。
func shortEdgeTier(n int) string {
	switch {
	case n >= 2160:
		return "4K"
	case n >= 1440:
		return "2K"
	}
	return strconv.Itoa(n) + "P"
}
