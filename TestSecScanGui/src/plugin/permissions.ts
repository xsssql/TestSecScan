/**
 * 插件权限白名单校验
 * 纯逻辑模块，不依赖 DOM / Electron，便于单元测试
 *
 * 权限规则（与 plugin.json 的 permissions 字段一致）：
 * - 精确匹配：permissions 包含完整方法路径，如 task.list；
 * - 通配匹配：permissions 包含 group.*，放行该组下所有方法，如 task.*；
 * - 通配不跨组：task.* 不能放行 vuln.detail。
 */

/**
 * 判断插件是否被允许调用某个 SDK 方法
 * @param permissions 插件 manifest 声明的权限数组
 * @param method      完整方法路径，如 task.list
 */
export function hasPermission(permissions: string[], method: string): boolean {
  if (!Array.isArray(permissions) || typeof method !== 'string' || method.length === 0) {
    return false;
  }
  // 通配 *：放行所有方法
  if (permissions.includes('*')) return true;
  // 精确匹配
  if (permissions.includes(method)) return true;
  // 通配匹配：取方法所属分组，检查 group.*
  const dotIndex = method.lastIndexOf('.');
  if (dotIndex > 0) {
    const group = method.slice(0, dotIndex);
    if (permissions.includes(group + '.*')) return true;
  }
  return false;
}
