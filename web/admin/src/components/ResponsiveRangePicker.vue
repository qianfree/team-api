<script setup lang="ts">
import { computed, ref, useAttrs, useSlots, watch } from 'vue'
import type { ShortcutType } from '@arco-design/web-vue'
import { IconCalendar, IconCloseCircleFill, IconDown, IconSwap } from '@arco-design/web-vue/es/icon'
import { useIsMobile } from '@/composables/useIsMobile'
import { tr } from '@/i18n'

defineOptions({ inheritAttrs: false })

type PickerValue = string | Date | number

const props = withDefaults(
  defineProps<{
    modelValue?: PickerValue[] | null
    showTime?: boolean
    format?: string
    valueFormat?: string
    shortcuts?: ShortcutType[]
    shortcutsPosition?: 'left' | 'bottom' | 'right'
    allowClear?: boolean
    placeholder?: [string, string]
    size?: 'mini' | 'small' | 'medium' | 'large'
    disabled?: boolean
    /** 移动端未传 shortcuts 时是否显示默认快捷选项（如今天/昨天/近7天），有效期类未来日期场景可设为 true 关闭 */
    disableDefaultShortcuts?: boolean
    breakpoint?: number
  }>(),
  {
    modelValue: undefined,
    showTime: false,
    format: undefined,
    valueFormat: undefined,
    shortcuts: undefined,
    shortcutsPosition: 'bottom',
    allowClear: true,
    placeholder: undefined,
    size: 'medium',
    disabled: false,
    disableDefaultShortcuts: false,
    breakpoint: 768,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: any]
  change: [value: any, date?: any, dateString?: any]
  clear: []
  ok: [value: any, date?: any, dateString?: any]
  'select-shortcut': [shortcut: ShortcutType]
}>()

const attrs = useAttrs()
const slots = useSlots()
const isMobile = useIsMobile(props.breakpoint)

// ---------- 日期解析与格式化（纯本地时区，无第三方依赖） ----------
function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

const outputFormat = computed(() => {
  return props.valueFormat || props.format || (props.showTime ? 'YYYY-MM-DD HH:mm:ss' : 'YYYY-MM-DD')
})

function parseToDate(val: PickerValue | undefined | null): Date | null {
  if (val == null || val === '') return null
  if (val instanceof Date) return Number.isNaN(val.getTime()) ? null : val
  if (typeof val === 'number') {
    const d = new Date(val)
    return Number.isNaN(d.getTime()) ? null : d
  }
  const s = String(val).trim()
  // YYYY-MM-DD（纯日期按本地 00:00:00 解析，避免 new Date('YYYY-MM-DD') 按 UTC 解析导致跨日）
  const mDate = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(s)
  if (mDate) {
    return new Date(Number(mDate[1]), Number(mDate[2]) - 1, Number(mDate[3]), 0, 0, 0)
  }
  // YYYY-MM-DD[ T]HH:mm(:ss)?
  const mDateTime = /^(\d{4})-(\d{1,2})-(\d{1,2})[ T](\d{1,2}):(\d{1,2})(?::(\d{1,2}))?/.exec(s)
  if (mDateTime) {
    return new Date(
      Number(mDateTime[1]),
      Number(mDateTime[2]) - 1,
      Number(mDateTime[3]),
      Number(mDateTime[4]),
      Number(mDateTime[5]),
      mDateTime[6] ? Number(mDateTime[6]) : 0,
    )
  }
  const fallback = new Date(s)
  return Number.isNaN(fallback.getTime()) ? null : fallback
}

function formatDate(d: Date, fmt: string): string {
  return fmt
    .replace('YYYY', String(d.getFullYear()))
    .replace('MM', pad2(d.getMonth() + 1))
    .replace('DD', pad2(d.getDate()))
    .replace('HH', pad2(d.getHours()))
    .replace('mm', pad2(d.getMinutes()))
    .replace('ss', pad2(d.getSeconds()))
}

function toNativeInput(val: PickerValue | undefined | null, showTime: boolean): string {
  const d = parseToDate(val)
  if (!d) return ''
  const datePart = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
  if (!showTime) return datePart
  return `${datePart}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

function fromNativeInput(inputVal: string, showTime: boolean, isEnd: boolean, origVal?: PickerValue): string {
  if (!inputVal) return ''
  // 若用户未改动该端值，保留原字符串（维持秒数及 useDateRange 的 defaultEnd 语义）
  if (origVal != null && typeof origVal === 'string' && toNativeInput(origVal, showTime) === inputVal) {
    return origVal
  }
  const d = parseToDate(inputVal)
  if (!d) return ''
  if (showTime) {
    d.setSeconds(isEnd ? 59 : 0, 0)
  }
  return formatDate(d, outputFormat.value)
}

function normalizePair(raw: unknown): [string, string] | null {
  if (!Array.isArray(raw) || raw.length < 2) return null
  const [a, b] = raw
  if (a == null || b == null || a === '' || b === '') return null
  const sa = typeof a === 'string' ? a : (() => { const d = parseToDate(a as PickerValue); return d ? formatDate(d, outputFormat.value) : '' })()
  const sb = typeof b === 'string' ? b : (() => { const d = parseToDate(b as PickerValue); return d ? formatDate(d, outputFormat.value) : '' })()
  if (!sa || !sb) return null
  return [sa, sb]
}

// ---------- 快捷项解析（优先复用传入 shortcuts，否则移动端提供常用预设） ----------
interface ResolvedShortcut {
  /** 稳定标识（默认快捷项才有）；逻辑判断用 key 而非 label，多语言下 label 会变 */
  key: string
  label: string
  raw: ShortcutType
  resolve: () => [string, string] | null
}

function buildOffsetDate(offsetDays: number, endOfDay: boolean): string {
  const d = new Date()
  d.setDate(d.getDate() - offsetDays)
  if (props.showTime) {
    if (endOfDay) d.setHours(23, 59, 59, 0)
    else d.setHours(0, 0, 0, 0)
  }
  return formatDate(d, outputFormat.value)
}

const resolvedShortcuts = computed<ResolvedShortcut[]>(() => {
  if (props.shortcuts && props.shortcuts.length > 0) {
    return props.shortcuts
      .map((s) => {
        const label = typeof s.label === 'function' ? '' : String(s.label ?? '')
        return {
          key: '',
          label,
          raw: s,
          resolve: () => {
            const val = typeof s.value === 'function' ? s.value() : s.value
            return normalizePair(val)
          },
        }
      })
      .filter((item) => item.label)
  }
  if (props.disableDefaultShortcuts) return []
  const presets = props.showTime
    ? [
        { key: 'today', label: tr('layout.range.today'), startOffset: 0, endOffset: 0 },
        { key: 'yesterday', label: tr('layout.range.yesterday'), startOffset: 1, endOffset: 1 },
        { key: 'last3days', label: tr('layout.range.last3days'), startOffset: 2, endOffset: 0 },
        { key: 'last7days', label: tr('layout.range.lastWeek'), startOffset: 6, endOffset: 0 },
      ]
    : [
        { key: 'today', label: tr('layout.range.today'), startOffset: 0, endOffset: 0 },
        { key: 'yesterday', label: tr('layout.range.yesterday'), startOffset: 1, endOffset: 1 },
        { key: 'last7days', label: tr('layout.range.last7days'), startOffset: 6, endOffset: 0 },
        { key: 'last30days', label: tr('layout.range.last30days'), startOffset: 29, endOffset: 0 },
      ]
  return presets.map((p) => {
    const getVal = () => [buildOffsetDate(p.startOffset, false), buildOffsetDate(p.endOffset, true)]
    return {
      key: p.key,
      label: p.label,
      raw: { label: p.label, value: getVal } as ShortcutType,
      resolve: () => normalizePair(getVal()),
    }
  })
})

const currentPair = computed<[string, string] | null>(() => normalizePair(props.modelValue))
const hasValue = computed(() => currentPair.value !== null)

function isSameRange(a: [string, string] | null, b: [string, string] | null): boolean {
  if (!a || !b) return false
  if (a[0] === b[0] && a[1] === b[1]) return true
  const a0 = toNativeInput(a[0], props.showTime)
  const a1 = toNativeInput(a[1], props.showTime)
  const b0 = toNativeInput(b[0], props.showTime)
  const b1 = toNativeInput(b[1], props.showTime)
  return Boolean(a0 && a1 && a0 === b0 && a1 === b1)
}

const activeShortcutLabel = computed(() => {
  const cur = currentPair.value
  if (!cur) return ''
  for (const item of resolvedShortcuts.value) {
    if (isSameRange(cur, item.resolve())) return item.label
  }
  return ''
})

// 命中快捷项的稳定标识：逻辑判断（窄屏紧凑展示等）用 key，多语言下 label 会翻译
const activeShortcutKey = computed(() => {
  const cur = currentPair.value
  if (!cur) return ''
  for (const item of resolvedShortcuts.value) {
    if (isSameRange(cur, item.resolve())) return item.key
  }
  return ''
})

// ---------- 移动端触发条文案（紧凑无截断） ----------
function formatCompactPart(d: Date, showYear: boolean): string {
  const dateStr = showYear
    ? `${String(d.getFullYear()).slice(-2)}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
    : `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
  if (!props.showTime) {
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
  }
  return `${dateStr} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}

const triggerText = computed(() => {
  const pair = currentPair.value
  if (!pair) return ''
  const d0 = parseToDate(pair[0])
  const d1 = parseToDate(pair[1])
  if (!d0 || !d1) return `${pair[0]} ~ ${pair[1]}`
  if (!props.showTime) {
    return `${formatCompactPart(d0, true)} ~ ${formatCompactPart(d1, true)}`
  }
  const nowYear = new Date().getFullYear()
  const showYear = d0.getFullYear() !== nowYear || d1.getFullYear() !== nowYear
  const sameDay =
    d0.getFullYear() === d1.getFullYear()
    && d0.getMonth() === d1.getMonth()
    && d0.getDate() === d1.getDate()
  const startTime = `${pad2(d0.getHours())}:${pad2(d0.getMinutes())}`
  const endTime = `${pad2(d1.getHours())}:${pad2(d1.getMinutes())}`
  // 已有「今天/昨天」快捷标签时仅展示起止时分，避免 390px 窄屏截断结束时间
  if (activeShortcutKey.value === 'today' || activeShortcutKey.value === 'yesterday') {
    return `${startTime} ~ ${endTime}`
  }
  if (sameDay) {
    if (activeShortcutLabel.value) {
      return `${startTime} ~ ${endTime}`
    }
    return `${formatCompactPart(d0, showYear)} ~ ${endTime}`
  }
  // 其余多日快捷选项（如近7天/近30天）在移动端省略 00:00 时分，展示清晰日期区间
  if (activeShortcutLabel.value) {
    return `${pad2(d0.getMonth() + 1)}-${pad2(d0.getDate())} ~ ${pad2(d1.getMonth() + 1)}-${pad2(d1.getDate())}`
  }
  return `${formatCompactPart(d0, showYear)} ~ ${formatCompactPart(d1, showYear)}`
})

const triggerPlaceholder = computed(() => {
  if (props.placeholder && props.placeholder.length === 2) {
    return `${props.placeholder[0]} ~ ${props.placeholder[1]}`
  }
  return props.showTime ? tr('layout.range.placeholderTime') : tr('layout.range.placeholderDate')
})

// ---------- 移动端底部抽屉状态 ----------
const drawerVisible = ref(false)
const draftStart = ref('')
const draftEnd = ref('')

function syncDraftFromModel() {
  const pair = currentPair.value
  draftStart.value = pair ? toNativeInput(pair[0], props.showTime) : ''
  draftEnd.value = pair ? toNativeInput(pair[1], props.showTime) : ''
}

function openDrawer() {
  if (props.disabled) return
  syncDraftFromModel()
  drawerVisible.value = true
}

function closeDrawer() {
  drawerVisible.value = false
}

// 切回桌面端时自动关闭抽屉，避免残留
watch(isMobile, (mobile) => {
  if (!mobile && drawerVisible.value) {
    drawerVisible.value = false
  }
})

const draftDates = computed(() => {
  const s = parseToDate(draftStart.value)
  const e = parseToDate(draftEnd.value)
  return { s, e }
})

const isRangeInverted = computed(() => {
  const { s, e } = draftDates.value
  if (!s || !e) return false
  return s.getTime() > e.getTime()
})

const isDraftIncomplete = computed(() => {
  return (Boolean(draftStart.value) && !draftEnd.value) || (!draftStart.value && Boolean(draftEnd.value))
})

const canConfirm = computed(() => {
  return Boolean(draftStart.value && draftEnd.value) && !isRangeInverted.value
})

function swapDraft() {
  const tmp = draftStart.value
  draftStart.value = draftEnd.value
  draftEnd.value = tmp
}

function setEndToNow() {
  const now = new Date()
  draftEnd.value = toNativeInput(now, props.showTime)
  if (!draftStart.value) {
    const start = new Date(now)
    start.setHours(0, 0, 0, 0)
    draftStart.value = toNativeInput(start, props.showTime)
  }
}

function commitValue(pair: [string, string] | undefined) {
  emit('update:modelValue', pair)
  emit('change', pair)
  if (pair) {
    emit('ok', pair)
  } else {
    emit('clear')
  }
}

function pickShortcut(item: ResolvedShortcut) {
  const pair = item.resolve()
  if (!pair) return
  emit('select-shortcut', item.raw)
  commitValue(pair)
  drawerVisible.value = false
}

function confirmDraft() {
  if (!canConfirm.value) return
  const orig = currentPair.value
  const s = fromNativeInput(draftStart.value, props.showTime, false, orig?.[0])
  const e = fromNativeInput(draftEnd.value, props.showTime, true, orig?.[1])
  if (!s || !e) return
  commitValue([s, e])
  drawerVisible.value = false
}

function handleClear() {
  if (props.disabled) return
  draftStart.value = ''
  draftEnd.value = ''
  commitValue(undefined)
  drawerVisible.value = false
}

// 桌面端事件透传
function onDesktopUpdate(val: any) {
  emit('update:modelValue', val)
}
function onDesktopChange(val: any, date: any, dateString: any) {
  emit('change', val, date, dateString)
}
function onDesktopOk(val: any, date: any, dateString: any) {
  emit('ok', val, date, dateString)
}
function onDesktopClear() {
  emit('clear')
}
function onDesktopShortcut(shortcut: ShortcutType) {
  emit('select-shortcut', shortcut)
}

// 移动端外层仅继承 class（忽略桌面端固定 width 的 inline style，确保自适应满宽）
const mobileClass = computed(() => attrs.class)
</script>

<template>
  <!-- 桌面端：完整透传 Arco RangePicker，行为与原组件完全一致（prefix 插槽透传给框内前缀标签） -->
  <ARangePicker
    v-if="!isMobile"
    v-bind="attrs"
    :model-value="modelValue as any"
    :show-time="showTime"
    :format="format"
    :value-format="valueFormat"
    :shortcuts="shortcuts"
    :shortcuts-position="shortcutsPosition"
    :allow-clear="allowClear"
    :placeholder="placeholder"
    :size="size"
    :disabled="disabled"
    @update:model-value="onDesktopUpdate"
    @change="onDesktopChange"
    @ok="onDesktopOk"
    @clear="onDesktopClear"
    @select-shortcut="onDesktopShortcut"
  >
    <template v-if="slots.prefix" #prefix>
      <slot name="prefix" />
    </template>
  </ARangePicker>

  <!-- 移动端：紧凑单行触发条 + 底部抽屉（快捷胶囊 + 系统原生选择器） -->
  <div v-else class="rrp-mobile-root" :class="mobileClass">
    <button
      type="button"
      class="rrp-trigger"
      :class="[
        `rrp-trigger--${size}`,
        { 'rrp-trigger--disabled': disabled, 'rrp-trigger--empty': !hasValue },
      ]"
      :disabled="disabled"
      @click="openDrawer"
    >
      <IconCalendar class="rrp-trigger__icon" />
      <span v-if="activeShortcutLabel" class="rrp-trigger__badge">{{ activeShortcutLabel }}</span>
      <span class="rrp-trigger__text">
        {{ hasValue ? triggerText : triggerPlaceholder }}
      </span>
      <span
        v-if="allowClear && hasValue && !disabled"
        class="rrp-trigger__clear"
        role="button"
        :aria-label="$t('layout.range.clearAria')"
        @click.stop="handleClear"
      >
        <IconCloseCircleFill />
      </span>
      <IconDown v-else class="rrp-trigger__arrow" />
    </button>

    <ADrawer
      :visible="drawerVisible"
      placement="bottom"
      height="auto"
      class="rrp-drawer"
      :title="showTime ? $t('layout.range.placeholderTime') : $t('layout.range.placeholderDate')"
      :mask-closable="true"
      @cancel="closeDrawer"
    >
      <div class="rrp-sheet">
        <!-- 快捷区间（一键选中并关闭） -->
        <div v-if="resolvedShortcuts.length > 0" class="rrp-section">
          <div class="rrp-section__label">{{ $t('layout.range.shortcuts') }}</div>
          <div class="rrp-shortcuts">
            <button
              v-for="item in resolvedShortcuts"
              :key="item.label"
              type="button"
              class="rrp-shortcut-btn"
              :class="{ 'rrp-shortcut-btn--active': activeShortcutLabel === item.label }"
              @click="pickShortcut(item)"
            >
              {{ item.label }}
            </button>
          </div>
        </div>

        <!-- 自定义起止（调用系统原生日期/时间选择器） -->
        <div class="rrp-section">
          <div class="rrp-section__header">
            <span class="rrp-section__label">{{ $t('layout.range.custom') }}</span>
            <button
              type="button"
              class="rrp-quick-link"
              @click="setEndToNow"
            >
              {{ showTime ? $t('layout.range.endNow') : $t('layout.range.endToday') }}
            </button>
          </div>

          <div class="rrp-field-group">
            <label class="rrp-field">
              <span class="rrp-field__label">{{ showTime ? $t('layout.range.startTime') : $t('layout.range.startDate') }}</span>
              <input
                v-model="draftStart"
                :type="showTime ? 'datetime-local' : 'date'"
                class="rrp-native-input"
              />
            </label>

            <label class="rrp-field">
              <span class="rrp-field__label">{{ showTime ? $t('layout.range.endTime') : $t('layout.range.endDate') }}</span>
              <input
                v-model="draftEnd"
                :type="showTime ? 'datetime-local' : 'date'"
                class="rrp-native-input"
              />
            </label>
          </div>

          <div v-if="isRangeInverted" class="rrp-error">
            <span>{{ $t('layout.range.invertError') }}</span>
            <button type="button" class="rrp-swap-btn" @click="swapDraft">
              <IconSwap /> {{ $t('layout.range.swap') }}
            </button>
          </div>
          <div v-else-if="isDraftIncomplete" class="rrp-hint">
            {{ showTime ? $t('layout.range.incompleteHintTime') : $t('layout.range.incompleteHintDate') }}
          </div>
        </div>
      </div>

      <template #footer>
        <div class="rrp-footer">
          <AButton
            v-if="allowClear && (hasValue || draftStart || draftEnd)"
            status="normal"
            @click="handleClear"
          >
            {{ $t('layout.filter.clear') }}
          </AButton>
          <div class="rrp-footer__right">
            <AButton @click="closeDrawer">{{ $t('layout.range.cancel') }}</AButton>
            <AButton type="primary" :disabled="!canConfirm" @click="confirmDraft">
              {{ $t('layout.range.confirm') }}
            </AButton>
          </div>
        </div>
      </template>
    </ADrawer>
  </div>
</template>

<style scoped>
.rrp-mobile-root {
  width: 100%;
  min-width: 0;
}

/* 触发条：与 Arco Input/Select 高度和圆角保持一致 */
.rrp-trigger {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 32px;
  padding: 0 10px;
  border-radius: var(--border-radius-small, 6px);
  border: 1px solid var(--ta-border, #e2e8f0);
  background: var(--color-fill-2, #f2f3f5);
  color: var(--ta-text-primary, #1e293b);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background-color 0.15s ease;
  box-sizing: border-box;
}

.rrp-trigger--mini {
  height: 24px;
  font-size: 12px;
  padding: 0 8px;
}

.rrp-trigger--small {
  height: 28px;
  font-size: 12px;
  padding: 0 8px;
}

.rrp-trigger--large {
  height: 36px;
  font-size: 14px;
}

.rrp-trigger:active:not(:disabled) {
  border-color: var(--ta-primary, #0d9488);
  background: var(--ta-bg-card, #ffffff);
}

.rrp-trigger--disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.rrp-trigger--empty .rrp-trigger__text {
  color: var(--ta-text-tertiary, #94a3b8);
}

.rrp-trigger__icon {
  flex-shrink: 0;
  font-size: 14px;
  color: var(--ta-text-tertiary, #94a3b8);
}

.rrp-trigger__badge {
  flex-shrink: 0;
  padding: 1px 6px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 500;
  line-height: 16px;
  color: var(--ta-primary, #0d9488);
  background: var(--ta-primary-light, #f0fdfa);
  border: 1px solid rgba(13, 148, 136, 0.22);
}

.rrp-trigger__text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.rrp-trigger__clear {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  margin-right: -4px;
  color: var(--ta-text-tertiary, #94a3b8);
  font-size: 14px;
}

.rrp-trigger__arrow {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--ta-text-tertiary, #94a3b8);
}

/* 抽屉内部布局 */
.rrp-sheet {
  display: flex;
  flex-direction: column;
  gap: 18px;
  padding: 2px 0 4px;
}

.rrp-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.rrp-section__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.rrp-section__label {
  font-size: 12px;
  font-weight: 600;
  color: var(--ta-text-secondary, #475569);
  letter-spacing: 0.02em;
}

.rrp-quick-link {
  border: none;
  background: transparent;
  padding: 2px 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--ta-primary, #0d9488);
  cursor: pointer;
}

.rrp-shortcuts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.rrp-shortcut-btn {
  height: 36px;
  padding: 0 8px;
  border-radius: 8px;
  border: 1px solid var(--ta-border, #e2e8f0);
  background: var(--ta-bg-secondary, #f1f5f9);
  color: var(--ta-text-primary, #1e293b);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  transition: all 0.15s ease;
}

.rrp-shortcut-btn:active {
  transform: scale(0.97);
}

.rrp-shortcut-btn--active {
  border-color: var(--ta-primary, #0d9488);
  background: var(--ta-primary-light, #f0fdfa);
  color: var(--ta-primary, #0d9488);
  font-weight: 600;
}

.rrp-field-group {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.rrp-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.rrp-field__label {
  font-size: 12px;
  color: var(--ta-text-tertiary, #94a3b8);
}

.rrp-native-input {
  width: 100%;
  height: 44px;
  padding: 0 12px;
  border-radius: 10px;
  border: 1px solid var(--ta-border, #e2e8f0);
  background: var(--ta-bg-card, #ffffff);
  color: var(--ta-text-primary, #1e293b);
  font-size: 15px;
  font-variant-numeric: tabular-nums;
  box-sizing: border-box;
  outline: none;
  color-scheme: light;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.rrp-native-input:focus {
  border-color: var(--ta-primary, #0d9488);
  box-shadow: 0 0 0 2px rgba(13, 148, 136, 0.16);
}

.rrp-error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 8px;
  background: rgba(239, 68, 68, 0.08);
  color: var(--ta-danger, #ef4444);
  font-size: 12px;
}

.rrp-swap-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 8px;
  border-radius: 6px;
  border: 1px solid rgba(239, 68, 68, 0.3);
  background: transparent;
  color: var(--ta-danger, #ef4444);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}

.rrp-hint {
  font-size: 12px;
  color: var(--ta-text-tertiary, #94a3b8);
}

/* 底部吸底操作栏 */
.rrp-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
}

.rrp-footer__right {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.rrp-footer :deep(.arco-btn) {
  height: 38px;
  padding: 0 18px;
  border-radius: 8px;
  font-size: 14px;
}
</style>

<style>
/* 底部抽屉：顶部圆角 + 自适应高度 + 安全区留白（teleport 到 body，需全局样式） */
.rrp-drawer .arco-drawer {
  border-radius: 16px 16px 0 0 !important;
  max-height: 85dvh;
  padding-bottom: env(safe-area-inset-bottom, 0px);
}

.rrp-drawer .arco-drawer-header {
  padding: 14px 16px;
  border-bottom: 1px solid var(--ta-border-light, #f1f5f9);
}

.rrp-drawer .arco-drawer-body {
  padding: 16px;
}

.rrp-drawer .arco-drawer-footer {
  padding: 12px 16px;
  border-top: 1px solid var(--ta-border-light, #f1f5f9);
}

/* 暗色模式下原生日期/时间输入控件图标自动跟随深色方案 */
body[data-theme='dark'] .rrp-native-input {
  color-scheme: dark;
  background: var(--ta-bg-secondary, #1e293b);
}

body[data-theme='dark'] .rrp-trigger {
  background: var(--color-fill-2, #1e293b);
  border-color: var(--ta-border, #334155);
}

/* 移动端位于 ASpace 内时让包裹项撑满整行，避免内容撑不开或被挤压 */
@media (max-width: 767px) {
  .arco-space-item:has(> .rrp-mobile-root) {
    width: 100%;
  }
}
</style>
