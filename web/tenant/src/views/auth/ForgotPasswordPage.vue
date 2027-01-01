<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { NInput } from 'naive-ui'
import { useRouter } from 'vue-router'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import Icon from '@/components/common/Icon.vue'
import SlideCaptcha from '@/components/common/SlideCaptcha.vue'
import PasswordStrengthMeter from '@/components/common/PasswordStrengthMeter.vue'
import request, { extractApiError } from '@/utils/request'
import { tr } from '@/i18n'

const router = useRouter()
const authStore = useTenantAuthStore()

const step = ref<1 | 2>(1)
const loading = ref(false)
const codeSending = ref(false)
const countdown = ref(0)
let countdownTimer: ReturnType<typeof setInterval> | null = null

const form = reactive({
	email: '',
	code: '',
	newPassword: '',
	confirmPassword: '',
})

const errors = reactive<Record<string, string>>({})

// Captcha state. Must be a ref: <SlideCaptcha v-model="captcha"> compiles to
// `captcha = $event`, which would reassign a const reactive and silently drop
// the value. With a ref Vue writes to captcha.value instead.
const captcha = ref<{ captchaKey: string; captchaX: number }>({ captchaKey: '', captchaX: 0 })
const captchaRef = ref<InstanceType<typeof SlideCaptcha> | null>(null)
// Reactive verification flag (driven by SlideCaptcha's `verified` emit) so the
// send button can be disabled until the slide is completed.
const captchaVerified = ref(false)

// 10057 = 请完成滑块验证 (not completed), 10058 = 滑块验证失败 (failed/expired)
function isCaptchaError(apiErr: any): boolean {
	return apiErr?.code === 10057 || apiErr?.code === 10058
}

function clearErrors() {
	Object.keys(errors).forEach((k) => delete errors[k])
}

onMounted(() => {
	// Check if already logged in — if yes, redirect to dashboard
	if (authStore.isLoggedIn) {
		router.replace('/tenant/dashboard')
	}
})

async function sendCode() {
	if (!form.email.trim() || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(form.email)) {
		errors.email = tr('auth.forgot.errEmailValid')
		return
	}

	codeSending.value = true
	try {
		await request.post('/tenant/email/send-code', {
			email: form.email,
			purpose: 'reset_password',
			captcha_key: captcha.value.captchaKey,
			captcha_x: captcha.value.captchaX,
		})
		startCountdown()
	} catch (err: any) {
		const apiErr = extractApiError(err)
		if (isCaptchaError(apiErr)) {
			// 滑块验证已过期：引导用户返回第一步重新验证
			errors.code = apiErr?.message || tr('auth.forgot.errSlideExpired')
			return
		}
		errors.code = apiErr?.message || tr('auth.forgot.errSendCode')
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

function validateStep1(): boolean {
	clearErrors()
	if (!form.email.trim()) {
		errors.email = tr('auth.forgot.errEmailRequired')
	} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(form.email)) {
		errors.email = tr('auth.forgot.errEmailFormat')
	}
	return Object.keys(errors).length === 0
}

function validateStep2(): boolean {
	clearErrors()
	if (!form.code.trim()) {
		errors.code = tr('auth.forgot.errCodeRequired')
	}
	if (!form.newPassword) {
		errors.newPassword = tr('auth.forgot.errPasswordRequired')
	} else if (form.newPassword.length < 8) {
		errors.newPassword = tr('auth.forgot.errPasswordLength')
	}
	if (!form.confirmPassword) {
		errors.confirmPassword = tr('auth.forgot.errConfirmRequired')
	} else if (form.newPassword !== form.confirmPassword) {
		errors.confirmPassword = tr('auth.forgot.errConfirmMismatch')
	}
	return Object.keys(errors).length === 0
}

async function goToStep2() {
	if (!validateStep1()) return
	// 必须先完成滑块验证才允许发送验证码（captchaKey 在图片加载后即非空，
	// 无法据此判断是否真的拖动过，改用 captchaVerified 判断服务端验证通过状态）
	if (!captchaVerified.value) {
		errors.captcha = tr('auth.forgot.errSlideRequired')
		return
	}

	codeSending.value = true
	try {
		await request.post('/tenant/email/send-code', {
			email: form.email,
			purpose: 'reset_password',
			captcha_key: captcha.value.captchaKey,
			captcha_x: captcha.value.captchaX,
		})
		step.value = 2
		startCountdown()
	} catch (err: any) {
		const apiErr = extractApiError(err)
		if (isCaptchaError(apiErr)) {
			errors.captcha = apiErr?.message || tr('auth.forgot.errSlideRetry')
			captchaRef.value?.resetCaptcha()
			return
		}
		errors.captcha = apiErr?.message || tr('auth.forgot.errSendCode')
	} finally {
		codeSending.value = false
	}
}

async function handleReset() {
	if (!validateStep2()) return

	loading.value = true
	try {
		await request.post('/tenant/email/reset-password', {
			email: form.email,
			code: form.code,
			password: form.newPassword,
			captcha_key: captcha.value.captchaKey,
			captcha_x: captcha.value.captchaX,
		})
		router.push('/tenant/login')
	} catch (err: any) {
		const apiErr = extractApiError(err)
		if (isCaptchaError(apiErr)) {
			errors.code = apiErr?.message || tr('auth.forgot.errSlideExpired')
			return
		}
		errors.code = apiErr?.message || tr('auth.forgot.errReset')
	} finally {
		loading.value = false
	}
}

function goBack() {
	step.value = 1
	clearErrors()
}
</script>

<template>
	<AuthLayout>
		<div class="mb-6 text-center">
			<h2 class="text-xl font-bold text-ink">{{ $t('auth.forgot.title') }}</h2>
			<p class="mt-1 text-sm text-ink-3">
				{{ step === 1 ? $t('auth.forgot.step1Subtitle') : $t('auth.forgot.step2Subtitle') }}
			</p>
		</div>

		<!-- Step Indicator -->
		<div class="mb-6 flex items-center justify-center gap-3">
			<div
				class="flex h-8 w-8 items-center justify-center rounded-full text-sm font-medium transition-colors"
				:class="step === 1 ? 'bg-primary-500 text-white' : 'bg-primary-100 text-primary-600'"
			>
				1
			</div>
			<div class="h-0.5 w-8 rounded-full" :class="step === 2 ? 'bg-primary-500' : 'bg-surface-3'"></div>
			<div
				class="flex h-8 w-8 items-center justify-center rounded-full text-sm font-medium transition-colors"
				:class="step === 2 ? 'bg-primary-500 text-white' : 'bg-surface-3 text-ink-3'"
			>
				2
			</div>
		</div>

		<!-- Step 1: Email -->
		<form v-if="step === 1" @submit.prevent="goToStep2" class="space-y-5">
			<div>
				<label class="input-label">{{ $t('auth.forgot.emailLabel') }}</label>
				<n-input
					v-model:value="form.email"
					type="email"
					placeholder="you@example.com"
					:status="errors.email ? 'error' : undefined"
				>
					<template #prefix><Icon name="mail" size="sm" class="text-ink-3" /></template>
				</n-input>
				<!-- NInput 无 feedback 插槽，提示改挂兄弟节点（同本页 captcha 提示的既有写法） -->
				<p v-if="errors.email" class="input-error-text">{{ errors.email }}</p>
			</div>

			<SlideCaptcha ref="captchaRef" v-model="captcha" @verified="captchaVerified = $event" class="mb-4" />
			<div>
				<button
					type="submit"
					:disabled="codeSending || !captchaVerified"
					class="btn btn-primary btn-lg w-full"
				>
					<div v-if="codeSending" class="spinner h-4 w-4 border-white"></div>
					{{ codeSending ? $t('auth.forgot.sending') : $t('auth.forgot.sendCode') }}
				</button>
				<p v-if="errors.captcha" class="input-error-text mt-2 text-center">{{ errors.captcha }}</p>
			</div>
		</form>

		<!-- Step 2: Code + New Password -->
		<form v-else @submit.prevent="handleReset" class="space-y-5">
			<!-- 防枚举文案：后端对未注册/非主账号邮箱静默按成功响应，此处用条件式表述
			     提示真实用户核对地址与垃圾邮件箱，而不泄露邮箱是否注册 -->
			<p class="rounded-xl bg-primary-50 px-4 py-3 text-sm text-ink-2">
				{{ $t('auth.forgot.sentNotice', { email: form.email }) }}
			</p>
			<div>
				<label class="input-label">{{ $t('auth.forgot.codeLabel') }}</label>
				<div class="flex gap-2">
					<n-input
						v-model:value="form.code"
						type="text"
						:placeholder="$t('auth.forgot.codePlaceholder')"
						maxlength="6"
						class="flex-1"
						:status="errors.code ? 'error' : undefined"
					></n-input>
					<button
						type="button"
						@click="sendCode"
						:disabled="countdown > 0 || codeSending"
						class="btn btn-secondary flex-shrink-0 whitespace-nowrap"
					>
						{{ countdown > 0 ? `${countdown}s` : $t('auth.forgot.resend') }}
					</button>
				</div>
				<p v-if="errors.code" class="input-error-text">{{ errors.code }}</p>
			</div>

			<div>
				<label class="input-label">{{ $t('auth.forgot.newPasswordLabel') }}</label>
				<n-input
					v-model:value="form.newPassword"
					type="password"
					show-password-on="click"
					:placeholder="$t('auth.forgot.newPasswordPlaceholder')"
					:status="errors.newPassword ? 'error' : undefined"
				/>
				<p v-if="errors.newPassword" class="input-error-text">{{ errors.newPassword }}</p>
				<PasswordStrengthMeter :password="form.newPassword" />
			</div>

			<div>
				<label class="input-label">{{ $t('auth.forgot.confirmLabel') }}</label>
				<n-input
					v-model:value="form.confirmPassword"
					type="password"
					show-password-on="click"
					:placeholder="$t('auth.forgot.confirmPlaceholder')"
					:status="errors.confirmPassword ? 'error' : undefined"
				/>
				<p v-if="errors.confirmPassword" class="input-error-text">{{ errors.confirmPassword }}</p>
			</div>

			<div class="flex gap-3">
				<button
					type="button"
					@click="goBack"
					class="btn btn-secondary flex-1"
				>
					{{ $t('auth.forgot.back') }}
				</button>
				<button
					type="submit"
					:disabled="loading"
					class="btn btn-primary flex-1"
				>
					<div v-if="loading" class="spinner h-4 w-4 border-white"></div>
					{{ loading ? $t('auth.forgot.submitting') : $t('auth.forgot.submit') }}
				</button>
			</div>
		</form>

		<template #footer>
			<p class="text-ink-3">
				{{ $t('auth.forgot.remembered') }}
				<router-link to="/tenant/login" class="text-primary-600 font-medium hover:text-primary-700 transition-colors">
					{{ $t('auth.forgot.backToLogin') }}
				</router-link>
			</p>
		</template>
	</AuthLayout>
</template>