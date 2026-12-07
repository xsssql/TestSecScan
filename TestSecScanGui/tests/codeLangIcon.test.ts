/**
 * 源文件 → 语言图标判定 单元测试（2026-09-13）
 * 覆盖代码审计结果面板左树文件节点的语言徽标：扩展名映射、大小写、路径/多点文件名、兜底。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { codeLangKind, codeLangLabel, fileExt } from '../src/components/js/utils/codeLangIcon.ts';

test('fileExt: 常规/路径/反斜杠/无扩展名/隐藏文件', () => {
  assert.equal(fileExt('a.php'), 'php');
  assert.equal(fileExt('web/admin/Login.JAVA'), 'java');
  assert.equal(fileExt('web\\src\\Main.CS'), 'cs');
  assert.equal(fileExt('archive.tar.gz'), 'gz');
  assert.equal(fileExt('Makefile'), '');
  assert.equal(fileExt('.gitignore'), '');
  assert.equal(fileExt('trailing.'), '');
});

test('codeLangKind: 主要语言扩展名', () => {
  assert.equal(codeLangKind('index.php'), 'php');
  assert.equal(codeLangKind('UserController.java'), 'java');
  assert.equal(codeLangKind('app.js'), 'js');
  assert.equal(codeLangKind('Panel.vue'), 'js');
  assert.equal(codeLangKind('types.ts'), 'ts');
  assert.equal(codeLangKind('main.py'), 'python');
  assert.equal(codeLangKind('server.go'), 'go');
  assert.equal(codeLangKind('Startup.cs'), 'csharp');
  assert.equal(codeLangKind('util.cpp'), 'cpp');
  assert.equal(codeLangKind('header.h'), 'cpp');
  assert.equal(codeLangKind('routes.rb'), 'ruby');
  assert.equal(codeLangKind('index.html'), 'html');
  assert.equal(codeLangKind('theme.scss'), 'css');
  assert.equal(codeLangKind('schema.sql'), 'sql');
  assert.equal(codeLangKind('deploy.sh'), 'shell');
  assert.equal(codeLangKind('settings.yaml'), 'config');
});

test('codeLangKind: 大小写不敏感 + 未知兜底 generic', () => {
  assert.equal(codeLangKind('LOGIN.PHP'), 'php');
  assert.equal(codeLangKind('readme.md'), 'generic');
  assert.equal(codeLangKind('binary.exe'), 'generic');
  assert.equal(codeLangKind(''), 'generic');
  assert.equal(codeLangKind(undefined), 'generic');
});

test('codeLangLabel: 缩写标签', () => {
  assert.equal(codeLangLabel('a.php'), 'PHP');
  assert.equal(codeLangLabel('a.py'), 'PY');
  assert.equal(codeLangLabel('a.go'), 'GO');
  assert.equal(codeLangLabel('a.cs'), 'C#');
  assert.equal(codeLangLabel('a.cpp'), 'C++');
  assert.equal(codeLangLabel('a.sh'), '>_');
  assert.equal(codeLangLabel('a.json'), '{}');
  assert.equal(codeLangLabel('a.unknownext'), 'TXT');
});
