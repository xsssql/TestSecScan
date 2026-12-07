/**
 * 文件路径 ./components/js/utils/scanResultPage.ts
 * 任务扫描结果的分页合并（2026-09-19 新增）
 *
 * 为什么单独成文件：`ScanResult.vue` 是 Vue 组件，逻辑只能靠跑 Electron 验证；
 * 而"把新到的一页合并进已加载列表"是纯函数，抽出来就能用 `node --experimental-strip-types`
 * 直接测（粘页、重复页、乱序页、越界页）。
 *
 * 控制器侧约定（见 `dispatch/ScanVulnResult.go`）：
 *   · 请求带 `Offset`/`Limit`，`Limit<=0` 表示不分页（旧行为）；
 *   · 响应里 `Total` 是全量条数，`Vulnerabilities` 只含当前页；
 *   · **统计口径不变**：`VulnRankStats`/`Domains` 始终按全量行算，所以前端可以放心地
 *     用"逐页累积 + 整体重建树"的方式渲染，不会出现"统计只算了已加载部分"的错。
 */

/**
 * 分页请求的默认页大小（条）。
 *
 * 2026-10-23 由 500 调整为 200：每条漏洞明细都带请求/响应原文，500 条一页在漏洞多、
 * 报文大的任务上会让控制器序列化 + TCP 传输 + 渲染层 JSON.parse 形成明显 CPU 尖峰
 * （用户实测"刷新扫描结果时 CPU 一下变高"）。200 条在"少点几次加载更多"与
 * "单次峰值可控"之间取平衡；配合控制器 Lite 模式（不回传 Flows）进一步缩小负载。
 */
export const SCAN_RESULT_PAGE_SIZE: number = 200;

/** 漏洞的唯一键（控制器按 (TaskIde,VulnHash) 唯一） */
export function vulnKey(v: any): string {
    return String(v?.VulnHash ?? v?.VulnIde ?? '');
}

/**
 * 把新到的一页合并进已加载列表。
 *
 * 规则：
 *   - 按 `VulnHash` **去重**（同一漏洞重复到达时用新数据覆盖旧的，例如 AI 验证标签回写后）；
 *   - **保持已加载顺序**：已有项位置不变，新项追加在后（避免树在用户眼前跳动）；
 *   - 无键的项（既无 VulnHash 也无 VulnIde）也保留，用位置后缀区分，避免静默丢数据。
 *
 * @param loaded 已加载列表
 * @param page   新到的一页
 * @returns 合并后的新数组（不修改入参）
 */
export function mergeVulnPage(loaded: any[], page: any[]): any[] {
    const out: any[] = Array.isArray(loaded) ? loaded.slice() : [];
    const index: Map<string, number> = new Map();
    out.forEach((v: any, i: number) => {
        const k = vulnKey(v);
        if (k) index.set(k, i);
    });

    let anon = 0;
    (Array.isArray(page) ? page : []).forEach((v: any) => {
        const k = vulnKey(v);
        if (!k) {
            // 无键项：无法去重，追加即可（控制器侧本不该出现，出现时宁可多显示也不要丢）
            out.push({ ...v, __anon: `${anon++}` });
            return;
        }
        const at = index.get(k);
        if (at === undefined) {
            index.set(k, out.length);
            out.push(v);
        } else {
            // 已存在：用新数据覆盖（保留位置），让 AI 验证标签等回写能刷新到
            out[at] = { ...out[at], ...v };
        }
    });
    return out;
}

/** 是否还有下一页（按 Total 判断） */
export function hasMorePage(loadedCount: number, total: number): boolean {
    if (!Number.isFinite(total) || total <= 0) return false;
    return loadedCount < total;
}

/**
 * 下一页的 Offset（2026-10-21 修）—— 必须按**原始行页大小**推进，不能用本页解析出的条数。
 *
 * 控制器分页查询会跳过 `JsonText` 为空/解析失败的行：请求一页 N 行，返回的
 * `Vulnerabilities` 可能只有 N-2 条。若用 `Offset + items.length`，下一次会重复取到最后 2 行，
 * 结果集大时表现为"加载更多反复取同一段、永远到不了尾"。
 *
 * 正确口径：`min(Offset + Limit, Total)`。`Limit<=0`（不分页）时只返回原 Offset。
 * `Total` 缺失/非法时按 `Offset+Limit` 推进，由控制器返回的真实 Total 兜底。
 */
export function nextPageOffset(offset: number, limit: number, total: number): number {
    const o = Number.isFinite(Number(offset)) ? Math.max(0, Math.floor(Number(offset))) : 0;
    const l = Number.isFinite(Number(limit)) ? Math.max(0, Math.floor(Number(limit))) : 0;
    const t = Number(total);
    const next = o + l;
    if (Number.isFinite(t) && t > 0 && next > t) return t;
    return next;
}

/**
 * 下一页的 Offset —— ⚠️ 入参必须是**已消费的原始行数**，不是去重后的列表长度。
 *
 * 控制器的 `Offset` 施加在**原始行下标**上（`dispatch/ScanVulnResult.go` 的 `idx`），
 * 而 `mergeVulnPage` 会按 `VulnHash` 去重。用去重后的长度当 Offset，一旦有行被去重就会
 * 错位："加载更多"反复取到同一段、`hasMorePage` 恒为 true，永远到不了尾（2026-09-22 修）。
 * 调用方（`ScanResult.vue`）为此单独维护 `nextRawOffset`（= `nextPageOffset(本页 Offset, Limit, Total)`）。
 *
 * 保留本函数是为了兼容旧调用点与单测；**不要**再传 `loaded.length`。
 */
export function nextOffset(loadedCount: number): number {
    return loadedCount > 0 ? loadedCount : 0;
}
