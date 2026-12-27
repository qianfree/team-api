/** 流式工具调用参数（JSON 半成品）里的字符串字段提取。
 *
 *  工具模式下 `tool_delta` 逐片推送 arguments 原文（如 `{"code":"const a = 1;\n…`），
 *  整段 JSON 在 tool_end 之前并不闭合，直接 JSON.parse 会抛错。这里按 JSON 字符串
 *  语法边扫边解码：字段已闭合 → 返回完整值；流在字段中途截断 → 返回已到达的部分，
 *  跨分片的转义（末尾悬空 `\` 或 `\u`）安全丢弃不产生乱码。
 */

export interface PartialToolArgs {
  code: string
  old_text: string
  new_text: string
  /** 字段值已收到闭合引号（未闭合说明参数仍在流式到达） */
  closed: Record<'code' | 'old_text' | 'new_text', boolean>
  /** `done` 布尔参数（append_code 收尾标记），未解析到时为 undefined */
  done?: boolean
}

function skipWs(s: string, i: number): number {
  while (i < s.length && (s[i] === ' ' || s[i] === '\n' || s[i] === '\r' || s[i] === '\t')) i++
  return i
}

/** 从 start（指向开引号）读一个 JSON 字符串；截断时 closed=false，text 为已解码部分 */
function readJsonString(s: string, start: number): { text: string; end: number; closed: boolean } {
  let out = ''
  let i = start + 1
  while (i < s.length) {
    const ch = s[i]
    if (ch === '"') return { text: out, end: i + 1, closed: true }
    if (ch === '\\') {
      const n = s[i + 1]
      if (n === undefined) break // 转义符被分片截断：丢弃悬空反斜杠
      switch (n) {
        case '"': out += '"'; i += 2; continue
        case '\\': out += '\\'; i += 2; continue
        case '/': out += '/'; i += 2; continue
        case 'b': out += '\b'; i += 2; continue
        case 'f': out += '\f'; i += 2; continue
        case 'n': out += '\n'; i += 2; continue
        case 'r': out += '\r'; i += 2; continue
        case 't': out += '\t'; i += 2; continue
        case 'u': {
          const hex = s.slice(i + 2, i + 6)
          if (hex.length < 4) return { text: out, end: s.length, closed: false } // \uXXXX 未收全
          if (!/^[0-9a-fA-F]{4}$/.test(hex)) {
            out += n
            i += 2
            continue
          }
          out += String.fromCharCode(parseInt(hex, 16))
          i += 6
          continue
        }
        default: out += n; i += 2; continue
      }
    }
    out += ch
    i++
  }
  return { text: out, end: s.length, closed: false }
}

export function parsePartialArgs(raw: string): PartialToolArgs {
  const res: PartialToolArgs = {
    code: '',
    old_text: '',
    new_text: '',
    closed: { code: false, old_text: false, new_text: false },
  }
  if (!raw) return res

  let i = skipWs(raw, 0)
  if (raw[i] !== '{') return res
  i++
  while (i < raw.length) {
    i = skipWs(raw, i)
    if (raw[i] === ',') {
      i++
      continue
    }
    if (raw[i] === '}') break
    if (raw[i] !== '"') break

    const key = readJsonString(raw, i)
    if (!key.closed) break // 键名都没收全
    i = skipWs(raw, key.end)
    if (raw[i] !== ':') break
    i = skipWs(raw, i + 1)

    if (raw[i] === '"') {
      const val = readJsonString(raw, i)
      if (key.text === 'code' || key.text === 'old_text' || key.text === 'new_text') {
        res[key.text] = val.text
        res.closed[key.text] = val.closed
      }
      if (!val.closed) break // 截断在字符串中：后续字段尚未到达
      i = val.end
    } else {
      // 非字符串值（如 done:false）：跳到下一个顶层分隔符
      let j = i
      while (j < raw.length && raw[j] !== ',' && raw[j] !== '}') j++
      if (key.text === 'done' && raw.slice(i, j).trim() === 'true') res.done = true
      if (key.text === 'done' && raw.slice(i, j).trim() === 'false') res.done = false
      if (j >= raw.length) break
      i = j
    }
  }
  return res
}
