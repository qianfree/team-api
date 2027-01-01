<script setup lang="ts">
import { ref, onMounted, computed } from 'vue'
import { NInput } from 'naive-ui'
import Icon from '@/components/common/Icon.vue'
import BasePagination from '@/components/common/BasePagination.vue'
import MarkdownRenderer from '@/components/common/MarkdownRenderer.vue'
import request from '@/utils/request'

interface Category {
	id: number
	parent_id: number
	name: string
	slug: string
	description: string
	icon: string
	article_count: number
	children: Category[]
}

interface Article {
	id: number
	category_id: number
	title: string
	slug: string
	summary: string
	view_count: number
	published_at: string
}

interface ArticleDetail {
	id: number
	title: string
	slug: string
	content: string
	summary: string
	view_count: number
	keywords: string[]
	published_at: string
}

const categories = ref<Category[]>([])
const articles = ref<Article[]>([])
const loading = ref(false)
const articlesLoading = ref(false)
const articleLoading = ref(false)

const activeCategorySlug = ref<string | null>(null)
const activeArticleSlug = ref<string | null>(null)
const articleDetail = ref<ArticleDetail | null>(null)

const searchQuery = ref('')
const isSearchMode = ref(false)
const listPage = ref(1)
const listTotal = ref(0)
const pageSize = ref(20)

const categoryColors = [
	{ bg: 'bg-primary-50', text: 'text-primary-600', dot: 'bg-primary-500' },
	{ bg: 'bg-blue-50', text: 'text-blue-600', dot: 'bg-blue-500' },
	{ bg: 'bg-purple-50', text: 'text-purple-600', dot: 'bg-purple-500' },
	{ bg: 'bg-amber-50', text: 'text-amber-600', dot: 'bg-amber-500' },
	{ bg: 'bg-emerald-50', text: 'text-emerald-600', dot: 'bg-emerald-500' },
	{ bg: 'bg-rose-50', text: 'text-rose-600', dot: 'bg-rose-500' },
	{ bg: 'bg-cyan-50', text: 'text-cyan-600', dot: 'bg-cyan-500' },
	{ bg: 'bg-indigo-50', text: 'text-indigo-600', dot: 'bg-indigo-500' },
]

const categoryIconList = ['bookOpen', 'document', 'cog', 'shield', 'key', 'creditCard', 'bell', 'chat', 'bolt', 'building']

function catColor(idx: number) {
	return categoryColors[idx % categoryColors.length]
}

function catIcon(idx: number): string {
	return categoryIconList[idx % categoryIconList.length]
}

// 解析分类图标：配置的图标名不在支持列表时（历史数据/手工录入），回退到按索引的默认图标
function resolveIcon(name: string | undefined, idx: number): string {
	if (name && categoryIconList.includes(name)) return name
	return catIcon(idx)
}

const categoryIndexMap = computed(() => {
	const map = new Map<string, number>()
	categories.value.forEach((cat, idx) => {
		map.set(cat.slug, idx)
		cat.children?.forEach(child => map.set(child.slug, idx))
	})
	return map
})

const flattenedCategories = computed(() => {
	const result: Category[] = []
	function walk(items: Category[]) {
		for (const item of items) {
			result.push(item)
			if (item.children?.length) walk(item.children)
		}
	}
	walk(categories.value)
	return result
})

const activeCategoryName = computed(() => {
	if (!activeCategorySlug.value) return ''
	const cat = flattenedCategories.value.find(c => c.slug === activeCategorySlug.value)
	return cat?.name || ''
})

const activeColorIndex = computed(() => {
	if (!activeCategorySlug.value) return 0
	return categoryIndexMap.value.get(activeCategorySlug.value) ?? 0
})

const isLanding = computed(() =>
	!activeCategorySlug.value && !isSearchMode.value && !articleDetail.value && !articlesLoading.value
)

async function fetchCategories() {
	loading.value = true
	try {
		const res: any = await request.get('/tenant/help/categories')
		const raw = res.data?.data
		categories.value = Array.isArray(raw) ? raw : (raw?.list || [])
	} catch {
		categories.value = []
	} finally {
		loading.value = false
	}
}

async function loadList() {
	articlesLoading.value = true
	articleDetail.value = null
	try {
		let raw: any = null
		if (isSearchMode.value) {
			const res: any = await request.get('/tenant/help/search', {
				params: { q: searchQuery.value.trim(), page: listPage.value, page_size: pageSize.value },
			})
			raw = res.data?.data
		} else if (activeCategorySlug.value) {
			const res: any = await request.get(`/tenant/help/categories/${encodeURIComponent(activeCategorySlug.value)}/articles`, {
				params: { page: listPage.value, page_size: pageSize.value },
			})
			raw = res.data?.data
		}
		articles.value = Array.isArray(raw) ? raw : (raw?.data || raw?.list || [])
		// 分类列表若未返回 total，按当前条数兜底（不足一页时不展示翻页）
		listTotal.value = raw?.total ?? (isSearchMode.value ? 0 : articles.value.length)
	} catch {
		articles.value = []
		listTotal.value = 0
	} finally {
		articlesLoading.value = false
	}
}

async function fetchArticles(slug: string) {
	activeCategorySlug.value = slug
	activeArticleSlug.value = null
	isSearchMode.value = false
	listPage.value = 1
	await loadList()
}

async function fetchArticleDetail(slug: string) {
	articleLoading.value = true
	activeArticleSlug.value = slug
	try {
		const res: any = await request.get(`/tenant/help/articles/${encodeURIComponent(slug)}`)
		articleDetail.value = res.data?.data || null
	} catch {
		articleDetail.value = null
	} finally {
		articleLoading.value = false
	}
}

async function handleSearch() {
	const q = searchQuery.value.trim()
	if (!q) return
	isSearchMode.value = true
	activeCategorySlug.value = null
	activeArticleSlug.value = null
	listPage.value = 1
	await loadList()
}

// 翻页 / 切换每页条数时重新加载（listPage 已由分页组件 v-model 更新）
function handleListPageChange() {
	loadList()
}

function goBackToList() {
	activeArticleSlug.value = null
	articleDetail.value = null
}

function goBackToLanding() {
	activeCategorySlug.value = null
	activeArticleSlug.value = null
	articleDetail.value = null
	articles.value = []
	isSearchMode.value = false
}

// 清空搜索词并退出搜索模式，回到分类落地页（否则清空输入框后仍停留在旧搜索结果）
function clearSearch() {
	searchQuery.value = ''
	if (isSearchMode.value) goBackToLanding()
}

onMounted(fetchCategories)
</script>

<template>
	<div class="space-y-6">
		<!-- Page Header -->
		<div class="flex items-center justify-between gap-4">
			<div>
				<h1 class="page-title">{{ $t('help.header.title') }}</h1>
				<p class="page-description">{{ $t('help.header.description') }}</p>
			</div>
			<div class="flex-shrink-0">
				<n-input
					v-model:value="searchQuery"
					class="w-44 sm:w-52 lg:w-64"
					:placeholder="$t('help.header.searchPlaceholder')"
					@keydown.enter="handleSearch"
				>
					<template #prefix><Icon name="search" size="sm" class="text-ink-3" /></template>
					<template #suffix>
						<button
							v-if="searchQuery"
							class="text-ink-3 hover:text-ink-2 transition-colors"
							:aria-label="$t('help.header.clearSearchAria')"
							@click="clearSearch"
						>
							<Icon name="x" size="xs" />
						</button>
					</template>
				</n-input>
			</div>
		</div>

		<!-- Mobile: horizontal category pills（顶级 + 子分类平铺，子分类用描边样式区分层级） -->
		<div v-if="categories.length" class="lg:hidden flex gap-2 overflow-x-auto scrollbar-hide -mx-1 px-1">
			<button
				:class="[
					'flex-shrink-0 px-3 py-1.5 rounded-full text-xs font-medium transition-colors',
					!activeCategorySlug && !isSearchMode
						? 'bg-primary-500 text-white'
						: 'bg-surface-3 text-ink-2 hover:bg-surface-3'
				]"
				@click="goBackToLanding"
			>
				{{ $t('help.categories.all') }}
			</button>
			<template v-for="(cat, idx) in categories" :key="cat.id">
				<button
					:class="[
						'flex-shrink-0 px-3 py-1.5 rounded-full text-xs font-medium transition-colors flex items-center gap-1.5',
						activeCategorySlug === cat.slug && !isSearchMode
							? 'bg-primary-500 text-white'
							: 'bg-surface-3 text-ink-2 hover:bg-surface-3'
					]"
					@click="fetchArticles(cat.slug)"
				>
					<span class="w-1.5 h-1.5 rounded-full" :class="catColor(idx).dot" />
					{{ cat.name }}
				</button>
				<button
					v-for="child in cat.children || []"
					:key="child.id"
					:class="[
						'flex-shrink-0 px-2.5 py-1.5 rounded-full text-xs transition-colors flex items-center gap-1 border',
						activeCategorySlug === child.slug && !isSearchMode
							? 'bg-primary-500 text-white border-primary-500'
							: 'bg-surface border-line text-ink-3 hover:border-primary-300 hover:text-primary-600'
					]"
					@click="fetchArticles(child.slug)"
				>
					<span
						class="w-1 h-1 rounded-full"
						:class="activeCategorySlug === child.slug && !isSearchMode ? 'bg-white/80' : 'bg-gray-300'"
					/>
					{{ child.name }}
				</button>
			</template>
		</div>

		<!-- Main Layout -->
		<div class="grid grid-cols-1 lg:grid-cols-4 gap-6">
			<!-- Desktop Sidebar -->
			<div class="hidden lg:block lg:col-span-1">
				<div class="card sticky top-6">
					<div class="px-4 py-3 border-b border-line-soft">
						<h3 class="text-sm font-semibold text-ink-2">{{ $t('help.categories.title') }}</h3>
					</div>
					<nav class="p-2 space-y-0.5">
						<button
							:class="[
								'w-full text-left px-3 py-2 rounded-lg text-sm transition-colors flex items-center gap-2',
								!activeCategorySlug && !isSearchMode
									? 'bg-primary-50 text-primary-700 font-medium'
									: 'text-ink-2 hover:bg-surface-2'
							]"
							@click="goBackToLanding"
						>
							<Icon name="grid" size="sm" />
							<span>{{ $t('help.categories.all') }}</span>
						</button>

						<template v-for="(cat, idx) in categories" :key="cat.id">
							<button
								:class="[
									'w-full text-left px-3 py-2 rounded-lg text-sm transition-colors flex items-center gap-2.5',
									activeCategorySlug === cat.slug && !isSearchMode
										? 'bg-surface-2 font-medium text-ink'
										: 'text-ink-2 hover:bg-surface-2'
								]"
								@click="fetchArticles(cat.slug)"
							>
								<span class="w-2 h-2 rounded-full flex-shrink-0" :class="catColor(idx).dot" />
								<span class="flex-1 truncate">{{ cat.name }}</span>
								<span class="text-xs text-ink-3 tabular-nums">{{ cat.article_count }}</span>
							</button>
							<div v-if="cat.children?.length" class="ml-4 pl-3 border-l border-line-soft space-y-0.5 py-0.5">
								<button
									v-for="child in cat.children"
									:key="child.id"
									:class="[
										'w-full text-left px-3 py-1.5 rounded-lg text-xs transition-colors flex items-center justify-between',
										activeCategorySlug === child.slug && !isSearchMode
											? 'bg-surface-2 font-medium text-ink'
											: 'text-ink-3 hover:bg-surface-2'
									]"
									@click="fetchArticles(child.slug)"
								>
									<span class="truncate">{{ child.name }}</span>
									<span class="text-xs text-ink-3 tabular-nums ml-2">{{ child.article_count }}</span>
								</button>
							</div>
						</template>
					</nav>
					<div v-if="!categories.length && !loading" class="px-4 py-6 text-center">
						<p class="text-xs text-ink-3">{{ $t('help.categories.empty') }}</p>
					</div>
				</div>
			</div>

			<!-- Content Area -->
			<div class="lg:col-span-3">
				<!-- Loading -->
				<div v-if="articlesLoading || articleLoading" class="card p-12 text-center">
					<div class="spinner mx-auto mb-3" />
					<p class="text-sm text-ink-3">{{ $t('layout.common.loading') }}</p>
				</div>

				<!-- Article Detail View -->
				<template v-else-if="articleDetail">
					<div class="card">
						<div class="px-6 py-3 border-b border-line-soft flex items-center gap-2 text-sm">
							<button
								class="text-primary-600 hover:text-primary-700 transition-colors flex items-center gap-1"
								@click="goBackToList"
							>
								<Icon name="arrowLeft" size="xs" />
								{{ isSearchMode ? $t('help.list.searchResults') : activeCategoryName }}
							</button>
							<Icon name="chevronRight" size="xs" class="text-ink-weak" />
							<span class="text-ink-3 truncate">{{ articleDetail.title }}</span>
						</div>
						<div class="px-6 py-6">
							<h1 class="text-xl font-bold text-ink mb-3">{{ articleDetail.title }}</h1>
							<div class="flex items-center gap-4 text-xs text-ink-3 mb-6 pb-6 border-b border-line-soft">
								<span class="flex items-center gap-1">
									<Icon name="eye" size="xs" />
									{{ $t('help.list.viewCount', { n: articleDetail.view_count }) }}
								</span>
								<span v-if="articleDetail.published_at" class="flex items-center gap-1">
									<Icon name="calendar" size="xs" />
									{{ articleDetail.published_at }}
								</span>
							</div>
							<div v-if="articleDetail.keywords?.length" class="flex flex-wrap gap-1.5 mb-6">
								<span v-for="kw in articleDetail.keywords" :key="kw" class="badge badge-gray">
									{{ kw }}
								</span>
							</div>
							<MarkdownRenderer :content="articleDetail.content" />
						</div>
					</div>
				</template>

				<!-- Landing: Category Cards -->
				<template v-else-if="isLanding">
					<!-- 分类加载中先显示骨架，避免闪现"暂无帮助文档"空态 -->
					<div v-if="loading" class="card p-12 text-center">
						<div class="spinner mx-auto mb-3" />
						<p class="text-sm text-ink-3">{{ $t('layout.common.loading') }}</p>
					</div>
					<div v-else-if="categories.length > 0" class="grid grid-cols-1 sm:grid-cols-2 gap-4">
						<div
							v-for="(cat, idx) in categories"
							:key="cat.id"
							class="card card-hover cursor-pointer group p-5 flex items-start gap-4"
							@click="fetchArticles(cat.slug)"
						>
							<div
								class="h-10 w-10 rounded-xl flex items-center justify-center flex-shrink-0"
								:class="catColor(idx).bg"
							>
								<Icon :name="resolveIcon(cat.icon, idx)" size="md" :class="catColor(idx).text" />
							</div>
							<div class="flex-1 min-w-0">
								<h3 class="text-sm font-semibold text-ink group-hover:text-primary-600 transition-colors">
									{{ cat.name }}
								</h3>
								<p v-if="cat.description" class="text-xs text-ink-3 mt-1 line-clamp-2">{{ cat.description }}</p>
								<div class="flex items-center gap-1 mt-2 text-xs text-ink-3">
									<Icon name="document" size="xs" />
									{{ $t('help.list.articleCount', { n: cat.article_count }) }}
								</div>
								<!-- 子分类入口（桌面端落地卡片此前也只有顶级可点） -->
								<div v-if="cat.children?.length" class="flex flex-wrap gap-1.5 mt-2.5">
									<button
										v-for="child in cat.children"
										:key="child.id"
										class="px-2 py-0.5 rounded-full text-xs text-ink-3 bg-surface-2 border border-line hover:border-primary-300 hover:text-primary-600 transition-colors"
										@click.stop="fetchArticles(child.slug)"
									>
										{{ child.name }} · {{ child.article_count }}
									</button>
								</div>
							</div>
						</div>
					</div>
					<div v-else class="card p-12 text-center">
						<Icon name="bookOpen" size="xl" class="mx-auto mb-4 text-ink-weak" />
						<p class="text-ink-3">{{ $t('help.list.noDocs') }}</p>
					</div>
				</template>

				<!-- Article List View -->
				<template v-else-if="articles.length > 0">
					<div v-if="isSearchMode" class="flex items-center gap-2 text-sm text-ink-3 mb-4">
						<Icon name="search" size="sm" class="text-ink-3" />
						{{ $t('help.list.foundPrefix', { query: searchQuery }) }} <span class="font-medium text-ink-2">{{ listTotal }}</span> {{ $t('help.list.foundSuffix') }}
					</div>
					<div v-else-if="activeCategorySlug" class="flex items-center gap-2 text-sm text-ink-3 mb-4">
						<span class="w-2 h-2 rounded-full" :class="catColor(activeColorIndex).dot" />
						<span class="font-medium text-ink-2">{{ activeCategoryName }}</span>
					</div>
					<div class="space-y-2">
						<div
							v-for="article in articles"
							:key="article.id"
							class="card card-hover cursor-pointer group"
							@click="fetchArticleDetail(article.slug)"
						>
							<div class="px-5 py-4">
								<div class="flex items-start justify-between gap-3">
									<div class="flex-1 min-w-0">
										<h3 class="text-sm font-medium text-ink group-hover:text-primary-600 transition-colors">
											{{ article.title }}
										</h3>
										<p v-if="article.summary" class="text-xs text-ink-3 mt-1.5 line-clamp-2">
											{{ article.summary }}
										</p>
									</div>
									<Icon name="chevronRight" size="sm" class="text-ink-weak group-hover:text-primary-400 transition-colors mt-0.5 flex-shrink-0" />
								</div>
								<div class="flex items-center gap-3 mt-2.5 text-xs text-ink-3">
									<span class="flex items-center gap-1">
										<Icon name="eye" size="xs" />
										{{ article.view_count }}
									</span>
									<span v-if="article.published_at">{{ article.published_at }}</span>
								</div>
							</div>
						</div>
					</div>

					<BasePagination v-model="listPage" v-model:page-size="pageSize" :total="listTotal" @change="handleListPageChange" />
				</template>

				<!-- Empty search results -->
				<div v-else-if="isSearchMode" class="card p-12 text-center">
					<Icon name="search" size="xl" class="mx-auto mb-4 text-ink-weak" />
					<p class="text-ink-3">{{ $t('help.list.noResults') }}</p>
				</div>

				<!-- Empty category -->
				<div v-else class="card p-12 text-center">
					<Icon name="document" size="xl" class="mx-auto mb-4 text-ink-weak" />
					<p class="text-ink-3">{{ $t('help.list.categoryEmpty') }}</p>
				</div>
			</div>
		</div>
	</div>
</template>
