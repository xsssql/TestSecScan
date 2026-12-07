/**
 * helpers/sharedVectors.ts —— 读取工作区 `shared/` 下的跨端共享测试向量
 *
 * 为什么用 fs 读而不是 `import ... with { type: 'json' }`：
 * `node --experimental-strip-types` 下 JSON 导入需要 import attribute，写法在 Node 各版本间不稳定；
 * 直接 fs 读 + JSON.parse 在测试进程里最省事，也不影响产品构建。
 *
 * 为什么向上找 `go.work` 而不是写死 `../../`：一旦测试文件挪位置，相对路径就会静默指错，
 * 而静默失败（读到空数组 → 断言全过）比报错更危险。
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

/** 从起始目录向上查找含 go.work 的工作区根目录 */
export function findRepoRoot(start?: string): string {
  let dir = start || path.dirname(fileURLToPath(import.meta.url))
  for (let i = 0; i < 10; i++) {
    if (fs.existsSync(path.join(dir, 'go.work'))) return dir
    const parent = path.dirname(dir)
    if (parent === dir) break
    dir = parent
  }
  throw new Error(`未找到工作区根目录（自 ${start || 'helpers'} 向上查找 go.work 失败）`)
}

/** 读取并解析 shared/ 下的 JSON 向量文件 */
export function loadSharedVectors<T = any>(name: string): T {
  const p = path.join(findRepoRoot(), 'shared', name)
  return JSON.parse(fs.readFileSync(p, 'utf-8')) as T
}
