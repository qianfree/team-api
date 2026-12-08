import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export type ThemeMode = 'light' | 'dark' | 'auto'

const THEME_KEY = 'tenant_theme_mode'

// 与 index.html 防闪烁脚本保持同一份读取约定：手动选择存 light/dark，
// 未选择过（或值非法）一律 auto —— 跟随系统 prefers-color-scheme
function readStoredMode(): ThemeMode {
  const raw = localStorage.getItem(THEME_KEY)
  return raw === 'light' || raw === 'dark' ? raw : 'auto'
}

const systemDarkQuery = window.matchMedia('(prefers-color-scheme: dark)')

export const useThemeStore = defineStore('tenant-theme', () => {
  const mode = ref<ThemeMode>(readStoredMode())
  const systemDark = ref(systemDarkQuery.matches)

  // auto 模式下的实际生效结果；n-config-provider、图表等响应式场景统一读它
  const isDark = computed(() =>
    mode.value === 'dark' || (mode.value === 'auto' && systemDark.value),
  )

  function apply(): void {
    const dark = isDark.value
    // 自定义 CSS（main.css 语义 token / 暗色覆盖块）统一由 body[data-theme='dark'] 驱动；
    // naive-ui 组件库走 n-config-provider :theme（App.vue 读 isDark），两套各管各的
    if (dark) {
      document.body.dataset.theme = 'dark'
    } else {
      delete document.body.dataset.theme
    }
    // 让滚动条、输入框等原生控件跟随主题配色
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
  }

  function setMode(next: ThemeMode): void {
    mode.value = next
    localStorage.setItem(THEME_KEY, next)
    apply()
  }

  /** 顶栏按钮的直接切换：在当前生效主题的反面之间来回 */
  function toggle(): void {
    setMode(isDark.value ? 'light' : 'dark')
  }

  /** 应用启动时调用：注册系统偏好监听（auto 模式下系统切换主题实时生效）并应用一次 */
  function init(): void {
    systemDarkQuery.addEventListener('change', (e) => {
      systemDark.value = e.matches
      // 仅 auto 模式跟随系统；用户明确选过 light/dark 就不动
      if (mode.value === 'auto') apply()
    })
    apply()
  }

  return { mode, isDark, setMode, toggle, init }
})
