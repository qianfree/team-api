package common

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/qianfree/team-api/relaykit/dispatch"
)

// ExtractTaskCapabilities 从异步任务请求体提取规格能力需求（供调度硬过滤）。
//
// 输入为归一化通用任务体 / 厂商原生视频体 / 异步图片体（与 ExtractTaskRequestMeta
// 同源的动态 map 提取，无 relayMode 依赖——非视频任务体不含这些字段，提取结果
// 为空即不过滤）。提取口径：
//   - Resolution：顶层/metadata/parameters 的 resolution 档位 > size 短边归一
//     （NormalizeResolution，与计费矩阵同词表）
//   - Duration：duration/seconds（顶层/metadata/parameters），-1 显式识别为智能时长，
//     >0 取整秒；未传 0 不过滤
//   - AspectRatio：aspect_ratio/ratio（顶层 > metadata > parameters，首值锁定）
//   - NeedAudio：sound=="on" / audio==true / generate_audio==true（任一层级）
//   - RefRoles/Ref*Count：references[].role 去重 + 厂商原生首尾帧/参考图/参考视频字段
//
// 未传的维度保持零值（不过滤）：适配器/插件对未传参数应使用渠道自身默认值，
// 严禁在提取前注入跨渠道冲突的默认值（见设计方案 §5.5）。
func ExtractTaskCapabilities(body []byte) *dispatch.RequestCapabilities {
	caps := &dispatch.RequestCapabilities{}
	var req map[string]any
	if len(body) > 0 {
		_ = json.Unmarshal(body, &req)
	}
	if req == nil {
		return caps
	}
	md, _ := req["metadata"].(map[string]any)
	params, _ := req["parameters"].(map[string]any)
	input, _ := req["input"].(map[string]any)

	// 1. 分辨率：resolution 档位优先，缺失时由 size 短边归一
	for _, m := range []map[string]any{req, md, params} {
		if v := NormalizeResolution(mapString(m, "resolution")); v != "" {
			caps.Resolution = v
			break
		}
	}
	if caps.Resolution == "" {
		for _, m := range []map[string]any{req, md, params} {
			if v := NormalizeResolution(mapString(m, "size")); v != "" {
				caps.Resolution = v
				break
			}
		}
	}

	// 1.6 质量/画质（图片 quality、kling mode std/pro）：档位词（1K/2K/NNNP）归
	// resolution 维度（与 RequestMeta.assignQuality 同口径，Gemini 生图用 quality 传档位），
	// 其余小写归入质量
	for _, cand := range []string{
		mapString(req, "quality"), mapString(md, "quality"), mapString(params, "quality"),
		mapString(md, "mode"), mapString(req, "mode"),
	} {
		v := cleanMetaStr(cand)
		if v == "" {
			continue
		}
		if isResolutionTier(v) {
			if caps.Resolution == "" {
				caps.Resolution = strings.ToUpper(v)
			}
			continue
		}
		caps.Quality = strings.ToLower(v)
		break
	}

	// 1.7 生成数量（图片 n 等）：未传 = 0 = 不过滤（max_count 是上界，0/1 永不违反）
	for _, v := range []any{
		mapVal(req, "n"),
		mapVal(params, "n"),
		mapVal(params, "sampleCount"),
		mapVal(params, "sample_count"),
	} {
		if n := int(anyToFloat(v)); n > 0 {
			caps.Count = n
			break
		}
	}

	// 1.8 输出格式与透明背景：output_format 优先于通用 format（jpg→jpeg 归一，
	// 与渠道声明侧同口径）；background=transparent / transparent_background 真值
	for _, cand := range []string{
		mapString(req, "output_format"), mapString(req, "format"),
		mapString(md, "output_format"), mapString(md, "format"),
		mapString(params, "output_format"), mapString(params, "format"),
	} {
		if v := strings.ToLower(cleanMetaStr(cand)); v != "" {
			if v == "jpg" {
				v = "jpeg"
			}
			caps.Format = v
			break
		}
	}
	if strings.EqualFold(mapString(req, "background"), "transparent") ||
		strings.EqualFold(mapString(md, "background"), "transparent") ||
		anyToBool(mapVal(req, "transparent_background")) ||
		anyToBool(mapVal(params, "transparent_background")) {
		caps.Transparent = true
	}

	// 2. 时长：-1 智能时长显式识别（ExtractTaskRequestMeta 跳过 <=0，此处必须单判）
	for _, v := range []any{
		mapVal(req, "duration"), mapVal(req, "seconds"),
		mapVal(md, "duration"), mapVal(md, "seconds"),
		mapVal(params, "duration"), mapVal(params, "durationSeconds"),
	} {
		if f := anyToFloat(v); f != 0 {
			if f < 0 {
				caps.Duration = -1
			} else {
				caps.Duration = int(f)
			}
			break
		}
	}

	// 3. 宽高比（首值锁定）
	for _, cand := range []string{
		mapString(req, "aspect_ratio"), mapString(req, "ratio"),
		mapString(md, "aspect_ratio"), mapString(md, "ratio"),
		mapString(params, "aspect_ratio"), mapString(params, "ratio"),
	} {
		if cand != "" {
			caps.AspectRatio = strings.TrimSpace(cand)
			break
		}
	}

	// 4. 音频：sound=="on" / audio==true / generate_audio==true
	for _, m := range []map[string]any{req, md, params} {
		if mapString(m, "sound") == "on" ||
			anyToBool(mapVal(m, "audio")) || anyToBool(mapVal(m, "generate_audio")) {
			caps.NeedAudio = true
			break
		}
	}

	// 5. 参考素材
	collectReferenceCaps(caps, req, md, input)
	return caps
}

// CapsFromRequestMeta 同步管线（/v1/images/* 等通用 RelayHandler、同步异步化 worker）
// 的规格转换：RequestMeta 由成熟提取器产出（multipart 白名单字段、Gemini quality→
// resolution 归一、OpenAI image_config 均已处理），此处只做纯内存映射，零解析开销。
// 视频维度（时长/音频/参考角色）在同步图片路径天然为零值。
func CapsFromRequestMeta(m *RequestMeta) *dispatch.RequestCapabilities {
	caps := &dispatch.RequestCapabilities{}
	if m == nil {
		return caps
	}
	caps.Resolution = m.Resolution
	caps.AspectRatio = m.AspectRatio
	caps.Quality = strings.ToLower(strings.TrimSpace(m.Quality))
	caps.Count = m.Count
	caps.Format = m.Format // 提取侧已归一（小写 + jpg→jpeg）
	caps.Transparent = m.Transparent
	// 参考图/视频存在性 → 数量 1 + 对应角色（support_references=false / max_ref_* /
	// reference_roles 白名单可拦图生图与编辑请求）
	if m.HasRefImage {
		caps.RefImageCount = 1
		caps.RefRoles = append(caps.RefRoles, RefRoleReferenceImage)
	}
	if m.HasRefVideo {
		caps.RefVideoCount = 1
		caps.RefRoles = append(caps.RefRoles, RefRoleReferenceVideo)
	}
	return caps
}

// collectReferenceCaps 汇总请求中的参考素材角色与分类计数。
// 角色词汇与 VideoReference 的 role 枚举对齐（first_frame/last_frame/reference_image/
// reference_video/reference_audio/file/link）；厂商原生字段按语义归入对应角色。
func collectReferenceCaps(caps *dispatch.RequestCapabilities, req, md, input map[string]any) {
	roleCount := map[string]int{}
	// 仅接受已知角色（ReferenceKind 对 file/link 也返回非空类别）
	addRole := func(role string, n int) {
		if n > 0 && ReferenceKind(role) != "" {
			roleCount[role] += n
		}
	}

	// 统一 references[]（OpenAI Videos / video_generations / 归一化任务体）
	if refs, ok := mapVal(req, "references").([]any); ok {
		for _, item := range refs {
			rm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			role := strings.ToLower(strings.TrimSpace(mapString(rm, "role")))
			if role == "" {
				role = RefRoleReferenceImage
			}
			addRole(role, 1)
		}
	}

	// content[] / media[] 原生数组（Seedance / MiniMax H3 / wan3.0）：
	// 有显式 role 用 role，否则按 type 归入 reference_image / reference_video
	for _, holder := range []map[string]any{req, input} {
		for _, arrKey := range []string{"content", "media"} {
			arr, ok := mapVal(holder, arrKey).([]any)
			if !ok {
				continue
			}
			for _, item := range arr {
				im, ok := item.(map[string]any)
				if !ok {
					continue
				}
				role := strings.ToLower(strings.TrimSpace(mapString(im, "role")))
				if role != "" {
					addRole(role, 1)
					continue
				}
				typ := strings.ToLower(strings.TrimSpace(mapString(im, "type")))
				switch typ {
				case "image", "image_url", "input_image":
					addRole(RefRoleReferenceImage, 1)
				case "video", "video_url", "input_video":
					addRole(RefRoleReferenceVideo, 1)
				}
			}
		}
	}

	// 常见原生参考字段（顶层 / metadata / input），按语义归入对应角色
	for _, m := range []map[string]any{req, md, input} {
		addRole(RefRoleFirstFrame, countRefValues(m, "first_frame_image", "first_frame_url", "first_frame"))
		addRole(RefRoleLastFrame, countRefValues(m, "last_frame_image", "last_frame_url", "last_frame", "image_tail"))
		addRole(RefRoleReferenceImage, countRefValues(m, "image", "images", "image_url", "ref_img", "subject_reference", "img_url"))
		addRole(RefRoleReferenceVideo, countRefValues(m, "video", "video_url", "input_video", "reference_video"))
	}

	if len(roleCount) == 0 {
		return
	}
	for _, role := range []string{
		RefRoleFirstFrame, RefRoleLastFrame, RefRoleReferenceImage,
		RefRoleReferenceVideo, RefRoleReferenceAudio, RefRoleFile, RefRoleLink,
	} {
		if roleCount[role] > 0 {
			caps.RefRoles = append(caps.RefRoles, role)
		}
	}
	caps.RefImageCount = roleCount[RefRoleFirstFrame] + roleCount[RefRoleLastFrame] + roleCount[RefRoleReferenceImage]
	caps.RefVideoCount = roleCount[RefRoleReferenceVideo]
	caps.RefAudioCount = roleCount[RefRoleReferenceAudio]
}

// countRefValues 统计字段非空取值个数：数组按非空元素计，标量非空计 1。
func countRefValues(m map[string]any, keys ...string) int {
	if m == nil {
		return 0
	}
	n := 0
	for _, k := range keys {
		switch v := mapVal(m, k).(type) {
		case []any:
			for _, it := range v {
				if !isEmptyRefItem(it) {
					n++
				}
			}
		case string:
			if strings.TrimSpace(v) != "" {
				n++
			}
		case map[string]any:
			if len(v) > 0 {
				n++
			}
		}
	}
	return n
}

func isEmptyRefItem(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) == ""
	case map[string]any:
		return len(t) == 0
	}
	return v == nil
}

// CapabilityMismatchError 全部候选渠道均因规格能力不匹配被调度硬排除。
// 对外映射 400 / invalid_request_error / unsupported_parameters（区别于
// 「无可用渠道」的 503）；Supported 为模型能力并集提示（可能为空 = 各渠道
// 均未声明该维度）。并集是逐维度聚合，跨维度组合可能进一步受限。
type CapabilityMismatchError struct {
	Model     string
	Supported string
}

func (e *CapabilityMismatchError) Error() string {
	msg := fmt.Sprintf("model %q does not support the requested parameters", e.Model)
	if e.Supported != "" {
		msg += "; supported: " + e.Supported
	}
	msg += ". Note: some parameter combinations may be further restricted."
	return msg
}
