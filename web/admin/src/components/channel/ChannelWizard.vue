<template>
	<AModal
		v-model:visible="show"
		title="创建渠道"
		:width="'min(880px, calc(100vw - 32px))'"
		:mask-closable="false"
		:footer="false"
		unmount-on-close
	>
		<div class="wizard-inner">
		<ASteps :current="step + 1" size="small" class="wizard-steps">
			<AStep>基础信息</AStep>
			<AStep>凭证</AStep>
			<AStep>模型预览</AStep>
		</ASteps>

		<!-- 步骤 1：基础信息 -->
		<div v-show="step === 0" class="wizard-body">
			<AForm ref="step1Ref" :model="form" :rules="step1Rules" layout="vertical">
				<div class="capsules">
					<span class="capsules__label">分类</span>
					<ARadioGroup v-model="category" type="button" size="small">
						<ARadio v-for="(cat, key) in providerCategoryMap" :key="key" :value="key">{{ cat.label }}</ARadio>
					</ARadioGroup>
				</div>

				<ARow :gutter="16">
					<ACol :span="12">
						<AFormItem field="name" label="渠道名称" required>
							<AInput v-model="form.name" placeholder="例如：零栈 API" allow-clear />
						</AFormItem>
					</ACol>
					<ACol :span="12">
						<AFormItem field="type" label="供应商类型" required>
							<ASelect
								v-model="form.type"
								:options="typeOptions"
								placeholder="搜索或选择"
								allow-search
								:filter-option="filterProviderOption"
							/>
						</AFormItem>
					</ACol>
				</ARow>

				<AFormItem v-if="form.type === 43" field="plugin_key" label="绑定插件" required>
					<ASelect v-model="form.plugin_key" :options="pluginOptions" placeholder="选择该渠道服务的 JS 插件" allow-search />
					<template #extra>
						<span class="hint">/pjs/{{ form.plugin_key || '{plugin_key}' }}/ 的请求只会调度到绑定了该插件的渠道</span>
					</template>
				</AFormItem>

				<AFormItem label="API 域名">
					<div class="base-url-row">
						<ASelect
							v-if="form.type !== 43"
							v-model="form.base_url_type"
							:options="baseURLTypeOptions"
							style="width: 130px; flex-shrink: 0"
						/>
						<AInput
							v-model="form.base_url"
							:placeholder="form.type === 43
								? '插件上游地址（可留空）'
								: (providerDefaultURLs[form.type] || 'https://api.example.com')"
							style="flex: 1"
						/>
					</div>
					<template #extra>
						<span class="hint">
							{{ providerDefaultURLs[form.type]
								? '留空则使用该供应商默认地址；只填域名即可，系统按协议自动拼接路径'
								: '只填域名即可，如 https://api.example.com；不要带 /v1，系统会按协议自动拼接' }}
						</span>
					</template>
				</AFormItem>

				<ACollapse :bordered="false" class="advanced">
					<ACollapseItem header="高级调度设置（可选，不填使用默认值）">
						<ARow :gutter="16">
							<ACol :span="8">
								<AFormItem label="调度层级">
									<ASelect v-model="form.tier" :options="tierOptions" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="优先级" extra="大者优先，仅最高可用组参与调度">
									<AInputNumber v-model="form.priority" :min="0" :max="1000" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="权重" extra="0 = 不参与调度">
									<AInputNumber v-model="form.weight" :min="0" :max="100" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="最大并发" extra="0 = 按上游 429 水位自动估算">
									<AInputNumber v-model="form.max_concurrency" :min="0" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="严格容量" extra="Redis 故障时保守限额（fail-closed）">
									<ASwitch v-model="form.strict_capacity" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="初始状态">
									<ASelect v-model="form.status" :options="statusOptions" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="测试模型" extra="自动探测用，留空跳过">
									<AInput v-model="form.test_model" placeholder="gpt-4o-mini" allow-clear />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="启用代理">
									<ASwitch v-model="form.use_proxy" />
								</AFormItem>
							</ACol>
							<ACol :span="8">
								<AFormItem label="web_search 映射" extra="Gemini 上游专用">
									<ASwitch v-model="form.web_search_to_google_search" />
								</AFormItem>
							</ACol>
						</ARow>
						<AFormItem label="备注">
							<AInput v-model="form.remark" type="textarea" :auto-size="{ minRows: 2, maxRows: 4 }" placeholder="备注（选填）" />
						</AFormItem>
					</ACollapseItem>
				</ACollapse>
			</AForm>
		</div>

		<!-- 步骤 2：凭证 -->
		<div v-show="step === 1" class="wizard-body">
			<AAlert type="info" :show-icon="true" style="margin-bottom: 12px;">
				一个上游站点的多个分组（官方、逆向、稳定 F5）在这里一次加完。名称就是之后「模型清单」里的分组标题。
			</AAlert>

			<div v-for="(k, i) in form.keys" :key="i" class="key-row">
				<AInput v-model="k.name" placeholder="如：官方分组" allow-clear class="key-name" />
				<AInputPassword v-model="k.api_key" placeholder="sk-xxxx..." allow-clear class="key-secret" />
				<AInputNumber v-model="k.priority" :min="0" :max="1000" placeholder="优先级" class="key-priority" />
				<ASelect v-model="k.source_kind" :options="sourceKindOptions" class="key-source" />
				<AButton
					v-if="form.keys.length > 1"
					type="text"
					status="danger"
					size="small"
					@click="removeKey(i)"
				>删除</AButton>
			</div>

			<div class="key-actions">
				<AButton type="outline" size="small" @click="addKey">+ 添加 Key</AButton>
				<AButton type="text" size="small" @click="pasteOpen = !pasteOpen">批量粘贴</AButton>
				<span class="hint">优先级大者优先；同一模型由多个 Key 提供时按优先级主备</span>
			</div>

			<div v-if="pasteOpen" class="paste-box">
				<AInput
					v-model="pasteText"
					type="textarea"
					:auto-size="{ minRows: 4, maxRows: 10 }"
					placeholder="每行一个，支持「名称 密钥」或「密钥」：&#10;官方 sk-aaaa&#10;逆向 sk-bbbb&#10;sk-cccc"
				/>
				<div class="paste-actions">
					<AButton size="small" type="primary" :disabled="!pasteText.trim()" @click="applyPaste">解析并替换</AButton>
					<span class="hint">「解析并替换」会用粘贴内容覆盖当前 Key 列表</span>
				</div>
			</div>
		</div>

		<!-- 步骤 3：模型预览 -->
		<div v-show="step === 2" class="wizard-body">
			<div v-if="probing" class="probe-loading">
				<ASpin :size="20" />
				<span>正在探测 {{ validKeys.length }} 个分组的上游模型…</span>
			</div>

			<template v-else>
				<AAlert v-if="probeGroups.length === 0" type="warning" :show-icon="true">
					没有可探测的分组（缺少密钥），可以直接创建，之后在详情页手动拉取模型。
				</AAlert>

				<template v-else>
					<div v-for="g in probeGroups" :key="g.keyName" class="probe-group">
						<div class="probe-head">
							<span class="probe-name">{{ g.keyName }}</span>
							<ATag v-if="g.error" color="red" size="small">拉取失败</ATag>
							<ATag v-else color="green" size="small">{{ g.list.length }} 个模型</ATag>
							<span v-if="!g.error" class="probe-meta">{{ g.protocol }} · {{ g.elapsedMs }}ms</span>
							<AButton
								v-if="!g.error && g.list.length"
								type="text"
								size="mini"
								style="margin-left: auto"
								@click="g.expanded = !g.expanded"
							>{{ g.expanded ? '收起' : '查看' }}</AButton>
						</div>
						<div v-if="g.error" class="probe-error">{{ g.error }}</div>
						<div v-else-if="g.expanded" class="probe-models">
							<span v-for="m in g.list" :key="m.id" class="probe-chip">{{ m.id }}</span>
						</div>
					</div>

					<div class="probe-summary">
						<div>将导入 <b>{{ totalModels }}</b> 个模型到模型目录，默认<b>不上架</b>——创建后在「模型目录」里定价并开上架开关才会对外提供。</div>
						<div v-if="failedGroups" class="probe-warn">
							{{ failedGroups }} 个分组拉取失败，不影响创建；可在详情页对该 Key 重新拉取或手动添加模型。
						</div>
					</div>
				</template>
			</template>
		</div>

		<div class="wizard-footer">
			<AButton v-if="step > 0" class="wizard-footer__back" :disabled="submitting" @click="step--">上一步</AButton>
			<div class="wizard-footer__right">
				<AButton :disabled="submitting" @click="close">取消</AButton>
				<AButton v-if="step < 2" type="primary" @click="next">下一步</AButton>
				<AButton v-else type="primary" :loading="submitting" @click="submit">
					创建渠道{{ totalModels ? `并导入 ${totalModels} 个模型` : '' }}
				</AButton>
			</div>
		</div>
		</div>
	</AModal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import type { FormInstance } from '@arco-design/web-vue'
import request from '@/utils/request'
import {
	baseURLTypeOptions,
	filterProviderOption,
	filterTypeOptionsByCategory,
	providerCategoryMap,
	providerDefaultURLs,
	tierOptions,
} from '@/constants/channel'
import { payloadOf } from '@/composables/useChannelKeys'
import { usePluginOptions } from '@/composables/usePluginOptions'

type KeyDraft = { name: string; api_key: string; priority: number; source_kind: string }

interface ProbeGroup {
	keyName: string
	list: { id: string }[]
	protocol: string
	elapsedMs: number
	error: string
	expanded: boolean
}

const props = defineProps<{ visible: boolean; initialStep?: number }>()
const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'created', id: number | string): void
}>()

const show = computed({
	get: () => props.visible,
	set: (v: boolean) => emit('update:visible', v),
})

const step = ref(0)
const submitting = ref(false)
const step1Ref = ref<FormInstance>()
const category = ref('basic')

const { pluginOptions, loadPluginOptions } = usePluginOptions()

const sourceKindOptions = [
	{ label: '未标注', value: 'unknown' },
	{ label: '官方直连', value: 'official' },
	{ label: '逆向/聚合', value: 'reverse' },
]
const statusOptions = [
	{ label: '启用', value: 'active' },
	{ label: '禁用', value: 'disabled' },
	{ label: '测试中', value: 'testing' },
]

function emptyKey(priority = 100): KeyDraft {
	return { name: '', api_key: '', priority, source_kind: 'unknown' }
}

const form = reactive({
	name: '',
	type: 1,
	base_url: '',
	base_url_type: '',
	keys: [emptyKey()] as KeyDraft[],
	priority: 0,
	weight: 100,
	max_concurrency: 100,
	tier: 'primary',
	strict_capacity: false,
	test_model: '',
	remark: '',
	status: 'active',
	use_proxy: false,
	plugin_key: '',
	web_search_to_google_search: false,
})

const typeOptions = computed(() => filterTypeOptionsByCategory(category.value))

const step1Rules = computed(() => ({
	name: [{ required: true, message: '请输入渠道名称' }],
	type: [{ required: true, message: '请选择供应商类型' }],
	...(form.type === 43 ? { plugin_key: [{ required: true, message: '请选择绑定的插件' }] } : {}),
}))

// 分类切换：当前类型不在分类内时回落到首个选项，避免下拉与选中值不一致
watch(category, () => {
	if (!typeOptions.value.some(o => o.value === form.type)) {
		form.type = typeOptions.value[0]?.value ?? 1
	}
})
watch(() => form.type, (t) => {
	if (t !== 43) form.plugin_key = ''
	else loadPluginOptions()
})

function reset() {
	Object.assign(form, {
		name: '', type: 1, base_url: '', base_url_type: '',
		keys: [emptyKey()],
		priority: 0, weight: 100, max_concurrency: 100, tier: 'primary',
		strict_capacity: false, test_model: '', remark: '', status: 'active',
		use_proxy: false, plugin_key: '', web_search_to_google_search: false,
	})
	category.value = 'basic'
	step.value = 0
	probeGroups.value = []
	pasteOpen.value = false
	pasteText.value = ''
}

const validKeys = computed(() => form.keys.filter(k => k.api_key.trim()))

function addKey() {
	const prev = form.keys[form.keys.length - 1]
	const next = (prev?.priority ?? 100) - 10
	form.keys.push(emptyKey(next > 0 ? next : 0))
}

function removeKey(i: number) {
	form.keys.splice(i, 1)
}

// === 批量粘贴 ===
const pasteOpen = ref(false)
const pasteText = ref('')

function looksLikeKey(s: string): boolean {
	if (s.length < 16) return false
	return /^(sk-|ak-|xai-|AIza|Bearer[\s-])/i.test(s) || /^[A-Za-z0-9_\-.]{20,}$/.test(s)
}

function applyPaste() {
	const lines = pasteText.value.split(/\r?\n/).map(s => s.trim()).filter(Boolean)
	const parsed: KeyDraft[] = []
	for (const line of lines) {
		// 支持「名称,密钥」「名称 密钥」「密钥」三种写法
		const parts = line.split(/[,\t]|\s+/).filter(Boolean)
		let name = ''
		let key = ''
		if (parts.length === 1) {
			key = parts[0]
		} else if (looksLikeKey(parts[0])) {
			key = parts[0]
			name = parts.slice(1).join(' ')
		} else {
			key = parts[parts.length - 1]
			name = parts.slice(0, -1).join(' ')
		}
		if (!key) continue
		parsed.push({ name, api_key: key, priority: 100 - parsed.length * 10, source_kind: 'unknown' })
	}
	if (!parsed.length) {
		Message.warning('没有解析出可用的密钥')
		return
	}
	form.keys = parsed
	pasteOpen.value = false
	pasteText.value = ''
	Message.success(`已解析 ${parsed.length} 个 Key，请核对名称与优先级`)
}

// === 步骤流转 ===
async function next() {
	if (step.value === 0) {
		const err = await step1Ref.value?.validate()
		if (err) return
		step.value = 1
		return
	}
	if (step.value === 1) {
		if (validKeys.value.length === 0) {
			Message.warning('请至少填写一个 API Key')
			return
		}
		const seen = new Set<string>()
		for (const k of validKeys.value) {
			const name = k.name.trim()
			if (!name) continue
			if (seen.has(name)) {
				Message.warning(`Key 名称重复：${name}`)
				return
			}
			seen.add(name)
		}
		step.value = 2
		void probeModels()
	}
}

// === 模型探测 ===
const probing = ref(false)
const probeGroups = ref<ProbeGroup[]>([])

const totalModels = computed(() => probeGroups.value.reduce((n, g) => n + g.list.length, 0))
const failedGroups = computed(() => probeGroups.value.filter(g => !!g.error).length)

async function probeModels() {
	const items = validKeys.value
	probeGroups.value = []
	if (!items.length) return
	probing.value = true
	const results: ProbeGroup[] = new Array(items.length)
	let cursor = 0

	// 3 并发：单个渠道通常 1-4 个分组，够快；再多也避免把上游打限流
	const worker = async () => {
		while (cursor < items.length) {
			const i = cursor++
			const k = items[i]
			const keyName = k.name.trim() || `分组${i + 1}`
			try {
				// use_proxy 必须随探测传入：渠道尚未创建，后端读不到其 settings，
				// 不传则创建前探测恒为直连（国内访问官方域名会失败）
				const res: any = await request.post('/admin/channels/probe_models', {
					type: form.type,
					base_url: form.base_url,
					api_key: k.api_key.trim(),
					use_proxy: form.use_proxy,
				})
				// 拦截器返回完整 axios response：载荷在 res.data.data（见 useChannelKeys.payloadOf）。
				// 写成 res?.data 拿到的是信封 {code,message,data}，d.list 恒为 undefined
				// → 每组都渲染成「0 个模型」，上游明明返回了列表
				const d = payloadOf(res)
				results[i] = {
					keyName,
					list: Array.isArray(d.list) ? d.list : [],
					protocol: d.protocol || '',
					elapsedMs: d.elapsed_ms || 0,
					error: d.error || '',
					expanded: false,
				}
			} catch {
				results[i] = { keyName, list: [], protocol: '', elapsedMs: 0, error: '请求失败，请检查网络或域名', expanded: false }
			}
		}
	}
	try {
		await Promise.all([worker(), worker(), worker()])
	} finally {
		probeGroups.value = results.filter(Boolean)
		probing.value = false
	}
}

// === 提交 ===
async function submit() {
	if (validKeys.value.length === 0) {
		Message.warning('请至少填写一个 API Key')
		step.value = 1
		return
	}
	submitting.value = true
	try {
		const keys = validKeys.value.map((k, i) => ({
			// 名称留空时前端补一个：创建后要按名称把探测结果对回 Key ID
			name: k.name.trim() || `分组${i + 1}`,
			api_key: k.api_key.trim(),
			priority: k.priority ?? 0,
			source_kind: k.source_kind || 'unknown',
		}))
		const { keys: _keys, ...rest } = form
		const res: any = await request.post('/admin/channels', { ...rest, keys })
		// 同上的信封取值：写成 res?.data?.id 恒为 undefined → 探测结果永远不导入，
		// 渠道建出来但一个模型都没有（模型预览页还显示着 N 个模型，落差更迷惑）
		const id = payloadOf(res).id as number | undefined
		Message.success(`渠道已创建（${keys.length} 个 Key）`)
		if (id && totalModels.value > 0) {
			await importModels(id)
		}
		emit('created', id)
		show.value = false
	} catch {
		// 拦截器已提示；失败不关弹窗，运营可修改后重试
	} finally {
		submitting.value = false
	}
}

/**
 * 创建后把探测结果按「Key 名称」对回真实的 Key ID 并导入。
 * 名称在创建前已保证唯一（重名被拦截、空名自动补「分组N」），所以能一一对上；
 * 导入失败不回滚渠道——渠道本身是有效的，模型可以在详情页重新拉取。
 */
async function importModels(channelId: number | string) {
	try {
		// 拦截器返回完整 axios response：载荷在 res.data.data（见 useChannelKeys.payloadOf）。
		// 此前少取一层 → remote 恒为空 → 按名称对不上 Key → 导入静默跳过，渠道建出来却没有模型
		const res: any = await request.get(`/admin/channels/${channelId}/keys`)
		const remote: { id: number; name: string }[] = payloadOf(res).list ?? []
		let imported = 0
		let failedGroups = 0
		for (const g of probeGroups.value) {
			if (!g.list.length) continue
			const target = remote.find(k => k.name === g.keyName)
			if (!target) {
				failedGroups++
				continue
			}
			try {
				await request.put(`/admin/channels/${channelId}/abilities`, {
					merge_mode: true,
					key_id: target.id,
					abilities: g.list.map(m => ({ model_name: m.id, upstream_model: m.id })),
				})
				imported += g.list.length
			} catch {
				failedGroups++
			}
		}
		if (imported > 0) Message.success(`已导入 ${imported} 个模型到模型目录`)
		if (failedGroups > 0) Message.warning(`${failedGroups} 个分组的模型导入失败，可在渠道详情页重新拉取`)
	} catch {
		Message.warning('渠道已创建，但模型导入失败，可进详情页重新拉取')
	}
}

// 打开时重置。必须放在所有状态定义之后并 immediate：
// 组件常驻，首次挂载时 visible 已是 true，不 immediate 就漏掉第一次重置；
// 而 reset() 会清空 keys / probeGroups / pasteText，提前执行会命中尚未初始化的 ref（TDZ）。
watch(() => props.visible, (v) => {
	if (v) {
		reset()
		// initialStep 仅供独立预览/调试直接落到某一步（生产入口不传）
		if (props.initialStep && props.initialStep > 0) step.value = Math.min(props.initialStep, 2)
	}
}, { immediate: true })

function close() {
	show.value = false
}
</script>

<style scoped>
/* admin 未覆盖 Arco 主题变量：ASteps 的当前步骤、RadioGroup 选中态默认是 arcoblue 蓝，
   会和页面 teal 品牌色打架。局部声明（值必须是 RGB 三元组，Arco 内部按 rgb(var()) 读）。 */
/* 必须包一层普通元素：Arco 内部读的是 rgb(var(--primary-6))，
   而 AModal 的 class 不保证落到可继承的节点上。 */
.wizard-inner {
	--primary-5: 20, 184, 166;
	--primary-6: 13, 148, 136;
	--primary-7: 15, 118, 110;
}
/* 弹窗宽度是 min(880px, 100vw-32px)，不能用视口断点做响应式；
   所有栅格用固定 + minmax(0,1fr)，保证 Windows 150% 缩放下不溢出。 */
.wizard-steps {
	margin-bottom: 20px;
}
.wizard-body {
	min-height: 320px;
}
.capsules {
	display: flex;
	align-items: center;
	gap: 10px;
	margin-bottom: 14px;
}
.capsules__label {
	font-size: 13px;
	color: var(--color-text-3);
}
.base-url-row {
	display: flex;
	gap: 8px;
	width: 100%;
}
.advanced {
	margin-top: 4px;
}
.advanced :deep(.arco-collapse-item-content-box) {
	padding-left: 0;
	padding-right: 0;
}
.hint {
	font-size: 12px;
	color: var(--color-text-3);
	line-height: 1.6;
}
.key-row {
	display: grid;
	grid-template-columns: 10rem minmax(0, 1fr) 5.5rem 6.5rem auto;
	align-items: center;
	gap: 8px;
	margin-bottom: 8px;
}
.key-priority,
.key-source {
	width: 100%;
}
.key-actions {
	display: flex;
	align-items: center;
	gap: 12px;
	flex-wrap: wrap;
	margin-top: 4px;
}
.paste-box {
	margin-top: 12px;
	padding: 12px;
	border: 0.5px dashed var(--color-border-2);
	border-radius: 8px;
}
.paste-actions {
	display: flex;
	align-items: center;
	gap: 10px;
	margin-top: 8px;
}
.probe-loading {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 10px;
	padding: 60px 0;
	color: var(--color-text-3);
	font-size: 13px;
}
.probe-group {
	border: 1px solid var(--color-border-1);
	border-radius: 8px;
	padding: 10px 12px;
	margin-bottom: 8px;
}
.probe-head {
	display: flex;
	align-items: center;
	gap: 8px;
}
.probe-name {
	font-weight: 500;
	font-size: 13px;
}
.probe-meta {
	font-size: 12px;
	color: var(--color-text-3);
}
.probe-error {
	margin-top: 6px;
	font-size: 12px;
	color: rgb(var(--danger-6));
	line-height: 1.6;
	word-break: break-all;
}
.probe-models {
	display: flex;
	flex-wrap: wrap;
	gap: 6px;
	margin-top: 8px;
	max-height: 220px;
	overflow-y: auto;
}
.probe-chip {
	font-family: var(--font-mono, monospace);
	font-size: 11px;
	padding: 2px 6px;
	border-radius: 4px;
	background: var(--color-fill-2);
	color: var(--color-text-2);
}
.probe-summary {
	margin-top: 14px;
	padding: 10px 12px;
	border-radius: 6px;
	background: var(--color-fill-1);
	font-size: 12px;
	line-height: 1.8;
	color: var(--color-text-2);
}
.probe-warn {
	color: rgb(var(--warning-6));
}
.wizard-footer {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-top: 18px;
	padding-top: 14px;
	border-top: 1px solid var(--color-border-1);
}
/* 第一步没有「上一步」，用 margin-right:auto 让右侧按钮组始终贴右 */
.wizard-footer__back {
	margin-right: auto;
}
.wizard-footer__right {
	display: flex;
	gap: 8px;
	margin-left: auto;
}
</style>
