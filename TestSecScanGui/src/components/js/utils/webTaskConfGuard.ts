/**
 * webTaskConfGuard.ts —— 控制器「新建任务配置」回包的爬虫字段防覆盖守卫（2026-10-24）
 *
 * 背景（用户报障：勾选了「启用自动化爬虫」但任务保存后从未执行）：
 * 控制器 `ApiGetNewWebTaskConfig` 新建分支漏设爬虫字段默认值——`uuidConf.NewWebScanTask`
 * 缓存为零值时回包携带 `EnableAutoCrawl:false`、`AutoCrawlDepth:0`；且扫描节点上线/重连时
 * 控制器会主动向 GUI 推送该配置（TaskIde 为空），GUI 的 `webScanTaskDefConf` 用
 * `Object.assign` 全量覆盖本地 → 用户已勾选的开关被抹掉、深度被写成 0。
 * 库中任务出现 `AutoCrawlDepth=0` 即覆盖痕迹——GUI 任何本地路径都产生不了 0
 * （初始 3 / computed setter 恒 ≥1 / 编辑回填 ?? 3）。
 *
 * 与端口字段防覆盖（2026-10-15，webScanTaskDefConf 的 portFields）同一口径：
 * 回包中的噪音值不覆盖本地已有值。纯函数 + 就地删键，`webScanTaskDefConf` 在
 * Object.assign 之前调用；本地兜底在 assign 之后调用。
 */

/** 爬虫深度合法下限（与 GUI computed setter / 控制器默认一致） */
export const AUTO_CRAWL_DEPTH_MIN = 1

/** 爬虫深度默认值（与 GUI 初始值 / 控制器新建分支兜底一致） */
export const AUTO_CRAWL_DEPTH_DEFAULT = 3

/**
 * 剔除回包中会覆盖本地爬虫配置的噪音键（就地修改 parsed，供 Object.assign 前调用）：
 *  - `AutoCrawlDepth < 1`：GUI 任何路径都产生不了 0/负数，是控制器零值噪音 → 删键保留本地；
 *  - `EnableAutoCrawl !== true`：默认推送的 false 只可能是零值或上一任务的缓存——
 *    "默认推送把用户已勾选的开关抹掉"没有任何合理场景（用户的显式取消走高级设置页的
 *    computed setter，不经过回包）→ 删键保留本地；回包 true（编辑过带爬虫的任务后新建，
 *    模板延续语义）照常应用。
 */
export function guardIncomingAutoCrawlFields(parsed: Record<string, unknown> | null | undefined): void {
    if (!parsed || typeof parsed !== 'object') return
    const depth = Number(parsed.AutoCrawlDepth)
    if (!Number.isFinite(depth) || depth < AUTO_CRAWL_DEPTH_MIN) {
        delete parsed.AutoCrawlDepth
    }
    if (parsed.EnableAutoCrawl !== true) {
        delete parsed.EnableAutoCrawl
    }
    // 主机发现端口启用爬虫（2026-10-29）同口径：默认推送的 false 会抹掉用户勾选，删键保留本地
    if (parsed.HostPortCrawl !== true) {
        delete parsed.HostPortCrawl
    }
}

/**
 * 本地爬虫深度兜底：Object.assign 之后调用——本地值无效（0/负数/非数字，历史被覆盖的
 * 存量）时回落默认 3，保证任务保存里不会再出现非法深度。
 */
export function normalizeAutoCrawlDepth(value: unknown): number {
    const v = Number(value)
    if (!Number.isFinite(v) || v < AUTO_CRAWL_DEPTH_MIN) return AUTO_CRAWL_DEPTH_DEFAULT
    return Math.min(10, Math.floor(v))
}
