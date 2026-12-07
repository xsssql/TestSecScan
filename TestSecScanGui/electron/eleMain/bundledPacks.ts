/**
 * 文件路径 /electron/eleMain/bundledPacks.ts
 * 构建期内嵌语言包（cn/en，与渲染层同源：同一份 GuiConfig/language/*.json，vite 打进主进程 bundle）。
 *
 * 抽成公共模块（2026-11-07）：此前只有 i18nMain（渲染层 `i18n:ensure` 链路）持有内嵌包，
 * 主进程 configManager.loadLanguage 是另一条独立的加载链，只做"文件缺失才释放"——已装机的
 * 旧版工作副本永远缺新键（GuiHtml.Tree.* 等），主进程 `t()` 全部回落中文兜底，形成
 * "渲染层翻完、主进程链路（左侧树/新建任务Tab）还是中文"的裂缝。现在两条链共用同一份
 * 内嵌包与同一套就绪规则（langPack.ensurePackWithIO）。
 */

import cnBundled from '../../GuiConfig/language/cn.json';
import enBundled from '../../GuiConfig/language/en.json';

/** 内嵌语言包（只有内置语言；用户自加语言走"不碰文件"分支） */
export const BUNDLED_PACKS: Record<string, unknown> = {
    cn: cnBundled,
    en: enBundled,
};
