/**
 * eleMain/components/enrollToken.ts —— 注册口令的纯函数校验（2026-11-02 新增）
 *
 * 单独成文件的原因：registerController.ts 要 import TcpSecClient（v2 传输实现，
 * 顶层使用 require），纯 Node 单测不方便直接加载；把"格式校验"拆出来即可独立测试。
 *
 * 本文件不得 import electron / TcpSecClient。
 */

/** 注册口令前缀（与 TestSecTcpSec/tcpsec/enroll.go 的 TokenSecretPrefix 一致） */
export const ENROLL_TOKEN_PREFIX = 'tss1_'

/** 最短长度：前缀 + 8 位随机体（真实口令约 48 字符，这里只挡明显的手误/空值） */
export const ENROLL_TOKEN_MIN_LEN = ENROLL_TOKEN_PREFIX.length + 8

/**
 * 注册口令格式校验：只做"明显不是口令"的拦阻（前缀 + 最小长度），
 * 真正是否有效由控制器判定（过期/吊销/角色不匹配都会返回 403，界面展示服务端原因）。
 */
export function isValidEnrollToken(v: unknown): boolean {
  if (typeof v !== 'string') return false
  const token = v.trim()
  return token.startsWith(ENROLL_TOKEN_PREFIX) && token.length >= ENROLL_TOKEN_MIN_LEN
}

/** 日志/界面回显时遮蔽口令（只露前缀与末 4 位） */
export function maskEnrollToken(v: unknown): string {
  const token = typeof v === 'string' ? v.trim() : ''
  if (token.length <= 10) return '***'
  return token.slice(0, 5) + '***' + token.slice(-4)
}
