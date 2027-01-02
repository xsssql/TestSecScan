# ============================================================
# TestSecScan 插件商店示例生成器
# 生成十个覆盖不同功能的示例插件，结构符合 TestSecVulnService 插件商店规范：
#   Plugin/Controller/<uuid>/{info.yaml, src/*, build/controller.wasm}
#   Plugin/scan/<uuid>/{src/*, build/scan.wasm}
#   Plugin/gui/<uuid>/{src/*, build/app.js}
# 生成位置：TestSecController/PluginTest/<uuid>/Plugin/...
# 同时拷贝一份到控制器插件默认加载目录 CtlConfig/plugins/<uuid>/Plugin/...
# 控制器/扫描 wasm 由本脚本用本地 Go 工具链离线编译（GOOS=wasip1）。
# ============================================================
$ErrorActionPreference = 'Stop'

$Root      = Split-Path -Parent $PSScriptRoot          # .../PluginTest
$Template  = Join-Path $Root 'templates'
$DistDir   = Join-Path $Root 'dist'
$CopyRoot  = 'P:\code\go\TestSecScan\TestSecScan\TestSecController\CtlConfig\plugins'
$TmpBase   = Join-Path $env:TEMP 'tss-plugin-examples'
$GoCache   = Join-Path $env:TEMP 'gocache_tss-examples'

# 样例 wasm 兜底（本地编译失败时使用，保证结构完整可签名加载）
$CtrlWasmFallback = 'P:\code\go\TestSecScan\TestSecScan\TestSecController\wasmPlugin\testdata\plugin.wasm'
$ScanWasmFallback = 'P:\code\go\TestSecScan\TestSecScan\TestSecScanClient\scanVuln\wasmApp\testdata\pluginroot\plugin-0001\build\scan.wasm'

function Write-Utf8NoBom([string]$Path, [string]$Content) {
  $dir = Split-Path -Parent $Path
  if (!(Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
  [System.IO.File]::WriteAllText($Path, $Content, (New-Object System.Text.UTF8Encoding($false)))
}

function Strip-BuildIgnore([string]$Text) {
  # 去掉 //go:build ignore（构建服务与本地编译都需要先剥离）
  return ($Text -split "`r?`n" | Where-Object { $_.Trim() -notmatch '^//go:build ignore$' }) -join "`n"
}

# 本地编译单个 Go wasm 模块（自包含源码，无第三方依赖）
function Build-Wasm([string]$SrcDir, [string]$OutWasm, [string]$Fallback) {
  New-Item -ItemType Directory -Force -Path (Split-Path -Parent $OutWasm) | Out-Null
  $work = Join-Path $TmpBase ('build-' + [guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Force -Path $work | Out-Null
  Get-ChildItem -Path $SrcDir -Filter '*.go' | ForEach-Object {
    $txt = Strip-BuildIgnore (Get-Content -Raw -Encoding UTF8 $_.FullName)
    Write-Utf8NoBom (Join-Path $work $_.Name) $txt
  }
  Write-Utf8NoBom (Join-Path $work 'go.mod') "module wasmmodule`n`ngo 1.25.0`n"
  $oldWork = $env:GOWORK; $oldGoos = $env:GOOS; $oldGoarch = $env:GOARCH; $oldCgo = $env:CGO_ENABLED; $oldCache = $env:GOCACHE
  $env:GOWORK = 'off'; $env:GOOS = 'wasip1'; $env:GOARCH = 'wasm'; $env:CGO_ENABLED = '0'; $env:GOCACHE = $GoCache
  try {
    Push-Location $work
    & go build -o out.wasm . 2>$null
    Pop-Location
  } finally {
    if ($null -eq $oldWork) { Remove-Item Env:GOWORK } else { $env:GOWORK = $oldWork }
    if ($null -eq $oldGoos) { Remove-Item Env:GOOS } else { $env:GOOS = $oldGoos }
    if ($null -eq $oldGoarch) { Remove-Item Env:GOARCH } else { $env:GOARCH = $oldGoarch }
    if ($null -eq $oldCgo) { Remove-Item Env:CGO_ENABLED } else { $env:CGO_ENABLED = $oldCgo }
    if ($null -eq $oldCache) { Remove-Item Env:GOCACHE } else { $env:GOCACHE = $oldCache }
  }
  if (Test-Path (Join-Path $work 'out.wasm')) {
    Copy-Item (Join-Path $work 'out.wasm') $OutWasm -Force
    Write-Host ("    [OK] 编译 wasm: " + (Get-Item $OutWasm).Length + " 字节")
  } else {
    Copy-Item $Fallback $OutWasm -Force
    Write-Host ("    [!!] 编译失败，使用样例 wasm 兜底: " + $OutWasm)
  }
  Remove-Item -Recurse -Force $work
}

# 生成 info.yaml
function New-InfoYaml([string]$Path, [hashtable]$P) {
  $tpl = @'
pluginUUID: __UUID__
author: TestSecScan-Examples
installTargets:
  - gui
  - controller
  - scan
targets:
  gui:
    runtime: node
  controller:
    runtime: wasm
  scan:
    runtime: wasm
vip: 0
submitTime: "2026-08-16T00:00:00+08:00"
injectToVulnList: false
vuln:
  name: __POC_NAME__
  level: __POC_LEVEL__
  cveId: ""
  author: TestSecScan-Examples
  confidence: medium
  verification: manual
  fingerprint: ""
  description: __POC_DESC__
  solution: __POC_SOLUTION__
  references: ""
notes: 插件商店示例（由 generate-examples.ps1 生成，未签名状态，可在 GUI 右键一键签名）
minGuiVersion: "1.0.1"
minControllerVersion: "1.0.0"
minScanVersion: "1.0.0"
languages:
  cn:
    name: __TITLE__
    description: __DESC__
  en:
    name: __TITLE_EN__
    description: __DESC_EN__
'@
  $tpl = $tpl.Replace('__UUID__', $P.uuid)
  $tpl = $tpl.Replace('__TITLE__', $P.title)
  $tpl = $tpl.Replace('__TITLE_EN__', $P.titleEn)
  $tpl = $tpl.Replace('__DESC__', $P.desc)
  $tpl = $tpl.Replace('__DESC_EN__', $P.descEn)
  $tpl = $tpl.Replace('__POC_NAME__', $P.pocName)
  $tpl = $tpl.Replace('__POC_LEVEL__', $P.pocLevel)
  $tpl = $tpl.Replace('__POC_DESC__', $P.pocDesc)
  $tpl = $tpl.Replace('__POC_SOLUTION__', $P.pocSolution)
  Write-Utf8NoBom $Path $tpl
}

# 生成单个插件完整包并拷贝到控制器默认加载目录
function New-PluginPackage([hashtable]$P) {
  $uuid = $P.uuid
  Write-Host ("== 生成插件: " + $P.title + " (" + $uuid + ")")
  $pkg     = Join-Path $Root $uuid
  $ctrlDir = Join-Path $pkg ("Plugin/Controller/" + $uuid)
  $scanDir = Join-Path $pkg ("Plugin/scan/" + $uuid)
  $guiDir  = Join-Path $pkg ("Plugin/gui/" + $uuid)
  $ctlSrc  = Join-Path $ctrlDir 'src'
  $scanSrc = Join-Path $scanDir 'src'
  $guiSrc  = Join-Path $guiDir 'src'

  # ---- Controller 目标 ----
  New-InfoYaml (Join-Path $ctrlDir 'info.yaml') $P
  Write-Utf8NoBom (Join-Path $ctlSrc 'main.go') ("//go:build ignore`n" + $P.ctlGo)
  Copy-Item (Join-Path $Template 'ctlcore.go') (Join-Path $ctlSrc 'ctlcore.go')
  Write-Utf8NoBom (Join-Path $ctlSrc 'go.mod') "module wasmmodule`n`ngo 1.25.0`n"
  Build-Wasm $ctlSrc (Join-Path $ctrlDir 'build/controller.wasm') $CtrlWasmFallback

  # ---- scan 目标 ----
  Write-Utf8NoBom (Join-Path $scanSrc 'main.go') $P.scanGo
  Write-Utf8NoBom (Join-Path $scanSrc 'go.mod') "module wasmmodule`n`ngo 1.25.0`n"
  Build-Wasm $scanSrc (Join-Path $scanDir 'build/scan.wasm') $ScanWasmFallback

  # ---- GUI 目标 ----
  foreach ($f in @('App.vue', 'main.js', 'index.html')) {
    $txt = Get-Content -Raw -Encoding UTF8 (Join-Path $Template ('gui-src-' + $f))
    $txt = $txt.Replace('__TITLE__', $P.title).Replace('__DESC__', $P.desc).Replace('__ACTION_LABEL__', $P.guiLabel)
    Write-Utf8NoBom (Join-Path $guiSrc $f) $txt
  }
  $guiBuild = Get-Content -Raw -Encoding UTF8 (Join-Path $Template 'gui-build-app.js')
  $guiBuild = $guiBuild.Replace('__TITLE__', $P.title).Replace('__DESC__', $P.desc)
  $guiBuild = $guiBuild.Replace('__ACTION_LABEL__', $P.guiLabel).Replace('__ACTION_JS__', $P.guiJs)
  Write-Utf8NoBom (Join-Path $guiDir 'build/app.js') $guiBuild

  # ---- 打包（供上传插件商店） ----
  New-Item -ItemType Directory -Force -Path $DistDir | Out-Null
  $zip = Join-Path $DistDir ($uuid + '.zip')
  if (Test-Path $zip) { Remove-Item $zip -Force }
  Compress-Archive -Path (Join-Path $pkg 'Plugin') -DestinationPath $zip -Force

  # ---- 拷贝到控制器插件默认加载目录 ----
  $dst = Join-Path $CopyRoot $uuid
  if (Test-Path $dst) { Remove-Item -Recurse -Force $dst }
  Copy-Item -Recurse -Force (Join-Path $pkg 'Plugin') (Join-Path $dst 'Plugin')
  Write-Host ("    [OK] 已拷贝到控制器加载目录: " + $dst)
}

# ============================================================
# 十个示例插件定义
# ============================================================
$plugins = @()

$plugins += @{
  uuid = 'plugin-ping-0001'; title = '连通性测试助手'; titleEn = 'Ping Helper'
  desc = '发送 Ping 指令验证 GUI→控制器 TCP 链路，并展示返回的 Pong 消息。'
  descEn = 'Send Ping command to verify GUI-to-controller TCP link and show Pong replies.'
  pocName = 'TCP 连通性测试'; pocLevel = 'info'; pocDesc = 'Ping/Pong 链路探测'; pocSolution = '无需修复'
  guiLabel = '发送 Ping'
  guiJs = @'
var payload = JSON.stringify({ CommandA: 'Ping', Data: {} });
window.tss.tcp.send('MainGui', 'Ping', '', '', payload)
  .then(function (r) { log('已发送 Ping，发送结果: ' + JSON.stringify(r)); })
  .catch(function (e) { log('发送失败: ' + e.message); });
window.tss.tcp.subscribe('Pong', function (c1, c2, c3, c4, src, data) {
  log('收到 Pong: ' + String(data).slice(0, 200));
});
'@
  ctlGo = @'
package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("连通性测试助手", "1.0.0")
	Subscribe("MainGui", "GetTaskList", "Ping")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		switch msg.CommandA {
		case "Ping":
			res, _ := json.Marshal(map[string]any{
				"pong":   true,
				"now":    time.Now().Format("2006-01-02 15:04:05"),
				"plugin": "plugin-ping-0001",
			})
			SendTCP("MainGui", "Pong", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) {
	b, _ := json.Marshal(resp)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

//go:wasmexport 应用_OnTcpDataReceived
func OnTcpDataReceived() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTcpDataReceived"]}` + "\n")
	var req map[string]any
	readReq(&req)
	data, _ := req["data"].(string)
	writeResp(map[string]any{"handled": false, "data": data + "_pong"})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-taskstats-0002'; title = '任务统计面板'; titleEn = 'Task Stats Panel'
  desc = '通过控制器 GetTaskList 指令统计任务总数与状态分布，GUI 展示统计卡片。'
  descEn = 'Query task list via controller and show task count / status distribution.'
  pocName = '任务状态统计'; pocLevel = 'info'; pocDesc = '任务数量与状态分布统计'; pocSolution = '无需修复'
  guiLabel = '拉取任务统计'
  guiJs = @'
window.tss.task.list({ page: 1, pageSize: 100 }).then(function (res) {
  var list = (res && res.Data && res.Data.list) || [];
  log('任务总数: ' + list.length);
  var byStatus = {};
  list.forEach(function (t) { byStatus[t.TaskStatus] = (byStatus[t.TaskStatus] || 0) + 1; });
  log('状态分布: ' + JSON.stringify(byStatus));
}).catch(function (e) { log('拉取失败: ' + e.message); });
'@
  ctlGo = @'
package main

func init() {
	SetInfo("任务统计面板", "1.0.0")
	Subscribe("", "", "TaskStats")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "TaskStats" {
			res := Command("GetTaskList", `{"isDelete":false}`)
			SendTCP("MainGui", "TaskStatsResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnTaskFilterVulns
func OnTaskFilterVulns() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTaskFilterVulns"]}` + "\n")
	writeResp(map[string]any{"handled": true, "filterIds": []string{}})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-vulnwatch-0003'; title = '漏洞关键字监控'; titleEn = 'Vuln Watcher'
  desc = '输入关键字实时监控漏洞列表变化（订阅 vuln:changed），并按等级统计。'
  descEn = 'Watch vulnerability list changes by keyword (subscribe vuln:changed) with level stats.'
  pocName = '漏洞关键字监控'; pocLevel = 'info'; pocDesc = '按关键字与等级监控漏洞'; pocSolution = '无需修复'
  guiLabel = '监控漏洞列表'
  guiJs = @'
window.tss.vuln.list({ page: 1, pageSize: 100, search: '' }).then(function (res) {
  var list = (res && res.Data && res.Data.data) || [];
  var byLevel = {};
  list.forEach(function (v) { var l = v.CurrentRank || v.level || 'unknown'; byLevel[l] = (byLevel[l] || 0) + 1; });
  log('漏洞总数: ' + list.length + '，等级分布: ' + JSON.stringify(byLevel));
}).catch(function (e) { log('拉取失败: ' + e.message); });
window.tss.events.on('vuln:changed', function (p) { log('漏洞数据变化: ' + JSON.stringify(p)); });
'@
  ctlGo = @'
package main

func init() {
	SetInfo("漏洞关键字监控", "1.0.0")
	Subscribe("", "", "VulnWatch")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "VulnWatch" {
			res := Command("GetVulnList", `{"page":1,"pageSize":100}`)
			Log("VulnWatch 查询完成，响应长度: " + itoa(len(res)))
			SendTCP("MainGui", "VulnWatchResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}

func itoa(n int) string {
	if n == 0 { return "0" }
	neg := n < 0
	if neg { n = -n }
	var b [20]byte
	i := len(b)
	for n > 0 { i--; b[i] = byte('0' + n%10); n /= 10 }
	if neg { i--; b[i] = '-' }
	return string(b[i:])
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnTaskFilterVulns
func OnTaskFilterVulns() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTaskFilterVulns"]}` + "\n")
	writeResp(map[string]any{"handled": true, "filterIds": []string{"vuln-watch-demo-0001"}})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-encodekit-0004'; title = '编码工具箱'; titleEn = 'Encode Kit'
  desc = 'Base64 / URL / MD5 编码解码演示，控制器侧用 Go 标准库实现。'
  descEn = 'Base64 / URL / MD5 encode & decode demo implemented in controller Go stdlib.'
  pocName = '编码转换工具'; pocLevel = 'info'; pocDesc = '编码解码示例'; pocSolution = '无需修复'
  guiLabel = '执行 Base64 编码'
  guiJs = @'
var input = prompt('输入要编码的文本', 'hello testsec');
if (input !== null) {
  var payload = JSON.stringify({ CommandA: 'Encode', Data: { action: 'base64', text: input } });
  window.tss.tcp.send('MainGui', 'Encode', '', '', payload).then(function (r) {
    log('已发送编码请求: ' + JSON.stringify(r));
  }).catch(function (e) { log('发送失败: ' + e.message); });
}
window.tss.tcp.subscribe('EncodeResult', function (c1, c2, c3, c4, src, data) {
  log('编码结果: ' + String(data).slice(0, 300));
});
'@
  ctlGo = @'
package main

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
)

func init() {
	SetInfo("编码工具箱", "1.0.0")
	Subscribe("", "", "Encode")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA != "Encode" {
			return false
		}
		var req struct {
			Action string `json:"action"`
			Text   string `json:"text"`
		}
		_ = json.Unmarshal([]byte(msg.Data), &req)
		var out string
		switch req.Action {
		case "base64":
			out = base64.StdEncoding.EncodeToString([]byte(req.Text))
		case "url":
			out = url.QueryEscape(req.Text)
		case "md5":
			sum := md5.Sum([]byte(req.Text))
			out = hex.EncodeToString(sum[:])
		}
		res, _ := json.Marshal(map[string]any{"action": req.Action, "result": out})
		SendTCP("MainGui", "EncodeResult", msg.Command4, "", string(res))
		return true
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnTcpDataReceived
func OnTcpDataReceived() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTcpDataReceived"]}` + "\n")
	var req map[string]any
	readReq(&req)
	data, _ := req["data"].(string)
	writeResp(map[string]any{"handled": false, "data": data + "_enc"})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-hookaudit-0005'; title = 'Hook 流量审计'; titleEn = 'Hook Audit'
  desc = '汇总 Hook 规则列表，扫描节点在 MITM 请求上附加审计标记。'
  descEn = 'Summarize hook rules; scan node appends an audit marker on MITM requests.'
  pocName = 'Hook 规则审计'; pocLevel = 'info'; pocDesc = 'Hook 规则汇总与流量审计'; pocSolution = '无需修复'
  guiLabel = '拉取 Hook 规则'
  guiJs = @'
var payload = JSON.stringify({ CommandA: 'HookAudit', Data: {} });
window.tss.tcp.send('MainGui', 'HookAudit', '', '', payload).then(function (r) {
  log('已请求 Hook 规则，发送结果: ' + JSON.stringify(r));
}).catch(function (e) { log('发送失败: ' + e.message); });
window.tss.tcp.subscribe('HookAuditResult', function (c1, c2, c3, c4, src, data) {
  log('Hook 规则响应: ' + String(data).slice(0, 300));
});
'@
  ctlGo = @'
package main

func init() {
	SetInfo("Hook 流量审计", "1.0.0")
	Subscribe("", "", "HookAudit")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "HookAudit" {
			res := Command("GetHookRulesList", `{}`)
			SendTCP("MainGui", "HookAuditResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnMitmHttpRequest
func OnMitmHttpRequest() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnMitmHttpRequest"]}` + "\n")
	var req map[string]any
	readReq(&req)
	urlStr, _ := req["url"].(string)
	writeResp(map[string]any{
		"handled": false,
		"request": map[string]any{"url": urlStr, "headers": map[string]string{"X-Tss-Audit": "hook-audit"}},
	})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-sysinfo-0006'; title = '系统信息总览'; titleEn = 'Sys Info'
  desc = '展示系统总览信息（tss.system），并演示控制器侧 UUID 与时间戳能力。'
  descEn = 'Show system overview (tss.system) and demo controller-side UUID/time abilities.'
  pocName = '系统信息采集'; pocLevel = 'info'; pocDesc = '系统总览信息展示'; pocSolution = '无需修复'
  guiLabel = '获取系统信息'
  guiJs = @'
window.tss.system.getOverview().then(function (res) {
  log('系统总览: ' + JSON.stringify(res).slice(0, 400));
}).catch(function (e) { log('获取失败: ' + e.message); });
'@
  ctlGo = @'
package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("系统信息总览", "1.0.0")
	Subscribe("", "", "SysInfo")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "SysInfo" {
			res, _ := json.Marshal(map[string]any{
				"source":  msg.UUID,
				"now":     time.Now().Format("2006-01-02 15:04:05"),
				"plugin":  "plugin-sysinfo-0006",
				"version": "1.0.0",
			})
			SendTCP("MainGui", "SysInfoResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_Init
func OnInit() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_Init"]}` + "\n")
	writeResp(map[string]any{"handled": false})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-scheduler-0007'; title = '定时任务助手'; titleEn = 'Scheduler Helper'
  desc = '展示任务调度状态，订阅 task:changed 实时感知任务列表变化。'
  descEn = 'Show task scheduling status and subscribe task:changed for live updates.'
  pocName = '任务调度状态'; pocLevel = 'info'; pocDesc = '任务调度状态展示'; pocSolution = '无需修复'
  guiLabel = '刷新调度状态'
  guiJs = @'
window.tss.task.list({ page: 1, pageSize: 50 }).then(function (res) {
  var list = (res && res.Data && res.Data.list) || [];
  var running = list.filter(function (t) { return t.TaskStatus === 1 || t.TaskStatus === 2; }).length;
  log('任务总数: ' + list.length + '，运行/排队中: ' + running);
}).catch(function (e) { log('拉取失败: ' + e.message); });
window.tss.events.on('task:changed', function (p) { log('任务数据变化: ' + JSON.stringify(p)); });
'@
  ctlGo = @'
package main

func init() {
	SetInfo("定时任务助手", "1.0.0")
	Subscribe("", "", "Sched")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Sched" {
			res := Command("GetTaskList", `{"isDelete":false}`)
			SendTCP("MainGui", "SchedResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
	"time"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnTcpDataReceived
func OnTcpDataReceived() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTcpDataReceived"]}` + "\n")
	var req map[string]any
	readReq(&req)
	data, _ := req["data"].(string)
	writeResp(map[string]any{"handled": false, "data": data + "_at_" + time.Now().Format("15:04:05")})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-proxyctl-0008'; title = '代理控制台'; titleEn = 'Proxy Console'
  desc = '演示控制器代理控制指令（示例只记录日志不真正启停），扫描节点演示 URL 改写。'
  descEn = 'Demo controller proxy control commands (log only) and scan-side URL rewrite.'
  pocName = '代理控制演示'; pocLevel = 'info'; pocDesc = '代理开关与 URL 改写示例'; pocSolution = '无需修复'
  guiLabel = '执行代理指令'
  guiJs = @'
var payload = JSON.stringify({ CommandA: 'ProxyCtl', Data: { action: 'toggle' } });
window.tss.tcp.send('MainGui', 'ProxyCtl', '', '', payload)
  .then(function (r) { log('已发送代理指令: ' + JSON.stringify(r)); window.tss.ui.notify('代理指令已发送（示例插件不真正启停代理）'); })
  .catch(function (e) { log('发送失败: ' + e.message); });
'@
  ctlGo = @'
package main

import (
	"encoding/json"
)

func init() {
	SetInfo("代理控制台", "1.0.0")
	Subscribe("", "", "ProxyCtl")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "ProxyCtl" {
			var req struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal([]byte(msg.Data), &req)
			Log("ProxyCtl 收到指令: " + req.Action + "（示例插件仅记录日志，不真正启停代理）")
			res, _ := json.Marshal(map[string]any{"ok": true, "demo": true, "action": req.Action})
			SendTCP("MainGui", "ProxyCtlResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnMitmHttpRequest
func OnMitmHttpRequest() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnMitmHttpRequest"]}` + "\n")
	var req map[string]any
	readReq(&req)
	urlStr, _ := req["url"].(string)
	writeResp(map[string]any{
		"handled": false,
		"request": map[string]any{"url": urlStr + "#proxyctl-demo"},
	})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-dedupe-0009'; title = '漏洞去重助手'; titleEn = 'Dedupe Helper'
  desc = '统计漏洞列表中去重后的数量（按 VulnHash），帮助判断重复上报。'
  descEn = 'Count deduplicated vulnerabilities by VulnHash to spot duplicate reports.'
  pocName = '漏洞去重统计'; pocLevel = 'info'; pocDesc = '按 VulnHash 去重统计'; pocSolution = '无需修复'
  guiLabel = '统计去重数量'
  guiJs = @'
window.tss.vuln.list({ page: 1, pageSize: 200 }).then(function (res) {
  var list = (res && res.Data && res.Data.data) || [];
  var seen = {};
  var dup = 0;
  list.forEach(function (v) { var h = v.VulnHash || v.vulnHash || v.id; if (seen[h]) dup++; else seen[h] = 1; });
  log('漏洞总数: ' + list.length + '，疑似重复: ' + dup + '，去重后: ' + (list.length - dup));
}).catch(function (e) { log('拉取失败: ' + e.message); });
'@
  ctlGo = @'
package main

func init() {
	SetInfo("漏洞去重助手", "1.0.0")
	Subscribe("", "", "Dedupe")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Dedupe" {
			res := Command("GetVulnList", `{"page":1,"pageSize":200}`)
			Log("Dedupe 查询完成")
			SendTCP("MainGui", "DedupeResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_OnTaskFilterVulns
func OnTaskFilterVulns() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnTaskFilterVulns"]}` + "\n")
	writeResp(map[string]any{"handled": true, "filterIds": []string{"vuln-dedupe-demo-0001"}})
}

func main() {}
'@
}

$plugins += @{
  uuid = 'plugin-healthcheck-0010'; title = '健康检查'; titleEn = 'Health Check'
  desc = '一键健康检查：控制器返回运行状态与时间，GUI 弹窗提示结果。'
  descEn = 'One-click health check: controller returns status & time, GUI alerts the result.'
  pocName = '链路健康检查'; pocLevel = 'info'; pocDesc = '控制器/扫描节点链路健康探测'; pocSolution = '无需修复'
  guiLabel = '执行健康检查'
  guiJs = @'
var payload = JSON.stringify({ CommandA: 'Health', Data: {} });
window.tss.tcp.send('MainGui', 'Health', '', '', payload)
  .then(function (r) { log('已发送健康检查: ' + JSON.stringify(r)); })
  .catch(function (e) { log('发送失败: ' + e.message); });
window.tss.tcp.subscribe('HealthResult', function (c1, c2, c3, c4, src, data) {
  log('健康检查结果: ' + String(data));
  window.tss.ui.alert('健康检查', String(data));
});
'@
  ctlGo = @'
package main

import (
	"encoding/json"
	"time"
)

func init() {
	SetInfo("健康检查", "1.0.0")
	Subscribe("", "", "Health")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Health" {
			res, _ := json.Marshal(map[string]any{
				"ok":    true,
				"now":   time.Now().Format("2006-01-02 15:04:05"),
				"alive": true,
			})
			SendTCP("MainGui", "HealthResult", msg.Command4, "", string(res))
			return true
		}
		return false
	})
}
'@
  scanGo = @'
package main

import (
	"encoding/json"
	"io"
	"os"
)

func readReq(v any) { data, _ := io.ReadAll(os.Stdin); _ = json.Unmarshal(data, v) }
func writeResp(resp any) { b, _ := json.Marshal(resp); os.Stdout.WriteString("[RESP] " + string(b) + "\n") }

//go:wasmexport 应用_Init
func OnInit() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_Init"]}` + "\n")
	writeResp(map[string]any{"handled": false, "alive": true})
}

func main() {}
'@
}

# ============================================================
# 执行生成
# ============================================================
if (Test-Path $TmpBase) { Remove-Item -Recurse -Force $TmpBase }
New-Item -ItemType Directory -Force -Path $TmpBase | Out-Null

foreach ($p in $plugins) {
  New-PluginPackage $p
}

Remove-Item -Recurse -Force $TmpBase
Write-Host ""
Write-Host ("完成：共生成 " + $plugins.Count + " 个示例插件")
Write-Host ("  源码目录: " + $Root)
Write-Host ("  上传包:   " + $DistDir)
Write-Host ("  控制器加载目录: " + $CopyRoot)
