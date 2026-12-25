package dispatch

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// 渠道能力声明（chn_abilities.capabilities JSONB 的 Go 映射）
//
// 同一平台模型在不同渠道仅支持能力子集（分辨率档位 / 时长区间 / 宽高比 /
// 音频 / 参考素材），调度器在 buildCandidates 阶段按请求规格（RequestProfile.Caps）
// 对候选渠道做硬过滤。语义总纲：nil 或全零值 = 不限制（向后兼容，存量渠道
// 零迁移）；任一维度字段为空/零值 = 该维度不限制。
// ---------------------------------------------------------------------------

// ChannelCapabilities 渠道×模型级规格能力声明。
type ChannelCapabilities struct {
	// Resolutions 分辨率档位白名单（统一大写归一：480P / 720P / 768P / 1080P / 2K / 4K）。
	// 像素尺寸请求（如 1792x1024）经短边归一落入档位；横竖版差异用 AspectRatios 表达。
	Resolutions []string `json:"resolutions,omitempty"`

	// Qualities 质量/画质白名单（小写归一：standard / hd / ...；kling 的 mode std/pro
	// 同维度）。分辨率档位词（1K/2K/NNNP）不进此维度——请求侧归 resolution。
	Qualities []string `json:"qualities,omitempty"`

	// MaxCount 单请求生成数量上限（图片 n 等），0=不限制
	MaxCount int `json:"max_count,omitempty"`

	// Formats 输出格式白名单（小写归一，jpg 统一归一为 jpeg：png / jpeg / webp / ...）。
	// 声明后请求 output_format 须命中其一。注意与 response_format（url/b64_json
	// 传输编码）无关，后者不参与本维度。
	Formats []string `json:"formats,omitempty"`

	// SupportTransparent 透明背景功能开关：nil=不限制, false=明确不支持透明背景
	//（background="transparent" 的请求被排除），true 无需显式配置。
	SupportTransparent *bool `json:"support_transparent,omitempty"`

	// 时长约束：统一闭区间（单位秒），不引入离散档位白名单（评审决议）
	MinDuration   int   `json:"min_duration,omitempty"`   // >0 时生效，0=不限制下界
	MaxDuration   int   `json:"max_duration,omitempty"`   // >0 时生效，0=不限制上界
	SmartDuration *bool `json:"smart_duration,omitempty"` // nil=不限制, true=支持 duration=-1, false=明确不支持

	// AspectRatios 宽高比白名单（如 "16:9", "9:16", "1:1"）
	AspectRatios []string `json:"aspect_ratios,omitempty"`

	// SupportAudio 功能开关：nil=不限制, false=明确不支持音频生成（sound="on" / audio=true 的请求被排除）
	SupportAudio *bool `json:"support_audio,omitempty"`

	// 参考素材能力。
	// SupportReferences：nil=不限制；false=仅文生视频（禁止一切参考素材）；true 无需显式配置。
	SupportReferences *bool    `json:"support_references,omitempty"`
	ReferenceRoles    []string `json:"reference_roles,omitempty"` // 允许的参考素材角色集合
	MaxRefImages      int      `json:"max_ref_images,omitempty"`  // 参考图数量上限，0=不限制
	MaxRefVideos      int      `json:"max_ref_videos,omitempty"`  // 参考视频数量上限，0=不限制
	MaxRefAudios      int      `json:"max_ref_audios,omitempty"`  // 参考音频数量上限，0=不限制

	// Profiles 组合约束（可选，非笛卡尔积场景，如 "480P@30s" 与 "1080P@15s" 可行
	// 但 "1080P@30s" 不可行）。非空时：除满足顶层约束外，还必须至少命中其中一条
	// profile（OR of ANDs：规则内各非空维度为 AND，多条规则之间为 OR）。
	Profiles []CapabilityProfile `json:"profiles,omitempty"`
}

// CapabilityProfile 单条组合约束规则（规则内各非空维度为 AND，多条规则之间为 OR）。
type CapabilityProfile struct {
	Resolutions        []string `json:"resolutions,omitempty"`
	Qualities          []string `json:"qualities,omitempty"`
	MaxCount           int      `json:"max_count,omitempty"`
	Formats            []string `json:"formats,omitempty"`
	SupportTransparent *bool    `json:"support_transparent,omitempty"`
	MinDuration        int      `json:"min_duration,omitempty"`
	MaxDuration        int      `json:"max_duration,omitempty"`
	SmartDuration      *bool    `json:"smart_duration,omitempty"`
	AspectRatios       []string `json:"aspect_ratios,omitempty"`
	SupportAudio       *bool    `json:"support_audio,omitempty"`
	ReferenceRoles     []string `json:"reference_roles,omitempty"`
	MaxRefImages       int      `json:"max_ref_images,omitempty"`
	MaxRefVideos       int      `json:"max_ref_videos,omitempty"`
	MaxRefAudios       int      `json:"max_ref_audios,omitempty"`
}

// knownReferenceRoles 参考素材角色枚举（与 relay/handler/videos_references.go 的角色词汇对齐）。
var knownReferenceRoles = map[string]struct{}{
	"first_frame":     {},
	"last_frame":      {},
	"reference_image": {},
	"reference_video": {},
	"reference_audio": {},
	"file":            {},
	"link":            {},
}

// maxProfiles 组合约束条数上限，防止运营误贴大 JSON 拖慢内存快照。
const maxProfiles = 32

// ---------------------------------------------------------------------------
// 请求规格（由任务入口从归一化请求体提取）
// ---------------------------------------------------------------------------

// RequestCapabilities 本次请求提取并归一化后的能力需求。
// 零值字段表示客户端未指定该参数，不触发对应维度的过滤。
type RequestCapabilities struct {
	Resolution  string // 归一后的档位大写（如 "720P" / "2K"）；空=未指定
	Quality     string // 质量/画质（小写，如 "hd"）；空=未指定。档位词已归入 Resolution
	Count       int    // 生成数量（图片 n 等）；0=未指定
	Format      string // 输出格式（小写，jpg 归一为 jpeg）；空=未指定
	Duration    int    // 请求时长（秒）；0=未指定；-1=智能时长
	AspectRatio string // 宽高比（如 "16:9"）；空=未指定
	NeedAudio   bool   // 明确请求生成音频（sound="on" / audio=true）
	Transparent bool   // 明确请求透明背景（background="transparent"）

	RefRoles      []string // 请求中出现的所有去重参考素材角色
	RefImageCount int      // 参考图数量（first_frame / last_frame / reference_image）
	RefVideoCount int      // 参考视频数量（reference_video）
	RefAudioCount int      // 参考音频数量（reference_audio）
}

// IsEmpty 请求未携带任何需要能力过滤的规格约束。
func (r *RequestCapabilities) IsEmpty() bool {
	return r == nil || (r.Resolution == "" &&
		r.Quality == "" &&
		r.Count == 0 &&
		r.Format == "" &&
		r.Duration == 0 &&
		r.AspectRatio == "" &&
		!r.NeedAudio &&
		!r.Transparent &&
		len(r.RefRoles) == 0 &&
		r.RefImageCount == 0 &&
		r.RefVideoCount == 0 &&
		r.RefAudioCount == 0)
}

// ---------------------------------------------------------------------------
// 匹配
// ---------------------------------------------------------------------------

// MismatchDim 能力不匹配维度（用于诊断与 400 提示）。
type MismatchDim string

const (
	DimResolution    MismatchDim = "resolution"
	DimQuality       MismatchDim = "quality"
	DimCount         MismatchDim = "count"
	DimFormat        MismatchDim = "format"
	DimDuration      MismatchDim = "duration"
	DimSmartDuration MismatchDim = "smart_duration"
	DimAspectRatio   MismatchDim = "aspect_ratio"
	DimAudio         MismatchDim = "audio"
	DimTransparent   MismatchDim = "transparent"
	DimReferenceRole MismatchDim = "reference_role"
	DimRefCount      MismatchDim = "reference_count"
	DimProfile       MismatchDim = "profile"
)

// MatchCapabilities 判断候选渠道能力声明是否满足请求规格。
// 返回 (true, "") 表示匹配（含未声明/未指定=不限制）；(false, dim) 表示首个不匹配的维度。
// 能力不匹配属于「规格不兼容」：调用方不得据此衰减渠道健康分或触发熔断。
func MatchCapabilities(cap *ChannelCapabilities, req *RequestCapabilities) (bool, MismatchDim) {
	if cap == nil || req == nil || req.IsEmpty() {
		return true, ""
	}
	if req.Resolution != "" && len(cap.Resolutions) > 0 && !containsFold(cap.Resolutions, req.Resolution) {
		return false, DimResolution
	}
	if req.Quality != "" && len(cap.Qualities) > 0 && !containsFold(cap.Qualities, req.Quality) {
		return false, DimQuality
	}
	if cap.MaxCount > 0 && req.Count > cap.MaxCount {
		return false, DimCount
	}
	if req.Format != "" && len(cap.Formats) > 0 && !containsFold(cap.Formats, req.Format) {
		return false, DimFormat
	}
	if ok, dim := matchDuration(req.Duration, cap.MinDuration, cap.MaxDuration, cap.SmartDuration); !ok {
		return false, dim
	}
	if req.AspectRatio != "" && len(cap.AspectRatios) > 0 && !containsFold(cap.AspectRatios, req.AspectRatio) {
		return false, DimAspectRatio
	}
	if req.NeedAudio && cap.SupportAudio != nil && !*cap.SupportAudio {
		return false, DimAudio
	}
	if req.Transparent && cap.SupportTransparent != nil && !*cap.SupportTransparent {
		return false, DimTransparent
	}
	if cap.SupportReferences != nil && !*cap.SupportReferences && hasAnyReference(req) {
		return false, DimReferenceRole
	}
	if len(cap.ReferenceRoles) > 0 && len(req.RefRoles) > 0 {
		for _, role := range req.RefRoles {
			if !containsFold(cap.ReferenceRoles, role) {
				return false, DimReferenceRole
			}
		}
	}
	if cap.MaxRefImages > 0 && req.RefImageCount > cap.MaxRefImages {
		return false, DimRefCount
	}
	if cap.MaxRefVideos > 0 && req.RefVideoCount > cap.MaxRefVideos {
		return false, DimRefCount
	}
	if cap.MaxRefAudios > 0 && req.RefAudioCount > cap.MaxRefAudios {
		return false, DimRefCount
	}
	if len(cap.Profiles) > 0 {
		matched := false
		for i := range cap.Profiles {
			if matchProfile(&cap.Profiles[i], req) {
				matched = true
				break
			}
		}
		if !matched {
			return false, DimProfile
		}
	}
	return true, ""
}

// hasAnyReference 请求是否携带任何参考素材（用于 support_references=false 的整体拦截）。
func hasAnyReference(req *RequestCapabilities) bool {
	return len(req.RefRoles) > 0 || req.RefImageCount > 0 || req.RefVideoCount > 0 || req.RefAudioCount > 0
}

// matchDuration 时长匹配：0=未指定放行；-1=智能时长（smart_duration=false 拦截）；
// >0 走 min/max 闭区间（未配置的边界不限制）。
func matchDuration(d, min, max int, smart *bool) (bool, MismatchDim) {
	switch {
	case d == 0:
		return true, ""
	case d < 0:
		if smart != nil && !*smart {
			return false, DimSmartDuration
		}
		return true, ""
	default:
		if (min > 0 && d < min) || (max > 0 && d > max) {
			return false, DimDuration
		}
		return true, ""
	}
}

// matchProfile 单条组合约束：各非空维度 AND。
func matchProfile(p *CapabilityProfile, req *RequestCapabilities) bool {
	if req.Resolution != "" && len(p.Resolutions) > 0 && !containsFold(p.Resolutions, req.Resolution) {
		return false
	}
	if req.Quality != "" && len(p.Qualities) > 0 && !containsFold(p.Qualities, req.Quality) {
		return false
	}
	if p.MaxCount > 0 && req.Count > p.MaxCount {
		return false
	}
	if req.Format != "" && len(p.Formats) > 0 && !containsFold(p.Formats, req.Format) {
		return false
	}
	if ok, _ := matchDuration(req.Duration, p.MinDuration, p.MaxDuration, p.SmartDuration); !ok {
		return false
	}
	if req.AspectRatio != "" && len(p.AspectRatios) > 0 && !containsFold(p.AspectRatios, req.AspectRatio) {
		return false
	}
	if req.NeedAudio && p.SupportAudio != nil && !*p.SupportAudio {
		return false
	}
	if req.Transparent && p.SupportTransparent != nil && !*p.SupportTransparent {
		return false
	}
	if len(p.ReferenceRoles) > 0 && len(req.RefRoles) > 0 {
		for _, role := range req.RefRoles {
			if !containsFold(p.ReferenceRoles, role) {
				return false
			}
		}
	}
	if p.MaxRefImages > 0 && req.RefImageCount > p.MaxRefImages {
		return false
	}
	if p.MaxRefVideos > 0 && req.RefVideoCount > p.MaxRefVideos {
		return false
	}
	if p.MaxRefAudios > 0 && req.RefAudioCount > p.MaxRefAudios {
		return false
	}
	return true
}

// containsFold 大小写不敏感的精确成员判定。
func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 写库前校验与归一（管理端 PUT abilities 时调用，防止非法 JSON 进入目录快照）
// ---------------------------------------------------------------------------

var (
	aspectRatioPattern = regexp.MustCompile(`^([1-9]\d*):([1-9]\d*)$`)
)

// ValidateCapabilities 校验并就地归一能力声明（分辨率/宽高比去空白、大写、去重）。
// nil 或空声明合法（= 不限制）。返回中文错误供管理端 4xx 提示。
func ValidateCapabilities(cap *ChannelCapabilities) error {
	if cap == nil {
		return nil
	}
	if len(cap.Profiles) > maxProfiles {
		return fmt.Errorf("组合约束 profiles 不能超过 %d 条", maxProfiles)
	}
	if err := validateDurationRange(cap.MinDuration, cap.MaxDuration); err != nil {
		return err
	}
	cap.Resolutions = normalizeTokenList(cap.Resolutions)
	for _, r := range cap.Resolutions {
		if r == "" {
			return fmt.Errorf("分辨率档位不能为空")
		}
	}
	// 质量白名单：小写归一（standard/hd/std/pro...）
	cap.Qualities = normalizeList(cap.Qualities, strings.ToLower)
	if cap.MaxCount < 0 {
		return fmt.Errorf("生成数量上限不能为负数")
	}
	// 输出格式白名单：小写归一 + jpg→jpeg 别名统一（声明与请求两侧同口径）
	cap.Formats = normalizeList(cap.Formats, normalizeFormat)
	for _, f := range cap.Formats {
		if f == "" {
			return fmt.Errorf("输出格式不能为空")
		}
	}
	cap.AspectRatios = normalizeTokenList(cap.AspectRatios)
	for _, r := range cap.AspectRatios {
		if !aspectRatioPattern.MatchString(r) {
			return fmt.Errorf("宽高比 %q 格式非法，应形如 16:9（正整数 W:H）", r)
		}
	}
	cap.ReferenceRoles = normalizeRoleList(cap.ReferenceRoles)
	for _, role := range cap.ReferenceRoles {
		if _, ok := knownReferenceRoles[role]; !ok {
			return fmt.Errorf("参考素材角色 %q 不在支持清单内（可用：%s）", role, strings.Join(sortedReferenceRoles(), "、"))
		}
	}
	if cap.MaxRefImages < 0 || cap.MaxRefVideos < 0 || cap.MaxRefAudios < 0 {
		return fmt.Errorf("参考素材数量上限不能为负数")
	}
	for i := range cap.Profiles {
		p := &cap.Profiles[i]
		if err := validateDurationRange(p.MinDuration, p.MaxDuration); err != nil {
			return fmt.Errorf("profiles[%d]：%w", i, err)
		}
		p.Resolutions = normalizeTokenList(p.Resolutions)
		p.Qualities = normalizeList(p.Qualities, strings.ToLower)
		if p.MaxCount < 0 {
			return fmt.Errorf("profiles[%d]：生成数量上限不能为负数", i)
		}
		p.Formats = normalizeList(p.Formats, normalizeFormat)
		p.AspectRatios = normalizeTokenList(p.AspectRatios)
		p.ReferenceRoles = normalizeRoleList(p.ReferenceRoles)
		if p.MaxRefImages < 0 || p.MaxRefVideos < 0 || p.MaxRefAudios < 0 {
			return fmt.Errorf("profiles[%d]：参考素材数量上限不能为负数", i)
		}
		if profileEmpty(p) {
			return fmt.Errorf("profiles[%d]：至少需包含一个有效约束维度（空规则会把组合约束短路成全放行）", i)
		}
	}
	return nil
}

func validateDurationRange(min, max int) error {
	if min < 0 || max < 0 {
		return fmt.Errorf("时长区间不能为负数")
	}
	if min > 0 && max > 0 && min > max {
		return fmt.Errorf("时长区间非法：min_duration(%d) 不能大于 max_duration(%d)", min, max)
	}
	return nil
}

func profileEmpty(p *CapabilityProfile) bool {
	return len(p.Resolutions) == 0 && len(p.Qualities) == 0 && p.MaxCount == 0 &&
		len(p.Formats) == 0 && p.SupportTransparent == nil &&
		p.MinDuration == 0 && p.MaxDuration == 0 &&
		p.SmartDuration == nil && len(p.AspectRatios) == 0 && p.SupportAudio == nil &&
		len(p.ReferenceRoles) == 0 &&
		p.MaxRefImages == 0 && p.MaxRefVideos == 0 && p.MaxRefAudios == 0
}

// normalizeFormat 输出格式归一：去空白、转小写、jpg 统一为 jpeg（别名两侧同口径，
// 避免声明 jpg / 请求 jpeg 的假性不匹配）。
func normalizeFormat(s string) string {
	v := strings.ToLower(s)
	if v == "jpg" {
		return "jpeg"
	}
	return v
}

// normalizeTokenList 去空白、转大写、去重（保持首次出现顺序）。
// 适用于分辨率档位等大写词汇表。
func normalizeTokenList(list []string) []string {
	return normalizeList(list, strings.ToUpper)
}

// normalizeRoleList 参考素材角色归一：去空白、转小写、去重（角色为 snake_case 枚举）。
func normalizeRoleList(list []string) []string {
	return normalizeList(list, strings.ToLower)
}

func normalizeList(list []string, casify func(string) string) []string {
	if len(list) == 0 {
		return list
	}
	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, v := range list {
		v = casify(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func sortedReferenceRoles() []string {
	roles := make([]string, 0, len(knownReferenceRoles))
	for r := range knownReferenceRoles {
		roles = append(roles, r)
	}
	sort.Strings(roles)
	return roles
}

// ---------------------------------------------------------------------------
// 并集聚合与文案（供 400 提示 / 管理端展示）
// ---------------------------------------------------------------------------

// UnionChannelCapabilities 逐维度合并两份能力声明（a、b 均可为 nil）。
// 并集语义：任一来源在某维度未声明（空/零值）= 该维度不限制；
// 区间取 min(min)/max(max)；布尔三态任一 nil → 不限制，任一 true → true，否则 false；
// Profiles 直接拼接。注意并集是逐维度聚合，跨维度组合可能仍无处可去，
// 仅用于提示性展示，不作为可组合性承诺。
func UnionChannelCapabilities(a, b *ChannelCapabilities) *ChannelCapabilities {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	u := &ChannelCapabilities{
		Resolutions:        unionTokenLists(a.Resolutions, b.Resolutions),
		Qualities:          unionTokenLists(a.Qualities, b.Qualities),
		MaxCount:           unionMax(a.MaxCount, b.MaxCount),
		Formats:            unionTokenLists(a.Formats, b.Formats),
		SupportTransparent: unionBoolPtr(a.SupportTransparent, b.SupportTransparent),
		MinDuration:        unionMin(a.MinDuration, b.MinDuration),
		MaxDuration:        unionMax(a.MaxDuration, b.MaxDuration),
		SmartDuration:      unionBoolPtr(a.SmartDuration, b.SmartDuration),
		AspectRatios:       unionTokenLists(a.AspectRatios, b.AspectRatios),
		SupportAudio:       unionBoolPtr(a.SupportAudio, b.SupportAudio),
		SupportReferences:  unionBoolPtr(a.SupportReferences, b.SupportReferences),
		ReferenceRoles:     unionTokenLists(a.ReferenceRoles, b.ReferenceRoles),
		MaxRefImages:       unionMax(a.MaxRefImages, b.MaxRefImages),
		MaxRefVideos:       unionMax(a.MaxRefVideos, b.MaxRefVideos),
		MaxRefAudios:       unionMax(a.MaxRefAudios, b.MaxRefAudios),
	}
	u.Profiles = append(append([]CapabilityProfile{}, a.Profiles...), b.Profiles...)
	return u
}

func unionTokenLists(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil // 任一未声明 = 不限制
	}
	// 大小写不敏感去重，保留各自原有书写（分辨率大写 / 角色 snake_case 互不干扰）
	merged := append(append([]string{}, a...), b...)
	seen := make(map[string]struct{}, len(merged))
	out := make([]string, 0, len(merged))
	for _, v := range merged {
		fold := strings.ToLower(v)
		if _, ok := seen[fold]; ok {
			continue
		}
		seen[fold] = struct{}{}
		out = append(out, v)
	}
	return out
}

func unionMin(a, b int) int {
	if a == 0 || b == 0 {
		return 0 // 任一未声明下界 = 不限制
	}
	if a < b {
		return a
	}
	return b
}

func unionMax(a, b int) int {
	if a == 0 || b == 0 {
		return 0 // 任一未声明上界 = 不限制
	}
	if a > b {
		return a
	}
	return b
}

// unionBoolPtr 三态布尔并集：任一 nil → nil（不限制）；任一 true → true；否则 false。
func unionBoolPtr(a, b *bool) *bool {
	if a == nil || b == nil {
		return nil
	}
	v := *a || *b
	return &v
}

// FormatCapabilitiesUnion 能力并集的提示文案（供 400 unsupported_parameters 消息与管理端展示）。
// 返回空串表示全维度不限制。
func FormatCapabilitiesUnion(u *ChannelCapabilities) string {
	if u == nil {
		return ""
	}
	var parts []string
	if len(u.Resolutions) > 0 {
		parts = append(parts, "resolutions=["+strings.Join(u.Resolutions, ", ")+"]")
	}
	if len(u.Qualities) > 0 {
		parts = append(parts, "qualities=["+strings.Join(u.Qualities, ", ")+"]")
	}
	if u.MaxCount > 0 {
		parts = append(parts, fmt.Sprintf("count<=%d", u.MaxCount))
	}
	if len(u.Formats) > 0 {
		parts = append(parts, "formats=["+strings.Join(u.Formats, ", ")+"]")
	}
	if u.SupportTransparent != nil && !*u.SupportTransparent {
		parts = append(parts, "transparent=unsupported")
	}
	switch {
	case u.MinDuration > 0 && u.MaxDuration > 0:
		parts = append(parts, fmt.Sprintf("duration=%d-%ds", u.MinDuration, u.MaxDuration))
	case u.MinDuration > 0:
		parts = append(parts, fmt.Sprintf("duration>=%ds", u.MinDuration))
	case u.MaxDuration > 0:
		parts = append(parts, fmt.Sprintf("duration<=%ds", u.MaxDuration))
	}
	if len(u.AspectRatios) > 0 {
		parts = append(parts, "ratios=["+strings.Join(u.AspectRatios, ", ")+"]")
	}
	return strings.Join(parts, ", ")
}

// MarshalCapabilities 序列化能力声明（空声明返回空串，落库为 NULL 语义）。
func MarshalCapabilities(cap *ChannelCapabilities) (string, error) {
	if cap == nil {
		return "", nil
	}
	if capabilitiesEmpty(cap) {
		return "", nil
	}
	b, err := json.Marshal(cap)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// UnmarshalCapabilities 反序列化能力声明（空串/纯空白 → nil = 不限制）。
func UnmarshalCapabilities(s string) (*ChannelCapabilities, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "null" || s == "{}" {
		return nil, nil
	}
	var cap ChannelCapabilities
	if err := json.Unmarshal([]byte(s), &cap); err != nil {
		return nil, err
	}
	if capabilitiesEmpty(&cap) {
		return nil, nil
	}
	return &cap, nil
}

func capabilitiesEmpty(cap *ChannelCapabilities) bool {
	return profileEmpty(&CapabilityProfile{
		Resolutions:        cap.Resolutions,
		Qualities:          cap.Qualities,
		MaxCount:           cap.MaxCount,
		Formats:            cap.Formats,
		SupportTransparent: cap.SupportTransparent,
		MinDuration:        cap.MinDuration,
		MaxDuration:        cap.MaxDuration,
		SmartDuration:      cap.SmartDuration,
		AspectRatios:       cap.AspectRatios,
		SupportAudio:       cap.SupportAudio,
		ReferenceRoles:     cap.ReferenceRoles,
		MaxRefImages:       cap.MaxRefImages,
		MaxRefVideos:       cap.MaxRefVideos,
		MaxRefAudios:       cap.MaxRefAudios,
	}) && len(cap.Profiles) == 0 && cap.SupportReferences == nil
}

// formatMismatchDims 诊断摘要用的维度计数文案（固定顺序，如 resolution=2, duration=1）。
func formatMismatchDims(dims map[MismatchDim]int) string {
	if len(dims) == 0 {
		return ""
	}
	order := []MismatchDim{DimResolution, DimQuality, DimCount, DimFormat, DimDuration, DimSmartDuration, DimAspectRatio, DimAudio, DimTransparent, DimReferenceRole, DimRefCount, DimProfile}
	var parts []string
	for _, dim := range order {
		if n, ok := dims[dim]; ok && n > 0 {
			parts = append(parts, string(dim)+"="+strconv.Itoa(n))
		}
	}
	return strings.Join(parts, ", ")
}
