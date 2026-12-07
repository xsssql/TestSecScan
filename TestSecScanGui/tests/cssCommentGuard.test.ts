/**
 * CSS 注释「提前闭合」护栏（2026-09-27 事故）
 *
 * 事故：theme-vars.css 头部注释里把「菜单类变量名」与「代码变量名」用斜杠连写
 *（星号紧跟斜杠），该连写被 CSS 当作**注释结束符**，注释提前闭合，后面的中文说明
 * 被当成 CSS 规则解析 → Vite/lightningcss 启动即报
 * `Invalid dangling combinator in selector`（用户看到的启动报错）。
 *
 * 判定规则：只盯**多行注释的中间行** —— 该行内先没有注释起始符，却出现了注释结束符
 * 且其后还有正文。单行注释（起始与结束同一行）与注释收尾行（结束符后无内容）都不算。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('..', import.meta.url));
// 构建/运行根都要扫：宿主渲染层 src/、插件源码根 plugins-src/（各插件独立构建）、
// 插件页根 plugins/（手写插件页的内联 <style> 同样是 vite/lightningcss 的输入）。
// dist/ 与 node_modules 跳过：压缩产物里 `注释结束符紧跟代码` 是正常写法，会误报。
const SCAN_DIRS = [path.join(ROOT, 'src'), path.join(ROOT, 'plugins-src'), path.join(ROOT, 'plugins')];
const SKIP_DIRS = new Set(['node_modules', '.build-check', 'dist']);

function walkFiles(dir: string, out: string[] = []): string[] {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    if (ent.isDirectory()) {
      if (SKIP_DIRS.has(ent.name)) continue;
      walkFiles(path.join(dir, ent.name), out);
    } else if (ent.isFile() && /\.(css|vue|html?)$/i.test(ent.name)) {
      out.push(path.join(dir, ent.name));
    }
  }
  return out;
}

/** 抽出一段文本中的 <style> 块（.vue 用），.css 原样返回 */
function styleBlocks(text: string, isVue: boolean): string[] {
  if (!isVue) return [text];
  const out: string[] = [];
  const re = /<style[^>]*>([\s\S]*?)<\/style>/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) out.push(m[1]);
  return out;
}

test('CSS 多行注释不得被提前闭合（星号与斜杠不可相邻连写）', () => {
  const files = SCAN_DIRS.filter((d) => fs.existsSync(d)).flatMap((d) => walkFiles(d));
  const bad: string[] = [];
  for (const file of files) {
    const raw = fs.readFileSync(file, 'utf-8');
    const blocks = styleBlocks(raw, /\.(vue|html?)$/i.test(file));
    blocks.forEach((block, bi) => {
      block.split('\n').forEach((line, li) => {
        const idx = line.indexOf('*/');
        if (idx < 0) return;
        const before = line.slice(0, idx);
        const after = line.slice(idx + 2).trim();
        // 行内有 /* → 说明是单行注释或（同一行内）成对出现，跳过
        if (before.includes('/*')) return;
        // `*/` 之后没有内容 → 正常收尾行
        if (after === '') return;
        // 收尾行后还有内容：注释提前闭合，后面的文本会被当作 CSS 解析
        bad.push(`${path.relative(process.cwd(), file)}（style#${bi + 1} 第 ${li + 1} 行）: ${line.trim().slice(0, 100)}`);
      });
    });
  }
  assert.deepEqual(bad, [], `发现被提前闭合的 CSS 注释（会把注释后的文字当 CSS 解析，启动即报 Invalid dangling combinator）：\n${bad.join('\n')}`);
});
