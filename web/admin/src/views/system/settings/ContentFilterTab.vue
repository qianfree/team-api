<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
</script>

<template>
	<div class="tab-content">
		<!-- 过滤策略 -->
		<SettingsSection :title="$t('system.settingsContentFilter.sectionMode')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsContentFilter.sectionMode')" :help="$t('system.settingsContentFilter.helpMode')">
					<ASelect v-model="values['content_filter_mode']">
						<AOption value="off" :label="$t('system.settingsContentFilter.optionOff')" />
						<AOption value="log" :label="$t('system.settingsContentFilter.optionLog')" />
						<AOption value="replace" :label="$t('system.settingsContentFilter.optionReplace')" />
						<AOption value="block" :label="$t('system.settingsContentFilter.optionBlock')" />
					</ASelect>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 过滤配置 -->
		<SettingsSection :title="$t('system.settingsContentFilter.sectionConfig')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsContentFilter.labelWords')" :help="$t('system.settingsContentFilter.helpWords')" class="field-full">
					<ATextarea
						v-model="values['content_filter_words']"
						:auto-size="{ minRows: 3, maxRows: 8 }"
						:placeholder="$t('system.settingsContentFilter.placeholderWords')"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsContentFilter.labelReplacement')" :help="$t('system.settingsContentFilter.helpReplacement')">
					<AInput v-model="values['content_filter_replacement']" placeholder="***" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsContentFilter.labelBlockMessage')" :help="$t('system.settingsContentFilter.helpBlockMessage')">
					<AInput v-model="values['content_filter_response']" :placeholder="$t('system.settingsContentFilter.placeholderBlockMessage')" />
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
