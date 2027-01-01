// 前端 i18n 词典与引用完整性检查（bun scripts/i18n/check.mjs，零依赖）
// 规则见 docs/国际化多语言开发方案.md 6.5。迁移清单内的文件要求除注释外无残留中文。
//
// 退出码：0 通过；1 存在错误。告警（如未迁移文件的中文统计）不阻断。

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { pathToFileURL } from 'node:url'

const ROOT = fileURLToPath(new URL('../..', import.meta.url))
const ENDS = ['admin', 'tenant']

// ── 迁移清单：登记已翻译的源码路径（相对 web/<end>/src，支持目录前缀）──
// 每完成一个迁移任务（T1.1、T2.x、T3.x）把对应路径加入；未登记目录不查残留中文。
const MIGRATED = {
	admin: [
		// T1.3：登录链路（登录页 + 系统初始化 + 403 + request 错误提示）
		'views/LoginPage.vue',
		'views/SetupPage.vue',
		'views/ForbiddenPage.vue',
		'utils/request.ts',
		// T3.1：骨架（布局/路由/通用组件/composables/utils/constants/onboarding）
		'views/AdminLayout.vue',
		'router/admin.ts',
		'components/FilterBar.vue',
		'components/TableColumnSetting.vue',
		// 补漏（T3.x 遗漏的共享组件）：表格统计/空态、路由错误兜底、侧栏服务器状态、
		// 管理端滑块验证码、租户模型定价弹窗
		'components/TableStats.vue',
		'components/TableEmpty.vue',
		'components/RouteErrorBoundary.vue',
		'components/ServerStatusBlock.vue',
		'components/SlideCaptcha.vue',
		'components/TenantModelPricingModal.vue',
		'components/ResponsiveRangePicker.vue',
		'components/ResponsiveDatePicker.vue',
		'components/OtpInput.vue',
		'components/onboarding',
		'composables/useExport.ts',
		'composables/useCaptcha.ts',
		'composables/useDateRange.ts',
		'composables/useWatermark.ts',
		'composables/usePluginOptions.ts',
		'utils/capability.ts',
		'utils/requestMeta.ts',
		'utils/requestRules.ts',
		'constants',
		// T3.2：总览与监控
		'views/OverviewPage.vue',
		'components/dashboard',
		'views/monitor',
		// T3.3：渠道管理
		'views/ai/ChannelDetailPage.vue',
		'views/ai/ChannelsPage.vue',
		'components/ChannelCreateModal.vue',
		'components/ChannelModelTestModal.vue',
		'components/CapabilityCell.vue',
		'components/ForwardingTracePanel.vue',
		'components/JSPluginConfigModal.vue',
		'components/PluginConfigModal.vue',
		// T3.4：AI 其余页面与定价组件
		'views/ai/ModelGroupsPage.vue',
		'views/ai/ModelsPage.vue',
		'views/ai/TaskLogsPage.vue',
		'views/ai/ToolPricingPage.vue',
		'components/ModelPricingModal.vue',
		'components/FormulaPricingEditor.vue',
		'components/PerSecondMatrixEditor.vue',
		'components/PricingParamRulesEditor.vue',
		'components/PricingTimeSegmentsEditor.vue',
		'components/RequestRulesEditor.vue',
		'components/pricingSchemeEditors.ts',
		'components/pricingSchemes',
		// T3.5：租户管理
		'views/tenant',
		// T3.8：JS 插件与 AI 助手组件。
		// 不登记（方案 1.3 明确不译的模型输入与测试，中文为刻意保留）：
		// pluginWorkspace.ts / useAiAssistantChat.ts 的工具 schema 与模型消息、
		// chatHistory.ts、chatHistory.test.ts / pluginWorkspace.test.ts
		'components/jsplugin/JSPluginCard.vue',
		'components/jsplugin/JSPluginDetailDrawer.vue',
		'components/jsplugin/JSPluginGeneratorModal.vue',
		'components/jsplugin/JSPluginMetricsDrawer.vue',
		'components/jsplugin/JSPluginOpsDrawer.vue',
		'components/jsplugin/JSPluginSourceModal.vue',
		'components/jsplugin/JSPluginUploadModal.vue',
		'components/jsplugin/pluginMeta.ts',
		'components/aiassistant/AiAssistantWindow.vue',
		// T3.6+T3.7：财务 / 运维 / 安全 / 系统（52 个文件全部迁移）
		'views/finance',
		'views/operation',
		'views/security',
		'views/system',
	],
	tenant: [
		// T1.1：认证链路（登录/注册/找回密码/加入组织 + 协议弹窗 + 滑块验证）
		'views/auth/LoginPage.vue',
		'views/auth/RegisterPage.vue',
		'views/auth/ForgotPasswordPage.vue',
		'views/auth/JoinPage.vue',
		'components/layout/AuthLayout.vue',
		'components/common/SlideCaptcha.vue',
		'components/common/PasswordStrengthMeter.vue',
		'components/common/AgreementAcceptModal.vue',
		'components/common/AgreementViewModal.vue',
		'utils/request.ts',
		// T2.1：骨架（布局/路由/通用组件/图表/composables/utils/constants）
		'views/Layout.vue',
		'router/tenant.ts',
		'router/index.ts',
		'components/common/TableFilterForm.vue',
		'components/common/ApiKeyEditModal.vue',
		'components/common/ResponsiveDataTable.vue',
		'components/common/DateRangePicker.vue',
		'components/common/DateTimeRangePicker.vue',
		'components/common/MobileRangeFilter.vue',
		'components/common/BasePagination.vue',
		'components/common/BaseSelect.vue',
		'components/common/MaintenanceBanner.vue',
		'components/common/RouteErrorBoundary.vue',
		'components/common/TeamLockedBanner.vue',
		'components/charts',
		'composables/useExport.ts',
		'composables/useConfirm.ts',
		'composables/useCaptcha.ts',
		'composables/useWatermark.ts',
		'composables/useSeo.ts',
		'utils/renderUtils.ts',
		'utils/requestMeta.ts',
		'utils/playgroundApi.ts',
		'constants/vendor.ts',
		// T2.2：仪表盘与财务
		'views/dashboard',
		'views/finance',
		// T2.3：服务页面（playground/docs 子目录除外）
		'views/service/ApiKeysPage.vue',
		'views/service/UsageLogsPage.vue',
		'views/service/TaskLogsPage.vue',
		'views/service/ModelsPage.vue',
		'views/service/ModelComparisonPage.vue',
		'views/service/RequestAuditLogsPage.vue',
		// T2.6：团队 / 设置 / 开放平台
		'views/team',
		'views/settings',
		'views/open',
		// T2.7：模型广场 / 落地页 / 工单反馈 / 通知 / 帮助
		'views/marketplace',
		'views/landing',
		'views/support',
		'views/notification',
		'views/help',
		// T2.4+T2.5：Playground 与接口文档
		'views/service/PlaygroundPage.vue',
		'views/service/playground',
		'views/service/DocsPage.vue',
		'views/service/docs',
	],
}

// 动态 key 白名单：允许 tr(`prefix.${x}`) 形式的前缀（登记后按前缀校验词典覆盖度）
const DYNAMIC_KEY_PREFIXES = ['auth.strength.']

const zhRe = /[\u4e00-\u9fff]/
const errors = []
const warnings = []

function err(loc, msg) {
	errors.push(`${loc}: ${msg}`)
}
function warn(loc, msg) {
	warnings.push(`${loc}: ${msg}`)
}

// ── 词典加载与展平 ──────────────────────────────────────────────
function flatten(obj, prefix, out) {
	for (const [k, v] of Object.entries(obj ?? {})) {
		const key = prefix ? `${prefix}.${k}` : k
		if (v && typeof v === 'object') flatten(v, key, out)
		else if (typeof v === 'string') out[key] = v
	}
	return out
}

async function loadDicts() {
	const dicts = {}
	for (const end of ENDS) {
		const [zh, en] = await Promise.all([
			import(pathToFileURL(join(ROOT, 'web', end, 'src/locales/zh-CN/index.ts')).href),
			import(pathToFileURL(join(ROOT, 'web', end, 'src/locales/en-US/index.ts')).href),
		])
		dicts[end] = {
			zh: flatten(zh.default, '', {}),
			en: flatten(en.default, '', {}),
		}
	}
	return dicts
}

// ── 检查 1/2：key 一致 + 占位符一致 ────────────────────────────
function placeholders(s) {
	return (s.match(/\{[^}]+\}/g) ?? []).sort().join(',')
}

function checkDictParity(end, { zh, en }) {
	const zhKeys = new Set(Object.keys(zh))
	const enKeys = new Set(Object.keys(en))
	for (const k of zhKeys) {
		if (!enKeys.has(k)) err(`web/${end} locales`, `key "${k}" 在 en-US 中缺失`)
	}
	for (const k of enKeys) {
		if (!zhKeys.has(k)) err(`web/${end} locales`, `key "${k}" 在 zh-CN 中缺失`)
	}
	for (const k of zhKeys) {
		if (!enKeys.has(k)) continue
		if (placeholders(zh[k]) !== placeholders(en[k])) {
			err(`web/${end} locales`, `key "${k}" 占位符不一致：zh=(${placeholders(zh[k])}) en=(${placeholders(en[k])})`)
		}
	}
}

// ── 源码扫描 ───────────────────────────────────────────────────
function walk(dir, out) {
	for (const name of readdirSync(dir)) {
		const p = join(dir, name)
		const st = statSync(p)
		if (st.isDirectory()) walk(p, out)
		else if (/\.(vue|ts)$/.test(name) && !/\.d\.ts$/.test(name)) out.push(p)
	}
	return out
}

// 引用提取：$t('a.b') / tr('a.b') / keypath="a.b"（含双引号/模板内）
const REF_RE = /(?:\$t|tr)\(\s*'([^']+)'\s*(?:,|\))/g
const KEYPATH_RE = /keypath\s*=\s*"([^"]+)"/g

function checkReferences(end, dict, files) {
	const keys = new Set(Object.keys(dict.zh))
	for (const file of files) {
		// 按行剥离注释后拼接，避免注释里出现的 tr()/文案干扰
		const src = readFileSync(file, 'utf8')
			.split('\n')
			.map((l) => (l.includes('i18n-ignore:') ? '' : stripLineComment(l)))
			.join('\n')
		const rel = relative(join(ROOT, 'web', end, 'src'), file).split(sep).join('/')
		for (const m of src.matchAll(REF_RE)) {
			if (!keys.has(m[1])) err(`web/${end}/src/${rel}`, `引用的 key "${m[1]}" 不在词典中`)
		}
		for (const m of src.matchAll(KEYPATH_RE)) {
			if (!keys.has(m[1])) err(`web/${end}/src/${rel}`, `keypath "${m[1]}" 不在词典中`)
		}
		// 动态 key：tr(/$t( 的首个实参不是字符串字面量 → 报错（除非命中白名单前缀的模板字面量）
		// \b 词边界避免匹配 attr( 之类的方法名
		for (const m of src.matchAll(/\b(?:\$t|tr)\(/g)) {
			const rest = src.slice(m.index + m[0].length).replace(/^\s+/, '')
			if (!rest.startsWith("'") && !rest.startsWith('"')) {
				const tpl = rest.match(/^`([^`$]*)\$\{/)?.[1]
				if (tpl && DYNAMIC_KEY_PREFIXES.some((p) => tpl.startsWith(p))) continue
				err(`web/${end}/src/${rel}`, `动态/拼接 key 不允许（位置 ${m.index}）；确有需要请在 check.mjs 白名单登记前缀`)
			}
		}
	}
}

// ── 残留中文（仅迁移清单内的文件）──────────────────────────────
function stripLineComment(line) {
	// 行内注释剥离（粗暴但足够：词典 key 检查不要求精确解析）
	const idx = line.indexOf('//')
	return idx >= 0 ? line.slice(0, idx) : line
}

// 跨行注释剥离状态机：同时处理 /* */ 与 <!-- --> 两类块注释；
// 注释内容用等量换行占位，保持与原文的行号对齐
function stripBlockComments(src) {
	let out = ''
	let i = 0
	while (i < src.length) {
		const isHtml = src.startsWith('<!--', i)
		const isBlock = src.startsWith('/*', i)
		if (isHtml || isBlock) {
			const closeTok = isHtml ? '-->' : '*/'
			const end = src.indexOf(closeTok, i + closeTok.length)
			const seg = end < 0 ? src.slice(i) : src.slice(i, end + closeTok.length)
			out += '\n'.repeat((seg.match(/\n/g) || []).length)
			i = end < 0 ? src.length : end + closeTok.length
		} else {
			out += src[i]
			i++
		}
	}
	return out
}

function checkResidual(end, files) {
	const prefixes = MIGRATED[end]
	if (!prefixes.length) return
	const root = join(ROOT, 'web', end, 'src')
	for (const file of files) {
		const rel = relative(root, file).split(sep).join('/')
		if (!prefixes.some((p) => rel === p || rel.startsWith(p + '/') || rel.startsWith(p))) continue
		let raw = readFileSync(file, 'utf8')
		// docs 目录的 L('中文', 'English')：首参本来就是中文原文，残留扫描前剥离
		//（L() 参数合法性由 checkLFunc 单独校验）
		if (rel.startsWith('views/service/docs/')) {
			raw = raw.replace(/\bL\((['"])((?:[^\\]|\\.)*?)\1/g, 'L($1$1')
		}
		const rawLines = raw.split('\n')
		const cleaned = stripBlockComments(raw).split('\n')
		rawLines.forEach((_, i) => {
			const rawLine = rawLines[i]
			if (rawLine.includes('i18n-ignore:')) return // 显式豁免行
			const code = stripLineComment(cleaned[i] ?? '')
			if (zhRe.test(code)) err(`web/${end}/src/${rel}:${i + 1}`, '迁移后仍有残留中文（如属运营数据/正则等请加 // i18n-ignore: 原因）')
		})
	}
}

// ── en-US 值不得含中文 ──────────────────────────────────────────
function checkEnNoChinese(end, { en }) {
	for (const [k, v] of Object.entries(en)) {
		if (zhRe.test(v)) err(`web/${end} locales`, `en-US key "${k}" 的译文含中文："${v}"`)
	}
}

// ── L() 双语函数（仅 service/docs 目录用）───────────────────────
function checkLFunc(end, files) {
	const root = join(ROOT, 'web', end, 'src')
	for (const file of files) {
		const rel = relative(root, file).split(sep).join('/')
		if (!rel.startsWith('views/service/docs/')) continue
		const src = readFileSync(file, 'utf8')
		for (const m of src.matchAll(/\bL\(\s*'([^']*)'\s*,\s*'([^']*)'\s*\)/g)) {
			const [, zh, en] = m
			if (!zh.trim()) err(`web/${end}/src/${rel}`, 'L() 第一个参数（中文）为空')
			if (!en.trim()) err(`web/${end}/src/${rel}`, `L() 第二个参数（英文）为空：${zh}`)
			if (zhRe.test(en)) err(`web/${end}/src/${rel}`, `L() 英文参数含中文：${en}`)
		}
	}
}

// ── main ───────────────────────────────────────────────────────
const dicts = await loadDicts()
const fileLists = {}
for (const end of ENDS) {
	checkDictParity(end, dicts[end])
	checkEnNoChinese(end, dicts[end])
	const files = walk(join(ROOT, 'web', end, 'src'), [])
	fileLists[end] = files
	checkReferences(end, dicts[end], files)
	checkResidual(end, files)
	checkLFunc(end, files)
}

for (const w of warnings) console.warn('[warn]', w)
if (errors.length) {
	for (const e of errors) console.error('[error]', e)
	console.error(`\ni18n check 失败：${errors.length} 个错误`)
	process.exit(1)
}
const totalZh = ENDS.reduce((n, e) => n + Object.keys(dicts[e].zh).length, 0)
console.log(`i18n check 通过：两端共 ${totalZh} 条词条；迁移清单 admin=${MIGRATED.admin.length} tenant=${MIGRATED.tenant.length} 项`)
