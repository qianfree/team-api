<template>
	<ACard :bordered="false" class="catalog-card">
		<template #title>
			<div class="flex items-center justify-between flex-wrap gap-2">
				<div class="flex items-center gap-3">
					<span>模型目录（{{ abilities.length }} 个平台模型）</span>
					<AButton v-if="abilities.length" size="mini" type="text" class="model-merge" @click="emit('batchMerge')">
						批量归并<span v-if="mergeableCount" class="ml-1">({{ mergeableCount }})</span>
					</AButton>
				</div>
				<ARadioGroup v-model="filter" type="button" size="small">
					<ARadio value="all">全部</ARadio>
					<ARadio value="on">已上架</ARadio>
					<ARadio value="off">未上架</ARadio>
					<ARadio value="unserved">
						无 Key 服务<span v-if="unservedCount" class="ml-1">({{ unservedCount }})</span>
					</ARadio>
				</ARadioGroup>
			</div>
		</template>

		<AAlert v-if="!ready && store.keys.value.length > 0" type="info" :show-icon="true" style="margin-bottom: 12px;">
			正在加载各 Key 的模型范围，来源与「无 Key 服务」状态暂不可用。
		</AAlert>

		<AAlert v-else-if="ready && unservedCount > 0" type="warning" :show-icon="true" style="margin-bottom: 12px;">
			有 {{ unservedCount }} 个已上架模型没有任何 Key 能服务，请求必然失败。点击「无 Key 服务」筛选后逐个处理。
		</AAlert>

		<ATable
			v-if="abilities.length > 0"
			:columns="columns"
			:data="rows"
			:loading="loading"
			:bordered="false"
			:stripe="false"
			:pagination="false"
			row-key="id"
			size="small"
		>
			<template #model="{ record }">
				<div class="model-cell">
					<AButton type="text" size="mini" class="model-link" @click="emit('gotoList', record.model_name)">
						<span class="font-mono">{{ record.model_name }}</span>
					</AButton>
					<AButton type="text" size="mini" class="model-merge" @click="emit('merge', record)">归并</AButton>
				</div>
			</template>

			<template #sources="{ record }">
				<ATooltip v-if="sourcesOf(record.model_name).length" position="top">
					<template #content>
						<div style="line-height: 1.9;">
							<div v-for="s in sourcesOf(record.model_name)" :key="s.keyId">
								<span :style="{ background: keyDotColor(s.keyIndex) }" class="src-dot" />
								{{ s.keyName }}
								<span style="opacity: .65;">（{{ keySourceLabel[s.sourceKind] || s.sourceKind }} · 优先级 {{ s.priority }}）</span>
								<span v-if="!s.enabled" style="color: rgb(var(--warning-6));"> 已停用</span>
								<span v-else-if="s.keyStatus !== 'active'" style="color: rgb(var(--danger-6));"> Key 已禁用</span>
							</div>
						</div>
					</template>
					<div v-if="activeSourcesOf(record.model_name).length" class="src-group">
						<span
							v-for="s in activeSourcesOf(record.model_name)"
							:key="s.keyId"
							:style="{ background: keyDotColor(s.keyIndex) }"
							class="src-dot"
						/>
						<span class="src-count">{{ uniqueKeyCount(record.model_name) }} 个 Key</span>
					</div>
					<!-- 有绑定但全部停用/禁用：不能只显示「1 个 Key」，否则和右侧「无 Key 服务」自相矛盾 -->
					<span v-else class="text-xs" style="color: var(--color-text-4);">
						来源已全部停用
					</span>
				</ATooltip>
				<span v-else-if="coverageOf(record.model_name).coveredByWildcard" class="text-xs" style="color: var(--color-text-3);">
					通配 Key 覆盖
				</span>
				<span v-else class="text-xs" style="color: var(--color-text-3);">—</span>
			</template>

			<template #protocol="{ record }">
				<div class="proto-cell">
					<ATag v-if="record.upstream_protocol" size="small" color="arcoblue">
						主 {{ protocolLabel[record.upstream_protocol] || record.upstream_protocol }}
					</ATag>
					<ATag v-else size="small">继承默认</ATag>
					<ATag
						v-for="n in record.native_protocols || []"
						:key="n"
						size="small"
						color="green"
					>{{ protocolLabel[n] || n }}</ATag>
					<AButton type="text" size="mini" class="model-merge" @click="emit('protocol', record)">配置</AButton>
				</div>
			</template>

			<template #cost="{ record }">
				<AInputNumber
					:model-value="record.cost_ratio ?? 1"
					:min="0.0001"
					:max="100"
					:step="0.05"
					size="mini"
					style="width: 100px;"
					@change="(v: any) => onCostChange(record, v)"
				/>
			</template>

			<template #upstream="{ record }">
				<AInput
					:model-value="record.upstream_model || ''"
					size="mini"
					placeholder="留空则同名"
					allow-clear
					@change="(v: string) => onField(record, 'upstream_model', v)"
				/>
			</template>

			<template #enabled="{ record }">
				<ASwitch
					:model-value="!!record.enabled"
					size="small"
					@change="(v: any) => onField(record, 'enabled', !!v)"
				/>
			</template>

			<template #status="{ record }">
				<ATag v-if="isCritical(record)" color="red" size="small">无 Key 服务</ATag>
				<ATag v-else-if="!record.enabled" size="small">未上架</ATag>
				<ATag v-else color="green" size="small">正常</ATag>
			</template>

			<template #ops="{ record }">
				<div class="flex items-center gap-1">
					<AButton type="text" size="mini" @click="emit('test', record.model_name)">测试</AButton>
					<APopconfirm
						type="warning"
						ok-text="下架"
						cancel-text="取消"
						:content="`下架后「${record.model_name}」不再对外提供，已有调用会返回模型不存在。`"
						@ok="emit('remove', record)"
					>
						<AButton type="text" size="mini" status="danger">下架</AButton>
					</APopconfirm>
				</div>
			</template>
		</ATable>

		<AEmpty v-else description="该渠道还没有模型目录，去「模型清单」按 Key 拉取上游模型后，这里会列出可上架的模型">
			<AButton type="primary" size="small" @click="emit('gotoList')">前往模型清单</AButton>
		</AEmpty>

		<div class="hint">
			「来源」= 哪些 Key 实际能服务这个模型。同一模型由多个 Key 提供时按优先级主备，全部停用后会变成「无 Key 服务」。
			成本比例只影响调度择优，不改变对租户的售价。
		</div>
	</ACard>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { TableColumnData } from '@arco-design/web-vue'
import { keyDotColor, keySourceLabel, protocolLabel } from '@/constants/channel'
import { buildMergeCandidates } from '@/utils/modelAlias'
import type { ChannelKeysStore, ModelSource } from '@/composables/useChannelKeys'

const props = defineProps<{
	abilities: any[]
	store: ChannelKeysStore
	loading: boolean
}>()

const emit = defineEmits<{
	(e: 'save', record: any, field: string): void
	(e: 'test', modelName: string): void
	(e: 'remove', record: any): void
	(e: 'merge', record: any): void
	(e: 'protocol', record: any): void
	(e: 'batchMerge'): void
	(e: 'gotoList', modelName?: string): void
}>()

const filter = ref<'all' | 'on' | 'off' | 'unserved'>('all')

const ready = computed(() => props.store.coverageReady.value)

/**
 * 可批量归并的数量：模型名带可剥离的版本尾段。
 * 口径必须与批量弹窗一致——取自「模型目录 ∪ 各 Key 的模型范围」，
 * 只看目录会漏掉「拉取只写绑定、目录尚无该名」的行，导致徽标数与弹窗行数不符。
 */
const mergeableCount = computed(() => {
	const names = new Set(props.abilities.map(a => a.model_name as string).filter(Boolean))
	for (const scope of Object.values(props.store.keyModels.value)) {
		if (!scope || scope.wildcard) continue
		for (const row of scope.list) {
			if (row.model_name) names.add(row.model_name)
		}
	}
	const list = [...names]
	return buildMergeCandidates(list, list).length
})

const unservedCount = computed(() =>
	props.abilities.filter(a => a.enabled && props.store.isUnserved(a.model_name)).length,
)

const rows = computed(() => {
	const list = props.abilities
	if (filter.value === 'on') return list.filter(a => !!a.enabled)
	if (filter.value === 'off') return list.filter(a => !a.enabled)
	if (filter.value === 'unserved') return list.filter(a => props.store.isUnserved(a.model_name))
	return list
})

const columns: TableColumnData[] = [
	{ title: '平台模型', dataIndex: 'model_name', slotName: 'model', width: 240 },
	{ title: '来源', slotName: 'sources', width: 130 },
	{ title: '协议', slotName: 'protocol', width: 210 },
	{ title: '成本比例', slotName: 'cost', width: 120 },
	{ title: '上游模型名', slotName: 'upstream', width: 180 },
	{ title: '上架', slotName: 'enabled', width: 70 },
	{ title: '状态', slotName: 'status', width: 100 },
	{ title: '操作', slotName: 'ops', width: 110, fixed: 'right' },
]

function sourcesOf(modelName: string): ModelSource[] {
	return props.store.coverageOf(modelName).sources
}

function activeSourcesOf(modelName: string): ModelSource[] {
	return props.store.coverageOf(modelName).activeSources
}

function coverageOf(modelName: string) {
	return props.store.coverageOf(modelName)
}

/** 同一模型可能被同一 Key 的多条记录命中（理论上不会，防御性去重） */
function uniqueKeyCount(modelName: string): number {
	return new Set(sourcesOf(modelName).map(s => s.keyId)).size
}

/** 只有「已上架且无任何可用来源」才算严重：未上架的模型不对外，标红是噪音 */
function isCritical(record: any): boolean {
	if (!record.enabled) return false
	return props.store.isUnserved(record.model_name)
}

function onField(record: any, field: string, value: any) {
	// 直接改行对象（abilities 是父级响应式数组的元素），再由父级调度保存；
	// 保存失败时父级会重新拉取整表回滚，避免这里维护第二份状态。
	record[field] = value
	emit('save', record, field)
}

function onCostChange(record: any, value: any) {
	// 清空输入框时 Arco 给 undefined/空串，Number() 会变 NaN 写进 cost_ratio，
	// 后端按数值处理会直接 400，所以这里保持原值不动。
	const n = Number(value)
	if (!Number.isFinite(n) || n <= 0) return
	onField(record, 'cost_ratio', n)
}
</script>

<style scoped>
/* admin 未覆盖 Arco 主题变量，Switch / Radio / Input focus 默认是 arcoblue 蓝。
   在组件根上局部声明 teal（Arco 内部按 rgb(var(--primary-6)) 读，值必须是 RGB 三元组），
   否则会和页面的 teal 品牌色打架，出现「teal 标题 + 蓝开关」。 */
.catalog-card {
	--primary-5: 20, 184, 166;
	--primary-6: 13, 148, 136;
	--primary-7: 15, 118, 110;
}
.model-cell {
	display: flex;
	align-items: center;
	gap: 2px;
}
.model-link {
	padding: 0;
	height: auto;
	font-size: 13px;
}
.model-merge {
	padding: 0 4px;
	height: auto;
	font-size: 12px;
	color: var(--color-text-3);
}
.model-merge:hover {
	color: rgb(var(--primary-6));
}
.proto-cell {
	display: flex;
	align-items: center;
	gap: 4px;
	flex-wrap: wrap;
}
.src-group {
	display: inline-flex;
	align-items: center;
	gap: 2px;
}
.src-dot {
	width: 8px;
	height: 8px;
	border-radius: 50%;
	display: inline-block;
	flex: none;
}
.src-count {
	margin-left: 4px;
	font-size: 12px;
	color: var(--color-text-3);
}
.hint {
	margin-top: 12px;
	font-size: 12px;
	line-height: 1.8;
	color: var(--color-text-3);
}
</style>
