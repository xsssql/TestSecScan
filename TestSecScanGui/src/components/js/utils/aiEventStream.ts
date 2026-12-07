/**
 * aiEventStream.ts —— AI 会话事件流的插入/排序工具（2026-09-15 新增）
 *
 * 背景（用户实测）：AI 渗透面板的会话过程流此前只是 `events.value.push(ev)`，
 * 在两种真实时序下会出问题：
 *
 *  1. **乱序**：用户点开某个历史会话时，GUI 同时发起 GetAiHistory 回放（把 events 整体替换为
 *     文件内容）与订阅实时事件。两者交错到达时，晚到的实时事件 Seq 可能小于已回放的尾部，
 *     直接 push 会让过程流次序错乱（用户消息"跑到上面去"或整条看不到）。
 *  2. **重复**：同一事件可能既经实时通道到达、又出现在紧随其后的文件回放里（历史文件是权威源），
 *     push 会产生两条（用户消息气泡尤其明显）。
 *
 * 处理规则：
 *  - Seq > 0 的事件按 Seq 升序插入，并在插入前按 Seq 去重（已存在则丢弃）；
 *  - Seq <= 0 的事件（AiAgent 无会话上下文时发出的、序号交由控制器补齐的事件）不参与
 *    排序与去重，直接追加——它们本就没有可比序号，强行排序会把它们挪到错误位置。
 */

/** 事件流插入所需的最小字段（宽松类型，兼容 IPC 解出的任意结构） */
export interface SeqEventLike {
  Seq?: number;
  [key: string]: unknown;
}

/**
 * 按 Seq 有序插入一条事件，并按 Seq 去重。**就地修改**传入数组。
 *
 * @returns true = 已插入；false = 因同 Seq 已存在而丢弃（回放与实时重复）
 */
export function insertEventOrdered<T extends SeqEventLike>(list: T[], ev: T): boolean {
  const seq = Number(ev?.Seq ?? 0);
  // 无有效序号（0/NaN/负数）：这是"控制器负责补序号"的事件，直接追加
  if (!Number.isFinite(seq) || seq <= 0) {
    list.push(ev);
    return true;
  }
  // 从尾部向前找插入点：实时流天然递增，此循环通常立即结束（O(1) 摊销）
  let i = list.length;
  while (i > 0) {
    const prev = list[i - 1];
    const prevSeq = Number(prev?.Seq ?? 0);
    if (prevSeq === seq) return false; // 已存在（回放 + 实时重复）→ 丢弃
    if (prevSeq > seq) {
      i--;
      continue;
    }
    break;
  }
  // 尾部扫描到头部都没遇到更大序号时，仍需确认前面没有同 Seq（极端乱序下的中间重复）
  if (i > 0 && list.slice(0, i).some((x) => Number(x?.Seq ?? 0) === seq)) return false;
  list.splice(i, 0, ev);
  return true;
}

/** 批量有序插入（回放整批事件时用，按 Seq 排序并去重）；返回实际插入条数 */
export function insertEventsOrdered<T extends SeqEventLike>(list: T[], evs: T[] | null | undefined): number {
  if (!Array.isArray(evs)) return 0;
  let n = 0;
  for (const ev of evs) {
    if (ev && insertEventOrdered(list, ev)) n++;
  }
  return n;
}

/**
 * normalizeHistoryEvents —— 规范化"从文件回放的历史事件"整批（2026-09-15）。
 *
 * 回放的语义与实时不同：文件是**权威且完整**的一份，因此整批**替换**事件流，而不是逐条插入；
 * 这里只做两件事：① 丢掉缺 Seq / Seq 非法的坏记录，② 按 Seq 稳定排序
 *（文件本应有序，容忍手工编辑/截断；相同 Seq 保持原相对次序）。
 *
 * 注意：判据必须**先要字段存在**再谈数值——`x.Seq ?? 0` 会把"缺 Seq"变成合法的 0，
 * 反而把坏记录放进来（该写法在实现之初就导致过一条用例失败）。
 */
export function normalizeHistoryEvents<T extends SeqEventLike>(evs: T[] | null | undefined): T[] {
  if (!Array.isArray(evs)) return [];
  const out = evs.filter((x) => x != null && Number.isFinite(Number((x as any).Seq)));
  // Array.prototype.sort 在现代 V8/Node 中是稳定的
  return out.slice().sort((a, b) => Number(a.Seq) - Number(b.Seq));
}

// ── 动作来源（Kind）与展示标签（2026-09-16） ─────────────────────────────────
//
// 背景：审计「自动构建 POC」阶段会真实外发 HTTP 请求，其 action 事件此前 tool 传空、
// 界面上「调用工具」后是一个空胶囊（用户实测反馈）。
// 但它**不是模型选的工具**，只是同性质的外发动作，故不能简单当成普通工具调用——
// 用 Kind 标出来源，让 GUI 区分渲染：普通工具调用 →「调用工具」；审计 POC → 「构建 POC」。
//
// 镜像约束（三端逐字一致）：
//   AiAgent  `confType/AiType.go` 的 AiEventKindAuditPoc
//   控制器   `config/AiAgent.go` 的 AiEventKindAuditPoc
//   GUI      本常量
export const AI_EVENT_KIND_AUDIT_POC = 'audit_poc'

/** 带 Kind 的事件（只描述本模块用得到的部分） */
export interface KindEventLike {
  Kind?: string
  Tool?: string
}

/**
 * action 事件的头部标签：按**动作来源**区分。
 *
 * - `audit_poc` → 「构建 POC」（审计自动验证阶段构造并真实发送的请求）
 * - 其它/空    → 「调用工具」（AI 在 ReAct 循环里主动选择的工具）
 *
 * 抽成纯函数的原因：标签直接决定用户对"这一步是谁发起的"的判断，
 * 属于要看住语义的展示规则（有单测）。
 */
export function actionLabelOf(ev: KindEventLike | null | undefined): string {
  return String(ev?.Kind || '') === AI_EVENT_KIND_AUDIT_POC ? '构建 POC' : '调用工具'
}

/** 该 action 是否属于审计自动构建 POC（模板/样式分支用） */
export function isAuditPocAction(ev: KindEventLike | null | undefined): boolean {
  return String(ev?.Kind || '') === AI_EVENT_KIND_AUDIT_POC
}

// ── 里程碑埋点（Kind 承载，前缀 "ms."，2026-09-17）──────────────────────────
//
// 用途：「工作流日志」思维导图**直接由埋点构建**，不再正则解析中文自由文本。
//
// 背景（用户诉求）："相当于是在关键的地方加上埋点，然后通过埋点自动构建这个思维图"。
// 此前导图由 workflowMindmap.ts 解析事件文案（"自动验证 3/8：… → 已确认（POC 验证成功…）"）
// 来猜流程，两个后果：① 文案一改解析就失效；② 一条发现下还挂出"构建 POC N 个 → 每条 POC 明细"
// 等中间节点，导图爆炸，而用户只要关键节点。
//
// 埋点约定（Go 侧 AiAgent 发出，控制器原样转发）：
//   - Kind    = 里程碑名（下列常量，**统一 ms. 前缀**——GUI 靠前缀判定，见 isMilestone）；
//   - Args    = 载荷 JSON（机器可读字段集合，用 msPayload 解析，解析失败降级、绝不抛错）；
//   - Ref     = 关联身份（发现级 Id，如 f-0001）→ 工具调用/POC 结果按它归到漏洞分支下；
//   - Content = 给人看的一句话（会话过程页签照旧展示）。
//
// 镜像约束（三端逐字一致）：
//   AiAgent  `confType/AiType.go` 的 AiMs* 常量
//   控制器   `config/AiAgent.go` 的同名常量
//   GUI      本组常量（tests/aiEventMilestoneWiring.test.ts 盯住三者）
export const AI_MS_PREFIX = 'ms.' // 与 Go 侧 AiMsPrefix 一致
export const AI_MS_SESSION = 'ms.session'             // 会话开始（载荷 target/stage/model）
export const AI_MS_AUDIT_SCAN = 'ms.audit_scan'       // 代码审计粗筛完成（载荷 candidates/total）
export const AI_MS_AUDIT_DEDUP = 'ms.audit_dedup'     // 审计发现去重完成（载荷 total/deduped）
export const AI_MS_VERIFY_START = 'ms.verify_start'   // 开始逐条构建 POC（载荷 total/target）
export const AI_MS_FINDING_DONE = 'ms.finding_done'   // 单条发现结论（Ref；载荷 index/total/rule/loc/status/pocVerified）
export const AI_MS_VERIFY_DONE = 'ms.verify_done'     // 自动验证汇总（载荷 confirmed/falsePos/unfinished/pocOk）

/**
 * 是否里程碑事件。
 *
 * **按前缀判定**而不是逐个枚举相等：Go 侧新增里程碑时 GUI 不会"静默漏识别"
 *（漏识别的表现是导图缺分支，且不报错——与 Kind 字段被漏映射是同一类坑）。
 */
export function isMilestone(ev: KindEventLike | null | undefined): boolean {
  return String(ev?.Kind || '').startsWith(AI_MS_PREFIX)
}

/** 里程碑名（非里程碑返回空串） */
export function milestoneOf(ev: KindEventLike | null | undefined): string {
  const k = String(ev?.Kind || '')
  return k.startsWith(AI_MS_PREFIX) ? k : ''
}

/** 带载荷的事件（里程碑载荷放在 Args 里，与工具参数共用同一字段） */
export interface MilestoneEventLike extends KindEventLike {
  Args?: string
  Ref?: string
  Content?: string
  Type?: string
}

/**
 * 解析里程碑载荷（Args 里的 JSON）。
 *
 * 容错约定与 Go 侧一致：**解析失败返回空对象**，调用方据此回退到 Content 文本，
 * 绝不抛错、绝不让整棵导图因一条脏事件而空掉。
 */
export function msPayload(ev: MilestoneEventLike | null | undefined): Record<string, any> {
  const raw = String(ev?.Args || '').trim()
  if (!raw.startsWith('{')) return {}
  try {
    const o = JSON.parse(raw)
    return o && typeof o === 'object' && !Array.isArray(o) ? o : {}
  } catch {
    return {}
  }
}
