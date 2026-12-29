/**
 * vulnPacketNav.ts —— 漏洞详情「数据包序列」纯函数（2026-10-21）
 *
 * ## 背景
 * 用户口径：一个漏洞（一个 URL）的详情里，"上一个/下一个"应该在**该漏洞自己的数据包**之间切换：
 *   1 个原始被动流量包（POC 构造前） + N 个 POC 构建请求包。
 * 当前实现只在 N>1 时切包，N<=1 时回退去切"上一个/下一个 URL/漏洞"；原始包还藏在独立的
 * 「原始」按钮里，判定包也没有标记。
 *
 * ## 为什么单独成模块
 * 包序列的索引（原始包占用 0 号位 / POC 索引偏移 / 判定包索引来自 MatchEvidence）
 * 很容易出现"差一位"的静默错误；放在 .vue 里没法单测。这里保持纯函数、不取文案。
 */

import { normalizeMatchEvidence } from './vulnJudge.ts'

export type PacketKind = 'original' | 'poc'

/** 漏洞详情里可直接切换的一个数据包 */
export interface PacketSlot {
  /** 在合并序列中的下标（0 基） */
  index: number
  /** original=原始被动流量包；poc=POC 构建的请求包 */
  kind: PacketKind
  /** POC 请求步骤索引（0 基）；原始包为 -1 */
  pocIndex: number
  /** 原始报文（Base64 或文本，与 requestDataList 同口径） */
  request: string
  /** 原始响应（Base64 或文本，与 responseDataList 同口径） */
  response: string
  /** 协议（http/tcp/udp；原始包恒为空=http） */
  protocol: string
  /** 请求耗时毫秒（原始包为 0） */
  timeMs: number
  /** 是否为判定包（扫描器依据该响应判定漏洞成立） */
  judge: boolean
  /** 被走私请求的响应（2026-12-26）：请求走私检测里同一连接上多出来的响应，没有对应的已发送请求 */
  smuggled?: boolean
}

/**
 * 从 MatchEvidence 解析"判定包"的 POC 索引（0 基）。
 *
 * 优先级：
 *  1. `HitResponseIndex`（扫描节点 2026-10-21 起记录的实际命中包索引）——最准确；
 *  2. `ResponseIndex >= 0`：规则明确指定了包；
 *  3. `ResponseIndex === -1`：最后一个包；
 *  4. `ResponseIndex === -100` 且没有 HitResponseIndex（历史数据）：无法知道是哪一个，不猜。
 *
 * time 规则没有命中原文，但它的 `ResponseIndex` 指向被计时的包，可作为判定包；
 * oob/expr 不依赖某个响应包，忽略。
 */
export function resolveJudgePocIndexes(matchEvidence: unknown, pocCount: number): number[] {
  const out = new Set<number>()
  if (pocCount <= 0) return []
  const hitRules = normalizeMatchEvidence(matchEvidence).filter((r) => r.hit)
  // 优先用"有实际命中原文"的规则（text/regex/hex/time）定位判定包；
  // status 规则通常只是前置条件（例如任意页面都 200），有证据规则时不再单独标它。
  const evidenceRules = hitRules.filter((r) => r.matchType !== 'status' && String(r.evidence || '').trim() !== '')
  const rules = evidenceRules.length > 0 ? evidenceRules : hitRules
  for (const r of rules) {
    if (r.hitResponseIndex >= 0 && r.hitResponseIndex < pocCount) {
      out.add(r.hitResponseIndex)
      continue
    }
    if (r.matchType === 'oob' || r.matchType === 'expr') continue
    if (r.responseIndex >= 0 && r.responseIndex < pocCount) {
      out.add(r.responseIndex)
      continue
    }
    if (r.responseIndex === -1) {
      out.add(pocCount - 1)
    }
    // -100 且无 HitResponseIndex：历史数据无法判定，宁可不标也不乱标
  }
  return Array.from(out).sort((a, b) => a - b)
}

/**
 * 构造合并后的数据包序列：原始包固定占 0 号位（若存在），POC 包依次排在其后。
 * 即使原始包还在异步加载（内容为空），也保留槽位，保证索引稳定、计数器不跳变。
 */
export function buildPacketSlots(input: {
  hasOriginal: boolean
  originalRequest?: string
  originalResponse?: string
  requests?: string[]
  responses?: string[]
  protocols?: string[]
  times?: number[]
  judgePocIndexes?: number[]
}): PacketSlot[] {
  const requests = input.requests || []
  const responses = input.responses || []
  const protocols = input.protocols || []
  const times = input.times || []
  const judge = new Set(input.judgePocIndexes || [])
  const out: PacketSlot[] = []
  let offset = 0

  if (input.hasOriginal) {
    out.push({
      index: 0,
      kind: 'original',
      pocIndex: -1,
      request: input.originalRequest || '',
      response: input.originalResponse || '',
      protocol: '',
      timeMs: 0,
      judge: false,
    })
    offset = 1
  }

  for (let i = 0; i < requests.length; i++) {
    out.push({
      index: i + offset,
      kind: 'poc',
      pocIndex: i,
      request: requests[i] || '',
      response: responses[i] || '',
      protocol: String(protocols[i] || ''),
      timeMs: Number(times[i] || 0),
      judge: judge.has(i),
      // 请求为空、响应非空 = 走私检测里被走私请求产生的响应（节点 buildDetailForSnapshots 拆出的独立条目）
      smuggled: !String(requests[i] || '').trim() && !!String(responses[i] || '').trim(),
    })
  }
  return out
}

/**
 * 默认打开哪个包：优先第一个判定包（用户最想看"凭什么判定"），
 * 否则第一个 POC 包（保持旧行为：默认看构造后的请求），最后才回退原始包。
 */
export function defaultPacketIndex(slots: PacketSlot[]): number {
  const judge = slots.find((s) => s.judge)
  if (judge) return judge.index
  const poc = slots.find((s) => s.kind === 'poc')
  if (poc) return poc.index
  return 0
}

/** 把索引夹到 [0, count-1]；空序列返回 0 */
export function clampPacketIndex(index: number, count: number): number {
  if (count <= 0) return 0
  const n = Math.floor(Number(index) || 0)
  return Math.max(0, Math.min(count - 1, n))
}
