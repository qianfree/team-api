<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import DocsRail from './docs/DocsRail.vue'
import DocsDrawer from './docs/DocsDrawer.vue'
import QuickStartSection from './docs/QuickStartSection.vue'
import ApiOverviewSection from './docs/ApiOverviewSection.vue'
import EndpointDetail from './docs/EndpointDetail.vue'
import CodeExamplesSection from './docs/CodeExamplesSection.vue'
import ErrorCodesSection from './docs/ErrorCodesSection.vue'
import { sections, categories } from './docs/catalog'
import { tr } from '@/i18n'
import type { Endpoint } from './docs/types'
import './docs/docs-shared.css'

/**
 * API 文档页组装壳：章节切换与导航状态在此，目录树 / 各章节内容 / 端点数据
 * 分别拆分在 ./docs/ 下的组件与数据文件中。
 */
const router = useRouter()
const activeSection = ref('quickstart')
// '' 表示 API 参考的「全部接口」总览，否则为当前查看的端点 id
const activeEndpoint = ref('')
// 左栏目录：搜索词、移动端抽屉、分类折叠状态
const railQuery = ref('')
const railOpen = ref(false)
const collapsedCats = ref<string[]>([])

// 顶部章节导航（api-reference 由接口树单独承接，不进普通章节按钮）
const navSections = sections.filter(s => s.id !== 'api-reference')

// 展平全部端点（带分类信息），供导航、翻页与计数使用
const allEndpoints = computed<(Endpoint & { categoryId: string })[]>(() =>
	categories.flatMap(cat => cat.endpoints.map(ep => ({ ...ep, categoryId: cat.id }))),
)

const endpointCount = computed(() => allEndpoints.value.length)

const activeEndpointDetail = computed(() =>
	allEndpoints.value.find(ep => ep.id === activeEndpoint.value) || null,
)

// 顶部面包屑当前章节名（api-reference 详情页的末级由 activeEndpointDetail 提供）
const currentSectionLabel = computed(
	() => sections.find(s => s.id === activeSection.value)?.label || tr('docs.page.fallback'),
)

// 搜索过滤：命中端点标题、路径或分类名时保留整组
const filteredCategories = computed(() => {
	const q = railQuery.value.trim().toLowerCase()
	if (!q) return categories
	return categories
		.map(cat => {
			const hitCat = cat.label.toLowerCase().includes(q)
			const endpoints = hitCat
				? cat.endpoints
				: cat.endpoints.filter(ep =>
					ep.title.toLowerCase().includes(q)
					|| ep.path.toLowerCase().includes(q)
					|| ep.method.toLowerCase().includes(q),
				)
			return { ...cat, endpoints }
		})
		.filter(cat => cat.endpoints.length > 0)
})

const activeIndex = computed(() =>
	allEndpoints.value.findIndex(ep => ep.id === activeEndpoint.value),
)

const prevEndpoint = computed(() =>
	activeIndex.value > 0 ? allEndpoints.value[activeIndex.value - 1] : null,
)

const nextEndpoint = computed(() =>
	activeIndex.value >= 0 && activeIndex.value < allEndpoints.value.length - 1
		? allEndpoints.value[activeIndex.value + 1]
		: null,
)

// 目录默认全部折叠：几十个端点平铺会把左栏撑成一条长列表，找接口反而更慢。
// collapsedCats 存的是「已折叠」的 id，空数组等于全展开，所以这里要显式填满。
collapsedCats.value = categories.map(cat => cat.id)

function scrollToTop() {
	// 实际滚动容器是 Layout 的 #main-content（overflow: auto），window 并不滚动；
	// 两处都归零以兼容将来布局变化。
	const scroller = document.getElementById('main-content')
	if (scroller) scroller.scrollTo({ top: 0, behavior: 'auto' })
	window.scrollTo({ top: 0, behavior: 'auto' })
}

function openSection(id: string) {
	activeSection.value = id
	if (id !== 'api-reference') activeEndpoint.value = ''
	railOpen.value = false
	scrollToTop()
}

function openOverview() {
	activeSection.value = 'api-reference'
	activeEndpoint.value = ''
	railOpen.value = false
	scrollToTop()
}

function openEndpoint(id: string) {
	activeSection.value = 'api-reference'
	activeEndpoint.value = id
	// 目录默认全折叠，进入某个端点时把它所在的分类展开，否则高亮项藏在收起的组里
	const categoryId = allEndpoints.value.find(ep => ep.id === id)?.categoryId
	if (categoryId && collapsedCats.value.includes(categoryId)) {
		collapsedCats.value = collapsedCats.value.filter(c => c !== categoryId)
	}
	railOpen.value = false
	scrollToTop()
}

function toggleCategory(id: string) {
	const idx = collapsedCats.value.indexOf(id)
	if (idx === -1) collapsedCats.value.push(id)
	else collapsedCats.value.splice(idx, 1)
}

function goToPlayground() {
	router.push('/tenant/playground')
}
</script>

<template>
	<div class="docs-shell">
		<!-- ==================== 左侧目录（桌面） ==================== -->
		<DocsRail
			:sections="navSections"
			:categories="filteredCategories"
			:endpoint-count="endpointCount"
			:active-section="activeSection"
			:active-endpoint="activeEndpoint"
			:collapsed-ids="collapsedCats"
			:query="railQuery"
			@update:query="railQuery = $event"
			@open-section="openSection"
			@open-overview="openOverview"
			@open-endpoint="openEndpoint"
			@toggle-category="toggleCategory"
		/>

		<!-- ==================== 移动端目录抽屉 ==================== -->
		<DocsDrawer
			v-model:open="railOpen"
			:sections="navSections"
			:categories="filteredCategories"
			:endpoint-count="endpointCount"
			:active-section="activeSection"
			:active-endpoint="activeEndpoint"
			:collapsed-ids="collapsedCats"
			:query="railQuery"
			@update:query="railQuery = $event"
			@open-section="openSection"
			@open-overview="openOverview"
			@open-endpoint="openEndpoint"
			@toggle-category="toggleCategory"
		/>

		<!-- ==================== 主内容 ==================== -->
		<div class="docs-main">
			<h1 class="sr-only">{{ $t('docs.page.title') }}</h1>

			<!-- 顶部工具条：面包屑 + 操作。标题已在全局顶栏出现，这里不再重复大标题 -->
			<div class="docs-topbar">
				<nav class="docs-crumb" :aria-label="$t('docs.page.here')">
					<button type="button" class="docs-crumb-link" @click="openSection('quickstart')">{{ $t('docs.page.title') }}</button>
					<span class="docs-crumb-sep" aria-hidden="true">/</span>
					<span class="docs-crumb-item">{{ currentSectionLabel }}</span>
					<template v-if="activeEndpointDetail">
						<span class="docs-crumb-sep" aria-hidden="true">/</span>
						<span class="docs-crumb-item docs-crumb-current">{{ activeEndpointDetail.title }}</span>
					</template>
				</nav>
				<div class="docs-topbar-actions">
					<button class="docs-mobile-toc btn btn-secondary btn-sm" @click="railOpen = true">
						<Icon name="menu" size="sm" />
						{{ $t('docs.page.toc') }}
					</button>
					<button class="btn btn-primary btn-sm" @click="goToPlayground">
						<Icon name="play" size="sm" />
						{{ $t('docs.page.testOnline') }}
					</button>
				</div>
			</div>

			<!-- ==================== Quick Start ==================== -->
			<QuickStartSection v-if="activeSection === 'quickstart'" @open-overview="openOverview" />

			<!-- ==================== API Reference ==================== -->
			<template v-if="activeSection === 'api-reference'">
				<ApiOverviewSection
					v-if="!activeEndpointDetail"
					:categories="filteredCategories"
					:endpoint-count="endpointCount"
					:query="railQuery"
					@open-endpoint="openEndpoint"
					@clear-search="railQuery = ''"
				/>
				<EndpointDetail
					v-else
					:key="activeEndpointDetail.id"
					:endpoint="activeEndpointDetail"
					:prev="prevEndpoint"
					:next="nextEndpoint"
					@back="openOverview"
					@open-endpoint="openEndpoint"
				/>
			</template>

			<!-- ==================== Code Examples ==================== -->
			<CodeExamplesSection v-if="activeSection === 'code-examples'" />

			<!-- ==================== Error Codes ==================== -->
			<ErrorCodesSection v-if="activeSection === 'error-codes'" />
		</div>
	</div>
</template>

<style scoped>
/* ============================================================
   API 文档页布局：左侧目录 + 右侧内容
   ============================================================ */
.docs-shell {
	display: flex;
	/* 不能设 align-items: flex-start：目录列需要拉伸到与正文等高，内部 sticky 才能在整页滚动时持续吸附 */
	align-items: stretch;
	gap: 1.5rem;
}

/* 移动端目录按钮：≥1280px 时左栏常驻，按钮隐藏 */
.docs-mobile-toc {
	display: inline-flex;
}

@media (min-width: 1280px) {
	.docs-mobile-toc {
		display: none;
	}
}

/* ---------- 主内容 ---------- */
.docs-main {
	flex: 1;
	min-width: 0;
}

/* 顶部工具条：面包屑 + 操作，随内容滚动（左栏已提供吸顶导航，这里不需要再吸一层） */
.docs-topbar {
	margin-bottom: 1rem;
	padding-bottom: 0.75rem;
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 1rem;
	border-bottom: 1px solid rgba(226, 232, 240, 0.9);
}

.docs-crumb {
	display: flex;
	align-items: center;
	gap: 0.4rem;
	min-width: 0;
	font-size: 0.8125rem;
	line-height: 1.4;
}

.docs-crumb-link {
	flex-shrink: 0;
	font-weight: 500;
	color: var(--color-ink-3);
	transition: color 160ms ease;
}

.docs-crumb-link:hover {
	color: var(--color-primary-600);
}

.docs-crumb-sep {
	flex-shrink: 0;
	color: #cbd5e1;
}

.docs-crumb-item {
	font-weight: 600;
	color: var(--color-ink-2);
	white-space: nowrap;
}

.docs-crumb-current {
	overflow: hidden;
	text-overflow: ellipsis;
	font-weight: 700;
	color: var(--color-ink);
}

.docs-topbar-actions {
	display: flex;
	align-items: center;
	gap: 0.5rem;
	flex-shrink: 0;
}
</style>
