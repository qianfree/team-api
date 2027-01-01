<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { Tag } from '@arco-design/web-vue'
import request from '@/utils/request'
import { tr } from '@/i18n'

// 审计日志会话视图抽屉：从锚点记录还原完整对话（段/分支/缺失标注齐全）。
// 关联置信度透明展示（精确/内容/推断分层），压缩断点可见摘要，
// 每条消息脚注可跳转对应审计详情（审核追溯闭环）。

const props = withDefaults(
	defineProps<{
		visible: boolean
		recordId: number | null
		// 自定义数据端点：默认走审计模块会话视图；AI请求分析报告等调用方
		// 未必有 audit:view 权限，传自己的端点（参数为 recordId，其语义由调用方定义）
		fetchUrl?: (recordId: number) => string
	}>(),
	{
		fetchUrl: (id: number) => `/admin/audit/request-logs/${id}/conversation`,
	},
)
const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'open-record', id: number): void
}>()

const loading = ref(false)
const view = ref<any>(null)

watch(
	() => [props.visible, props.recordId] as const,
	([visible, id]) => {
		if (visible && id) fetchView(id)
		if (!visible) view.value = null
	},
)

async function fetchView(id: number) {
	loading.value = true
	view.value = null
	try {
		const res: any = await request.get(props.fetchUrl(id))
		view.value = res.data?.data || null
	} catch {
		view.value = null
	} finally {
		loading.value = false
	}
}

const modeLabel: Record<string, string> = {
	session_key: tr('security.conversation.mode.session_key'),
	content_chain: tr('security.conversation.mode.content_chain'),
	identity_inferred: tr('security.conversation.mode.identity_inferred'),
}
const modeColor: Record<string, string> = {
	session_key: 'green',
	content_chain: 'arcoblue',
	identity_inferred: 'orange',
}
const resetLabel: Record<string, string> = {
	context_compression: tr('security.conversation.reset.context_compression'),
	context_rewrite: tr('security.conversation.reset.context_rewrite'),
	inferred_gap: tr('security.conversation.reset.inferred_gap'),
}
const missingLabel: Record<string, string> = {
	response_not_recorded: tr('security.conversation.missing.response_not_recorded'),
	body_truncated: tr('security.conversation.missing.body_truncated'),
	unaligned_inferred: tr('security.conversation.missing.unaligned_inferred'),
}
const roleLabel: Record<string, string> = {
	system: tr('security.conversation.role.system'),
	user: tr('security.conversation.role.user'),
	assistant: tr('security.conversation.role.assistant'),
	tool: tr('security.conversation.role.tool'),
}

// 段边界标记：渲染序列里 segment_index 变化处插入分隔
const segmentBreaks = computed(() => {
	const map = new Map<number, any>()
	if (!view.value?.segments) return map
	for (const seg of view.value.segments) {
		map.set(seg.segment_index, seg)
	}
	return map
})

function formatMs(ms: number) {
	if (!ms && ms !== 0) return '-'
	if (ms < 1000) return `${ms}ms`
	return `${(ms / 1000).toFixed(2)}s`
}

function openRecord(id: number) {
	emit('open-record', id)
}
</script>

<template>
	<a-drawer
		:visible="visible"
		:width="760"
		:title="$t('security.conversation.title')"
		:footer="false"
		@cancel="emit('update:visible', false)"
	>
		<a-spin :loading="loading" class="w-full">
			<template v-if="view">
				<!-- 头部：置信度与范围 -->
				<div class="conv-header">
					<Tag :color="modeColor[view.correlation_mode] || 'gray'" size="small">
						{{ modeLabel[view.correlation_mode] || view.correlation_mode }}
					</Tag>
					<span v-if="view.session_key_masked" class="conv-meta">{{ $t('security.conversation.sessionKeyLabel') }} {{ view.session_key_masked }}</span>
					<span class="conv-meta">{{ $t('security.conversation.recordCount', { count: view.record_count }) }}</span>
					<Tag v-if="view.truncated" color="red" size="small">{{ $t('security.conversation.truncated') }}</Tag>
				</div>

				<!-- 缺失提示 -->
				<a-alert v-if="view.missing?.length" class="mb-3" type="warning">
					{{ $t('security.conversation.missingCount', { count: view.missing.length }) }}
					{{
						view.missing
							.map((m: any) => `#${m.record_id} ${missingLabel[m.reason] || m.reason}`)
							.join($t('security.conversation.missingJoiner'))
					}}
				</a-alert>

				<!-- 段时间线 -->
				<div v-if="view.segments?.length > 1" class="mb-4">
					<div class="conv-seg-line">
						<template v-for="(seg, i) in view.segments" :key="seg.segment_index">
							<span v-if="i > 0" class="conv-seg-break">⚡{{ resetLabel[seg.reset_reason] || seg.reset_reason }} →</span>
							<span class="conv-seg">{{ $t('security.conversation.segLabel', { index: seg.segment_index, count: seg.records.length }) }}</span>
						</template>
					</div>
					<!-- 压缩摘要折叠 -->
					<details v-for="seg in view.segments.filter((s: any) => s.summary_text)" :key="'sum' + seg.segment_index" class="conv-summary">
						<summary>{{ $t('security.conversation.segSummary', { index: seg.segment_index }) }}</summary>
						<pre class="conv-pre">{{ seg.summary_text }}</pre>
					</details>
				</div>

				<!-- 消息流 -->
				<div class="conv-flow">
					<template v-for="(msg, i) in view.messages" :key="i">
						<!-- 段边界 -->
						<div
							v-if="i > 0 && msg.segment_index !== view.messages[i - 1].segment_index"
							class="conv-boundary"
						>
							⚡ {{ resetLabel[segmentBreaks.get(msg.segment_index)?.reset_reason] || $t('security.conversation.contextReset') }}
						</div>

						<!-- 系统提示：居中说明条 -->
						<div v-if="msg.role === 'system'" class="conv-system">
							<span class="conv-role-tag">{{ roleLabel.system }}</span>
							<span class="conv-system-text">{{ msg.text }}</span>
						</div>

						<!-- 工具结果：独立卡片（内容对审核关键） -->
						<div v-else-if="msg.role === 'tool'" class="conv-row conv-row-tool">
							<div class="conv-tool-card">
								<div class="conv-tool-head">
									<span class="conv-role-tag">⚙ {{ roleLabel.tool }}</span>
									<span v-if="msg.tool_call_id" class="conv-tool-id">{{ msg.tool_call_id }}</span>
								</div>
								<pre class="conv-pre">{{ msg.text || $t('security.conversation.emptyResult') }}</pre>
							</div>
							<a class="conv-source" @click="openRecord(msg.source_record_id)">#{{ msg.source_record_id }}</a>
						</div>

						<!-- 用户/助手：气泡 -->
						<div v-else :class="['conv-row', msg.role === 'user' ? 'conv-row-user' : 'conv-row-asst']">
							<div :class="['conv-bubble', msg.role === 'user' ? 'conv-bubble-user' : 'conv-bubble-asst']">
								<div class="conv-text">{{ msg.text || $t('security.conversation.noText') }}</div>
								<!-- 工具调用折叠 -->
								<details v-if="msg.tool_calls?.length" class="conv-tools">
									<summary>{{ $t('security.conversation.toolCallsCount', { count: msg.tool_calls.length }) }}</summary>
									<div v-for="(tc, j) in msg.tool_calls" :key="j" class="conv-tool-item">
										<span class="conv-tool-name">{{ tc.name || tc.id }}</span>
										<pre class="conv-pre">{{ tc.args }}</pre>
									</div>
								</details>
							</div>
							<a class="conv-source" @click="openRecord(msg.source_record_id)">#{{ msg.source_record_id }}</a>
						</div>
					</template>
				</div>

				<!-- 段记录明细（可追溯） -->
				<div class="mt-4">
					<details class="conv-summary">
						<summary>{{ $t('security.conversation.recordsDetail', { count: view.record_count }) }}</summary>
						<div class="conv-records">
							<div v-for="rec in view.segments.flatMap((s: any) => s.records)" :key="rec.id" class="conv-record-row">
								<a class="conv-source" @click="openRecord(rec.id)">#{{ rec.id }}</a>
								<span class="conv-meta">{{ rec.created_at }}</span>
								<span class="conv-meta">{{ rec.model_name || '-' }}</span>
								<span class="conv-meta">{{ formatMs(rec.latency_ms) }}</span>
								<Tag v-if="rec.is_anchor" color="arcoblue" size="small">{{ $t('security.conversation.anchor') }}</Tag>
								<Tag v-if="rec.is_branch" color="orange" size="small">{{ $t('security.conversation.branch') }}</Tag>
							</div>
						</div>
					</details>
				</div>
			</template>
			<a-empty v-else-if="!loading" :description="$t('security.conversation.noData')" />
		</a-spin>
	</a-drawer>
</template>

<style scoped>
.conv-header {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 8px;
	margin-bottom: 12px;
}
.conv-meta {
	font-size: 12px;
	color: var(--color-text-3, var(--ta-text-tertiary));
}
.conv-seg-line {
	display: flex;
	align-items: center;
	flex-wrap: wrap;
	gap: 6px;
	font-size: 12px;
	color: var(--color-text-2, var(--ta-text-secondary));
}
.conv-seg-break {
	color: var(--color-warning-6, #ff7d00);
}
.conv-summary {
	border: 1px solid var(--color-border-2, #e5e6eb);
	border-radius: 6px;
	padding: 8px 12px;
	margin-top: 8px;
	font-size: 12px;
}
.conv-summary summary {
	cursor: pointer;
	color: var(--color-text-2, var(--ta-text-secondary));
	user-select: none;
}
.conv-flow {
	display: flex;
	flex-direction: column;
	gap: 10px;
}
.conv-boundary {
	text-align: center;
	font-size: 12px;
	color: var(--color-warning-6, #ff7d00);
	background: var(--color-warning-1, #fff7e8);
	border-radius: 6px;
	padding: 4px 0;
}
.conv-system {
	display: flex;
	align-items: baseline;
	gap: 8px;
	background: var(--color-fill-2, var(--color-fill-2));
	border-radius: 6px;
	padding: 8px 12px;
	font-size: 12px;
}
.conv-system-text {
	color: var(--color-text-2, var(--ta-text-secondary));
	white-space: pre-wrap;
	word-break: break-word;
	max-height: 120px;
	overflow: auto;
}
.conv-role-tag {
	flex-shrink: 0;
	font-weight: 600;
	color: var(--color-text-3, var(--ta-text-tertiary));
}
/* 工具结果卡片：等宽字体展示返回内容，头部带归属调用 ID */
.conv-row-tool {
	align-items: flex-start;
}
.conv-tool-card {
	max-width: 92%;
	border: 1px solid var(--color-border-2, #e5e6eb);
	border-left: 3px solid var(--color-primary-6, #165dff);
	border-radius: 6px;
	padding: 8px 12px;
	background: var(--color-fill-1, var(--color-fill-2));
}
.conv-tool-head {
	display: flex;
	align-items: center;
	gap: 8px;
	margin-bottom: 4px;
}
.conv-tool-id {
	font-size: 11px;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	color: var(--color-text-4, #c9cdd4);
}
.conv-tool-card .conv-pre {
	max-height: 220px;
	background: var(--color-fill-2, var(--color-fill-2));
}
.conv-row {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 2px;
}
.conv-row-user {
	align-items: flex-end;
}
.conv-bubble {
	max-width: 86%;
	border-radius: 10px;
	padding: 8px 12px;
	font-size: 13px;
	line-height: 1.6;
}
.conv-bubble-user {
	background: var(--color-primary-light-1, #e8f3ff);
	color: var(--color-text-1, var(--ta-text-primary));
}
.conv-bubble-asst {
	background: var(--color-fill-2, var(--color-fill-2));
	color: var(--color-text-1, var(--ta-text-primary));
}
.conv-text {
	white-space: pre-wrap;
	word-break: break-word;
}
.conv-tools {
	margin-top: 6px;
	font-size: 12px;
}
.conv-tools summary {
	cursor: pointer;
	color: var(--color-text-3, var(--ta-text-tertiary));
	user-select: none;
}
.conv-tool-item {
	margin-top: 4px;
}
.conv-tool-name {
	font-weight: 600;
	color: var(--color-text-2, var(--ta-text-secondary));
}
.conv-pre {
	background: var(--color-fill-1, var(--color-fill-2));
	padding: 6px;
	border-radius: 4px;
	font-size: 12px;
	max-height: 160px;
	overflow: auto;
	white-space: pre-wrap;
	word-break: break-all;
	font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
	margin: 4px 0 0;
}
.conv-source {
	font-size: 11px;
	color: var(--color-text-4, #c9cdd4);
	cursor: pointer;
}
.conv-source:hover {
	color: var(--color-link-6, #165dff);
}
.conv-records {
	max-height: 260px;
	overflow: auto;
	margin-top: 8px;
	display: flex;
	flex-direction: column;
	gap: 4px;
}
.conv-record-row {
	display: flex;
	align-items: center;
	gap: 8px;
	font-size: 12px;
}
/* 移动端：气泡占满宽度 */
@media (max-width: 768px) {
	.conv-bubble {
		max-width: 100%;
	}
}
</style>
