<script setup lang="ts">
import { ref, reactive, onMounted, nextTick, computed, watch } from 'vue'
import { NInput, NCheckbox } from 'naive-ui'
import { useRouter, useRoute } from 'vue-router'
import { useTenantAuthStore } from '@/stores/tenant-auth'
import { usePublicSettings } from '@/composables/usePublicSettings'
import { tr } from '@/i18n'
import { extractApiError } from '@/utils/request'
import request from '@/utils/request'
import { getDeviceId } from '@/utils/deviceId'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import Icon from '@/components/common/Icon.vue'
import SlideCaptcha from '@/components/common/SlideCaptcha.vue'
import Turnstile from '@/components/common/Turnstile.vue'
import AgreementAcceptModal from '@/components/common/AgreementAcceptModal.vue'
import AgreementViewModal from '@/components/common/AgreementViewModal.vue'

const router = useRouter()
const route = useRoute()
const authStore = useTenantAuthStore()
const { settings, fetchSettings } = usePublicSettings()

type LoginMode = 'admin' | 'ram'

const mode = ref<LoginMode>('admin')
const loading = ref(false)
const showPassword = ref(false)
const errorMsg = ref('')

const adminForm = reactive({ email: '', password: '', remember: false })
const ramForm = reactive({ account: '', password: '', remember: false })

const adminErrors = reactive<Record<string, string>>({})
const ramErrors = reactive<Record<string, string>>({})

// 2FA state
const show2FA = ref(false)
const provisionalToken = ref('')
const totpCode = ref('')
const totpLoading = ref(false)
const totpInputRef = ref<HTMLInputElement | null>(null)
const loginHeadingRef = ref<HTMLHeadingElement | null>(null)
// 登录表单 ↔ 2FA 表单是 v-if 整块替换，焦点会掉到 body；切换后必须手动送焦点，否则读屏用户会"突然失明"
watch(show2FA, async (v) => {
	await nextTick()
	if (v) totpInputRef.value?.focus()
	else loginHeadingRef.value?.focus()
})

// Captcha state
const captcha = reactive({ captchaKey: '', captchaX: 0 })
const turnstileToken = ref('')
const captchaRef = ref<InstanceType<typeof SlideCaptcha> | null>(null)
const turnstileRef = ref<InstanceType<typeof Turnstile> | null>(null)

const useTurnstile = computed(() => settings.value['turnstile_enabled'] === true)

const emailInput = ref<InstanceType<typeof NInput> | null>(null)
const accountInput = ref<InstanceType<typeof NInput> | null>(null)

// Pending agreements
const showAgreements = ref(false)

// Agreement view modal
const showAgreementModal = ref(false)
const agreementModalCode = ref('')

function openAgreement(code: string) {
	agreementModalCode.value = code
	showAgreementModal.value = true
}

function proceedAfterLogin() {
	const pending = authStore.pendingAgreements
	if (pending.length > 0) {
		showAgreements.value = true
		return
	}
	const redirect = (route.query.redirect as string) || '/tenant/dashboard'
	router.push(redirect)
}

function onAgreementsAccepted() {
	authStore.clearPendingAgreements()
	showAgreements.value = false
	const redirect = (route.query.redirect as string) || '/tenant/dashboard'
	router.push(redirect)
}

onMounted(async () => {
	// Check if already logged in — if yes, redirect to dashboard
	if (authStore.isLoggedIn) {
		const redirect = (route.query.redirect as string) || '/tenant/dashboard'
		router.replace(redirect)
		return
	}

	nextTick(() => emailInput.value?.focus())
	await fetchSettings()
})

function switchMode(m: LoginMode) {
	mode.value = m
	errorMsg.value = ''
	showPassword.value = false
	nextTick(() => {
		if (m === 'admin') emailInput.value?.focus()
		else accountInput.value?.focus()
	})
}

function validateAdmin(): boolean {
	Object.keys(adminErrors).forEach((k) => delete adminErrors[k])
	errorMsg.value = ''

	if (!adminForm.email.trim()) {
		adminErrors.email = tr('auth.login.errEmailRequired')
	} else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(adminForm.email)) {
		adminErrors.email = tr('auth.login.errEmailFormat')
	}

	if (!adminForm.password) {
		adminErrors.password = tr('auth.login.errPasswordRequired')
	}

	return Object.keys(adminErrors).length === 0
}

function validateRam(): boolean {
	Object.keys(ramErrors).forEach((k) => delete ramErrors[k])
	errorMsg.value = ''

	if (!ramForm.account.trim()) {
		ramErrors.account = tr('auth.login.errRamRequired')
	} else if (!ramForm.account.includes('@')) {
		ramErrors.account = tr('auth.login.errRamFormat')
	}

	if (!ramForm.password) {
		ramErrors.password = tr('auth.login.errPasswordRequired')
	}

	return Object.keys(ramErrors).length === 0
}

async function handleAdminLogin() {
	if (!validateAdmin()) return
	if (useTurnstile.value) {
		if (!turnstileToken.value) {
			errorMsg.value = tr('auth.login.errCaptchaRequired')
			return
		}
	} else {
		if (!captcha.captchaKey || !captcha.captchaX) {
			errorMsg.value = tr('auth.login.errSlideRequired')
			return
		}
	}

	loading.value = true
	errorMsg.value = ''
	try {
		const captchaPayload = useTurnstile.value
			? { captchaKey: '', captchaX: 0, turnstileToken: turnstileToken.value }
			: { captchaKey: captcha.captchaKey, captchaX: captcha.captchaX }
		const res = await authStore.login(adminForm.email, adminForm.password, 'admin', captchaPayload, adminForm.remember)
		if (res?.totp_required) {
			provisionalToken.value = res.provisional_token
			show2FA.value = true
			return
		}
		proceedAfterLogin()
	} catch (err) {
		const apiErr = extractApiError(err)
		if (useTurnstile.value) {
			turnstileRef.value?.reset()
			errorMsg.value = apiErr?.message || tr('auth.login.errFailedEmail')
		} else if (apiErr?.code === 10058) {
			errorMsg.value = tr('auth.login.errSlideFailed')
			captchaRef.value?.resetCaptcha()
		} else {
			errorMsg.value = apiErr?.message || tr('auth.login.errFailedEmail')
			captchaRef.value?.resetCaptcha()
		}
	} finally {
		loading.value = false
	}
}

async function handleRamLogin() {
	if (!validateRam()) return
	if (useTurnstile.value) {
		if (!turnstileToken.value) {
			errorMsg.value = tr('auth.login.errCaptchaRequired')
			return
		}
	} else {
		if (!captcha.captchaKey || !captcha.captchaX) {
			errorMsg.value = tr('auth.login.errSlideRequired')
			return
		}
	}

	loading.value = true
	errorMsg.value = ''
	try {
		const captchaPayload = useTurnstile.value
			? { captchaKey: '', captchaX: 0, turnstileToken: turnstileToken.value }
			: { captchaKey: captcha.captchaKey, captchaX: captcha.captchaX }
		const res = await authStore.login(ramForm.account, ramForm.password, 'ram', captchaPayload, ramForm.remember)
		if (res?.totp_required) {
			provisionalToken.value = res.provisional_token
			show2FA.value = true
			return
		}
		proceedAfterLogin()
	} catch (err) {
		const apiErr = extractApiError(err)
		if (useTurnstile.value) {
			turnstileRef.value?.reset()
			errorMsg.value = apiErr?.message || tr('auth.login.errFailedRam')
		} else if (apiErr?.code === 10058) {
			errorMsg.value = tr('auth.login.errSlideFailed')
			captchaRef.value?.resetCaptcha()
		} else {
			errorMsg.value = apiErr?.message || tr('auth.login.errFailedRam')
			captchaRef.value?.resetCaptcha()
		}
	} finally {
		loading.value = false
	}
}

async function handle2FAVerify() {
	if (!totpCode.value) return
	totpLoading.value = true
	try {
		const res = await request.post('/tenant/auth/2fa/verify', {
			provisional_token: provisionalToken.value,
			code: totpCode.value,
			device_id: getDeviceId(),
		}, { _suppressErrorMsg: true } as any)
		authStore.applyTokensFrom2FA(res.data.data)
		proceedAfterLogin()
	} catch (e: any) {
		const apiErr = extractApiError(e)
		errorMsg.value = apiErr?.message || tr('auth.login.err2FA')
	} finally {
		totpLoading.value = false
	}
}

function clearAdminError(field: string) {
	delete adminErrors[field]
	if (errorMsg.value) errorMsg.value = ''
}

function clearRamError(field: string) {
	delete ramErrors[field]
	if (errorMsg.value) errorMsg.value = ''
}

const hasOAuthProviders = computed(() => {
	return settings.value['oauth_github_enabled'] || settings.value['oauth_google_enabled']
})

async function handleOAuthLogin(provider: string) {
	try {
		const res = await request.get('/tenant/oauth/authorize', { params: { provider } })
		const { authorize_url } = res.data?.data || {}
		if (authorize_url) {
			window.location.href = authorize_url
		}
	} catch (e: any) {
		const apiErr = extractApiError(e)
		errorMsg.value = apiErr?.message || tr('auth.login.errOauth')
	}
}
</script>

<template>
	<AuthLayout>
		<!-- 2FA Verification -->
		<div v-if="show2FA" class="animate-slide-up">
			<div class="mb-6 text-center">
				<h2 class="text-xl font-bold text-ink">{{ $t('auth.twoFA.title') }}</h2>
				<p class="mt-1.5 text-sm text-ink-3">{{ $t('auth.twoFA.subtitle') }}</p>
			</div>
			<div v-if="errorMsg" role="alert" class="mb-4 px-3 py-2 rounded-lg bg-red-50 text-red-600 text-sm">
				{{ errorMsg }}
			</div>
			<div class="space-y-4">
				<div>
					<input
						ref="totpInputRef"
						v-model="totpCode"
						type="text"
						class="input text-center text-lg tracking-widest"
						placeholder="000000"
						maxlength="6"
						inputmode="numeric"
						autocomplete="one-time-code"
						:aria-label="$t('auth.twoFA.ariaCode')"
						@keydown.enter="handle2FAVerify"
					/>
				</div>
				<button class="btn btn-primary w-full" :disabled="totpLoading" @click="handle2FAVerify">
					{{ totpLoading ? $t('auth.twoFA.verifying') : $t('auth.twoFA.verify') }}
				</button>
				<button type="button" class="w-full text-sm text-ink-3 hover:text-ink-2 transition-colors py-2" @click="show2FA = false; totpCode = ''; errorMsg = ''">
					{{ $t('auth.twoFA.back') }}
				</button>
			</div>
		</div>

		<div v-else class="animate-slide-up">
			<!-- Header -->
			<div class="mb-6 text-center">
				<h2 ref="loginHeadingRef" tabindex="-1" class="text-xl font-bold text-ink">{{ $t('auth.login.title') }}</h2>
				<p class="mt-1.5 text-sm text-ink-3">{{ $t('auth.login.subtitle') }}</p>
			</div>

			<!-- Login Mode Tabs -->
			<div class="tabs login-mode-tabs mb-6" role="group" :aria-label="$t('auth.login.modeGroup')">
				<span
					class="login-mode-indicator"
					:class="{ 'login-mode-indicator-ram': mode === 'ram' }"
					aria-hidden="true"
				></span>
				<button
					type="button"
					class="tab login-mode-tab flex-1"
					:class="{ 'login-mode-tab-active': mode === 'admin' }"
					:aria-pressed="mode === 'admin'"
					@click="switchMode('admin')"
				>
					{{ $t('auth.login.adminTab') }}
				</button>
				<button
					type="button"
					class="tab login-mode-tab flex-1"
					:class="{ 'login-mode-tab-active': mode === 'ram' }"
					:aria-pressed="mode === 'ram'"
					@click="switchMode('ram')"
				>
					{{ $t('auth.login.ramTab') }}
				</button>
			</div>

			<!-- Admin Login Form -->
			<form v-if="mode === 'admin'" @submit.prevent="handleAdminLogin" class="space-y-5" novalidate>
				<!-- Email -->
				<div>
					<label for="admin-email" class="input-label">{{ $t('auth.login.emailLabel') }}</label>
					<n-input
						ref="emailInput"
						id="admin-email"
						v-model:value="adminForm.email"
						type="email"
						placeholder="admin@example.com"
						autocomplete="email"
						:status="adminErrors.email ? 'error' : undefined"
						@update:value="clearAdminError('email')"
					>
						<template #prefix><Icon name="mail" size="sm" class="text-ink-3" /></template>
					</n-input>
					<!-- NInput 无 feedback 插槽（只有 n-form-item 有），提示必须作为兄弟节点，
					     否则校验失败时只有红框、不说明原因 -->
					<p v-if="adminErrors.email" class="input-error-text">{{ adminErrors.email }}</p>
				</div>

				<!-- Password -->
				<div>
					<label for="admin-password" class="input-label">{{ $t('auth.login.passwordLabel') }}</label>
					<n-input
						id="admin-password"
						v-model:value="adminForm.password"
						type="password"
						show-password-on="click"
						:placeholder="$t('auth.login.passwordPlaceholder')"
						autocomplete="current-password"
						:status="adminErrors.password ? 'error' : undefined"
						@update:value="clearAdminError('password')"
					>
						<template #prefix><Icon name="lock" size="sm" class="text-ink-3" /></template>
					</n-input>
					<p v-if="adminErrors.password" class="input-error-text">{{ adminErrors.password }}</p>
				</div>

				<!-- Captcha -->
				<Turnstile v-if="useTurnstile" ref="turnstileRef" v-model="turnstileToken" :site-key="settings['turnstile_site_key']" />
				<SlideCaptcha v-else ref="captchaRef" v-model="captcha" />

				<!-- Remember & Forgot -->
				<div class="flex items-center justify-between">
					<n-checkbox v-model:checked="adminForm.remember">{{ $t('auth.login.remember') }}</n-checkbox>
					<router-link
						to="/tenant/forgot-password"
						class="text-sm text-primary-600 font-medium hover:text-primary-700 transition-colors"
					>
						{{ $t('auth.login.forgot') }}
					</router-link>
				</div>

				<!-- Submit -->
				<button type="submit" :disabled="loading" class="btn btn-primary btn-lg w-full">
					<div v-if="loading" class="spinner h-4 w-4 border-white"></div>
					{{ loading ? $t('auth.login.submitting') : $t('auth.login.submit') }}
				</button>
				<!-- Error Message -->
				<transition name="slide-fade">
					<div v-if="errorMsg" role="alert" class="rounded-xl border border-red-200 bg-red-50 px-4 py-3">
						<div class="flex items-start gap-2">
							<Icon name="exclamationCircle" size="sm" class="mt-0.5 text-red-500 flex-shrink-0" />
							<p class="text-sm text-red-600">{{ errorMsg }}</p>
						</div>
					</div>
				</transition>

				<p class="mt-4 text-center text-xs text-ink-3">
					<button type="button" class="hover:text-ink-3 transition-colors" @click="openAgreement('terms')">{{ $t('auth.login.terms') }}</button>
					<span class="mx-1">·</span>
					<button type="button" class="hover:text-ink-3 transition-colors" @click="openAgreement('privacy')">{{ $t('auth.login.privacy') }}</button>
				</p>
			</form>

			<!-- RAM Login Form -->
			<form v-else @submit.prevent="handleRamLogin" class="space-y-5" novalidate>
				<!-- RAM Account -->
				<div>
					<label for="ram-account" class="input-label">{{ $t('auth.login.ramAccountLabel') }}</label>
					<n-input
						ref="accountInput"
						id="ram-account"
						v-model:value="ramForm.account"
						type="text"
						:placeholder="$t('auth.login.ramAccountPlaceholder')"
						autocomplete="username"
						:status="ramErrors.account ? 'error' : undefined"
						@update:value="clearRamError('account')"
					>
						<template #prefix><Icon name="user" size="sm" class="text-ink-3" /></template>
					</n-input>
					<!-- 错误时用错误文案顶替格式提示，避免两条提示叠加 -->
					<p v-if="ramErrors.account" class="input-error-text">{{ ramErrors.account }}</p>
					<p v-else class="input-hint">{{ $t('auth.login.ramFormatHint') }}</p>
				</div>

				<!-- Password -->
				<div>
					<label for="ram-password" class="input-label">{{ $t('auth.login.passwordLabel') }}</label>
					<n-input
						id="ram-password"
						v-model:value="ramForm.password"
						type="password"
						show-password-on="click"
						:placeholder="$t('auth.login.passwordPlaceholder')"
						autocomplete="current-password"
						:status="ramErrors.password ? 'error' : undefined"
						@update:value="clearRamError('password')"
					>
						<template #prefix><Icon name="lock" size="sm" class="text-ink-3" /></template>
					</n-input>
					<p v-if="ramErrors.password" class="input-error-text">{{ ramErrors.password }}</p>
				</div>

				<!-- Captcha -->
				<Turnstile v-if="useTurnstile" ref="turnstileRef" v-model="turnstileToken" :site-key="settings['turnstile_site_key']" />
				<SlideCaptcha v-else ref="captchaRef" v-model="captcha" />

				<!-- Remember & Forgot -->
				<div class="flex items-center justify-between">
					<n-checkbox v-model:checked="ramForm.remember">{{ $t('auth.login.remember') }}</n-checkbox>
					<router-link
						to="/tenant/forgot-password"
						class="text-sm text-primary-600 font-medium hover:text-primary-700 transition-colors"
					>
						{{ $t('auth.login.forgot') }}
					</router-link>
				</div>

				<!-- Submit -->
				<button type="submit" :disabled="loading" class="btn btn-primary btn-lg w-full">
					<div v-if="loading" class="spinner h-4 w-4 border-white"></div>
					{{ loading ? $t('auth.login.submitting') : $t('auth.login.submit') }}
				</button>
				<!-- Error Message -->
				<transition name="slide-fade">
					<div v-if="errorMsg" role="alert" class="rounded-xl border border-red-200 bg-red-50 px-4 py-3">
						<div class="flex items-start gap-2">
							<Icon name="exclamationCircle" size="sm" class="mt-0.5 text-red-500 flex-shrink-0" />
							<p class="text-sm text-red-600">{{ errorMsg }}</p>
						</div>
					</div>
				</transition>

				<p class="mt-4 text-center text-xs text-ink-3">
					<button type="button" class="hover:text-ink-3 transition-colors" @click="openAgreement('terms')">{{ $t('auth.login.terms') }}</button>
					<span class="mx-1">·</span>
					<button type="button" class="hover:text-ink-3 transition-colors" @click="openAgreement('privacy')">{{ $t('auth.login.privacy') }}</button>
				</p>
			</form>

			<!-- OAuth Login -->
			<div v-if="hasOAuthProviders" class="mt-6">
				<div class="relative">
					<div class="absolute inset-0 flex items-center">
						<div class="w-full border-t border-line"></div>
					</div>
					<div class="relative flex justify-center text-xs">
						<span class="bg-surface px-3 text-ink-3">{{ $t('auth.login.orThirdParty') }}</span>
					</div>
				</div>
				<div class="mt-4 flex gap-3">
					<button
						v-if="settings['oauth_github_enabled']"
						type="button"
						class="btn btn-secondary flex-1"
						@click="handleOAuthLogin('github')"
					>
						<svg class="h-4 w-4" viewBox="0 0 24 24" fill="currentColor"><path d="M12 0c-6.626 0-12 5.373-12 12 0 5.302 3.438 9.8 8.207 11.387.599.111.793-.261.793-.577v-2.234c-3.338.726-4.033-1.416-4.033-1.416-.546-1.387-1.333-1.756-1.333-1.756-1.089-.745.083-.729.083-.729 1.205.084 1.839 1.237 1.839 1.237 1.07 1.834 2.807 1.304 3.492.997.107-.775.418-1.305.762-1.604-2.665-.305-5.467-1.334-5.467-5.931 0-1.311.469-2.381 1.236-3.221-.124-.303-.535-1.524.117-3.176 0 0 1.008-.322 3.301 1.23.957-.266 1.983-.399 3.003-.404 1.02.005 2.047.138 3.006.404 2.291-1.552 3.297-1.23 3.297-1.23.653 1.653.242 2.874.118 3.176.77.84 1.235 1.911 1.235 3.221 0 4.609-2.807 5.624-5.479 5.921.43.372.823 1.102.823 2.222v3.293c0 .319.192.694.801.576 4.765-1.589 8.199-6.086 8.199-11.386 0-6.627-5.373-12-12-12z"/></svg>
						GitHub
					</button>
					<button
						v-if="settings['oauth_google_enabled']"
						type="button"
						class="btn btn-secondary flex-1"
						@click="handleOAuthLogin('google')"
					>
						<svg class="h-4 w-4" viewBox="0 0 24 24"><path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4"/><path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/><path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/><path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/></svg>
						Google
					</button>
				</div>
			</div>
		</div>

		<template v-if="settings.register_enabled" #footer>
			<p class="text-ink-3">
					{{ $t('auth.login.noAccount') }}
				<router-link to="/tenant/register" class="text-primary-600 font-medium hover:text-primary-700 transition-colors">
					{{ $t('auth.login.createNow') }}
				</router-link>
			</p>
		</template>
	</AuthLayout>

	<AgreementAcceptModal
		:show="showAgreements"
		:agreements="authStore.pendingAgreements"
		@accepted="onAgreementsAccepted"
	/>

	<AgreementViewModal
		:show="showAgreementModal"
		:code="agreementModalCode"
		@close="showAgreementModal = false"
	/>
</template>

<style scoped>
.login-mode-tabs {
	position: relative;
	isolation: isolate;
	overflow: hidden;
	border: 1px solid rgba(255, 255, 255, 0.86);
	background: rgba(255, 255, 255, 0.48);
	box-shadow:
		inset 0 2px 5px rgba(15, 23, 42, 0.08),
		inset 0 1px 0 rgba(255, 255, 255, 0.82),
		0 6px 16px rgba(76, 91, 142, 0.06);
	backdrop-filter: blur(18px) saturate(1.14);
}

.login-mode-indicator {
	position: absolute;
	z-index: 0;
	top: 0.25rem;
	bottom: 0.25rem;
	left: 0.25rem;
	width: calc((100% - 0.75rem) / 2);
	border-radius: 0.5rem;
	border: 1px solid rgba(20, 184, 166, 0.2);
	background: linear-gradient(135deg, rgba(204, 251, 241, 0.82), rgba(255, 255, 255, 0.9));
	box-shadow:
		0 2px 5px rgba(15, 23, 42, 0.1),
		0 8px 18px rgba(13, 148, 136, 0.1),
		inset 0 1px 0 rgba(255, 255, 255, 0.96);
	pointer-events: none;
	will-change: transform;
	transition: transform 320ms cubic-bezier(0.22, 1, 0.36, 1);
}

.login-mode-indicator-ram {
	transform: translateX(calc(100% + 0.25rem));
}

.login-mode-tab {
	position: relative;
	z-index: 1;
	background: transparent;
	transition: color 200ms ease;
}

.login-mode-tab-active {
	color: var(--color-primary-700);
}

@media (prefers-reduced-motion: reduce) {
	.login-mode-indicator {
		transition: none;
	}
}

.slide-fade-enter-active {
	transition: all 0.25s ease-out;
}
.slide-fade-leave-active {
	transition: all 0.2s ease-in;
}
.slide-fade-enter-from {
	opacity: 0;
	transform: translateY(-6px);
}
.slide-fade-leave-to {
	opacity: 0;
	transform: translateY(-4px);
}
</style>
