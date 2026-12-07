/**
 * 代码审计结果右侧页签记忆单元测试（2026-09-16）
 *
 * 覆盖：默认值 / 四页签往返 / 脏值归一化（模块级共享变量，脏值会同时影响所有面板实例）/ 重置。
 * 页签键空间 `code|detail|aiResult|taintPath` 必须与 CodeAuditResultPanel.vue 的按钮一致——
 * 键写错的表现是"点了 AI审计结果，切换发现后又跳回高亮代码块"，故这里逐个键断言。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  getRememberedCaResultTab,
  setRememberedCaResultTab,
  normalizeCaResultTab,
  resetCaResultTab,
} from '../src/components/js/utils/caResultTabState.ts';

const ALL_TABS = ['code', 'detail', 'aiResult', 'taintPath'];

test('初始值为高亮代码块（code）', () => {
  resetCaResultTab();
  assert.equal(getRememberedCaResultTab(), 'code');
});

test('四个页签键都能写入并读回', () => {
  for (const t of ALL_TABS) {
    setRememberedCaResultTab(t);
    assert.equal(getRememberedCaResultTab(), t, `页签 ${t} 未正确记忆`);
  }
});

test('脏值一律归一化为默认页签', () => {
  const dirty = ['', null, undefined, 'unknown', 'CODE', 'code ', 0, {}, [], 'ai_result'];
  for (const d of dirty) {
    assert.equal(normalizeCaResultTab(d), 'code', `脏值 ${JSON.stringify(d)} 未回退默认页签`);
  }
});

test('脏值不会污染已记忆的页签（setter 内部走归一化）', () => {
  setRememberedCaResultTab('aiResult');
  setRememberedCaResultTab('bogus');
  assert.equal(getRememberedCaResultTab(), 'code');

  setRememberedCaResultTab('taintPath');
  setRememberedCaResultTab(null);
  assert.equal(getRememberedCaResultTab(), 'code');
});

test('resetCaResultTab 恢复初始状态', () => {
  setRememberedCaResultTab('detail');
  resetCaResultTab();
  assert.equal(getRememberedCaResultTab(), 'code');
});

test('记忆是模块级共享的（同一页面多面板实例共用一份偏好）', () => {
  resetCaResultTab();
  setRememberedCaResultTab('detail');
  // 模拟另一个面板实例读取：拿到的是同一份值
  assert.equal(getRememberedCaResultTab(), 'detail');
  resetCaResultTab();
});
