<script setup lang="ts">
import { ref, computed, watch, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import BaseModal from '@/components/common/BaseModal.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import Icon from '@/components/common/Icon.vue'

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

const imageGroups: ModelParamGroup[] = [
	{
		key: 'gemini-image',
		label: 'Gemini',
		docUrl: 'https://ai.google.dev/gemini-api/docs/image-generation?hl=zh-cn',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '图像描述文本，支持中英文，可描述画面内容、风格、构图等' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID。Banana 内生图：gemini-2.5-flash-image、gemini-3-pro-image-preview 等；Imagen：imagen-3.0-generate-002 等' },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4'], description: '生成图像数量。Banana 模式（gemini-*-image）仅支持 1，传 N>1 会报错；Imagen 模式（imagen-*）支持 1-4' },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1536x1024', '1024x1536', '1280x720', '720x1280', '1152x864', '864x1152', '1344x576', '1:1', '16:9', '9:16', '3:2', '2:3', '4:3', '3:4', '21:9'], description: '图像尺寸。支持 OpenAI 格式（宽x高）和 Gemini 原生比例格式（如 1:1、16:9）' },
				{ name: 'quality', type: 'string', required: false, default: '1K', values: ['hd', 'high', 'standard', 'medium', 'low', '256', '512', '1K', '2K', '4K'], description: '图像分辨率/质量。OpenAI 格式 hd/high → 2K；Gemini 原生格式 256/512/1K/2K/4K 直接控制输出分辨率（大写 K；512 仅 Gemini 3.1 Flash Image）' },
			{ name: 'response_format', type: 'string', required: false, default: 'b64_json', values: ['b64_json', 'url'], description: '返回格式。b64_json 返回 Base64 编码；url 返回临时下载链接' },
		],
	},
	{
		key: 'grok-image',
		label: 'Grok Imagine',
		docUrl: 'https://docs.grok.com/developers/model-capabilities/images/generation',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '图像描述文本' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID：grok-2-image、grok-imagine-image-2.0 等' },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10'], description: '生成图像数量，1-10' },
			{ name: 'aspect_ratio', type: 'string', required: false, default: 'auto', values: ['1:1', '16:9', '9:16', '4:3', '3:4', '3:2', '2:3', '2:1', '1:2', '5:2', '21:9', '19.5:9', '9:19.5', '20:9', '9:20', 'auto'], description: '画幅比例（auto = 模型自动）。注意：不支持 OpenAI size 参数' },
			{ name: 'resolution', type: 'string', required: false, default: '1k', values: ['1k', '2k'], description: '输出分辨率（小写 k），缺省 1k' },
			{ name: 'quality', type: 'string', required: false, default: 'auto', values: ['auto', 'low', 'medium'], description: '图像质量，仅 grok-imagine-image-2.0 支持' },
			{ name: 'response_format', type: 'string', required: false, default: 'url', values: ['url', 'b64_json'], description: '返回格式。url 返回临时下载链接（默认）' },
		],
	},
	{
		key: 'gpt-image',
		label: 'GPT Image',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '图像描述文本，最长 32000 字符' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID：gpt-image-1、gpt-image-1-mini、gpt-image-1.5、gpt-image-2' },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4', '5', '6', '7', '8', '9', '10'], description: '生成图像数量，1-10' },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1536x1024', '1024x1536', 'auto'], description: '图像尺寸。gpt-image-2 支持灵活分辨率（最大边 ≤ 3840px，16 的倍数）' },
				{ name: 'quality', type: 'string', required: false, default: 'auto', values: ['auto', 'high', 'medium', 'low', 'xhigh', 'max'], description: '图像质量。gpt-image-1~2 支持 auto/low/medium/high；gpt-image-2.5/2.6（Sunburst/Flare）新增 xhigh/max 档（max 单图成本显著更高）' },
			{ name: 'response_format', type: 'string', required: false, default: 'b64_json', values: ['b64_json', 'url'], description: '返回格式' },
			{ name: 'background', type: 'string', required: false, default: 'auto', values: ['auto', 'opaque', 'transparent'], description: '背景透明度。仅支持 PNG/WebP。gpt-image-2 不支持 transparent' },
			{ name: 'output_format', type: 'string', required: false, default: 'png', values: ['png', 'jpeg', 'webp'], description: '输出图像格式' },
			{ name: 'output_compression', type: 'integer', required: false, description: '输出压缩率 0-100，仅 jpeg/webp 有效。100 = 无压缩' },
			{ name: 'moderation', type: 'string', required: false, default: 'auto', values: ['auto', 'low'], description: '内容审核严格度' },
			{ name: 'partial_images', type: 'integer', required: false, default: '0', values: ['0', '1', '2', '3'], description: '流式中间图数量 0-3，设为非 0 自动启用流式' },
		],
	},
	{
		key: 'dall-e',
		label: 'DALL-E',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '图像描述文本。dall-e-2 最长 1000 字符，dall-e-3 最长 4000 字符' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID：dall-e-2 或 dall-e-3' },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1'], description: '生成数量，目前仅支持 1' },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['256x256', '512x512', '1024x1024', '1024x1792', '1792x1024'], description: 'dall-e-2: 256/512/1024 正方形；dall-e-3: 1024 正方形 + 1792 横纵' },
			{ name: 'quality', type: 'string', required: false, default: 'standard', values: ['standard', 'hd'], description: '仅 dall-e-3 支持。standard 标准，hd 高清' },
			{ name: 'response_format', type: 'string', required: false, default: 'url', values: ['url', 'b64_json'], description: '返回格式' },
			{ name: 'style', type: 'string', required: false, default: 'vivid', values: ['vivid', 'natural'], description: '仅 dall-e-3 支持。vivid 生动，natural 自然' },
		],
	},
	{
		key: 'dashscope-async',
		label: 'DashScope（异步）',
		docUrl: 'https://help.aliyun.com/zh/model-studio/text-to-image-v2-api-reference',
		endpoint: '/v1/images/generations/async',
		async: true,
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '图像描述文本，支持中英文' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID：wanx2.1-t2i-turbo、wanx2.0-t2i-turbo、qwen-image 等通义万相/千问图像模型' },
			{ name: 'size', type: 'string', required: false, default: '1024x1024', values: ['1024x1024', '1280x720', '720x1280', '1152x864', '864x1152'], description: '图像尺寸（宽x高）' },
			{ name: 'n', type: 'integer', required: false, default: '1', values: ['1', '2', '3', '4'], description: '生成数量' },
		],
	},
]

// ── 视频模型参数参考（预留） ──

const videoGroups: ModelParamGroup[] = [
	{
		key: 'gemini-video',
		label: 'Gemini Veo',
		params: [
			{ name: 'prompt', type: 'string', required: true, description: '视频描述文本' },
			{ name: 'model', type: 'string', required: true, description: '模型 ID，如 veo-3.1-generate-preview' },
			{ name: 'resolution', type: 'string', required: false, default: '1080p', values: ['720p', '1080p', '4K'], description: '输出分辨率' },
			{ name: 'duration_seconds', type: 'integer', required: false, values: ['4', '6', '8'], description: '视频时长（秒）' },
			{ name: 'aspect_ratio', type: 'string', required: false, description: '视频宽高比' },
			{ name: 'negative_prompt', type: 'string', required: false, description: '排除的内容描述' },
			{ name: 'style', type: 'string', required: false, values: ['cinematic', 'creative'], description: '视觉风格' },
			{ name: 'seed', type: 'integer', required: false, description: '确定性生成的种子值' },
		],
	},
]

const groups = computed(() => props.mode === 'image' ? imageGroups : videoGroups)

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
		title: '参数名',
		key: 'name',
		width: 144,
		render: (row) => h('code', { class: 'text-xs font-mono text-primary-600 bg-primary-50 px-1.5 py-0.5 rounded' }, row.name),
	},
	{
		title: '类型',
		key: 'type',
		width: 80,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.type),
	},
	{
		title: '必填',
		key: 'required',
		width: 56,
		render: (row) =>
			renderBadge(
				String(row.required),
				{ 'true': '是', 'false': '否' },
				{ 'true': 'badge-danger', 'false': 'badge-gray' }
			),
	},
	{
		title: '默认值',
		key: 'default',
		width: 96,
		render: (row) => h('span', { class: 'text-xs text-ink-3' }, row.default || '—'),
	},
	{
		title: '可选值',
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
		title: '说明',
		key: 'description',
		width: 240,
		render: (row) => h('span', { class: 'text-xs text-ink-2' }, row.description),
	},
])
</script>

<template>
	<BaseModal :show="show" title="参数参考" width="extra-wide" @close="emit('close')">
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
					官方文档：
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
					<p>以上参数通过 <code class="bg-amber-100 px-1 rounded">{{ currentGroup?.endpoint || '/v1/images/generations' }}</code> 端点发送，使用自定义参数区域逐行添加。</p>
					<p v-if="currentGroup?.async">该厂商图像为<strong>异步任务式</strong>：提交后返回 task_id，需轮询 <code class="bg-amber-100 px-1 rounded">GET /v1/images/generations/async/{task_id}</code> 取图。此类模型不支持在线体验（仅提供 OpenAI 协议同步调用），请通过 API 调用。</p>
					<p>参数名为 JSON 键名，值为对应格式的字符串（系统会自动识别布尔值和数字）。</p>
				</div>
			</div>
		</div>
	</BaseModal>
</template>
