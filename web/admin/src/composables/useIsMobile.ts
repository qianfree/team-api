import { ref, onMounted, onBeforeUnmount } from 'vue'

/**
 * 响应式断点检测：当前视口宽度 < breakpoint 时视为移动端。
 * 默认 768（对应 Tailwind 的 md 断点），超过则在桌面/移动之间实时切换。
 *
 * 直接返回 isMobile ref（无须解构）：
 *   const isMobile = useIsMobile()
 *   watch(isMobile, v => { ... })
 */
export function useIsMobile(breakpoint = 768) {
  const isMobile = ref(false)
  let mql: MediaQueryList | null = null

  function update(e: MediaQueryListEvent | MediaQueryList) {
    isMobile.value = !e.matches
  }

  onMounted(() => {
    // 监听 (min-width: breakpoint) 并取反，与 CSS @media (min-width: 768px) 严格互补，
    // 避免 Windows 非整数 DPI 缩放下 (max-width: 767px) 与 (min-width: 768px) 之间出现亚像素死区
    mql = window.matchMedia(`(min-width: ${breakpoint}px)`)
    update(mql)
    mql.addEventListener('change', update)
  })

  onBeforeUnmount(() => {
    mql?.removeEventListener('change', update)
    mql = null
  })

  return isMobile
}
