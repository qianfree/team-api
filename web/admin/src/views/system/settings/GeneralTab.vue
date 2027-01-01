<script setup lang="ts">
import { computed } from 'vue'
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
import { tr } from '@/i18n'
const values = useFormValues()

// 维护时长必须是 Go duration 格式（如 2h、30m、1h30m）：
// API 维护中间件按此格式解析 Retry-After，输入中文（如「2小时」）会静默回退默认 300s
const DURATION_PATTERN = /^(\d+(\.\d+)?(ms|s|m|h))+$/
const durationInvalid = computed(() => {
	const v = (values['maintenance_duration'] ?? '').toString().trim()
	return v !== '' && !DURATION_PATTERN.test(v)
})
const durationHelp = computed(() =>
	durationInvalid.value ? tr('system.settingsGeneral.durationHelpInvalid') : tr('system.settingsGeneral.durationHelpOk')
)

// 关闭维护模式时自动清空提示信息和时长
function handleMaintenanceModeChange(enabled: boolean) {
	values['maintenance_mode'] = enabled
	if (!enabled) {
		values['maintenance_message'] = ''
		values['maintenance_duration'] = ''
	}
}
</script>

<template>
	<div class="tab-content">
		<!-- 基本信息 -->
		<SettingsSection :title="$t('system.settingsGeneral.sectionBasic')" :desc="$t('system.settingsGeneral.descBasic')">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsGeneral.labelSiteName')">
					<AInput v-model="values['site_name']" placeholder="Team-API" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelPricingTimezone')" :help="$t('system.settingsGeneral.helpPricingTimezone')">
					<AInput v-model="values['pricing_time_timezone']" placeholder="Asia/Shanghai" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelSiteDescription')" class="field-full">
					<AInput v-model="values['site_description']" :placeholder="$t('system.settingsGeneral.placeholderSiteDescription')" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelConsoleUrl')" :help="$t('system.settingsGeneral.helpConsoleUrl')" class="field-full">
					<AInput v-model="values['tenant_console_url']" placeholder="https://console.example.com" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelSiteUrl')" :help="$t('system.settingsGeneral.helpSiteUrl')" class="field-full">
					<AInput v-model="values['site_url']" placeholder="https://api.example.com" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 注册设置 -->
		<SettingsSection :title="$t('system.settingsGeneral.sectionRegister')" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsGeneral.labelOpenRegister') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsGeneral.descOpenRegister') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['register_enabled']"
						@change="(v: string | number | boolean) => values['register_enabled'] = v"
					/>
				</div>
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsGeneral.labelEmailVerify') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsGeneral.descEmailVerify') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['register_email_verification']"
						@change="(v: string | number | boolean) => values['register_email_verification'] = v"
					/>
				</div>
			</div>
			<div class="grid-3">
				<AFormItem :label="$t('system.settingsGeneral.labelIpHourly')" :help="$t('system.settingsGeneral.helpIpHourly')">
					<AInputNumber
						:model-value="values['register_ip_limit_per_hour'] as number"
						@change="(v: number | undefined) => values['register_ip_limit_per_hour'] = v ?? 50"
						:min="0" :max="200" style="width: 100%"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelIpDaily')" :help="$t('system.settingsGeneral.helpIpDaily')">
					<AInputNumber
						:model-value="values['register_ip_limit_per_day'] as number"
						@change="(v: number | undefined) => values['register_ip_limit_per_day'] = v ?? 500"
						:min="0" :max="1000" style="width: 100%"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelGlobalPerMinute')" :help="$t('system.settingsGeneral.helpGlobalPerMinute')">
					<AInputNumber
						:model-value="values['register_global_limit_per_minute'] as number"
						@change="(v: number | undefined) => values['register_global_limit_per_minute'] = v ?? 50"
						:min="0" :max="200" style="width: 100%"
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 维护模式 -->
		<SettingsSection :title="$t('system.settingsGeneral.sectionMaintenance')" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsGeneral.labelMaintenanceMode') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsGeneral.descMaintenanceMode') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['maintenance_mode']"
						@change="handleMaintenanceModeChange"
					/>
				</div>
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsGeneral.labelApiMaintenance') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsGeneral.descApiMaintenance') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['api_maintenance_enabled']"
						@change="(v: string | number | boolean) => values['api_maintenance_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsGeneral.labelMaintenanceMessage')">
					<AInput v-model="values['maintenance_message']" :placeholder="$t('system.settingsGeneral.placeholderMaintenanceMessage')" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsGeneral.labelMaintenanceDuration')" :validate-status="durationInvalid ? 'error' : undefined" :help="durationHelp">
					<AInput v-model="values['maintenance_duration']" :placeholder="$t('system.settingsGeneral.placeholderDuration')" allow-clear />
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
