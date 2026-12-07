/**
 * aiReasoningHint.ts —— 「思考内容已隐藏」静默提示文案（2026-09-17 新增）
 *
 * 由来（用户实测反馈）："我把思考过程关闭以后，整个会话过程里面就再也没有新的会话气泡显示了，
 * 一直停留在「思考过程显示已关闭」那里"。
 *
 * 核查结论（对照 `aiAgent/Session.go` 的 `streamReasoningCB`）：关闭该开关后 AiAgent **仍然**
 * 在推理、也**仍然**推工具调用/观察结果，只是不再推 `thought_delta` 增量。而推理模型的
 * `reply.Content` 常为空（内容都在 reasoning 字段里），所以"纯思考阶段"确实**一个可见气泡都没有**——
 * 界面看起来卡死，实际是"没东西可显示"。
 *
 * 这是开关的必然结果（不是流断），但界面必须**说清**这件事，否则用户无从区分
 * "AI 在思考"与"界面/链路坏了"。故用这条纯函数产出提示文案：短时间静默=中性说明，
 * 长时间静默=转警告并给出可操作建议（阈值与事件流的打字机停顿看门狗同口径）。
 *
 * 纯函数（无 vue / 无 DOM）：可直接被 `node --experimental-strip-types` 单测。
 */

/** 长时间静默阈值（与 AiAgentPanel 的打字机停顿看门狗 LIVE_STALL_MS 同口径） */
export const REASONING_SILENT_WARN_SEC = 90

export interface ReasoningSilentHint {
  /** 提示文案（直接渲染） */
  text: string
  /** 视觉级别：info=中性说明，warn=长时间静默（需要用户注意） */
  level: 'info' | 'warn'
}

/** 秒数 → "1 分 5 秒" / "12 秒" */
export function fmtSilentDuration(seconds: number): string {
  const s = Math.max(0, Math.floor(Number(seconds) || 0))
  if (s < 60) return `${s} 秒`
  const m = Math.floor(s / 60)
  const rest = s % 60
  return rest ? `${m} 分 ${rest} 秒` : `${m} 分`
}

/**
 * 生成"思考内容已隐藏"提示。
 *
 * @param seconds 距最后一条事件（或切换到隐藏显示）的秒数
 */
export function reasoningSilentHint(seconds: number): ReasoningSilentHint {
  const isLong = (Number(seconds) || 0) >= REASONING_SILENT_WARN_SEC
  const dur = fmtSilentDuration(seconds)
  if (!isLong) {
    return { text: `思考内容已隐藏：模型推理中（已静默 ${dur}）`, level: 'info' }
  }
  return {
    text: `思考内容已隐藏：已静默 ${dur}——模型响应较慢，或流式推送已停；点上方图标可恢复显示思考过程`,
    level: 'warn',
  }
}
