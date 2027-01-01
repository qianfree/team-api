<script setup lang="ts">
import { ref, watch, nextTick } from 'vue'
import { NInput } from 'naive-ui'
import BaseModal from '@/components/common/BaseModal.vue'
import Icon from '@/components/common/Icon.vue'
import request, { extractApiError } from '@/utils/request'
import { toast } from '@/utils/toast'
import Setup2FAModal from './Setup2FAModal.vue'
import BackupCodesPanel from './BackupCodesPanel.vue'
import { tr } from '@/i18n'

const props = defineProps<{ enabled: boolean }>()
const emit = defineEmits<{
	(e: 'changed'): void
}>()

// ── 开启向导 ──
const showSetup = ref(false)
function onSetupDone() {
	showSetup.value = false
	toast.success(tr('settings.twofactor.enabledToast'))
	// 通知父组件刷新 profile（totp_enabled 状态）
	emit('changed')
}

// ── 关闭两步验证 ──
const showDisable = ref(false)
const disableCode = ref('')
const disableLoading = ref(false)
const disableError = ref('')
watch(showDisable, (v) => {
	if (v) {
		disableCode.value = ''
		disableError.value = ''
	}
})

async function handleDisable() {
	if (!disableCode.value.trim()) {
		disableError.value = tr('settings.twofactor.errCodeOrBackupRequired')
		return
	}
	disableLoading.value = true
	disableError.value = ''
	try {
		await request.post(
			'/tenant/security/2fa/disable',
			{ code: disableCode.value.trim() },
			{ _suppressErrorMsg: true },
		)
		toast.success(tr('settings.twofactor.disabledToast'))
		emit('changed')
		showDisable.value = false
	} catch (e) {
		disableError.value = extractApiError(e)?.message || tr('settings.twofactor.actionFailed')
	} finally {
		disableLoading.value = false
	}
}

// ── 重新生成恢复码 ──
const showRegen = ref(false)
const regenCode = ref('')
const regenLoading = ref(false)
const regenError = ref('')
const regenCodes = ref<string[]>([])
watch(showRegen, (v) => {
	if (v) {
		regenCode.value = ''
		regenError.value = ''
		regenCodes.value = []
	}
})

async function handleRegen() {
	if (!regenCode.value.trim()) {
		regenError.value = tr('settings.twofactor.errTotpRequired')
		return
	}
	regenLoading.value = true
	regenError.value = ''
	try {
		const res: any = await request.post(
			'/tenant/security/2fa/backup-codes',
			{ code: regenCode.value.trim() },
			{ _suppressErrorMsg: true },
		)
		regenCodes.value = res.data?.data?.backup_codes ?? []
	} catch (e) {
		regenError.value = extractApiError(e)?.message || tr('settings.twofactor.actionFailed')
	} finally {
		regenLoading.value = false
	}
}

// 生成成功后表单整块换成恢复码列表，焦点必须跟着送进去，否则读屏用户不知道页面变了
const regenCodesEl = ref<HTMLElement | null>(null)
watch(regenCodes, (v) => {
	if (v.length > 0) nextTick(() => regenCodesEl.value?.focus())
})
</script>

<template>
	<!-- 两步验证卡片 -->
	<div class="card">
		<div class="card-header">
			<div class="flex items-center gap-2">
				<Icon name="shield" size="md" class="text-primary-500" />
				<h2 class="font-semibold text-ink">{{ $t('settings.twofactor.cardTitle') }}</h2>
			</div>
		</div>
		<div class="card-body">
			<!-- 未开启态 -->
			<template v-if="!props.enabled">
				<div class="p-3 rounded-xl bg-amber-50 border border-amber-200 text-sm text-amber-700 mb-4">
					{{ $t('settings.twofactor.notEnabledHint') }}
				</div>
				<button class="btn btn-primary" @click="showSetup = true">
					<Icon name="shield" size="sm" />
					{{ $t('settings.twofactor.enable') }}
				</button>
			</template>

			<!-- 已开启态 -->
			<template v-else>
				<div class="flex items-center gap-2.5 mb-2">
					<span class="badge badge-success">{{ $t('settings.twofactor.enabledBadge') }}</span>
					<span class="text-sm text-ink-2">{{ $t('settings.twofactor.enabledHint') }}</span>
				</div>
				<p class="text-xs leading-relaxed text-ink-3 mb-4">
					{{ $t('settings.twofactor.backupDesc') }}
				</p>
				<div class="flex gap-2">
					<button class="btn btn-secondary btn-sm" @click="showRegen = true">{{ $t('settings.twofactor.regenerate') }}</button>
					<button class="btn btn-ghost btn-sm text-red-600 hover:bg-red-50" @click="showDisable = true">
						{{ $t('settings.twofactor.disable') }}
					</button>
				</div>
			</template>
		</div>
	</div>

	<!-- 开启向导 -->
	<Setup2FAModal :show="showSetup" @close="showSetup = false" @done="onSetupDone" />

	<!-- 关闭确认 -->
	<BaseModal :show="showDisable" :title="$t('settings.twofactor.disableTitle')" width="narrow" @close="showDisable = false">
		<div class="space-y-4">
			<div class="p-3 rounded-xl bg-red-50 border border-red-200 text-sm text-red-700">
				{{ $t('settings.twofactor.disableWarning') }}
			</div>
			<div>
				<label class="input-label" for="twofa-disable-code">{{ $t('settings.twofactor.codeOrBackupLabel') }}</label>
				<n-input
					v-model:value="disableCode"
					:placeholder="$t('settings.twofactor.codeOrBackupPlaceholder')"
					:input-props="{ id: 'twofa-disable-code' }"
				/>
			</div>
			<p v-if="disableError" role="alert" class="input-error-text">{{ disableError }}</p>
		</div>
		<template #footer>
			<button class="btn btn-secondary" @click="showDisable = false">{{ $t('common.action.cancel') }}</button>
			<button class="btn btn-danger" :disabled="disableLoading" @click="handleDisable">
				{{ disableLoading ? $t('settings.twofactor.disabling') : $t('settings.twofactor.disableConfirm') }}
			</button>
		</template>
	</BaseModal>

	<!-- 重新生成恢复码 -->
	<BaseModal :show="showRegen" :title="$t('settings.twofactor.regenTitle')" width="wide" :close-on-click-outside="false" @close="showRegen = false">
		<template v-if="regenCodes.length === 0">
			<div class="space-y-4">
				<div class="p-3 rounded-xl bg-amber-50 border border-amber-200 text-sm text-amber-700">
					{{ $t('settings.twofactor.regenWarning') }}
				</div>
				<div>
					<label class="input-label" for="twofa-regen-code">{{ $t('settings.twofactor.totpCodeLabel') }}</label>
					<n-input
						v-model:value="regenCode"
						:placeholder="$t('settings.twofactor.totpCodePlaceholder')"
						:maxlength="6"
						:input-props="{ id: 'twofa-regen-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
					/>
				</div>
				<p v-if="regenError" role="alert" class="input-error-text">{{ regenError }}</p>
			</div>
		</template>
		<div v-else ref="regenCodesEl" tabindex="-1" role="group" :aria-label="$t('settings.twofactor.newCodesAria')" class="outline-none">
			<BackupCodesPanel :codes="regenCodes" />
		</div>
		<template #footer>
			<template v-if="regenCodes.length === 0">
				<button class="btn btn-secondary" @click="showRegen = false">{{ $t('common.action.cancel') }}</button>
				<button class="btn btn-primary" :disabled="regenLoading" @click="handleRegen">
					{{ regenLoading ? $t('settings.twofactor.generating') : $t('settings.twofactor.generateNew') }}
				</button>
			</template>
			<button v-else class="btn btn-primary" @click="showRegen = false">{{ $t('settings.twofactor.savedClose') }}</button>
		</template>
	</BaseModal>
</template>
