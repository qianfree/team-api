/**
 * 统一将时间值格式化为 `YYYY-MM-DD HH:mm:ss`（本地时区、零填充）。
 * 空值或非法时间返回 `-`，避免不同页面混用 `toLocaleString()` 导致的斜杠/非零填充格式差异。
 */
export function formatDateTime(val: string | number | Date | null | undefined): string {
  if (val == null || val === '') return '-'
  const d = val instanceof Date ? val : new Date(val)
  if (Number.isNaN(d.getTime())) return String(val)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}
