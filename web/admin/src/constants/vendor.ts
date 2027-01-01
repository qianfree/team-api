// 模型研发厂商共享常量（管理后台模型管理列表/筛选/表单共用）
// value 与后端 mdl_models.vendor 枚举一一对应（api/admin/v1/model.go 的 v:"in:" 校验、
// internal/logic/admin/model.go 的 validModelVendors）。
// 新增厂商时需同步：后端枚举校验、租户端 web/tenant/src/constants/vendor.ts、本文件。
// 注意与渠道供应商类型（constants/channel.ts，chn_channels.type）是两个维度：厂商 = 模型的研发公司，
// 例如 Bedrock 上的 Claude 厂商仍是 anthropic。
import { tr } from '@/i18n'

export const vendorOptions: { label: string; value: string }[] = [
  { label: 'OpenAI', value: 'openai' },
  { label: 'Anthropic', value: 'anthropic' },
  { label: 'Google', value: 'google' },
  { label: 'xAI', value: 'xai' },
  { label: 'Mistral', value: 'mistral' },
  { label: 'Cohere', value: 'cohere' },
  { label: 'Meta', value: 'meta' },
  { label: tr('layout.vendor.alibaba'), value: 'alibaba' },
  { label: tr('layout.vendor.bytedance'), value: 'bytedance' },
  { label: tr('layout.vendor.deepseek'), value: 'deepseek' },
  { label: tr('layout.vendor.zhipu'), value: 'zhipu' },
  { label: tr('layout.vendor.moonshot'), value: 'moonshot' },
  { label: 'MiniMax', value: 'minimax' },
  { label: tr('layout.vendor.baidu'), value: 'baidu' },
  { label: tr('layout.vendor.tencent'), value: 'tencent' },
  { label: tr('layout.vendor.xunfei'), value: 'xunfei' },
  { label: tr('layout.vendor.kuaishou'), value: 'kuaishou' },
  { label: 'Midjourney', value: 'midjourney' },
  { label: 'Suno', value: 'suno' },
]

// value -> label 映射，表格列展示用
export const vendorLabelMap: Record<string, string> = {}
vendorOptions.forEach(o => { vendorLabelMap[o.value] = o.label })

// Arco Select 的 allow-search 自定义过滤：小写包含匹配
export function filterVendorOption(inputValue: string, option: { label: string; value: string }) {
  const input = inputValue.toLowerCase()
  return option.label.toLowerCase().includes(input)
}
