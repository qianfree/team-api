<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
</script>

<template>
	<div class="tab-content">
		<!-- SMTP 连接 -->
		<SettingsSection :title="$t('system.settingsEmail.sectionSmtp')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsEmail.labelSmtpHost')">
					<AInput v-model="values['email_smtp_host']" placeholder="smtp.example.com" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsEmail.labelSmtpPort')">
					<AInputNumber
						:model-value="values['email_smtp_port'] as number"
						@change="(v: number | undefined) => values['email_smtp_port'] = v"
						:min="1" :max="65535"
						placeholder="587"
						style="width: 100%"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsEmail.labelSmtpUser')">
					<AInput v-model="values['email_smtp_username']" placeholder="user@example.com" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsEmail.labelSmtpPassword')">
					<AInputPassword v-model="values['email_smtp_password']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 发件设置 -->
		<SettingsSection :title="$t('system.settingsEmail.sectionSender')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsEmail.labelFrom')" :help="$t('system.settingsEmail.helpFrom')">
					<AInput v-model="values['email_smtp_from']" placeholder="noreply@example.com" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsEmail.labelFromName')" :help="$t('system.settingsEmail.helpFromName')">
					<AInput v-model="values['email_smtp_from_name']" placeholder="team-api" />
				</AFormItem>
			</div>
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsEmail.labelTls') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsEmail.descTls') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['email_smtp_tls']"
						@change="(v: string | number | boolean) => values['email_smtp_tls'] = v"
					/>
				</div>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
