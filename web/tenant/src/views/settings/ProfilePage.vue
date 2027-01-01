<script setup lang="ts">
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import { NInput } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import BaseModal from '@/components/common/BaseModal.vue'
import request from '@/utils/request'
import { usePublicSettings } from '@/composables/usePublicSettings'
import TwoFactorCard from './twofactor/TwoFactorCard.vue'
import { tr } from '@/i18n'

const loading = ref(false)
const userInfo = ref<any>(null)
const sessions = ref<any[]>([])
const { settings } = usePublicSettings()

// OAuth state
const oauthProviders = ref<any[]>([])
const oauthLoading = ref(false)
const linkLoading = ref(false)
const linkError = ref('')

const editingDisplayName = ref(false)
const displayNameForm = reactive({
	display_name: '',
})
const displayNameSaving = ref(false)

const passwordForm = reactive({
	old_password: '',
	new_password: '',
})
const passwordErrors = reactive<Record<string, string>>({})
const passwordSaving = ref(false)
const passwordSuccess = ref(false)
const showPasswordModal = ref(false)

// Email (set / change) modal state
const showEmailModal = ref(false)
const emailForm = reactive({
	new_email: '',
	code: '',
})
const emailSending = ref(false)
const emailSaving = ref(false)
const emailCooldown = ref(0)
const emailError = ref('')
let emailCooldownTimer: ReturnType<typeof setInterval> | null = null

const roleLabel: Record<string, string> = {
	owner: tr('team.role.owner'),
	admin: tr('team.role.admin'),
	member: tr('team.role.member'),
}

async function fetchProfile() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/profile')
		userInfo.value = res.data.data
		displayNameForm.display_name = res.data?.data?.display_name || ''
	} catch {
		// silent
	} finally {
		loading.value = false
	}
}

async function fetchSessions() {
	try {
		const res: any = await request.get('/tenant/auth/sessions')
		const raw = res.data?.data; sessions.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
	} catch {
		sessions.value = []
	}
}

async function saveDisplayName() {
	if (!displayNameForm.display_name.trim()) return

	displayNameSaving.value = true
	try {
		await request.put('/tenant/profile', {
			display_name: displayNameForm.display_name,
		})
		if (userInfo.value) {
			userInfo.value.display_name = displayNameForm.display_name
		}
		editingDisplayName.value = false
	} catch {
	} finally {
		displayNameSaving.value = false
	}
}

function cancelEditDisplayName() {
	displayNameForm.display_name = userInfo.value?.display_name || ''
	editingDisplayName.value = false
}

function validatePassword(): boolean {
	Object.keys(passwordErrors).forEach((k) => delete passwordErrors[k])

	if (!passwordForm.old_password) {
		passwordErrors.old_password = tr('settings.profile.errCurrentRequired')
	}
	if (!passwordForm.new_password) {
		passwordErrors.new_password = tr('settings.profile.errNewRequired')
	} else if (passwordForm.new_password.length < 8) {
		passwordErrors.new_password = tr('settings.profile.errNewMinLength')
	}

	return Object.keys(passwordErrors).length === 0
}

function openPasswordModal() {
	passwordForm.old_password = ''
	passwordForm.new_password = ''
	Object.keys(passwordErrors).forEach((k) => delete passwordErrors[k])
	showPasswordModal.value = true
}

async function handleChangePassword() {
	if (!validatePassword()) return

	passwordSaving.value = true
	passwordSuccess.value = false
	try {
		await request.put('/tenant/auth/change-password', {
			old_password: passwordForm.old_password,
			new_password: passwordForm.new_password,
		})
		passwordForm.old_password = ''
		passwordForm.new_password = ''
		showPasswordModal.value = false
		passwordSuccess.value = true
		setTimeout(() => {
			passwordSuccess.value = false
		}, 3000)
	} catch {
	} finally {
		passwordSaving.value = false
	}
}

function openEmailModal() {
	emailForm.new_email = userInfo.value?.email || ''
	emailForm.code = ''
	emailError.value = ''
	emailCooldown.value = 0
	if (emailCooldownTimer) {
		clearInterval(emailCooldownTimer)
		emailCooldownTimer = null
	}
	showEmailModal.value = true
}

async function sendEmailCode() {
	emailError.value = ''
	if (!emailForm.new_email.trim()) {
		emailError.value = tr('settings.profile.errEmailRequired')
		return
	}
	emailSending.value = true
	try {
		await request.post('/tenant/email/send-change-email-code', {
			new_email: emailForm.new_email,
		}, { _suppressErrorMsg: true })
		emailCooldown.value = 60
		emailCooldownTimer = setInterval(() => {
			emailCooldown.value--
			if (emailCooldown.value <= 0 && emailCooldownTimer) {
				clearInterval(emailCooldownTimer)
				emailCooldownTimer = null
			}
		}, 1000)
	} catch (e: any) {
		emailError.value = e?.message || tr('settings.profile.codeSendFailed')
	} finally {
		emailSending.value = false
	}
}

async function handleChangeEmail() {
	emailError.value = ''
	if (!emailForm.new_email.trim()) {
		emailError.value = tr('settings.profile.errEmailRequired')
		return
	}
	if (!emailForm.code.trim()) {
		emailError.value = tr('settings.profile.errCodeRequired')
		return
	}
	emailSaving.value = true
	try {
		await request.post('/tenant/email/change-email', {
			new_email: emailForm.new_email,
			code: emailForm.code,
		}, { _suppressErrorMsg: true })
		if (userInfo.value) {
			userInfo.value.email = emailForm.new_email
		}
		showEmailModal.value = false
		if (emailCooldownTimer) {
			clearInterval(emailCooldownTimer)
			emailCooldownTimer = null
		}
	} catch (e: any) {
		emailError.value = e?.message || tr('settings.profile.emailSetFailed')
	} finally {
		emailSaving.value = false
	}
}

async function revokeSession(sessionId: number) {
	try {
		await request.delete(`/tenant/auth/sessions/${sessionId}`)
		sessions.value = sessions.value.filter((s) => s.id !== sessionId)
	} catch {
	}
}

function parseDeviceInfo(deviceInfo: string): string {
	try {
		const info = JSON.parse(deviceInfo || '{}')
		return info.user_agent || deviceInfo || tr('settings.profile.deviceUnknown')
	} catch {
		return deviceInfo || tr('settings.profile.deviceUnknown')
	}
}

onMounted(() => {
	fetchProfile()
	fetchSessions()
	fetchOAuthProviders()
})

onUnmounted(() => {
	if (emailCooldownTimer) {
		clearInterval(emailCooldownTimer)
		emailCooldownTimer = null
	}
})

async function fetchOAuthProviders() {
	oauthLoading.value = true
	try {
		const res: any = await request.get('/tenant/oauth/providers')
		oauthProviders.value = res.data?.data?.list || []
	} catch {
		oauthProviders.value = []
	} finally {
		oauthLoading.value = false
	}
}

const hasOAuthEnabled = computed(() => {
	return settings.value['oauth_github_enabled'] || settings.value['oauth_google_enabled']
})

function isProviderLinked(provider: string): boolean {
	return oauthProviders.value.some((p: any) => p.provider === provider)
}

function getLinkedProvider(provider: string) {
	return oauthProviders.value.find((p: any) => p.provider === provider)
}

async function handleOAuthLink(provider: string) {
	linkLoading.value = true
	linkError.value = ''
	try {
		const res: any = await request.get('/tenant/oauth/authorize', { params: { provider } })
		const { authorize_url } = res.data?.data || {}
		if (authorize_url) {
			// Open OAuth in popup window
			const width = 600
			const height = 700
			const left = (window.innerWidth - width) / 2
			const top = (window.innerHeight - height) / 2
			const popup = window.open(
				authorize_url,
				'oauth',
				`width=${width},height=${height},left=${left},top=${top}`
			)
			// Listen for callback message
			const handleMessage = async (event: MessageEvent) => {
				if (event.data?.type === 'oauth-callback') {
					window.removeEventListener('message', handleMessage)
					if (event.data.code) {
						try {
							await request.post('/tenant/oauth/link', {
								provider,
								code: event.data.code,
							})
							await fetchOAuthProviders()
						} catch (e: any) {
							const res = e?.response?.data
							linkError.value = res?.message || tr('settings.profile.linkFailed')
						}
					}
					popup?.close()
					linkLoading.value = false
				}
			}
			window.addEventListener('message', handleMessage)
		}
	} catch (e: any) {
		const res = e?.response?.data
		linkError.value = res?.message || tr('settings.profile.linkFailed')
	} finally {
		linkLoading.value = false
	}
}

async function handleOAuthUnlink(provider: string) {
	try {
		await request.post('/tenant/oauth/unlink', { provider })
		await fetchOAuthProviders()
	} catch {
		// error toast shown by interceptor
	}
}
</script>

<template>
	<div class="space-y-6">
		<!-- Page Header -->
		<div class="flex items-start justify-between">
			<div>
				<h1 class="page-title">{{ $t('route.profile.title') }}</h1>
				<p class="page-description">{{ $t('settings.profile.description') }}</p>
			</div>
			<div class="flex items-center gap-2">
				<router-link to="/tenant/login-history" class="btn btn-secondary btn-sm">
					<Icon name="clock" size="sm" />
					{{ $t('settings.profile.loginHistory') }}
				</router-link>
				<button class="btn btn-secondary btn-sm" @click="openPasswordModal">
					<Icon name="shield" size="sm" />
					{{ $t('settings.profile.changePassword') }}
				</button>
			</div>
		</div>

		<!-- Success message -->
		<div
			v-if="passwordSuccess"
			class="p-3 bg-emerald-50 border border-emerald-200 rounded-xl flex items-center gap-2"
		>
			<Icon name="checkCircle" size="md" class="text-emerald-500 flex-shrink-0" />
			<span class="text-sm text-emerald-700 font-medium">{{ $t('settings.profile.passwordChanged') }}</span>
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

		<!-- Personal Info Card -->
		<div v-else-if="userInfo" class="card">
			<div class="card-header">
				<h2 class="font-semibold text-ink">{{ $t('settings.profile.personalInfo') }}</h2>
			</div>
			<div class="card-body">
				<div class="grid grid-cols-1 md:grid-cols-2 gap-y-5 gap-x-8">
					<!-- Display Name -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelDisplayName') }}</p>
						<div v-if="!editingDisplayName" class="flex items-center gap-2">
							<span class="text-ink font-medium">{{ userInfo.display_name || userInfo.username }}</span>
							<button
								@click="editingDisplayName = true"
								class="text-primary-600 hover:text-primary-500 transition-colors"
								:aria-label="$t('settings.profile.editDisplayNameAria')"
							>
								<Icon name="edit" size="sm" />
							</button>
						</div>
						<div v-else class="flex items-center gap-2">
							<n-input
								v-model:value="displayNameForm.display_name"
								type="text"
								class="flex-1"
								@keyup.enter="saveDisplayName"
							/>
							<button
								@click="saveDisplayName"
								:disabled="displayNameSaving"
								class="btn btn-primary btn-sm"
							>
								{{ $t('settings.common.save') }}
							</button>
							<button
								@click="cancelEditDisplayName"
								class="btn btn-secondary btn-sm"
							>
								{{ $t('common.action.cancel') }}
							</button>
						</div>
					</div>

					<!-- Username -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelUsername') }}</p>
						<span class="text-ink font-medium">{{ userInfo.username }}</span>
					</div>

					<!-- Email -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelEmail') }}</p>
						<div class="flex items-center gap-2">
							<span class="text-ink font-medium">{{ userInfo.email || $t('settings.profile.emailUnset') }}</span>
							<button
								@click="openEmailModal"
								class="text-primary-600 hover:text-primary-500 transition-colors"
								:title="$t('settings.profile.editEmailTitle')"
								:aria-label="$t('settings.profile.editEmailAria')"
							>
								<Icon name="edit" size="sm" />
							</button>
						</div>
					</div>

					<!-- Role -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelRole') }}</p>
						<span class="badge badge-primary">
							{{ roleLabel[userInfo.role] || userInfo.role }}
						</span>
					</div>

					<!-- Status -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelStatus') }}</p>
						<span class="badge badge-success">{{ userInfo.status || 'active' }}</span>
					</div>

					<!-- Joined -->
					<div>
						<p class="input-label">{{ $t('settings.profile.labelJoinedAt') }}</p>
						<span class="text-ink font-medium">{{ userInfo.created_at || '--' }}</span>
					</div>
				</div>
			</div>
		</div>


		<!-- Two-Factor Authentication Card -->
		<TwoFactorCard v-if="userInfo" :enabled="!!userInfo.totp_enabled" @changed="fetchProfile" />

		<!-- OAuth Linked Accounts Card -->
		<div v-if="hasOAuthEnabled" class="card">
			<div class="card-header">
				<h2 class="font-semibold text-ink">{{ $t('settings.profile.oauthTitle') }}</h2>
			</div>
			<div class="divide-y divide-line">
				<div v-if="settings['oauth_github_enabled']" class="px-6 py-4 flex items-center justify-between">
					<div class="flex items-center gap-3">
						<div class="h-10 w-10 rounded-xl bg-surface-3 flex items-center justify-center">
							<svg class="h-5 w-5 text-ink-2" viewBox="0 0 24 24" fill="currentColor"><path d="M12 0c-6.626 0-12 5.373-12 12 0 5.302 3.438 9.8 8.207 11.387.599.111.793-.261.793-.577v-2.234c-3.338.726-4.033-1.416-4.033-1.416-.546-1.387-1.333-1.756-1.333-1.756-1.089-.745.083-.729.083-.729 1.205.084 1.839 1.237 1.839 1.237 1.07 1.834 2.807 1.304 3.492.997.107-.775.418-1.305.762-1.604-2.665-.305-5.467-1.334-5.467-5.931 0-1.311.469-2.381 1.236-3.221-.124-.303-.535-1.524.117-3.176 0 0 1.008-.322 3.301 1.23.957-.266 1.983-.399 3.003-.404 1.02.005 2.047.138 3.006.404 2.291-1.552 3.297-1.23 3.297-1.23.653 1.653.242 2.874.118 3.176.77.84 1.235 1.911 1.235 3.221 0 4.609-2.807 5.624-5.479 5.921.43.372.823 1.102.823 2.222v3.293c0 .319.192.694.801.576 4.765-1.589 8.199-6.086 8.199-11.386 0-6.627-5.373-12-12-12z"/></svg>
						</div>
						<div>
							<p class="text-sm font-medium text-ink">GitHub</p>
							<p v-if="isProviderLinked('github')" class="text-xs text-ink-3 mt-0.5">{{ $t('settings.profile.oauthLinked', { account: getLinkedProvider('github')?.provider_username || getLinkedProvider('github')?.provider_user_id }) }}</p>
							<p v-else class="text-xs text-ink-3 mt-0.5">{{ $t('settings.profile.oauthUnlinked') }}</p>
						</div>
					</div>
					<button v-if="isProviderLinked('github')" class="btn btn-ghost btn-sm text-red-600 hover:bg-red-50" @click="handleOAuthUnlink('github')">{{ $t('settings.profile.unlink') }}</button>
					<button v-else class="btn btn-secondary btn-sm" :disabled="linkLoading" @click="handleOAuthLink('github')">{{ $t('settings.profile.link') }}</button>
				</div>
				<div v-if="settings['oauth_google_enabled']" class="px-6 py-4 flex items-center justify-between">
					<div class="flex items-center gap-3">
						<div class="h-10 w-10 rounded-xl bg-surface-3 flex items-center justify-center">
							<svg class="h-5 w-5" viewBox="0 0 24 24"><path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4"/><path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/><path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/><path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/></svg>
						</div>
						<div>
							<p class="text-sm font-medium text-ink">Google</p>
							<p v-if="isProviderLinked('google')" class="text-xs text-ink-3 mt-0.5">{{ $t('settings.profile.oauthLinked', { account: getLinkedProvider('google')?.provider_username || getLinkedProvider('google')?.provider_user_id }) }}</p>
							<p v-else class="text-xs text-ink-3 mt-0.5">{{ $t('settings.profile.oauthUnlinked') }}</p>
						</div>
					</div>
					<button v-if="isProviderLinked('google')" class="btn btn-ghost btn-sm text-red-600 hover:bg-red-50" @click="handleOAuthUnlink('google')">{{ $t('settings.profile.unlink') }}</button>
					<button v-else class="btn btn-secondary btn-sm" :disabled="linkLoading" @click="handleOAuthLink('google')">{{ $t('settings.profile.link') }}</button>
				</div>
			</div>
			<p v-if="linkError" class="px-6 pb-4 text-xs text-red-500">{{ linkError }}</p>
		</div>

		<!-- Active Sessions Card -->
		<div class="card">
			<div class="card-header">
				<div class="flex items-center justify-between w-full">
					<div>
						<h2 class="font-semibold text-ink">{{ $t('settings.profile.sessionsTitle') }}</h2>
						<p class="text-sm text-ink-3 mt-0.5">{{ $t('settings.profile.sessionsDesc') }}</p>
					</div>
					<button class="btn btn-ghost btn-sm" @click="fetchSessions">
						<Icon name="refresh" size="sm" />
						{{ $t('settings.common.refresh') }}
					</button>
				</div>
			</div>
			<div class="divide-y divide-line">
				<div
					v-for="session in sessions"
					:key="session.id"
					class="px-6 py-4 flex items-center justify-between hover:bg-surface-2/50 transition-colors"
				>
					<div class="flex items-center gap-4">
						<!-- Device Icon -->
						<div class="h-10 w-10 rounded-xl bg-surface-3 flex items-center justify-center flex-shrink-0">
							<Icon name="clipboard" size="md" class="text-ink-3" />
						</div>
						<div>
							<div class="flex items-center gap-2">
								<p class="text-sm font-medium text-ink">{{ parseDeviceInfo(session.device_info) }}</p>
								<span
									v-if="session.is_current"
									class="badge badge-success"
								>
									{{ $t('settings.profile.sessionCurrent') }}
								</span>
							</div>
							<p class="text-xs text-ink-3 mt-0.5">
								{{ session.ip_address }} &middot; {{ session.created_at }}
							</p>
						</div>
					</div>

					<button
						v-if="!session.is_current"
						@click="revokeSession(session.id)"
						class="btn btn-ghost btn-sm text-red-600 hover:bg-red-50"
					>
						{{ $t('settings.profile.sessionRevoke') }}
					</button>
				</div>

				<!-- Empty state -->
				<div v-if="sessions.length === 0" class="px-6 py-8 text-center text-sm text-ink-3">
					{{ $t('settings.profile.sessionsEmpty') }}
				</div>
			</div>
		</div>

		<!-- Change Password Modal -->
		<BaseModal :show="showPasswordModal" :title="$t('settings.profile.passwordModalTitle')" width="narrow" @close="showPasswordModal = false">
			<form @submit.prevent="handleChangePassword" class="space-y-4">
				<div>
					<label class="input-label">{{ $t('settings.profile.currentPasswordLabel') }}</label>
					<n-input
						v-model:value="passwordForm.old_password"
						type="password"
						show-password-on="click"
						:placeholder="$t('settings.profile.currentPasswordPlaceholder')"
						:status="passwordErrors.old_password ? 'error' : undefined"
					/>
					<!-- NInput 无 feedback 插槽，提示必须是兄弟节点，否则只剩下红框 -->
					<p v-if="passwordErrors.old_password" class="input-error-text">
						{{ passwordErrors.old_password }}
					</p>
				</div>

				<div>
					<label class="input-label">{{ $t('settings.profile.newPasswordLabel') }}</label>
					<n-input
						v-model:value="passwordForm.new_password"
						type="password"
						show-password-on="click"
						:placeholder="$t('settings.profile.newPasswordPlaceholder')"
						:status="passwordErrors.new_password ? 'error' : undefined"
					/>
					<p v-if="passwordErrors.new_password" class="input-error-text">
						{{ passwordErrors.new_password }}
					</p>
				</div>
			</form>

			<template #footer>
				<button class="btn btn-secondary" @click="showPasswordModal = false">{{ $t('common.action.cancel') }}</button>
				<button
					class="btn btn-primary"
					:disabled="passwordSaving"
					@click="handleChangePassword"
				>
					{{ passwordSaving ? $t('settings.profile.changing') : $t('settings.profile.changeConfirm') }}
				</button>
			</template>
		</BaseModal>

	<!-- Email Modal -->
	<BaseModal :show="showEmailModal" :title="userInfo?.email ? $t('settings.profile.emailChangeTitle') : $t('settings.profile.emailSetTitle')" width="narrow" @close="showEmailModal = false">
		<form @submit.prevent="handleChangeEmail" class="space-y-4">
			<div>
				<label class="input-label">{{ $t('settings.profile.newEmailLabel') }}</label>
				<div class="flex gap-2">
					<n-input
						v-model:value="emailForm.new_email"
						type="email"
						:placeholder="$t('settings.profile.emailPlaceholder')"
						class="flex-1"
					/>
					<button
						type="button"
						class="btn btn-secondary whitespace-nowrap"
						:disabled="emailSending || emailCooldown > 0"
						@click="sendEmailCode"
					>
						{{ emailCooldown > 0 ? `${emailCooldown}s` : (emailSending ? $t('settings.profile.sending') : $t('settings.profile.sendCode')) }}
					</button>
				</div>
			</div>

			<div>
				<label class="input-label">{{ $t('settings.profile.codeLabel') }}</label>
				<n-input
					v-model:value="emailForm.code"
					type="text"
					maxlength="6"
					:placeholder="$t('settings.profile.codePlaceholder')"
				/>
			</div>

			<p v-if="emailError" class="input-error-text">{{ emailError }}</p>
		</form>

		<template #footer>
			<button class="btn btn-secondary" @click="showEmailModal = false">{{ $t('common.action.cancel') }}</button>
			<button
				class="btn btn-primary"
				:disabled="emailSaving"
				@click="handleChangeEmail"
			>
				{{ emailSaving ? $t('settings.profile.setting') : $t('settings.profile.confirm') }}
			</button>
		</template>
	</BaseModal>
	</div>
</template>
