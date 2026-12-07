/**
 * taskLogGroup.ts —— 任务日志列表的"按任务聚合"分组（2026-09-22）
 *
 * 为什么抽出来：这段逻辑要判"同任务的多次扫描怎么归组、组头的累计漏洞/最近时间怎么算"，
 * 放在组件里只能靠挂载组件来测；抽成纯函数后可以直接单测（与 privilegeStrategy.ts 同一做法）。
 *
 * 数据形状（来自控制器，见 CLAUDE.md 3.261）：**一行 = 一次扫描（一个批次）**，
 * 同批次的多端（扫描节点 + AiAgent）已由控制器归并；本模块只负责"再按任务分组"这一层展示。
 */

/** 任务日志列表里的一行（一个批次） */
export interface TaskLogBatchRow {
  TaskIde: string
  TaskName: string
  ScanBatch: string
  BatchKey: string
  Date: string
  StartTime: string
  EndTime: string
  Result: string
  Error?: string
  VulnCritical: number
  VulnHigh: number
  VulnMedium: number
  VulnLow: number
  Ends: string[]
  Nodes: string[]
  RunCount: number
  FileNames: string[]
  Size: number
  ReportedAt: string
}

/** 渲染行：任务分组头 或 批次行 */
export interface TaskLogRenderRow extends Partial<TaskLogBatchRow> {
  __group?: boolean
  GroupTaskIde?: string
  GroupCount?: number
  GroupVuln?: number
  GroupLatest?: string
}

/** 该批次的漏洞总数（列表与分组头都用它） */
export function taskVulnTotal(row: Partial<TaskLogBatchRow>): number {
  return (row.VulnCritical || 0) + (row.VulnHigh || 0) + (row.VulnMedium || 0) + (row.VulnLow || 0)
}

/** 列表里每行的唯一标识（下载时原样传回控制器） */
export function taskLogKey(row: TaskLogBatchRow): string {
  return row.BatchKey || `${row.Date}/${row.TaskIde}/${row.ScanBatch}`
}

/**
 * 构建渲染行。
 *
 * @param batches   过滤后的批次列表（已由控制器按批次归并、按开始时间由近到远）
 * @param groupMode true = 按任务聚合：每个任务先出一行分组头，其批次行跟在下面
 *
 * 分组头上的信息：
 *   - GroupCount 该任务在**当前筛选结果**里有几次扫描；
 *   - GroupVuln  各批次漏洞数之和（注意：控制器填的是"该任务的权威统计"，各批次相同，
 *                故这里求和只用于展示"本组累计"，不改变单行的数字）；
 *   - GroupLatest 该任务最近一次扫描的开始时间（批次已按时间由近到远，取第一条）。
 */
export function buildTaskLogRows(
  batches: TaskLogBatchRow[],
  groupMode: boolean
): TaskLogRenderRow[] {
  if (!groupMode) return batches as TaskLogRenderRow[]

  // 按 TaskIde 分组，**组内保持传入顺序**（即由近到远），组的顺序按"该任务最近一次扫描"排
  const byTask = new Map<string, TaskLogBatchRow[]>()
  for (const b of batches) {
    const arr = byTask.get(b.TaskIde)
    if (arr) arr.push(b)
    else byTask.set(b.TaskIde, [b])
  }

  const rows: TaskLogRenderRow[] = []
  for (const [taskIde, list] of byTask) {
    rows.push({
      __group: true,
      GroupTaskIde: taskIde,
      TaskName: list[0]?.TaskName || '',
      GroupCount: list.length,
      GroupVuln: list.reduce((n, b) => n + taskVulnTotal(b), 0),
      GroupLatest: list[0]?.StartTime || '',
      // 组头也带结果，便于整组标红（任一批次失败即失败）
      Result: list.some((b) => b.Result === 'fail') ? 'fail' : (list[0]?.Result || 'ok'),
    })
    for (const b of list) rows.push(b as TaskLogRenderRow)
  }
  return rows
}
