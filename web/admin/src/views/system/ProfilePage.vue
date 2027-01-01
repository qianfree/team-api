<script setup lang="ts">
import { ref, reactive, computed } from 'vue'
import { Form, FormItem, Input, Button, Message } from '@arco-design/web-vue'
import type { FormInstance } from '@arco-design/web-vue'
import PageHeader from '@/components/PageHeader.vue'
import request from '@/utils/request'
import { tr } from '@/i18n'
import { useAuthStore } from '@/stores/auth'
import TwoFactorCard from './twofactor/TwoFactorCard.vue'

const authStore = useAuthStore()

const user = computed(() => authStore.user)
const roleLabel = computed(() => {
	const role = user.value?.role
	if (role === 'super_admin') return tr('system.users.typeSuper')
	if (role === 'admin') return tr('system.users.typeAdmin')
	return role || ''
})

const pwdFormRef = ref<FormInstance | null>(null)
const pwdLoading = ref(false)
const pwdForm = reactive({
	old_password: '',
	new_password: '',
	confirm_password: '',
})

async function handleChangePassword() {
	const err = await pwdFormRef.value?.validate()
	if (err) return
	pwdLoading.value = true
	try {
		await request.put('/admin/auth/change-password', {
			old_password: pwdForm.old_password,
			new_password: pwdForm.new_password,
		})
		Message.success(tr('system.profile.changedMsg'))
		pwdForm.old_password = ''
		pwdForm.new_password = ''
		pwdForm.confirm_password = ''
	} catch (e: any) {
		Message.error(e?.response?.data?.message || tr('system.profile.failedMsg'))
	} finally {
		pwdLoading.value = false
	}
}
</script>

<template>
	<div>
		<PageHeader :title="$t('route.profile')" :description="$t('system.profile.desc')" />

		<div class="profile-grid">
			<div class="profile-card">
				<div class="profile-card__header">{{ $t('system.profile.cardAccount') }}</div>
				<div class="profile-card__body">
					<div class="profile-field">
						<span class="profile-field__label">{{ $t('system.users.colUsername') }}</span>
						<span class="profile-field__value">{{ user?.username || '-' }}</span>
					</div>
					<div class="profile-field">
						<span class="profile-field__label">{{ $t('system.profile.labelDisplayName') }}</span>
						<span class="profile-field__value">{{ user?.display_name || '-' }}</span>
					</div>
					<div class="profile-field">
						<span class="profile-field__label">{{ $t('system.users.colRoles') }}</span>
						<span class="profile-field__value">{{ roleLabel }}</span>
					</div>
				</div>
			</div>

			<div class="profile-card">
				<div class="profile-card__header">{{ $t('system.profile.cardPassword') }}</div>
				<div class="profile-card__body">
					<Form ref="pwdFormRef" :model="pwdForm" layout="vertical" @submit-success="handleChangePassword">
						<FormItem field="old_password" :label="$t('system.profile.labelCurrentPassword')" :rules="[{ required: true, message: $t('system.profile.currentPasswordRequired') }]" AsteriskPosition="end">
							<Input v-model="pwdForm.old_password" type="password" :placeholder="$t('system.profile.currentPasswordRequired')" />
						</FormItem>
						<FormItem field="new_password" :label="$t('system.users.labelNewPassword')" :rules="[{ required: true, message: $t('system.profile.newPasswordRequired') }, { minLength: 8, message: $t('system.profile.lengthHint') }]" AsteriskPosition="end">
							<Input v-model="pwdForm.new_password" type="password" :placeholder="$t('system.users.passwordTooShort')" />
						</FormItem>
						<FormItem field="confirm_password" :label="$t('system.profile.labelConfirmPassword')" :rules="[{ required: true, message: $t('system.profile.confirmRequired') }, {
							validator: (value, cb) => {
								if (value !== pwdForm.new_password) cb(tr('system.profile.mismatch'))
								else cb()
							},
						}]" AsteriskPosition="end">
							<Input v-model="pwdForm.confirm_password" type="password" :placeholder="$t('system.profile.confirmPlaceholder')" />
						</FormItem>
						<FormItem>
							<Button type="primary" html-type="submit" :loading="pwdLoading">{{ $t('system.profile.changePassword') }}</Button>
						</FormItem>
					</Form>
				</div>
			</div>

			<!-- 卡片外壳（.profile-card/__header/__body）由页面渲染：父级 scoped 样式
			     只作用于子组件的根元素，子组件内部节点拿不到这些规则 -->
			<div class="profile-card profile-card--full">
				<div class="profile-card__header">{{ $t('system.profile.cardTotp') }}</div>
				<div class="profile-card__body">
					<TwoFactorCard />
				</div>
			</div>
		</div>
	</div>
</template>

<style scoped>
.profile-grid {
	display: grid;
	grid-template-columns: 1fr 1fr;
	gap: 20px;
}

@media (max-width: 768px) {
	.profile-grid {
		grid-template-columns: 1fr;
	}
}

.profile-card {
	background: var(--ta-bg-card);
	border-radius: 12px;
	border: 1px solid var(--ta-border-light);
}

.profile-card__header {
	padding: 16px 20px;
	font-size: 15px;
	font-weight: 600;
	color: var(--ta-text-primary);
	border-bottom: 1px solid var(--ta-border-light);
}

.profile-card__body {
	padding: 20px;
}

/* 横跨两列的安全设置卡片 */
.profile-card--full {
	grid-column: 1 / -1;
}

.profile-field {
	display: flex;
	align-items: center;
	padding: 10px 0;
}

.profile-field + .profile-field {
	border-top: 1px solid var(--ta-border-lighter);
}

.profile-field__label {
	width: 80px;
	flex-shrink: 0;
	font-size: 13px;
	color: var(--ta-text-tertiary);
}

.profile-field__value {
	font-size: 14px;
	color: var(--ta-text-primary);
}
</style>
