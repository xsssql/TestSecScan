/**
 * 任务报告导出单元测试（2026-09-13）
 * 覆盖 Markdown / HTML / DOCX 三种导出：内容完整性、HTML 转义、DOCX 是否为合法 ZIP 容器。
 */
import { useCnTranslator } from './helpers/i18nTest.ts';
// 被测 .ts 模块的文案由 i18nText 的 tt() 取：单测里注入 cn 版翻译器，
// 让「断言中文值」的用例与中文环境下的实际渲染口径一致（必须排在被测模块之前）。
useCnTranslator();
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildMarkdownReport,
  buildHtmlReport,
  buildDocxReport,
  reportTitle,
  safeFileName,
} from '../src/components/js/utils/exportReport.ts';

const sample = {
  SessionId: 'ais-abc123456789',
  TaskIde: 'task-1',
  SessionTitle: 'ping.php未授权命令注入验证',
  VulnName: '未授权访问',
  TriggerType: '漏洞验证',
  Status: 'done',
  Conclusion: '确认 <script> 命令注入可执行',
  RiskConfirmed: true,
  Evidence: 'whoami -> root',
  ReportMarkdown: '## 验证过程\n\n- 发送 `http_request({...})`\n\n```\nGET /ping.php HTTP/1.1\n```',
  FinishTime: '2026-09-13 10:00:00',
  HttpExchanges: [{ Method: 'GET', URL: 'http://10.0.0.1/ping.php', StatusCode: 200, TimeMs: 12 }],
};

test('reportTitle: 优先会话名，回退漏洞名/会话ID', () => {
  assert.equal(reportTitle(sample), 'ping.php未授权命令注入验证');
  assert.equal(reportTitle({ VulnName: 'XSS' }), 'XSS');
  assert.equal(reportTitle({ SessionId: 'ais-1' }), 'ais-1');
});

test('buildMarkdownReport: 含标题/结论/证据/正文/HTTP 交互', () => {
  const md = buildMarkdownReport(sample);
  assert.match(md, /^# ping\.php未授权命令注入验证/);
  assert.match(md, /## 结论/);
  assert.match(md, /确认 <script> 命令注入可执行/);
  assert.match(md, /## 关键证据/);
  assert.match(md, /## 报告正文/);
  assert.match(md, /## HTTP 交互（1）/);
  assert.match(md, /ping\.php → HTTP 200/);
});

test('buildHtmlReport: 自包含 HTML 且原始标签被转义', () => {
  const html = buildHtmlReport(sample);
  assert.match(html, /^<!DOCTYPE html>/);
  assert.match(html, /<meta charset="utf-8">/);
  assert.ok(!html.includes('<script>'), '结论里的原始 <script> 必须被转义');
  assert.match(html, /&lt;script&gt;/);
  assert.match(html, /确认真实可利用/);
});

test('buildDocxReport: 产出合法 ZIP 容器（PK 头 + 必需部件）', () => {
  const bytes = buildDocxReport(sample);
  assert.ok(bytes instanceof Uint8Array);
  // ZIP local file header 签名 PK\x03\x04
  assert.equal(bytes[0], 0x50);
  assert.equal(bytes[1], 0x4b);
  assert.equal(bytes[2], 0x03);
  assert.equal(bytes[3], 0x04);
  const text = new TextDecoder().decode(bytes);
  for (const part of ['[Content_Types].xml', '_rels/.rels', 'word/document.xml', 'w:document']) {
    assert.ok(text.includes(part), `docx 应包含 ${part}`);
  }
  // 结尾应为 ZIP end of central directory 签名 PK\x05\x06
  const n = bytes.length;
  assert.equal(bytes[n - 22], 0x50);
  assert.equal(bytes[n - 21], 0x4b);
  assert.equal(bytes[n - 20], 0x05);
  assert.equal(bytes[n - 19], 0x06);
});

test('safeFileName: 去掉非法字符并附扩展名', () => {
  assert.equal(safeFileName('a/b:c*d?e', '.md'), 'a_b_c_d_e.md');
  assert.equal(safeFileName('', '.docx'), 'AI任务报告.docx');
});
