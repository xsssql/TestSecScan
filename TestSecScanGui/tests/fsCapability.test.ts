/**
 * 插件目录沙箱「能力门禁」单元测试（2026-10-13）
 *
 * 背景（用户实测报障）：GUI 插件商店里 plugin-hostsdns-0001 的读/写/创建权限
 * **一个都没开**，插件却照样能读出本机 hosts 内容 —— 因为 Hosts/DNS 走的是宿主原生能力
 * （GUI 主进程 IPC / 控制器 / 节点 / AiAgent），这条链路此前**完全不看注册表**。
 *
 * 本文件钉住三件事（都是安全不变量，写错一个门禁就等于没有）：
 *   1. **登记 ≠ 放行**：条目存在但权限位没开 ⇒ 必须拒绝；
 *   2. **按来源端隔离**：别的端（controller/scan/aiagent）登记的条目不得放行本端；
 *   3. **路径必须归一后比较**：`C:\a\b` / `C:/a/b` / `C:/a//b` 是同一路径（跨端写法不一致
 *      会让"管理员批的路径"与"插件访问的路径"对不上 —— 要么误拒要么误放）。
 * 外加一条反向断言：**未登记不返回放行**（unregistered=true，调用方应自动登记后再拒）。
 *
 * 跑法：cd TestSecScanGui && node --experimental-strip-types tests/fsCapability.test.ts
 */
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkFsCapability, normalizeFsPath, isFsFailureResolved, type FsSandboxConfigLike } from '../src/plugin/fsCapability.ts';

/** 标准测试条目：gui 端、windows、读+写已开 */
function cfgWith(perm: any, over: any = {}): FsSandboxConfigLike {
  return {
    master: { read: false, write: false, create: false, exec: false },
    entries: [{
      id: 'gui-plugin-hostsdns-0001-hosts',
      kind: 'file',
      path: 'C:/Windows/System32/drivers/etc/hosts',
      platforms: ['windows'],
      host: 'gui',
      plugin: 'plugin-hostsdns-0001',
      perm,
      ...over,
    }],
  };
}

const reqBase = {
  plugin: 'plugin-hostsdns-0001',
  host: 'gui',
  path: 'C:/Windows/System32/drivers/etc/hosts',
  op: 'read' as const,
  goos: 'windows',
};

test('A. 权限位已开 ⇒ 放行，并给出命中的条目 id', () => {
  const r = checkFsCapability(cfgWith({ read: true, write: false }), reqBase);
  assert.equal(r.allowed, true, `应放行，实际原因=${r.reason}`);
  assert.equal(r.entryId, 'gui-plugin-hostsdns-0001-hosts');
  assert.equal(r.reason, undefined);
});

test('B. ★登记 ≠ 放行：条目存在但 read 未开 ⇒ 拒绝且点名条目', () => {
  const r = checkFsCapability(cfgWith({ read: false, write: false }), reqBase);
  assert.equal(r.allowed, false, '权限位没开却放行 = 门禁失效');
  assert.equal(r.entryId, 'gui-plugin-hostsdns-0001-hosts', '拒绝原因必须点名是哪条条目');
  assert.ok(r.reason && r.reason.includes('未开启'), `原因应说明"已登记但未开启"，实际=${r.reason}`);
  assert.notEqual(r.unregistered, true);
});

test('C. 读/写分离：write 未开时 set（写）被拒、get（读）放行', () => {
  const cfg = cfgWith({ read: true, write: false });
  assert.equal(checkFsCapability(cfg, { ...reqBase, op: 'read' }).allowed, true);
  const w = checkFsCapability(cfg, { ...reqBase, op: 'write' });
  assert.equal(w.allowed, false);
  assert.ok(w.reason && w.reason.includes('写'));
});

test('D. ★按来源端隔离：scan/controller/aiagent 登记的条目不得放行 gui', () => {
  for (const host of ['scan', 'controller', 'aiagent']) {
    const r = checkFsCapability(cfgWith({ read: true, write: true }, { host }), reqBase);
    assert.equal(r.allowed, false, `来源端=${host} 的条目被当成 gui 的授权 = 跨端越权`);
    assert.equal(r.unregistered, true, `来源端不匹配应视为"本端未登记"，实际=${JSON.stringify(r)}`);
  }
});

test('E. 历史条目 host 为空 ⇒ 不放行（端不明的授权不能当本端授权用）', () => {
  const r = checkFsCapability(cfgWith({ read: true, write: true }, { host: '' }), reqBase);
  assert.equal(r.allowed, false);
});

test('F. 别的插件登记的条目不得放行本插件', () => {
  const r = checkFsCapability(cfgWith({ read: true }, { plugin: 'plugin-other-0002' }), reqBase);
  assert.equal(r.allowed, false);
  assert.equal(r.unregistered, true);
});

test('G. kind=dir 的条目不得放行文件访问（能力访问只认 file 条目）', () => {
  const r = checkFsCapability(cfgWith({ read: true }, { kind: 'dir' }), reqBase);
  assert.equal(r.allowed, false);
});

test('H. 平台不适用 ⇒ 不放行（linux 条目不得放行 windows 访问）', () => {
  const r = checkFsCapability(cfgWith({ read: true }, { platforms: ['linux', 'darwin'] }), reqBase);
  assert.equal(r.allowed, false);
  assert.equal(r.unregistered, true);
});

test('I. 平台表为空 = 全平台适用（登记时未标平台的条目仍可放行）', () => {
  const r = checkFsCapability(cfgWith({ read: true }, { platforms: [] }), reqBase);
  assert.equal(r.allowed, true);
});

test('J. ★路径归一：四种 Windows 写法指向同一条目', () => {
  const cfg = cfgWith({ read: true });
  for (const p of [
    'C:\\Windows\\System32\\drivers\\etc\\hosts',
    'C:/Windows/System32/drivers/etc/hosts',
    'C://Windows//System32/drivers/etc/hosts/',
    'C:/Windows/System32/drivers/./etc/hosts',
  ]) {
    const r = checkFsCapability(cfg, { ...reqBase, path: p });
    assert.equal(r.allowed, true, `写法 ${p} 未被归一为同一条目`);
  }
});

test('K. 未登记 ⇒ allowed=false 且 unregistered=true（调用方据此自动登记后再拒）', () => {
  const cfg: FsSandboxConfigLike = { master: {}, entries: [] };
  const r = checkFsCapability(cfg, reqBase);
  assert.equal(r.allowed, false);
  assert.equal(r.unregistered, true);
});

test('L. 缺插件标识 / 空路径 / 非法操作 ⇒ 一律拒绝（fail-closed）', () => {
  assert.equal(checkFsCapability(cfgWith({ read: true }), { ...reqBase, plugin: '' }).allowed, false);
  assert.equal(checkFsCapability(cfgWith({ read: true }), { ...reqBase, path: '' }).allowed, false);
  assert.equal(checkFsCapability(cfgWith({ read: true }), { ...reqBase, op: 'delete' as any }).allowed, false);
  assert.equal(checkFsCapability(null, reqBase).allowed, false, '注册表读不到时必须拒绝');
});

test('M. normalizeFsPath：UNC 保留前导双斜杠、POSIX 路径不受影响', () => {
  assert.equal(normalizeFsPath('\\\\srv\\share\\a'), '//srv/share/a');
  assert.equal(normalizeFsPath('/etc/hosts'), '/etc/hosts');
  assert.equal(normalizeFsPath('/etc//hosts/'), '/etc/hosts');
  assert.equal(normalizeFsPath('  /etc/hosts  '), '/etc/hosts');
  // .. 段必须被消解（不得穿透到条目的父目录之外）
  assert.equal(normalizeFsPath('/etc/sub/../hosts'), '/etc/hosts');
});

test('N. ★重新登记成功后失败信息应隐藏（isFsFailureResolved：条目已在表里 ⇒ 不算失败）', () => {
  // 现场：首次登记超时（"等待 RegisterPluginFsEntryResult 响应超时"），但重试/下次启动已入库。
  // 用户要求："同一节点同一权限，重新登记成功这个失败信息应该隐藏，否则用户会认为一直存在失败"。
  const cfg = cfgWith({ read: false, write: false }); // 注意：条目在表里 ≠ 权限已开
  assert.equal(isFsFailureResolved(cfg, 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), true,
    '条目已在表里（即使权限位未开）就不该再显示"登记失败"');
  // 路径写法不同（反斜杠写法）也要认得出来（String.raw：否则 \W 等被 TS 当转义吞掉）
  assert.equal(isFsFailureResolved(cfg, 'plugin-hostsdns-0001', 'gui', String.raw`C:\Windows\System32\drivers\etc\hosts`), true);
});

test('O. 条目确实不在表里 ⇒ 仍算失败（不能把真失败也隐藏掉）', () => {
  const cfg = cfgWith({ read: true }, { path: '/etc/hosts', platforms: ['linux', 'darwin'] });
  assert.equal(isFsFailureResolved(cfg, 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), false,
    '表里只有 /etc/hosts，Windows 条目的失败必须保留');
  // 来源端不匹配也不算（gui 的失败不能被 scan 的条目"消掉"）
  assert.equal(isFsFailureResolved(cfgWith({ read: true }, { host: 'scan' }), 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), false);
  // 别的插件不算
  assert.equal(isFsFailureResolved(cfgWith({ read: true }, { plugin: 'other' }), 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), false);
  // 空注册表 / null
  assert.equal(isFsFailureResolved({ entries: [] }, 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), false);
  assert.equal(isFsFailureResolved(null, 'plugin-hostsdns-0001', 'gui', 'C:/Windows/System32/drivers/etc/hosts'), false);
});
