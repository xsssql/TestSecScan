/**
 * eleMain/components/registerController.ts —— GUI 手动注册到控制器（2026-11-02 新增）
 *
 * 背景：分布式部署时 GUI 与控制器不在同一台机器。此前 GUI 只能靠"控制器引导补写
 * config.TcpSec.EnrollToken"（仅限同机注册表链路）；跨机器的 GUI 必须手工编辑
 * GuiConfig/config.yaml、再重启。设置页新增「注册口令 + 注册到控制器」后，由本模块
 * 完成：校验口令 → 向目标控制器换取证书（失败回滚旧证书）→ 交给连接层重连。
 *
 * 证书落盘位置与正常注册完全一致（certs/gui，见 certDir.ts），因此注册成功后
 * GUI 的启动链路不需要任何特殊分支。
 *
 * 纯 Node（不 import electron），单测见 tests/guiRegister.test.ts。
 */
import { TcpSecManager, type TcpSecConfig } from '../TcpSecClient'
import { isValidEnrollToken } from './enrollToken'

/** 注册结果（ok=false 时 message 直接展示给用户） */
export interface RegisterResult {
  ok: boolean
  message: string
}

export interface GuiRegisterOptions {
  ip: string
  port: number
  /**
   * 注册口令。**允许为空**（2026-11-10）：控制器打开「免注册口令注册」窗口时，
   * 只要 IP+端口就能注册。空口令时不做格式校验，是否放行由控制器判定。
   */
  token: string
  certDir: string
  serverName: string
  uuid: string
  /** 诊断日志（主进程注入 guiLog；默认 console） */
  log?: (msg: string) => void
}

/**
 * 向目标控制器执行一次强制注册（换控制器/换口令都适用）。
 *
 * 注意：这里只负责"拿到证书"，不负责建立控制流。调用方成功后应让 TcpClient 断开重连
 * （见 main.ts 的 components:register-controller 注入实现），下一次连接就会用新证书。
 */
export async function registerGuiToController(opts: GuiRegisterOptions): Promise<RegisterResult> {
  const token = String(opts.token || '').trim()
  // 空口令 = 走控制器的「免注册口令注册」窗口（不校验格式，交给控制器判定）；
  // 非空则必须是合法口令格式——写错的 `tss1_` 前缀没必要真的发一次请求。
  if (token !== '' && !isValidEnrollToken(token)) {
    return { ok: false, message: 'invalid-token' }
  }
  const log = opts.log || ((m: string) => console.log(m))
  const cfg: TcpSecConfig = {
    enable: true,
    addr: `${opts.ip}:${opts.port}`,
    enrollToken: token,
    certDir: opts.certDir,
    serverName: opts.serverName || '',
    uuid: opts.uuid,
  }
  const mgr = new TcpSecManager(cfg, log)
  try {
    await mgr.reenroll()
    log(`[Register] GUI 注册成功: ${opts.ip}:${opts.port} uuid=${opts.uuid}`)
    return { ok: true, message: '' }
  } catch (e: any) {
    const msg = e?.message || String(e)
    log(`[Register] GUI 注册失败: ${msg}`)
    return { ok: false, message: msg }
  }
}
