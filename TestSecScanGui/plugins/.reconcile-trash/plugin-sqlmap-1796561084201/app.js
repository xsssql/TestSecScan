// SqlmapApi 检测插件 —— GUI 页逻辑（Vue3 全局构建，第三方插件写法，只用平台公开插件接口）
//
// 接口使用：
//   tss.mounts.register   声明左侧树「动态插件」分区入口（open='plugin:<uuid>' 打开本页签）；
//   tss.tcpRequest.request('GetPluginConfig', {uuid})       回读控制器上的插件配置；
//   tss.tcp.send('SavePluginConfig', …)                     保存到控制器并自动下发扫描节点；
//   tss.tcpRequest.request('GetPluginStatusReport', {uuid}) 轮询各节点运行状态快照（通用接口）；
//   tss.plugin.command({command, nodeUuid?, payload?})     向本插件的扫描节点实现发送自定义指令
//                                                          （1.10.0 公开 SDK；平台只透传，stop/restart 由插件定义）。
//
// 多语言约定（2026-09-26）：宿主经 iframe src 的 ?lang=<code> 注入界面语言，
// 宿主切语言 → src 变化 → 本页自动重载并按新语言渲染。文案全部在 I18N 字典，
// HTML 模板只做 {{ i18n.xxx }} 绑定，不允许硬编码中文/英文。
//
// 配置键与扫描侧 wasm（wasmsrc/main.go 的 app_config）保持一致。

(function () {
  var uuid = (window.tss && tss.meta && tss.meta.pluginId) || '';

  // 暗色主题跟随（宿主夜间模式）：tss.theme → body.dark（2026-09-26）
  try {
    var applyTheme = function () {
      if (!window.tss || !tss.theme) return;
      tss.theme.getMode().then(function (r) {
        document.body.classList.toggle('dark', r.mode === 'dark');
      }).catch(function () {});
    };
    applyTheme();
    tss.theme.onChange(function () { applyTheme(); });
  } catch (e) { /* 宿主不支持时忽略 */ }

  var lang = 'cn';
  try {
    var m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/);
    if (m) lang = m[1];
  } catch (e) { /* 保持默认 */ }

  // ── 多语言字典（新增文案必须中英同步补齐）──
  var I18N = {
    cn: {
      title: 'SqlmapApi 检测',
      subtitle: '任务启动时自动拉起插件自带的 sqlmapapi，对每个扫描数据包做 SQL 注入检测',
      on: '正常', idle: '空闲', stale: '离线', starting: '启动中', error: '错误', stopped: '已停止', unknown: '未上报',
      cfgTitle: '检测配置', cfgDesc: '保存到控制器并自动下发所有扫描节点',
      enabled: '启用 sqlmap 注入检测', enabledOn: '已启用', enabledOff: '已停用',
      stateOn: '已启用', stateOff: '已停用',
      host: '监听地址', hostHint: 'sqlmapapi 服务绑定地址（保持默认即可）',
      port: '监听端口', portHint: '填 0 = 每个任务自动选择随机空闲端口',
      level: '检测等级 Level（1-5）', risk: '危险等级 Risk（1-3）',
      technique: '检测技术 Technique', techAll: '全部（BEUSTQ）',
      threads: '单任务并发线程', taskTimeout: '单包检测超时（秒）',
      maxConcurrent: '节点同时检测上限', maxConcurrentHint: '执行位上限：超出部分进入待提交队列（不丢包），随检测进度逐个提交；队列占满会自动扩容',
      adminToken: 'AdminToken', adminTokenHint: '仅使用外部预启动的 sqlmapapi 时填写；实例自动解析',
      closeOnTaskEnd: '任务结束关闭 sqlmapapi',
      evidenceReplay: '命中后回放取证（请求/响应数据包）',
      evidenceReplayHint: '命中注入后按「原始请求」与「按命中 payload 构造的 POC」各回放一次（走任务的安全测试代理），把真实响应原文与耗时写进扫描结果的请求/响应数据包，作为漏洞证明；关闭则只出报文不回放（不产生额外流量，但没有响应证明）',
      save: '保存配置', saved: '配置已保存并下发扫描节点 ✓', refresh: '重新读取', loadFail: '读取配置失败：',
      sdkNotReady: '插件页与 GUI 宿主握手失败：宿主可能未注册本插件页（或 iframe 映射异常）。请重启 GUI 后重新打开本插件页；若仍失败，请在插件商店重新安装本插件。',
      statusTitle: '运行状态', statusDesc: '扫描节点每 5 秒回传一次运行快照；点「刷新」可立即拉取；无任务时显示上次持久化的快照（含累计计数）',
      stRunning: '检测中', stPending: '待提交', stSubmitted: '累计提交', stDone: '已完成', stFindings: '发现注入',
      procTitle: 'sqlmapapi 程序', procRunning: '正常', procStarting: '启动中', procStopped: '已停止', procError: '错误', procUnknown: '未上报', procDisabled: '未启用',
      thNode: '节点', thPort: '端口', thProc: '程序状态', thRunning: '检测中', thPending: '待提交', thDone: '已完成', thFindings: '发现注入', thUpdated: '最近更新',
      thStatus: '状态', thUrl: 'URL', thTask: '归属任务', thElapsed: '耗时', thTime: '时间', thActions: '操作',
      stStatusRunning: '检测中', stStatusSucceeded: '成功', stStatusFailed: '失败',
      recentTitle: '最近任务', runningTitle: '正在检测（URL / 归属任务）', runEmpty: '暂无正在检测的 URL（任务未运行或尚未提交）', recentEmpty: '暂无最近任务（本次任务尚未有检测完成的数据包）', cfgNotLoaded: '配置尚未读取成功：请点上方「刷新」或重开本页，读取成功后才能保存（否则会把默认值写回）', noStatus: '暂无节点上报（未启用或任务未运行）',
      stalePrefix: '最后上报：', staleSuffix: ' · 离线',
      // ── 运维按钮（2026-10-22）──
      refreshBtn: '刷新', refreshing: '刷新中…', stopBtn: '停止', restartBtn: '重启', allNodes: '全部在线节点',
      confirmTitleStop: '确认停止 sqlmapapi？', confirmTitleRestart: '确认重启 sqlmapapi？',
      confirmBodyStop: '当前有 {running} 个数据包正在检测、{pending} 个待提交。停止后正在检测的任务会中断且结果无法回收（待提交队列会保留，重启后可继续提交）。确定停止吗？',
      confirmBodyRestart: '重启会先停止当前 sqlmapapi 进程再重新拉起。当前有 {running} 个数据包正在检测，这些检测会中断且结果无法回收（待提交队列会保留，新实例就绪后继续提交）。确定重启吗？',
      confirmBodyNode: '节点 {node} 当前有 {running} 个数据包正在检测、{pending} 个待提交。停止/重启会中断该节点上的在途检测（结果无法回收；待提交队列会保留）。确定继续吗？',
      confirmCancel: '取消', confirmOkStop: '停止', confirmOkRestart: '重启',
      ctlSending: '正在下发指令…', ctlDispatched: '指令已下发到 {n} 个扫描节点，等待执行结果…',
      ctlProgress: '已完成 {done}/{total} 个节点（失败 {fail} 个）…',
      ctlAllOk: '{n} 个节点已执行完成 ✓', ctlNodeOk: '节点 {node} 已执行完成 ✓', ctlNodeFail: '节点 {node} 执行失败：{msg}',
      ctlTimeout: '等待节点结果超时（节点可能离线或插件未加载）', ctlPartialTimeout: '等待部分节点结果超时（已完成 {done}/{total}）',
      ctlFailed: '指令下发失败：', ctlNoResult: '插件未返回结果',
      ctlSdkOld: '当前宿主 SDK 版本过低（需要 1.10.0 的 tss.plugin.command）：请重启 GUI 后再试。',
      howTitle: '工作方式与文件位置说明',
      howBodyHtml: '1. 任务启动时，扫描节点自动拉起本插件<b>自带的 sqlmapapi</b>（python 取「设置 → 高级设置 → 外部工具环境」下发的环境）；<br>2. 扫描的每个数据包经插件转发给 sqlmap 注入检测，确认注入后漏洞自动出现在漏洞列表（高危）；<br>3. 任务收口前插件会排空队列并按上方开关关闭 sqlmapapi 进程；<br>4. 配置文件：<code>CtlConfig/plugins/plugin-sqlmap/plugin.config.json</code>（保存后自动下发节点）；<br>5. 运行日志：节点 <code>scan-poc/plugin/plugin-sqlmap/data/toollogs/sqlmap.log</code>。'
    },
    en: {
      title: 'SqlmapApi detection',
      subtitle: 'Launches the bundled sqlmapapi on task start and tests every captured packet for SQL injection',
      on: 'OK', idle: 'Idle', stale: 'Offline', starting: 'Starting', error: 'Error', stopped: 'Stopped', unknown: 'No report',
      cfgTitle: 'Detection settings', cfgDesc: 'Saved to the controller and pushed to all scan nodes',
      enabled: 'Enable sqlmap injection detection', enabledOn: 'Enabled', enabledOff: 'Disabled',
      stateOn: 'Enabled', stateOff: 'Disabled',
      host: 'Listen address', hostHint: 'Bind address of the sqlmapapi service (keep default)',
      port: 'Listen port', portHint: '0 = pick a random free port per task',
      level: 'Level (1-5)', risk: 'Risk (1-3)',
      technique: 'Technique', techAll: 'All (BEUSTQ)',
      threads: 'Threads per task', taskTimeout: 'Per-task timeout (s)',
      maxConcurrent: 'Max concurrent tasks', maxConcurrentHint: 'Execution slots; the rest go to a pending queue (nothing is dropped) and are submitted as slots free up; the queue grows automatically',
      adminToken: 'AdminToken', adminTokenHint: 'Only for an externally pre-started sqlmapapi; auto-parsed otherwise',
      closeOnTaskEnd: 'Close sqlmapapi on task end',
      evidenceReplay: 'Replay evidence packets (request/response)',
      evidenceReplayHint: 'On a confirmed injection, replay the original request and the POC built from the hit payload once each (through the task sec-test proxy), storing the real response text and timings in the scan-result request/response packets as proof. Turn off to build packets without replaying (no extra traffic, but no response evidence).',
      save: 'Save', saved: 'Config saved and pushed to scan nodes ✓', refresh: 'Reload', loadFail: 'Failed to load config: ',
      sdkNotReady: 'Handshake with the GUI host failed: the host may not have registered this plugin page (or the iframe mapping is broken). Restart the GUI and reopen this plugin page; if it still fails, reinstall the plugin from the store.',
      statusTitle: 'Runtime status', statusDesc: 'Nodes report every 5 seconds; click Refresh to pull immediately; when idle the last persisted snapshot (including cumulative counters) is shown',
      stRunning: 'Running', stPending: 'Pending', stSubmitted: 'Submitted', stDone: 'Done', stFindings: 'Findings',
      procTitle: 'sqlmapapi process', procRunning: 'OK', procStarting: 'Starting', procStopped: 'Stopped', procError: 'Error', procUnknown: 'No report', procDisabled: 'Disabled',
      thNode: 'Node', thPort: 'Port', thProc: 'Process', thRunning: 'Running', thPending: 'Pending', thDone: 'Done', thFindings: 'Findings', thUpdated: 'Updated',
      thStatus: 'Status', thUrl: 'URL', thTask: 'Task', thElapsed: 'Elapsed', thTime: 'Time', thActions: 'Actions',
      stStatusRunning: 'Running', stStatusSucceeded: 'Succeeded', stStatusFailed: 'Failed',
      recentTitle: 'Recent tasks', runningTitle: 'Detecting now (URL / task)', runEmpty: 'No URL being detected (no task running or nothing submitted yet)', recentEmpty: 'No recent tasks (no packet has finished detection yet)', cfgNotLoaded: 'Config not loaded yet: click Refresh above or reopen this page; saving is blocked until it loads (otherwise defaults would be written back)', noStatus: 'No node reports yet (disabled or task not running)',
      stalePrefix: 'Last report: ', staleSuffix: ' · offline',
      // ── Operations (2026-10-22) ──
      refreshBtn: 'Refresh', refreshing: 'Refreshing…', stopBtn: 'Stop', restartBtn: 'Restart', allNodes: 'All online nodes',
      confirmTitleStop: 'Stop sqlmapapi?', confirmTitleRestart: 'Restart sqlmapapi?',
      confirmBodyStop: '{running} packet(s) are being detected and {pending} are pending. Stopping will interrupt in-flight detections and their results cannot be recovered (the pending queue is kept and can be submitted after a restart). Stop now?',
      confirmBodyRestart: 'Restarting stops the current sqlmapapi process and launches it again. {running} in-flight detection(s) will be interrupted and their results cannot be recovered (the pending queue is kept and submitted once the new instance is ready). Restart now?',
      confirmBodyNode: 'Node {node} has {running} packet(s) being detected and {pending} pending. Stop/Restart will interrupt in-flight detections on this node (their results cannot be recovered; the pending queue is kept). Continue?',
      confirmCancel: 'Cancel', confirmOkStop: 'Stop', confirmOkRestart: 'Restart',
      ctlSending: 'Dispatching command…', ctlDispatched: 'Command sent to {n} scan node(s), waiting for results…',
      ctlProgress: 'Completed {done}/{total} node(s) ({fail} failed)…',
      ctlAllOk: '{n} node(s) completed ✓', ctlNodeOk: 'Node {node} completed ✓', ctlNodeFail: 'Node {node} failed: {msg}',
      ctlTimeout: 'Timed out waiting for node results (node offline or plugin not loaded)', ctlPartialTimeout: 'Timed out waiting for some nodes ({done}/{total} completed)',
      ctlFailed: 'Failed to dispatch command: ', ctlNoResult: 'The plugin returned no result',
      ctlSdkOld: 'The host SDK is too old (tss.plugin.command requires 1.10.0). Restart the GUI and try again.',
      howTitle: 'How it works & file locations',
      howBodyHtml: '1. On task start the node launches the <b>bundled sqlmapapi</b> (python from Settings → Advanced → External tool env);<br>2. Every captured packet is forwarded to sqlmap; confirmed injections appear in the vulnerability list (high);<br>3. Before a task finishes the plugin drains the queue and closes the process per the switch above;<br>4. Config file: <code>CtlConfig/plugins/plugin-sqlmap/plugin.config.json</code> (pushed to nodes on save);<br>5. Runtime log: node <code>scan-poc/plugin/plugin-sqlmap/data/toollogs/sqlmap.log</code>.'
    }
  };

  var KEYS = ['Enabled', 'Host', 'Port', 'Level', 'Risk', 'Technique', 'Threads',
    'TaskTimeout', 'MaxConcurrent', 'AdminToken', 'CloseOnTaskEnd', 'EvidenceReplay'];

  var App = {
    data: function () {
      return {
        i18n: I18N[lang] || I18N.cn,
        lang: lang,
        saving: false,
        refreshing: false,
        cfgLoaded: false,   // 配置是否成功读取（未成功则禁止保存：否则会用默认值覆盖真实配置）
        retry: 0,           // 读取失败自动重试次数
        msg: '',
        msgErr: false,
        loadError: false,
        // 插件本身是否启用（与运行状态分开：停用 ≠ sqlmapapi 出错）
        pluginEnabled: false,
        cfg: {
          Enabled: false, Host: '127.0.0.1', Port: 8775, Level: 1, Risk: 1,
          Technique: '', Threads: 1, TaskTimeout: 600, MaxConcurrent: 8,
          AdminToken: '', CloseOnTaskEnd: true, EvidenceReplay: true,
        },
        // procState/procError/procNode：sqlmapapi 程序状态（2026-10-21，来自节点上报的
        // procState/procError；控制器会持久化快照，重启 GUI/控制器后仍能看到最后一次状态）
        status: { nodes: [], running: 0, pending: 0, submitted: 0, done: 0, findings: 0, procState: 'unknown', procError: '', procNode: '', lastFetch: '' },
        // 在线扫描节点（tss.system.getOnlineNodes）：即使插件还没上报过运行快照，
        // 节点表也要列出它们，逐节点「重启/停止」才有对象（用户报障：按钮上根本没有节点）。
        onlineNodes: [],
        // 运维（2026-10-22）：停止/重启确认框与执行中状态
        // controlBusyKey：''=空闲；'*'=全部节点指令执行中；其它=该节点指令执行中
        confirmOpen: false,
        confirmAction: '',
        confirmNode: null,
        controlBusyKey: '',
        controlMsg: '',
        controlMsgErr: false,
        // 工具栏「目标节点」选择：'' = 全部在线节点；否则只对选中的节点操作
        controlTarget: '',
      };
    },
    computed: {
      anyRunning: function () {
        return this.status.nodes.some(function (nd) { return Number(nd.data && nd.data.running) > 0; });
      },
      hasActiveWork: function () {
        return Number(this.status.running) > 0 || Number(this.status.pending) > 0;
      },
      anyControlBusy: function () {
        return !!this.controlBusyKey;
      },
      // 工具栏按钮的目标节点对象（null = 全部在线节点）
      selectedControlNode: function () {
        var id = this.controlTarget;
        if (!id) return null;
        var rows = this.nodeRows || [];
        for (var i = 0; i < rows.length; i++) {
          if (rows[i] && rows[i].nodeUuid === id) return rows[i];
        }
        return { nodeUuid: id, data: {} };
      },
      // 顶部状态灯：错误 > 正常/运行中 > 启动中 > 已停止 > 未上报。
      // 错误优先是因为某个节点 sqlmapapi 起不来时必须让用户一眼看到，不能被其它节点掩盖。
      heroState: function () {
        if (this.loadError) return { cls: 'err', text: this.i18n.stale };
        var s = this.status.procState || 'unknown';
        if (s === 'error') return { cls: 'err', text: this.i18n.error };
        if (s === 'running') return { cls: 'on', text: this.i18n.on };
        if (s === 'starting') return { cls: 'warn', text: this.i18n.starting };
        if (s === 'stopped') return { cls: 'off', text: this.i18n.stopped };
        return { cls: '', text: this.i18n.unknown };
      },
      procStateText: function () { return this.procStateLabel(this.status.procState); },
      confirmTitle: function () {
        return this.confirmAction === 'restart' ? this.i18n.confirmTitleRestart : this.i18n.confirmTitleStop;
      },
      confirmBody: function () {
        var node = this.confirmNode;
        var running = node ? Number(node.data && node.data.running) || 0 : Number(this.status.running) || 0;
        var pending = node ? Number(node.data && node.data.pending) || 0 : Number(this.status.pending) || 0;
        var tpl = node
          ? this.i18n.confirmBodyNode
          : (this.confirmAction === 'restart' ? this.i18n.confirmBodyRestart : this.i18n.confirmBodyStop);
        return tpl.replace('{node}', (node && node.nodeUuid) || '')
                  .replace('{running}', running)
                  .replace('{pending}', pending);
      },
      confirmOkText: function () {
        return this.confirmAction === 'restart' ? this.i18n.confirmOkRestart : this.i18n.confirmOkStop;
      },
      // runningItems 正在检测清单（跨节点汇总，带**归属任务**与节点）：
      // 用户要求面板能看到"最后能看到哪些 url 是正在检测中的、归属哪个任务"。
      runningItems: function () {
        var list = [];
        this.status.nodes.forEach(function (nd) {
          var d = nd.data || {};
          var items = d.runningList || [];
          if (!items.length && d.running > 0) {
            // 兼容：老快照只有 runningUrls（无任务归属）时也展示出来
            items = (d.runningUrls || []).map(function (u) { return { url: u, task: d.taskIde, taskName: d.taskName }; });
          }
          items.forEach(function (r) {
            list.push({ url: r.url, method: r.method || '', task: r.task || d.taskIde || '', taskName: r.taskName || d.taskName || '',
                        node: nd.nodeUuid, elapsedMs: r.elapsedMs || 0 });
          });
        });
        return list.slice(0, 30);
      },
      // 节点表数据源：在线节点 ∪ 已上报运行快照的节点。
      // 刚打开页面/任务还没跑时 status.nodes 为空，但节点在线；不能因此让整张表消失。
      nodeRows: function () {
        var byId = {};
        var rows = [];
        this.status.nodes.forEach(function (nd) {
          if (!nd || !nd.nodeUuid) return;
          byId[nd.nodeUuid] = true;
          rows.push(nd);
        });
        this.onlineNodes.forEach(function (n) {
          if (!n || !n.uuid || byId[n.uuid]) return;
          byId[n.uuid] = true;
          rows.push({
            nodeUuid: n.uuid,
            nodeName: n.name || '',
            nodeIp: n.ip || '',
            updatedAt: '',
            stale: false,
            onlineOnly: true, // 在线但还没有插件运行快照
            data: {},
          });
        });
        rows.sort(function (a, b) { return String(a.nodeUuid).localeCompare(String(b.nodeUuid)); });
        return rows;
      },
      recentTasks: function () {
        var list = [];
        this.status.nodes.forEach(function (nd) {
          ((nd.data && nd.data.recent) || []).forEach(function (r) { list.push(r); });
        });
        // 最近的在前（2026-10-22：表格新增时间列，按时间倒序才符合"最近任务"语义）
        list.sort(function (a, b) { return (Number(b.at) || 0) - (Number(a.at) || 0); });
        return list.slice(0, 12);
      },
    },
    methods: {
      // ── 配置回读 ──
      load: function () {
        var self = this;
        return tss.tcpRequest.request('GetPluginConfig', { uuid: uuid }, 10000).then(function (r) {
          var d = (r && (r.Data || r)) || {};
          if (d.success === false) {
            self.cfgLoaded = false;
            self.loadError = true;
            self.fail(d.error || '');
            if (self.retry < 3) { self.retry++; setTimeout(function () { self.load(); }, 2000 * self.retry); }
            return;
          }
          var cfg = d.config || {};
          KEYS.forEach(function (k) {
            if (cfg[k] === undefined || cfg[k] === null || cfg[k] === '') return;
            if (k === 'Enabled' || k === 'CloseOnTaskEnd' || k === 'EvidenceReplay') {
              self.cfg[k] = cfg[k] === true || cfg[k] === 'true';
            } else if (['Port', 'Level', 'Risk', 'Threads', 'TaskTimeout', 'MaxConcurrent'].indexOf(k) >= 0) {
              self.cfg[k] = Number(cfg[k]);
            } else {
              self.cfg[k] = String(cfg[k]);
            }
          });
          // 读成功才允许保存（防止"没读到 → 表单是默认值 → 一保存把默认值写回真实配置"）
          self.cfgLoaded = true;
          self.loadError = false;
          self.retry = 0;
        }).catch(function (e) {
          self.cfgLoaded = false;
          self.loadError = true;
          if (e && e.code === 'NOT_READY') {
            // 握手都没完成：重试没有意义，直接把原因告诉用户（避免只显示“读取配置失败”）
            self.msg = self.i18n.sdkNotReady;
            self.msgErr = true;
            return;
          }
          self.fail(e && e.message || e);
          // 自动重试：打开页面那一刻控制器可能正忙/尚未连上，只试一次就会让表单停在默认值上
          if (self.retry < 3) {
            self.retry++;
            setTimeout(function () { self.load(); }, 2000 * self.retry);
          }
        });
      },
      // ── 保存（SavePluginConfig → 控制器落盘 → AddPluginConfig 下发节点）──
      save: function () {
        var self = this;
        self.saving = true;
        var rows = KEYS.map(function (k) {
          return { label: k, key: k, value: String(self.cfg[k] == null ? '' : self.cfg[k]) };
        });
        var payload = JSON.stringify({ CommandA: 'SavePluginConfig', Data: { uuid: uuid, rows: rows } });
        tss.tcp.send('MainGui', 'SavePluginConfig', '', '', payload).then(function () {
          // 回包通道（SavePluginConfigResult）与请求名不同，无法 tcp.request 等待——
          // 1.5s 后回读配置确认落盘（保存是同步写文件，此时必为新值）
          setTimeout(function () {
            self.saving = false;
            self.load().then(function () {
              self.msg = self.i18n.saved; self.msgErr = false;
              setTimeout(function () { self.msg = ''; }, 4000);
            });
          }, 1500);
        }).catch(function (e) {
          self.saving = false;
          self.fail(e && e.message || e);
        });
      },
      // ── 运行状态轮询（通用 GetPluginStatusReport 接口）──
      // force=true：用户手动点「刷新」时即使页面在后台也立即拉一次。
      pollStatus: function (force) {
        var self = this;
        if (document.hidden && !force) return Promise.resolve();
        return tss.tcpRequest.request('GetPluginStatusReport', { pluginId: uuid }, 8000).then(function (r) {
          var d = (r && (r.Data || r)) || {};
          var nodes = (d.nodes || []).map(function (nd) {
            var data = {};
            try { data = typeof nd.data === 'string' ? JSON.parse(nd.data) : (nd.data || {}); } catch (e) { /* 原样 */ }
            var ts = Date.parse(nd.updatedAt) || 0;
            var stale = ts > 0 && (Date.now() - ts) > 5 * 60 * 1000;
            return { nodeUuid: nd.nodeUuid, updatedAt: nd.updatedAt, data: data, stale: stale };
          });
          self.status.nodes = nodes;
          self.status.running = nodes.reduce(function (a, nd) { return a + (Number(nd.data.running) || 0); }, 0);
          self.status.pending = nodes.reduce(function (a, nd) { return a + (Number(nd.data.pending) || 0); }, 0);
          self.status.submitted = nodes.reduce(function (a, nd) { return a + (Number(nd.data.submitted) || 0); }, 0);
          self.status.done = nodes.reduce(function (a, nd) { return a + (Number(nd.data.done) || 0); }, 0);
          self.status.findings = nodes.reduce(function (a, nd) { return a + (Number(nd.data.findings) || 0); }, 0);
          // 程序状态聚合（2026-10-21）：错误优先；其次运行中/启动中/已停止。
          // 某个节点起不来时必须显式报错，不能被其它正常节点掩盖。
          var pick = function (state) {
            return nodes.find(function (nd) { return (nd.data && nd.data.procState) === state; });
          };
          var errNode = pick('error');
          var runNode = pick('running') || nodes.find(function (nd) { return Number(nd.data && nd.data.running) > 0; });
          var startNode = pick('starting');
          var stopNode = pick('stopped');
          if (errNode) {
            self.status.procState = 'error';
            self.status.procError = errNode.data.procError || errNode.data.failReason || '';
            self.status.procNode = errNode.nodeUuid;
          } else if (runNode) {
            self.status.procState = 'running';
            self.status.procError = '';
            self.status.procNode = runNode.nodeUuid;
          } else if (startNode) {
            self.status.procState = 'starting';
            self.status.procError = '';
            self.status.procNode = startNode.nodeUuid;
          } else if (stopNode) {
            self.status.procState = 'stopped';
            self.status.procError = '';
            self.status.procNode = stopNode.nodeUuid;
          } else {
            self.status.procState = 'unknown';
            self.status.procError = '';
            self.status.procNode = '';
          }
          self.status.lastFetch = new Date().toLocaleTimeString();
        }).catch(function () { /* 超时静默：下轮再试 */ });
      },
      // 在线节点清单（公开 SDK tss.system.getOnlineNodes）：逐节点操作的目标来源。
      // 失败静默：运行快照仍可显示；不能因为清单接口失败把页面卡住。
      loadOnlineNodes: function () {
        var self = this;
        if (!window.tss || !tss.system || typeof tss.system.getOnlineNodes !== 'function') {
          return Promise.resolve();
        }
        return tss.system.getOnlineNodes().then(function (r) {
          var list = (r && r.scanNodes) || [];
          self.onlineNodes = list.filter(function (n) { return n && n.uuid; }).map(function (n) {
            return { uuid: n.uuid, name: n.name || '', hostname: n.hostname || '', ip: n.ip || '' };
          });
        }).catch(function () { /* 静默：状态快照与后续刷新仍可用 */ });
      },
      // ── 手动刷新：配置 + 运行状态一起拉（用户反馈页面没有刷新入口）──
      refreshAll: function () {
        var self = this;
        if (this.refreshing) return;
        this.refreshing = true;
        // Promise.resolve().then(...) 包一层：即使 load/pollStatus 同步抛异常，
        // 也会走 catch 复位 refreshing，绝不把按钮永久卡在“刷新中”。
        Promise.all([
          Promise.resolve().then(function () { return self.load(); }),
          Promise.resolve().then(function () { return self.pollStatus(true); }),
          Promise.resolve().then(function () { return self.loadOnlineNodes(); }),
        ]).then(function () {
          self.refreshing = false;
        }).catch(function (e) {
          self.refreshing = false;
          if (!self.msg) {
            self.msg = (e && e.code === 'NOT_READY') ? self.i18n.sdkNotReady : (self.i18n.ctlFailed + (e && e.message || e));
            self.msgErr = true;
          }
        });
      },
      // 插件启用状态（与程序运行状态分开）：数据源与插件商店卡片同一份事实。
      watchPluginState: function () {
        var self = this;
        try {
          if (!window.tss || !tss.system) return;
          if (tss.system.getPluginState) {
            tss.system.getPluginState().then(function (s) {
              self.pluginEnabled = !!(s && (s.enabled !== undefined ? s.enabled : s.Enabled));
            }).catch(function () {});
          }
          if (tss.system.onPluginStateChange) {
            tss.system.onPluginStateChange(function (s) {
              self.pluginEnabled = !!(s && (s.enabled !== undefined ? s.enabled : s.Enabled));
            });
          }
        } catch (e) { /* 宿主不支持时保持默认 */ }
      },
      procStateLabel: function (state) {
        switch (state) {
          case 'running': return this.i18n.procRunning;
          case 'starting': return this.i18n.procStarting;
          case 'stopped': return this.i18n.procStopped;
          case 'error': return this.i18n.procError;
          case 'disabled': return this.i18n.procDisabled;
          default: return this.i18n.procUnknown;
        }
      },
      procNodeText: function (nd) {
        return this.procStateLabel(nd && nd.data && nd.data.procState);
      },
      procChipClass: function (nd) {
        var s = (nd && nd.data && nd.data.procState) || 'unknown';
        return 'is-' + s;
      },
      // 最近任务状态文案/徽章（succeeded / failed / running）
      statusLabel: function (s) {
        switch (String(s || '').toLowerCase()) {
          case 'running': return this.i18n.stStatusRunning;
          case 'succeeded': return this.i18n.stStatusSucceeded;
          case 'failed': return this.i18n.stStatusFailed;
          default: return s || '-';
        }
      },
      statusChipClass: function (s) {
        return 'is-' + String(s || 'unknown').toLowerCase();
      },
      fmtTime: function (at) {
        var n = Number(at) || 0;
        if (n <= 0) return '-';
        try { return new Date(n * 1000).toLocaleString(); } catch (e) { return '-'; }
      },
      fmtElapsed: function (ms) {
        var n = Number(ms) || 0;
        if (n <= 0) return '-';
        var s = n / 1000;
        if (s < 60) return s.toFixed(1) + 's';
        var m = Math.floor(s / 60);
        var r = Math.floor(s % 60);
        return m + 'm' + (r < 10 ? '0' : '') + r + 's';
      },
      // ── 停止 / 重启（2026-10-22）──
      // node 为空 = 全部在线节点；传入节点 = 只操作该节点（逐节点按钮）。
      // 有检测中/待提交时先弹确认框；无活动工作时直接执行。
      askControl: function (command, node) {
        if (this.anyControlBusy) return;
        this.confirmAction = command;
        this.confirmNode = node || null;
        // 逐节点按钮点击时同步工具栏的目标节点，避免"看着全部、实际只操作一个"的歧义
        this.controlTarget = node ? node.nodeUuid : '';
        var running = node ? Number(node.data && node.data.running) || 0 : Number(this.status.running) || 0;
        var pending = node ? Number(node.data && node.data.pending) || 0 : Number(this.status.pending) || 0;
        if (running > 0 || pending > 0) {
          this.confirmOpen = true;
          return;
        }
        this.doControl(command, node);
      },
      closeConfirm: function () {
        this.confirmOpen = false;
        this.confirmNode = null;
      },
      nodeBusy: function (nd) {
        return this.controlBusyKey === '*' || (!!nd && this.controlBusyKey === nd.nodeUuid);
      },
      // 通过公开 SDK tss.plugin.command 下发插件自定义指令；SDK 负责按 requestId 聚合各节点结果。
      doControl: function (command, node) {
        var self = this;
        this.confirmOpen = false;
        if (this.anyControlBusy) return;
        if (!window.tss || !tss.plugin || typeof tss.plugin.command !== 'function') {
          this.controlMsg = this.i18n.ctlSdkOld;
          this.controlMsgErr = true;
          return;
        }
        this.controlBusyKey = node ? node.nodeUuid : '*';
        this.controlMsg = this.i18n.ctlSending;
        this.controlMsgErr = false;
        tss.plugin.command({
          pluginId: uuid,
          command: command,
          nodeUuid: node ? node.nodeUuid : '',
          payload: {},
          timeoutMs: 20000,
          onProgress: function (r, info) {
            self.controlMsg = self.i18n.ctlProgress
              .replace('{done}', info.received)
              .replace('{total}', info.expected || info.received)
              .replace('{fail}', info.failCount);
            self.controlMsgErr = info.failCount > 0;
          },
        }).then(function (res) {
          self.controlBusyKey = '';
          if (res.ok) {
            self.controlMsg = node
              ? self.i18n.ctlNodeOk.replace('{node}', node.nodeUuid)
              : self.i18n.ctlAllOk.replace('{n}', res.okCount);
            self.controlMsgErr = false;
          } else if (res.timedOut) {
            self.controlMsg = res.results.length > 0
              ? self.i18n.ctlPartialTimeout.replace('{done}', res.results.length).replace('{total}', res.dispatched)
              : self.i18n.ctlTimeout;
            self.controlMsgErr = true;
          } else {
            var fail = null;
            (res.results || []).forEach(function (r) {
              if (!fail && (!r || r.success !== true)) fail = r;
            });
            if (fail) {
              self.controlMsg = self.i18n.ctlNodeFail
                .replace('{node}', fail.nodeUuid || '-')
                .replace('{msg}', fail.message || self.i18n.ctlNoResult);
            } else {
              self.controlMsg = self.i18n.ctlFailed + ((res.errors && res.errors[0]) || self.i18n.ctlNoResult);
            }
            self.controlMsgErr = true;
          }
          setTimeout(function () { self.pollStatus(true); }, 400);
        }).catch(function (e) {
          self.controlBusyKey = '';
          self.controlMsg = self.i18n.ctlFailed + (e && e.message || e);
          self.controlMsgErr = true;
        });
        this.confirmNode = null;
      },
      fail: function (text) {
        this.msg = this.i18n.loadFail + text;
        this.msgErr = true;
        this.loadError = true;
        var self = this;
        setTimeout(function () { self.msg = ''; }, 6000);
      },
    },
    mounted: function () {
      var self = this;
      this.watchPluginState();
      this.load();
      this.loadOnlineNodes();
      this.pollStatus();
      setInterval(function () { self.pollStatus(); }, 5000);
      // 节点上下线不频繁：15 秒刷新一次清单即可（在线节点的逐节点按钮据此出现/消失）
      setInterval(function () { self.loadOnlineNodes(); }, 15000);
    },
  };

  Vue.createApp(App).mount('#app');
})();
