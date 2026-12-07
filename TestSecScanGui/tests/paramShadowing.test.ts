/**
 * 形参被块级 const/let 遮蔽护栏（2026-09-20）
 *
 * 由来（用户实测的真实事故）：
 *   `ScanResult.vue` 的 `handleScanResultTcp(commStr1, commStr2, commStr3, commStr4, source, data)`
 *   在第 6 个形参已叫 `data` 的情况下，try 块里又写了 `const data: any = msg.Data || {}`。
 *   块级声明会**遮蔽整个块内的同名形参**并进入 TDZ，于是同一块内更早的
 *   `if (!data) return` 直接抛：
 *       ReferenceError: Cannot access 'data' before initialization
 *   后果：控制器把完整数据都发过来了（F12 能看到 `Vulnerabilities` 有内容），
 *   但渲染函数一进入就抛异常被 catch 吞掉 —— 用户看到"任务列表显示 1 高危 1 中危，
 *   查看扫描结果却是空的"。
 *
 * 为什么既有护栏没拦住：
 *   - `npx vite build` 绿（打包不做这类标识符解析）；
 *   - `sfcIntegrity.test.ts` 的 `compileScript` 也绿（**同名形参+块级 const 是合法语法**，
 *     不是"重复声明"，编译器不报错，只有运行时才抛）。
 *
 * 本护栏用 TypeScript 自己的 AST 找"函数形参名被同一函数体内的块级 const/let 重声明"。
 * 只报同一函数体内的遮蔽：嵌套函数内层重新声明同名变量是合法且常见的（不算问题）。
 *
 * 已知限制：不做控制流分析。若某处遮蔽确实无害（例如遮蔽后不再读原形参），
 * 本护栏仍会报出——此时应改名而不是加豁免，因为这种写法对下一位读者始终是陷阱。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import ts from 'typescript';

const SRC = new URL('../src', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

function walk(dir: string, out: string[] = []): string[] {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== 'node_modules' && e.name !== 'dist') walk(p, out);
    } else if (e.name.endsWith('.vue') || e.name.endsWith('.ts')) {
      out.push(p);
    }
  }
  return out;
}

/** 从 .vue 抽出 <script> 体并返回 (代码, 该代码在文件中的起始行偏移) */
function scriptOf(file: string, src: string): { code: string; lineOffset: number; kind: ts.ScriptKind } | null {
  if (!file.endsWith('.vue')) {
    return { code: src, lineOffset: 0, kind: ts.ScriptKind.TS };
  }
  const m = src.match(/<script[^>]*>([\s\S]*?)<\/script>/);
  if (!m) return null;
  const before = src.slice(0, m.index! + m[0].indexOf(m[1]));
  return {
    code: m[1],
    lineOffset: before.split('\n').length - 1,
    kind: /lang=["']ts/.test(m[0]) ? ts.ScriptKind.TS : ts.ScriptKind.JS,
  };
}

const FUNC_KINDS = new Set<ts.SyntaxKind>([
  ts.SyntaxKind.FunctionDeclaration,
  ts.SyntaxKind.FunctionExpression,
  ts.SyntaxKind.ArrowFunction,
  ts.SyntaxKind.MethodDeclaration,
  ts.SyntaxKind.GetAccessor,
  ts.SyntaxKind.SetAccessor,
  ts.SyntaxKind.Constructor,
]);

/** 收集"形参名 → 同一函数体内块级 const/let 重声明所在行" */
function findShadowing(sf: ts.SourceFile, lineOffset: number, file: string): string[] {
  const found: string[] = [];

  const visit = (node: ts.Node): void => {
    if (FUNC_KINDS.has(node.kind)) {
      const fn = node as ts.FunctionLikeDeclaration;
      const params = new Set<string>();
      for (const p of fn.parameters) {
        if (ts.isIdentifier(p.name)) params.add(p.name.text);
      }
      if (params.size > 0 && fn.body) {
        const walkBody = (n: ts.Node): void => {
          // 嵌套函数内的同名声明是合法遮蔽，不越过边界
          if (n !== fn.body && FUNC_KINDS.has(n.kind)) return;
          if (ts.isVariableDeclarationList(n) && (n.flags & (ts.NodeFlags.Const | ts.NodeFlags.Let))) {
            for (const d of n.declarations) {
              if (ts.isIdentifier(d.name) && params.has(d.name.text)) {
                const line = sf.getLineAndCharacterOfPosition(d.getStart(sf)).line + 1 + lineOffset;
                found.push(
                  `${relative(SRC, file)}:${line} 形参 ${d.name.text} 被同一函数体内的块级 ` +
                    `const/let 遮蔽（块内更早读取该名会抛 ReferenceError: Cannot access '${d.name.text}' before initialization）`,
                );
              }
            }
          }
          ts.forEachChild(n, walkBody);
        };
        walkBody(fn.body);
      }
    }
    ts.forEachChild(node, visit);
  };

  visit(sf);
  return found;
}

test('至少扫描到 .vue/.ts 文件（护栏自证能抓到东西）', () => {
  assert.ok(walk(SRC).length > 50, `扫描到 ${walk(SRC).length} 个文件，数量异常`);
});

test('没有形参被同一函数体内的块级 const/let 遮蔽（TDZ 运行时崩溃）', () => {
  const bad: string[] = [];
  for (const f of walk(SRC)) {
    const src = readFileSync(f, 'utf8');
    const s = scriptOf(f, src);
    if (!s) continue;
    const sf = ts.createSourceFile(f, s.code, ts.ScriptTarget.Latest, true, s.kind);
    bad.push(...findShadowing(sf, s.lineOffset, f));
  }
  assert.deepEqual(bad, [], '以下位置存在形参遮蔽（真机会抛 ReferenceError）:\n' + bad.join('\n'));
});

// 护栏自证：喂一个与 ScanResult.vue 事故同构的代码片段，必须被报出。
// （没有这条，"遍历逻辑写错导致永远返回空数组"会让上一条用例静默变成摆设。）
test('护栏能抓到 ScanResult.vue 事故的同构写法（自证有效性）', () => {
  const snippet = `
    const handle = (commStr2: string, data: any): void => {
      try {
        if (commStr2 !== 'GetTaskScanResult') return;
        if (!data) return;
        const data: any = { parsed: true };
        void data;
      } catch (err) {
        console.error(err);
      }
    };
  `;
  const sf = ts.createSourceFile('snippet.ts', snippet, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  const hits = findShadowing(sf, 0, 'snippet.ts' as never);
  assert.equal(hits.length, 1, `期望抓到 1 处遮蔽，实际 ${hits.length} 处: ${hits.join('; ')}`);
  assert.match(hits[0], /形参 data 被同一函数体内的块级/);
});

// 反向自证：嵌套函数内层重新声明同名变量是合法的，不得误报（否则护栏会被迫加豁免而失效）。
test('嵌套函数内的同名声明不算遮蔽（避免误报）', () => {
  const snippet = `
    const outer = (data: any): void => {
      const inner = (data: any): any => data;
      void inner(data);
    };
  `;
  const sf = ts.createSourceFile('snippet2.ts', snippet, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
  assert.deepEqual(findShadowing(sf, 0, 'snippet2.ts' as never), []);
});
