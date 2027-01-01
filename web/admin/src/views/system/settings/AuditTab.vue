<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
</script>

<template>
	<div class="tab-content">
		<!-- 审计级别 -->
		<SettingsSection :title="$t('system.settingsAudit.sectionAudit')">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsAudit.labelAuditLevel')" :help="$t('system.settingsAudit.helpAuditLevel')">
					<ASelect v-model="values['audit_level']">
						<AOption value="full" :label="$t('system.settingsAudit.optionFull')" />
						<AOption value="full_text" :label="$t('system.settingsAudit.optionFullText')" />
						<AOption value="masked" :label="$t('system.settingsAudit.optionMasked')" />
						<AOption value="question_only" :label="$t('system.settingsAudit.optionQuestionOnly')" />
						<AOption value="meta_only" :label="$t('system.settingsAudit.optionMetaOnly')" />
						<AOption value="none" :label="$t('system.settingsAudit.optionNone')" />
					</ASelect>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 日志保留期在「数据治理」页统一配置（data_retention_api_logs_days / data_retention_operation_logs_days） -->
	</div>
</template>

<style scoped>
@import './common.css';
</style>
