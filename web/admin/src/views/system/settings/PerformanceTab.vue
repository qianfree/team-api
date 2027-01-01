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
	<div class="perf-grid">
		<!-- QPS 限制 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionQps')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelSystemLevel') }}</label>
				<AInputNumber :model-value="num('global_qps_limit')" @change="(v: number | undefined) => set('global_qps_limit', v)" :min="0" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelTenantLevel') }}</label>
				<AInputNumber :model-value="num('tenant_qps_limit')" @change="(v: number | undefined) => set('tenant_qps_limit', v)" :min="0" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelUserLevel') }}</label>
				<AInputNumber :model-value="num('user_qps_limit')" @change="(v: number | undefined) => set('user_qps_limit', v)" :min="0" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelKeyLevel') }}</label>
				<AInputNumber :model-value="num('key_qps_limit')" @change="(v: number | undefined) => set('key_qps_limit', v)" :min="0" />
			</div>
		</SettingsSection>

		<!-- 并发限制 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionConcurrency')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelSystemMax') }}</label>
				<AInputNumber :model-value="num('global_concurrency_limit')" @change="(v: number | undefined) => set('global_concurrency_limit', v)" :min="0" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelTenantMax') }}</label>
				<AInputNumber :model-value="num('tenant_concurrency_limit')" @change="(v: number | undefined) => set('tenant_concurrency_limit', v)" :min="0" />
			</div>
		</SettingsSection>

		<!-- 超时设置 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionTimeout')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelRequestTimeout') }}</label>
				<AInputNumber :model-value="num('request_timeout_seconds')" @change="(v: number | undefined) => set('request_timeout_seconds', v)" :min="5" :max="600" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelStreamTimeout') }}</label>
				<AInputNumber :model-value="num('streaming_timeout_seconds')" @change="(v: number | undefined) => set('streaming_timeout_seconds', v)" :min="30" :max="3600" />
			</div>
		</SettingsSection>

		<!-- 批量写入 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionBatch')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelWriteSize') }}</label>
				<AInputNumber :model-value="num('batch_write_size')" @change="(v: number | undefined) => set('batch_write_size', v)" :min="1" :max="1000" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelWriteInterval') }}</label>
				<AInputNumber :model-value="num('batch_write_interval_ms')" @change="(v: number | undefined) => set('batch_write_interval_ms', v)" :min="100" :max="30000" />
			</div>
		</SettingsSection>

		<!-- 服务器资源保护 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionResource')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelMemoryLimit') }}</label>
				<AInputNumber :model-value="num('resource_memory_limit_percent')" @change="(v: number | undefined) => set('resource_memory_limit_percent', v)" :min="0" :max="100" />
			</div>
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelDiskLimit') }}</label>
				<AInputNumber :model-value="num('resource_disk_limit_percent')" @change="(v: number | undefined) => set('resource_disk_limit_percent', v)" :min="0" :max="100" />
			</div>
		</SettingsSection>

		<!-- 调试 -->
		<SettingsSection :title="$t('system.settingsPerformance.sectionDebug')">
			<div class="compact-row">
				<label>{{ $t('system.settingsPerformance.labelPprofPort') }}</label>
				<AInputNumber :model-value="num('pprof_port')" @change="(v: number | undefined) => set('pprof_port', v)" :min="0" :max="65535" />
			</div>
		</SettingsSection>
	</div>
</template>

<style scoped>
.perf-grid {
	display: grid;
	grid-template-columns: repeat(3, 1fr);
	gap: 16px;
	align-items: start;
}
/* 紧凑数字行卡片：减小内边距与标题间距，保持信息密度 */
.perf-grid :deep(.settings-section) {
	padding: 16px 20px 12px;
}
.perf-grid :deep(.settings-section__header) {
	margin-bottom: 8px;
}
.perf-grid :deep(.settings-section__body) {
	gap: 2px;
}
.compact-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
	padding: 5px 0;
}
.compact-row label {
	font-size: 13px;
	color: var(--ta-text-primary);
	white-space: nowrap;
	flex-shrink: 0;
}
.compact-row :deep(.arco-input-number) {
	width: 160px;
}

/* 宽屏三列、中屏两列、窄屏单列；行内输入框在窄屏收窄并允许换行，避免横向溢出 */
@media (max-width: 1280px) {
	.perf-grid {
		grid-template-columns: repeat(2, 1fr);
	}
}
@media (max-width: 1024px) {
	.perf-grid {
		grid-template-columns: 1fr;
		gap: 12px;
	}
	.compact-row {
		flex-wrap: wrap;
	}
	.compact-row :deep(.arco-input-number) {
		width: 140px;
		max-width: 60%;
	}
}
</style>
