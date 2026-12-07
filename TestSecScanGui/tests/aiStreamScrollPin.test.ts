/**
 * 「会话过程」滚动跟随护栏（2026-09-16）
 *
 * 由来（用户实测）：开启思考模式后，想上翻回看历史却被立刻拽回底部——滚动条拖上去下一帧就跳底。
 *
 * 根因不是"滚动写错了"，而是**滚动与内容无条件绑死**：
 *   - `thought_delta` 打字机增量每帧调用 `scrollToBottom()`；
 *   - 而 `scrollToBottom()` 无条件 `el.scrollTop = el.scrollHeight`。
 * 于是用户的手动滚动每帧都被下一帧覆盖。思考模式让增量更密集（正文之外还有思考流），所以
 * 表现得"只有开思考才明显"。
 *
 * 修法：改成聊天界面通用的「贴底跟随」（sticky bottom）——只有用户本来在底部附近才自动跟随，
 * 一旦手动上翻就**暂停**，直到用户滚回底部或点「回到底部」。
 *
 * 本护栏盯住的是最易回退的一环：**"无条件跳底"随时可能被重新写回来**（改动的诱因往往只是
 * "新事件没自动滚到底"这类表象），且回退后**不会报错**，只表现为"用户又开始被拽"。手法同
 * `aiReasoningModeWiring.test.ts` / `caPocCountWiring.test.ts`。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const panel = readFileSync(p('../src/components/AiAgentPanel.vue'), 'utf8');

// 取 scrollToBottom 函数体（从声明到下一个顶层注释块），供"是否还会无条件跳底"的断言使用
const scrollFnStart = panel.indexOf('const scrollToBottom = (force = false)');
const scrollFnBody = panel.slice(scrollFnStart, panel.indexOf('const jumpToBottom', scrollFnStart));

test('滚动位置判定：容器有 scroll 监听，且状态默认贴底', () => {
  assert.ok(panel.includes('@scroll="onStreamScroll"'),
    '对话流容器缺少 @scroll 监听 —— 无法判定用户是否已上翻，只能继续无条件跳底');
  assert.ok(/const streamPinned = ref\(true\)/.test(panel),
    'streamPinned 缺失或默认非 true —— 新会话/首次进入不会自动跟随到底部');
  assert.ok(panel.includes('STREAM_PIN_THRESHOLD'),
    '缺少贴底阈值常量 —— 判定会退化成"必须精确在最底部"，亚像素误差即让跟随失效');
});

test('onStreamScroll 按"距底部距离"判定，而不是按滚动方向', () => {
  const start = panel.indexOf('const onStreamScroll');
  const body = panel.slice(start, panel.indexOf('const scrollToBottom', start));
  assert.ok(body.includes('el.scrollHeight - el.scrollTop - el.clientHeight'),
    '未按距底部距离判定 —— 用户滚回底部后无法自动恢复跟随');
  assert.ok(body.includes('streamPinned.value = distance <= STREAM_PIN_THRESHOLD'),
    '未把判定结果写回 streamPinned');
});

test('scrollToBottom 在"用户已上翻"时必须早退（本次修复的核心）', () => {
  assert.ok(scrollFnStart > 0, '找不到 scrollToBottom(force) 声明 —— 是否被改回了无条件跳底？');
  assert.ok(scrollFnBody.includes('if (!force && !streamPinned.value) return'),
    'scrollToBottom 缺少「非贴底即早退」—— 打字机每帧仍会把用户从历史位置拽回底部');
  // 早退必须发生在赋值之前，否则等于没拦
  assert.ok(scrollFnBody.indexOf('if (!force && !streamPinned.value) return') <
            scrollFnBody.indexOf('el.scrollTop = el.scrollHeight'),
    '早退判断位于赋值之后，实际仍会跳底');
});

test('打字机增量仍走 scrollToBottom（贴底时才跟随，不能整段删掉）', () => {
  // 注意切分方式：thought_delta 分支内部**也有**一个 `if (ev.SessionId !== ...) return`，
  // 直接从分支开头切会被它提前截断（首版护栏即因此误判）。改为从 armLiveStall() 之后切到
  // **下一个** `if (ev.SessionId` —— 即该分支尾部。
  const d0 = panel.indexOf("if (ev.Type === 'thought_delta')");
  const d1 = panel.indexOf('armLiveStall()', d0);
  const d2 = panel.indexOf('if (ev.SessionId !== currentSessionId.value)', d1);
  assert.ok(d0 > 0 && d1 > d0 && d2 > d1, '找不到 thought_delta 分支（代码结构已变，护栏需同步）');
  const block = panel.slice(d1, d2);
  assert.ok(block.includes('return'), '切片未覆盖分支尾部（护栏自身失效，不是代码问题）');
  assert.ok(block.includes('scrollToBottom()'),
    'thought_delta 分支不再调用 scrollToBottom —— 贴底状态下打字机不再跟随，等于修过头');
});

test('换会话 / 回放历史：强制定位到底部并复位跟随状态', () => {
  // selectTask：复位贴底（否则把上个会话"已上翻"的暂停态带到新会话）
  const sel = panel.slice(panel.indexOf('const selectTask'), panel.indexOf('const stopCurrent'));
  assert.ok(sel.includes('streamPinned.value = true'),
    'selectTask 未复位 streamPinned —— 新会话的实时事件不会跟随');

  // 历史回放：必须带 force（此时滚动位置来自上一个会话，判定结果无意义）
  assert.ok(/streamPinned\.value = true\s*\n\s*scrollToBottom\(true\)/.test(panel),
    '回放历史未强制定位到底部（应 streamPinned=true 后 scrollToBottom(true)）');
});

test('切回「会话过程」tab 时补一次跟随（容器 v-show 隐藏期间无法定位）', () => {
  assert.ok(/watch\(contentTab, \(t\) => \{\s*\n\s*if \(t === 'stream'\) scrollToBottom\(\)/.test(panel),
    '缺少 contentTab watcher —— 隐藏期间到达的事件在切回后停在旧位置/顶部');
});

test('「回到底部」按钮：仅暂停跟随态出现，点击恢复跟随', () => {
  assert.ok(panel.includes('v-if="!streamPinned"'), '缺少「回到底部」按钮的出现条件');
  assert.ok(panel.includes('@click="jumpToBottom"'), '按钮未绑定 jumpToBottom');
  const start = panel.indexOf('const jumpToBottom');
  const body = panel.slice(start, panel.indexOf('// ===== 外部触发接口', start));
  assert.ok(body.includes('streamPinned.value = true') && body.includes('scrollToBottom(true)'),
    'jumpToBottom 未先置贴底再强制滚动 —— 会被早退拦下导致按钮点了没反应');
  // 悬浮按钮需要定位上下文，且不能挤压事件流布局
  assert.ok(/\.ai-stream \{[^}]*position: relative/.test(panel), '.ai-stream 缺少 position: relative');
  assert.ok(panel.includes('.ai-stream-jump {') && /\.ai-stream-jump \{[^}]*position: absolute/.test(panel),
    '.ai-stream-jump 缺失或未绝对定位');
});
