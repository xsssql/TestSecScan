/**
 * logBuffer.ts —— 「日志信息」页签的**去重条目缓冲**（2026-09-22，第二版）
 *
 * ============================================================================
 * 三个要求（用户明确）
 * ============================================================================
 *  1. **按消息内容做 key 去重**：同一条消息重复出现不再刷屏，而是在条目上累加次数；
 *  2. **次数用胶囊标记**：`×12` 这样的高亮小标签（见 ScanLog.vue 的 `.log-count`）；
 *  3. **最新的那条永远在最前面**：重复消息到达时不是原地更新，而是**移到最前面**并累加次数
 *     （否则"最新的一条在最前面"就不成立 —— 它在列表里越沉越深）。
 *
 * ============================================================================
 * 为什么不用纯文本缓冲区
 * ============================================================================
 * 第一版是"一个大字符串 + 按字节截断"。要做去重与计数就必须知道"每条消息"的边界，
 * 故改为**条目列表**：`{key, time, tag, text, count}`。文本缓冲区剩下的唯一职责（有界）
 * 由 `bytes` 字段承担：条目总字节超过上限时从**尾部**（最旧）丢弃，保证内存有界。
 *
 * ============================================================================
 * 为什么按 UTF-8 字节而不是 string.length
 * ============================================================================
 * JS 的 `string.length` 是 **UTF-16 码元数**，不是字节数：一个汉字 1 个码元但 3 个字节，
 * emoji 2 个码元 / 4 个字节。按码元限制会让实际内存占用达到上限的 3 倍。
 */

/** 超过它就触发截断 */
export const MESSAGE_LOG_MAX_BYTES = 256 * 1024
/** 截断后保留的字节数（保留头部 = 最新的部分） */
export const MESSAGE_LOG_KEEP_BYTES = 128 * 1024

/** 一条日志条目（key = 内容，用于去重） */
export interface LogEntryItem {
  /** 去重键：`tag + text`（**不含时间**——时间每次都不同，含进去就永远去不了重） */
  key: string
  /** 最近一次出现的时间（`YYYY-MM-DD HH:mm:ss`） */
  time: string
  /** 前缀标记（如 `[SPECIAL] `），参与 key */
  tag: string
  /** 消息正文 */
  text: string
  /** 累计出现次数（>1 时界面显示胶囊标记） */
  count: number
}

/** 缓冲区状态（不可变更新，便于 Vue 响应式） */
export interface LogBufferState {
  /** 条目列表：**下标 0 = 最新** */
  entries: LogEntryItem[]
  /** entries 的显示字节总量（缓存，避免每次全量重算） */
  bytes: number
}

/** 字符串的 UTF-8 字节数 */
export function utf8Bytes(s: string): number {
  let n = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c < 0x80) n += 1
    else if (c < 0x800) n += 2
    else if (c >= 0xd800 && c <= 0xdbff) {
      // 代理对（emoji 等 4 字节字符）：算 4 字节并跳过低位代理
      n += 4
      i++
    } else n += 3
  }
  return n
}

/** 一条条目占用的显示字节（时间 + 标记 + 正文） */
export function entryBytes(e: LogEntryItem): number {
  return utf8Bytes(e.time) + utf8Bytes(e.tag) + utf8Bytes(e.text)
}

/** 空缓冲 */
export function emptyLogBuffer(): LogBufferState {
  return { entries: [], bytes: 0 }
}

/**
 * 追加一条日志（去重 + 计数 + 置顶 + 有界）。
 *
 * @param state 现有状态
 * @param text  消息正文（不含时间）
 * @param tag   前缀标记（可空）
 * @param time  本次时间（`YYYY-MM-DD HH:mm:ss`）
 * @param marker 截断时插入的提示文本（可空）
 *
 * 行为：
 *  - 同 key 已存在 → `count+1`、时间刷新为本次，并**移到最前面**；
 *  - 不存在 → 新条目插到最前面，`count=1`；
 *  - 总字节超过 `MESSAGE_LOG_MAX_BYTES` → 从**尾部**（最旧）整条丢弃，直到 ≤ `MESSAGE_LOG_KEEP_BYTES`，
 *    并插入一条提示条目（提示条目同样参与去重，多次截断会累加次数）；
 *  - **最新那条永不因截断而丢**（至少保留 1 条）。
 */
export function pushLogEntry(
  state: LogBufferState,
  text: string,
  tag = '',
  time = '',
  marker = ''
): LogBufferState {
  if (!text) return state
  const key = tag + text
  const prev = state.entries
  const idx = prev.findIndex((e) => e.key === key)

  let entries: LogEntryItem[]
  let bytes = state.bytes
  if (idx >= 0) {
    const hit = prev[idx]
    entries = [{ ...hit, time, count: hit.count + 1 }, ...prev.slice(0, idx), ...prev.slice(idx + 1)]
    bytes += utf8Bytes(time) - utf8Bytes(hit.time) // 只有时间变了
  } else {
    const item: LogEntryItem = { key, time, tag, text, count: 1 }
    entries = [item, ...prev]
    bytes += entryBytes(item)
  }

  if (bytes > MESSAGE_LOG_MAX_BYTES) {
    // 从尾部（最旧）丢整条，直到 ≤ KEEP；至少保留 1 条（最新那条不能丢）
    while (bytes > MESSAGE_LOG_KEEP_BYTES && entries.length > 1) {
      const last = entries[entries.length - 1]
      bytes -= entryBytes(last)
      entries = entries.slice(0, -1)
    }
    if (marker) {
      // 提示条目插到最前面（与普通条目同样去重：多次截断累加次数）
      const mIdx = entries.findIndex((e) => e.key === marker)
      if (mIdx >= 0) {
        const hit = entries[mIdx]
        entries = [{ ...hit, count: hit.count + 1, time }, ...entries.slice(0, mIdx), ...entries.slice(mIdx + 1)]
      } else {
        const item: LogEntryItem = { key: marker, time, tag: '', text: marker, count: 1 }
        entries = [item, ...entries]
        bytes += entryBytes(item)
      }
    }
  }
  return { entries, bytes }
}

/** 把条目列表还原成纯文本（供复制/导出/排查；新→旧） */
export function entriesToText(entries: LogEntryItem[]): string {
  return entries
    .map((e) => `[${e.time}] ${e.tag}${e.text}${e.count > 1 ? `  ×${e.count}` : ''}`)
    .join('\n')
}
