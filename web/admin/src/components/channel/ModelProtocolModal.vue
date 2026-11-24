<template>
	<AModal
		v-model:visible="show"
		:title="`协议配置 · ${modelName}`"
		:width="'min(620px, calc(100vw - 32px))'"
		:mask-closable="false"
		:on-before-ok="submit"
	>
		<div class="mp-inner">
			<AForm layout="vertical">
				<AFormItem
					label="主协议（转换目标）"
					extra="入站协议不在原生集合里时，请求会转换成这个协议发出；留空 = 继承渠道默认主协议"
				>
					<ASelect v-model="upstream" :options="mainOptions" placeholder="继承渠道默认" allow-clear />
				</AFormItem>

				<AFormItem
					label="原生协议（入站同协议时直连，不做转换）"
					extra="只有对应端点已在「端点设置」里配置时才会生效；否则请求仍会转成主协议（不报错，但会丢原生保真）"
				>
					<div class="native-list">
						<ACheckbox
							v-for="p in nativeCandidates"
							:key="p.key"
							:model-value="natives.includes(p.key)"
							@change="(v: any) => toggleNative(p.key, !!v)"
						>
							<span class="native-item">
								<span class="native-label">{{ p.label }}</span>
								<ATag v-if="!endpointOf(p.key)" size="small" color="orange">端点未配置</ATag>
							</span>
						</ACheckbox>
					</div>
				</AFormItem>
			</AForm>

			<div class="mp-explain">{{ explain }}</div>

			<AAlert v-if="loadError" type="warning" :show-icon="true">{{ loadError }}</AAlert>
		</div>
	</AModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'
import { protocolLabel } from '@/constants/channel'
import { payloadOf } from '@/composables/useChannelKeys'

const props = defineProps<{
	visible: boolean
	channelId: string
	modelName: string
	/** 当前值（来自模型目录行） */
	currentUpstream: string
	currentNatives: string[]
}>()

const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'done'): void
}>()

const show = computed({
	get: () => props.visible,
	set: (v: boolean) => emit('update:visible', v),
})

const upstream = ref('')
const natives = ref<string[]>([])
const configured = ref<Record<string, any>>({})
const defaultProtocol = ref('')
const loadError = ref('')
const loading = ref(false)

const nativeCandidates = computed(() =>
	['openai_chat', 'claude_messages', 'gemini', 'responses'].map(k => ({ key: k, label: protocolLabel[k] || k })),
)

const mainOptions = computed(() => [
	{ label: '继承渠道默认', value: '' },
	...nativeCandidates.value.map(p => ({ label: p.label, value: p.key })),
])

function endpointOf(key: string) {
	return configured.value[key] || null
}

const explain = computed(() => {
	const parts: string[] = []
	const mainLabel = upstream.value ? protocolLabel[upstream.value] || upstream.value : (defaultProtocol.value ? `${protocolLabel[defaultProtocol.value] || defaultProtocol.value}（渠道默认）` : '渠道默认（当前未设置）')
	parts.push(`未命中原生集合的请求 → 转换成 ${mainLabel} 发出`)

	for (const key of natives.value) {
		const label = protocolLabel[key] || key
		if (endpointOf(key)) {
			parts.push(`${label} 入站 → 直连 ${label} 端点`)
		} else {
			parts.push(`${label} 入站 → 端点未配置，实际会转成 ${mainLabel}`)
		}
	}
	if (!natives.value.length) parts.push('未勾选原生协议：所有入站都会转换')
	return parts.join('；')
})

async function load() {
	loading.value = true
	loadError.value = ''
	try {
		const res: any = await request.get(`/admin/channels/${props.channelId}/protocols`)
		// 拦截器返回完整 axios response：载荷在 res.data.data，写成 res?.data 拿到的是信封
		const data = payloadOf(res)
		if (data.allowed === false) {
			loadError.value = '该渠道类型不支持模型级协议配置，保存会被拒绝'
		}
		configured.value = data.protocol_endpoints || {}
		defaultProtocol.value = data.default_protocol || ''
	} catch {
		loadError.value = '读取渠道端点配置失败，下面的「端点未配置」提示可能不准'
	} finally {
		loading.value = false
	}
}

function toggleNative(key: string, on: boolean) {
	if (on) {
		if (!natives.value.includes(key)) natives.value = [...natives.value, key]
	} else {
		natives.value = natives.value.filter(k => k !== key)
	}
}

watch(
	() => props.visible,
	v => {
		if (!v) return
		upstream.value = props.currentUpstream || ''
		natives.value = [...(props.currentNatives || [])]
		void load()
	},
	{ immediate: true },
)

async function submit() {
	try {
		const res: any = await request.put(`/admin/channels/${props.channelId}/model_protocols`, {
			items: [
				{
					model_name: props.modelName,
					upstream_protocol: upstream.value || '',
					native_protocols: natives.value,
				},
			],
		})
		const warnings: string[] = payloadOf(res).warnings ?? []
		Message.success('协议配置已保存')
		if (warnings.length) {
			// 保存成功但有静默失配：不阻断，提示出来让运营自己决定要不要补端点
			Message.warning(warnings[0])
		}
		emit('done')
		return true
	} catch {
		return false
	}
}
</script>

<style scoped>
.mp-inner {
	--primary-5: 20, 184, 166;
	--primary-6: 13, 148, 136;
	--primary-7: 15, 118, 110;
}
.native-list {
	display: flex;
	flex-direction: column;
	gap: 6px;
}
/* 标签与复选框文字基线不一致，用 flex 居中对齐，否则「端点未配置」会浮在文字上方 */
.native-item {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	line-height: 1;
}
.native-label {
	font-family: monospace;
	font-size: 13px;
}
.mp-explain {
	font-size: 12px;
	line-height: 1.9;
	color: var(--color-text-2);
	background: var(--color-fill-1);
	border-radius: 6px;
	padding: 10px 12px;
}
</style>
