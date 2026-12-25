package common

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/qianfree/team-api/relay/constant"
)

const maxRequestMetaStrRunes = 32

// RequestMeta 跨日志表（bil_usage_logs / tsk_model_tasks / aud_request_logs）统一的请求规格元数据。
// 仅保留纯标量字段（不含 prompt/URL/base64），管理端与租户端均可直接展示。
type RequestMeta struct {
	Resolution  string  `json:"resolution,omitempty"`    // 清晰度档位（统一大写：480P / 720P / 1080P / 1K / 2K / 4K）
	Size        string  `json:"size,omitempty"`          // 像素尺寸（1024x1024 / 1536x1024 / auto；* 规整为 x）
	AspectRatio string  `json:"aspect_ratio,omitempty"`  // 宽高比（1:1 / 16:9 / 9:16 / 3:2）
	Quality     string  `json:"quality,omitempty"`       // 质量/画质（low / medium / high / standard / hd / auto / std / pro）
	Count       int     `json:"count,omitempty"`         // 生成数量（>0 时写入）
	Format      string  `json:"format,omitempty"`        // 输出格式（png / jpeg / webp；jpg 归一为 jpeg；response_format 传输编码不采集）
	Transparent bool    `json:"transparent,omitempty"`   // 明确请求透明背景（background="transparent"）
	Duration    float64 `json:"duration,omitempty"`      // 视频时长（秒，>0 时写入）
	HasRefImage bool    `json:"has_ref_image,omitempty"` // 是否有参考图（含图生图、首尾帧、参考图）
	HasRefVideo bool    `json:"has_ref_video,omitempty"` // 是否有参考视频
}

// IsEmpty 是否无任何有效规格字段。
func (m *RequestMeta) IsEmpty() bool {
	if m == nil {
		return true
	}
	return m.Resolution == "" &&
		m.Size == "" &&
		m.AspectRatio == "" &&
		m.Quality == "" &&
		m.Count <= 0 &&
		m.Format == "" &&
		!m.Transparent &&
		m.Duration <= 0 &&
		!m.HasRefImage &&
		!m.HasRefVideo
}

// Clone 深拷贝（nil 安全）。
func (m *RequestMeta) Clone() *RequestMeta {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

// MarshalJSONString 序列化为紧凑 JSON 字符串；空对象返回空串（对应 DB NULL）。
func (m *RequestMeta) MarshalJSONString() string {
	if m.IsEmpty() {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

// ParseRequestMeta 容错解析 DB/API 中的 request_meta（支持 string / []byte / json.RawMessage / *RequestMeta）。
// 空值、非法 JSON 或全零值均返回 nil。
func ParseRequestMeta(raw any) *RequestMeta {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case *RequestMeta:
		if v.IsEmpty() {
			return nil
		}
		return v.Clone()
	case RequestMeta:
		if v.IsEmpty() {
			return nil
		}
		cp := v
		return &cp
	case string:
		s := strings.TrimSpace(v)
		if s == "" || s == "null" || s == "{}" {
			return nil
		}
		var m RequestMeta
		if err := json.Unmarshal([]byte(s), &m); err != nil || m.IsEmpty() {
			return nil
		}
		return &m
	case []byte:
		if len(v) == 0 {
			return nil
		}
		return ParseRequestMeta(string(v))
	case json.RawMessage:
		if len(v) == 0 {
			return nil
		}
		return ParseRequestMeta(string(v))
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		return ParseRequestMeta(string(b))
	}
}

// MergeRequestMetaMaterialUsage 用任务终态上游返回的实际计量合并更新 RequestMeta。
// 返回合并后的对象（可能为 nil）及是否发生变更。
func MergeRequestMetaMaterialUsage(meta *RequestMeta, mu *TaskMaterialUsage) (*RequestMeta, bool) {
	if mu == nil {
		return meta, false
	}
	out := meta.Clone()
	if out == nil {
		out = &RequestMeta{}
	}
	changed := false

	if res := cleanMetaStr(mu.Resolution); res != "" {
		beforeRes, beforeSize, beforeRatio := out.Resolution, out.Size, out.AspectRatio
		assignSizeOrResolution(out, res, true, true)
		if out.Resolution != beforeRes || out.Size != beforeSize || out.AspectRatio != beforeRatio {
			changed = true
		}
	}
	if mu.OutputSeconds > 0 && out.Duration != mu.OutputSeconds {
		out.Duration = mu.OutputSeconds
		changed = true
	}
	if mu.InputImageCount > 0 && !out.HasRefImage {
		out.HasRefImage = true
		changed = true
	}
	if mu.InputVideoSeconds > 0 && !out.HasRefVideo {
		out.HasRefVideo = true
		changed = true
	}
	if mu.Facts != nil {
		if cnt := int(anyToFloat(mu.Facts["output_count"])); cnt > 0 && out.Count == 0 {
			out.Count = cnt
			changed = true
		}
	}

	if out.IsEmpty() {
		return nil, false
	}
	if !changed {
		return meta, false
	}
	return out, true
}

// ExtractRelayRequestMeta 从同步/流式 HTTP 请求顶层字段提取 RequestMeta。
// 覆盖图片生成/编辑（JSON 与 multipart）、Gemini 原生生图、OpenAI Chat image_config、
// OpenAI Responses image_generation 工具。普通纯文本/视觉对话不产生噪音记录，返回 nil。
func ExtractRelayRequestMeta(relayMode constant.RelayMode, rawRequest map[string]json.RawMessage) *RequestMeta {
	if len(rawRequest) == 0 && relayMode != constant.RelayModeImagesEdits {
		return nil
	}

	m := &RequestMeta{}
	switch relayMode {
	case constant.RelayModeImagesGenerations, constant.RelayModeImagesEdits:
		assignSizeOrResolution(m, rawJSONString(rawRequest["resolution"]), true, false)
		assignSizeOrResolution(m, rawJSONString(rawRequest["size"]), false, false)
		if ar := rawJSONString(rawRequest["aspect_ratio"]); ar != "" {
			assignAspectRatio(m, ar)
		} else if ar := rawJSONString(rawRequest["ratio"]); ar != "" {
			assignAspectRatio(m, ar)
		}
		assignQuality(m, rawJSONString(rawRequest["quality"]))

		// 输出格式：output_format（gpt-image-1 等官方字段）优先，兼容通用 format；
		// response_format（url/b64_json）是传输编码不是图片格式，不采集
		assignFormat(m, rawJSONString(rawRequest["output_format"]))
		assignFormat(m, rawJSONString(rawRequest["format"]))
		// 透明背景：background=transparent（opaque/auto 不构成规格约束）
		if strings.EqualFold(rawJSONString(rawRequest["background"]), "transparent") {
			m.Transparent = true
		}

		if n := rawJSONPositiveInt(rawRequest["n"]); n > 0 {
			m.Count = n
		} else {
			m.Count = 1
		}

		if relayMode == constant.RelayModeImagesEdits ||
			hasNonEmptyRawField(rawRequest, "image", "images", "ref_img", "input_image", "mask") {
			m.HasRefImage = true
		}

	case constant.RelayModeGeminiChat:
		// Gemini generateContent: generationConfig.imageConfig / generation_config.image_config
		hasImageGen := false
		for _, gcKey := range []string{"generationConfig", "generation_config"} {
			if gcRaw, ok := rawRequest[gcKey]; ok && len(gcRaw) > 0 {
				var gc map[string]json.RawMessage
				if json.Unmarshal(gcRaw, &gc) == nil {
					for _, icKey := range []string{"imageConfig", "image_config"} {
						if icRaw, ok := gc[icKey]; ok && len(icRaw) > 0 {
							var ic map[string]json.RawMessage
							if json.Unmarshal(icRaw, &ic) == nil {
								hasImageGen = true
								assignSizeOrResolution(m, rawJSONString(ic["imageSize"]), true, false)
								assignSizeOrResolution(m, rawJSONString(ic["image_size"]), true, false)
								assignAspectRatio(m, rawJSONString(ic["aspectRatio"]))
								assignAspectRatio(m, rawJSONString(ic["aspect_ratio"]))
							}
						}
					}
					if !hasImageGen {
						hasImageGen = geminiModalitiesHasImage(gc["responseModalities"]) ||
							geminiModalitiesHasImage(gc["response_modalities"])
					}
				}
			}
		}
		// Imagen predict: parameters.{imageSize, aspectRatio, sampleCount}
		if pRaw, ok := rawRequest["parameters"]; ok && len(pRaw) > 0 {
			var params map[string]json.RawMessage
			if json.Unmarshal(pRaw, &params) == nil {
				if v := rawJSONString(params["imageSize"]); v != "" {
					hasImageGen = true
					assignSizeOrResolution(m, v, true, false)
				}
				if v := rawJSONString(params["image_size"]); v != "" {
					hasImageGen = true
					assignSizeOrResolution(m, v, true, false)
				}
				if v := rawJSONString(params["aspectRatio"]); v != "" {
					hasImageGen = true
					assignAspectRatio(m, v)
				}
				if v := rawJSONString(params["aspect_ratio"]); v != "" {
					hasImageGen = true
					assignAspectRatio(m, v)
				}
				if n := rawJSONPositiveInt(params["sampleCount"]); n > 0 {
					hasImageGen = true
					m.Count = n
				} else if n := rawJSONPositiveInt(params["sample_count"]); n > 0 {
					hasImageGen = true
					m.Count = n
				}
			}
		}
		if hasImageGen && geminiContentsHasImage(rawRequest["contents"]) {
			m.HasRefImage = true
		}

	case constant.RelayModeChatCompletions:
		// OpenAI Chat 扩展字段 image_config（Gemini 等模型生图用）
		if icRaw, ok := rawRequest["image_config"]; ok && len(icRaw) > 0 {
			var ic map[string]json.RawMessage
			if json.Unmarshal(icRaw, &ic) == nil {
				assignSizeOrResolution(m, rawJSONString(ic["image_size"]), true, false)
				assignSizeOrResolution(m, rawJSONString(ic["imageSize"]), true, false)
				assignAspectRatio(m, rawJSONString(ic["aspect_ratio"]))
				assignAspectRatio(m, rawJSONString(ic["aspectRatio"]))
				if chatMessagesHasImage(rawRequest["messages"]) {
					m.HasRefImage = true
				}
			}
		}

	case constant.RelayModeResponses:
		// OpenAI Responses API image_generation 工具配置
		if toolsRaw, ok := rawRequest["tools"]; ok && len(toolsRaw) > 0 {
			var tools []map[string]json.RawMessage
			if json.Unmarshal(toolsRaw, &tools) == nil {
				for _, t := range tools {
					if rawJSONString(t["type"]) != "image_generation" {
						continue
					}
					assignSizeOrResolution(m, rawJSONString(t["size"]), false, false)
					assignQuality(m, rawJSONString(t["quality"]))
					assignFormat(m, rawJSONString(t["output_format"]))
					if strings.EqualFold(rawJSONString(t["background"]), "transparent") {
						m.Transparent = true
					}
					if responsesInputHasImage(rawRequest["input"]) {
						m.HasRefImage = true
					}
					break
				}
			}
		}
	}

	if m.IsEmpty() {
		return nil
	}
	return m
}

// ExtractTaskRequestMeta 从异步任务请求体（含归一化任务体、原生视频体、异步图片体）与计费 ratios 提取 RequestMeta。
func ExtractTaskRequestMeta(relayMode constant.RelayMode, body []byte, ratios map[string]any) *RequestMeta {
	m := &RequestMeta{}

	var req map[string]any
	if len(body) > 0 {
		_ = json.Unmarshal(body, &req)
	}

	var md, params, input map[string]any
	if req != nil {
		md, _ = req["metadata"].(map[string]any)
		params, _ = req["parameters"].(map[string]any)
		input, _ = req["input"].(map[string]any)
	}

	// 1. 分辨率档位：顶层 resolution > metadata.resolution > parameters.resolution > ratios["spec.resolution"]
	for _, candidate := range []string{
		mapString(req, "resolution"),
		mapString(md, "resolution"),
		mapString(params, "resolution"),
		mapString(ratios, "spec.resolution"),
	} {
		if candidate != "" {
			assignSizeOrResolution(m, candidate, true, false)
		}
	}

	// 2. 像素尺寸：顶层 size > metadata.size > parameters.size
	for _, candidate := range []string{
		mapString(req, "size"),
		mapString(md, "size"),
		mapString(params, "size"),
	} {
		if candidate != "" {
			assignSizeOrResolution(m, candidate, false, false)
		}
	}

	// 3. 宽高比
	for _, candidate := range []string{
		mapString(req, "aspect_ratio"),
		mapString(req, "ratio"),
		mapString(md, "aspect_ratio"),
		mapString(md, "ratio"),
		mapString(params, "aspect_ratio"),
		mapString(params, "ratio"),
	} {
		if candidate != "" {
			assignAspectRatio(m, candidate)
			if m.AspectRatio != "" {
				break
			}
		}
	}

	// 4. 质量 / 画质（兼容 Kling mode: std / pro）
	for _, candidate := range []string{
		mapString(req, "quality"),
		mapString(md, "quality"),
		mapString(md, "mode"),
		mapString(req, "mode"),
	} {
		if candidate != "" {
			assignQuality(m, candidate)
		}
	}

	// 5. 数量
	for _, v := range []any{
		mapVal(req, "n"),
		mapVal(params, "n"),
		mapVal(params, "sampleCount"),
		mapVal(params, "sample_count"),
		mapVal(ratios, "count"),
		mapVal(ratios, "spec.output_count"),
	} {
		if n := int(anyToFloat(v)); n > 0 {
			m.Count = n
			break
		}
	}
	if m.Count == 0 && (relayMode == constant.RelayModeImagesGenerations || relayMode == constant.RelayModeImagesEdits) {
		m.Count = 1
	}

	// 5b. 输出格式与透明背景（output_format 优先于通用 format；
	// background=transparent / transparent_background 真值均视为请求透明背景）
	assignFormat(m, mapString(req, "output_format"))
	assignFormat(m, mapString(req, "format"))
	assignFormat(m, mapString(md, "output_format"))
	assignFormat(m, mapString(md, "format"))
	assignFormat(m, mapString(params, "output_format"))
	assignFormat(m, mapString(params, "format"))
	if strings.EqualFold(mapString(req, "background"), "transparent") ||
		strings.EqualFold(mapString(md, "background"), "transparent") ||
		anyToBool(mapVal(req, "transparent_background")) ||
		anyToBool(mapVal(params, "transparent_background")) {
		m.Transparent = true
	}

	// 6. 视频时长（秒）：跳过 <= 0（如 -1 智能时长，待终态由 MaterialUsage 回填）
	for _, v := range []any{
		mapVal(req, "duration"),
		mapVal(req, "seconds"),
		mapVal(md, "duration"),
		mapVal(md, "seconds"),
		mapVal(params, "duration"),
		mapVal(params, "durationSeconds"),
		mapVal(ratios, "spec.duration"),
	} {
		if d := anyToFloat(v); d > 0 {
			m.Duration = d
			break
		}
	}

	// 7. 参考图 / 参考视频判定
	if relayMode == constant.RelayModeImagesEdits {
		m.HasRefImage = true
	}
	detectTaskReferences(m, req, md, input, ratios)

	if m.IsEmpty() {
		return nil
	}
	return m
}

func detectTaskReferences(m *RequestMeta, req, md, input, ratios map[string]any) {
	// 统一 references[]（OpenAI Videos / video_generations / 归一化任务体）
	if refs, ok := mapVal(req, "references").([]any); ok {
		for _, item := range refs {
			rm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			role := strings.ToLower(strings.TrimSpace(mapString(rm, "role")))
			switch ReferenceKind(role) {
			case RefKindImage:
				m.HasRefImage = true
			case RefKindVideo:
				m.HasRefVideo = true
			}
		}
	}

	// content[] / media[]（Seedance / MiniMax H3 / Ali wan3.0 等原生结构）
	for _, arrKey := range []string{"content", "media"} {
		if arr, ok := mapVal(req, arrKey).([]any); ok {
			scanMediaArray(m, arr)
		}
		if arr, ok := mapVal(input, arrKey).([]any); ok {
			scanMediaArray(m, arr)
		}
	}

	// 常见顶层 / metadata / input 参考图字段
	if hasNonEmptyMapField(req, "image", "images", "image_url", "first_frame_image", "last_frame_image", "image_tail", "ref_img", "subject_reference") ||
		hasNonEmptyMapField(md, "image", "last_frame", "image_tail", "first_frame_image", "last_frame_image", "images") ||
		hasNonEmptyMapField(input, "img_url", "first_frame_url", "last_frame_url", "ref_img", "image", "images") {
		m.HasRefImage = true
	}

	// 常见顶层 / metadata / input 参考视频字段
	if hasNonEmptyMapField(req, "video", "video_url", "input_video", "reference_video") ||
		hasNonEmptyMapField(md, "video", "video_url") ||
		hasNonEmptyMapField(input, "video_url", "video") {
		m.HasRefVideo = true
	}

	// 计费上下文中的参考素材事实（含 JS 插件 estimateUsage）
	if anyToFloat(mapVal(ratios, "spec.input_image_count")) > 0 {
		m.HasRefImage = true
	}
	if anyToFloat(mapVal(ratios, "spec.input_video_seconds")) > 0 || anyToBool(mapVal(ratios, "spec.has_input_video")) {
		m.HasRefVideo = true
	}
}

func scanMediaArray(m *RequestMeta, arr []any) {
	for _, item := range arr {
		im, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(mapString(im, "type")))
		role := strings.ToLower(strings.TrimSpace(mapString(im, "role")))
		if typ == "image" || typ == "image_url" || typ == "input_image" ||
			ReferenceKind(role) == RefKindImage || ReferenceKind(typ) == RefKindImage ||
			hasNonEmptyMapField(im, "image_url") {
			m.HasRefImage = true
		}
		if typ == "video" || typ == "video_url" || typ == "input_video" ||
			ReferenceKind(role) == RefKindVideo || ReferenceKind(typ) == RefKindVideo ||
			hasNonEmptyMapField(im, "video_url") {
			m.HasRefVideo = true
		}
	}
}

func assignSizeOrResolution(m *RequestMeta, raw string, preferResolution bool, override bool) {
	val := cleanMetaStr(raw)
	if val == "" {
		return
	}
	if isResolutionTier(val) {
		if override || m.Resolution == "" {
			m.Resolution = strings.ToUpper(val)
		}
		return
	}
	if isAspectRatioToken(val) {
		if override || m.AspectRatio == "" {
			m.AspectRatio = val
		}
		return
	}
	if isPixelDimensions(val) {
		if override || m.Size == "" {
			m.Size = normalizePixelSize(val)
		}
		return
	}
	if preferResolution {
		// 如 Gemini imageSize="512" 等纯分辨率标识
		if override || m.Resolution == "" {
			m.Resolution = strings.ToUpper(val)
		}
		return
	}
	if override || m.Size == "" {
		m.Size = normalizePixelSize(val)
	}
}

func assignAspectRatio(m *RequestMeta, raw string) {
	val := cleanMetaStr(raw)
	if val == "" || m.AspectRatio != "" {
		return
	}
	m.AspectRatio = val
}

func assignQuality(m *RequestMeta, raw string) {
	val := cleanMetaStr(raw)
	if val == "" {
		return
	}
	// Gemini 生图兼容层用 quality 字段传 1K/2K/4K：归入 resolution 而非 quality
	if isResolutionTier(val) {
		if m.Resolution == "" {
			m.Resolution = strings.ToUpper(val)
		}
		return
	}
	if m.Quality == "" {
		m.Quality = strings.ToLower(val)
	}
}

// assignFormat 输出格式归一：小写 + jpg→jpeg 别名（与渠道能力声明侧同口径）。
func assignFormat(m *RequestMeta, raw string) {
	val := strings.ToLower(cleanMetaStr(raw))
	if val == "" || m.Format != "" {
		return
	}
	if val == "jpg" {
		val = "jpeg"
	}
	m.Format = val
}

// isResolutionTier 判断是否为清晰度档位词汇：如 480P/720P/768P/1080P/2160P/1K/2K/4K/8K。
func isResolutionTier(s string) bool {
	if len(s) < 2 || len(s) > 6 {
		return false
	}
	last := s[len(s)-1]
	prefix := s[:len(s)-1]
	if last == 'k' || last == 'K' {
		return len(prefix) == 1 && prefix[0] >= '1' && prefix[0] <= '8'
	}
	if last == 'p' || last == 'P' {
		if len(prefix) < 3 || len(prefix) > 4 {
			return false
		}
		return isAllDigits(prefix)
	}
	return false
}

// isPixelDimensions 判断是否为 WxH / W*H 像素尺寸格式。
func isPixelDimensions(s string) bool {
	sep := strings.IndexAny(s, "xX*")
	if sep <= 0 || sep >= len(s)-1 {
		return false
	}
	return isAllDigits(s[:sep]) && isAllDigits(s[sep+1:])
}

// isAspectRatioToken 判断是否为 W:H 比例格式（如 16:9、1:1）。
func isAspectRatioToken(s string) bool {
	sep := strings.IndexByte(s, ':')
	if sep <= 0 || sep >= len(s)-1 {
		return false
	}
	return isAllDigits(s[:sep]) && isAllDigits(s[sep+1:])
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func normalizePixelSize(s string) string {
	if isPixelDimensions(s) {
		s = strings.ReplaceAll(s, "*", "x")
		s = strings.ReplaceAll(s, "X", "x")
		return s
	}
	return strings.ToLower(s)
}

func cleanMetaStr(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRequestMetaStrRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRequestMetaStrRunes])
}

func rawJSONString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func rawJSONPositiveInt(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		if f > 0 && f == float64(int(f)) {
			return int(f)
		}
		return 0
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if f, perr := strconv.ParseFloat(strings.TrimSpace(s), 64); perr == nil && f > 0 && f == float64(int(f)) {
			return int(f)
		}
	}
	return 0
}

func hasNonEmptyRawField(raw map[string]json.RawMessage, keys ...string) bool {
	for _, k := range keys {
		v, ok := raw[k]
		if !ok || len(v) == 0 {
			continue
		}
		s := strings.TrimSpace(string(v))
		if s != "" && s != "null" && s != `""` && s != "[]" && s != "{}" {
			return true
		}
	}
	return false
}

func mapVal(m map[string]any, key string) any {
	if m == nil {
		return nil
	}
	return m[key]
}

func mapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func anyToFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
	}
	return 0
}

func anyToBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		return strings.EqualFold(strings.TrimSpace(x), "true") || strings.TrimSpace(x) == "1"
	}
	return false
}

func hasNonEmptyMapField(m map[string]any, keys ...string) bool {
	if m == nil {
		return false
	}
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch x := v.(type) {
		case string:
			if strings.TrimSpace(x) != "" {
				return true
			}
		case []any:
			if len(x) > 0 {
				return true
			}
		case map[string]any:
			if len(x) > 0 {
				return true
			}
		}
	}
	return false
}

func geminiModalitiesHasImage(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var mods []string
	if json.Unmarshal(raw, &mods) != nil {
		return false
	}
	for _, m := range mods {
		if strings.EqualFold(strings.TrimSpace(m), "IMAGE") {
			return true
		}
	}
	return false
}

func geminiContentsHasImage(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var contents []struct {
		Parts []map[string]json.RawMessage `json:"parts"`
	}
	if json.Unmarshal(raw, &contents) != nil {
		return false
	}
	for _, c := range contents {
		for _, p := range c.Parts {
			if hasNonEmptyRawField(p, "inlineData", "inline_data", "fileData", "file_data") {
				return true
			}
		}
	}
	return false
}

func chatMessagesHasImage(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var msgs []struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &msgs) != nil {
		return false
	}
	for _, msg := range msgs {
		if len(msg.Content) == 0 || msg.Content[0] != '[' {
			continue
		}
		var parts []map[string]json.RawMessage
		if json.Unmarshal(msg.Content, &parts) != nil {
			continue
		}
		for _, p := range parts {
			t := rawJSONString(p["type"])
			if t == "image_url" || t == "input_image" || hasNonEmptyRawField(p, "image_url") {
				return true
			}
		}
	}
	return false
}

func responsesInputHasImage(raw json.RawMessage) bool {
	if len(raw) == 0 || raw[0] != '[' {
		return false
	}
	var items []struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(raw, &items) != nil {
		return false
	}
	for _, it := range items {
		if it.Type == "input_image" {
			return true
		}
		if len(it.Content) == 0 || it.Content[0] != '[' {
			continue
		}
		var parts []map[string]json.RawMessage
		if json.Unmarshal(it.Content, &parts) != nil {
			continue
		}
		for _, p := range parts {
			if rawJSONString(p["type"]) == "input_image" || hasNonEmptyRawField(p, "image_url") {
				return true
			}
		}
	}
	return false
}
