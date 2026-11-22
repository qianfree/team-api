/**
 * 平台模型名归一：从上游原名推导出可能的平台标准名。
 *
 * 中转站返回的模型名往往带日期或稳定版后缀（`claude-opus-5-5-20250601`、
 * `gpt-5.1-2025-11-01`、`gemini-3-pro-preview`），而平台对外只应该有一个短名。
 * 这里只做「建议」：命中的候选来自渠道已有的模型目录，运营点一下采纳即可，
 * 不会自动改写任何数据。
 */

/** 可剥离的尾段：8 位日期、YYYY-MM-DD、稳定版标记、v1 / v1.0 这类版本号 */
const TRAILING_SUFFIX = /-(?:\d{8}|\d{4}-\d{2}-\d{2}|preview|latest|beta|alpha|stable|exp|v\d+(?:\.\d+)*)$/i

/**
 * @param raw 上游原始模型名
 * @param options 渠道模型目录里已有的平台模型名
 * @returns 命中的候选名；无命中返回 null
 */
export function suggestPlatformModel(raw: string, options: string[]): string | null {
	if (!raw) return null
	const known = new Set(options)
	let current = raw
	// 最多剥 4 层：`xxx-2025-11-01-preview` 这类可能需要两次
	for (let i = 0; i < 4; i++) {
		const next = current.replace(TRAILING_SUFFIX, '')
		if (next === current || !next) break
		current = next
		if (known.has(current)) return current
	}
	return null
}

/**
 * 无条件剥离所有可识别的版本尾段，返回最简名（不再依赖「目标已存在」）。
 *
 * 与 suggestPlatformModel 的差别：后者只在候选已存在于模型目录时才返回结果，
 * 适合单行归并的预填；批量归并需要先按最简名分组，才能发现
 * `xxx-20250601` 与 `xxx-20241022` 这类「两个都还不存在、但应当归一」的情况。
 */
export function normalizePlatformModel(raw: string): string {
	if (!raw) return ''
	let current = raw
	// 最多剥 4 层：`xxx-2025-11-01-preview` 这类需要两次
	for (let i = 0; i < 4; i++) {
		const next = current.replace(TRAILING_SUFFIX, '')
		if (next === current || !next) break
		current = next
	}
	return current
}

/** 归并候选的判定来源 */
export type MergeReason =
	/** 目标名已存在（模型目录里已有这个平台模型） */
	| 'existing'
	/** 目标名不存在，但同名组内有 ≥2 个模型会归到它，值得新建 */
	| 'grouped'
	/** 目标名不存在，且组内只有它自己（默认不勾选，避免凭空造平台模型） */
	| 'single'

export interface MergeCandidate {
	from: string
	to: string
	reason: MergeReason
	/** 同组模型数（含自身）：grouped 时 ≥2 */
	groupSize: number
}

/**
 * 批量推导归并候选：按「剥离版本尾段后的最简名」分组。
 *
 * @param models 渠道里实际存在的全部模型名（模型目录 ∪ 各 Key 的模型范围）
 * @param library 模型目录里已存在的平台模型名（用于判定「已有模型」）
 */
export function buildMergeCandidates(models: string[], library: string[]): MergeCandidate[] {
	// 目标名只要在「目录」或「现有模型名」里出现过，归并后就不需要新建
	const known = new Set([...library, ...models])
	const groups = new Map<string, string[]>()

	for (const raw of models) {
		const base = normalizePlatformModel(raw)
		if (!base || base === raw) continue
		const bucket = groups.get(base)
		if (bucket) bucket.push(raw)
		else groups.set(base, [raw])
	}

	const out: MergeCandidate[] = []
	for (const [base, list] of groups) {
		const reason: MergeReason = known.has(base)
			? 'existing'
			: list.length >= 2
				? 'grouped'
				: 'single'
		for (const from of list) {
			out.push({ from, to: base, reason, groupSize: list.length })
		}
	}

	const rank: Record<MergeReason, number> = { existing: 0, grouped: 1, single: 2 }
	return out.sort((a, b) => rank[a.reason] - rank[b.reason] || a.from.localeCompare(b.from))
}
