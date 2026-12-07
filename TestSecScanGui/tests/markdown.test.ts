/**
 * Markdown 渲染单元测试（2026-09-13）
 * 覆盖扫描结果「AI 验证详情」报告的渲染：标题/列表/代码块/行内代码/加粗/转义。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { renderMarkdown } from '../src/components/js/utils/markdown.ts';

test('renderMarkdown: 空输入返回空串', () => {
  assert.equal(renderMarkdown(''), '');
});

test('renderMarkdown: 标题按层级渲染', () => {
  const html = renderMarkdown('# 验证结论\n### 细节');
  assert.match(html, /<h1>验证结论<\/h1>/);
  assert.match(html, /<h3>细节<\/h3>/);
});

test('renderMarkdown: 无序列表合并为一个 ul', () => {
  const html = renderMarkdown('- 第一项\n- 第二项');
  assert.equal((html.match(/<ul>/g) || []).length, 1);
  assert.equal((html.match(/<li>/g) || []).length, 2);
  assert.match(html, /<li>第一项<\/li>/);
});

test('renderMarkdown: 代码块保留内容且不被当作段落', () => {
  const html = renderMarkdown('```\nGET /ping.php?host=|whoami\n```');
  assert.match(html, /<pre class="md-code"><code>/);
  assert.match(html, /GET \/ping\.php\?host=\|whoami/);
  assert.ok(!html.includes('<p>GET'), '代码块内容不应被包成段落');
});

test('renderMarkdown: 行内代码与加粗', () => {
  const html = renderMarkdown('命中 `ping.php` 的 **host** 参数');
  assert.match(html, /<code>ping\.php<\/code>/);
  assert.match(html, /<strong>host<\/strong>/);
});

test('renderMarkdown: HTML 被转义（防报告内容注入）', () => {
  const html = renderMarkdown('<script>alert(1)</script>');
  assert.ok(!html.includes('<script>'), '原始标签必须被转义');
  assert.match(html, /&lt;script&gt;/);
});
