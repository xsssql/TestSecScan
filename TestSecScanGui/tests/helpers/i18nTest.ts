/**
 * 单测里的 i18n 翻译器（2026-09-17）
 *
 * 背景：`.ts` 工具模块（如 `utils/workflowMindmap.ts`）改走 `utils/i18nText.ts` 的 `tt()` 取文案，
 * 而真实翻译器由渲染层入口（`src/i18n/index.ts`）在启动时注入 —— 单测不会加载那条链路。
 * 不注入时 `tt()` 返回 **key 本身**，于是"断言中文值"的老用例会失败。
 *
 * 本模块提供与真实运行时**同语义**的注入：读 `GuiConfig/language/cn.json`，按 key 取中文值。
 * 这样老用例（`assert.equal(kindText('source'), '污染源')` 这类）无需改动即仍成立，
 * 而新增用例仍可继续断言中文 —— 即单测口径与中文环境下的实际渲染一致。
 *
 * 用法（在 import 被测 .ts 模块**之前**调用）：
 *   import { useCnTranslator } from './helpers/i18nTest.ts'
 *   useCnTranslator()
 *   const { buildSessionMindmap } = await import('../src/components/js/utils/workflowMindmap.ts')
 *
 * 注意必须用**动态 import**：ESM 的静态 import 会被提升到文件顶部执行，注入就晚了。
 */
import { readFileSync } from 'node:fs';
import { setLocaleTranslator, setTranslator } from '../../src/components/js/utils/i18nText.ts';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

let cn: Record<string, unknown> | null = null;
const loadCn = (): Record<string, unknown> => {
  if (!cn) cn = JSON.parse(readFileSync(p('../../GuiConfig/language/cn.json'), 'utf8'));
  return cn!;
};

/**
 * 按 key 取值 + `{named}` 插值（与真实运行时同语义）。
 *
 * 真实翻译器是 `i18n.global.t(key, named)`（vue-i18n，支持 `{name}` 具名插值，见 src/i18n/index.ts:140）。
 * 本 helper 原先只做键查找、不插值 —— 于是"带具名占位符的文案"在单测里会原样留着 `{total}`，
 * 断言必然失败（2026-09-19 给任务列表漏洞徽章做 i18n 时踩到）。现补齐插值。
 */
function render(v: unknown, key: string, named?: Record<string, unknown>): string {
  if (typeof v !== 'string') return key
  if (!named) return v
  return v.replace(/\{(\w+)\}/g, (m, name: string) => (name in named ? String(named[name]) : m))
}

/** 按 key 取中文值（缺键回退 key 本身，与运行时"缺键回落 cn + 告警"的行为对齐到可断言的程度） */
export function cnOf(key: string, named?: Record<string, unknown>): string {
  const v = key.split('.').reduce<any>((a, k) => (a ? a[k] : undefined), loadCn());
  return render(v, key, named);
}

/** 注入中文翻译器（幂等，可重复调用） */
export function useCnTranslator(): void {
  setTranslator((key, named) => cnOf(key, named));
}

let en: Record<string, unknown> | null = null;
const loadEn = (): Record<string, unknown> => {
  if (!en) en = JSON.parse(readFileSync(p('../../GuiConfig/language/en.json'), 'utf8'));
  return en!;
};

/** 按 key 取英文值（缺键回退 key 本身；同样支持 `{named}` 插值） */
export function enOf(key: string, named?: Record<string, unknown>): string {
  const v = key.split('.').reduce<any>((a, k) => (a ? a[k] : undefined), loadEn());
  return render(v, key, named);
}

/**
 * 注入英文翻译器（2026-09-19 新增）。
 *
 * 用途：断言"英文语言下界面文案确实是英文"——**用户实测报告过"英文模式任务列表仍显示
 * 高 1 中 1"**（`utils/taskVulnStats.ts` 里硬编码了中文标签）。有了它，这类回归能在单测里
 * 被钉住：切到 en 后断言取到的值**不含 CJK 字符**。
 *
 * 用法：`useEnTranslator()` → 断言 → `useCnTranslator()` 还原（同一文件其它用例仍按中文断言）。
 * 前提：被测模块必须在**函数内**调用 `tt()`（不能在模块顶层固化），否则切换翻译器不生效。
 */
export function useEnTranslator(): void {
  setTranslator((key, named) => enOf(key, named));
}

/** 是否含 CJK 字符（用于"英文模式下不得出现中文"这类断言） */
export function hasCJK(s: string): boolean {
  return /[\u4e00-\u9fff\u3400-\u4dbf]/.test(s);
}

/**
 * 注入"按**指定语言**取词"的翻译器（2026-10-11 新增）。
 *
 * 用途：断言"编辑器按其'编辑语言'下拉渲染字段值"这类行为 —— 被测的是
 * `utils/i18nText.ts` 的 `ttIn(key, locale)`（运行时由 `src/i18n/index.ts` 注入真实实现）。
 *
 * 语义与运行时对齐：**en 缺键回落 cn**（vue-i18n 的 `fallbackLocale=cn`）。这点很重要 ——
 * 若这里让 en 缺键返回裸键，就会掩盖"英文包漏键"的真实回归（单测绿、真机显示中文）。
 */
export function useLocaleTranslator(): void {
  setLocaleTranslator((key, locale, named) => {
    if (String(locale) === 'en') {
      const v = enOf(key, named);
      return v === key ? cnOf(key, named) : v;
    }
    return cnOf(key, named);
  });
}

// **自动注入**：模块被 import 时即生效。注意 ESM 的 import 会被提升且按源码顺序求值，
// 故被测模块（如 workflowMindmap.ts）在**模块顶层**就调用了 tt()（`TRIGGER_STAGE` 这类映射表）
// —— 必须让本 helper 的 import 排在它前面，否则映射表会在注入前就把 key 固定下来（真实踩过）。
useCnTranslator();
// 按语言取词的翻译器同样自动注入（`ttIn` 未注入时会回落 tt()，故不注入也不会崩，
// 但"按编辑语言渲染"的行为断言会退化成"按当前语言"，必须注入才有意义）。
useLocaleTranslator();
