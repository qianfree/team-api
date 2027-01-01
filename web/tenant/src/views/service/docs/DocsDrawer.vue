<script setup lang="ts">
import Icon from '@/components/common/Icon.vue'
import DocsNav from './DocsNav.vue'
import type { Category, DocSection } from './types'

/** 移动端目录抽屉：与 DocsRail 同一份数据与交互，v-if 控制挂载 */
defineProps<{
	open: boolean
	sections: DocSection[]
	categories: Category[]
	endpointCount: number
	activeSection: string
	activeEndpoint: string
	collapsedIds: string[]
	query: string
}>()

const emit = defineEmits<{
	'update:open': [value: boolean]
	'update:query': [value: string]
	'open-section': [id: string]
	'open-overview': []
	'open-endpoint': [id: string]
	'toggle-category': [id: string]
}>()
</script>

<template>
	<Transition name="fade">
		<div v-if="open" class="docs-drawer-mask" @click="emit('update:open', false)"></div>
	</Transition>
	<Transition name="docs-drawer">
		<div v-if="open" class="docs-drawer" role="dialog" :aria-label="$t('docs.drawer.aria')">
			<div class="docs-drawer-head">
				<span class="text-sm font-semibold text-ink">{{ $t('docs.drawer.title') }}</span>
				<button class="btn-icon btn-ghost" :aria-label="$t('docs.drawer.closeAria')" @click="emit('update:open', false)">
					<Icon name="x" size="md" />
				</button>
			</div>
			<div class="docs-drawer-body">
				<DocsNav
					show-base-url
					flush-search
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
		</div>
	</Transition>
</template>

<style scoped>
.docs-drawer-mask {
	position: fixed;
	inset: 0;
	z-index: 40;
	background: rgba(15, 23, 42, 0.28);
	backdrop-filter: blur(2px);
}

.docs-drawer {
	position: fixed;
	top: 0;
	bottom: 0;
	left: 0;
	z-index: 41;
	display: flex;
	width: min(84vw, 320px);
	flex-direction: column;
	background: var(--color-surface);
	box-shadow: 12px 0 40px rgba(15, 23, 42, 0.16);
}

.docs-drawer-head {
	display: flex;
	flex-shrink: 0;
	align-items: center;
	justify-content: space-between;
	border-bottom: 1px solid #eef2f7;
	padding: 0.75rem 0.75rem 0.75rem 1rem;
}

.docs-drawer-body {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	padding: 0.5rem 0.75rem 2rem;
}

.docs-drawer-enter-active,
.docs-drawer-leave-active {
	transition: transform 220ms ease;
}

.docs-drawer-enter-from,
.docs-drawer-leave-to {
	transform: translateX(-100%);
}
</style>
