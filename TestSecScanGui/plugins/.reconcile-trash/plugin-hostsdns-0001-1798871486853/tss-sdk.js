/**
 * 【仅 vite dev 本地预览用】宿主 SDK mock：真实运行时由 tss-plugin:// 协议返回宿主内置 SDK
 * （plugins-sdk/tss-sdk.js ≥1.3.0），本文件不参与打包。
 */
(function (global) {
  'use strict';
  global.tss = {
    meta: { pluginId: 'plugin-hostsdns-0001', sdkVersion: '1.9.0-mock' },
    hostsdns: {
      get: function (target) {
        return Promise.resolve({
          ok: true,
          hosts: '',
          dns: [''],
          dnsAdapters: [
            { Name: 'Ethernet', Index: 5, Dns: [''] },
            { Name: 'WLAN', Index: 12, Dns: [''] },
            { Name: 'Loopback Pseudo-Interface 1', Index: 1, Dns: [] },
          ],
        });
      },
      set: function () { console.log('[mock] hostsdns.set'); return Promise.resolve({ ok: true }); },
    },
    // 本机目标用的通用文件能力 + DNS 语义化能力（SDK 1.8.0）。真实运行时由宿主提供。
    fs: {
      register: function () { return Promise.resolve({ success: true, id: 'mock-entry' }); },
      readFile: function (p) { return Promise.resolve({ ok: true, data: '', path: p }); },
      writeFile: function (p) { console.log('[mock] fs.writeFile', p); return Promise.resolve({ ok: true, path: p }); },
      dnsGet: function () {
        return Promise.resolve({
          ok: true,
          dnsAdapters: [
            { Name: 'Ethernet', Index: 5, Dns: [''] },
            { Name: 'WLAN', Index: 12, Dns: [''] },
          ],
        });
      },
      dnsSet: function () { console.log('[mock] fs.dnsSet'); return Promise.resolve({ ok: true }); },
    },
    tcp: {
      send: function () { return Promise.resolve(true); },
      subscribe: function (ch, cb) { return Promise.resolve(function () {}); },
    },
    mounts: { register: function () { return Promise.resolve(true); } },
    system: {
      getTcpStatus: function () { return Promise.resolve({ connected: true }); },
      onTcpStatusChange: function () { return function () {}; },
      // 本插件自身的启用状态（真实宿主 SDK ≥1.9.0）；dev 预览固定返回已启用
      getPluginState: function () { return Promise.resolve({ pluginId: 'plugin-hostsdns-0001', enabled: true }); },
      onPluginStateChange: function () { return function () {}; },
      getOnlineNodes: function () {
        return Promise.resolve({
          ok: true,
          scanNodes: [
            { uuid: '3f2a1b8c-4d5e-4f60-a1b2-scan00001', name: 'scan-node-1', hostname: 'WIN-SCAN-01', ip: '192.168.1.21:9080' },
            { uuid: '7e8d9c0a-1b2c-4d3e-9f8a-scan00002', name: 'scan-node-2', hostname: 'linux-node', ip: '192.168.1.22:9080' },
          ],
          aiAgents: [
            { uuid: 'a1b2c3d4-e5f6-4789-8abc-aiagent001', name: 'aiAgent-a1b2c3d4', hostname: 'AI-WORKSTATION', ip: '192.168.1.31:9090' },
          ],
        });
      },
    },
    theme: { onChange: function () { return function () {}; } },
    ui: { notify: function () { return Promise.resolve(true); } },
  };
})(window);
