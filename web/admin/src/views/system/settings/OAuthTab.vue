<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
</script>

<template>
	<div class="tab-content">
		<!-- 通用设置 -->
		<SettingsSection :title="$t('system.settingsOauth.sectionGeneral')">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsOauth.labelAutoRegister') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsOauth.descAutoRegister') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['oauth_auto_register']"
						@change="(v: string | number | boolean) => values['oauth_auto_register'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsOauth.labelDefaultTenant')" :help="$t('system.settingsOauth.helpDefaultTenant')" class="field-full">
					<AInput v-model="values['oauth_tenant_code']" :placeholder="$t('system.settingsOauth.placeholderTenantCode')" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- GitHub -->
		<SettingsSection title="GitHub" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsOauth.labelGithubEnabled') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['oauth_github_enabled']"
						@change="(v: string | number | boolean) => values['oauth_github_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem label="Client ID">
					<AInputPassword v-model="values['oauth_github_client_id']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
				<AFormItem label="Client Secret">
					<AInputPassword v-model="values['oauth_github_client_secret']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- Google -->
		<SettingsSection title="Google" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsOauth.labelGoogleEnabled') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['oauth_google_enabled']"
						@change="(v: string | number | boolean) => values['oauth_google_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem label="Client ID">
					<AInputPassword v-model="values['oauth_google_client_id']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
				<AFormItem label="Client Secret">
					<AInputPassword v-model="values['oauth_google_client_secret']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
