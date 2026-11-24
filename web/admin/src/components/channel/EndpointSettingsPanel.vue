<template>
	<ACard :bordered="false" class="endpoint-card">
		<template #title>
			<div class="flex items-center justify-between flex-wrap gap-2">
				<span>端点设置（渠道级 · 每种协议打到哪个路径）</span>
				<div class="flex items-center gap-2">
					<AButton size="small" :loading="probingAll" :disabled="!configuredKeys.length" @click="probeAll">
						测试全部
					</AButton>
					<AButton type="primary" size="small" :loading="saving" :disabled="!allowed" @click="save">
						保存
					</AButton>
				</div>
			</div>
		</template>

		<AAlert v-if="!allowed" type="warning" :show-icon="true" style="margin-bottom: 12px;">
			该渠道类型（{{ channelTypeName }}）不支持配置模型级协议。这套配置只对 OpenAI 兼容 / New API / Sub2API 渠道生效——
			原生类型（Claude / Gemini / Vertex）由各自的格式推导决定端点，强行配置会让协议判定短路、请求与响应两侧错配。
		</AAlert>

		<template v-else>
			<div class="default-row">
				<div class="default-row__label">
					默认主协议
					<ATooltip>
						<template #content>
							<div style="line-height: 1.8; max-width: 320px;">
								未声明原生协议的模型，请求一律转换成这个协议发出。<br>
								留空 = 不启用主协议裁决，按渠道类型走存量格式推导（新渠道不要留空）。
							</div>
						</template>
						<IconQuestionCircle class="cursor-help" />
					</ATooltip>
				</div>
				<ASelect
					v-model="defaultProtocol"
					size="small"
					style="width: 200px;"
					:options="defaultProtocolOptions"
					:disabled="!defaultProtocolAllowed"
				/>
				<span class="hint-text">{{ defaultProtocolHint }}</span>
			</div>

			<!-- 准入按字段分层：default_protocol 会短路原生格式推导（Vertex 按模型名二分、
			     六家 Claude 兼容端点等），仅限 OpenAI 兼容 / New API / Sub2API；协议端点只是
			     「路径可用」，须模型显式声明才生效，对全部类型开放 -->
			<AAlert v-if="!defaultProtocolAllowed" type="info" :show-icon="true" style="margin-bottom: 12px;">
				「默认主协议」仅 OpenAI 兼容 / New API / Sub2API 渠道可配置——{{ channelTypeName }}
				渠道的请求格式由其原生推导决定，强行指定会让协议判定短路、请求与响应两侧错配。
				下方协议端点仍可配置，但只在模型显式勾选了对应原生协议时才生效。
			</AAlert>

			<div class="endpoint-grid">
				<div class="grid-head">启用</div>
				<div class="grid-head">协议</div>
				<div class="grid-head">模式</div>
				<div class="grid-head">路径 / 地址</div>
				<div class="grid-head">鉴权</div>
				<div class="grid-head">测试结果</div>

				<template v-for="row in rows" :key="row.key">
					<div class="cell cell--switch">
						<ASwitch v-model="row.enabled" size="small" @change="() => onToggle(row)" />
					</div>
					<div class="cell">
						<div class="proto-name">{{ row.label }}</div>
						<div class="proto-desc">{{ row.meta.desc }}</div>
					</div>
					<div class="cell">
						<ASelect
							v-model="row.mode"
							size="mini"
							:disabled="!row.enabled"
							:options="modeOptions"
							style="width: 110px;"
							@change="() => onModeChange(row)"
						/>
					</div>
					<div class="cell">
						<AInput
							v-if="row.mode === 'path' || row.mode === 'url'"
							v-model="row.value"
							size="mini"
							:placeholder="row.mode === 'path' ? '/anthropic/v1/messages' : 'https://host/v1/xxx'"
							:disabled="!row.enabled"
						/>
						<span v-else class="prose-path">{{ row.meta.defaultPath }}</span>
					</div>
					<div class="cell">
						<ASelect
							v-model="row.auth"
							size="mini"
							:disabled="!row.enabled"
							:options="protocolAuthOptions"
							style="width: 150px;"
						/>
					</div>
					<div class="cell cell--result">
						<ATag v-if="row.enabled && isOK(row.key)" color="green" size="small">通过</ATag>
						<ATooltip v-else-if="row.enabled && resultOf(row.key)" :content="resultOf(row.key)!.error || '失败'">
							<ATag color="red" size="small">失败</ATag>
						</ATooltip>
						<span v-else class="text-xs" style="color: var(--color-text-4);">—</span>
						<AButton
							v-if="row.enabled"
							type="text"
							size="mini"
							:loading="probing === row.key"
							@click="probeOne(row.key)"
						>测试</AButton>
					</div>
				</template>
			</div>

			<div v-if="!configuredKeys.length" class="empty-hint">
				还没有启用任何端点。启一个 chat 端点并把「默认主协议」设为 chat，渠道就会按新裁决链工作；
				再去「模型目录」给需要原生直连的模型勾上对应协议。
			</div>

			<AAlert v-if="warnings.length" type="warning" :show-icon="true" style="margin-top: 12px;" title="配置已保存，但有以下组合会让部分能力静默失效：">
				<div v-for="(w, i) in warnings" :key="i" style="line-height: 1.9;">· {{ w }}</div>
			</AAlert>

			<div class="panel-hint">
				未配置的协议 = 该协议不可用（请求不会被猜一个默认路径发出去）。<br>
				「默认」模式会按协议官方路径拼接；「路径」拼在渠道域名之后（用于 New API 的 /anthropic/v1/messages 这类前缀）；「完整地址」用于跨域端点。<br>
				鉴权留空 = 沿用该协议的原生习惯（chat {{ protocolMetaMap.openai_chat.nativeAuth }}、messages {{ protocolMetaMap.claude_messages.nativeAuth }}、gemini {{ protocolMetaMap.gemini.nativeAuth }}）；
				多数 New API 部署三种协议都收 Bearer，官方 Claude 只认 x-api-key——配错的表现是「chat 正常、messages 401」。
			</div>
		</template>
	</ACard>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Message } from '@arco-design/web-vue'
import { IconQuestionCircle } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { protocolAuthOptions, protocolMetaMap, protocolMetas, providerTypeName } from '@/constants/channel'
import { payloadOf } from '@/composables/useChannelKeys'

const props = defineProps<{ channelId: string; channelType: number }>()

type Mode = 'default' | 'path' | 'url'
interface Row {
	key: string
	label: string
	meta: (typeof protocolMetas)[number]
	enabled: boolean
	mode: Mode
	value: string
	auth: string
}

const modeOptions = [
	{ label: '默认', value: 'default' },
	{ label: '路径', value: 'path' },
	{ label: '完整 URL', value: 'url' },
]

const rows = ref<Row[]>(buildRows([], ''))
const defaultProtocol = ref('')
const allowed = ref(true)
const loading = ref(false)
const saving = ref(false)
const probing = ref('')
const probingAll = ref(false)
const warnings = ref<string[]>([])
const results = ref<Record<string, { success: boolean; error?: string }>>({})

const channelTypeName = computed(() => providerTypeName[props.channelType] || `type ${props.channelType}`)

/** 默认主协议是否可配：仅 OpenAI 兼容 / New API / Sub2API（后端 default_protocol_allowed） */
const defaultProtocolAllowed = ref(true)

/** 只允许把「已启用」的对话族协议设为主协议，避免出现指向空端点的配置 */
const defaultProtocolOptions = computed(() => {
	const opts = [{ label: '未设置（走存量逻辑）', value: '' }]
	for (const r of rows.value) {
		if (r.enabled && r.meta.adjudicated) opts.push({ label: r.label, value: r.key })
	}
	return opts
})

const configuredKeys = computed(() => rows.value.filter(r => r.enabled).map(r => r.key))

const defaultProtocolHint = computed(() => {
	if (!defaultProtocol.value) return '留空时只有勾了原生协议的模型走新链，其余按渠道类型推导'
	const r = rows.value.find(x => x.key === defaultProtocol.value)
	if (!r?.enabled) return '⚠ 该协议端点未启用，保存会被拒绝'
	return `未声明原生协议的模型 → ${r.label}（${r.meta.defaultPath}）`
})

function buildRows(configured: Record<string, any>, defaultProto: string): Row[] {
	return protocolMetas.map(m => {
		const ep = configured[m.key]
		const enabled = !!ep
		return {
			key: m.key,
			label: m.label,
			meta: m,
			enabled,
			mode: (ep?.mode === 'path' || ep?.mode === 'url' ? ep.mode : 'default') as Mode,
			value: ep?.value || '',
			auth: ep?.auth || '',
		}
	})
}

async function load() {
	loading.value = true
	try {
		const res: any = await request.get(`/admin/channels/${props.channelId}/protocols`)
		// 拦截器返回完整 axios response：载荷在 res.data.data。写成 res?.data 拿到的是信封，
		// protocol_endpoints 恒为 undefined → 面板永远显示「一个端点都没配」，
		// 此时点保存会把已有端点配置整表覆盖成空
		const data = payloadOf(res)
		allowed.value = data.allowed !== false
		// 分层准入：端点全类型可配；默认主协议仅白名单类型（后端 default_protocol_allowed）
		defaultProtocolAllowed.value = data.default_protocol_allowed !== false
		defaultProtocol.value = data.default_protocol || ''
		rows.value = buildRows(data.protocol_endpoints || {}, defaultProtocol.value)
	} catch {
		/* 拦截器已提示 */
	} finally {
		loading.value = false
	}
}

function onToggle(row: Row) {
	// 关掉正在作为主协议的端点会直接产生非法配置，顺手把主协议也清掉
	if (!row.enabled && defaultProtocol.value === row.key) defaultProtocol.value = ''
	if (row.enabled) {
		delete results.value[row.key]
	}
}

function onModeChange(row: Row) {
	if (row.mode === 'path' && !row.value) row.value = ''
	if (row.mode === 'default') row.value = ''
}

function resultOf(key: string) {
	return results.value[key] || null
}
function isOK(key: string) {
	return results.value[key]?.success === true
}

async function probeOne(key: string) {
	probing.value = key
	try {
		const res: any = await request.post(`/admin/channels/${props.channelId}/endpoint_probe`, { protocols: [key] })
		const data = payloadOf(res)
		if (data.message) {
			Message.warning(data.message)
			return
		}
		applyProbeResults(data.results || [])
	} catch {
		/* 拦截器已提示 */
	} finally {
		probing.value = ''
	}
}

async function probeAll() {
	probingAll.value = true
	try {
		const res: any = await request.post(`/admin/channels/${props.channelId}/endpoint_probe`, {})
		const data = payloadOf(res)
		if (data.message) {
			Message.warning(data.message)
			return
		}
		applyProbeResults(data.results || [])
		const ok = (data.results || []).filter((r: any) => r.success).length
		Message.success(`探测完成：${ok}/${(data.results || []).length} 通过`)
	} catch {
		/* 拦截器已提示 */
	} finally {
		probingAll.value = false
	}
}

function applyProbeResults(list: any[]) {
	for (const r of list) {
		results.value[r.protocol] = { success: !!r.success, error: r.error }
	}
}

/** 前端先挡一遍明显的错，避免「保存成功但渠道不可用」 */
function validate(): string | null {
	const keys = configuredKeys.value
	if (keys.length === 0 && !defaultProtocol.value) return null
	if (defaultProtocol.value && !keys.includes(defaultProtocol.value)) {
		return '默认主协议指向的端点未启用'
	}
	for (const r of rows.value) {
		if (!r.enabled) continue
		if (r.mode === 'path') {
			const v = r.value.trim()
			if (!v) return `${r.label} 选择「路径」模式必须填写路径`
			if (!v.startsWith('/')) return `${r.label} 的路径要以 / 开头（拼在渠道域名之后）`
			if (r.key === 'gemini' && !v.includes('{model}')) return 'gemini 的自定义路径必须包含 {model}'
		}
		if (r.mode === 'url') {
			const v = r.value.trim()
			if (!/^https?:\/\//.test(v)) return `${r.label} 的完整地址必须以 http(s):// 开头`
			if (r.key === 'gemini' && !v.includes('{model}')) return 'gemini 的完整地址必须包含 {model}'
		}
	}
	return null
}

async function save() {
	const err = validate()
	if (err) {
		Message.warning(err)
		return
	}
	const endpoints: Record<string, any> = {}
	for (const r of rows.value) {
		if (!r.enabled) continue
		endpoints[r.key] = {
			mode: r.mode,
			value: r.mode === 'default' ? '' : r.value.trim(),
			auth: r.auth,
		}
	}
	saving.value = true
	try {
		const res: any = await request.put(`/admin/channels/${props.channelId}/protocols`, {
			default_protocol: defaultProtocol.value,
			protocol_endpoints: endpoints,
		})
		warnings.value = payloadOf(res).warnings ?? []
		Message.success('端点配置已保存（调度目录已刷新）')
		await load()
	} catch {
		/* 拦截器已提示 */
	} finally {
		saving.value = false
	}
}

onMounted(load)
defineExpose({ reload: load })
</script>

<style scoped>
/* admin 未覆盖 Arco 主题变量：Switch / Select 默认是 arcoblue 蓝 */
.endpoint-card {
	--primary-5: 20, 184, 166;
	--primary-6: 13, 148, 136;
	--primary-7: 15, 118, 110;
}
.default-row {
	display: flex;
	align-items: center;
	gap: 12px;
	flex-wrap: wrap;
	margin-bottom: 14px;
}
.default-row__label {
	font-size: 13px;
	color: var(--color-text-2);
	display: flex;
	align-items: center;
	gap: 4px;
}
.hint-text {
	font-size: 12px;
	color: var(--color-text-3);
}
/* 固定列 + minmax 弹性列：不用视口媒体查询，窄窗口下只有地址列收缩 */
.endpoint-grid {
	display: grid;
	grid-template-columns: 52px 190px 118px minmax(0, 1fr) 158px 132px;
	align-items: center;
	column-gap: 10px;
	row-gap: 2px;
}
.grid-head {
	font-size: 12px;
	color: var(--color-text-3);
	padding: 6px 0;
	border-bottom: 1px solid var(--color-border-1);
}
.cell {
	padding: 8px 0;
	border-bottom: 1px solid var(--color-fill-2);
	min-height: 44px;
	display: flex;
	align-items: center;
	gap: 6px;
	flex-wrap: wrap;
}
.cell--switch,
.cell--result {
	justify-content: flex-start;
}
.proto-name {
	font-family: monospace;
	font-size: 13px;
	line-height: 1.4;
}
.proto-desc {
	font-size: 11px;
	color: var(--color-text-3);
	line-height: 1.5;
}
.prose-path {
	font-family: monospace;
	font-size: 12px;
	color: var(--color-text-4);
	word-break: break-all;
}
.empty-hint {
	margin-top: 12px;
	font-size: 12px;
	color: var(--color-text-3);
	background: var(--color-fill-1);
	border-radius: 6px;
	padding: 10px 12px;
	line-height: 1.8;
}
.panel-hint {
	margin-top: 12px;
	font-size: 12px;
	color: var(--color-text-3);
	line-height: 1.9;
}
</style>
