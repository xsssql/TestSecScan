/**
 * 插件身份工具（2026-11-02 方案 B）
 *
 * 背景：服务端「已上架记录 UUID」与「作者源插件 UUID」是两个不同的值。同一个插件从商店下载时，
 * 安装身份必须固定为源 UUID（sourceUuid / installUuid），否则本地上传过的插件会被装成第二份。
 *
 * 取值优先级：installUuid（控制器本地清单/推送包显式给出）> sourceUuid（商店列表）
 * > uuid（本地插件条目 / 旧数据兜底）。
 */
export function pluginInstallUuid(item: any): string {
  if (!item || typeof item !== 'object') return ''
  const explicit = String(item.installUuid ?? '').trim()
  if (explicit) return explicit
  const source = String(item.sourceUuid ?? '').trim()
  if (source) return source
  return String(item.uuid ?? '').trim()
}
