<script setup lang="ts">
import { ref } from 'vue'
import { I18nT } from 'vue-i18n'
import { IconExclamationCircle } from '@arco-design/web-vue/es/icon'
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()
const showPolicyGuide = ref(false)
</script>

<template>
	<div class="tab-content">
		<!-- 自动探测 -->
		<SettingsSection :title="$t('system.settingsChannel.sectionAutoTest')">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsChannel.labelAutoTest') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsChannel.descAutoTest') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['channel_auto_test_enabled']"
						@change="(v: string | number | boolean) => values['channel_auto_test_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsChannel.labelInterval')">
					<AInputNumber
						:model-value="values['channel_auto_test_interval_minutes'] as number"
						@change="(v: number | undefined) => values['channel_auto_test_interval_minutes'] = v ?? 5"
						:min="1" :max="1440" style="width: 100%"
					/>
				</AFormItem>
			</div>
			<div class="section-note">
				{{ $t('system.settingsChannel.noteAutoTest') }}
			</div>
		</SettingsSection>

		<!-- 自动禁用 -->
		<SettingsSection :title="$t('system.settingsChannel.sectionAutoDisable')" size="half">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsChannel.labelAutoDisable') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsChannel.descAutoDisable') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['channel_auto_disable_enabled']"
						@change="(v: string | number | boolean) => values['channel_auto_disable_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsChannel.labelSnapshotDays')">
					<AInputNumber
						:model-value="values['health_snapshot_retention_days'] as number"
						@change="(v: number | undefined) => values['health_snapshot_retention_days'] = v ?? 7"
						:min="1" :max="90" style="width: 100%"
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 代理设置 -->
		<SettingsSection :title="$t('system.settingsChannel.sectionProxy')" size="half">
			<AFormItem :label="$t('system.settingsChannel.labelProxyUrl')" class="field-full">
				<AInput
					:model-value="values['channel_proxy_url'] as string"
					@input="(v: string) => values['channel_proxy_url'] = v"
					placeholder="http://127.0.0.1:7890"
					allow-clear
				/>
			</AFormItem>
			<div class="section-note">
				{{ $t('system.settingsChannel.noteProxy') }}
			</div>
		</SettingsSection>

		<!-- 路由策略 -->
		<SettingsSection :title="$t('system.settingsChannel.sectionPolicy')">
			<template #extra>
				<IconExclamationCircle class="help-icon" :size="16" @click="showPolicyGuide = true" />
			</template>
			<AFormItem :label="$t('system.settingsChannel.labelPolicyOverride')" class="field-full">
				<ATextarea
					:model-value="values['channel_routing_policy'] as string"
					@input="(v: string) => values['channel_routing_policy'] = v"
					:auto-size="{ minRows: 4, maxRows: 12 }"
					placeholder='{"tierFactors":{"secondary":0.3},"breaker":{"failThreshold":5}}'
					allow-clear
				/>
			</AFormItem>
			<div class="section-note">
				{{ $t('system.settingsChannel.policyNoteA') }}<b>{{ $t('system.settingsChannel.policyNoteBold') }}</b>{{ $t('system.settingsChannel.policyNoteB') }}
			</div>
		</SettingsSection>

		<!-- 同步图片异步化 -->
		<SettingsSection :title="$t('system.settingsChannel.sectionSyncImage')">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsChannel.labelSyncImageAsync') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsChannel.descSyncImageAsync') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['sync_image_async_enabled']"
						@change="(v: string | number | boolean) => values['sync_image_async_enabled'] = v"
					/>
				</div>
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsChannel.labelRehostUrl') }}</div>
						<div class="switch-item__desc">{{ $t('system.settingsChannel.descRehostUrl') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['sync_image_rehost_url']"
						@change="(v: string | number | boolean) => values['sync_image_rehost_url'] = v"
					/>
				</div>
			</div>
		</SettingsSection>

		<!-- 路由策略功能说明弹窗 -->
		<AModal v-model:visible="showPolicyGuide" :title="$t('system.settingsChannel.guideTitle')" :width="720" :footer="false">
			<div class="policy-guide">
				<div class="guide-warning">
					<IconExclamationCircle :size="16" class="warning-icon" />
					<div>
						<b>{{ $t('system.settingsChannel.guideWarningBold') }}</b>
						{{ $t('system.settingsChannel.guideWarningText') }}
					</div>
				</div>

				<p class="guide-intro">
					{{ $t('system.settingsChannel.guideIntro') }}
				</p>

				<div class="guide-section">
					<div class="guide-title"><span class="guide-index">1</span>{{ $t('system.settingsChannel.guideSection1') }}</div>
					<p>{{ $t('system.settingsChannel.guideScoreIntro') }}</p>
					<p><code>W(c) = baseWeight × tierFactor × healthFactor × headroom^γ × costFactor × rampFactor × protoFactor</code></p>
				</div>

				<div class="guide-section">
					<div class="guide-title"><span class="guide-index">2</span>{{ $t('system.settingsChannel.guideSection2') }}</div>
					<div class="policy-table-wrap">
						<table class="policy-table">
							<thead>
								<tr>
									<th>{{ $t('system.settingsChannel.thGroup') }}</th>
									<th>{{ $t('system.settingsChannel.thFields') }}</th>
									<th>{{ $t('system.settingsChannel.thEffect') }}</th>
								</tr>
							</thead>
							<tbody>
								<tr>
									<td>tierFactors</td>
									<td>primary 1.0 / secondary 0.15 / reserve 0.02</td>
									<td>{{ $t('system.settingsChannel.tdTierEffect') }}</td>
								</tr>
								<tr>
									<td>health</td>
									<td>alpha 2 / latRefMs 3000</td>
									<td>{{ $t('system.settingsChannel.tdHealthEffect') }}</td>
								</tr>
								<tr>
									<td>load</td>
									<td>gamma 2 / leaseSeconds 90</td>
									<td>{{ $t('system.settingsChannel.tdLoadEffect') }}</td>
								</tr>
								<tr>
									<td>cost</td>
									<td>beta 0.5 / min 0.5 / max 2.0</td>
									<td>{{ $t('system.settingsChannel.tdCostEffect') }}</td>
								</tr>
								<tr>
									<td>ramp</td>
									<td>windowSeconds 120 / floor 0.05</td>
									<td>{{ $t('system.settingsChannel.tdRampEffect') }}</td>
								</tr>
								<tr>
									<td>binding</td>
									<td>{{ $t('system.settingsChannel.tdBindingKey') }}</td>
									<td>{{ $t('system.settingsChannel.tdBindingEffect') }}</td>
								</tr>
								<tr>
									<td>retry</td>
									<td>{{ $t('system.settingsChannel.tdRetryKey') }}</td>
									<td>{{ $t('system.settingsChannel.tdRetryEffect') }}</td>
								</tr>
								<tr>
									<td>breaker</td>
									<td>{{ $t('system.settingsChannel.tdBreakerKey') }}</td>
									<td>{{ $t('system.settingsChannel.tdBreakerEffect') }}</td>
								</tr>
								<tr>
									<td>session</td>
									<td>{{ $t('system.settingsChannel.tdSessionKey') }}</td>
									<td>{{ $t('system.settingsChannel.tdSessionEffect') }}</td>
								</tr>
								<tr>
									<td>replay</td>
									<td>unsafeModes / safeModes</td>
									<td>{{ $t('system.settingsChannel.tdReplayEffect') }}</td>
								</tr>
								<tr>
									<td>proto</td>
									<td>responsesMismatch 0.25 / chatBridgeMismatch 0.75</td>
									<td>{{ $t('system.settingsChannel.tdProtoEffect') }}</td>
								</tr>
							</tbody>
						</table>
					</div>
				</div>

				<div class="guide-section">
					<div class="guide-title"><span class="guide-index">3</span>{{ $t('system.settingsChannel.guideSection3') }}</div>
					<ol class="guide-rules">
						<li>
							<I18nT keypath="system.settingsChannel.ruleShallow" tag="span" scope="global">
								<template #bold><b>{{ $t('system.settingsChannel.ruleShallowBold') }}</b></template>
								<template #code><code>{ "breaker": { "failThreshold": 5 } }</code></template>
							</I18nT>
						</li>
						<li>
							<code>tierFactors</code>
							<I18nT keypath="system.settingsChannel.ruleMerge" tag="span" scope="global">
								<template #a><code>secondary</code></template>
								<template #b><code>primary</code></template>
								<template #c><code>reserve</code></template>
							</I18nT>
						</li>
						<li>
							<I18nT keypath="system.settingsChannel.ruleArray" tag="span" scope="global">
								<template #code><code>replay.unsafeModes / safeModes</code></template>
								<template #bold><b>{{ $t('system.settingsChannel.ruleArrayBold') }}</b></template>
							</I18nT>
						</li>
						<li>
							<I18nT keypath="system.settingsChannel.ruleCamel" tag="span" scope="global">
								<template #good><code>latRefMs</code></template>
								<template #bad><code>lat_ref_ms</code></template>
							</I18nT>
						</li>
						<li>{{ $t('system.settingsChannel.ruleClear') }}</li>
					</ol>
				</div>

				<div class="guide-section">
					<div class="guide-title"><span class="guide-index">4</span>{{ $t('system.settingsChannel.guideSection4') }}</div>
					<p>
						<I18nT keypath="system.settingsChannel.guideValidation" tag="span" scope="global">
							<template #a><code>tierFactors.primary</code></template>
							<template #b><code>health.alpha</code></template>
							<template #c><code>cost.min</code></template>
							<template #d><code>cost.max</code></template>
							<template #e><code>backoffMaxMs</code></template>
							<template #f><code>backoffBaseMs</code></template>
							<template #g><code>cooldownMaxSeconds</code></template>
							<template #h><code>cooldownSeconds</code></template>
						</I18nT>
					</p>
				</div>

				<div class="guide-example">
					<div class="guide-example-title">{{ $t('system.settingsChannel.guideExampleTitle') }}</div>
					<pre><code>{
  "version": 1,
  "tierFactors": { "secondary": 0.3 },
  "breaker": { "failThreshold": 5, "autoDisableAfterSeconds": 300 },
  "retry": { "totalDeadlineSeconds": 45, "failoverBudget": 3 },
  "binding": { "ttlSeconds": 900 }
}</code></pre>
					<p>
						{{ $t('system.settingsChannel.exampleMeaning') }}
					</p>
					<p>
						<I18nT keypath="system.settingsChannel.exampleSecond" tag="span" scope="global">
							<template #code><code>{ "health": { "latRefMs": 1500 }, "cost": { "beta": 1.0 } }</code></template>
						</I18nT>
					</p>
				</div>
			</div>
		</AModal>
	</div>
</template>

<style scoped>
@import './common.css';
.section-note {
	color: var(--ta-text-tertiary);
	font-size: 12px;
	line-height: 1.7;
}
.help-icon {
	color: var(--ta-text-tertiary);
	cursor: pointer;
	transition: color 0.2s;
	flex: 0 0 auto;
}
.help-icon:hover {
	color: rgb(var(--arcoblue-6));
}

/* 路由策略说明弹窗（样式惯例对齐 ChannelsPage 调度说明弹窗） */
.policy-guide {
	color: var(--color-text-1);
	font-size: 13px;
	line-height: 1.7;
	max-height: 65vh;
	overflow-y: auto;
	padding-right: 6px;
}
.policy-guide .guide-intro {
	margin: 0 0 14px;
	color: var(--color-text-2);
}
.policy-guide .guide-section {
	margin-bottom: 16px;
}
.policy-guide .guide-title {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-bottom: 6px;
	font-weight: 600;
}
.policy-guide .guide-index {
	display: inline-flex;
	width: 22px;
	height: 22px;
	align-items: center;
	justify-content: center;
	flex: 0 0 22px;
	border-radius: 50%;
	color: rgb(var(--arcoblue-6));
	background: var(--color-primary-light-1);
	font-size: 12px;
}
.policy-guide p {
	margin: 0;
}
.policy-guide p + p {
	margin-top: 6px;
}
.policy-guide code {
	padding: 1px 4px;
	border-radius: 3px;
	color: rgb(var(--arcoblue-6));
	background: var(--color-primary-light-1);
}
.guide-warning {
	display: flex;
	gap: 8px;
	padding: 10px 12px;
	margin-bottom: 14px;
	border-radius: 6px;
	background: var(--color-warning-light-1);
}
.guide-warning .warning-icon {
	color: rgb(var(--warning-6));
	flex: 0 0 auto;
	margin-top: 3px;
}
.guide-rules {
	margin: 0;
	padding-left: 20px;
}
.guide-rules li {
	margin-bottom: 4px;
}
.policy-table-wrap {
	overflow-x: auto;
}
.policy-table {
	width: 100%;
	border-collapse: collapse;
	font-size: 12.5px;
}
.policy-table th,
.policy-table td {
	padding: 8px 10px;
	border-bottom: 1px solid var(--color-fill-2);
	text-align: left;
	vertical-align: top;
}
.policy-table th {
	font-weight: 600;
	white-space: nowrap;
	background: var(--color-fill-1);
}
.policy-table td:first-child {
	white-space: nowrap;
	font-weight: 500;
	color: var(--color-text-1);
}
.policy-guide .guide-example {
	padding: 14px 16px;
	border-radius: 6px;
	background: var(--color-fill-2);
}
.policy-guide .guide-example-title {
	margin-bottom: 6px;
	font-weight: 600;
}
.policy-guide .guide-example p {
	margin: 8px 0 0;
}
.policy-guide pre {
	margin: 8px 0 0;
	padding: 12px 14px;
	border-radius: 6px;
	background: var(--color-fill-1);
	overflow-x: auto;
	font-size: 12.5px;
}
.policy-guide pre code {
	padding: 0;
	background: none;
	color: inherit;
}
</style>
