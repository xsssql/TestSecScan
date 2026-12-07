/**
 * SFC 完整性护栏（2026-09-16）
 *
 * 由来：上两轮我用脚本批量改 .vue 时引入过两类**静默**缺陷，都躲过了当时的构建验证：
 *   ① `AiAgentSettings.vue` 某行 `tip="…"` 属性被截断（引号未闭合）→ 模板解析失败；
 *   ② 同一文件里 `const apb = …` 被插入了两次 → "Identifier has already been declared"。
 * 二者后来才被 `vite build` 报出来，而**中间有一次 build 是绿的**（增量/缓存），
 * 说明"改完立刻跑一次 build"不足以兜住这类问题。
 *
 * 本护栏做两件便宜但有效的检查（不依赖 @vue/compiler-sfc 之外的任何东西）：
 *   A. 每个 .vue 都能被 SFC 解析器解析且模板能编译（等价于严格语法检查）；
 *   B. `<script setup>` 里没有**同名 `const` 重复声明**（脚本批量插入最典型的翻车形态）。
 *
 * 注意：这不是替代 `npx vite build`，而是把"模板/脚本语法坏了"提前成一条可复现的单测——
 * 尤其是脚本化改文件之后。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = new URL('../src', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');

function walk(dir: string, out: string[] = []): string[] {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    if (e.isDirectory()) {
      if (e.name !== 'node_modules' && e.name !== 'dist') walk(p, out);
    } else if (e.name.endsWith('.vue')) {
      out.push(p);
    }
  }
  return out;
}

const vueFiles = walk(SRC);

test('至少扫描到 .vue 文件（护栏自证能抓到东西）', () => {
  assert.ok(vueFiles.length > 20, `扫描到 ${vueFiles.length} 个 .vue，数量异常`);
});

test('每个 .vue 的模板都能编译（属性截断/标签错配会被这里抓到）', async () => {
  const { parse, compileTemplate } = await import('@vue/compiler-sfc');
  const bad: string[] = [];
  for (const f of vueFiles) {
    const src = readFileSync(f, 'utf8');
    const { descriptor, errors } = parse(src, { filename: f });
    if (errors.length) {
      bad.push(`${relative(SRC, f)}: SFC 解析错误 ${errors.map(e => String(e).slice(0, 80)).join('; ')}`);
      continue;
    }
    if (!descriptor.template) continue;
    const t = compileTemplate({ source: descriptor.template.content, filename: f, id: 'x' });
    if (t.errors.length) {
      bad.push(`${relative(SRC, f)}: 模板编译错误 ${t.errors.map(e => String(e).slice(0, 80)).join('; ')}`);
    }
  }
  assert.deepEqual(bad, [], '以下 .vue 的模板无法编译（多为属性引号未闭合/标签错配）:\n' + bad.join('\n'));
});

test('每个 .vue 的 script 都能通过 SFC 的绑定分析（重复声明/语法错会被这里抓到）', async () => {
  // 用**编译器的绑定分析**（compileScript）而不是自己写启发式。
  //
  // 为什么要换掉启发式：先用"2 空格缩进"匹配 → 100+ 条假阳性（不同函数里的同名局部变量）；
  // 改用"花括号深度维护作用域栈" → 仍然不可靠（模板里出现的 `<script` 字样会让
  // 截取区间从模板中间开始，报出 `</button>` 这种模板行上的"重复声明"）。
  // 而 `compileScript` 会直接抛出与打包器**完全一致**的错误
  // （实测：`Identifier 'apb' has already been declared.`），
  // 既不误报也不需要维护自己的解析逻辑。这一条正是本轮真实翻车的那个错误。
  const { parse, compileScript } = await import('@vue/compiler-sfc');
  const bad: string[] = [];
  for (const f of vueFiles) {
    const src = readFileSync(f, 'utf8');
    const { descriptor, errors } = parse(src, { filename: f });
    if (errors.length) continue; // 模板/SFC 解析问题已由上一个用例报出，避免重复噪声
    if (!descriptor.scriptSetup && !descriptor.script) continue;
    try {
      compileScript(descriptor, { id: 'x' });
    } catch (e) {
      const msg = String((e as Error)?.message || e).split('\n')[0]
      bad.push(`${relative(SRC, f)}: ${msg}`);
    }
  }
  assert.deepEqual(bad, [], '以下 .vue 的 script 无法通过编译（重复声明/语法错误）:\n' + bad.join('\n'));
});

// ───────────────── C. Vue API 用了但没 import（静默运行时崩溃） ─────────────────
/**
 * 由来（2026-09-17，我自己刚踩）：把 `TreeComponent.vue` 的演示数据从 `ref([...])` 改成
 * `computed(() => [...])` 时**忘了往 `import { … } from "vue"` 里加 `computed`** ——
 * `npx vite build` **照样绿**（打包不做标识符解析），单测也全绿，真机上一点那个菜单就
 * `ReferenceError: computed is not defined`。这类"漏 import 的 Vue API"是脚本化改文件的高频翻车形态，
 * 故补一条源码级护栏：**用到了这些 API 就必须在同一文件的 vue import 里出现**。
 */
test('每个 .vue 用到的 Vue API 必须在 vue import 里（防漏 import 的运行时崩溃）', () => {
  const VUE_APIS = [
    'computed', 'watch', 'watchEffect', 'nextTick', 'reactive', 'ref', 'toRef', 'toRefs',
    'onMounted', 'onUnmounted', 'onBeforeUnmount', 'onBeforeMount', 'onActivated', 'onDeactivated',
    'provide', 'inject', 'markRaw', 'shallowRef', 'triggerRef', 'defineAsyncComponent', 'readonly',
  ];
  const bad: string[] = [];
  for (const f of walk(SRC)) {
    const src = readFileSync(f, 'utf8');
    const setup = src.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
    if (!setup) continue;
    const body = setup[1];
    // 该文件从 'vue' import 进来的名字集合
    const imported = new Set<string>();
    for (const m of body.matchAll(/import\s*\{([^}]*)\}\s*from\s*['"]vue['"]/g)) {
      for (const part of m[1].split(',')) {
        const name = part.trim().split(/\s+as\s+/).pop()!.trim();
        if (name) imported.add(name);
      }
    }
    for (const api of VUE_APIS) {
      // 用作**调用**才算用到（`const computed = 1` 这类赋值不算）。
      // 用字符类而非 \w/\s：反斜杠在多层字符串（heredoc / JSON）里容易被吃掉。
      const used = new RegExp('(?<![A-Za-z0-9_$.])' + api + '[ \t]*[(]').test(body);
      if (used && !imported.has(api)) bad.push(`${relative(SRC, f)}: 用到 ${api}() 但未从 'vue' import`);
    }
  }
  assert.deepEqual(bad, [], '以下 .vue 漏 import Vue API（真机会 ReferenceError）:\n' + bad.join('\n'));
});

// ───────────────── D. setup 期立即求值撞上"声明在后"的 TDZ ─────────────────
/**
 * 由来（2026-10-12，真机崩溃）：打开 GUI「AI 渗透代理 > 提示词组配置」直接抛
 *   `Uncaught (in promise) ReferenceError: Cannot access 'sourceFilter' before initialization`
 *   at ComputedRefImpl.fn (PromptGroupTab.vue:422)
 *   at ComputedRefImpl.fn (PromptGroupTab.vue:438)   ← totalPages
 *   at watch$1 (…doWatch)                            ← watch(totalPages, …)
 *
 * 根因：**`watch(source, cb)` 在 setup 期就会先跑一遍 getter**（取 oldValue 当比较基准），
 * 所以 `watch(totalPages, …)` 会把 `totalPages → filteredGroups → sourceFilter` 整条链**立即求值**；
 * 而 PromptGroupTab.vue 把 `sourceFilter / langFilter / cloudOnlyGroups / flagOf / isCloudOnly /
 * missingLangsOf` 全声明在这些 computed **下面** ⇒ 撞上尚未初始化的 `const` ⇒ TDZ 崩溃。
 * （同族的 SkillLibTab.vue 顺序是对的，两份文件是复制粘贴的兄弟 ⇒ 属"抄漏了一段"。）
 *
 * 为什么构建与既有护栏都放过它：`vite build` 只剥类型不做运行期语义检查、`tsc` 不解析 `.vue`、
 * 上面 A/B/C 三条只管语法与 import ⇒ **声明顺序无人管**。这与 `importIntegrity`（漏 import 值）、
 * 上面 C 条（漏 import Vue API）是同一族"运行期才爆"的坑 ⇒ 按同一思路补源码级护栏。
 *
 * 判据（只报真会崩的形态，避免噪音）：
 *   1. 只看"setup 期立即求值"的入口：`watchEffect(fn)`、`watch(箭头函数, cb)`、
 *      `watch(computed, cb)`、`watch([computed, …], cb)`。
 *      普通 computed 只被模板/回调使用 ⇒ 那时 setup 早已跑完，不报；
 *   2. 被求值的代码里引用了**同一个 `<script setup>` 内声明行号更靠后**的 `const/let/class`；
 *      `function` 声明会提升（用在其声明之前合法）⇒ 不算命中（实测这条排掉了唯一一处假阳性）；
 *   3. computed → computed 的引用链**递归跟进**（事故链路正是 totalPages → filteredGroups → sourceFilter）。
 *
 * 已知盲区（刻意不覆盖）：① 同名局部变量遮蔽（函数体内的 `const x` 会与顶层重名）可能产生假阳性，
 * 当前全量 src 为 0 命中、无噪音；② `.ts`（composable）里的同类倒置不在本条范围；
 * ③ 非 `watch/watchEffect` 的其它 setup 期求值入口（如顶层直接 `someComputed.value`）不覆盖。
 */
interface TdzHit { site: number; target: string; ref: string; declLine: number }

/** 把注释/字符串/模板串替换成**等长空格**（保留下标，才能把下标映射回真实行号） */
function blankLiterals(text: string): string {
  return text
    .replace(/\/\*[\s\S]*?\*\//g, (s) => s.replace(/[^\n]/g, ' '))
    .replace(/(^|[^:])[/]{2}[^\n]*/g, (s, p1: string) => p1 + ' '.repeat(s.length - p1.length))
    .replace(/'(?:[^'\\\n]|\\.)*'/g, (s) => ' '.repeat(s.length))
    .replace(/"(?:[^"\\\n]|\\.)*"/g, (s) => ' '.repeat(s.length))
    .replace(/`(?:[^`\\]|\\.)*`/g, (s) => ' '.repeat(s.length));
}

/** 从 openIdx 处的 '(' 起配平，取括号内内容 */
function balancedBody(text: string, openIdx: number): string {
  let depth = 0;
  for (let i = openIdx; i < text.length; i++) {
    const c = text[i];
    if (c === '(') depth++;
    else if (c === ')') { depth--; if (depth === 0) return text.slice(openIdx + 1, i); }
  }
  return text.slice(openIdx + 1);
}

/** 取最外层第一个实参（按逗号切，各类括号配平） */
function firstArgOf(body: string): string {
  let depth = 0;
  for (let i = 0; i < body.length; i++) {
    const c = body[i];
    if ('([{'.includes(c)) depth++;
    else if (')]}'.includes(c)) depth--;
    else if (c === ',' && depth === 0) return body.slice(0, i);
  }
  return body;
}

const TDZ_SKIP = new Set([
  'const', 'let', 'var', 'function', 'class', 'return', 'if', 'else', 'for', 'of', 'in', 'new',
  'typeof', 'await', 'async', 'true', 'false', 'null', 'undefined', 'this', 'try', 'catch',
  'watch', 'watchEffect', 'computed',
]);

/** 扫一个 .vue 源码，返回 setup 期 TDZ 命中（行号 = 文件绝对行号） */
function scanSetupTdz(raw: string): TdzHit[] {
  const m = raw.match(/<script setup[^>]*>([\s\S]*?)<\/script>/);
  if (!m) return [];
  const offset = raw.indexOf(m[1]);
  const script = m[1];
  const mk = blankLiterals(script);
  const lineOf = (idx: number): number => raw.slice(0, offset + idx).split('\n').length;

  // 顶层声明（行首无缩进）：只有 const/let/var/class 有 TDZ
  const declLine = new Map<string, number>();
  const computedAt = new Map<string, number>();
  for (const d of mk.matchAll(/^(?:const|let|var|function|class)\s+([A-Za-z_$][\w$]*)/gm)) {
    const name = d[1];
    if (/^(?:const|let|var|class)\b/.test(d[0]) && !declLine.has(name)) declLine.set(name, lineOf(d.index));
    const rest = mk.slice(d.index + d[0].length, d.index + d[0].length + 60);
    if (/^\s*(?::[^=]+)?=\s*computed\b/.test(rest) && !computedAt.has(name)) computedAt.set(name, d.index);
  }

  const hits: TdzHit[] = [];
  const bodyOf = (name: string): string => {
    const src = mk.slice(computedAt.get(name)!);
    const cIdx = src.indexOf('computed');
    return balancedBody(src, src.indexOf('(', cIdx));
  };
  // 收集 text 里的标识符：声明更靠后的记为命中；遇到 computed 继续跟进其 body
  const collect = (text: string, site: number, target: string, seen: Set<string>): void => {
    for (const id of text.matchAll(/[A-Za-z_$][\w$]*/g)) {
      const ref = id[0];
      if (TDZ_SKIP.has(ref) || ref === target) continue;
      const dl = declLine.get(ref);
      if (dl !== undefined && dl > site) hits.push({ site, target, ref, declLine: dl });
      if (computedAt.has(ref) && !seen.has(ref)) { seen.add(ref); collect(bodyOf(ref), site, target, seen); }
    }
  };

  for (const w of mk.matchAll(/\b(watch|watchEffect)\s*\(/g)) {
    const kind = w[1];
    const pIdx = mk.indexOf('(', w.index + kind.length);
    const body = balancedBody(mk, pIdx);
    const firstArg = firstArgOf(body);
    const site = lineOf(w.index);
    const target = `${kind}(${firstArg.trim().slice(0, 40)})`;
    if (kind === 'watchEffect') {
      collect(firstArg, site, target, new Set());
      continue;
    }
    const fa = firstArg.trim();
    if (/^[A-Za-z_$][\w$]*$/.test(fa) && computedAt.has(fa)) collect(bodyOf(fa), site, target, new Set([fa]));
    else if (/^\[/.test(fa)) {
      // 数组形式：只看其中的 computed（数组元素在 setup 期同样会被求值）
      for (const id of fa.matchAll(/[A-Za-z_$][\w$]*/g)) {
        if (computedAt.has(id[0])) collect(bodyOf(id[0]), site, target, new Set([id[0]]));
      }
    } else if (/^(?:async\s*)?\(/.test(fa)) {
      // getter 函数形式：立即执行
      collect(fa, site, target, new Set());
    }
  }
  return hits;
}

test('TDZ 护栏自证：声明在后的 const 必须被抓到、顺序正确/函数提升不得误报', () => {
  const broken = `<template><div/></template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
const totalPages = computed(() => filteredGroups.value.length / pageSize)
const filteredGroups = computed(() => list.value.filter(x => x !== sourceFilter.value))
watch(totalPages, (n) => { page.value = n })
const list = ref<any[]>([])
const pageSize = 10
const sourceFilter = ref('all')
const page = ref(1)
</script>`;
  const hits = scanSetupTdz(broken);
  const refs = hits.map((h) => h.ref);
  for (const n of ['pageSize', 'sourceFilter', 'list']) {
    assert.ok(refs.includes(n), `必须抓到声明在 watch 之后的 '${n}'（拿到：${JSON.stringify(hits)}）`);
  }
  // 只出现在**回调**里的 `page` 不该报（回调是变更后才跑，那时 setup 早已结束）
  assert.ok(!refs.includes('page'), 'watch 回调里的引用不是 setup 期求值，不应报');

  const fine = `<template><div/></template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
const pageSize = 10
const sourceFilter = ref('all')
const list = ref<any[]>([])
const page = ref(1)
const filteredGroups = computed(() => list.value.filter(x => x !== sourceFilter.value))
const totalPages = computed(() => Math.max(1, Math.ceil(filteredGroups.value.length / pageSize)))
watch(totalPages, (n) => { if (page.value > n) page.value = n })
function helper(): string { return sourceFilter.value }  // function 声明会提升 ⇒ 合法
</script>`;
  assert.deepEqual(scanSetupTdz(fine), [], '顺序正确 + function 提升的写法不得误报');
});

test('每个 .vue 的 watch/watchEffect 不得引用声明在其后的 const/let/class（防 setup 期 TDZ 崩溃）', () => {
  const bad: string[] = [];
  for (const f of walk(SRC)) {
    const src = readFileSync(f, 'utf8');
    for (const h of scanSetupTdz(src)) {
      bad.push(
        `${relative(SRC, f)}: ${h.site} 行 ${h.target} 立即求值，但引用了声明在 ${h.declLine} 行的 '${h.ref}'`,
      );
    }
  }
  assert.deepEqual(
    bad,
    [],
    '以下 .vue 在 setup 期立即求值的链路里引用了尚未初始化的 const/let/class（真机会 '
      + '`ReferenceError: Cannot access … before initialization`）：\n' + bad.join('\n'),
  );
});

