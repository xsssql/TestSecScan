/**
 * esmTsResolveHook.mjs —— 测试专用：让 Node ESM 能加载 GUI/主进程的真实源码。
 *
 * 解决两件 Node 原生解析器做不到、而 vite 能做的事：
 *   1. **无扩展名相对导入**（`import ... from './guiLog'`）—— 主进程源码的写法，
 *      生产侧由 rollup 内联打包，无扩展名没问题；Node 要求写全扩展名；
 *   2. **路径别名 `@/`**（`@/components/js/utils/eventBus`）—— vite 的 alias 配置，
 *      渲染进程源码大量使用；Node 会把它当成 npm 包名去找。
 *
 * 只影响测试进程，不参与产品构建。
 *
 * 注：试过再加一条"把 `.css` 桩成空模块"，以便在测试里**真正 import** 渲染进程模块
 * （useHttpEditor.ts）来复现白屏；但 CodeMirror 在**模块求值期**就访问 `document`
 * （lib/codemirror.js 的 `document.createRange`），而本仓库没有 jsdom/happy-dom，
 * 手工 DOM 桩太脆 ⇒ 放弃该路线。漏 import 这类事故改由 importIntegrity.test.ts
 * 的 A/B 两条**静态**断言守住。
 */
import { existsSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

/** 别名根：hook 位于 <repo>/tests/ 下，`@/` 指向 <repo>/src/ */
const ALIAS_ROOT = new URL('../src/', import.meta.url)

/** 依次尝试原样 / 补 .ts / 补 /index.ts，返回存在的那个绝对路径（都不存在返回 null） */
function firstExisting(candidates) {
  for (const c of candidates) {
    try {
      if (existsSync(fileURLToPath(c))) return c
    } catch { /* 忽略非法 URL */ }
  }
  return null
}

export async function resolve(specifier, context, next) {
  // ① 别名 @/ → src/
  if (specifier.startsWith('@/')) {
    const hit = firstExisting([
      new URL(specifier.slice(2), ALIAS_ROOT),
      new URL(specifier.slice(2) + '.ts', ALIAS_ROOT),
      new URL(specifier.slice(2) + '/index.ts', ALIAS_ROOT),
    ])
    if (hit) return next(hit.href, context)
  }

  // ② 无扩展名的相对导入 → 补 .ts
  if (specifier.startsWith('.') && !/\.[a-zA-Z]+$/.test(specifier) && context.parentURL) {
    const hit = firstExisting([
      new URL(specifier + '.ts', context.parentURL),
      new URL(specifier + '/index.ts', context.parentURL),
    ])
    if (hit) return next(hit.href, context)
  }

  // ③ 显式写了 `.ts` 的相对导入也必须落到同一文件（2026-11-25 修）
  //    Node 原生 ESM 不支持 `.ts` 扩展名解析：`import x from '../encodingOperations.ts'`
  //    会直接抛 ERR_MODULE_NOT_FOUND，而调用方（packetCodecMenu 的 transformCodecText）
  //    把它包在 try/catch 里 ⇒ 表现为"位运算默默返回空串"这种极难定位的假失败。
  //    统一改成不带扩展名的 URL 交给 Node + ② 的补全分支处理。
  if (specifier.startsWith('.') && /\.ts$/.test(specifier) && context.parentURL) {
    return resolve(specifier.replace(/\.ts$/, ''), context, next)
  }

  return next(specifier, context)
}
