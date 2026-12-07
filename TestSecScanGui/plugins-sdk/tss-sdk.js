/**
 * TestSecScanGui 外部插件 SDK
 * 版本：1.10.1（2026-10-22：握手等待加 10s 超时，宿主映射异常时不再让页面永久“刷新中”）；
 *       1.10.0（2026-10-22：tss.plugin.command —— 向本插件（或指定扫描节点上的本插件）发送
 *                  **自定义指令**并聚合各节点结果；command/payload 由插件自己定义，平台只透传）
 *       1.9.0（2026-10-13：tss.system.getPluginState / onPluginStateChange —— **本插件自身**的
 *                  启用/停用状态（与「插件商店」卡片的 已启用/已停用 同源，由宿主管理）：
 *                  插件页头部的状态芯片据此显示「已启用/已停用」，不再拿控制器 TCP 连接状态
 *                  冒充"插件的状态"（用户要求：插件页要显示插件自己的状态）
 *       1.8.0（2026-10-13：tss.fs.dnsGet / dnsSet —— DNS 语义化能力（Windows 在注册表、
 *                  macOS 走 scutil，**不是文件**，故与 readFile/writeFile 分开）；
 *                  同时 fs.readFile / writeFile 支持**逻辑键**（system.hosts 等），
 *                  跨平台路径由宿主解析 —— 插件不再需要自己拼平台路径、
 *                  也不再依赖任何内置 hostsdns 指令）
 *       1.7.0（2026-10-13：tss.fs.readFile / writeFile —— 通用系统文件读写能力：
 *                  插件自己指定路径、宿主按「插件目录沙箱」（host=gui）放行或拒绝。
 *                  与 hostsdns 的区别：后者是"宿主替你操作某个固定目标"，本组是通用文件能力，
 *                  故插件读写本机文件**不再依赖任何内置指令**）
 *       1.6.0（2026-10-12：tss.fs.register 支持 perms 声明 —— 条目登记时声明该行为**需要**的权限
 *                  （read/write/create/exec 子集），管理员界面上未声明的权限置灰；登记仍不等于放行）
 *       1.5.0（2026-10-12：tss.fs —— 插件目录沙箱登记（register / getRegistry）：插件访问自身插件目录以外的路径必须先登记，
 *                  登记不等于放行，权限由管理员在「插件商店 > 设置 > 插件目录沙箱」逐条开启）
 *       1.4.0（2026-09-28：tss.system.getOnlineNodes —— 查询当前在线节点清单（扫描节点/AiAgent），插件「目标节点」下拉数据源）
 *       1.3.0（2026-09-27：tss.hostsdns —— 读取/设置目标节点（gui/controller/scan/aiagent）系统 Hosts 与 DNS）
 *       1.2.0（2026-09-27：tcp.monitor —— 订阅与控制器的全部收发帧，TCP 数据监控器核心接口）
 *       1.1.1（2026-09-27：宿主会话丢失自愈——收 NOT_READY 自动重握手并重试一次）
 *       1.1.0（2026-09-27：主题基座样式 + theme:changed 自动应用变量 + 模式下发）
 *
 * 用法：插件入口页面引入本文件后即可使用全局对象 window.tss
 *   <script src="tss-sdk.js"></script>
 *
 * 设计说明：
 * - 插件运行在 tss-plugin://<pluginId>/... 的 iframe 沙箱中，与宿主通过 postMessage 通信；
 * - 本 SDK 封装全部通信细节（握手、RPC 请求/响应、事件订阅、主题变量注入）；
 * - 插件永远不能直接修改宿主 DOM，一切能力通过本 SDK 暴露的受控 API 获得；
 * - 未在 plugin.json 的 permissions 中声明的能力，宿主会拒绝并返回 PERMISSION_DENIED。
 *
 * 主题适配（2026-09-27 规范，详见 plugins/README.md「主题适配」一节）：
 * - 宿主在握手（tss:ready）与主题变化（theme:changed）时下发 --tss-* 语义变量与 mode；
 * - SDK 把变量写入 documentElement，并自动注入**主题基座样式**（html/body 底色文字、
 *   表单控件、color-scheme、滚动条），插件零改动即可获得基本跟随能力；
 * - 插件自定义样式请使用 var(--tss-*)（规范名），不要硬编码颜色；
 *   基座为低特异性元素选择器，插件类样式可正常覆盖。
 *
 * API 一览（详见 plugins/README.md）：
 *   tss.tcp / tss.task / tss.vuln / tss.scanResult / tss.crypto /
 *   tss.system / tss.replay / tss.config / tss.pluginConfig /
 *   tss.plugin / tss.ui / tss.theme / tss.events / tss.aiagent
 */
(function (global) {
  'use strict';

  // 当前 SDK 协议版本（与宿主 PluginBridge 校验）
  var API_VERSION = 1;
  // RPC 默认超时（毫秒），与宿主保持一致
  var INVOKE_TIMEOUT = 15000;
  // 重新握手等待上限（毫秒）：超时后放弃自愈，按原错误 reject，避免 Promise 永久挂起
  var REHANDSHAKE_TIMEOUT = 5000;
  // 首次握手等待上限（毫秒）：宿主未注册本插件页/映射错乱时不能让调用方永久 pending
  //（真实故障：插件 iframe 的 message 被归到其它插件，页面按钮一直显示“刷新中”）
  var READY_TIMEOUT = 10000;

  // 插件 id 从 URL 的 host 部分解析：tss-plugin://<pluginId>/index.html
  var pluginId = '';
  try {
    pluginId = global.location.host || '';
  } catch (e) {
    pluginId = '';
  }

  var ready = false;          // 是否收到宿主 tss:ready
  var readyWaiters = [];      // 等待 ready 的 Promise 回调
  var readyAgainWaiters = []; // 等待「重新握手」的 tss:ready 回调（自愈用，不重置 ready）
  var rehandshakeWait = null; // 进行中的重新握手（多个失败共用一次，防握手风暴）
  var seq = 0;                // RPC 请求自增 id
  var pending = Object.create(null); // 进行中的 RPC 请求 { id: { resolve, reject, timer } }
  var eventListeners = Object.create(null); // 事件名 -> Set<cb>
  var tcpCallbacks = Object.create(null);   // TCP 通道 -> Set<cb>（tss.tcp.subscribe 用）
  // 插件指令：requestId -> {pluginId, onResult}。共用**一个**通道订阅，
  // 避免并发调用 tss.plugin.command 时"先完成的那条取消订阅、后一条收不到结果"。
  var pluginCommandHandlers = Object.create(null);
  var pluginCommandSub = null;
  var themeCssVars = {};      // 最近一次主题变量
  var themeMode = 'light';    // 最近一次主题模式（'light'|'dark'）
  var baseStyleEl = null;     // 主题基座样式节点（只注入一次，变量变化实时生效）

  /** 向宿主发送 postMessage（结构克隆，只传 JSON 兼容数据） */
  function post(msg) {
    try {
      global.parent.postMessage(msg, '*');
    } catch (e) {
      console.error('[tss-sdk] postMessage 失败:', e);
    }
  }

  /** 统一错误对象构造 */
  function makeError(code, message) {
    var err = new Error(message || code);
    err.code = code;
    return err;
  }

  /** SDK 就绪 Promise：等宿主回 tss:ready */
  function whenReady() {
    if (ready) return Promise.resolve();
    return new Promise(function (resolve, reject) {
      var done = false;
      function waiter() {
        if (done) return;
        done = true;
        clearTimeout(timer);
        resolve();
      }
      var timer = setTimeout(function () {
        if (done) return;
        done = true;
        var i = readyWaiters.indexOf(waiter);
        if (i >= 0) readyWaiters.splice(i, 1);
        reject(makeError('NOT_READY', '插件页与 GUI 宿主握手超时（宿主未注册本插件页，请重启 GUI 后重开插件页）'));
      }, READY_TIMEOUT);
      readyWaiters.push(waiter);
    });
  }

  /**
   * 等待「下一次」tss:ready（自愈用：宿主会话状态丢失时重新握手）。
   * 与 whenReady 的区别：不消费已为 true 的 ready 状态，必定等到新握手或超时。
   * @returns Promise<boolean> true=收到新握手，false=超时（调用方按原错误 fail）
   */
  function awaitReadyAgain() {
    return new Promise(function (resolve) {
      var done = false;
      var idx = readyAgainWaiters.length;
      var timer = setTimeout(function () {
        if (done) return;
        done = true;
        var i = readyAgainWaiters.indexOf(waiter);
        if (i >= 0) readyAgainWaiters.splice(i, 1);
        resolve(false);
      }, REHANDSHAKE_TIMEOUT);
      function waiter() {
        if (done) return;
        done = true;
        clearTimeout(timer);
        resolve(true);
      }
      readyAgainWaiters.splice(idx, 0, waiter);
    });
  }

  /**
   * 重新握手（幂等）：宿主侧会话状态丢失时自愈。
   * 多个并发失败的请求共用同一次握手，避免握手风暴；返回 true=已重新就绪。
   */
  function rehandshake() {
    if (!rehandshakeWait) {
      rehandshakeWait = awaitReadyAgain().then(function (ok) {
        rehandshakeWait = null;
        return ok;
      });
      post({ type: 'tss:handshake', pluginId: pluginId, apiVersion: API_VERSION });
    }
    return rehandshakeWait;
  }

  /**
   * 重新握手后补订阅 TCP 通道（host 会话若被重建，订阅一并恢复）。
   * replay=false：页面自身状态还在，不重放历史，避免业务重复消费。
   */
  function resubscribeAll() {
    Object.keys(tcpCallbacks).forEach(function (ch) {
      if (tcpCallbacks[ch] && tcpCallbacks[ch].size > 0) {
        post({ type: 'tss:subscribe', channel: ch, replay: false });
      }
    });
  }

  /**
   * 发起 RPC 请求
   * @param method SDK 方法路径，如 task.list（宿主按此做权限校验）
   * @param args 传给宿主处理器的参数数组
   * @returns Promise，成功 resolve result，失败 reject { code, message }
   */
  function invoke(method) {
    var args = Array.prototype.slice.call(arguments, 1);
    return whenReady().then(function () { return sendInvoke(method, args, false); });
  }

  /**
   * 真正投递一次 tss:invoke 并等待 tss:response。
   * pending 上同时记住 method/args/retried，供 NOT_READY 自愈时原样重试一次。
   */
  function sendInvoke(method, args, retried) {
    return new Promise(function (resolve, reject) {
      var id = 'r' + (++seq);
      var timer = setTimeout(function () {
        delete pending[id];
        reject(makeError('TIMEOUT', '请求超时: ' + method));
      }, INVOKE_TIMEOUT);
      pending[id] = {
        resolve: resolve, reject: reject, timer: timer,
        method: method, args: args, retried: !!retried
      };
      post({ type: 'tss:invoke', id: id, method: method, args: args });
    });
  }

  /** 订阅/取消订阅 TCP 通道（由宿主转发 tcp:data 事件） */
  function subscribeChannel(channel) {
    return whenReady().then(function () {
      return new Promise(function (resolve) {
        post({ type: 'tss:subscribe', channel: channel, replay: true });
        resolve();
      });
    });
  }
  function unsubscribeChannel(channel) {
    post({ type: 'tss:unsubscribe', channel: channel });
  }

  /** 注册回调并订阅通道（tcp.subscribe 与 tss.aiagent.on* 共用），返回 Promise<取消函数> */
  function subscribeWithCb(channel, cb) {
    if (typeof cb !== 'function') return Promise.resolve(function () {});
    if (!tcpCallbacks[channel]) tcpCallbacks[channel] = new Set();
    tcpCallbacks[channel].add(cb);
    return subscribeChannel(channel).then(function () {
      return function () {
        if (tcpCallbacks[channel]) tcpCallbacks[channel].delete(cb);
        unsubscribeChannel(channel);
      };
    });
  }

  /**
   * 确保 PluginCommandResult 通道只订阅一次，并按 requestId 把结果分发给对应的调用。
   * 订阅生命周期：插件页存活期间保持（单通道开销可忽略；宿主也只在有订阅者时转发）。
   */
  function ensurePluginCommandSubscription() {
    if (pluginCommandSub) return pluginCommandSub;
    pluginCommandSub = subscribeWithCb('PluginCommandResult', function (c1, c2, c3, c4, source, data) {
      var d = data;
      if (typeof d === 'string') {
        try { d = JSON.parse(d); } catch (e) { return; }
      }
      if (!d || typeof d !== 'object' || Array.isArray(d)) return;
      if (d.Data && typeof d.Data === 'object' && !Array.isArray(d.Data)) d = d.Data;
      var h = d && d.requestId ? pluginCommandHandlers[d.requestId] : null;
      if (!h) return;
      if (d.pluginId && d.pluginId !== h.pluginId) return;
      h.onResult(d);
    }).catch(function (e) {
      // 订阅失败（如宿主拒绝）：清掉缓存，下一次调用重新尝试
      pluginCommandSub = null;
      throw e;
    });
    return pluginCommandSub;
  }

  /**
   * 向指定插件（或其扫描节点侧实现）发送一条**自定义指令**（1.10.0 新增，公开能力）。
   *
   * 插件开发定位：平台不理解 command/payload 的业务语义，只负责把指令送到目标扫描节点上
   * 该插件的 `应用_OnPluginCommand` 导出函数，并把插件 [RESP] 原样带回。
   * 因此 stop/restart/reload-config 等命令名与载荷结构**完全由插件自己定义**。
   *
   * options:
   *   command    {string}  必填，插件自定义指令名（如 'stop' / 'restart' / 'reload-config'）
   *   pluginId   {string}  选填，默认当前插件 id（tss.meta.pluginId）
   *   nodeUuid   {string}  选填，只发给指定扫描节点；留空 = 全部在线扫描节点
   *   payload    {any}     选填，任意 JSON，原样传给插件
   *   timeoutMs  {number}  选填，等待全部节点结果的总超时（默认 20000，范围 1000~300000）
   *   onProgress {function} 选填，(result, info) 每收到一个节点结果回调一次；
   *                        info = {received, expected, okCount, failCount}
   *
   * @returns Promise<{
   *   ok: boolean, requestId: string, dispatched: number, nodes: string[],
   *   results: object[], errors: string[], timedOut: boolean,
   *   okCount: number, failCount: number
   * }>
   */
  function pluginCommand(options) {
    var opt = options || {};
    var command = String(opt.command == null ? '' : opt.command).trim();
    if (!command) return Promise.reject(makeError('INVALID_ARGS', 'command 不能为空'));
    var targetPlugin = String(opt.pluginId == null ? (pluginId || '') : opt.pluginId).trim();
    if (!targetPlugin) return Promise.reject(makeError('INVALID_ARGS', 'pluginId 不能为空'));
    var targetNode = String(opt.nodeUuid == null ? '' : opt.nodeUuid).trim();
    var timeoutMs = Number(opt.timeoutMs) || 20000;
    if (timeoutMs < 1000) timeoutMs = 1000;
    if (timeoutMs > 300000) timeoutMs = 300000;
    var requestId = 'pc-' + Date.now() + '-' + Math.random().toString(36).slice(2, 8);
    var results = [];
    var expected = 0;
    var nodeList = [];
    var errors = [];
    var finished = false;
    var timer = null;

    return new Promise(function (resolve) {
      function counts() {
        var ok = 0;
        results.forEach(function (r) { if (r && r.success === true) { ok++; } });
        return { okCount: ok, failCount: results.length - ok };
      }
      function finish(timedOut) {
        if (finished) return;
        finished = true;
        if (timer) { clearTimeout(timer); timer = null; }
        delete pluginCommandHandlers[requestId];
        var c = counts();
        resolve({
          ok: !timedOut && errors.length === 0 && c.okCount > 0 && c.failCount === 0,
          requestId: requestId,
          dispatched: expected,
          nodes: nodeList.slice(),
          results: results.slice(),
          errors: errors.slice(),
          timedOut: !!timedOut,
          okCount: c.okCount,
          failCount: c.failCount,
        });
      }
      function maybeFinish() {
        if (expected > 0 && results.length >= expected) finish(false);
      }
      function handleResult(data) {
        var d = data;
        if (typeof d === 'string') {
          try { d = JSON.parse(d); } catch (e) { return; }
        }
        if (!d || typeof d !== 'object' || Array.isArray(d)) return;
        // 兼容宿主交付整帧 {CommandA,Data} 的形态
        if (d.Data && typeof d.Data === 'object' && !Array.isArray(d.Data)) d = d.Data;
        if (d.pluginId && d.pluginId !== targetPlugin) return;
        if (d.requestId && d.requestId !== requestId) return;
        results.push(d);
        if (typeof opt.onProgress === 'function') {
          var c = counts();
          try {
            opt.onProgress(d, { received: results.length, expected: expected, okCount: c.okCount, failCount: c.failCount });
          } catch (e) { /* 回调异常不影响聚合 */ }
        }
        maybeFinish();
      }

      timer = setTimeout(function () { finish(true); }, timeoutMs);
      // 先登记本次 requestId 的处理器，再确保共享订阅，最后发指令：
      // 结果可能在 accepted 回包之前就到达（节点执行很快），必须提前就绪。
      pluginCommandHandlers[requestId] = { pluginId: targetPlugin, onResult: handleResult };
      ensurePluginCommandSubscription().then(function () {
        return invoke('tcp.request', 'PluginCommand', {
          pluginId: targetPlugin,
          command: command,
          nodeUuid: targetNode,
          payload: opt.payload === undefined ? {} : opt.payload,
          requestId: requestId,
        }, 10000);
      }).then(function (r) {
        var d = (r && (r.Data || r)) || {};
        if (!d.success) {
          errors.push(String(d.error || '插件指令下发失败'));
          finish(false);
          return;
        }
        expected = Number(d.dispatched) || 0;
        nodeList = Array.isArray(d.nodes) ? d.nodes.slice() : [];
        if (Array.isArray(d.errors)) errors = d.errors.map(String);
        if (expected === 0) {
          errors.push('没有在线扫描节点');
          finish(false);
          return;
        }
        maybeFinish();
      }).catch(function (e) {
        errors.push(String((e && e.message) || e));
        finish(false);
      });
    });
  }

  /** 注册/触发自定义事件 */
  function onEvent(name, cb) {
    if (typeof cb !== 'function') return function () {};
    if (!eventListeners[name]) eventListeners[name] = new Set();
    eventListeners[name].add(cb);
    return function () {
      if (eventListeners[name]) eventListeners[name].delete(cb);
    };
  }
  function emitEvent(name, payload) {
    var cbs = eventListeners[name];
    if (!cbs) return;
    cbs.forEach(function (cb) {
      try { cb(payload); } catch (e) { console.error('[tss-sdk] 事件回调异常:', e); }
    });
  }

  /** 接收宿主消息 */
  function onMessage(ev) {
    var msg = ev && ev.data;
    if (!msg || typeof msg !== 'object') return;

    switch (msg.type) {
      case 'tss:ready':
        ready = true;
        themeCssVars = (msg.theme && msg.theme.cssVars) || {};
        themeMode = (msg.theme && msg.theme.mode) || 'light';
        applyTheme(themeCssVars, themeMode);
        readyWaiters.splice(0).forEach(function (fn) { fn(); });
        // 自愈等待者（重新握手）：唤醒后补订阅 TCP 通道（宿主会话重建时订阅随之丢失）
        readyAgainWaiters.splice(0).forEach(function (fn) { fn(); });
        resubscribeAll();
        break;

      case 'tss:error':
        // 握手失败（如 API 版本不匹配），插件应提示开发者
        console.error('[tss-sdk] 宿主拒绝握手:', msg.code, msg.message);
        break;

      case 'tss:response': {
        var p = pending[msg.id];
        if (!p) return;
        clearTimeout(p.timer);
        delete pending[msg.id];
        var errCode = msg.error && msg.error.code;
        if (msg.ok) {
          p.resolve(msg.result);
          break;
        }
        var err = makeError(errCode, msg.error && msg.error.message);
        // 自愈（2026-09-27）：宿主侧会话状态丢失（插件清单重扫/HMR/重装）会让它把
        // 活着且已握手的插件页当成「未握手」→ 每次调用都回 NOT_READY，页面从此报废。
        // NOT_READY 说明宿主**没有执行**该 handler，重试无副作用 ⇒ 重新握手后原样重试一次。
        if (errCode === 'NOT_READY' && !p.retried) {
          rehandshake().then(function (ok) {
            if (!ok) { p.reject(err); return; }
            sendInvoke(p.method, p.args, true).then(p.resolve, p.reject);
          });
          break;
        }
        p.reject(err);
        break;
      }

      case 'tss:event':
        if (msg.name === 'tcp:data') {
          // TCP 数据事件：分发到对应通道的回调，参数与 tcpBus 一致
          var channel = msg.payload && msg.payload.channel;
          var cbs = tcpCallbacks[channel];
          if (cbs) {
            var args = msg.payload.args || [];
            cbs.forEach(function (cb) {
              try { cb.apply(null, args); } catch (e) { console.error('[tss-sdk] TCP 回调异常:', e); }
            });
          }
        } else {
          // 主题变化：SDK 先自动应用新变量/模式（零改动跟随），再通知插件回调
          if (msg.name === 'theme:changed' && msg.payload && msg.payload.cssVars) {
            themeCssVars = msg.payload.cssVars;
            themeMode = msg.payload.mode || themeMode;
            applyTheme(themeCssVars, themeMode);
          }
          emitEvent(msg.name, msg.payload);
        }
        break;

      default:
        break;
    }
  }
  global.addEventListener('message', onMessage);

  /**
   * 主题基座样式（2026-09-27）：只注入一次。
   * 低特异性元素选择器兜底——插件零改动即可跟随主题（html/body 底色与文字、
   * 原生表单控件、color-scheme、滚动条）；插件自己的类样式可正常覆盖基座。
   */
  function ensureBaseStyle() {
    if (baseStyleEl || !global.document || !global.document.head) return;
    baseStyleEl = global.document.createElement('style');
    baseStyleEl.setAttribute('data-tss-sdk-base', '1');
    baseStyleEl.textContent = [
      'html{color-scheme:light}',
      'html[data-tss-mode="dark"]{color-scheme:dark}',
      'html,body{background-color:var(--tss-bg,#f6f8fb);color:var(--tss-fg,#1f2937)}',
      'input,select,textarea{background-color:var(--tss-panel,#ffffff);border-color:var(--tss-border,#e2e8f0);color:var(--tss-fg,#1f2937)}',
      'input::placeholder,textarea::placeholder{color:var(--tss-fg-dim,#94a3b8)}',
      'a{color:var(--tss-primary,#2563eb)}',
      '*::-webkit-scrollbar{width:10px;height:10px}',
      '*::-webkit-scrollbar-track{background:transparent}',
      '*::-webkit-scrollbar-thumb{background:var(--tss-border,#c9d1d9);border-radius:6px;border:2px solid transparent;background-clip:padding-box}',
      '*::-webkit-scrollbar-thumb:hover{background:var(--tss-fg-dim,#a8b3c5);border:2px solid transparent;background-clip:padding-box}',
    ].join('\n');
    global.document.head.appendChild(baseStyleEl);
  }

  /** 把宿主下发的主题变量写入插件页面根元素，插件 CSS 统一使用 var(--tss-*) */
  function applyTheme(cssVars, mode) {
    try {
      var root = global.document.documentElement;
      if (mode) root.setAttribute('data-tss-mode', mode);
      Object.keys(cssVars || {}).forEach(function (key) {
        root.style.setProperty(key, cssVars[key]);
      });
      ensureBaseStyle();
    } catch (e) {
      console.warn('[tss-sdk] 主题变量注入失败:', e);
    }
  }

  // ============================================================
  // 对外暴露的 SDK 对象
  // ============================================================
  var tss = {
    /** 插件元信息 */
    meta: {
      pluginId: pluginId,
      // 与文件头「版本：x.y.z」同步（升级 SDK 时两处一起改；护栏见 tests/pluginSdkHandshake.test.ts）
      sdkVersion: '1.10.1',
      apiVersion: API_VERSION,
    },

    /** TCP 消息：订阅 / 发送 / 状态（等价宿主 tcpBus 与 window.api.TcpSend） */
    tcp: {
      /**
       * 发送 TCP 消息到控制器
       * 参数与宿主 window.api.TcpSend 完全一致：
       * TcpSend('MainGui', 'GetTaskList', '', '', JSON.stringify({CommandA:'GetTaskList'}))
       */
      send: function (commStr1, commStr2, commStr3, commStr4, msg) {
        return invoke('tcp.send', commStr1, commStr2, commStr3, commStr4, msg);
      },
      /** 订阅 TCP 返回通道（如 GetTaskList / GetSetConfig / GetVulnList），默认回放历史缓存 */
      subscribe: function (channel, cb) {
        return subscribeWithCb(channel, cb);
      },
      /** 取消订阅 TCP 通道 */
      unsubscribe: function (channel, cb) {
        if (tcpCallbacks[channel]) tcpCallbacks[channel].delete(cb);
        unsubscribeChannel(channel);
      },
      /** 订阅 TCP 连接状态变化，返回取消函数 */
      onStatusChange: function (cb) {
        return onEvent('tcp:status', cb);
      },
      /**
       * 订阅与控制器的**全部收发帧**（2026-09-27，tcp.monitor）。
       * 数据源挂在宿主 TCP 客户端的收/发两个必经点（解密+拆帧之后），包含主进程自身
       * 消费的帧（节点日志/自推送回执）——是真正的"全部帧"。
       * 回调参数 frame = {
       *   dir: 'send'|'recv',            // 方向（相对 GUI）
       *   cmd1, cmd2, cmd3, cmd4: string, // 一~四级指令（cmd4 常为节点 UUID）
       *   source: string,                 // 来源标识（收方向，控制器 stampIdentity）
       *   ts: number,                     // Date.now()
       *   size: number,                   // body 原始字节数
       *   body: string|null,              // utf8 文本（二进制帧为 null，只报元信息）
       *   json: any,                      // body 可 JSON.parse 时为对象，否则 undefined
       *   truncated?: boolean,            // body 超过 64KB 被截断
       * }。
       * 需要插件 manifest 声明 tcp.* 权限；返回取消函数（自动 tcp.monitorStop）。
       */
      monitor: function (cb) {
        if (typeof cb !== 'function') return Promise.resolve(function () {});
        var offEvent = onEvent('tcp:frame', cb);
        return invoke('tcp.monitor').then(function () {
          return function () {
            offEvent();
            invoke('tcp.monitorStop');
          };
        });
      },
    },

    /** 任务 */
    task: {
      list: function () { return invoke('task.list'); },
      detail: function (id) { return invoke('task.detail', id); },
      create: function (params) { return invoke('task.create', params); },
      start: function (id) { return invoke('task.start', id); },
      pause: function (id) { return invoke('task.pause', id); },
      resume: function (id) { return invoke('task.resume', id); },
      delete: function (id) { return invoke('task.delete', id); },
    },

    /** 漏洞 */
    vuln: {
      list: function (filters) { return invoke('vuln.list', filters || {}); },
      detail: function (id) { return invoke('vuln.detail', id); },
      share: function (ids) { return invoke('vuln.share', ids); },
      export: function (ids, format) { return invoke('vuln.export', ids, format); },
    },

    /** 扫描结果 */
    scanResult: {
      list: function (filters) { return invoke('scanResult.list', filters || {}); },
      detail: function (taskIde, opts) { return invoke('scanResult.detail', taskIde, opts || {}); },
      onUpdate: function (cb) { return onEvent('scanResult:changed', cb); },
      export: function (taskIde, format) { return invoke('scanResult.export', taskIde, format); },
      compare: function (taskIde, params) { return invoke('scanResult.compare', taskIde, params); },
    },

    /** 编码解码与哈希 */
    crypto: {
      encode: function (input, encoding, header) { return invoke('crypto.encode', input, encoding, header); },
      decode: function (rawBytes, encoding, header) { return invoke('crypto.decode', rawBytes, encoding, header); },
      detectEncoding: function (header, rawBytes) { return invoke('crypto.detectEncoding', header, rawBytes); },
      getEncodingTypes: function (excludes) { return invoke('crypto.getEncodingTypes', excludes || []); },
      encodeFile: function (filePath, targetEncoding) { return invoke('crypto.encodeFile', filePath, targetEncoding); },
      hash: function (data, algorithm) { return invoke('crypto.hash', data, algorithm); },
      hashFile: function (filePath, algorithm) { return invoke('crypto.hashFile', filePath, algorithm); },
      getHashes: function () { return invoke('crypto.getHashes'); },
      onHashProgress: function (cb) { return onEvent('crypto:hashProgress', cb); },
    },

    /** 系统总览 */
    system: {
      getOverview: function () { return invoke('system.getOverview'); },
      onOverviewChange: function (cb) { return onEvent('overview:changed', cb); },
      getTcpStatus: function () { return invoke('system.getTcpStatus'); },
      onTcpStatusChange: function (cb) { return onEvent('tcp:status', cb); },
      /** 当前在线节点清单（1.4.0）：{ ok, scanNodes:[{uuid,name,hostname,ip}], aiAgents:[{uuid,name,hostname,ip}] } */
      getOnlineNodes: function () { return invoke('system.getOnlineNodes'); },
      /**
       * **本插件自身**的启用/停用状态（1.9.0）：{ pluginId, enabled }。
       * 与「插件商店」卡片上的 已启用/已停用 同一份数据（宿主 pluginHost 的停用表），
       * 插件页头部状态芯片用它显示"插件的状态"，而不是控制器 TCP 连接状态。
       * 注：停用的插件不会被宿主挂载（也就没有插件页），故页面里读到的通常是 enabled:true；
       * 该接口的意义是让插件显示**真实来源**的状态，并在被停用的一刻收到 plugin:state 事件。
       */
      getPluginState: function () { return invoke('system.getPluginState'); },
      /** 订阅本插件启用状态变化（1.9.0）：cb({ pluginId, enabled })；返回取消订阅函数 */
      onPluginStateChange: function (cb) { return onEvent('plugin:state', cb); },
    },

    /** 数据包重放 */
    replay: {
      list: function () { return invoke('replay.list'); },
      read: function (filename) { return invoke('replay.read', filename); },
      write: function (filename, jsonData) { return invoke('replay.write', filename, jsonData); },
      delete: function (filename) { return invoke('replay.delete', filename); },
      selectFile: function () { return invoke('replay.selectFile'); },
      sendRaw: function (rawBase64, targetHost) { return invoke('replay.sendRaw', rawBase64, targetHost); },
      sendStruct: function (options) { return invoke('replay.sendStruct', options); },
      httpReplay: function (options) { return invoke('replay.httpReplay', options); },
    },

    /** 全局设置（底层 GetSetConfig） */
    config: {
      get: function (key) { return invoke('config.get', key); },
      set: function (key, value) { return invoke('config.set', key, value); },
      getAll: function () { return invoke('config.getAll'); },
    },

    /** 插件自身配置（持久化，manifest 配置表单共享同一份数据） */
    pluginConfig: {
      get: function (key) { return invoke('pluginConfig.get', key); },
      set: function (key, value) { return invoke('pluginConfig.set', key, value); },
      getAll: function () { return invoke('pluginConfig.getAll'); },
    },

    /** UI 提示 */
    ui: {
      notify: function (msg, level) { return invoke('ui.notify', msg, level); },
      alert: function (title, message) { return invoke('ui.alert', title, message); },
    },

    /** 主题（全局美化：插件页面使用宿主注入的 --tss-* CSS 变量） */
    theme: {
      get: function () { return Promise.resolve(Object.assign({}, themeCssVars)); },
      onChange: function (cb) { return onEvent('theme:changed', cb); },
      /** 设置宿主全局主题：'light' | 'dark'（内置两档快捷切换） */
      setMode: function (mode) { return invoke('theme.setMode', mode); },
      /** 读取宿主当前主题模式（真实明暗：base=dark 的插件主题返回 'dark'） */
      getMode: function () { return invoke('theme.getMode'); },
      /** 读取宿主当前主题名（'light'|'dark'|插件主题名，主题中心类插件高亮用） */
      getCurrent: function () { return invoke('theme.getCurrent'); },
      /**
       * 注册自定义主题（2026-09-27：第三方主题插件核心接口）。
       * @param {Object} t { name, label, base: 'light'|'dark', css }
       *   name：唯一键；css 为以 html[data-theme='<name>'] 为根的完整覆盖规则
       *   （可参考主题中心插件的 source/theme.css 作为起点）。
       */
      register: function (t) { return invoke('theme.register', t || {}); },
      /** 激活主题（内置 light/dark 或已注册的插件主题名） */
      activate: function (name) { return invoke('theme.activate', name); },
      /** 列出全部可选主题（含其它插件注册的） */
      list: function () { return invoke('theme.list'); },
    },

    /** 宿主事件订阅（menu:click / task:changed / config:changed 等） */
    events: {
      on: onEvent,
      emit: emitEvent, // 仅供插件内部事件使用，宿主事件由宿主推送
    },

    /**
     * 挂载点注册（2026-09-26 新增，代码式挂载）：
     * 插件在页面代码里调用 tss.mounts.register({ mountPoint, title, open })，
     * 宿主按 mountPoint 把入口渲染到对应位置（如 dynamic_plugins=左侧树「动态插件」分区）。
     * mount.open：点击行为 —— 'panel:<name>' 打开宿主内置配置面板（如 panel:sqlmap / panel:exttools）；
     * 留空 = 打开本插件自身的 iframe 页签（gui 部分已安装时）。
     */
    mounts: {
      register: function (mount) { return invoke('mounts.register', mount || {}); },
    },

    /** 通用 TCP 请求（发送 + 等待同名回包，2026-09-26 新增） */
    tcpRequest: {
      request: function (command, data, timeoutMs) { return invoke('tcp.request', command, data, timeoutMs); },
    },

    /**
     * 插件自定义指令（1.10.0 新增，公开能力）：
     *   tss.plugin.command({command, nodeUuid?, payload?, timeoutMs?, onProgress?})
     * 把指令送到本插件在扫描节点侧的「应用_OnPluginCommand」，聚合各节点结果后返回。
     * command/payload 的语义完全由插件自己定义，平台只透传（不设 action 白名单）。
     * 需要 manifest 声明 tcp.*（或 tcp.request）权限。
     */
    plugin: {
      command: pluginCommand,
    },

    /**
     * Hosts/DNS 管理（2026-09-27 新增，Hosts/DNS 管理工具插件核心接口）。
     * target: 'gui'（本机，走宿主主进程）/ 'controller'（控制器本机）/
     *         'scan:<uuid>' / 'aiagent:<uuid>'（控制器转发对应节点）。
     * 需要 manifest 声明 hostsdns.* 权限。修改 hosts/DNS 需要目标机器管理员/root 权限，
     * 失败时 result.error 携带系统错误文本。
     */
    hostsdns: {
      /**
       * 读取目标当前 hosts 全文与 DNS 服务器列表。
       * @returns Promise<{ ok, hosts: string, dns: string[], error? }>
       */
      get: function (target) { return invoke('hostsdns.get', target); },
      /**
       * 写入目标 hosts（**整文覆盖**，所见即所写）与 DNS（每行一个服务器；空串跳过该项）。
       * @returns Promise<{ ok, error? }>
       */
      set: function (target, data) { return invoke('hostsdns.set', target, data || {}); },
    },

    /**
     * 插件目录沙箱（2026-10-12 新增，v1.5.0）：插件访问「自身插件目录以外」路径的登记入口。
     *
     * 三段模型：插件登记 → 管理员授权（「插件商店 > 设置 > 插件目录沙箱」）→ 宿主/节点放行。
     * 插件在**初始化时**（页面 onMounted）用 register() 声明自己需要访问的外部路径；
     * 登记只是「申请」，**不自带任何权限** —— 未登记的路径在扫描节点侧一律被拒，
     * 已登记但管理员没开权限的同样被拒。
     *
     * 幂等：条目唯一键由 来源端 + 插件 id + 名称 + 路径 派生，重复登记不会堆积；
     * 也**不会覆盖**管理员已经调整过的权限位（所以每次启动都登记是安全的）。
     * 同一需求在不同平台路径不同时，请分别登记多条（如 hosts 文件在 Windows 与 Linux 是两个路径），
     * 用 platforms 标注适用平台（'windows' / 'linux' / 'darwin'；留空 = 全部平台）。
     * 同一路径在不同**端**（gui/控制器/扫描节点/AiAgent）是两条独立记录：本接口跑到哪里就登记哪个端。
     *
     * 需要在 plugin.json 的 permissions 里声明 fs.* 权限。
     */
    fs: {
      /**
       * 登记一条外部路径（幂等，登记 ≠ 放行）。
       * @param {{ name?: string, kind?: 'file'|'dir', path: string,
       *           platforms?: string[], perms?: string[], reason?: string }} entry
       *        name 建议给人类可读的名字（留空则宿主用路径末段兜底）；
       *        perms 声明**该行为需要**的权限（read/write/create/exec 的子集，留空 = 未声明）。
       *          管理员界面上只有声明的权限可点，其余置灰 —— 如只读写一个配置文件就写
       *          ['read','write']，表示「创建」「执行」与本行为无关。
       *          ⚠️ perms 只影响界面可点性，**不影响放行判定**：放行始终由管理员逐条开关决定。
       *        reason 建议说明用途，管理员据此判断是否授权。
       * @returns Promise<{ success: boolean, id?: string, error?: string }>
       */
      register: function (entry) { return invoke('fs.register', entry || {}); },
      /**
       * 读回整份沙箱注册表（插件自查：已登记 / 已授权的条目）。
       * @returns Promise<{ master: object, entries: object[] }>
       */
      getRegistry: function () { return invoke('fs.getRegistry'); },

      /**
       * 读本机文件（1.7.0 新增）。
       *
       * 与 `tss.hostsdns` 的分工：hostsdns 是"宿主替你操作某个固定目标"（面向具体业务，
       * 如 hosts/DNS）；本接口是**通用文件能力** —— 你自己指定路径，宿主只按
       * 「插件目录沙箱」（host=gui）放行或拒绝。因此读写本机文件**不再依赖任何内置指令**。
       *
       * ★ 授权：登记 ≠ 放行。首次读取未登记的路径会**自动登记**该条目（权限位默认全关）
       * 并抛 `FS_CAPABILITY_DENIED`；管理员在「插件商店 > 设置 > 插件目录沙箱」为 gui 端
       * 开启读权限后才会真正返回内容。
       * 建议在插件初始化时先用 `fs.register` 声明要读的路径（带 reason），让管理员提前看到。
       *
       * @param {string} path **逻辑键**（推荐，跨平台由宿主解析：'system.hosts' 系统 hosts、
       *                      'system.resolv'、'system.tmp'、'user.home'）或绝对路径
       * @returns Promise<{ ok: true, data: string, path: string }>
       * @throws {code:'FS_CAPABILITY_DENIED'} 未登记 / 未授权（含"去哪里开权限"的提示）
       * @throws {code:'INVALID_ARGS'} 缺 path / 未知逻辑键
       */
      readFile: function (path) { return invoke('fs.readFile', path); },

      /**
       * 写本机文件（1.7.0 新增；整文覆盖，与 fs.readFile 同一套沙箱授权）。
       *
       * ★ 授权同上：未登记会**自动登记 + 拒绝**；需管理员开启 gui 端的**写**权限。
       * 落盘前宿主会先做门禁判定，**拒绝时一个字节都不写**。
       *
       * @param {string} path 逻辑键（同 readFile）或绝对路径
       * @param {string} data 文件全文
       * @returns Promise<{ ok: true, path: string }>
       * @throws {code:'FS_CAPABILITY_DENIED'} 未登记 / 未授权 / 只开了读没开写
       */
      writeFile: function (path, data) { return invoke('fs.writeFile', path, String(data == null ? '' : data)); },

      /**
       * 读本机 DNS（1.8.0 新增）。
       *
       * 为什么文件能力不够：Windows 的 DNS 存在**注册表**（由 netsh/PowerShell 修改）、
       * macOS 走 `scutil`/`networksetup` —— **都不是文件**，`fs.readFile` 覆盖不了。
       * 本方法把跨平台差异留给宿主，插件只表达"读本机 DNS"这个语义。
       *
       * ★ 授权：与文件能力同一套「插件目录沙箱」，条目键为逻辑键 `system.dns`，
       * 需要 gui 端的**读**权限；未登记会**自动登记 + 拒绝**。
       *
       * @returns Promise<{ ok: true, dnsAdapters: Array<{Name:string,Index?:number,Dns:string[]}> }>
       * @throws {code:'FS_CAPABILITY_DENIED'} 未登记 / 未授权
       * @throws {code:'FS_DNS_FAILED'} 宿主执行失败（权限不足等，含系统原文）
       */
      dnsGet: function () { return invoke('fs.dnsGet'); },

      /**
       * 设置本机 DNS（1.8.0 新增；按网卡定向，单个网卡失败不影响其余）。
       *
       * @param {Array<{Name:string,Index?:number,Dns:string[]}>} dnsAdapters
       *        每项一个网卡；`Dns: []`（空数组）= 该网卡还原自动获取（DHCP）。
       * @returns Promise<{ ok: true }>
       * @throws {code:'FS_CAPABILITY_DENIED'} 未登记 / 未授权（需 gui 端**写**权限）
       * @throws {code:'FS_DNS_FAILED'} 宿主执行失败（通常是没有管理员/root 权限）
       */
      dnsSet: function (dnsAdapters) { return invoke('fs.dnsSet', dnsAdapters || []); },
    },

    /**
     * 新建 Web 任务（2026-09-26 新增）：
     * 把 URL 列表发送到「新建Web任务」页面的扫描URL列表。宿主会切到新建Web任务页签，
     * URL 先暂存，任务保存拿到 TaskIde 后自动走 AddUrl 注入扫描列表。
     * @param {string[]|string} urls URL 或 URL 数组
     */
    webTask: {
      sendUrls: function (urls) { return invoke('webtask.sendUrls', urls || []); },
    },

    /**
     * AiAgent（AI 渗透代理）能力面（2026-09-26 新增）
     *
     * 会话模型：一次 AI 测试 = 一个 Session（有 SessionId）；可以归属某个扫描任务（TaskIde）。
     * 会话状态机：运行中（可实时订阅 progress 流）→ 已完成/失败（有 Conclusion/ReportMarkdown）。
     * 人机协同：Agent 执行敏感动作前会推带 PendingActionId 的 progress 事件请求授权，
     * 用 confirm({sessionId, pendingActionId, approved}) 批准或拒绝。
     *
     * 流式事件（on* 返回取消函数，回调参数为控制器原始事件对象，业务字段在 .Data）：
     *   onProgress(cb)      AiAgentProgress     实时过程流（工具调用/思考/截图/确认请求）
     *   onResult(cb)        AiAgentResult       会话产出
     *   onError(cb)         AiTaskError         任务级错误
     *   onLevelNotice(cb)   AiTaskLevelNotice   分级通告
     * 注意：progress 流只对「已登记观看」的会话推送——先 stream(sessionId, true) 再收流。
     */
    aiagent: {
      /** 拉取 AI 会话列表：listSessions({ page, pageSize }) → { Total, Tasks: [...] } */
      listSessions: function (opts) { return invoke('aiagent.listSessions', opts || {}); },
      /** 新建会话：newSession({ mode: 'chat'|'pentest', title, question })（pentest 时 question=目标 URL）；异步受理 */
      newSession: function (opts) { return invoke('aiagent.newSession', opts || {}); },
      /** 终止会话：stop(sessionId, reason) */
      stop: function (sessionId, reason) { return invoke('aiagent.stop', sessionId, reason || ''); },
      /** 人工确认 Agent 的待确认动作：confirm({ sessionId, pendingActionId, approved }) */
      confirm: function (opts) { return invoke('aiagent.confirm', opts || {}); },
      /** 重命名会话：rename(sessionId, displayName) → { Success, Message } */
      rename: function (sessionId, displayName) { return invoke('aiagent.rename', sessionId, displayName); },
      /** 删除会话：remove(sessionId) → { Success, Message }（执行中的会话控制器会拒绝） */
      remove: function (sessionId) { return invoke('aiagent.remove', sessionId); },
      /** 会话历史事件：history(sessionId, taskIde) → { Events: [...] } */
      history: function (sessionId, taskIde) { return invoke('aiagent.history', sessionId, taskIde); },
      /** 单漏洞 AI 深度分析：analyzeVuln({ taskIde, vulnHash, agentUUID, question })；产物为新 AI 会话 */
      analyzeVuln: function (opts) { return invoke('aiagent.analyzeVuln', opts || {}); },
      /** 批量漏洞 AI 分析：batchAnalyzeVulns({ taskIde, vulnHashes, agentUUID, question }) → 受理结果 */
      batchAnalyzeVulns: function (opts) { return invoke('aiagent.batchAnalyzeVulns', opts || {}); },
      /** 读取 Agent 配置（模型/能力/外部工具等） */
      getConfig: function () { return invoke('aiagent.getConfig'); },
      /** 登记/取消观看某会话的实时流：stream(sessionId, enabled) */
      stream: function (sessionId, enabled) { return invoke('aiagent.stream', sessionId, enabled !== false); },
      onProgress: function (cb) { return subscribeWithCb('AiAgentProgress', cb); },
      onResult: function (cb) { return subscribeWithCb('AiAgentResult', cb); },
      onError: function (cb) { return subscribeWithCb('AiTaskError', cb); },
      onLevelNotice: function (cb) { return subscribeWithCb('AiTaskLevelNotice', cb); },
    },
  };

  global.tss = tss;
  global.TssSdk = { version: '1.10.1' };

  // 页面加载后立即发起握手
  post({ type: 'tss:handshake', pluginId: pluginId, apiVersion: API_VERSION });
})(window);
