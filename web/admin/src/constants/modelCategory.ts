// 模型分类共享常量（管理后台模型管理 + 租户详情模型分配共用）
// value 与后端 mdl_models.category 枚举一一对应（api/admin/v1/model.go 的 v:"in:chat,embedding,image,audio,rerank,video" 校验）。
// 新增分类时需同步：后端枚举校验、本文件。
import { tr } from '@/i18n'

export const modelCategoryOptions: { label: string; value: string }[] = [
  { label: tr('layout.modelCategory.chat'), value: 'chat' },
  { label: tr('layout.modelCategory.embedding'), value: 'embedding' },
  { label: tr('layout.modelCategory.image'), value: 'image' },
  { label: tr('layout.modelCategory.audio'), value: 'audio' },
  { label: tr('layout.modelCategory.video'), value: 'video' },
  { label: tr('layout.modelCategory.rerank'), value: 'rerank' },
]

// value -> label 映射，表格列展示用
export const modelCategoryLabelMap: Record<string, string> = {}
modelCategoryOptions.forEach(o => { modelCategoryLabelMap[o.value] = o.label })

// value -> Arco Tag 预设色映射
export const modelCategoryTagColor: Record<string, string> = {
  chat: 'arcoblue',
  embedding: 'green',
  image: 'orangered',
  audio: 'red',
  video: 'purple',
  rerank: 'arcoblue',
}
