/**
 * 漏洞名称 → 图标类型 单元测试（2026-09-13）
 * 覆盖「AI 面板历史任务第二层漏洞名称图标自动识别」：中文/英文/缩写关键字、优先级、兜底。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { vulnIconKind, vulnIconSvg, VULN_ICON_SVG } from '../src/components/js/utils/vulnIcon.ts';

test('vulnIconKind: 中文关键字', () => {
  assert.equal(vulnIconKind('SQL注入-联合注入'), 'sql');
  assert.equal(vulnIconKind('反射型XSS'), 'xss');
  assert.equal(vulnIconKind('未授权访问'), 'auth');
  assert.equal(vulnIconKind('任意文件读取'), 'upload');
  assert.equal(vulnIconKind('目录浏览'), 'info');
  assert.equal(vulnIconKind('命令执行'), 'rce');
  assert.equal(vulnIconKind('SSRF服务端请求伪造'), 'ssrf');
});

test('vulnIconKind: 英文/缩写关键字（多语言界面下同样命中）', () => {
  assert.equal(vulnIconKind('SQL Injection'), 'sql');
  assert.equal(vulnIconKind('Reflected XSS'), 'xss');
  assert.equal(vulnIconKind('Unauthorized Access'), 'auth');
  assert.equal(vulnIconKind('Arbitrary File Read'), 'upload');
  assert.equal(vulnIconKind('Directory Listing'), 'info');
  assert.equal(vulnIconKind('Remote Code Execution'), 'rce');
  assert.equal(vulnIconKind('Weak Password'), 'auth');
  assert.equal(vulnIconKind('JWT Token Bypass'), 'auth');
});

test('vulnIconKind: 优先级（更具体的类型先命中）', () => {
  // 同时含 XSS 与 SQLi → 命中 xss（xss 规则在 sql 之前）
  assert.equal(vulnIconKind('存储型XSS+SQLi'), 'xss');
  // CVE 编号最优先
  assert.equal(vulnIconKind('CVE-2021-44228 远程命令执行'), 'cve');
  // 反序列化归入 rce 类
  assert.equal(vulnIconKind('Java 反序列化漏洞'), 'rce');
});

test('vulnIconKind: 大小写不敏感 + 前后空格容错', () => {
  assert.equal(vulnIconKind('  sql Injection  '), 'sql');
  assert.equal(vulnIconKind('xSs'), 'xss');
});

test('vulnIconKind: 无法识别/空值 → generic 兜底', () => {
  assert.equal(vulnIconKind('某个未知漏洞名'), 'generic');
  assert.equal(vulnIconKind(''), 'generic');
  assert.equal(vulnIconKind(undefined), 'generic');
});

test('vulnIconSvg: 每种类型都有非空 SVG 内容，且 generic 可兜底', () => {
  for (const [kind, svg] of Object.entries(VULN_ICON_SVG)) {
    assert.ok(svg && svg.length > 10, `${kind} 的 SVG 内容不应为空`);
  }
  assert.equal(vulnIconSvg('SQL注入'), VULN_ICON_SVG.sql);
  // 未识别 → generic
  assert.equal(vulnIconSvg('???'), VULN_ICON_SVG.generic);
});
