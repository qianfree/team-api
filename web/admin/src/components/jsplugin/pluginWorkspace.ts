/**
 * 插件生成工作台的虚拟文件空间（纯函数）：模型经 list_files / read_file / search_text /
 * outline_code 按需读取资源，而不是把契约、模板、参考插件、用户文档全量塞进提示词。
 *
 * 三类路径：
 *   - plugin.js          工作区源码（可写：write/append/edit/replace_lines 作用于此）
 *   - attachments/<name> 用户上传的 API 文档（刷新后可能只剩开头，见 truncated）
 *   - reference/...      契约细则、golden 模板、仓库内置真实插件（后端下发，只读）
 *
 * 工具结果一律是带行号的文本（L001: 前缀），让模型能直接按行号 read_file / replace_lines。
 *
 * 词条口径：text 字段回传给模型，属模型输入，保持中文不词条化（方案 1.3）；
 * summary 字段展示在工具调用条（界面文案），经 tr 词条化。
 */

import { tr } from '@/i18n'

export interface VirtualFile {
  path: string
  content: string
  /** 一句话用途（list_files 展示） */
  purpose?: string
  /** 内容不完整：附件刷新后只剩开头，或工作区源码尚待续写 */
  truncated?: boolean
}

export interface FileListEntry {
  path: string
  lines: number
  bytes: number
  purpose?: string
  truncated?: boolean
}

export interface WorkspaceResult {
  ok: boolean
  /** 回传给模型的工具结果文本 */
  text: string
  /** 界面摘要 */
  summary?: string
}

export const READ_FILE_MAX_LINES = 200
export const SEARCH_DEFAULT_MAX_HITS = 20
/** 检索命中行的片段最大宽度（字符） */
const SEARCH_SNIPPET_WIDTH = 160

export type VirtualFiles = Map<string, VirtualFile>

export const lineCountOf = (s: string): number => (s === '' ? 0 : s.split(/\r?\n/).length)
export const byteSizeOf = (s: string): number => new TextEncoder().encode(s).length

/** 行号前缀格式：L001（三位补零，超过 999 自然延长） */
export function padLine(n: number): string {
  return String(n).padStart(3, '0')
}

export function listFiles(files: VirtualFiles): FileListEntry[] {
  const out: FileListEntry[] = []
  files.forEach((f) => {
    out.push({
      path: f.path,
      lines: lineCountOf(f.content),
      bytes: byteSizeOf(f.content),
      purpose: f.purpose,
      truncated: f.truncated,
    })
  })
  // 工作区文件排最前，其余按路径排序，输出稳定
  out.sort((a, b) => {
    const aw = a.path === 'plugin.js' ? 0 : 1
    const bw = b.path === 'plugin.js' ? 0 : 1
    return aw - bw || a.path.localeCompare(b.path)
  })
  return out
}

export function formatFileList(files: VirtualFiles): WorkspaceResult {
  const entries = listFiles(files)
  if (!entries.length) return { ok: true, text: '当前没有可读取的文件。', summary: tr('jsplugin.workspace.summaryNoFiles') }
  const lines = ['可读取的文件（path | 行数 | 字节 | 说明）：']
  for (const e of entries) {
    lines.push(
      `- ${e.path} | ${e.lines} 行 | ${e.bytes} B${e.truncated ? ' | 内容不完整' : ''}${e.purpose ? ` | ${e.purpose}` : ''}`,
    )
  }
  lines.push('用 read_file(path, start_line, end_line) 按行切片读取，search_text 检索关键词。')
  return { ok: true, text: lines.join('\n'), summary: tr('jsplugin.workspace.summaryFiles', { count: entries.length }) }
}

/** 按行切片读取：默认最多 READ_FILE_MAX_LINES 行，带 L001: 行号前缀 */
export function readFile(
  files: VirtualFiles,
  path: string,
  startLine?: number,
  endLine?: number,
): WorkspaceResult {
  const file = files.get(normalizePath(path))
  if (!file) return { ok: false, text: `文件不存在：${path}。可先调用 list_files 查看可用文件。`, summary: tr('jsplugin.workspace.summaryFileMissing') }
  const all = file.content === '' ? [] : file.content.split(/\r?\n/)
  const total = all.length
  const start = Math.max(1, Math.floor(startLine || 1))
  if (start > total) {
    return {
      ok: false,
      text: `start_line=${start} 超出范围（${path} 共 ${total} 行）。`,
      summary: tr('jsplugin.workspace.summaryLineOutOfRange'),
    }
  }
  const maxEnd = Math.min(total, start + READ_FILE_MAX_LINES - 1)
  const end = Math.min(maxEnd, endLine ? Math.max(start, Math.floor(endLine)) : maxEnd)
  const body = all
    .slice(start - 1, end)
    .map((l, i) => `L${padLine(start + i)}: ${l}`)
    .join('\n')
  const hasMore = end < total
  const header = `${file.path} L${start}-L${end} / ${total} 行${file.truncated ? '（内容不完整）' : ''}${
    hasMore ? `，还有后续：用 start_line=${end + 1} 继续` : ''
  }`
  return {
    ok: true,
    text: `${header}\n${body}`,
    summary: tr('jsplugin.workspace.summaryRead', { name: shortName(file.path), start, end }),
  }
}

export interface SearchOptions {
  path?: string
  isRegex?: boolean
  maxHits?: number
}

/** 在指定文件或全部文件里检索：返回 path:L{n}: 片段，默认最多 SEARCH_DEFAULT_MAX_HITS 处 */
export function searchText(files: VirtualFiles, pattern: string, opts: SearchOptions = {}): WorkspaceResult {
  if (!pattern) return { ok: false, text: 'pattern 不能为空。' }
  let matcher: (line: string) => number
  if (opts.isRegex) {
    let re: RegExp
    try {
      re = new RegExp(pattern)
    } catch (e) {
      return { ok: false, text: `正则表达式无效：${(e as Error).message}` }
    }
    matcher = (line) => {
      const m = re.exec(line)
      return m ? m.index : -1
    }
  } else {
    const needle = pattern.toLowerCase()
    matcher = (line) => line.toLowerCase().indexOf(needle)
  }
  const maxHits = opts.maxHits && opts.maxHits > 0 ? Math.min(opts.maxHits, 200) : SEARCH_DEFAULT_MAX_HITS
  const scope: VirtualFile[] = []
  if (opts.path) {
    const f = files.get(normalizePath(opts.path))
    if (!f) return { ok: false, text: `文件不存在：${opts.path}。`, summary: tr('jsplugin.workspace.summaryFileMissing') }
    scope.push(f)
  } else {
    const ordered = listFiles(files)
    for (const e of ordered) scope.push(files.get(e.path) as VirtualFile)
  }
  const hits: string[] = []
  let total = 0
  for (const f of scope) {
    const lines = f.content === '' ? [] : f.content.split(/\r?\n/)
    for (let i = 0; i < lines.length; i++) {
      const idx = matcher(lines[i])
      if (idx < 0) continue
      total++
      if (hits.length < maxHits) hits.push(`${f.path}:L${i + 1}: ${snippet(lines[i], idx)}`)
    }
  }
  const truncated = total > maxHits
  if (!total) {
    return {
      ok: true,
      text: `"${pattern}" 没有命中${opts.path ? `（${opts.path}）` : ''}。`,
      summary: tr('jsplugin.workspace.summarySearchNoHit'),
    }
  }
  const text = `"${pattern}" 命中 ${total} 处${truncated ? `（只显示前 ${maxHits} 处，可用 path 限定文件或 max_hits 调大）` : ''}：\n${hits.join('\n')}`
  return { ok: true, text, summary: tr('jsplugin.workspace.summarySearch', { pattern, count: total }) }
}

/** 取命中位置附近的一段：超长行以命中点为中心截取 */
function snippet(line: string, hitIndex: number): string {
  const s = line.trim()
  if (s.length <= SEARCH_SNIPPET_WIDTH) return s
  const center = Math.max(0, hitIndex - (line.length - line.trimStart().length))
  const half = SEARCH_SNIPPET_WIDTH / 2
  const from = Math.max(0, Math.min(center - half, s.length - SEARCH_SNIPPET_WIDTH))
  const to = Math.min(s.length, from + SEARCH_SNIPPET_WIDTH)
  return `${from > 0 ? '…' : ''}${s.slice(from, to)}${to < s.length ? '…' : ''}`
}

export interface OutlineEntry {
  name: string
  kind: 'function' | 'const'
  exported: boolean
  start: number
  end: number
}

export interface CodeOutline {
  /** meta 摘要（key / version / models 等，解析不到的字段省略） */
  meta: Record<string, string>
  entries: OutlineEntry[]
}

const metaFieldRe = /^\s*(key|version|fetchMode|standardVideos|modelsFromConfig)\s*:\s*["']([^"']+)["']/
const metaModelsRe = /^\s*models\s*:\s*\[([^\]]*)\]/
const topLevelRe =
  /^(export\s+)?(?:async\s+)?(?:function\s*\*?\s*([A-Za-z_$][\w$]*)|(?:const|let|var)\s+([A-Za-z_$][\w$]*))/

/** 提取 meta 摘要与顶层声明（行首无缩进的 function / const）及其行号范围。
 *  结束行取下一个顶层声明的前一行（近似，够模型按行号定位用） */
export function outlineCode(content: string): CodeOutline {
  const lines = content === '' ? [] : content.split(/\r?\n/)
  const meta: Record<string, string> = {}
  const entries: OutlineEntry[] = []
  let inMeta = false
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]
    // meta 对象体是非空缩进行；遇到非缩进行即已离开 meta
    if (inMeta && line.trim() && !/^\s/.test(line)) inMeta = false
    if (inMeta) {
      const fm = metaFieldRe.exec(line)
      if (fm && !meta[fm[1]]) meta[fm[1]] = fm[2]
      const mm = metaModelsRe.exec(line)
      if (mm && !meta.models) meta.models = mm[1].replace(/["'\s]/g, '')
    }
    if (/^\s/.test(line) || !line.trim()) continue
    if (/^\s*export\s+const\s+meta\s*=/.test(line)) inMeta = true
    const m = topLevelRe.exec(line)
    if (!m) continue
    entries.push({
      name: m[2] || m[3],
      kind: m[2] ? 'function' : 'const',
      exported: Boolean(m[1]),
      start: i + 1,
      end: lines.length,
    })
  }
  // 结束行 = 下一个顶层声明之前最后一个非空行（尾部空行不算进范围）
  const lastNonBlankBefore = (limit: number): number => {
    let i = limit
    while (i > 0 && !lines[i - 1].trim()) i--
    return i
  }
  for (let i = 0; i < entries.length; i++) {
    entries[i].end = lastNonBlankBefore(i + 1 < entries.length ? entries[i + 1].start - 1 : lines.length)
  }
  return { meta, entries }
}

export function formatOutline(file: VirtualFile): WorkspaceResult {
  const { meta, entries } = outlineCode(file.content)
  const lines = [`${file.path} 结构概览（共 ${lineCountOf(file.content)} 行）：`]
  const metaParts = Object.entries(meta).map(([k, v]) => `${k}=${v}`)
  lines.push(metaParts.length ? `meta: ${metaParts.join('，')}` : 'meta: 未识别到 export const meta')
  if (!entries.length) lines.push('（没有识别到顶层声明）')
  for (const e of entries) {
    lines.push(`- L${padLine(e.start)}-L${padLine(e.end)} ${e.exported ? 'export ' : ''}${e.kind} ${e.name}`)
  }
  return { ok: true, text: lines.join('\n'), summary: tr('jsplugin.workspace.summaryOutline', { name: shortName(file.path) }) }
}

/** 按行号区间替换（1 起始、闭区间）：解决 old_text 因空白/引号/长片段匹配失败的痛点 */
export function replaceLines(
  content: string,
  startLine: number,
  endLine: number,
  newText: string,
): { ok: true; content: string; replaced: number } | { ok: false; error: string } {
  const lines = content === '' ? [] : content.split(/\r?\n/)
  const total = lines.length
  if (!Number.isInteger(startLine) || !Number.isInteger(endLine)) {
    return { ok: false, error: 'start_line / end_line 必须是整数（1 起始）。' }
  }
  if (startLine < 1 || endLine < startLine) {
    return { ok: false, error: `行号区间无效：${startLine}-${endLine}（须 1 ≤ start_line ≤ end_line）。` }
  }
  if (startLine > total) {
    return { ok: false, error: `start_line=${startLine} 超出范围（当前共 ${total} 行）。请先 read_file 确认行号。` }
  }
  const end = Math.min(endLine, total)
  const replacement = newText === '' ? [] : newText.replace(/\n$/, '').split(/\r?\n/)
  const out = [...lines.slice(0, startLine - 1), ...replacement, ...lines.slice(end)]
  return { ok: true, content: out.join('\n'), replaced: end - startLine + 1 }
}

function normalizePath(p: string): string {
  return String(p || '').trim().replace(/^\.?\//, '')
}

function shortName(path: string): string {
  const idx = path.lastIndexOf('/')
  return idx >= 0 ? path.slice(idx + 1) : path
}
