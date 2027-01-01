<script setup lang="ts">
import { ref, reactive, onMounted, computed } from 'vue'
import { NInput, NCheckbox } from 'naive-ui'
import { useRouter } from 'vue-router'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import { usePublicSettings } from '@/composables/usePublicSettings'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import SlideCaptcha from '@/components/common/SlideCaptcha.vue'
import Icon from '@/components/common/Icon.vue'
import AgreementViewModal from '@/components/common/AgreementViewModal.vue'
import PasswordStrengthMeter from '@/components/common/PasswordStrengthMeter.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { extractApiError } from '@/utils/request'

const router = useRouter()
const authStore = useTenantAuthStore()
const { settings, fetchSettings } = usePublicSettings()

const loading = ref(false)
const codeSending = ref(false)
const countdown = ref(0)
const emailVerification = ref(true)
const captcha = ref<{ captchaKey: string; captchaX: number }>({ captchaKey: '', captchaX: 0 })
const captchaRef = ref<InstanceType<typeof SlideCaptcha> | null>(null)
let countdownTimer: ReturnType<typeof setInterval> | null = null

const userForm = reactive({
	email: '',
	code: '',
	password: '',
	confirmPassword: '',
	username: '',
	agreed: false,
})

const userErrors = reactive<Record<string, string>>({})

// 表单级错误：错误码无法定位到具体输入框时展示（如禁用词、限流、注册关闭）
const formError = ref('')

// 注册限流状态（按 IP 统计的小时/天窗口剩余次数，来自公开端点）
interface RateLimitStatus {
	hourly_limit: number
	hourly_remaining: number
	hourly_reset_seconds: number
	daily_limit: number
	daily_remaining: number
	daily_reset_seconds: number
}
const rateLimit = ref<RateLimitStatus | null>(null)

async function fetchRateLimit() {
	try {
		const res: any = await request.get('/tenant/auth/register-rate-limit')
		rateLimit.value = res.data?.data || null
	} catch {
		// 限流状态查询失败不影响注册流程
	}
}

function formatReset(seconds: number): string {
	if (seconds <= 0) return tr('auth.register.resetSoon')
	if (seconds < 3600) return tr('auth.register.resetMinutes', { n: Math.ceil(seconds / 60) })
	return tr('auth.register.resetHours', { n: Math.ceil(seconds / 3600) })
}

// 仅在注册被限流（次数耗尽）时提示，平时不展示剩余次数
const rateLimitNotice = computed<string | null>(() => {
	const s = rateLimit.value
	if (!s) return null
	if (s.daily_limit > 0 && s.daily_remaining <= 0) {
		return tr('auth.register.rateDaily', { limit: s.daily_limit, reset: formatReset(s.daily_reset_seconds) })
	}
	if (s.hourly_limit > 0 && s.hourly_remaining <= 0) {
		return tr('auth.register.rateHourly', { limit: s.hourly_limit, reset: formatReset(s.hourly_reset_seconds) })
	}
	return null
})

// Agreement view modal
const showAgreementModal = ref(false)
const agreementModalCode = ref('')

function openAgreement(code: string) {
	agreementModalCode.value = code
	showAgreementModal.value = true
}

function proceedAfterRegister() {
	router.push('/tenant/dashboard')
}

onMounted(async () => {
	// Check if already logged in — if yes, redirect to dashboard
	if (authStore.isLoggedIn) {
		router.replace('/tenant/dashboard')
		return
	}

	await fetchSettings()
	emailVerification.value = settings.value.register_email_verification === true
	fetchRateLimit()
})

function validateUser(): boolean {
	Object.keys(userErrors).forEach((k) => delete userErrors[k])

	if (!userForm.email.trim()) {
		userErrors.email = tr('auth.register.errEmailRequired')
	} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(userForm.email)) {
		userErrors.email = tr('auth.register.errEmailFormat')
	}

	if (emailVerification.value) {
		if (!userForm.code.trim()) {
			userErrors.code = tr('auth.register.errCodeRequired')
		}
	} else {
		if (!captcha.value.captchaKey) {
			userErrors.code = tr('auth.register.errSlideRequired')
		}
	}

	if (!userForm.password) {
		userErrors.password = tr('auth.register.errPasswordRequired')
	} else if (userForm.password.length < 8) {
		userErrors.password = tr('auth.register.errPasswordLength')
	}

	if (!userForm.confirmPassword) {
		userErrors.confirmPassword = tr('auth.register.errConfirmRequired')
	} else if (userForm.password !== userForm.confirmPassword) {
		userErrors.confirmPassword = tr('auth.register.errConfirmMismatch')
	}

	if (!userForm.username.trim()) {
		userErrors.username = tr('auth.register.errUsernameRequired')
	} else if (/[^a-zA-Z0-9]/.test(userForm.username)) {
		userErrors.username = tr('auth.register.errUsernameChars')
	} else if (/^\d+$/.test(userForm.username)) {
		userErrors.username = tr('auth.register.errUsernameDigits')
	} else if (userForm.username.length < 3) {
		userErrors.username = tr('auth.register.errUsernameLength')
	}

	return Object.keys(userErrors).length === 0
}

function validateUsernameRealtime() {
	const val = userForm.username
	if (!val) {
		delete userErrors.username
		return
	}
	if (/[^a-zA-Z0-9]/.test(val)) {
		userErrors.username = tr('auth.register.errUsernameChars')
	} else if (/^\d+$/.test(val)) {
		userErrors.username = tr('auth.register.errUsernameDigits')
	} else if (val.length < 3) {
		userErrors.username = tr('auth.register.errUsernameLength')
	} else {
		delete userErrors.username
	}
}

async function sendCode() {
	if (!userForm.email.trim() || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(userForm.email)) {
		userErrors.email = tr('auth.register.errEmailValid')
		return
	}
	delete userErrors.code
	delete userErrors.email
	codeSending.value = true
	try {
		await request.post('/tenant/email/send-code', {
			email: userForm.email,
			purpose: 'register',
		})
		startCountdown()
	} catch (err: any) {
		const apiErr = extractApiError(err)
		userErrors.email = apiErr?.message || tr('auth.register.errSendCode')
	} finally {
		codeSending.value = false
	}
}

function startCountdown() {
	countdown.value = 60
	if (countdownTimer) clearInterval(countdownTimer)
	countdownTimer = setInterval(() => {
		countdown.value--
		if (countdown.value <= 0) {
			clearInterval(countdownTimer!)
			countdownTimer = null
		}
	}, 1000)
}

async function handleRegister() {
	if (!validateUser()) return

	loading.value = true
	formError.value = ''
	try {
		// 简化注册：仅提交账号信息，组织信息由后端自动生成（个人模式，团队功能后续开启）
		const payload = {
			email: userForm.email,
			password: userForm.password,
			username: userForm.username,
			code: emailVerification.value ? userForm.code : undefined,
			captcha_key: emailVerification.value ? undefined : captcha.value.captchaKey,
			captcha_x: emailVerification.value ? undefined : captcha.value.captchaX,
		}

		await authStore.register(payload)
		proceedAfterRegister()
	} catch (err: any) {
		captchaRef.value?.resetCaptcha()
		// 本次尝试已消耗限流计数，刷新限流状态
		fetchRateLimit()
		const apiErr = extractApiError(err)
		const msg = apiErr?.message || tr('auth.register.errFailed')
		// 凭错误码定位到输入框（多语言下错误文案会变，不能按文案匹配）；
		// 10096 禁用词可能来自用户名/组织代码/组织名称三处，归表单级错误（文案自带字段名）
		const code = apiErr?.code
		if (code === 10097 /* CodeEmailExists */) {
			userErrors.email = msg
		} else if (code === 10022 || code === 10012 || code === 10013 || code === 10057 || code === 10058) {
			userErrors.code = msg
		} else if (code === 10015 /* CodePasswordTooWeak */) {
			userErrors.password = msg
		} else if (code === 10016 || code === 10089 /* 用户名已存在/格式 */) {
			userErrors.username = msg
		} else {
			formError.value = msg
		}
	} finally {
		loading.value = false
	}
}
</script>

<template>
	<AuthLayout>
		<!-- Registration disabled -->
		<div v-if="settings.register_enabled === false" class="animate-slide-up text-center">
			<div class="mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-2xl bg-surface-3">
				<Icon name="lock" size="lg" class="text-ink-3" />
			</div>
			<h2 class="text-xl font-bold text-ink">{{ $t('auth.register.disabledTitle') }}</h2>
			<p class="mt-2 text-sm text-ink-3">{{ $t('auth.register.disabledDesc') }}</p>
			<router-link to="/tenant/login" class="btn btn-secondary btn-md mt-6 inline-flex">
				{{ $t('auth.forgot.backToLogin') }}
			</router-link>
		</div>

		<!-- Registration form -->
		<div v-else class="animate-slide-up">
			<!-- Header -->
			<div class="mb-6 text-center">
				<h2 class="text-xl font-bold text-ink">{{ $t('auth.register.title') }}</h2>
				<p class="mt-1.5 text-sm text-ink-3">{{ $t('auth.register.subtitle') }}</p>
			</div>

			<!-- 注册限流提示（仅被限流时展示） -->
			<div
				v-if="rateLimitNotice"
				class="mb-4 flex items-start gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-xs text-red-600"
			>
				<Icon name="exclamationTriangle" size="sm" class="mt-0.5 shrink-0" />
				<span>{{ rateLimitNotice }}</span>
			</div>

			<!-- 表单级错误：错误码无法定位到输入框时展示（禁用词/限流/注册关闭等） -->
			<div
				v-if="formError"
				class="mb-4 flex items-start gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-xs text-red-600"
			>
				<Icon name="exclamationTriangle" size="sm" class="mt-0.5 shrink-0" />
				<span>{{ formError }}</span>
			</div>

			<form @submit.prevent="handleRegister" class="space-y-4">
				<!-- Username -->
				<div>
					<label class="input-label">{{ $t('auth.register.usernameLabel') }}</label>
					<n-input
						v-model:value="userForm.username"
						type="text"
						:placeholder="$t('auth.register.usernamePlaceholder')"
						:status="userErrors.username ? 'error' : undefined"
						@update:value="validateUsernameRealtime"
					>
						<template #prefix><Icon name="user" size="sm" class="text-ink-3" /></template>
					</n-input>
					<!-- NInput 没有 feedback 插槽（只有 n-form-item 有），写进去不会渲染。
					     提示改挂兄弟节点，与本页邮箱字段（原第 307 行）的既有写法一致。 -->
					<p v-if="userErrors.username" class="input-error-text">{{ userErrors.username }}</p>
				</div>

				<!-- Email -->
				<div>
					<label class="input-label">{{ $t('auth.register.emailLabel') }}</label>
					<div class="flex gap-2">
						<div class="flex-1">
							<n-input
								v-model:value="userForm.email"
								type="email"
								placeholder="you@example.com"
								:status="userErrors.email ? 'error' : undefined"
							>
								<template #prefix><Icon name="mail" size="sm" class="text-ink-3" /></template>
							</n-input>
						</div>
						<button
							v-if="emailVerification"
							type="button"
							@click="sendCode"
							:disabled="countdown > 0 || codeSending"
							class="btn btn-secondary btn-sm whitespace-nowrap">
							{{ countdown > 0 ? `${countdown}s` : codeSending ? $t('auth.register.sending') : $t('auth.register.sendCode') }}
						</button>
					</div>
					<p v-if="userErrors.email" class="input-error-text">{{ userErrors.email }}</p>
				</div>

				<!-- Email Verification Code (shown when email verification is enabled) -->
				<template v-if="emailVerification">
					<div>
						<label class="input-label">{{ $t('auth.register.codeLabel') }}</label>
						<n-input
							v-model:value="userForm.code"
							type="text"
							:placeholder="$t('auth.register.codePlaceholder')"
							maxlength="6"
							:status="userErrors.code ? 'error' : undefined"
						/>
						<p v-if="userErrors.code" class="input-error-text">{{ userErrors.code }}</p>
					</div>
				</template>

				<!-- Slide Captcha (shown when email verification is disabled) -->
				<template v-else>
					<SlideCaptcha ref="captchaRef" v-model="captcha" />
					<p v-if="userErrors.code" class="input-error-text">{{ userErrors.code }}</p>
				</template>

				<!-- Password -->
				<div>
					<label class="input-label">{{ $t('auth.register.passwordLabel') }}</label>
					<n-input
						v-model:value="userForm.password"
						type="password"
						show-password-on="click"
						:placeholder="$t('auth.register.passwordPlaceholder')"
						:status="userErrors.password ? 'error' : undefined"
					/>
					<p v-if="userErrors.password" class="input-error-text">{{ userErrors.password }}</p>
					<PasswordStrengthMeter :password="userForm.password" />
				</div>

				<!-- Confirm Password -->
				<div>
					<label class="input-label">{{ $t('auth.register.confirmPasswordLabel') }}</label>
					<n-input
						v-model:value="userForm.confirmPassword"
						type="password"
						show-password-on="click"
						:placeholder="$t('auth.register.confirmPasswordPlaceholder')"
						:status="userErrors.confirmPassword ? 'error' : undefined"
					/>
					<p v-if="userErrors.confirmPassword" class="input-error-text">{{ userErrors.confirmPassword }}</p>
				</div>

				<!-- Agreement Checkbox -->
				<div class="flex items-start gap-2.5">
					<n-checkbox v-model:checked="userForm.agreed" class="mt-0.5" />
					<span class="text-xs text-ink-3 leading-relaxed">
						{{ $t('auth.register.agreePrefix') }}
						<button type="button" class="text-primary-600 hover:text-primary-700 underline underline-offset-2" @click.prevent="openAgreement('terms')">{{ $t('auth.login.terms') }}</button>
						{{ $t('auth.register.agreeAnd') }}
						<button type="button" class="text-primary-600 hover:text-primary-700 underline underline-offset-2" @click.prevent="openAgreement('privacy')">{{ $t('auth.login.privacy') }}</button>
					</span>
				</div>

				<!-- Submit -->
				<button type="submit" :disabled="loading || !userForm.agreed || !!rateLimitNotice" class="btn btn-primary btn-lg w-full disabled:opacity-50 disabled:cursor-not-allowed">
					<div v-if="loading" class="spinner h-4 w-4 border-white"></div>
					{{ loading ? $t('auth.register.submitting') : $t('auth.register.submit') }}
				</button>
			</form>
		</div>

		<template #footer>
			<p class="text-ink-3">
				{{ $t('auth.register.hasAccount') }}
				<router-link to="/tenant/login" class="text-primary-600 font-medium hover:text-primary-700 transition-colors">
					{{ $t('auth.register.signIn') }}
				</router-link>
			</p>
		</template>
	</AuthLayout>

	<AgreementViewModal
		:show="showAgreementModal"
		:code="agreementModalCode"
		@close="showAgreementModal = false"
	/>
</template>
