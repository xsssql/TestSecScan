/**
 * tests/bruteLateFrameGuard.test.ts —— 爆破结果帧「乱序到达」护栏（2026-10-05）
 *
 * 由来（**在线联调实证的真 bug**，不是推测）：真机跑 30 条载荷，节点推回的帧里
 * 一共带了 30 条结果，界面却只落了 24 行。抓帧看到时序是：
 *
 *     15.719  items=0  done=30  fin=true     ← 结束帧先到
 *     15.724  items=6  done=30  fin=false    ← 最后 6 条结果**后到 5ms**
 *
 * 根因是**控制器侧多 worker 转发**：同一连接的帧可能乱序完成（节点是按序推的，
 * 顺序丢在转发环节）。而模块收到结束帧就 `attackId.value = ''`，
 * 晚到的结果帧因 `d.ID !== attackId.value` 被直接 return → **静默丢行**。
 *
 * 修法（两端）：
 *   · GUI：结果**先落库**；计数/暂停态只在 `running` 时更新（否则进度条来回跳）；
 *     结束帧与停止计时器都**刻意不清 attackId**（下一次开跑会被新 ID 覆盖，
 *     旧攻击的残留帧自然不再匹配）。
 *   · 节点：暂停/继续的即时回帧**带上当前计数**（原先只带 Paused，
 *     Done=0 会在它晚于数据帧到达时把界面进度清零）。
 *
 * 为什么用"源码护栏"而不是组件测试：本仓库 GUI 侧没有组件测试运行器
 * （无 jsdom / @vue/test-utils，见 tests/ 下其余护栏的先例），
 * 而这里的风险恰恰是**后人顺手"清理"掉这几行守卫**——用源码断言钉住最直接有效。
 * 节点侧的行为由 `TestSecScanClient/scanFun/HttpBrute_e2e_test.go` 的暂停/继续用例覆盖。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const p = (rel: string) => new URL(rel, import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
const SRC = readFileSync(p('../src/components/BruteForceModule.vue'), 'utf8');

/** 取 `{` 起、与之配对的 `}` 为止的整块（含首行判据） */
function block(src: string, startIdx: number): string {
  const open = src.indexOf('{', startIdx);
  let depth = 0;
  for (let i = open; i < src.length; i++) {
    if (src[i] === '{') depth++;
    else if (src[i] === '}') {
      depth--;
      if (depth === 0) return src.slice(startIdx, i + 1);
    }
  }
  throw new Error('花括号不配对：' + src.slice(startIdx, startIdx + 80));
}

const HANDLER_HEAD = "if (msg.CommandA === 'httpBrute-push') {";
const handlerIdx = SRC.indexOf(HANDLER_HEAD);
const handler = handlerIdx >= 0 ? block(SRC, handlerIdx) : '';

test('httpBrute-push 处理器存在且带"乱序到达"的说明注释', () => {
  assert.ok(handlerIdx >= 0, '找不到 httpBrute-push 处理器');
  assert.match(handler, /乱序/, '必须保留"帧可能乱序到达"的说明（否则后人会把守卫当冗余删掉）');
});

test('结果先落库：pushBatch 必须早于"只在运行中更新计数"的守卫', () => {
  // 2026-10-31 多节点自动分布：分片帧先经 translateShardItems 平移（Vals/BaseID/Idx）再落库，
  // 单节点帧直接落库 —— 两条路都是 pushBatch(...) 在计数守卫之前
  const pushIdx = handler.indexOf('pushBatch(');
  const guardIdx = handler.indexOf('if (running.value) {');
  assert.ok(pushIdx >= 0, '找不到 pushBatch( 调用');
  assert.ok(guardIdx >= 0, '找不到 `if (running.value)` 计数守卫');
  assert.ok(
    pushIdx < guardIdx,
    'pushBatch 必须早于计数守卫：结果落库不能被"运行态"卡住（结束帧之后到达的结果仍要入库）',
  );
});

test('计数/暂停态只在运行中更新（晚到帧不得改动已定稿的进度）', () => {
  const guard = block(handler, handler.indexOf('if (running.value) {'));
  for (const field of ['progress.done', 'progress.success', 'progress.failed', 'progress.retried', 'progress.hits', 'paused.value']) {
    assert.ok(guard.includes(field), `计数守衞里应更新 ${field}`);
  }
  const beforeGuard = handler.slice(0, handler.indexOf('if (running.value) {'));
  assert.ok(
    !/progress\.(done|success|failed|retried|hits)\s*=/.test(beforeGuard),
    '计数赋值必须全部落在守卫内（守卫外赋值 → 晚到帧会把进度条改回去）',
  );
});

test('结束帧分支：置运行态为假，但**不得**清 attackId（清了就会丢晚到的结果）', () => {
  // 2026-10-31 多节点自动分布：单节点结束帧走 `if (d.Finished && running.value && !shard)`；
  // 分片结束帧标记 shard.finished 后由 finishShardedAttack 在"全部分片完成"时收尾 ——
  // 两条路都不允许清 attackId / 分片表（晚到的结果帧还要靠它们匹配平移落库）
  const finIdx = handler.indexOf('if (d.Finished && running.value');
  assert.ok(finIdx >= 0, '找不到单节点 Finished 分支');
  const fin = block(handler, finIdx);
  assert.match(fin, /running\.value\s*=\s*false/, 'Finished 分支里必须复位运行态');
  assert.ok(!/attackId\.value\s*=\s*''/.test(handler), '处理器内不得清空 attackId（会导致晚到的结果帧被丢弃）');
  assert.ok(!/bruteShards\s*=\s*new Map\(\)/.test(handler), '处理器内不得重建分片表（会导致晚到的分片结果帧被丢弃）');
});

test('停止超时兜底同样不清 attackId', () => {
  const idx = SRC.indexOf('}, 3000)');
  assert.ok(idx >= 0, '找不到停止兜底计时器');
  const region = SRC.slice(Math.max(0, idx - 500), idx);
  assert.match(region, /running\.value\s*=\s*false/, '兜底应复位运行态');
  assert.ok(!/attackId\.value\s*=\s*''/.test(region), '兜底不得清空 attackId（在途结果仍要落库）');
});

test('attackId 仍在新攻击开跑时被覆盖（守卫不是"永不清空"）', () => {
  assert.match(SRC, /attackId\.value\s*=\s*spec\.ID/, '开跑时必须写入本次攻击 ID，旧攻击的残留帧才会自然失配');
});
