import { computed, ref } from 'vue'
import request from '@/utils/request'

/** 渠道 Key（多分组凭证） */
export interface ChannelKey {
	id: number
	name: string
	status: string
	key_type: string
	source_kind: string
	priority: number
	last_used_at: string
	last_error: string
	token_expires_at: string
	created_at: string
	cooldown_remaining: number
}

/** Key 的模型范围行：一行 = 该 Key 可服务的一个平台模型 */
export interface KeyModelRow {
	id: number
	/** 平台模型名；空串 = 拉取到但尚未映射的占位行（不参与调度） */
	model_name: string
	upstream_model: string
	upstream_protocol?: string
	enabled: boolean
}

export interface KeyModelScope {
	list: KeyModelRow[]
	/** true = 该 Key 没有任何绑定，服务渠道全部模型 */
	wildcard: boolean
}

/** 某个模型的一条供应来源 */
export interface ModelSource {
	keyId: number
	keyName: string
	sourceKind: string
	priority: number
	keyStatus: string
	keyIndex: number
	upstreamModel: string
	enabled: boolean
}

export interface ModelCoverage {
	sources: ModelSource[]
	activeSources: ModelSource[]
	/** 渠道里存在通配 Key 时，任何模型都至少被它覆盖 */
	coveredByWildcard: boolean
}

/**
 * 渠道 Key 与其模型范围的统一数据源。
 *
 * 「模型清单（按 Key 分组）」与「模型目录（按模型聚合）」是同一份数据的两种视图，
 * 必须共用同一个实例：否则在清单里改了映射，切到目录仍是旧数据，
 * 而且在目录里标红的「无 Key 服务」也会失真。
 */
export function useChannelKeys(channelId: string) {
	const keys = ref<ChannelKey[]>([])
	const keyModels = ref<Record<number, KeyModelScope | null>>({})
	const keysLoading = ref(false)
	const modelsLoading = ref(false)

	async function loadKeys() {
		keysLoading.value = true
		try {
			const res: any = await request.get(`/admin/channels/${channelId}/keys`)
			// 拦截器返回完整 axios response：信封在 res.data，载荷在 res.data.data
			keys.value = payloadOf(res).list ?? []
			// 清理已删除 Key 的缓存，避免 coverage 里出现幽灵来源
			const alive = new Set(keys.value.map(k => k.id))
			for (const id of Object.keys(keyModels.value)) {
				if (!alive.has(Number(id))) delete keyModels.value[Number(id)]
			}
		} finally {
			keysLoading.value = false
		}
	}

	async function loadKeyModels(keyId: number) {
		try {
			const res: any = await request.get(`/admin/channels/${channelId}/keys/${keyId}/models`)
			const data = payloadOf(res)
			keyModels.value[keyId] = {
				list: data.list ?? [],
				wildcard: !!data.wildcard,
			}
		} catch {
			keyModels.value[keyId] = null
		}
	}

	/**
	 * 加载全部 Key 的模型范围（模型目录需要）。
	 * 并发上限默认 4：单渠道十几个 Key 时避免瞬时打满后端。
	 */
	async function loadAllKeyModels(concurrency = 4) {
		const pending = keys.value.filter(k => keyModels.value[k.id] === undefined)
		if (pending.length === 0) return
		modelsLoading.value = true
		try {
			let cursor = 0
			const workers = Array.from({ length: Math.min(concurrency, pending.length) }, async () => {
				while (cursor < pending.length) {
					const item = pending[cursor++]
					await loadKeyModels(item.id)
				}
			})
			await Promise.all(workers)
		} finally {
			modelsLoading.value = false
		}
	}

	/** 通配 Key：没有任何绑定时服务渠道全部模型 */
	const wildcardKeys = computed(() =>
		keys.value.filter(k => keyModels.value[k.id]?.wildcard === true && k.status === 'active'),
	)

	/** 模型是否还有可用来源的唯一判据：key_models 全部加载完成 */
	const coverageReady = computed(() =>
		keys.value.length > 0 && keys.value.every(k => keyModels.value[k.id] !== undefined),
	)

	const coverageMap = computed(() => {
		const map: Record<string, ModelCoverage> = {}
		keys.value.forEach((k, idx) => {
			const scope = keyModels.value[k.id]
			if (!scope || scope.wildcard) return
			for (const row of scope.list) {
				if (!row.model_name) continue
				const entry = map[row.model_name] ?? (map[row.model_name] = {
					sources: [],
					activeSources: [],
					coveredByWildcard: false,
				})
				const source: ModelSource = {
					keyId: k.id,
					keyName: k.name,
					sourceKind: k.source_kind || 'unknown',
					priority: k.priority,
					keyStatus: k.status,
					keyIndex: idx,
					upstreamModel: row.upstream_model || '',
					enabled: row.enabled,
				}
				entry.sources.push(source)
				if (row.enabled && k.status === 'active') entry.activeSources.push(source)
			}
		})
		const hasWildcard = wildcardKeys.value.length > 0
		if (hasWildcard) {
			for (const entry of Object.values(map)) entry.coveredByWildcard = true
		}
		return map
	})

	function coverageOf(modelName: string): ModelCoverage {
		return coverageMap.value[modelName] ?? {
			sources: [],
			activeSources: [],
			coveredByWildcard: wildcardKeys.value.length > 0,
		}
	}

	/** 该模型是否没有任何可用来源（模型目录据此标红） */
	function isUnserved(modelName: string): boolean {
		if (!coverageReady.value) return false
		const c = coverageOf(modelName)
		return c.activeSources.length === 0 && !c.coveredByWildcard
	}

	/** 未映射占位行数量（按 Key 汇总，卡片头徽标用） */
	function unmappedCount(keyId: number): number {
		const scope = keyModels.value[keyId]
		if (!scope || scope.wildcard) return 0
		return scope.list.filter(r => !r.model_name).length
	}

	/** Key 级服务模型数（不含未映射占位行） */
	function mappedCount(keyId: number): number {
		const scope = keyModels.value[keyId]
		if (!scope) return 0
		if (scope.wildcard) return -1 // -1 = 通配，调用方渲染为「全部模型」
		return scope.list.filter(r => !!r.model_name).length
	}

	return {
		keys,
		keyModels,
		keysLoading,
		modelsLoading,
		wildcardKeys,
		coverageReady,
		coverageMap,
		loadKeys,
		loadKeyModels,
		loadAllKeyModels,
		coverageOf,
		isUnserved,
		unmappedCount,
		mappedCount,
	}
}

export type ChannelKeysStore = ReturnType<typeof useChannelKeys>

/**
 * 从 request 的返回值里取出统一响应的 data 载荷。
 *
 * request 的响应拦截器在成功时返回完整 axios response，即 `{ data: { code, message, data } }`。
 * 载荷缺失时返回 {}，避免再出现「少取一层拿到 undefined、被 ?? 吞成空数组」的静默失败
 *（响应类型是 any，TypeScript 拦不住）。
 */
export function payloadOf(res: any): any {
	const envelope = res?.data ?? res
	// 仅认信封的 data；不要回落成整个信封（data:null 时会把 code/message 当载荷）
	return envelope && typeof envelope === 'object' && 'data' in envelope ? (envelope.data ?? {}) : {}
}
