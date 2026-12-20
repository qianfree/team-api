import type { Category, DocSection } from '../types'
import { modelsCategory } from './models'
import { openaiCategory } from './openai'
import { claudeCategory } from './claude'
import { embeddingsCategory } from './embeddings'
import { imagesCategory } from './images'
import { videoCategory } from './video'
import { filesCategory } from './files'
import { audioCategory } from './audio'
import { rerankCategory } from './rerank'
import { geminiCategory } from './gemini'
import { officialCategory } from './official'

/**
 * API 参考数据出口。新增领域时在 ./data 下建独立文件并在此按展示顺序登记。
 * 分类顺序即左栏目录与总览页的展示顺序：
 * 模型查询置顶（用户接入后第一件事是确认可用模型），紧随三大主流协议，其余按使用频率排列。
 */
export const categories: Category[] = [
	modelsCategory,
	openaiCategory,
	claudeCategory,
	geminiCategory,
	imagesCategory,
	videoCategory,
	filesCategory,
	embeddingsCategory,
	rerankCategory,
	audioCategory,
	officialCategory,
]

/** 顶部章节导航（api-reference 不在此列：它单独渲染为可展开的接口树） */
export const sections: DocSection[] = [
	{ id: 'quickstart', label: '快速入门', icon: 'bolt', desc: '5 分钟完成第一次调用' },
	{ id: 'api-reference', label: 'API 参考', icon: 'bookOpen', desc: '全部端点 / 参数 / 示例' },
	{ id: 'code-examples', label: '代码示例', icon: 'terminal', desc: '多语言可复制片段' },
	{ id: 'error-codes', label: '错误码', icon: 'exclamationCircle', desc: '错误格式与排查' },
]
