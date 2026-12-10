<script setup lang="ts">
import { computed, h, ref } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { renderBadge, tableScrollX } from '@/utils/renderUtils'
import type { Endpoint, Param, ReqExample } from './types'
import { methodTone } from './env'
import { useCopyKey } from './useCopyKey'

/** 端点详情：参数表 + 多场景请求示例 + 响应示例 + 上一页 / 下一页 */
const props = defineProps<{
	endpoint: Endpoint
	prev: Endpoint | null
	next: Endpoint | null
}>()

const emit = defineEmits<{
	back: []
	'open-endpoint': [id: string]
}>()

const router = useRouter()
const { copiedKey, copy } = useCopyKey()

const paramColumns = computed<DataTableColumns<Param>>(() => [
	{
		title: '字段',
		key: 'field',
		width: 140,
		render: (row) => h('code', { class: 'font-mono text-primary-600 text-xs' }, row.field),
	},
	{
		title: '类型',
		key: 'type',
		width: 110,
		render: (row) => h('span', { class: 'text-ink-3 text-xs' }, row.type),
	},
	{
		title: '必填',
		key: 'required',
		width: 70,
		// 未声明 required 的参数一律视为可选，避免出现 undefined 文本
		render: (row) =>
			renderBadge(
				row.required ? 'true' : 'false',
				{ 'true': '必填', 'false': '可选' },
				{ 'true': 'badge-danger', 'false': 'badge-gray' },
			),
	},
	{
		title: '说明',
		key: 'desc',
		width: 300,
		render: (row) => h('span', { class: 'text-ink-2 text-sm' }, row.desc),
	},
])

// 多场景请求示例的当前选中 tab。父组件以 endpoint.id 为 key 重建本组件，
// 切换端点即回到第 0 个场景。
const activeReqExampleIdx = ref(0)

const activeReqExample = computed<ReqExample | null>(() => {
	const list = props.endpoint.example?.reqs
	if (!list?.length) return null
	return list[activeReqExampleIdx.value] || list[0]
})

function goToPlayground() {
	router.push('/tenant/playground')
}
</script>

<template>
	<div class="docs-stack">
		<button class="docs-back" @click="emit('back')">
			<Icon name="arrowLeft" size="xs" />
			全部接口
		</button>

		<article class="card docs-detail">
			<header class="docs-detail-head">
				<h2 class="docs-detail-title">{{ endpoint.title }}</h2>
				<div class="docs-detail-path">
					<span class="docs-method" :class="methodTone[endpoint.method]">{{ endpoint.method }}</span>
					<code>{{ endpoint.path }}</code>
					<button
						class="docs-detail-copy"
						:aria-label="'复制路径 ' + endpoint.path"
						@click="copy(endpoint.path, 'path-' + endpoint.id)"
					>
						<Icon :name="copiedKey === 'path-' + endpoint.id ? 'check' : 'copy'" size="xs" />
					</button>
				</div>
				<p class="docs-detail-desc">{{ endpoint.desc }}</p>
			</header>

			<section v-if="endpoint.params.length" class="docs-detail-section">
				<h4 class="docs-detail-label">请求参数</h4>
				<ResponsiveDataTable
					:show-pagination="false"
					:columns="paramColumns"
					:scroll-x="tableScrollX(paramColumns)"
					:data="endpoint.params"
					:row-key="(row:any)=>row.field"
					card-title-key="field"
					card-badge-key="required"
					:card-fields="['type', { key: 'desc', full: true }]"
				/>
			</section>

			<section v-if="endpoint.example" class="docs-detail-section docs-detail-example">
				<div class="docs-auth-hint">
					<Icon name="infoCircle" size="sm" />
					<span>
						所有请求需携带
						<code>Authorization: Bearer sk-your-api-key</code>
						头
					</span>
				</div>

				<div v-if="endpoint.example.reqs?.length && activeReqExample">
					<div class="docs-code-caption">
						<span>请求示例（按场景切换）</span>
					</div>
					<div class="docs-code">
						<div class="docs-code-bar docs-code-bar-wrap" role="tablist" aria-label="请求示例场景">
							<button
								v-for="(item, idx) in endpoint.example.reqs"
								:key="item.key"
								type="button"
								role="tab"
							:aria-selected="activeReqExample === item"
							class="docs-code-tab"
							:class="{ 'docs-code-tab-active': activeReqExample === item }"
							@click="activeReqExampleIdx = idx"
							>
								{{ item.label }}
							</button>
							<div class="flex-1"></div>
							<button
								type="button"
								class="docs-code-copy"
								:class="{ 'is-copied': copiedKey === `req-${endpoint.id}-${activeReqExample.key}` }"
								@click="copy(activeReqExample.req, `req-${endpoint.id}-${activeReqExample.key}`)"
							>
								<Icon :name="copiedKey === `req-${endpoint.id}-${activeReqExample.key}` ? 'check' : 'copy'" size="xs" />
								{{ copiedKey === `req-${endpoint.id}-${activeReqExample.key}` ? '已复制' : '复制' }}
							</button>
						</div>
						<div v-if="activeReqExample.desc" class="docs-code-note">
							{{ activeReqExample.desc }}
						</div>
						<pre class="code-block !text-xs !rounded-none !rounded-b-xl"><code>{{ activeReqExample.req }}</code></pre>
					</div>
				</div>

				<div v-else-if="endpoint.example.req">
					<div class="docs-code-caption">
						<span>请求示例</span>
						<button
							class="docs-code-copy"
							:class="{ 'is-copied': copiedKey === 'req-' + endpoint.id }"
							@click="copy(endpoint.example.req, 'req-' + endpoint.id)"
						>
							<Icon :name="copiedKey === 'req-' + endpoint.id ? 'check' : 'copy'" size="xs" />
							{{ copiedKey === 'req-' + endpoint.id ? '已复制' : '复制' }}
						</button>
					</div>
					<pre class="code-block !text-xs"><code>{{ endpoint.example.req }}</code></pre>
				</div>

				<div v-if="endpoint.example.resp">
					<div class="docs-code-caption">
						<span>响应示例</span>
						<button
							class="docs-code-copy"
							:class="{ 'is-copied': copiedKey === 'resp-' + endpoint.id }"
							@click="copy(endpoint.example.resp, 'resp-' + endpoint.id)"
						>
							<Icon :name="copiedKey === 'resp-' + endpoint.id ? 'check' : 'copy'" size="xs" />
							{{ copiedKey === 'resp-' + endpoint.id ? '已复制' : '复制' }}
						</button>
					</div>
					<pre class="code-block !text-xs"><code>{{ endpoint.example.resp }}</code></pre>
				</div>
			</section>

			<footer class="docs-detail-foot">
				<span class="docs-detail-foot-note">
					<template v-if="endpoint.method === 'POST'">可在 Playground 中直接调试该端点</template>
					<template v-else>该端点为只读查询或任务操作，无需额外配置</template>
				</span>
				<button
					v-if="endpoint.method === 'POST'"
					class="btn btn-ghost btn-sm"
					@click="goToPlayground"
				>
					<Icon name="play" size="sm" />
					在 Playground 中测试
				</button>
			</footer>
		</article>

		<!-- 上一个 / 下一个 -->
		<nav class="docs-pager" aria-label="接口翻页">
			<button v-if="prev" class="docs-pager-btn" @click="$emit('open-endpoint', prev.id)">
				<span class="docs-pager-dir"><Icon name="arrowLeft" size="xs" /> 上一个</span>
				<span class="docs-pager-name">{{ prev.title }}</span>
			</button>
			<span v-else class="docs-pager-spacer"></span>
			<button v-if="next" class="docs-pager-btn docs-pager-btn-next" @click="$emit('open-endpoint', next.id)">
				<span class="docs-pager-dir">下一个 <Icon name="arrowRight" size="xs" /></span>
				<span class="docs-pager-name">{{ next.title }}</span>
			</button>
		</nav>
	</div>
</template>

<style scoped>
/* 详情 */
.docs-back {
	display: inline-flex;
	width: fit-content;
	align-items: center;
	gap: 0.3rem;
	font-size: 0.75rem;
	font-weight: 600;
	color: var(--color-ink-3);
}

.docs-back:hover {
	color: var(--color-primary-600);
}

.docs-detail {
	overflow: hidden;
	padding: 0;
}

.docs-detail-head {
	border-bottom: 1px solid var(--color-line-soft);
	padding: 1.1rem 1.25rem 1rem;
}

.docs-detail-title {
	font-size: 1.125rem;
	font-weight: 700;
	line-height: 1.35;
	color: var(--color-ink);
}

.docs-detail-path {
	display: flex;
	align-items: center;
	gap: 0.5rem;
	margin-top: 0.5rem;
	flex-wrap: wrap;
}

.docs-detail-path code {
	border-radius: 0.4rem;
	background: var(--color-surface-2);
	padding: 0.15rem 0.45rem;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.75rem;
	color: var(--color-ink-2);
}

.docs-detail-copy {
	display: inline-flex;
	height: 1.5rem;
	width: 1.5rem;
	align-items: center;
	justify-content: center;
	border-radius: 0.4rem;
	color: var(--color-ink-4);
}

.docs-detail-copy:hover {
	background: var(--color-surface-3);
	color: var(--color-primary-600);
}

.docs-detail-desc {
	margin-top: 0.6rem;
	font-size: 0.8125rem;
	line-height: 1.75;
	color: var(--color-ink-3);
}

.docs-detail-section {
	border-bottom: 1px solid var(--color-line-soft);
	padding: 1rem 1.25rem;
}

.docs-detail-label {
	margin-bottom: 0.6rem;
	font-size: 0.6875rem;
	font-weight: 700;
	letter-spacing: 0.08em;
	text-transform: uppercase;
	color: var(--color-ink-4);
}

.docs-detail-example {
	display: flex;
	flex-direction: column;
	gap: 0.75rem;
}

.docs-auth-hint {
	display: flex;
	align-items: flex-start;
	gap: 0.35rem;
	border-radius: 0.7rem;
	background: var(--color-primary-50);
	padding: 0.55rem 0.7rem;
	font-size: 0.75rem;
	line-height: 1.6;
	color: var(--color-primary-700);
}

.docs-auth-hint svg {
	flex-shrink: 0;
	margin-top: 0.1rem;
}

.docs-auth-hint code {
	border-radius: 0.3rem;
	background: rgba(255, 255, 255, 0.7);
	padding: 0 0.25rem;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.6875rem;
}

.docs-detail-foot {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 0.75rem;
	flex-wrap: wrap;
	padding: 0.7rem 1.25rem;
	background: #fbfcfe;
}

.docs-detail-foot-note {
	font-size: 0.6875rem;
	color: var(--color-ink-4);
}

/* 翻页 */
.docs-pager {
	display: flex;
	align-items: stretch;
	gap: 0.75rem;
}

.docs-pager-btn {
	display: flex;
	flex: 1;
	min-width: 0;
	flex-direction: column;
	gap: 0.15rem;
	border: 1px solid rgba(255, 255, 255, 0.9);
	border-radius: 0.85rem;
	background: rgba(255, 255, 255, 0.78);
	padding: 0.6rem 0.85rem;
	text-align: left;
	box-shadow: inset 0 1px 0 #fff;
	transition: border-color 160ms ease, transform 160ms ease;
}

.docs-pager-btn:hover {
	border-color: var(--color-primary-200);
	transform: translateY(-1px);
}

.docs-pager-btn-next {
	text-align: right;
	align-items: flex-end;
}

.docs-pager-dir {
	display: inline-flex;
	align-items: center;
	gap: 0.2rem;
	font-size: 0.625rem;
	font-weight: 700;
	letter-spacing: 0.04em;
	color: var(--color-ink-4);
}

.docs-pager-name {
	max-width: 100%;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-size: 0.78125rem;
	font-weight: 600;
	color: var(--color-ink-2);
}

.docs-pager-spacer {
	flex: 1;
}
</style>
