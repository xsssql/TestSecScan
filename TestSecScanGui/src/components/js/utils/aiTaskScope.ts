/**
 * aiTaskScope.ts —— 工作流作用域的会话挑选（2026-09-17）
 *
 * 背景（用户诉求）：AI 渗透代理 → 工作流日志此前只能显示**当前点中的那个会话**的工作流；
 * 用户希望"点上级节点（任务名 / 漏洞名）时，把该节点下的**全部工作流**都显示出来"。
 *
 * 于是「历史任务」树上出现了三种作用域：会话 / 漏洞 / 任务。本模块负责把作用域解析成
 * **会话列表**（导图的数据源）——这是整条链路里唯一有分支判断的地方，故抽成纯函数便于单测：
 * 树上三层是 任务(TaskIde) → 漏洞(VulnName) → 会话(SessionId)，取错层级会静默显示错的工作流
 * （比如点任务只显示了任务级伪漏洞那一组，漏掉漏洞级会话）。
 */

/** 树上一条会话记录（只用到作用域解析所需的字段） */
export interface ScopeTaskLike {
  SessionId: string
  [key: string]: any
}

/** 漏洞层分组 */
export interface ScopeVulnGroupLike {
  key: string
  vulnName?: string
  tasks?: ScopeTaskLike[]
}

/** 任务层分组 */
export interface ScopeTaskGroupLike {
  key: string
  taskName?: string
  vulns?: ScopeVulnGroupLike[]
}

/** 作用域（与面板 flowScope 同构） */
export interface FlowScopeLike {
  /** session=单会话 / vuln=漏洞层节点 / task=任务层节点 */
  kind: 'session' | 'vuln' | 'task'
  /** 会话=SessionId / 漏洞=TaskIde|漏洞名 / 任务=TaskIde */
  key: string
  /** 展示用标题（会话名 / 漏洞名 / 任务名） */
  title: string
}

/**
 * 取出作用域下的**真实会话总数**（未截断）。
 * 用途：界面要如实说明"共 N 条，仅显示前 M 条"，不能把截断后的条数当总数报给用户。
 */
export function countScopeSessions(
  groups: ScopeTaskGroupLike[] | null | undefined,
  scope: FlowScopeLike | null | undefined,
): number {
  const sc = scope
  if (!sc || sc.kind === 'session') return 0
  const list = groups || []
  if (sc.kind === 'task') {
    let n = 0
    for (const g of list) {
      if (g?.key !== sc.key) continue
      for (const v of g.vulns || []) n += (v?.tasks || []).length
    }
    return n
  }
  // 漏洞层：key = TaskIde|漏洞名（跨任务不冲突，但仍按 key 精确匹配）
  for (const g of list) {
    for (const v of g?.vulns || []) {
      if (v?.key === sc.key) return (v.tasks || []).length
    }
  }
  return 0
}

/**
 * 取出作用域下的会话列表（按树上的显示顺序，超出 `limit` 截断）。
 *
 * - `task`：该任务下**所有漏洞分组**的会话按顺序拉平（任务级伪漏洞组 + 各漏洞组都在内）；
 * - `vuln`：只取该漏洞分组；
 * - `session`：返回空数组（单会话视图直接用 events/currentTask，不需要列表）;
 * - 找不到 key（列表刷新/会话被删）→ 空数组，调用方按"暂无会话"渲染，不抛错。
 */
export function pickScopeSessions<T extends ScopeTaskLike>(
  groups: ScopeTaskGroupLike[] | null | undefined,
  scope: FlowScopeLike | null | undefined,
  limit = 20,
): T[] {
  const sc = scope
  if (!sc || sc.kind === 'session') return []
  const max = Math.max(0, Math.floor(Number(limit) || 0)) || 0
  const out: T[] = []
  const push = (tasks?: ScopeTaskLike[]): void => {
    for (const t of tasks || []) {
      if (out.length >= max) return
      out.push(t as T)
    }
  }
  if (sc.kind === 'task') {
    for (const g of groups || []) {
      if (g?.key !== sc.key) continue
      for (const v of g.vulns || []) {
        if (out.length >= max) break
        push(v?.tasks)
      }
    }
    return out
  }
  for (const g of groups || []) {
    for (const v of g?.vulns || []) {
      if (v?.key === sc.key) {
        push(v?.tasks)
        return out
      }
    }
  }
  return out
}

/**
 * 按扫描任务 ID（TaskIde）过滤会话列表 —— 任务列表右键「查看 AI 渗透历史」打开的
 * **任务聚焦副本**用它把历史任务列表收窄到该任务（2026-09-23 新增）。
 *
 * 三条约定（每条都对应一类会"静默显示错数据"的写法）：
 *  1. `taskIde` 为空/非字符串 → **原样返回全量**（主面板与"数据未就绪"时必须全量，
 *     否则会显示空列表，用户以为 AI 会话丢了）；
 *  2. 过滤用**精确相等**，不做 includes 之类的模糊匹配：TaskIde 是任务主键，
 *     模糊匹配会把 `task-1` 与 `task-10` 混在一起；
 *  3. 会话记录里 `TaskIde` 缺失（老记录/自由会话）时按"不属于任何任务"处理 ——
 *     聚焦视图不显示它，而不是把它塞进每个任务里。
 */
export function filterTasksByTaskIde<T extends { TaskIde?: string }>(
  tasks: T[] | null | undefined,
  taskIde?: string | null,
): T[] {
  const list = tasks || []
  const want = typeof taskIde === 'string' ? taskIde.trim() : ''
  if (!want) return list
  return list.filter((rec) => rec && String(rec.TaskIde || '') === want)
}
