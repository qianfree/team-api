<script setup lang="ts">
import { ref } from 'vue'
import Icon from '@/components/common/Icon.vue'
import { codeExamples } from './catalog/examples'
import { useCopyKey } from './useCopyKey'

/** 代码示例章节：多语言可复制片段，默认只展开第一条 */
const { copiedKey, copy } = useCopyKey()

// 代码示例默认只展开第一条，其余按需展开，避免整页被长代码淹没
const openExample = ref(0)

function toggleExample(idx: number) {
	openExample.value = openExample.value === idx ? -1 : idx
}
</script>

<template>
	<div class="docs-stack">
		<p class="docs-intro">
			{{ $t('docs.examples.introPrefix') }}<code class="code">base_url</code>{{ $t('docs.examples.introSuffix') }}
		</p>
		<div class="docs-examples">
			<div v-for="(ex, idx) in codeExamples" :key="ex.title" class="card docs-example">
				<button
					class="docs-example-head"
					:aria-expanded="openExample === idx"
					@click="toggleExample(idx)"
				>
					<Icon
						name="chevronDown"
						size="xs"
						class="docs-example-caret"
						:class="{ 'docs-example-caret-closed': openExample !== idx }"
					/>
					<span class="docs-example-title">{{ ex.title }}</span>
					<span class="docs-lang-badge">{{ ex.lang }}</span>
					<span class="flex-1"></span>
					<span
						class="docs-example-copy"
						:class="{ 'is-copied': copiedKey === String(idx) }"
						role="button"
						tabindex="0"
						@click.stop="copy(ex.code, String(idx))"
						@keydown.enter.stop="copy(ex.code, String(idx))"
					>
						<Icon :name="copiedKey === String(idx) ? 'check' : 'copy'" size="xs" />
						{{ copiedKey === String(idx) ? $t('docs.common.copied') : $t('docs.common.copy') }}
					</span>
				</button>
				<pre v-show="openExample === idx" class="code-block !rounded-none !rounded-b-xl"><code>{{ ex.code }}</code></pre>
			</div>
		</div>
	</div>
</template>

<style scoped>
/* 代码示例 */
.docs-examples {
	display: flex;
	flex-direction: column;
	gap: 0.6rem;
}

.docs-example {
	overflow: hidden;
	padding: 0;
}

.docs-example-head {
	display: flex;
	width: 100%;
	align-items: center;
	gap: 0.5rem;
	padding: 0.6rem 0.9rem;
	text-align: left;
}

.docs-example-head:hover {
	background: #fbfcfe;
}

.docs-example-caret {
	flex-shrink: 0;
	color: #b6c2d2;
	transition: transform 180ms ease;
}

.docs-example-caret-closed {
	transform: rotate(-90deg);
}

.docs-example-title {
	font-size: 0.8125rem;
	font-weight: 600;
	color: var(--color-ink);
}

.docs-lang-badge {
	border-radius: 9999px;
	background: var(--color-surface-3);
	padding: 0 0.4rem;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.625rem;
	font-weight: 600;
	color: var(--color-ink-4);
}

/* 浅色卡片上的复制按钮（docs-code-copy 深色变体定义在 docs-shared.css，这里覆盖配色） */
.docs-example-copy {
	display: inline-flex;
	align-items: center;
	gap: 0.25rem;
	border-radius: 0.45rem;
	padding: 0.25rem 0.5rem;
	font-size: 0.6875rem;
	font-weight: 600;
	color: var(--color-ink-4);
	transition: background-color 140ms ease, color 140ms ease;
}

.docs-example-copy:hover {
	background: var(--color-surface-3);
	color: var(--color-primary-600);
}

.docs-example-copy.is-copied {
	color: #059669;
}
</style>
