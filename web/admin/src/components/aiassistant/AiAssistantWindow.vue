<script setup lang="ts">
import { ref, reactive, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { Message } from '@arco-design/web-vue'
import {
  IconRefresh,
  IconSettings,
  IconClose,
  IconArrowUp,
  IconCode,
  IconLeft,
  IconRobot,
  IconCopy,
  IconDownload,
  IconCheck,
  IconCheckCircleFill,
  IconCloseCircleFill,
} from '@arco-design/web-vue/es/icon'
import { marked } from 'marked'
import request from '@/utils/request'
import { sanitizeHtml } from '@/utils/sanitize'
import { hasPermission } from '@/utils/permission'
import { tr } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import { usePublicSettings } from '@/composables/usePublicSettings'
import hljs from 'highlight.js/lib/core'
import javascript from 'highlight.js/lib/languages/javascript'
import {
  useAiAssistantChat,
  SKILL_OPTIONS,
  type ChatMsg,
  type MessagePart,
  type ValidateReport,
} from './useAiAssistantChat'

// 按需注册（core + javascript；token 配色在 main.css 的双主题里定义）
hljs.registerLanguage('javascript', javascript)

/**
 * 全局 AI 助手浮动窗口：非模态（无遮罩，不挡页面操作），拖标题栏任意移动、
 * 四边/四角 8 向缩放，位置尺寸按管理员持久化；移动端回落为底部面板（免拖拽）。
 * 输入区为单卡片：textarea 在上，技能胶囊贴左下、发送按钮贴右下。
 * 内含对话（技能注入 + 代码专用通道 + 校验报告 + 半自动修复）与助手配置面板
 * （独立端点 /admin/ai-assistant/*，同 ai_analysis 模式）。
 */

const props = defineProps<{ visible: boolean }>()
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void }>()

const authStore = useAuthStore()
const canUse = hasPermission('ai_assistant:use')
const canConfig = hasPermission('ai_assistant:config')

const { settings: publicSettings, fetchSettings } = usePublicSettings()
const chat = useAiAssistantChat()
const {
  messages,
  streaming,
  input,
  activeSkills,
  canSend,
  restore,
  clearAll,
  send,
  stop,
  repair,
  continueCode,
  toggleSkill,
} = chat

/** 可见消息：隐藏的续写指令仍进上游上下文，但不渲染 */
const visibleMessages = computed(() => messages.value.filter((m) => !m.hidden))

const listEl = ref<HTMLElement | null>(null)
const textareaEl = ref<HTMLTextAreaElement | null>(null)
// 窗口内视图切换：chat=对话 / config=设置（设置占据整个窗口内容区，不挤压对话）
const activeView = ref<'chat' | 'config'>('chat')

// 未启用判定：公共配置未开启 且 无配置权限（有配置权限的人始终可进配置面板开启）
// 注意 settings 是 ref，script 里必须 .value 取值（模板才会自动解包）
const assistantDisabled = computed(
  () => publicSettings.value.ai_assistant_enabled !== true && !canConfig
)

/** 空态引导问句：点一下填进输入框（不直接发送，留出改字空间） */
const QUICK_ASKS = [
  tr('aiassistant.chat.quickAsk1'),
  tr('aiassistant.chat.quickAsk2'),
  tr('aiassistant.chat.quickAsk3'),
]

/** 助手正在等待首个 token：气泡位置显示打字指示器 */
const typingMsgId = computed(() => {
  if (!streaming.value) return 0
  const last = messages.value[messages.value.length - 1]
  if (!last || last.role !== 'assistant') return 0
  return last.parts.some((p) => p.content.length > 0) ? 0 : last.id
})

// ── 思考过程（推理型模型的 reasoning）────────────────────
// 正文/代码开始输出后自动收藏；手动点开则以手动状态为准
const thinkingLiveId = computed(() => {
  if (!streaming.value) return 0
  const last = messages.value[messages.value.length - 1]
  if (!last || last.role !== 'assistant' || !last.thinking) return 0
  return last.parts.some((p) => p.content.length > 0) ? 0 : last.id
})

const thinkOpen = ref<Record<number, boolean>>({})

function isThinkOpen(msg: ChatMsg): boolean {
  const stored = thinkOpen.value[msg.id]
  return stored === undefined ? msg.id === thinkingLiveId.value : stored
}

function toggleThink(msg: ChatMsg) {
  thinkOpen.value[msg.id] = !isThinkOpen(msg)
}

// 思考正文自动跟底（只跟正在思考的那条）
const thinkEl = ref<HTMLElement | null>(null)
function setThinkEl(el: unknown) {
  thinkEl.value = (el as HTMLElement) || null
}
watch(
  () => messages.value[messages.value.length - 1]?.thinking?.length || 0,
  async () => {
    if (!thinkingLiveId.value) return
    await nextTick()
    const el = thinkEl.value
    if (el) el.scrollTop = el.scrollHeight
  },
)

function renderMarkdown(text: string): string {
  if (!text) return ''
  return sanitizeHtml(marked.parse(text) as string)
}

/** 工具调用的展示名（agent 循环里的 write/append/edit/validate） */
function toolLabel(name: string): string {
  switch (name) {
    case 'write_code': return tr('aiassistant.tool.writeCode')
    case 'append_code': return tr('aiassistant.tool.appendCode')
    case 'edit_code': return tr('aiassistant.tool.editCode')
    case 'validate_code': return tr('aiassistant.tool.validate')
    default: return name || tr('aiassistant.tool.default')
  }
}

/** 代码卡内容：js 源码高亮（hljs 输出已转义，v-html 安全）；formula 保持纯文本。
 *  非 v-html 场景的兜底输出须手动转义（AI 产出可能含 <、&） */
function highlightedCode(part: MessagePart): string {
  const esc = part.content.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  if (part.lang === 'formula' || !part.content) return esc
  try {
    return hljs.highlight(part.content, { language: 'javascript', ignoreIllegals: true }).value
  } catch {
    return esc
  }
}

/** 技能可读名：历史会话里的已下线技能（js_plugin）也仍要显示（新建会话不再提供入口） */
function skillLabel(key: string): string {
  if (key === 'billing_formula') return tr('aiassistant.skill.billingFormula')
  if (key === 'js_plugin') return tr('aiassistant.skill.jsPlugin')
  return key
}

/** 续写被截断的代码：增量并回原代码段，结束后自动重新校验 */
async function onContinueCode(part: MessagePart) {
  if (streaming.value) return
  await continueCode(part)
  await nextTick()
  const el = listEl.value
  if (el) el.scrollTop = el.scrollHeight
}

function close() {
  emit('update:visible', false)
}

async function onSend() {
  if (!canSend.value) return
  await send()
}

/** 输入框自增高（1~6 行），发送后随 input 清空回落 */
const MAX_INPUT_H = 132
function autoGrow() {
  const el = textareaEl.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, MAX_INPUT_H)}px`
}

function quickAsk(text: string) {
  if (assistantDisabled.value) return
  input.value = text
  nextTick(() => {
    autoGrow()
    const el = textareaEl.value
    if (el) {
      el.focus()
      el.setSelectionRange(text.length, text.length)
    }
  })
}

/** 复制到剪贴板（代码卡片共用） */
async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    Message.success(tr('jsplugin.gen.copied'))
  } catch {
    Message.error(tr('jsplugin.gen.copyFailed'))
  }
}

/** 下载代码为文件（plugin.js / formula.txt） */
function downloadCode(part: MessagePart) {
  const name = part.lang === 'formula' ? 'formula.txt' : 'plugin.js'
  const blob = new Blob([part.content], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

/** 展开状态：长代码默认收起（流式期间保持展开） */
function partCollapsed(msg: ChatMsg, idx: number): boolean {
  const part = msg.parts[idx]
  if (streaming.value) return false
  return part.content.split('\n').length > 60 && !expandedMap.value[`${msg.id}:${idx}`]
}

const expandedMap = ref<Record<string, boolean>>({})
function toggleExpand(key: string) {
  expandedMap.value[key] = !expandedMap.value[key]
}

function reportNeedsRepair(report?: ValidateReport): boolean {
  if (!report || report.ok) return false
  return Boolean(report.error) || (report.checks || []).some((c) => c.status === 'fail')
}

/** 修复按钮：把校验失败明细回喂下一轮（半自动修复环） */
async function onRepair(report: ValidateReport) {
  await repair(report)
  await scrollToBottom()
}

// 滚动到底部：窗口打开 / 新消息 / 流式期间
async function scrollToBottom() {
  await nextTick()
  const el = listEl.value
  if (el) el.scrollTop = el.scrollHeight
}

watch(
  () => messages.value[messages.value.length - 1]?.parts.length,
  () => scrollToBottom()
)
watch(
  () => messages.value.map((m) => m.parts.map((p) => p.content.length).join(',')).join('|'),
  () => {
    if (streaming.value) scrollToBottom()
  }
)
watch(input, () => nextTick(autoGrow))

// ── 浮动窗口：拖动 / 缩放 / 位置持久化 ────────────────────────

interface WinRect {
  x: number
  y: number
  w: number
  h: number
}

const MIN_W = 400
const MIN_H = 440
const mobileQuery = window.matchMedia('(max-width: 768px)')
const isMobile = ref(mobileQuery.matches)
const dragging = ref(false)
const resizing = ref(false)

function defaultRect(): WinRect {
  const w = Math.min(540, window.innerWidth - 32)
  const h = Math.min(700, window.innerHeight - 96)
  return {
    x: Math.max(12, window.innerWidth - w - 24),
    y: Math.max(64, Math.round((window.innerHeight - h) / 2)),
    w,
    h,
  }
}

const winRect = ref<WinRect>(defaultRect())

/** 位置约束：至少留 80px 宽/48px 高在视口内，防止窗口被拖飞找不回 */
function clampRect(r: WinRect): WinRect {
  const out = { ...r }
  out.w = Math.max(MIN_W, Math.min(r.w, window.innerWidth - 16))
  out.h = Math.max(MIN_H, Math.min(r.h, window.innerHeight - 16))
  out.x = Math.max(-(out.w - 80), Math.min(r.x, window.innerWidth - 80))
  out.y = Math.max(0, Math.min(r.y, window.innerHeight - 48))
  return out
}

function winStorageKey(): string {
  return `admin_ai_assistant_win_${authStore.user?.id ?? 0}`
}

function persistRect() {
  try {
    localStorage.setItem(winStorageKey(), JSON.stringify(winRect.value))
  } catch {
    // 存储不可用：位置仅本次会话有效
  }
}

function restoreRect() {
  winRect.value = defaultRect()
  try {
    const raw = localStorage.getItem(winStorageKey())
    if (raw) winRect.value = clampRect(JSON.parse(raw) as WinRect)
  } catch {
    // 损坏数据回落默认位置
  }
}

const winStyle = computed<Record<string, string>>(() => {
  if (isMobile.value) {
    // 移动端免拖拽：底部面板
    return { left: '0', bottom: '0', width: '100%', height: '78vh' }
  }
  const r = winRect.value
  return {
    left: `${r.x}px`,
    top: `${r.y}px`,
    width: `${r.w}px`,
    height: `${r.h}px`,
  }
})

// 拖动：pointer capture 保证移出标题栏/窗口仍持续跟踪
let dragStart: { px: number; py: number; rect: WinRect } | null = null

function onDragStart(e: PointerEvent) {
  if (isMobile.value) return
  // 任何按钮（新对话/设置/返回/关闭）不触发拖动
  if ((e.target as HTMLElement).closest('button')) return
  dragStart = { px: e.clientX, py: e.clientY, rect: { ...winRect.value } }
  dragging.value = true
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}

function onDragMove(e: PointerEvent) {
  if (!dragStart) return
  winRect.value = clampRect({
    ...dragStart.rect,
    x: dragStart.rect.x + (e.clientX - dragStart.px),
    y: dragStart.rect.y + (e.clientY - dragStart.py),
  })
}

function onDragEnd() {
  if (!dragStart) return
  dragStart = null
  dragging.value = false
  persistRect()
}

// 缩放：四边 + 四角共 8 个手柄，对边固定（往左/上拉时同步移动 left/top）
type ResizeDir = 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw'
const RESIZE_DIRS: ResizeDir[] = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw']

let resizeStart: { px: number; py: number; rect: WinRect; dir: ResizeDir } | null = null

function onResizeStart(e: PointerEvent, dir: ResizeDir) {
  if (isMobile.value) return
  resizeStart = { px: e.clientX, py: e.clientY, rect: { ...winRect.value }, dir }
  resizing.value = true
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}

function onResizeMove(e: PointerEvent) {
  const s = resizeStart
  if (!s) return
  const dx = e.clientX - s.px
  const dy = e.clientY - s.py
  const r = { ...s.rect }
  const dir = s.dir

  if (dir.includes('e')) {
    const maxW = Math.max(MIN_W, window.innerWidth - s.rect.x)
    r.w = Math.min(Math.max(s.rect.w + dx, MIN_W), maxW)
  }
  if (dir.includes('s')) {
    const maxH = Math.max(MIN_H, window.innerHeight - s.rect.y)
    r.h = Math.min(Math.max(s.rect.h + dy, MIN_H), maxH)
  }
  if (dir.includes('w')) {
    const right = s.rect.x + s.rect.w
    r.w = Math.min(Math.max(s.rect.w - dx, MIN_W), Math.max(MIN_W, right))
    r.x = right - r.w
  }
  if (dir.includes('n')) {
    const bottom = s.rect.y + s.rect.h
    r.h = Math.min(Math.max(s.rect.h - dy, MIN_H), Math.max(MIN_H, bottom))
    r.y = bottom - r.h
  }

  winRect.value = clampRect(r)
}

function onResizeEnd() {
  if (!resizeStart) return
  resizeStart = null
  resizing.value = false
  persistRect()
}

// 视口尺寸变化：窗口夹回可视区（含移动端形态切换）
function onViewportChange() {
  isMobile.value = mobileQuery.matches
  if (!isMobile.value) winRect.value = clampRect(winRect.value)
}

// Esc 关闭（非模态窗口的键盘出口）
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.visible) close()
}

watch(
  () => props.visible,
  async (v) => {
    if (v) {
      // 打开窗口默认回到对话视图（上次关在设置页不该直接落在设置）
      activeView.value = 'chat'
      restore()
      restoreRect()
      await fetchSettings()
      await scrollToBottom()
      await nextTick()
      autoGrow()
    }
  },
  { immediate: true }
)

onMounted(() => {
  mobileQuery.addEventListener('change', onViewportChange)
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  mobileQuery.removeEventListener('change', onViewportChange)
  window.removeEventListener('keydown', onKeydown)
})

// ── 配置面板 ────────────────────────────────────────────────

interface AssistantConfigForm {
  ai_assistant_enabled: boolean
  ai_assistant_base_url: string
  ai_assistant_endpoint_mode: string
  ai_assistant_api_key: string
  ai_assistant_model: string
  ai_assistant_system_prompt: string
  ai_assistant_max_tokens: number
  ai_assistant_temperature: number
  ai_assistant_timeout_ms: number
  ai_assistant_history_limit: number
  ai_assistant_rate_limit_per_min: number
  ai_assistant_agent_rate_limit_per_min: number
}

const configLoading = ref(false)
const configSaving = ref(false)
const testing = ref(false)
const testResult = ref<{ ok: boolean; latency_ms: number; reply: string; error: string; model: string } | null>(null)

function defaultConfig(): AssistantConfigForm {
  return {
    ai_assistant_enabled: false,
    ai_assistant_base_url: '',
    ai_assistant_endpoint_mode: 'base',
    ai_assistant_api_key: '',
    ai_assistant_model: '',
    ai_assistant_system_prompt: '',
    ai_assistant_max_tokens: 4096,
    ai_assistant_temperature: 0.7,
    ai_assistant_timeout_ms: 120000,
    ai_assistant_history_limit: 40,
    ai_assistant_rate_limit_per_min: 30,
    ai_assistant_agent_rate_limit_per_min: 120,
  }
}

const configForm = reactive<AssistantConfigForm>(defaultConfig())

async function loadConfig() {
  configLoading.value = true
  try {
    const res: any = await request.get('/admin/ai-assistant/config')
    const list: Array<{ key: string; value: any }> = res.data?.data?.list || []
    const next = defaultConfig()
    for (const item of list) {
      if (item.key in next && item.key !== 'ai_assistant_api_key') {
        ;(next as any)[item.key] = item.value
      }
    }
    // 密钥掩码不回填表单：留空表示保持现值
    next.ai_assistant_api_key = ''
    Object.assign(configForm, next)
  } catch {
    // 错误提示由拦截器统一弹出
  } finally {
    configLoading.value = false
  }
}

async function saveConfig() {
  configSaving.value = true
  try {
    const payload: Record<string, unknown> = { ...configForm }
    // 密钥为空 = 保持现值：不发送该字段，避免把密钥清空
    if (!configForm.ai_assistant_api_key) delete payload.ai_assistant_api_key
    await request.put('/admin/ai-assistant/config', { settings: payload })
    Message.success(tr('aiassistant.config.saved'))
    configForm.ai_assistant_api_key = ''
    await fetchSettings(true)
    await loadConfig()
  } catch {
    // ignore
  } finally {
    configSaving.value = false
  }
}

async function testConnection() {
  testing.value = true
  testResult.value = null
  try {
    const res: any = await request.post('/admin/ai-assistant/test')
    testResult.value = res.data?.data || null
  } catch {
    // ignore
  } finally {
    testing.value = false
  }
}

watch(activeView, (v) => {
  if (v === 'config' && !configLoading.value) loadConfig()
})
</script>

<template>
  <teleport to="body">
    <div v-if="visible" class="ai-win" :class="{ 'ai-win--dragging': dragging, 'ai-win--resizing': resizing }" :style="winStyle">
      <!-- 头部：拖动区 -->
      <div
        class="ai-head"
        @pointerdown.prevent="onDragStart"
        @pointermove="onDragMove"
        @pointerup="onDragEnd"
        @pointercancel="onDragEnd"
      >
        <div class="ai-head__left">
          <button
            v-if="activeView === 'config'"
            type="button"
            class="ai-head__btn ai-head__btn--back"
            :title="$t('aiassistant.chat.backToChat')"
            @click="activeView = 'chat'"
          >
            <IconLeft />
          </button>
          <span v-else class="ai-head__mark"><IconRobot /></span>
          <div class="ai-head__titles">
            <span class="ai-head__title">{{ activeView === 'config' ? $t('aiassistant.chat.settings') : $t('aiassistant.chat.title') }}</span>
            <span class="ai-head__sub">
              {{ activeView === 'config' ? $t('aiassistant.chat.settingsScope') : $t('aiassistant.chat.subtitle') }}
            </span>
          </div>
        </div>
        <div class="ai-head__actions">
          <button
            v-if="activeView === 'chat' && visibleMessages.length > 0"
            type="button"
            class="ai-head__btn"
            :title="$t('aiassistant.chat.newChatTitle')"
            @click="clearAll"
          >
            <IconRefresh />
          </button>
          <button
            v-if="activeView === 'chat' && canConfig"
            type="button"
            class="ai-head__btn"
            :title="$t('aiassistant.chat.settings')"
            @click="activeView = 'config'"
          >
            <IconSettings />
          </button>
          <button type="button" class="ai-head__btn" :title="$t('aiassistant.chat.closeTitle')" @click="close">
            <IconClose />
          </button>
        </div>
      </div>

      <!-- 设置视图：占据整个内容区（不挤压对话），表单滚动 + 底部固定操作栏 -->
      <div v-if="activeView === 'config' && canConfig" class="ai-config">
        <ASpin :loading="configLoading" class="ai-config__spin">
          <div class="cfg">
            <!-- 总开关 -->
            <section class="cfg-card">
              <div class="cfg-switch">
                <div class="cfg-switch__text">
                  <p class="cfg-switch__title">{{ $t('aiassistant.config.enableTitle') }}</p>
                  <p class="cfg-switch__desc">{{ $t('aiassistant.config.enableDesc') }}</p>
                </div>
                <ASwitch v-model="configForm.ai_assistant_enabled" />
              </div>
            </section>

            <!-- 连接配置 -->
            <section class="cfg-card">
              <h3 class="cfg-card__title">{{ $t('aiassistant.config.connTitle') }}</h3>
              <div class="cfg-field">
                <span class="cfg-label">{{ $t('aiassistant.config.endpointMode') }}</span>
                <ARadioGroup v-model="configForm.ai_assistant_endpoint_mode">
                  <ARadio value="base">{{ $t('aiassistant.config.endpointBase') }}</ARadio>
                  <ARadio value="full">{{ $t('aiassistant.config.endpointFull') }}</ARadio>
                </ARadioGroup>
                <p class="cfg-hint">
                  {{ configForm.ai_assistant_endpoint_mode === 'base'
                    ? $t('aiassistant.config.endpointBaseHint')
                    : $t('aiassistant.config.endpointFullHint') }}
                </p>
              </div>
              <div class="cfg-field">
                <span class="cfg-label">{{ $t('aiassistant.config.endpointUrl') }}</span>
                <AInput
                  v-model="configForm.ai_assistant_base_url"
                  :placeholder="configForm.ai_assistant_endpoint_mode === 'base' ? $t('aiassistant.config.baseUrlPlaceholder') : $t('aiassistant.config.fullUrlPlaceholder')"
                />
              </div>
              <div class="cfg-field">
                <span class="cfg-label">{{ $t('aiassistant.config.apiKey') }}</span>
                <AInput
                  v-model="configForm.ai_assistant_api_key"
                  type="password"
                  autocomplete="new-password"
                  :placeholder="$t('aiassistant.config.apiKeyPlaceholder')"
                />
              </div>
              <div class="cfg-field">
                <span class="cfg-label">{{ $t('aiassistant.config.model') }}</span>
                <AInput v-model="configForm.ai_assistant_model" :placeholder="$t('aiassistant.config.modelPlaceholder')" />
              </div>
            </section>

            <!-- 生成参数 -->
            <section class="cfg-card">
              <h3 class="cfg-card__title">{{ $t('aiassistant.config.genTitle') }}</h3>
              <div class="cfg-grid cfg-grid--3">
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.maxTokens') }} <em>tokens</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_max_tokens" :min="64" :max="128000" hide-button />
                </div>
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.temperature') }} <em>0–2</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_temperature" :min="0" :max="2" :step="0.1" hide-button />
                </div>
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.timeout') }} <em>ms</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_timeout_ms" :min="1000" :max="600000" :step="1000" hide-button />
                </div>
              </div>
              <p class="cfg-hint">
                {{ $t('aiassistant.config.genHint') }}
              </p>
            </section>

            <!-- 会话与限流 -->
            <section class="cfg-card">
              <h3 class="cfg-card__title">{{ $t('aiassistant.config.sessionTitle') }}</h3>
              <div class="cfg-grid cfg-grid--2">
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.historyLimit') }} <em>{{ $t('aiassistant.config.unitItems') }}</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_history_limit" :min="2" :max="200" hide-button />
                </div>
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.rateLimit') }} <em>{{ $t('aiassistant.config.unitPerMin') }}</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_rate_limit_per_min" :min="0" :max="1000" hide-button />
                </div>
                <div class="cfg-cell">
                  <span class="cfg-label">{{ $t('aiassistant.config.agentRateLimit') }} <em>{{ $t('aiassistant.config.unitPerMin') }}</em></span>
                  <AInputNumber v-model="configForm.ai_assistant_agent_rate_limit_per_min" :min="0" :max="3000" hide-button />
                </div>
              </div>
              <p class="cfg-hint">
                {{ $t('aiassistant.config.sessionHint') }}
              </p>
            </section>

            <!-- 系统提示词 -->
            <section class="cfg-card">
              <h3 class="cfg-card__title">{{ $t('aiassistant.config.sysPromptTitle') }}</h3>
              <ATextarea
                v-model="configForm.ai_assistant_system_prompt"
                :auto-size="{ minRows: 3, maxRows: 8 }"
                :placeholder="$t('aiassistant.config.sysPromptPlaceholder')"
              />
              <p class="cfg-hint">{{ $t('aiassistant.config.sysPromptHint') }}</p>
            </section>

            <!-- 连通性结果 -->
            <div
              v-if="testResult"
              class="cfg-result"
              :class="testResult.ok ? 'cfg-result--ok' : 'cfg-result--fail'"
            >
              <span class="cfg-result__icon">
                <IconCheckCircleFill v-if="testResult.ok" />
                <IconCloseCircleFill v-else />
              </span>
              <div class="cfg-result__text">
                <p class="cfg-result__title">
                  {{ testResult.ok ? $t('aiassistant.config.testOk') : $t('aiassistant.config.testFail') }}
                  <template v-if="testResult.ok">· {{ testResult.model }} · {{ testResult.latency_ms }}ms</template>
                </p>
                <p class="cfg-result__body">{{ testResult.ok ? testResult.reply : testResult.error }}</p>
              </div>
            </div>

            <p class="cfg-note">{{ $t('aiassistant.config.testNote') }}</p>
          </div>
        </ASpin>
        <!-- 固定操作栏：不随表单滚动 -->
        <div class="cfg-bar">
          <span class="cfg-bar__hint">{{ $t('aiassistant.config.barHint') }}</span>
          <div class="cfg-bar__actions">
            <AButton :loading="testing" @click="testConnection">{{ $t('aiassistant.config.testConn') }}</AButton>
            <AButton type="primary" :loading="configSaving" @click="saveConfig">
              <template #icon><IconCheck /></template>
              {{ $t('aiassistant.config.save') }}
            </AButton>
          </div>
        </div>
      </div>

      <!-- 对话视图 -->
      <template v-if="activeView === 'chat'">
        <!-- 消息列表 -->
        <div ref="listEl" class="ai-list">
          <div v-if="visibleMessages.length === 0" class="ai-empty">
            <span class="ai-empty__mark"><IconRobot /></span>
            <template v-if="assistantDisabled">
              <p class="ai-empty__title">{{ $t('aiassistant.chat.disabledTitle') }}</p>
              <p class="ai-empty__desc">{{ $t('aiassistant.chat.disabledDesc') }}</p>
              <button v-if="canConfig" type="button" class="ai-empty__btn" @click="activeView = 'config'">{{ $t('aiassistant.chat.goConfig') }}</button>
            </template>
            <template v-else>
              <p class="ai-empty__title">{{ $t('aiassistant.chat.emptyTitle') }}</p>
              <p class="ai-empty__desc">
                {{ $t('aiassistant.chat.emptyDesc') }}
              </p>
              <div class="ai-empty__asks">
                <button v-for="q in QUICK_ASKS" :key="q" type="button" class="ai-ask" @click="quickAsk(q)">
                  {{ q }}
                </button>
              </div>
            </template>
          </div>

          <div v-for="msg in visibleMessages" :key="msg.id" class="ai-row" :class="`ai-row--${msg.role}`">
            <span v-if="msg.role === 'assistant'" class="ai-row__avatar"><IconRobot /></span>
            <div class="ai-row__body">
              <div v-if="msg.role === 'user' && msg.skills?.length" class="ai-row__skills">
                <span v-for="s in msg.skills" :key="s" class="ai-chip">{{ skillLabel(s) }}</span>
              </div>
              <!-- 思考过程：推理型模型正文前会持续输出 reasoning -->
              <div
                v-if="msg.role === 'assistant' && msg.thinking"
                class="ai-think"
                :class="{ 'ai-think--live': msg.id === thinkingLiveId }"
              >
                <button type="button" class="ai-think__head" @click="toggleThink(msg)">
                  <i class="ai-think__dot" />
                  <span class="ai-think__label">{{ msg.id === thinkingLiveId ? $t('aiassistant.chat.thinking') : $t('aiassistant.chat.thinkLabel') }}</span>
                  <span class="ai-think__meta">{{ $t('aiassistant.chat.charCount', { count: msg.thinking.length.toLocaleString() }) }}</span>
                  <span class="ai-think__chev">{{ isThinkOpen(msg) ? $t('layout.filter.collapse') : $t('layout.filter.expand') }}</span>
                </button>
                <div
                  v-if="isThinkOpen(msg)"
                  :ref="(el) => { if (msg.id === thinkingLiveId) setThinkEl(el) }"
                  class="ai-think__body"
                >{{ msg.thinking }}</div>
              </div>

              <template v-for="(part, idx) in msg.parts" :key="idx">
                <!-- 正文：助手走 markdown；用户消息按纯文本插值（不过 marked，避免 <p> 默认外边距
                     把单行气泡撑高，也避免用户输入的 * / # 被当成语法） -->
                <template v-if="part.type === 'text' && part.content">
                  <div v-if="msg.role === 'user'" class="ai-bubble">{{ part.content }}</div>
                  <div v-else class="ai-bubble md-body" v-html="renderMarkdown(part.content)" />
                </template>
                <!-- 代码：专用通道渲染，不经 markdown（防反引号拆碎源码） -->
                <div v-else-if="part.type === 'code'" class="ai-code">
                  <div class="ai-code__head">
                    <span class="ai-code__lang">{{ part.lang === 'formula' ? $t('aiassistant.chat.codeFormula') : (part.lang || $t('aiassistant.chat.codeDefault')) }}</span>
                    <button type="button" class="ai-code__btn" @click="toggleExpand(`${msg.id}:${idx}`)">
                      {{ partCollapsed(msg, idx) ? $t('layout.filter.expand') : $t('layout.filter.collapse') }}
                    </button>
                    <button type="button" class="ai-code__icon" :title="$t('jsplugin.gen.download')" @click="downloadCode(part)">
                      <IconDownload />
                    </button>
                    <button type="button" class="ai-code__icon" :title="$t('jsplugin.gen.copy')" @click="copyText(part.content)">
                      <IconCopy />
                    </button>
                  </div>
                  <pre v-show="!partCollapsed(msg, idx)" class="ai-code__pre"><code :class="part.lang === 'formula' ? '' : 'hljs'" v-html="highlightedCode(part)"></code></pre>
                  <!-- 被 max_tokens 截断 / 分段输出未完：明确告知 + 一键续写（自动续写超限时出现） -->
                  <div v-if="part.truncated || part.pendingMore" class="ai-trunc">
                    <span class="ai-trunc__text">
                      {{ part.truncated ? $t('aiassistant.chat.truncText') : $t('aiassistant.chat.truncPending') }}
                    </span>
                    <button type="button" class="ai-trunc__btn" :disabled="streaming" @click="onContinueCode(part)">
                      {{ streaming ? $t('aiassistant.chat.continuing') : $t('aiassistant.chat.continueRest') }}
                    </button>
                  </div>
                  <!-- 校验报告 -->
                  <div v-if="part.report" class="ai-report" :class="part.report.ok ? 'ai-report--ok' : 'ai-report--fail'">
                    <div class="ai-report__title">
                      {{ part.report.ok ? $t('aiassistant.chat.reportOk') : $t('aiassistant.chat.reportFail') }}
                      <span v-if="part.report.skill === 'billing_formula'" class="ai-report__sub">{{ $t('aiassistant.chat.reportSubFormula') }}</span>
                      <span v-else class="ai-report__sub">{{ $t('aiassistant.chat.reportSubPlugin') }}</span>
                    </div>
                    <div v-if="part.report.error" class="ai-report__error">{{ part.report.error }}</div>
                    <!-- 公式：烟测试算表 -->
                    <table v-if="part.report.preview?.length" class="ai-report__table">
                      <thead>
                        <tr><th>{{ $t('aiassistant.chat.previewVector') }}</th><th>{{ $t('aiassistant.chat.previewFactor') }}</th></tr>
                      </thead>
                      <tbody>
                        <tr v-for="p in part.report.preview" :key="p.name">
                          <td>{{ p.name }}</td>
                          <td>{{ p.factor }}</td>
                        </tr>
                      </tbody>
                    </table>
                    <!-- 插件：检查项清单 -->
                    <ul v-if="part.report.checks?.length" class="ai-report__checks">
                      <li v-for="c in part.report.checks" :key="c.name + c.detail" :class="`ai-report__check--${c.status}`">
                        <b>{{ c.name }}</b> {{ c.detail }}
                      </li>
                    </ul>
                    <button
                      v-if="!streaming && !part.truncated && reportNeedsRepair(part.report)"
                      type="button"
                      class="ai-report__repair"
                      @click="onRepair(part.report!)"
                    >{{ $t('aiassistant.chat.repair') }}</button>
                  </div>
                </div>
              </template>

              <!-- 工具调用行（agent 模式）：模型经 write/append/edit/validate 工具读写代码，宿主执行 -->
              <div v-if="msg.role === 'assistant' && msg.toolCalls?.length" class="ai-tools">
                <span v-for="(tc, ti) in msg.toolCalls" :key="tc.id || ti" class="ai-toolcall">
                  <i class="ai-toolcall__dot" />
                  <b>{{ toolLabel(tc.name) }}</b>
                  <em v-if="tc.arguments.length">{{ $t('aiassistant.chat.argsChars', { count: tc.arguments.length.toLocaleString() }) }}</em>
                </span>
              </div>

              <!-- 等待首 token -->
              <div v-if="msg.id === typingMsgId && !msg.thinking" class="ai-typing"><i /><i /><i /></div>

              <div v-if="msg.error" class="ai-row__error">
                <IconCloseCircleFill />
                <span>{{ msg.error }}</span>
              </div>
              <div v-if="msg.usage?.total_tokens" class="ai-row__meta">
                <span>{{ msg.usage.model }}</span>
                <i class="ai-row__dot" />
                <span>{{ msg.usage.total_tokens }} tokens</span>
              </div>
            </div>
          </div>
        </div>

        <!-- 输入区：技能在左下，发送在右下 -->
        <div class="ai-input">
          <div class="ai-composer">
            <textarea
              ref="textareaEl"
              v-model="input"
              class="ai-composer__textarea"
              rows="1"
              :placeholder="$t('aiassistant.chat.inputPlaceholder')"
              :disabled="assistantDisabled && !canConfig"
              @input="autoGrow"
              @keydown.enter.exact.prevent="onSend"
            />
            <div class="ai-composer__bar">
              <div class="ai-composer__skills">
                <button
                  v-for="s in SKILL_OPTIONS"
                  :key="s.key"
                  type="button"
                  class="ai-skill"
                  :class="{ 'ai-skill--on': activeSkills.includes(s.key) }"
                  :disabled="streaming"
                  :aria-pressed="activeSkills.includes(s.key)"
                  :title="activeSkills.includes(s.key) ? $t('aiassistant.chat.skillOnTitle', { name: skillLabel(s.key) }) : $t('aiassistant.chat.skillOffTitle', { name: skillLabel(s.key) })"
                  @click="toggleSkill(s.key)"
                >
                  <IconCode class="ai-skill__icon" />
                  {{ skillLabel(s.key) }}
                </button>
              </div>
              <span class="ai-composer__hint">{{ $t('aiassistant.chat.hintEnter') }}</span>
              <button v-if="streaming" type="button" class="ai-send ai-send--stop" :title="$t('aiassistant.chat.stopTitle')" @click="stop">
                <i class="ai-send__stop" />
              </button>
              <button v-else type="button" class="ai-send" :disabled="!canSend" :title="$t('aiassistant.chat.sendTitle')" @click="onSend">
                <IconArrowUp />
              </button>
            </div>
          </div>
        </div>
      </template>

      <!-- 缩放手柄：四边 + 四角（桌面端） -->
      <template v-if="!isMobile">
        <div
          v-for="dir in RESIZE_DIRS"
          :key="dir"
          class="ai-win__rz"
          :class="`ai-win__rz--${dir}`"
          @pointerdown.prevent="onResizeStart($event, dir)"
          @pointermove="onResizeMove"
          @pointerup="onResizeEnd"
          @pointercancel="onResizeEnd"
        />
      </template>
    </div>
  </teleport>
</template>

<style scoped>
/* 浮动窗口：非模态，无遮罩，z-index 压过顶栏 */
.ai-win {
  position: fixed;
  z-index: 1100;
  display: flex;
  flex-direction: column;
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border);
  border-radius: 16px;
  box-shadow:
    0 18px 56px -12px rgba(15, 23, 42, 0.26),
    0 4px 14px rgba(15, 23, 42, 0.06);
  overflow: hidden;
  /* Arco 主题变量是 RGB 三元组，全局未覆盖（仍是 arcoblue）：
     这里把窗口内 Arco 控件（Switch/Radio/Button/Spin/Input focus）统一到品牌 teal，
     避免"teal 气泡 + 蓝色开关"的配色打架 */
  --primary-5: 20, 184, 166;
  --primary-6: 13, 148, 136;
  --primary-7: 15, 118, 110;
}
.ai-win--dragging {
  user-select: none;
  cursor: grabbing;
}
/* 缩放的指针可能移出手柄：只锁文本选择，光标交给手柄/系统 */
.ai-win--resizing {
  user-select: none;
}

/* 头部（拖动区） */
.ai-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px 10px 14px;
  border-bottom: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  flex-shrink: 0;
  cursor: grab;
  touch-action: none; /* pointer 拖动时阻止触摸滚动 */
  user-select: none;
}
.ai-head:active {
  cursor: grabbing;
}
.ai-head__left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.ai-head__mark {
  width: 30px;
  height: 30px;
  flex-shrink: 0;
  border-radius: 9px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 16px;
  color: #fff;
  background: var(--ta-primary-gradient);
  box-shadow: 0 2px 8px color-mix(in srgb, var(--ta-primary) 32%, transparent);
}
.ai-head__titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.ai-head__title {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.25;
  color: var(--ta-text-primary);
}
.ai-head__sub {
  font-size: 11px;
  line-height: 1.25;
  color: var(--ta-text-tertiary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ai-head__actions {
  display: flex;
  gap: 2px;
  cursor: default;
  flex-shrink: 0;
}
.ai-head__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--ta-text-tertiary);
  font-size: 15px;
  cursor: pointer;
  transition: background var(--ta-duration-fast) var(--ta-ease), color var(--ta-duration-fast) var(--ta-ease);
}
.ai-head__btn:hover {
  background: var(--ta-bg-secondary);
  color: var(--ta-text-primary);
}
.ai-head__btn--back {
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  color: var(--ta-text-secondary);
}
.ai-head__btn--back:hover {
  border-color: color-mix(in srgb, var(--ta-primary) 40%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 8%, transparent);
  color: var(--ta-primary);
}

/* 缩放手柄：四边细条 + 四角热区（z-index 压过内容，滚动条留 4px 内缩避开） */
.ai-win__rz {
  position: absolute;
  z-index: 6;
  touch-action: none;
}
.ai-win__rz--n,
.ai-win__rz--s {
  left: 14px;
  right: 14px;
  height: 4px;
  cursor: ns-resize;
}
.ai-win__rz--n {
  top: 0;
}
.ai-win__rz--s {
  bottom: 0;
}
.ai-win__rz--e,
.ai-win__rz--w {
  top: 14px;
  bottom: 14px;
  width: 4px;
  cursor: ew-resize;
}
.ai-win__rz--e {
  right: 0;
}
.ai-win__rz--w {
  left: 0;
}
.ai-win__rz--ne,
.ai-win__rz--nw,
.ai-win__rz--se,
.ai-win__rz--sw {
  width: 14px;
  height: 14px;
}
.ai-win__rz--ne {
  top: 0;
  right: 0;
  cursor: nesw-resize;
}
.ai-win__rz--nw {
  top: 0;
  left: 0;
  cursor: nwse-resize;
}
.ai-win__rz--se {
  right: 0;
  bottom: 0;
  cursor: nwse-resize;
}
.ai-win__rz--sw {
  left: 0;
  bottom: 0;
  cursor: nesw-resize;
}
/* 右下角保留经典抓角纹理（纯视觉，不拦事件） */
.ai-win__rz--se::after {
  content: '';
  position: absolute;
  right: 3px;
  bottom: 3px;
  width: 8px;
  height: 8px;
  background:
    linear-gradient(135deg, transparent 46%, var(--ta-border) 46%, var(--ta-border) 60%, transparent 60%) no-repeat,
    linear-gradient(135deg, transparent 72%, var(--ta-border) 72%, var(--ta-border) 86%, transparent 86%) no-repeat;
  background-size: 8px 8px, 8px 8px;
  pointer-events: none;
}

/* ── 设置视图 ─────────────────────────────────────────── */
.ai-config {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--ta-bg-page);
}
.ai-config__spin {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: color-mix(in srgb, var(--ta-text-tertiary) 40%, transparent) transparent;
}
.ai-config__spin::-webkit-scrollbar {
  width: 12px;
}
.ai-config__spin::-webkit-scrollbar-thumb {
  background: color-mix(in srgb, var(--ta-text-tertiary) 35%, transparent);
  background-clip: content-box;
  border: 4px solid transparent;
  border-radius: 999px;
}
.cfg {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.cfg-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.03);
}
.cfg-card__title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-primary);
}
.cfg-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.cfg-switch__title {
  margin: 0 0 3px;
  font-size: 13px;
  font-weight: 600;
  color: var(--ta-text-primary);
}
.cfg-switch__desc {
  margin: 0;
  font-size: 11.5px;
  color: var(--ta-text-tertiary);
}
.cfg-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.cfg-label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--ta-text-secondary);
}
.cfg-label em {
  font-style: normal;
  font-size: 11px;
  color: var(--ta-text-tertiary);
}
.cfg-hint {
  margin: 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--ta-text-tertiary);
}
.cfg-field :deep(.arco-input-wrapper),
.cfg-field :deep(.arco-textarea-wrapper) {
  width: 100%;
  border-radius: 8px;
}
.cfg-grid {
  display: grid;
  gap: 10px;
}
.cfg-grid--3 {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.cfg-grid--2 {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.cfg-cell {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}
.cfg-cell :deep(.arco-input-number) {
  width: 100%;
  border-radius: 8px;
}
.cfg-result {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid transparent;
  font-size: 12px;
  line-height: 1.6;
}
.cfg-result--ok {
  background: color-mix(in srgb, var(--ta-success) 8%, transparent);
  border-color: color-mix(in srgb, var(--ta-success) 22%, transparent);
}
.cfg-result--ok .cfg-result__icon {
  color: var(--ta-success);
}
.cfg-result--fail {
  background: color-mix(in srgb, var(--ta-danger) 7%, transparent);
  border-color: color-mix(in srgb, var(--ta-danger) 20%, transparent);
}
.cfg-result--fail .cfg-result__icon {
  color: var(--ta-danger);
}
.cfg-result__icon {
  flex-shrink: 0;
  font-size: 14px;
  line-height: 1.4;
}
.cfg-result__text {
  min-width: 0;
}
.cfg-result__title {
  margin: 0;
  font-weight: 600;
  color: var(--ta-text-primary);
}
.cfg-result__body {
  margin: 3px 0 0;
  font-size: 11.5px;
  color: var(--ta-text-secondary);
  word-break: break-word;
}
.cfg-note {
  margin: 0;
  padding: 0 2px;
  font-size: 11px;
  line-height: 1.7;
  color: var(--ta-text-tertiary);
}
.cfg-bar {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: var(--ta-bg-card);
  border-top: 1px solid var(--ta-border);
}
.cfg-bar__hint {
  font-size: 11px;
  color: var(--ta-text-tertiary);
}
.cfg-bar__actions {
  display: flex;
  gap: 8px;
}

/* ── 消息列表 ─────────────────────────────────────────── */
.ai-list {
  flex: 1;
  min-height: 0; /* flex 子项允许收缩滚动 */
  overflow-y: auto;
  padding: 18px 14px 20px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  background: var(--ta-bg-page);
  scrollbar-width: thin;
  scrollbar-color: color-mix(in srgb, var(--ta-text-tertiary) 40%, transparent) transparent;
}
.ai-list::-webkit-scrollbar {
  width: 12px;
}
.ai-list::-webkit-scrollbar-thumb {
  background: color-mix(in srgb, var(--ta-text-tertiary) 35%, transparent);
  background-clip: content-box;
  border: 4px solid transparent;
  border-radius: 999px;
}
.ai-list::-webkit-scrollbar-thumb:hover {
  background: color-mix(in srgb, var(--ta-text-tertiary) 55%, transparent);
  background-clip: content-box;
}

/* 空态 */
.ai-empty {
  margin: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  max-width: 320px;
  padding: 8px 4px 20px;
}
.ai-empty__mark {
  width: 52px;
  height: 52px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 16px;
  margin-bottom: 14px;
  font-size: 24px;
  color: var(--ta-primary);
  background: color-mix(in srgb, var(--ta-primary) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--ta-primary) 18%, transparent);
}
.ai-empty__title {
  margin: 0 0 6px;
  font-size: 15px;
  font-weight: 600;
  color: var(--ta-text-primary);
}
.ai-empty__desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.75;
  color: var(--ta-text-tertiary);
}
.ai-empty__btn {
  margin-top: 14px;
  padding: 6px 16px;
  font-size: 12.5px;
  border-radius: 8px;
  border: 1px solid color-mix(in srgb, var(--ta-primary) 45%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 8%, transparent);
  color: var(--ta-primary);
  cursor: pointer;
  transition: background var(--ta-duration-fast) var(--ta-ease);
}
.ai-empty__btn:hover {
  background: color-mix(in srgb, var(--ta-primary) 14%, transparent);
}
.ai-empty__asks {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
  margin-top: 16px;
}
.ai-ask {
  text-align: left;
  padding: 9px 12px;
  font-size: 12.5px;
  line-height: 1.5;
  border-radius: 10px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  color: var(--ta-text-secondary);
  cursor: pointer;
  transition: all var(--ta-duration-fast) var(--ta-ease);
}
.ai-ask:hover {
  border-color: color-mix(in srgb, var(--ta-primary) 45%, transparent);
  color: var(--ta-primary);
  box-shadow: 0 2px 10px rgba(15, 23, 42, 0.06);
  transform: translateY(-1px);
}

/* 消息行 */
.ai-row {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  animation: aiRowIn var(--ta-duration-normal) var(--ta-ease) both;
}
.ai-row--user {
  justify-content: flex-end;
}
.ai-row__avatar {
  flex-shrink: 0;
  width: 26px;
  height: 26px;
  margin-top: 2px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 14px;
  color: #fff;
  background: var(--ta-primary-gradient);
  box-shadow: 0 2px 6px color-mix(in srgb, var(--ta-primary) 28%, transparent);
}
.ai-row__body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  max-width: calc(100% - 35px);
}
.ai-row--assistant .ai-row__body {
  flex: 1;
}
.ai-row--user .ai-row__body {
  align-items: flex-end;
  max-width: 80%;
}
.ai-row__skills {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 5px;
}

/* 气泡 */
.ai-bubble {
  padding: 9px 13px;
  border-radius: 14px;
  font-size: 13px;
  line-height: 1.72;
  word-break: break-word;
  overflow-wrap: anywhere;
}
.ai-row--user .ai-bubble {
  border-bottom-right-radius: 5px;
  /* 比 --ta-primary-gradient 更深一档：白字在渐变起点的对比度约 3.9:1（起点 2.4:1 太浅） */
  background: linear-gradient(135deg, var(--ta-primary), var(--ta-primary-hover));
  color: #fff;
  white-space: pre-wrap;
  box-shadow: 0 4px 12px -4px color-mix(in srgb, var(--ta-primary) 48%, transparent);
}
.ai-row--assistant .ai-bubble {
  border-top-left-radius: 5px;
  background: var(--ta-bg-card);
  border: 1px solid var(--ta-border);
  color: var(--ta-text-primary);
  box-shadow: 0 1px 2px rgba(15, 23, 42, 0.04);
}

/* markdown 排版 */
.md-body :deep(p) {
  margin: 0 0 9px;
}
.md-body :deep(p:last-child) {
  margin-bottom: 0;
}
.md-body :deep(strong) {
  font-weight: 600;
  color: var(--ta-text-primary);
}
.md-body :deep(h1),
.md-body :deep(h2),
.md-body :deep(h3),
.md-body :deep(h4) {
  margin: 14px 0 8px;
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.5;
  color: var(--ta-text-primary);
}
.md-body :deep(h1:first-child),
.md-body :deep(h2:first-child),
.md-body :deep(h3:first-child),
.md-body :deep(h4:first-child) {
  margin-top: 0;
}
.md-body :deep(ul),
.md-body :deep(ol) {
  margin: 0 0 9px;
  padding-left: 20px;
}
.md-body :deep(li) {
  margin: 3px 0;
}
.md-body :deep(li)::marker {
  color: var(--ta-text-tertiary);
}
.md-body :deep(blockquote) {
  margin: 0 0 9px;
  padding: 6px 12px;
  border-left: 3px solid color-mix(in srgb, var(--ta-primary) 40%, transparent);
  border-radius: 0 8px 8px 0;
  background: color-mix(in srgb, var(--ta-primary) 6%, transparent);
  color: var(--ta-text-secondary);
}
.md-body :deep(a) {
  color: var(--ta-primary);
  text-decoration: underline;
  text-underline-offset: 2px;
}
.md-body :deep(hr) {
  margin: 12px 0;
  border: none;
  border-top: 1px solid var(--ta-border);
}
.md-body :deep(code) {
  padding: 1px 5px;
  border-radius: 5px;
  font-size: 12px;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  background: var(--ta-bg-secondary);
}
.md-body :deep(pre) {
  margin: 0 0 9px;
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-secondary);
  overflow-x: auto;
  font-size: 12px;
  line-height: 1.65;
}
.md-body :deep(pre code) {
  padding: 0;
  background: none;
}
.md-body :deep(table) {
  width: 100%;
  margin: 0 0 9px;
  border-collapse: collapse;
  font-size: 12px;
}
.md-body :deep(th),
.md-body :deep(td) {
  padding: 5px 8px;
  border: 1px solid var(--ta-border);
  text-align: left;
}
.md-body :deep(th) {
  background: var(--ta-bg-secondary);
  font-weight: 600;
}

/* 打字指示器 */
/* 截断提示条 */
.ai-trunc {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-top: 1px solid var(--ta-border);
  background: color-mix(in srgb, rgb(var(--orange-5)) 7%, transparent);
  font-size: 12px;
  color: var(--ta-text-secondary);
}
.ai-trunc__text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-trunc__btn {
  flex-shrink: 0;
  padding: 3px 10px;
  border: none;
  border-radius: 6px;
  background: linear-gradient(135deg, rgb(var(--orange-5)), rgb(var(--orange-6)));
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.ai-trunc__btn:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

/* 思考过程（reasoning）折叠块 */
.ai-think {
  border: 1px solid var(--ta-border);
  border-radius: 10px;
  background: var(--ta-bg-secondary);
  overflow: hidden;
}
.ai-think--live {
  border-color: color-mix(in srgb, var(--ta-primary) 32%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 5%, var(--ta-bg-card));
}
.ai-think__head {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  padding: 6px 10px;
  border: none;
  background: transparent;
  cursor: pointer;
  text-align: left;
}
.ai-think__dot {
  width: 6px;
  height: 6px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--ta-text-tertiary, #94a3b8);
}
.ai-think--live .ai-think__dot {
  background: var(--ta-primary);
  animation: aiThinkPulse 1.4s infinite ease-in-out;
}
@keyframes aiThinkPulse {
  0%, 100% { opacity: 0.3; transform: scale(0.85); }
  50% { opacity: 1; transform: scale(1.15); }
}
.ai-think__label {
  font-size: 12px;
  font-weight: 500;
  color: var(--ta-text-secondary);
}
.ai-think--live .ai-think__label {
  color: var(--ta-primary);
}
.ai-think__meta {
  margin-left: auto;
  font-size: 11px;
  color: var(--ta-text-tertiary, var(--ta-text-tertiary));
  font-variant-numeric: tabular-nums;
}
.ai-think__chev {
  font-size: 11px;
  color: var(--ta-text-tertiary, var(--ta-text-tertiary));
}
.ai-think__head:hover .ai-think__chev {
  color: var(--ta-primary);
}
.ai-think__body {
  max-height: 180px;
  overflow-y: auto;
  padding: 0 12px 9px 23px;
  font-size: 12px;
  line-height: 1.75;
  color: var(--ta-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
  scrollbar-width: thin;
}


/* 工具调用行（agent 模式） */
.ai-tools {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.ai-toolcall {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border: 1px solid color-mix(in srgb, var(--ta-primary) 22%, transparent);
  border-radius: 999px;
  background: color-mix(in srgb, var(--ta-primary) 4%, var(--ta-bg-card));
  font-size: 11px;
  color: var(--ta-text-secondary);
}
.ai-toolcall__dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--ta-primary);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--ta-primary) 15%, transparent);
}
.ai-toolcall b {
  font-weight: 500;
  color: var(--ta-text-primary);
}
.ai-toolcall em {
  font-style: normal;
  color: var(--ta-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.ai-typing {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: fit-content;
  padding: 12px 14px;
  border-radius: 14px;
  border-top-left-radius: 5px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
}
.ai-typing i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ta-text-weakest, #cbd5e1);
  animation: aiDot 1.2s infinite ease-in-out;
}
.ai-typing i:nth-child(2) {
  animation-delay: 0.15s;
}
.ai-typing i:nth-child(3) {
  animation-delay: 0.3s;
}

/* 错误 / 用量 */
.ai-row__error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 7px 10px;
  border-radius: 9px;
  font-size: 12px;
  line-height: 1.6;
  word-break: break-word;
  color: var(--ta-danger);
  background: color-mix(in srgb, var(--ta-danger) 7%, transparent);
  border: 1px solid color-mix(in srgb, var(--ta-danger) 18%, transparent);
}
.ai-row__error svg {
  flex-shrink: 0;
  margin-top: 1px;
  font-size: 13px;
}
.ai-row__meta {
  display: flex;
  align-items: center;
  gap: 6px;
  padding-left: 2px;
  font-size: 11px;
  color: var(--ta-text-tertiary);
}
.ai-row__dot {
  width: 3px;
  height: 3px;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.6;
}

/* 技能 chip */
.ai-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border-radius: 6px;
  border: 1px solid color-mix(in srgb, var(--ta-primary) 30%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 8%, transparent);
  color: var(--ta-primary);
  font-size: 11px;
  line-height: 1.5;
}

/* 代码卡片：专用通道（不经 markdown） */
.ai-code {
  border: 1px solid var(--ta-border);
  border-radius: 12px;
  overflow: hidden;
  background: var(--ta-bg-card);
}
.ai-code__head {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 6px 8px 6px 12px;
  background: var(--ta-bg-secondary);
  border-bottom: 1px solid var(--ta-border);
}
.ai-code__lang {
  flex: 1;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ta-text-secondary);
}
.ai-code__btn {
  padding: 2px 7px;
  border: none;
  border-radius: 5px;
  background: transparent;
  font-size: 11.5px;
  color: var(--ta-text-tertiary);
  cursor: pointer;
}
.ai-code__btn:hover {
  background: var(--ta-bg-card);
  color: var(--ta-text-primary);
}
.ai-code__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border: none;
  border-radius: 5px;
  background: transparent;
  font-size: 13px;
  color: var(--ta-text-tertiary);
  cursor: pointer;
}
.ai-code__icon:hover {
  background: var(--ta-bg-card);
  color: var(--ta-primary);
}
.ai-code__pre {
  margin: 0;
  padding: 12px 14px;
  max-height: 420px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.65;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  color: var(--ta-text-primary);
  white-space: pre;
}

/* 校验报告 */
.ai-report {
  padding: 10px 12px;
  border-top: 1px solid var(--ta-border);
  font-size: 12px;
}
.ai-report__title {
  margin-bottom: 6px;
  font-weight: 600;
}
.ai-report--ok .ai-report__title {
  color: var(--ta-success);
}
.ai-report--fail .ai-report__title {
  color: var(--ta-danger);
}
.ai-report__sub {
  font-weight: 400;
  font-size: 11px;
  color: var(--ta-text-tertiary);
}
.ai-report__error {
  margin-bottom: 6px;
  padding: 6px 10px;
  border-radius: 6px;
  word-break: break-all;
  color: var(--ta-danger);
  background: color-mix(in srgb, var(--ta-danger) 8%, transparent);
}
.ai-report__table {
  width: 100%;
  margin-top: 4px;
  border-collapse: collapse;
}
.ai-report__table th,
.ai-report__table td {
  padding: 4px 8px;
  border-bottom: 1px solid var(--ta-border);
  text-align: left;
  font-size: 12px;
}
.ai-report__checks {
  list-style: none;
  margin: 4px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.ai-report__checks li {
  padding: 4px 8px;
  border-radius: 6px;
  background: var(--ta-bg-secondary);
}
.ai-report__check--fail {
  color: var(--ta-danger);
}
.ai-report__check--warn {
  color: var(--ta-warning);
}
.ai-report__check--pass b::before {
  content: '✓ ';
  color: var(--ta-success);
}
.ai-report__check--warn b::before {
  content: '△ ';
}
.ai-report__check--fail b::before {
  content: '✗ ';
}
.ai-report__repair {
  margin-top: 8px;
  padding: 5px 12px;
  font-size: 12px;
  border-radius: 7px;
  border: 1px solid color-mix(in srgb, var(--ta-primary) 45%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 8%, transparent);
  color: var(--ta-primary);
  cursor: pointer;
}
.ai-report__repair:hover {
  background: color-mix(in srgb, var(--ta-primary) 14%, transparent);
}

/* ── 输入区：技能在左下，发送在右下 ─────────────────────── */
.ai-input {
  flex-shrink: 0;
  padding: 8px 12px 10px;
  background: var(--ta-bg-card);
  border-top: 1px solid var(--ta-border);
}
.ai-composer {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px 7px 6px 11px;
  border-radius: 16px;
  border: 1px solid var(--ta-border);
  background: var(--ta-bg-card);
  transition: border-color var(--ta-duration-fast) var(--ta-ease), box-shadow var(--ta-duration-fast) var(--ta-ease);
}
.ai-composer:focus-within {
  border-color: color-mix(in srgb, var(--ta-primary) 52%, transparent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--ta-primary) 11%, transparent);
}
.ai-composer__textarea {
  width: 100%;
  min-height: 34px;
  max-height: 132px;
  padding: 5px 2px 1px;
  border: none;
  outline: none;
  resize: none;
  background: transparent;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.6;
  color: var(--ta-text-primary);
  scrollbar-width: thin;
}
.ai-composer__textarea::placeholder {
  color: var(--ta-text-tertiary);
}
.ai-composer__textarea:disabled {
  color: var(--ta-text-tertiary);
  cursor: not-allowed;
}
/* 底栏：左技能 / 中提示 / 右发送 */
.ai-composer__bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  padding: 1px 0 0;
}
.ai-composer__skills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.ai-skill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 9px;
  border-radius: 999px;
  border: 1px solid var(--ta-border);
  background: transparent;
  color: var(--ta-text-tertiary);
  font-size: 11.5px;
  line-height: 1;
  cursor: pointer;
  transition: background var(--ta-duration-fast) var(--ta-ease),
    border-color var(--ta-duration-fast) var(--ta-ease), color var(--ta-duration-fast) var(--ta-ease);
}
.ai-skill__icon {
  font-size: 12px;
}
.ai-skill:hover:not(:disabled) {
  border-color: color-mix(in srgb, var(--ta-primary) 40%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 6%, transparent);
  color: var(--ta-primary);
}
.ai-skill:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
.ai-skill--on {
  border-color: color-mix(in srgb, var(--ta-primary) 45%, transparent);
  background: color-mix(in srgb, var(--ta-primary) 10%, transparent);
  color: var(--ta-primary);
  font-weight: 500;
}
.ai-composer__hint {
  margin-left: auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 10.5px;
  color: var(--ta-text-tertiary);
  opacity: 0.85;
}
.ai-send {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  border: none;
  border-radius: 50%;
  font-size: 16px;
  color: #fff;
  cursor: pointer;
  background: var(--ta-primary-gradient);
  box-shadow: 0 3px 8px -3px color-mix(in srgb, var(--ta-primary) 55%, transparent);
  transition: transform var(--ta-duration-fast) var(--ta-ease), box-shadow var(--ta-duration-fast) var(--ta-ease),
    background var(--ta-duration-fast) var(--ta-ease);
}
.ai-send:hover:not(:disabled) {
  transform: translateY(-1px);
  box-shadow: 0 6px 14px -4px color-mix(in srgb, var(--ta-primary) 58%, transparent);
}
.ai-send:active:not(:disabled) {
  transform: translateY(0) scale(0.96);
}
.ai-send:disabled {
  background: color-mix(in srgb, var(--ta-text-tertiary) 14%, transparent);
  color: color-mix(in srgb, var(--ta-text-tertiary) 62%, transparent);
  box-shadow: none;
  cursor: not-allowed;
}
.ai-send--stop {
  background: var(--ta-danger);
  box-shadow: 0 3px 8px -3px color-mix(in srgb, var(--ta-danger) 50%, transparent);
}
.ai-send--stop:hover:not(:disabled) {
  box-shadow: 0 6px 14px -4px color-mix(in srgb, var(--ta-danger) 55%, transparent);
}
.ai-send__stop {
  width: 9px;
  height: 9px;
  border-radius: 2px;
  background: var(--ta-bg-card);
}

@keyframes aiRowIn {
  from {
    opacity: 0;
    transform: translateY(6px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
@keyframes aiDot {
  0%,
  60%,
  100% {
    opacity: 0.35;
    transform: translateY(0);
  }
  30% {
    opacity: 1;
    transform: translateY(-3px);
  }
}
</style>
