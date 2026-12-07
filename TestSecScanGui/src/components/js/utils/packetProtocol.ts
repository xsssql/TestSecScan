// ============================================================================
// packetProtocol —— 扫描结果数据包协议识别与 hex 处理（2026-09-16）
// ============================================================================
// 纯逻辑模块（无 DOM、无 Vue），供 VulnDetailPanel 判断数据包协议并渲染
// 「TCP/UDP 对应的 POC 数据（Hex）」提示，可用 node --experimental-strip-types 直接单测。
//
// 数据来源：控制器 VulnerabilityDetail.Requests[].Protocol（与 AiAgent AiFindingReport.Protocol 镜像）。
//   - ""/"http" → HTTP 报文（兼容历史数据与扫描节点上报）；
//   - "tcp"/"udp" → 原始协议 POC 数据，RequestData/ResponseData 为 **hex 字符串**。
// ============================================================================

/** 协议显示名（提示条用） */
export function protocolLabel(protocol?: string): string {
  const p = normalizeProtocol(protocol)
  if (p === 'tcp') return 'TCP'
  if (p === 'udp') return 'UDP'
  return 'HTTP'
}

/** normalizeProtocol 协议归一：空/未知一律视为 http（兼容历史数据） */
export function normalizeProtocol(protocol?: string): string {
  const p = String(protocol || '').trim().toLowerCase()
  if (p === 'tcp' || p === 'udp') return p
  return 'http'
}

/** isRawProtocol 是否为原始协议（tcp/udp）——报文按 hex 展示而非 HTTP 文本 */
export function isRawProtocol(protocol?: string): boolean {
  const p = normalizeProtocol(protocol)
  return p === 'tcp' || p === 'udp'
}

/**
 * normalizeHttpResponseText HTTP 响应原文展示规范化（2026-10-20）。
 *
 * 历史扫描节点把 `T.HttpResponse.StatusLine`（tools 库生成时**自带 CRLF**）又补了一次换行，
 * 入库报文形如 `HTTP/1.1 200 OK\r\n\r\nServer: nginx\r\n...`，GUI「漏洞详情 > 响应」
 * 会看到状态行与协议头之间多一行空行。节点侧已修（CLAUDE.md 3.704），此处兜住**已入库的旧数据**：
 * 仅当状态行后紧跟的“空行”之后确实还有一行协议头（含冒号）时才删掉多余换行，
 * 避免把“无协议头、直接空行 + body”的合法响应改坏。非 HTTP 文本（TCP/UDP hex、纯文本）原样返回。
 */
export function normalizeHttpResponseText(raw?: string): string {
  const text = String(raw || '')
  if (!text || !/^HTTP\/\d/.test(text)) return text
  const m = /^(HTTP\/\d(?:\.\d)?\s+\d{3}[^\r\n]*)(\r?\n)(\r?\n)/.exec(text)
  if (!m) return text
  const rest = text.slice(m[0].length)
  // 空行之后必须是一段完整的“协议头 + 空行”结构，才认定是历史重复换行；
  // 否则可能是无协议头的响应（空行后直接是 body），此时不能改动。
  if (!/^(?:[^\r\n:]+:[^\r\n]*(?:\r?\n))+\r?\n/.test(rest)) return text
  return text.slice(0, m[1].length + m[2].length) + rest
}

/**
 * hexToBytes 把 hex 字符串解码为字节数组。
 * 容忍空格 / 换行 / 冒号分隔 / `0x` 前缀（AI 上报的 hex 形态不统一），其余非 hex 字符忽略；
 * 奇数个有效字符时丢弃最后一个半字节。用于 Hex 视图与字节长度统计。
 */
export function hexToBytes(hex?: string): Uint8Array {
  if (!hex) return new Uint8Array(0)
  const clean = String(hex).replace(/0x/gi, '').replace(/[^0-9a-fA-F]/g, '')
  const n = clean.length >> 1
  const out = new Uint8Array(n)
  for (let i = 0; i < n; i++) out[i] = parseInt(clean.substr(i * 2, 2), 16)
  return out
}

/**
 * packetByteLength 计算某数据包的**原始字节数**（GUI 信息栏展示）。
 *   - TCP/UDP：字段是 hex → 按解码后字节数计；
 *   - HTTP：字段可能是 base64（扫描节点/AI 上传）或原始文本 → 先按 base64 解，失败按 UTF-8 计。
 */
export function packetByteLength(raw?: string, protocol?: string): number {
  if (!raw) return 0
  if (isRawProtocol(protocol)) return hexToBytes(raw).length
  try {
    return atob(raw).length
  } catch {
    return new TextEncoder().encode(raw).length
  }
}
