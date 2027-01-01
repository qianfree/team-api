<script setup lang="ts">
import Icon from '@/components/common/Icon.vue'
import type { Category, DocSection } from './types'
import { apiBaseUrl, methodTone } from './env'
import { useCopyKey } from './useCopyKey'

/**
 * 文档目录树：Base URL、搜索框、章节与「API 参考」分类树。
 * 桌面左栏（DocsRail）与移动端抽屉（DocsDrawer）共用一套结构。
 */
const props = withDefaults(defineProps<{
	/** 顶层章节（不含 api-reference，它单独渲染成接口树） */
	sections: DocSection[]
	/** 搜索过滤后的分类 */
	categories: Category[]
	/** 全量端点数（徽标） */
	endpointCount: number
	activeSection: string
	/** 当前查看的端点 id，'' 表示总览 */
	activeEndpoint: string
	/** 已折叠的分类 id 列表 */
	collapsedIds: string[]
	query: string
	/** 是否展示 Base URL 块 */
	showBaseUrl?: boolean
	/** 抽屉场景：容器自带内边距，搜索框不再叠一层外边距 */
	flushSearch?: boolean
}>(), {
	showBaseUrl: false,
	flushSearch: false,
})

const emit = defineEmits<{
	'update:query': [value: string]
	'open-section': [id: string]
	'open-overview': []
	'open-endpoint': [id: string]
	'toggle-category': [id: string]
}>()

const { copiedKey, copy } = useCopyKey()

// 搜索状态下分组强制展开，避免命中结果被折叠隐藏
function isCatOpen(id: string) {
	return props.query.trim() !== '' || !props.collapsedIds.includes(id)
}
</script>

<template>
	<!-- Base URL -->
	<div v-if="showBaseUrl" class="docs-nav-base">
		<span class="docs-nav-base-label">Base URL</span>
		<button class="docs-nav-base-value" :title="apiBaseUrl" @click="copy(apiBaseUrl, 'base')">
			<code>{{ apiBaseUrl }}</code>
			<Icon :name="copiedKey === 'base' ? 'check' : 'copy'" size="xs" />
		</button>
	</div>

	<!-- 搜索 -->
	<div class="docs-nav-search" :class="{ 'docs-nav-search-flush': flushSearch }">
		<Icon name="search" size="sm" class="docs-nav-search-icon" />
		<input
			:value="query"
			type="search"
			class="docs-nav-input"
			:placeholder="$t('docs.nav.searchPlaceholder')"
			:aria-label="$t('docs.nav.searchAria')"
			@input="emit('update:query', ($event.target as HTMLInputElement).value)"
		>
		<button
			v-if="query"
			class="docs-nav-clear"
			:aria-label="$t('docs.nav.clearSearchAria')"
			@click="emit('update:query', '')"
		>
			<Icon name="x" size="xs" />
		</button>
	</div>

	<!-- 目录树 -->
	<nav class="docs-nav-scroll" :aria-label="$t('docs.nav.navAria')">
		<p class="docs-nav-label">{{ $t('docs.nav.label') }}</p>
		<button
			v-for="section in sections"
			:key="section.id"
			class="docs-nav-item"
			:class="activeSection === section.id ? 'docs-nav-item-active' : ''"
			:aria-current="activeSection === section.id ? 'page' : undefined"
			@click="emit('open-section', section.id)"
		>
			<Icon :name="section.icon" size="sm" class="docs-nav-item-icon" />
			<span class="truncate">{{ section.label }}</span>
		</button>

		<div class="docs-nav-group">
			<button
				class="docs-nav-item docs-nav-item-strong"
				:class="activeSection === 'api-reference' && !activeEndpoint ? 'docs-nav-item-active' : ''"
				@click="emit('open-overview')"
			>
				<Icon name="bookOpen" size="sm" class="docs-nav-item-icon" />
				<span class="truncate">{{ $t('docs.nav.apiReference') }}</span>
				<span class="docs-nav-count">{{ endpointCount }}</span>
			</button>

			<div v-for="cat in categories" :key="cat.id" class="docs-nav-cat">
				<button
					class="docs-nav-cat-head"
					:aria-expanded="isCatOpen(cat.id)"
					@click="emit('toggle-category', cat.id)"
				>
					<Icon
						name="chevronDown"
						size="xs"
						class="docs-nav-caret"
						:class="{ 'docs-nav-caret-closed': !isCatOpen(cat.id) }"
					/>
					<span class="truncate">{{ cat.label }}</span>
					<span class="docs-nav-count">{{ cat.endpoints.length }}</span>
				</button>
				<div v-show="isCatOpen(cat.id)" class="docs-nav-eps">
					<button
						v-for="ep in cat.endpoints"
						:key="ep.id"
						class="docs-nav-ep"
						:class="activeEndpoint === ep.id ? 'docs-nav-ep-active' : ''"
						:aria-current="activeEndpoint === ep.id ? 'true' : undefined"
						:title="ep.path"
						@click="emit('open-endpoint', ep.id)"
					>
						<span class="docs-nav-method" :class="methodTone[ep.method]">{{ ep.method }}</span>
						<span class="docs-nav-ep-title">{{ cat.pathAsLabel ? ep.path : ep.title }}</span>
					</button>
				</div>
			</div>

			<p v-if="categories.length === 0" class="docs-nav-empty">
				{{ $t('docs.nav.noMatch') }}
			</p>
		</div>
	</nav>
</template>

<style scoped>
/* ---------- Base URL ---------- */
.docs-nav-base {
	flex-shrink: 0;
	border-bottom: 1px solid var(--color-line-soft);
	padding: 0.65rem 0.75rem 0.6rem;
}

.docs-nav-base-label {
	display: block;
	margin-bottom: 0.25rem;
	font-size: 0.625rem;
	font-weight: 700;
	letter-spacing: 0.08em;
	text-transform: uppercase;
	color: var(--color-ink-4);
}

.docs-nav-base-value {
	display: flex;
	width: 100%;
	align-items: center;
	gap: 0.35rem;
	border: 1px solid var(--color-line-soft);
	border-radius: 0.55rem;
	background: var(--color-surface-2);
	padding: 0.3rem 0.45rem;
	color: var(--color-ink-2);
	transition: background-color 140ms ease, border-color 140ms ease, color 140ms ease;
}

.docs-nav-base-value:hover {
	border-color: var(--color-primary-400);
	background: var(--color-surface-3);
	color: var(--color-ink);
}

.docs-nav-base-value code {
	flex: 1;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.6875rem;
	text-align: left;
}

/* ---------- 搜索 ---------- */
.docs-nav-search {
	position: relative;
	display: flex;
	flex-shrink: 0;
	align-items: center;
	gap: 0.4rem;
	margin: 0.75rem 0.75rem 0.25rem;
	padding: 0 0.6rem;
	height: 2.25rem;
	border: 1px solid var(--color-line);
	border-radius: 0.7rem;
	background: var(--color-surface-2);
	color: var(--color-ink-4);
	transition: border-color 160ms ease, background-color 160ms ease;
}

.docs-nav-search:focus-within {
	border-color: var(--color-primary-400);
	background: var(--color-surface);
	box-shadow: 0 0 0 3px rgba(20, 184, 166, 0.12);
}

/* 抽屉容器自带内边距时去掉自身外边距 */
.docs-nav-search-flush {
	margin: 0 0 0.75rem;
}

.docs-nav-search-icon {
	flex-shrink: 0;
	color: var(--color-ink-4);
}

.docs-nav-input {
	width: 100%;
	min-width: 0;
	background: transparent;
	font-size: 0.8125rem;
	color: var(--color-ink-2);
	outline: none;
}

.docs-nav-input::placeholder {
	color: #a8b3c4;
}

.docs-nav-input::-webkit-search-cancel-button {
	display: none;
}

.docs-nav-clear {
	display: inline-flex;
	height: 1.25rem;
	width: 1.25rem;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	border-radius: 9999px;
	color: var(--color-ink-4);
}

.docs-nav-clear:hover {
	background: #e2e8f0;
	color: var(--color-ink-2);
}

/* ---------- 目录树 ---------- */
.docs-nav-scroll {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	padding: 0.5rem 0.6rem 0.75rem;
	overscroll-behavior: contain;
}

.docs-nav-scroll::-webkit-scrollbar {
	width: 6px;
}

.docs-nav-scroll::-webkit-scrollbar-thumb {
	border-radius: 9999px;
	background: #dbe3ee;
}

.docs-nav-label {
	margin: 0.35rem 0.5rem 0.35rem;
	font-size: 0.6875rem;
	font-weight: 700;
	letter-spacing: 0.08em;
	text-transform: uppercase;
	color: var(--color-ink-4);
}

.docs-nav-item {
	display: flex;
	width: 100%;
	align-items: center;
	gap: 0.5rem;
	border-radius: 0.6rem;
	padding: 0.4rem 0.5rem;
	font-size: 0.8125rem;
	font-weight: 500;
	color: var(--color-ink-3);
	text-align: left;
	transition: background-color 140ms ease, color 140ms ease;
}

.docs-nav-item:hover {
	background: var(--color-surface-3);
	color: var(--color-ink);
}

.docs-nav-item-icon {
	flex-shrink: 0;
	color: var(--color-ink-4);
}

.docs-nav-item-active {
	background: var(--color-primary-50);
	color: var(--color-primary-700);
	font-weight: 600;
}

.docs-nav-item-active .docs-nav-item-icon {
	color: var(--color-primary-600);
}

.docs-nav-item-strong {
	margin-top: 0.15rem;
	color: var(--color-ink-2);
	font-weight: 600;
}

.docs-nav-count {
	margin-left: auto;
	border-radius: 9999px;
	background: var(--color-surface-3);
	padding: 0 0.35rem;
	font-size: 0.625rem;
	font-weight: 700;
	color: var(--color-ink-4);
}

.docs-nav-item-active .docs-nav-count {
	background: var(--color-surface);
	color: var(--color-primary-600);
}

.docs-nav-group {
	margin-top: 0.5rem;
	border-top: 1px solid #eef2f7;
	padding-top: 0.5rem;
}

.docs-nav-cat {
	margin-top: 0.15rem;
}

.docs-nav-cat-head {
	display: flex;
	width: 100%;
	align-items: center;
	gap: 0.35rem;
	border-radius: 0.5rem;
	padding: 0.35rem 0.5rem 0.35rem 0.75rem;
	font-size: 0.75rem;
	font-weight: 600;
	color: var(--color-ink-2);
	text-align: left;
}

.docs-nav-cat-head:hover {
	background: var(--color-surface-2);
	color: var(--color-ink);
}

.docs-nav-caret {
	flex-shrink: 0;
	color: #b6c2d2;
	transition: transform 180ms ease;
}

.docs-nav-caret-closed {
	transform: rotate(-90deg);
}

.docs-nav-eps {
	margin-left: 0.75rem;
	border-left: 1px solid #eef2f7;
	padding-left: 0.35rem;
}

.docs-nav-ep {
	display: flex;
	width: 100%;
	align-items: baseline;
	gap: 0.4rem;
	border-radius: 0.5rem;
	padding: 0.3rem 0.45rem;
	font-size: 0.78125rem;
	color: var(--color-ink-3);
	text-align: left;
	transition: background-color 140ms ease, color 140ms ease;
}

.docs-nav-ep:hover {
	background: var(--color-surface-3);
	color: var(--color-ink);
}

.docs-nav-ep-active {
	background: var(--color-primary-50);
	color: var(--color-primary-700);
	font-weight: 600;
}

/* 请求方式 tag：固定宽度 + 居中，不同长短（GET/POST/DELETE）下标题起始列对齐 */
.docs-nav-method {
	display: inline-flex;
	width: 3rem;
	flex-shrink: 0;
	justify-content: center;
	border-radius: 0.3rem;
	padding: 0.12rem 0;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.5625rem;
	font-weight: 800;
	letter-spacing: 0.02em;
}

/* tag 底色跟随方法语义色（配色与总览页 .docs-method 一致，文字色由全局 .method-* 提供） */
.method-post.docs-nav-method { background: #ecfdf5; }
.method-get.docs-nav-method { background: #eff6ff; }
.method-put.docs-nav-method { background: #fffbeb; }
.method-delete.docs-nav-method { background: #fef2f2; }

.docs-nav-ep-title {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.docs-nav-empty {
	padding: 0.75rem 0.6rem;
	font-size: 0.75rem;
	color: var(--color-ink-4);
}
</style>
