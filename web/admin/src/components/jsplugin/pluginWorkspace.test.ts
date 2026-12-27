import { describe, it, expect } from 'vitest'
import {
  type VirtualFile,
  listFiles,
  formatFileList,
  readFile,
  searchText,
  outlineCode,
  formatOutline,
  replaceLines,
  READ_FILE_MAX_LINES,
} from './pluginWorkspace'

function filesOf(...list: VirtualFile[]): Map<string, VirtualFile> {
  return new Map(list.map((f) => [f.path, f]))
}

const doc: VirtualFile = {
  path: 'attachments/api.md',
  content: '# 接口文档\n\n## 提交任务\nPOST /v1/video/generate\n\n参数：prompt、model、duration\n\n## 查询任务\nGET /result/:task_id\n返回 task_status 字段\n',
  purpose: '用户上传的接口文档',
}

const code: VirtualFile = {
  path: 'plugin.js',
  content: [
    'export const meta = {',
    '  key: "demo",',
    '  version: "1.0.0",',
    '  models: ["m1", "m2"],',
    '}',
    '',
    'const helper = () => 1',
    '',
    'export function decodeRequest(ctx) {',
    '  return { kind: "submit" }',
    '}',
    '',
    'export function buildSubmitRequest(ctx) {',
    '  return { url: "/submit" }',
    '}',
    '',
  ].join('\n'),
}

describe('listFiles / formatFileList', () => {
  it('工作区文件排最前，其余按路径排序，附带行数字节与说明', () => {
    const files = filesOf(doc, code, { path: 'reference/contract.md', content: 'a\nb\n' })
    const list = listFiles(files)
    expect(list.map((e) => e.path)).toEqual(['plugin.js', 'attachments/api.md', 'reference/contract.md'])
    expect(list[0].lines).toBe(16)
    expect(list[1].purpose).toBe('用户上传的接口文档')
    const res = formatFileList(files)
    expect(res.ok).toBe(true)
    expect(res.text).toContain('- plugin.js | 16 行')
    expect(res.text).not.toContain('内容不完整')
  })

  it('不完整的文件会被标注', () => {
    const files = filesOf({ ...doc, truncated: true })
    expect(formatFileList(files).text).toContain('内容不完整')
  })

  it('空文件列表返回提示', () => {
    expect(formatFileList(new Map()).text).toContain('没有可读取的文件')
  })
})

describe('readFile', () => {
  it('默认读取前 READ_FILE_MAX_LINES 行并带 L001: 前缀与续读提示', () => {
    const many: VirtualFile = { path: 'reference/big.js', content: Array.from({ length: 450 }, (_, i) => `line ${i + 1}`).join('\n') }
    const res = readFile(filesOf(many), 'reference/big.js')
    expect(res.ok).toBe(true)
    expect(res.text.startsWith('reference/big.js L1-L200 / 450 行，还有后续：用 start_line=201 继续\n')).toBe(true)
    const body = res.text.split('\n').slice(1)
    expect(body).toHaveLength(READ_FILE_MAX_LINES)
    expect(body[0]).toBe('L001: line 1')
    expect(body[199]).toBe('L200: line 200')
  })

  it('按行号区间切片', () => {
    const res = readFile(filesOf(code), 'plugin.js', 7, 10)
    expect(res.ok).toBe(true)
    expect(res.text.split('\n')[0]).toBe('plugin.js L7-L10 / 16 行，还有后续：用 start_line=11 继续')
    expect(res.text).toContain('L007: const helper = () => 1')
    expect(res.text).toContain('L010:   return { kind: "submit" }')
    expect(res.text).not.toContain('L011:')
    expect(res.summary).toBe('读取 plugin.js L7-L10')
  })

  it('路径前缀 ./ 与首尾空白被规范化', () => {
    expect(readFile(filesOf(code), '  ./plugin.js ', 1, 1).ok).toBe(true)
  })

  it('文件不存在 / 行号越界给出可操作的错误', () => {
    expect(readFile(filesOf(code), 'nope.js').ok).toBe(false)
    expect(readFile(filesOf(code), 'nope.js').text).toContain('list_files')
    const res = readFile(filesOf(code), 'plugin.js', 99)
    expect(res.ok).toBe(false)
    expect(res.text).toContain('共 16 行')
  })

  it('空文件读第 1 行视为越界', () => {
    const res = readFile(filesOf({ path: 'attachments/empty.md', content: '' }), 'attachments/empty.md')
    expect(res.ok).toBe(false)
  })
})

describe('searchText', () => {
  it('纯文本不区分大小写，跨全部文件检索，返回 path:L{n}: 片段', () => {
    const res = searchText(filesOf(doc, code), 'TASK_STATUS')
    expect(res.ok).toBe(true)
    expect(res.text).toContain('"TASK_STATUS" 命中 1 处')
    expect(res.text).toContain('attachments/api.md:L10: 返回 task_status 字段')
    expect(res.summary).toBe('检索 "TASK_STATUS" 命中 1 处')
  })

  it('限定 path 时只搜该文件', () => {
    const res = searchText(filesOf(doc, code), 'export', { path: 'plugin.js' })
    expect(res.text).toContain('plugin.js:L1:')
    expect(res.text).not.toContain('attachments/')
    expect(res.text).toContain('plugin.js:L9:')
  })

  it('正则模式与无效正则', () => {
    const res = searchText(filesOf(code), 'kind:\\s*"submit"', { isRegex: true })
    expect(res.text).toContain('命中 1 处')
    const bad = searchText(filesOf(code), '(', { isRegex: true })
    expect(bad.ok).toBe(false)
    expect(bad.text).toContain('正则表达式无效')
  })

  it('max_hits 截断与无命中提示', () => {
    const many: VirtualFile = { path: 'reference/x.md', content: Array.from({ length: 30 }, () => 'hit line').join('\n') }
    const res = searchText(filesOf(many), 'hit', { maxHits: 5 })
    expect(res.text).toContain('命中 30 处（只显示前 5 处')
    expect(res.text.split('\n').length).toBe(1 + 5)
    const none = searchText(filesOf(many), 'nothing-here')
    expect(none.ok).toBe(true)
    expect(none.text).toContain('没有命中')
  })

  it('超长行以命中点为中心截取', () => {
    const long = `${'x'.repeat(300)}needle${'y'.repeat(300)}`
    const res = searchText(filesOf({ path: 'reference/l.md', content: long }), 'needle')
    const snippet = res.text.split('\n')[1]
    expect(snippet).toContain('needle')
    expect(snippet.length).toBeLessThan(200)
  })
})

describe('outlineCode / formatOutline', () => {
  it('提取 meta 摘要与顶层声明的行号范围', () => {
    const { meta, entries } = outlineCode(code.content)
    expect(meta).toEqual({ key: 'demo', version: '1.0.0', models: 'm1,m2' })
    expect(entries.map((e) => [e.name, e.kind, e.exported, e.start, e.end])).toEqual([
      ['meta', 'const', true, 1, 5],
      ['helper', 'const', false, 7, 7],
      ['decodeRequest', 'function', true, 9, 11],
      ['buildSubmitRequest', 'function', true, 13, 15],
    ])
    const res = formatOutline(code)
    expect(res.text).toContain('meta: key=demo，version=1.0.0，models=m1,m2')
    expect(res.text).toContain('- L009-L011 export function decodeRequest')
    expect(res.text).toContain('- L007-L007 const helper')
  })

  it('meta 之后的顶层常量不污染 meta 摘要', () => {
    const src = ['export const meta = {', '  key: "a"', '}', 'const other = {', '  key: "b"', '}'].join('\n')
    expect(outlineCode(src).meta).toEqual({ key: 'a' })
  })

  it('没有 meta 时给出提示', () => {
    expect(formatOutline({ path: 'plugin.js', content: 'const a = 1\n' }).text).toContain('未识别到 export const meta')
  })
})

describe('replaceLines', () => {
  it('替换闭区间（多行换多行 / 换成空）', () => {
    const r = replaceLines(code.content, 7, 7, 'const helper = () => 2\nconst extra = 3')
    expect(r.ok).toBe(true)
    if (!r.ok) return
    expect(r.replaced).toBe(1)
    const lines = r.content.split('\n')
    expect(lines.slice(5, 9)).toEqual(['', 'const helper = () => 2', 'const extra = 3', ''])
    const cleared = replaceLines('a\nb\nc', 2, 2, '')
    expect(cleared.ok && cleared.content === 'a\nc').toBe(true)
  })

  it('end_line 超出总行数时按末行截断', () => {
    const r = replaceLines('a\nb\nc', 2, 99, 'B')
    expect(r.ok && r.content === 'a\nB').toBe(true)
  })

  it('非法区间给出错误', () => {
    expect(replaceLines('a\nb', 0, 1, 'x').ok).toBe(false)
    expect(replaceLines('a\nb', 2, 1, 'x').ok).toBe(false)
    expect(replaceLines('a\nb', 5, 6, 'x').ok).toBe(false)
    expect(replaceLines('a\nb', 1.5, 2, 'x').ok).toBe(false)
  })
})
