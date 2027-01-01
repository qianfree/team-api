<script setup lang="ts">
import { ref, computed, watch, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import Icon from '@/components/common/Icon.vue'
import { tr } from '@/i18n'

export interface ParamDef {
	name: string
	type: string
	required: boolean
	default?: string
	values?: string[]
	description: string
}

export interface ModelParamGroup {
	key: string
	label: string
	docUrl?: string
	params: ParamDef[]
	// 该组参数发送到的端点（缺省为同步 /v1/images/generations）
	endpoint?: string
	// 是否为异步任务式（提交 + 轮询）
	async?: boolean
}

const props = defineProps<{
	show: boolean
	mode: 'image' | 'video'
}>()

const emit = defineEmits<{
	close: []
}>()

const activeGroup = ref('')

// ── 图像模型参数参考 ──

function buildImageGroups(): ModelParamGroup[] { return [
	{
		key: 'gemini-image',
		label: 'Gemini',
		docUrl: 'https://ai.google.dev/gemini-api/docs/image-generation?hl=zh-cn',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descGeminiPrompt') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descGeminiModel') },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4'], description: tr('playground.paramRef.descGeminiN') },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1536x1024', '1024x1536', '1280x720', '720x1280', '1152x864', '864x1152', '1344x576', '1:1', '16:9', '9:16', '3:2', '2:3', '4:3', '3:4', '21:9'], description: tr('playground.paramRef.descGeminiSize') },
				{ name: 'quality', type: 'string', required: false, default: '1K', values: ['hd', 'high', 'standard', 'medium', 'low', '256', '512', '1K', '2K', '4K'], description: tr('playground.paramRef.descGeminiQuality') },
			{ name: 'response_format', type: 'string', required: false, default: 'b64_json', values: ['b64_json', 'url'], description: tr('playground.paramRef.descResponseFormatB64') },
		],
	},
	{
		key: 'grok-image',
		label: 'Grok Imagine',
		docUrl: 'https://docs.grok.com/developers/model-capabilities/images/generation',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descPromptOnly') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descGrokModel') },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10'], description: tr('playground.paramRef.descN10') },
			{ name: 'aspect_ratio', type: 'string', required: false, default: 'auto', values: ['1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '2:1', '1:2', '5:2', '21:9', '19.5:9', '9:19.5', '20:9', '9:20', 'auto'], description: tr('playground.paramRef.descGrokAspectRatio') },
			{ name: 'resolution', type: 'string', required: false, default: '1k', values: ['1k', '2k'], description: tr('playground.paramRef.descGrokResolution') },
			{ name: 'quality', type: 'string', required: false, default: 'auto', values: ['auto', 'low', 'medium'], description: tr('playground.paramRef.descGrokQuality') },
			{ name: 'response_format', type: 'string', required: false, default: 'url', values: ['url', 'b64_json'], description: tr('playground.paramRef.descResponseFormatUrl') },
		],
	},
	{
		key: 'gpt-image',
		label: 'GPT Image',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descGptPrompt') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descGptModel') },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10'], description: tr('playground.paramRef.descN10') },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1536x1024', '1024x1536', 'auto'], description: tr('playground.paramRef.descGptSize') },
				{ name: 'quality', type: 'string', required: false, default: 'auto', values: ['auto', 'high', 'medium', 'low', 'xhigh', 'max'], description: tr('playground.paramRef.descGptQuality') },
			{ name: 'response_format', type: 'string', required: false, default: 'b64_json', values: ['b64_json', 'url'], description: tr('playground.paramRef.descResponseFormatPlain') },
			{ name: 'background', type: 'string', required: false, default: 'auto', values: ['auto', 'opaque', 'transparent'], description: tr('playground.paramRef.descGptBackground') },
			{ name: 'output_format', type: 'string', required: false, default: 'png', values: ['png', 'jpeg', 'webp'], description: tr('playground.paramRef.descGptOutputFormat') },
			{ name: 'output_compression', type: 'integer', required: false, description: tr('playground.paramRef.descGptOutputCompression') },
			{ name: 'moderation', type: 'string', required: false, default: 'auto', values: ['auto', 'low'], description: tr('playground.paramRef.descGptModeration') },
			{ name: 'partial_images', type: 'integer', required: false, default: '0', values: ['0', '1', '2', '3'], description: tr('playground.paramRef.descGptPartialImages') },
		],
	},
	{
		key: 'dall-e',
		label: 'DALL-E',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descDallePrompt') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descDalleModel') },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1'], description: tr('playground.paramRef.descN1Only') },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['256x256', '512x512', '1024x1024', '1024x1792', '1792x1024'], description: tr('playground.paramRef.descDalleSize') },
			{ name: 'quality', type: 'string', required: false, default: 'standard', values: ['standard', 'hd'], description: tr('playground.paramRef.descDalleQuality') },
			{ name: 'response_format', type: 'string', required: false, default: 'url', values: ['url', 'b64_json'], description: tr('playground.paramRef.descResponseFormatPlain') },
			{ name: 'style', type: 'string', required: false, default: 'vivid', values: ['vivid', 'natural'], description: tr('playground.paramRef.descDalleStyle') },
		],
	},
	{
		key: 'dashscope-async',
		label: tr('playground.paramRef.dashScopeLabel'),
		docUrl: 'https://help.aliyun.com/zh/model-studio/text-to-image-v2-api-reference',
		endpoint: '/v1/images/generations/async',
		async: true,
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descDashPrompt') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descDashModel') },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1280x720', '720x1280', '1152x864', '864x1152'], description: tr('playground.paramRef.descDashSize') },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4'], description: tr('playground.paramRef.descDashN') },
		],
	} ]
}

// ── 视频模型参数参考（预留） ──

function buildVideoGroups(): ModelParamGroup[] { return [
	{
		key: 'gemini-video',
		label: 'Gemini Veo',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: tr('playground.paramRef.descVeoPrompt') },
			{ name: 'model', type: 'string', required: true, description: tr('playground.paramRef.descVeoModel') },
			{ name: 'resolution', type: 'string', required: false, default: '1080p', values: ['720p', '1080p', '4K'], description: tr('playground.paramRef.descVeoResolution') },
			{ name: 'duration_seconds', type: 'integer', required: false, values: ['4', '6', '8'], description: tr('playground.paramRef.descVeoDuration') },
			{ name: 'aspect_ratio', type: 'string', required: false, description: tr('playground.paramRef.descVeoAspectRatio') },
			{ name: 'negative_prompt', type: 'string', required: false, description: tr('playground.paramRef.descVeoNegativePrompt') },
			{ name: 'style', type: 'string', required: false, values: ['cinematic', 'creative'], description: tr('playground.paramRef.descVeoStyle') },
			{ name: 'seed', type: 'integer', required: false, description: tr('playground.paramRef.descVeoSeed') },
		],
	} ]
}

const groups = computed<ModelParamGroup[]>(() => props.mode === 'image' ? buildImageGroups() : buildVideoGroups())

// 自动选中第一个 group
watch(() => props.show, (val) => {
	if (val && !activeGroup.value) {
		activeGroup.value = groups.value[0]?.key || ''
	}
})

watch(groups, (val) => {
	if (val.length > 0 && !val.find(g => g.key === activeGroup.value)) {
		activeGroup.value = val[0].key
	}
})

const currentGroup = computed(() => groups.value.find(g => g.key === activeGroup.value))

// 参数定义表列定义
const paramTableColumns = computed<DataTableColumns<ParamDef>>(() => [
	{
		title: tr('playground.paramRef.colName'),
		key: 'name',
		width: 144,
		render: (row) => h('code', { class: 'text-xs font-mono text-primary-600 bg-primary-50 px-1.5 py-0.5 rounded' }, row.name),
	},
	{
		title: tr('playground.paramRef.colType'),
		key: 'type',
		width: 80,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.type),
	},
	{
		title: tr('playground.paramRef.colRequired'),
		key: 'required',
		width: 56,
		render: (row) =>
			renderBadge(
				String(row.required),
				{ 'true': tr('playground.paramRef.yes'), 'false': tr('playground.paramRef.no') },
				{ 'true': 'badge-danger', 'false': 'badge-gray' }
			),
	},
	{
		title: tr('playground.paramRef.colDefault'),
		key: 'default',
		width: 96,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.default || '—'),
	},
	{
		title: tr('playground.paramRef.colValues'),
		key: 'values',
		width: 140,
		render: (row) => {
			if (!row.values?.length) return h('span', { class: 'text-xs text-ink-3' }, '—')
			return h(
				'div',
				{ class: 'flex flex-wrap gap-1' },
				row.values.map(v => h('span', { class: 'text-xs bg-surface-3 text-ink-2 px-1.5 py-0.5 rounded' }, v))
			)
		},
	},
	{
		title: tr('playground.paramRef.colDesc'),
		key: 'description',
		width: 240,
		render: (row) => h('span', { class: 'text-xs text-ink-2' }, row.description),
	},
])
</script>

<template>
	<BaseModal :show="show" :title="$t('playground.paramRef.title')" width="extra-wide" @close="emit('close')">
		<!-- 模型 Tab 栏 -->
		<div class="tabs mb-4">
			<button
				v-for="g in groups"
				:key="g.key"
				class="tab"
				:class="{ 'tab-active': activeGroup === g.key }"
				@click="activeGroup = g.key"
			>
				{{ g.label }}
			</button>
		</div>

		<!-- 参数表格 -->
		<div v-if="currentGroup">
			<ResponsiveDataTable
				:show-pagination="false"
				:columns="paramTableColumns"
				:scroll-x="tableScrollX(paramTableColumns)"
				:data="currentGroup.params"
				:row-key="(row:any)=>row.name"
				card-title-key="name"
				card-badge-key="required"
				:card-fields="['type', 'default', { key: 'values', full: true }, { key: 'description', full: true }]"
			/>
		</div>

		<!-- 官方文档链接 -->
		<div v-if="currentGroup?.docUrl" class="mt-3 rounded-xl border border-primary-200 bg-primary-50/60 px-4 py-3">
			<div class="flex items-start gap-2">
				<Icon name="document" size="sm" class="text-primary-500 mt-0.5 flex-shrink-0" />
				<div class="text-xs text-primary-700">
						{{ $t('playground.paramRef.officialDocs') }}
					<a
						:href="currentGroup.docUrl"
						target="_blank"
						rel="noopener noreferrer"
						class="font-medium text-primary-600 hover:text-primary-700 underline underline-offset-2 break-all"
					>{{ currentGroup.docUrl }}</a>
				</div>
			</div>
		</div>

		<!-- 提示信息 -->
		<div class="mt-4 rounded-xl border border-amber-200 bg-amber-50/60 px-4 py-3">
			<div class="flex items-start gap-2">
				<Icon name="infoCircle" size="sm" class="text-amber-500 mt-0.5 flex-shrink-0" />
				<div class="text-xs text-amber-700 space-y-1">
					<p>{{ $t('playground.paramRef.hintEndpointPrefix') }}<code class="bg-amber-100 px-1 rounded">{{ currentGroup?.endpoint || '/v1/images/generations' }}</code>{{ $t('playground.paramRef.hintEndpointMiddle') }}</p>
					<p v-if="currentGroup?.async">{{ $t('playground.paramRef.hintAsyncPrefix') }}<strong>{{ $t('playground.paramRef.hintAsyncTag') }}</strong>{{ $t('playground.paramRef.hintAsyncMiddle') }}<code class="bg-amber-100 px-1 rounded">GET /v1/images/generations/async/{task_id}</code>{{ $t('playground.paramRef.hintAsyncSuffix') }}</p>
					<p>{{ $t('playground.paramRef.hintParams') }}</p>
				</div>
			</div>
		</div>
	</BaseModal>
</template>
