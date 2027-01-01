// vitest 全局 setup：预载 zh-CN 词典，被测模块中的 tr() 不会退化返回 key。
// （词典经动态 import 按需加载，测试环境没有跑 setupI18n 的启动链）
import { i18n } from '@/i18n'
import zhCN from '@/locales/zh-CN'

// 静态 default 导入已直接绑定词典对象，不再有 .default 包裹层
i18n.global.setLocaleMessage('zh-CN', zhCN)
i18n.global.locale.value = 'zh-CN'
