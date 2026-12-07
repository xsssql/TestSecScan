/**
 * 插件 manifest（plugin.json）的类型定义与校验器
 * 纯逻辑模块，不依赖 Electron，便于单元测试
 *
 * 校验规则（详见设计文档《2026-08-16-gui-plugin-sdk-design.md》第 5 节）：
 * - id / name / version 必填且非空字符串；
 * - entry 缺省为 index.html；
 * - apiVersion 必须是 >= 1 的整数，缺省为 1；
 * - permissions 必须是合法的 SDK 方法路径（支持 group.* 通配）；
 * - contributes.menus.target 必须是固定枚举值；
 * - contributes.config.fields.type 必须是固定枚举值，select 必须带 options。
 */

/** 允许注册右键菜单的目标位置（枚举） */
export const MENU_TARGETS = [
  'taskList',        // 任务列表
  'taskCreate',      // 新建任务面板
  'vulnList',        // 漏洞列表
  'scanResultList',  // 扫描结果列表
  'overview',        // 系统总览
  'replayList',      // 数据包重放列表
] as const;

/** 插件配置 Schema 支持的字段类型（Yakit 式自动表单） */
export const CONFIG_FIELD_TYPES = [
  'string',
  'number',
  'boolean',
  'select',
  'textarea',
] as const;

/** 插件配置字段：一个字段对应设置表单里的一行 */
export interface PluginConfigField {
  key: string;
  label: string;
  type: (typeof CONFIG_FIELD_TYPES)[number];
  default?: string | number | boolean;
  options?: string[]; // type 为 select 时必填
}

/** 插件声明的右键菜单项 */
export interface PluginMenuItem {
  id: string;
  label: string;
  enabled?: boolean;
}

/** 插件声明的右键菜单分组 */
export interface PluginMenuContribution {
  target: (typeof MENU_TARGETS)[number];
  items: PluginMenuItem[];
}

/** 插件贡献点声明（菜单 / 配置表单） */
export interface PluginContributes {
  menus?: PluginMenuContribution[];
  config?: {
    fields: PluginConfigField[];
  };
}

/**
 * 插件声明要访问的「插件目录以外」路径（2026-10-12 新增）。
 *
 * 与扫描节点 wasm 插件包内的 `fsaccess.json` 是同一套模型：声明随包分发、可见、可审核；
 * 宿主在插件加载后**代插件向控制器登记**（等价于插件自己调 tss.fs.register）。
 * 登记 ≠ 放行 —— 权限位由控制器按总开关初始化，管理员在「插件商店 > 设置 > 插件目录沙箱」
 * 逐条开启后扫描节点才会真正放行。未登记的路径一律拒绝。
 */
export interface PluginFsAccessDecl {
  /** 要访问的路径（平台不同就写多条，用 platforms 区分适用平台） */
  path: string;
  /** 人类可读名称（留空则由宿主用路径末段兜底） */
  name?: string;
  /** file=单文件，dir=整个目录（默认 dir） */
  kind?: 'file' | 'dir' | 'capability';
  /** 适用平台：windows / linux / darwin；留空 = 全部平台 */
  platforms?: string[];
  /**
   * 该行为**需要**的权限（read/write/create/exec 的子集，留空 = 未声明）。
   * 界面上只有这里声明的权限可点，其余置灰 —— 如 hosts 文件只需 read+write，
   * 不需要「创建」「执行」。**只影响界面可点性，不参与放行判定**（放行始终由管理员开关决定）。
   */
  perms?: string[];
  /** 用途说明（管理员据此判断是否授权） */
  reason?: string;
}

/** 插件 manifest 规范结构 */
export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  description?: string;
  author?: string;
  icon?: string;
  entry: string;
  apiVersion: number;
  permissions: string[];
  contributes?: PluginContributes;
  /**
   * 多语言名称/简介（2026-09-27 新增）：键=语言代码（cn/en/ja…）。
   * 由商店安装器从插件包 info.yaml 的 languages 块生成（见 guiPluginInstaller.extractPluginLanguages）。
   * 渲染层用 pluginMeta.localizedPluginName 按当前界面语言取名，**不要**直接读 name →
   * 否则界面切到英文后，插件页签仍显示安装时定死的中文名（曾经的实际 bug）。
   */
  names?: Record<string, string>;
  descriptions?: Record<string, string>;
  /** 外部路径访问声明（2026-10-12）：宿主加载插件后自动代其登记到控制器沙箱注册表 */
  fsAccess?: PluginFsAccessDecl[];
}

/** 校验结果：valid=false 时 error 给出第一条失败原因 */
export interface ManifestValidateResult {
  valid: boolean;
  manifest?: PluginManifest;
  error?: string;
}

/** 判断单个权限字符串是否合法：如 task.list、task.*、config.get */
function isValidPermission(perm: string): boolean {
  if (typeof perm !== 'string' || perm.length === 0) return false;
  const segments = perm.split('.');
  for (let i = 0; i < segments.length; i++) {
    const seg = segments[i];
    // 通配符 * 只允许作为最后一段且独占一段
    if (seg === '*') {
      if (i !== segments.length - 1) return false;
      continue;
    }
    // 普通段只能是字母数字下划线
    if (!/^[A-Za-z0-9_]+$/.test(seg)) return false;
  }
  return true;
}

/**
 * 校验插件 manifest
 * @param raw 从 plugin.json 解析出的未知对象
 * @returns { valid, manifest?, error? }；校验通过时 manifest 为规范化后的对象
 */
export function validatePluginManifest(raw: unknown): ManifestValidateResult {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) {
    return { valid: false, error: 'manifest 必须是 JSON 对象' };
  }
  const m = raw as Record<string, any>;

  // ---- 基础字段 ----
  if (typeof m.id !== 'string' || m.id.trim().length === 0) {
    return { valid: false, error: '缺少必填字段 id（插件唯一标识）' };
  }
  if (typeof m.name !== 'string' || m.name.trim().length === 0) {
    return { valid: false, error: '缺少必填字段 name（插件名称）' };
  }
  if (typeof m.version !== 'string' || m.version.trim().length === 0) {
    return { valid: false, error: '缺少必填字段 version（插件版本）' };
  }
  if (m.entry !== undefined && (typeof m.entry !== 'string' || m.entry.trim().length === 0)) {
    return { valid: false, error: '字段 entry 必须是字符串' };
  }
  const apiVersion: number = m.apiVersion === undefined ? 1 : m.apiVersion;
  if (!Number.isInteger(apiVersion) || apiVersion < 1) {
    return { valid: false, error: '字段 apiVersion 必须是 >= 1 的整数' };
  }

  // ---- permissions 权限白名单 ----
  const permissions: string[] = m.permissions === undefined ? [] : m.permissions;
  if (!Array.isArray(permissions) || permissions.some((p) => !isValidPermission(p))) {
    return { valid: false, error: '字段 permissions 必须是合法方法路径数组（如 task.list、task.*）' };
  }

  // ---- contributes 贡献点 ----
  let contributes: PluginContributes | undefined;
  if (m.contributes !== undefined) {
    if (typeof m.contributes !== 'object' || m.contributes === null) {
      return { valid: false, error: '字段 contributes 必须是对象' };
    }
    contributes = {};

    // 右键菜单贡献
    if (m.contributes.menus !== undefined) {
      if (!Array.isArray(m.contributes.menus)) {
        return { valid: false, error: '字段 contributes.menus 必须是数组' };
      }
      const menus: PluginMenuContribution[] = [];
      for (const menu of m.contributes.menus) {
        if (typeof menu !== 'object' || menu === null) {
          return { valid: false, error: 'contributes.menus 的每一项必须是对象' };
        }
        if (!MENU_TARGETS.includes(menu.target)) {
          return { valid: false, error: `未知的菜单 target ${menu.target}，允许值：${MENU_TARGETS.join(', ')}` };
        }
        if (!Array.isArray(menu.items) || menu.items.length === 0) {
          return { valid: false, error: `菜单目标 ${menu.target} 的 items 必须是非空数组` };
        }
        const items: PluginMenuItem[] = [];
        for (const item of menu.items) {
          if (typeof item !== 'object' || item === null) {
            return { valid: false, error: `菜单目标 ${menu.target} 的菜单项必须是对象` };
          }
          if (typeof item.id !== 'string' || item.id.trim().length === 0) {
            return { valid: false, error: `菜单目标 ${menu.target} 的菜单项缺少 id` };
          }
          if (typeof item.label !== 'string' || item.label.trim().length === 0) {
            return { valid: false, error: `菜单目标 ${menu.target} 的菜单项 ${item.id} 缺少 label` };
          }
          items.push({ id: item.id, label: item.label, enabled: item.enabled !== false });
        }
        menus.push({ target: menu.target, items });
      }
      contributes.menus = menus;
    }

    // 配置 Schema 贡献
    if (m.contributes.config !== undefined) {
      if (typeof m.contributes.config !== 'object' || m.contributes.config === null) {
        return { valid: false, error: '字段 contributes.config 必须是对象' };
      }
      const fields = m.contributes.config.fields;
      if (!Array.isArray(fields)) {
        return { valid: false, error: '字段 contributes.config.fields 必须是数组' };
      }
      const normalizedFields: PluginConfigField[] = [];
      for (const field of fields) {
        if (typeof field !== 'object' || field === null) {
          return { valid: false, error: 'contributes.config.fields 的每一项必须是对象' };
        }
        if (typeof field.key !== 'string' || field.key.trim().length === 0) {
          return { valid: false, error: '配置字段缺少 key' };
        }
        if (typeof field.label !== 'string' || field.label.trim().length === 0) {
          return { valid: false, error: `配置字段 ${field.key} 缺少 label` };
        }
        if (!CONFIG_FIELD_TYPES.includes(field.type)) {
          return { valid: false, error: `配置字段 ${field.key} 的 type 非法，允许值：${CONFIG_FIELD_TYPES.join(', ')}` };
        }
        if (field.type === 'select' && (!Array.isArray(field.options) || field.options.length === 0)) {
          return { valid: false, error: `配置字段 ${field.key} 为 select 类型时必须提供非空 options` };
        }
        normalizedFields.push({
          key: field.key,
          label: field.label,
          type: field.type,
          default: field.default,
          options: field.options,
        });
      }
      contributes.config = { fields: normalizedFields };
    }
  }

  // ---- fsAccess 外部路径声明（可选；2026-10-12）----
  // 校验失败的项直接报错（而不是丢弃）：声明是安全边界相关的数据，写错宁可插件整体无效，
  // 也不能"悄悄少登记一条"（少登记 = 插件运行期访问被拒，且用户看不出为什么）。
  let fsAccess: PluginFsAccessDecl[] | undefined;
  if (m.fsAccess !== undefined) {
    if (!Array.isArray(m.fsAccess)) {
      return { valid: false, error: '字段 fsAccess 必须是数组' };
    }
    const decls: PluginFsAccessDecl[] = [];
    for (const d of m.fsAccess) {
      if (typeof d !== 'object' || d === null) {
        return { valid: false, error: 'fsAccess 的每一项必须是对象' };
      }
      const item = d as Record<string, any>;
      if (typeof item.path !== 'string' || item.path.trim().length === 0) {
        return { valid: false, error: 'fsAccess 的每一项都必须提供非空的 path' };
      }
      // kind：file / dir / **capability**（2026-10-13 新增）
      // capability = 能力型条目（不对应某个文件，如 system.dns —— Windows 的 DNS 在注册表、
      // macOS 走 scutil，都不是文件）。条目 path 字段写能力键，管理员界面上同样逐条授权。
      if (item.kind !== undefined && item.kind !== 'file' && item.kind !== 'dir' && item.kind !== 'capability') {
        return { valid: false, error: 'fsAccess 的 kind 只能是 "file" / "dir" / "capability"' };
      }
      const declPerms = normalizeFsDeclPerms(item.perms);
      if (declPerms === null) {
        return { valid: false, error: 'fsAccess 的 perms 只能由 read / write / create / exec 组成' };
      }
      decls.push({
        path: item.path.trim(),
        name: typeof item.name === 'string' ? item.name : undefined,
        kind: item.kind,
        platforms: Array.isArray(item.platforms)
          ? item.platforms.filter((p: any) => typeof p === 'string' && p.length > 0)
          : undefined,
        perms: declPerms,
        reason: typeof item.reason === 'string' ? item.reason : undefined,
      });
    }
    fsAccess = decls.length > 0 ? decls : undefined;
  }

  // ---- 多语言名称/简介（可选；2026-09-27）----
  // 只做"键值都是非空字符串"的规范化，脏数据整项丢弃而不报错：
  // manifest 是安装器生成的，用户手改坏了不该让插件整体不可用（退回平面 name/description 即可）。
  const names = normalizeLangMap(m.names);
  const descriptions = normalizeLangMap(m.descriptions);

  // ---- 组装规范化结果 ----
  const manifest: PluginManifest = {
    id: m.id.trim(),
    name: m.name.trim(),
    version: m.version.trim(),
    description: typeof m.description === 'string' ? m.description : undefined,
    author: typeof m.author === 'string' ? m.author : undefined,
    icon: typeof m.icon === 'string' ? m.icon : undefined,
    entry: typeof m.entry === 'string' ? m.entry : 'index.html',
    apiVersion,
    permissions,
    contributes,
    names: Object.keys(names).length > 0 ? names : undefined,
    descriptions: Object.keys(descriptions).length > 0 ? descriptions : undefined,
    fsAccess,
  };
  return { valid: true, manifest };
}

/**
 * fsAccess.perms 允许的权限键，**必须与控制器 dispatch/PluginFsSandbox.go 的
 * fsSandboxKnownPermKeys 逐项一致**（顺序即界面展示顺序）。不一致的后果是
 * "声明了但控制器判非法"或"置灰口径两边不同"。
 */
export const FS_DECL_PERM_KEYS = ['read', 'write', 'create', 'exec'];

/**
 * 归一 fsAccess.perms。
 *  - 返回 `undefined`：未声明（或声明为空数组），界面四个权限都可点；
 *  - 返回 `null`：**非法**（非数组 / 含非字符串项 / 含未知权限键）—— 调用方直接判定插件无效。
 *
 * 为什么非法要报错而不是丢弃：声明属于安全边界相关数据，写错宁可插件整体无效，
 * 也不能"悄悄变成未声明"（用户会以为插件只需要这些权限，实际界面全可点）。
 */
function normalizeFsDeclPerms(raw: unknown): string[] | undefined | null {
  if (raw === undefined || raw === null) return undefined;
  if (!Array.isArray(raw)) return null;
  const seen = new Set<string>();
  for (const p of raw) {
    if (typeof p !== 'string') return null;
    const k = p.trim().toLowerCase();
    if (!FS_DECL_PERM_KEYS.includes(k)) return null;
    seen.add(k);
  }
  // 空数组等同未声明（避免"声明了空集合 ⇒ 四个权限全灰不可点"这种把条目锁死的写法）
  if (seen.size === 0) return undefined;
  return FS_DECL_PERM_KEYS.filter((k) => seen.has(k));
}

/** 规范化语言表：语言代码需为 `cn` / `zh-TW` 形态，值需为非空字符串；非法项丢弃 */
function normalizeLangMap(raw: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) return out;
  for (const [code, value] of Object.entries(raw as Record<string, unknown>)) {
    if (!/^[A-Za-z]{2,3}(-[A-Za-z]{2,4})?$/.test(code)) continue;
    if (typeof value !== 'string' || value.trim().length === 0) continue;
    out[code] = value.trim();
  }
  return out;
}
