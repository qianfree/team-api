<script setup lang="ts">
/**
 * 列表页通用筛选栏（单行主栏 + 紧凑图标按钮 + 页内平滑展开更多筛选）。
 *
 * 桌面端：
 *   - 主行：左侧为常驻高频条件（#main + #default），右侧为超紧凑图标按钮区
 *     （查询 / 重置 / 展开收起，总宽仅 ~108px），把最大宽度留给筛选输入框。
 *   - 展开区（#more）：点击展开图标后在主行下方占满整卡 100% 宽度按统一网格排布，
 *     不再被右侧按钮列切出空白死区；展开/收起时按钮区宽度不变，零跳动。
 *   - 收起态若隐藏条件中有已生效项，按钮右上角显示数量角标，下方展示「已选筛选」胶囊条，
 *     支持单击 × 单独清除，避免隐藏条件变成盲盒。
 *
 * 移动端（< 768px）：
 *   - 顶部单行：#main + 紧凑「筛选」图标按钮（带角标）；
 *   - 点击打开底部抽屉（草稿态：点应用才查询，取消自动回滚）；
 *   - 有已选条件时在顶部下方展示胶囊条。
 */
import { computed, ref, useSlots, watch } from 'vue'
import { IconClose, IconDown, IconFilter, IconRefresh, IconSearch } from '@arco-design/web-vue/es/icon'
import { useIsMobile } from '@/composables/useIsMobile'

export interface FilterChip {
  key: string
  label: string
  value: string
  /** 为 true 表示该条件已在桌面端主行展示（桌面端胶囊条不重复显示，移动端仍显示） */
  inMainRow?: boolean
  onRemove: () => void
}

const props = withDefaults(
  defineProps<{
    /** 记住桌面端展开状态的 localStorage 键 */
    storageKey?: string
    /** 展开区网格单元最小宽度（px） */
    moreMinWidth?: number
    /** 展开区项数较多时（如 5~6 项）设为 true 使用 auto-fit 铺满整行，消除右侧余白 */
    moreFit?: boolean
    /** 移动端抽屉标题 */
    drawerTitle?: string
    /** 已生效的筛选条件胶囊列表 */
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
    storageKey: undefined,
    moreMinWidth: 176,
    moreFit: false,
    drawerTitle: '筛选条件',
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

// 桌面端隐藏在展开区内的已生效条件；移动端抽屉内所有已生效条件
const hiddenMoreChips = computed(() => props.chips.filter(c => !c.inMainRow))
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
    <!-- ========== 桌面端：单行主栏 + 紧凑图标按钮 + 全宽展开区 ========== -->
    <template v-if="!isMobile">
      <div class="fb-primary-row">
        <div class="fb-primary-controls">
          <slot name="main" :apply="apply" />
          <slot :apply="apply" />
        </div>

        <div class="fb-icon-actions">
          <a-tooltip content="查询">
            <a-button
              type="primary"
              class="fb-icon-btn"
              aria-label="查询"
              :loading="loading"
              @click="emit('search')"
            >
              <template #icon><IconSearch /></template>
            </a-button>
          </a-tooltip>

          <a-tooltip content="重置筛选">
            <a-button
              class="fb-icon-btn"
              :class="{ 'fb-icon-btn--tinted': hasAnyActive }"
              aria-label="重置筛选"
              @click="emit('reset')"
            >
              <template #icon><IconRefresh /></template>
            </a-button>
          </a-tooltip>

          <a-tooltip v-if="hasMore" :content="expanded ? '收起筛选' : '展开更多筛选'">
            <a-button
              class="fb-icon-btn fb-expand-btn"
              :class="{ 'fb-icon-btn--active': expanded || moreActiveCount > 0 }"
              :aria-label="expanded ? '收起筛选' : '展开更多筛选'"
              @click="toggleExpanded"
            >
              <template #icon>
                <IconDown class="fb-expand-arrow" :class="{ 'fb-expand-arrow--up': expanded }" />
              </template>
              <span v-if="!expanded && moreActiveCount > 0" class="fb-corner-badge">
                {{ moreActiveCount }}
              </span>
            </a-button>
          </a-tooltip>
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

    <!-- ========== 移动端：单行主条件 + 紧凑筛选按钮 + 底部抽屉 ========== -->
    <div v-else class="fb-mobile-row">
      <div class="fb-mobile-main">
        <slot name="main" :apply="apply" />
      </div>
      <a-button
        class="fb-mobile-trigger"
        :class="{
          'fb-icon-btn--active': mobileBadgeCount > 0,
          'fb-mobile-trigger--icon-only': mobileBadgeCount === 0,
        }"
        aria-label="筛选条件"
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
        <div class="fb-drawer-body">
          <slot name="mobile-primary" :apply="apply" />
          <slot v-if="!slots['mobile-primary']" :apply="apply" />
          <slot name="more" :apply="apply" />
        </div>
        <template #footer>
          <div class="fb-drawer-footer">
            <a-button long @click="resetFromDrawer">重置</a-button>
            <a-button type="primary" long @click="confirmDrawer">应用筛选</a-button>
          </div>
        </template>
      </a-drawer>
    </div>

    <!-- ========== 已选筛选胶囊条（桌面收起态有隐藏条件 / 移动端有抽屉条件时出现） ========== -->
    <div v-if="displayedChips.length > 0" class="fb-chips">
      <span v-if="!isMobile" class="fb-chips__prefix">已选</span>
      <div class="fb-chips__list">
        <span v-for="chip in displayedChips" :key="chip.key" class="fb-chip">
          <span class="fb-chip__label">{{ chip.label }}</span>
          <span class="fb-chip__sep">:</span>
          <span class="fb-chip__value">{{ chip.value }}</span>
          <button
            type="button"
            class="fb-chip__remove"
            :aria-label="`移除${chip.label}`"
            @click="chip.onRemove"
          >
            <IconClose :size="11" />
          </button>
        </span>
      </div>
      <button type="button" class="fb-chips__clear" @click="emit('reset')">
        清空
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

/* 桌面端主行：左宽右窄（图标按钮区固定 ~108px，最大化输入区宽度） */
.fb-primary-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.fb-primary-controls {
  flex: 1 1 0;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
}

.fb-icon-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 6px;
}

.fb-icon-btn {
  width: 32px !important;
  height: 32px !important;
  padding: 0 !important;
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

/* 中窄平板端：主行空间实在不足时允许平滑折行 */
@media (max-width: 1024px) {
  .fb-primary-controls {
    flex-wrap: wrap;
  }
  .fb-primary-row {
    align-items: flex-start;
  }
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
  align-items: center;
  gap: 8px;
  padding-top: 6px;
  border-top: 1px dashed var(--ta-border-light, #e5e7eb);
  font-size: 12px;
}

.fb-chips__prefix {
  flex-shrink: 0;
  color: var(--ta-text-tertiary);
}

.fb-chips__list {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  flex: 1;
  min-width: 0;
}

.fb-chip {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  max-width: 240px;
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
  padding: 2px 4px;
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
/* 动态前缀标签（仅选中值或输入框内显示，带柔和分隔线） */
.fb-prefix {
  color: var(--ta-text-tertiary);
  font-size: 12px;
  padding-right: 7px;
  margin-right: 1px;
  border-right: 1px solid var(--color-border-2, #e5e7eb);
  line-height: 1;
  white-space: nowrap;
}

/* 移动端底部抽屉样式 */
.fb-drawer .arco-drawer {
  max-height: 85dvh;
  border-radius: 16px 16px 0 0 !important;
  padding-bottom: env(safe-area-inset-bottom, 0px);
}
</style>
