<script setup lang="ts">
import { computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NTag } from 'naive-ui'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { tableScrollX } from '@/utils/renderUtils'
import { relayErrorCodes, relayErrorResponse, claudeErrorResponse, mgmtErrorResponse, type ErrorCodeRow } from './catalog/errorCodes'
import { useCopyKey } from './useCopyKey'

/** 错误码章节：三种错误响应格式 + 中继端点错误码一览 */
const { copiedKey, copy } = useCopyKey()

const errorColumns = computed<DataTableColumns<ErrorCodeRow>>(() => [
	{
		title: 'HTTP 状态码',
		key: 'status',
		width: 120,
		render: (row) =>
			h(NTag, { size: 'small', type: row.status >= 500 ? 'error' : 'warning' }, { default: () => String(row.status) }),
	},
	{
		title: 'error.type',
		key: 'type',
		width: 200,
		render: (row) => h('span', { class: 'font-mono text-xs text-ink-2' }, row.type),
	},
	{
		title: '说明',
		key: 'desc',
		width: 280,
		render: (row) => h('span', { class: 'text-sm text-ink-2' }, row.desc),
	},
	{
		title: '示例消息',
		key: 'example',
		width: 240,
		render: (row) => h('span', { class: 'text-xs text-ink-3 font-mono' }, row.example),
	},
])
</script>

<template>
	<div class="docs-stack">
		<p class="docs-intro">
			中继端点（<code class="code">/v1/*</code>、<code class="code">/v1beta/*</code>）使用 OpenAI 兼容错误格式，其中
			<code class="code">/v1/messages</code>（Claude 协议）单独使用 Claude 原生格式；管理类端点（<code class="code">/api/*</code>）使用统一响应格式。
		</p>

		<!-- Error response format examples -->
		<div class="docs-error-cards">
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">OpenAI 兼容错误格式</h3>
					<p class="text-xs text-ink-3">/v1/* 与 /v1beta/* 端点；code / param 恒为 null</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ relayErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'relay-err' }"
						@click="copy(relayErrorResponse, 'relay-err')"
					>
						{{ copiedKey === 'relay-err' ? '✓' : '复制' }}
					</button>
				</div>
			</div>
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">Claude 错误格式</h3>
					<p class="text-xs text-ink-3">仅 /v1/messages；type 取 Claude 官方词表，附 x-should-retry 头</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ claudeErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'claude-err' }"
						@click="copy(claudeErrorResponse, 'claude-err')"
					>
						{{ copiedKey === 'claude-err' ? '✓' : '复制' }}
					</button>
				</div>
			</div>
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">管理类端点错误格式</h3>
					<p class="text-xs text-ink-3">/api/* 端点；业务码 ≥ 10000 映射 HTTP 422，成功响应同结构（code 为 0）</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ mgmtErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'mgmt-err' }"
						@click="copy(mgmtErrorResponse, 'mgmt-err')"
					>
						{{ copiedKey === 'mgmt-err' ? '✓' : '复制' }}
					</button>
				</div>
			</div>
		</div>

		<!-- Error code table -->
		<div class="card">
			<div class="card-header">
				<h3 class="font-semibold text-ink">中继端点错误码一览</h3>
			</div>
			<div class="card-body !pt-0">
				<ResponsiveDataTable
					:show-pagination="false"
					:columns="errorColumns"
					:scroll-x="tableScrollX(errorColumns)"
					:data="relayErrorCodes"
					:row-key="(row:any)=>row.status"
					card-title-key="status"
					card-badge-key="type"
					:card-fields="[{ key: 'desc', full: true }, { key: 'example', full: true }]"
				/>
			</div>
		</div>
	</div>
</template>

<style scoped>
.docs-error-cards {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
	gap: 1rem;
}

.docs-error-block {
	position: relative;
}

.docs-error-copy {
	position: absolute;
	top: 0.5rem;
	right: 0.5rem;
	border-radius: 0.45rem;
	padding: 0.15rem 0.5rem;
	font-size: 0.6875rem;
	font-weight: 600;
	color: #94a3b8;
	transition: color 140ms ease;
}

.docs-error-copy:hover {
	color: #e2e8f0;
}

.docs-error-copy.is-copied {
	color: #34d399;
}
</style>
