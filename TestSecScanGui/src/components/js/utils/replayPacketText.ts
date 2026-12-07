// ============================================================================
// replayPacketText.ts —— 重放入口的「字段口径归一化」（2026-09-22 新增）
// ============================================================================
//
// 背景（用户 2026-09-22 反馈）：
// 「新建Web任务 > 扫描URL」右键「发送到重放模块」后，重放编辑器里的报文变成
//
//     GET /ping.php?host=127.0.0.1 HTTP/1.1
//     Host: 10.10.10.192:811
//     VXNlci1BZ2VudDogTW96aWxsYS81LjAg...（一整行 base64）
//
// 根因：同一个字段有**两类生产者、两套编码约定** ——
//   · **控制器下发的流量行**：`config.HttpCapturedFlow` 里 `RequestHeadersRaw` /
//     `RawRequestOriginal` / `RawResponseOriginal` 都是 `[]byte`，JSON 编码后是 **base64**；
//     （旁证：`HTTP_ScanUrl.vue` 展示时写的是 `base64ToUtf8(currentRow.RequestHeadersRaw)`）
//   · **代码审计面板 / AI 面板**手工构造的载荷：是**纯文本**。
// 而消费端（`tools.buildRawHttpRequest`、`ReplayModule` 的两个接收函数）此前一律按纯文本处理，
// 于是控制器来的那一类被**原样拼进报文**：请求行与 Host 是明文、后面跟一整块 base64，报文废掉。
//
// 本模块只做一件事：**宁可漏判、不可误判**地把"看起来是 base64 的文本字段"还原成文本。
// 纯函数、无任何依赖（便于单测）。
// ============================================================================

/**
 * 若 `v` 看起来是 base64 编码的文本，则解码返回；否则原样返回。
 *
 * 判定条件（全部满足才算 base64）：
 *   1. **单行** —— base64 里没有换行，含换行 ⇒ 一定是普通文本（真实报文头部必然多行）；
 *   2. 长度 ≥ 8 且是 **4 的倍数**，字符集仅 `A-Za-z0-9+/`（末尾允许 `=` 补齐）；
 *   3. 解码结果**不含 NUL** —— 含 NUL 说明是二进制（如图片响应），不该当文本用；
 *   4. 解码结果**含 `:`** —— 头部文本必然有 `Key: Value`；
 *      这一条挡住了"单行纯文本恰好也是合法 base64"的误判（如 `Cookie=abcd` 之类无冒号值）。
 */
export function decodeMaybeBase64Text(v: unknown): string {
  const s = String(v ?? '')
  if (!s) return s
  if (/[\r\n]/.test(s)) return s                 // 多行 ⇒ 不是 base64
  const compact = s.trim()
  if (compact.length < 8 || compact.length % 4 !== 0) return s
  if (!/^[A-Za-z0-9+/]+={0,2}$/.test(compact)) return s
  try {
    const binary = atob(compact)
    if (!binary.length) return s
    if (binary.indexOf('\0') !== -1) return s    // 含 NUL ⇒ 二进制，保持原样
    if (binary.indexOf(':') === -1) return s     // 没有冒号 ⇒ 不像头部文本，保持原样
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    const text = new TextDecoder('utf-8').decode(bytes)
    return text || s
  } catch {
    return s
  }
}

/** 需要归一化的文本字段（只列"控制器以 []byte 下发、面板以纯文本构造"的那些） */
const REPLAY_TEXT_FIELDS: string[] = [
  'requestText',
  'responseText',
  'wsHandshakeHeader',
  'RawRequestOriginal',
  'RawResponseOriginal',
  'RawRequestModified',
  'RawResponseModified',
]

/**
 * 归一化「重放模块收到的一包数据」：逐字段调用 `decodeMaybeBase64Text`。
 *
 * ⚠️ **不要**把 `RequestBody` 加进来：它本来就是 base64（`buildRawHttpRequest` 里要 `atob`），
 * 再解一次会把请求正文弄坏。
 */
export function normalizeReplayPacket(incoming: any): any {
  if (!incoming || typeof incoming !== 'object') return incoming
  const out: any = { ...incoming }
  for (const k of REPLAY_TEXT_FIELDS) {
    if (typeof out[k] === 'string' && out[k]) out[k] = decodeMaybeBase64Text(out[k])
  }
  return out
}
