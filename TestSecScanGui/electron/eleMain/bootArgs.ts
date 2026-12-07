/**
 * eleMain/bootArgs.ts —— GUI 启动参数与运行态判定（2026-10-08 新增；2026-10-09 补"开发态"判定）
 *
 * 需求（用户）：
 *   ① GUI 要有一个**调试模式**：启动时带一个参数就不再执行控制器 / 扫描节点 / AiAgent
 *      —— 调界面时不必先把三端跑起来；
 *   ② **开发态**（`pnpm run dev`）天然就是"只调界面"：三端二进制根本不在
 *      `TestSecScanGui/{Controller,ScanNode,AiAgent}` 下，每次启动画面一片
 *      "可执行文件缺失"，把真正的界面问题淹掉 ⇒ 开发态**默认也不拉起三端**，
 *      不必每次都记得加参数。
 *
 * 调试模式支持的写法（等价，都只是设 `debug=true`；用户不必记准是哪一个）：
 *   --debug            主推（与需求措辞一致）
 *   -d                 简写
 *   --no-components    "别启动组件"，语义最直白
 *   --skip-components / --skip-nodes / --tss-debug   兼容别名
 *
 * 开发态判据（任一成立即开发态；两条都是"运行环境事实"，不是配置）：
 *   · `VITE_DEV_SERVER_URL` 非空 —— vite-plugin-electron 在 dev 下拉起 Electron 时注入
 *     （main.ts 本来就用它决定加载 dev server 还是 `dist/index.html`）；
 *   · `app.isPackaged === false` —— 未打包（`pnpm dev` / `electron .` 均是）。
 *
 * **开发态的"逃生门"**（必须有，否则会静默坏掉一条既有开发流程）：
 *   开发态下要真跑三端时，显式给 `--components`（或 `--with-components`），
 *   或者设 `TSS_COMPONENTS_DIR=<一次实包产物的 components 目录>`
 *   （= components/index.ts 里既有的"开发态指向实包产物"口径）。
 *   两者都表示"我知道自己在干什么，照常拉起"。没有逃生门的话，
 *   "开发态 + TSS_COMPONENTS_DIR"这条链路会**不报错、只是三端不再被拉起**。
 *
 * 优先级：`--debug` 永远赢（用户显式说了"这次不跑"）。
 *
 * 为什么不把 `--debug` 当成 Node/Chromium 的调试开关：Electron 主进程的 `process.argv`
 * 原样保留未知开关，本模块只**读**不消费，不会与 `--inspect` 之类冲突。
 * 也就是说：带 `--debug` 不会自动打开 DevTools（那由 app.isPackaged 决定），
 * 本参数**只做一件事** —— 跳过拉起三端。
 *
 * 本文件**不得 import electron**（单测在纯 Node 下跑，与 supervisor.ts / release.ts /
 * runMode.ts 同约定）：运行态事实由调用方（main.ts）以普通对象传入。
 */

/** 调试模式别名（全部小写比较，用户写大写也能识别） */
const DEBUG_FLAGS: ReadonlySet<string> = new Set([
  '--debug',
  '-d',
  '--no-components',
  '--skip-components',
  '--skip-nodes',
  '--tss-debug',
])

/** 开发态下仍要拉起三端的显式开关（"逃生门"，见文件头） */
const FORCE_FLAGS: ReadonlySet<string> = new Set(['--components', '--with-components'])

/** 运行态事实（由 main.ts 传入；本模块不 import electron） */
export interface BootEnv {
  /** `app.isPackaged`；undefined = 未知，按"已打包"处理（保守：绝不因探测不到就少做事） */
  isPackaged?: boolean
  /** `VITE_DEV_SERVER_URL`（vite-plugin-electron 在 dev 下注入；空=非 dev） */
  devServerUrl?: string
  /** `TSS_COMPONENTS_DIR`（显式指向一次实包产物 ⇒ 开发者要真跑三端） */
  componentsDir?: string
}

export interface BootFlags {
  /** 调试模式：启动参数显式要求不拉起三端 */
  debug: boolean
  /** 开发态（vite dev / 未打包） */
  dev: boolean
  /** 开发态被显式要求照常拉起（--components / TSS_COMPONENTS_DIR） */
  forceComponents: boolean
  /** 最终口径：本次启动是否跳过拉起三端（只释放文件、不 spawn 进程） */
  skipComponents: boolean
}

/** argv 里是否含集合内的开关（大小写/前后空格容错；非数组/含 null 不抛） */
function hasFlag(args: readonly unknown[], set: ReadonlySet<string>): boolean {
  return args.some((a) => set.has(String(a ?? '').trim().toLowerCase()))
}

/** 是否开发态（运行环境事实；两条判据任一成立） */
export function isDevRuntime(env?: BootEnv): boolean {
  if (String(env?.devServerUrl ?? '').trim()) return true
  return env?.isPackaged === false
}

/**
 * 解析启动参数 + 运行态。
 *
 * 只做"本次要不要拉起三端"这一件事——刻意保持极小面：
 * 每多一个开关，排障时就要多问一句"用户是不是带了别的参数"。
 */
export function parseBootFlags(argv: readonly string[], env?: BootEnv): BootFlags {
  const args = Array.isArray(argv) ? argv : []
  const debug = hasFlag(args, DEBUG_FLAGS)
  const dev = isDevRuntime(env)
  const forceComponents = hasFlag(args, FORCE_FLAGS) || !!String(env?.componentsDir ?? '').trim()
  // --debug 永远赢：用户显式说"这次不跑"，就不再理会开发态逃生门
  const skipComponents = debug || (dev && !forceComponents)
  return { debug, dev, forceComponents, skipComponents }
}

/** 调试模式的中文说明（写进 GUI 日志用；语言包不覆盖主进程早期日志） */
export const DEBUG_MODE_HINT =
  '调试模式已启用：本次启动不会拉起控制器/扫描节点/AiAgent'

/** 开发态的中文说明（同上；逃生门写进提示语，排障时一眼知道怎么恢复） */
export const DEV_MODE_HINT =
  '开发模式已启用（vite dev / 未打包）：本次启动不会拉起控制器/扫描节点/AiAgent；' +
  '需要真实三端请带 --components 或设置 TSS_COMPONENTS_DIR'
