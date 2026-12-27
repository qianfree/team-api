import { describe, it, expect } from 'vitest'
import type { ChatMsg } from './useAiAssistantChat'
import { flattenForApi, attachmentToc, formatToc, parsePlan, salvageTruncatedArgs } from './chatHistory'

let seq = 0
function msg(partial: Partial<ChatMsg> & Pick<ChatMsg, 'role' | 'parts'>): ChatMsg {
  return { id: ++seq, ts: 0, ...partial }
}

const writeCall = {
  id: 'call_1',
  name: 'write_code',
  arguments: JSON.stringify({ code: 'export const meta = { key: "demo" }\n' }),
}

describe('flattenForApi', () => {
  it('工具模式：带 toolCalls 的助手消息不重建代码围栏，代码只在 arguments 里出现一次', () => {
    const out = flattenForApi(
      [
        msg({ role: 'user', parts: [{ type: 'text', content: '写一个插件' }] }),
        msg({
          role: 'assistant',
          parts: [
            { type: 'text', content: '好的，开始写入。' },
            { type: 'code', content: 'export const meta = { key: "demo" }\n', lang: 'js' },
          ],
          toolCalls: [writeCall],
        }),
        msg({ role: 'tool', parts: [{ type: 'text', content: '已写入 1 行' }], toolCallId: 'call_1' }),
      ],
      { toolMode: true },
    )
    expect(out).toHaveLength(3)
    const assistant = out[1]
    expect(assistant.role).toBe('assistant')
    expect(assistant.content).toBe('好的，开始写入。')
    expect(assistant.content).not.toContain('````')
    expect(assistant.content).not.toContain('export const meta')
    expect(assistant.tool_calls).toEqual([
      { id: 'call_1', type: 'function', function: { name: 'write_code', arguments: writeCall.arguments } },
    ])
    expect(out[2]).toEqual({ role: 'tool', content: '已写入 1 行', tool_call_id: 'call_1' })
  })

  it('工具模式：助手消息只有代码 part 时 content 为空字符串，而不是围栏', () => {
    const out = flattenForApi(
      [msg({ role: 'assistant', parts: [{ type: 'code', content: 'const a = 1\n', lang: 'js' }], toolCalls: [writeCall] })],
      { toolMode: true },
    )
    expect(out[0].content).toBe('')
    expect(out[0].tool_calls).toHaveLength(1)
  })

  it('工具模式：有思考内容的助手消息附带 reasoning_content', () => {
    const out = flattenForApi(
      [msg({ role: 'assistant', parts: [], thinking: '先想结构…', toolCalls: [writeCall] })],
      { toolMode: true },
    )
    expect(out[0].reasoning_content).toBe('先想结构…')
  })

  it('非工具模式（全局助手 / 计费表达式）：不附带 reasoning_content', () => {
    const out = flattenForApi(
      [msg({ role: 'assistant', parts: [{ type: 'text', content: 'ok' }], thinking: '思考中' })],
      { toolMode: false },
    )
    expect(out[0].reasoning_content).toBeUndefined()
    expect('reasoning_content' in out[0]).toBe(false)
  })

  it('无 toolCalls 的助手消息（围栏降级模式）仍重建四反引号围栏', () => {
    const out = flattenForApi(
      [msg({ role: 'assistant', parts: [{ type: 'code', content: 'const a = 1\n', lang: 'js' }] })],
      { toolMode: true },
    )
    expect(out[0].content).toBe('````js\nconst a = 1\n\n````')
    expect(out[0].tool_calls).toBeUndefined()
  })

  it('思考备忘（memo）一律丢弃，含旧会话里持久化下来的', () => {
    const out = flattenForApi(
      [
        msg({ role: 'user', parts: [{ type: 'text', content: '真实需求' }] }),
        msg({ role: 'user', parts: [{ type: 'text', content: '【上轮思考备忘】…' }], memo: true, hidden: true }),
        msg({ role: 'user', parts: [{ type: 'text', content: '更新的备忘' }], memo: true, hidden: true }),
      ],
      { toolMode: true },
    )
    expect(out).toHaveLength(1)
    expect(out[0].content).toBe('真实需求')
  })

  it('基线源码（seedOnly）与空壳助手消息不进历史', () => {
    const out = flattenForApi(
      [
        msg({ role: 'assistant', parts: [{ type: 'code', content: 'const base = 1\n', lang: 'js' }], seedOnly: true }),
        msg({ role: 'user', parts: [{ type: 'text', content: '升级它' }] }),
        msg({ role: 'assistant', parts: [] }),
      ],
      { toolMode: true },
    )
    expect(out.map((m) => m.role)).toEqual(['user'])
  })

  it('用户附件：非工具模式重建为附件名标注 + 四反引号围栏', () => {
    const out = flattenForApi(
      [
        msg({
          role: 'user',
          parts: [
            { type: 'text', content: '按文档写' },
            { type: 'file', content: '# API\n```js\nx\n```\n', file: { name: 'doc.md', size: 20 } },
          ],
        }),
      ],
      { toolMode: false },
    )
    expect(out[0].content).toContain('按文档写')
    expect(out[0].content).toContain('[附件 doc.md]')
    expect(out[0].content).toContain('````\n# API')
  })

  it('用户附件：工具模式不再全文内联，改为虚拟文件指引 + 内容目录', () => {
    const out = flattenForApi(
      [
        msg({
          role: 'user',
          parts: [
            { type: 'text', content: '按文档写' },
            {
              type: 'file',
              content: '# API 说明\nGET /v1/x\n\n响应参数：task_id、status\n',
              file: { name: 'doc.md', size: 20, truncated: true },
            },
          ],
        }),
      ],
      { toolMode: true },
    )
    expect(out[0].content).toContain('按文档写')
    expect(out[0].content).toContain(
      '[附件 doc.md（5 行，刷新后仅保留开头部分）已挂载为 attachments/doc.md。内容目录（read_file 用行号定位）：\nL001: # API 说明\nL002: GET /v1/x',
    )
    // 正文不内联（目录里只有标题/端点行），围栏也不出现
    expect(out[0].content).not.toContain('task_id')
    expect(out[0].content).not.toContain('````')
  })

  it('无目录条目的附件回落到通用指引', () => {
    const out = flattenForApi(
      [msg({ role: 'user', parts: [{ type: 'file', content: '普通正文，没有标题和端点\n', file: { name: 'a.txt', size: 10 } }] })],
      { toolMode: true },
    )
    expect(out[0].content).toContain('已挂载为 attachments/a.txt，用 read_file / search_text 按需读取')
  })
})

describe('attachmentToc / formatToc', () => {
  it('提取 markdown 标题与 HTTP 端点行（带行号），普通正文不计；缩进标题 trim 后照常识别', () => {
    const toc = attachmentToc('# 首页\n\n正文一行\n\n## 提交任务\nPOST /v1/video/generations\n\n响应字段 task_id\n')
    expect(toc).toEqual([
      { line: 1, text: '# 首页' },
      { line: 5, text: '## 提交任务' },
      { line: 6, text: 'POST /v1/video/generations' },
    ])
    expect(attachmentToc('  ## 缩进标题\n')).toEqual([{ line: 1, text: '## 缩进标题' }])
  })

  it('重复条目去重，封顶 40 条，超长行跳过', () => {
    const dup = Array.from({ length: 60 }, () => '# 标题\nGET /v1/x\n').join('') // 每组两行重复
    const toc = attachmentToc(dup)
    expect(toc).toEqual([
      { line: 1, text: '# 标题' },
      { line: 2, text: 'GET /v1/x' },
    ])
    const many = Array.from({ length: 60 }, (_, i) => `## 章节 ${i + 1}\n`).join('')
    expect(attachmentToc(many)).toHaveLength(40)
    expect(attachmentToc(`#${'x'.repeat(100)}\n# 短标题\n`)).toEqual([{ line: 2, text: '# 短标题' }])
    expect(attachmentToc('')).toEqual([])
  })

  it('formatToc：目录非空时带 L 前缀（与 read_file 行号格式一致），空目录回落通用指引', () => {
    expect(formatToc([{ line: 12, text: '## 提交任务' }])).toBe('。内容目录（read_file 用行号定位）：\nL012: ## 提交任务')
    expect(formatToc([{ line: 123, text: 'POST /v1/x' }])).toContain('L123: POST /v1/x')
    expect(formatToc([])).toBe('，用 read_file / search_text 按需读取')
  })
})

describe('flattenForApi 滚动折叠', () => {
  const readCall = (id: string, summary: string) => ({ id, name: 'read_file', arguments: '{"path":"reference/contract.md"}', summary })
  const writeCall2 = (id: string) => ({ id, name: 'write_code', arguments: '{"code":"const a = 1"}', summary: '写入 1 行' })
  const assistant = (_id: string, call: ReturnType<typeof readCall>) =>
    msg({ role: 'assistant', parts: [], toolCalls: [call] })
  const tool = (id: string, content: string) => msg({ role: 'tool', parts: [{ type: 'text', content }], toolCallId: id })

  it('早于最近 6 条助手消息的只读结果被折叠，最近 6 条与写类结果保持原样', () => {
    const msgs: ChatMsg[] = [msg({ role: 'user', parts: [{ type: 'text', content: '需求' }] })]
    for (let i = 0; i < 8; i++) {
      const call = i === 2 ? writeCall2(`w${i}`) : readCall(`r${i}`, `读取 contract.md L${i}`)
      msgs.push(assistant(`r${i}`, call as ReturnType<typeof readCall>))
      msgs.push(tool(call.id, `L001: 第 ${i} 段内容`))
    }
    const out = flattenForApi(msgs, { toolMode: true })
    const tools = out.filter((m) => m.role === 'tool')
    expect(tools).toHaveLength(8)
    // 8 条助手消息：折叠早于 index 2 的（即第 0、1 条），第 2 条是写类不折叠
    expect(tools[0].content).toBe('[已折叠：读取 contract.md L0，需要时重新调用]')
    expect(tools[1].content).toBe('[已折叠：读取 contract.md L1，需要时重新调用]')
    expect(tools[2].content).toBe('L001: 第 2 段内容')
    expect(tools[3].content).toBe('L001: 第 3 段内容')
    expect(tools[7].content).toBe('L001: 第 7 段内容')
    // 配对不变
    expect(tools[0].tool_call_id).toBe('r0')
  })

  it('非工具模式不折叠', () => {
    const msgs = [msg({ role: 'user', parts: [{ type: 'text', content: '需求' }] })]
    for (let i = 0; i < 8; i++) {
      msgs.push(assistant(`r${i}`, readCall(`r${i}`, 'x')))
      msgs.push(tool(`r${i}`, `L001: 第 ${i} 段内容`))
    }
    const out = flattenForApi(msgs, { toolMode: false })
    expect(out[2].content).toBe('L001: 第 0 段内容')
  })
})

describe('salvageTruncatedArgs', () => {
  it('截断在 code 字符串中途的 write_code：提取已到达的源码', () => {
    const partial = '{"code":"const a = 1;\\nfunction f() {\\n  return a'
    expect(salvageTruncatedArgs({ name: 'write_code', arguments: partial })).toBe(
      'const a = 1;\nfunction f() {\n  return a',
    )
  })

  it('code 已闭合、截断在后续字段：提取完整 code', () => {
    const partial = '{"code":"const a = 1;\\n","done": tr'
    expect(salvageTruncatedArgs({ name: 'append_code', arguments: partial })).toBe('const a = 1;\n')
  })

  it('参数本就是合法 JSON 时不抢救（返回 null）', () => {
    expect(salvageTruncatedArgs({ name: 'write_code', arguments: '{"code":"ok"}' })).toBeNull()
  })

  it('非写入类工具、或没有可用 code 时返回 null', () => {
    expect(salvageTruncatedArgs({ name: 'edit_code', arguments: '{"old_text":"a","new_text":"' })).toBeNull()
    expect(salvageTruncatedArgs({ name: 'write_code', arguments: '{"code":"' })).toBeNull()
    expect(salvageTruncatedArgs({ name: 'validate_code', arguments: '{}' })).toBeNull()
    expect(salvageTruncatedArgs({ name: 'write_code', arguments: '' })).toBeNull()
  })
})

describe('parsePlan', () => {
  it('解析 update_plan 的 steps：丢弃无标题项，非法状态回落 pending', () => {
    expect(
      parsePlan([
        { title: ' 读取契约 ', status: 'done' },
        { title: '写 meta', status: 'in_progress' },
        { title: '校验', status: 'bogus' },
        { title: '', status: 'done' },
        'garbage',
        null,
      ]),
    ).toEqual([
      { title: '读取契约', status: 'done' },
      { title: '写 meta', status: 'in_progress' },
      { title: '校验', status: 'pending' },
    ])
    expect(parsePlan(undefined)).toEqual([])
    expect(parsePlan('x')).toEqual([])
  })
})
