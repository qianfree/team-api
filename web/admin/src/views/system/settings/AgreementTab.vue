<script setup lang="ts">
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
</script>

<template>
	<div class="tab-content">
		<SettingsSection :title="$t('system.settingsAgreement.sectionAgreement')">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsAgreement.labelEnabled') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsAgreement.descEnabled') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['agreement_enabled']"
						@change="(v: string | number | boolean) => values['agreement_enabled'] = v"
					/>
				</div>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
