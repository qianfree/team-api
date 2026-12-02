import { ref, computed, watch, toValue } from 'vue'
import type { MaybeRefOrGetter } from 'vue'
import type { TableColumnData } from '@arco-design/web-vue'

export type TableDensity = 'mini' | 'small' | 'medium' | 'large'

export type TableColumnFixed = 'left' | 'right'

export interface ColumnSettingItem {
  key: string
  title: string
  visible: boolean
  locked?: boolean
  width?: number
  fixed?: TableColumnFixed
}

interface StoredTableItem {
  key: string
  visible: boolean
  width?: number
  fixed?: TableColumnFixed | null
}

interface StoredTableConfig {
  v: number
  size?: TableDensity
  resizable?: boolean
  items: StoredTableItem[]
}

export interface UseTableColumnsOptions {
  /** 锁定不可隐藏、不可拖动重排的列 dataIndex（默认 ['actions']） */
  lockedKeys?: string[]
  /** 默认隐藏的列 dataIndex */
  defaultHiddenKeys?: string[]
  /** 默认表格密度（默认 'medium'） */
  defaultSize?: TableDensity
  /** 默认是否允许调整列宽（默认 false） */
  defaultResizable?: boolean
  /** 额外占宽（如多选列 checkbox 约 48px），用于计算动态 scrollX */
  extraWidth?: number
}

const STORAGE_VERSION = 1
const STORAGE_PREFIX = 'admin_table_cols:'
const VALID_DENSITIES: TableDensity[] = ['mini', 'small', 'medium', 'large']

function getColumnKey(col: TableColumnData, index: number): string {
  return col.dataIndex || `__col_${index}`
}

function getColumnTitle(col: TableColumnData, fallback: string): string {
  if (typeof col.title === 'string' && col.title.trim()) {
    return col.title
  }
  return fallback
}

function loadStoredConfig(storageKey: string): StoredTableConfig | null {
  try {
    const raw = localStorage.getItem(storageKey)
    if (!raw) return null
    const parsed = JSON.parse(raw) as StoredTableConfig
    if (!parsed || parsed.v !== STORAGE_VERSION || !Array.isArray(parsed.items)) {
      return null
    }
    return parsed
  } catch {
    return null
  }
}

function saveStoredConfig(storageKey: string, config: StoredTableConfig) {
  try {
    localStorage.setItem(storageKey, JSON.stringify(config))
  } catch {
    // 忽略隐私模式或配额超限错误
  }
}

function removeStoredConfig(storageKey: string) {
  try {
    localStorage.removeItem(storageKey)
  } catch {
    // 忽略错误
  }
}

/**
 * 表格列配置与密度管理：支持列显隐、列顺序调整、列宽记忆、表格密度切换，
 * 并自动持久化到 localStorage（兼容后续代码增删列）。
 */
export function useTableColumns(
  tableKey: string,
  baseColumns: MaybeRefOrGetter<TableColumnData[]>,
  options: UseTableColumnsOptions = {},
) {
  const storageKey = `${STORAGE_PREFIX}${tableKey}`
  const lockedSet = new Set(options.lockedKeys ?? ['actions'])
  const defaultHiddenSet = new Set(options.defaultHiddenKeys ?? [])
  const defaultSize: TableDensity = options.defaultSize ?? 'medium'
  const defaultResizable = options.defaultResizable ?? false
  const extraWidth = options.extraWidth ?? 0

  const tableSize = ref<TableDensity>(defaultSize)
  const columnResizable = ref<boolean>(defaultResizable)
  const columnSettings = ref<ColumnSettingItem[]>([])
  let resizePersistTimer: ReturnType<typeof setTimeout> | null = null

  function buildDefaultItems(cols: TableColumnData[]): ColumnSettingItem[] {
    return cols.map((col, index) => {
      const key = getColumnKey(col, index)
      const locked = lockedSet.has(key)
      return {
        key,
        title: getColumnTitle(col, key),
        visible: locked ? true : !defaultHiddenSet.has(key),
        locked,
        fixed: col.fixed,
      }
    })
  }

  /** 将缓存配置与当前代码中的列定义做增量合并 */
  function mergeWithBase(cols: TableColumnData[], stored: StoredTableConfig | null): ColumnSettingItem[] {
    const defaults = buildDefaultItems(cols)
    if (!stored) return defaults

    const defaultMap = new Map(defaults.map((item) => [item.key, item]))
    const result: ColumnSettingItem[] = []
    const seen = new Set<string>()

    // 1. 先按缓存顺序恢复仍然存在的列
    for (const saved of stored.items) {
      const def = defaultMap.get(saved.key)
      if (!def || seen.has(saved.key)) continue
      seen.add(saved.key)
      const fixed: TableColumnFixed | undefined = def.locked
        ? def.fixed
        : saved.fixed === 'left' || saved.fixed === 'right'
          ? saved.fixed
          : saved.fixed === null
            ? undefined
            : def.fixed
      result.push({
        ...def,
        visible: def.locked ? true : Boolean(saved.visible),
        width: typeof saved.width === 'number' && saved.width > 0 ? saved.width : undefined,
        fixed,
      })
    }

    // 2. 代码新增的列：插入到锁定列之前（或末尾），默认可见
    const added = defaults.filter((d) => !seen.has(d.key))
    if (added.length > 0) {
      const firstLockedIdx = result.findIndex((item) => item.locked)
      if (firstLockedIdx >= 0) {
        result.splice(firstLockedIdx, 0, ...added)
      } else {
        result.push(...added)
      }
    }

    // 3. 保底至少 1 列可见
    if (result.length > 0 && !result.some((item) => item.visible)) {
      result[0].visible = true
    }

    return result
  }

  // 初始化读取缓存
  const initialStored = loadStoredConfig(storageKey)
  if (initialStored?.size && VALID_DENSITIES.includes(initialStored.size)) {
    tableSize.value = initialStored.size
  }
  if (typeof initialStored?.resizable === 'boolean') {
    columnResizable.value = initialStored.resizable
  }
  columnSettings.value = mergeWithBase(toValue(baseColumns), initialStored)

  // 当动态 baseColumns 变化（如权限列/本位币标题变更）时同步元数据
  watch(
    () => toValue(baseColumns),
    (newCols) => {
      const currentAsStored: StoredTableConfig = {
        v: STORAGE_VERSION,
        size: tableSize.value,
        resizable: columnResizable.value,
        items: columnSettings.value.map((item) => ({
          key: item.key,
          visible: item.visible,
          ...(item.width ? { width: item.width } : {}),
          fixed: item.fixed ?? null,
        })),
      }
      columnSettings.value = mergeWithBase(newCols, currentAsStored)
    },
  )

  function persist() {
    saveStoredConfig(storageKey, {
      v: STORAGE_VERSION,
      size: tableSize.value,
      resizable: columnResizable.value,
      items: columnSettings.value.map((item) => ({
        key: item.key,
        visible: item.visible,
        ...(item.width ? { width: item.width } : {}),
        fixed: item.fixed ?? null,
      })),
    })
  }

  /** 输出给 ResponsiveTable / ATable 的最终列数组（左固定 → 普通 → 右固定） */
  const columns = computed<TableColumnData[]>(() => {
    const rawCols = toValue(baseColumns)
    const colMap = new Map<string, TableColumnData>()
    rawCols.forEach((col, index) => {
      colMap.set(getColumnKey(col, index), col)
    })

    const leftFixed: TableColumnData[] = []
    const middle: TableColumnData[] = []
    const rightFixed: TableColumnData[] = []

    for (const item of columnSettings.value) {
      if (!item.visible) continue
      const col = colMap.get(item.key)
      if (!col) continue
      const nextCol: TableColumnData = {
        ...col,
        ...(item.width ? { width: item.width } : {}),
        fixed: item.fixed,
      }
      if (item.fixed === 'left') {
        leftFixed.push(nextCol)
      } else if (item.fixed === 'right') {
        rightFixed.push(nextCol)
      } else {
        middle.push(nextCol)
      }
    }
    return [...leftFixed, ...middle, ...rightFixed]
  })

  /** 动态表格总宽（可见列宽之和 + extraWidth），避免拖拽列宽时因总宽写死挤压左侧列 */
  const scrollX = computed<number>(() => {
    const colsWidth = columns.value.reduce((sum, col) => {
      const w = typeof col.width === 'number' && col.width > 0 ? col.width : 120
      return sum + w
    }, 0)
    return colsWidth + extraWidth
  })

  /** 当前配置是否偏离默认（用于提示小圆点） */
  const isCustomized = computed<boolean>(() => {
    if (tableSize.value !== defaultSize) return true
    if (columnResizable.value !== defaultResizable) return true
    const defaults = buildDefaultItems(toValue(baseColumns))
    if (columnSettings.value.length !== defaults.length) return true
    for (let i = 0; i < defaults.length; i++) {
      const cur = columnSettings.value[i]
      const def = defaults[i]
      if (
        cur.key !== def.key ||
        cur.visible !== def.visible ||
        cur.width !== undefined ||
        cur.fixed !== def.fixed
      ) {
        return true
      }
    }
    return false
  })

  function setTableSize(size: TableDensity) {
    if (!VALID_DENSITIES.includes(size)) return
    tableSize.value = size
    persist()
  }

  function setColumnResizable(val: boolean) {
    columnResizable.value = val
    persist()
  }

  function setColumnVisible(key: string, visible: boolean) {
    const target = columnSettings.value.find((item) => item.key === key)
    if (!target || target.locked) return
    // 保底至少保留 1 个非锁定可见列（或全局至少 1 列可见）
    if (!visible) {
      const visibleCount = columnSettings.value.filter((item) => item.visible).length
      if (visibleCount <= 1) return
    }
    target.visible = visible
    persist()
  }

  function setAllVisible(visible: boolean) {
    const unlocked = columnSettings.value.filter((item) => !item.locked)
    if (unlocked.length === 0) return
    if (visible) {
      unlocked.forEach((item) => {
        item.visible = true
      })
    } else {
      // 取消全选时保留第一列可见，防止白屏
      unlocked.forEach((item, idx) => {
        item.visible = idx === 0
      })
    }
    persist()
  }

  function reorderColumns(fromIndex: number, toIndex: number) {
    const list = [...columnSettings.value]
    if (
      fromIndex < 0 ||
      toIndex < 0 ||
      fromIndex >= list.length ||
      toIndex >= list.length ||
      fromIndex === toIndex
    ) {
      return
    }
    if (list[fromIndex].locked || list[toIndex].locked) return
    const [moved] = list.splice(fromIndex, 1)
    list.splice(toIndex, 0, moved)
    columnSettings.value = list
    persist()
  }

  function setColumnWidth(dataIndex: string, width: number) {
    const target = columnSettings.value.find((item) => item.key === dataIndex)
    if (!target) return
    target.width = Math.max(50, Math.round(width))
    // column-resize 在 mousemove 期间高频触发，防抖持久化避免阻塞拖拽帧率
    if (resizePersistTimer) clearTimeout(resizePersistTimer)
    resizePersistTimer = setTimeout(() => {
      persist()
      resizePersistTimer = null
    }, 200)
  }

  function setColumnFixed(key: string, fixed?: TableColumnFixed) {
    const target = columnSettings.value.find((item) => item.key === key)
    if (!target || target.locked) return
    target.fixed = fixed
    persist()
  }

  function resetColumns() {
    tableSize.value = defaultSize
    columnResizable.value = defaultResizable
    columnSettings.value = buildDefaultItems(toValue(baseColumns))
    removeStoredConfig(storageKey)
  }

  return {
    columns,
    scrollX,
    tableSize,
    columnResizable,
    columnSettings,
    isCustomized,
    setTableSize,
    setColumnResizable,
    setColumnVisible,
    setAllVisible,
    reorderColumns,
    setColumnWidth,
    setColumnFixed,
    resetColumns,
  }
}
