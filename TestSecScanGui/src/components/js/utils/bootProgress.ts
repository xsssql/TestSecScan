/**
 * src/components/js/utils/bootProgress.ts —— 启动画面进度计算（2026-10-04 新增）
 *
 * BootSplash.vue 的进度数据源是三端守护的真实状态（components:status 广播），
 * 这里的职责是"状态 → 进度百分比 + 阶段"的纯映射，抽出来便于单测钉死语义。
 *
 * 阶段与百分比（刻度留白：0 界面挂载 → 10 释放完成 → 40 控制器 → 60 扫描节点
 * → 78 AiAgent → 90 全部就绪/超时 → 100 完成）：
 *   - 释放进度在释放完成前没有细粒度事件，按 0→10 用时间推进；
 *   - 控制器 external（已有实例接管）视同就绪；
 *   - failed 也是"终态"：继续走完进度，用 FailHint 提示去设置页看详情；
 *   - 分布式模式：不拉起三端，直接 90。
 *   - 调试模式（启动参数 --debug / --no-components，2026-10-08）：三端根本没被拉起，
 *     此时**不能**按"未就绪"一路等到 12s 超时——由 BootSplash 读 skipComponents 直接落
 *     Debug 阶段并快速收尾（本文件不参与，避免把"用户显式要求不跑三端"算成进度异常）。
 */

/** 组件守护状态（与 eleMain/components/supervisor.ts 的 ComponentState 对齐的子集） */
export type ComponentRunState =
  | 'idle' | 'starting' | 'running' | 'backoff' | 'external' | 'failed' | 'stopped'

/** components:status 快照中单个组件的状态 */
export interface BootComponentStatus {
  name: string
  state: ComponentRunState
}

/** 启动阶段（语言包键 Boot.Stage* 由渲染层翻译） */
export type BootStage =
  | 'Window' | 'Release' | 'Controller' | 'Nodes' | 'Connect' | 'Ready' | 'Distributed' | 'FailHint'
  // 调试模式（2026-10-08，启动参数 --debug / --no-components）：
  // 三端根本没被拉起，不能按"未就绪"等到 12s 超时——由 BootSplash 直接落到本阶段并快速收尾
  | 'Debug'

export interface BootProgress {
  /** 0-100 整数百分比 */
  percent: number
  /** 当前阶段（Boot.Stage<Stage> 语言键尾段） */
  stage: BootStage
  /** 全部组件进入终态（running/external/failed）或超时，可以淡出进主界面 */
  done: boolean
}

/** 组件是否到达"终态"（无论成败，守护不会再往前走，启动画面可以继续） */
export function isSettledState(s: ComponentRunState | undefined): boolean {
  return s === 'running' || s === 'external' || s === 'failed'
}

/** 单组件 → 进度与阶段 */
function stageOf(name: string): { percent: number; stage: BootStage } | null {
  switch (name) {
    case 'controller': return { percent: 40, stage: 'Controller' }
    case 'scanner': return { percent: 60, stage: 'Nodes' }
    case 'aiagent': return { percent: 78, stage: 'Nodes' }
    default: return null
  }
}

/**
 * 由三端状态快照计算启动进度。
 * @param statuses 组件状态数组（可能为空 = 尚未收到任何广播）
 * @param runMode 运行模式（distributed 时跳过三端阶段）
 * @param releaseDone 释放阶段是否已完成（initComponents 释放结果就绪）
 */
export function computeBootProgress(
  statuses: BootComponentStatus[],
  runMode: string | undefined,
  releaseDone: boolean,
): BootProgress {
  if (runMode === 'distributed') {
    return { percent: 90, stage: 'Distributed', done: false }
  }

  // 释放未完成：0→10 缓慢推进（有真实事件时会跳到后续阶段）
  if (!releaseDone) {
    return { percent: 4, stage: 'Release', done: false }
  }

  const byName = new Map(statuses.map((s) => [s.name, s.state]))
  let percent = 10
  let stage: BootStage = 'Controller'
  let settled = 0

  for (const name of ['controller', 'scanner', 'aiagent']) {
    const st = byName.get(name)
    if (isSettledState(st)) {
      settled += 1
      const hit = stageOf(name)
      if (hit) {
        percent = hit.percent
        stage = hit.stage
      }
    } else {
      // 遇到第一个未就绪的组件：进度停在它之前，并报告它的阶段
      const next = stageOf(name)
      return {
        percent: Math.max(percent, 12),
        stage: next ? next.stage : 'Nodes',
        done: false,
      }
    }
  }

  if (settled === 3) {
    const anyFailed = statuses.some((s) => s.state === 'failed')
    return { percent: 90, stage: anyFailed ? 'FailHint' : 'Ready', done: false }
  }
  return { percent, stage, done: false }
}

/** 启动画面淡出前的最终一步（调用方在 done 或超时后用它收尾） */
export function finishBootProgress(): BootProgress {
  return { percent: 100, stage: 'Ready', done: true }
}
