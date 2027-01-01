<script setup lang="ts">
import { computed, useAttrs } from 'vue'
import { IconCloseCircleFill } from '@arco-design/web-vue/es/icon'
import { useIsMobile } from '@/composables/useIsMobile'

defineOptions({ inheritAttrs: false })

type PickerValue = string | Date | number

const props = withDefaults(
  defineProps<{
    modelValue?: PickerValue | null
    showTime?: boolean
    format?: string
    valueFormat?: string
    allowClear?: boolean
    placeholder?: string
    size?: 'mini' | 'small' | 'medium' | 'large'
    disabled?: boolean
    breakpoint?: number
  }>(),
  {
    modelValue: undefined,
    showTime: false,
    format: undefined,
    valueFormat: undefined,
    allowClear: true,
    placeholder: undefined,
    size: 'medium',
    disabled: false,
    breakpoint: 768,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: any]
  change: [value: any, date?: any, dateString?: any]
  clear: []
}>()

const attrs = useAttrs()
const isMobile = useIsMobile(props.breakpoint)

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
  const mDate = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(s)
  if (mDate) {
    return new Date(Number(mDate[1]), Number(mDate[2]) - 1, Number(mDate[3]), 0, 0, 0)
  }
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

const nativeValue = computed(() => {
  const d = parseToDate(props.modelValue)
  if (!d) return ''
  const datePart = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`
  if (!props.showTime) return datePart
  return `${datePart}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`
})

function onNativeChange(e: Event) {
  const raw = (e.target as HTMLInputElement).value
  if (!raw) {
    emit('update:modelValue', '')
    emit('change', undefined)
    emit('clear')
    return
  }
  const d = parseToDate(raw)
  if (!d) return
  if (props.showTime) d.setSeconds(0, 0)
  const formatted = formatDate(d, outputFormat.value)
  emit('update:modelValue', formatted)
  emit('change', formatted)
}

function handleClear() {
  if (props.disabled) return
  emit('update:modelValue', '')
  emit('change', undefined)
  emit('clear')
}

function onDesktopUpdate(val: any) {
  emit('update:modelValue', val)
}
function onDesktopChange(val: any, date: any, dateString: any) {
  emit('change', val, date, dateString)
}
function onDesktopClear() {
  emit('clear')
}

const mobileClass = computed(() => attrs.class)
</script>

<template>
  <ADatePicker
    v-if="!isMobile"
    v-bind="attrs"
    :model-value="modelValue as any"
    :show-time="showTime"
    :format="format"
    :value-format="valueFormat"
    :allow-clear="allowClear"
    :placeholder="placeholder"
    :size="size"
    :disabled="disabled"
    @update:model-value="onDesktopUpdate"
    @change="onDesktopChange"
    @clear="onDesktopClear"
  />

  <div v-else class="rdp-mobile-root" :class="mobileClass">
    <input
      :value="nativeValue"
      :type="showTime ? 'datetime-local' : 'date'"
      :disabled="disabled"
      :placeholder="placeholder"
      class="rdp-native-input"
      :class="[`rdp-native-input--${size}`, { 'rdp-native-input--clearable': allowClear && nativeValue && !disabled }]"
      @change="onNativeChange"
    />
    <button
      v-if="allowClear && nativeValue && !disabled"
      type="button"
      class="rdp-clear-btn"
      :aria-label="$t('layout.filter.clear')"
      @click="handleClear"
    >
      <IconCloseCircleFill />
    </button>
  </div>
</template>

<style scoped>
.rdp-mobile-root {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
  min-width: 0;
}

.rdp-native-input {
  width: 100%;
  height: 36px;
  padding: 0 10px;
  border-radius: var(--border-radius-small, 6px);
  border: 1px solid var(--ta-border, #e2e8f0);
  background: var(--color-fill-2, #f2f3f5);
  color: var(--ta-text-primary, #1e293b);
  font-size: 14px;
  font-variant-numeric: tabular-nums;
  box-sizing: border-box;
  outline: none;
  color-scheme: light;
}

.rdp-native-input--mini {
  height: 28px;
  font-size: 12px;
}

.rdp-native-input--small {
  height: 32px;
  font-size: 13px;
}

.rdp-native-input--clearable {
  padding-right: 30px;
}

.rdp-native-input:focus {
  border-color: var(--ta-primary, #0d9488);
  background: var(--ta-bg-card, #ffffff);
}

.rdp-native-input:disabled {
  opacity: 0.55;
  cursor: not-allowed;
}

.rdp-clear-btn {
  position: absolute;
  right: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  border: none;
  background: transparent;
  color: var(--ta-text-tertiary, #94a3b8);
  font-size: 14px;
  cursor: pointer;
}
</style>

<style>
body[data-theme='dark'] .rdp-native-input {
  color-scheme: dark;
  background: var(--color-fill-2, #1e293b);
  border-color: var(--ta-border, #334155);
}

@media (max-width: 767px) {
  .arco-space-item:has(> .rdp-mobile-root) {
    width: 100%;
  }
}
</style>
