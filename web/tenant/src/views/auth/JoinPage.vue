<template>
	<AuthLayout>
		<!-- Loading state -->
		<div v-if="checking" class="py-8 flex justify-center">
			<div class="spinner h-6 w-6 border-primary-500"></div>
		</div>

		<!-- Invalid invitation -->
		<div v-else-if="!inviteValid" class="py-4 text-center">
			<div class="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-full bg-red-100">
				<Icon name="xCircle" size="xl" class="text-red-600" />
			</div>
			<h3 class="text-lg font-semibold text-ink">{{ $t('auth.join.invalidTitle') }}</h3>
			<p class="mt-1 text-sm text-ink-3">{{ $t('auth.join.invalidDesc') }}</p>
			<router-link to="/tenant/login" class="btn btn-primary mt-6 inline-flex">
				{{ $t('auth.join.goLogin') }}
			</router-link>
		</div>

		<!-- Join form -->
		<template v-else-if="!joined">
			<div class="mb-6 text-center">
				<h2 class="text-xl font-bold text-ink">{{ $t('auth.join.title') }}</h2>
				<p v-if="tenantName" class="mt-1 text-sm text-ink-3">
					{{ $t('auth.join.joiningTenant', { name: tenantName }) }}
				</p>
				<p v-else class="mt-1 text-sm text-ink-3">{{ $t('auth.join.viaLink') }}</p>
				<div v-if="inviteRole" class="mt-2">
					<span class="badge badge-primary">{{ $t('auth.join.roleLabel', { role: inviteRole === 'admin' ? $t('auth.join.roleAdmin') : $t('auth.join.roleMember') }) }}</span>
				</div>
			</div>

			<form class="space-y-5" @submit.prevent="handleJoin">
				<div>
					<label class="input-label">{{ $t('auth.join.usernameLabel') }} <span class="text-red-500">*</span></label>
					<n-input
						v-model:value="form.username"
						type="text"
						:placeholder="$t('auth.join.usernamePlaceholder')"
						:status="usernameError ? 'error' : undefined"
						@update:value="validateUsername"
					>
						<template #prefix><Icon name="user" size="sm" class="text-ink-3" /></template>
					</n-input>
					<!-- NInput 无 feedback 插槽，提示改挂兄弟节点 -->
					<p v-if="usernameError" class="input-error-text">{{ usernameError }}</p>
				</div>

				<div>
					<label class="input-label">{{ $t('auth.join.displayNameLabel') }}</label>
					<n-input
						v-model:value="form.display_name"
						type="text"
						:placeholder="$t('auth.join.displayNamePlaceholder')"
					>
						<template #prefix><Icon name="user" size="sm" class="text-ink-3" /></template>
					</n-input>
				</div>

				<div>
					<label class="input-label">{{ $t('auth.join.passwordLabel') }} <span class="text-red-500">*</span></label>
					<n-input
						v-model:value="form.password"
						type="password"
						show-password-on="click"
						:placeholder="$t('auth.join.passwordPlaceholder')"
					>
						<template #prefix><Icon name="lock" size="sm" class="text-ink-3" /></template>
					</n-input>
				</div>

				<button
					type="submit"
					:disabled="loading"
					class="btn btn-primary btn-lg w-full"
				>
					<div v-if="loading" class="spinner h-4 w-4 border-white"></div>
					{{ loading ? $t('auth.join.submitting') : $t('auth.join.submit') }}
				</button>
			</form>
		</template>

		<!-- Success State -->
		<div v-else class="py-4">
			<div class="text-center">
				<div class="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-full bg-emerald-100">
					<Icon name="checkCircle" size="xl" class="text-emerald-600" />
				</div>
				<h3 class="text-lg font-semibold text-ink">{{ $t('auth.join.successTitle') }}</h3>
				<p class="mt-1 text-sm text-ink-3">{{ $t('auth.join.successDesc') }}</p>
			</div>

			<div class="mt-6 rounded-xl border border-line bg-surface-2 divide-y divide-line">
				<div class="flex items-center justify-between px-4 py-3">
					<span class="text-sm text-ink-3">{{ $t('auth.join.tenantNameLabel') }}</span>
					<span class="text-sm font-medium text-ink">{{ joinResult.tenant_name }}</span>
				</div>
				<div class="flex items-center justify-between px-4 py-3">
					<span class="text-sm text-ink-3">{{ $t('auth.join.tenantCodeLabel') }}</span>
					<span class="font-mono text-sm font-medium text-primary-600">{{ joinResult.tenant_code }}</span>
				</div>
				<div class="flex items-center justify-between px-4 py-3">
					<span class="text-sm text-ink-3">{{ $t('auth.join.usernameResultLabel') }}</span>
					<span class="text-sm font-medium text-ink">{{ joinResult.username }}</span>
				</div>
				<div class="flex items-center justify-between px-4 py-3">
					<span class="text-sm text-ink-3">{{ $t('auth.join.roleResultLabel') }}</span>
					<span class="badge badge-primary">{{ joinResult.role === 'admin' ? $t('auth.join.roleAdmin') : $t('auth.join.roleMember') }}</span>
				</div>
				<div class="flex items-center justify-between px-4 py-3">
					<span class="text-sm text-ink-3">{{ $t('auth.join.ramAccountLabel') }}</span>
					<span class="font-mono text-sm font-medium text-ink">{{ joinResult.username }}@{{ joinResult.tenant_code }}</span>
				</div>
			</div>

			<div class="mt-4 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3">
				<p class="text-xs text-amber-700">
					{{ $t('auth.join.rememberTip', { account: `${joinResult.username}@${joinResult.tenant_code}` }) }}
				</p>
			</div>

			<button class="btn btn-primary btn-lg w-full mt-6" @click="router.push('/tenant')">
				{{ $t('auth.join.goConsole') }}
			</button>
		</div>

		<template #footer>
			<p v-if="!joined && inviteValid && !checking" class="text-ink-3">
				{{ $t('auth.join.hasAccount') }}
				<router-link to="/tenant/login" class="text-primary-600 font-medium hover:text-primary-700 transition-colors">
					{{ $t('auth.join.signIn') }}
				</router-link>
			</p>
		</template>
	</AuthLayout>
</template>

<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { NInput } from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import AuthLayout from '@/components/layout/AuthLayout.vue'
import Icon from '@/components/common/Icon.vue'
import { toast } from '@/utils/toast'
import { currentLocale, tr } from '@/i18n'
import { useTenantAuthStore } from '@/stores/tenant-auth'

const route = useRoute()
const router = useRouter()
const authStore = useTenantAuthStore()

const checking = ref(true)
const inviteValid = ref(false)
const tenantName = ref('')
const inviteRole = ref('')
const loading = ref(false)
const joined = ref(false)

const joinResult = ref({
	tenant_name: '',
	tenant_code: '',
	username: '',
	role: '',
})

const form = ref({
	username: '',
	display_name: '',
	password: '',
})

const usernameError = ref('')

function validateUsername() {
	const val = form.value.username
	if (!val) {
		usernameError.value = ''
		return
	}
	if (/[^a-zA-Z0-9]/.test(val)) {
		usernameError.value = tr('auth.join.errUsernameChars')
	} else if (/^\d+$/.test(val)) {
		usernameError.value = tr('auth.join.errUsernameDigits')
	} else if (val.length < 3) {
		usernameError.value = tr('auth.join.errUsernameLength')
	} else {
		usernameError.value = ''
	}
}

onMounted(async () => {
	const code = route.query.code as string
	if (!code) {
		checking.value = false
		inviteValid.value = false
		return
	}
	try {
		const res = await fetch(`/api/tenant/members/invite-info?code=${encodeURIComponent(code)}`, {
			headers: { 'Accept-Language': currentLocale() },
		})
		const data = await res.json()
		if (data?.data?.valid) {
			inviteValid.value = true
			tenantName.value = data.data.tenant_name || ''
			inviteRole.value = data.data.role || ''
		} else {
			inviteValid.value = false
		}
	} catch {
		inviteValid.value = false
	} finally {
		checking.value = false
	}
})

async function handleJoin() {
	validateUsername()
	if (usernameError.value) return

	loading.value = true
	try {
		const res = await fetch('/api/tenant/members/join', {
			method: 'POST',
			headers: { 'Content-Type': 'application/json', 'Accept-Language': currentLocale() },
			body: JSON.stringify({
				code: route.query.code as string,
				username: form.value.username,
				display_name: form.value.display_name || undefined,
				password: form.value.password,
			}),
		})
		if (!res.ok) {
			const data = await res.json()
			toast.error(data?.error?.message || data?.message || tr('auth.join.errFailed'))
			return
		}
		const data = await res.json()
		authStore.applyTokensFrom2FA({
			access_token: data.data.access_token,
			refresh_token: data.data.refresh_token,
			expires_at: data.data.expires_at,
			tenant: {
				id: 0,
				name: data.data.tenant_name || '',
				code: data.data.tenant_code || '',
			},
			user: {
				id: 0,
				username: data.data.username || form.value.username,
				role: data.data.role || '',
			},
		})
		joinResult.value = {
			tenant_name: data.data.tenant_name || '',
			tenant_code: data.data.tenant_code || '',
			username: data.data.username || form.value.username,
			role: data.data.role || '',
		}
		joined.value = true
	} catch {
		toast.error(tr('auth.join.errNetwork'))
	} finally {
		loading.value = false
	}
}
</script>