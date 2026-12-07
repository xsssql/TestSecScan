/**
 * src/components/js/utils/appVersions.ts
 * 产品信息 + 各端版本号（2026-09-24 新增，供「关于」弹窗使用，见 AboutDialog.vue）
 *
 * 为什么单独抽成一个模块、而不是写死在 .vue 里：
 *   这些值需要被**单测跨工程钉住**（见 tests/aboutDialog.test.ts）——例如
 *   「GUI 版本 == package.json.version」「扫描节点版本 == ScanClient 的 NodeVersion」。
 *   散在组件里就没有任何东西能在版本号漂移时报警。
 *
 * 版本号现状（2026-10-12 起）：**界面不再以本文件为事实来源**。
 *   发布构建 `TestSecBuild --version X.Y.Z` 会把版本注入产物（三端二进制的 -ldflags -X、
 *   GUI 的 app.getVersion()、包内 components/manifest.json），启动时由
 *   `refreshAppVersions()` 经主进程取回并覆盖下面的版本表 —— 即界面显示 = 产物真实版本。
 *   这里的默认值只在"开发态（无包内清单）/ 主进程没回话"时兜底。
 *   （此前是硬编码 1.0.0，导致 `--version 1.4.0` 出包后「关于」仍显示 1.0.0。）
 *
 * 官方站点与两个协议链接（2026-09-24 实测）：
 *   · 官网      https://www.xsssql.com            ← 可访问
 *   · 隐私政策  https://www.xsssql.com/privacy    ← 站点已建该页（WordPress 页面）
 *   · 用户协议  https://www.xsssql.com/agreement  ← **站点当前还没有这一页**（站点页面接口
 *     只返回 privacy / link / user / userset / reset_pass / reg / login … 共 10 个页面）。
 *     这里按与 privacy 同风格的短 slug 约定预留：站点建好同名页面即生效；
 *     若改用别的 slug 或别的域名，**只改这一个常量**。
 */
import { reactive } from 'vue'

/** 产品名（报告、关于弹窗、托盘等处统一用它，避免各处拼写不一致） */
export const PRODUCT_NAME = 'TestSecScan'

/** 官方网址（关于弹窗里展示并可点击打开） */
export const OFFICIAL_SITE_URL = 'https://www.xsssql.com'

/** 隐私政策 */
export const PRIVACY_POLICY_URL = 'https://www.xsssql.com/privacy'

/** 用户协议（站点暂无该页，见文件头说明） */
export const USER_AGREEMENT_URL = 'https://www.xsssql.com/agreement'

/**
 * 一端（控制器 / 扫描节点 / AiAgent / GUI）的版本信息。
 *
 * `labelKey` 存的是**语言包键名**，不是译文 —— 顶层求值 t() 会把结果永久冻结
 * （切语言不重译，见 tests/i18nGuards.test.ts 的模块顶层护栏），
 * 渲染时由组件写 `$t(row.labelKey)`。
 */
export interface AppVersionRow {
    /** 稳定的机器标识（单测与 v-for 的 key 都用它，不要翻译） */
    readonly id: string
    /** 语言包键名，如 About.Node.Controller */
    readonly labelKey: string
    /**
     * 版本号 —— **可变**（2026-10-12 起）：这里是"未取到产物版本时的兜底值"，
     * 启动后由 `refreshAppVersions()` 用主进程回传的**产物真实版本**覆盖
     * （GUI=app.getVersion()，三端=包内 components/manifest.json 的 version）。
     * 见 electron/eleMain/components/appVersions.ts 顶部说明。
     */
    version: string
}

/**
 * 各端版本表（关于弹窗按此顺序展示）。
 * 顺序 = 用户视角的「由外到内」：图形客户端 → 控制器 → 扫描节点 → AI 渗透代理。
 *
 * 值为 `reactive` 数组：`refreshAppVersions()` 就地改写 version，模板/计算属性自动重渲染。
 * 默认值保持 1.0.0 —— 开发态（无包内清单）与"主进程没回话"时展示它，不会再对外报错版本。
 */
export const APP_VERSIONS = reactive<AppVersionRow[]>([
    { id: 'gui', labelKey: 'About.Node.Gui', version: '1.0.0' },
    { id: 'controller', labelKey: 'About.Node.Controller', version: '1.0.0' },
    { id: 'scanner', labelKey: 'About.Node.Scanner', version: '1.0.0' },
    { id: 'aiagent', labelKey: 'About.Node.AiAgent', version: '1.0.0' },
])

/** 取某一端的版本号（找不到返回空串；界面据此决定要不要显示版本胶囊） */
export function versionOf(id: string): string {
    const row = APP_VERSIONS.find((item) => item.id === id)
    return row ? row.version : ''
}

/** 各端版本号是否一致（用于界面上「统一版本」提示：不一致时不显示该提示） */
export function versionsAreUniform(): boolean {
    return APP_VERSIONS.every((row) => row.version === APP_VERSIONS[0]?.version)
}

/**
 * 用**产物真实版本**覆盖版本表（2026-10-12 新增，应用启动时调一次）。
 *
 * 为什么必须走主进程：`--version X.Y.Z` 注入的版本只存在于产物里（三端二进制的
 * `-ldflags -X` 变量、GUI 的 `app.getVersion()`、包内 manifest.json），渲染层读不到；
 * 而构建脚本"改写源码版本号"会污染工作区且仍可能不一致（见 appVersions.ts 服务端说明）。
 *
 * 失败/无 IPC（纯 Node 单测、浏览器调试）⇒ 静默保留兜底值，绝不影响启动。
 */
export async function refreshAppVersions(): Promise<void> {
    const api = typeof window !== 'undefined' ? (window as any).api : undefined
    if (!api || typeof api.getAppVersions !== 'function') return
    try {
        const payload = await api.getAppVersions()
        if (!payload || typeof payload !== 'object') return
        for (const row of APP_VERSIONS) {
            const next = String(payload[row.id] ?? '').trim()
            if (next) row.version = next
        }
    } catch {
        /* 保留兜底值：版本显示不值得打断启动 */
    }
}
