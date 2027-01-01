<template>
	<div :class="containerClass">
		<n-select
			:value="modelValue"
			:options="options"
			:placeholder="placeholder"
			:disabled="disabled"
			:status="error ? 'error' : undefined"
			:size="naiveSize"
			:filterable="filterable"
			:filter="filterable ? matchLabelOrValue : undefined"
			:render-label="renderLabel"
			@update:value="handleChange"
		/>
	</div>
</template>

<script setup lang="ts">
import type { VNodeChild } from 'vue'
import { tr } from '@/i18n'

export interface SelectOption {
	value: string | number
	label: string
}

const props = withDefaults(defineProps<{
	modelValue: string | number
	options: SelectOption[]
	placeholder?: string
	disabled?: boolean
	error?: boolean
	size?: 'sm' | 'md'
	containerClass?: string
	panelClass?: string
	/** 开启后下拉面板顶部显示搜索框；默认同时匹配选项 label 与 value（不区分大小写） */
	filterable?: boolean
	/** 自定义下拉选项 label 渲染（透传 n-select render-label，如比例选项的尺寸示意图）；选中后的输入框仍显示纯文本 label */
	renderLabel?: (option: SelectOption, selected: boolean) => VNodeChild
}>(), {
	placeholder: tr('layout.form.selectPlaceholder'),
	disabled: false,
	error: false,
	size: 'md',
	containerClass: '',
	panelClass: '',
	filterable: false,
	renderLabel: undefined
})

const emit = defineEmits<{
	'update:modelValue': [value: string | number]
	change: [value: string | number]
}>()

// BaseSelect 的 size 语义映射到 Naive 的 size
const naiveSize = props.size === 'sm' ? 'small' : 'medium'

// Naive 默认过滤只匹配 label；这里扩展为 label 或 value 均可命中，
// 便于模型场景下按 model_id（如 gpt-4o）搜索仅展示 model_name 的选项。
function matchLabelOrValue(pattern: string, option: SelectOption) {
	const p = pattern.trim().toLowerCase()
	if (!p) return true
	return (
		option.label.toLowerCase().includes(p) ||
		String(option.value).toLowerCase().includes(p)
	)
}

function handleChange(value: string | number | null) {
	const v = (value ?? '') as string | number
	emit('update:modelValue', v)
	emit('change', v)
}
</script>