/**
 * pathScanPaging.ts —— 「目录扫描 → 目录字典」每页条数按可用高度自适应（2026-09-20）
 *
 * 用户诉求（原文要点）："目录字典里现在默认只显示 10 条，窗口高度比较高时整个列表下半部分都是空的；
 * 窗口初始化高度变矮时，显示 10 条就差不多。这个显示条数能不能在初始化时自动适应？
 * 另外表格行数据高度可以稍微再高一点。"
 *
 * 根因：表格容器此前写死内联 `height: 400px`（覆盖了 CSS 的 `flex: 1`），而每页条数恒为 10
 * ——窗口变高时容器不变、条数也不变，于是"只有 10 行、下面一片空白"。
 * 现在容器吃满剩余高度，条数由"可用高度 ÷ 行高"算出来。
 *
 * 本模块只放**纯函数与镜像常量**（可单测），组件负责测量与请求：
 * 这样"该显示几行"这件事不必靠肉眼在窗口里试，也不会随 CSS 改动静默算错。
 */

/**
 * 表格行高（px）——**与 CSS 镜像**，改动必须同步：
 * `src/components/css/PathScan/PathScan.css` 的 `.table-body td`
 * = padding(7+7) + line-height(18) + border-bottom(1) = 33。
 *
 * 为什么必须显式设 `line-height`：行高若由字体默认行距决定，会随字体/系统设置浮动，
 * 这里的常量就不再成立（算出的条数会与实际差一两行）。故 CSS 里把行高钉死。
 */
export const DIR_TABLE_ROW_H = 33

/**
 * 表头高度（px）——**与 CSS 镜像**：`.table-header th`
 * = padding(8+8) + line-height(18) + border-bottom(1) = 35。
 */
export const DIR_TABLE_HEAD_H = 35

/** 每页条数的可选项（与既有下拉档位一致；自适应算出的值会插进这个列表） */
export const DIR_PAGE_SIZE_BASE: number[] = [2, 10, 20, 50, 100]

/**
 * 自适应条数的下限（10）——用户明确："窗口变矮的时候，显示 10 条就差不多"。
 * 故窗口再矮也不会算出 6 条这种"半屏列表"，宁可有滚动条。
 */
export const DIR_PAGE_SIZE_MIN = 10

/** 自适应条数的上限（100）——与下拉档位上限一致，避免超高窗口一次拉几百行 */
export const DIR_PAGE_SIZE_MAX = 100

/**
 * 按容器可用高度算每页显示几行。
 *
 * 规则：
 *  1. `容器高 - 表头高` 再除以行高，**向下取整**（宁可少一行，也不让最后一行被裁一半）；
 *  2. 结果钳制到 `[min, max]`（默认 10~100）；
 *  3. **测不到高度时回落到下限**：`clientHeight` 为 0 的场合真实存在——组件在隐藏的页签里
 *     渲染、窗口极小、或首帧尚未布局。此时返回 0 会让表格空白（比原来更糟），故给下限。
 */
export function rowsPerPageForHeight(
  containerH: number,
  opts: { headH?: number; rowH?: number; min?: number; max?: number } = {},
): number {
  const headH = opts.headH ?? DIR_TABLE_HEAD_H
  const rowH = opts.rowH ?? DIR_TABLE_ROW_H
  const min = opts.min ?? DIR_PAGE_SIZE_MIN
  const max = opts.max ?? DIR_PAGE_SIZE_MAX
  const h = Number(containerH)
  if (!Number.isFinite(h) || h <= 0 || !Number.isFinite(rowH) || rowH <= 0) return min
  const rows = Math.floor((h - headH) / rowH)
  if (!Number.isFinite(rows) || rows < min) return min
  return Math.min(rows, max)
}

/**
 * 下拉选项 = 既有档位 ∪ 当前值（升序）。
 *
 * 为什么必须并上当前值：自适应算出来的是 23、37 这类数，不在 2/10/20/50/100 里；
 * `<select v-model.number>` 的值若没有对应 `<option>`，界面会显示为**空白**
 * （值其实是对的），用户会以为"条数没了"。并进去后还能如实显示实际条数。
 */
export function mergePageSizeOptions(base: number[] | null | undefined, value: number): number[] {
  const set = new Set<number>()
  for (const n of base || []) {
    if (Number.isFinite(n) && n > 0) set.add(Math.floor(n))
  }
  const v = Math.floor(Number(value) || 0)
  if (v > 0) set.add(v)
  return Array.from(set).sort((a, b) => a - b)
}
