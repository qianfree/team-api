/**
 * FilterBar grid 模式的 provide/inject 上下文与 FilterItem 栅格单元组件。
 *
 * FilterBar（layout="grid"）量出容器宽度后计算列数与收起态可见集合，
 * 通过该上下文下发给每个 FilterItem；FilterItem 反向登记自己的栅格属性。
 *
 * FilterItem 用 defineComponent 定义在纯 TS 模块里（而非 SFC）：
 * 一是 FilterBar 需要按具名导入它做 vnode 识别（script setup 的 SFC 没有
 * 具名导出）；二是组件本身只有一层包裹 div + v-show，不需要模板编译。
 */
import {
  computed,
  defineComponent,
  h,
  inject,
  onBeforeUnmount,
  type CSSProperties,
  type InjectionKey,
  type Ref,
} from 'vue'

export interface FilterItemMeta {
  /** 组件实例唯一标识（收起态可见集合按 id 判定） */
  id: symbol
  /** 桌面栅格跨列数 */
  span: number
  /** 收起态保证可见的高频条件 */
  primary: boolean
  /** 移动端抽屉跨列数（抽屉固定 2 列） */
  mobileSpan: number
  /** 条件名，与 FilterBar chips 的 key 对应 */
  name?: string
}

/** FilterBar provide 的上下文（属性为 ref，FilterItem 侧 .value 访问） */
export interface FilterGridProvider {
  /** 是否处于移动端（<768px，抽屉布局，桌面折叠逻辑不生效） */
  isMobile: Ref<boolean>
  /** 桌面端展开态（展开时全部可见） */
  expanded: Ref<boolean>
  /** 当前桌面栅格列数 */
  cols: Readonly<Ref<number>>
  /** 桌面收起态被折叠隐藏的 FilterItem id 集合 */
  hiddenIds: Readonly<Ref<ReadonlySet<symbol>>>
  /** 登记栅格属性，返回注销函数 */
  register: (meta: FilterItemMeta) => () => void
}

export const FILTER_GRID_CTX: InjectionKey<FilterGridProvider> = Symbol('filter-grid-ctx')

/**
 * grid 模式的栅格单元：包裹单个筛选控件，向 FilterBar 登记自己的栅格属性
 * （跨列数 / 是否高频 / 移动端跨列 / 条件名），FilterBar 统一决定列数与
 * 收起态可见性，本组件只负责占格与 v-show。脱离 grid 上下文时按普通
 * 包裹 div 透传渲染（span 等属性不生效）。
 */
export const FilterItem = defineComponent({
  name: 'FilterItem',
  // 静态标记：FilterBar 在移动端拆分插槽时用它识别 FilterItem vnode
  // （不用引用相等判断，HMR 边界下模块可能出现双实例）
  filterItemFlag: true,
  props: {
    /** 桌面栅格跨列数（时间范围等宽条件用 2） */
    span: { type: Number, default: 1 },
    /** 收起态保证可见的高频条件（时间 / 租户 / 模型 / 渠道） */
    primary: { type: Boolean, default: false },
    /** 移动端抽屉栅格跨列数（抽屉固定 2 列，长条件占满整行用 2） */
    mobileSpan: { type: Number, default: 1 },
    /** 条件名，与 FilterBar chips 的 key 对应，用于判定该条件收起态是否已展示 */
    name: { type: String, default: undefined },
  },
  setup(props, { slots }) {
    const ctx = inject<FilterGridProvider | null>(FILTER_GRID_CTX, null)

    const id = Symbol('filter-item')
    let unregister: (() => void) | undefined

    if (ctx) {
      // setup 按模板顺序同步执行，登记顺序即栅格顺序；仅支持静态条件列表
      const meta: FilterItemMeta = {
        id,
        span: props.span,
        primary: props.primary,
        mobileSpan: props.mobileSpan,
        name: props.name,
      }
      unregister = ctx.register(meta)
    }

    onBeforeUnmount(() => {
      unregister?.()
    })

    // 桌面收起态被折叠隐藏（grid 模式外或移动端恒可见）
    const visible = computed(() => {
      if (!ctx) return true
      if (ctx.isMobile.value || ctx.expanded.value) return true
      return !ctx.hiddenIds.value.has(id)
    })

    // 栅格跨列：桌面按当前列数钳制，移动端抽屉固定 2 列钳制
    const gridStyle = computed<CSSProperties | undefined>(() => {
      if (!ctx) return undefined
      if (ctx.isMobile.value) {
        return { gridColumn: `span ${Math.min(Math.max(1, props.mobileSpan), 2)}` }
      }
      return { gridColumn: `span ${Math.min(Math.max(1, props.span), ctx.cols.value)}` }
    })

    return () =>
      h(
        'div',
        {
          class: 'fb-item',
          style: [gridStyle.value, { display: visible.value ? undefined : 'none' }],
        },
        slots.default?.(),
      )
  },
})
