<script setup lang="ts">
/**
 * 侧边栏服务器状态信息块（仪表盘式混合布局）
 *
 * 分层展示：第一排 CPU 半圆速度表盘 + 内存液位水波球，第二排 RPM/TPM 双速率指标
 * + RPM 历史迷你柱状图，网速以双色方向图标单元收尾。
 * 数据来自轻量聚合端点 /admin/monitor/status-summary：CPU/内存/网速取自后端
 * 每分钟的采集快照，RPM 走 Redis 60 秒滑动窗口。60s 低频自动轮询 + 手动刷新
 * 按钮兜底。整块显隐由 AdminLayout 用户下拉菜单控制（v-if 卸载即停轮询），
 * 仅 monitor:view 权限可见，拉取失败静默保留上次数值。
 */
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { IconThunderbolt, IconArrowUp, IconArrowDown, IconRefresh } from '@arco-design/web-vue/es/icon'
import request from '@/utils/request'
import { createPoller } from '@/composables/usePolling'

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

// RPM 客户端历史（最近 N 次轮询），驱动迷你柱状图——真实数据带来的律动感
const RPM_SPARK_SLOTS = 12
const rpmHistory = ref<number[]>([])

async function fetchSummary() {
	try {
		const res: any = await request.get('/admin/monitor/status-summary', {
			_suppressErrorMsg: true,
		} as any)
		const data = res.data?.data
		if (!data) return
		Object.assign(summary, data)
		rpmHistory.value = [...rpmHistory.value, Number(data.rpm) || 0].slice(-RPM_SPARK_SLOTS)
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

function clampPercent(v: number): number {
	return Math.min(100, Math.max(0, Number.isFinite(v) ? v : 0))
}

// 环形仪表周长（viewBox 60、半径 26），dashoffset = 周长 × (1 - 百分比)
const RING_CIRC = 2 * Math.PI * 26

// 半表盘几何：viewBox 120×58，圆心 (60,52)，半径 44，弧从正左到正右
const DIAL_LEN = Math.PI * 44

// 表盘刻度：9 根，均匀覆盖 0% ~ 100%（-90° = 指向正左 = 0%）
const DIAL_TICKS = Array.from({ length: 9 }, (_, i) => -90 + i * 22.5)

interface Gauge {
	key: string
	label: string
	pct: number
	text: string
	high: boolean
	fromColor: string
	toColor: string
	tip: string
	// 环形仪表用
	ringDash: number
	// 半表盘用：指针角度（-90° = 0%，+90° = 100%）与值弧偏移
	needleDeg: number
	dialDash: number
}

// CPU 与内存仪表：正常态分别用青绿/天蓝渐变区分维度，高负载统一转红
const gauges = computed<Gauge[]>(() => {
	const cpuPct = clampPercent(summary.cpu_percent)
	const memPct = clampPercent(summary.mem_percent)
	const memUsedGB = (summary.mem_used_mb / 1024).toFixed(1)
	const memTotalGB = (summary.mem_total_mb / 1024).toFixed(1)
	return [
		{
			key: 'cpu',
			label: 'CPU',
			pct: cpuPct,
			text: Math.round(cpuPct).toString(),
			high: cpuPct >= HIGH_THRESHOLD,
			fromColor: cpuPct >= HIGH_THRESHOLD ? '#f87f7f' : '#2dd4bf',
			toColor: cpuPct >= HIGH_THRESHOLD ? '#f53f3f' : '#5eead4',
			tip: `CPU 使用率 ${Math.round(cpuPct)}%`,
			ringDash: RING_CIRC * (1 - cpuPct / 100),
			needleDeg: -90 + 1.8 * cpuPct,
			dialDash: DIAL_LEN * (1 - cpuPct / 100),
		},
		{
			key: 'mem',
			label: '内存',
			pct: memPct,
			text: Math.round(memPct).toString(),
			high: memPct >= HIGH_THRESHOLD,
			fromColor: memPct >= HIGH_THRESHOLD ? '#f87f7f' : '#38bdf8',
			toColor: memPct >= HIGH_THRESHOLD ? '#f53f3f' : '#7dd3fc',
			tip: `内存 ${memUsedGB} / ${memTotalGB} GB`,
			ringDash: RING_CIRC * (1 - memPct / 100),
			needleDeg: -90 + 1.8 * memPct,
			dialDash: DIAL_LEN * (1 - memPct / 100),
		},
	]
})

// 内存竖向容量条填充色区：≥90% 红、≥80% 琥珀、其余青绿
const AMBER_THRESHOLD = 80
const memZone = computed(() => {
	const pct = gauges.value[1].pct
	return pct >= HIGH_THRESHOLD ? 'red' : pct >= AMBER_THRESHOLD ? 'amber' : 'teal'
})

const memGBText = computed(() => {
	const used = (summary.mem_used_mb / 1024).toFixed(1)
	const total = (summary.mem_total_mb / 1024).toFixed(1)
	return `${used} / ${total} GB`
})

// 迷你柱状图高度（10% ~ 100%，按历史最大值归一化），无历史时保持静默低桩
const sparkBars = computed<number[]>(() => {
	const history = rpmHistory.value
	const max = Math.max(...history, 1)
	return history.map((v) => Math.max(10, Math.round((v / max) * 100)))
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
	summary.collected_at ? `快照时间 ${summary.collected_at}` : '服务启动后首次采集完成前暂无数据',
)

/**
 * TPM 缩写格式化：45.2K / 1.2M（大数在半宽单元里放不下完整数字）
 */
function fmtTokens(v: number): string {
	if (!Number.isFinite(v) || v <= 0) return '0'
	if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(1)}M`
	if (v >= 100_000) return `${Math.round(v / 1_000)}K`
	if (v >= 1_000) return `${(v / 1_000).toFixed(1)}K`
	return Math.round(v).toString()
}
</script>

<template>
	<div class="svstat" :class="{ 'svstat--collapsed': props.collapsed }" :title="blockTip">
		<div class="svstat__head">
			<span class="svstat__head-label">服务器状态</span>
			<span class="svstat__head-right">
				<button
					type="button"
					class="svstat__refresh"
					:class="{ 'svstat__refresh--spinning': refreshing }"
					title="手动刷新"
					:disabled="refreshing"
					@click="manualRefresh"
				>
					<IconRefresh />
				</button>
			</span>
		</div>

		<template v-if="summary.available">
			<!-- 第一排（展开态）：CPU 半圆速度表盘 + 内存竖向容量条 -->
			<div v-if="!props.collapsed" class="svstat__row1">
				<div class="svstat__dial-block" :title="gauges[0].tip">
					<svg class="svstat__dial" viewBox="0 0 120 58">
					<defs>
						<linearGradient id="svstat-dial-grad" x1="0%" y1="0%" x2="100%" y2="0%">
							<stop offset="0%" :stop-color="gauges[0].fromColor" />
							<stop offset="100%" :stop-color="gauges[0].toColor" />
						</linearGradient>
					</defs>
					<!-- 底轨 -->
					<path class="svstat__dial-track" d="M 16 52 A 44 44 0 0 1 104 52" />
					<!-- 危险区（90%~100% 红线） -->
					<path class="svstat__dial-danger" d="M 101.8 38.4 A 44 44 0 0 1 104 52" />
					<!-- 值弧：dashoffset 控制填充比例 -->
					<path
						class="svstat__dial-value"
						d="M 16 52 A 44 44 0 0 1 104 52"
						stroke="url(#svstat-dial-grad)"
						:stroke-dasharray="DIAL_LEN"
						:stroke-dashoffset="gauges[0].dialDash"
					/>
					<!-- 刻度 -->
					<g class="svstat__dial-ticks">
						<line
							v-for="a in DIAL_TICKS"
							:key="a"
							x1="60"
							y1="15"
							x2="60"
							y2="10"
							:transform="`rotate(${a} 60 52)`"
						/>
					</g>
					<!-- 指针：弹簧曲线过渡，落位带轻微过冲回弹，模拟速度表质感 -->
					<g class="svstat__dial-needle" :style="{ transform: `rotate(${gauges[0].needleDeg}deg)` }">
						<line x1="60" y1="52" x2="60" y2="23" />
					</g>
					<circle class="svstat__dial-pivot" cx="60" cy="52" r="3" />
				</svg>
					<div class="svstat__dial-readout">
						<span class="svstat__dial-num" :class="{ 'svstat__dial-num--high': gauges[0].high }">{{ gauges[0].text }}<i>%</i></span>
					</div>
				</div>

				<!-- 内存液位水波球：水面高度=使用率，双层波浪旋转涌动，数值嵌在球心 -->
				<div class="svstat__mem" :title="gauges[1].tip">
					<div class="svstat__ball" :class="`svstat__ball--${memZone}`">
						<div class="svstat__ball-water" :style="{ height: gauges[1].pct + '%' }">
							<i class="svstat__ball-wave svstat__ball-wave--back"></i>
							<i class="svstat__ball-wave"></i>
						</div>
						<span class="svstat__ball-gloss"></span>
						<div class="svstat__ball-info">
							<span class="svstat__ball-pct" :class="{ 'svstat__ball-pct--high': gauges[1].high }">{{ gauges[1].text }}<i>%</i></span>
							<span class="svstat__ball-gb">{{ memGBText }}</span>
						</div>
					</div>
				</div>
			</div>

			<!-- 折叠态（64px）：双迷你环形仪表 -->
			<div v-else class="svstat__gauges">
				<div v-for="g in gauges" :key="g.key" class="svstat__gauge" :title="g.tip">
					<div class="svstat__ring-wrap">
						<svg class="svstat__ring" viewBox="0 0 60 60">
							<defs>
								<linearGradient :id="`svstat-grad-${g.key}`" x1="0%" y1="0%" x2="100%" y2="100%">
									<stop offset="0%" :stop-color="g.fromColor" />
									<stop offset="100%" :stop-color="g.toColor" />
								</linearGradient>
							</defs>
							<circle class="svstat__ring-track" cx="30" cy="30" r="26" />
							<circle
								class="svstat__ring-bar"
								cx="30"
								cy="30"
								r="26"
								:stroke="`url(#svstat-grad-${g.key})`"
								:stroke-dasharray="RING_CIRC"
								:stroke-dashoffset="g.ringDash"
							/>
						</svg>
						<span class="svstat__ring-num">{{ g.text }}<i class="svstat__ring-unit">%</i></span>
					</div>
				</div>
			</div>

			<!-- 第二排：RPM / TPM 双速率指标 -->
			<div class="svstat__rates" :class="{ 'svstat__rates--collapsed': props.collapsed }">
				<div class="svstat__rate" title="最近 60 秒请求数（全平台）">
					<IconThunderbolt class="svstat__rate-icon" />
					<span class="svstat__rate-num">{{ summary.rpm }}</span>
					<span class="svstat__rate-unit">RPM</span>
				</div>
				<div class="svstat__rate" title="最近 60 秒 Token 数（全平台）">
					<!-- 六边形代币造型：Arco 无令牌类图标，内联 SVG（六边形描边+中心实心圆，currentColor 跟随配色） -->
					<svg class="svstat__rate-icon svstat__rate-icon--tpm" viewBox="0 0 24 24" fill="none" aria-hidden="true">
						<path d="M12 3l7.79 4.5v9L12 21l-7.79-4.5v-9L12 3z" stroke="currentColor" stroke-width="2" stroke-linejoin="round" />
						<circle cx="12" cy="12" r="3.2" fill="currentColor" />
					</svg>
					<span class="svstat__rate-num">{{ fmtTokens(summary.tpm) }}</span>
					<span class="svstat__rate-unit">TPM</span>
				</div>
			</div>

			<!-- RPM 历史迷你柱状图 -->
			<div class="svstat__spark">
				<i
					v-for="(b, i) in sparkBars"
					:key="i"
					class="svstat__spark-bar"
					:class="{ 'svstat__spark-bar--last': i === sparkBars.length - 1 }"
					:style="{ height: b + '%' }"
				></i>
			</div>

			<!-- 网速：上下行双色单元 -->
			<div class="svstat__net">
				<div class="svstat__net-cell" title="上行速率">
					<IconArrowUp class="svstat__net-icon svstat__net-icon--up" />
					<span class="svstat__net-val">{{ fmtRate(summary.net_sent_per_sec, props.collapsed) }}</span>
				</div>
				<div class="svstat__net-cell" title="下行速率">
					<IconArrowDown class="svstat__net-icon svstat__net-icon--down" />
					<span class="svstat__net-val">{{ fmtRate(summary.net_recv_per_sec, props.collapsed) }}</span>
				</div>
			</div>
		</template>
		<div v-else class="svstat__empty">{{ props.collapsed ? '--' : '暂无数据' }}</div>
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

/* --- 标题行 + 实时呼吸灯 --- */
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

/* --- 第一排：CPU 半圆速度表盘 + 内存液位水波球 --- */
.svstat__row1 {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 12px;
}

.svstat__dial-block {
	display: flex;
	flex-direction: column;
	align-items: center;
}

.svstat__dial {
	display: block;
	width: 104px;
	height: auto;
}

.svstat__dial-track {
	fill: none;
	stroke: var(--ta-sidebar-badge-bg);
	stroke-width: 5;
	stroke-linecap: round;
}

/* 危险区红线（90%~100%）：常驻淡红，无需 JS 参与 */
.svstat__dial-danger {
	fill: none;
	stroke: rgba(245, 63, 63, 0.35);
	stroke-width: 5;
	stroke-linecap: round;
}

.svstat__dial-value {
	fill: none;
	stroke-width: 5;
	stroke-linecap: round;
	filter: drop-shadow(0 0 3px rgba(20, 184, 166, 0.35));
	transition: stroke-dashoffset 0.9s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.svstat__dial-ticks line {
	stroke: rgba(148, 163, 184, 0.35);
	stroke-width: 1;
	stroke-linecap: round;
}

.svstat__dial-needle {
	transform-origin: 60px 52px;
	/* 弹簧曲线：落位带轻微过冲回弹，模拟速度表指针的机械惯性 */
	transition: transform 0.9s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.svstat__dial-needle line {
	stroke: #f8fafc;
	stroke-width: 2;
	stroke-linecap: round;
	filter: drop-shadow(0 0 2px rgba(94, 234, 212, 0.5));
}

.svstat__dial-pivot {
	fill: #0f172a;
	stroke: #5eead4;
	stroke-width: 1.5;
}

.svstat__dial-readout {
	display: flex;
	align-items: baseline;
	justify-content: center;
	gap: 5px;
	margin-top: -4px;
}

.svstat__dial-num {
	font-size: 15px;
	font-weight: 700;
	line-height: 1;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
}

.svstat__dial-num--high {
	color: #f53f3f;
}

.svstat__dial-num i {
	font-style: normal;
	font-size: 8px;
	font-weight: 500;
	margin-left: 1px;
	opacity: 0.55;
}

/* --- 内存液位水波球：水面高度=使用率，数值嵌在球心 --- */
.svstat__mem {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 4px;
}

.svstat__ball {
	position: relative;
	width: 64px;
	height: 64px;
	border-radius: 50%;
	overflow: hidden;
	background: rgba(255, 255, 255, 0.05);
	box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.08);
}

/* 水体：自底向上填充，高度=使用率 */
.svstat__ball-water {
	position: absolute;
	left: 0;
	bottom: 0;
	width: 100%;
	transition: height 0.6s ease;
}

/* 波浪：直径为球 2 倍的圆角方块绕自身旋转，顶缘在水面线附近起伏；
 * 用 margin 定位（不用 transform），把 transform 留给旋转关键帧 */
.svstat__ball-wave {
	position: absolute;
	left: 50%;
	top: 0;
	width: 128px;
	height: 128px;
	margin: -64px 0 0 -64px;
	border-radius: 43%;
	animation: svstat-wave 7s linear infinite;
}

.svstat__ball-wave--back {
	border-radius: 47%;
	animation-duration: 11s;
	animation-direction: reverse;
}

@keyframes svstat-wave {
	from {
		transform: rotate(0deg);
	}
	to {
		transform: rotate(360deg);
	}
}

/* 色区：正常青绿 / ≥80% 琥珀 / ≥90% 红；back 波更透明形成前后层次 */
.svstat__ball--teal .svstat__ball-water {
	background: linear-gradient(180deg, rgba(45, 212, 191, 0.28), rgba(20, 184, 166, 0.5));
}

.svstat__ball--teal .svstat__ball-wave {
	background: rgba(94, 234, 212, 0.35);
}

.svstat__ball--teal .svstat__ball-wave--back {
	background: rgba(94, 234, 212, 0.18);
}

.svstat__ball--amber .svstat__ball-water {
	background: linear-gradient(180deg, rgba(255, 171, 61, 0.28), rgba(255, 154, 46, 0.5));
}

.svstat__ball--amber .svstat__ball-wave {
	background: rgba(255, 193, 122, 0.35);
}

.svstat__ball--amber .svstat__ball-wave--back {
	background: rgba(255, 193, 122, 0.18);
}

.svstat__ball--red .svstat__ball-water {
	background: linear-gradient(180deg, rgba(248, 127, 127, 0.3), rgba(245, 63, 63, 0.55));
}

.svstat__ball--red .svstat__ball-wave {
	background: rgba(250, 160, 160, 0.4);
}

.svstat__ball--red .svstat__ball-wave--back {
	background: rgba(250, 160, 160, 0.2);
}

/* 球面高光：左上弧形反光，强化球体质感 */
.svstat__ball-gloss {
	position: absolute;
	top: 6%;
	left: 10%;
	width: 42%;
	height: 26%;
	border-radius: 50%;
	background: linear-gradient(180deg, rgba(255, 255, 255, 0.22), rgba(255, 255, 255, 0.02));
	transform: rotate(-18deg);
	pointer-events: none;
}

/* 球心数值：白字 + 投影，保证水面上下都可读 */
.svstat__ball-info {
	position: absolute;
	inset: 0;
	display: flex;
	flex-direction: column;
	align-items: center;
	justify-content: center;
	gap: 1px;
	pointer-events: none;
}

.svstat__ball-pct {
	font-size: 14px;
	font-weight: 700;
	line-height: 1;
	color: #f8fafc;
	text-shadow: 0 1px 3px rgba(2, 6, 23, 0.55);
	font-variant-numeric: tabular-nums;
}

.svstat__ball-pct--high {
	color: #fecaca;
}

.svstat__ball-pct i {
	font-style: normal;
	font-size: 8px;
	font-weight: 500;
	margin-left: 1px;
	opacity: 0.8;
}

.svstat__ball-gb {
	font-size: 8px;
	color: rgba(248, 250, 252, 0.85);
	text-shadow: 0 1px 2px rgba(2, 6, 23, 0.5);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
}

.svstat__gauge {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: 3px;
}

.svstat__ring-wrap {
	position: relative;
	width: 56px;
	height: 56px;
}

.svstat__ring {
	width: 100%;
	height: 100%;
	transform: rotate(-90deg); /* 起点转到 12 点方向 */
}

.svstat__ring-track {
	fill: none;
	stroke: var(--ta-sidebar-badge-bg);
	stroke-width: 5;
}

.svstat__ring-bar {
	fill: none;
	stroke-width: 5;
	stroke-linecap: round;
	filter: drop-shadow(0 0 3px rgba(20, 184, 166, 0.35));
	transition: stroke-dashoffset 0.6s ease;
}

.svstat__ring-num {
	position: absolute;
	inset: 0;
	display: flex;
	align-items: center;
	justify-content: center;
	font-size: 12px;
	font-weight: 700;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
}

.svstat__ring-num i {
	font-style: normal;
	font-size: 8px;
	font-weight: 500;
	margin-left: 1px;
	opacity: 0.55;
}

/* --- 第二排：RPM / TPM 双速率指标 --- */
.svstat__rates {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 10px;
	margin-top: 6px;
	padding-top: 8px;
	border-top: 1px solid var(--ta-sidebar-divider);
}

.svstat__rates--collapsed {
	justify-content: center;
	gap: 10px;
	margin-top: 0;
	padding-top: 0;
	border-top: none;
}

.svstat__rate {
	display: flex;
	align-items: baseline;
	gap: 5px;
	min-width: 0;
}

.svstat__rate-icon {
	width: 14px;
	height: 14px;
	align-self: center;
	color: #5eead4;
	flex-shrink: 0;
}

/* TPM 用天蓝区分吞吐维度 */
.svstat__rate-icon--tpm {
	color: #7dd3fc;
}

.svstat__rate-num {
	font-size: 17px;
	font-weight: 700;
	line-height: 1;
	color: var(--ta-sidebar-text);
	font-variant-numeric: tabular-nums;
	white-space: nowrap;
}

.svstat__rate-unit {
	font-size: 9px;
	letter-spacing: 0.08em;
	color: var(--ta-sidebar-text-muted);
	white-space: nowrap;
}

.svstat__spark {
	display: flex;
	align-items: flex-end;
	gap: 2px;
	height: 12px;
	margin-top: 5px;
}

.svstat__spark-bar {
	flex: 1;
	min-width: 2px;
	max-width: 4px;
	border-radius: 1px;
	background: rgba(94, 234, 212, 0.45);
	transition: height 0.4s ease;
}

/* 最新一根高亮 + 发光，强调「正在发生」 */
.svstat__spark-bar--last {
	background: #5eead4;
	box-shadow: 0 0 4px rgba(94, 234, 212, 0.6);
}

/* --- 网速双色单元 --- */
.svstat__net {
	display: flex;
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

/* --- 折叠态（64px）：纵向紧凑，双迷你环形仪表 + RPM + 网速 --- */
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

.svstat--collapsed .svstat__gauges {
	display: flex;
	gap: 6px;
}

.svstat--collapsed .svstat__gauge {
	gap: 0;
}

.svstat--collapsed .svstat__ring-wrap {
	width: 26px;
	height: 26px;
}

.svstat--collapsed .svstat__ring-track,
.svstat--collapsed .svstat__ring-bar {
	stroke-width: 7;
}

.svstat--collapsed .svstat__ring-num {
	font-size: 8px;
	font-weight: 600;
}

.svstat--collapsed .svstat__ring-num i {
	display: none;
}

.svstat--collapsed .svstat__rate {
	gap: 3px;
}

.svstat--collapsed .svstat__rate-icon {
	width: 10px;
	height: 10px;
}

.svstat--collapsed .svstat__rate-num {
	font-size: 12px;
}

.svstat--collapsed .svstat__rate-unit {
	display: none;
}

.svstat--collapsed .svstat__spark {
	display: none;
}

.svstat--collapsed .svstat__net {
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

/* 动效降噪：用户偏好减少动画时关闭刷新旋转、水波涌动与各过渡 */
@media (prefers-reduced-motion: reduce) {
	.svstat__refresh--spinning :deep(svg),
	.svstat__ball-wave {
		animation: none;
	}
	.svstat__dial-needle,
	.svstat__dial-value,
	.svstat__ring-bar,
	.svstat__ball-water,
	.svstat__spark-bar {
		transition: none;
	}
}
</style>
