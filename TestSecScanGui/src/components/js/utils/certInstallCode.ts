/**
 * certInstallCode.ts —— 「自动安装根证书」结果短代码 → 语言包键（2026-10-16）
 *
 * ## 为什么用短代码而不是直接用节点发来的文案
 * 安装动作在**扫描节点**上执行，成败说明由节点生成（`TestSecTcpSec/mitmca`），随回执经控制器
 * 原样透传到 GUI。若 GUI 直接显示它，英文界面下会露出中文（四端语言包约定的典型违规），
 * 而且文案改一处要三端同时发版。所以节点只回**语言无关短代码**（`mitmca.Code*`），
 * 文案在 GUI 语言包里按界面语言渲染；`Message` 保留为"认不出代码时的兜底"（旧节点/新增分支）。
 *
 * ⚠️ 短代码取值与 Go 端 `TestSecTcpSec/mitmca/trust.go` 的 `Code*` 常量逐字对应，
 * 由 `tests/certInstallCode.test.ts` 读该 Go 文件校验（改一端不改另一端会被测出来）。
 */

/** 短代码 → GUI 语言包键（TaskSettings1Tab 段） */
export const CERT_INSTALL_CODE_KEYS: Record<string, string> = {
  // 装进系统级信任库（Windows 本机级 Root / macOS 系统钥匙串 / Linux 系统目录且已刷新）
  ok: 'TaskSettings1Tab.CertDetailOk',
  // 证书文件已就位但刷新信任库失败（Linux）
  'ok-partial': 'TaskSettings1Tab.CertDetailOkPartial',
  // 只装进当前用户范围（macOS 登录钥匙串）
  'ok-user': 'TaskSettings1Tab.CertDetailOkUser',
  // 权限不足：提示以管理员/root 运行
  'need-root': 'TaskSettings1Tab.CertDetailNeedRoot',
  // 其它失败
  failed: 'TaskSettings1Tab.CertDetailFailed',
  // 本机没有可用根证书
  'no-cert': 'TaskSettings1Tab.CertDetailNoCert',
}

/**
 * 单条节点明细该用哪个语言键；返回空串表示"认不出"（调用方回退显示原始 Message）。
 *
 * 兼容老节点：2026-10-16 之前没有 `Code` 字段，但已有 `NeedRoot` 布尔 ——
 * 权限不足这种最常见、也最需要可操作指引的情况仍能本地化。
 */
export function certInstallDetailKey(detail: unknown): string {
  const d = (detail || {}) as Record<string, unknown>
  const code = String(d.Code ?? '').trim()
  if (code && CERT_INSTALL_CODE_KEYS[code]) return CERT_INSTALL_CODE_KEYS[code]
  if (d.NeedRoot === true) return CERT_INSTALL_CODE_KEYS['need-root']
  return ''
}

/**
 * 单条节点明细的展示文案：优先短代码（按当前界面语言），认不出时回退节点原文。
 *
 * @param detail    节点回执明细（{Code, NeedRoot, OK, Message, NodeName, NodeUUID}）
 * @param translate 取文案函数（组件里传 t；必须是调用期取词，不能在模块顶层固化）
 */
export function certInstallDetailText(detail: unknown, translate: (key: string) => string): string {
  const key = certInstallDetailKey(detail)
  if (key) return translate(key)
  const d = (detail || {}) as Record<string, unknown>
  return String(d.Message ?? '')
}

/**
 * 明细行前缀（成功/失败标记）：`ok*` 一律成功标记，其余失败标记。
 * 注意按 **Code 前缀**判断而不是只看 OK —— "文件已就位但刷新失败"（ok-partial）也属于成功半程，
 * 用 ❌ 会让用户以为完全没装上。
 */
export function certInstallDetailMark(detail: unknown): string {
  const d = (detail || {}) as Record<string, unknown>
  const code = String(d.Code ?? '').trim()
  if (code.startsWith('ok')) return '✅'
  if (code) return '❌'
  return d.OK === true ? '✅' : '❌'
}
