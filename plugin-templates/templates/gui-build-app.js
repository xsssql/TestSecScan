// __TITLE__（GUI 示例插件构建产物）
// 说明：本文件是 GUI 目标插件的“编译后产物”，可直接被 GUI 外部插件 SDK 加载
// （插件页面为 iframe，引入 tss-sdk.js 后通过 window.tss 调用宿主能力）。
(function () {
  'use strict';

  var title = '__TITLE__';
  var desc = '__DESC__';
  var actionLabel = '__ACTION_LABEL__';

  var box = document.createElement('div');
  box.style.cssText = 'padding:16px;font-family:system-ui,sans-serif;';
  box.innerHTML =
      '<h3 style="margin:0 0 8px;">' + title + '</h3>' +
      '<p style="margin:0 0 12px;color:#57606a;font-size:13px;">' + desc + '</p>' +
      '<button id="tss-act" style="padding:6px 14px;cursor:pointer;">' + actionLabel + '</button>' +
      '<pre id="tss-log" style="margin-top:12px;padding:8px;background:#f6f8fa;border-radius:4px;font-size:12px;max-height:260px;overflow:auto;">就绪</pre>';
  document.body.appendChild(box);

  var logEl = document.getElementById('tss-log');
  function log(text) {
    logEl.textContent = '[' + new Date().toLocaleTimeString() + '] ' + text + '\n' + logEl.textContent;
  }

  document.getElementById('tss-act').addEventListener('click', function () {
    __ACTION_JS__
  });

  log('插件已加载（window.tss 可用: ' + !!(window.tss) + '）');
})();
