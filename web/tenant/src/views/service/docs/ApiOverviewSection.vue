<script setup lang="ts">
import { computed } from 'vue'
import Icon from '@/components/common/Icon.vue'
import type { Category } from './types'
import { methodTone } from './env'

/** API 参考总览：按分类平铺全部端点，点击进入详情 */
const props = defineProps<{
	/** 搜索过滤后的分类 */
	categories: Category[]
	/** 全量端点数 */
	endpointCount: number
	query: string
}>()

const emit = defineEmits<{
	'open-endpoint': [id: string]
	'clear-search': []
}>()

const filteredEndpointCount = computed(() =>
	props.categories.reduce((sum, cat) => sum + cat.endpoints.length, 0),
)
</script>

<template>
	<div class="docs-stack">
		<p v-if="!query.trim() || filteredEndpointCount > 0" class="docs-intro">
			<template v-if="query.trim()">
				{{ $t('docs.overview.matchedPrefix') }}<strong>{{ filteredEndpointCount }}</strong>{{ $t('docs.overview.matchedSuffix', { total: endpointCount }) }}
			</template>
			<template v-else>
				{{ $t('docs.overview.totalPrefix') }}<strong>{{ endpointCount }}</strong>{{ $t('docs.overview.totalSuffix') }}
			</template>
		</p>

		<section v-for="cat in categories" :key="cat.id" class="docs-cat-block">
			<div class="docs-cat-bar">
				<Icon :name="cat.icon" size="sm" class="docs-cat-icon" />
				<h3 class="docs-cat-title">{{ cat.label }}</h3>
				<span class="docs-cat-count">{{ cat.endpoints.length }}</span>
			</div>
			<div class="card docs-ep-list">
				<button
					v-for="ep in cat.endpoints"
					:key="ep.id"
					class="docs-ep-row"
					@click="emit('open-endpoint', ep.id)"
				>
					<span class="docs-method" :class="methodTone[ep.method]">{{ ep.method }}</span>
					<span class="docs-ep-main">
						<span class="docs-ep-title">{{ ep.title }}</span>
						<code class="docs-ep-path">{{ ep.path }}</code>
						<span class="docs-ep-desc">{{ ep.desc }}</span>
					</span>
					<Icon name="chevronRight" size="sm" class="docs-ep-arrow" />
				</button>
			</div>
		</section>

		<div v-if="categories.length === 0" class="docs-empty">
			<Icon name="search" size="lg" />
			<p>{{ $t('docs.overview.empty', { query }) }}</p>
			<button class="btn btn-secondary btn-sm" @click="emit('clear-search')">{{ $t('docs.overview.clearSearch') }}</button>
		</div>
	</div>
</template>

<style scoped>
/* 概览：分类 */
.docs-cat-block {
	display: flex;
	flex-direction: column;
	gap: 0.5rem;
}

.docs-cat-bar {
	display: flex;
	align-items: center;
	gap: 0.4rem;
}

.docs-cat-icon {
	color: var(--color-primary-600);
}

.docs-cat-title {
	font-size: 0.875rem;
	font-weight: 600;
	color: var(--color-ink);
}

.docs-cat-count {
	border-radius: 9999px;
	background: #eef2f7;
	padding: 0 0.4rem;
	font-size: 0.625rem;
	font-weight: 700;
	color: var(--color-ink-4);
}

.docs-ep-list {
	padding: 0.25rem;
	overflow: hidden;
}

.docs-ep-row {
	display: flex;
	width: 100%;
	align-items: flex-start;
	gap: 0.75rem;
	border-radius: 0.7rem;
	padding: 0.6rem 0.75rem;
	text-align: left;
	transition: background-color 140ms ease;
}

.docs-ep-row + .docs-ep-row {
	border-top: 1px solid #f4f7fb;
}

.docs-ep-row:hover {
	background: var(--color-surface-2);
}

.docs-ep-row:hover .docs-ep-arrow {
	color: var(--color-primary-600);
	transform: translateX(2px);
}

.docs-ep-main {
	display: flex;
	min-width: 0;
	flex: 1;
	flex-direction: column;
	gap: 0.15rem;
}

.docs-ep-title {
	font-size: 0.8125rem;
	font-weight: 600;
	color: var(--color-ink);
}

.docs-ep-path {
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.6875rem;
	color: var(--color-ink-4);
}

.docs-ep-desc {
	display: -webkit-box;
	-webkit-line-clamp: 2;
	-webkit-box-orient: vertical;
	overflow: hidden;
	font-size: 0.75rem;
	line-height: 1.55;
	color: var(--color-ink-3);
}

.docs-ep-arrow {
	margin-top: 0.15rem;
	flex-shrink: 0;
	color: #cbd5e1;
	transition: color 140ms ease, transform 140ms ease;
}
</style>
