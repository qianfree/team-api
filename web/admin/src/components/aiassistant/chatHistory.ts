import type { ChatMsg, ToolCallInfo } from './useAiAssistantChat'
import { parsePartialArgs } from '@/components/jsplugin/streamToolArgs'
import { padLine } from '@/components/jsplugin/pluginWorkspace'

/**
 * AI 助手会话历史的纯函数层：把前端消息模型还原为上游 API 消息、截断的工具参数抢救。
 * 不依赖 Vue / Pinia / 网络，便于单元测试；状态与 SSE 解析仍由 useAiAssistantChat.ts 持有。
 */

/** 上游 OpenAI 兼容接口的一条消息 */
export interface ApiMessage {
  role: 'user' | 'assistant' | 'tool'
  content: string
  tool_calls?: ApiToolCall[]
  tool_call_id?: string
  /** 推理模型的思考内容回传（仅工具模式附带，见 flattenForApi） */
  reasoning_content?: string
}

/** 上游 tool_calls 数组项（OpenAI 兼容形态） */
export interface ApiToolCall {
  id: string
  type: 'function'
  function: { name: string; arguments: string }
}

export interface FlattenOptions {
  /** js_plugin 工具模式：代码真相在 tool_calls.arguments（不重建围栏）、回传 reasoning_content、
   *  附件虚拟化、历史工具结果滚动折叠 */
  toolMode: boolean
}

/** 早于最近 N 条助手消息的只读类工具结果折叠为占位（写类参数不动） */
export const COMPRESS_AFTER_ASSISTANTS = 6
const FOLDABLE_TOOLS = new Set(['read_file', 'search_text', 'outline_code', 'list_files'])

/**
 * 把会话消息还原为上游可读的消息数组：
 *  - 用户附件：工具模式下不再全文内联，改为「已挂载为 attachments/<name>」的指引（模型经
 *    read_file / search_text 按需切片读取）；非工具模式仍重建为「附件名标注 + 四反引号围栏」
 *  - 助手代码：工具模式（带 toolCalls）下只回传 text，不重建围栏——代码真相在
 *    tool_calls.arguments 里，再塞一份围栏会让同一份代码出现两次，且 append/edit 原地
 *    修改 code part 后，围栏内容与 arguments 会相互矛盾；无 toolCalls 的助手消息
 *    （围栏降级模式 / 全局助手）仍重建四反引号围栏，让模型看到自己上一轮的产物
 *  - 工具调用轮：assistant 携带 tool_calls、tool 消息携带 tool_call_id（OpenAI 兼容
 *    agent 协议，续轮请求的 messages 尾部即 tool 结果）
 *  - 滚动折叠：早于最近 COMPRESS_AFTER_ASSISTANTS 条助手消息的 read_file / search_text /
 *    outline_code / list_files 结果替换为占位（每轮重发几百分行文档是上下文膨胀的主因；
 *    需要时模型会重新读取），tool_call_id 不变，写类工具的 arguments 不动
 *  - reasoning_content：推理模型的思考不回传历史时每轮会从头重想；DeepSeek 思考模式
 *    带 tools 时更是要求回传（否则 400）。工具模式下随 assistant 消息回传，由后端
 *    按上游是否接受决定透传或剥离
 *  - 思考备忘（memo，早期向 role=tool 后插入隐藏 user 消息的权宜之计）一律丢弃，
 *    含旧会话里持久化下来的——它打破标准 tool_calls → tool → assistant 序列
 *  - 基线源码（seedOnly）不进历史：模型经工具按需读取
 *  - 空内容且无工具调用的助手消息跳过（分段续写轮空壳），严格端点会拒绝空 content
 */
export function flattenForApi(msgs: ChatMsg[], opts: FlattenOptions): ApiMessage[] {
  // 工具调用索引：tool_call_id → 发起它的助手消息序号 + 调用信息（折叠判定用）
  const callOwner = new Map<string, { assistantIdx: number; call: ToolCallInfo }>()
  let assistantCount = 0
  msgs.forEach((m) => {
    if (m.seedOnly || m.memo || m.role !== 'assistant') return
    if (!m.toolCalls?.length && !m.parts.length) return // 空壳助手消息不进历史，也不计数
    const idx = assistantCount++
    for (const tc of m.toolCalls || []) callOwner.set(tc.id, { assistantIdx: idx, call: tc })
  })
  const foldBefore = assistantCount - COMPRESS_AFTER_ASSISTANTS

  const out: ApiMessage[] = []
  msgs.forEach((m) => {
    if (m.seedOnly) return
    if (m.memo) return
    if (m.role === 'user') {
      const content = m.parts
        .map((p) => {
          if (p.type === 'file') {
            const name = p.file?.name || '未命名'
            if (opts.toolMode) {
              const lines = p.content === '' ? 0 : p.content.split(/\r?\n/).length
              return `\n\n[附件 ${name}（${lines} 行${p.file?.truncated ? '，刷新后仅保留开头部分' : ''}）已挂载为 attachments/${name}${formatToc(attachmentToc(p.content))}]\n`
            }
            return `\n\n[附件 ${name}]\n\`\`\`\`\n${p.content}\n\`\`\`\`\n`
          }
          return p.content
        })
        .join('')
      out.push({ role: 'user', content })
      return
    }
    if (m.role === 'tool') {
      // 工具结果消息：只能跟在对应 assistant 的 tool_calls 之后
      let content = m.parts.map((p) => p.content).join('')
      if (opts.toolMode) {
        const owner = m.toolCallId ? callOwner.get(m.toolCallId) : undefined
        if (owner && owner.assistantIdx < foldBefore && FOLDABLE_TOOLS.has(owner.call.name)) {
          content = `[已折叠：${owner.call.summary || owner.call.name}，需要时重新调用]`
        }
      }
      out.push({ role: 'tool', content, tool_call_id: m.toolCallId })
      return
    }
    const hasTools = Boolean(m.toolCalls?.length)
    const text = m.parts
      .map((p) => {
        if (p.type === 'text') return p.content
        if (hasTools) return ''
        return '\n````' + (p.lang || '') + '\n' + p.content + '\n````\n'
      })
      .join('')
      .trim()
    const entry: ApiMessage = { role: 'assistant', content: text }
    if (hasTools) {
      entry.tool_calls = (m.toolCalls as ToolCallInfo[]).map((tc) => ({
        id: tc.id,
        type: 'function',
        function: { name: tc.name, arguments: tc.arguments },
      }))
      if (!text) entry.content = ''
    }
    if (opts.toolMode && m.thinking) entry.reasoning_content = m.thinking
    if (!entry.content && !entry.tool_calls?.length) return
    out.push(entry)
  })
  return out
}

/**
 * 从被截断（不是合法 JSON）的 write_code / append_code 参数里抢救已到达的源码。
 * 返回 null 表示参数本就合法、或没有任何可用的 code（如 edit_code 截在 new_text 中途）。
 * 流式输出撞到 max_tokens 时 JSON 字符串不会闭合，但 code 字段里已到达的部分是完整的
 * 源码前缀——丢弃它等于让模型从头重写，再撞同一次上限。
 */
export function salvageTruncatedArgs(tc: Pick<ToolCallInfo, 'name' | 'arguments'>): string | null {
  if (!tc.arguments || (tc.name !== 'write_code' && tc.name !== 'append_code')) return null
  try {
    JSON.parse(tc.arguments)
    return null
  } catch {
    // 不是合法 JSON：按流式半成品解析
  }
  const code = parsePartialArgs(tc.arguments).code
  return code.length > 0 ? code : null
}

// ── 附件目录（TOC）：挂载说明自带行号索引，模型一轮直接 read_file 定位 ──────────

export interface TocEntry {
  line: number
  text: string
}

/** 目录条目上限（长文档只给前若干个导航点，控制提示词体积） */
const TOC_MAX_ENTRIES = 40
/** 单条目录文本的最大长度（超长的标题/端点行不具导航价值，跳过） */
const TOC_MAX_TEXT = 80
/** markdown 标题行（# ~ ######） */
const TOC_HEADING_RE = /^#{1,6}\s+\S/
/** HTTP 端点声明行（METHOD /path，API 文档的典型导航点） */
const TOC_ENDPOINT_RE = /^(?:GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+\/\S+/i

/**
 * 提取附件的内容目录：markdown 标题行与 HTTP 端点声明行（带行号，去重，封顶 TOC_MAX_ENTRIES）。
 * 模型拿着目录即可一次 read_file 到需要的行段，省掉「先 search_text 摸结构再读」的轮次。
 */
export function attachmentToc(content: string): TocEntry[] {
  const out: TocEntry[] = []
  const seen = new Set<string>()
  const lines = content.split(/\r?\n/)
  for (let i = 0; i < lines.length && out.length < TOC_MAX_ENTRIES; i++) {
    const t = lines[i].trim()
    if (!t || t.length > TOC_MAX_TEXT) continue
    if (!TOC_HEADING_RE.test(t) && !TOC_ENDPOINT_RE.test(t)) continue
    const key = t.toLowerCase()
    if (seen.has(key)) continue
    seen.add(key)
    out.push({ line: i + 1, text: t })
  }
  return out
}

/** 把目录格式化进挂载说明（L 前缀与 read_file 的行号格式一致；空目录返回空串） */
export function formatToc(entries: TocEntry[]): string {
  if (!entries.length) return '，用 read_file / search_text 按需读取'
  return (
    '。内容目录（read_file 用行号定位）：\n' +
    entries.map((e) => `L${padLine(e.line)}: ${e.text}`).join('\n')
  )
}

/** 工具执行结果分类（driveRounds 的空转判定依据）：连续多轮全部为 noop 才算空转 */
export type ToolOutcome = 'mutated' | 'read' | 'validated' | 'plan' | 'noop'

/** 一次工具执行的完整结果：回传给模型的文本 + 本轮分类 + 给界面看的摘要 */
export interface ToolExecResult {
  text: string
  outcome: ToolOutcome
  /** 参数不是合法 JSON 且无法抢救（端点对流式 tool_calls 支持不完整的形态） */
  malformed?: boolean
  /** 人可读的一句话摘要（工具调用条展示） */
  summary?: string
}

/** 计划步骤（update_plan 工具的 steps 元素，界面渲染为进度卡） */
export interface PlanStep {
  title: string
  status: 'pending' | 'in_progress' | 'done' | 'failed'
}

const PLAN_STATUSES = new Set<PlanStep['status']>(['pending', 'in_progress', 'done', 'failed'])

/** 解析 update_plan 的 steps：丢弃无标题项，非法状态回落 pending（模型偶有拼写偏差） */
export function parsePlan(raw: unknown): PlanStep[] {
  if (!Array.isArray(raw)) return []
  const out: PlanStep[] = []
  for (const item of raw) {
    const o = (item && typeof item === 'object' ? item : {}) as Record<string, unknown>
    const title = typeof o.title === 'string' ? o.title.trim() : ''
    if (!title) continue
    const status: PlanStep['status'] = PLAN_STATUSES.has(o.status as PlanStep['status'])
      ? (o.status as PlanStep['status'])
      : 'pending'
    out.push({ title, status })
  }
  return out
}
