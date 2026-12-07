/**
 * 代码审计结果面板：命中区间 + 行内高亮 单元测试（2026-09-13）
 * 覆盖：精确匹配、遮蔽退化（token 逐个匹配）、区间合并、token 着色、mark 包裹、HTML 转义。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  findHitRanges,
  highlightCodeLine,
  mergeRanges,
  escHtml,
  cmModeForLanguage,
  languageFromPath,
  cmStyleToClass,
  segmentsToLineHtml,
  type CodeSeg,
} from '../src/components/js/utils/codeHighlight.ts';

test('mergeRanges: 重叠/相邻区间合并', () => {
  assert.deepEqual(mergeRanges([[5, 10], [8, 12]]), [[5, 12]]);
  assert.deepEqual(mergeRanges([[5, 10], [10, 14]]), [[5, 14]]);
  assert.deepEqual(mergeRanges([[8, 10], [1, 3]]), [[1, 3], [8, 10]]);
  assert.deepEqual(mergeRanges([]), []);
});

test('escHtml: 转义 & < >（保留引号，避免破坏代码可读性）', () => {
  assert.equal(escHtml('a & b < c > d'), 'a &amp; b &lt; c &gt; d');
  assert.equal(escHtml('"x"'), '"x"');
});

test('findHitRanges: 整段精确匹配（含多次出现）', () => {
  const line = 'db.query(sql); db.query(sql);';
  assert.deepEqual(findHitRanges(line, 'db.query'), [[0, 8], [15, 23]]);
});

test('findHitRanges: 多行命中片段按行切分后仍能匹配', () => {
  assert.deepEqual(findHitRanges('  system($cmd);', 'system($cmd)'), [[2, 14]]);
});

test('findHitRanges: 遮蔽退化——整段匹配失败时按标识符 token 逐个匹配', () => {
  // 引擎匹配发生在"字符串被遮蔽为空白"的文本上：MatchText 里原来字符串的位置是空格，
  // 与原始行不一致 → 整段匹配失败，应退化为 system / cmd 两个 token 匹配。
  const line = 'system("id " + $cmd);';
  const seg = 'system(     + $cmd)';
  const rs = findHitRanges(line, seg);
  assert.deepEqual(rs, [[0, 6], [15, 19]]);
});

test('findHitRanges: 空/过短片段返回空区间（不误高亮）', () => {
  assert.deepEqual(findHitRanges('abc', ''), []);
  assert.deepEqual(findHitRanges('abc', 'a'), []);
  assert.deepEqual(findHitRanges('abc', ' x '), []);
});

test('highlightCodeLine: 无命中区间时仅 token 着色', () => {
  const html = highlightCodeLine('return foo(1); // 注释');
  assert.match(html, /<span class="tok-kw">return<\/span>/);
  assert.match(html, /<span class="tok-num">1<\/span>/);
  assert.match(html, /<span class="tok-comment">\/\/ 注释<\/span>/);
  assert.doesNotMatch(html, /tok-hit/);
});

test('highlightCodeLine: 命中区间叠加 mark（按 token 切分，相邻 mark 视觉连续）', () => {
  // 在 system($cmd) 上标命中：system( 是关键字外的标识符，$cmd 是变量
  const line = 'system($cmd);';
  const ranges = findHitRanges(line, 'system($cmd)');
  const html = highlightCodeLine(line, ranges);
  assert.match(html, /<mark class="tok-hit">system<\/mark>/);
  assert.match(html, /<mark class="tok-hit">\$cmd<\/mark>/);
  assert.match(html, /;$/);
  // 整行被命中区间覆盖，不应残留未标记的裸文本 token
  assert.doesNotMatch(html, /<span class="tok-string">/);
});

test('highlightCodeLine: 命中片段落在字符串内也能高亮（字符串 token 被切成多段）', () => {
  const line = 'echo "select * from users";';
  const html = highlightCodeLine(line, [[6, 12]]);
  assert.match(html, /<span class="tok-string">"<\/span><mark class="tok-hit">select<\/mark>/);
  assert.match(html, /<span class="tok-string"> \* from users"<\/span>/);
});

test('highlightCodeLine: 转义尖括号，避免 v-html 注入', () => {
  const line = 'a = "<script>alert(1)</script>";';
  const html = highlightCodeLine(line, []);
  assert.doesNotMatch(html, /<script>/);
  assert.match(html, /&lt;script&gt;/);
});

// ---- 多语言高亮（2026-09-13：CodeMirror runMode 接入后新增的纯逻辑） ----

test('cmModeForLanguage: 覆盖审计规则库语言与常见 Web 语言', () => {
  assert.equal(cmModeForLanguage('php'), 'php');
  assert.equal(cmModeForLanguage('js-ts'), 'javascript');
  assert.equal(cmModeForLanguage('html'), 'htmlmixed');
  assert.equal(cmModeForLanguage('xml'), 'xml');
  assert.equal(cmModeForLanguage('java'), 'text/x-java');
  assert.equal(cmModeForLanguage('go'), 'go');
  assert.equal(cmModeForLanguage('python'), 'python');
  assert.equal(cmModeForLanguage('csharp'), 'text/x-csharp');
  assert.equal(cmModeForLanguage('c'), 'text/x-csrc');
  assert.equal(cmModeForLanguage('cpp'), 'text/x-c++src');
  assert.equal(cmModeForLanguage('sql'), 'sql');
  assert.equal(cmModeForLanguage('css'), 'css');
  assert.deepEqual(cmModeForLanguage('json'), { name: 'javascript', json: true });
  assert.equal(cmModeForLanguage('http'), 'message/http', 'HTTP 报文（AI 构建的 POC 报文高亮用）');
  assert.equal(cmModeForLanguage('未知语言'), undefined);
});

test('cmStyleToClass: HTTP 报文模式样式映射（头字段 / 请求行 URL / 状态码）', () => {
  assert.equal(cmStyleToClass('atom'), 'tok-attr', 'HTTP 头字段名（同 JS 字面量）');
  assert.equal(cmStyleToClass('string-2'), 'tok-string', 'HTTP 请求行 URL');
  assert.equal(cmStyleToClass('positive'), 'tok-ok', 'HTTP 2xx');
  assert.equal(cmStyleToClass('negative'), 'tok-err', 'HTTP 4xx/5xx');
});

test('languageFromPath: 按扩展名识别（优先于规则语言）', () => {
  assert.equal(languageFromPath('templates/index.html'), 'html');
  assert.equal(languageFromPath('a/b/ping.php'), 'php');
  assert.equal(languageFromPath('app.js'), 'javascript');
  assert.equal(languageFromPath('x.tsx'), 'js-ts');
  assert.equal(languageFromPath('styles/site.css'), 'css');
  assert.equal(languageFromPath('data.yml'), 'yaml');
  assert.equal(languageFromPath('noext'), '');
});

test('cmStyleToClass: CodeMirror 样式名映射到面板类名', () => {
  assert.equal(cmStyleToClass('keyword'), 'tok-kw');
  assert.equal(cmStyleToClass('string-2'), 'tok-string');
  assert.equal(cmStyleToClass('tag'), 'tok-tag');
  assert.equal(cmStyleToClass('attribute'), 'tok-attr');
  assert.equal(cmStyleToClass('comment'), 'tok-comment');
  assert.equal(cmStyleToClass('keyword cm-error'), 'tok-kw', '多类名取首个');
  assert.equal(cmStyleToClass(''), '');
  assert.equal(cmStyleToClass('unknown-style'), '');
});

test('segmentsToLineHtml: token 着色 + 命中区间包 mark', () => {
  const line = 'echo $_GET["x"];';
  // 模拟 CodeMirror 分词结果
  const segs: CodeSeg[] = [
    { text: 'echo', cls: 'tok-kw' },
    { text: ' $_GET', cls: 'tok-var' },
    { text: '["x"];', cls: '' },
  ];
  // 命中 "echo"（0..4）
  const html = segmentsToLineHtml(line, segs, [[0, 4]]);
  assert.ok(html.includes('<mark class="tok-hit">echo</mark>'), '命中区间应包 mark');
  assert.ok(html.includes('<span class="tok-var">'), '非命中 token 应保留类名');
  assert.ok(!html.includes('<span class="tok-kw">echo</span>'), '命中处不再输出普通 span');
});

test('segmentsToLineHtml: 命中跨多个 token 时逐段包 mark', () => {
  const line = 'shell_exec($cmd)';
  const segs: CodeSeg[] = [
    { text: 'shell_exec', cls: 'tok-def' },
    { text: '($cmd)', cls: '' },
  ];
  const html = segmentsToLineHtml(line, segs, [[6, 10]]); // 命中 "exec"
  assert.ok(html.includes('<span class="tok-def">shell_</span>'), '命中前后同 token 应拆分');
  assert.ok(html.includes('<mark class="tok-hit">exec</mark>'));
});

test('segmentsToLineHtml: 无 token 时回退通用分词（HTML 转义仍生效）', () => {
  const html = segmentsToLineHtml('<a href="x">', [], []);
  assert.ok(html.includes('&lt;a'), '尖括号应转义');
  assert.ok(html.includes('tok-string'), '字符串仍应由通用分词着色');
});

test('segmentsToLineHtml: token 未覆盖整行时补齐剩余原文', () => {
  const line = 'abcdef';
  const html = segmentsToLineHtml(line, [{ text: 'abc', cls: 'tok-kw' }], []);
  assert.ok(html.includes('def'), '剩余原文应补齐输出');
});
