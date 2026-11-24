// 渠道供应商类型共享常量（管理后台渠道列表/详情/创建共用）
// value 与后端 chn_channels.type 数值一一对应；新增供应商时在此统一维护。
// 注意：后端 internal/logic/admin/channel.go 的 providerTypeNames 仅覆盖部分类型，
// 选到后端缺失的类型时详情页 type_name 会显示 Unknown(xx)，属既有展示问题。

export const providerTypeOptions: { label: string; value: number }[] = [
  { label: 'OpenAI', value: 1 }, { label: 'Claude (Anthropic)', value: 2 },
  { label: 'Gemini (Google)', value: 3 }, { label: 'Ali (百炼)', value: 4 },
  { label: 'Tencent (混元)', value: 6 },
  { label: 'Zhipu (智谱)', value: 7 }, { label: 'DeepSeek', value: 8 },
  { label: 'Moonshot', value: 9 }, { label: 'Volcengine (火山)', value: 10 },
  { label: 'AWS Bedrock', value: 11 }, { label: 'Azure OpenAI', value: 12 },
  { label: 'Vertex AI', value: 13 },
  { label: 'Mistral', value: 15 }, { label: 'xAI (Grok)', value: 16 },
  { label: 'Lingyi (零一万物)', value: 18 },
  { label: 'Baidu V2', value: 19 }, { label: 'Cloudflare Workers AI', value: 20 },
  { label: 'Ollama', value: 22 },
  { label: 'SiliconFlow (硅基流动)', value: 25 }, { label: 'Xunfei (讯飞)', value: 26 },
  { label: 'OpenRouter', value: 27 }, { label: 'XInference', value: 28 },
  { label: 'MiniMax', value: 29 }, { label: 'Submodel', value: 30 },
  // 32 = Coze、33 = Dify：渠道已移除，编号永久保留不复用
  { label: 'Jimeng (即梦)', value: 34 },
  { label: 'Codex', value: 35 },
  { label: 'New API', value: 41 }, { label: 'Sub2API', value: 42 },
  { label: 'JS 任务插件', value: 43 },
]

// value -> label 映射，便于表格/详情按数值取展示名
export const providerTypeName: Record<number, string> = {}
providerTypeOptions.forEach(o => { providerTypeName[o.value] = o.label })

// 供应商分类（创建渠道表单顶部的模式切换胶囊），三类划分：
// 三大协议 = OpenAI / Claude / Gemini 三家基础协议；插件 = JS 任务插件；
// 模型厂商 = 其余全部内置厂商，由「全量 - 三大协议 - 插件」自动推导，新增供应商无需登记归类。
const basicProviderTypes = [1, 2, 3]
const pluginProviderTypes = [43]
export const providerCategoryMap: Record<string, { label: string; types: number[] }> = {
  basic: { label: '三大协议', types: basicProviderTypes },
  builtin: {
    label: '模型厂商',
    types: providerTypeOptions.map(o => o.value).filter(v => !basicProviderTypes.includes(v) && !pluginProviderTypes.includes(v)),
  },
  plugin: { label: '插件', types: pluginProviderTypes },
}

// 按分类过滤供应商类型选项（未知分类返回全量）
export function filterTypeOptionsByCategory(category: string) {
  const cat = providerCategoryMap[category]
  if (!cat) return providerTypeOptions
  const allow = new Set(cat.types)
  return providerTypeOptions.filter(o => allow.has(o.value))
}

// base_url 填写形态：后端转发前会把地址归一化成「站点根」（adaptor 自拼 /v1/... 等版本段+端点）。
// ''(自动)=按供应商已知版本段自动剥离（推荐，覆盖粘贴官方文档地址的场景）；
// root=填的是域名/站点根；versioned=填的地址已含版本前缀（如 /v1、/v1beta、/api/paas/v4）
export const baseURLTypeOptions: { label: string; value: string }[] = [
  { label: '自动', value: '' },
  { label: '域名', value: 'root' },
  { label: '带版本前缀', value: 'versioned' },
]

// Arco Select 的 allow-search 自定义过滤：小写包含匹配
export function filterProviderOption(inputValue: string, option: { label: string; value: number }) {
  const input = inputValue.toLowerCase()
  return option.label.toLowerCase().includes(input)
}

// 供应商内置默认地址：创建渠道时 base_url 留空则用它；
// 没有登记的类型（如 New API / Sub2API、任务插件）必须手填。
export const providerDefaultURLs: Record<number, string> = {
  1: 'https://api.openai.com',
  2: 'https://api.anthropic.com',
  3: 'https://generativelanguage.googleapis.com',
  4: 'https://dashscope.aliyuncs.com',
  6: 'https://hunyuan.tencentcloudapi.com',
  7: 'https://open.bigmodel.cn',
  8: 'https://api.deepseek.com',
  9: 'https://api.moonshot.cn',
  10: 'https://ark.cn-beijing.volces.com/api',
  11: 'https://bedrock-runtime.us-east-1.amazonaws.com',
  12: 'https://{resource}.openai.azure.com',
  13: 'https://us-central1-aiplatform.googleapis.com',
  15: 'https://api.mistral.ai',
  16: 'https://api.x.ai',
  18: 'https://api.lingyiwanwu.com',
  19: 'https://qianfan.baidubce.com',
  20: 'https://api.cloudflare.com',
  22: 'http://localhost:11434',
  25: 'https://api.siliconflow.cn',
  26: 'https://spark-api-open.xf-yun.com',
  27: 'https://openrouter.ai/api',
  28: 'http://localhost:9997',
  29: 'https://api.minimax.chat',
  30: '',
  34: '',
  35: 'https://chatgpt.com',
}

// 调度层级：与后端 chn_channels.tier 对应
export const tierOptions = [
  { label: '首选', value: 'primary' },
  { label: '备用', value: 'secondary' },
  { label: '保底', value: 'reserve' },
]

// === 渠道 Key（多分组凭证）展示常量 ===

// Key 色点调色板：模型清单的卡片色点与模型目录的来源色点共用。
// 按 Key 在列表中的顺序取色（keyIndex），保证同一 Key 在两个视图里颜色一致，
// 运营才能靠颜色把「这个模型由谁提供」和「那张卡片」对上。
export const keyDotPalette = ['#165DFF', '#14C9C9', '#F7BA1E', '#722ED1', '#F53F3F', '#00B42A']
export function keyDotColor(index: number) {
  return keyDotPalette[index % keyDotPalette.length]
}

// Key 来源标记：仅展示与筛选，不参与调度
export const keySourceLabel: Record<string, string> = {
  official: '官方',
  reverse: '逆向',
  unknown: '未标注',
}
export const keySourceColor: Record<string, string> = {
  official: 'green',
  reverse: 'purple',
  unknown: 'gray',
}

// 协议展示名：key_models.upstream_protocol 与渠道 settings.default_protocol 共用。
export const protocolLabel: Record<string, string> = {
  openai_chat: 'chat',
  claude_messages: 'messages',
  gemini: 'gemini',
  responses: 'responses',
  embeddings: 'embeddings',
}

// === 协议端点（二期 P2）===

export interface ProtocolMeta {
  key: string
  label: string
  /** default 模式实际会打到的路径（面板「默认」状态用灰字展示，避免运营猜） */
  defaultPath: string
  /** 是否参与协议裁决（对话族）；embeddings 目前只作地址预留 */
  adjudicated: boolean
  /** 该协议的原生鉴权习惯，作为「沿用渠道」的实际效果提示 */
  nativeAuth: string
  desc: string
}

// 顺序即面板行顺序，与后端 protocolPanelOrder 一致
export const protocolMetas: ProtocolMeta[] = [
  {
    key: 'openai_chat',
    label: 'chat-completions',
    defaultPath: '/v1/chat/completions',
    adjudicated: true,
    nativeAuth: 'Bearer',
    desc: '对话默认通道：未声明原生协议的模型一律转到这里',
  },
  {
    key: 'claude_messages',
    label: 'messages',
    defaultPath: '/v1/messages',
    adjudicated: true,
    nativeAuth: 'x-api-key + anthropic-version',
    desc: 'Claude Code 等客户端的原生通道',
  },
  {
    key: 'gemini',
    label: 'gemini',
    defaultPath: '/v1beta/models/{model}:{method}',
    adjudicated: true,
    nativeAuth: 'x-goog-api-key',
    desc: 'Gemini 原生通道；自定义地址必须含 {model}',
  },
  {
    key: 'responses',
    label: 'responses',
    defaultPath: '/v1/responses',
    adjudicated: true,
    nativeAuth: 'Bearer',
    desc: 'Codex 类客户端；未配置时带 previous_response_id 的请求会直接失败',
  },
  {
    key: 'embeddings',
    label: 'embeddings',
    defaultPath: '/v1/embeddings',
    adjudicated: false,
    nativeAuth: 'Bearer',
    desc: '非对话模式不进裁决链，此处仅作地址预留（暂不生效）',
  },
]

export const protocolMetaMap: Record<string, ProtocolMeta> = {}
protocolMetas.forEach(m => { protocolMetaMap[m.key] = m })

// 鉴权选项：空 = 沿用渠道类型默认
export const protocolAuthOptions = [
  { label: '沿用渠道', value: '' },
  { label: 'Bearer', value: 'bearer' },
  { label: 'x-api-key', value: 'x-api-key' },
  { label: 'x-goog-api-key', value: 'x-goog-api-key' },
]

// 允许配置模型级协议的渠道类型（与后端 protocolConfigAllowedTypes 一致）
export const protocolConfigAllowedTypes = [1, 41, 42]

export function isProtocolConfigAllowed(channelType: number): boolean {
  return protocolConfigAllowedTypes.includes(channelType)
}
