<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { NForm, NFormItem, NInput, NInputNumber, NDatePicker, NButton } from 'naive-ui'
import type { FormInst, FormRules } from 'naive-ui'
import BaseModal from '@/components/common/BaseModal.vue'
import Icon from '@/components/common/Icon.vue'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { tr } from '@/i18n'
import { displayCurrency, formatBilling } from '@/composables/useCurrency'

export interface ApiKeyData {
	id: number
	name: string
	expires_at: string | null
	rate_limit_qps: number | null
	rate_limit_concurrency: number | null
	ip_whitelist: string[] | null
	total_quota: number | null
	used_quota: number | null
}

const props = withDefaults(defineProps<{
	show: boolean
	mode: 'create' | 'edit'
	apiKey?: ApiKeyData | null
	projectId?: number
}>(), {
	apiKey: null,
	projectId: undefined,
})

const emit = defineEmits<{
	'update:show': [value: boolean]
	saved: []
}>()

const form = reactive({
	name: '',
	expires_at: null as number | null,
	rate_limit_qps: null as number | null,
	rate_limit_concurrency: null as number | null,
	ip_whitelist_text: '',
	total_quota: null as number | null,
})
const formRef = ref<FormInst | null>(null)
const rules: FormRules = {
	name: [{ required: true, message: tr('layout.apiKey.errNameRequired'), trigger: ['input', 'blur'] }],
}
const loading = ref(false)
const createdKey = ref('')

// Model selection
interface ModelItem {
	id: number
	model_id: string
	model_name: string
	category: string
}
const allModels = ref<ModelItem[]>([])
const selectedModelNames = ref<string[]>([])
const modelSearch = ref('')

// 分类显示名：键保持枚举原值，未知分类回退原值展示
const categoryLabel: Record<string, string> = {
	chat: tr('layout.modelCategory.chat'),
	embedding: tr('layout.modelCategory.embedding'),
	image: tr('layout.modelCategory.image'),
	audio: tr('layout.modelCategory.audio'),
	video: tr('layout.modelCategory.video'),
	rerank: tr('layout.modelCategory.rerank'),
}
const categoryBadgeClass: Record<string, string> = {
	chat: 'badge-primary',
	embedding: 'badge-purple',
	image: 'badge-warning',
	audio: 'badge-success',
	video: 'badge-purple',
	rerank: 'badge-gray',
}

const filteredModels = computed(() => {
	if (!modelSearch.value) return allModels.value
	const q = modelSearch.value.toLowerCase()
	return allModels.value.filter(
		m => m.model_id.toLowerCase().includes(q) || m.model_name.toLowerCase().includes(q)
	)
})

const groupedFilteredModels = computed(() => {
	const groups: Record<string, ModelItem[]> = {}
	for (const m of filteredModels.value) {
		const cat = m.category || 'other'
		if (!groups[cat]) groups[cat] = []
		groups[cat].push(m)
	}
	return groups
})

function toggleModelName(modelId: string) {
	const idx = selectedModelNames.value.indexOf(modelId)
	if (idx >= 0) {
		selectedModelNames.value.splice(idx, 1)
	} else {
		selectedModelNames.value.push(modelId)
	}
}

function selectAllModels() {
	selectedModelNames.value = allModels.value.map(m => m.model_id)
}

function clearAllModels() {
	selectedModelNames.value = []
}

async function fetchAllModels() {
	try {
		const res: any = await request.get('/tenant/models')
		const raw = res.data?.data
		allModels.value = Array.isArray(raw) ? raw : (raw?.list || [])
	} catch {
		allModels.value = []
	}
}

// 过期时间：内部以时间戳存储，提交/回填时与后端字符串互转
function pad2(n: number): string {
	return String(n).padStart(2, '0')
}
function tsToLocalInput(ts: number): string {
	const d = new Date(ts)
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}T${pad2(d.getHours())}:${pad2(d.getMinutes())}`
}
function parseToTs(s: string | null): number | null {
	if (!s) return null
	const v = new Date(s.replace(' ', 'T')).getTime()
	return Number.isNaN(v) ? null : v
}

// NDatePicker 面板快捷选项（label 直接作为对象键，用翻译后的字符串作键）
const expiresShortcuts = {
	[tr('layout.apiKey.shortcut1Day')]: () => Date.now() + 24 * 60 * 60 * 1000,
	[tr('layout.apiKey.shortcut1Week')]: () => Date.now() + 7 * 24 * 60 * 60 * 1000,
	[tr('layout.apiKey.shortcut1Month')]: () => Date.now() + 30 * 24 * 60 * 60 * 1000,
}

function copyKey() {
	if (!createdKey.value) return
	navigator.clipboard.writeText(createdKey.value).then(() => {
		toast.success(tr('layout.apiKey.copied'))
	})
}

function resetForm() {
	form.name = ''
	form.expires_at = null
	form.rate_limit_qps = null
	form.rate_limit_concurrency = null
	form.ip_whitelist_text = ''
	form.total_quota = null
	selectedModelNames.value = []
	modelSearch.value = ''
	createdKey.value = ''
}

function parseIPWhitelist(): string[] {
	return form.ip_whitelist_text
		.split(/[\n,]/)
		.map(item => item.trim())
		.filter(Boolean)
}

function isNonNegativeNumber(value: number | null): value is number {
	return typeof value === 'number' && Number.isFinite(value) && value >= 0
}

function applyLimitFields(body: Record<string, any>) {
	if (isNonNegativeNumber(form.rate_limit_qps)) {
		body.rate_limit_qps = form.rate_limit_qps
	}
	if (isNonNegativeNumber(form.rate_limit_concurrency)) {
		body.rate_limit_concurrency = form.rate_limit_concurrency
	}
	if (isNonNegativeNumber(form.total_quota)) {
		body.total_quota = form.total_quota
	}
	body.ip_whitelist = parseIPWhitelist()
}

const modalTitle = computed(() => {
	if (props.mode === 'create') {
		return createdKey.value ? tr('layout.apiKey.createdTitle') : (props.projectId ? tr('layout.apiKey.createProjectTitle') : tr('layout.apiKey.createTitle'))
	}
	return props.projectId ? tr('layout.apiKey.editProjectTitle') : tr('layout.apiKey.editTitle')
})

// Load model scopes when editing
async function loadModelScopes(keyId: number) {
	try {
		const res: any = await request.get(`/tenant/api-keys/${keyId}/model-scopes`)
		selectedModelNames.value = res.data?.data?.model_names || []
	} catch {
		selectedModelNames.value = []
	}
}

// Watch show to init/reset form
watch(() => props.show, (val) => {
	if (val) {
		resetForm()
		fetchAllModels()
		if (props.mode === 'edit' && props.apiKey) {
			form.name = props.apiKey.name
			form.expires_at = parseToTs(props.apiKey.expires_at)
			form.rate_limit_qps = props.apiKey.rate_limit_qps
			form.rate_limit_concurrency = props.apiKey.rate_limit_concurrency
			form.ip_whitelist_text = (props.apiKey.ip_whitelist || []).join('\n')
			form.total_quota = props.apiKey.total_quota
			loadModelScopes(props.apiKey.id)
		}
	}
})

function handleClose() {
	emit('update:show', false)
}

async function handleSubmit() {
	try {
		await formRef.value?.validate()
	} catch {
		// 校验失败：错误信息已由 NFormItem 内联展示
		return
	}
	loading.value = true
	try {
		if (props.mode === 'create') {
			const body: any = {
				name: form.name,
				scope: 'full',
				model_names: selectedModelNames.value,
			}
			applyLimitFields(body)
			if (form.expires_at) body.expires_at = tsToLocalInput(form.expires_at)
			const url = props.projectId
				? `/tenant/projects/${props.projectId}/api-keys`
				: '/tenant/api-keys'
			const res: any = await request.post(url, body)
			createdKey.value = res.data?.data?.key || ''
		} else {
			const body: any = {
				name: form.name,
				model_names: selectedModelNames.value,
			}
			applyLimitFields(body)
			if (form.expires_at) body.expires_at = tsToLocalInput(form.expires_at)
			await request.put(`/tenant/api-keys/${props.apiKey!.id}`, body)
			toast.success(tr('layout.apiKey.updated'))
			emit('update:show', false)
		}
		emit('saved')
	} catch {
	} finally {
		loading.value = false
	}
}

const isFormMode = computed(() => {
	if (props.mode === 'create') return !createdKey.value
	return true
})
</script>

<template>
	<BaseModal
		:show="show"
		:title="modalTitle"
		width="wide"
		@close="handleClose"
	>
		<div v-if="isFormMode">
			<n-form ref="formRef" :model="form" :rules="rules" label-placement="top">
				<div class="grid grid-cols-1 items-start gap-x-4 sm:grid-cols-2">
					<n-form-item path="name" :label="$t('layout.apiKey.nameLabel')">
						<n-input
							v-model:value="form.name"
							:maxlength="64"
							clearable
							:placeholder="mode === 'create' ? $t('layout.apiKey.nameCreatePlaceholder') : $t('layout.apiKey.namePlaceholder')"
						/>
					</n-form-item>

					<n-form-item :label="$t('layout.apiKey.expiresLabel')">
						<n-date-picker
							v-model:value="form.expires_at"
							type="datetime"
							clearable
							:format="'yyyy-MM-dd HH:mm'"
							:shortcuts="expiresShortcuts"
							:actions="['clear', 'confirm']"
							:placeholder="$t('layout.apiKey.expiresPlaceholder')"
							style="width: 100%"
						/>
					</n-form-item>
				</div>

				<n-form-item :label="$t('layout.apiKey.modelsLabel')">
					<div class="w-full">
						<p class="mb-2 text-xs text-ink-3">{{ $t('layout.apiKey.modelsHint') }}</p>
						<div class="mb-2 flex items-center gap-2">
							<div class="flex-1">
								<n-input v-model:value="modelSearch" clearable :placeholder="$t('layout.apiKey.searchPlaceholder')">
									<template #prefix>
										<Icon name="search" size="sm" class="text-ink-3" />
									</template>
								</n-input>
							</div>
							<n-button size="small" secondary @click="selectAllModels">{{ $t('layout.apiKey.selectAll') }}</n-button>
							<n-button size="small" secondary @click="clearAllModels">{{ $t('layout.apiKey.clearAll') }}</n-button>
						</div>
						<div class="max-h-60 overflow-y-auto divide-y divide-line rounded-xl border border-line">
							<template v-for="(items, cat) in groupedFilteredModels" :key="cat">
								<div class="sticky top-0 px-4 py-2 bg-surface-2 text-xs font-semibold text-ink-3 uppercase tracking-wider">
									{{ categoryLabel[cat as string] || cat }}
									<span class="text-ink-weak">({{ items.length }})</span>
								</div>
								<label
									v-for="m in items"
									:key="m.id"
									class="flex cursor-pointer items-center gap-3 px-4 py-2 hover:bg-surface-2"
								>
									<input
										type="checkbox"
										:checked="selectedModelNames.includes(m.model_id)"
										@change="toggleModelName(m.model_id)"
										class="h-4 w-4 rounded border-line-strong text-primary-500 focus:ring-primary-500/30"
									/>
									<div class="min-w-0 flex-1">
										<p class="truncate text-sm font-medium text-ink">{{ m.model_name || m.model_id }}</p>
										<p class="truncate font-mono text-xs text-ink-3">{{ m.model_id }}</p>
									</div>
									<span class="badge shrink-0" :class="categoryBadgeClass[m.category] || 'badge-gray'">
										{{ categoryLabel[m.category] || m.category }}
									</span>
								</label>
							</template>
							<div v-if="filteredModels.length === 0" class="px-4 py-6 text-center text-sm text-ink-3">
								{{ $t('layout.apiKey.noMatch') }}
							</div>
						</div>
						<p class="mt-1 text-xs text-ink-3">
							{{ $t('layout.apiKey.selectedPrefix') }} <span class="font-medium text-ink-2">{{ selectedModelNames.length }}</span> {{ $t('layout.apiKey.selectedSuffix') }}
							<template v-if="selectedModelNames.length === 0">{{ $t('layout.apiKey.unlimitedHint') }}</template>
						</p>
					</div>
				</n-form-item>

					<div class="grid grid-cols-1 gap-x-4 sm:grid-cols-3">
						<n-form-item :label="$t('layout.apiKey.qpsLabel')" class="!mb-0">
							<n-input-number
								v-model:value="form.rate_limit_qps"
								:min="0"
								:show-button="false"
								clearable
								:placeholder="$t('layout.apiKey.qpsPlaceholder')"
								style="width: 100%"
							/>
						</n-form-item>
						<n-form-item :label="$t('layout.apiKey.concurrencyLabel')" class="!mb-0">
							<n-input-number
								v-model:value="form.rate_limit_concurrency"
								:min="0"
								:show-button="false"
								clearable
								:placeholder="$t('layout.apiKey.unlimitedZero')"
								style="width: 100%"
							/>
						</n-form-item>
						<n-form-item :label="$t('layout.apiKey.totalQuotaLabel', { currency: displayCurrency })" class="!mb-0">
							<n-input-number
								v-model:value="form.total_quota"
								:min="0"
								:show-button="false"
								clearable
								:placeholder="$t('layout.apiKey.unlimitedZero')"
								style="width: 100%"
							/>
						</n-form-item>
					</div>
					<p v-if="apiKey && apiKey.used_quota" class="input-hint mb-2">{{ $t('layout.apiKey.usedQuota', { amount: formatBilling(apiKey.used_quota, 4) }) }}</p>

					<n-form-item :label="$t('layout.apiKey.ipWhitelistLabel')">
						<div class="w-full">
							<n-input
								v-model:value="form.ip_whitelist_text"
								type="textarea"
								:rows="3"
								:placeholder="$t('layout.apiKey.ipWhitelistPlaceholder')"
							/>
							<p class="input-hint">{{ $t('layout.apiKey.ipWhitelistHint') }}</p>
						</div>
					</n-form-item>
			</n-form>
		</div>

		<div v-else class="space-y-4">
			<div class="flex items-center gap-3 mb-2">
				<div class="h-10 w-10 rounded-full bg-emerald-100 flex items-center justify-center flex-shrink-0">
					<Icon name="checkCircle" size="md" class="text-emerald-600" />
				</div>
				<div>
					<p class="text-sm text-ink-3">{{ $t('layout.apiKey.saveKeyHint') }}</p>
				</div>
			</div>
			<div class="p-3 bg-gray-900 rounded-xl">
				<p class="text-sm font-mono text-emerald-400 break-all select-all">{{ createdKey }}</p>
			</div>
			<button @click="copyKey" class="btn btn-primary w-full">
				<Icon name="copy" size="sm" />
				{{ $t('layout.apiKey.copyKey') }}
			</button>
		</div>

			<template #footer>
				<template v-if="mode === 'create' && !createdKey">
					<div class="flex items-center justify-end gap-2">
						<button @click="handleClose" class="btn btn-secondary">{{ $t('common.action.cancel') }}</button>
						<button @click="handleSubmit" :disabled="loading" class="btn btn-primary">
							{{ loading ? $t('layout.apiKey.creating') : $t('layout.apiKey.create') }}
						</button>
					</div>
				</template>
				<template v-else-if="mode === 'create' && createdKey">
					<button @click="handleClose" class="btn btn-secondary w-full">{{ $t('layout.apiKey.done') }}</button>
				</template>
				<template v-else>
					<div class="flex items-center justify-end gap-2">
						<button @click="handleClose" class="btn btn-secondary">{{ $t('common.action.cancel') }}</button>
						<button @click="handleSubmit" :disabled="loading" class="btn btn-primary">
							{{ loading ? $t('layout.apiKey.saving') : $t('layout.apiKey.save') }}
						</button>
					</div>
				</template>
			</template>
	</BaseModal>
</template>