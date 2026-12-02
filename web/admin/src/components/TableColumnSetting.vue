<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  IconSettings,
  IconDragDotVertical,
  IconArrowUp,
  IconArrowDown,
  IconToLeft,
  IconToRight,
} from '@arco-design/web-vue/es/icon'
import type { ColumnSettingItem, TableColumnFixed, TableDensity } from '@/composables/useTableColumns'

const props = withDefaults(
  defineProps<{
    items: ColumnSettingItem[]
    size?: TableDensity
    resizable?: boolean
    customized?: boolean
    showDensity?: boolean
    showResizable?: boolean
    label?: string
    buttonType?: 'secondary' | 'outline' | 'text' | 'primary'
    buttonSize?: 'mini' | 'small' | 'medium' | 'large'
  }>(),
  {
    size: 'medium',
    resizable: false,
    customized: false,
    showDensity: true,
    showResizable: true,
    label: '表格设置',
    buttonType: 'secondary',
    buttonSize: 'medium',
  },
)

const emit = defineEmits<{
  'update:size': [size: TableDensity]
  'update:resizable': [val: boolean]
  'toggle-visible': [key: string, visible: boolean]
  'toggle-all': [visible: boolean]
  'toggle-fixed': [key: string, fixed: TableColumnFixed | undefined]
  reorder: [fromIndex: number, toIndex: number]
  reset: []
}>()

const densityOptions: Array<{ label: string; value: TableDensity }> = [
  { label: '紧凑', value: 'mini' },
  { label: '偏小', value: 'small' },
  { label: '默认', value: 'medium' },
  { label: '宽松', value: 'large' },
]

const unlockedItems = computed(() => props.items.filter((item) => !item.locked))
const allChecked = computed(
  () => unlockedItems.value.length > 0 && unlockedItems.value.every((item) => item.visible),
)
const indeterminate = computed(
  () => unlockedItems.value.some((item) => item.visible) && !allChecked.value,
)
const visibleCount = computed(() => props.items.filter((item) => item.visible).length)

// 原生 HTML5 拖拽状态
const draggingIndex = ref<number | null>(null)
const dragOverIndex = ref<number | null>(null)

function onDragStart(index: number, event: DragEvent) {
  if (props.items[index]?.locked) {
    event.preventDefault()
    return
  }
  draggingIndex.value = index
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(index))
  }
}

function onDragOver(index: number, event: DragEvent) {
  if (draggingIndex.value === null || props.items[index]?.locked) return
  event.preventDefault()
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move'
  }
  dragOverIndex.value = index
}

function onDrop(index: number, event: DragEvent) {
  event.preventDefault()
  const from = draggingIndex.value
  draggingIndex.value = null
  dragOverIndex.value = null
  if (from === null || from === index || props.items[index]?.locked) return
  emit('reorder', from, index)
}

function onDragEnd() {
  draggingIndex.value = null
  dragOverIndex.value = null
}

function moveUp(index: number) {
  if (index <= 0 || props.items[index]?.locked || props.items[index - 1]?.locked) return
  emit('reorder', index, index - 1)
}

function moveDown(index: number) {
  if (index >= props.items.length - 1 || props.items[index]?.locked || props.items[index + 1]?.locked) return
  emit('reorder', index, index + 1)
}
</script>

<template>
  <APopover trigger="click" position="br" :content-style="{ padding: '12px', width: '260px' }">
    <AButton
      :type="buttonType"
      :size="buttonSize"
      class="relative"
      :class="buttonType === 'text' ? '!text-[var(--color-text-2)] hover:!text-[var(--color-text-1)]' : ''"
    >
      <template #icon>
        <IconSettings />
      </template>
      <template v-if="label">{{ label }}</template>
      <span
        v-if="customized"
        class="absolute right-1 top-1 h-1.5 w-1.5 rounded-full bg-[rgb(var(--primary-6))]"
      />
    </AButton>

    <template #content>
      <div class="select-none space-y-3">
        <!-- 顶部标题与重置 -->
        <div class="flex items-center justify-between">
          <span class="text-sm font-medium text-[var(--color-text-1)]">表格设置</span>
          <ALink class="text-xs" @click="emit('reset')">重置</ALink>
        </div>

        <!-- 表格密度切换 -->
        <div v-if="showDensity" class="space-y-1.5">
          <div class="text-xs text-[var(--color-text-3)]">表格密度</div>
          <div class="grid grid-cols-4 gap-1 rounded bg-[var(--color-fill-2)] p-0.5">
            <button
              v-for="opt in densityOptions"
              :key="opt.value"
              type="button"
              class="rounded py-1 text-xs transition-colors"
              :class="
                size === opt.value
                  ? 'bg-[var(--color-bg-2)] font-medium text-[rgb(var(--primary-6))] shadow-xs'
                  : 'text-[var(--color-text-2)] hover:text-[var(--color-text-1)]'
              "
              @click="emit('update:size', opt.value)"
            >
              {{ opt.label }}
            </button>
          </div>
        </div>

        <!-- 允许调整列宽 -->
        <div v-if="showResizable" class="flex items-center justify-between">
          <span class="text-xs text-[var(--color-text-2)]">允许调整列宽</span>
          <ASwitch
            size="small"
            :model-value="resizable"
            @change="(val: any) => emit('update:resizable', Boolean(val))"
          />
        </div>

        <ADivider v-if="showDensity || showResizable" class="!my-2" />

        <!-- 列显示与排序 -->
        <div class="space-y-1.5">
          <div class="flex items-center justify-between">
            <ACheckbox
              :model-value="allChecked"
              :indeterminate="indeterminate"
              @change="(val: any) => emit('toggle-all', Boolean(val))"
            >
              <span class="text-xs text-[var(--color-text-2)]">列展示与排序</span>
            </ACheckbox>
            <span class="text-xs text-[var(--color-text-4)]">拖拽调序</span>
          </div>

          <div class="max-h-72 space-y-0.5 overflow-y-auto pr-0.5">
            <div
              v-for="(item, index) in items"
              :key="item.key"
              :draggable="!item.locked"
              class="group flex items-center gap-1.5 rounded px-1.5 py-1 text-xs transition-colors"
              :class="[
                item.locked
                  ? 'cursor-not-allowed opacity-60'
                  : 'cursor-grab hover:bg-[var(--color-fill-2)] active:cursor-grabbing',
                draggingIndex === index ? 'opacity-40' : '',
                dragOverIndex === index && draggingIndex !== index
                  ? 'border-t-2 border-[rgb(var(--primary-6))] bg-[var(--color-fill-1)]'
                  : '',
              ]"
              @dragstart="onDragStart(index, $event)"
              @dragover="onDragOver(index, $event)"
              @drop="onDrop(index, $event)"
              @dragend="onDragEnd"
            >
              <IconDragDotVertical
                class="flex-shrink-0 text-[var(--color-text-4)]"
                :class="{ 'opacity-30': item.locked }"
              />
              <ACheckbox
                class="min-w-0 flex-1"
                :model-value="item.visible"
                :disabled="item.locked || (item.visible && visibleCount <= 1)"
                @change="(val: any) => emit('toggle-visible', item.key, Boolean(val))"
              >
                <span class="block truncate text-xs text-[var(--color-text-1)]">{{ item.title }}</span>
              </ACheckbox>
              <div
                v-if="!item.locked"
                class="flex flex-shrink-0 items-center gap-0.5 transition-opacity"
                :class="item.fixed ? 'opacity-100' : 'opacity-0 group-hover:opacity-100'"
              >
                <button
                  type="button"
                  class="rounded p-0.5 transition-colors hover:bg-[var(--color-fill-3)]"
                  :class="
                    item.fixed === 'left'
                      ? 'text-[rgb(var(--primary-6))]'
                      : 'text-[var(--color-text-3)] hover:text-[var(--color-text-1)]'
                  "
                  :title="item.fixed === 'left' ? '取消左侧固定' : '固定到左侧'"
                  @click.stop="emit('toggle-fixed', item.key, item.fixed === 'left' ? undefined : 'left')"
                >
                  <IconToLeft class="text-[11px]" />
                </button>
                <button
                  type="button"
                  class="rounded p-0.5 transition-colors hover:bg-[var(--color-fill-3)]"
                  :class="
                    item.fixed === 'right'
                      ? 'text-[rgb(var(--primary-6))]'
                      : 'text-[var(--color-text-3)] hover:text-[var(--color-text-1)]'
                  "
                  :title="item.fixed === 'right' ? '取消右侧固定' : '固定到右侧'"
                  @click.stop="emit('toggle-fixed', item.key, item.fixed === 'right' ? undefined : 'right')"
                >
                  <IconToRight class="text-[11px]" />
                </button>
                <button
                  type="button"
                  class="rounded p-0.5 text-[var(--color-text-3)] hover:bg-[var(--color-fill-3)] hover:text-[var(--color-text-1)] disabled:opacity-30"
                  :disabled="index === 0 || items[index - 1]?.locked"
                  title="上移"
                  @click.stop="moveUp(index)"
                >
                  <IconArrowUp class="text-[11px]" />
                </button>
                <button
                  type="button"
                  class="rounded p-0.5 text-[var(--color-text-3)] hover:bg-[var(--color-fill-3)] hover:text-[var(--color-text-1)] disabled:opacity-30"
                  :disabled="index === items.length - 1 || items[index + 1]?.locked"
                  title="下移"
                  @click.stop="moveDown(index)"
                >
                  <IconArrowDown class="text-[11px]" />
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </template>
  </APopover>
</template>
