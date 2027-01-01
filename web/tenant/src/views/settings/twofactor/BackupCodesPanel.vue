<script setup lang="ts">
import { toast } from '@/utils/toast'
import { tr } from '@/i18n'

const props = defineProps<{ codes: string[] }>()

async function copyText(text: string, label = tr('settings.twofactor.copied')) {
	try {
		await navigator.clipboard.writeText(text)
		toast.success(label)
	} catch {
		toast.error(tr('settings.twofactor.copyFailed'))
	}
}

// 格子是 div 模拟的按钮，键盘 Enter/Space 必须与 click 等价，否则键盘/读屏用户无法复制单个恢复码
function copyCode(codeItem: string) {
	copyText(codeItem, tr('settings.twofactor.backupCopied'))
}

function downloadCodes() {
	const content = [
		tr('settings.twofactor.downloadTitle'),
		tr('settings.twofactor.downloadNote'),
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
	<div>
		<div class="grid grid-cols-1 sm:grid-cols-2 gap-2 mb-3">
			<div
				v-for="codeItem in props.codes"
				:key="codeItem"
				class="px-3 py-2 rounded-lg border border-line bg-surface-2 text-center font-mono text-sm tracking-wide cursor-pointer select-all hover:border-primary-400 hover:bg-primary-50/50 transition-colors"
				role="button"
				tabindex="0"
				:aria-label="$t('settings.twofactor.copyCodeAria', { code: codeItem })"
				@click="copyCode(codeItem)"
				@keydown.enter.prevent="copyCode(codeItem)"
				@keydown.space.prevent="copyCode(codeItem)"
			>
				{{ codeItem }}
			</div>
		</div>
		<div class="flex gap-2 mb-3">
			<button class="btn btn-secondary btn-sm" @click="copyText(props.codes.join('\n'), $t('settings.twofactor.allCopied'))">
				{{ $t('settings.twofactor.copyAll') }}
			</button>
			<button class="btn btn-secondary btn-sm" @click="downloadCodes">{{ $t('settings.twofactor.downloadTxt') }}</button>
		</div>
		<p class="text-xs leading-relaxed text-amber-700 bg-amber-50 border border-amber-200 rounded-lg px-3 py-2.5">
			{{ $t('settings.twofactor.backupOnceHint') }}
		</p>
	</div>
</template>
