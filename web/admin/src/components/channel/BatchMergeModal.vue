<template>
	<AModal
		v-model:visible="show"
		title="批量归并模型名"
		:width="'min(880px, calc(100vw - 32px))'"
		:mask-closable="false"
		:footer="false"
		unmount-on-close
	>
		<!-- Arco 的主题变量必须声明在可继承的普通元素上：声明在 AModal 的 class 上不生效 -->
		<div class="batch-inner">
			<div class="batch-intro">
				把带日期 / 版本后缀的上游模型名归并到一个平台标准名。归并后 Key 绑定改指向新名，
				<b>原上游名保留为「上游模型名」</b>，请求仍打到原来的上游模型；已有平台的定价与上架状态不受影响。
			</div>

			<div class="batch-toolbar">
				<AInput
					v-model="keyword"
					size="small"
					allow-clear
					placeholder="搜索模型名"
					style="width: 220px;"
				/>
				<ACheckbox v-model="hideNew" size="small">隐藏需新建平台模型的项</ACheckbox>
				<div class="batch-toolbar__spacer" />
				<AButton size="mini" type="text" :disabled="!rows.length" @click="selectAll">全选建议项</AButton>
				<AButton size="mini" type="text" :disabled="!selectedCount" @click="clearAll">清空</AButton>
			</div>

			<ATable
				v-if="rows.length"
				:columns="columns"
				:data="rows"
				:bordered="false"
				:pagination="false"
				row-key="from"
				size="small"
				:scroll="{ y: 360 }"
			>
				<template #pick="{ record }">
					<ACheckbox
						:model-value="!!checked[record.from]"
						@change="(v: any) => (checked[record.from] = !!v)"
					/>
				</template>

				<template #from="{ record }">
					<span class="font-mono batch-from">{{ record.from }}</span>
					<span v-if="keyCount(record.from) === 0" class="batch-nokey">无 Key 引用</span>
				</template>

				<template #to="{ record }">
					<ASelect
						v-model="targets[record.from]"
						size="small"
						allow-search
						allow-create
						:options="optsFor(record.from)"
						placeholder="归并到…"
						@change="() => (checked[record.from] = true)"
					/>
				</template>

				<template #reason="{ record }">
					<ATag v-if="isKnown(record.to)" color="green" size="small">已有模型</ATag>
					<ATag v-else-if="record.groupSize > 1 && record.to === record.base" color="orange" size="small">
						新建 · 同组 {{ record.groupSize }} 个
					</ATag>
					<ATag v-else size="small">新建</ATag>
				</template>

				<template #keys="{ record }">
					<span class="batch-keys">{{ keyCount(record.from) || '—' }}</span>
				</template>
			</ATable>

			<AEmpty v-else :description="emptyText" />

			<div class="batch-footer">
				<div class="batch-summary">
					<template v-if="selectedCount">
						已选 <b>{{ selectedCount }}</b> 项
						<span v-if="newTargetCount" class="batch-summary__warn">
							· 其中 {{ newTargetCount }} 项会新建平台模型（默认不上架，需在模型目录定价后上架）
						</span>
					</template>
					<span v-else class="batch-summary__idle">勾选要归并的模型后提交</span>
				</div>
				<div class="batch-footer__actions">
					<AButton :disabled="submitting" @click="show = false">取消</AButton>
					<AButton type="primary" :loading="submitting" :disabled="!selectedCount" @click="submit">
						归并 {{ selectedCount || '' }} 项
					</AButton>
				</div>
			</div>
		</div>
	</AModal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Message, Modal } from '@arco-design/web-vue'
import type { TableColumnData } from '@arco-design/web-vue'
import request from '@/utils/request'
import { buildMergeCandidates, type MergeCandidate } from '@/utils/modelAlias'
import { payloadOf } from '@/composables/useChannelKeys'

const props = defineProps<{
	visible: boolean
	channelId: string
	/** 渠道里实际存在的全部模型名（模型目录 ∪ 各 Key 的模型范围） */
	models: string[]
	/** 模型目录里已存在的平台模型名 */
	abilities: string[]
	/** 某模型被多少个 Key 引用（用于判断归并是否影响可用性） */
	keyCountOf?: (modelName: string) => number
}>()

const emit = defineEmits<{
	(e: 'update:visible', v: boolean): void
	(e: 'done'): void
}>()

const show = computed({
	get: () => props.visible,
	set: (v: boolean) => emit('update:visible', v),
})

const candidates = ref<MergeCandidate[]>([])
const targets = ref<Record<string, string>>({})
const checked = ref<Record<string, boolean>>({})
const keyword = ref('')
const hideNew = ref(false)
const submitting = ref(false)

const knownSet = computed(() => new Set([...props.abilities, ...props.models]))

const rows = computed(() => {
	const kw = keyword.value.trim().toLowerCase()
	return candidates.value
		.filter(c => !hideNew.value || c.reason !== 'single')
		.filter(c => !kw || c.from.toLowerCase().includes(kw) || (targets.value[c.from] || '').toLowerCase().includes(kw))
		.map(c => ({ ...c, base: c.to, to: targets.value[c.from] ?? '' }))
})

const selectedCount = computed(() =>
	rows.value.filter(r => checked.value[r.from] && r.to && r.to !== r.from).length,
)

const newTargetCount = computed(() =>
	rows.value.filter(r => checked.value[r.from] && r.to && r.to !== r.from && !isKnown(r.to)).length,
)

const emptyText = computed(() =>
	candidates.value.length === 0
		? '这个渠道没有检测到需要归并的模型名'
		: '当前筛选条件下没有匹配项',
)

const columns: TableColumnData[] = [
	{ title: '', slotName: 'pick', width: 46 },
	{ title: '当前模型名', slotName: 'from', width: 300 },
	{ title: '归并到', slotName: 'to', width: 260 },
	{ title: '判定', slotName: 'reason', width: 130 },
	{ title: 'Key 数', slotName: 'keys', width: 80 },
]

function isKnown(name: string): boolean {
	return !!name && knownSet.value.has(name)
}

function keyCount(name: string): number {
	return props.keyCountOf ? props.keyCountOf(name) : 0
}

/** 目标候选：目录里已有的模型名（排除自身），允许直接输入新名 */
function optsFor(from: string) {
	return props.abilities
		.filter(n => n !== from)
		.map(n => ({ label: n, value: n }))
}

/** 建议项：目标名已存在，或同组有多个模型会归到它（新建是被数据推出来的，不是凭空造） */
function isSuggested(record: { to: string; groupSize: number }): boolean {
	return isKnown(record.to) || record.groupSize > 1
}

function selectAll() {
	for (const r of rows.value) {
		if (r.to && r.to !== r.from && isSuggested(r)) checked.value[r.from] = true
	}
}

function clearAll() {
	checked.value = {}
}

function reset() {
	keyword.value = ''
	hideNew.value = false
	candidates.value = buildMergeCandidates(props.models, props.abilities)
	targets.value = {}
	checked.value = {}
	for (const c of candidates.value) {
		targets.value[c.from] = c.to
		// single（目标名不存在且组内只有它自己）默认不勾：凭空建平台模型不该是默认动作
		checked.value[c.from] = c.reason !== 'single'
	}
}

// immediate 必须有：组件常驻，首次挂载时 visible 已是 true，不 immediate 会漏掉第一次打开。
// 但要放在全部 ref 定义之后，否则 reset() 会命中尚未初始化的 ref（TDZ → 白屏）。
watch(
	() => props.visible,
	v => {
		if (v) reset()
	},
	{ immediate: true },
)

async function submit() {
	const items = rows.value
		.filter(r => checked.value[r.from] && r.to && r.to !== r.from)
		.map(r => ({ from_model: r.from, to_model: r.to }))
	if (!items.length) {
		Message.warning('请至少勾选一项')
		return
	}
	submitting.value = true
	try {
		const res: any = await request.post(`/admin/channels/${props.channelId}/models/merge`, { items })
		// 拦截器返回完整 axios response：载荷在 res.data.data，少取一层会让 results 恒为空数组
		// → 明明全部归并成功却一条成功提示都不弹，失败项也永远不会被汇总
		const results: any[] = payloadOf(res).results ?? []
		const failures = results.filter(r => r.error)
		const okCount = results.length - failures.length
		if (okCount > 0) Message.success(`已归并 ${okCount} 项模型名`)
		// 无论成败都刷新父级：成功项已经改了数据，失败的项也需要按最新状态重算候选
		emit('done')
		show.value = false
		if (failures.length) {
			Modal.warning({
				title: `${failures.length} 项归并失败`,
				content: failures
					.map(f => `${f.from_model} → ${f.to_model}：${f.error}`)
					.join('\n'),
				okText: '知道了',
			})
		}
	} catch {
		/* 拦截器已提示 */
	} finally {
		submitting.value = false
	}
}
</script>

<style scoped>
.batch-inner {
	--primary-5: 20, 184, 166;
	--primary-6: 13, 148, 136;
	--primary-7: 15, 118, 110;
}
.batch-intro {
	font-size: 12px;
	line-height: 1.8;
	color: var(--color-text-3);
	background: var(--color-fill-1);
	border-radius: 6px;
	padding: 10px 12px;
	margin-bottom: 12px;
}
.batch-toolbar {
	display: flex;
	align-items: center;
	gap: 12px;
	margin-bottom: 10px;
	flex-wrap: wrap;
}
.batch-toolbar__spacer {
	flex: 1 1 auto;
}
.batch-from {
	font-size: 13px;
	word-break: break-all;
}
.batch-nokey {
	margin-left: 6px;
	font-size: 11px;
	color: rgb(var(--warning-6));
}
.batch-keys {
	font-size: 12px;
	color: var(--color-text-2);
}
.batch-footer {
	display: flex;
	align-items: center;
	gap: 12px;
	margin-top: 14px;
	padding-top: 12px;
	border-top: 1px solid var(--color-border-1);
}
.batch-summary {
	font-size: 12px;
	color: var(--color-text-2);
	margin-right: auto;
	line-height: 1.7;
}
.batch-summary__warn {
	color: rgb(var(--warning-6));
}
.batch-summary__idle {
	color: var(--color-text-3);
}
.batch-footer__actions {
	display: flex;
	gap: 8px;
	flex: none;
}
</style>
