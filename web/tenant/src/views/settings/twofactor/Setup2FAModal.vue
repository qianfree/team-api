<script setup lang="ts">
import { ref, computed, watch, onUnmounted, nextTick } from 'vue'
import { NInput, NCheckbox } from 'naive-ui'
import qrcode from 'qrcode-generator'
import BaseModal from '@/components/common/BaseModal.vue'
import request, { extractApiError } from '@/utils/request'
import { toast } from '@/utils/toast'
import BackupCodesPanel from './BackupCodesPanel.vue'
import { tr } from '@/i18n'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{
	(e: 'close'): void
	(e: 'done'): void
}>()

// ── 步骤状态：1 扫码绑定 / 2 安全确认(密码) / 3 验证启用 / 4 保存恢复码 ──
// 顺序与后端 Enable2FA 的校验顺序一致：先密码后验证码，密码输错不消耗验证码
const step = ref(1)
const setupLoading = ref(false)
const secret = ref('')
const otpauthUri = ref('')
const qrDataUrl = ref('')
const expiresAt = ref(0)
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval> | null = null

const steps = [
	{ n: 1, label: tr('settings.twofactor.stepScan') },
	{ n: 2, label: tr('settings.twofactor.stepConfirm') },
	{ n: 3, label: tr('settings.twofactor.stepVerify') },
	{ n: 4, label: tr('settings.twofactor.stepBackup') },
]

// 步骤内容是 v-if 整块替换，切换后焦点会掉到 body；把焦点送进新步骤容器并借 group 名播报步骤。
// 回退到前面的步骤（如 2→1）时，旧步骤卸载的 ref(null) 晚于新步骤挂载触发，
// 只记录非空值才能保证 stepEl 始终指向当前挂载的步骤
const stepEl = ref<HTMLElement | null>(null)
function setStepEl(el: unknown) {
	if (el) stepEl.value = el as HTMLElement
}
watch(step, async () => {
	await nextTick()
	stepEl.value?.focus()
})

const countdownText = computed(() => {
	const left = Math.max(0, Math.floor((expiresAt.value - now.value) / 1000))
	return `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`
})
// 步骤 aria 文案（键保持原值，只译显示名）
const stepAriaMap: Record<number, string> = {
	1: tr('settings.twofactor.stepScanAria'),
	2: tr('settings.twofactor.stepConfirmAria'),
	3: tr('settings.twofactor.stepVerifyAria'),
	4: tr('settings.twofactor.stepBackupAria'),
}
// pending secret 在后端 Redis 仅存 5 分钟，归零后需重新生成（后端覆盖旧键，安全）
const expired = computed(() => step.value === 1 && expiresAt.value > 0 && now.value >= expiresAt.value)

// ── 步骤 2 ──
const code = ref('')
const password = ref('')
const verifyLoading = ref(false)
const verifyError = ref('')

// ── 步骤 3 ──
const backupCodes = ref<string[]>([])
const savedConfirmed = ref(false)

function startTimer() {
	stopTimer()
	timer = setInterval(() => {
		now.value = Date.now()
	}, 1000)
}
function stopTimer() {
	if (timer) {
		clearInterval(timer)
		timer = null
	}
}

function reset() {
	step.value = 1
	secret.value = ''
	otpauthUri.value = ''
	qrDataUrl.value = ''
	expiresAt.value = 0
	code.value = ''
	password.value = ''
	verifyError.value = ''
	backupCodes.value = []
	savedConfirmed.value = false
}

async function copySecret() {
	try {
		await navigator.clipboard.writeText(secret.value)
		toast.success(tr('settings.twofactor.secretCopied'))
	} catch {
		toast.error(tr('settings.twofactor.copyFailed'))
	}
}

async function fetchSetup() {
	setupLoading.value = true
	try {
		const res: any = await request.post('/tenant/security/2fa/setup', {}, { _suppressErrorMsg: true })
		secret.value = res.data?.data?.secret || ''
		otpauthUri.value = res.data?.data?.uri || ''
		// 本地渲染二维码：otpauth URI 内嵌密钥，绝不能提交给第三方 QR 图片服务
		if (otpauthUri.value) {
			const qr = qrcode(0, 'M')
			qr.addData(otpauthUri.value)
			qr.make()
			qrDataUrl.value = qr.createDataURL(6, 8)
		}
		expiresAt.value = Date.now() + 300_000
	} catch (e) {
		toast.error(extractApiError(e)?.message || tr('settings.twofactor.secretGenFailed'))
		closeModal()
	} finally {
		setupLoading.value = false
	}
}

watch(
	() => props.show,
	(v) => {
		if (v) {
			reset()
			startTimer()
			fetchSetup()
		} else {
			stopTimer()
		}
	},
)
onUnmounted(stopTimer)

function closeModal() {
	emit('close')
}

function goStep2() {
	step.value = 2
}

function goStep3() {
	if (!password.value) {
		verifyError.value = tr('settings.twofactor.errCurrentRequired')
		return
	}
	verifyError.value = ''
	step.value = 3
}

function goStep1() {
	// 上一步：密钥仍在有效期，无需重新 setup
	step.value = 1
	verifyError.value = ''
}

function backToStep2() {
	step.value = 2
	verifyError.value = ''
}

async function onEnable() {
	if (!/^\d{6}$/.test(code.value)) {
		verifyError.value = tr('settings.twofactor.errCodeDigits')
		return
	}
	verifyLoading.value = true
	verifyError.value = ''
	try {
		const res: any = await request.post(
			'/tenant/security/2fa/enable',
			{ code: code.value, password: password.value },
			{ _suppressErrorMsg: true },
		)
		backupCodes.value = res.data?.data?.backup_codes ?? []
		step.value = 4
	} catch (e) {
		const apiErr = extractApiError(e)
		const msg = apiErr?.message || tr('settings.twofactor.enableFailed')
		// 凭错误码判断（多语言下错误文案会变，不能按文案匹配）
		if (apiErr?.code === 10421 /* CodeTotpSetupExpired */) {
			// pending secret 已过期（后端 Redis 无暂存）→ 回步骤 1 重新生成密钥
			toast.warning(tr('settings.twofactor.secretExpiredToast'))
			step.value = 1
			code.value = ''
			password.value = ''
			fetchSetup()
		} else if (apiErr?.code === 10023 /* CodeOldPasswordWrong */) {
			// 后端先验密码：密码不对回到密码步骤，验证码未被消耗可直接重试
			verifyError.value = msg
			step.value = 2
		} else {
			verifyError.value = msg
		}
	} finally {
		verifyLoading.value = false
	}
}

function finish() {
	closeModal()
	emit('done')
}
</script>

<template>
	<BaseModal :show="props.show" :title="$t('settings.twofactor.setupTitle')" width="wide" :close-on-click-outside="false" @close="closeModal">
		<div class="space-y-5">
			<!-- 步骤指示器 -->
			<div class="flex items-center justify-between">
				<template v-for="(s, i) in steps" :key="s.n">
					<div class="flex items-center gap-2" :aria-current="step === s.n ? 'step' : undefined">
						<div
							class="h-7 w-7 rounded-full flex items-center justify-center text-xs font-semibold transition-colors"
							:class="step >= s.n ? 'bg-primary-500 text-white' : 'bg-surface-3 text-ink-3'"
							aria-hidden="true"
						>
							{{ step > s.n ? '✓' : s.n }}
						</div>
						<span class="text-sm" :class="step >= s.n ? 'text-ink font-medium' : 'text-ink-3'">{{ s.label }}</span>
					</div>
					<div v-if="i < steps.length - 1" class="flex-1 h-px mx-3" :class="step > s.n ? 'bg-primary-400' : 'bg-surface-3'" />
				</template>
			</div>

			<!-- 步骤 1：扫码绑定 -->
			<div v-if="step === 1" :ref="setStepEl" tabindex="-1" role="group" :aria-label="stepAriaMap[1]" class="flex flex-col sm:flex-row gap-5 outline-none">
				<div class="flex flex-col items-center gap-2 flex-shrink-0 mx-auto">
					<div class="relative h-[200px] w-[200px] rounded-xl border border-line bg-surface overflow-hidden flex items-center justify-center">
						<div v-if="setupLoading" class="spinner text-primary-500"></div>
						<img v-else-if="qrDataUrl" :src="qrDataUrl" :alt="$t('settings.twofactor.qrAlt')" class="h-[184px] w-[184px]" />
						<div
							v-if="expired"
							role="status"
							class="absolute inset-0 bg-white/95 flex flex-col items-center justify-center gap-2"
						>
							<p class="text-sm text-ink-3">{{ $t('settings.twofactor.qrExpired') }}</p>
							<button class="btn btn-primary btn-sm" :disabled="setupLoading" @click="fetchSetup">{{ $t('settings.twofactor.regenerateSecret') }}</button>
						</div>
					</div>
					<p class="text-xs text-ink-3">{{ $t('settings.twofactor.secretExpiresIn', { time: countdownText }) }}</p>
				</div>
				<div class="flex-1 min-w-0">
					<p class="text-sm leading-relaxed text-ink-2 mb-3">
						{{ $t('settings.twofactor.scanIntroPrefix') }} <span class="font-medium text-ink">{{ $t('settings.twofactor.scanIntroHighlight') }}</span>{{ $t('settings.twofactor.scanIntroSuffix') }}
					</p>
					<div class="flex items-center gap-2 p-2.5 rounded-lg bg-surface-2 border border-line mb-3">
						<code class="flex-1 text-xs break-all font-mono text-ink select-all">{{ secret }}</code>
						<button class="btn btn-secondary btn-sm whitespace-nowrap" @click="copySecret">{{ $t('settings.twofactor.copy') }}</button>
					</div>
					<p class="text-xs text-ink-3">{{ $t('settings.twofactor.afterBindHint') }}</p>
				</div>
			</div>

			<!-- 步骤 2：安全确认（密码） -->
			<div v-if="step === 2" :ref="setStepEl" tabindex="-1" role="group" :aria-label="stepAriaMap[2]" class="space-y-4 outline-none">
				<div class="p-3 rounded-xl bg-primary-50 border border-primary-100 text-sm text-primary-800">
					{{ $t('settings.twofactor.confirmPasswordHint') }}
				</div>
				<div>
					<label class="input-label" for="twofa-setup-password">{{ $t('settings.twofactor.currentPasswordLabel') }}</label>
					<n-input
						v-model:value="password"
						type="password"
						show-password-on="click"
						:placeholder="$t('settings.twofactor.currentPasswordPlaceholder')"
						:input-props="{ id: 'twofa-setup-password', autocomplete: 'current-password' }"
						@keydown.enter="goStep3"
					/>
				</div>
				<p v-if="verifyError" role="alert" class="input-error-text">{{ verifyError }}</p>
			</div>

			<!-- 步骤 3：验证启用 -->
			<div v-if="step === 3" :ref="setStepEl" tabindex="-1" role="group" :aria-label="stepAriaMap[3]" class="space-y-4 outline-none">
				<div class="p-3 rounded-xl bg-primary-50 border border-primary-100 text-sm text-primary-800">
					{{ $t('settings.twofactor.verifyHint') }}
				</div>
				<div>
					<label class="input-label" for="twofa-setup-code">{{ $t('settings.twofactor.verifyCodeLabel') }}</label>
					<n-input
						v-model:value="code"
						:placeholder="$t('settings.twofactor.verifyCodePlaceholder')"
						:maxlength="6"
						:input-props="{ id: 'twofa-setup-code', inputmode: 'numeric', autocomplete: 'one-time-code' }"
						@keydown.enter="onEnable"
					/>
				</div>
				<p v-if="verifyError" role="alert" class="input-error-text">{{ verifyError }}</p>
			</div>

			<!-- 步骤 4：保存恢复码 -->
			<div v-if="step === 4" :ref="setStepEl" tabindex="-1" role="group" :aria-label="stepAriaMap[4]" class="space-y-4 outline-none">
				<div class="p-3 rounded-xl bg-emerald-50 border border-emerald-200 text-sm text-emerald-700">
					{{ $t('settings.twofactor.enabledNotice') }}
				</div>
				<BackupCodesPanel :codes="backupCodes" />
				<n-checkbox v-model:checked="savedConfirmed">{{ $t('settings.twofactor.savedCheckbox') }}</n-checkbox>
			</div>
		</div>

		<template #footer>
			<template v-if="step === 1">
				<button class="btn btn-secondary" @click="closeModal">{{ $t('common.action.cancel') }}</button>
				<button class="btn btn-primary" :disabled="expired || setupLoading || !qrDataUrl" @click="goStep2">
					{{ $t('settings.twofactor.scannedNext') }}
				</button>
			</template>
			<template v-else-if="step === 2">
				<button class="btn btn-secondary" @click="goStep1">{{ $t('settings.twofactor.previous') }}</button>
				<button class="btn btn-primary" @click="goStep3">{{ $t('settings.twofactor.next') }}</button>
			</template>
			<template v-else-if="step === 3">
				<button class="btn btn-secondary" @click="backToStep2">{{ $t('settings.twofactor.previous') }}</button>
				<button class="btn btn-primary" :disabled="verifyLoading" @click="onEnable">
					{{ verifyLoading ? $t('settings.twofactor.enabling') : $t('settings.twofactor.enableConfirm') }}
				</button>
			</template>
			<template v-else>
				<button class="btn btn-primary" :disabled="!savedConfirmed" @click="finish">{{ $t('settings.twofactor.done') }}</button>
			</template>
		</template>
	</BaseModal>
</template>
