<script setup lang="ts">
import { ref, onMounted } from 'vue'
import request from '@/utils/request'
import { toast } from '@/utils/toast'
import { tr } from '@/i18n'

const auditLevel = ref('masked')
const levelLoading = ref(false)
const saveLoading = ref(false)

// 审计级别选项必须与后端可写值全集一致（label/desc 为显示文案，value 为稳定标识）
const levelOptions = [
	{ label: tr('settings.audit.full'), value: 'full', desc: tr('settings.audit.fullDesc') },
	{ label: tr('settings.audit.fullText'), value: 'full_text', desc: tr('settings.audit.fullTextDesc') },
	{ label: tr('settings.audit.masked'), value: 'masked', desc: tr('settings.audit.maskedDesc') },
	{ label: tr('settings.audit.questionOnly'), value: 'question_only', desc: tr('settings.audit.questionOnlyDesc') },
	{ label: tr('settings.audit.metaOnly'), value: 'meta_only', desc: tr('settings.audit.metaOnlyDesc') },
	{ label: tr('settings.audit.none'), value: 'none', desc: tr('settings.audit.noneDesc') },
]

async function fetchAuditConfig() {
	levelLoading.value = true
	try {
		const res: any = await request.get('/tenant/audit/config')
		const data = res.data?.data
		auditLevel.value = data?.audit_level || 'masked'
	} catch {
	} finally {
		levelLoading.value = false
	}
}

async function saveAuditConfig() {
	saveLoading.value = true
	try {
		await request.put('/tenant/audit/config', { audit_level: auditLevel.value })
		toast.success(tr('settings.audit.saveSuccess'))
	} catch {
	} finally {
		saveLoading.value = false
	}
}

onMounted(() => {
	fetchAuditConfig()
})
</script>

<template>
	<div class="space-y-6">
		<!-- Page Header -->
		<div class="page-header">
			<div>
				<h1 class="page-title">{{ $t('route.auditConfig.title') }}</h1>
				<p class="page-description">{{ $t('settings.audit.description') }}</p>
			</div>
		</div>

		<div class="card">
			<div class="card-header">
				<h2 class="text-lg font-semibold text-ink">{{ $t('settings.audit.levelTitle') }}</h2>
			</div>
			<div class="card-body space-y-4">
				<!-- Level selector -->
				<div class="space-y-3">
					<label class="input-label">{{ $t('settings.audit.levelLabel') }}</label>
					<div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
						<div
							v-for="opt in levelOptions"
							:key="opt.value"
							class="p-4 rounded-xl border-2 cursor-pointer transition-all duration-200"
							:class="[
								auditLevel === opt.value
									? 'border-primary-500 bg-primary-50'
									: 'border-line hover:border-line-strong',
							]"
							@click="auditLevel = opt.value"
						>
							<div class="flex items-center gap-2">
								<div
									class="h-4 w-4 rounded-full border-2 flex items-center justify-center"
									:class="auditLevel === opt.value ? 'border-primary-500' : 'border-line-strong'"
								>
									<div v-if="auditLevel === opt.value" class="h-2 w-2 rounded-full bg-primary-500"></div>
								</div>
								<span class="text-sm font-medium" :class="auditLevel === opt.value ? 'text-primary-700' : 'text-ink-2'">
									{{ opt.label }}
								</span>
							</div>
							<p class="text-xs text-ink-3 mt-1 ml-6">{{ opt.desc }}</p>
						</div>
					</div>
				</div>

				<div class="flex justify-end pt-2">
					<button
						class="btn btn-primary"
						:disabled="saveLoading"
						@click="saveAuditConfig"
					>
						{{ saveLoading ? $t('settings.common.saving') : $t('settings.common.saveConfig') }}
					</button>
				</div>
			</div>
		</div>
	</div>
</template>
