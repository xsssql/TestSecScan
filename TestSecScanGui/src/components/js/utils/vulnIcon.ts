// ============================================================================
// vulnIcon.ts —— 漏洞名称 → 图标类型（2026-09-13 新增）
// ============================================================================
// 用途：AI 面板历史任务里「第二层 = 漏洞名称」分组头，按漏洞名关键字自动挑一个对应 SVG 图标，
// 替代原先所有漏洞统一用同一个红盾牌的观感。
//
// 多语言：关键字同时收录**中文与英文**（含常见缩写），匹配前统一小写，故中/英界面下都能命中；
//         图标本身无语种，标签文字仍取数据里的漏洞名（不在此处硬编码任何界面文案）。
//
// 纯函数、无依赖，便于单测与在任意组件复用。
// ============================================================================

/** 图标类型（与 AiAgentPanel 的 SVG 注册表、CSS 配色类一一对应） */
export type VulnIconKind =
  | 'cve' | 'rce' | 'xss' | 'sql' | 'ssrf' | 'upload' | 'auth' | 'info' | 'generic'

// 匹配规则（**顺序敏感**：越靠前越先判定；把更具辨识度的放前面，避免被泛化关键字抢走）
// 例如「存储型XSS+SQLi」命中 xss（xss 规则在 sql 之前）；「未授权访问」只命中 auth。
const RULES: Array<{ kind: VulnIconKind; keywords: string[] }> = [
  { kind: 'cve', keywords: ['cve-', 'cve ', 'cve编号'] },
  { kind: 'rce', keywords: ['rce', '命令执行', '代码执行', 'command exec', 'remote code', 'exec', '反序列化', 'deserial', 'ssti', '模板注入', 'template inject'] },
  { kind: 'xss', keywords: ['xss', '跨站', '脚本执行', 'cross site script'] },
  { kind: 'sql', keywords: ['sql', '注入', 'injection', '数据库', 'database'] },
  { kind: 'ssrf', keywords: ['ssrf', '服务端请求', '请求伪造', 'server-side request'] },
  { kind: 'upload', keywords: ['上传', 'upload', '文件读取', '任意文件', 'arbitrary file', 'file read', '文件包含', 'lfi', 'rfi', '路径穿越', 'traversal', '文件下载', 'download'] },
  { kind: 'auth', keywords: ['未授权', '越权', 'unauthor', '认证', '鉴权', 'authorization', 'auth', '弱口令', 'weak password', 'password', '口令', 'jwt', 'token', '登录', 'login', '绕过'] },
  { kind: 'info', keywords: ['信息泄露', '信息泄漏', '敏感', 'sensitive', '目录', 'directory', '浏览', 'listing', '备份', 'backup', '泄露', 'disclosure', '源码', 'source', '配置', 'config', '默许', 'swagger', 'actuator'] },
]

/**
 * 按漏洞名关键字判定图标类型；无命中返回 'generic'（通用盾牌）。
 * @param name 漏洞名称（中/英均可，大小写不敏感）
 */
export function vulnIconKind(name?: string): VulnIconKind {
  const s = String(name || '').toLowerCase()
  if (!s.trim()) return 'generic'
  for (const r of RULES) {
    for (const kw of r.keywords) {
      if (s.includes(kw)) return r.kind
    }
  }
  return 'generic'
}

/** 各类型的 SVG 内联内容（24×24、描边风格，currentColor 取色；供 <svg v-html> 使用） */
export const VULN_ICON_SVG: Record<VulnIconKind, string> = {
  // CVE：标签/吊牌
  cve: '<path d="M20.6 13.4 11 3.8A2 2 0 0 0 9.6 3H5a2 2 0 0 0-2 2v4.6c0 .5.2 1 .6 1.4l9.6 9.6a2 2 0 0 0 2.8 0l4.6-4.6a2 2 0 0 0 0-2.8z"/><circle cx="7.5" cy="7.5" r="1.4"/>',
  // RCE：终端命令
  rce: '<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/><rect x="2" y="3" width="20" height="18" rx="2"/>',
  // XSS：小虫（脚本注入）
  xss: '<circle cx="12" cy="13" r="4.5"/><path d="M12 8.5V5"/><path d="M8.5 6.2 6.8 4.4"/><path d="M15.5 6.2l1.7-1.8"/><path d="M7.6 13H3.4"/><path d="M20.6 13h-4.2"/><path d="M8.5 19.8l-1.7 1.8"/><path d="M15.5 19.8l1.7 1.8"/>',
  // SQL：数据库柱体
  sql: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.66 3.58 3 8 3s8-1.34 8-3V5"/><path d="M4 12c0 1.66 3.58 3 8 3s8-1.34 8-3"/>',
  // SSRF：地球 + 网络
  ssrf: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18z"/>',
  // 文件上传/读取：上传箭头
  upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/>',
  // 未授权/认证：挂锁
  auth: '<rect x="3" y="11" width="18" height="10" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/><circle cx="12" cy="16" r="1.4"/>',
  // 信息泄露/目录/敏感信息：放大镜
  info: '<circle cx="11" cy="11" r="7"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>',
  // 通用兜底：盾牌（原统一图标）
  generic: '<path d="M12 2l8 4v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6l8-4z"/>',
}

/** 取某漏洞名对应的 SVG 内容（组件内直接绑定，避免散落 if 分支） */
export function vulnIconSvg(name?: string): string {
  return VULN_ICON_SVG[vulnIconKind(name)] || VULN_ICON_SVG.generic
}
