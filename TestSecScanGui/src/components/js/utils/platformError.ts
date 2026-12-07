/**
 * src/components/js/utils/platformError.ts —— 平台请求失败的统一呈现（2026-10-22）
 *
 * ## 背景
 * 「内网部署」模式下控制器会拒绝所有连接用户中心的请求，GUI 启动时 POC 商店 / 插件商店 /
 * DNSLog / ICMP / TCP / UDP 等常驻面板各自自动加载一次，于是同一个原因连弹多个 error 弹窗。
 *
 * ## 判定依据
 * 控制器在失败回包里带稳定的语义字段 `intranetBlocked: true`（见控制器 PlatformGate.go
 * 的 guiErrorData）。本模块**只认这个字段**，不解析 error 文案 —— 以后修改提示内容、
 * 调整措辞或新增语言都不会影响判定（用户明确要求不要按文案拦截）。
 *
 * ## 呈现口径
 *   - 第一次：弹一个「部署模式」错误提示（完整原因 + 处理指引）；
 *   - 后续：只写「日志信息」面板（ℹ️ info 级），不再弹窗。
 */

import { $alert } from './alert'
import { tt } from './i18nText'

/** 是否已就本次内网部署拦截弹过提示（进程内一次；切回暖/重新进入后由 reset 复位） */
let intranetBlockedNotified = false

/** 回包是否携带控制器的「内网部署拦截」语义标记 */
export function isIntranetBlockedReply(data: any): boolean {
  return data?.intranetBlocked === true
}

/**
 * 平台类请求失败的统一出口。
 *
 * @param title    模块标题（弹窗 / 日志前缀，如 `POC商店`、`DNSLog`）
 * @param data     控制器回包的 Data（至少含 success/error）
 * @param fallback 回包没带 error 时的兜底文案（调用方传已翻译文本）
 * @param duration 弹窗停留时长（毫秒）
 */
export function platformError(title: string, data: any, fallback = '', duration = 5000): void {
  const msg = String(data?.error || fallback || '')
  if (isIntranetBlockedReply(data)) {
    if (!intranetBlockedNotified) {
      intranetBlockedNotified = true
      $alert.error(tt('ScanSetting.Page.DeployMode'), msg, duration)
    } else {
      $alert.infoLog(title, msg)
    }
    return
  }
  $alert.error(title, msg, duration)
}

/** 复位"已提示过"标记（切回互联网部署 / 重连后允许再次提示） */
export function resetIntranetBlockedNotice(): void {
  intranetBlockedNotified = false
}
