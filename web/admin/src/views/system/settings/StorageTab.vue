<script setup lang="ts">
import { computed, watch } from 'vue'
import { IconCheck } from '@arco-design/web-vue/es/icon'
import SettingsSection from './SettingsSection.vue'
import { useFormValues } from './useSettings'
import { tr } from '@/i18n'
const values = useFormValues()

// Cloudflare R2 不分区，但 AWS SDK 签名要求非空 region，选中 R2 时自动填 auto
watch(
	() => values['storage_provider'],
	(provider) => {
		if (provider === 'r2' && !values['storage_region']) {
			values['storage_region'] = 'auto'
		}
	}
)

// /v1/files 允许文件类型快捷标签：点选把条目并入输入框，再点移出。
// 取值与后端 matchRelayFileType 条目形态对齐（MIME 前缀 / 扩展名）。
const typePresets = [
	{ label: tr('system.settingsStorage.presetImages'), entries: ['image/*'] },
	{ label: tr('system.settingsStorage.presetVideo'), entries: ['video/*'] },
	{ label: tr('system.settingsStorage.presetAudio'), entries: ['audio/*'] },
	{ label: tr('system.settingsStorage.presetDocs'), entries: ['pdf', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'txt', 'csv', 'md'] },
	{ label: tr('system.settingsStorage.presetArchives'), entries: ['zip', 'rar', '7z', 'tar', 'gz'] },
]

function parsedTypes(): string[] {
	return (values['relay_files_allowed_types'] ?? '')
		.toString()
		.split(',')
		.map((s: string) => s.trim().toLowerCase())
		.filter(Boolean)
}

const presetStates = computed(() =>
	typePresets.map((p) => ({ ...p, active: parsedTypes().every((e) => p.entries.includes(e)) }))
)

function togglePreset(entries: string[]): void {
	const cur = parsedTypes()
	const active = entries.every((e) => cur.includes(e))
	const next = active
		? cur.filter((e) => !entries.includes(e))
		: [...cur, ...entries.filter((e) => !cur.includes(e))]
	values['relay_files_allowed_types'] = next.join(',')
}
</script>

<template>
	<div class="tab-content">
		<!-- 连接配置 -->
		<SettingsSection :title="$t('system.settingsStorage.sectionConnection')">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsStorage.labelProvider')">
					<ASelect v-model="values['storage_provider']">
						<AOption value="minio" label="MinIO" />
						<AOption value="s3" label="AWS S3" />
						<AOption value="r2" label="Cloudflare R2" />
						<AOption value="oss" :label="$t('system.files.providerOss')" />
						<AOption value="cos" :label="$t('system.files.providerCos')" />
					</ASelect>
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelBucket')">
					<AInput v-model="values['storage_bucket']" placeholder="my-bucket" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelEndpoint')" class="field-full"
					help="S3/MinIO: https://s3.amazonaws.com, OSS: https://oss-cn-hangzhou.aliyuncs.com, R2: https://<account_id>.r2.cloudflarestorage.com">
					<AInput v-model="values['storage_endpoint']" placeholder="https://s3.amazonaws.com" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelRegion')" :help="$t('system.settingsStorage.helpRegion')">
					<AInput v-model="values['storage_region']" placeholder="us-east-1" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelPathPrefix')" :help="$t('system.settingsStorage.helpPathPrefix')">
					<AInput v-model="values['storage_path_prefix']" placeholder="team-api" />
				</AFormItem>
			</div>
		</SettingsSection>

		<!-- 认证 -->
		<SettingsSection :title="$t('system.settingsStorage.sectionAuth')">
			<div class="section-grid">
				<AFormItem label="Access Key ID">
					<AInputPassword v-model="values['storage_access_key_id']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
				<AFormItem label="Access Key Secret">
					<AInputPassword v-model="values['storage_access_key_secret']" :placeholder="$t('system.common.unchangedHint')" />
				</AFormItem>
			</div>
			<div class="switch-list">
				<div class="switch-item">
					<div class="switch-item__text">
						<div class="switch-item__label">{{ $t('system.settingsStorage.labelSsl') }}</div>
					</div>
					<ASwitch
						:model-value="!!values['storage_use_ssl']"
						@change="(v: string | number | boolean) => values['storage_use_ssl'] = v"
					/>
				</div>
			</div>
		</SettingsSection>

		<!-- /v1/files 素材上传 -->
		<SettingsSection :title="$t('system.settingsStorage.sectionFiles')">
			<div class="section-grid">
				<AFormItem :label="$t('system.settingsStorage.labelAllowedTypes')" class="field-full"
					:help="$t('system.settingsStorage.helpAllowedTypes')">
					<div class="types-field">
						<AInput v-model="values['relay_files_allowed_types']" placeholder="image/*" allow-clear />
						<div class="type-presets">
							<span class="type-presets-label">{{ $t('system.settingsStorage.presetsLabel') }}</span>
							<button v-for="p in presetStates" :key="p.label" type="button" class="preset-chip"
								:class="{ active: p.active }" @click="togglePreset(p.entries)">
								<IconCheck v-if="p.active" :size="12" />
								<span>{{ p.label }}</span>
							</button>
						</div>
					</div>
				</AFormItem>
			</div>
			<div class="grid-3">
				<AFormItem :label="$t('system.settingsStorage.labelMaxSizeMb')" :help="$t('system.settingsStorage.helpMaxSizeMb')">
					<AInputNumber :model-value="Number(values['relay_files_max_size_mb']) || 0"
						@change="(v: number | undefined) => values['relay_files_max_size_mb'] = v ?? 0"
						:min="1" :max="2048" style="width: 100%" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelTenantMaxMb')" :help="$t('system.settingsStorage.helpTenantMaxMb')">
					<AInputNumber :model-value="Number(values['relay_files_max_tenant_mb']) || 0"
						@change="(v: number | undefined) => values['relay_files_max_tenant_mb'] = v ?? 0"
						:min="0" :max="1048576" style="width: 100%" />
				</AFormItem>
				<AFormItem :label="$t('system.settingsStorage.labelUrlTtl')" :help="$t('system.settingsStorage.helpUrlTtl')">
					<AInputNumber :model-value="Number(values['relay_files_url_ttl_minutes']) || 0"
						@change="(v: number | undefined) => values['relay_files_url_ttl_minutes'] = v ?? 0"
						:min="5" :max="10080" style="width: 100%" />
				</AFormItem>
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
@import './common.css';

/* 输入框独占一行，快捷标签作为独立子行铺开，避免与输入框横向争位 */
.types-field {
	display: flex;
	flex-direction: column;
	gap: 8px;
	width: 100%;
}

.type-presets {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
}

.type-presets-label {
	font-size: 12px;
	color: var(--color-text-3);
	margin-right: 4px;
}

.preset-chip {
	display: inline-flex;
	align-items: center;
	gap: 4px;
	padding: 2px 12px;
	border-radius: 999px;
	font-size: 12px;
	line-height: 20px;
	color: var(--color-text-2);
	background: var(--color-fill-2);
	border: 1px solid var(--color-border-2);
	cursor: pointer;
	transition: color 0.2s ease, background-color 0.2s ease, border-color 0.2s ease;
}

.preset-chip:hover {
	color: rgb(var(--primary-6));
	border-color: rgb(var(--primary-6));
	background: var(--color-fill-1);
}

.preset-chip.active {
	color: #fff;
	background: rgb(var(--primary-6));
	border-color: rgb(var(--primary-6));
}

.preset-chip.active:hover {
	background: rgb(var(--primary-5));
	border-color: rgb(var(--primary-5));
}
</style>
