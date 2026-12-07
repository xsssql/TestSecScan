// ============================================================================
// base64Text.ts —— 「这段文本是不是 base64」的唯一判定口径（2026-10-21 新增）
// ============================================================================
//
// 背景（用户 2026-10-21 反馈）：
//   「数据包重放」里，从其它模块发来的数据包点过「发送」后，请求内容 / 响应内容
//   的高亮报文框会变成一整串 base64；切页签、重新进入模块后同样复现。
//
// 根因：
//   重放内存里 `requestText` / `responseText` 统一存 base64，展示时靠
//   「这段文本像不像 base64」再解码回明文。旧判定**只统计非 '=' 字符**并要求
//   其数量是 4 的倍数：
//       报文长度 3n+1 / 3n+2 → btoa 后带 1~2 个 '=' 补齐
//       → 非补齐字符数 = 4k-1 / 4k-2 → 被误判为「不是 base64」
//       → 解码被跳过，base64 原样塞进编辑器。
//   绝大多数 HTTP 报文的字节数都不是 3 的倍数，所以症状几乎必现；又因为只有
//   重新装载（切页签 / 切包 / 模块重新可见）才会走这段判定，看起来就像
//   「点了发送之后内容被改写成了 base64」。
//
// 正确口径：**含补齐符 '=' 在内**，有效字符数必须是 4 的倍数；'=' 只能出现在
// 末尾且最多 2 个。CR/LF 属于换行包装，直接忽略；Hex 视图还允许空格/制表符分隔。
//
// 纯函数、无依赖，便于单测（tests/replayBase64Padding.test.ts）。
// ============================================================================

export interface Base64TextOptions {
  /** 允许空格/制表符作为分隔（Hex 视图的宽松口径）；默认只忽略 CR/LF */
  allowSpaces?: boolean
  /** 最少有效字符数（含 '='），默认 4 */
  minChars?: number
}

/** 是否为可解码的 base64 文本（长度按 4 对齐，补齐符只允许出现在末尾） */
export function isBase64Text(s: string, opts: Base64TextOptions = {}): boolean {
  if (!s) return false
  const allowSpaces: boolean = opts.allowSpaces === true
  const minChars: number = Math.max(4, opts.minChars ?? 4)

  let len = 0   // 有效字符数（**含 '='**——旧实现漏算它，带补齐的报文全被判错）
  let pad = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c === 10 || c === 13) continue                    // \n / \r 换行包装
    if (allowSpaces && (c === 32 || c === 9)) continue    // 空格 / 制表符分隔
    if (c === 61) {                                       // '='
      if (++pad > 2) return false                         // 最多两个补齐符
      len++
      continue
    }
    if (pad > 0) return false                             // '=' 之后不得再有数据
    if (!((c >= 65 && c <= 90) || (c >= 97 && c <= 122) ||
          (c >= 48 && c <= 57) || c === 43 || c === 47)) return false
    len++
  }
  return len >= minChars && len % 4 === 0
}
