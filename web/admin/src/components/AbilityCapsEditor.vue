<!-- 渠道模型能力的规格能力编辑器（chn_abilities.capabilities）。
     渠道详情页「模型能力」表的规格能力列在 Popover 中使用：
     支持的分辨率（多选预设 + 自定义档位）、参考视频最大时长（预设 + 自定义秒数）。
     行数据由父级持有，本组件只回抛归一后的值（change 事件），落库走父级防抖整表提交。 -->
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { resolutionPresetOptions, maxRefVideoDurationOptions } from '@/constants/abilityCaps'

const props = defineProps<{
  resolutions: string[]
  maxReferenceVideoSeconds: number
}>()

const emit = defineEmits<{
  (e: 'change', v: { resolutions: string[]; maxReferenceVideoSeconds: number }): void
}>()

// 本地编辑副本（props 只在弹层重新打开/外部刷新时回灌）
const localResolutions = ref<string[]>([...(props.resolutions || [])])
const localMaxSecs = ref<number>(props.maxReferenceVideoSeconds || 0)
watch(() => props.resolutions, v => { localResolutions.value = [...(v || [])] })
watch(() => props.maxReferenceVideoSeconds, v => { localMaxSecs.value = v || 0 })

// 预设选中值：当前值不在预设里时显示占位（自定义值由旁边输入框承载）
const durationPresetValue = computed(() =>
  maxRefVideoDurationOptions.some(o => o.value === localMaxSecs.value) ? localMaxSecs.value : undefined,
)

function emitResolutions(v: (string | number | boolean | Record<string, any>)[] | undefined) {
  // 归一：去空白 + 大写（与后端 normalizeAbilityCaps 同口径），空项丢弃
  localResolutions.value = (v || [])
    .map(s => String(s).trim().toUpperCase())
    .filter(Boolean)
  emitChange()
}

function emitDuration(v: number | undefined) {
  localMaxSecs.value = Math.max(0, Math.min(3600, Math.floor(v ?? 0)))
  emitChange()
}

function emitChange() {
  emit('change', {
    resolutions: [...localResolutions.value],
    maxReferenceVideoSeconds: localMaxSecs.value || 0,
  })
}
</script>

<template>
  <div class="caps-editor">
    <div class="caps-field">
      <div class="caps-label">支持的分辨率</div>
      <ASelect
        :model-value="localResolutions"
        multiple
        allow-clear
        allow-search
        :allow-create="true"
        :options="resolutionPresetOptions"
        placeholder="留空 = 不限制"
        size="small"
        @update:model-value="emitResolutions"
      />
      <div class="caps-hint">多选预设或输入自定义档位（如 2K）；留空 = 不过滤</div>
    </div>
    <div class="caps-field">
      <div class="caps-label">参考视频最大时长</div>
      <div class="caps-duration">
        <ASelect
          :model-value="durationPresetValue"
          :options="maxRefVideoDurationOptions"
          placeholder="自定义"
          size="small"
          class="caps-duration-preset"
          @update:model-value="emitDuration"
        />
        <AInputNumber
          :model-value="localMaxSecs"
          :min="0"
          :max="3600"
          :step="1"
          :precision="0"
          size="small"
          placeholder="秒"
          class="caps-duration-input"
          @change="emitDuration"
        >
          <template #suffix>秒</template>
        </AInputNumber>
      </div>
      <div class="caps-hint">仅参考视频角色受限；0 = 不限制。需请求声明 references[].duration 才参与路由</div>
    </div>
    <div class="caps-tip">
      提示：同模型的多渠道要么都配置规格能力，要么留意混配语义——未配置的渠道视为全部支持。
    </div>
  </div>
</template>

<style scoped>
.caps-editor {
  width: 280px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.caps-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.caps-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--ta-text-secondary, var(--color-text-2));
}

.caps-hint {
  font-size: 11px;
  color: var(--ta-text-tertiary, var(--color-text-3));
  line-height: 1.4;
}

.caps-duration {
  display: flex;
  align-items: center;
  gap: 6px;
}

.caps-duration-preset {
  flex: 0 0 96px;
}

.caps-duration-input {
  flex: 1;
  min-width: 0;
}

.caps-tip {
  font-size: 11px;
  color: var(--color-text-3);
  background: var(--color-fill-1);
  border-radius: 6px;
  padding: 6px 8px;
  line-height: 1.5;
}
</style>
