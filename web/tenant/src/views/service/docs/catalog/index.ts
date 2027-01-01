import type { Category, DocSection } from '../types'
import { L } from '../L'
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
	{ id: 'quickstart', label: L('快速入门', 'Quick start'), icon: 'bolt', desc: L('5 分钟完成第一次调用', 'Your first call in 5 minutes') },
	{ id: 'api-reference', label: L('API 参考', 'API Reference'), icon: 'bookOpen', desc: L('全部端点 / 参数 / 示例', 'All endpoints / parameters / examples') },
	{ id: 'code-examples', label: L('代码示例', 'Code examples'), icon: 'terminal', desc: L('多语言可复制片段', 'Copyable snippets in many languages') },
	{ id: 'error-codes', label: L('错误码', 'Error codes'), icon: 'exclamationCircle', desc: L('错误格式与排查', 'Error formats and troubleshooting') },
]
