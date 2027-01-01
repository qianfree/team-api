<script setup lang="ts">
import { ref, watch } from 'vue'
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
const values = useFormValues()

// 黑名单列表以标签形式编辑（一条规则一个标签），存库为 JSON 字符串数组。
// 标签数组与库值之间单向同步：输入只写回表单值，库值变化（加载/保存刷新）才反向同步。
const ipBlacklistTags = ref<string[]>([])

// 存库 JSON → 标签数组（脏格式容错为空）
function parseBlacklistTags(raw: unknown): string[] {
  try {
    const arr = JSON.parse(String(raw ?? '[]'))
    return Array.isArray(arr) ? arr.map(String) : []
  } catch {
    return []
  }
}

// 服务器加载/保存刷新时把库值同步进标签；与当前标签一致时跳过（自己写回的回环）
watch(() => values['ip_blacklist_list'], (raw) => {
  const tags = parseBlacklistTags(raw)
  if (JSON.stringify(tags) === JSON.stringify(ipBlacklistTags.value)) return
  ipBlacklistTags.value = tags
}, { immediate: true })

// 输入单向写回表单值
watch(ipBlacklistTags, (tags) => {
  values['ip_blacklist_list'] = JSON.stringify(tags)
})

// 示例禁用词为真实会屏蔽的中文词，属输入示例数据，不进词典
const forbiddenWordsPlaceholder = 'admin,system,root,api,test,administrator,管理员,系统' // i18n-ignore: 输入示例数据
</script>

<template>
	<div class="tab-content">
		<!-- 登录安全 -->
		<SettingsSection :title="$t('system.settingsSecurity.sectionLogin')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsSecurity.labelMaxAttempts')">
					<AInputNumber
						:model-value="values['login_max_attempts'] as number"
						@change="(v: number | undefined) => values['login_max_attempts'] = v ?? 5"
						:min="1" :max="30" style="width: 100%"
					/>
				</AFormItem>
				<AFormItem :label="$t('system.settingsSecurity.labelLockoutMinutes')">
					<AInputNumber
						:model-value="values['login_lockout_minutes'] as number"
						@change="(v: number | undefined) => values['login_lockout_minutes'] = v ?? 30"
						:min="1" :max="1440" style="width: 100%"
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 滑块验证码 -->
		<SettingsSection :title="$t('system.settingsSecurity.sectionCaptcha')" :desc="$t('system.settingsSecurity.descCaptcha')" size="half">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsSecurity.labelCaptchaExpire')">
					<AInputNumber
						:model-value="values['captcha_expire_seconds'] as number"
						@change="(v: number | undefined) => values['captcha_expire_seconds'] = v ?? 300"
						:min="60" :max="600" style="width: 100%"
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- Turnstile 人机验证 -->
		<SettingsSection :title="$t('system.settingsSecurity.sectionTurnstile')" :desc="$t('system.settingsSecurity.descTurnstile')">
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsSecurity.labelTurnstileEnabled') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['turnstile_enabled']"
						@change="(v: string | number | boolean) => values['turnstile_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem label="Site Key">
					<AInput
						:model-value="values['turnstile_site_key'] ?? ''"
						@update:model-value="(v: string) => values['turnstile_site_key'] = v"
						placeholder="Cloudflare Turnstile Site Key"
					/>
				</AFormItem>
				<AFormItem label="Secret Key">
					<AInputPassword
						:model-value="values['turnstile_secret_key'] ?? ''"
						@update:model-value="(v: string) => values['turnstile_secret_key'] = v"
						placeholder="Cloudflare Turnstile Secret Key"
					/>
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 注册禁用词 -->
		<SettingsSection
			:title="$t('system.settingsSecurity.labelForbiddenWords')"
			:desc="$t('system.settingsSecurity.descForbiddenWords')"
		>
				<div class="section-grid">
					<AFormItem :label="$t('system.settingsSecurity.labelForbiddenList')" class="field-full">
						<ATextarea
							:model-value="values['register_forbidden_words'] ?? ''"
							@update:model-value="(v: string) => values['register_forbidden_words'] = v"
							:placeholder="forbiddenWordsPlaceholder"
							:auto-size="{ minRows: 3, maxRows: 6 }"
						/>
					</AFormItem>
				</div>
		</SettingsSection>

		<!-- IP 黑名单 -->
		<SettingsSection
			:title="$t('system.settingsSecurity.sectionIpBlacklist')"
			:desc="$t('system.settingsSecurity.descIpBlacklist')"
		>
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsSecurity.labelIpBlacklistEnabled') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['ip_blacklist_enabled']"
						@change="(v: string | number | boolean) => values['ip_blacklist_enabled'] = v"
					/>
				</div>
			</div>
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsSecurity.labelBlacklistList')" class="field-full">
					<AInputTag
						v-model="ipBlacklistTags"
						:placeholder="$t('system.settingsSecurity.placeholderBlacklist')"
						unique-value
						allow-clear
					/>
					<template #extra>
						<span class="field-help">{{ $t('system.settingsSecurity.helpBlacklist') }}</span>
					</template>
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';
</style>
