<template>
	<AModal
		v-model:visible="show"
		title="归并模型名"
		:width="520"
		:mask-closable="false"
		:on-before-ok="submit"
	>
		<div class="merge-block">
			<div class="merge-label">当前模型名</div>
			<code class="merge-from">{{ modelName }}</code>
		</div>

		<AForm layout="vertical">
			<AFormItem
				label="归并到"
				extra="可以选渠道已上架的平台模型，也可以直接输入新的标准名（新建时继承当前模型的定价与上架状态）"
			>
				<ASelect
					v-model="target"
					allow-search
					allow-create
					:options="targetOptions"
					placeholder="如 claude-opus-5-5"
				/>
			</AFormItem>
		</AForm>

		<AAlert v-if="showSuggestion" type="info" :show-icon="true" style="margin-bottom: 12px;">
			按版本后缀匹配到 <b>{{ suggestion }}</b>
			<AButton type="text" size="mini" @click="target = suggestion">采用</AButton>
		</AAlert>

		<div class="merge-impact">
			<div>归并后会同时发生三件事：</div>
			<div>1. 该渠道所有 Key 对这个模型的绑定改用新名字，<b>原上游名保留为「上游模型名」</b>，请求仍打到原来的上游模型；</div>
			<div>2. 新名字不在模型目录时，继承当前模型的成本比例与上架状态；</div>
			<div>3. 旧名字不再被任何 Key 引用时，从模型目录中删除。</div>
		</div>
	</AModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { suggestPlatformModel } from '@/utils/modelAlias'
import { payloadOf } from '@/composables/useChannelKeys'

const props = defineProps<{
	visible: boolean
	channelId: string
	modelName: string
	/** 渠道模型目录里已有的平台模型名（作为归并目标候选） */
	abilities: string[]
}>()

const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'done'): void
}>()

const show = computed({
	get: () => props.visible,
	set: (v: boolean) => emit('update:visible', v),
})

const target = ref('')
const submitting = ref(false)

const suggestion = computed(() => {
	const s = suggestPlatformModel(props.modelName, props.abilities)
	return s && s !== props.modelName ? s : null
})

// 打开时已预填建议值，此时不必再提示；只有用户改动目标后才提示「可以回到建议」
const showSuggestion = computed(() => !!suggestion.value && target.value !== suggestion.value)

const targetOptions = computed(() =>
	props.abilities
		.filter(name => name !== props.modelName)
		.map(name => ({ label: name, value: name })),
)

watch(() => props.visible, (v) => {
	if (!v) return
	target.value = suggestion.value ?? ''
})

async function submit() {
	const to = target.value.trim()
	if (!to) {
		Message.warning('请选择或输入目标模型名')
		return false
	}
	if (to === props.modelName) {
		Message.warning('目标模型名与当前相同')
		return false
	}
	submitting.value = true
	try {
		const res: any = await request.post(`/admin/channels/${props.channelId}/models/merge`, {
			items: [{ from_model: props.modelName, to_model: to }],
		})
		// 拦截器返回完整 axios response：载荷在 res.data.data，少取一层会让 result 恒为 undefined，
		// 归并实际成功但提示里丢掉「改了哪些绑定 / 合并了几条重复」
		const result = payloadOf(res).results?.[0]
		if (result?.error) {
			Message.error(`归并失败：${result.error}`)
			return false
		}
		const parts: string[] = []
		if (result?.moved_keys) parts.push(`${result.moved_keys} 个 Key 绑定已改指向`)
		if (result?.merged_dup) parts.push(`${result.merged_dup} 条重复绑定已合并`)
		if (result?.alias_removed) parts.push('旧名已从模型目录移除')
		Message.success(parts.length ? `已归并到 ${to}：${parts.join('，')}` : `已归并到 ${to}`)
		emit('done')
		return true
	} catch {
		return false
	} finally {
		submitting.value = false
	}
}
</script>

<style scoped>
.merge-block {
	margin-bottom: 16px;
}
.merge-label {
	font-size: 12px;
	color: var(--color-text-3);
	margin-bottom: 4px;
}
.merge-from {
	display: inline-block;
	padding: 4px 8px;
	border-radius: 4px;
	background: var(--color-fill-2);
	font-size: 13px;
	word-break: break-all;
}
.merge-impact {
	font-size: 12px;
	line-height: 1.9;
	color: var(--color-text-3);
	background: var(--color-fill-1);
	border-radius: 6px;
	padding: 10px 12px;
}
</style>
