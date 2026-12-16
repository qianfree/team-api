<script setup lang="ts">
// 厂商统一展示组件:品牌小图标 + 名称文字(替代彩色 Tag)
// - 有图标:渲染品牌 SVG(单色图标用品牌色,纯黑品牌省略显色、跟随文字色以兼容暗色模式)
// - 无图标厂商(cohere/zhipu/xunfei 等):品牌色首字徽标兜底
// - 空 vendor:显示 '—'
// 图标数据见 constants/vendorIcons.ts,新增厂商在该文件追加映射即可
import { computed } from 'vue'
import { vendorLabelMap } from '@/constants/vendor'
import { vendorIcons, vendorFallbackColor } from '@/constants/vendorIcons'

const props = withDefaults(defineProps<{
  vendor?: string | null
  /** 图标边长(px) */
  size?: number
}>(), { vendor: '', size: 14 })

const label = computed(() => (props.vendor && vendorLabelMap[props.vendor]) || props.vendor || '')
const icon = computed(() => (props.vendor ? vendorIcons[props.vendor] : undefined))
const fallbackColor = computed(() => (props.vendor ? vendorFallbackColor[props.vendor] : undefined))
// 兜底徽标取名称首字符(中英文均可)
const fallbackChar = computed(() => label.value.charAt(0) || '?')
</script>

<template>
  <span v-if="!vendor" class="vendor-unknown">—</span>
  <span v-else class="vendor-label">
    <svg
      v-if="icon"
      class="vendor-label-icon"
      :width="size"
      :height="size"
      :viewBox="icon.viewBox"
      :style="icon.color ? { color: icon.color } : undefined"
      aria-hidden="true"
      v-html="icon.body"
    />
    <span
      v-else
      class="vendor-label-fallback"
      :style="{ width: `${size}px`, height: `${size}px`, background: fallbackColor }"
    >{{ fallbackChar }}</span>
    <span class="vendor-label-text">{{ label }}</span>
  </span>
</template>

<style scoped>
.vendor-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--color-text-1);
}
.vendor-label-icon {
  flex-shrink: 0;
  /* 单色 path 无 fill,继承此处的品牌色/文字色;彩色 logo 的 path 自带 fill 不受影响 */
  fill: currentColor;
}
.vendor-label-fallback {
  flex-shrink: 0;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 3px;
  color: #fff;
  font-size: 10px;
  font-weight: 600;
  line-height: 1;
}
.vendor-label-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.vendor-unknown {
  color: var(--color-text-4);
}
</style>
