/**
 * 模块类型声明护栏（2026-10-08 新增）
 *
 * 由来（用户反馈）：TestSecBuild 打包时控制台出现
 *   (node:xxxx) [MODULE_TYPELESS_PACKAGE_JSON] Warning: Module type of
 *   file:///…/TestSecScanGui/electron/eleMain/zipPack.ts is not specified
 *   and it doesn't parse as CommonJS. Reparsing as ES module because module
 *   syntax was detected. …
 *
 * 根因：GUI 根 package.json 没有 `type` 字段。Node 22 用 `--experimental-strip-types`
 * 直接加载 .ts 时（TestSecBuild/guibuild.go 的 pack-portable 步骤、以及 tests/ 下的单测），
 * 只能先按 CJS 试着解析、失败后再按"语法探测"改判 ESM —— 能跑对，但每个被直接加载的
 * .ts 都会打一条告警。它**只是告警（退出码 0）**，却很容易被当成构建失败。
 *
 * 为什么**不能**照警告字面建议给根 package.json 加 `"type": "module"`：
 *   根产物 `dist-electron/main.js`（Electron 主进程，由 vite-plugin-electron 以
 *   `format: 'cjs'` 产出）与根 `main.js`（webpack 打的 CJS bundle）都是 CommonJS，
 *   一旦整树按 ESM 解析，Electron 22 直接起不来（Electron 支持 ESM main 要 28+）。
 *   而 `vite-plugin-electron` 的 `checkESModule()` 读的正是**根** package.json，
 *   所以这一条同时还会把主进程产物从 cjs 切成 es —— 是双重致命。
 *
 * 做法：只在"纯 ESM 子树"上就地声明 —— `electron/` 与 `tests/`（两者都不含 .js/.cjs），
 * 语义与 Node 当前的语法探测结果**完全一致**，只是把隐式判定变成显式声明、告警消失。
 *
 * `src/` 刻意**不**声明：`src/components/js/utils/alert.js` 等历史 .js 是 CJS 写法
 * （`module.exports`）且仍被大量 TS/Vue 引用并按 CJS 参与 vite 构建，把整树标成 ESM
 * 会改变它们的语义。详见 TestSecVulnService/md/CLAUDE.md 3.549。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI_ROOT = fileURLToPath(new URL('../', import.meta.url));

function readPkg(rel: string): Record<string, unknown> | null {
  const p = path.join(GUI_ROOT, rel);
  if (!fs.existsSync(p)) return null;
  return JSON.parse(fs.readFileSync(p, 'utf8')) as Record<string, unknown>;
}

/** 递归收集目录下的 .js/.cjs 文件（相对该目录的路径） */
function commonJsFiles(dir: string, rel = ''): string[] {
  const abs = rel ? path.join(dir, rel) : dir;
  const out: string[] = [];
  for (const ent of fs.readdirSync(abs, { withFileTypes: true })) {
    const childRel = rel ? `${rel}/${ent.name}` : ent.name;
    if (ent.isDirectory()) out.push(...commonJsFiles(dir, childRel));
    else if (ent.isFile() && /\.(cjs|js)$/.test(ent.name)) out.push(childRel);
  }
  return out;
}

/** .js/.cjs 里是否写了 CommonJS 语法（module.exports / exports.x / require(…)） */
function hasCjsSyntax(file: string): boolean {
  const src = fs.readFileSync(file, 'utf8');
  return /(^|\n)\s*(module\.exports|exports\.[A-Za-z_$])/.test(src) || /\brequire\s*\(/.test(src);
}

// ★ 声明必须存在：少了它，打包/单测就会重新出现 MODULE_TYPELESS_PACKAGE_JSON 告警。
//   （删掉一个"看起来没被谁引用"的 package.json 太容易了，所以用测试钉住而不是靠注释提醒。）
for (const dir of ['electron', 'tests']) {
  test(`${dir}/package.json 显式声明为 ES 模块`, () => {
    const pkg = readPkg(`${dir}/package.json`);
    assert.ok(
      pkg,
      `${dir}/package.json 不存在 —— Node 直接加载该目录下的 .ts 时会重新报 ` +
        'MODULE_TYPELESS_PACKAGE_JSON（见本文件顶部说明）',
    );
    assert.equal(
      pkg.type,
      'module',
      `${dir}/package.json 的 "type" 必须是 "module"（当前：${String(pkg.type)}）`,
    );
  });

  // ★ 声明成立的前提：该树必须是**纯 ESM**。一旦这里出现 CJS 的 .js，
  //   声明就会静默改变它的语义（module/exports 变成未定义）—— 属于最难定位的一类问题，
  //   所以在测试层直接拦住，而不是等运行时才炸。
  test(`${dir}/ 内不含 .js/.cjs（声明 "type":"module" 的前提）`, () => {
    const files = commonJsFiles(path.join(GUI_ROOT, dir));
    assert.deepEqual(
      files,
      [],
      `${dir}/ 下出现 CommonJS 文件，不能再把整树声明为 ESM：\n  ${files.join('\n  ')}`,
    );
  });
}

// ★ 反向护栏：根 package.json **不能**是 ESM。这是最容易踩的坑 ——
//   告警原文就是建议 `add "type": "module" to package.json`，照着做会：
//   ① vite-plugin-electron 的 checkESModule() 读到 module → 主进程产物切成 es；
//   ② dist-electron/main.js 与根 main.js 里的 require 全部失效。
//   结果：包照样打得出来，但 GUI 一启动就崩，且崩因离"改了 package.json"很远。
test('根 package.json 必须保持 CJS（不得声明 type: module）', () => {
  const pkg = readPkg('package.json');
  assert.ok(pkg, '根 package.json 不存在');
  assert.notEqual(
    pkg.type,
    'module',
    '根 package.json 不能声明 "type": "module"：dist-electron/main.js 与 main.js 都是 CJS，' +
      '整树按 ESM 解析后 Electron 22 无法启动。要消除告警请在 electron//tests/ 子树声明。',
  );
});

// ★ src/ 的现状存档：它仍是 CJS+ESM 混合树（含 CJS 写法的历史 .js，且被 TS/Vue 引用），
//   所以**不能**给它加同样的声明。哪天这些文件被清掉/改写，本用例会失败 —— 那正是
//   "src/ 也可以声明了"的信号：把它加入上面的目录列表并删除本用例，同时同步 CLAUDE.md 3.549。
test('src/ 仍含 CJS 写法的 .js（故暂不声明 type: module）', () => {
  const dir = path.join(GUI_ROOT, 'src');
  const cjs = commonJsFiles(dir).filter((rel) => hasCjsSyntax(path.join(dir, rel)));
  assert.ok(
    cjs.length > 0,
    'src/ 下已无 CJS 写法的 .js：可以把它也加入模块类型声明列表了' +
      '（同时删除本用例，并同步 CLAUDE.md 3.549 的说明）',
  );
});
