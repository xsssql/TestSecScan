/**
 * auditSpecialConfig.ts —— 「专项设置」表单的纯逻辑（2026-09-14）
 *
 * 覆盖 AiConfig.agent 中**代码审计专项**字段：审计引擎选择 + 依赖成分分析（SCA）。
 * 这些字段控制器早已支持（yaml `ai.agent.auditRegexFallback` / `ai.agent.auditSca*`），
 * 此前只能在 CtlConfig.yaml 手改；本模块提供「整份 AiConfig → 表单」与「表单 → 整份 AiConfig」
 * 的纯函数，供 ScanSetting.vue 的「专项设置」tab 使用。不依赖 Vue，便于 node:test 直接测。
 *
 * 关键约束：控制器 `service.SaveAiConfig` 是**逐键整份覆盖**（每个 ai.* 键都用结构体当前值写盘），
 * 所以**整份**保存必须基于最近一次拉取的完整配置合并后再回写；本模块的「专项设置」走的是
 * **窄口径**通道（`SaveAiAuditSpecialConfig` → 控制器只写这 5 个键，见 specialPayload），
 * 因此不受该约束影响——"只提交子集会清空其余字段"的风险由控制器侧从根上消除。
 */

/** SCA 漏洞库查询超时默认秒数（与控制器 getAiYamlInt 默认一致） */
export const SCA_DEFAULT_TIMEOUT_SEC = 20;
/** SCA 组件上限默认值（与 AiAgent scaDefaultMaxComponents 一致） */
export const SCA_DEFAULT_MAX_COMPONENTS = 500;
/** 超时合法区间（下限避免刚建连即超时，上限避免单任务被漏洞库拖死） */
export const SCA_TIMEOUT_MIN = 5;
export const SCA_TIMEOUT_MAX = 600;
/** 组件上限合法区间 */
export const SCA_MAX_COMPONENTS_MIN = 1;
export const SCA_MAX_COMPONENTS_MAX = 100000;
/** 漏洞库地址留空时 AiAgent 使用的公共库（与 Go 侧 DefaultApiBase 一致） */
export const SCA_PUBLIC_API_BASE = 'https://api.osv.dev';

/** 专项设置表单（字段名与 AiConfig.agent 同名，便于对照） */
export interface SpecialForm {
  /** 审计粗筛用正则引擎回退（true=正则；false（默认）=tree-sitter AST 引擎） */
  auditRegexFallback: boolean;
  /** 代码审计时是否分析依赖清单（依赖成分分析 SCA） */
  auditScaEnabled: boolean;
  /** 漏洞库地址：空=公共 OSV；内网/离线填自建镜像 */
  auditScaApiBase: string;
  /** 漏洞库查询整体时间预算（秒） */
  auditScaTimeoutSec: number;
  /** 最多分析多少个依赖组件 */
  auditScaMaxComponents: number;
  /**
   * 离线 SCA 组件库开关（2026-10-24）：开启后控制器把在线漏洞库查询结果缓存到
   * CtlConfig/sca（组件沉淀 + 每日定时增量同步），SCA 查询经控制器本地库，
   * 未命中组件仍在线兜底——内网部署（AiAgent 无法直连 OSV）也能做依赖分析。
   */
  auditScaOfflineCache: boolean;
}

/** 表单默认值（与控制器侧默认值一致：AST 引擎 + 启用 SCA + 公共库 + 20s + 500 组件 + 离线库关闭） */
export function defaultSpecialForm(): SpecialForm {
  return {
    auditRegexFallback: false,
    auditScaEnabled: true,
    auditScaApiBase: '',
    auditScaTimeoutSec: SCA_DEFAULT_TIMEOUT_SEC,
    auditScaMaxComponents: SCA_DEFAULT_MAX_COMPONENTS,
    auditScaOfflineCache: false,
  };
}

// toBool 布尔容错：yaml 反序列化后可能缺失；字符串 'true'/'1' 也认
function toBool(v: unknown, def: boolean): boolean {
  if (typeof v === 'boolean') return v;
  if (typeof v === 'string') {
    const s = v.trim().toLowerCase();
    if (s === 'true' || s === '1') return true;
    if (s === 'false' || s === '0') return false;
  }
  return def;
}

// clampInt 整数容错：非有限值/越界回退默认；0 视为「未配置」按默认处理
// （Go 侧 effectiveScaMaxComponents/effectiveScaTimeoutSec 语义：<=0 取默认值）
function clampInt(v: unknown, min: number, max: number, def: number): number {
  const n = typeof v === 'number' ? v : parseInt(String(v ?? ''), 10);
  if (!Number.isFinite(n)) return def;
  const i = Math.floor(n);
  if (i < min || i > max) return def;
  return i;
}

/** pickSpecialForm 从整份 AiConfig 读出专项表单（缺字段/类型异常均回退默认值） */
export function pickSpecialForm(cfg: any): SpecialForm {
  const d = defaultSpecialForm();
  const a = cfg && typeof cfg === 'object' && cfg.agent && typeof cfg.agent === 'object' ? cfg.agent : {};
  return {
    auditRegexFallback: toBool(a.auditRegexFallback, d.auditRegexFallback),
    auditScaEnabled: toBool(a.auditScaEnabled, d.auditScaEnabled),
    auditScaApiBase: typeof a.auditScaApiBase === 'string' ? a.auditScaApiBase.trim() : d.auditScaApiBase,
    auditScaTimeoutSec: clampInt(a.auditScaTimeoutSec, SCA_TIMEOUT_MIN, SCA_TIMEOUT_MAX, d.auditScaTimeoutSec),
    auditScaMaxComponents: clampInt(
      a.auditScaMaxComponents, SCA_MAX_COMPONENTS_MIN, SCA_MAX_COMPONENTS_MAX, d.auditScaMaxComponents),
    auditScaOfflineCache: toBool(a.auditScaOfflineCache, d.auditScaOfflineCache),
  };
}

/**
 * normalizeSpecialForm 归一化表单：去空格、去地址末尾斜杠、数值收敛到合法区间。
 * 返回 errors 非空时不应保存（地址非法）；数值越界只回退默认值，不算错误。
 */
export function normalizeSpecialForm(form: SpecialForm): { form: SpecialForm; errors: string[] } {
  const d = defaultSpecialForm();
  const raw = form && typeof form === 'object' ? form : d;
  const errors: string[] = [];
  const apiBase = String(raw.auditScaApiBase ?? '').trim().replace(/\/+$/, '');
  if (apiBase && !/^https?:\/\//i.test(apiBase)) {
    errors.push('漏洞库地址需以 http:// 或 https:// 开头');
  }
  const out: SpecialForm = {
    auditRegexFallback: toBool(raw.auditRegexFallback, d.auditRegexFallback),
    auditScaEnabled: toBool(raw.auditScaEnabled, d.auditScaEnabled),
    auditScaApiBase: apiBase,
    auditScaTimeoutSec: clampInt(raw.auditScaTimeoutSec, SCA_TIMEOUT_MIN, SCA_TIMEOUT_MAX, d.auditScaTimeoutSec),
    auditScaMaxComponents: clampInt(
      raw.auditScaMaxComponents, SCA_MAX_COMPONENTS_MIN, SCA_MAX_COMPONENTS_MAX, d.auditScaMaxComponents),
    auditScaOfflineCache: toBool(raw.auditScaOfflineCache, d.auditScaOfflineCache),
  };
  return { form: out, errors };
}

/**
 * specialPayload 表单 → 窄口径保存载荷（字段名 = 控制器侧 json 标签）。
 * 供 `SaveAiAuditSpecialConfig` 指令使用：控制器只写这 5 个 ai.agent.audit* 键，
 * 其余 ai.* 键不动，因此**不需要**先拉取整份配置合并，也不存在覆盖他人改动的窗口。
 */
export function specialPayload(form: SpecialForm): {
  auditRegexFallback: boolean;
  auditScaEnabled: boolean;
  auditScaApiBase: string;
  auditScaTimeoutSec: number;
  auditScaMaxComponents: number;
  auditScaOfflineCache: boolean;
} {
  const n = normalizeSpecialForm(form).form;
  return {
    auditRegexFallback: n.auditRegexFallback,
    auditScaEnabled: n.auditScaEnabled,
    auditScaApiBase: n.auditScaApiBase,
    auditScaTimeoutSec: n.auditScaTimeoutSec,
    auditScaMaxComponents: n.auditScaMaxComponents,
    auditScaOfflineCache: n.auditScaOfflineCache,
  };
}

/** effectiveScaApiBase 实际生效的漏洞库地址（空 → 公共 OSV） */
export function effectiveScaApiBase(form: SpecialForm): string {
  const v = String(form?.auditScaApiBase ?? '').trim().replace(/\/+$/, '');
  return v || SCA_PUBLIC_API_BASE;
}

/** engineText 审计引擎展示文案 */
export function engineText(form: SpecialForm): string {
  return form?.auditRegexFallback
    ? '正则引擎（回退，精度较低）'
    : 'AST 引擎（tree-sitter + 过程间污点数据流）';
}

/** scaText SCA 状态展示文案（含生效的漏洞库地址） */
export function scaText(form: SpecialForm): string {
  if (!form?.auditScaEnabled) return '未启用（不产出依赖漏洞）';
  const base = effectiveScaApiBase(form);
  return base === SCA_PUBLIC_API_BASE
    ? `已启用（漏洞库：公共 OSV ${base}）`
    : `已启用（漏洞库：${base}）`;
}
