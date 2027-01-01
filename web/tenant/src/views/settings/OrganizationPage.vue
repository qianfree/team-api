<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { NInput } from 'naive-ui'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import Icon from '@/components/common/Icon.vue'
import BaseModal from '@/components/common/BaseModal.vue'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { formatBilling } from '@/composables/useCurrency'
import { tr } from '@/i18n'

const authStore = useTenantAuthStore()

const loading = ref(false)
const orgInfo = ref<any>(null)

const editingName = ref(false)
const nameForm = reactive({
	name: '',
})
const nameSaving = ref(false)

// 团队功能激活/管理
const teamForm = reactive({
	name: '',
	code: '',
})
const teamSaving = ref(false)
const codeError = ref('')
const teamNameError = ref('')

const showTransferModal = ref(false)
const transferForm = reactive({
	new_owner_id: '',
	password: '',
})
const transferLoading = ref(false)

// 审计设置
const auditLevel = ref('masked')
const auditLoading = ref(false)
const auditSaving = ref(false)

// 审计级别选项必须与后端可写值全集一致（internal/logic/tenant/audit_config.go 的
// AuditLevelFull / FullText / Masked / QuestionOnly / None）。此前这里漏了 `full`，
// 又在 fetchAuditConfig 里把 `full` 映射成 `full_text`，导致：① 本页展示的当前级别
// 本身就是错的；② 在「审计设置」页选了「完整记录」后回到本页点一次「保存配置」，
// 会把租户的审计级别静默降级为 full_text。选项与 AuditConfigPage.vue 保持一致。
const auditLevelOptions = [
	{ label: tr('settings.audit.full'), value: 'full', desc: tr('settings.audit.fullDesc') },
	{ label: tr('settings.audit.fullText'), value: 'full_text', desc: tr('settings.audit.fullTextDesc') },
	{ label: tr('settings.audit.masked'), value: 'masked', desc: tr('settings.audit.maskedDesc') },
	{ label: tr('settings.audit.questionOnly'), value: 'question_only', desc: tr('settings.audit.questionOnlyDesc') },
	{ label: tr('settings.audit.metaOnly'), value: 'meta_only', desc: tr('settings.audit.metaOnlyDesc') },
	{ label: tr('settings.audit.none'), value: 'none', desc: tr('settings.audit.noneDesc') },
]

const statusLabel: Record<string, string> = {
	active: tr('settings.organization.statusActive'),
	suspended: tr('settings.organization.statusSuspended'),
	trial: tr('settings.organization.statusTrial'),
}

const statusBadgeClass: Record<string, string> = {
	active: 'badge-success',
	suspended: 'badge-warning',
	trial: 'badge-primary',
}

async function fetchOrgInfo() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/organization')
		orgInfo.value = res.data.data
		nameForm.name = res.data?.data?.name || ''
		teamForm.name = res.data?.data?.name || ''
		teamForm.code = res.data?.data?.code || ''
		// 同步登录态缓存的团队功能状态：本页实时数据显示「已启用」时，
		// 若不回写 store，SPA 跳到成员管理仍按旧快照显示「团队功能未启用」
		authStore.refreshOrgInfo().catch(() => {})
	} catch {
		// silent
	} finally {
		loading.value = false
	}
}

async function saveName() {
	const name = nameForm.name.trim()
	if (!name) return
	if (calcOrgNameWidth(name) > ORG_NAME_MAX_WIDTH) {
		toast.error(tr('settings.organization.errNameLimit'))
		return
	}

	nameSaving.value = true
	try {
		await request.put('/tenant/organization', { name })
		if (orgInfo.value) {
			orgInfo.value.name = name
		}
		// 同步 store 并持久化（refreshOrgInfo 内部 persist），否则刷新页面会回退到旧名称
		await authStore.refreshOrgInfo()
		editingName.value = false
	} catch {
	} finally {
		nameSaving.value = false
	}
}

function cancelEditName() {
	nameForm.name = orgInfo.value?.name || ''
	editingName.value = false
}

// 组织名称显示宽度：汉字算 2、其余算 1，上限 16（与后端一致：汉字最多 8 个，字母最多 16 个）
const ORG_NAME_MAX_WIDTH = 16
function calcOrgNameWidth(val: string): number {
	let w = 0
	for (const ch of val) {
		// 汉字宽度判定正则（非界面文案）
		w += /[一-鿿]/.test(ch) ? 2 : 1 // i18n-ignore: 汉字宽度正则
	}
	return w
}

// 组织代码格式校验：3-30 位，小写字母/数字/连字符，字母数字开头结尾
function validateTeamCode(val: string): boolean {
	if (!val.trim()) {
		codeError.value = tr('settings.organization.errCodeRequired')
		return false
	}
	if (!/^[a-z0-9][a-z0-9-]*[a-z0-9]$/.test(val) || val.length < 3 || val.length > 30) {
		codeError.value = tr('settings.organization.codeHint')
		return false
	}
	codeError.value = ''
	return true
}

// 启用团队功能：同时设置组织名称和组织代码（首次激活，后端置 team_enabled=true）
async function enableTeam() {
	const name = teamForm.name.trim()
	if (!name) {
		toast.error(tr('settings.organization.errNameRequired'))
		return
	}
	if (calcOrgNameWidth(name) > ORG_NAME_MAX_WIDTH) {
		teamNameError.value = tr('settings.organization.nameHint')
		return
	}
	teamNameError.value = ''
	if (!validateTeamCode(teamForm.code)) return
	teamSaving.value = true
	try {
		await request.put('/tenant/organization', { name: teamForm.name, code: teamForm.code })
		toast.success(tr('settings.organization.enabledToast'))
		await fetchOrgInfo()
		await authStore.refreshOrgInfo()
	} catch {
	} finally {
		teamSaving.value = false
	}
}

async function handleTransferOwnership() {
	if (!transferForm.new_owner_id.trim() || !transferForm.password.trim()) return

	transferLoading.value = true
	try {
		await request.post('/tenant/organization/transfer', {
			new_owner_id: Number(transferForm.new_owner_id),
			password: transferForm.password,
		})
		showTransferModal.value = false
		transferForm.new_owner_id = ''
		transferForm.password = ''
		fetchOrgInfo()
	} catch {
	} finally {
		transferLoading.value = false
	}
}

async function fetchAuditConfig() {
	auditLoading.value = true
	try {
		const res: any = await request.get('/tenant/audit/config')
		const data = res.data?.data
		// 原样回填，不做任何降级映射（见上方 auditLevelOptions 的说明）
		auditLevel.value = data?.audit_level || 'masked'
	} catch {
	} finally {
		auditLoading.value = false
	}
}

async function saveAuditConfig() {
	auditSaving.value = true
	try {
		await request.put('/tenant/audit/config', { audit_level: auditLevel.value })
		toast.success(tr('settings.organization.auditSaved'))
	} catch {
	} finally {
		auditSaving.value = false
	}
}

// 等级权益
const levelBenefitsLoading = ref(false)
const levelBenefits = ref<any>(null)

function formatMembers(val: number) {
	return val === 0 ? tr('settings.organization.unlimited') : String(val)
}

function formatConcurrency(val: number) {
	return val === 0 ? tr('settings.organization.unlimited') : String(val)
}

function formatDiscount(multiplier: number) {
	if (multiplier >= 1) return tr('settings.organization.noDiscount')
	const discount = Math.round((1 - multiplier) * 100)
	return discount === 0 ? tr('settings.organization.noDiscount') : tr('settings.organization.discountPercent', { n: discount })
}

// 升级门槛属 bil 层（本位币），直显 + 本位币符号
function formatThreshold(val: number) {
	if (val === 0) return '—'
	return formatBilling(val, 2)
}

function getNextLevelThreshold() {
	if (!levelBenefits.value) return null
	const { current_level: cur, list } = levelBenefits.value
	const next = list.find((item: any) => item.level === cur + 1)
	return next ? next.cumulative_recharge_threshold : null
}

function getUpgradePercent() {
	if (!levelBenefits.value) return 0
	const curThreshold = levelBenefits.value.list.find(
		(item: any) => item.level === levelBenefits.value.current_level
	)?.cumulative_recharge_threshold || 0
	const nextThreshold = getNextLevelThreshold()
	if (!nextThreshold) return 100
	const range = nextThreshold - curThreshold
	if (range <= 0) return 100
	const progress = levelBenefits.value.cumulative_recharge - curThreshold
	return Math.min(Math.round((progress / range) * 100), 100)
}

async function fetchLevelBenefits() {
	levelBenefitsLoading.value = true
	try {
		const res: any = await request.get('/tenant/level-benefits')
		levelBenefits.value = res.data?.data || null
	} catch {
		// silent
	} finally {
		levelBenefitsLoading.value = false
	}
}

onMounted(() => {
	fetchOrgInfo()
	fetchAuditConfig()
	fetchLevelBenefits()
})
</script>

<template>
	<div class="space-y-6">
		<!-- Page Header -->
		<div class="page-header">
			<h1 class="page-title">{{ $t('route.organization.title') }}</h1>
			<p class="page-description">{{ $t('settings.organization.description') }}</p>
		</div>

		<!-- Skeleton -->
		<div v-if="loading" class="card p-6 space-y-4">
			<div class="skeleton h-5 w-24 mb-4"></div>
			<div class="grid grid-cols-1 md:grid-cols-2 gap-y-5 gap-x-8">
				<div v-for="i in 4" :key="i">
					<div class="skeleton h-4 w-16 mb-2"></div>
					<div class="skeleton h-5 w-32"></div>
				</div>
			</div>
		</div>

		<!-- Team Feature Card（团队功能激活/管理）-->
		<div v-if="orgInfo" class="card">
			<div class="card-header">
				<div class="flex items-center justify-between">
					<div>
						<h2 class="font-semibold text-ink">{{ $t('settings.organization.teamTitle') }}</h2>
						<p class="text-sm text-ink-3 mt-0.5">{{ $t('settings.organization.teamDesc') }}</p>
					</div>
					<span class="badge" :class="orgInfo.team_enabled ? 'badge-success' : 'badge-gray'">
						{{ orgInfo.team_enabled ? $t('settings.organization.teamEnabled') : $t('settings.organization.teamNotEnabled') }}
					</span>
				</div>
			</div>
			<div class="card-body space-y-4">
				<!-- 个人模式：激活表单 -->
				<template v-if="!orgInfo.team_enabled">
					<div class="rounded-xl bg-amber-50 border border-amber-200 p-4 flex items-start gap-3">
						<Icon name="exclamationTriangle" size="md" class="text-amber-600 flex-shrink-0 mt-0.5" />
						<div class="text-sm text-amber-800">
							{{ $t('settings.organization.personalModeNotice') }}
							<code class="code">{{ $t('settings.organization.loginFormat') }}</code>
							{{ $t('settings.organization.enabledNoticeSuffix') }}
						</div>
					</div>

					<div class="grid grid-cols-1 md:grid-cols-2 gap-4">
						<div>
							<label class="input-label">{{ $t('settings.organization.nameLabel') }}</label>
							<n-input
								v-model:value="teamForm.name"
								type="text"
								:placeholder="$t('settings.organization.namePlaceholder')"
								:status="teamNameError ? 'error' : undefined"
								@update:value="teamNameError = ''"
							/>
							<!-- naive-ui 的 NInput 没有 feedback 插槽（它只渲染 default/prefix/suffix/
							     separator/count/clear-icon，feedback 只存在于 n-form-item），
							     写在 n-input 里是静默 no-op：只有红框生效、原因一个字都不显示。
							     故提示改为输入框的兄弟节点。有错误时用错误文案顶替常规提示，
							     避免上下两条提示同时出现。 -->
							<p v-if="teamNameError" class="input-error-text">{{ teamNameError }}</p>
							<p v-else class="input-hint">{{ $t('settings.organization.nameHint') }}</p>
						</div>
						<div>
							<label class="input-label">{{ $t('settings.organization.codeLabel') }}</label>
							<n-input
								v-model:value="teamForm.code"
								type="text"
								:placeholder="$t('settings.organization.codePlaceholder')"
								:status="codeError ? 'error' : undefined"
								@update:value="codeError = ''"
							/>
							<!-- 同组织名称：提示挂兄弟节点，错误时顶替常规提示 -->
							<p v-if="codeError" class="input-error-text">{{ codeError }}</p>
							<p v-else class="input-hint">{{ $t('settings.organization.codeHint') }}</p>
						</div>
					</div>

					<div class="flex justify-end">
						<button class="btn btn-primary" :disabled="teamSaving" @click="enableTeam">
							{{ teamSaving ? $t('settings.organization.ening') : $t('settings.organization.enable') }}
						</button>
					</div>
				</template>

				<!-- 团队模式：组织代码只读（启用后不可修改） -->
				<template v-else>
					<div class="rounded-xl bg-emerald-50 border border-emerald-200 p-4 flex items-start gap-3">
						<Icon name="checkCircle" size="md" class="text-emerald-600 flex-shrink-0 mt-0.5" />
						<div class="text-sm text-emerald-800">
							{{ $t('settings.organization.enabledNoticePrefix') }}
							<code class="code">{{ $t('settings.organization.loginAccount', { code: orgInfo.code }) }}</code>
							{{ $t('settings.organization.enabledNoticeSuffix') }}
						</div>
					</div>

					<div>
						<p class="input-label">{{ $t('settings.organization.codeLabel') }}</p>
						<div class="flex items-center gap-2">
							<span class="badge badge-gray font-mono">{{ orgInfo.code }}</span>
							<span class="input-hint">{{ $t('settings.organization.codeLockedHint') }}</span>
						</div>
					</div>
				</template>
			</div>
		</div>

		<!-- Organization Info Card -->
		<div v-if="orgInfo" class="card">
			<div class="card-header">
				<h2 class="font-semibold text-ink">{{ $t('settings.organization.detailsTitle') }}</h2>
			</div>
			<div class="card-body">
				<div class="grid grid-cols-1 md:grid-cols-2 gap-y-5 gap-x-8">
					<!-- Name -->
					<div>
						<p class="input-label">{{ $t('settings.organization.nameLabel') }}</p>
						<div v-if="!editingName" class="flex items-center gap-2">
							<span class="text-ink font-medium">{{ orgInfo.name }}</span>
							<button
								@click="editingName = true"
								class="text-primary-600 hover:text-primary-500 transition-colors"
								:aria-label="$t('settings.organization.editNameAria')"
							>
								<Icon name="edit" size="sm" />
							</button>
						</div>
						<div v-else class="flex items-center gap-2">
							<n-input
								v-model:value="nameForm.name"
								type="text"
								class="flex-1"
								@keyup.enter="saveName"
							/>
							<button
								@click="saveName"
								:disabled="nameSaving"
								class="btn btn-primary btn-sm"
							>
								{{ $t('settings.common.save') }}
							</button>
							<button
								@click="cancelEditName"
								class="btn btn-secondary btn-sm"
							>
								{{ $t('common.action.cancel') }}
							</button>
						</div>
					</div>

					<!-- Code -->
					<div>
						<p class="input-label">{{ $t('settings.organization.codeLabel') }}</p>
						<div class="flex items-center gap-2">
							<span v-if="orgInfo.team_enabled" class="badge badge-gray font-mono">{{ orgInfo.code }}</span>
							<template v-else>
								<span class="badge badge-gray">{{ $t('settings.organization.notSet') }}</span>
								<span class="input-hint">{{ $t('settings.organization.personalMode') }}</span>
							</template>
						</div>
					</div>

					<!-- Status -->
					<div>
						<p class="input-label">{{ $t('settings.organization.labelStatus') }}</p>
						<span
							class="badge"
							:class="statusBadgeClass[orgInfo.status] || 'badge-gray'"
						>
							{{ statusLabel[orgInfo.status] || orgInfo.status }}
						</span>
					</div>

					<!-- Level -->
					<div>
						<p class="input-label">{{ $t('settings.organization.labelLevel') }}</p>
						<span class="badge badge-primary">
							{{ orgInfo.level_name || 'LV' + orgInfo.level }}
						</span>
					</div>

					<!-- Member Count -->
					<div>
						<p class="input-label">{{ $t('settings.organization.labelMemberCount') }}</p>
						<span class="text-ink font-medium">{{ orgInfo.member_count || 0 }}</span>
						<span class="text-ink-3 text-sm">/ {{ orgInfo.max_members || '--' }}</span>
					</div>

					<!-- Created At -->
					<div>
						<p class="input-label">{{ $t('settings.organization.labelCreatedAt') }}</p>
						<span class="text-ink font-medium">{{ orgInfo.created_at || '--' }}</span>
					</div>
				</div>
			</div>
		</div>

		<!-- Level Benefits -->
		<div class="card">
			<div class="card-header">
				<h2 class="text-lg font-semibold text-ink">{{ $t('settings.organization.levelBenefitsTitle') }}</h2>
				<p class="text-sm text-ink-3 mt-0.5">{{ $t('settings.organization.levelBenefitsDesc') }}</p>
			</div>
			<div class="card-body space-y-5">
				<!-- Loading -->
				<div v-if="levelBenefitsLoading" class="space-y-3">
					<div class="skeleton h-10 w-full rounded-xl"></div>
					<div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
						<div v-for="i in 5" :key="i" class="skeleton h-40 rounded-xl"></div>
					</div>
				</div>

				<template v-else-if="levelBenefits">
					<!-- Summary Bar -->
					<div class="flex flex-col sm:flex-row items-start sm:items-center gap-3 p-4 rounded-xl bg-primary-50/60 border border-primary-100">
						<div class="flex items-center gap-2">
							<Icon name="shield" size="md" class="text-primary-600" />
							<span class="badge badge-primary text-sm font-semibold">
								{{ levelBenefits.current_level_name || 'LV' + levelBenefits.current_level }}
							</span>
						</div>
						<div class="flex items-center gap-2 text-sm text-ink-2">
							<Icon name="currencyDollar" size="sm" class="text-ink-3" />
							<span>{{ $t('settings.organization.cumulativeRecharge') }} <strong class="text-ink">{{ formatBilling(levelBenefits.cumulative_recharge, 2) }}</strong></span>
						</div>
						<div v-if="getNextLevelThreshold() !== null" class="flex-1 w-full sm:w-auto">
							<div class="flex items-center justify-between text-xs text-ink-3 mb-1">
								<span>{{ $t('settings.organization.upgradeProgress') }}</span>
								<span>{{ getUpgradePercent() }}%</span>
							</div>
							<div class="h-2 bg-primary-100 rounded-full overflow-hidden">
								<div
									class="h-full bg-gradient-to-r from-primary-400 to-primary-600 rounded-full transition-all duration-500"
									:style="{ width: getUpgradePercent() + '%' }"
								></div>
							</div>
							<p class="text-xs text-ink-3 mt-1">
								{{ $t('settings.organization.upgradeMore', { amount: formatBilling(getNextLevelThreshold()! - levelBenefits.cumulative_recharge, 2) }) }}
							</p>
						</div>
						<div v-else class="text-xs text-primary-600 font-medium">
							{{ $t('settings.organization.maxLevelReached') }}
						</div>
					</div>

					<!-- Level Grid -->
					<div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
						<div
							v-for="item in levelBenefits.list"
							:key="item.level"
							class="p-4 rounded-xl border-2 transition-all duration-200"
							:class="[
								item.level === levelBenefits.current_level
									? 'border-primary-500 bg-primary-50/50 shadow-glow'
									: 'border-line hover:border-line-strong',
							]"
						>
							<!-- Level Header -->
							<div class="flex items-center justify-between mb-3">
								<span class="text-sm font-semibold" :class="item.level === levelBenefits.current_level ? 'text-primary-700' : 'text-ink'">
									{{ item.name }}
								</span>
								<span
									v-if="item.level === levelBenefits.current_level"
									class="text-[10px] font-medium px-1.5 py-0.5 rounded-full bg-primary-500 text-white"
								>
									{{ $t('settings.organization.currentLevel') }}
								</span>
							</div>

							<!-- Benefits -->
							<div class="space-y-2.5">
								<div class="flex items-center gap-2">
									<Icon name="currencyDollar" size="xs" class="text-ink-3 flex-shrink-0" />
									<div>
										<p class="text-[10px] text-ink-3">{{ $t('settings.organization.thresholdLabel') }}</p>
										<p class="text-xs font-medium text-ink-2">{{ formatThreshold(item.cumulative_recharge_threshold) }}</p>
									</div>
								</div>
								<div class="flex items-center gap-2">
									<Icon name="users" size="xs" class="text-ink-3 flex-shrink-0" />
									<div>
										<p class="text-[10px] text-ink-3">{{ $t('settings.organization.membersLimit') }}</p>
										<p class="text-xs font-medium text-ink-2">{{ formatMembers(item.max_members) }}</p>
									</div>
								</div>
								<div class="flex items-center gap-2">
									<Icon name="bolt" size="xs" class="text-ink-3 flex-shrink-0" />
									<div>
										<p class="text-[10px] text-ink-3">{{ $t('settings.organization.concurrencyLimit') }}</p>
										<p class="text-xs font-medium text-ink-2">{{ formatConcurrency(item.max_concurrency) }}</p>
									</div>
								</div>
								<div class="flex items-center gap-2">
									<Icon name="shield" size="xs" class="text-ink-3 flex-shrink-0" />
									<div>
										<p class="text-[10px] text-ink-3">{{ $t('settings.organization.priceDiscount') }}</p>
										<p class="text-xs font-medium text-ink-2">{{ formatDiscount(item.price_multiplier) }}</p>
									</div>
								</div>
							</div>
						</div>
					</div>
				</template>
			</div>
		</div>

		<!-- Audit Config -->
		<div class="card">
			<div class="card-header">
				<h2 class="text-lg font-semibold text-ink">{{ $t('settings.organization.auditTitle') }}</h2>
				<p class="text-sm text-ink-3 mt-0.5">{{ $t('settings.organization.auditDesc') }}</p>
			</div>
			<div class="card-body space-y-4">
				<div v-if="auditLoading" class="space-y-3">
					<div class="skeleton h-4 w-16"></div>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div v-for="i in 4" :key="i" class="skeleton h-16 rounded-xl"></div>
					</div>
				</div>
				<template v-else>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div
							v-for="opt in auditLevelOptions"
							:key="opt.value"
							class="p-4 rounded-xl border-2 cursor-pointer transition-all duration-200"
							:class="[
								auditLevel === opt.value
									? 'border-primary-500 bg-primary-50'
									: 'border-line hover:border-line-strong',
							]"
							@click="auditLevel = opt.value"
						>
							<div class="flex items-center gap-2">
								<div
									class="h-4 w-4 rounded-full border-2 flex items-center justify-center"
									:class="auditLevel === opt.value ? 'border-primary-500' : 'border-line-strong'"
								>
									<div v-if="auditLevel === opt.value" class="h-2 w-2 rounded-full bg-primary-500"></div>
								</div>
								<span class="text-sm font-medium" :class="auditLevel === opt.value ? 'text-primary-700' : 'text-ink-2'">
									{{ opt.label }}
								</span>
							</div>
							<p class="text-xs text-ink-3 mt-1 ml-6">{{ opt.desc }}</p>
						</div>
					</div>

					<div class="flex justify-end pt-2">
						<button
							class="btn btn-primary"
							:disabled="auditSaving"
							@click="saveAuditConfig"
						>
							{{ auditSaving ? $t('settings.common.saving') : $t('settings.common.saveConfig') }}
						</button>
					</div>
				</template>
			</div>
		</div>

		<!-- Danger Zone -->
		<div v-if="authStore.isOwner" class="card border-red-200">
			<div class="card-header bg-red-50/50 border-red-100">
				<h2 class="font-semibold text-red-800">{{ $t('settings.organization.dangerTitle') }}</h2>
				<p class="text-sm text-red-600/70 mt-0.5">{{ $t('settings.organization.dangerDesc') }}</p>
			</div>
			<div class="card-body">
				<!-- Transfer Ownership -->
				<div class="flex items-center justify-between">
					<div>
						<p class="text-sm font-medium text-ink">{{ $t('settings.organization.transferTitle') }}</p>
						<p class="text-sm text-ink-3 mt-0.5">
							{{ $t('settings.organization.transferDesc') }}
						</p>
					</div>
					<button
						@click="showTransferModal = true"
						class="btn btn-sm text-red-600 border border-red-300 hover:bg-red-50"
					>
						{{ $t('settings.organization.transfer') }}
					</button>
				</div>
			</div>
		</div>

		<!-- Transfer Modal -->
		<BaseModal
			:show="showTransferModal"
			:title="$t('settings.organization.transferTitle')"
			width="narrow"
			@close="showTransferModal = false"
		>
			<div class="space-y-4">
				<div class="flex items-center gap-3 mb-2">
					<div class="h-10 w-10 rounded-full bg-red-100 flex items-center justify-center flex-shrink-0">
						<Icon name="exclamationTriangle" size="md" class="text-red-600" />
					</div>
					<div>
						<p class="text-sm text-ink-3">{{ $t('settings.organization.transferIrreversible') }}</p>
					</div>
				</div>

				<div>
					<label class="input-label">{{ $t('settings.organization.newOwnerLabel') }}</label>
					<n-input
						v-model:value="transferForm.new_owner_id"
						type="number"
						:placeholder="$t('settings.organization.newOwnerPlaceholder')"
					/>
				</div>

				<div>
					<label class="input-label">{{ $t('settings.organization.confirmPasswordLabel') }}</label>
					<n-input
						v-model:value="transferForm.password"
						type="password"
						show-password-on="click"
						:placeholder="$t('settings.organization.confirmPasswordPlaceholder')"
					/>
				</div>
			</div>

			<template #footer>
				<button
					@click="showTransferModal = false"
					class="btn btn-secondary"
				>
					{{ $t('common.action.cancel') }}
				</button>
				<button
					@click="handleTransferOwnership"
					:disabled="transferLoading"
					class="btn btn-danger"
				>
					{{ transferLoading ? $t('settings.organization.transferring') : $t('settings.organization.transferConfirm') }}
				</button>
			</template>
		</BaseModal>
	</div>
</template>
