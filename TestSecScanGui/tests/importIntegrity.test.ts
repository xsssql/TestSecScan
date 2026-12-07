/**
 * 导入完整性护栏（2026-10-10，3.570）
 *
 * ── 为什么必须有这条护栏（真实事故）─────────────────────────────────────────
 * 3.567 给所有报文框加右键编辑菜单时，`useHttpEditor.ts` 里写了
 *   `setEditAlert(...)`，却在 import 里漏了它。结果：
 *     · `vite build` **成功**（0 error，2489 模块）
 *     · 单测**全绿**（没有一条测试 import 这个模块）
 *     · 但打开 GUI 直接**白屏**：
 *       `useHttpEditor.ts:30 Uncaught ReferenceError: setEditAlert is not defined`
 *   根因：构建链是 **esbuild 剥类型、不做类型检查**（tsconfig `strict:false`、
 *   `package.json` 里**没有 typecheck 脚本** ⇒ `tsc` 从不运行，且 `tsc` 本来也不解析 `.vue`）。
 *   于是"漏 import 一个值"这种低级错误：编译器不报、打包器不报、测试不报，
 *   只在**用户点开应用时**爆 —— 模块求值失败 ⇒ 整棵依赖树不渲染 ⇒ 白屏。
 *
 *   ★ 必须分清两半（本次事故只有后半致命）：
 *     · 凭空 import 一个**不存在的类型** → esbuild 把它擦掉 → 运行期无害（类型静默变 any）；
 *     · 漏 import 一个**值** → 编译产物里就是裸标识符 → 运行期 `ReferenceError`。
 *   ⇒ 本文件用**源码级 mini-linker** 把两半都钉在提交前。
 *
 * ── 两条断言 ────────────────────────────────────────────────────────────────
 *   A. **导入名必须在目标模块中真实导出**（覆盖"凭空 import"那一半）。
 *   B. **不得裸调用"仓库某个 .ts 导出过的名字"**（覆盖"漏 import 值"那一半）。
 *      只看**调用位置** `NAME(`：这是漏 import 一个函数的唯一形态，且天然排除字符串里的
 *      同名文本（`'GetSetConfig'`、`'@/i18n'` 后面都不是括号）——不必去解析字符串/正则字面量，
 *      那需要一个真正的 JS 词法器（正则字面量里的 `"` 会把简易状态机带偏，实测踩过）。
 *      类型位置（`BruteKeywordItem` 这类）本规则**不覆盖**，由 `tsc` 负责（见下方"已知盲区"）。
 *
 * ── 已知盲区（刻意不覆盖，别再为此加脆弱的启发式）──────────────────────────
 *   · 类型位置的裸标识符（tsc 能查，前提是有人跑 tsc）；
 *   · 字符串/正则里"看起来像调用"的文本（误报风险 > 收益）；
 *   · `src/components1/`（无人引用的历史副本，已排除扫描）。
 *   试过"把 `.css` 桩成空模块 + 在测试里真 import `useHttpEditor.ts`"来**求值**复现白屏，
 *   但 CodeMirror 在模块求值期就访问 `document`，而仓库没有 jsdom/happy-dom ⇒ 放弃（详见
 *   `esmTsResolveHook.mjs` 的注释）。
 *
 * ── 与既有护栏的分工 ────────────────────────────────────────────────────────
 *   本文件只管"名字有没有对上"；命令语义 / 菜单接线由 `editorCtxMenu.test.ts` 管。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/importIntegrity.test.ts
 */
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync, existsSync } from 'node:fs'
import { join, dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = fileURLToPath(new URL('..', import.meta.url)) // …/TestSecScanGui/
const ROOTS = [join(ROOT, 'src'), join(ROOT, 'electron')]

// ───────────────────────────── 基础工具 ─────────────────────────────

/** 收集 src/ 与 electron/ 下的 .ts / .vue（排除 .d.ts 与 .bak） */
function walk(dir: string, out: string[] = []): string[] {
  if (!existsSync(dir)) return out
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) {
      if (name === 'node_modules' || name.startsWith('.')) continue
      // `src/components1/` 是**无人引用的历史副本**（全仓仅有其自身内部互相引用）。
      // 它不在构建图里，纳入扫描只会产生噪音 ⇒ 排除；清理与否是另一件事。
      if (name === 'components1') continue
      walk(p, out)
    } else if (/\.(ts|vue)$/.test(name) && !name.endsWith('.d.ts') && !name.endsWith('.bak')) {
      out.push(p)
    }
  }
  return out
}

/**
 * 去注释（状态机，识别字符串/模板串）。
 * ★ 本工作区已三次踩过"断言被注释命中"⇒ 凡源码断言必须先剥注释。
 * 长度保持不变（注释位补空格），便于把行号带进报错信息。
 */
function stripComments(src: string): string {
  let out = ''
  let state: 'code' | 'line' | 'block' | 'sq' | 'dq' | 'tpl' = 'code'
  for (let i = 0; i < src.length; i++) {
    const c = src[i]
    const d = src[i + 1]
    if (state === 'code') {
      if (c === '/' && d === '/') { state = 'line'; out += '  '; i++; continue }
      if (c === '/' && d === '*') { state = 'block'; out += '  '; i++; continue }
      if (c === "'") state = 'sq'
      else if (c === '"') state = 'dq'
      else if (c === '`') state = 'tpl'
      out += c
      continue
    }
    if (state === 'line') { out += c === '\n' ? c : ' '; if (c === '\n') state = 'code'; continue }
    if (state === 'block') {
      if (c === '*' && d === '/') { state = 'code'; out += '  '; i++; continue }
      out += c === '\n' ? c : ' '
      continue
    }
    // 字符串 / 模板串
    if (c === '\\') { out += c + (d === undefined ? '' : d); i++; continue }
    if ((state === 'sq' && c === "'") || (state === 'dq' && c === '"') || (state === 'tpl' && c === '`')) state = 'code'
    out += c
  }
  return out
}

/** 只取 <script> 段（.vue）；.ts 原样返回 */
function scriptPart(file: string, src: string): string {
  if (!file.endsWith('.vue')) return src
  return [...src.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].map((m) => m[1]).join('\n')
}

/**
 * 读一个源文件的"代码部分"：**先切 `<script>` 再剥注释**。
 * ★ 顺序不能反：`.vue` 的 `<template>` 里出现落单的 `'`（属性或文案）会让去注释状态机
 *   提前进入"字符串态"，于是 script 里的 `//` 注释不再被剥掉 ⇒ 注释里的标识符被当成
 *   裸引用（实测 `BrutePayloadTab.vue` 的注释里提到 i18n 就被误报过）。
 */
function readCode(file: string): string {
  return stripComments(scriptPart(file, readFileSync(file, 'utf8')))
}

interface ImportRec {
  spec: string
  /** 被导入模块里的**原名**（A 用它核对"目标是否真的导出"） */
  names: string[]
  /** 本文件里实际绑定的名字 = `X as Y` 取 **Y**（B 用它核对"是否已在作用域内"） */
  localNames: string[]
  hasDefault: boolean
  hasNamespace: boolean
}

/** 解析所有 import 语句（含 `import type`、多行、`as` 重命名） */
function parseImports(src: string): ImportRec[] {
  const out: ImportRec[] = []
  const re = /import\s+([\s\S]*?)\s+from\s+['"]([^'"]+)['"]/g
  let m: RegExpExecArray | null
  /** 返回 [原名…, 本地名…] */
  const parseNamed = (inner: string): { names: string[]; localNames: string[] } => {
    const names: string[] = []
    const localNames: string[] = []
    for (let part of inner.split(',')) {
      part = part.trim().replace(/^type\s+/, '')
      if (!part) continue
      const asIdx = part.indexOf(' as ')
      const src0 = (asIdx >= 0 ? part.slice(0, asIdx) : part).trim()
      const loc0 = (asIdx >= 0 ? part.slice(asIdx + 4) : part).trim()
      if (/^[A-Za-z_$][\w$]*$/.test(src0)) names.push(src0)
      if (/^[A-Za-z_$][\w$]*$/.test(loc0)) localNames.push(loc0)
    }
    return { names, localNames }
  }
  // ★ 先把**副作用导入**（`import 'x.css'`）抠掉。不抠的话，非贪婪匹配会从副作用导入的
  //   `import` 一路吃到**下一条**带 from 的导入 ⇒ 把它误判成 default 导入（实测误报过）。
  const cleaned = src.replace(/import\s*['"][^'"]*['"]/g, (s) => ' '.repeat(s.length))
  while ((m = re.exec(cleaned))) {
    let clause = m[1].trim()
    const spec = m[2]
    // 兜底：跨语句的脏匹配一律丢弃（子句里不应再出现 import / 引号）
    if (/\bimport\b|['"`]/.test(clause)) continue
    if (/^type\s/.test(clause)) clause = clause.replace(/^type\s+/, '')
    let hasDefault = false
    let hasNamespace = false
    let names: string[] = []
    let localNames: string[] = []
    if (clause.startsWith('{')) {
      ({ names, localNames } = parseNamed(clause.replace(/^\{/, '').replace(/\}$/, '')))
    } else if (clause.startsWith('*')) {
      hasNamespace = true
    } else {
      hasDefault = true
      const brace = clause.indexOf('{')
      if (brace >= 0) ({ names, localNames } = parseNamed(clause.slice(brace).replace(/^\{/, '').replace(/\}$/, '')))
    }
    out.push({ spec, names, localNames, hasDefault, hasNamespace })
  }
  return out
}

/** spec → 目标 .ts 绝对路径；不是可解析的仓库内 .ts 则返回 null（.vue / 包 / css 一律跳过） */
function resolveSpec(fromFile: string, spec: string): string | null {
  let base: string
  if (spec.startsWith('@/')) base = join(ROOT, 'src', spec.slice(2))
  else if (spec.startsWith('./') || spec.startsWith('../')) base = resolve(dirname(fromFile), spec)
  else return null
  for (const c of [base, base + '.ts', join(base, 'index.ts')]) {
    if (c.endsWith('.ts') && existsSync(c) && statSync(c).isFile()) return c
  }
  return null
}

/** 收集某模块导出的名字（递归跟随 `export * from`） */
function collectExports(file: string, seen = new Set<string>()): Set<string> {
  const names = new Set<string>()
  if (seen.has(file) || !existsSync(file)) return names
  seen.add(file)
  const src = readCode(file)
  let m: RegExpExecArray | null

  // ★ 必须容忍 `function*`（生成器导出，如 bruteRowView 的 csvChunks/jsonlChunks）——
  //   写成 `function\s+` 会把它们漏掉，从而"报好代码的错"。
  const declRe = /\bexport\s+(?:declare\s+)?(?:async\s+)?(?:function\s*\*?\s*|const\s+|let\s+|var\s+|class\s+|interface\s+|type\s+|enum\s+)([A-Za-z_$][\w$]*)/g
  while ((m = declRe.exec(src))) names.add(m[1])

  // export const { a, b } = …
  const destrRe = /\bexport\s+(?:const|let|var)\s*\{([^}]*)\}/g
  while ((m = destrRe.exec(src))) {
    for (let p of m[1].split(',')) {
      p = p.trim().replace(/^\.\.\./, '').split(':').pop()!.split('=')[0].trim()
      if (/^[A-Za-z_$][\w$]*$/.test(p)) names.add(p)
    }
  }

  const braceRe = /\bexport\s*(?:type\s*)?\{([^}]*)\}(?:\s*from\s*['"]([^'"]+)['"])?/g
  while ((m = braceRe.exec(src))) {
    for (let part of m[1].split(',')) {
      part = part.trim().replace(/^type\s+/, '')
      if (!part) continue
      const asIdx = part.indexOf(' as ')
      const outName = (asIdx >= 0 ? part.slice(asIdx + 4) : part).trim()
      if (/^[A-Za-z_$][\w$]*$/.test(outName)) names.add(outName)
    }
    if (m[2]) {
      const t = resolveSpec(file, m[2])
      if (t) for (const n of collectExports(t, seen)) names.add(n)
    }
  }

  if (/\bexport\s+default\b/.test(src)) names.add('default')

  const starRe = /\bexport\s*\*\s*from\s*['"]([^'"]+)['"]/g
  while ((m = starRe.exec(src))) {
    const t = resolveSpec(file, m[1])
    if (t) for (const n of collectExports(t, seen)) names.add(n)
  }
  return names
}

const ID_RE = /[A-Za-z_$][\w$]*/g
/** 调用位置的标识符：`NAME(` */
const ID_CALL = /\b([A-Za-z_$][\w$]*)\s*\(/g

/** 文件中"本地声明"的名字（保守多收 ⇒ 只可能漏报，不会误报） */
function localDecls(src: string): Set<string> {
  const out = new Set<string>()
  let m: RegExpExecArray | null
  const declRe = /\b(?:const|let|var|function\s*\*?|class|interface|type|enum)\s+([A-Za-z_$][\w$]*)/g
  while ((m = declRe.exec(src))) out.add(m[1])
  const objRe = /\b(?:const|let|var)\s*\{([^}]*)\}/g
  while ((m = objRe.exec(src))) {
    for (const p of m[1].split(',')) {
      const t = p.trim().replace(/^\.\.\./, '').split(':').pop()!.split('=')[0].trim()
      if (/^[A-Za-z_$][\w$]*$/.test(t)) out.add(t)
    }
  }
  const arrRe = /\b(?:const|let|var)\s*\[([^\]]*)\]/g
  while ((m = arrRe.exec(src))) {
    for (const p of m[1].split(',')) {
      const t = p.trim().split('=')[0].trim()
      if (/^[A-Za-z_$][\w$]*$/.test(t)) out.add(t)
    }
  }
  const fnRe = /\bfunction\s*\*?\s*([A-Za-z_$][\w$]*)?\s*\(([^)]*)\)/g
  while ((m = fnRe.exec(src))) {
    if (m[1]) out.add(m[1])
    for (const p of (m[2] || '').split(',')) {
      const t = p.trim().replace(/^\.\.\./, '').split(':')[0].split('=')[0].replace(/^\?/, '').trim()
      if (/^[A-Za-z_$][\w$]*$/.test(t)) out.add(t)
    }
  }
  // 箭头函数的形参（`(t) => …` / `t => …`）。
  // ★ 不收集的话，短名（`t` 是仓库某模块的导出）会被误判成"裸引用"（实测误报过）。
  const addParams = (raw: string): void => {
    for (const p of raw.split(',')) {
      const t0 = p.trim().replace(/^\.\.\./, '')
      if (!/^[A-Za-z_$][\w$]*$/.test(t0.split(':')[0].split('=')[0].replace(/^\?/, '').trim())) continue
      const t = t0.split(':')[0].split('=')[0].replace(/^\?/, '').trim()
      if (t) out.add(t)
    }
  }
  const arrowRe = /\(([^()]*)\)\s*=>/g
  while ((m = arrowRe.exec(src))) addParams(m[1])
  const singleArrowRe = /\b([A-Za-z_$][\w$]*)\s*=>/g
  while ((m = singleArrowRe.exec(src))) out.add(m[1])
  return out
}

const FILES = ROOTS.flatMap((r) => walk(r))

/** JS/TS 保留字：它们出现在代码里 ≠ 引用了某个模块的导出 */
const RESERVED = new Set([
  'default', 'case', 'else', 'return', 'typeof', 'instanceof', 'new', 'in', 'of', 'as', 'from',
  'import', 'export', 'class', 'function', 'const', 'let', 'var', 'if', 'for', 'while', 'do',
  'switch', 'break', 'continue', 'try', 'catch', 'finally', 'throw', 'void', 'delete', 'this',
  'super', 'null', 'true', 'false', 'undefined', 'yield', 'await', 'async', 'static', 'get', 'set',
  'extends', 'keyof', 'infer', 'is', 'readonly', 'declare', 'namespace', 'module', 'abstract',
  'implements', 'interface', 'type', 'enum', 'public', 'private', 'protected', 'override',
  'satisfies', 'constructor',
])

// 仓库内所有 .ts 导出的名字（= "若裸用，必是漏 import" 的候选集合）
const REPO_EXPORTS = new Set<string>()
for (const f of FILES) {
  if (!f.endsWith('.ts')) continue
  for (const n of collectExports(f)) {
    if (!RESERVED.has(n)) REPO_EXPORTS.add(n)
  }
}

// ───────────────────────────── A. 导入名必须真实存在 ─────────────────────────────

test('A. 每个 import 的名字，目标模块必须真的导出（否则 TS 静默当 any，值位置用即白屏）', () => {
  const bad: string[] = []
  for (const f of FILES) {
    const src = readCode(f)
    for (const imp of parseImports(src)) {
      const target = resolveSpec(f, imp.spec)
      if (!target) continue // .vue / 包 / 非 .ts：不在本护栏范围
      const exported = collectExports(target)
      if (imp.hasDefault && !exported.has('default')) {
        bad.push(`${f.replace(ROOT, '')} ← ${imp.spec}：目标没有 default 导出`)
      }
      for (const n of imp.names) {
        if (!exported.has(n)) {
          bad.push(`${f.replace(ROOT, '')} ← ${imp.spec}：导入了不存在名字 \`${n}\``)
        }
      }
    }
  }
  assert.deepEqual(bad, [], `存在"导入了目标模块未导出的名字"：\n  ${bad.join('\n  ')}`)
})

// ───────────────────────────── B. 裸调用仓库导出名 ─────────────────────────────

/**
 * 只看**调用位置**（`NAME(`）。为什么这样划界：
 *   · "漏 import 一个函数，然后调用它"是本次白屏的**唯一形态**（`setEditAlert(...)`），
 *     也是 `renderMarkdown(...)` 那个既有隐患的形态 ⇒ 精确命中要防的事故；
 *   · 天然排除字符串里的同名文本（`'GetSetConfig'`、`'@/i18n'` 后面都不是括号），
 *     不必去解析字符串/正则字面量 —— 那需要一个真正的 JS 词法器，正则字面量会把它带偏；
 *   · 类型位置（`BruteKeywordItem` 这类）本规则**不覆盖**，由 `tsc` 负责（见文件尾说明）。
 */
test('B. 裸调用"仓库某个 .ts 导出过的名字" = 漏 import（运行期 ReferenceError 白屏）', () => {
  const bad: string[] = []
  for (const f of FILES) {
    const code = readCode(f)
    const imports = parseImports(code)
    // ★ 用**本地绑定名**（`X as Y` 取 Y）：写成 `import { buildEditMenuItems as _x }` 之后
    //   再裸调 `buildEditMenuItems(` 就是漏 import —— 取原名会把这种错认成"已导入"（实测漏判过）。
    const imported = new Set<string>()
    for (const imp of imports) for (const n of imp.localNames) imported.add(n)
    const locals = localDecls(code)
    const own = collectExports(f) // 本文件自己导出的名字当然可以裸用
    const hit = new Set<string>()
    ID_CALL.lastIndex = 0
    let m: RegExpExecArray | null
    while ((m = ID_CALL.exec(code))) {
      const name = m[1]
      if (RESERVED.has(name)) continue
      if (code[m.index - 1] === '.') continue // 属性访问 `a.b(...)`，不是裸调用
      if (!REPO_EXPORTS.has(name)) continue
      if (imported.has(name) || locals.has(name) || own.has(name)) continue
      if (hit.has(name)) continue
      hit.add(name)
      bad.push(`${f.replace(ROOT, '')}：裸调用 \`${name}(…)\`（仓库某模块的导出）却没 import`)
    }
  }
  assert.deepEqual(bad, [], `存在"裸调用了仓库导出名"（运行期会 ReferenceError）：\n  ${bad.join('\n  ')}`)
})

// ───────────────────────────── C. 这次事故的定点回归 ─────────────────────────────

test('C. 定点回归：useHttpEditor 必须真的 import 它用到的 httpEditMenu 名字', () => {
  const f = join(ROOT, 'src/components/js/useHttpEditor.ts')
  const code = readCode(f)
  const imp = parseImports(code).find((i) => i.spec.includes('httpEditMenu'))
  assert.ok(imp, 'useHttpEditor 必须从 httpEditMenu.ts 导入')
  const exported = collectExports(join(ROOT, 'src/components/js/utils/httpEditMenu.ts'))
  for (const n of imp!.names) {
    assert.ok(exported.has(n), `httpEditMenu.ts 必须导出 \`${n}\`（否则 import 到 undefined）`)
  }
  // 事故本体：这两个名字一个被漏 import、一个被凭空 import，必须都在导入清单里且真实存在
  for (const n of ['setEditAlert', 'buildEditMenuItems']) {
    assert.ok(imp!.names.includes(n), `useHttpEditor 必须 import \`${n}\``)
  }
  assert.ok(exported.has('setEditAlert'), 'httpEditMenu.ts 必须导出 setEditAlert（事故根因）')
})
