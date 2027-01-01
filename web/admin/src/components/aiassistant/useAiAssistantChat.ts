import { ref, reactive, computed } from 'vue'
import { Message } from '@arco-design/web-vue'
import request, { getAccessToken, shouldRefresh } from '@/utils/request'
import { useAuthStore } from '@/stores/auth'
import { currentLocale, tr } from '@/i18n'
import {
  flattenForApi,
  parsePlan,
  salvageTruncatedArgs,
  type PlanStep,
  type ToolExecResult,
  type ToolOutcome,
} from './chatHistory'
import {
  type VirtualFiles,
  formatFileList,
  formatOutline,
  readFile,
  replaceLines,
  searchText,
} from '@/components/jsplugin/pluginWorkspace'

/**
 * AI 助手会话状态机：消息模型（parts 数组，代码走专用通道）+ SSE 流式解析
 * + localStorage 持久化 + 半自动修复环 + 文本类附件注入。
 *
 * SSE 事件协议见后端 internal/handler/admin/ai_assistant_chat.go：
 *   thinking / delta / code_start / code_delta / code_end / truncated / notice / validate / usage / error / [DONE]
 */

export interface ValidateCheck {
  name: string
  status: string // pass | warn | fail
  detail: string
  /** 定位行号 / 列（编译错误、静态检查首个命中处；无法定位时缺省） */
  line?: number
  column?: number
}

/** 任务计划的一步（update_plan 工具写入，左栏渲染为进度卡）；定义在纯函数层，此处转出便于消费方导入 */
export type { PlanStep } from './chatHistory'

export interface EvalPreview {
  name: string
  factor: number
  env?: Record<string, unknown>
}

export interface ValidateReport {
  skill: string
  ok: boolean
  checks?: ValidateCheck[]
  preview?: EvalPreview[]
  error?: string
}

export interface UsageInfo {
  model?: string
  prompt_tokens?: number
  completion_tokens?: number
  total_tokens?: number
}

/** 附件 part 元信息（展示用；content 为注入全文） */
export interface AttachmentMeta {
  name: string
  size: number
  truncated?: boolean
}

/** 消息分段：text 走 markdown 渲染；code 走专用代码卡片（不经 markdown，防反引号拆碎）；
 *  file 为用户消息携带的附件全文（气泡里渲染成附件卡片） */
export interface MessagePart {
  type: 'text' | 'code' | 'file'
  content: string
  lang?: string
  report?: ValidateReport
  file?: AttachmentMeta
  /** 该代码段因 max_tokens 被截断（服务端 finish_reason=length），需续写才能完整 */
  truncated?: boolean
  /** 分段输出已达自动续写上限、还有后续段落未输出（手动点「续写」补完） */
  pendingMore?: boolean
}

/** 一次模型发起的工具调用（agent 轮聚合结果；与后端 aiassistant.ToolCall 同形态） */
export interface ToolCallInfo {
  id: string
  name: string
  arguments: string
  /** 宿主执行后的一句话摘要（工具调用条展示，如「追加 96 行」「校验通过」） */
  summary?: string
}

export interface ChatMsg {
  id: number
  role: 'user' | 'assistant' | 'tool'
  parts: MessagePart[]
  /** assistant 消息：本轮模型发起的工具调用（工具模式 agent loop） */
  toolCalls?: ToolCallInfo[]
  /** tool 消息：对应的工具调用 ID（结果在 parts[0].content） */
  toolCallId?: string
  /** 隐藏消息（如续写指令/工具结果）：仍参与上游上下文，但不在会话里渲染 */
  hidden?: boolean
  /** 旧版思考备忘（已废弃：推理内容改经 reasoning_content 随 assistant 消息回传）。
   *  字段仅为兼容读取旧会话，重建上游历史时一律丢弃 */
  memo?: boolean
  /** 种子消息（升级已有插件时注入的基线源码）：只进本地版本视图，不进上游历史——
   *  模型经 read_file / outline_code 工具按需读取，避免每轮请求重发整份源码 */
  seedOnly?: boolean
  /** 本条消息调用 update_plan 登记的计划（界面取最后一条作为当前进度） */
  plan?: PlanStep[]
  /** 思考过程全文（推理型模型的 reasoning_content；仅助手消息） */
  thinking?: string
  /** 本条回复被输出上限截断（消息级标记：代码段可能尚未产生，截断信息无处可挂） */
  truncated?: boolean
  skills?: string[]
  usage?: UsageInfo
  error?: string
  ts: number
}

/** 待发送附件：已在前端读取为文本，随下一条用户消息一起发出 */
export interface PendingAttachment {
  name: string
  size: number
  text: string
  truncated: boolean
}

/** 技能清单（与后端 internal/logic/aiassistant/skills 注册表对齐）
 *  js_plugin 已迁到「插件功能」页的生成工作台，全局助手不再提供该入口。
 *  可读名不在此维护：界面经 skillLabel()（AiAssistantWindow）按 key 词条化 */
export const SKILL_OPTIONS = [
  { key: 'billing_formula' },
] as const

export interface ChatOptions {
  /** localStorage 会话键前缀（默认全局助手键；插件生成工作台传独立键隔离会话） */
  storageKey?: string
  /** 初始激活技能（如插件生成器固定 js_plugin） */
  defaultSkills?: string[]
}

const STORAGE_PREFIX = 'admin_ai_assistant_v1_'
const MAX_PERSIST_MESSAGES = 100

// 附件读取约束：仅文本类、按字节截断（后端单条消息 256KB 上限，留出围栏包装余量）
const ATTACH_EXTS = /\.(txt|md|markdown|json|ya?ml|csv|js|mjs|cjs|ts|html?|xml)$/i
const MAX_ATTACH_BYTES = 200 * 1024
const MAX_ATTACH_COUNT = 5
// 持久化时附件只保留开头一小段（localStorage 5MB 限额；恢复后继续对话时附件为截断版）
const PERSIST_FILE_KEEP = 8 * 1024
// 思考过程同理：预览够用即可，全量留给当前会话。但带工具调用的助手消息保留全文——
// reasoning_content 回传需要原文，截断版可能被上游拒绝
const PERSIST_THINKING_KEEP = 4000
// 持久化体积上限（字符数）。浏览器配额口径不一（5MB 多按 UTF-16 计），留出余量
const PERSIST_MAX_CHARS = 2_000_000

let msgSeq = Date.now()

/** 续写指令：只在被截断时使用（隐藏消息，不污染会话，但要进上游上下文） */
const CONTINUE_PROMPT =
  '上一条回复因输出长度上限被截断。请从中断处继续输出剩余代码：直接接着写，' +
  '不要重复已输出的内容，不要重新开头，不要输出任何解释文字。'

/** 分段输出协议标记（与 js_plugin 技能提示词约定一致）：模型每输出一段（一个围栏）后，
 *  在围栏外另起一行标记是否还有后续段；各段按序拼接成完整 plugin.js */
const PLUGIN_SECTION_DONE = 'PLUGIN_SECTION_DONE'
const PLUGIN_COMPLETE = 'PLUGIN_COMPLETE'

/** 分段续写指令：请求下一段（隐藏消息），并重申协议避免模型忘记标记 */
const SECTION_CONTINUE_PROMPT =
  '继续输出下一段。仍然遵守分段输出协议：本段内容放在一个四反引号 js 围栏中，' +
  `围栏结束后另起一行写 ${PLUGIN_SECTION_DONE}（还有后续段）或 ${PLUGIN_COMPLETE}（全部输出完毕）。`

/** 挽救指令：模型把输出额度耗在分析文字上、一个代码围栏都没开出就被截断时，
 *  要求它放弃铺垫直接开始输出第一段代码（隐藏消息，计入自动续写次数上限） */
const BOOTSTRAP_CODE_PROMPT =
  '上一条回复在输出任何代码之前就被输出长度上限截断了。' +
  '不要再输出分析、规划、提纲或任何铺垫文字，立即开始输出插件源码的第一段：' +
  '直接以四反引号 js 围栏开头，围栏结束后另起一行写 ' + PLUGIN_SECTION_DONE +
  '（还有后续段）或 ' + PLUGIN_COMPLETE + '（全部输出完毕）。'

// 自动续写 / 自动修复轮次上限：防模型失控循环与 token 失控，超限后转为手动按钮
const MAX_AUTO_CONTINUATIONS = 8
const MAX_AUTO_REPAIRS = 2
// 工具模式（agent loop）单链止损三闸：
//   轮次上限 / 输出 token 预算 / 空转检测
// 空转专指「连续多轮所有工具调用都没有产生任何效果」——无写入、无读取、无校验、无计划
// 更新。读取 / 查阅资料的轮次不算空转：Codex 式工作流本就要先多轮读取再动笔
const MAX_AGENT_ROUNDS = 30
const MAX_AGENT_COMPLETION_TOKENS = 200_000
const MAX_AGENT_STALL_ROUNDS = 3
// 工具参数连续解析失败次数上限：命中基本可判定端点对流式 tool_calls 的支持不完整
//（分片聚合出的 arguments 是坏 JSON），继续重试只会无限空转
const MAX_AGENT_TOOL_FAILURES = 3
// 流中断但工具调用已抢救执行的轮次，连续出错这么多次就停（网络抖动自愈，持续故障止损）
const MAX_CONSECUTIVE_ERROR_ROUNDS = 2

export function useAiAssistantChat(opts: ChatOptions = {}) {
  const authStore = useAuthStore()
  const messages = ref<ChatMsg[]>([])
  const streaming = ref(false)
  /** 流已结束、宿主正在执行本轮工具调用（如 validate_code 的 dry-run 网络请求）：
   *  与 streaming 分开——streaming 为 false 才能发起下一轮 sendCore，UI 可据此继续显示忙碌态 */
  const executingTools = ref(false)
  const input = ref('')
  const activeSkills = ref<string[]>([...(opts.defaultSkills || [])])
  const pendingFiles = ref<PendingAttachment[]>([])
  let abortController: AbortController | null = null
  // 续写目标：本轮增量应并回这个代码段（而不是新建版本）
  let continuationTarget: MessagePart | null = null
  // 上一轮 sendCore 实际使用的续写目标（驱动循环据此定位「跨轮累积的代码段」）
  let lastRoundContinuation: MessagePart | null = null
  // 会话链序号：用户发起新提问 / 清空会话时递增，进行中的自动驱动循环检测到变化即停
  let chainSeq = 0
  // 用户点击「停止」后置位：终止自动驱动循环（下次用户主动操作时复位）
  let stopFlag = false
  // 上一轮工具执行统计（driveRounds 的止损判定）：本轮工具调用的综合效果 / 参数解析失败数
  let roundOutcome: ToolOutcome = 'noop'
  let lastRoundToolFailures = 0
  // 上一轮流被中断、工具调用走的是抢救收尾（结果仍有效，可据此续轮）
  let lastRoundCut = false

  const canSend = computed(
    () => !streaming.value && (input.value.trim().length > 0 || pendingFiles.value.length > 0),
  )

  function storageKey(): string {
    return (opts.storageKey || STORAGE_PREFIX) + (authStore.user?.id ?? 0)
  }

  /** 序列化会话：附件与纯展示用的思考过程裁剪到预览长度（带工具调用的保留全文） */
  function serializeForPersist(list: ChatMsg[]): string {
    return JSON.stringify(
      list.map((m) => ({
        ...m,
        thinking:
          m.thinking && m.thinking.length > PERSIST_THINKING_KEEP && !m.toolCalls?.length
            ? m.thinking.slice(0, PERSIST_THINKING_KEEP) + '\n' + tr('aiassistant.runner.thinkingTruncated')
            : m.thinking,
        parts: m.parts.map((p) =>
          p.type === 'file' && p.content.length > PERSIST_FILE_KEEP
            ? { ...p, content: p.content.slice(0, PERSIST_FILE_KEEP), file: { ...p.file, truncated: true } }
            : p,
        ),
      })),
    )
  }

  function persist() {
    try {
      let list = messages.value.slice(-MAX_PERSIST_MESSAGES)
      let raw = serializeForPersist(list)
      // 配额保护：多版源码 + 工具参数原文会撑爆 localStorage 配额，而 setItem 抛错会让整个
      // 会话在刷新后静默丢失。超限时从最旧的消息开始丢——首条需求（及其后的基线源码）始终保留
      while (raw.length > PERSIST_MAX_CHARS && list.length > 2) {
        const headKeep = list[0]?.seedOnly ? 2 : 1
        const dropIdx = list.findIndex((m, i) => i >= headKeep && !m.seedOnly)
        if (dropIdx < 0) break
        list = list.filter((_, i) => i !== dropIdx)
        raw = serializeForPersist(list)
      }
      localStorage.setItem(storageKey(), raw)
    } catch {
      // 存储满/隐私模式：静默失败，会话仅存活于当前页面
    }
  }

  function restore() {
    try {
      const raw = localStorage.getItem(storageKey())
      if (raw) messages.value = JSON.parse(raw) as ChatMsg[]
    } catch {
      messages.value = []
    }
  }

  function clearAll() {
    chainSeq++ // 终止进行中的自动驱动循环
    messages.value = []
    pendingFiles.value = []
    try {
      localStorage.removeItem(storageKey())
    } catch {
      // ignore
    }
  }

  function appendTextDelta(msg: ChatMsg, delta: string) {
    const last = msg.parts[msg.parts.length - 1]
    if (last && last.type === 'text') {
      last.content += delta
    } else {
      msg.parts.push({ type: 'text', content: delta })
    }
  }

  function lastCodePart(msg: ChatMsg): MessagePart | null {
    for (let i = msg.parts.length - 1; i >= 0; i--) {
      if (msg.parts[i].type === 'code') return msg.parts[i]
    }
    return null
  }

  function appendCodeDelta(msg: ChatMsg, delta: string) {
    const last = msg.parts[msg.parts.length - 1]
    if (last && last.type === 'code') {
      last.content += delta
    } else {
      msg.parts.push({ type: 'code', content: delta })
    }
  }

  // ── 附件：前端读取文本类文件，全文注入下一条用户消息 ──────────

  async function addFiles(files: File[] | FileList) {
    for (const f of Array.from(files)) {
      if (pendingFiles.value.length >= MAX_ATTACH_COUNT) {
        Message.warning(tr('aiassistant.runner.attachLimit', { count: MAX_ATTACH_COUNT }))
        return
      }
      if (!ATTACH_EXTS.test(f.name)) {
        Message.warning(tr('aiassistant.runner.attachUnsupported', { name: f.name }))
        continue
      }
      if (f.size === 0) {
        Message.warning(tr('aiassistant.runner.attachEmpty', { name: f.name }))
        continue
      }
      try {
        let blob: Blob = f
        let truncated = false
        if (f.size > MAX_ATTACH_BYTES) {
          blob = f.slice(0, MAX_ATTACH_BYTES)
          truncated = true
          Message.warning(tr('aiassistant.runner.attachTruncated', { name: f.name }))
        }
        const text = await blob.text()
        if (!text.trim()) {
          Message.warning(tr('aiassistant.runner.attachNoText', { name: f.name }))
          continue
        }
        pendingFiles.value.push({ name: f.name, size: f.size, text, truncated })
      } catch {
        Message.error(tr('aiassistant.runner.attachReadFailed', { name: f.name }))
      }
    }
  }

  function removeFile(idx: number) {
    pendingFiles.value.splice(idx, 1)
  }

  function prettySize(bytes: number): string {
    return bytes < 1024 ? `${bytes} B` : `${(bytes / 1024).toFixed(1)} KB`
  }

  /** 发送前预热 token：axios 拦截器里已有完整的静默刷新机制，借一次轻量请求触发它 */
  async function ensureFreshToken() {
    if (!shouldRefresh()) return
    try {
      await request.get('/admin/auth/me', { _suppressErrorMsg: true } as never)
    } catch {
      // 刷新失败留给 fetch 的 401 分支兜底
    }
  }

  /** 发送一轮对话并驱动自动循环（工具 agent 续轮 → 分段续写 → 全文校验 → 自动修复）。
   *  用户入口：新提问开启新链；自动轮次由 driveRounds 直接调 sendCore，不经过这里 */
  async function send(rawInput?: string, opts: { hidden?: boolean; continuation?: MessagePart } = {}) {
    const fresh = !opts.hidden && !opts.continuation
    if (fresh) {
      chainSeq++
      stopFlag = false
    }
    const chain = chainSeq
    if (!(await sendCore(rawInput, opts))) return
    await driveRounds(chain)
  }

  /** 单轮流式请求：建消息 → SSE → 收尾 → 执行本轮工具调用并生成结果消息。
   *  返回 false 表示本轮未真正发起（空输入/流进行中）。
   *  agentRound：工具续轮——不消费输入框，也不插入任何隐藏 user 消息（推理内容随
   *  assistant 消息的 reasoning_content 回传，不再伪造「思考备忘」） */
  async function sendCore(
    rawInput?: string,
    opts: { hidden?: boolean; continuation?: MessagePart; agentRound?: boolean } = {},
  ): Promise<boolean> {
    const content = opts.agentRound ? '' : (rawInput ?? input.value).trim()
    const files = opts.agentRound ? [] : [...pendingFiles.value]
    if ((!opts.agentRound && !content && files.length === 0) || streaming.value) return false
    if (!opts.agentRound) {
      input.value = ''
      pendingFiles.value = []
    }

    const parts: MessagePart[] = []
    if (content) parts.push({ type: 'text', content })
    for (const f of files) {
      parts.push({ type: 'file', content: f.text, file: { name: f.name, size: f.size, truncated: f.truncated } })
    }

    // 关键：必须用 reactive 包一层再持有引用。SSE 回调里是就地累加 parts /
    // 追加 thinking，若持有的是原始对象，写入绕过了响应式代理——computed
    // （如按 code part 汇总的版本列表）不会失效，界面也不会随 token 刷新，
    // 表现就是「生成中右侧空白、结束后点右侧查看仍无代码」。
    const userMsg =
      !opts.agentRound && (content || files.length)
        ? reactive<ChatMsg>({
            id: ++msgSeq,
            role: 'user',
            parts,
            hidden: opts.hidden,
            skills: [...activeSkills.value],
            ts: Date.now(),
          })
        : null
    const assistantMsg = reactive<ChatMsg>({
      id: ++msgSeq,
      role: 'assistant',
      parts: [],
      skills: [...activeSkills.value],
      ts: Date.now(),
    })
    if (userMsg) messages.value.push(userMsg)
    messages.value.push(assistantMsg)

    // 续写：本轮代码增量并回目标代码段（不产生新版本）。
    // 先清掉上一轮的截断标记与报告——若本轮仍被截断，truncated 事件会重新打上；
    // 报告等本轮结束后用 dry-run 对合并全文重算。
    continuationTarget = opts.continuation || null
    if (continuationTarget) {
      continuationTarget.truncated = false
      continuationTarget.pendingMore = false
      continuationTarget.report = undefined
    }

    await ensureFreshToken()
    const token = getAccessToken()
    abortController = new AbortController()
    streaming.value = true
    // 本轮流是否被中断（用户停止 / 网络异常 / 流中 error 事件）：中断时工具参数可能只到一半
    let interrupted = false

    try {
      const resp = await fetch('/api/admin/ai-assistant/chat', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'Accept-Language': currentLocale(),
          ...(token ? { Authorization: `Bearer ${token}` } : {}),
        },
        body: JSON.stringify({
          messages: flattenForApi(messages.value.slice(0, -1), { toolMode: isToolMode() }),
          skills: activeSkills.value,
          // 自动续轮（工具轮 / 分段续写 / 自动修复）由后端按单独的档位限流：
          // 多轮 agent 一轮一次请求，与用户主动发起的请求共用计数会把正常生成流程限死
          automatic: Boolean(opts.agentRound || opts.hidden),
        }),
        signal: abortController.signal,
      })

      // 流开始前的失败：统一 JSON 错误体（未启用/未配置/限流/参数错误）
      if (!resp.ok || !resp.body) {
        let message = tr('aiassistant.runner.requestFailed', { status: resp.status })
        try {
          const data = await resp.json()
          if (data?.message) message = data.message
        } catch {
          // ignore
        }
        assistantMsg.error = message
        Message.error(message)
        return true
      }

      const reader = resp.body.getReader()
      const decoder = new TextDecoder('utf-8')
      let buffer = ''
      let done = false
      while (!done) {
        const { done: streamDone, value } = await reader.read()
        if (streamDone) break
        buffer += decoder.decode(value, { stream: true })
        // SSE 帧以空行分隔；保留不完整尾部等下一个分片
        let sep: number
        while ((sep = buffer.indexOf('\n\n')) >= 0) {
          const frame = buffer.slice(0, sep)
          buffer = buffer.slice(sep + 2)
          done = handleFrame(frame, assistantMsg) || done
        }
      }
      // 尾帧冲刷：连接在最后一帧之后立刻关闭时，缓冲里可能还剩一帧没等到空行分隔
      if (buffer.trim()) handleFrame(buffer, assistantMsg)
    } catch (err) {
      interrupted = true
      if ((err as Error)?.name === 'AbortError') {
        appendTextDelta(assistantMsg, '\n\n' + tr('aiassistant.runner.stopped'))
      } else {
        assistantMsg.error = (err as Error)?.message || tr('aiassistant.runner.networkError')
        Message.error(assistantMsg.error)
      }
    } finally {
      streaming.value = false
      abortController = null
      // 供驱动循环定位本轮累积的代码段；校验时机由 driveRounds 统一决定
      //（分段中途的片段过不了编译，此时校验只会误报）
      lastRoundContinuation = continuationTarget
      continuationTarget = null
      lastRoundCut = false
      // 工具轮：流结束后逐个执行工具调用，结果以 role=tool 消息落历史（下一轮请求携带，
      // 模型据此决定继续写/修/收尾——Claude Code 式 agent loop 的「宿主代劳 + 结果回传」）
      if (assistantMsg.toolCalls?.length) {
        roundOutcome = 'noop'
        lastRoundToolFailures = 0
        // 流被中断（停止 / 断网 / 流中报错）时参数多半残缺：不把半截 JSON 当失败执行，
        // 改走抢救收尾——已到达的源码保住，配对也要保住
        const cut = interrupted || Boolean(assistantMsg.error)
        lastRoundCut = cut
        executingTools.value = true
        try {
          for (const tc of assistantMsg.toolCalls) {
            const result = cut ? await commitInterruptedTool(tc, assistantMsg) : await execTool(tc, assistantMsg)
            if (result.malformed) lastRoundToolFailures++
            if (result.outcome !== 'noop') roundOutcome = result.outcome
            tc.summary = result.summary
            messages.value.push(
              reactive<ChatMsg>({
                id: ++msgSeq,
                role: 'tool',
                parts: [{ type: 'text', content: result.text }],
                toolCallId: tc.id,
                hidden: true,
                ts: Date.now(),
              }) as ChatMsg,
            )
          }
        } finally {
          executingTools.value = false
        }
      }
      // 续写时正文与代码都并回了原片段，本轮助手消息可能是空壳：去掉，避免留一行空白
      if (!assistantMsg.parts.length && !assistantMsg.thinking && !assistantMsg.error && !assistantMsg.toolCalls?.length) {
        const idx = messages.value.indexOf(assistantMsg)
        if (idx >= 0) messages.value.splice(idx, 1)
      }
      persist()
    }
    return true
  }

  function isToolMode(): boolean {
    return activeSkills.value.includes('js_plugin')
  }

  /** 跨消息找最后一个代码段（工具模式的活动版本：write/append/edit 作用于此） */
  function lastCodePartAll(): MessagePart | null {
    for (let i = messages.value.length - 1; i >= 0; i--) {
      const p = lastCodePart(messages.value[i])
      if (p) return p
    }
    return null
  }

  const lineCount = (s: string) => s.split(/\r?\n/).length
  /** 源码末尾几行（给模型的续写定位提示：从哪里接着写；去掉尾部空行） */
  const tailLines = (s: string, n = 5) => {
    const lines = s.split(/\r?\n/)
    while (lines.length && lines[lines.length - 1].trim() === '') lines.pop()
    return lines.slice(-n).join('\n')
  }

  /** 把抢救出的源码落为当前活动版本：write → 新建代码段；append → 并入活动段。
   *  同时把 tc.arguments 回写成合法 JSON——严格端点会校验历史里 tool_calls 的 arguments */
  function commitSalvaged(tc: ToolCallInfo, code: string, hostMsg: ChatMsg): MessagePart {
    let part = tc.name === 'append_code' ? lastCodePartAll() : null
    if (!part) {
      part = { type: 'code', content: '', lang: 'js' }
      hostMsg.parts.push(part)
    }
    part.content += code
    part.truncated = true
    tc.arguments = JSON.stringify({ code })
    return part
  }

  /** 流被中断后的工具调用收尾：参数完整则照常执行（工具已到达完毕，只是流没走完）；
   *  参数残缺则抢救已到达的源码并合成结果——既保住 tool_calls ↔ tool 配对（下一轮请求
   *  缺配对会被严格端点 400），也告诉模型从哪里继续 */
  async function commitInterruptedTool(tc: ToolCallInfo, hostMsg: ChatMsg): Promise<ToolExecResult> {
    if (tc.arguments && tc.arguments.trim()) {
      try {
        JSON.parse(tc.arguments)
        return await execTool(tc, hostMsg)
      } catch {
        // 残缺：走抢救
      }
    }
    const saved = salvageTruncatedArgs(tc)
    if (saved === null) {
      return { text: '（输出中断，本次工具调用未执行。）', outcome: 'noop', summary: tr('aiassistant.runner.summaryInterrupted') }
    }
    const part = commitSalvaged(tc, saved, hostMsg)
    return {
      text: `输出中断，已保存前 ${lineCount(saved)} 行（末尾为：\n${tailLines(saved)}\n）。请直接调用 append_code 从末尾无缝继续写剩余代码，不要重复已有内容，不要调用 write_code 重写。当前共 ${lineCount(part.content)} 行。`,
      outcome: 'mutated',
      summary: tr('aiassistant.runner.summaryWriteInterrupted', { count: lineCount(saved) }),
    }
  }

  /** 修改类工具执行后的自动校验（write_code / append_code done / edit_code / replace_lines）：
   *  报告直接附在同一条工具结果里，省掉一次专门的 validate_code 轮次。
   *  返回 text 追加到结果文本末尾，tag 并入界面摘要 */
  async function autoValidateSuffix(part: MessagePart): Promise<{ text: string; tag: string }> {
    await revalidateMerged(part)
    if (!part.report) return { text: '', tag: '' }
    const checks = part.report.checks || []
    const fails = checks.filter((c) => c.status === 'fail')
    // 仅透出静态/声明类 warn（与 validate_code 同口径；sample-* 样例被拒的 warn 会误导模型删校验）
    const actionableWarns = checks.filter(
      (c) =>
        c.status === 'warn' &&
        (c.name === 'models-extension' || c.name === 'standard-endpoint' || c.name === 'lint-module-state'),
    )
    if (part.report.ok) {
      if (!actionableWarns.length) {
        return { text: '\n自动校验通过（与插件上传自检同口径），无需再调用 validate_code。', tag: tr('aiassistant.runner.tagOk') }
      }
      const lines = [
        '',
        '自动校验通过，但有以下声明/静态警告建议顺手处理（需求明确要求如此可忽略并直接收尾）：',
      ]
      for (const c of actionableWarns) lines.push(`- [warn] ${c.name}: ${c.detail}`)
      return { text: lines.join('\n'), tag: tr('aiassistant.runner.tagOkWarns', { count: actionableWarns.length }) }
    }
    // 分段未写完时（首段只有 meta+辅助函数）缺钩子/样例类 fail 属预期，写完自然消失——
    // 提示这一点，避免模型中断写入去"修"还没写的部分
    const lines = [
      '',
      '自动校验未通过（分段尚未写完时，缺钩子/样例执行类 fail 属预期，写完自然消失；其余 fail 按行号用 edit_code / replace_lines 修复，多处修改放同一条回复一起发）：',
    ]
    for (const c of fails) lines.push(`- [fail] ${c.name}${c.line ? `（第 ${c.line} 行）` : ''}: ${c.detail}`)
    return { text: lines.join('\n'), tag: tr('aiassistant.runner.tagFail', { count: fails.length }) }
  }

  /** 执行一次工具调用，返回回传给模型的结果文本 + 效果分类。
   *  宿主即「文件系统」：code part 是文件，write=新版本、append=续写、edit=定点替换、
   *  validate=dry-run 校验；结果经 tool 消息回传，模型据此自我纠正
   *  （如 old_text 不匹配时重新引用，参数被截断时从断点续写） */
  async function execTool(tc: ToolCallInfo, hostMsg: ChatMsg): Promise<ToolExecResult> {
    let args: Record<string, unknown> = {}
    if (tc.arguments && tc.arguments.trim()) {
      try {
        args = JSON.parse(tc.arguments) as Record<string, unknown>
      } catch {
        // 参数 JSON 不闭合（输出撞到上限 / 流中断）：write/append 已到达的源码要保住，
        // 不能让模型从头重写——那只会再撞同一次上限
        const saved = salvageTruncatedArgs(tc)
        if (saved !== null) {
          const part = commitSalvaged(tc, saved, hostMsg)
          return {
            text: `输出达到单次长度上限被截断，已保存前 ${lineCount(saved)} 行（末尾为：\n${tailLines(saved)}\n）。请直接调用 append_code 从末尾无缝继续写剩余代码，不要重复已有内容，不要调用 write_code 重写。截断通常意味着思考占用了大部分输出预算——续写时把思考压到几句以内，直接给出工具调用。当前共 ${lineCount(part.content)} 行。`,
            outcome: 'mutated',
            summary: tr('aiassistant.runner.summaryWriteTruncated', { count: lineCount(saved) }),
          }
        }
        if (tc.name === 'edit_code') {
          return {
            text: '参数被截断，未修改源码。请缩小修改范围（减小 old_text / new_text 的长度）后重试。',
            outcome: 'noop',
            malformed: true,
            summary: tr('aiassistant.runner.summaryArgsTruncated'),
          }
        }
        return {
          text: '工具参数不是合法 JSON（可能因输出达到上限被截断，本次调用未执行）。请把分段改小后重新调用本工具。',
          outcome: 'noop',
          malformed: true,
          summary: tr('aiassistant.runner.summaryArgsInvalid'),
        }
      }
    }
    const strArg = (k: string) => (typeof args[k] === 'string' ? (args[k] as string) : '')
    const intArg = (k: string): number | undefined => {
      const v = args[k]
      return typeof v === 'number' && Number.isFinite(v) ? Math.floor(v) : undefined
    }
    const boolArg = (k: string) => args[k] === true
    const activePart = (): MessagePart | null => lastCodePartAll()

    switch (tc.name) {
      case 'write_code': {
        const code = strArg('code')
        if (!code.trim()) return { text: 'code 参数为空，未写入。', outcome: 'noop' }
        const part: MessagePart = { type: 'code', content: code, lang: 'js' }
        hostMsg.parts.push(part)
        // 全量写入即一次完整版本：自动校验并附报告，省掉专门的 validate_code 轮次
        const v = await autoValidateSuffix(part)
        return {
          text: `已写入 ${lineCount(code)} 行（产生新版本）。${v.text}`,
          outcome: 'mutated',
          summary: tr('aiassistant.runner.summaryWrite', { count: lineCount(code) }) + v.tag,
        }
      }
      case 'append_code': {
        const code = strArg('code')
        if (!code) return { text: 'code 参数为空，未追加。', outcome: 'noop' }
        const part = activePart()
        if (!part) return { text: '当前没有源码可追加，请先用 write_code 写入第一段。', outcome: 'noop' }
        part.content += code
        // 续写段到达：上一段的截断标记作废（本段自身若被截断会由抢救路径重新打上）
        part.truncated = false
        const done = args.done === true
        // 中途段不校验（残缺片段必然编译失败，报告只会是噪音）；最后一段（done）自动校验
        const v = done ? await autoValidateSuffix(part) : { text: '', tag: '' }
        return {
          text: `已追加 ${lineCount(code)} 行，当前共 ${lineCount(part.content)} 行。${
            done ? `文件已完整。${v.text}` : '等待后续段（最后一段记得 done=true，宿主会自动校验）。'
          }`,
          outcome: 'mutated',
          summary: tr('aiassistant.runner.summaryAppend', { count: lineCount(code) }) + v.tag,
        }
      }
      case 'edit_code': {
        const part = activePart()
        if (!part) return { text: '当前没有源码可修改。', outcome: 'noop' }
        const oldText = strArg('old_text')
        const newText = strArg('new_text')
        if (!oldText) return { text: 'old_text 参数为空。', outcome: 'noop' }
        const count = part.content.split(oldText).length - 1
        if (count === 0) {
          return {
            text: `old_text 未在当前源码中找到（当前共 ${lineCount(part.content)} 行）。请先 read_file("plugin.js") 读取要改的片段，再逐字引用（注意空白与缩进）；长片段或含引号时改用 replace_lines 按行号替换。`,
            outcome: 'noop',
            summary: tr('aiassistant.runner.summaryNoMatch'),
          }
        }
        if (count > 1) {
          return {
            text: `old_text 在当前源码中匹配 ${count} 处，必须唯一。请扩大引用范围使其唯一，或改用 replace_lines 按行号替换。`,
            outcome: 'noop',
            summary: tr('aiassistant.runner.summaryMatchMulti', { count }),
          }
        }
        part.content = part.content.replace(oldText, newText)
        const v = await autoValidateSuffix(part)
        return {
          text: `已替换 1 处，当前共 ${lineCount(part.content)} 行。${v.text}`,
          outcome: 'mutated',
          summary: tr('aiassistant.runner.summaryReplace') + v.tag,
        }
      }
      case 'replace_lines': {
        const part = activePart()
        if (!part) return { text: '当前没有源码可修改。', outcome: 'noop' }
        const start = intArg('start_line') ?? Number.NaN
        const end = intArg('end_line') ?? Number.NaN
        const r = replaceLines(part.content, start, end, strArg('new_text'))
        if (!r.ok) return { text: `${r.error}`, outcome: 'noop', summary: tr('aiassistant.runner.summaryBadRange') }
        part.content = r.content
        const v = await autoValidateSuffix(part)
        return {
          text: `已替换第 ${start}-${end} 行（原 ${r.replaced} 行），当前共 ${lineCount(part.content)} 行。行号已变化，再次修改前先 read_file 确认。${v.text}`,
          outcome: 'mutated',
          summary: tr('aiassistant.runner.summaryReplaceLines', { count: r.replaced }) + v.tag,
        }
      }
      case 'list_files': {
        const res = formatFileList(await virtualFiles())
        return { text: res.text, outcome: 'read', summary: res.summary }
      }
      case 'read_file': {
        const res = readFile(await virtualFiles(), strArg('path'), intArg('start_line'), intArg('end_line'))
        return { text: res.text, outcome: res.ok ? 'read' : 'noop', summary: res.summary }
      }
      case 'search_text': {
        const res = searchText(await virtualFiles(), strArg('pattern'), {
          path: strArg('path') || undefined,
          isRegex: boolArg('is_regex'),
          maxHits: intArg('max_hits'),
        })
        return { text: res.text, outcome: res.ok ? 'read' : 'noop', summary: res.summary }
      }
      case 'outline_code': {
        const path = strArg('path').trim().replace(/^\.?\//, '')
        const file = (await virtualFiles()).get(path)
        if (!file) return { text: `文件不存在：${strArg('path')}。可先调用 list_files 查看可用文件。`, outcome: 'noop', summary: tr('jsplugin.workspace.summaryFileMissing') }
        const res = formatOutline(file)
        return { text: res.text, outcome: 'read', summary: res.summary }
      }
      case 'update_plan': {
        const steps = parsePlan(args.steps)
        hostMsg.plan = steps
        if (!steps.length) return { text: 'steps 为空或格式不正确（应为 [{title, status}] 数组），计划未更新。', outcome: 'noop' }
        return {
          text: `已更新计划（${steps.length} 步）：${steps.map((s) => `[${s.status}] ${s.title}`).join('；')}。继续执行 in_progress 的步骤，完成一步更新一步。`,
          outcome: 'plan',
          summary: tr('aiassistant.runner.summaryPlanUpdated', { count: steps.length }),
        }
      }
      case 'validate_code': {
        const part = activePart()
        if (!part) return { text: '当前没有源码可校验。', outcome: 'noop' }
        await revalidateMerged(part)
        if (!part.report) return { text: '校验服务暂不可用，请稍后重试。', outcome: 'validated', summary: tr('aiassistant.runner.summaryValidateUnavailable') }
        const checks = part.report.checks || []
        const fmtCheck = (c: ValidateCheck) => `- [${c.status}] ${c.name}${c.line ? `（第 ${c.line} 行）` : ''}: ${c.detail}`
        const failCount = checks.filter((c) => c.status === 'fail').length
        const warnCount = checks.filter((c) => c.status === 'warn').length
        if (part.report.ok) {
          // 仅透出静态/声明类 warn（不透出 sample-* 固定样例被入参校验拒绝的 warn，避免误导模型删校验）
          const actionableWarns = checks.filter(
            (c) =>
              c.status === 'warn' &&
              (c.name === 'models-extension' || c.name === 'standard-endpoint' || c.name === 'lint-module-state'),
          )
          if (!actionableWarns.length) {
            return { text: '校验通过（与插件上传自检同口径），可以收尾。', outcome: 'validated', summary: tr('aiassistant.runner.summaryValidateOk') }
          }
          const lines: string[] = [
            '校验通过（与插件上传自检同口径），但有以下声明/静态警告建议顺手处理（如需求明确要求如此可忽略并直接收尾）：',
          ]
          for (const c of actionableWarns) lines.push(fmtCheck(c))
          return { text: lines.join('\n'), outcome: 'validated', summary: tr('aiassistant.runner.summaryValidateOkWarns', { count: warnCount }) }
        }
        const lines: string[] = ['校验未通过（与插件上传自检同口径）：']
        for (const c of checks) lines.push(fmtCheck(c))
        lines.push('按行号 read_file 附近代码，用 edit_code / replace_lines 定点修复后再校验。')
        return { text: lines.join('\n'), outcome: 'validated', summary: tr('aiassistant.runner.summaryValidateFail', { count: failCount }) }
      }
      default:
        return {
          text: `未知工具 ${JSON.stringify(tc.name)}。可用工具：list_files / read_file / search_text / outline_code / update_plan / write_code / append_code / edit_code / replace_lines / validate_code。`,
          outcome: 'noop',
        }
    }
  }

  // 参考文件缓存：契约 / golden 模板 / 内置插件随二进制分发、进程内不变，拉取一次会话内复用。
  // 加载失败不缓存（下次工具调用重试），本轮只能读取工作区与附件
  let referenceCache: Promise<VirtualFiles> | null = null

  async function loadReferenceFiles(): Promise<VirtualFiles> {
    if (!referenceCache) {
      referenceCache = (async () => {
        const map: VirtualFiles = new Map()
        try {
          // 载荷在 res.data.data.list（request 拦截器返回完整 axios 响应）
          const res: any = await request.get('/admin/ai-assistant/js-plugin-reference-files', { _suppressErrorMsg: true } as never)
          for (const f of res?.data?.data?.list || []) {
            const path = String(f?.path ?? '')
            if (path) map.set(path, { path, content: String(f?.content ?? ''), purpose: String(f?.purpose ?? '') })
          }
          if (!map.size) referenceCache = null
        } catch {
          referenceCache = null
          Message.error(tr('aiassistant.runner.refLoadFailed'))
        }
        return map
      })()
    }
    return referenceCache
  }

  /** 组装模型可读的虚拟文件空间：工作区 plugin.js + 用户上传的附件 + 参考文件 */
  async function virtualFiles(): Promise<VirtualFiles> {
    const files: VirtualFiles = new Map()
    const part = lastCodePartAll()
    if (part) {
      files.set('plugin.js', {
        path: 'plugin.js',
        content: part.content,
        purpose: '工作区源码（可写）',
        truncated: Boolean(part.truncated || part.pendingMore),
      })
    }
    for (const m of messages.value) {
      if (m.role !== 'user') continue
      for (const p of m.parts) {
        if (p.type !== 'file') continue
        const path = `attachments/${p.file?.name || '未命名'}`
        if (!files.has(path)) {
          files.set(path, { path, content: p.content, purpose: '用户上传的附件', truncated: Boolean(p.file?.truncated) })
        }
      }
    }
    const refs = await loadReferenceFiles()
    refs.forEach((f, path) => {
      if (!files.has(path)) files.set(path, f)
    })
    return files
  }

  /** 载入已有插件开启升级会话：新会话 + 右栏以现有源码为基线版本（不进上游历史，
   *  模型经 outline_code / read_file 读取）+ 一条说明消息引导用户描述升级需求 */
  function injectExistingPlugin(info: { key: string; version: string; source: string }) {
    chainSeq++ // 终止可能在跑的自动循环
    stopFlag = false
    messages.value = []
    pendingFiles.value = []
    const base = reactive<ChatMsg>({
      id: ++msgSeq,
      role: 'assistant',
      parts: [{ type: 'code', content: info.source, lang: 'js' }],
      hidden: true,
      seedOnly: true,
      ts: Date.now(),
    })
    const note = reactive<ChatMsg>({
      id: ++msgSeq,
      role: 'user',
      parts: [{
        type: 'text',
        content: `已载入插件 ${info.key} v${info.version} 的现有源码（右侧「生成的源码」面板即为基线版本，工作区 plugin.js 即是该源码，AI 可经 outline_code / read_file 读取）。请直接描述本次升级要改什么——AI 会在现有源码上定点修改（edit_code / replace_lines）而不是重写，完成后自动递增版本号并校验。`,
      }],
      ts: Date.now(),
    })
    messages.value.push(base, note)
    persist()
  }

  // ── 自动驱动循环：分段输出 → 全文校验 → 自动修复 ──────────────────
  //
  // 长插件单轮写不完（max_tokens 截断 / 长输出质量下降），改为多轮自动衔接：
  //   ① 模型按分段协议输出（每轮一个围栏 + PLUGIN_SECTION_DONE / PLUGIN_COMPLETE 标记），
  //      见到「还有后续段」或截断标记就自动发隐藏续写指令，增量并回同一代码段（同一版本）；
  //   ② 全部段拼完后对合并全文跑 dry-run 校验（单轮完整输出则沿用服务端 validate 报告）；
  //   ③ 校验失败自动把失败明细发回模型修复（新版本），修复轮次同样受分段协议保护。
  // 轮次有上限，超限转为手动「续写剩余部分」按钮；停止生成 / 新提问 / 清空会话都会终止循环。

  /** 读取助手消息里的分段协议标记（取最后一次出现的为准） */
  function sectionMarkerOf(msg: ChatMsg): 'section' | 'complete' | null {
    const text = msg.parts.filter((p) => p.type === 'text').map((p) => p.content).join('\n')
    const idxDone = text.lastIndexOf(PLUGIN_SECTION_DONE)
    const idxComplete = text.lastIndexOf(PLUGIN_COMPLETE)
    if (idxComplete < 0 && idxDone < 0) return null
    return idxComplete > idxDone ? 'complete' : 'section'
  }

  /** 从消息正文里剥掉分段标记行（纯协议信号，不进会话展示与上游历史），并清理因此变空的消息 */
  function stripSectionMarkers(msg: ChatMsg) {
    let changed = false
    msg.parts = msg.parts.filter((p) => {
      if (p.type !== 'text') return true
      const kept = p.content
        .split(/\r?\n/)
        .filter((l) => l.trim() !== PLUGIN_SECTION_DONE && l.trim() !== PLUGIN_COMPLETE)
        .join('\n')
      if (kept !== p.content) {
        p.content = kept
        changed = true
      }
      return p.content !== ''
    })
    if (changed && !msg.parts.length && !msg.thinking && !msg.error) {
      const idx = messages.value.indexOf(msg)
      if (idx >= 0) messages.value.splice(idx, 1)
    }
  }

  /** 校验报告是否存在需要修复的缺陷（fail 项或编译错误） */
  function reportNeedsFix(report?: ValidateReport): boolean {
    if (!report || report.ok) return false
    return Boolean(report.error) || (report.checks || []).some((c) => c.status === 'fail')
  }

  /** 组装修复指令：失败明细逐条列出，让模型定点修复（自动轮与手动按钮共用） */
  function buildRepairMessage(report: ValidateReport): string {
    const lines: string[] = ['上一轮生成的代码校验未通过，请修复后重新输出完整代码。失败明细：']
    if (report.error) lines.push(`- ${report.error}`)
    for (const c of report.checks || []) {
      if (c.status === 'fail' || c.status === 'warn') lines.push(`- [${c.name}] ${c.detail}`)
    }
    return lines.join('\n')
  }

  /** 自动驱动循环：chain 为本次链序号（新提问/清空会话后即失效退出）。
   *  双模式统一驱动：
   *  - 工具轮（assistant 带 toolCalls，sendCore 已执行并生成 tool 结果）→ 直接续轮（agent loop）
   *  - 围栏/纯文本轮 → 原分段续写 + 全文校验 + 自动修复逻辑（降级模式与收尾轮共用） */
  async function driveRounds(chain: number) {
    const isPluginSkill = activeSkills.value.includes('js_plugin')
    let continuations = 0
    let repairs = 0
    let agentRounds = 0
    let chainTokens = 0
    let stallRounds = 0
    let toolFailStreak = 0
    let errorStreak = 0
    while (chain === chainSeq && !stopFlag) {
      // 从尾部回找最后一条助手消息：工具轮执行后消息尾部是 role=tool 的结果消息
      let msg: ChatMsg | undefined
      for (let i = messages.value.length - 1; i >= 0; i--) {
        if (messages.value[i].role === 'assistant') {
          msg = messages.value[i]
          break
        }
      }
      if (!msg) return

      // 本轮请求出错（流开始前的 4xx/5xx 如限流、鉴权失败；或流中 error 事件）：不再自动续轮——
      // 续轮只会把一次失败放大成一串失败（限流时尤其明显：之前会连发 8 次「续写」全撞 429），
      // 错误已由 sendCore 提示过，会话历史仍在，用户稍后发「继续」即可从中断处接着做。
      // 例外：流被中断但已到达的工具调用走了抢救收尾（结果仍有效），允许再续，连续出错即停
      if (msg.error) {
        if (!lastRoundCut) {
          if (agentRounds > 0) {
            Message.warning(tr('aiassistant.runner.roundFailed'))
          }
          return
        }
        if (++errorStreak >= MAX_CONSECUTIVE_ERROR_ROUNDS) {
          Message.warning(tr('aiassistant.runner.roundsFailed'))
          return
        }
      } else {
        errorStreak = 0
      }

      // ── 工具模式：本轮带工具调用（工具已执行、结果已落 tool 消息）→ 续轮 ──
      // 模型看着工具结果决定继续 append/edit/validate 还是输出总结收尾。
      // 续轮前三道止损闸：轮次 / 输出 token 预算 / 空转（所有工具调用都没产生效果）
      if (msg.toolCalls?.length) {
        chainTokens += msg.usage?.completion_tokens || 0
        if (lastRoundToolFailures > 0) {
          toolFailStreak++
        } else {
          toolFailStreak = 0
        }
        // 参数解析失败的轮不计入空转（那是调用失败，归失败闸管）；
        // 空转专指「调用正常执行但没有任何效果」——无写入/读取/校验/计划的反复思考形态
        if (roundOutcome === 'noop' && lastRoundToolFailures === 0) {
          stallRounds++
        } else {
          stallRounds = 0
        }
        if (agentRounds >= MAX_AGENT_ROUNDS) {
          Message.warning(tr('aiassistant.runner.agentRoundLimit', { count: MAX_AGENT_ROUNDS }))
          return
        }
        if (chainTokens >= MAX_AGENT_COMPLETION_TOKENS) {
          Message.warning(tr('aiassistant.runner.tokenBudget', { count: Math.round(chainTokens / 1000) }))
          return
        }
        if (toolFailStreak >= MAX_AGENT_TOOL_FAILURES) {
          Message.error(tr('aiassistant.runner.toolParseFailed'))
          return
        }
        if (stallRounds >= MAX_AGENT_STALL_ROUNDS) {
          Message.warning(tr('aiassistant.runner.stallStop'))
          return
        }
        agentRounds++
        // 推理内容随 assistant 消息的 reasoning_content 回传（见 flattenForApi），续轮不再
        // 面对几乎相同的上下文从头重想；也不再伪造隐藏 user「思考备忘」
        await sendCore(undefined, { agentRound: true })
        continue
      }

      const marker = isPluginSkill ? sectionMarkerOf(msg) : null
      if (marker) stripSectionMarkers(msg)
      // 本轮累积的代码段：续写轮并回了旧段（lastRoundContinuation），否则取本轮新建的代码段；
      // 工具链收尾轮（agentRounds>0）的活动代码在更早的消息里，跨消息回找
      const mergedThisRound = Boolean(lastRoundContinuation)
      const part = lastRoundContinuation || lastCodePart(msg) || (agentRounds > 0 ? lastCodePartAll() : null)

      // 没有代码段：模型把额度耗在分析文字上、围栏未开即被截断——发挽救指令要求
      // 直接开始输出代码；纯文字完整回复（如在向用户提问）不自动追问，正常结束
      if (!part) {
        if (msg.truncated && isPluginSkill && continuations < MAX_AUTO_CONTINUATIONS) {
          continuations++
          Message.warning(tr('aiassistant.runner.bootstrapRetry'))
          await sendCore(BOOTSTRAP_CODE_PROMPT, { hidden: true })
          continue
        }
        if (msg.truncated) {
          Message.warning(tr('aiassistant.runner.truncatedNoCode'))
        }
        return
      }

      // ① 还有后续段（分段标记）或本轮被截断：自动续写，增量并回同一段
      if (part.truncated || marker === 'section') {
        if (continuations >= MAX_AUTO_CONTINUATIONS) {
          part.pendingMore = true
          Message.warning(tr('aiassistant.runner.autoContinueLimit', { count: MAX_AUTO_CONTINUATIONS }))
          return
        }
        continuations++
        if (continuations === 1) Message.info(tr('aiassistant.runner.autoContinuing'))
        const prompt = marker === 'section' && !part.truncated ? SECTION_CONTINUE_PROMPT : CONTINUE_PROMPT
        await sendCore(prompt, { hidden: true, continuation: part })
        continue
      }

      // ② 输出完毕：跨轮拼接的全文用 dry-run 重算（服务端只校验过最后一段），
      //    单轮完整输出沿用服务端 validate 报告，避免重复请求
      if (mergedThisRound || !part.report) await revalidateMerged(part)

      // ③ 校验未过：自动把失败明细发回模型修复（有限次），手动按钮仍然可用
      if (isPluginSkill && reportNeedsFix(part.report) && repairs < MAX_AUTO_REPAIRS) {
        repairs++
        await sendCore(buildRepairMessage(part.report!), {})
        continue
      }
      return
    }
  }

  /** 对合并后的源码重新跑上传同款校验（dry-run 端点，不落库） */
  async function revalidateMerged(part: MessagePart) {
    if (!activeSkills.value.includes('js_plugin')) return
    if (!part.content.trim()) return
    try {
      const res: any = await request.post('/admin/js-plugins/dry-run', { source: part.content })
      // 载荷在 res.data.data：request 拦截器返回完整 axios 响应（与 JSPluginUploadModal 同款取法）。
      // 此前直接读 res.pass / res.checks 恒为 undefined，续写后的合并代码一律显示「校验未通过」
      const report = res?.data?.data
      part.report = {
        skill: 'js_plugin',
        ok: Boolean(report?.pass),
        checks: (report?.checks || []).map((c: any) => ({
          name: String(c?.name ?? ''),
          status: String(c?.status ?? ''),
          detail: String(c?.detail ?? ''),
          ...(typeof c?.line === 'number' && c.line > 0 ? { line: c.line } : {}),
          ...(typeof c?.column === 'number' && c.column > 0 ? { column: c.column } : {}),
        })),
      }
    } catch {
      // dry-run 失败不阻断：保留上一次报告，用户仍可「用此源码上传」走到同一套校验
    }
  }

  /** 续写被截断 / 还有后续段的代码段：隐藏指令 + 增量并回原段，结束后由驱动循环统一校验 */
  async function continueCode(part: MessagePart) {
    if (streaming.value) return
    stopFlag = false
    const prompt = part.pendingMore && !part.truncated ? SECTION_CONTINUE_PROMPT : CONTINUE_PROMPT
    if (!(await sendCore(prompt, { hidden: true, continuation: part }))) return
    await driveRounds(chainSeq)
  }

  /** 处理一帧 SSE；返回 true 表示收到 [DONE] */
  function handleFrame(frame: string, msg: ChatMsg): boolean {
    for (const line of frame.split('\n')) {
      if (!line.startsWith('data: ')) continue
      const data = line.slice(6)
      if (data === '[DONE]') return true
      let payload: Record<string, unknown>
      try {
        payload = JSON.parse(data)
      } catch {
        continue
      }
      switch (payload.type) {
        case 'thinking':
          // 思考过程单独累积（不进 parts，不参与 markdown / 代码切分）
          msg.thinking = (msg.thinking || '') + String(payload.content ?? '')
          break
        case 'delta':
          appendTextDelta(msg, String(payload.content ?? ''))
          break
        case 'code_start': {
          // 续写：不新建代码段，增量直接并回被截断的那一段
          if (continuationTarget) break
          msg.parts.push({ type: 'code', content: '', lang: String(payload.lang ?? '') })
          break
        }
        case 'code_delta': {
          const text = String(payload.content ?? '')
          if (continuationTarget) {
            continuationTarget.content += text
          } else {
            appendCodeDelta(msg, text)
          }
          break
        }
        case 'code_end':
          break
        case 'truncated': {
          // 上游达到 max_tokens：标记代码段与消息不完整（驱动循环会自动续写；
          // 超过自动续写上限时才提示手动，「修复」按钮换成「续写」由 UI 按 truncated 呈现）。
          // 消息级标记兜住「围栏还没开出就截断」的形态——此时没有 code part 可挂
          const target = continuationTarget || lastCodePart(msg)
          if (target) target.truncated = true
          msg.truncated = true
          break
        }
        case 'tool_start': {
          // 工具调用开始（agent 模式）：占位聚合项，参数增量随后拼入
          const idx = Number(payload.index || 0)
          if (!msg.toolCalls) msg.toolCalls = []
          while (msg.toolCalls.length <= idx) msg.toolCalls.push({ id: '', name: '', arguments: '' })
          if (payload.id) msg.toolCalls[idx].id = String(payload.id)
          if (payload.name) msg.toolCalls[idx].name = String(payload.name)
          break
        }
        case 'tool_delta': {
          const tc = msg.toolCalls?.[Number(payload.index || 0)]
          if (tc) tc.arguments += String(payload.text ?? '')
          break
        }
        case 'tool_end': {
          // 聚合完成事件：以服务端聚合的完整参数为准（增量拼接仅作流式展示）
          const idx = Number(payload.index || 0)
          if (!msg.toolCalls) msg.toolCalls = []
          while (msg.toolCalls.length <= idx) msg.toolCalls.push({ id: '', name: '', arguments: '' })
          msg.toolCalls[idx] = {
            id: String(payload.id ?? msg.toolCalls[idx].id ?? ''),
            name: String(payload.name ?? msg.toolCalls[idx].name ?? ''),
            arguments: String(payload.arguments ?? ''),
          }
          break
        }
        case 'notice':
          Message.info(String(payload.message ?? ''))
          break
        case 'validate': {
          // 续写时服务端只校验了片段，结论无意义（合并后的全文由 dry-run 重新校验）
          if (continuationTarget) break
          // 分段输出中间轮：服务端只看到这一段的围栏，校验的是残缺片段——
          // 跳过，等全部段拼接完由驱动循环对全文统一校验
          if (sectionMarkerOf(msg) === 'section') break
          const report = payload as unknown as ValidateReport
          for (let i = msg.parts.length - 1; i >= 0; i--) {
            if (msg.parts[i].type === 'code') {
              msg.parts[i].report = report
              break
            }
          }
          break
        }
        case 'usage':
          msg.usage = payload as unknown as UsageInfo
          break
        case 'error': {
          const message = String(payload.message ?? tr('aiassistant.runner.generateFailed'))
          msg.error = message
          Message.error(message)
          break
        }
      }
    }
    return false
  }

  function stop() {
    stopFlag = true // 同时终止自动驱动循环（停止后不再自动续写/修复）
    abortController?.abort()
  }

  /** 半自动修复环：把校验失败明细拼成下一轮用户消息自动发送 */
  async function repair(report: ValidateReport) {
    if (streaming.value) return
    stopFlag = false
    if (!(await sendCore(buildRepairMessage(report), {}))) return
    await driveRounds(chainSeq)
  }

  function toggleSkill(key: string) {
    if (streaming.value) return
    const idx = activeSkills.value.indexOf(key)
    if (idx >= 0) {
      activeSkills.value.splice(idx, 1)
    } else {
      activeSkills.value.push(key)
    }
  }

  /** 手动校验一个代码段（编辑后重新验证用）：内部与自动校验同口径（dry-run），
   *  校验后持久化——手动编辑的内容不会经过 sendCore，不落盘刷新即丢 */
  async function validatePart(part: MessagePart) {
    await revalidateMerged(part)
    persist()
  }

  /** 外部就地修改（如手动编辑代码段）后的落盘钩子：不校验、幂等 */
  function persistNow() {
    persist()
  }

  return {
    messages,
    streaming,
    executingTools,
    input,
    activeSkills,
    pendingFiles,
    canSend,
    restore,
    clearAll,
    send,
    stop,
    repair,
    continueCode,
    validatePart,
    persistNow,
    injectExistingPlugin,
    toggleSkill,
    addFiles,
    removeFile,
    prettySize,
  }
}
