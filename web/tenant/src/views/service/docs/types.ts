/**
 * API 文档数据类型。
 * 数据按领域拆分在 ./data/*.ts，本文件是唯一类型出口。
 */

/** 参数表中的一行 */
export interface Param {
	field: string
	type: string
	desc: string
	/** 未声明 required 的参数一律视为可选 */
	required?: boolean
}

/** 同一端点的多场景请求示例（如文生图 / 蒙版编辑 / 放大），渲染为可切换 tab */
export interface ReqExample {
	key: string
	label: string
	desc?: string
	req: string
}

export interface Endpoint {
	id: string
	method: string
	path: string
	title: string
	desc: string
	params: Param[]
	example?: { req?: string; reqs?: ReqExample[]; resp?: string }
}

export interface Category {
	id: string
	label: string
	/** Icon.vue 支持的图标名（见 src/components/common/Icon.vue），数据里直接写有效值 */
	icon: string
	/** 目录树中端点显示 path 而非中文标题（三大协议分类用：开发者按路径识别接口） */
	pathAsLabel?: boolean
	endpoints: Endpoint[]
}

/** 左栏顶部章节（不含 api-reference，它单独渲染为可展开的接口树） */
export interface DocSection {
	id: string
	label: string
	icon: string
	desc: string
}
