// 主题防闪烁：同步脚本在首帧渲染前按持久化偏好（缺省跟随系统）挂好暗色标记，
// 键名与 stores/theme.ts 的 THEME_KEY 保持一致。
// 必须保持外置文件（CSP script-src 'self' 禁止内联脚本）。
;(function () {
  try {
    var mode = localStorage.getItem('tenant_theme_mode')
    var dark =
      mode === 'dark' ||
      ((mode !== 'light' && mode !== 'dark') &&
        window.matchMedia('(prefers-color-scheme: dark)').matches)
    if (dark) {
      document.body.dataset.theme = 'dark'
    }
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
  } catch (e) {
    /* localStorage 不可用时保持亮色默认 */
  }
})()
