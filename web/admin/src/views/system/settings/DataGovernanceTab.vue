<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()

function num(key: string) {
	return Number(values[key]) || 0
}
function set(key: string, v: number | undefined): void {
	values[key] = v ?? 0
}
</script>

<template>
	<div class="tab-content">
		<!-- 日志保留 -->
		<SettingsSection :title="$t('system.settingsDataGovernance.sectionLogs')">
			<div class="grid-3">
				<AFormItem :label="$t('system.settingsDataGovernance.labelApiLogsDays')">
					<AInputNumber :model-value="num('data_retention_api_logs_days')" @change="(v: number | undefined) => set('data_retention_api_logs_days', v)" :min="7" :max="3650" style="width: 100%" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsDataGovernance.labelOpLogsDays')">
					<AInputNumber :model-value="num('data_retention_operation_logs_days')" @change="(v: number | undefined) => set('data_retention_operation_logs_days', v)" :min="30" :max="3650" style="width: 100%" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsDataGovernance.labelTempDataDays')">
					<AInputNumber :model-value="num('data_retention_temp_data_days')" @change="(v: number | undefined) => set('data_retention_temp_data_days', v)" :min="1" :max="30" style="width: 100%" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 数据导出 -->
		<SettingsSection :title="$t('system.settingsDataGovernance.sectionExport')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsDataGovernance.labelExportDays')">
					<AInputNumber :model-value="num('data_export_expiry_days')" @change="(v: number | undefined) => set('data_export_expiry_days', v)" :min="1" :max="30" style="width: 100%" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 文件保留 -->
		<SettingsSection :title="$t('system.settingsDataGovernance.sectionFileRetention')" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsDataGovernance.labelFileRetention') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['file_retention_enabled']"
						@change="(v: string | number | boolean) => values['file_retention_enabled'] = v"
					/>
				</div>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
