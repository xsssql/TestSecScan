/**
 * 【仅 vite dev 本地预览用】宿主 SDK mock：真实运行时由 tss-plugin:// 协议返回宿主内置 SDK
 * （plugins-sdk/tss-sdk.js ≥1.2.0），本文件不参与打包。
 * 模拟 tcp.monitor（每 2s 一帧假数据）与 tcp.send（console 输出）。
 */
(function (global) {
  'use strict';
  var seq = 0;
  var monCbs = [];
  setInterval(function () {
    seq++;
    var frame = {
      dir: seq % 2 ? 'recv' : 'send',
      cmd1: seq % 2 ? 'MainGui' : 'toScan',
      cmd2: ['GetTaskList', 'excCommand', 'overview', 'GetSetConfig'][seq % 4],
      cmd3: seq % 4 === 1 ? 'node-scan-0001' : '',
      cmd4: seq % 3 === 0 ? 'gui-uuid-x' : 'node-uuid-' + (seq % 2),
      source: 'ctl-stamp',
      ts: Date.now(),
      size: 256 + seq * 13,
      body: JSON.stringify({ CommandA: 'Demo', Data: { page: seq, ok: true, note: 'mock' } }),
    };
    frame.json = JSON.parse(frame.body);
    monCbs.forEach(function (cb) { try { cb(frame); } catch (e) { console.error(e); } });
  }, 2000);
  global.tss = {
    meta: { pluginId: 'plugin-tcpmon-0001', sdkVersion: '1.9.0-mock' },
    tcp: {
      send: function (c1, c2, c3, c4, msg) { console.log('[mock] tcp.send', c1, c2, c3, c4, msg); return Promise.resolve(true); },
      subscribe: function () { return Promise.resolve(function () {}); },
      unsubscribe: function () {},
      onStatusChange: function () { return function () {}; },
      monitor: function (cb) { monCbs.push(cb); return Promise.resolve(function () { monCbs = monCbs.filter(function (x) { return x !== cb; }); }); },
    },
    mounts: { register: function () { return Promise.resolve(true); } },
    system: { getTcpStatus: function () { return Promise.resolve({ connected: true }); }, onTcpStatusChange: function () { return function () {}; },
      // 本插件自身的启用状态（真实宿主 SDK ≥1.9.0）；dev 预览固定返回已启用
      getPluginState: function () { return Promise.resolve({ pluginId: 'plugin-tcpmon-0001', enabled: true }); },
      onPluginStateChange: function () { return function () {}; } },
    theme: { onChange: function () { return function () {}; }, getMode: function () { return Promise.resolve({ mode: 'light' }); } },
    ui: { notify: function () { return Promise.resolve(true); }, alert: function () { return Promise.resolve(true); } },
  };
})(window);
