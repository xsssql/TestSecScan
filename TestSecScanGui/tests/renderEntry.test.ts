/**
 * 渲染层入口护栏（2026-11-19）
 *
 * 实测事故：仓库目录拷贝时根级 index.html 被 vite-plugin-electron 脚手架的占位页顶掉
 * （整页只有一句 "An entry file for electron renderer process."），vite 构建零报错、
 * electron-builder 打包零报错，产物启动即白屏、整屏只有那句话。
 * 本护栏钉住根级 index.html 的两个入口不变量：
 *   ① 挂载点 #app（src/main.ts 的 createApp(App).mount('#app')）
 *   ② 渲染层入口 /src/main.ts
 * 两者任一缺失 = 占位页/改坏，直接红。负向用例即事故本身（占位页同时缺这两项）。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const GUI = fileURLToPath(new URL('..', import.meta.url));

test('根级 index.html 挂载渲染层入口（防脚手架占位页顶掉 → 白屏）', () => {
  const html = fs.readFileSync(path.join(GUI, 'index.html'), 'utf-8');
  assert.ok(!html.includes('An entry file for electron renderer process'),
    'index.html 是 vite-plugin-electron 脚手架占位页（渲染层入口丢失，产物必白屏）');
  assert.ok(html.includes('id="app"'), 'index.html 必须包含挂载点 id="app"');
  assert.ok(html.includes('/src/main.ts'), 'index.html 必须以 /src/main.ts 为渲染层入口');
});
