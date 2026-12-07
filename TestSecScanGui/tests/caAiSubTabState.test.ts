/**
 * AI 审计结果「子页签」记忆单元测试（2026-09-16）
 *
 * 用户要求："基本信息、请求报文、响应报文，如果用户选中的是响应报文，
 * 在切换漏洞的时候也要保留一直选中响应报文，否则用户每选中 1 个漏洞就得来回切换一次非常麻烦"。
 *
 * 与主页签记忆（caResultTabState 的 code/detail/aiResult/taintPath）**分开存**：
 * 主页签默认「高亮代码块」、子页签默认「基本信息」，语义与默认值都不同。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  getRememberedCaAiSubTab,
  setRememberedCaAiSubTab,
  normalizeCaAiSubTab,
  resetCaAiSubTab,
} from '../src/components/js/utils/caResultTabState.ts';

test('子页签默认是「基本信息」', () => {
  resetCaAiSubTab();
  assert.equal(getRememberedCaAiSubTab(), 'base');
});

test('操作类子页签是「请求报文」/「响应报文」', () => {
  setRememberedCaAiSubTab('resp');
  assert.equal(getRememberedCaAiSubTab(), 'resp', '核心诉求：选中响应报文后要能记住');
  setRememberedCaAiSubTab('req');
  assert.equal(getRememberedCaAiSubTab(), 'req');
  setRememberedCaAiSubTab('base');
  assert.equal(getRememberedCaAiSubTab(), 'base');
});

test('脏值归一化为默认子页签（跨面板共享，脏值会让所有面板同时选中不存在的子页签）', () => {
  for (const bad of ['', null, undefined, 'unknown', 'RESP', 'sub', 0, {}, []]) {
    assert.equal(normalizeCaAiSubTab(bad), 'base', `${JSON.stringify(bad)} 应回退 base`);
  }
});

test('脏值不污染已记忆的子页签', () => {
  setRememberedCaAiSubTab('resp');
  setRememberedCaAiSubTab('bogus');
  assert.equal(getRememberedCaAiSubTab(), 'base');
});

test('子页签与主页签互不干扰（两套记忆分开存）', async () => {
  const m = await import('../src/components/js/utils/caResultTabState.ts');
  m.resetCaResultTab();
  m.resetCaAiSubTab();
  m.setRememberedCaResultTab('taintPath');
  m.setRememberedCaAiSubTab('resp');
  // 主页签变了不该动子页签，反之亦然
  assert.equal(m.getRememberedCaResultTab(), 'taintPath');
  assert.equal(m.getRememberedCaAiSubTab(), 'resp');
  m.resetCaResultTab();
  assert.equal(m.getRememberedCaAiSubTab(), 'resp', '重置主页签不应清掉子页签偏好');
  m.resetCaAiSubTab();
  assert.equal(m.getRememberedCaAiSubTab(), 'base');
});

test('resetCaAiSubTab 恢复初始状态（供其它用例隔离）', () => {
  setRememberedCaAiSubTab('req');
  resetCaAiSubTab();
  assert.equal(getRememberedCaAiSubTab(), 'base');
});
