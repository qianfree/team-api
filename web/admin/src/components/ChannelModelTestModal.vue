<!-- 渠道模型检测弹窗（渠道列表行「检测」与渠道详情模型能力行「测试」共用）：
     打开即拉取该渠道模型能力列表，逐模型快捷发起连通性测试，行内显示通过/失败，
     右栏展示完整响应信息。测试接口：POST /admin/channels/{id}/test（渠道详情原「测试」tab 已移除，统一走本弹窗）
     布局：左右两栏 + 固定高度。左栏模型列表、右栏结果详情各自滚动，
     检测结果出现时不再挤压模型列表（旧版单列堆叠会把模型顶出可视区）。 -->
<script setup lang="ts">
import { ref, reactive, computed, watch } from 'vue'
import { Message } from '@arco-design/web-vue'
import request from '@/utils/request'

const props = defineProps<{
	visible: boolean
	channelId: number | string | null
	channelName?: string
	// 打开后自动发起测试的模型（渠道详情模型能力行入口传入）；每次打开仅生效一次
	autoTestModel?: string | null
}>()

const emit = defineEmits<{ 'update:visible': [value: boolean] }>()

// === 模型能力列表 ===
const modelsLoading = ref(false)
const models = ref<any[]>([])
const filterText = ref('')

const filteredModels = computed(() => {
	const kw = filterText.value.trim().toLowerCase()
	if (!kw) return models.value
	return models.value.filter(
		(m) => (m.model_name || '').toLowerCase().includes(kw) || (m.upstream_model || '').toLowerCase().includes(kw),
	)
})

// === 逐模型测试状态：testing[model] 进行中；results[model] 最新结果 ===
const testing = reactive<Record<string, boolean>>({})
const results = reactive<Record<string, any>>({})
// 结果面板展示的模型（最后一次发起测试的模型，或手动点选的行内结果）
const activeModel = ref('')
const activeResult = computed(() => (activeModel.value ? results[activeModel.value] || null : null))
const activeTesting = computed(() => !!activeModel.value && !!testing[activeModel.value])

// 已测 / 通过计数，展示在列表标题栏
const testedCount = computed(() => models.value.filter((m) => results[m.model_name]).length)
const passedCount = computed(() => models.value.filter((m) => results[m.model_name]?.success).length)
const testingCount = computed(() => models.value.filter((m) => testing[m.model_name]).length)

watch(
	() => props.visible,
	(v) => {
		if (!v) return
		models.value = []
		filterText.value = ''
		activeModel.value = ''
		for (const k of Object.keys(testing)) delete testing[k]
		for (const k of Object.keys(results)) delete results[k]
		fetchModels().then(() => {
			if (props.autoTestModel) runTest(props.autoTestModel)
		})
	},
)

async function fetchModels() {
	if (!props.channelId) return
	modelsLoading.value = true
	try {
		const res: any = await request.get(`/admin/channels/${props.channelId}/abilities`)
		models.value = res.data?.data?.list || res.data?.list || []
	} catch {
		models.value = []
	} finally {
		modelsLoading.value = false
	}
}

async function runTest(modelName: string) {
	if (!modelName || testing[modelName]) return
	testing[modelName] = true
	activeModel.value = modelName
	delete results[modelName]
	try {
		const res: any = await request.post(`/admin/channels/${props.channelId}/test`, { model_name: modelName })
		const raw = res.data?.data ?? res.data
		// 截断的半截 JSON 无法可靠解析：跳过提取并在回复区显式标注，
		// 避免管理员把「解析失败」误读成「上游没返回回复/用量」
		const truncated = !!raw?.response_truncated
		const parsedResponse = truncated ? null : parseUpstreamResponse(raw?.response)
		results[modelName] = {
			success: raw?.success ?? true,
			latency_ms: raw?.latency_ms ?? 0,
			status_code: raw?.status_code ?? 0,
			model_name: raw?.model_name || modelName,
			content: extractReplyText(parsedResponse),
			usage: extractTokenUsage(parsedResponse),
			error: raw?.error || null,
			request: raw?.request || null,
			response: raw?.response || null,
			response_truncated: !!raw?.response_truncated,
		}
	} catch (err: any) {
		results[modelName] = { success: false, model_name: modelName, error: err?.response?.data?.message || err?.message || '测试失败' }
	} finally {
		testing[modelName] = false
	}
}

// 点击行内已有结果，切回该模型的详情
function focusResult(modelName: string) {
	if (!results[modelName] || testing[modelName]) return
	activeModel.value = modelName
}

// === 上游响应归一化：各供应商的回复文本位置与 token 用量字段完全不同 ===

// 解析响应体；非 JSON 或已被截断时返回 null，后续提取整体跳过
function parseUpstreamResponse(response: string | null | undefined): any {
	if (!response) return null
	try {
		const parsed = JSON.parse(response)
		return parsed && typeof parsed === 'object' ? parsed : null
	} catch {
		return null
	}
}

// 取文本：既支持字符串，也支持内容块数组（Claude content[]、Gemini parts[] 都是数组形态）
function pickText(v: any): string | null {
	if (typeof v === 'string') return v.trim() ? v : null
	if (Array.isArray(v)) {
		const s = v.map((p) => (typeof p === 'string' ? p : p?.text || '')).join('')
		return s.trim() ? s : null
	}
	return null
}

// 回复文本位置：
//   OpenAI / 智谱      choices[0].message.content
//   Claude             content[]（type=text 的块）
//   Responses API      output[].content[].text
//   Gemini             candidates[0].content.parts[]
function extractReplyText(parsed: any): string | null {
	if (!parsed) return null
	if (Array.isArray(parsed.output)) {
		const parts: string[] = []
		for (const item of parsed.output) {
			for (const c of item?.content || []) {
				if (typeof c?.text === 'string') parts.push(c.text)
			}
		}
		if (parts.join('').trim()) return parts.join('')
	}
	return (
		pickText(parsed?.choices?.[0]?.message?.content)
		|| pickText(parsed?.choices?.[0]?.text)
		|| pickText(parsed?.content)
		|| pickText(parsed?.output?.text)
		|| pickText(parsed?.candidates?.[0]?.content?.parts)
	)
}

function toCount(v: any): number | null {
	const n = typeof v === 'string' ? Number(v) : v
	return typeof n === 'number' && Number.isFinite(n) ? n : null
}

// token 用量归一化为 { prompt, completion, total }：
//   OpenAI / 智谱      usage.prompt_tokens / completion_tokens / total_tokens
//   Claude             usage.input_tokens / output_tokens（无 total，另含缓存读写）
//   Responses API      usage.input_tokens / output_tokens / total_tokens
//   Gemini             usageMetadata.promptTokenCount / candidatesTokenCount / totalTokenCount
function extractTokenUsage(parsed: any): Record<string, number | null> | null {
	if (!parsed) return null
	const u = parsed?.usage || parsed?.usageMetadata
	if (!u || typeof u !== 'object') return null
	const prompt = toCount(u.prompt_tokens ?? u.input_tokens ?? u.promptTokenCount)
	const completion = toCount(u.completion_tokens ?? u.output_tokens ?? u.candidatesTokenCount)
	// Claude 的 input_tokens 不含缓存命中/写入部分，单独展示避免「总和对不上」
	const cacheRead = toCount(u.cache_read_input_tokens ?? u.cachedContentTokenCount)
	const cacheWrite = toCount(u.cache_creation_input_tokens)
	const total = toCount(u.total_tokens ?? u.totalTokenCount)
		?? (prompt !== null && completion !== null ? prompt + completion : null)
	if (prompt === null && completion === null && total === null) return null
	return { prompt, completion, total, cacheRead, cacheWrite }
}

// === 原文格式化（请求体 / 响应体共用）===

// 完整 JSON 直接缩进美化；SSE 流逐事件美化；其余（HTML 错误页、纯文本）按原文展示。
// 后端已把响应保留上限放宽到 32KB，正常情况下 JSON.parse 都能成功——旧版截断到
// 500 字节后 parse 必然失败，退回未格式化的单行原文，就是「挤在一起没有换行」的根因
function formatPayload(str: string): string {
	if (!str) return ''
	try {
		return JSON.stringify(JSON.parse(str), null, 2)
	} catch {
		// 非完整 JSON，继续尝试 SSE / 原文
	}
	if (/^\s*(data|event|id|retry):/m.test(str)) return formatSSE(str)
	return str
}

// SSE 流：按空行切事件，逐个缩进 data 载荷，避免整段糊成一行
function formatSSE(str: string): string {
	const out: string[] = []
	for (const block of str.split(/\r?\n\r?\n/)) {
		if (!block.trim()) continue
		for (const line of block.split(/\r?\n/)) {
			const m = /^(data|event|id|retry):\s?(.*)$/.exec(line)
			if (!m) {
				out.push(line)
				continue
			}
			const [, field, payload] = m
			if (!payload || payload === '[DONE]') {
				out.push(`${field}: ${payload}`)
				continue
			}
			try {
				out.push(`${field}: ${JSON.stringify(JSON.parse(payload), null, 2)}`)
			} catch {
				out.push(`${field}: ${payload}`)
			}
		}
		out.push('')
	}
	return out.join('\n').trim()
}

function formatHeaders(headers: Record<string, string>): string {
	if (!headers) return ''
	return Object.entries(headers).map(([k, v]) => `${k}: ${v}`).join('\n')
}

// 文本字节数（按 UTF-8 计，用于展示请求体/响应体体积）
function textBytes(str: string | null | undefined): number {
	if (!str) return 0
	return new TextEncoder().encode(str).length
}

function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`
	if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
	return `${(n / 1024 / 1024).toFixed(2)} MB`
}

// 复制到剪切板（含非安全上下文降级）
function copyText(text: string | null | undefined, label = '内容') {
	if (!text) {
		Message.warning('内容为空')
		return
	}
	if (navigator.clipboard?.writeText) {
		navigator.clipboard.writeText(text).then(() => {
			Message.success(`${label}已复制`)
		}).catch(() => {
			Message.error('复制失败，请手动选择复制')
		})
		return
	}
	const ta = document.createElement('textarea')
	ta.value = text
	ta.style.position = 'fixed'
	ta.style.opacity = '0'
	document.body.appendChild(ta)
	ta.select()
	const ok = document.execCommand('copy')
	document.body.removeChild(ta)
	if (ok) Message.success(`${label}已复制`)
	else Message.error('复制失败，请手动选择复制')
}

// 结果详情中已格式化的文本（放 computed 里，避免模板重复解析大段 JSON）
const requestHeadersText = computed(() => formatHeaders(activeResult.value?.request?.headers || {}))
const requestBodyText = computed(() => formatPayload(activeResult.value?.request?.body || ''))
const responseText = computed(() => formatPayload(activeResult.value?.response || ''))

// 请求头拆成键值行做两列对照：整段 "K: V" 文本里冒号位置不齐，长值折行后很难扫读
const requestHeaderRows = computed(() =>
	Object.entries(activeResult.value?.request?.headers || {}).map(([key, value]) => ({
		key: String(key),
		value: String(value),
	})),
)
const requestBodySize = computed(() => textBytes(activeResult.value?.request?.body))
</script>

<template>
	<AModal
		:visible="visible"
		:title="`模型检测${channelName ? ' - ' + channelName : ''}`"
		:width="'min(1160px, 96vw)'"
		:footer="false"
		:body-style="{ maxHeight: '74vh', overflowY: 'auto' }"
		@cancel="emit('update:visible', false)"
	>
		<!-- 功能限制提示（原渠道详情「测试」tab 的说明，tab 移除后迁到此处，可关闭） -->
		<AAlert type="info" show-icon closable class="test-hint">
			<template #title>仅支持文本对话模型测试</template>
			<div class="test-hint-body">
				当前检测仅支持<strong>文本对话模型</strong>（如 Chat 系列）的基础连通测试。
				视频生成、图片生成、Embeddings 等其他类型暂不支持此方式，建议使用<strong>租户端的在线体验功能</strong>做端到端测试，或通过 <strong>API 直接调用</strong>验证。
			</div>
		</AAlert>

		<!-- 左右两栏：固定高度，左栏模型列表 / 右栏结果详情各自独立滚动 -->
		<div class="test-body">
			<!-- 左：模型列表 -->
			<section class="test-pane test-pane-list">
				<div class="pane-head">
					<span class="pane-title">模型列表</span>
					<span class="pane-meta">
						<template v-if="testingCount > 0">检测中 {{ testingCount }} · </template>
						<template v-if="testedCount > 0">通过 {{ passedCount }}/{{ testedCount }}</template>
						<template v-else>{{ filteredModels.length }} 个</template>
					</span>
				</div>
				<div class="list-body">
					<div v-if="models.length > 8" class="model-filter">
						<AInput v-model="filterText" size="small" allow-clear placeholder="搜索模型名 / 上游模型名" />
					</div>
					<div v-if="modelsLoading" class="model-list-state"><ASpin dot /></div>
					<div v-else-if="models.length === 0" class="model-list-state">该渠道尚未配置模型能力</div>
					<template v-else>
						<div
							v-for="m in filteredModels"
							:key="m.model_name"
							class="model-row"
							:class="{ 'model-row--active': activeModel === m.model_name }"
						>
							<div class="model-name-wrap">
								<span class="model-name" :title="m.model_name">{{ m.model_name }}</span>
								<span v-if="m.upstream_model && m.upstream_model !== m.model_name" class="model-upstream" :title="`上游模型名：${m.upstream_model}`">
									↳ {{ m.upstream_model }}
								</span>
								<ATag v-if="!m.enabled" size="small">已禁用</ATag>
							</div>
							<div class="model-row-actions">
								<ATag
									v-if="results[m.model_name]"
									:color="results[m.model_name].success ? 'green' : 'red'"
									size="small"
									class="row-result-tag"
									:title="'点击查看该模型检测详情'"
									@click="focusResult(m.model_name)"
								>
									{{ results[m.model_name].success ? `通过 ${results[m.model_name].latency_ms}ms` : '失败' }}
								</ATag>
								<AButton
									size="mini"
									type="outline"
									:loading="testing[m.model_name]"
									@click="runTest(m.model_name)"
								>测试</AButton>
							</div>
						</div>
						<div v-if="filteredModels.length === 0" class="model-list-state">无匹配模型</div>
					</template>
				</div>
			</section>

			<!-- 右：结果详情（最后一次发起测试 / 手动点选的模型） -->
			<section class="test-pane test-pane-result">
				<div class="pane-head">
					<span class="pane-title">检测结果</span>
					<span class="pane-meta">{{ activeModel || '未选择模型' }}</span>
				</div>
				<div class="result-body">
					<template v-if="activeResult">
						<ACard :key="activeModel" :bordered="false" size="small" class="result-card">
							<template #title>
								<span :style="{ color: activeResult.success ? '#00b42a' : '#f53f3f', fontWeight: 600 }">
									{{ activeResult.success ? '测试通过' : '测试失败' }}
								</span>
							</template>
							<template #extra>
								<ASpace>
									<ATag v-if="activeResult.latency_ms" size="small">{{ activeResult.latency_ms }}ms</ATag>
								</ASpace>
							</template>

							<!-- 成功时显示 AI 回复 -->
							<div v-if="activeResult.success && activeResult.content" class="test-reply">{{ activeResult.content }}</div>
							<div v-else-if="activeResult.success && activeResult.response_truncated" class="test-reply" style="color: var(--color-text-3)">（响应超过 32KB 被截断，无法解析回复与用量，请查看下方响应原文）</div>
							<div v-else-if="activeResult.success && !activeResult.content" class="test-reply" style="color: var(--color-text-3)">（AI 无文本回复内容）</div>

							<!-- 失败时显示错误 -->
							<div v-if="!activeResult.success && (activeResult.error || activeResult.message)" class="test-error">{{ activeResult.error || activeResult.message }}</div>

							<!-- Token 用量（已按供应商字段归一化，缺失项不渲染） -->
							<div v-if="activeResult.usage" class="test-usage">
								<ATag v-if="activeResult.usage.prompt !== null" size="small">Prompt: {{ activeResult.usage.prompt }}</ATag>
								<ATag v-if="activeResult.usage.completion !== null" size="small">Completion: {{ activeResult.usage.completion }}</ATag>
								<ATag v-if="activeResult.usage.total !== null" size="small">Total: {{ activeResult.usage.total }}</ATag>
								<ATag v-if="activeResult.usage.cacheRead" size="small" color="arcoblue">缓存读: {{ activeResult.usage.cacheRead }}</ATag>
								<ATag v-if="activeResult.usage.cacheWrite" size="small" color="orange">缓存写: {{ activeResult.usage.cacheWrite }}</ATag>
							</div>

							<!-- 请求详情 / 响应原文：两块都用等宽字体 + 保留换行的代码块，各自独立滚动 -->
							<ACollapse :bordered="false" :default-active-key="activeResult.success ? ['response'] : ['request', 'response']">
								<ACollapseItem key="request">
									<template #header>
										<span class="collapse-head">请求详情</span>
									</template>
									<div v-if="activeResult.request" class="req-panel">
										<!-- 请求行：方式固定宽度 + 完整 URL。用顶部对齐而非居中，URL 折行时首行仍与方式平齐 -->
										<div class="req-line">
											<span class="req-method">{{ activeResult.request.method }}</span>
											<code class="req-url" :title="activeResult.request.url">{{ activeResult.request.url }}</code>
											<AButton
												size="mini"
												type="text"
												class="debug-copy"
												@click="copyText(activeResult.request.url, '请求 URL')"
											>复制</AButton>
										</div>

										<!-- 请求头：网格两列，键列等宽对齐，值列折行；键过长省略走 title -->
										<div class="debug-block">
											<div class="debug-block-head">
												<span>Headers<span class="debug-count">{{ requestHeaderRows.length }}</span></span>
												<AButton
													size="mini"
													type="text"
													class="debug-copy"
													@click="copyText(requestHeadersText, '请求头')"
												>复制</AButton>
											</div>
											<div class="req-headers">
												<template v-for="h in requestHeaderRows" :key="h.key">
													<span class="req-header-key" :title="h.key">{{ h.key }}</span>
													<span class="req-header-val">{{ h.value }}</span>
												</template>
											</div>
										</div>

										<!-- 请求正文：JSON 已缩进，超长可滚动 -->
										<div class="debug-block">
											<div class="debug-block-head">
												<span>Body<span class="debug-count">{{ formatBytes(requestBodySize) }}</span></span>
												<AButton
													size="mini"
													type="text"
													class="debug-copy"
													@click="copyText(activeResult.request.body, '请求体')"
												>复制</AButton>
											</div>
											<pre class="debug-pre">{{ requestBodyText }}</pre>
										</div>
									</div>
									<div v-else class="debug-empty">无请求信息</div>
								</ACollapseItem>

								<ACollapseItem key="response">
									<template #header>
										<span class="collapse-head">响应内容</span>
									</template>
									<template #extra>
										<span class="collapse-extra" @click.stop>
											<ATag
												v-if="activeResult.status_code"
												size="small"
												:color="activeResult.status_code === 200 ? 'green' : 'red'"
											>HTTP {{ activeResult.status_code }}</ATag>
											<span v-if="activeResult.response" class="collapse-size">
												{{ formatBytes(textBytes(activeResult.response)) }}
											</span>
											<AButton
												size="mini"
												type="text"
												class="debug-copy"
												:disabled="!activeResult.response"
												@click.stop="copyText(activeResult.response, '响应内容')"
											>复制</AButton>
										</span>
									</template>
									<template v-if="activeResult.response">
										<AAlert v-if="activeResult.response_truncated" type="warning" class="truncate-tip">
											响应超过 32KB，仅展示前 32KB 原文
										</AAlert>
										<pre class="debug-pre debug-pre--tall">{{ responseText }}</pre>
									</template>
									<div v-else class="debug-empty">无响应内容（请求未发出或连接失败）</div>
								</ACollapseItem>
							</ACollapse>
						</ACard>
					</template>
					<div v-else-if="activeTesting" class="result-placeholder">
						<ASpin dot size="small" />
						<span>正在检测 {{ activeModel }} …</span>
					</div>
					<div v-else-if="!modelsLoading && models.length > 0" class="result-placeholder">点击左侧模型行的「测试」按钮发起检测，结果将在此展示</div>
					<div v-else class="result-placeholder">暂无检测结果</div>
				</div>
			</section>
		</div>
	</AModal>
</template>

<style scoped>
.test-hint {
	margin-bottom: 12px;
}

.test-hint-body {
	font-size: 12px;
	line-height: 1.6;
	color: var(--color-text-2);
}

/* === 两栏容器：固定高度，避免结果出现后撑高弹窗、把模型列表顶出视口 === */
.test-body {
	display: flex;
	align-items: stretch;
	gap: 12px;
	height: min(56vh, 520px);
}

.test-pane {
	display: flex;
	flex-direction: column;
	min-height: 0;
	border: 1px solid var(--color-border-2);
	border-radius: 8px;
	overflow: hidden;
	background: var(--color-bg-2);
}

.test-pane-list {
	/* 模型名可能很长：按比例放宽，宽屏下最多 480px，够放常见的长名（带日期后缀）单行显示 */
	flex: 0 0 clamp(340px, 42%, 480px);
}

.test-pane-result {
	flex: 1;
	min-width: 0;
}

.pane-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	flex-shrink: 0;
	padding: 7px 12px;
	background: var(--color-fill-1);
	border-bottom: 1px solid var(--color-border-2);
}

.pane-title {
	font-size: 12px;
	font-weight: 600;
	color: var(--color-text-2);
	flex-shrink: 0;
}

.pane-meta {
	font-size: 12px;
	color: var(--color-text-3);
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}

.list-body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
}

.model-filter {
	position: sticky;
	top: 0;
	z-index: 1;
	padding: 8px;
	background: var(--color-bg-2);
	border-bottom: 1px solid var(--color-fill-2);
}

.model-list-state {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 8px;
	min-height: 80px;
	padding: 12px;
	font-size: 13px;
	color: var(--color-text-3);
	text-align: center;
}

.model-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	padding: 6px 12px;
	border-left: 2px solid transparent;
	transition: background-color 0.15s;
}

.model-row + .model-row {
	border-top: 1px solid var(--color-fill-2);
}

.model-row:hover {
	background: var(--color-fill-1);
}

.model-row--active {
	background: var(--color-primary-light-1);
	border-left-color: var(--color-primary-6);
}

.model-name-wrap {
	display: flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	flex-wrap: wrap;
}

.model-name {
	font-size: 13px;
	font-weight: 500;
	color: var(--color-text-1);
	/* 模型名多为 kebab-case：按连字符断行，别在词中间硬切 */
	word-break: normal;
	overflow-wrap: anywhere;
	/* 超长模型名最多两行，超出省略；完整名称走 title 悬停 */
	display: -webkit-box;
	-webkit-box-orient: vertical;
	-webkit-line-clamp: 2;
	overflow: hidden;
}

.model-upstream {
	font-size: 12px;
	color: var(--color-text-3);
	word-break: break-all;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	max-width: 100%;
}

.model-row-actions {
	display: flex;
	align-items: center;
	gap: 6px;
	flex-shrink: 0;
}

.row-result-tag {
	flex-shrink: 0;
	cursor: pointer;
}

/* === 右栏结果区 === */
.result-body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	padding: 4px 12px 12px;
}

.result-card {
	background: transparent;
}

.result-placeholder {
	display: flex;
	align-items: center;
	justify-content: center;
	gap: 8px;
	height: 100%;
	min-height: 120px;
	padding: 14px;
	text-align: center;
	font-size: 12px;
	color: var(--color-text-3);
	background: var(--color-fill-1);
	border-radius: 6px;
}

/* 结果面板 */
.test-reply {
	white-space: pre-wrap;
	word-break: break-word;
	font-size: 14px;
	line-height: 1.6;
	color: var(--color-text-1);
}

.test-usage {
	margin-top: 12px;
	display: flex;
	gap: 6px;
	flex-wrap: wrap;
}

.test-error {
	color: #f53f3f;
	font-size: 14px;
	line-height: 1.6;
	word-break: break-word;
}

/* === 请求 / 响应原文：等宽字体 + 保留换行，长内容各自独立滚动 === */
.collapse-head {
	font-size: 12px;
	font-weight: 500;
	color: var(--color-text-2);
}

.collapse-extra {
	display: inline-flex;
	align-items: center;
	gap: 8px;
}

.collapse-size {
	font-size: 12px;
	color: var(--color-text-3);
}

/* === 请求详情：请求行 + 两列请求头 + 缩进正文 === */
.req-panel {
	display: flex;
	flex-direction: column;
	gap: 12px;
	min-width: 0;
}

/* 请求行不加底色：只作一行摘要文字，不与下方代码块抢视觉重量 */
.req-line {
	display: flex;
	align-items: flex-start;
	gap: 10px;
	min-width: 0;
}

/* 方式固定宽度，URL 折行时不会把方式挤走；行高与 URL 一致，首行对齐 */
.req-method {
	flex: 0 0 44px;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	line-height: 1.6;
	font-weight: 600;
	color: var(--color-text-1);
}

.req-url {
	flex: 1;
	min-width: 0;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	line-height: 1.6;
	color: var(--color-text-2);
	/* URL 可能很长：允许在任意位置折行，不撑破面板 */
	overflow-wrap: anywhere;
}

/* 键值用网格而不是逐行 flex：键列宽度统一，所有值从同一列起始，不会因键长短不一而错位 */
.req-headers {
	display: grid;
	grid-template-columns: 132px minmax(0, 1fr);
	column-gap: 12px;
	row-gap: 3px;
	padding: 8px 10px;
	border: 1px solid var(--color-border-2);
	border-radius: 6px;
	background: var(--color-bg-2);
	max-height: 200px;
	overflow-y: auto;
}

.req-header-key {
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	line-height: 1.6;
	color: var(--color-text-3);
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}

.req-header-val {
	min-width: 0;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	line-height: 1.6;
	color: var(--color-text-2);
	overflow-wrap: anywhere;
}

/* 区块标题后的小号计数/体积，弱化显示不抢标题 */
.debug-count {
	margin-left: 6px;
	font-weight: 400;
	color: var(--color-text-3);
}

.debug-block {
	display: flex;
	flex-direction: column;
	gap: 6px;
	min-width: 0;
}

.debug-block-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	font-size: 12px;
	font-weight: 600;
	color: var(--color-text-2);
}

.debug-copy {
	flex-shrink: 0;
	color: var(--color-text-3);
}

.debug-copy:hover {
	color: rgb(var(--primary-6));
}

.debug-pre {
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	font-size: 12px;
	line-height: 1.65;
	margin: 0;
	padding: 8px 10px;
	border: 1px solid var(--color-border-2);
	border-radius: 6px;
	background: var(--color-bg-2);
	color: var(--color-text-2);
	/* pre-wrap 保留原文换行，格式化后的 JSON 才能一行一行展开 */
	white-space: pre-wrap;
	overflow-wrap: anywhere;
	tab-size: 2;
	max-height: 220px;
	overflow-y: auto;
}

/* 响应原文比请求详情更长，给到更高的可视区 */
.debug-pre--tall {
	max-height: 360px;
}

.debug-empty {
	font-size: 12px;
	color: var(--color-text-3);
	padding: 4px 0;
}

.truncate-tip {
	margin-bottom: 8px;
}

/* 窄屏：退回上下堆叠，各自限高滚动，仍不挤压 */
@media (max-width: 760px) {
	.test-body {
		flex-direction: column;
		height: auto;
	}

	.test-pane-list {
		flex: none;
		max-height: 40vh;
	}

	.test-pane-result {
		max-height: 46vh;
	}
}
</style>
