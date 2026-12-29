/**
 * aiEventOrigin —— 会话过程事件的「来源侧」判定（2026-09-17）
 *
 * 用户诉求（原话要点）："现在这个会话过程里面完全看不到哪些是系统发送的，哪些内容是 AI 回复或 AI 操作的，
 * 应该像聊天框那种：左侧显示的是 AI 回复或 AI 操作的过程，靠右显示的是系统自动发送的或人工干预发送的
 * 信息并打上对应的标签"。
 *
 * 所以需要给每条事件判一个「来源侧」：
 *   - ai     ：AI 自己在 ReAct 循环里的思考/操作/观察（左侧，与助手的回复同侧）
 *   - system ：系统自动发出/自动发起的信息（右侧；如沙盒拦截、重试、里程碑、审计自动构建 POC）
 *   - human  ：人工干预（右侧；用户在输入框里发的引导语）
 *
 * 判定顺序很重要（后者优先级更高，越"非 AI 自主"越靠右）：
 *   人工干预 > 系统自动动作（Kind=audit_poc）> 系统信息类事件（info/warn/error/confirm_request）
 *   > 里程碑埋点（Kind=ms.*）> 默认 AI
 *
 * 抽成纯函数是为了能单测（本仓库既有约定：判定逻辑收在纯函数里 + tests/*.test.ts 覆盖），
 * 界面只消费结果，不重复写 if/else。
 */

export type AiEventSide = 'ai' | 'system' | 'human'

export interface AiEventOrigin {
  /** 归属侧：决定左右对齐 */
  side: AiEventSide
  /** 标签文案（画在事件头部的来源徽标上） */
  label: string
  /** 简短说明（title 悬浮提示，讲清"为什么算这一侧"） */
  hint: string
}

/** AI 自主产生的过程事件 → 左侧 */
const AI_TYPES: Record<string, string> = {
  thought: 'AI 思考',
  thought_delta: 'AI 思考',
  action: 'AI 操作',
  observation: 'AI 观察',
  screenshot: 'AI 截图',
}

/** 系统自动发送的信息类事件 → 右侧 */
const SYSTEM_TYPES: Record<string, string> = {
  info: '系统',
  warn: '系统 · 警告',
  error: '系统 · 错误',
  confirm_request: '系统 · 待人工确认',
}

const DEFAULT_ORIGIN: AiEventOrigin = {
  side: 'ai',
  label: 'AI',
  hint: 'AI 在会话循环中产生的内容（默认归类）',
}

/**
 * eventOrigin 判定一条事件属于哪一侧、显示什么来源标签
 * @param ev 事件对象（至少含 Type / Kind；多余字段忽略）
 */
export function eventOrigin(ev: { Type?: string; Kind?: string } | null | undefined): AiEventOrigin {
  const type = String(ev?.Type || '').trim()
  const kind = String(ev?.Kind || '').trim()

  // ① 人工干预（用户在输入框发送的引导语）：AI 受理时回发 user_hint
  if (type === 'user_hint') {
    return { side: 'human', label: '人工干预', hint: '你在会话中主动发送的引导/干预内容' }
  }

  // ② 系统自动发起的动作（审计自动构建 POC）：动作由 AI 执行，但**不是模型自己选的工具**
  if (kind === 'audit_poc') {
    return { side: 'system', label: '系统 · 审计自动POC', hint: '系统按审计流程自动发起的 POC 构建（非模型自主选择）' }
  }

  // ②b 提示词事件（2026-12-20）：控制器入队/下发时生成的 system/user 提示词，供历史回看
  if (type === 'prompt') {
    return { side: 'system', label: '系统 · 提示词', hint: '程序为本次任务生成并下发给 AI 的提示词（system/user）' }
  }

  // ③ 系统信息类事件（沙盒/权限拦截、LLM 重试、审计同步提示、错误等）
  if (SYSTEM_TYPES[type]) {
    return { side: 'system', label: SYSTEM_TYPES[type], hint: '系统自动产生的信息（非 AI 回复）' }
  }

  // ④ 里程碑埋点（Kind 前缀 "ms."，供工作流导图；也会以 info 事件出现在流里）
  if (kind.startsWith('ms.')) {
    return { side: 'system', label: '系统 · 里程碑', hint: '系统埋点：关键阶段标记' }
  }

  // ⑤ AI 自主过程
  if (AI_TYPES[type]) {
    return { side: 'ai', label: AI_TYPES[type], hint: 'AI 在 ReAct 循环中产生的内容' }
  }

  return DEFAULT_ORIGIN
}

/** 事件在会话流里的左右侧（供模板/CSS 直接用） */
export function eventSide(ev: { Type?: string; Kind?: string } | null | undefined): AiEventSide {
  return eventOrigin(ev).side
}
