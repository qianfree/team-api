<script setup lang="ts">
import { ref, computed, watch, type Component } from 'vue'
import { NSelect } from 'naive-ui'
import request from '@/utils/request'
import ChatTab from './playground/ChatTab.vue'
import ImageTab from './playground/ImageTab.vue'
import VideoTab from './playground/VideoTab.vue'
import AudioTab from './playground/AudioTab.vue'
import TranscriptionTab from './playground/TranscriptionTab.vue'
import EmbeddingTab from './playground/EmbeddingTab.vue'
import RerankTab from './playground/RerankTab.vue'
import { usePlaygroundApiKey } from './playground/usePlaygroundApiKey'
import { tr } from '@/i18n'
import Icon from '@/components/common/Icon.vue'

interface ModelItem {
	model_id: string
	model_name: string
	category: string
	billing_mode?: string | null
	per_request_price?: number | null
	input_price?: number | null
	output_price?: number | null
	// 图片模型同步端点（OpenAI 协议 /v1/images/generations）是否可用；「仅异步」厂商为 false，
	// 在线体验图片 Tab 过滤不展示
	image_sync_supported?: boolean
	// 模型能力特性 JSON（如 {"vision":true,"audio_input":true}），用于门控附件上传
	capabilities?: string
}

// 每个 Tab 的图标，用于分段控件左侧的视觉锚点
const tabs = [
	{ key: 'chat', label: tr('playground.page.tabChat'), icon: 'chat' },
	{ key: 'image', label: tr('playground.page.tabImage'), icon: 'photo' },
	{ key: 'video', label: tr('playground.page.tabVideo'), icon: 'film' },
	{ key: 'audio', label: tr('playground.page.tabAudio'), icon: 'musicalNote' },
	{ key: 'transcription', label: tr('playground.page.tabTranscription'), icon: 'document' },
	{ key: 'embedding', label: tr('playground.page.tabEmbedding'), icon: 'cube' },
	{ key: 'rerank', label: tr('playground.page.tabRerank'), icon: 'chart' },
]

const activeTab = ref('chat')
const allModels = ref<ModelItem[]>([])

const { apiKeys, selectedKeyId, revealedKey, loading: keyLoading, error: keyError, selectKey } = usePlaygroundApiKey()

// Tab 与组件的映射：各 Tab 的 props 签名一致（models + apiKey），配合 KeepAlive
// 按 key 缓存实例，切换 Tab 不销毁组件，对话/任务/参数等状态全部保留。
const tabComponents: Record<string, Component> = {
	chat: ChatTab,
	image: ImageTab,
	video: VideoTab,
	audio: AudioTab,
	transcription: TranscriptionTab,
	embedding: EmbeddingTab,
	rerank: RerankTab,
}

// 当前 Tab 对应分类的模型列表（传给 KeepAlive 缓存的组件，切换回来时 props 保持响应）。
// 转写 Tab 与合成 Tab 共用 audio 分类：whisper/doubao-asr 等转写模型与 TTS 模型同属 audio。
const activeTabModels = computed(() => {
	const category = activeTab.value === 'transcription' ? 'audio' : activeTab.value
	return allModels.value.filter(m => m.category === category)
})

const modelsLoading = ref(false)
let loadingTimer: number | null = null
let loadSeq = 0

// 当前 Key 的显示名与掩码前缀，供工具栏的 Key 胶囊展示
const selectedKeyLabel = computed(() => {
	const key = apiKeys.value.find(k => k.id === selectedKeyId.value)
	if (!key) return ''
	return `${key.name} · ${key.key_prefix}···`
})

// 按右上角选中的 API Key 拉取其可用模型，使左侧模型列表跟随 Key 切换。
// 切换期间保留旧列表避免空白闪烁；加载提示延迟 200ms 才出现，请求更快时
// 完全不显示，杜绝 spinner 瞬闪；loadSeq 丢弃过期响应，防止快速切换 Key 时旧结果覆盖。
async function loadModels() {
	const seq = ++loadSeq
	if (loadingTimer) { clearTimeout(loadingTimer); loadingTimer = null }
	if (!selectedKeyId.value) {
		allModels.value = []
		modelsLoading.value = false
		return
	}
	loadingTimer = window.setTimeout(() => { modelsLoading.value = true }, 200)
	try {
		const res = await request.get('/tenant/models', {
			params: { api_key_id: selectedKeyId.value },
		})
		if (seq !== loadSeq) return
		allModels.value = res.data?.code === 0 ? (res.data.data.list || []) : []
	} catch (e) {
		if (seq !== loadSeq) return
		console.error(e)
		allModels.value = []
	} finally {
		if (seq !== loadSeq) return
		if (loadingTimer) { clearTimeout(loadingTimer); loadingTimer = null }
		modelsLoading.value = false
	}
}

watch(selectedKeyId, loadModels, { immediate: true })
</script>

<template>
	<!-- 桌面端撑满 tenant-main 剩余高度（flex 链：布局已约束视口高），使内容底边与侧栏底边对齐；
	     移动端不约束高度，保持常规文档流 -->
	<div class="lg:flex lg:h-full lg:flex-col">
		<!-- 统一工具栏：左侧模型类型分段控件，右侧调用身份（API Key）与计费提示。
		     计费提示从原对话区黄色横幅迁移至此，不再占用对话区高度。
		     不再套外层 card：分段控件自带底色，直接贴在页面背景上，省去一层边框与内边距的高度 -->
		<div class="mb-2 lg:flex-none">
			<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
				<!-- 左侧：模型类型分段控件 -->
				<div class="tabs flex-wrap" role="tablist">
					<button v-for="tab in tabs" :key="tab.key"
						role="tab"
						class="tab flex items-center gap-1.5"
						:class="{ 'tab-active': activeTab === tab.key }"
						:aria-selected="activeTab === tab.key"
						@click="activeTab = tab.key">
						<Icon :name="tab.icon" size="xs" />
						{{ tab.label }}
					</button>
				</div>

				<!-- 模型加载指示内联在工具栏中，避免独立行造成的布局跳动 -->
				<transition name="fade">
					<div v-if="modelsLoading" class="flex shrink-0 items-center gap-1.5 text-xs text-ink-3">
						<div class="spinner h-3.5 w-3.5 text-primary-600"></div>
						{{ $t('playground.page.loadingModels') }}
					</div>
				</transition>

				<!-- 右侧：API Key 区域 -->
				<div class="ml-auto flex shrink-0 items-center gap-2">
					<!-- 真实计费提示：悬停展示完整说明 -->
					<span
						class="hidden items-center gap-1 rounded-full border border-amber-200 bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-700 xl:inline-flex"
						:title="$t('playground.page.realBillingTitle')"
					>
						<Icon name="bolt" size="xs" />
						{{ $t('playground.page.realBilling') }}
					</span>

					<!-- 加载中 -->
					<template v-if="keyLoading">
						<div class="spinner h-4 w-4 text-primary-600"></div>
						<span class="text-sm text-ink-3">{{ $t('playground.page.loadingKeys') }}</span>
					</template>
					<!-- 错误提示 -->
					<div v-else-if="keyError" class="flex items-center gap-1.5 rounded-lg bg-amber-50 px-3 py-1.5 text-xs text-amber-700">
						<Icon name="exclamationTriangle" size="xs" />
						<span>{{ keyError }}</span>
						<router-link to="/tenant/api-keys" class="font-medium text-primary-600 underline hover:no-underline">{{ $t('playground.page.goCreate') }}</router-link>
					</div>
					<!-- Key 选择器 -->
					<template v-else>
						<div class="key-picker">
							<Icon name="key" size="xs" class="key-picker-icon" />
							<n-select
								:value="selectedKeyId"
								:options="apiKeys.map(k => ({ label: `${k.name} (${k.key_prefix}...)`, value: k.id }))"
								:placeholder="$t('playground.page.selectKey')"
								size="small"
								class="key-picker-select"
								:title="selectedKeyLabel"
								@update:value="selectKey"
							/>
						</div>
					</template>
				</div>
			</div>
		</div>

		<template v-if="revealedKey">
			<!-- KeepAlive 缓存各 Tab 实例：切换不销毁，切回即恢复（含进行中的任务轮询与已生成的结果） -->
			<KeepAlive>
				<component
					:is="tabComponents[activeTab]"
					:key="activeTab"
					:models="activeTabModels"
					:api-key="revealedKey"
				/>
			</KeepAlive>
		</template>
	</div>
</template>

<style scoped>
/* 分段控件：激活项用主色文字与更清晰的投影，提升可辨识度 */
.tab {
	display: inline-flex;
	align-items: center;
	/* 紧凑一档：全局 .tab 为 py-2，这里收到 0.375rem 以压低工具栏高度 */
	padding-top: 0.375rem;
	padding-bottom: 0.375rem;
}
.tab-active {
	color: #0d9488;
	box-shadow: 0 1px 3px rgba(15, 23, 42, 0.08), 0 0 0 1px rgba(20, 184, 166, 0.18);
}

/* API Key 选择器：只保留 n-select 自带的一圈边框，钥匙图标叠在其左侧内部。
   原先外层胶囊再描一圈边框 + 阴影，与内部下拉的框叠成双层，这里去掉外层框 */
.key-picker {
	position: relative;
	display: flex;
	align-items: center;
}
.key-picker-icon {
	position: absolute;
	left: 0.65rem;
	z-index: 1;
	color: #f59e0b;
	flex-shrink: 0;
	pointer-events: none;
}
.key-picker-select {
	width: 13.5rem;
}
/* 给叠在左侧的钥匙图标让出位置，并与 Tab 分段控件同高。
   n-select 的 label 层自带不透明白底，改 padding 后会露出一块「框里的框」，
   所以这里只给 label 左移，并把背景设为透明，视觉上只剩外层一圈边框 */
.key-picker-select :deep(.n-base-selection) {
	--n-height: 2.25rem !important;
}
.key-picker-select :deep(.n-base-selection-label) {
	background: transparent;
	padding-left: 1.75rem;
}
.key-picker-select :deep(.n-base-selection-input),
.key-picker-select :deep(.n-base-selection-input__content) {
	background: transparent;
}

.fade-enter-active,
.fade-leave-active {
	transition: opacity 0.2s ease;
}
.fade-enter-from,
.fade-leave-to {
	opacity: 0;
}

@media (max-width: 639px) {
	.key-picker-select {
		width: 9rem;
	}
}
</style>
