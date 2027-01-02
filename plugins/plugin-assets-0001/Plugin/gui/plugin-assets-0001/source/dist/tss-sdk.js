/* [本地预览用 mock SDK] 仅 vite dev 预览 UI 用；真实运行由 tss-plugin:// 协议返回宿主内置 SDK。
   pack.mjs 打包时会排除本文件，不影响插件分发。 */
(function (global) {
  'use strict';
  function ok(data) { return Promise.resolve({ CommandA: 'MockResult', Data: data }); }
  global.tss = {
    meta: { pluginId: 'plugin-assets-0001' },
    tcpRequest: {
      request: function (command) {
        if (command === 'GetAssetCollectConfig') {
          return ok({ config: {
            Fofa:    { Enabled: true,  Email: 'user@example.com', ApiBase: '', HasKey: true },
            Zoomeye: { Enabled: false, Email: '', ApiBase: '', HasKey: false },
            Shodan:  { Enabled: true,  Email: '', ApiBase: '', HasKey: true },
          } });
        }
        if (command === 'GetAssetBatchList') {
          return ok({ success: true, batches: [
            { Id: 'b1', Time: '2026-09-26 20:30', Engines: 'FOFA,Shodan', Query: 'domain="example.com"', Total: 3 },
          ] });
        }
        if (command === 'GetAssetBatchData') {
          return ok({ success: true, batch: { Id: 'b1', Assets: [
            { Host: 'example.com', Ip: '93.184.216.34', Port: 443, Protocol: 'https', Title: 'Example Domain', Domain: 'example.com', Country: 'US', City: 'Los Angeles', Url: 'https://example.com:443', Engine: 'Shodan' },
            { Host: 'api.example.com', Ip: '93.184.216.35', Port: 8443, Protocol: 'https', Title: 'API Gateway', Domain: 'example.com', Country: 'US', City: 'NYC', Url: 'https://api.example.com:8443', Engine: 'FOFA' },
            { Host: 'old.example.com', Ip: '93.184.216.36', Port: 80, Protocol: 'http', Title: 'Legacy Portal', Domain: 'example.com', Country: 'CN', City: 'Beijing', Url: 'http://old.example.com:80', Engine: 'Shodan' },
          ] } });
        }
        if (command === 'AssetCollectQuery') {
          return ok({ success: true, errors: [], batch: { Id: 'b1', Total: 3 } });
        }
        return ok({ success: true });
      },
    },
    webTask: { sendUrls: function (urls) { console.log('[mock] sendUrls', urls); return Promise.resolve({ sent: (urls || []).length }); } },
    mounts: { register: function (m) { console.log('[mock] mounts.register', m); return Promise.resolve(true); } },
  };
})(window);
