/**
 * 界面文案（i18n）与「模板引用必须存在」护栏（2026-09-17）
 *
 * 由来（两次真实事故）：
 *  1. **误删模板依赖的函数**：`TaskList.vue` 里 `:title="cellTitle(task, field.key)"` 引用的
 *     `cellTitle` 在一次"清理临时代码块"的编辑中被连带删除 —— 构建通过、单测通过、静态检查也过，
 *     但**有任务数据时渲染抛 TypeError，任务列表面板整块变空白**（真机实测：`e.cellTitle is not a function`）。
 *     故这里加"模板里调用的自定义函数必须在脚本中定义"的源码级护栏。
 *  2. **文案键缺失/退化成 key**：代码里 `t('X')` 而语言文件没有 `X` 时，界面会显示 `TaskList.Page.Xxx`
 *     这种原始 key（比不翻译更糟）。`scripts/i18n-gen.mjs --check` 负责拦截，本文件把它接进测试。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import pathMod from 'node:path';
import { createRequire } from 'node:module';
import { execFileSync } from 'node:child_process';
import { baseCompile } from '@intlify/message-compiler';

// 用 TypeScript 编译器 AST 做"模块顶层求值"判定（见 ⑬.1）；TS 是 devDependency，
// 这里按 CJS 载入（与 tests/tcpSecE2E.test.ts 同一手法）。
const require_ = createRequire(import.meta.url);

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const read = (rel: string) => readFileSync(p(rel), 'utf8');

const taskListVue = read('../src/components/TaskList.vue');
const cnRaw = read('../GuiConfig/language/cn.json');
const enRaw = read('../GuiConfig/language/en.json');
const pkg = JSON.parse(read('../package.json'));

// ───────────────── 注释剥离（护栏不应因"注释里提到违规写法"而误报） ─────────────────
//
// 由来（2026-09-25 实测）：写升级面板时，在注释里用 `key: t(...)` 举例说明"这种写法被护栏禁止"，
// 结果护栏把这行**注释**判成违规 —— 唯一能解释"为什么不能这么写"的文字反倒被逼着删掉。
// 护栏应当只检查代码，故匹配前先剥注释。**用等长空白替换**（不是删除）：行号保持不变，
// 报出来的位置才准确。
const stripJsComments = (src: string): string =>
  src
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))
    // 只把真正的行注释剥掉（前缀不是冒号，避免误伤 "http://"）
    .replace(/(^|[^:])\/\/[^\n]*/g, (m, p1: string) => p1 + ' '.repeat(m.length - p1.length));

const stripHtmlComments = (src: string): string =>
  src.replace(/<!--[\s\S]*?-->/g, (m) => m.replace(/[^\n]/g, ' '));

// ───────────────── ① 模板引用存在性（防"删函数"回归） ─────────────────

/** 模板里调用的名字（`=name(` / `|name(` / `{{ name(`），排除语言无关的内置与 i18n */
function templateCalledNames(vueSrc: string): Set<string> {
  const m = vueSrc.match(/<template>([\s\S]*?)<\/template>/);
  assert.ok(m, '未找到 <template> 段');
  const tpl = m[1];
  const names = new Set<string>();
  for (const hit of tpl.matchAll(/(?:^|[\s|{=(,])([A-Za-z_$][\w$]*)\s*\(/g)) {
    names.add(hit[1]);
  }
  return names;
}

/** 脚本里定义的名字（function 声明 / const 箭头函数 / import） */
function scriptDefinedNames(vueSrc: string): Set<string> {
  const m = vueSrc.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
  assert.ok(m, '未找到 <script setup> 段');
  const s = m[1];
  const names = new Set<string>();
  for (const hit of s.matchAll(/(?:function|const|let|var)\s+([A-Za-z_$][\w$]*)\s*[=(]/g)) {
    names.add(hit[1]);
  }
  for (const hit of s.matchAll(/import\s+([A-Za-z_$][\w$]*)\s+from/g)) names.add(hit[1]);
  for (const hit of s.matchAll(/import\s*\{([^}]*)\}/g)) {
    for (const part of hit[1].split(',')) {
      const name = part.trim().split(/\s+as\s+/).pop()!.trim();
      if (name) names.add(name);
    }
  }
  return names;
}

test('TaskList.vue 模板里调用的自定义函数都必须在脚本中定义（防误删 cellTitle 类回归）', () => {
  // 语言内置 / 全局可用的名字：不在组件脚本里定义也正常
  const builtins = new Set([
    't', '$t', 'Math', 'JSON', 'String', 'Number', 'Boolean', 'Object', 'Array', 'Date', 'parseInt',
    'parseFloat', 'isNaN', 'encodeURIComponent', 'decodeURIComponent', 'setTimeout', 'clearTimeout',
    'alert', 'confirm', 'console', 'RegExp', 'Promise', 'Set', 'Map',
  ]);
  const called = templateCalledNames(taskListVue);
  const defined = scriptDefinedNames(taskListVue);
  const missing = [...called].filter((n) => !builtins.has(n) && !defined.has(n)).sort();
  assert.deepEqual(missing, [],
    `模板调用了脚本里不存在的名字（真机上会在有数据时抛 TypeError、面板变空白）: ${missing.join(', ')}`);
  // 具体点名：cellTitle 曾因"清理临时块"被连带删除，这里正面钉住
  assert.ok(defined.has('cellTitle'), 'cellTitle 必须仍定义（模板 :title 依赖它）');
  assert.ok(taskListVue.includes(':title="cellTitle(task, field.key)"'), '模板应仍使用 cellTitle 作为单元格提示');
});

// ───────────────── ② 文案键完整性（复用 i18n-gen 检查器） ─────────────────

test('i18n 文案键检查必须通过（代码引用的键都在语言文件里）', (t) => {
  // 直接跑检查器（单一事实来源），有 ERROR 时它以非 0 退出。
  //
  // 为什么用 process.execPath 而不是裸 'node'：裸名字依赖 PATH，本机（2026-09-25 实测）
  // 连 `spawnSync('node')` 都会 EBUSY。用当前 Node 自身最稳。
  // 而**子进程起不来**（沙箱/权限限制）与**检查器报错**是两件事，必须分开处理：
  //   - 子进程以非 0 退出 → 检查器真的发现了 ERROR → 断言失败（真问题，不能吞）
  //   - spawn 本身失败（EBUSY/EPERM/ENOENT…） → 明确 skip 并说明原因，
  //     不制造"假红"。该检查在 langpack-check.bat 里另有直接调用，跳过不会漏检。
  let out = '';
  try {
    out = execFileSync(process.execPath, ['scripts/i18n-gen.mjs', '--check'], {
      cwd: p('..'), encoding: 'utf8',
    });
  } catch (e: any) {
    if (typeof e?.status === 'number') {
      assert.fail('i18n 检查器报了 ERROR（非 0 退出）:\n' + String(e.stdout || '').split('\n').slice(0, 20).join('\n'));
    }
    if (['EBUSY', 'EPERM', 'ENOENT', 'EAGAIN', 'EACCES'].includes(String(e?.code))) {
      t.skip(`无法启动子进程运行检查器（${e.code}）。请直接执行：node scripts/i18n-gen.mjs --check`);
      return;
    }
    throw e;
  }
  assert.ok(out.includes('代码引用的键在 cn.json 中全部存在'), out.split('\n').slice(0, 12).join('\n'));
  assert.ok(!out.includes('对象分支'), '有键被当叶子使用（会渲染 [object Object]）:\n' + out);
});

test('中英语言包键集必须一致（缺的会回落中文，不允许静默漏翻）', () => {
  const flatten = (obj: any, prefix = '', out: Record<string, unknown> = {}) => {
    for (const [k, v] of Object.entries(obj || {})) {
      const key = prefix ? `${prefix}.${k}` : k;
      if (v && typeof v === 'object' && !Array.isArray(v)) flatten(v, key, out);
      else out[key] = v;
    }
    return out;
  };
  const cn = flatten(JSON.parse(cnRaw));
  const en = flatten(JSON.parse(enRaw));
  const missingEn = Object.keys(cn).filter((k) => !(k in en)).sort();
  const extraEn = Object.keys(en).filter((k) => !(k in cn)).sort();
  assert.deepEqual(missingEn, [], `英文缺键: ${missingEn.slice(0, 10).join(', ')}`);
  assert.deepEqual(extraEn, [], `英文多出的键（拼写错误？）: ${extraEn.slice(0, 10).join(', ')}`);
});

test('叶子键名本身不得含点（vue-i18n 按 . 拆嵌套路径，键名带点运行期必回显键名）', () => {
  // 真实事故（3.522）：`"Col.Enable": "勾选"` 写进 Brute.Set 下 —— $t('Brute.Set.Col.Enable')
  // 被解析成 Brute→Set→Col→Enable 四层嵌套，找不到键，表头直接渲染 "Brute.Set.Col.Enable"。
  // 键集一致性护栏（上面那条）用 JS 对象比较发现不了这种形态，必须单独拦。
  const badDot = (obj: any): string[] => {
    const flat = (o: any, prefix = '', out: string[] = []): string[] => {
      for (const [k, v] of Object.entries(o || {})) {
        if (v && typeof v === 'object' && !Array.isArray(v)) flat(v, prefix ? `${prefix}.${k}` : k, out);
        else { if (k.includes('.')) out.push(prefix ? `${prefix}.${k}` : k); }
      }
      return out;
    };
    return flat(obj);
  };
  const cnBad = badDot(JSON.parse(cnRaw));
  const enBad = badDot(JSON.parse(enRaw));
  assert.deepEqual(cnBad, [], `cn 包叶子键名含点: ${cnBad.slice(0, 10).join(', ')}`);
  assert.deepEqual(enBad, [], `en 包叶子键名含点: ${enBad.slice(0, 10).join(', ')}`);
});

test('npm 脚本与语言文件位置约定齐备', () => {
  assert.equal(pkg.scripts['i18n:gen'], 'node scripts/i18n-gen.mjs');
  assert.equal(pkg.scripts['i18n:check'], 'node scripts/i18n-gen.mjs --check');
  // 语言文件必须是"每种语言一个 json"，渲染层/主进程都从该目录读
  for (const f of ['cn.json', 'en.json']) {
    assert.ok(read(`../GuiConfig/language/${f}`).length > 100, `缺语言文件 ${f}`);
  }
  // 预留语言：放文件即生效（显示名在 i18nMain 的 LANGUAGE_LABELS 里登记）
  const main = read('../electron/eleMain/i18nMain.ts');
  for (const code of ['ja', 'ko', 'ru', 'de']) {
    assert.ok(main.includes(`${code}:`), `i18nMain 未登记语言显示名 ${code}（后期韩/日/俄/德要先登记）`);
  }
});

test('渲染层 i18n 机制：纯 key + cn 兜底 + 磁盘热加载 + 启动对齐', () => {
  const i18n = read('../src/i18n/index.ts');
  assert.ok(i18n.includes('fallbackLocale: FALLBACK_LOCALE'), '缺 cn 兜底：英文缺键会露出 key');
  assert.ok(i18n.includes('legacy: false'), 'legacy 必须关闭（既有组件用 useI18n()）');
  assert.ok(i18n.includes('globalInjection: true'), '模板里需要 $t 可用');
  assert.ok(i18n.includes('i18nLoad'), '未接主进程读盘：译者改语言文件无法即时生效');
  assert.ok(i18n.includes('export async function initI18n'), '缺启动对齐：切成英文后重启会退回中文');

  const appMain = read('../src/main.ts');
  assert.ok(appMain.includes('void initI18n()'), 'main.ts 未在启动时对齐持久化语言');
  const appVue = read('../src/App.vue');
  assert.ok(appVue.includes('applyLanguage(lang)'), '语言切换未走 applyLanguage（不会重读磁盘语言包）');

  // 语言切换必须持久化到 config.yaml（所有读取方都读它）
  const wm = read('../electron/eleMain/Windowmanager.ts');
  assert.ok(wm.includes("setYaml('config.language', val)"),
    '切语言未写 config.yaml → 重启后语言回退（既有缺陷）');
});

test('TaskList.vue 的用户可见文案已 key 化（无内联中文残留）', () => {
  // 只检查"非注释行"：注释与开发期 console 日志保留中文是有意为之（便于排障）
  // 注释状态机：多行 <!-- --> 与 /* */ 的**中间行**也要跳过（否则会被当成界面文案误报）
  let inHtmlComment = false;
  let inBlockComment = false;
  const offenders: string[] = [];
  for (const line of taskListVue.split(String.fromCharCode(10))) {
    const s = line.trim();
    if (inHtmlComment) { if (s.includes('-->')) inHtmlComment = false; continue; }
    if (inBlockComment) { if (s.includes('*/')) inBlockComment = false; continue; }
    if (s.startsWith('<!--')) { if (!s.includes('-->')) inHtmlComment = true; continue; }
    if (s.startsWith('/*')) { if (!s.includes('*/')) inBlockComment = true; continue; }
    if (s.startsWith('//') || s.startsWith('*')) continue;
    if (!/[一-鿿]/.test(line)) continue;   // 只挑含中文的行（此前这行被误替换掉过）
    // 允许：行尾注释、开发期 console 日志、注释掉的 mock 数据
    if (/^ *console\.(log|warn|error)/.test(s) || s.includes('//')) continue;
    if (s.includes('安全扫描任务')) continue;
    offenders.push(s.slice(0, 80));
  }
  assert.deepEqual(offenders, [], `TaskList 仍有未 key 化的界面中文:\n${offenders.join('\n')}`);
});

// ───────────────── 批量替换工具的产物护栏（每条对应一次真实事故） ─────────────────
//
// 棘轮基线说明：下列 4 条护栏检查的是"工具产物是否损坏"，其中部分命中项来自**早于本工具存在**
// 或**尚未迁移**的文件（历史欠账）。这些记入 BASELINE 文件清单：不阻断当前，但**新增即失败**——
// 清理完某文件后请把它从 BASELINE 里删掉（与仓库既有的"缺口棘轮"同一套路）。

/** 遍历 src/components 下的全部 .vue（跳过 .bak 与 .js 副本） */
function vueFiles(root: string): string[] {
  const out: string[] = [];
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name);
      if (statSync(full).isDirectory()) { walk(full); continue; }
      if (/\.vue$/.test(name) && !name.includes('.bak')) out.push(full);
    }
  };
  walk(root);
  return out;
}

/** 取文件的 <template> 段（只检查模板，避免命中脚本里的同类写法） */
function templateSection(src: string): string {
  const s = src.indexOf('<template>');
  const e = src.lastIndexOf('</template>');
  return s >= 0 && e > s ? src.slice(s, e) : '';
}

/** 收集命中并过滤棘轮基线（相对路径统一用 / 分隔） */
function collectFresh(files: string[], hit: (line: string, rel: string, n: number) => boolean, baseline: string[]): string[] {
  const base = new Set(baseline);
  const bad: string[] = [];
  for (const f of files) {
    const rel = pathMod.relative(p('..'), f).split(String.fromCharCode(92)).join('/');
    readFileSync(f, 'utf8').split(String.fromCharCode(10)).forEach((line, i) => {
      if (hit(line, rel, i + 1)) bad.push(rel + ':' + (i + 1));
    });
  }
  return bad.filter((x) => !base.has(x.split(':')[0]));
}


/** 同上，但**只扫 <template> 段**（脚本里的 t() 调用与 TS 泛型 >> 属正常代码，不该命中） */
function collectFreshTpl(files: string[], hit: (line: string) => boolean, baseline: string[]): string[] {
  const base = new Set(baseline);
  const bad: string[] = [];
  const NL = String.fromCharCode(10);
  for (const f of files) {
    const rel = pathMod.relative(p('..'), f).split(String.fromCharCode(92)).join('/');
    const full = readFileSync(f, 'utf8');
    const tpl = templateSection(full);
    if (!tpl) continue;
    const offset = full.slice(0, full.indexOf('<template>')).split(NL).length - 1;
    tpl.split(NL).forEach((line, i) => { if (hit(line)) bad.push(rel + ':' + (offset + i + 1)); });
  }
  return bad.filter((x) => !base.has(x.split(':')[0]));
}

const componentFiles = vueFiles(p('../src/components'));

test('全项目：不得出现坏掉的属性绑定（应为 :attr="$t(\'K\')"）', () => {
  // 由来：i18n-apply 的「模板表达式」步曾把属性值当 JS 字面量替换，产出 `placeholder=t('X')`
  // 这种丢掉 `:` 与引号的坏语法（构建能过、渲染即坏）。
  const bad = componentFiles
    .map((f) => ({ f, tpl: templateSection(readFileSync(f, 'utf8')) }))
    .flatMap(({ tpl }) =>
      tpl.split(String.fromCharCode(10))
        .map((line, i) => ({ line, i }))
        .filter(({ line }) => {
          const stripped = line.split(' :').join(' ');
          return !/:[a-zA-Z-]+="/.test(line) && /[a-zA-Z-]+=(t|\$t)\(/.test(stripped);
        })
        .map(({ i }) => i + 1),
    );
  assert.deepEqual(bad, [], '存在坏掉的属性绑定（模板内）: ' + bad.slice(0, 8).join(', '));
});

test('全项目：正文里不得出现字面量 t() 调用（key 泄漏成界面文案）', () => {
  // 由来：文案原文带 ASCII 引号时（如 右键"AI 分析"即可创建任务），工具曾把引号里的内容当 JS
  // 字面量替换，产出字面量 t('Key') **直接显示在界面上**（比不翻译更糟）。
  const baseline = [
    'src/components/ai/InteractiveChat.vue',
    'src/components/ai/ScenarioResultPanel.vue',
    'src/components/ai/WorkflowMindmap.vue',
  ];
  const bad = collectFreshTpl(componentFiles, (line) => {
    const tpl = line;
    // 文本节点里残留 t( ：先抹掉 {{ $t( 与 $t( ，再看是否还有 t('
    const rest = tpl.split('{{ $t(').join('{{ ').split('$t(').join('');
    if (!rest.includes("t('")) return false;
    const before = rest.slice(0, rest.indexOf("t('"));
    // 排除插值（{{ }}）与绑定属性（含 : / @ 前缀）
    return !before.includes('{{') && !before.includes('{') && !before.includes(':') && !before.includes('@');
  }, baseline);
  assert.deepEqual(bad, [], '正文里出现字面量 t() 调用: ' + bad.slice(0, 8).join(', '));
});

test('全项目：标签闭合后不得残留多余的 >（批量替换工具的坏行护栏）', () => {
  // 由来：处理"正文夹插值"时曾在 `>文本` 前重复补 '>'，产出 `<span …>>正在编辑任务:` ——
  // 多出的 '>' 会原样显示在界面上，且模板仍能编译（sfcIntegrity 抓不到）。
  // 历史欠账（启发式在个别模板行上会误判，待逐行核对后移出）
  const baseline = ['src/components/subcomponent/VulnList/VulnWasmConfig.vue', 'src/components/AiAgentPanel.vue', 'src/components/ScanSetting.vue'];
  const bad = collectFresh(componentFiles, (line) => />\s*>\s*[^<>{}'"\s][^<>{}]*[\u4e00-\u9fff]/.test(line), baseline);
  assert.deepEqual(bad, [], '存在多余 > 的坏行: ' + bad.slice(0, 8).join(', '));
});

test('全项目：模板里必须用 $t()，不得用裸 t()（压缩后与 v-for 变量同名会炸）', () => {
  // 由来：TaskSettings2Tab 的 v-for="template in filteredTemplates" 块里用了裸 t('key')，
  // 打包压缩后循环变量与 i18n 绑定都被压成 t，运行时抛 TypeError: t.t is not a function
  // ——构建不报错、测试不报错，只在界面上炸。模板统一用 $t（编译为 _ctx.$t）即可根治。
  const baseline = [
    'src/components/AiAgentPanel.vue',
    'src/components/CodeAuditResultPanel.vue',
    'src/components/TaskList.vue',
    'src/components/subcomponent/AiAgent/AiAgentSettings.vue',
    'src/components/subcomponent/AiAgent/AiHistoryModal.vue',
    'src/components/subcomponent/AiAgent/InlineChatBox.vue',
    'src/components/subcomponent/Encoding/EncodingColorPanel.vue',
    'src/components/subcomponent/Encoding/EncodingContextMenu.vue',
    'src/components/subcomponent/Encoding/EncodingImageModal.vue',
    'src/components/subcomponent/Encoding/EncodingToolbar.vue',
    'src/components/subcomponent/NewWebTask/HTTP_ScanUrl.vue',
    'src/components/subcomponent/NewWebTask/HTTP_WS_SSE_Tab.vue',
    'src/components/subcomponent/NewWebTask/TaskSettings1Tab.vue',
    'src/components/subcomponent/NewWebTask/TaskSettings4Tab.vue',
    'src/components/subcomponent/PluginStore/PluginDetailEditor.vue',
    'src/components/subcomponent/PluginStore/PluginFileNode.vue',
    'src/components/subcomponent/PluginStore/PluginSourceEditor.vue',
    'src/components/subcomponent/PluginStore/PluginStoreCard.vue',
    'src/components/subcomponent/ScanResult/ContextMenu.vue',
    'src/components/subcomponent/ScanResult/DomainModal.vue',
    'src/components/subcomponent/ScanResult/HistoryModal.vue',
    'src/components/subcomponent/ScanResult/ScanTreePanel.vue',
    'src/components/subcomponent/ScanResult/TaskDetailPanel.vue',
    'src/components/subcomponent/ScanResult/TemplateModal.vue',
    'src/components/subcomponent/ScanResult/VulnDetailPanel.vue',
    'src/components/subcomponent/VulnList/VulnBasicInfo.vue',
    'src/components/subcomponent/VulnList/VulnListPanel.vue',
    'src/components/subcomponent/VulnList/VulnMatchConfig.vue',
    'src/components/subcomponent/VulnList/VulnRequestConfig.vue',
    'src/components/subcomponent/VulnList/VulnTemplatePanel.vue',
    'src/components/subcomponent/VulnList/Vuln_Config_Panel.vue',
    'src/components/subcomponent/VulnList/WasmFileNode.vue',
  ];
  const hits: string[] = [];
  for (const f of componentFiles) {
    const tpl = stripHtmlComments(templateSection(readFileSync(f, 'utf8')));
    if (!tpl) continue;
    tpl.split(String.fromCharCode(10)).forEach((line, i) => {
      const rest = line.split("$t('").join('');
      // 判定收紧到"标识符边界"（2026-10-05）：只看**裸调用** t('...') —— t 前面不能是
      // 标识符字符。原先用 `rest.includes("t('")` 时，任何以 t 结尾的函数名 + 引号实参都会被误报：
      // `emit('start')`、`sortMark('x')`、`toggleSort('index')`、`changeSort('status')` 全中过
      // （已三次为它改名）。这里与 scripts/i18n-gen.mjs 的键提取正则同一手法（`(?<![\w.$])`）。
      if (/(?<![\w$.])t\(/.test(rest)) {
        hits.push(pathMod.relative(p('..'), f).split(String.fromCharCode(92)).join('/') + ':' + (i + 1));
      }
    });
  }
  const fresh = hits.filter((x) => !new Set(baseline).has(x.split(':')[0]));
  assert.deepEqual(fresh, [], '模板里出现裸 t()（应改为 $t()）: ' + fresh.slice(0, 8).join(', '));
});

test('全项目：数据型字段的值不得写成 t()（文案与判定耦合，切英文后必失配）', () => {
  // 由来（真实事故，2026-09-17）：VulnWasmConfig.vue 里
  //   `historyList.unshift({ type: '签名', … })` 的 type 是**存下来并参与比较的数据**，
  //   被批量替换成 `t('VulnWasm.Action.Sign')` 后：中文环境"恰好还能跑"（t() 返回原文，
  //   `h.type === '签名'` 仍成立），**英文环境全部失配** —— 签名状态胶囊样式类丢失、分支走错。
  //   同类字段：type/kind/status/state/mode/level/result/role/code/cmd/command/id/tag/action/event/stage/phase/key。
  // 同源的第二形态：函数返回展示文案、调用方再用 `=== '中文'` 反查（signOkClass 旧实现）。
  const DATA_FIELDS = 'type|kind|status|state|mode|level|result|role|code|cmds?|commands?|ids?|tags?|actions?|events?|stages?|phases?|keys?';
  // 名字可带前缀：`scanType:` / `RuleType:` / `vulnType:` 同样是数据（只按整词匹配会漏）
  const re = new RegExp('\\w*(?:' + DATA_FIELDS + ')\\s*:\\s*(?:t|\\$t)\\(', 'i');
  // 已知豁免：**列名显示映射**（键是字段名、值是表头文案），是纯展示用途
  // （TaskList 的列头表，见 CLAUDE.md 3.154.4；新增豁免必须说明为什么它不是数据）
  //
  // 豁免②（2026-09-23 加）WorkflowMindmap.vue 的 `KIND_LABEL`：键是 `MindNodeKind`
  // 的**字面量枚举值**（root/session/stage/group/finding/tool/verdict/report/error/result），
  // 值是气泡头部的小胶囊文案。判定用的是节点对象上的 `kind` 字段（来自纯函数模块的类型），
  // 这个表**只用于查文案**、从不反向比较它的值，所以切语言不会失配。
  // 之所以被判据命中，是因为枚举值里恰好有 `stage` / `result` 两个名字撞上了数据字段词表。
  const EXEMPT = /(?:TaskList\.vue:\d+|WorkflowMindmap\.vue:\d+)$/;
  const files: string[] = [];
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name);
      if (statSync(full).isDirectory()) { walk(full); continue; }
      if (/\.vue$/.test(name) && !name.includes('.bak')) files.push(full);
    }
  };
  walk(p('../src/components'));
  const bad: string[] = [];
  for (const f of files) {
    const rel = pathMod.relative(p('..'), f).split(String.fromCharCode(92)).join('/');
    // 先剥注释再匹配：否则"注释里举例说明这种写法被禁止"也会被判违规，
    // 结果是唯一能解释原因的文字被逼着删掉（2026-09-25 实际踩到）。
    stripJsComments(readFileSync(f, 'utf8')).split(String.fromCharCode(10)).forEach((line, i) => {
      if (re.test(line) && !EXEMPT.test(rel + ':' + (i + 1))) bad.push(rel + ':' + (i + 1));
    });
  }
  assert.deepEqual(bad, [], '数据型字段被翻译（切英文后比较/分支会失配，应保持协议值）: ' + bad.slice(0, 8).join(', '));
});

test('全项目：函数不得返回展示文案再被 `=== 中文` 反查（文案与判定耦合）', () => {
  // 由来：VulnWasmConfig 的 signOkText() 返回「签名成功/签名失败/未签名」，signOkClass() 用
  // `=== '签名成功'` 选样式类 —— 展示文案一旦翻译，英文环境下反查必然落空（胶囊样式丢失）。
  // 正确做法是返回**状态码**，文案与样式各自映射（见 signOkState）。
  //
  // 注意：**不是所有 `=== '中文'` 都危险**。控制器下发的协议值（如 TriggerType === 'AI 渗透分析'）
  // 永远保持中文，比较是安全的 —— 这类字符串即使同时被某个语言键当作 cn 值，也不构成耦合。
  // 故这里只钉住"取文案的函数 + 同文件中文比较"这一具体形态：检测**函数体内既 t() 又
  // 参与 === 反查**的写法（靠函数名约定 XXXText/XXXLabel 识别取文案函数）。
  const files: string[] = [];
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name);
      if (statSync(full).isDirectory()) { walk(full); continue; }
      if (/\.vue$/.test(name) && !name.includes('.bak')) files.push(full);
    }
  };
  walk(p('../src/components'));
  const bad: string[] = [];
  for (const f of files) {
    const src = readFileSync(f, 'utf8');
    // 取文案函数名（返回给界面显示的）：XxxText / XxxLabel
    const labelFns = new Set<string>();
    for (const m of src.matchAll(/function\s+(\w*(?:Text|Label))\s*\(/g)) labelFns.add(m[1]);
    if (labelFns.size === 0) continue;
    for (const fn of labelFns) {
      // 该函数的返回值被 `=== '中文'` 反查 → 耦合
      const re = new RegExp('[=!]==?\\s*' + fn + '\\s*\\(', 'g');
      if (re.test(src)) {
        // 但若函数返回状态码（英文）而非文案，则安全
        const body = src.slice(src.indexOf('function ' + fn), src.indexOf('function ' + fn) + 900);
        const returnsChinese = /return[^\n]*'[^'\n]*[\u4e00-\u9fff]/.test(body);
        if (returnsChinese) bad.push(pathMod.relative(p('..'), f) + ' → ' + fn + '()');
      }
    }
  }
  assert.deepEqual(bad, [], '取文案的函数返回值被用 === 反查（切英文后反查落空）: ' + bad.slice(0, 8).join(', '));
});

test('全项目：顶格常量里不得存 t() 结果（切语言不会重译）', () => {
  // 由来（2026-09-17 用户实测）：目录扫描面板切英文后 `保留200 / 保留403 / 目录[r] / 其他[0]`
  // 仍是中文，而语言文件里这些键的英文值都对。根因是
  //   const statusCodeLabels = { '200': t('PathScan.Preset.Keep200'), … }   // setup 求值一次
  // —— `t()` 的结果被**固定在普通对象**里，运行期切语言不重算。同 3.154.4「模块级常量别存译文」。
  // 判据（两处都踩过）：① 只看**顶格**声明（缩进的多在函数体里，每次调用重算是响应式的）；
  // ② 必须支持**跨行**字面量（`const M = {` 换行后才是 `'k': t('…')`，只扫声明行会漏掉真实案例）。
  const offenders: string[] = [];
  const walkVue = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name);
      if (statSync(full).isDirectory()) { walkVue(full); continue; }
      if (!/\.vue$/.test(name) || name.includes('.bak')) continue;
      const src = readFileSync(full, 'utf8');
      const m = src.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
      if (!m) continue;
      const base = src.slice(0, src.indexOf(m[1])).split(String.fromCharCode(10)).length;
      const body = m[1].split(String.fromCharCode(10));
      for (let i = 0; i < body.length; i++) {
        const line = body[i];
        if (/^[ \t]/.test(line)) continue;                                   // 只看顶格
        const t = line.trim();
        if (t.startsWith('//') || t.startsWith('*') || t.startsWith('/*')) continue;
        // 赋值直接给到字面量（`const M[: T] = {` / `= [`），排除函数（`= (…) => {`）
        const m2 = t.match(/^(?:export\s+)?const\s+([A-Za-z_$][\w$]*)\s*[:=][\s\S]*?=\s*([{[])\s*$/);
        if (!m2) continue;
        if (/\b(computed|ref|reactive|shallowRef)\s*[<(]/.test(t)) continue;
        let depth = 0, span = '';
        for (let j = i; j < body.length && j < i + 200; j++) {
          span += body[j] + String.fromCharCode(10);
          for (const ch of body[j]) { if (ch === '{' || ch === '[') depth++; else if (ch === '}' || ch === ']') depth--; }
          if (depth <= 0) break;
        }
        if (/(?<![\w.$])t{1,2}\s*\(/.test(span.replace(/^\s*const[^\n]*\n/, ''))) {
          offenders.push(`${pathMod.relative(p('..'), full)}:${base + i} (${m2[1]})`);
        }
      }
    }
  };
  walkVue(p('../src/components'));
  assert.deepEqual(offenders, [],
    '以下常量把 t() 结果固定住了（切语言不重译，应包成 computed 或改存 labelKey）:\n' + offenders.join('\n'));
});

// ───────────────── ⑬.1 模块顶层求值（比上面更严重：直接显示原始 key） ─────────────────
//
// 由来（2026-09-19 用户实测）：代码审计结果的判定 chip 一直显示 `CaDedup.NotSucceeded` /
// `CaDedup.Verdict.PocShort` 两个**原始 key**（同表其余项当时还是硬编码中文，所以只有被"翻译过"的
// 那两项露馅）。根因是 `.ts` 工具模块里的**模块级映射表**：
//   const VERDICT_SHORT = { 'v-poc': tt('CaDedup.Verdict.PocShort'), … }
// 而 `src/main.ts` 的 import 顺序是 `App.vue`（第 2 行）**先于** `./i18n`（第 4 行），
// ESM 深度优先求值 ⇒ 这些模块在 `src/i18n/index.ts` 末尾 `setTranslator()` 注入**之前**求值，
// `tt()` 里的翻译器还是 null ⇒ **返回 key 本身**并被永久冻结（不是竞态，是确定的）。
//
// 上一版护栏（上面那条）为什么漏掉它 —— 两个盲点，本用例补齐：
//   ① 只扫 `.vue`，`.ts` 工具模块完全不看（而 `tt()` 恰恰是为 `.ts` 引入的）；
//   ② 正则要求 `const X: T = {` 这种**带类型标注**的写法，`const X = {` 与 `const X = [` 直接不匹配。
// 这里改用 TypeScript 编译器 AST：只要 `t()/tt()` 调用的**最近函数式祖先不存在**（即模块顶层求值），
// 就是违规 —— 与文件类型、是否有类型标注、是否跨行全部无关。
//
// 两种严重度分开对待（本用例只对**严重的那一种**失败）：
//   · `.ts` 工具模块 → 模块顶层在 **import 时**求值，早于 `setTranslator()` ⇒ **界面直接显示原始 key**
//     且永久冻结。**必须失败**（用户实测的事故就是这一类）。
//   · `.vue` `<script setup>` 顶层 → 该处代码在 **setup 里**执行，`useI18n()` 的 `t` 已可用 ⇒
//     首次挂载文案正确，只是**切语言不重译**（与上一条护栏同类，严重度低得多）。
//     2026-09-19 已把当时遗留的 39 处全部清理（改为 computed / getter / 函数 / onMounted 初始化），
//     因此两类现在**一并不允许**（清理前这里只做 diagnostic，容易再次堆积）。
test('全项目：模块顶层不得求值 t()/tt()（.ts 会显示原始 key，.vue 切语言不重译）', () => {
  const ts = require_('typescript');
  const offenders: string[] = [];

  const scan = (file: string) => {
    let src = readFileSync(file, 'utf8');
    let baseLine = 0;
    const isVue = file.endsWith('.vue');
    if (isVue) {
      const m = src.match(/<script[^>]*>([\s\S]*?)<\/script>/);
      if (!m) return;
      baseLine = src.slice(0, src.indexOf(m[1])).split(String.fromCharCode(10)).length - 1;
      src = m[1];
    }
    const sf = ts.createSourceFile(file, src, ts.ScriptTarget.ES2022, true);
    const visit = (node: any) => {
      if (ts.isCallExpression(node)) {
        const callee = node.expression;
        const name = ts.isIdentifier(callee) ? callee.text : null;
        if (name === 't' || name === 'tt') {
          let p2 = node.parent;
          let inFunction = false;
          while (p2) {
            if (ts.isFunctionLike(p2) || ts.isClassDeclaration(p2)) { inFunction = true; break; }
            p2 = p2.parent;
          }
          if (!inFunction) {
            const { line } = sf.getLineAndCharacterOfPosition(node.getStart(sf));
            const arg = node.arguments[0]?.getText?.(sf) ?? '?';
            offenders.push(`${pathMod.relative(p('..'), file)}:${baseLine + line + 1}  ${name}(${arg})`);
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  };

  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      const full = pathMod.join(dir, name);
      if (statSync(full).isDirectory()) { walk(full); continue; }
      if (!/\.(ts|vue)$/.test(name) || name.includes('.bak')) continue;
      scan(full);
    }
  };
  walk(p('../src/components'));

  assert.deepEqual(offenders, [],
    '以下位置在**模块/setup 顶层**求值 t()/tt()：\n' +
    '· `.ts` 模块：`src/main.ts` 先 import App.vue、后 import ./i18n，故在 setTranslator() 注入前求值\n' +
    '  → 拿到**原始 key** 并被永久冻结（界面直接显示 `Xxx.Yyy`）。\n' +
    '· `.vue` <script setup> 顶层：首次挂载正确，但**切语言不重译**。\n' +
    '修法：包成 `computed(...)`；对象需保持可变时用 **getter**（`get name() { return t(\'K\') }`）；\n' +
    '或在 `onMounted` 里初始化。\n' + offenders.join('\n'));
});

// ───────────────── 脚本侧 t 遮蔽（i18n 翻译函数被参数/局部变量顶掉） ─────────────────
//
// 由来（2026-09-18 用户实测）：AiAgentPanel 的 loadScopeWorkflows 批量拉会话历史时抛
//   TypeError: t is not a function   at sessionName
// —— `sessionName(t: AiTaskRecord)` 的**参数名叫 t**，把 setup 里 `const { t } = useI18n()`
//    拿到的翻译函数遮蔽了：函数体内 `t('AiAgent.Page.CaAnalyzePoc')` 实际是在"调用一条会话记录"。
// 同一形态全项目共 **17 处 / 7 个文件**（AiAgentPanel 9：sessionName / taskLevelGroupKey /
// durationText / triggerLabel / triggerClass / eventTag / failureInfo / deleteSession / copyBubble；
// CodeAuditResultPanel 2：submitBuildPoc / copyText；Overview 2：formatRelativeTime + 最新任务循环变量；
// AiHistoryModal 1：evTypeLabel；PluginStore 三文件各 1：targetLabel）。
// 构建过、vite 打包过、既有单测全绿 —— 只在对应代码路径被真正执行时才炸
// （本例只有"按任务/漏洞作用域看工作流"这条路径踩到，面板其余部分正常）。
// 上一条护栏管**模板侧**的裸 t()，本条管**脚本侧**的同名遮蔽：两条合起来才封住这个坑。
//
// 为什么非要有这条护栏：`vue-tsc` 只能抓到**有类型**的遮蔽（`t: AiTaskRecord` 之类会报
// TS2349/TS2448），而 `t` 被 `any` 推断出来时（`for (const t of d.RecentTasks)`）**类型检查全绿**
// —— 本次 Overview 那处就是靠这条护栏才捞出来的。

/** 该文件是否从 useI18n() 解构出 t（只有这类文件才存在"遮蔽"问题） */
function hasI18nT(src: string): boolean {
  return /\{[^}]*\bt\b[^}]*\}\s*=\s*useI18n\(\)/.test(src);
}

/** 参数表里是否有名为 t 的参数（按逗号粗切；类型里的逗号只会切出非 t 的名字，不影响判定） */
function hasTParam(params: string): boolean {
  return params.split(',').some((part) => part.trim().split(/[?:=]/)[0].trim() === 't');
}

/** 遮蔽声明：声明所在行 + 该行**声明之后**的剩余内容（t( 常与声明同行：`for (const t of xs) use(t('K'))`） */
interface ShadowDecl { line: number; rest: string }

/** 遮蔽声明：t 被当作参数、局部变量、循环变量或解构出来 */
function shadowDeclLines(lines: string[]): ShadowDecl[] {
  const out: ShadowDecl[] = [];
  lines.forEach((line, i) => {
    const code = line.trim();
    if (code.startsWith('//') || code.startsWith('*') || code.startsWith('/*')) return;
    // ① 参数表里有 t：箭头函数（含 .map((t) => …) 这类回调）与 function 声明都算
    const defs = [
      ...line.matchAll(/\(([^)]*)\)\s*(?::\s*[^=()]*)?=>/g),   // (t: X) => / (t) => / (a, t?) => 
      ...line.matchAll(/function\s+\w+\s*\(([^)]*)\)/g),        // function f(t)
    ];
    for (const m of defs) {
      if (hasTParam(m[1])) out.push({ line: i, rest: line.slice(m.index! + m[0].length) });
    }
    // ② 局部变量 / 循环变量：`const t = …`、`let t: Date = …`、`for (const t of …)`
    const local = /(?:const|let|var)\s+t\s*(?=[:=]|\bof\b|\bin\b)/.exec(line);
    // 自身是函数时（`const t = (k) => k`）不算遮蔽 i18n —— t 本来就是可调用的
    if (local && !/(?:const|let|var)\s+t\s*=\s*(?:async\s*)?\(/.test(line) && !/(?:const|let|var)\s+t\s*=\s*function/.test(line)) {
      out.push({ line: i, rest: line.slice(local.index + local[0].length) });
    }
    // ③ 从别处解构出的 t（useI18n 的那一行由 hasI18nT 放行，不在此处）
    const destr = /(?:const|let|var)\s*\{[^}]*\bt\b[^}]*\}\s*=/.exec(line);
    if (destr && !/=\s*useI18n\(\)/.test(line)) {
      out.push({ line: i, rest: line.slice(destr.index + destr[0].length) });
    }
  });
  return out;
}

/** 花括号配对取函数体（一行式箭头函数没有花括号，只取本行） */
function braceBody(lines: string[], from: number): { n: number; text: string }[] {
  const out: { n: number; text: string }[] = [];
  let depth = 0;
  let started = false;
  for (let j = from; j < lines.length && j < from + 500; j++) {
    out.push({ n: j + 1, text: lines[j] });
    for (const ch of lines[j]) {
      if (ch === '{') { depth++; started = true; } else if (ch === '}') depth--;
    }
    if (started && depth <= 0) break;
    if (!started && j === from && lines[j].includes('=>')) break;
  }
  return out;
}

/** 按缩进取作用域（同级语句也算 —— `const t = …` 之后的同缩进行仍在同一块里） */
function indentExtent(lines: string[], from: number): { n: number; text: string }[] {
  const indent = lines[from].search(/\S/);
  const out: { n: number; text: string }[] = [];
  for (let j = from + 1; j < lines.length; j++) {
    if (!lines[j].trim()) continue;                       // 空行不结束作用域
    if (lines[j].search(/\S/) < indent) break;
    out.push({ n: j + 1, text: lines[j] });
  }
  return out;
}

/** 去掉行尾 `//` 注释（注释里写 t('Key') 只是说明文字，不是调用；`http://` 前无空格故不受影响） */
function stripLineComment(line: string): string {
  // 注意 CRLF：JS 正则的 `.` 不匹配 \r，`.*$` 在行尾有 \r 时会整体匹配失败（本文件是 CRLF）
  return line.replace(/\r+$/, '').replace(/\s\/\/.*$/, '');
}

/** 该行里是否出现"调用被遮蔽的 t"（`$t(` / `props.t(` / `obj.t(` 不算） */
function callsShadowedT(text: string): boolean {
  const code = stripLineComment(text).trim();
  if (!code || code.startsWith('//') || code.startsWith('*') || code.startsWith('/*')) return false;
  return /(?<![\w.$])t\(/.test(code);
}

test('全项目：脚本里不得用 t 当参数/局部变量名（会遮蔽 i18n 的 t，抛 t is not a function）', () => {
  const offenders: string[] = [];
  for (const f of componentFiles) {
    const src = readFileSync(f, 'utf8');
    if (!hasI18nT(src)) continue;                          // 没拿到 i18n t 的文件不存在此问题
    const rel = pathMod.relative(p('..'), f).split(String.fromCharCode(92)).join('/');
    const lines = src.split(String.fromCharCode(10));
    for (const decl of shadowDeclLines(lines)) {
      // 有花括号的取函数体；否则（含 `for (const t of …)` 同行、`const t = …` 之后）按缩进取作用域
      const body = /=>|function\s+\w+\s*\(/.test(lines[decl.line])
        ? braceBody(lines, decl.line)
        : indentExtent(lines, decl.line);
      // 声明行本身要查"声明之后"的剩余内容，否则会漏掉同行调用
      const scopes = [{ n: decl.line + 1, text: decl.rest }, ...body.filter((x) => x.n !== decl.line + 1)];
      for (const { n, text } of scopes) {
        if (callsShadowedT(text)) { offenders.push(`${rel}:${n} (t 定义在 ${rel}:${decl.line + 1})`); break; }
      }
    }
  }
  assert.deepEqual(offenders, [],
    '以下位置把 i18n 的 t 遮蔽了（函数体内 t(...) 会炸或走错分支；参数请改名 rec/kind/targetKey，' +
    '局部变量请改名 s/dt/ide/row）:\n' + offenders.join('\n'));
});

// ───────────────── ③ 文案值必须是合法 vue-i18n 消息（防"@ / | / {} 未转义"回归） ─────────────────

/**
 * 由来（2026-09-19 真实事故）：`VulnWasm.Field.MetadataComment` 的值写成
 * 「漏洞元数据（写入 @meta 注释头）」，渲染 `VulnGoConfig.vue` 时控制台刷 `Message compilation error:
 * Invalid linked format`（每帧一次），且**文案被静默截断**成「漏洞元数据（写入 」。
 *
 * 原因：vue-i18n 把消息值当**模板**编译，`@` 是 linked message 前缀（`@:key` / `@.modifier:key`）、
 * `|` 是复数分隔符、`{}` 是插值 —— 这些字符出现在**普通文本**里必须转义成字面量：
 * `{'@'}` / `{'|'}` / `{'{}'}`（见 vue-i18n「Literal interpolation」）。
 *
 * 这里直接用 vue-i18n 内部的同一个编译器（`@intlify/message-compiler` 的 `baseCompile`）逐条编译
 * 两个语言包的全部叶子值：编译期报错的就是运行时必然报错并截断的。比正则扫 `@` 更准 ——
 * 合法的 linked message（`@:key`）不会被误伤，而 `{` 不配对之类的问题同样能抓到。
 *
 * 注意：转义只对**渲染进程**（vue-i18n）必要。主进程 `electron/eleMain/i18nMain.ts` 只把语言包
 * 原样交给渲染进程，不做二次查找，所以不存在「主进程把 {'@'} 当字面量显示出来」的问题。
 */
function leafMessages(pack: unknown, prefix = '', out: Array<[string, string]> = []): Array<[string, string]> {
  for (const [k, v] of Object.entries((pack as Record<string, unknown>) || {})) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) leafMessages(v, key, out);
    else if (typeof v === 'string') out.push([key, v]);
  }
  return out;
}

test('语言包文案值必须能被 vue-i18n 消息编译器编译（@ | {} 等字面量需转义）', () => {
  const broken: string[] = [];
  let scanned = 0;
  for (const [file, raw] of [['cn.json', cnRaw], ['en.json', enRaw]] as const) {
    for (const [key, msg] of leafMessages(JSON.parse(raw))) {
      scanned += 1;
      const errs: string[] = [];
      baseCompile(msg, { onError: (e: { message: string }) => errs.push(String(e.message).split('\n')[0]) });
      if (errs.length) broken.push(`${file}  ${key} = ${JSON.stringify(msg)}\n      → ${errs[0]}`);
    }
  }
  assert.ok(scanned > 3000, `扫到的文案值过少（${scanned}），语言包解析可能出错`);
  assert.deepEqual(broken, [],
    '以下文案值在 vue-i18n 里编译失败：运行时 `$t()` 会打印 Message compilation error，' +
    '并渲染出**被截断**的文本（`@` 之后整段丢失）。字面量请转义：`@`→{\'@\'}、`|`→{\'|\'}、花括号→{\'{\'}/{\'}\'}:\n' +
    broken.join('\n'));
});

