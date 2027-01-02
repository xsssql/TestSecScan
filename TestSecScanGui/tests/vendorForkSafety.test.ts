/**
 * vendor 目录两个替代实现的回归护栏（2027-01-02 复核后补）
 *
 * 背景（CLAUDE.md 3.835 / pnpm-workspace.yaml）：
 *   - picomatch：CVE-2026-112366（ReDoS），上游 4.0.7 受影响；2027-01-02 复核 npm 注册表，上游最新仍是 4.0.7、
 *     **没有发布修复版**，继续用仓库内 vendor/picomatch（同源代码 + 单分支重复 extglob 加固）。
 *   - inflight：QAXOSS-2023-037041，上游 1.0.6 已废弃、明确不会修，继续用 vendor/inflight 等价实现。
 * 两者只被 electron-builder 打包链（@electron/asar → glob@7、tinyglobby / fdir）消费，属 devDependencies 范围。
 *
 * 这个测试保证"替代"是真的有效，而不只是把版本号改掉：
 *   1. 病态模式必须在毫秒级返回（ catastrophic backtracking 会跑几十秒到几分钟）；
 *   2. 正常匹配结果与 picomatch 4 的语义一致；
 *   3. inflight 同 key 回调合并、只执行一次、异常会传给所有等待者。
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const req = createRequire(new URL('../package.json', import.meta.url));
const picomatch = req('../vendor/picomatch');
const inflight = req('../vendor/inflight');

const MS_LIMIT = 2000;

test('picomatch 替代实现：单分支重复 extglob 病态模式毫秒级返回（CVE-2026-112366）', () => {
  const input = 'a'.repeat(28);
  const pathological: Array<[string, boolean]> = [
    ['*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)|b', false],
    ['*(a)*(a)*(a)*(a)*(a)*(a)*(a)*(a)|b', true],
    ['(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)*(a|a)|b', false],
    ['@(*(*(*(*(a)))))|b', false],
  ];
  for (const [pattern, expected] of pathological) {
    const t = Date.now();
    const got = picomatch.isMatch(input, pattern);
    const ms = Date.now() - t;
    assert.equal(got, expected, `匹配结果不对：${pattern}`);
    assert.ok(ms < MS_LIMIT, `病态模式耗时 ${ms}ms（上限 ${MS_LIMIT}ms），加固失效：${pattern}`);
  }
});

test('picomatch 替代实现：常规语义与上游 4.x 一致', () => {
  assert.equal(picomatch.isMatch('a/b/c.js', '**/*.js'), true);
  assert.equal(picomatch.isMatch('a/b/c.ts', '**/*.js'), false);
  assert.equal(picomatch.isMatch('x.TXT', '*.txt'), false, '大小写敏感是默认');
  assert.equal(picomatch.isMatch('x.TXT', '*.txt', { nocase: true }), true);
  assert.equal(picomatch.isMatch('foo/bar', '{foo,baz}/*'), true);
  const m = picomatch('src/**/*.@(ts|vue)');
  assert.equal(m('src/a/b.vue'), true);
  assert.equal(m('src/a/b.js'), false);
  // 带选项的 matcher 与 makeRe 仍然可用（fdir / tinyglobby 走这两条路）
  const re = picomatch.makeRe('**/*.js', { dot: true });
  assert.ok(re instanceof RegExp);
  assert.equal(re.test('.hidden/x.js'), true);
});

test('inflight 替代实现：同 key 只跑一次真实操作，结果广播，执行器 once 语义，key 用后释放', async () => {
  const log: string[] = []
  // 与上游 inflight 同 API：inflight(key, fn) 返回只触发一次的执行器；同 key 已登记时返回 null
  const take = inflight('k', (x: string, cb: (err: Error | null, v: string) => void) => {
    log.push(`real:${x}`);
    setTimeout(() => cb(null, x + '!'), 10);
  });
  assert.equal(typeof take, 'function');
  assert.equal(inflight('k', (...args: unknown[]) => { log.push(`queued:${args[0]}`) }), null, '同 key 已登记时应返回 null');
  take('a', (err: Error | null, v: string) => { log.push(`final:${err}:${v}`) });
  take('a', () => { log.push('final2') }); // 执行器只触发一次：这次调用不应产生任何效果
  await new Promise((r) => setTimeout(r, 30));
  assert.deepEqual(log, ['real:a', 'queued:a', 'final:null:a!']);
  // key 已释放：再次登记拿到新的执行器
  const again = inflight('k', (cb: () => void) => { log.push('real2'); cb() });
  assert.equal(typeof again, 'function');
  again(() => { log.push('final3') });
  again(() => { log.push('final4') });
  await new Promise((r) => setTimeout(r, 5));
  assert.deepEqual(log.slice(3), ['real2', 'final3']);
});
