<script setup lang="ts">
import { computed, h } from 'vue'
import type { DataTableColumns } from 'naive-ui'
import { NTag } from 'naive-ui'
import ResponsiveDataTable from '@/components/common/ResponsiveDataTable.vue'
import { tableScrollX } from '@/utils/renderUtils'
import { relayErrorCodes, relayErrorResponse, claudeErrorResponse, mgmtErrorResponse, type ErrorCodeRow } from './catalog/errorCodes'
import { useCopyKey } from './useCopyKey'
import { tr } from '@/i18n'

/** 错误码章节：三种错误响应格式 + 中继端点错误码一览 */
const { copiedKey, copy } = useCopyKey()

const errorColumns = computed<DataTableColumns<ErrorCodeRow>>(() => [
	{
		title: tr('docs.errors.colStatus'),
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
		title: tr('docs.errors.colDesc'),
		key: 'desc',
		width: 280,
		render: (row) => h('span', { class: 'text-sm text-ink-2' }, row.desc),
	},
	{
		title: tr('docs.errors.colExample'),
		key: 'example',
		width: 240,
		render: (row) => h('span', { class: 'text-xs text-ink-3 font-mono' }, row.example),
	},
])
</script>

<template>
	<div class="docs-stack">
		<p class="docs-intro">
			{{ $t('docs.errors.introPrefix') }}<code class="code">/v1/*</code>{{ $t('docs.errors.introJoiner') }}<code class="code">/v1beta/*</code>{{ $t('docs.errors.introRelayNote') }}
			<code class="code">/v1/messages</code>{{ $t('docs.errors.introClaudeNote') }}<code class="code">/api/*</code>{{ $t('docs.errors.introSuffix') }}
		</p>

		<!-- Error response format examples -->
		<div class="docs-error-cards">
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">{{ $t('docs.errors.relayFormatTitle') }}</h3>
					<p class="text-xs text-ink-3">{{ $t('docs.errors.relayFormatSub') }}</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ relayErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'relay-err' }"
						@click="copy(relayErrorResponse, 'relay-err')"
					>
						{{ copiedKey === 'relay-err' ? '✓' : $t('docs.common.copy') }}
					</button>
				</div>
			</div>
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">{{ $t('docs.errors.claudeFormatTitle') }}</h3>
					<p class="text-xs text-ink-3">{{ $t('docs.errors.claudeFormatSub') }}</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ claudeErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'claude-err' }"
						@click="copy(claudeErrorResponse, 'claude-err')"
					>
						{{ copiedKey === 'claude-err' ? '✓' : $t('docs.common.copy') }}
					</button>
				</div>
			</div>
			<div class="card">
				<div class="card-header">
					<h3 class="font-semibold text-ink">{{ $t('docs.errors.mgmtFormatTitle') }}</h3>
					<p class="text-xs text-ink-3">{{ $t('docs.errors.mgmtFormatSub') }}</p>
				</div>
				<div class="docs-error-block">
					<pre class="code-block !text-xs rounded-t-none"><code>{{ mgmtErrorResponse }}</code></pre>
					<button
						class="docs-error-copy"
						:class="{ 'is-copied': copiedKey === 'mgmt-err' }"
						@click="copy(mgmtErrorResponse, 'mgmt-err')"
					>
						{{ copiedKey === 'mgmt-err' ? '✓' : $t('docs.common.copy') }}
					</button>
				</div>
			</div>
		</div>

		<!-- Error code table -->
		<div class="card">
			<div class="card-header">
				<h3 class="font-semibold text-ink">{{ $t('docs.errors.relayCodesTitle') }}</h3>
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
