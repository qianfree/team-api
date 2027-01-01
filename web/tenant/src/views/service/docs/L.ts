import { currentLocale } from '@/i18n'
// 仅限 docs 目录使用的就地双语函数（词典方案对含大量 {} 与 | 的文档文案转义成本过高）
export const L = (zh: string, en: string): string => (currentLocale() === 'zh-CN' ? zh : en)
