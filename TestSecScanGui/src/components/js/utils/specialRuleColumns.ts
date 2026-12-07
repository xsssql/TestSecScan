/**
 * 文件路径 ./components/js/utils/specialRuleColumns.ts
 * 「专项漏洞规则」表格的列宽估算（2026-09-20 新增）
 *
 * 为什么单独成文件：`VulnSpecialRules.vue` 是 Vue 组件，逻辑只能靠跑 Electron 验证；
 * 而"按内容估算列宽"是纯函数，抽出来就能用 `node --experimental-strip-types` 直接测
 * （CJK 宽度、超长单元格、列宽上下限、百分比分配、取整误差）。
 *
 * 需求原文：「表列的宽度最好做成可以调整的，然后表格里面的内容有些列的文字很长，
 * 但是宽度很窄，这个默认可以自动适应吗，或者取几行数据算百分比所占的宽度」。
 *
 * 三条口径（都在下面的测试里钉住）：
 *   1. **采样而非全量**：只量前 N 行（默认 40）。106 条规则全量测量在每次渲染都要跑一遍，
 *      而列宽对"第 100 行比第 40 行更长"并不敏感 —— 用户还可以手动拖。
 *   2. **按内容比例分配可用宽度**：先量出每列的"内容宽度"，再按占比把容器宽度分下去，
 *      于是表格既铺满、又让长文本列拿到更大份额（而不是所有列一样宽）。
 *   3. **夹在 [min,max] 之间**：没有上下限时，一个 5000 字符的正则会把该列撑到整屏，
 *      其余列被压成不可读 —— 超宽时宁可横向滚动，也不把列压到 min 以下。
 *
 * 中日韩字符按 2 个半角宽估算（`charDisplayWidth`）：不这么做的话，中文列会按字符数
 * 算出"宽度足够"，实际渲染出来却是被截断的（"身份证号码" 5 个字符 ≈ 10 个半角宽）。
 */

/** 列宽下限（px）：低于此值表头文字会被截成不可读 */
export const COL_MIN_WIDTH = 56;
/** 列宽上限（px）：防止单个超长单元格把其余列挤没 */
export const COL_MAX_WIDTH = 420;
/** 采样行数上限：只量前 N 行，避免每次渲染全量测量上百条规则 */
export const SAMPLE_ROWS = 40;
/** 单元格水平留白（左右 padding + 边框 + 输入框内边距），加到内容宽度上 */
export const CELL_PADDING = 28;
/** 估算用的字号（与 .vsr-td / .vsr-cell-input 的 font-size 一致） */
export const FONT_PX = 12;
/** 多行单元格最多看前几行（textarea 默认 rows=2，超出的部分靠滚动，不该参与列宽） */
export const MAX_CELL_LINES = 4;

/**
 * 单个字符的显示宽度（半角 = 1，全角 = 2）。
 *
 * 覆盖范围按 Unicode East Asian Width 的 Wide/Fullwidth 主要区段：
 * 韩文字母、CJK 部首/汉字、谚文音节、CJK 兼容汉字、CJK 标点、全角字符、以及扩展 B 区之后。
 */
export function charDisplayWidth(code: number): number {
    if (code < 0x1100) return 1;
    if (
        (code >= 0x1100 && code <= 0x115f) || // 韩文字母
        (code >= 0x2e80 && code <= 0x303e) || // CJK 部首 / 康熙部首 / CJK 符号
        (code >= 0x3041 && code <= 0x33ff) || // 假名 / 注音 / CJK 兼容
        (code >= 0x3400 && code <= 0x4dbf) || // CJK 扩展 A
        (code >= 0x4e00 && code <= 0x9fff) || // CJK 统一表意文字
        (code >= 0xa000 && code <= 0xa4cf) || // 彝文
        (code >= 0xac00 && code <= 0xd7a3) || // 谚文音节
        (code >= 0xf900 && code <= 0xfaff) || // CJK 兼容表意文字
        (code >= 0xfe30 && code <= 0xfe6f) || // CJK 兼容形式
        (code >= 0xff00 && code <= 0xff60) || // 全角 ASCII
        (code >= 0xffe0 && code <= 0xffe6) || // 全角符号
        (code >= 0x20000 && code <= 0x3fffd) // CJK 扩展 B 及之后
    ) {
        return 2;
    }
    return 1;
}

/**
 * 估算一段文本的显示宽度（px）。
 *
 * 多行文本取**最宽那一行**（单元格高度会随行数增长，列宽只由最宽行决定）；
 * 只看前 `maxLines` 行 —— textarea 单元格默认 rows=2，第 10 行的长度不该影响列宽。
 * 制表符按 4 个半角宽计（与等宽字体下的视觉宽度接近）。
 */
export function estimateTextWidth(text: unknown, fontPx: number = FONT_PX, maxLines: number = MAX_CELL_LINES): number {
    if (text === null || text === undefined) return 0;
    const s = String(text);
    if (s === '') return 0;

    let maxUnits = 0;
    const lines = s.split(/\r\n|\r|\n/).slice(0, Math.max(1, maxLines));
    for (const line of lines) {
        let units = 0;
        for (let i = 0; i < line.length; i++) {
            const ch = line.charCodeAt(i);
            units += ch === 9 ? 4 : charDisplayWidth(ch);
        }
        if (units > maxUnits) maxUnits = units;
    }
    // 半角字符在 12px 等宽/无衬线字体下约 0.6em 宽
    return Math.ceil(maxUnits * fontPx * 0.6);
}

/** 测量选项 */
export type MeasureOptions = {
    fontPx?: number;
    sample?: number;
    padding?: number;
};

/**
 * 采样测量单列的"内容宽度"（px，已含单元格留白）。
 *
 * **表头文字也参与测量**：否则短内容列（如 `type`）会被压到比表头还窄，表头被截断成"t…"。
 */
export function measureColumnWidth(rows: any[], col: string, opts: MeasureOptions = {}): number {
    const { fontPx = FONT_PX, sample = SAMPLE_ROWS, padding = CELL_PADDING } = opts;
    let width = estimateTextWidth(col, fontPx) + padding;
    const n = Math.min(Array.isArray(rows) ? rows.length : 0, Math.max(0, sample));
    for (let i = 0; i < n; i++) {
        const content = estimateTextWidth(rows[i]?.[col], fontPx) + padding;
        if (content > width) width = content;
    }
    return width;
}

/** 自动列宽选项 */
export type AutoWidthOptions = MeasureOptions & {
    min?: number;
    max?: number;
};

/**
 * 按内容比例把可用宽度分配给各列（返回 `列名 → 宽度px`）。
 *
 * 算法：
 *   1. 采样测量每列内容宽度（含表头）；
 *   2. 夹到 `[min,max]`；
 *   3. 按**内容占比**把 `availablePx` 分下去 —— 内容多的列拿更大份额（这是"铺满 + 长文本列更宽"
 *      同时成立的关键；若改成平均分，长文本列依然窄）；
 *      内容总宽超过可用宽度时按比例缩小，但**不低于 min**（宁可横向滚动，也不把列压到不可读）；
 *   4. 修正取整误差，使总和**精确等于**目标宽度，避免表格右侧留 1px 缝或溢出。
 *
 * `availablePx <= 0`（容器还没量出宽度，如首帧）时返回夹好的测量值 —— 不做百分比分配，
 * 免得除零后所有列都变成 min。
 */
export function autoColumnWidths(
    rows: any[],
    columns: string[],
    availablePx: number,
    opts: AutoWidthOptions = {},
): Record<string, number> {
    const { min = COL_MIN_WIDTH, max = COL_MAX_WIDTH } = opts;
    const out: Record<string, number> = {};
    const cols = Array.isArray(columns) ? columns.filter((c) => !!c) : [];
    if (cols.length === 0) return out;

    const measured = cols.map((col) => Math.min(max, Math.max(min, measureColumnWidth(rows, col, opts))));
    const total = measured.reduce((a, b) => a + b, 0);
    const avail = Math.max(0, Math.floor(availablePx || 0));

    let widths: number[];
    if (avail <= 0 || total <= 0) {
        widths = measured;
    } else if (total <= avail) {
        // 内容比容器窄 → 按比例放大铺满（长文本列拿更多空间）
        widths = measured.map((w) => Math.round((w * avail) / total));
    } else {
        // 内容比容器宽 → 按比例缩小，但不低于 min（其余靠横向滚动）
        widths = measured.map((w) => Math.max(min, Math.round((w * avail) / total)));
    }

    // 取整误差修正：把差额补给最宽的一列（它最不容易因此变得不可读）
    const target = avail > 0 ? avail : total;
    let diff = target - widths.reduce((a, b) => a + b, 0);
    if (diff !== 0) {
        let widest = 0;
        for (let i = 1; i < widths.length; i++) if (widths[i] > widths[widest]) widest = i;
        widths[widest] = Math.max(min, widths[widest] + diff);
    }

    cols.forEach((col, i) => {
        out[col] = widths[i];
    });
    return out;
}

/**
 * 拖动后的**再平衡**：被拖动的列取用户值，其余列用"剩下的宽度"重新按内容比例分配。
 *
 * 为什么不只是覆盖：`table-layout: fixed` 下若各列宽度之和**小于**表格宽度，浏览器会把多出来的
 * 空间按比例摊回各列 —— 于是"把一列拖窄"这个操作会被浏览器还回来一部分，手感像"拖不动"。
 * 把剩余宽度重新分给其余列（总宽恒等于可用宽度），拖动才是所见即所得：
 * 拖窄 → 空间让给邻列；拖宽 → 从邻列拿（邻列先到 `min` 为止，再不够就横向滚动）。
 *
 * 被拖动列总和已超出可用宽度时，其余列一律取 `min`，让表格横向滚动 ——
 * 不把任何一列压到不可读。
 */
export function rebalanceColumnWidths(
    rows: any[],
    columns: string[],
    availablePx: number,
    overrides: Record<string, number | undefined> = {},
    opts: AutoWidthOptions = {},
): Record<string, number> {
    const { min = COL_MIN_WIDTH } = opts;
    const out: Record<string, number> = {};
    const cols = Array.isArray(columns) ? columns.filter((c) => !!c) : [];
    if (cols.length === 0) return out;

    const isPinned = (c: string) => {
        const n = Number(overrides?.[c]);
        return Number.isFinite(n) && n > 0;
    };
    const pinned = cols.filter(isPinned);
    const free = cols.filter((c) => !isPinned(c));
    const pinnedSum = pinned.reduce((a, c) => a + Number(overrides[c]), 0);

    const avail = Math.max(0, Math.floor(availablePx || 0));
    const rest = avail > 0 ? avail - pinnedSum : 0;

    for (const c of pinned) out[c] = Number(overrides[c]);
    if (free.length > 0) {
        if (rest <= 0) {
            // 拖动列已经吃满（甚至超出）可用宽度 → 其余列取下限，表格横向滚动
            for (const c of free) out[c] = min;
        } else {
            const auto = autoColumnWidths(rows, free, rest, opts);
            for (const c of free) out[c] = auto[c] ?? min;
        }
    }
    return out;
}

/** 各列宽度之和（表格实际渲染宽度；容器更宽时表格铺满，更窄时横向滚动） */
export function totalWidth(widths: Record<string, number>, columns: string[]): number {
    let sum = 0;
    for (const c of columns || []) {
        const n = Number(widths?.[c]);
        if (Number.isFinite(n) && n > 0) sum += n;
    }
    return sum;
}
