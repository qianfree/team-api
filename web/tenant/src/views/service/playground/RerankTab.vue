<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { NInput, NInputNumber } from 'naive-ui'
import { createPlaygroundApi } from '@/utils/playgroundApi'
import Icon from '@/components/common/Icon.vue'
import BaseSelect from '../../../components/common/BaseSelect.vue'
import { tr } from '@/i18n'

interface ModelItem {
	model_id: string
	model_name: string
	category: string
	billing_mode?: string | null
	per_request_price?: number | null
	input_price?: number | null
	output_price?: number | null
}
const props = defineProps<{ models: ModelItem[]; apiKey: string }>()

const sending = ref(false)
const errorMessage = ref('')
const selectedModel = ref(props.models[0]?.model_id || '')
// models 由父组件异步加载，setup 阶段可能为空；列表变化时若当前选中模型不在列表内
//（如切换 API Key 后模型范围变化）则自动重置为第一个
watch(
	() => props.models,
	models => {
		if (!selectedModel.value || !models.some(m => m.model_id === selectedModel.value)) {
			selectedModel.value = models[0]?.model_id || ''
		}
	},
)
const selectedModelItem = computed(() =>
	props.models.find(m => m.model_id === selectedModel.value),
)
const query = ref('')
const documentsText = ref('')
const topN = ref<number | undefined>(undefined)
const modelOptions = computed(() => props.models.map(m => ({ value: m.model_id, label: m.model_name || m.model_id })))

interface RerankResult { index: number; relevance_score: number; document?: { text: string } }
const results = ref<RerankResult[]>([])
const tokenUsage = reactive({ promptTokens: 0, totalTokens: 0 })

async function rerank() {
	if (!query.value.trim() || !documentsText.value.trim() || !selectedModel.value) return
	const docs = documentsText.value.split('\n').filter(d => d.trim())
	if (docs.length === 0) return

	sending.value = true
	errorMessage.value = ''
	results.value = []

	try {
		const api = createPlaygroundApi(props.apiKey)
		const res = await api.post('/v1/rerank', {
			model: selectedModel.value,
			query: query.value,
			documents: docs,
			top_n: topN.value || undefined,
		})

		const data = res.data
		results.value = data.results || []
		const usage = data.usage || {}
		tokenUsage.promptTokens = usage.prompt_tokens || 0
		tokenUsage.totalTokens = usage.total_tokens || 0
	} catch (e) {
		console.error(e)
		errorMessage.value = (e as any)?.message || tr('playground.common.requestFailedRetry')
	} finally {
		sending.value = false
	}
}

function scoreColor(score: number) {
	if (score >= 0.8) return 'bg-emerald-500'
	if (score >= 0.5) return 'bg-amber-500'
	return 'bg-red-400'
}

// 空态里展示的模型名（列表由父组件异步加载，可能暂时查不到）
const selectedModelName = computed(() => selectedModelItem.value?.model_name || selectedModel.value)

// 结果卡右上角的状态徽标（无任务且无错误时不渲染）
const resultStatus = computed<{ label: string; cls: string } | null>(() => {
	if (errorMessage.value) return { label: tr('playground.common.failed'), cls: 'badge-danger' }
	if (sending.value) return { label: tr('playground.rerank.statusRanking'), cls: 'badge-primary' }
	if (results.value.length) return { label: tr('playground.common.completed'), cls: 'badge-success' }
	return null
})
</script>

<template>
	<!-- 与其余 Tab 同一套等高布局：左参数栏内部滚动，主操作常驻底部，右结果区撑满 -->
	<div class="flex flex-col lg:min-h-0 lg:flex-1 lg:overflow-hidden">
		<div class="grid grid-cols-1 gap-4 lg:grid-cols-[22rem_minmax(0,1fr)] lg:grid-rows-[minmax(0,1fr)] lg:min-h-0 lg:flex-1">
			<!-- Left: 参数 -->
			<div class="flex lg:min-h-0">
				<div class="card flex w-full flex-col overflow-hidden lg:h-full">
					<div class="flex shrink-0 items-center gap-2 border-b border-line-soft px-4 py-3">
						<Icon name="chart" size="sm" class="text-primary-500" />
						<h3 class="text-sm font-semibold text-ink">{{ $t('playground.rerank.title') }}</h3>
					</div>

					<div class="flex-1 space-y-4 overflow-y-auto px-4 py-4">
						<!-- 模型 -->
						<div>
							<div class="mb-2 flex items-center justify-between">
								<label class="text-xs font-semibold text-ink-3">{{ $t('playground.common.model') }}</label>
							<span class="text-[11px] text-ink-3">{{ $t('playground.common.available', { n: models.length }) }}</span>
							</div>
							<BaseSelect v-model="selectedModel" :options="modelOptions" filterable />
						</div>

						<!-- 输入 -->
						<div class="space-y-4 border-t border-line-soft pt-4">
							<div>
								<label class="mb-2 block text-xs font-semibold text-ink-3">{{ $t('playground.rerank.queryLabel') }}</label>
								<n-input v-model:value="query" type="textarea" :rows="2" :placeholder="$t('playground.rerank.queryPlaceholder')" />
							</div>
							<div>
								<div class="mb-2 flex items-center justify-between">
								<label class="text-xs font-semibold text-ink-3">{{ $t('playground.rerank.docsLabel') }}</label>
									<span class="text-[11px] text-ink-3">{{ $t('playground.rerank.docsNote') }}</span>
								</div>
								<n-input v-model:value="documentsText" type="textarea" :rows="6" :placeholder="$t('playground.rerank.docsPlaceholder')" />
							</div>
						</div>

						<!-- 输出参数 -->
						<div class="border-t border-line-soft pt-4">
							<div class="mb-2 flex items-center justify-between">
								<label class="text-xs font-semibold text-ink-3">{{ $t('playground.rerank.topN') }}</label>
								<span class="text-[11px] text-ink-3">{{ $t('playground.rerank.topNNote') }}</span>
							</div>
							<n-input-number v-model:value="topN" :min="1" class="w-full" :placeholder="$t('playground.rerank.topNPlaceholder')" />
						</div>
					</div>

					<!-- 主操作常驻卡片底部 -->
					<div class="shrink-0 border-t border-line-soft px-4 py-3">
						<button class="btn btn-primary w-full" :disabled="sending || !query.trim() || !documentsText.trim()" @click="rerank">
							<Icon name="chart" size="sm" />
							{{ sending ? $t('playground.rerank.reranking') : $t('playground.rerank.rerank') }}
						</button>
					</div>
				</div>
			</div>

			<!-- Right: 结果 -->
			<div class="lg:min-h-0">
				<div class="card flex min-h-[420px] flex-col overflow-hidden lg:h-full">
					<div class="flex shrink-0 items-center justify-between gap-3 border-b border-line-soft px-5 py-3">
						<div class="flex items-center gap-2">
							<Icon name="chart" size="sm" class="text-primary-500" />
							<h3 class="text-sm font-semibold text-ink">{{ $t('playground.rerank.resultTitle') }}</h3>
						</div>
						<span v-if="resultStatus" class="badge" :class="resultStatus.cls">{{ resultStatus.label }}</span>
					</div>

					<div class="min-h-0 flex-1 overflow-y-auto p-5">
						<!-- 错误提示 -->
						<div
							v-if="errorMessage"
							class="mb-4 rounded-xl border border-red-200 bg-red-50 p-4"
						>
							<div class="flex items-center gap-2 text-red-700">
								<Icon name="xCircle" size="sm" />
								<span class="text-sm font-medium">{{ $t('playground.rerank.failed') }}</span>
							</div>
							<p class="mt-2 text-sm text-red-600">{{ errorMessage }}</p>
						</div>

						<!-- 空态：图标磁贴 + 说明，给首屏一个视觉锚点 -->
						<div v-if="results.length === 0 && !sending && !errorMessage" class="flex h-full min-h-[320px] flex-col items-center justify-center px-4 text-center">
							<div class="mb-5 flex h-16 w-16 items-center justify-center rounded-3xl bg-gradient-to-br from-cyan-400 via-primary-500 to-emerald-500 text-white shadow-glow">
								<Icon name="chart" size="lg" />
							</div>
							<h3 class="text-lg font-semibold text-ink">{{ $t('playground.rerank.emptyTitle') }}</h3>
							<p class="mt-1.5 max-w-sm text-sm text-ink-3">
								<template v-if="selectedModel">
									{{ $t('playground.rerank.emptyModelPrefix') }}<span class="font-medium text-ink-2">{{ selectedModelName }}</span>{{ $t('playground.rerank.emptyModelSuffix') }}
								</template>
								<template v-else>{{ $t('playground.rerank.emptyNoModel') }}</template>
							</p>
							<p class="mt-6 inline-flex items-center gap-1.5 rounded-full border border-amber-200 bg-amber-50 px-3 py-1 text-[11px] text-amber-700">
								<Icon name="exclamationTriangle" size="xs" />
								{{ $t('playground.rerank.realCostNotice') }}
							</p>
						</div>

						<!-- 排序中 -->
						<div v-if="sending" class="flex h-full min-h-[320px] flex-col items-center justify-center gap-3">
							<div class="spinner h-8 w-8 text-primary-600"></div>
							<span class="text-sm text-ink-3">{{ $t('playground.rerank.rerankingLabel') }}</span>
						</div>

						<!-- 结果 -->
						<div v-if="results.length > 0" class="space-y-3">
							<div v-for="r in results" :key="r.index" class="rounded-xl border border-line p-4">
								<div class="mb-2 flex items-center gap-3">
									<span class="badge badge-gray">#{{ r.index }}</span>
									<div class="h-2 flex-1 overflow-hidden rounded-full bg-surface-3">
										<div class="h-full rounded-full transition-all" :class="scoreColor(r.relevance_score)" :style="{ width: Math.max(r.relevance_score * 100, 2) + '%' }" />
									</div>
									<span class="text-sm font-medium text-ink-2">{{ (r.relevance_score * 100).toFixed(1) }}%</span>
								</div>
								<p v-if="r.document" class="text-sm whitespace-pre-wrap text-ink-2">{{ r.document.text }}</p>
							</div>

							<!-- 用量条：与其余 Tab 保持同一排版 -->
							<div class="flex items-center justify-between gap-3 border-t border-line-soft pt-3 text-xs text-ink-3">
								<div class="flex items-center gap-4">
									<span class="flex items-center gap-1.5">Prompt <span class="font-medium text-ink-2">{{ tokenUsage.promptTokens }}</span></span>
									<span class="flex items-center gap-1.5">Total <span class="font-medium text-ink-2">{{ tokenUsage.totalTokens }}</span></span>
								</div>
							</div>
						</div>
					</div>
				</div>
			</div>
		</div>
	</div>
</template>
