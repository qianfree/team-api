<script setup lang="ts">
/**
 * 列表页通用筛选栏。
 *
 * layout="flex"（默认，原有布局）：
 *   - 主行：左侧为常驻高频条件（#main + #default），右侧为紧凑图标+文字按钮区
 *     （查询 / 重置 / 展开收起），把最大宽度留给筛选输入框。
 *   - 展开区（#more）：点击展开图标后在主行下方占满整卡 100% 宽度按统一网格排布，
 *     不再被右侧按钮列切出空白死区；展开/收起时按钮区宽度不变，零跳动。
 *   - 收起态若隐藏条件中有已生效项，按钮右上角显示数量角标，下方展示「已选筛选」胶囊条，
 *     支持单击 × 单独清除，避免隐藏条件变成盲盒。
 *
 * layout="grid"（统一栅格，见 docs/搜索框优化方案.md）：
 *   - 桌面端所有条件（FilterItem 包裹）与操作区落在同一套等宽栅格，单元格最小宽度
 *     unit（默认 180px），列数只取 12 的约数 6/4/3/2，按容器宽度（ResizeObserver，
 *     侧栏收起展开自动适配）计算；主行与展开区共用一套列线，上下严格对齐。
 *   - 操作区（重置 / 查询 / 展开）是最后一个栅格项，grid-column-end:-1 钉在最后一列，
 *     收起/展开时始终落在右下角。
 *   - 收起态行数 = 刚好放下「primary 条件 + 操作区」的最少整行数，剩余格子由后续
 *     条件补满；被折叠且有已生效值的条件以数量角标 + 胶囊条提示。
 *   - 移动端（< 768px）：第一个 primary 项（时间）留在顶部条，其余进底部抽屉，
 *     抽屉用 2 列栅格（FilterItem mobile-span 控制跨列）；草稿、回滚、胶囊逻辑沿用。
 */
import { computed, Fragment, provide, ref, useSlots, watch, watchEffect, type VNode } from 'vue'
import { IconClose, IconDown, IconFilter, IconRefresh, IconSearch } from '@arco-design/web-vue/es/icon'
import { useIsMobile } from '@/composables/useIsMobile'
import { tr } from '@/i18n'
import { FILTER_GRID_CTX, type FilterItemMeta } from './filter-grid'

export interface FilterChip {
  key: string
  label: string
  value: string
  /** 为 true 表示该条件已在桌面端主行展示（桌面端胶囊条不重复显示，移动端仍显示）；grid 模式按 name 关联，不用此标记 */
  inMainRow?: boolean
  onRemove: () => void
}

const props = withDefaults(
  defineProps<{
    /** 布局模式：flex（默认，主行 + 展开区）或 grid（统一等宽栅格） */
    layout?: 'flex' | 'grid'
    /** grid 模式单元格最小宽度（px），列数按容器宽度与该值计算 */
    unit?: number
    /** 记住桌面端展开状态的 localStorage 键 */
    storageKey?: string
    /** 展开区网格单元最小宽度（px） */
    moreMinWidth?: number
    /** 展开区项数较多时（如 5~6 项）设为 true 使用 auto-fit 铺满整行，消除右侧余白 */
    moreFit?: boolean
    /** 移动端抽屉标题 */
    drawerTitle?: string
    /** 已生效的筛选条件胶囊列表（grid 模式下 key 需与 FilterItem 的 name 一致） */
    chips?: FilterChip[]
    /** 是否有主行非默认筛选（用于重置按钮提示态） */
    hasActiveFilters?: boolean
    /** 查询加载态 */
    loading?: boolean
    /** 移动端抽屉草稿快照/回滚 */
    snapshot?: () => unknown
    restore?: (state: any) => void
  }>(),
  {
    layout: 'flex',
    unit: 180,
    storageKey: undefined,
    moreMinWidth: 176,
    moreFit: false,
    drawerTitle: tr('layout.filter.drawerTitle'),
    chips: () => [],
    hasActiveFilters: false,
    loading: false,
    snapshot: undefined,
    restore: undefined,
  },
)

const emit = defineEmits<{
  search: []
  reset: []
}>()

const slots = useSlots()
const isMobile = useIsMobile()
const hasMore = computed(() => !!slots.more)
const isGrid = computed(() => props.layout === 'grid')

// ---------- grid 模式：统一等宽栅格（容器宽度 → 列数 6/4/3/2） ----------
// 纯几何计算（不依赖展开状态），供下方 hiddenMoreChips / expanded 初始化使用
const GRID_GAP = 12
const gridEl = ref<HTMLElement>()
const gridWidth = ref(0)

// FilterItem 登记表（setup 按模板顺序同步登记，卸载时注销）
const gridItemMetas = ref<FilterItemMeta[]>([])

function registerGridItem(meta: FilterItemMeta): () => void {
  gridItemMetas.value.push(meta)
  return () => {
    gridItemMetas.value = gridItemMetas.value.filter(m => m.id !== meta.id)
  }
}

// 列数只取 12 的约数（6/4/3/2），保证 11 格条件 + 1 格操作区 = 12 格任何宽度下整行铺满
const gridCols = computed(() => {
  const w = gridWidth.value
  for (const c of [6, 4, 3, 2] as const) {
    if (c * props.unit + (c - 1) * GRID_GAP <= w) return c
  }
  return 1
})

// 收起态容量 =「刚好放下 primary 条件 + 操作区」的最少整行数 × 列数 − 1（操作区占 1 格），
// 空出的格子由后续条件按顺序补满，收起态也是满行
const collapsedCap = computed(() => {
  const cols = gridCols.value
  const primarySpans = gridItemMetas.value
    .filter(m => m.primary)
    .reduce((acc, m) => acc + Math.min(m.span, cols), 0)
  return Math.ceil((primarySpans + 1) / cols) * cols - 1
})

// 收起态可见的条件前缀（累计格数不超过容量即收）
const collapsedVisibleMetas = computed(() => {
  const cap = collapsedCap.value
  const cols = gridCols.value
  let acc = 0
  const vis: FilterItemMeta[] = []
  for (const m of gridItemMetas.value) {
    const s = Math.min(m.span, cols)
    if (acc + s > cap) break
    acc += s
    vis.push(m)
  }
  return vis
})

const gridTotalSpans = computed(() =>
  gridItemMetas.value.reduce((acc, m) => acc + Math.min(m.span, gridCols.value), 0),
)

// 全部条件收起态已放得下时不再显示展开按钮
const gridCanExpand = computed(() => gridTotalSpans.value > collapsedCap.value)

// 桌面端隐藏在展开区内的已生效条件；移动端抽屉内所有已生效条件。
// 注意：这里不读 expanded（expanded 初始化时要急切求值本 computed，读它会形成 TDZ 循环），
// 展开态的归零由 displayedChips / 角标 v-if 在展示侧收口
const hiddenMoreChips = computed(() => {
  if (isGrid.value) {
    // grid 模式按 FilterItem name 关联：收起态可见的条件不出胶囊
    if (isMobile.value) return []
    const visibleNames = new Set(
      collapsedVisibleMetas.value.map(m => m.name).filter((n): n is string => !!n),
    )
    return props.chips.filter(c => !visibleNames.has(c.key))
  }
  return props.chips.filter(c => !c.inMainRow)
})
const moreActiveCount = computed(() => hiddenMoreChips.value.length)

// ---------- 桌面端页内展开状态 ----------
const storageFullKey = props.storageKey ? `ta:filter-bar:${props.storageKey}` : ''
function readExpanded(): boolean {
  if (!storageFullKey) return false
  try {
    return localStorage.getItem(storageFullKey) === '1'
  } catch {
    return false
  }
}
const expanded = ref(readExpanded() || moreActiveCount.value > 0)

function toggleExpanded() {
  expanded.value = !expanded.value
  if (!storageFullKey) return
  try {
    localStorage.setItem(storageFullKey, expanded.value ? '1' : '0')
  } catch {
    /* 忽略无痕模式存储异常 */
  }
}

// 外部（如路由 query 带入 user_id）触发隐藏条件时自动展开
watch(moreActiveCount, (n, old) => {
  if (n > 0 && !(old && old > 0)) {
    expanded.value = true
  }
})

// 展开按钮显示条件：flex 模式看 #more 插槽，grid 模式看是否折叠了条件
const showExpandBtn = computed(() => (isGrid.value ? gridCanExpand.value : !!slots.more))

// 桌面收起态被折叠隐藏的 FilterItem id 集合（移动端 / 展开态恒为空）
const gridHiddenIds = computed(() => {
  const set = new Set<symbol>()
  if (!isGrid.value || isMobile.value || expanded.value) return set
  const visibleIds = new Set(collapsedVisibleMetas.value.map(m => m.id))
  for (const m of gridItemMetas.value) {
    if (!visibleIds.has(m.id)) set.add(m.id)
  }
  return set
})

provide(FILTER_GRID_CTX, {
  isMobile,
  expanded,
  cols: gridCols,
  hiddenIds: gridHiddenIds,
  register: registerGridItem,
})

// ResizeObserver 量容器宽度（非视口宽度：侧栏收起/展开时自动适配），
// grid 桌面分支挂载/卸载时自动重挂 observer
watchEffect((onCleanup) => {
  if (!isGrid.value) return
  const el = gridEl.value
  if (!el) return
  gridWidth.value = el.clientWidth
  const ro = new ResizeObserver((entries) => {
    for (const entry of entries) gridWidth.value = entry.contentRect.width
  })
  ro.observe(el)
  onCleanup(() => ro.disconnect())
})

// 渲染预构建 vnode 列表的函数组件（grid 模式移动端拆分插槽用）
function VNodes(p: { nodes: VNode[] }) {
  return p.nodes
}

// grid 模式移动端拆分：第一个 primary 项（时间）留顶部条，其余（含非 FilterItem 节点）进抽屉；
// 每个 vnode 只渲染一次，不产生重复实例
const gridMobileNodes = computed<{ top: VNode[]; rest: VNode[] }>(() => {
  if (!isGrid.value) return { top: [], rest: [] }
  const flat: VNode[] = []
  const walk = (nodes: VNode[]) => {
    for (const n of nodes) {
      if (n.type === Fragment && Array.isArray(n.children)) {
        walk(n.children as VNode[])
      } else {
        flat.push(n)
      }
    }
  }
  walk(slots.default?.({ apply }) ?? [])
  let topIdx = -1
  for (let i = 0; i < flat.length; i++) {
    // 用静态标记识别 FilterItem（引用相等在 HMR 双实例下会失效）；
    // 无值布尔 attribute 在 vnode 层是空字符串（运行时才 cast 成 true），两种形态都算
    const p = flat[i].props?.primary
    if (flat[i].type && (flat[i].type as any).filterItemFlag && (p === true || p === '')) {
      topIdx = i
      break
    }
  }
  return {
    top: topIdx >= 0 ? [flat[topIdx]] : [],
    rest: topIdx >= 0 ? flat.filter((_, i) => i !== topIdx) : flat,
  }
})

// ---------- 移动端底部抽屉（草稿态） ----------
const drawerVisible = ref(false)
let draftSnapshot: unknown
let committed = false
const frozenMobileChips = ref<FilterChip[]>([])

function openDrawer() {
  committed = false
  draftSnapshot = props.snapshot?.()
  frozenMobileChips.value = props.chips
  drawerVisible.value = true
}

function cancelDrawer() {
  if (!drawerVisible.value) return
  committed = false
  drawerVisible.value = false
  if (props.restore && draftSnapshot !== undefined) {
    props.restore(draftSnapshot)
  }
  draftSnapshot = undefined
}

function confirmDrawer() {
  committed = true
  drawerVisible.value = false
  draftSnapshot = undefined
  emit('search')
}

function resetFromDrawer() {
  committed = true
  drawerVisible.value = false
  draftSnapshot = undefined
  emit('reset')
}

watch(isMobile, () => {
  if (drawerVisible.value) cancelDrawer()
})

// 胶囊条展示：桌面端仅在「收起态且有隐藏生效条件」时显示；移动端展示全部已提交的抽屉条件
const displayedChips = computed(() => {
  if (isMobile.value) {
    return drawerVisible.value ? frozenMobileChips.value : props.chips
  }
  return expanded.value ? [] : hiddenMoreChips.value
})

const mobileBadgeCount = computed(() =>
  drawerVisible.value ? frozenMobileChips.value.length : props.chips.length,
)

const hasAnyActive = computed(() => props.hasActiveFilters || props.chips.length > 0)

/** 插槽作用域回调：桌面端直接查询，移动端抽屉打开时延后至点击应用 */
function apply() {
  if (drawerVisible.value) return
  emit('search')
}
</script>

<template>
  <div class="fb-root">
    <!-- ========== 桌面端 ========== -->
    <template v-if="!isMobile">
      <!-- grid 模式：条件 + 操作区同处一套等宽栅格，操作区钉在最后一列右下角 -->
      <div v-if="isGrid" ref="gridEl" class="fb-grid" :style="{ '--fb-cols': gridCols }">
        <slot :apply="apply" />

        <div class="fb-grid-actions">
          <a-button
            class="fb-action-btn"
            :class="{ 'fb-icon-btn--tinted': hasAnyActive }"
            @click="emit('reset')"
          >
            <template #icon><IconRefresh /></template>
            {{ $t('layout.filter.reset') }}
          </a-button>

          <a-button
            type="primary"
            class="fb-action-btn"
            :loading="loading"
            @click="emit('search')"
          >
            <template #icon><IconSearch /></template>
            {{ $t('layout.filter.search') }}
          </a-button>

          <a-button
            v-if="showExpandBtn"
            type="text"
            class="fb-expand-btn"
            :class="{ 'fb-icon-btn--active': expanded || moreActiveCount > 0 }"
            @click="toggleExpanded"
          >
            {{ expanded ? $t('layout.filter.collapse') : $t('layout.filter.expand') }}
            <IconDown class="fb-expand-arrow" :class="{ 'fb-expand-arrow--up': expanded }" />
            <span v-if="!expanded && moreActiveCount > 0" class="fb-inline-badge">
              {{ moreActiveCount }}
            </span>
          </a-button>
        </div>
      </div>

      <!-- flex 模式：条件与按钮同流排布 + 全宽展开区（原有布局） -->
      <template v-else>
        <div class="fb-primary-row">
          <slot name="main" :apply="apply" />
          <slot :apply="apply" />

          <div class="fb-icon-actions">
            <a-button
              type="primary"
              class="fb-action-btn"
              :loading="loading"
              @click="emit('search')"
            >
              <template #icon><IconSearch /></template>
              {{ $t('layout.filter.search') }}
            </a-button>

            <a-button
              class="fb-action-btn"
              :class="{ 'fb-icon-btn--tinted': hasAnyActive }"
              @click="emit('reset')"
            >
              <template #icon><IconRefresh /></template>
              {{ $t('layout.filter.reset') }}
            </a-button>

            <a-button
              v-if="showExpandBtn"
              class="fb-action-btn fb-expand-btn"
              :class="{ 'fb-icon-btn--active': expanded || moreActiveCount > 0 }"
              @click="toggleExpanded"
            >
              <template #icon>
                <IconDown class="fb-expand-arrow" :class="{ 'fb-expand-arrow--up': expanded }" />
              </template>
              {{ expanded ? $t('layout.filter.collapse') : $t('layout.filter.expand') }}
              <span v-if="!expanded && moreActiveCount > 0" class="fb-corner-badge">
                {{ moreActiveCount }}
              </span>
            </a-button>
          </div>
        </div>

        <!-- 展开区：占满整卡 100% 宽度，所有筛选条件对齐网格排布 -->
        <div
          v-if="hasMore && expanded"
          class="fb-more-grid"
          :class="{ 'fb-more-grid--fit': moreFit }"
          :style="{ '--fb-more-min': `${moreMinWidth}px` }"
        >
          <slot name="more" :apply="apply" />
        </div>
      </template>
    </template>

    <!-- ========== 移动端：单行主条件 + 紧凑筛选按钮 + 底部抽屉 ========== -->
    <div v-else class="fb-mobile-row">
      <div class="fb-mobile-main">
        <slot v-if="!isGrid" name="main" :apply="apply" />
        <VNodes v-else :nodes="gridMobileNodes.top" />
      </div>
      <a-button
        class="fb-mobile-trigger"
        :class="{
          'fb-icon-btn--active': mobileBadgeCount > 0,
          'fb-mobile-trigger--icon-only': mobileBadgeCount === 0,
        }"
        :aria-label="$t('layout.filter.drawerTitle')"
        @click="openDrawer"
      >
        <IconFilter />
        <span v-if="mobileBadgeCount > 0" class="fb-mobile-badge">{{ mobileBadgeCount }}</span>
      </a-button>

      <a-drawer
        :visible="drawerVisible"
        placement="bottom"
        height="auto"
        :title="drawerTitle"
        :mask-closable="true"
        class="fb-drawer"
        @cancel="cancelDrawer"
      >
        <div class="fb-drawer-body" :class="{ 'fb-drawer-body--grid': isGrid }">
          <template v-if="isGrid">
            <VNodes :nodes="gridMobileNodes.rest" />
          </template>
          <template v-else>
            <slot name="mobile-primary" :apply="apply" />
            <slot v-if="!slots['mobile-primary']" :apply="apply" />
            <slot name="more" :apply="apply" />
          </template>
        </div>
        <template #footer>
          <div class="fb-drawer-footer">
            <a-button long @click="resetFromDrawer">{{ $t('layout.filter.reset') }}</a-button>
            <a-button type="primary" long @click="confirmDrawer">{{ $t('layout.filter.applyFilters') }}</a-button>
          </div>
        </template>
      </a-drawer>
    </div>

    <!-- ========== 已选筛选胶囊条（桌面收起态有隐藏条件 / 移动端有抽屉条件时出现） ========== -->
    <div v-if="displayedChips.length > 0" class="fb-chips">
      <span v-if="!isMobile" class="fb-chips__prefix">{{ $t('layout.filter.selected') }}</span>
      <div class="fb-chips__list">
        <span v-for="chip in displayedChips" :key="chip.key" class="fb-chip">
          <span class="fb-chip__label">{{ chip.label }}</span>
          <span class="fb-chip__sep">:</span>
          <span class="fb-chip__value">{{ chip.value }}</span>
          <button
            type="button"
            class="fb-chip__remove"
            :aria-label="$t('layout.filter.removeChip', { label: chip.label })"
            @click="chip.onRemove"
          >
            <IconClose :size="11" />
          </button>
        </span>
      </div>
      <button type="button" class="fb-chips__clear" @click="emit('reset')">
        {{ $t('layout.filter.clear') }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.fb-root {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

/* 桌面端主行：条件与按钮同流排布——宽屏单行撑满；空间不足时按实际容器宽度平滑折行，
   按钮组始终稳落末行右侧（右下角），消除高/中窄屏重叠与按钮下方空白死区，折叠侧边栏亦自动自适应 */
.fb-primary-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.fb-primary-row > :deep(*) {
  max-width: 100%;
}

.fb-icon-actions {
  margin-left: auto;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 6px;
}

/* 桌面端主行文字按钮（图标 + 文字） */
.fb-action-btn {
  flex-shrink: 0;
  height: 32px !important;
  padding: 0 12px !important;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.fb-icon-btn--tinted {
  color: var(--ta-text-primary);
}

.fb-icon-btn--active {
  color: var(--ta-primary) !important;
  border-color: var(--ta-primary) !important;
  background: var(--ta-primary-light) !important;
}

.fb-expand-btn {
  position: relative;
}

.fb-expand-arrow {
  transition: transform var(--ta-duration-slow, 0.2s) ease;
}

.fb-expand-arrow--up {
  transform: rotate(180deg);
}

.fb-corner-badge {
  position: absolute;
  top: -5px;
  right: -5px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  font-size: 10px;
  font-weight: 600;
  line-height: 16px;
  text-align: center;
  color: #fff;
  background: var(--ta-primary);
  box-shadow: 0 0 0 1.5px var(--color-bg-2, #fff);
  pointer-events: none;
}

/* 桌面端全宽展开网格：不给按钮留垂直空柱，整行 100% 铺满且严格对齐 */
.fb-more-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(var(--fb-more-min), 1fr));
  gap: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--ta-border-light, #e5e7eb);
}

.fb-more-grid--fit {
  grid-template-columns: repeat(auto-fit, minmax(var(--fb-more-min), 1fr));
}

.fb-more-grid > :deep(*) {
  width: 100% !important;
  min-width: 0;
}

/* grid 模式：统一等宽栅格，主行与展开区共用一套列线 */
.fb-grid {
  display: grid;
  grid-template-columns: repeat(var(--fb-cols, 4), minmax(0, 1fr));
  gap: 10px 12px;
}

/* 操作区钉在最后一列：自动排布落进最后一行的空位，无空位则另起一行靠右 */
.fb-grid-actions {
  grid-column-end: -1;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  min-width: 0;
}

/* grid 模式展开按钮的文字内联角标 */
.fb-inline-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  color: #fff;
  background: var(--ta-primary);
}

/* 移动端顶部单行 */
.fb-mobile-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.fb-mobile-main {
  flex: 1;
  min-width: 0;
}

.fb-mobile-main > :deep(*) {
  width: 100% !important;
  min-width: 0 !important;
  max-width: 100% !important;
}

.fb-mobile-trigger {
  flex-shrink: 0;
  height: 32px;
  padding: 0 10px !important;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
}

.fb-mobile-trigger--icon-only {
  width: 34px !important;
  padding: 0 !important;
}

.fb-mobile-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  color: #fff;
  background: var(--ta-primary);
}

/* 移动端抽屉内竖排控件 */
.fb-drawer-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

/* grid 模式移动端抽屉：2 列栅格（FilterItem mobile-span 控制跨列） */
.fb-drawer-body--grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 10px;
}

.fb-drawer-body > :deep(*) {
  width: 100% !important;
}

.fb-drawer-footer {
  display: flex;
  gap: 12px;
}

/* 已选条件胶囊条 */
.fb-chips {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding-top: 6px;
  border-top: 1px dashed var(--ta-border-light, #e5e7eb);
  font-size: 12px;
}

.fb-chips__prefix {
  flex-shrink: 0;
  color: var(--ta-text-tertiary);
  line-height: 22px;
}

.fb-chips__list {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  flex: 1;
  min-width: 0;
}

/* 移动端：胶囊条单行横向滑动（与文档「可横向滑动的已选胶囊」一致） */
@media (max-width: 767px) {
  .fb-chips__list {
    flex-wrap: nowrap;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .fb-chips__list::-webkit-scrollbar {
    display: none;
  }

  .fb-chip {
    flex-shrink: 0;
  }
}

.fb-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: min(240px, 100%);
  height: 22px;
  padding: 0 5px 0 8px;
  border-radius: 6px;
  background: var(--ta-primary-light);
  border: 1px solid rgba(13, 148, 136, 0.2);
  color: var(--ta-text-primary);
  font-size: 12px;
  line-height: 1;
}

.fb-chip__label {
  color: var(--ta-text-secondary);
  flex-shrink: 0;
}

.fb-chip__sep {
  color: var(--ta-text-tertiary);
  flex-shrink: 0;
}

.fb-chip__value {
  font-weight: 500;
  color: var(--ta-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.fb-chip__remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 15px;
  height: 15px;
  margin-left: 2px;
  border: none;
  border-radius: 4px;
  background: transparent;
  color: var(--ta-text-tertiary);
  cursor: pointer;
  flex-shrink: 0;
  transition: background 0.15s, color 0.15s;
}

.fb-chip__remove:hover {
  background: rgba(13, 148, 136, 0.15);
  color: var(--ta-primary);
}

.fb-chips__clear {
  flex-shrink: 0;
  border: none;
  background: transparent;
  height: 22px;
  line-height: 22px;
  padding: 0 4px;
  font-size: 12px;
  color: var(--ta-text-tertiary);
  cursor: pointer;
  transition: color 0.15s;
}

.fb-chips__clear:hover {
  color: var(--ta-primary);
}
</style>

<style>
/* 动态前缀标签（常驻显示在框内，带柔和分隔线）；选中值后标签变主色 */
.fb-prefix {
  color: var(--ta-text-tertiary);
  font-size: 12px;
  padding-right: 7px;
  margin-right: 1px;
  border-right: 1px solid var(--color-border-2, #e5e7eb);
  line-height: 1;
  white-space: nowrap;
}

.fb-prefix--active {
  color: var(--ta-primary);
}

/* grid 模式栅格单元（FilterItem 为纯 TS 组件，样式挂在这里）：单元格内控件撑满格子 */
.fb-item {
  min-width: 0;
}

.fb-item > * {
  width: 100% !important;
  min-width: 0;
}

/* 移动端底部抽屉样式 */
.fb-drawer .arco-drawer {
  max-height: 85dvh;
  border-radius: 16px 16px 0 0 !important;
  padding-bottom: env(safe-area-inset-bottom, 0px);
}
</style>
