<script setup lang="ts">
import DocsNav from './DocsNav.vue'
import type { Category, DocSection } from './types'

/**
 * 桌面端左侧目录栏：≥1280px 常驻，sticky 吸附在滚动容器顶部。
 * 全局侧栏已占 ~296px，更窄的视口由 DocsDrawer 抽屉承接。
 */
defineProps<{
	sections: DocSection[]
	categories: Category[]
	endpointCount: number
	activeSection: string
	activeEndpoint: string
	collapsedIds: string[]
	query: string
}>()

const emit = defineEmits<{
	'update:query': [value: string]
	'open-section': [id: string]
	'open-overview': []
	'open-endpoint': [id: string]
	'toggle-category': [id: string]
}>()
</script>

<template>
	<aside class="docs-rail">
		<div class="docs-rail-card">
			<DocsNav
				show-base-url
				:sections="sections"
				:categories="categories"
				:endpoint-count="endpointCount"
				:active-section="activeSection"
				:active-endpoint="activeEndpoint"
				:collapsed-ids="collapsedIds"
				:query="query"
				@update:query="emit('update:query', $event)"
				@open-section="emit('open-section', $event)"
				@open-overview="emit('open-overview')"
				@open-endpoint="emit('open-endpoint', $event)"
				@toggle-category="emit('toggle-category', $event)"
			/>
		</div>
	</aside>
</template>

<style scoped>
.docs-rail {
	display: none;
	width: 264px;
	flex-shrink: 0;
}

@media (min-width: 1280px) {
	.docs-rail {
		display: block;
	}
}

.docs-rail-card {
	position: sticky;
	/* 滚动容器是 #main-content（已在全局顶栏之下），top 是相对它算的，
	   不能沿用整页滚动的 5.5rem —— 那会把卡片额外推下 80px，顶部留一大片空白 */
	top: 0.75rem;
	display: flex;
	max-height: calc(100vh - 7rem);
	flex-direction: column;
	overflow: hidden;
	border: 1px solid rgba(255, 255, 255, 0.9);
	border-radius: 1rem;
	background: rgba(255, 255, 255, 0.82);
	box-shadow: 0 10px 34px rgba(91, 104, 151, 0.08), inset 0 1px 0 rgba(255, 255, 255, 0.9);
	backdrop-filter: blur(12px);
}
</style>
