<script setup lang="ts">
/**
 * 表格左上角统计栏：统一展示「共 N 条记录」。
 * 通过 default slot 可追加额外统计项或筛选控件（带分隔符）。
 * 样式由全局 main.css 的 .table-stats 提供，无需 scoped。
 */
import { computed } from 'vue'
import { tr } from '@/i18n'

const props = defineProps<{
  total?: number | null
  label?: string
}>()

// 未显式传 label 时用默认前缀词条（语言切换为整页刷新，setup 期求值即可）
const prefixLabel = computed(() => props.label || tr('common.table.totalPrefix'))
</script>

<template>
  <div class="table-stats">
    <span>{{ prefixLabel }}</span>
    <strong class="table-stats__value">{{ total ?? 0 }}</strong>
    <span>{{ tr('common.table.totalSuffix') }}</span>
    <template v-if="$slots.default">
      <span class="table-stats__divider" />
      <slot />
    </template>
  </div>
</template>
