// Package contract 定义 JS 任务插件的 v1 契约：manifest 结构与钩子出入参。
//
// 契约即产品：本包是插件作者与基座之间唯一的接口事实源。
// 对外交付物（v1.d.ts / docs/plugin-api/v1.md / 作者模板 template/plugin.js）必须与本包保持一致。
// 演进规则：v1 内只增可选字段，破坏性变更升 apiVersion。
package contract

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/qianfree/team-api/internal/i18n"
)

// APIVersion 当前契约版本。
const APIVersion = 1

// RouteType 路由类型：submit=提交任务，query=查询任务。
type RouteType string

const (
	RouteTypeSubmit  RouteType = "submit"
	RouteTypeQuery   RouteType = "query"
	RouteTypeDynamic RouteType = "dynamic" // 一型两用：解码结果定查询或提交（suno 式 POST /fetch）
)

var (
	pluginKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,29}$`)
	factKeyPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	versionPattern   = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	routePathPattern = regexp.MustCompile(`^/[A-Za-z0-9_\-./:]*$`)
)

// allowedMethods 路由允许的 HTTP 方法（大写归一后校验）。
var allowedMethods = map[string]struct{}{
	"GET": {}, "POST": {}, "PUT": {}, "DELETE": {}, "PATCH": {},
}

// Manifest 插件清单：plugin.js 的 `export const meta` 解析产物。
type Manifest struct {
	APIVersion  int             `json:"apiVersion"`
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description LocalizedString `json:"description,omitempty"` // 兼容本地化对象 {en,zh}（取 zh 优先）
	Author      Author          `json:"author,omitempty"`      // 兼容字符串形态（视为 {name}）
	Website     string          `json:"website,omitempty"`
	Models      []string        `json:"models"`              // 插件支持的上游模型名（随版本发布的基线清单；平台模型名由渠道模型路由/映射决定，跨插件可重名）
	FetchMode   string          `json:"fetchMode,omitempty"` // batch | per_task（默认 per_task）
	Routes      []Route         `json:"routes"`              // 插件原生路由（挂在 /pjs/{key} 下）
	// StandardVideos 标准视频端点解码钩子名（可选）：声明后插件模型可经 /v1/videos
	// 与 /v1/video/generations 提交——钩子把通用任务体映射为原生 requestBody，
	// 返回形态与 decodeRequest 相同。缺省 = 仅插件原生路由入口。
	StandardVideos string `json:"standardVideos,omitempty"`
	// ReferenceRoles 标准端点参考素材角色声明（可选）：插件 decodeVideos 能承接的
	// references[].role（first_frame/last_frame/reference_image/reference_video/reference_audio）。
	// 宿主在调用 decodeVideos 前拦截未声明的角色（不静默丢弃）；缺省 = 仅 first_frame
	// （只认单张首帧图的存量插件零回归）。
	ReferenceRoles []string `json:"referenceRoles,omitempty"`
	// ModelsFromConfig 扩展模型承载配置键（可选）：该 config 键的值（换行/逗号分隔
	// 的模型名，或 JSON 数组）在运行时并入本插件服务清单——上游新增模型无需改插件
	// 源码，管理后台改配置即刻生效。有效清单 = meta.models ∪ 配置扩展。
	ModelsFromConfig string        `json:"modelsFromConfig,omitempty"`
	AllowedHosts     []string      `json:"allowedHosts,omitempty"` // utils.fetch 额外允许的 host[:port]
	Config           []ConfigField `json:"config,omitempty"`       // 插件配置项（管理端动态表单）
	Icon             string        `json:"icon,omitempty"`         // 展示图标："text"/"text:<label>" 文字头像，或图标名（前端图标集解析）
}

// ConfigField 插件配置项（与 Go 插件 ConfigFieldDef 对齐，前端 PluginConfigModal 兼容形态）。
type ConfigField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // string|int|bool|select|json|text
	Default     any      `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"` // select 选项
	Required    bool     `json:"required,omitempty"`
	Description string   `json:"description,omitempty"`
	Encrypted   bool     `json:"encrypted,omitempty"` // 敏感字段：AES-256-GCM 存储、界面掩码、空值=保持
	Group       string   `json:"group,omitempty"`     // 分组：配置界面按组渲染小节
	HalfWidth   bool     `json:"halfWidth,omitempty"` // 半宽布局
}

// Author 插件作者：{name, url?}。反序列化兼容字符串形态（"xxx" 等价 {name:"xxx"}），
// 便于手写 manifest 与只写作者名的插件。
type Author struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// String 展示形态（无名字时空串）。
func (a Author) String() string { return a.Name }

// UnmarshalJSON 兼容 string / {name,url} 两种形态。
func (a *Author) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return err
		}
		a.Name = name
		return nil
	}
	type authorAlias Author
	var alias authorAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*a = Author(alias)
	return nil
}

// LocalizedString 本地化文案：反序列化兼容字符串与 {en, zh, ...} 对象两种形态
// （对象形态取 zh 优先，回退 en，再回退首个非空值）。
type LocalizedString string

// UnmarshalJSON 兼容 string / 本地化对象。
func (l *LocalizedString) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		*l = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*l = LocalizedString(s)
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		return WrapValidationError("本地化对象需为字符串表", err)
	}
	// zh 优先 → en → 首个非空
	for _, key := range []string{"zh", "zh-CN", "zh_CN", "en"} {
		if v := m[key]; v != "" {
			*l = LocalizedString(v)
			return nil
		}
	}
	for _, v := range m {
		if v != "" {
			*l = LocalizedString(v)
			return nil
		}
	}
	*l = ""
	return nil
}

// String 展示形态。
func (l LocalizedString) String() string { return string(l) }

// Route 一条插件原生路由。钩子名在 v1 为固定约定（decodeRequest / buildSubmitRequest /
// parseSubmitResponse / buildQueryRequest / parseQueryResponse / renderSubmit / renderTask），
// 路由可选经 decode/render 声明别名（routes[].decode/render 指向插件任意导出函数，
// 缺省回落固定钩子名，见 ResolveDecode/ResolveRender）。
type Route struct {
	Method string    `json:"method"` // HTTP 方法，大写
	Path   string    `json:"path"`   // 原生路径，支持 :param 段，如 /submit/:action
	Type   RouteType `json:"type"`
	Decode string    `json:"decode,omitempty"` // submit 路由的 decodeRequest 钩子别名（camelCase 导出名）
	Render string    `json:"render,omitempty"` // 渲染钩子别名（submit→renderSubmit、query→renderTask）
}

// HookNameDecode 默认解码钩子名。
const HookNameDecode = "decodeRequest"

// HookNameRenderSubmit 默认提交渲染钩子名。
const HookNameRenderSubmit = "renderSubmit"

// HookNameRenderTask 默认查询渲染钩子名。
const HookNameRenderTask = "renderTask"

// hookNamePattern 钩子别名形态：字母开头的标识符（camelCase，如 decodeSubmit）。
var hookNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)

// ValidateHookName 校验钩子别名形态。
func ValidateHookName(name string) bool { return hookNamePattern.MatchString(name) }

// ResolveDecode 解码钩子名：路由别名优先，回落 decodeRequest。
func (r Route) ResolveDecode() string {
	if r.Decode != "" {
		return r.Decode
	}
	return HookNameDecode
}

// ResolveRender 渲染钩子名：路由别名优先，回落给定默认（按路由类型传 renderSubmit/renderTask）。
func (r Route) ResolveRender(defaultName string) string {
	if r.Render != "" {
		return r.Render
	}
	return defaultName
}

// Validate 校验 manifest 合法性（上传与激活两个时点都会调用）。
func (m *Manifest) Validate() error {
	if m.APIVersion != APIVersion {
		return ValidationError("apiVersion 必须为 %d，当前 %d", APIVersion, m.APIVersion)
	}
	if !pluginKeyPattern.MatchString(m.Key) {
		return ValidationError("key %q 不合法：小写字母开头，仅小写字母/数字/连字符，长度 2-30", m.Key)
	}
	if strings.TrimSpace(m.Name) == "" {
		return ValidationError("name 不能为空")
	}
	if !versionPattern.MatchString(m.Version) {
		return ValidationError("version %q 不合法：需 semver（如 1.0.0）", m.Version)
	}
	if len(m.Models) == 0 {
		return ValidationError("models 不能为空：至少声明一个接管的模型")
	}
	for i, model := range m.Models {
		if strings.TrimSpace(model) == "" {
			return ValidationError("models[%d] 为空", i)
		}
	}
	switch m.FetchMode {
	case "", "batch", "per_task":
	default:
		return ValidationError("fetchMode %q 不合法：batch 或 per_task", m.FetchMode)
	}
	// routes 与 standardVideos 至少声明其一：纯标准端点插件（仅经 /v1/videos、
	// /v1/video/generations 提交，不暴露 /pjs 原生路由）可省略 routes 及原生路由
	// 专属钩子（decodeRequest/renderSubmit/renderTask）——标准端点响应由平台渲染
	if len(m.Routes) == 0 && m.StandardVideos == "" {
		return ValidationError("routes 不能为空：至少声明一条路由；仅经标准端点服务的插件可省略 routes，但须声明 meta.standardVideos")
	}
	seen := make(map[string]struct{}, len(m.Routes))
	for i, route := range m.Routes {
		if err := route.Validate(); err != nil {
			return WrapValidationError(fmt.Sprintf("routes[%d]", i), err)
		}
		// 插件内 method+路径形状唯一（:param 段视为同一形状）
		shape := route.Method + " " + NormalizePathShape(route.Path)
		if _, dup := seen[shape]; dup {
			return ValidationError("routes[%d] 重复：%s %s", i, route.Method, route.Path)
		}
		seen[shape] = struct{}{}
	}
	for i, host := range m.AllowedHosts {
		if err := ValidateHostEntry(host); err != nil {
			return WrapValidationError(fmt.Sprintf("allowedHosts[%d]", i), err)
		}
	}
	if m.Website != "" && !strings.HasPrefix(m.Website, "https://") {
		return ValidationError("website 需为 https 绝对地址")
	}
	if m.StandardVideos != "" && !ValidateHookName(m.StandardVideos) {
		return ValidationError("standardVideos %q 不合法（需为导出函数名形态）", m.StandardVideos)
	}
	for _, role := range m.ReferenceRoles {
		if !isReferenceRole(role) {
			return ValidationError("referenceRoles 含非法角色 %q（可选 first_frame/last_frame/reference_image/reference_video/reference_audio/file/link）", role)
		}
	}
	if err := m.validateModelsFromConfig(); err != nil {
		return err
	}
	if err := m.validateIcon(); err != nil {
		return err
	}
	if err := m.validateConfig(); err != nil {
		return err
	}
	return nil
}

// MaxConfigModels modelsFromConfig 扩展模型数上限。
const MaxConfigModels = 100

// validateModelsFromConfig 校验扩展模型配置声明：键须在 config 中声明、类型可承载
// 名单（text/string/json）、不允许加密（扩展名单是路由/计费可见的部署数据）。
func (m *Manifest) validateModelsFromConfig() error {
	if m.ModelsFromConfig == "" {
		return nil
	}
	if !factKeyPattern.MatchString(m.ModelsFromConfig) {
		return ValidationError("modelsFromConfig %q 不合法（需为配置键形态）", m.ModelsFromConfig)
	}
	field := m.ConfigFieldByKey(m.ModelsFromConfig)
	if field == nil {
		return ValidationError("modelsFromConfig %q 未在 config 中声明", m.ModelsFromConfig)
	}
	switch field.Type {
	case "text", "string", "json":
	default:
		return ValidationError("modelsFromConfig %q 的配置类型需为 text/string/json（当前 %q）", m.ModelsFromConfig, field.Type)
	}
	if field.Encrypted {
		return ValidationError("modelsFromConfig %q 不允许声明 encrypted", m.ModelsFromConfig)
	}
	return nil
}

// ParseConfigModels 解析 modelsFromConfig 配置值为模型名清单：字符串按换行/逗号
// 拆分（json 型配置兼容数组形态），trim 去空、按出现序去重、上限 MaxConfigModels。
// 非法值（数组元素非字符串、超上限）返回错误——配置保存入口据此拒绝，装载入口
// 据此告警降级。
func ParseConfigModels(value any) ([]string, error) {
	var raws []string
	switch v := value.(type) {
	case nil:
		return nil, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if strings.HasPrefix(trimmed, "[") {
			// json 型扩展模型配置以 JSON 数组文本提交/落库（textarea 原文透传），
			// 先按数组解析；解析失败再回退逗号/换行拆分的宽松语义（text 型）
			var arr []any
			if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
				for _, item := range arr {
					s, ok := item.(string)
					if !ok {
						return nil, ValidationError("扩展模型数组元素需为字符串，得到 %T", item)
					}
					raws = append(raws, s)
				}
				break
			}
		}
		for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ';' }) {
			raws = append(raws, part)
		}
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, ValidationError("扩展模型数组元素需为字符串，得到 %T", item)
			}
			raws = append(raws, s)
		}
	default:
		return nil, ValidationError("扩展模型配置需为字符串或字符串数组，得到 %T", value)
	}
	out := make([]string, 0, len(raws))
	seen := make(map[string]struct{}, len(raws))
	for _, raw := range raws {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if len(out) > MaxConfigModels {
		return nil, ValidationError("扩展模型超过 %d 个上限（当前 %d）", MaxConfigModels, len(out))
	}
	if len(out) == 0 {
		return nil, nil // 空输入归一为 nil（与「未配置」同语义）
	}
	return out, nil
}

// iconPattern 图标名形态：小写字母/数字/连字符（如 "video-camera"）。
var iconNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// validateIcon 校验展示图标声明：
//   - 空 = 由前端按名称首字母渲染
//   - "text" / "text:<label>" = 文字头像（label ≤ 4 字符）
//   - 图标名（前端图标集解析，未知名渲染回落首字母）
//   - 拒绝 data: / http(s) 内联（图片走上传通道的独立 icon 字段，经安全校验落库）
func (m *Manifest) validateIcon() error {
	if m.Icon == "" {
		return nil
	}
	if len(m.Icon) > 128 {
		return ValidationError("icon 过长（≤128 字符）")
	}
	lower := strings.ToLower(m.Icon)
	if strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return ValidationError("icon 不允许 data:/http 链接（图片请走上传的 icon 文件通道）")
	}
	if m.Icon == "text" {
		return nil
	}
	if strings.HasPrefix(m.Icon, "text:") {
		label := m.Icon[len("text:"):]
		if label == "" || len([]rune(label)) > 4 {
			return ValidationError("icon text: 标签需 1-4 字符")
		}
		return nil
	}
	if !iconNamePattern.MatchString(m.Icon) {
		return ValidationError("icon %q 不是合法图标名（小写字母/数字/连字符）或 text 形态", m.Icon)
	}
	return nil
}

// validateConfig 校验配置项声明：键唯一、类型受支持、select 必带选项、加密项无默认值。
func (m *Manifest) validateConfig() error {
	seen := make(map[string]struct{}, len(m.Config))
	validTypes := map[string]struct{}{
		"string": {}, "int": {}, "bool": {}, "select": {}, "json": {}, "text": {},
	}
	for i, f := range m.Config {
		if !factKeyPattern.MatchString(f.Key) {
			return ValidationError("config[%d].key %q 不合法：小写字母开头的字母/数字/下划线", i, f.Key)
		}
		if _, dup := seen[f.Key]; dup {
			return ValidationError("config[%d].key %q 重复", i, f.Key)
		}
		if isHostConfigKey(f.Key) {
			return ValidationError("config[%d].key %q 为宿主保留配置项，插件不可声明", i, f.Key)
		}
		seen[f.Key] = struct{}{}
		if strings.TrimSpace(f.Label) == "" {
			return ValidationError("config[%d] %q 缺少 label", i, f.Key)
		}
		if _, ok := validTypes[f.Type]; !ok {
			return ValidationError("config[%d] %q 类型 %q 不合法", i, f.Key, f.Type)
		}
		if f.Type == "select" && len(f.Options) == 0 {
			return ValidationError("config[%d] %q 为 select，必须声明 options", i, f.Key)
		}
		if f.Encrypted && f.Default != nil && f.Default != "" {
			return ValidationError("config[%d] %q 为加密字段，不允许默认值", i, f.Key)
		}
	}
	return nil
}

// referenceRoleSet 标准端点参考素材角色全集（与 relay/common RefRole* 同词汇；
// file/link 为文档文件与网页链接参考，网关已支持，插件按上游能力声明承接）
var referenceRoleSet = map[string]struct{}{
	"first_frame": {}, "last_frame": {}, "reference_image": {}, "reference_video": {}, "reference_audio": {},
	"file": {}, "link": {},
}

func isReferenceRole(role string) bool {
	_, ok := referenceRoleSet[role]
	return ok
}

// SupportsReferenceRole 插件是否声明承接该参考素材角色（未声明 referenceRoles 时仅 first_frame）。
func (m *Manifest) SupportsReferenceRole(role string) bool {
	if len(m.ReferenceRoles) == 0 {
		return role == "first_frame"
	}
	for _, r := range m.ReferenceRoles {
		if r == role {
			return true
		}
	}
	return false
}

// HostConfigArtifactStorage 宿主内置配置项：产物是否转存到平台对象存储。
// 开（默认）= 产物流水线下载/解码后转存 OSS，统一内容链接从 OSS 供给；
// 关 = 不转存，统一内容链接按产物声明实时回源代理（url 直链 / 渠道鉴权端点 / inline base64）。
const HostConfigArtifactStorage = "artifact_storage"

// hostConfigFields 宿主为每个 JS 插件注入的内置配置项（存储同插件配置：
// sys_options plugin.{key}.{field}，管理端配置弹窗与插件声明项一并渲染）。
var hostConfigFields = []ConfigField{
	{
		Key:         HostConfigArtifactStorage,
		Label:       "产物转存到平台对象存储",
		Type:        "bool",
		Default:     true,
		Group:       "平台",
		Description: "开启：任务产物（视频/图片/音频）由平台下载并转存到自有对象存储，对外链接不受上游时效影响；关闭：不转存，对外链接访问时实时回源上游（上游直链过期后不可下载）",
	},
}

// isHostConfigKey 是否宿主保留配置键。
func isHostConfigKey(key string) bool {
	for _, f := range hostConfigFields {
		if f.Key == key {
			return true
		}
	}
	return false
}

// AllConfig 有效配置项 = 插件声明项 + 宿主内置项（配置读写/种默认值/管理端渲染统一走此入口）。
func (m *Manifest) AllConfig() []ConfigField {
	out := make([]ConfigField, 0, len(m.Config)+len(hostConfigFields))
	out = append(out, m.Config...)
	return append(out, hostConfigFields...)
}

// ConfigFieldByKey 按 key 查声明（含宿主内置项）。
func (m *Manifest) ConfigFieldByKey(key string) *ConfigField {
	for i := range m.Config {
		if m.Config[i].Key == key {
			return &m.Config[i]
		}
	}
	for i := range hostConfigFields {
		if hostConfigFields[i].Key == key {
			f := hostConfigFields[i]
			return &f
		}
	}
	return nil
}

// Validate 校验单条路由。
func (r Route) Validate() error {
	method := strings.ToUpper(r.Method)
	if _, ok := allowedMethods[method]; !ok {
		return ValidationError("method %q 不合法", r.Method)
	}
	if !routePathPattern.MatchString(r.Path) {
		return ValidationError("path %q 不合法：需以 / 开头的合法路径段", r.Path)
	}
	switch r.Type {
	case RouteTypeSubmit, RouteTypeQuery, RouteTypeDynamic:
	default:
		return ValidationError("type %q 不合法：submit、query 或 dynamic", r.Type)
	}
	if r.Render != "" && !ValidateHookName(r.Render) {
		return ValidationError("render %q 不合法（需为导出函数名形态）", r.Render)
	}
	if r.Decode != "" && !ValidateHookName(r.Decode) {
		return ValidationError("decode %q 不合法（需为导出函数名形态）", r.Decode)
	}
	if r.Decode != "" && r.Type != RouteTypeSubmit && r.Type != RouteTypeDynamic {
		return ValidationError("decode 别名仅 submit/dynamic 路由允许")
	}
	return nil
}

// EffectiveFetchMode 归一化轮询模式。
func (m *Manifest) EffectiveFetchMode() string {
	if m.FetchMode == "batch" {
		return "batch"
	}
	return "per_task"
}

// SupportsUpstreamModel 报告上游模型是否在插件有效清单内（大小写不敏感；
// 运行时 Manifest 为 materialize 后的视图，已并入 modelsFromConfig 扩展）。
func (m *Manifest) SupportsUpstreamModel(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	for _, mm := range m.Models {
		if strings.EqualFold(mm, model) {
			return true
		}
	}
	return false
}

// RemovedManifestFields 契约已移除的 manifest 字段：出现即拒绝（直接切换，不静默忽略）。
//   - sharedModels：跨插件同名模型为正常形态，无需声明
//   - usageSchema：用量词汇由宿主固定（见 usage.go HostUsageKeys），插件不再自定义
var RemovedManifestFields = map[string]string{
	"sharedModels": "跨插件同名模型已默认允许，请删除该字段",
	"usageSchema":  "用量键由宿主固定（output_seconds/resolution/output_count/input_image_count/input_video_seconds/input_audio_seconds/input_tokens/output_tokens/generate_audio），请删除该字段并按固定键上报",
}

// CheckRemovedFields 检查 manifest 原始 JSON 是否含已移除字段。
func CheckRemovedFields(metaJSON []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(metaJSON, &raw); err != nil {
		return nil // 形态错误由后续解析报出
	}
	for field, hint := range RemovedManifestFields {
		if _, ok := raw[field]; ok {
			// hint 是固定中文提示短语，包 Term 随语言翻译
			return ValidationError("meta.%s 已移除：%s", field, i18n.Term(hint))
		}
	}
	return nil
}

// ValidateHostEntry 校验 allowedHosts 条目：host 或 host:port（IPv6 字面量带方括号），
// 不允许 scheme/path/凭据/查询串。
func ValidateHostEntry(entry string) error {
	entry = strings.ToLower(strings.TrimSpace(entry))
	if entry == "" {
		return ValidationError("不能为空")
	}
	if strings.ContainsAny(entry, "/?#@") {
		return ValidationError("%q 不允许包含 scheme/path/凭据/查询", entry)
	}
	host, port, ok := splitLastColon(entry)
	if !ok {
		return validateHostName(entry)
	}
	if err := validateHostName(host); err != nil {
		return err
	}
	if port == "" || len(port) > 5 {
		return ValidationError("%q 端口不合法", entry)
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return ValidationError("%q 端口不合法", entry)
		}
	}
	return nil
}

func splitLastColon(s string) (host, port string, ok bool) {
	// IPv6 字面量 [::1]:8080 —— 只在最后一个 ] 之后找冒号
	if idx := strings.LastIndex(s, "]"); idx >= 0 {
		rest := s[idx+1:]
		if strings.HasPrefix(rest, ":") {
			return s[:idx+1], rest[1:], true
		}
		return "", "", false
	}
	idx := strings.LastIndex(s, ":")
	if idx < 0 {
		return "", "", false
	}
	return s[:idx], s[idx+1:], true
}

func validateHostName(host string) error {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return nil // IPv6 字面量
	}
	if host == "" || len(host) > 253 {
		return ValidationError("%q host 不合法", host)
	}
	return nil
}

// NormalizePathShape 把路径归一为匹配形状：连续斜杠压缩、尾部斜杠去除，
// 保留 :param 与 * 通配段原样（分发器按形状索引，见 router 包）。
func NormalizePathShape(path string) string {
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	path = strings.TrimRight(path, "/")
	if path == "" {
		path = "/"
	}
	return path
}
