// 综合外部调用工具插件 —— GUI 页逻辑（第三方插件写法，只用平台公开插件接口）
//
// 2026-09-27 多 tab 重新设计：工具列表 / 工具详情 / 运行状况 / 目录与部署 / 占位符 / 全局设置。
//
// 接口使用：
//   tss.mounts.register                                  左侧树「动态插件」分区入口；
//   tss.tcpRequest.request('GetPluginConfig', {uuid})      回读控制器上的插件配置；
//   tss.tcp.send('SavePluginConfig', …)                   保存到控制器并自动下发扫描节点；
//   tss.tcpRequest.request('GetPluginStatusReport', {pluginId})  各扫描节点各工具运行状况。
//
// 配置键与扫描侧 wasm（wasmsrc/main.go 的 app_config）严格一致（字段名是跨语言契约，
// 由 tests/pluginExttoolsSchema.test.ts 做机器核对）：
//   Enabled    总开关（扁平键）
//   ConfigJson 其余配置整包 JSON（Processes / FinishWait / ProxyReadyWait）；
//              工具级：Name/Command/Count/Python/KeepAlive/Enabled/RunMode/WorkDir/
//              TimeoutSec/EnvLines/ReplayProxy/ResultRank/VulnName/Results[]；
//              结果级：Path/RenderMode/Rank/VulnName/VulnNameEn（英文界面上报名）。

(function () {
  var uuid = (window.tss && tss.meta && tss.meta.pluginId) || '';

  // ---- 多语言（宿主经 tss-plugin://…?lang=<code> 注入界面语言）----
  var LANGS = {
    cn: {
      title: '综合外部调用工具',
      mountTitle: '外部工具',
      tabTools: '工具列表', tabEdit: '工具详情', tabStatus: '运行状况',
      tabDeploy: '目录与部署', tabPh: '占位符', tabGlobal: '全局设置',
      enabled: ['已启用', '已停用'],
      save: '保存配置',
      saved: '配置已保存并下发扫描节点 ✓',
      loadFail: '读取配置失败：',
      saveFail: '保存失败：',
      refresh: '刷新',
      rank: { '4': '严重', '3': '高危', '2': '中危', '1': '低危' },
      defaultRank: '默认',
      defaultName: '外部工具结果',
      remove: '删除',
      edit: '编辑', copy: '复制', up: '上移', down: '下移',
      enabledShort: '启用',
      on: '已启用', off: '已停用', na: '—',

      // ① 工具列表
      toolsTitle: '工具列表',
      toolsSub: '每个工具一条命令模板：任务启动时按「进程数」拉起进程，可逐个启用/禁用、排序、复制。点击一行进入「工具详情」编辑。',
      toolsHint: '有「流量重放代理」的工具会在任务启动时<b>优先启动</b>（先监听后重放）。这个列表的顺序就是启动顺序。',
      addProc: '＋ 添加工具',
      noTools: '还没有工具。点「＋ 添加工具」开始：先看「目录与部署」把工具本体放到 tools/ 下，再填命令模板。',
      chipCount: '进程', chipProxy: '重放代理', chipNoProxy: '不重放', chipRank: '等级', chipName: '上报名',

      // ② 工具详情
      editTitle: '工具详情',
      editEmpty: '请先在「工具列表」里选择一个工具（或添加一个）。',
      fName: '工具名称',
      fNameTip: '只用于界面与日志显示；真正决定工具目录的是命令模板里 {tools_dir}/<工具名>/… 的那一段。',
      fEnabled: '启用该工具',
      fCount: '进程数',
      fCountTip: '同一工具并行拉起几个进程。需要随机端口时每个实例会分到各自不同的空闲端口。',
      fRunMode: '运行模式',
      runExit: '跑完自退（nuclei/dirsearch 等）',
      runResident: '常驻不退出（xray 监听等）',
      fKeepAlive: '任务结束保留进程（KeepAlive）',
      fKeepAliveTip: '勾选后任务收口时不关闭该进程（适合监听型工具跨任务复用）。',
      fPython: 'python 脚本（自动前置 python）',
      fCommand: '命令模板',
      fCommandTip: '首个 token 必须指向 {tools_dir}/<工具名>/<可执行文件>。需要随机端口就写 {port}——任务启动时自动分配一个空闲端口，同一工具的重放代理里写同一个 {port} 就会拿到同一个端口。',
      fCommandPh: '{tools_dir}/xray/xray.exe webscan --listen 127.0.0.1:{port} --html-output {output_dir}/{task_id}-xray.html',
      fWorkDir: '工作目录（空 = {output_dir}）',
      fTimeout: '单进程超时（秒，0 = 不限）',
      fEnv: '附加环境变量（每行 KEY=VALUE，支持占位符）',
      fEnvPh: 'HTTP_PROXY={sec_proxy}\nNO_PROXY=127.0.0.1,localhost',
      fProxy: '流量重放代理（本工具）',
      fProxyTip: '只有填了这项的工具才会收到任务数据包的重放；留空=该工具不接收重放流量。例：xray 用 {port} 监听，这里填 http://127.0.0.1:{port}，端口自动跟命令里的一致。',
      fRank: '结果默认等级（本工具）',
      fVulnName: '漏洞上报名称（本工具）',
      fVulnNamePh: 'Xray 被动扫描',
      fVulnNameTip: '留空则用结果文件名。填了以后该工具的结果在漏洞列表里统一显示这个名字（便于区分是哪个工具报的）。',
      fVulnNameEn: '漏洞上报名称（英文界面）',
      fVulnNameEnTip: '英文界面下显示的名称（漏洞明细按查看者语言渲染）。留空则回退中文名；中文名也留空时用结果文件名。',
      fVulnDesc: '漏洞描述（本工具）',
      fVulnDescTip: '该工具结果在漏洞列表里展示的漏洞描述。留空则展示结果文件内容原文。',
      fVulnDescEn: '漏洞描述（英文界面）',
      fVulnDescEnTip: '英文界面展示的漏洞描述；留空回落中文描述。',
      fVulnFix: '漏洞修复建议（本工具）',
      fVulnFixTip: '该工具结果在漏洞列表里展示的修复建议。可空。',
      fVulnFixEn: '漏洞修复建议（英文界面）',
      fVulnFixEnTip: '英文界面展示的修复建议；留空回落中文。',
      resultsTitle: '结果收集（相对 {output_dir} 的相对路径，支持占位符）',
      resultPathPh: '例：{task_id}-xray.html',
      resultMode: '渲染方式',
      resultRankSel: '等级',
      resultVulnName: '漏洞名（可空）',
      resultVulnNameEn: '漏洞名 EN（可空）',
      addResult: '＋ 添加结果文件',
      noResults: '未配置相对路径时：回退收集 {output_dir} 下每个内容非空文件（按扩展名自动渲染）',
      modeAuto: '自动（按扩展名）',
      modeHtml: 'HTML', modeMd: 'Markdown', modeText: '纯文本',

      // ③ 运行状况
      statusTitle: '各扫描节点运行状况',
      statusSub: '节点侧 wasm 在任务启动/扫描/收口时上报的运行快照（内存态，节点不上报就查不到）。进程存活取自宿主真值，端口与任务归属来自该任务的启动记录。',
      statusUpdated: '最近上报',
      statusEmpty: '还没有任何节点上报运行状态：先在节点上跑一个任务（且本插件已启用），或点「刷新」。',
      thNode: '扫描节点', thTool: '工具', thTask: '任务', thState: '状态', thPid: 'PID', thPort: '端口', thProxy: '重放代理', thKey: '进程键',
      running: '运行中', stopped: '已退出', residentNoTask: '常驻（无任务记录）',
      residentShort: '常驻', keepAliveShort: '保留',
      statusTools: '本插件配置的工具',
      statusConfiguredOff: '未启用',
      statusNodes: '上报节点数',

      // ④ 目录与部署
      deployTitle: '工具放哪里：目录与部署',
      deploySub: '工具本体不经过任何上传接口，直接放进<b>控制器</b>的插件包目录，再点「安装到 GUI / 安装插件」让控制器把整包分发给各扫描节点（节点解压后落在自己的 scan-poc 下）。',
      deployCtlPath: '① 控制器（打包与分发的源）—— 请把工具放到这里',
      deployNodePath: '② 扫描节点（运行时实际路径，由控制器分发自动落盘）',
      deployTree: '目录结构示例',
      // 路径模板与目录树注释（2026-09-29 补多语言：{uuid} 由 renderDeploy 运行时替换）
      deployCtlPathTpl: '{控制器根}/CtlConfig/plugins/{uuid}/Plugin/scan/{uuid}/tools/<工具名>/',
      deployNodePathTpl: '{扫描节点根}/scan-poc/plugin/{uuid}/tools/<工具名>/',
      deployUuidPh: '<本插件 uuid>',
      deployTreeBody: 'CtlConfig/plugins/{uuid}/\n' +
        '  Plugin/scan/{uuid}/\n' +
        '    engine.json                 ← 插件清单（本插件自带，不用改）\n' +
        '    build/plugin-exttools.wasm  ← 插件逻辑（本插件自带，不用改）\n' +
        '    tools/                      ← 【工具放这里】一个工具一个子目录\n' +
        '      xray/\n' +
        '        xray.exe\n' +
        '        (可再放依赖/配置文件，整目录随包分发)\n' +
        '      nuclei/\n' +
        '        nuclei.exe',

      // ⑤ 占位符
      phTitle: '命令模板占位符（18 个）',
      phSub: '展开发生在<b>任务启动时</b>（结果路径也会在启动时固化，收集阶段不再变化）。',
      howTitle: '工作方式与并发隔离',
      howBody: '',

      // ⑥ 全局设置
      globalTitle: '全局设置',
      globalSub: '总开关在右上角；这里是与所有工具共用的两个时间参数。',
      finishWait: '任务收口等待（秒）',
      finishWaitTip: '等「跑完自退」型工具退出的上限；超时后照样收集结果并关闭进程。建议 ≥ 该工具最慢的扫描耗时。',
      proxyReadyWait: '重放代理就绪等待（秒）',
      proxyReadyWaitTip: '任务启动后、开始喂流量前，最多等多久让「监听型工具」把端口 listen 起来（按 500ms 探测 HTTP 端口）。0 = 不等。',

      ph: {
        task_id: '当前扫描任务 Ide（输出文件名务必带上，防多任务覆盖）',
        task_name: '任务名称',
        node_id: '本扫描节点 UUID',
        node_name: '本扫描节点名称',
        domain: '任务主目标域名（第一个去重域名）',
        target_url: '第一个去重 URL（含协议）',
        domains_file: '全部去重域名清单文件（每行一个，宿主自动写入）',
        urls_file: '全部去重 URL 清单文件（每行一个，宿主自动写入）',
        output_dir: '本任务结果输出目录（按任务隔离，结果收集基准目录）',
        tools_dir: '本插件工具目录（工具本体放插件包 tools/<工具名>/ 随包分发）',
        plugin_dir: '本插件根目录（沙箱基准）',
        python: 'python 可执行文件（外部工具环境优先，回退 PATH）',
        java: 'java 可执行文件（外部工具环境优先，回退 PATH）',
        proxy: '本工具的「流量重放代理」地址（留空则为空串）',
        sec_proxy: '本任务「安全测试代理设置」里配的上游代理（http/https/socks5://host:port，任务没配则为空串）',
        seq: '当前进程在该工具内的序号（1..进程数）',
        port: '本进程被分配的空闲端口（每实例一个；同工具重放代理里的 {port} 取第 1 个实例的端口）',
        timestamp: '本次任务启动时间戳（20060102-150405）'
      },
      deploySteps: [
        '<b>1. 放工具</b>：把工具解压到上面 ① 的目录下，一个工具一个子目录（目录名就是「工具名」，命令模板里用 {tools_dir}/<工具名>/… 引用）。',
        '<b>2. 确认可执行文件</b>：Windows 用 .exe / 批处理；python 脚本用 {python} 开头或勾选「python 脚本」。目录里可放多个文件（依赖、配置都行）。',
        '<b>3. 分发</b>：在「插件商店 > 我的插件」右键本插件 →「安装到 GUI」（控制器会把整包按 installTargets 广播到全部扫描节点，节点解压到自己的 scan-poc/plugin/plugin-exttools/ 下）。',
        '<b>4. 首次运行授权</b>：节点首次拉起某个工具目录时会弹出授权确认（按工具名逐目录确认），确认一次即可。',
        '<b>5. 验证</b>：在「运行状况」页看节点是否上报、进程是否在跑；结果文件请写进 {output_dir}，漏洞列表里就会出现。'
      ].join('<br>')
    },
    en: {
      title: 'External tool runner',
      mountTitle: 'External tools',
      tabTools: 'Tools', tabEdit: 'Tool detail', tabStatus: 'Runtime',
      tabDeploy: 'Files & deploy', tabPh: 'Placeholders', tabGlobal: 'Global',
      enabled: ['Enabled', 'Disabled'],
      save: 'Save config',
      saved: 'Config saved and pushed to scan nodes ✓',
      loadFail: 'Failed to load config: ',
      saveFail: 'Save failed: ',
      refresh: 'Refresh',
      rank: { '4': 'Critical', '3': 'High', '2': 'Medium', '1': 'Low' },
      defaultRank: 'Default',
      defaultName: 'External tool result',
      remove: 'Remove',
      edit: 'Edit', copy: 'Copy', up: 'Up', down: 'Down',
      enabledShort: 'Enabled',
      on: 'Enabled', off: 'Disabled', na: '—',

      toolsTitle: 'Tools',
      toolsSub: 'One command template per tool: processes are spawned per task with the configured count. Each tool can be enabled/disabled, reordered and copied. Click a row to edit it.',
      toolsHint: 'Tools with a replay proxy are started first (listen before replay). This list order is the start order.',
      addProc: '＋ Add tool',
      noTools: 'No tools yet. Click “Add tool”: first read “Files & deploy” to place the tool under tools/, then fill in the command template.',
      chipCount: 'procs', chipProxy: 'replay', chipNoProxy: 'no replay', chipRank: 'rank', chipName: 'report name',

      editTitle: 'Tool detail',
      editEmpty: 'Pick a tool in “Tools” first (or add one).',
      fName: 'Tool name',
      fNameTip: 'Used in UI and logs only; the real tool directory comes from {tools_dir}/<tool>/… in the command template.',
      fEnabled: 'Enable this tool',
      fCount: 'Process count',
      fCountTip: 'How many instances to spawn. When {port} is used, each instance gets its own free port.',
      fRunMode: 'Run mode',
      runExit: 'Exits when done (nuclei/dirsearch…)',
      runResident: 'Resident listener (xray…)',
      fKeepAlive: 'Keep process after task end',
      fKeepAliveTip: 'The process is not closed on task end (useful for listeners reused across tasks).',
      fPython: 'Python script (prepend python automatically)',
      fCommand: 'Command template',
      fCommandTip: 'The first token must point into {tools_dir}/<tool>/<binary>. Use {port} for a random free port — the same {port} in this tool’s replay proxy resolves to the same port.',
      fCommandPh: '{tools_dir}/xray/xray.exe webscan --listen 127.0.0.1:{port} --html-output {output_dir}/{task_id}-xray.html',
      fWorkDir: 'Working directory (empty = {output_dir})',
      fTimeout: 'Per-process timeout (seconds, 0 = unlimited)',
      fEnv: 'Extra environment variables (KEY=VALUE per line, placeholders allowed)',
      fEnvPh: 'HTTP_PROXY={sec_proxy}\nNO_PROXY=127.0.0.1,localhost',
      fProxy: 'Replay proxy (this tool)',
      fProxyTip: 'Only tools with a proxy receive replayed task traffic; empty = no replay for this tool. E.g. xray listening on {port}: set http://127.0.0.1:{port} so the port matches the command.',
      fRank: 'Default result rank (this tool)',
      fVulnName: 'Reported vulnerability name (this tool)',
      fVulnNamePh: 'Xray passive scan',
      fVulnNameTip: 'Empty = use the result file name. Set it to give all findings from this tool one clear name in the vulnerability list.',
      fVulnNameEn: 'Reported name (English UI)',
      fVulnNameEnTip: 'Name shown in an English UI (findings render per viewer language). Empty falls back to the Chinese name, then to the result file name.',
      fVulnDesc: 'Vulnerability description (this tool)',
      fVulnDescTip: "Description shown in the vulnerability list for this tool's findings. Empty = the raw result file content.",
      fVulnDescEn: 'Vulnerability description (English UI)',
      fVulnDescEnTip: 'Description shown in an English UI; empty falls back to the Chinese description.',
      fVulnFix: 'Fix advice (this tool)',
      fVulnFixTip: "Fix advice shown in the vulnerability list for this tool's findings. Optional.",
      fVulnFixEn: 'Fix advice (English UI)',
      fVulnFixEnTip: 'Fix advice shown in an English UI; empty falls back to the Chinese text.',
      resultsTitle: 'Result collection (relative to {output_dir}, placeholders allowed)',
      resultPathPh: 'e.g. {task_id}-xray.html',
      resultMode: 'Render',
      resultRankSel: 'Rank',
      resultVulnName: 'Vuln name (optional)',
      resultVulnNameEn: 'Vuln name EN (optional)',
      addResult: '＋ Add result file',
      noResults: 'With no relative path configured: every non-empty file under {output_dir} is collected (rendered by extension)',
      modeAuto: 'Auto (by extension)',
      modeHtml: 'HTML', modeMd: 'Markdown', modeText: 'Plain text',

      statusTitle: 'Runtime status per scan node',
      statusSub: 'Snapshots reported by the node-side wasm at task start / during scanning / at task end (in-memory on the controller). Process liveness comes from the host, port and task ownership from that task’s start record.',
      statusUpdated: 'Last report',
      statusEmpty: 'No node has reported yet. Run a task on a node (with this plugin enabled), then hit Refresh.',
      thNode: 'Scan node', thTool: 'Tool', thTask: 'Task', thState: 'State', thPid: 'PID', thPort: 'Port', thProxy: 'Replay proxy', thKey: 'Process key',
      running: 'Running', stopped: 'Exited', residentNoTask: 'Resident (no task record)',
      residentShort: 'resident', keepAliveShort: 'keep-alive',
      statusTools: 'Configured tools',
      statusConfiguredOff: 'Disabled',
      statusNodes: 'Reporting nodes',

      deployTitle: 'Where tools live: files & deployment',
      deploySub: 'Tool binaries are not uploaded through any API: drop them into the controller plugin package directory, then use “Install to GUI / Install plugin” so the controller pushes the whole package to every scan node.',
      deployCtlPath: '① Controller (packaging source) — put your tools here',
      deployNodePath: '② Scan node (runtime path, written by the controller push)',
      deployTree: 'Example layout',
      // Path templates and directory-tree annotations (2026-09-29: {uuid} is substituted by renderDeploy)
      deployCtlPathTpl: '{controller root}/CtlConfig/plugins/{uuid}/Plugin/scan/{uuid}/tools/<tool-name>/',
      deployNodePathTpl: '{scan node root}/scan-poc/plugin/{uuid}/tools/<tool-name>/',
      deployUuidPh: '<plugin uuid>',
      deployTreeBody: 'CtlConfig/plugins/{uuid}/\n' +
        '  Plugin/scan/{uuid}/\n' +
        '    engine.json                 ← plugin manifest (bundled, do not edit)\n' +
        '    build/plugin-exttools.wasm  ← plugin logic (bundled, do not edit)\n' +
        '    tools/                      ← [PUT TOOLS HERE] one subdirectory per tool\n' +
        '      xray/\n' +
        '        xray.exe\n' +
        '        (dependencies/config files may also live here; the whole directory ships with the package)\n' +
        '      nuclei/\n' +
        '        nuclei.exe',

      phTitle: 'Command template placeholders (18)',
      phSub: 'Expansion happens at task start (result paths are frozen then too).',
      howTitle: 'How it works & concurrency isolation',
      howBody: '',

      globalTitle: 'Global settings',
      globalSub: 'The master switch is top-right; these two timing parameters are shared by all tools.',
      finishWait: 'Task finish wait (seconds)',
      finishWaitTip: 'Upper bound for waiting on exiting tools; after that results are collected and processes closed anyway.',
      proxyReadyWait: 'Replay proxy ready wait (seconds)',
      proxyReadyWaitTip: 'Before feeding traffic, wait up to this long for listener tools to bind their port (HTTP probe every 500ms). 0 = no wait.',

      ph: {
        task_id: 'Current task Ide (include it in output names to avoid cross-task overwrite)',
        task_name: 'Task name',
        node_id: 'This scan node UUID',
        node_name: 'This scan node name',
        domain: 'Primary target domain (first deduped domain)',
        target_url: 'First deduped URL (with scheme)',
        domains_file: 'Deduped domain list file (written by the host)',
        urls_file: 'Deduped URL list file (written by the host)',
        output_dir: 'Per-task result output directory (isolated per task; base of result collection)',
        tools_dir: 'Plugin tools directory (ship binaries under tools/<tool>/)',
        plugin_dir: 'Plugin root (sandbox base)',
        python: 'Python executable (tool env first, fallback PATH)',
        java: 'Java executable (tool env first, fallback PATH)',
        proxy: 'This tool’s replay proxy (empty string when unset)',
        sec_proxy: 'Upstream proxy from this task’s “Security test proxy” setting (empty when unset)',
        seq: 'Process index within the tool (1..count)',
        port: 'Free port allocated to this process (one per instance; {port} in the tool proxy resolves to instance #1)',
        timestamp: 'Task start timestamp (20060102-150405)'
      },
      deploySteps: [
        '<b>1. Drop the tool</b> into the directory shown above; one sub-directory per tool (its name is the “tool name” used as {tools_dir}/<tool>/…).',
        '<b>2. Entry file</b>: .exe / script; for python use the {python} prefix or tick “Python script”. Extra files (deps, configs) are fine.',
        '<b>3. Distribute</b>: in “Plugin store &gt; My plugins” right-click this plugin → “Install to GUI”; the controller pushes the whole package to all scan nodes (extracted under their own scan-poc/plugin/plugin-exttools/).',
        '<b>4. First-run authorization</b>: the node asks for confirmation per tool directory on first launch — confirm once.',
        '<b>5. Verify</b>: watch the Runtime tab; write result files into {output_dir} so they show up as findings.'
      ].join('<br>')
    }
  };
  var lang = 'cn';
  try {
    var m = (globalThis.location.search || '').match(/[?&]lang=(cn|en)/);
    if (m) lang = m[1];
  } catch (e) { /* 保持默认 */ }
  var T = LANGS[lang] || LANGS.cn;

  var PH_KEYS = ['task_id', 'task_name', 'node_id', 'node_name', 'domain', 'target_url',
    'domains_file', 'urls_file', 'output_dir', 'tools_dir', 'plugin_dir',
    'python', 'java', 'sec_proxy', 'proxy', 'seq', 'port', 'timestamp'];

  // howBody 含大量占位符与示例，单独在这里拼（中英各一份）
  LANGS.cn.howBody =
    '① <b>任务启动</b>：宿主写好目标清单（{domains_file}/{urls_file}），本插件按列表顺序拉起工具（<b>有重放代理的工具优先</b>），' +
    '命令模板做占位符展开——{port} 会为每个进程实例分配一个空闲端口。<br>' +
    '② <b>先监听后重放</b>：有重放代理的工具会在喂流量前做就绪探测（最多「重放代理就绪等待」秒），避免第一波包因工具还没 listen 而丢失。<br>' +
    '③ <b>扫描中</b>：数据包只发给<b>本任务里配了重放代理的工具</b>（一个任务可以同时跑多个外部工具，不需要重放的不会被打扰）；' +
    '每个包按各自代理分别重发（后台异步，不阻塞扫描）。<br>' +
    '④ <b>任务收口</b>：先等「跑完自退」型工具退出（或「收口等待」超时），再关闭未保留进程（常驻型一并关闭，KeepAlive 除外），然后收集结果上报。<br>' +
    '⑤ <b>并发任务隔离</b>：{output_dir} 是<b>按任务</b>的目录、{port} 是<b>每个实例独立</b>的空闲端口、状态文件也按任务分开存 —— ' +
    '同一个扫描节点同时跑两个任务时，两个工具各自绑自己的端口、各自写自己的目录，不会互相覆盖或串结果。' +
    '结果文件名请带上 {task_id}（或干脆放进 {output_dir}），漏洞列表里再用「漏洞上报名称」区分工具。';
  LANGS.en.howBody =
    '1) <b>Task start</b>: the host writes target lists ({domains_file}/{urls_file}); this plugin spawns tools in list order (proxy tools first) with placeholders expanded — {port} allocates one free port per process instance.<br>' +
    '2) <b>Listen before replay</b>: tools with a replay proxy get a readiness probe (up to “proxy ready wait” seconds) so the first packets are not lost.<br>' +
    '3) <b>While scanning</b>: packets are replayed only to tools that configured a replay proxy in this task; each proxy gets its own background send.<br>' +
    '4) <b>Task end</b>: exiting tools are awaited (or finish-wait timeout), non-KeepAlive processes are closed, then result files are collected and reported.<br>' +
    '5) <b>Concurrency isolation</b>: {output_dir} is per task, {port} is per instance and state files are per task — two tasks on one node never overwrite each other’s ports, outputs or findings.';

  // ---- 挂载入口 + 运行期切语言 ----
  tss.mounts.register({ mountPoint: 'dynamic_plugins', title: T.mountTitle, open: 'plugin:' + uuid });
  try {
    window.addEventListener('message', function (ev) {
      var d = ev.data || {};
      if (d.type === 'tss:lang-change' && LANGS[d.lang]) {
        var keepTab = curTab;
        T = LANGS[d.lang];
        renderAll();
        switchTab(keepTab);
        // 语言切换后带新语言标题重注册挂载入口（2026-09-27）：宿主侧键=pluginId|mountPoint
        // 不含 title，同名键原地覆盖；不重注册的话左侧「动态插件」的入口名会停在首次注册的语言
        tss.mounts.register({ mountPoint: 'dynamic_plugins', title: T.mountTitle, open: 'plugin:' + uuid });
      }
    });
  } catch (e) { /* 忽略 */ }

  // ---- 配置模型 ----
  var state = {
    Enabled: false,
    FinishWait: 600,
    ProxyReadyWait: 10,
    Processes: []
  };
  var curTab = 'tools';
  var curTool = -1;          // 当前编辑的工具下标
  var statusTimer = null;

  function newTool() {
    return {
      Enabled: true, Name: '', Command: '', Count: 1, Python: false,
      KeepAlive: false, RunMode: 'exit', WorkDir: '', TimeoutSec: 0, EnvLines: '',
      ReplayProxy: '', ResultRank: '3', VulnName: '', VulnNameEn: '', Results: []
    };
  }
  function newResult() { return { Path: '', RenderMode: 'auto', Rank: '', VulnName: '', VulnNameEn: '' }; }

  function esc(s) {
    return String(s == null ? '' : s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  }
  function $(id) { return document.getElementById(id); }
  function rankLabel(rk) { return rk + ' · ' + (T.rank[rk] || ''); }
  function rankOptions(sel, withDefault) {
    var html = '';
    if (withDefault) html += '<option value="">' + esc(T.resultRankSel) + ': ' + esc(T.defaultRank) + '</option>';
    ['4', '3', '2', '1'].forEach(function (rk) {
      html += '<option value="' + rk + '"' + (sel === rk ? ' selected' : '') + '>' + rankLabel(rk) + '</option>';
    });
    return html;
  }
  function modeOptions(sel) {
    return [
      ['auto', T.modeAuto], ['html', T.modeHtml], ['md', T.modeMd], ['text', T.modeText]
    ].map(function (p) {
      return '<option value="' + p[0] + '"' + (sel === p[0] ? ' selected' : '') + '>' + esc(p[1]) + '</option>';
    }).join('');
  }

  function applyStaticTexts() {
    document.querySelectorAll('[data-i18n]').forEach(function (el) {
      var key = el.getAttribute('data-i18n');
      if (T[key] != null) el.innerHTML = T[key];
    });
    // 页面标题（index.html 里是中文静态值）按当前语言覆盖（2026-09-29）
    if (T.title) document.title = T.title;
    $('EnabledState').textContent = $('Enabled').checked ? T.on : T.off;
  }

  // ---- 页签 ----
  function switchTab(name) {
    curTab = name || 'tools';
    document.querySelectorAll('#Tabs .et-tab').forEach(function (b) {
      b.classList.toggle('on', b.getAttribute('data-tab') === curTab);
    });
    ['tools', 'edit', 'status', 'deploy', 'ph', 'global'].forEach(function (k) {
      var p = $('page-' + k);
      if (p) p.classList.toggle('on', k === curTab);
    });
    if (curTab === 'status') { refreshStatus(); startStatusPolling(); } else { stopStatusPolling(); }
  }

  // ============================================================
  // ① 工具列表
  // ============================================================
  function renderToolList() {
    var box = $('ToolList');
    if (!state.Processes.length) {
      box.innerHTML = '<div class="et-empty">' + esc(T.noTools) + '</div>';
      return;
    }
    box.innerHTML = state.Processes.map(function (p, i) {
      var chips = '<span class="et-chip">' + esc(T.chipCount) + ' ' + (Number(p.Count) || 1) + '</span>' +
        (p.ReplayProxy
          ? '<span class="et-chip on">' + esc(T.chipProxy) + '</span>'
          : '<span class="et-chip grey">' + esc(T.chipNoProxy) + '</span>') +
        '<span class="et-chip">' + esc(T.chipRank) + ' ' + esc(p.ResultRank || '3') + '</span>' +
        (p.VulnName || p.VulnNameEn
          ? '<span class="et-chip warn">' + esc(T.chipName) + ' ' + esc(p.VulnName || p.VulnNameEn) +
            (p.VulnNameEn && p.VulnNameEn !== p.VulnName ? ' / ' + esc(p.VulnNameEn) : '') + '</span>'
          : '');
      return '<div class="et-row' + (p.Enabled ? '' : ' off') + (i === curTool ? ' cur' : '') + '" data-i="' + i + '">' +
        '<span class="et-row-no">' + (i + 1) + '</span>' +
        '<div class="et-row-main" data-act="edit">' +
          '<div class="et-row-name">' + esc(p.Name || (T.fName + ' #' + (i + 1))) + '</div>' +
          '<div class="et-row-cmd">' + esc(p.Command || '—') + '</div>' +
        '</div>' +
        chips +
        '<label class="et-check"><input type="checkbox" data-act="enabled"' + (p.Enabled ? ' checked' : '') + '><span>' + esc(T.enabledShort) + '</span></label>' +
        '<button class="et-btn ghost small" data-act="up">' + esc(T.up) + '</button>' +
        '<button class="et-btn ghost small" data-act="down">' + esc(T.down) + '</button>' +
        '<button class="et-btn ghost small" data-act="copy">' + esc(T.copy) + '</button>' +
        '<button class="et-btn danger small" data-act="del">' + esc(T.remove) + '</button>' +
      '</div>';
    }).join('');

    box.querySelectorAll('.et-row').forEach(function (row) {
      var i = Number(row.getAttribute('data-i'));
      function act(fn) { return function (ev) { ev.stopPropagation(); fn(); }; }
      row.querySelector('[data-act="edit"]').addEventListener('click', function () { curTool = i; switchTab('edit'); renderToolEditor(); });
      row.querySelector('[data-act="enabled"]').addEventListener('change', function (ev) {
        state.Processes[i].Enabled = ev.target.checked; renderToolList();
      });
      row.querySelector('[data-act="up"]').addEventListener('click', act(function () {
        if (i <= 0) return;
        var t = state.Processes.splice(i, 1)[0];
        state.Processes.splice(i - 1, 0, t);
        if (curTool === i) curTool = i - 1; else if (curTool === i - 1) curTool = i;
        renderToolList();
      }));
      row.querySelector('[data-act="down"]').addEventListener('click', act(function () {
        if (i >= state.Processes.length - 1) return;
        var t = state.Processes.splice(i, 1)[0];
        state.Processes.splice(i + 1, 0, t);
        if (curTool === i) curTool = i + 1; else if (curTool === i + 1) curTool = i;
        renderToolList();
      }));
      row.querySelector('[data-act="copy"]').addEventListener('click', act(function () {
        var clone = JSON.parse(JSON.stringify(state.Processes[i]));
        clone.Name = (clone.Name || '') + '-copy';
        state.Processes.splice(i + 1, 0, clone);
        renderToolList();
      }));
      row.querySelector('[data-act="del"]').addEventListener('click', act(function () {
        state.Processes.splice(i, 1);
        if (curTool === i) curTool = -1; else if (curTool > i) curTool -= 1;
        renderToolList(); renderToolEditor();
      }));
    });
  }

  // ============================================================
  // ② 工具详情
  // ============================================================
  function renderToolEditor() {
    var box = $('ToolEditor');
    if (curTool < 0 || curTool >= state.Processes.length) {
      box.innerHTML = '<div class="et-card"><h2>' + esc(T.editTitle) + '</h2>' +
        '<div class="et-sub">' + esc(T.editEmpty) + '</div></div>';
      return;
    }
    var p = state.Processes[curTool];
    var resultsHtml = (p.Results || []).map(function (r, j) {
      return '<div class="et-result-row" data-r="' + j + '">' +
        '<input type="text" class="et-path" data-rbind="Path" value="' + esc(r.Path) + '" placeholder="' + esc(T.resultPathPh) + '">' +
        '<select class="et-mode" data-rbind="RenderMode">' + modeOptions(r.RenderMode) + '</select>' +
        '<select class="et-rank" data-rbind="Rank">' + rankOptions(r.Rank, true) + '</select>' +
        '<input type="text" class="et-vname" data-rbind="VulnName" value="' + esc(r.VulnName || '') + '" placeholder="' + esc(T.resultVulnName) + '">' +
        '<input type="text" class="et-vname et-vname-en" data-rbind="VulnNameEn" value="' + esc(r.VulnNameEn || '') + '" placeholder="' + esc(T.resultVulnNameEn) + '">' +
        '<button class="et-btn danger small" data-act="del-result">' + esc(T.remove) + '</button>' +
      '</div>';
    }).join('');

    box.innerHTML =
      '<div class="et-card">' +
        '<h2>' + esc(T.editTitle) + ' #' + (curTool + 1) + (p.Name ? ' · ' + esc(p.Name) : '') + '</h2>' +
        '<div class="et-grid">' +
          '<div class="et-field"><label>' + esc(T.fName) + '</label>' +
            '<input type="text" data-bind="Name" value="' + esc(p.Name) + '" placeholder="xray">' +
            '<div class="et-tip">' + esc(T.fNameTip) + '</div></div>' +
          '<div class="et-field"><label>' + esc(T.fCount) + '</label>' +
            '<input type="number" min="1" max="32" data-bind="Count" value="' + esc(p.Count || 1) + '">' +
            '<div class="et-tip">' + esc(T.fCountTip) + '</div></div>' +
          '<div class="et-field"><label>' + esc(T.fRunMode) + '</label><select data-bind="RunMode">' +
            '<option value="exit"' + (p.RunMode !== 'resident' ? ' selected' : '') + '>' + esc(T.runExit) + '</option>' +
            '<option value="resident"' + (p.RunMode === 'resident' ? ' selected' : '') + '>' + esc(T.runResident) + '</option>' +
          '</select></div>' +
          '<div class="et-field"><label>' + esc(T.fWorkDir) + '</label>' +
            '<input type="text" data-bind="WorkDir" value="' + esc(p.WorkDir) + '" placeholder="{output_dir}"></div>' +
          '<div class="et-field"><label>' + esc(T.fTimeout) + '</label>' +
            '<input type="number" min="0" data-bind="TimeoutSec" value="' + esc(p.TimeoutSec || 0) + '"></div>' +
        '</div>' +
        '<div style="display:flex;gap:18px;margin-top:10px;flex-wrap:wrap">' +
          '<label class="et-check"><input type="checkbox" data-bind="Enabled"' + (p.Enabled ? ' checked' : '') + '><span>' + esc(T.fEnabled) + '</span></label>' +
          '<label class="et-check"><input type="checkbox" data-bind="Python"' + (p.Python ? ' checked' : '') + '><span>' + esc(T.fPython) + '</span></label>' +
          '<label class="et-check"><input type="checkbox" data-bind="KeepAlive"' + (p.KeepAlive ? ' checked' : '') + '><span>' + esc(T.fKeepAlive) + '</span></label>' +
        '</div>' +
        '<div class="et-field" style="margin-top:10px"><label>' + esc(T.fCommand) + '</label>' +
          '<textarea rows="2" data-bind="Command" placeholder="' + esc(T.fCommandPh) + '">' + esc(p.Command) + '</textarea>' +
          '<div class="et-tip">' + esc(T.fCommandTip) + '</div></div>' +
        '<div class="et-field" style="margin-top:10px"><label>' + esc(T.fEnv) + '</label>' +
          '<textarea rows="2" data-bind="EnvLines" placeholder="' + esc(T.fEnvPh) + '">' + esc(p.EnvLines) + '</textarea></div>' +
      '</div>' +

      '<div class="et-card">' +
        '<h2>' + esc(T.fProxy) + ' · ' + esc(T.fRank) + ' · ' + esc(T.fVulnName) + '</h2>' +
        '<div class="et-grid">' +
          '<div class="et-field"><label>' + esc(T.fProxy) + '</label>' +
            '<input type="text" data-bind="ReplayProxy" value="' + esc(p.ReplayProxy) + '" placeholder="http://127.0.0.1:{port}">' +
            '<div class="et-tip">' + esc(T.fProxyTip) + '</div></div>' +
          '<div class="et-field"><label>' + esc(T.fRank) + '</label>' +
            '<select data-bind="ResultRank">' + rankOptions(p.ResultRank || '3', false) + '</select></div>' +
          '<div class="et-field"><label>' + esc(T.fVulnName) + '</label>' +
            '<input type="text" data-bind="VulnName" value="' + esc(p.VulnName || '') + '" placeholder="' + esc(T.fVulnNamePh) + '">' +
            '<div class="et-tip">' + esc(T.fVulnNameTip) + '</div></div>' +
          '<div class="et-field"><label>' + esc(T.fVulnNameEn) + '</label>' +
            '<input type="text" data-bind="VulnNameEn" value="' + esc(p.VulnNameEn || '') + '" placeholder="Xray passive scan">' +
            '<div class="et-tip">' + esc(T.fVulnNameEnTip) + '</div></div>' +
        '</div>' +
      '</div>' +

      '<div class="et-card">' +
        '<h2>' + esc(T.fVulnDesc) + ' · ' + esc(T.fVulnFix) + '</h2>' +
        '<div class="et-field"><label>' + esc(T.fVulnDesc) + '</label>' +
          '<textarea rows="3" data-bind="VulnDesc">' + esc(p.VulnDesc || '') + '</textarea>' +
          '<div class="et-tip">' + esc(T.fVulnDescTip) + '</div></div>' +
        '<div class="et-field"><label>' + esc(T.fVulnDescEn) + '</label>' +
          '<textarea rows="3" data-bind="VulnDescEn">' + esc(p.VulnDescEn || '') + '</textarea>' +
          '<div class="et-tip">' + esc(T.fVulnDescEnTip) + '</div></div>' +
        '<div class="et-field"><label>' + esc(T.fVulnFix) + '</label>' +
          '<textarea rows="2" data-bind="VulnFix">' + esc(p.VulnFix || '') + '</textarea>' +
          '<div class="et-tip">' + esc(T.fVulnFixTip) + '</div></div>' +
        '<div class="et-field"><label>' + esc(T.fVulnFixEn) + '</label>' +
          '<textarea rows="2" data-bind="VulnFixEn">' + esc(p.VulnFixEn || '') + '</textarea>' +
          '<div class="et-tip">' + esc(T.fVulnFixEnTip) + '</div></div>' +
      '</div>' +

      '<div class="et-card">' +
        '<h2>' + esc(T.resultsTitle) + '</h2>' +
        '<div>' + resultsHtml + '</div>' +
        '<div class="et-actions"><button class="et-btn ghost small" data-act="add-result">' + esc(T.addResult) + '</button></div>' +
        '<div class="et-hint" style="margin-top:8px">' + esc(T.noResults) + '</div>' +
      '</div>';

    box.querySelectorAll('[data-bind]').forEach(function (el) {
      var bind = el.getAttribute('data-bind');
      var evt = (el.tagName === 'SELECT' || el.type === 'checkbox') ? 'change' : 'input';
      el.addEventListener(evt, function () {
        if (el.type === 'checkbox') p[bind] = el.checked;
        else if (bind === 'Count' || bind === 'TimeoutSec') p[bind] = Number(el.value) || 0;
        else p[bind] = el.value;
        renderToolList(); // 列表行要实时反映名称/命令/代理等改动
      });
    });
    box.querySelectorAll('.et-result-row').forEach(function (row) {
      var j = Number(row.getAttribute('data-r'));
      var r = p.Results[j];
      row.querySelectorAll('[data-rbind]').forEach(function (el) {
        var bind = el.getAttribute('data-rbind');
        var evt = el.tagName === 'SELECT' ? 'change' : 'input';
        el.addEventListener(evt, function () { r[bind] = el.value; });
      });
      row.querySelector('[data-act="del-result"]').addEventListener('click', function () {
        p.Results.splice(j, 1); renderToolEditor();
      });
    });
    box.querySelector('[data-act="add-result"]').addEventListener('click', function () {
      p.Results.push(newResult()); renderToolEditor();
    });
  }

  // ============================================================
  // ③ 运行状况（各扫描节点各工具）
  // ============================================================
  function startStatusPolling() {
    stopStatusPolling();
    statusTimer = setInterval(function () { refreshStatus(); }, 5000);
  }
  function stopStatusPolling() {
    if (statusTimer) { clearInterval(statusTimer); statusTimer = null; }
  }
  function refreshStatus() {
    var box = $('StatusBox');
    if (!box) return;
    tss.tcpRequest.request('GetPluginStatusReport', { pluginId: uuid }, 8000).then(function (r) {
      var d = (r && (r.Data || r)) || {};
      if (d.success === false) {
        box.innerHTML = '<div class="et-card"><div class="et-empty">' + esc(d.error || '') + '</div></div>';
        return;
      }
      renderStatus(d.nodes || []);
    }).catch(function (e) {
      box.innerHTML = '<div class="et-card"><div class="et-empty">' + esc(String((e && e.message) || e)) + '</div></div>';
    });
  }
  function renderStatus(nodes) {
    var box = $('StatusBox');
    if (!nodes.length) {
      box.innerHTML = '<div class="et-card"><div class="et-empty">' + esc(T.statusEmpty) + '</div></div>';
      return;
    }
    var latest = '';
    var html = nodes.map(function (n) {
      var data = (n && (n.data || n.Data)) || {};
      if (n.updatedAt && n.updatedAt > latest) latest = n.updatedAt;
      var tools = data.tools || [];
      var procs = data.processes || [];
      var rows = procs.map(function (pr) {
        var stateText = pr.running ? T.running : T.stopped;
        if (pr.running && !pr.taskIde) stateText = T.residentNoTask;
        var flags = [];
        if (pr.resident) flags.push(T.residentShort);
        if (pr.keepAlive) flags.push(T.keepAliveShort);
        var flagsHtml = flags.map(function (f) { return '<span class="et-chip grey">' + esc(f) + '</span>'; }).join(' ');
        return '<tr>' +
          '<td>' + esc(pr.tool || '') + '</td>' +
          '<td class="mono">' + esc(pr.taskIde || T.na) + '</td>' +
          '<td><span class="et-dot ' + (pr.running ? 'run' : '') + '"></span> ' + esc(stateText) + ' ' + flagsHtml + '</td>' +
          '<td class="mono">' + (pr.pid ? pr.pid : T.na) + '</td>' +
          '<td class="mono">' + (pr.port ? pr.port : T.na) + '</td>' +
          '<td class="mono">' + esc(pr.replayProxy || T.na) + '</td>' +
          '<td class="mono">' + esc(pr.key || '') + '</td>' +
        '</tr>';
      }).join('');
      var toolsHtml = tools.length
        ? '<div class="et-hint" style="padding:6px 11px">' + esc(T.statusTools) + '：' + tools.map(function (t) {
            var bits = [t.name || '—', (t.enabled ? T.on : T.statusConfiguredOff)];
            if (t.replayProxy) bits.push(T.chipProxy + ': ' + t.replayProxy);
            if (t.resultRank) bits.push(T.chipRank + ': ' + t.resultRank);
            if (t.vulnName) bits.push(T.chipName + ': ' + t.vulnName);
            return esc(bits.join(' · '));
          }).join(' ｜ ') + '</div>'
        : '';
      var table = procs.length
        ? '<table class="et-table"><thead><tr>' +
            '<th>' + esc(T.thTool) + '</th><th>' + esc(T.thTask) + '</th><th>' + esc(T.thState) + '</th>' +
            '<th>' + esc(T.thPid) + '</th><th>' + esc(T.thPort) + '</th><th>' + esc(T.thProxy) + '</th><th>' + esc(T.thKey) + '</th>' +
          '</tr></thead><tbody>' + rows + '</tbody></table>'
        : '<div class="et-empty">' + esc(T.na) + '</div>';
      return '<div class="et-node-block">' +
        '<div class="et-node-head">' +
          '<span class="et-dot ' + (procs.some(function (x) { return x.running; }) ? 'run' : '') + '"></span>' +
          '<span class="nm">' + esc(data.nodeName || n.nodeUuid || '') + '</span>' +
          '<span class="et-chip grey">' + esc(n.nodeUuid || '') + '</span>' +
          '<span class="et-chip ' + (data.enabled ? 'on' : 'grey') + '">' + esc(data.enabled ? T.on : T.statusConfiguredOff) + '</span>' +
          '<span class="et-chip">' + esc(T.running) + ' ' + (data.running || 0) + '</span>' +
          '<span class="et-chip">' + esc(T.statusUpdated) + ' ' + esc(n.updatedAt || '') + '</span>' +
        '</div>' + toolsHtml + table + '</div>';
    }).join('');
    box.innerHTML = html;
    $('StatusUpdated').textContent = latest ? (T.statusUpdated + ' ' + latest + ' · ' + nodes.length) : '';
  }

  // ============================================================
  // ④ 目录与部署
  // ============================================================
  function renderDeploy() {
    // 2026-09-29：路径模板/目录树注释全部走 LANGS（此前硬编码中文，英文界面显示中文）；
    // {uuid} 运行时替换——CtlPath/NodePath 未拿到 uuid 时用当前语言的占位符，
    // DirTree 示例树回退用本插件固定名展示真实布局
    var uidPh = uuid || T.deployUuidPh;
    $('CtlPath').textContent = T.deployCtlPathTpl.replace(/\{uuid\}/g, uidPh);
    $('NodePath').textContent = T.deployNodePathTpl.replace(/\{uuid\}/g, uidPh);
    $('DirTree').textContent = T.deployTreeBody.replace(/\{uuid\}/g, uuid || 'plugin-exttools');
    $('DeploySteps').innerHTML = T.deploySteps;
  }

  // ============================================================
  // ⑤ 占位符
  // ============================================================
  function renderPhTable() {
    var box = $('PhTable');
    if (!box) return;
    box.innerHTML = PH_KEYS.map(function (k) {
      return '<div class="et-ph-row"><code>{' + k + '}</code><span>' + esc(T.ph[k] || '') + '</span></div>';
    }).join('');
  }

  // ============================================================
  // 全局渲染 / 配置读写
  // ============================================================
  function renderAll() {
    applyStaticTexts();
    renderToolList();
    renderToolEditor();
    renderPhTable();
    renderDeploy();
    $('FinishWait').value = state.FinishWait;
    $('ProxyReadyWait').value = state.ProxyReadyWait;
  }

  function loadStateFromConfig(cfg) {
    cfg = cfg || {};
    state.Enabled = cfg.Enabled === true || cfg.Enabled === 'true';
    var inner = {};
    if (cfg.ConfigJson) {
      try { inner = JSON.parse(cfg.ConfigJson) || {}; } catch (e) { inner = {}; }
    }
    state.FinishWait = Number(inner.FinishWait) || 600;
    state.ProxyReadyWait = Number(inner.ProxyReadyWait);
    if (isNaN(state.ProxyReadyWait)) state.ProxyReadyWait = 10;
    state.Processes = Array.isArray(inner.Processes) ? inner.Processes.map(function (p) {
      var np = newTool();
      np.Enabled = p.Enabled !== false;
      np.Name = String(p.Name || '');
      np.Command = String(p.Command || '');
      np.Count = Number(p.Count) || 1;
      np.Python = !!p.Python;
      np.KeepAlive = !!p.KeepAlive;
      np.RunMode = p.RunMode === 'resident' ? 'resident' : 'exit';
      np.WorkDir = String(p.WorkDir || '');
      np.TimeoutSec = Number(p.TimeoutSec) || 0;
      np.EnvLines = String(p.EnvLines || '');
      np.ReplayProxy = String(p.ReplayProxy || '');
      np.ResultRank = ['1', '2', '3', '4'].indexOf(String(p.ResultRank)) >= 0 ? String(p.ResultRank) : '3';
      np.VulnName = String(p.VulnName || '');
      np.VulnNameEn = String(p.VulnNameEn || '');
      np.Results = Array.isArray(p.Results) ? p.Results.map(function (r) {
        return {
          Path: String(r.Path || ''),
          RenderMode: String(r.RenderMode || 'auto'),
          Rank: String(r.Rank || ''),
          VulnName: String(r.VulnName || ''),
          VulnNameEn: String(r.VulnNameEn || '')
        };
      }) : [];
      return np;
    }) : [];
    if (curTool >= state.Processes.length) curTool = -1;
    $('Enabled').checked = state.Enabled;
    renderAll();
  }

  function collectConfig() {
    state.Enabled = $('Enabled').checked;
    state.FinishWait = Math.min(1800, Math.max(30, Number($('FinishWait').value) || 600));
    state.ProxyReadyWait = Math.min(60, Math.max(0, Number($('ProxyReadyWait').value) || 0));
    return {
      Enabled: state.Enabled,
      ConfigJson: JSON.stringify({
        Processes: state.Processes.map(function (p) {
          return {
            Enabled: !!p.Enabled,
            Name: String(p.Name || '').trim(),
            Command: String(p.Command || '').trim(),
            Count: Math.min(32, Math.max(1, Number(p.Count) || 1)),
            Python: !!p.Python,
            KeepAlive: !!p.KeepAlive,
            RunMode: p.RunMode === 'resident' ? 'resident' : 'exit',
            WorkDir: String(p.WorkDir || '').trim(),
            TimeoutSec: Math.max(0, Number(p.TimeoutSec) || 0),
            EnvLines: String(p.EnvLines || ''),
            ReplayProxy: String(p.ReplayProxy || '').trim(),
            ResultRank: ['1', '2', '3', '4'].indexOf(String(p.ResultRank)) >= 0 ? String(p.ResultRank) : '3',
            VulnName: String(p.VulnName || '').trim(),
            VulnNameEn: String(p.VulnNameEn || '').trim(),
            Results: (p.Results || []).map(function (r) {
              return {
                Path: String(r.Path || '').trim(),
                RenderMode: ['html', 'md', 'text'].indexOf(r.RenderMode) >= 0 ? r.RenderMode : 'auto',
                Rank: ['1', '2', '3', '4'].indexOf(r.Rank) >= 0 ? r.Rank : '',
                VulnName: String(r.VulnName || '').trim(),
                VulnNameEn: String(r.VulnNameEn || '').trim()
              };
            })
          };
        }),
        FinishWait: state.FinishWait,
        ProxyReadyWait: state.ProxyReadyWait
      })
    };
  }

  function showMsg(text, isErr) {
    var el = $('Msg');
    el.textContent = text || '';
    el.className = 'et-msg' + (isErr ? ' err' : '');
    if (text) setTimeout(function () { el.textContent = ''; }, 4000);
  }

  // 读取控制器上的插件配置（GetPluginConfig 回包通道=命令名，tcp.request 直接可等）
  function load() {
    return tss.tcpRequest.request('GetPluginConfig', { uuid: uuid }, 10000).then(function (r) {
      var d = (r && (r.Data || r)) || {};
      if (d.success === false) {
        showMsg(T.loadFail + (d.error || ''), true);
        return;
      }
      loadStateFromConfig(d.config);
    }).catch(function (e) {
      showMsg(T.loadFail + (e && e.message || e), true);
    });
  }

  // 保存：SavePluginConfig → 控制器写 plugin.config.json → AddPluginConfig 下发节点。
  // 回包通道（SavePluginConfigResult）与请求名不同，无法用 tcp.request 等待——
  // 用 fire-and-forget 发送，1.5s 后回读配置确认落盘结果。
  function save() {
    $('SaveBtn').disabled = true;
    var cfg = collectConfig();
    var rows = [
      { label: 'Enabled', key: 'Enabled', value: cfg.Enabled ? 'true' : 'false' },
      { label: 'ConfigJson', key: 'ConfigJson', value: cfg.ConfigJson }
    ];
    var payload = JSON.stringify({ CommandA: 'SavePluginConfig', Data: { uuid: uuid, rows: rows } });
    Promise.resolve(tss.tcp.send('MainGui', 'SavePluginConfig', '', '', payload)).then(function () {
      setTimeout(function () {
        $('SaveBtn').disabled = false;
        load().then(function () { showMsg(T.saved, false); });
      }, 1500);
    }).catch(function (e) {
      $('SaveBtn').disabled = false;
      showMsg(T.saveFail + (e && e.message || e), true);
    });
  }

  // ---- 初始化 ----
  document.querySelectorAll('#Tabs .et-tab').forEach(function (b) {
    b.addEventListener('click', function () { switchTab(b.getAttribute('data-tab')); });
  });
  $('AddProcBtn').addEventListener('click', function () {
    state.Processes.push(newTool());
    curTool = state.Processes.length - 1;
    renderToolList();
    switchTab('edit');
    renderToolEditor();
  });
  $('Enabled').addEventListener('change', function () {
    state.Enabled = $('Enabled').checked;
    $('EnabledState').textContent = state.Enabled ? T.on : T.off;
  });
  $('SaveBtn').addEventListener('click', save);
  $('StatusRefreshBtn').addEventListener('click', refreshStatus);
  ['FinishWait', 'ProxyReadyWait'].forEach(function (id) {
    $(id).addEventListener('input', function () {
      if (id === 'FinishWait') state.FinishWait = Number($(id).value) || 600;
      else state.ProxyReadyWait = Number($(id).value) || 0;
    });
  });

  renderAll();
  load();
})();
