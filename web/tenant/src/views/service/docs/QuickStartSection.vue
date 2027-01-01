<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import Icon from '@/components/common/Icon.vue'
import { apiBaseUrl } from './env'
import { useCopyKey } from './useCopyKey'
import {
	quickStartExamples,
	tabLabels,
	type CodeTab,
	CODE_TABS,
} from './catalog/examples'

const emit = defineEmits<{ 'open-overview': [] }>()

const router = useRouter()
const { copiedKey, copy } = useCopyKey()
const activeCodeTab = ref<CodeTab>('curl')

function goToPlayground() {
	router.push('/tenant/playground')
}
</script>

<template>
	<div class="docs-stack">
		<!-- 接入信息 -->
		<div class="docs-facts">
			<div class="docs-fact">
				<span class="docs-fact-label">Base URL</span>
				<button class="docs-fact-value docs-fact-copy" :title="apiBaseUrl" @click="copy(apiBaseUrl, 'base')">
					<code>{{ apiBaseUrl }}</code>
					<Icon :name="copiedKey === 'base' ? 'check' : 'copy'" size="xs" />
				</button>
			</div>
			<div class="docs-fact">
				<span class="docs-fact-label">{{ $t('docs.quickstart.authMethod') }}</span>
				<span class="docs-fact-value">Bearer API Key</span>
			</div>
			<div class="docs-fact">
				<span class="docs-fact-label">{{ $t('docs.quickstart.compatibleProtocols') }}</span>
				<span class="docs-fact-value">OpenAI · Claude · Gemini</span>
			</div>
		</div>

		<!-- Step 1 -->
		<div class="card">
			<div class="docs-step-head">
				<span class="docs-step-num">1</span>
				<div class="step-text">
					<h3 class="docs-step-title">{{ $t('docs.quickstart.step1Title') }}</h3>
					<p class="docs-step-sub">{{ $t('docs.quickstart.step1Sub') }}</p>
				</div>
				<router-link to="/tenant/api-keys" class="btn btn-secondary btn-sm docs-step-action ml-auto shrink-0">
					<Icon name="key" size="sm" />
					{{ $t('docs.quickstart.manageKeys') }}
				</router-link>
			</div>
			<div class="card-body !pt-0">
				<p class="text-sm leading-relaxed text-ink-2">
					{{ $t('docs.quickstart.step1BodyPrefix') }}
					<router-link to="/tenant/api-keys" class="text-primary-600 hover:underline">{{ $t('docs.quickstart.step1BodyLink') }}</router-link>
					{{ $t('docs.quickstart.step1BodySuffix') }}
				</p>
			</div>
		</div>

		<!-- Step 2 -->
		<div class="card">
			<div class="docs-step-head">
				<span class="docs-step-num">2</span>
				<div class="step-text">
					<h3 class="docs-step-title">{{ $t('docs.quickstart.step2Title') }}</h3>
					<p class="docs-step-sub">{{ $t('docs.quickstart.step2Sub') }}</p>
				</div>
			</div>
			<div class="card-body !pt-0">
				<div class="docs-code">
					<div class="docs-code-bar">
						<button
							v-for="tab in CODE_TABS"
							:key="tab"
							class="docs-code-tab"
							:class="{ 'docs-code-tab-active': activeCodeTab === tab }"
							@click="activeCodeTab = tab"
						>
							{{ tabLabels[tab] }}
						</button>
						<div class="flex-1"></div>
						<button
							class="docs-code-copy"
							:class="{ 'is-copied': copiedKey === activeCodeTab }"
							@click="copy(quickStartExamples[activeCodeTab], activeCodeTab)"
						>
							<Icon :name="copiedKey === activeCodeTab ? 'check' : 'copy'" size="xs" />
							{{ copiedKey === activeCodeTab ? $t('docs.common.copied') : $t('docs.common.copy') }}
						</button>
					</div>
					<pre class="code-block !rounded-none !rounded-b-xl"><code>{{ quickStartExamples[activeCodeTab] }}</code></pre>
				</div>
			</div>
		</div>

		<!-- Step 3 -->
		<div class="card">
			<div class="docs-step-head">
				<span class="docs-step-num">3</span>
				<div class="step-text">
					<h3 class="docs-step-title">{{ $t('docs.quickstart.step3Title') }}</h3>
					<p class="docs-step-sub">{{ $t('docs.quickstart.step3Sub') }}</p>
				</div>
			</div>
			<div class="card-body !pt-0">
				<p class="mb-4 text-sm leading-relaxed text-ink-2">
					{{ $t('docs.quickstart.step3BodyPrefix') }}
					<code class="code">/v1/models</code>
					{{ $t('docs.quickstart.step3BodySuffix') }}
				</p>
				<div class="flex flex-wrap gap-2">
					<button class="btn btn-primary btn-sm" @click="goToPlayground">
						<Icon name="play" size="sm" />
						{{ $t('docs.quickstart.openPlayground') }}
					</button>
					<button class="btn btn-secondary btn-sm" @click="emit('open-overview')">
						{{ $t('docs.quickstart.viewApiReference') }}
						<Icon name="arrowRight" size="sm" />
					</button>
				</div>
			</div>
		</div>

		<!-- 兼容性 -->
		<div class="docs-compat">
			<div class="docs-compat-item">
				<Icon name="chat" size="md" class="docs-compat-icon" />
				<div>
					<div class="docs-compat-title">{{ $t('docs.quickstart.compatOpenai') }}</div>
					<div class="docs-compat-sub">Chat / Embeddings / Images / Audio</div>
					<code class="code text-xs">base_url = ".../v1"</code>
				</div>
			</div>
			<div class="docs-compat-item">
				<Icon name="star" size="md" class="docs-compat-icon" />
				<div>
					<div class="docs-compat-title">{{ $t('docs.quickstart.compatClaude') }}</div>
					<div class="docs-compat-sub">Anthropic Messages API</div>
					<!-- Anthropic SDK 会在 base_url 后自动拼接 /v1/messages，这里必须填站点根地址 -->
					<code class="code text-xs">base_url = "https://your-site"</code>
				</div>
			</div>
			<div class="docs-compat-item">
				<Icon name="cube" size="md" class="docs-compat-icon" />
				<div>
					<div class="docs-compat-title">{{ $t('docs.quickstart.compatGemini') }}</div>
					<div class="docs-compat-sub">Google GenerateContent API</div>
					<code class="code text-xs">/v1beta/models/...:generateContent</code>
				</div>
			</div>
		</div>
	</div>
</template>

<style scoped>
/* 快速入门：信息条 */
.docs-facts {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
	gap: 0.75rem;
}

.docs-fact {
	display: flex;
	flex-direction: column;
	gap: 0.25rem;
	border: 1px solid rgba(255, 255, 255, 0.9);
	border-radius: 0.9rem;
	background: rgba(255, 255, 255, 0.78);
	padding: 0.7rem 0.9rem;
	box-shadow: inset 0 1px 0 #fff;
}

.docs-fact-label {
	font-size: 0.625rem;
	font-weight: 700;
	letter-spacing: 0.08em;
	text-transform: uppercase;
	color: #a8b3c4;
}

.docs-fact-value {
	font-size: 0.8125rem;
	font-weight: 600;
	color: var(--color-ink-2);
}

.docs-fact-copy {
	display: flex;
	align-items: center;
	gap: 0.4rem;
	text-align: left;
}

.docs-fact-copy code {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
	font-size: 0.75rem;
	font-weight: 500;
	color: var(--color-primary-700);
}

.docs-fact-copy:hover code {
	color: var(--color-primary-600);
	text-decoration: underline;
}

.docs-fact-copy svg {
	flex-shrink: 0;
	color: var(--color-ink-4);
}

/* 步骤 */
.docs-step-head {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 0.75rem;
	padding: 1rem 1.25rem 0.5rem;
}

/* 文案区块占据剩余宽度，右侧按钮在窄屏换行而不是挤压标题 */
.docs-step-head > .step-text {
	flex: 1 1 auto;
	min-width: 0;
}

/* 窄屏下正文里已有「API 密钥」链接，头部按钮隐藏，避免换行后留下孤行 */
.docs-step-action {
	display: none;
}

@media (min-width: 768px) {
	.docs-step-action {
		display: inline-flex;
	}
}

.docs-step-num {
	display: inline-flex;
	height: 1.6rem;
	width: 1.6rem;
	flex-shrink: 0;
	align-items: center;
	justify-content: center;
	border-radius: 9999px;
	background: linear-gradient(135deg, #14b8a6, #0d9488);
	font-size: 0.75rem;
	font-weight: 700;
	color: #fff;
	box-shadow: 0 6px 14px rgba(20, 184, 166, 0.28);
}

.docs-step-title {
	font-size: 0.9375rem;
	font-weight: 600;
	line-height: 1.3;
	color: var(--color-ink);
}

.docs-step-sub {
	margin-top: 0.1rem;
	font-size: 0.75rem;
	color: var(--color-ink-4);
}

/* 兼容性 */
.docs-compat {
	display: grid;
	grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
	gap: 0.75rem;
}

.docs-compat-item {
	display: flex;
	gap: 0.75rem;
	border-radius: 0.9rem;
	border: 1px solid rgba(20, 184, 166, 0.16);
	background: linear-gradient(135deg, rgba(240, 253, 250, 0.9), rgba(236, 254, 255, 0.75));
	padding: 0.9rem 1rem;
}

.docs-compat-icon {
	flex-shrink: 0;
	color: var(--color-primary-600);
}

.docs-compat-title {
	font-size: 0.8125rem;
	font-weight: 600;
	color: var(--color-ink);
}

.docs-compat-sub {
	margin: 0.1rem 0 0.4rem;
	font-size: 0.6875rem;
	color: var(--color-ink-3);
	line-height: 1.5;
}
</style>
