/**
 * 漏洞级 AI 验证结论标签（`AiVerifyTag`）归一化 —— 2026-09-16
 *
 * 由来（用户实测反馈）：扫描结果 → 漏洞详情 → AI验证详情，很多**确实存在**的漏洞被标成红色
 * 「AI验证失败」。查下来是标签的**语义被偷换**：该标签本应表达"这个漏洞的 AI 验证结论"，
 * 但 GUI 在漏洞没有自身结论时会退回用**AI 会话的状态**（`Status=failed`）兜底，
 * 于是"会话整体失败/被停止"被渲染成"这个漏洞验证失败"。
 *
 * 控制器侧的落库值是**语言无关短代码**：
 *   ai-confirmed = AI 实测确认漏洞真实可利用
 *   ai-false     = AI 验证判定为误报
 *   ai-failed    = AI 验证过程未完成（超时/熔断/被停止/出错，**不代表漏洞真伪**）
 * 但历史上（2026-09-11 多语言化之前）落库的是中文文案，故此处同时兼容中文别名。
 *
 * 本模块是**唯一**的归一化入口：树面板与详情面板都必须走它，避免两处各写一套表、
 * 出现"树上显示 AI验证成功、详情里显示 ai-confirmed"这类不一致（详情面板此前就是这样）。
 */

export type AiVerifyTagCode = 'ai-confirmed' | 'ai-false' | 'ai-failed'

/** 规范短代码全集（顺序即优先级，用于取"两处来源中更具体的一个"时无需额外排序） */
export const AI_VERIFY_TAG_CODES: AiVerifyTagCode[] = ['ai-confirmed', 'ai-false', 'ai-failed']

/** 历史中文值（含 2026-09-16 文案精化后的新值）→ 规范短代码 */
const AI_VERIFY_ALIAS: Record<string, AiVerifyTagCode> = {
  // 2026-09-11 之前落库的中文文案
  'AI验证成功': 'ai-confirmed',
  'AI验证误报': 'ai-false',
  'AI验证失败': 'ai-failed',
  // 2026-09-16 文案精化后的写法（"成功"改为更准确的"实测POC成功"；"失败"改为"未完成"）
  'AI实测POC成功': 'ai-confirmed',
  'AI验证未完成': 'ai-failed',
}

/** 短代码 → GUI 样式类（详情面板 aiv-tag 与 tab 圆点共用） */
export const AI_VERIFY_TAG_CLASS: Record<AiVerifyTagCode, string> = {
  'ai-confirmed': 'is-ok',
  'ai-false': 'is-false',
  'ai-failed': 'is-fail',
}

/** 短代码 → i18n 文案词条（WebScanResult 段） */
export const AI_VERIFY_TAG_I18N_KEY: Record<AiVerifyTagCode, string> = {
  'ai-confirmed': 'WebScanResult.SrcTagAiConfirmed',
  'ai-false': 'WebScanResult.SrcTagAiFalse',
  'ai-failed': 'WebScanResult.SrcTagAiFailed',
}

/** 短代码 → i18n 提示词条（鼠标悬停解释语义，尤其要说明 ai-failed **不代表漏洞真伪**） */
export const AI_VERIFY_TAG_TIP_KEY: Record<AiVerifyTagCode, string> = {
  'ai-confirmed': 'WebScanResult.SrcTagAiConfirmedTip',
  'ai-false': 'WebScanResult.SrcTagAiFalseTip',
  'ai-failed': 'WebScanResult.SrcTagAiFailedTip',
}

/** 无漏洞级结论时的 i18n 词条（灰色标签；提示里点明"会话状态不代表该漏洞真伪"） */
export const AI_VERIFY_TAG_NONE_TEXT_KEY = 'WebScanResult.AiVerifyTagNone'
export const AI_VERIFY_TAG_NONE_TIP_KEY = 'WebScanResult.AiVerifyTagNoneTip'

/** 归一化：短代码 / 中文别名 → 规范短代码；无法识别（含未验证的空值）返回空串 */
export function normAiVerifyTag(raw?: string | null): AiVerifyTagCode | '' {
  const v = String(raw ?? '').trim()
  if (!v) return ''
  if ((AI_VERIFY_TAG_CODES as string[]).includes(v)) return v as AiVerifyTagCode
  return AI_VERIFY_ALIAS[v] || ''
}

/**
 * 从多个来源中取结论：按参数顺序**从左到右取第一个可识别的**。
 *
 * 调用约定：URL 级实例（用户真正点选的那条）优先，其次漏洞名级聚合节点。
 * 两者都取不到 → 返回空串（GUI 显示「未单独验证」），**绝不回退到 AI 会话状态**。
 */
export function pickAiVerifyTag(...raw: (string | null | undefined)[]): AiVerifyTagCode | '' {
  for (const r of raw) {
    const code = normAiVerifyTag(r)
    if (code) return code
  }
  return ''
}
