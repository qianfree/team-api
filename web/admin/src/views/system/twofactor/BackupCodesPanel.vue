<script setup lang="ts">
import { Message } from '@arco-design/web-vue'
import { IconCopy, IconDownload } from '@arco-design/web-vue/es/icon'
import { tr } from '@/i18n'
import { announce } from '@/utils/announce'

const props = defineProps<{ codes: string[] }>()

// 项目惯例：各页面局部 copyText（navigator.clipboard + Message 反馈）
async function copyText(text: string, label = tr('system.twofactor.copied')) {
	try {
		await navigator.clipboard.writeText(text)
		Message.success(label)
		announce(label)
	} catch {
		Message.error(tr('system.twofactor.copyFailed'))
		announce(tr('system.twofactor.copyFailed'))
	}
}

// 格子是 div 模拟的按钮，键盘 Enter/Space 必须与 click 等价，否则键盘/读屏用户无法复制单个恢复码
function copyCode(codeItem: string) {
	copyText(codeItem, tr('system.twofactor.copiedBackup'))
}

function downloadCodes() {
	const content = [
		tr('system.twofactor.downloadTitle'),
		tr('system.twofactor.downloadHint'),
		'',
		...props.codes,
		'',
	].join('\n')
	const blob = new Blob([content], { type: 'text/plain;charset=utf-8' })
	const url = URL.createObjectURL(blob)
	const link = document.createElement('a')
	link.href = url
	link.download = 'team-api-backup-codes.txt'
	link.click()
	URL.revokeObjectURL(url)
}
</script>

<template>
	<div class="backup-codes">
		<div class="codes-grid">
			<div
				v-for="codeItem in props.codes"
				:key="codeItem"
				class="code-item"
				role="button"
				tabindex="0"
				:aria-label="$t('system.twofactor.ariaCopyCode', { code: codeItem })"
				@keydown.enter.prevent="copyCode(codeItem)"
				@keydown.space.prevent="copyCode(codeItem)"
				@click="copyCode(codeItem)"
			>
				{{ codeItem }}
			</div>
		</div>
		<div class="panel-actions">
			<a-button size="small" @click="copyText(props.codes.join('\n'), tr('system.twofactor.copiedAll'))"><template #icon><IconCopy /></template>{{ $t('system.twofactor.copyAll') }}</a-button>
			<a-button size="small" @click="downloadCodes"><template #icon><IconDownload /></template>{{ $t('system.twofactor.downloadTxt') }}</a-button>
		</div>
		<div class="warn-tip">
			{{ $t('system.twofactor.warnTip') }}
		</div>
	</div>
</template>

<style scoped>
.codes-grid {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 8px;
	margin-bottom: 12px;
}
.code-item {
	padding: 8px 10px;
	font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
	font-size: 14px;
	letter-spacing: 0.5px;
	text-align: center;
	background: var(--ta-bg-card);
	border: 1px solid var(--ta-border-light);
	border-radius: 6px;
	cursor: pointer;
	transition: border-color 0.2s, background-color 0.2s;
	user-select: all;
}
.code-item:hover {
	border-color: #14b8a6;
	background: var(--ta-primary-light);
}
.code-item:active {
	border-color: var(--ta-primary-hover);
}
.panel-actions {
	display: flex;
	gap: 8px;
	margin-bottom: 12px;
}
.warn-tip {
	padding: 8px 12px;
	font-size: 12px;
	line-height: 1.6;
	color: var(--ta-text-secondary);
	background: var(--color-fill-1);
	border-radius: 6px;
}

/* 窄屏（弹窗内宽 < 420px 左右）两列会挤到换行，退化为单列 */
@media (max-width: 520px) {
	.codes-grid {
		grid-template-columns: 1fr;
	}
}
</style>
