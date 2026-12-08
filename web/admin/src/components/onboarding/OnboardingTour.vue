<script setup lang="ts">
/**
 * 新手引导（聚光高亮式）：基于 driver.js 的跨页面步骤引导。
 *
 * 设计要点：
 * - 无 element 的步骤显示为屏幕居中气泡（欢迎页 / 收尾页）；
 *   带锚点的步骤高亮真实按钮（data-tour 属性，见 ModelsPage / ModelGroupsPage / ChannelsPage）。
 * - 跨页翻步：onNextClick/onPrevClick 里先 router.push 到目标路由，
 *   driver 的 waitForElement 会轮询等待新页面锚点出现后再高亮，天然规避路由切换竞态。
 * - 权限过滤：无 model:view / channel:view 的账号自动裁掉对应步骤。
 * - 任意结束（完成 / ✕ / ESC / 点遮罩 / 组件卸载）都记为“看过了”，之后只从用户下拉菜单重开。
 */
import { ref, watch, onUnmounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { driver, type Driver, type DriveStep } from 'driver.js'
// 注意：包的 exports 只暴露了带 dist 前缀的 CSS 子路径
import 'driver.js/dist/driver.css'
import { useOnboarding } from '@/composables/useOnboarding'
import { usePermission } from '@/composables/usePermission'

const DOCS_URL = 'https://docs.team-api.net'

const router = useRouter()
const route = useRoute()
const { guideVisible, closeGuide, markDismissed } = useOnboarding()
const { can } = usePermission()

let driverObj: Driver | null = null
// 当前这轮引导实际使用的步骤（按权限裁剪后），progressText 的 total 以它为准
const activeSteps = ref<DriveStep[]>([])
const running = ref(false)

interface StepData {
	routeName?: string
}

function buildSteps(): DriveStep[] {
	const canModel = can('model:view')
	const canChannel = can('channel:view')

	const welcome: DriveStep = {
		popover: {
			title: '欢迎使用管理后台',
			description:
				'接下来带你用 5 步打通「模型接入」主流程：\n\n' +
				'1. 添加模型并设置价格\n' +
				'2. 将模型加入默认分组\n' +
				'3. 添加渠道并配置可用模型\n' +
				'4. 测试模型可用性\n' +
				'5. 租户端调用验证\n\n' +
				'点击「下一步」开始。随时可点右上角 ✕ 或按 ESC 退出，之后可在右上角头像菜单 →「使用引导」重新打开。',
		},
	}

	const modelStep: DriveStep = {
		element: '[data-tour="models-create"]',
		data: { routeName: 'AdminModels' },
		popover: {
			title: '添加模型并设置价格',
			description:
				'点击「新建模型」创建模型；创建后在列表行点「定价」设置价格' +
				'（支持按量 / 按次 / 按秒 / 公式，可一键拉取官方价格参考）。\n' +
				'模型基础价是价格查询链的兜底（租户独立价 > 套餐价 > 基础价），务必配置。',
		},
	}

	const groupStep: DriveStep = {
		element: '[data-tour="groups-create"]',
		data: { routeName: 'AdminModelGroups' },
		popover: {
			title: '将模型加入默认分组',
			description:
				'若还没有默认分组：点「创建分组」并打开「设为新租户默认分组」开关；\n' +
				'然后在分组卡片上点「配置模型」，勾选上一步创建的模型并保存。\n' +
				'⚠ 默认分组内没有模型时，新注册租户将无法使用任何模型。',
		},
	}

	const channelStep: DriveStep = {
		element: '[data-tour="channels-create"]',
		data: { routeName: 'AdminChannels' },
		popover: {
			title: '添加渠道并配置可用模型',
			description:
				'点「创建渠道」填写渠道类型、Base URL、API Key；\n' +
				'创建后进入渠道详情，点「添加模型能力」建立「平台模型名 ↔ 上游模型名」映射' +
				'（可「从上游获取」直接点选）。',
		},
	}

	const testStep: DriveStep = {
		// 测试按钮在渠道列表行内、随数据动态渲染，不稳定锚定，用居中气泡说明
		data: { routeName: 'AdminChannels' },
		popover: {
			title: '测试模型可用性',
			description:
				'在渠道列表行点「检测」，或在渠道详情中点每条模型能力旁的「测试」，验证渠道 Key 与模型映射是否正确。\n' +
				'测试失败时可「重置健康状态」后重新排查。',
		},
	}

	const finalStep: DriveStep = {
		popover: {
			title: '租户端调用验证',
			description:
				'配置完成后，租户在租户控制台「API 密钥」页创建 Key，即可通过 /v1/*（OpenAI 兼容）、' +
				'/v1beta/*（Gemini 兼容）端点调用模型。\n' +
				'租户端的「API 文档」与「Playground」页面可直接自测连通性。',
			// 收尾气泡里注入「帮助文档」外链
			onPopoverRender: (popover) => {
				if (popover.description.querySelector('.ta-tour-docs')) return
				const link = document.createElement('a')
				link.className = 'ta-tour-docs'
				link.href = DOCS_URL
				link.target = '_blank'
				link.rel = 'noopener noreferrer'
				link.textContent = '查看帮助文档 →'
				const wrap = document.createElement('div')
				wrap.className = 'ta-tour-docs-wrap'
				wrap.appendChild(link)
				popover.description.appendChild(wrap)
			},
		},
	}

	const steps = [welcome]
	if (canModel) steps.push(modelStep, groupStep)
	if (canChannel) steps.push(channelStep, testStep)
	steps.push(finalStep)
	return steps
}

/** 翻步前先保证落在目标路由上；已在目标页则不动（手动重开时可能正停在某个步骤页） */
function navigateForStep(step: DriveStep): void {
	const routeName = (step.data as StepData | undefined)?.routeName
	if (routeName && route.name !== routeName) {
		router.push({ name: routeName })
	}
}

function goNext(): void {
	if (!driverObj) return
	const idx = driverObj.getActiveIndex() ?? 0
	const next = activeSteps.value[idx + 1]
	if (!next) {
		driverObj.destroy()
		return
	}
	navigateForStep(next)
	driverObj.moveTo(idx + 1)
}

function goPrev(): void {
	if (!driverObj) return
	const idx = driverObj.getActiveIndex() ?? 0
	const prev = activeSteps.value[idx - 1]
	if (!prev) return
	navigateForStep(prev)
	driverObj.moveTo(idx - 1)
}

function startTour(): void {
	if (running.value) return
	running.value = true
	activeSteps.value = buildSteps()
	driverObj = driver({
		steps: activeSteps.value,
		// 跨页翻步时新页面锚点要等路由切换 + 组件挂载后才出现
		waitForElement: 5000,
		showProgress: true,
		progressText: '{{current}} / {{total}}',
		nextBtnText: '下一步',
		prevBtnText: '上一步',
		doneBtnText: '完成',
		allowClose: true,
		overlayClickBehavior: 'close',
		// 引导期间阻断页面交互，用户通过「下一步」推进；真实操作等引导结束后进行
		disableActiveInteraction: true,
		stagePadding: 8,
		stageRadius: 8,
		popoverClass: 'ta-tour-popover',
		onNextClick: goNext,
		onPrevClick: goPrev,
		onDestroyed: () => {
			// 完成 / ✕ / ESC / 点遮罩 / 组件卸载，一律视为“看过了”
			driverObj = null
			running.value = false
			markDismissed()
			closeGuide()
		},
	})
	driverObj.drive()
}

watch(guideVisible, (visible) => {
	if (visible) startTour()
})

onUnmounted(() => {
	driverObj?.destroy()
})
</script>

<template>
	<!-- 无 UI 的控制器组件：气泡与遮罩由 driver.js 挂到 body 下 -->
</template>

<style>
/* 气泡挂在 body 下，样式必须全局（非 scoped）；配色走项目 token，明暗主题自动适配 */
.ta-tour-popover {
	background-color: var(--ta-bg-card, #fff);
	color: var(--ta-text-primary, #2d2d2d);
	max-width: 380px;
	padding: 16px 18px;
	border: 1px solid var(--ta-border-light, transparent);
	border-radius: 10px;
	box-shadow: var(--ta-shadow-card, 0 4px 16px rgba(0, 0, 0, 0.2));
}

.ta-tour-popover .driver-popover-arrow {
	border-color: var(--ta-bg-card, #fff);
}

.ta-tour-popover .driver-popover-title {
	font-size: 15px;
	font-weight: 600;
	line-height: 1.5;
}

.ta-tour-popover .driver-popover-description {
	font-size: 13px;
	line-height: 1.75;
	color: var(--ta-text-secondary, inherit);
	white-space: pre-line;
}

.ta-tour-popover .driver-popover-progress-text {
	color: var(--ta-text-weakest, #727272);
	font-size: 12px;
}

.ta-tour-popover .driver-popover-close-btn {
	color: var(--ta-text-weakest, #969799);
}

.ta-tour-popover .driver-popover-close-btn:hover,
.ta-tour-popover .driver-popover-close-btn:focus-visible {
	color: var(--ta-text-primary, #2d2d2d);
}

.ta-tour-popover .driver-popover-footer-btn {
	color: var(--ta-text-primary, #2d2d2d);
	background-color: transparent;
	border: 1px solid var(--ta-border, #ccc);
	border-radius: 6px;
	padding: 4px 12px;
	font-size: 12.5px;
	transition: background-color 0.2s;
}

.ta-tour-popover .driver-popover-footer-btn:hover,
.ta-tour-popover .driver-popover-footer-btn:focus-visible {
	background-color: var(--ta-bg-secondary, #f7f7f7);
	border-color: var(--ta-border, #ccc);
}

.ta-tour-popover .driver-popover-next-btn {
	background-color: rgb(var(--primary-6, 22, 93, 255));
	border-color: rgb(var(--primary-6, 22, 93, 255));
	color: #fff;
}

.ta-tour-popover .driver-popover-next-btn:hover,
.ta-tour-popover .driver-popover-next-btn:focus-visible {
	background-color: rgb(var(--primary-5, 59, 124, 255));
	border-color: rgb(var(--primary-5, 59, 124, 255));
}

.ta-tour-docs-wrap {
	margin-top: 8px;
}

.ta-tour-docs {
	color: rgb(var(--primary-6, 22, 93, 255));
	font-size: 13px;
	text-decoration: none;
}

.ta-tour-docs:hover {
	text-decoration: underline;
}
</style>
