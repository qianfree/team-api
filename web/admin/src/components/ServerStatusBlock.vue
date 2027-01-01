<script setup lang="ts">
/**
 * 侧边栏服务器状态信息块
 *
 * 分层展示：第一排 RPM / TPM 双行速率指标，第二排 CPU / 内存图标数值双列，
 * 第三排网速双色方向图标单元。
 * 数据来自轻量聚合端点 /admin/monitor/status-summary：CPU/内存/网速取自后端
 * 每分钟的采集快照，RPM/TPM 走 Redis 60 秒滑动窗口。60s 低频自动轮询 + 手动刷新
 * 按钮兜底。整块显隐由 AdminLayout 用户下拉菜单控制（v-if 卸载即停轮询），
 * 仅 monitor:view 权限可见，拉取失败静默保留上次数值。
 */
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { IconThunderbolt, IconArrowUp, IconArrowDown, IconRefresh } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { createPoller } from '@/composables/usePolling'
import { tr } from '@/i18n'

interface StatusSummary {
	available: boolean
	cpu_percent: number
	mem_percent: number
	mem_used_mb: number
	mem_total_mb: number
	rpm: number
	tpm: number
	net_sent_per_sec: number
	net_recv_per_sec: number
	collected_at?: string | null
}

const props = defineProps<{
	collapsed?: boolean
}>()

const summary = reactive<StatusSummary>({
	available: false,
	cpu_percent: 0,
	mem_percent: 0,
	mem_used_mb: 0,
	mem_total_mb: 0,
	rpm: 0,
	tpm: 0,
	net_sent_per_sec: 0,
	net_recv_per_sec: 0,
	collected_at: null,
})

async function fetchSummary() {
	try {
		const res: any = await request.get('/admin/monitor/status-summary', {
			_suppressErrorMsg: true,
		} as any)
		const data = res.data?.data
		if (!data) return
		Object.assign(summary, data)
	} catch {
		// 静默：状态块拉取失败不打扰用户，保留上一次数值
	}
}

// 页面隐藏时暂停轮询，恢复可见时续排；60s 低频自动轮询，手动刷新兜底。
// 组件由 AdminLayout 以 v-if 控制挂载：整块隐藏时随卸载自动停轮询
const POLL_INTERVAL_MS = 60000
const poller = createPoller(fetchSummary, POLL_INTERVAL_MS)

// --- 手动刷新：立即拉取并重置自动轮询周期，旋转动画至少可见 0.5s ---
const refreshing = ref(false)

async function manualRefresh() {
	if (refreshing.value) return
	refreshing.value = true
	try {
		await fetchSummary()
		await new Promise((resolve) => setTimeout(resolve, 500))
	} finally {
		refreshing.value = false
		// 重置自动轮询锚点：手动刷新后下一个自动周期从现在起算完整 60s
		poller.stop()
		poller.start()
	}
}

onMounted(() => {
	fetchSummary()
	poller.start()
})
onUnmounted(() => poller.stop())

// --- 展示派生 ---
// CPU/内存高负载阈值：≥90% 转紧急红（与侧栏 urgent 角标同色）
const HIGH_THRESHOLD = 90
const WARN_THRESHOLD = 80

function clampPercent(v: number): number {
	return Math.min(100, Math.max(0, Number.isFinite(v) ? v : 0))
}

const cpuPct = computed(() => Math.round(clampPercent(summary.cpu_percent)))
const memPct = computed(() => Math.round(clampPercent(summary.mem_percent)))
const cpuHigh = computed(() => cpuPct.value >= HIGH_THRESHOLD)
const memHigh = computed(() => memPct.value >= HIGH_THRESHOLD)
const memBarZone = computed(() =>
	memPct.value >= HIGH_THRESHOLD ? 'high' : memPct.value >= WARN_THRESHOLD ? 'warn' : 'normal',
)

/** 精简 GB 文本：去尾部 .0，≥100 取整，便于放进进度条上方 */
function fmtMemGB(mb: number): string {
	const gb = Math.max(0, Number.isFinite(mb) ? mb : 0) / 1024
	if (gb >= 100) return Math.round(gb).toString()
	const s = gb.toFixed(1)
	return s.endsWith('.0') ? s.slice(0, -2) : s
}

const memUsageText = computed(() => `${fmtMemGB(summary.mem_used_mb)}/${fmtMemGB(summary.mem_total_mb)}G`)

const cpuTip = computed(() => tr('layout.serverStatus.cpuTip', { pct: cpuPct.value }))
const memTip = computed(() => {
	const used = (summary.mem_used_mb / 1024).toFixed(1)
	const total = (summary.mem_total_mb / 1024).toFixed(1)
	return tr('layout.serverStatus.memTip', { used, total, pct: memPct.value })
})

/**
 * 网速格式化：compact 模式用于折叠态（↑1.2M），完整模式用于展开态（↑ 1.2 MB/s）
 */
function fmtRate(bytesPerSec: number, compact = false): string {
	if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) return compact ? '0' : '0 B/s'
	const units = compact ? ['B', 'K', 'M', 'G'] : ['B/s', 'KB/s', 'MB/s', 'GB/s']
	let v = bytesPerSec
	let i = 0
	while (v >= 1024 && i < units.length - 1) {
		v /= 1024
		i++
	}
	const text = v >= 100 || i === 0 ? Math.round(v).toString() : v.toFixed(1)
	return compact ? `${text}${units[i]}` : `${text} ${units[i]}`
}

const blockTip = computed(() =>
	summary.collected_at ? tr('layout.serverStatus.snapshotAt', { time: summary.collected_at }) : tr('layout.serverStatus.noDataYet'),
)

/**
 * 紧凑数字格式化（RPM / TPM 共用）：输出最多 4~5 字符，避免大数撑破容器
 * 例：999 → 999，1_234 → 1.2K，99_950 → 100K，999_500 → 1.0M，1_500_000_000 → 1.5B
 */
function fmtCompact(v: number): string {
	if (!Number.isFinite(v) || v <= 0) return '0'
	const n = Math.round(v)
	if (n < 1_000) return n.toString()
	const units = ['K', 'M', 'B', 'T']
	let scaled = n / 1_000
	let idx = 0
	while (idx < units.length - 1 && scaled >= 999.5) {
		scaled /= 1_000
		idx++
	}
	if (scaled >= 99.95) {
		return `${Math.round(scaled)}${units[idx]}`
	}
	return `${scaled.toFixed(1)}${units[idx]}`
}

const rpmTip = computed(() => tr('layout.serverStatus.rpmTip', { n: (Number(summary.rpm) || 0).toLocaleString() }))
const tpmTip = computed(() => tr('layout.serverStatus.tpmTip', { n: (Number(summary.tpm) || 0).toLocaleString() }))
</script>

<template>
	<div class="svstat" :class="{ 'svstat--collapsed': props.collapsed }" :title="blockTip">
		<div class="svstat__head">
				<span class="svstat__head-label">{{ tr('layout.serverStatus.title') }}</span>
			<span class="svstat__head-right">
				<button
					type="button"
					class="svstat__refresh"
					:class="{ 'svstat__refresh--spinning': refreshing }"
					:title="tr('layout.serverStatus.refresh')"
					:disabled="refreshing"
					@click="manualRefresh"
				>
					<IconRefresh />
				</button>
			</span>
		</div>

		<template v-if="summary.available">
			<!-- 第一排：RPM / TPM 双行速率指标（第一行 RPM，第二行 TPM） -->
			<div class="svstat__rates" :class="{ 'svstat__rates--collapsed': props.collapsed }">
				<div class="svstat__rate" :title="rpmTip">
					<div class="svstat__rate-label">
						<IconThunderbolt class="svstat__rate-icon" />
						<span class="svstat__rate-unit">RPM</span>
					</div>
					<span class="svstat__rate-num">{{ fmtCompact(summary.rpm) }}</span>
				</div>
				<div class="svstat__rate" :title="tpmTip">
					<div class="svstat__rate-label">
						<!-- 六边形代币造型：Arco 无令牌类图标，内联 SVG（六边形描边+中心实心圆，currentColor 跟随配色） -->
						<svg class="svstat__rate-icon svstat__rate-icon--tpm" viewBox="0 0 24 24" fill="none" aria-hidden="true">
							<path d="M12 3l7.79 4.5v9L12 21l-7.79-4.5v-9L12 3z" stroke="currentColor" stroke-width="2" stroke-linejoin="round" />
							<circle cx="12" cy="12" r="3.2" fill="currentColor" />
						</svg>
						<span class="svstat__rate-unit">TPM</span>
					</div>
					<span class="svstat__rate-num">{{ fmtCompact(summary.tpm) }}</span>
				</div>
			</div>

			<!-- 第二排：CPU / 内存（左侧图标 + 右侧百分比数值） -->
			<div class="svstat__sys" :class="{ 'svstat__sys--collapsed': props.collapsed }">
				<div class="svstat__sys-cell" :title="cpuTip">
					<!-- CPU 速度仪表盘图标 -->
					<svg
						class="svstat__sys-icon svstat__sys-icon--cpu"
						:class="{ 'svstat__sys-icon--high': cpuHigh }"
						viewBox="0 0 24 24"
						fill="none"
						aria-hidden="true"
					>
						<path d="M5.64 18.36a9 9 0 1 1 12.72 0" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
						<path d="M12 13l4.2-4.2" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
						<circle cx="12" cy="13" r="1.8" fill="currentColor" />
					</svg>
					<span class="svstat__sys-val" :class="{ 'svstat__sys-val--high': cpuHigh }">{{ cpuPct }}%</span>
				</div>
				<div class="svstat__sys-cell svstat__sys-cell--mem" :title="memTip">
					<!-- 内存条图标：双颗粒 + 带防呆槽的金手指引脚 -->
					<svg
						class="svstat__sys-icon svstat__sys-icon--mem"
						:class="{ 'svstat__sys-icon--high': memHigh }"
						viewBox="0 0 24 24"
						fill="none"
						aria-hidden="true"
					>
						<rect x="2" y="5" width="20" height="10" rx="2" stroke="currentColor" stroke-width="2" />
						<rect x="5.5" y="8" width="4.5" height="4" rx="0.6" fill="currentColor" />
						<rect x="14" y="8" width="4.5" height="4" rx="0.6" fill="currentColor" />
						<path d="M6 15v4M9.5 15v4M14.5 15v4M18 15v4" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
					</svg>
					<div class="svstat__mem-mid">
						<span class="svstat__mem-gb">{{ memUsageText }}</span>
						<span class="svstat__mem-track">
							<i
								class="svstat__mem-fill"
								:class="`svstat__mem-fill--${memBarZone}`"
								:style="{ width: memPct + '%' }"
							></i>
						</span>
					</div>
					<span class="svstat__sys-val svstat__mem-pct" :class="{ 'svstat__sys-val--high': memHigh }">{{ memPct }}%</span>
				</div>
			</div>

			<!-- 第三排：网速上下行双色单元 -->
			<div class="svstat__net">
				<div class="svstat__net-cell" :title="tr('layout.serverStatus.netUp')">
					<IconArrowUp class="svstat__net-icon svstat__net-icon--up" />
					<span class="svstat__net-val">{{ fmtRate(summary.net_sent_per_sec, props.collapsed) }}</span>
				</div>
				<div class="svstat__net-cell" :title="tr('layout.serverStatus.netDown')">
					<IconArrowDown class="svstat__net-icon svstat__net-icon--down" />
					<span class="svstat__net-val">{{ fmtRate(summary.net_recv_per_sec, props.collapsed) }}</span>
				</div>
			</div>
		</template>
			<div v-else class="svstat__empty">{{ props.collapsed ? '--' : tr('layout.serverStatus.empty') }}</div>
	</div>
</template>

<style scoped>
/* 侧栏两主题下均为深色导航，全部取 --ta-sidebar-* 变量（不随页面主题翻黑） */
.svstat {
	position: relative;
	flex-shrink: 0;
	margin: 6px 8px 8px;
	padding: 10px 10px 8px;
	/* 面板底：微弱青绿顶光 + 蓝图网格纹理，营造监控终端质感 */
	background-color: rgba(255, 255, 255, 0.03);
	background-image:
		linear-gradient(180deg, rgba(20, 184, 166, 0.06), transparent 40%),
		linear-gradient(rgba(148, 163, 184, 0.05) 1px, transparent 1px),
		linear-gradient(90deg, rgba(148, 163, 184, 0.05) 1px, transparent 1px);
	background-size: 100% 100%, 14px 14px, 14px 14px;
	border: 1px solid var(--ta-sidebar-divider);
	border-radius: 8px;
}

/* 顶部青绿过渡光线：叠在描边上，从透明渐入渐出，提示这里是菜单→状态区的分界 */
.svstat::before {
	content: '';
	position: absolute;
	top: -1px;
	left: 12%;
	right: 12%;
	height: 1px;
	background: linear-gradient(90deg, transparent, rgba(94, 234, 212, 0.45), transparent);
}

/* 菜单→状态区的渐隐过渡：菜单末尾内容淡入侧栏底色；pointer-events 穿透不影响滚动 */
.svstat::after {
	content: '';
	position: absolute;
	left: 0;
	right: 0;
	bottom: 100%;
	height: 24px;
	background: linear-gradient(to bottom, transparent, var(--ta-sidebar-bg));
	pointer-events: none;
}

/* --- 标题行 --- */
.svstat__head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin-bottom: 6px;
}

.svstat__head-label {
	font-size: 11px;
	font-weight: 500;
	color: var(--ta-sidebar-text-muted);
	letter-spacing: 0.06em;
	white-space: nowrap;
}

.svstat__head-right {
	display: inline-flex;
	align-items: center;
	gap: 6px;
}

/* 手动刷新按钮：hover 提亮，拉取中图标旋转并禁用重复点击 */
.svstat__refresh {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 18px;
	height: 18px;
	padding: 0;
	border: none;
	border-radius: 4px;
	background: transparent;
	color: var(--ta-sidebar-icon);
	cursor: pointer;
	transition: color 0.2s ease, background 0.2s ease;
}

.svstat__refresh:hover:not(:disabled) {
	color: var(--ta-sidebar-hover-text);
	background: var(--ta-sidebar-hover-bg);
}

.svstat__refresh:disabled {
	cursor: default;
}

.svstat__refresh :deep(svg) {
	width: 12px;
	height: 12px;
}

.svstat__refresh--spinning {
	color: var(--ta-sidebar-hover-text);
}

.svstat__refresh--spinning :deep(svg) {
	animation: svstat-spin 0.8s linear infinite;
}

@keyframes svstat-spin {
	from {
		transform: rotate(0deg);
	}
	to {
		transform: rotate(360deg);
	}
}

/* --- 第一排：RPM / TPM 双行速率指标 --- */
.svstat__rates {
	display: flex;
	flex-direction: column;
	gap: 6px;
	margin-top: 2px;
}

.svstat__rates--collapsed {
	align-items: center;
	gap: 3px;
	width: 100%;
	padding: 0 4px;
	box-sizing: border-box;
	margin-top: 0;
}

.svstat__rate {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 8px;
	min-width: 0;
	overflow: hidden;
}

.svstat__rate-label {
	display: flex;
	align-items: center;
	gap: 5px;
	flex-shrink: 0;
}

.svstat__rate-icon {
	width: 13px;
	height: 13px;
	color: #5eead4;
	flex-shrink: 0;
}

/* TPM 用天蓝区分吞吐维度 */
.svstat__rate-icon--tpm {
	color: #7dd3fc;
}

.svstat__rate-num {
	font-size: 14px;
	font-weight: 700;
	line-height: 1.1;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
}

.svstat__rate-unit {
	font-size: 11px;
	font-weight: 500;
	line-height: 1;
	letter-spacing: 0.06em;
	color: var(--ta-sidebar-text-muted);
	white-space: nowrap;
}

/* --- 第二排：CPU（图标+百分比） + 内存（图标+用量进度条+百分比），与下方网速严格 1:1 垂直对齐 --- */
.svstat__sys {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	align-items: center;
	gap: 8px;
	margin-top: 8px;
	padding-top: 8px;
	border-top: 1px solid var(--ta-sidebar-divider);
}

.svstat__sys--collapsed {
	display: flex;
	flex-direction: column;
	justify-content: center;
	gap: 3px;
	width: 100%;
	margin-top: 0;
	padding: 0 4px;
	box-sizing: border-box;
	border-top: none;
}

.svstat__sys-cell {
	display: flex;
	align-items: center;
	gap: 5px;
	min-width: 0;
	overflow: hidden;
}

.svstat__sys-cell--mem {
	gap: 3px;
}

.svstat__sys-icon {
	width: 14px;
	height: 14px;
	flex-shrink: 0;
}

.svstat__sys-icon--cpu {
	color: #5eead4;
}

.svstat__sys-icon--mem {
	color: #7dd3fc;
}

.svstat__sys-icon--high {
	color: #f53f3f;
}

.svstat__sys-val {
	font-size: 13px;
	font-weight: 700;
	line-height: 1.1;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
}

.svstat__sys-val--high {
	color: #f53f3f;
}

.svstat__mem-mid {
	flex: 1;
	min-width: 0;
	display: flex;
	flex-direction: column;
	gap: 3px;
}

.svstat__mem-gb {
	font-size: 9px;
	line-height: 1;
	color: var(--ta-sidebar-text-muted);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
	text-align: center;
}

.svstat__mem-track {
	display: block;
	width: 100%;
	height: 3px;
	border-radius: 999px;
	background: var(--ta-sidebar-badge-bg);
	overflow: hidden;
}

.svstat__mem-fill {
	display: block;
	height: 100%;
	border-radius: 999px;
	transition: width 0.5s ease;
}

.svstat__mem-fill--normal {
	background: linear-gradient(90deg, #38bdf8, #7dd3fc);
}

.svstat__mem-fill--warn {
	background: linear-gradient(90deg, #f59e0b, #fbbf24);
}

.svstat__mem-fill--high {
	background: linear-gradient(90deg, #f87171, #f53f3f);
}

.svstat__mem-pct {
	flex-shrink: 0;
	font-size: 10.5px;
	font-weight: 600;
}

/* --- 第三排：网速双色单元 --- */
.svstat__net {
	display: grid;
	grid-template-columns: repeat(2, minmax(0, 1fr));
	gap: 8px;
	margin-top: 8px;
	padding-top: 8px;
	border-top: 1px solid var(--ta-sidebar-divider);
}

.svstat__net-cell {
	display: flex;
	align-items: center;
	gap: 4px;
	flex: 1;
	min-width: 0;
}

.svstat__net-icon {
	width: 12px;
	height: 12px;
	flex-shrink: 0;
}

.svstat__net-icon--up {
	color: #5eead4;
}

.svstat__net-icon--down {
	color: #7dd3fc;
}

.svstat__net-val {
	font-size: 11px;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}

.svstat__empty {
	font-size: 11px;
	color: var(--ta-sidebar-text-muted);
	padding: 4px 0;
}

/* --- 折叠态（64px）：纵向紧凑，RPM/TPM + CPU/内存 + 网速 --- */
.svstat--collapsed {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 6px;
	margin: 0 0 8px;
	padding: 10px 0 8px;
	background: none;
	border: none;
	border-radius: 0;
}

.svstat--collapsed::before {
	left: 25%;
	right: 25%;
}

.svstat--collapsed .svstat__head {
	display: none;
}

.svstat--collapsed .svstat__rate {
	max-width: 100%;
	justify-content: center;
	gap: 3px;
}

.svstat--collapsed .svstat__rate-icon {
	width: 10px;
	height: 10px;
}

.svstat--collapsed .svstat__rate-num {
	font-size: 11px;
	line-height: 1;
}

.svstat--collapsed .svstat__rate-unit {
	display: none;
}

.svstat--collapsed .svstat__sys-cell {
	max-width: 100%;
	justify-content: center;
	gap: 3px;
}

.svstat--collapsed .svstat__sys-cell--mem {
	gap: 3px;
}

.svstat--collapsed .svstat__sys-icon {
	width: 11px;
	height: 11px;
}

.svstat--collapsed .svstat__sys-val {
	font-size: 11px;
	line-height: 1;
}

.svstat--collapsed .svstat__mem-mid {
	display: none;
}

.svstat--collapsed .svstat__net {
	display: flex;
	justify-content: center;
	margin-top: 0;
	padding-top: 0;
	border-top: none;
}

.svstat--collapsed .svstat__net-cell {
	flex: none;
}

.svstat--collapsed .svstat__net-val {
	font-size: 10px;
	color: var(--ta-sidebar-text-muted);
}

/* 动效降噪：用户偏好减少动画时关闭刷新旋转与进度过渡 */
@media (prefers-reduced-motion: reduce) {
	.svstat__refresh--spinning :deep(svg) {
		animation: none;
	}
	.svstat__mem-fill {
		transition: none;
	}
}
</style>
