import { defineStore } from 'pinia'
import { ref, computed } from 'vue'

export type ThemeMode = 'light' | 'dark' | 'auto'

const THEME_KEY = 'admin_theme_mode'

// 与 index.html 防闪烁脚本保持同一份读取约定：手动选择存 light/dark，
// 未选择过（或值非法）一律 auto —— 跟随系统 prefers-color-scheme
function readStoredMode(): ThemeMode {
  const raw = localStorage.getItem(THEME_KEY)
  return raw === 'light' || raw === 'dark' ? raw : 'auto'
}

const systemDarkQuery = window.matchMedia('(prefers-color-scheme: dark)')

export const useThemeStore = defineStore('admin-theme', () => {
  const mode = ref<ThemeMode>(readStoredMode())
  const systemDark = ref(systemDarkQuery.matches)

  // auto 模式下的实际生效结果；图表、页面内 :style 等响应式场景统一读它
  const isDark = computed(() =>
    mode.value === 'dark' || (mode.value === 'auto' && systemDark.value),
  )

  function apply(): void {
    const dark = isDark.value
    // 自定义样式（styles/themes/*.css）的主题开关是 body[data-theme]；
    // Arco 官方暗色开关是 body.arco-theme-dark class + body[arco-theme] 属性。
    // 两套约定必须同时设置，缺一个就会漏掉对应侧的样式。
    // 注意：亮色模式不能挂任何 class/attr —— Arco 把亮色 token 定义在裸 body 选择器上，
    // 项目 :root 的亮色覆盖块因继承关系从未真正生效过；一旦挂上更高特异性的
    // body.arco-theme-light，那套未调准的休眠值就会生效，卡片背景会从纯白变浅灰。
    // （亮色 = 移除 data-theme，与租户端 stores/theme.ts 的约定一致）
    document.body.classList.toggle('arco-theme-dark', dark)
    if (dark) {
      document.body.dataset.theme = 'dark'
      document.body.setAttribute('arco-theme', 'dark')
    } else {
      delete document.body.dataset.theme
      document.body.removeAttribute('arco-theme')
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
