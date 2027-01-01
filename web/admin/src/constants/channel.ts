// 渠道供应商类型共享常量（管理后台渠道列表/详情/创建共用）
// value 与后端 chn_channels.type 数值一一对应；新增供应商时在此统一维护。
// 注意：后端 internal/logic/admin/channel.go 的 providerTypeNames 仅覆盖部分类型，
// 选到后端缺失的类型时详情页 type_name 会显示 Unknown(xx)，属既有展示问题。
import { tr } from '@/i18n'

export const providerTypeOptions: { label: string; value: number }[] = [
  { label: 'OpenAI', value: 1 }, { label: 'Claude (Anthropic)', value: 2 },
  { label: 'Gemini (Google)', value: 3 }, { label: tr('layout.provider.labelAli'), value: 4 },
  { label: tr('layout.provider.labelTencent'), value: 6 },
  { label: tr('layout.provider.labelZhipu'), value: 7 }, { label: 'DeepSeek', value: 8 },
  { label: 'Moonshot', value: 9 }, { label: tr('layout.provider.labelVolcengine'), value: 10 },
  { label: 'AWS Bedrock', value: 11 }, { label: 'Azure OpenAI', value: 12 },
  { label: 'Vertex AI', value: 13 },
  { label: 'Mistral', value: 15 }, { label: 'xAI (Grok)', value: 16 },
  { label: tr('layout.provider.labelLingyi'), value: 18 },
  { label: 'Baidu V2', value: 19 }, { label: 'Cloudflare Workers AI', value: 20 },
  { label: 'Ollama', value: 22 },
  { label: tr('layout.provider.labelSiliconFlow'), value: 25 }, { label: tr('layout.provider.labelXunfei'), value: 26 },
  { label: 'OpenRouter', value: 27 }, { label: 'XInference', value: 28 },
  { label: 'MiniMax', value: 29 }, { label: 'Submodel', value: 30 },
  // 32 = Coze、33 = Dify：渠道已移除，编号永久保留不复用
  { label: tr('layout.provider.labelJimeng'), value: 34 },
  { label: 'Codex', value: 35 },
  { label: 'New API', value: 41 }, { label: 'Sub2API', value: 42 },
  { label: tr('layout.provider.labelJsPlugin'), value: 43 },
  { label: 'Team API', value: 44 },
]

// value -> label 映射，便于表格/详情按数值取展示名
export const providerTypeName: Record<number, string> = {}
providerTypeOptions.forEach(o => { providerTypeName[o.value] = o.label })

// 供应商分类（创建渠道表单顶部的模式切换胶囊），四类划分：
// 三大协议 = OpenAI / Claude / Gemini 三家基础协议；聚合平台 = 聚合网关类上游
//（New API / Sub2API / Team API，多协议原生透传、需填实例地址）；插件 = JS 任务插件；
// 模型厂商 = 其余全部内置厂商，由「全量 - 三大协议 - 聚合平台 - 插件」自动推导，
// 新增供应商无需登记归类。
const basicProviderTypes = [1, 2, 3]
// 聚合平台类型：多协议原生透传的聚合网关上游，需自行填写实例地址
//（亦供表单按聚合语义做地址占位提示）。数组顺序即分类下拉的展示顺序：Team API 置顶
export const aggregateProviderTypes = [44, 41, 42]
const pluginProviderTypes = [43]
export const providerCategoryMap: Record<string, { label: string; types: number[] }> = {
  basic: { label: tr('layout.provider.catBasic'), types: basicProviderTypes },
  builtin: {
    label: tr('layout.provider.catBuiltin'),
    types: providerTypeOptions.map(o => o.value).filter(v => !basicProviderTypes.includes(v) && !aggregateProviderTypes.includes(v) && !pluginProviderTypes.includes(v)),
  },
  aggregate: { label: tr('layout.provider.catAggregate'), types: aggregateProviderTypes },
  plugin: { label: tr('layout.provider.catPlugin'), types: pluginProviderTypes },
}

// 按分类过滤供应商类型选项（未知分类返回全量）。
// 分类内选项顺序跟随各分类 types 数组的声明顺序，需要控制展示顺序时调整 types 即可
export function filterTypeOptionsByCategory(category: string) {
  const cat = providerCategoryMap[category]
  if (!cat) return providerTypeOptions
  const byValue = new Map(providerTypeOptions.map(o => [o.value, o]))
  return cat.types.map(v => byValue.get(v)).filter(Boolean) as { label: string; value: number }[]
}

// 反查类型所属分类 key（未知/已下线编号返回 null），编辑回显时用于定位初始分类
export function categoryOfType(type: number) {
  const entry = Object.entries(providerCategoryMap).find(([, cat]) => cat.types.includes(type))
  return entry ? entry[0] : null
}

// base_url 填写形态：后端转发前会把地址归一化成「站点根」（adaptor 自拼 /v1/... 等版本段+端点）。
// ''(自动)=按供应商已知版本段自动剥离（推荐，覆盖粘贴官方文档地址的场景）；
// root=填的是域名/站点根；versioned=填的地址已含版本前缀（如 /v1、/v1beta、/api/paas/v4）
export const baseURLTypeOptions: { label: string; value: string }[] = [
  { label: tr('layout.provider.baseUrlAuto'), value: '' },
  { label: tr('layout.provider.baseUrlDomain'), value: 'root' },
  { label: tr('layout.provider.baseUrlVersioned'), value: 'versioned' },
]

// 渠道级上游协议（chn_channels.settings.upstream_protocol，仅 OpenAI(1)/Codex(35) 类型可配置）：
// dual=上游同时支持 chat 与 /v1/responses，两种入站均直连透传（OpenAI 类型默认）；
// chat=上游无 /v1/responses，responses 入站由系统转成 chat 发送；
// responses=responses-only 中转（如 Codex 类），chat 入站由系统桥接成 responses 发送。
// Codex 类型结构性锁定 responses，表单中禁用选择。
// 标签保持短词（内联在供应商类型后面的紧凑下拉），语义说明由 upstreamProtocolHelp 提供。
export const upstreamProtocolOptions: { label: string; value: string }[] = [
  { label: tr('layout.provider.protoDual'), value: 'dual' },
  { label: tr('layout.provider.protoChatOnly'), value: 'chat' },
  { label: tr('layout.provider.protoResponsesOnly'), value: 'responses' },
]

// 可配置上游协议的渠道类型（OpenAI 自定义渠道 + Codex；Codex 锁定 responses 由调用方处理）
export const protocolConfigurableTypes: number[] = [1, 35]

// 类型 → 协议下拉的默认值（OpenAI 默认双协议；Codex 锁定 responses）
export function defaultUpstreamProtocol(type: number): string {
  return type === 35 ? 'responses' : 'dual'
}

// 协议下拉的悬浮说明（表单内联展示不放长文案，Tooltip 承载语义）
export function upstreamProtocolHelp(type: number): string {
  if (type === 35) return tr('layout.provider.codexProtoLocked')
  return tr('layout.provider.protoHelp')
}

// Arco Select 的 allow-search 自定义过滤：小写包含匹配
export function filterProviderOption(inputValue: string, option: { label: string; value: number }) {
  const input = inputValue.toLowerCase()
  return option.label.toLowerCase().includes(input)
}

// ---- 协议端点路径覆盖（chn_channels.settings.endpoint_overrides）----
// 仅上游形态未知的类型可配置（OpenAI 自定义渠道 / New API / Sub2API / Team API
// 聚合网关）：用于接入路径完全非标的上游（如 chat 端点在 /api/v2/chat）。
// 键名与后端 relay/constant.EndpointKey* 一一对应；值 = 拼接在 base_url 之后的绝对路径。
export const endpointOverrideTypes: number[] = [1, 41, 42, 44]

export interface EndpointOverrideField {
  key: 'chat_completions' | 'claude_messages' | 'responses'
  label: string
  placeholder: string
}

// 三个端点输入框的元数据：label 为协议名，placeholder 显示默认路径（留空即用默认）
export const endpointOverrideFields: EndpointOverrideField[] = [
  { key: 'chat_completions', label: 'Chat', placeholder: '/v1/chat/completions' },
  { key: 'claude_messages', label: 'Claude', placeholder: '/v1/messages' },
  { key: 'responses', label: 'Responses', placeholder: '/v1/responses' },
]

export const endpointOverrideHelp: string = tr('layout.provider.endpointOverrideHelp')
