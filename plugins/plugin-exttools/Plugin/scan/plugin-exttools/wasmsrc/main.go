package main

// ============================================================
// 综合外部调用工具插件 —— 扫描节点 wasm 应用插件（Go wasip1）
//
// 「纯插件」实现：**只用平台公开的插件接口**接入外部扫描器（nuclei / xray / dirsearch …），
// 平台侧没有任何外部工具专属代码（原内置引擎 extToolApp 已删除）。
//
// 2026-09-27 重设计（按用户反馈，**不考虑旧配置兼容**）：
//   - 流量重放代理 / 结果默认等级 / 漏洞上报名称 一律**改成工具级**（原来是全局一个代理与一个等级）：
//     只有需要重放的工具才收包，每个工具的报告能带自己的名字与等级；
//   - 新增 {port} 占位符：任务启动时**为每个进程实例分配一个当前空闲端口**，
//     解决"同一扫描节点并发两个任务都绑 127.0.0.1:1800 → 后者起不来 + 结果无法区分任务"；
//   - 状态文件**按任务隔离**（data/exttools-state-<taskIde>.json）：并发任务互不覆盖；
//   - 有重放代理的工具**先启动**，并在任务启动阶段做**就绪探测**（先监听、后重放）；
//   - 结果上报名称可配置（工具级 + 结果文件级），默认仍用结果文件名；
//   - 新增 {sec_proxy} 占位符：任务「安全测试代理设置」里配的上游代理（外部工具要与任务扫描
//     走同一个上游代理时直接引用，不用在插件里再配一遍）；
//   - 新增运行状态上报（通用 PluginStatusReport 接口）：GUI 插件页展示**各扫描节点各工具运行状况**。
//
// 用到的平台公开接口（env 宿主模块；新增能力见 ARCHITECTURE.md 插件章节）：
//   app_config        读插件配置（GUI 插件页保存 → 控制器 → 下发节点）
//   app_task_env      任务级环境事实（目标清单文件/结果目录/工具目录/python/java…）
//   app_node_info     本节点信息（含 pluginId/nodeUuid，状态上报用）
//   app_free_port     分配一个当前空闲的本地端口（{port} 占位符 / 重放代理端口）
//   app_spawn_tool    按命令模板拉起插件自带工具进程（key 支持一工具多进程）
//   app_stop_tool     停止本插件拉起的进程（任务收口）
//   app_tool_status   进程存活状态（收口等待 + 运行状况上报）
//   app_http_request  本机回环 HTTP（重放代理就绪探测）
//   app_http_replay   经重放代理把任务数据包喂给 xray 等被动分析器（async）
//   app_list_dir      列目录（收集结果文件、枚举各任务状态文件）
//   app_read_file     读文件内容（沙箱内相对路径）
//   app_write_file    跨钩子状态外化
//   app_send_tcp_json 上报漏洞（SaveScanVuln）与运行状态（PluginStatusReport）
//   app_log           调试日志
//
// 钩子：
//   应用_OnTaskStart  有重放代理的工具优先启动 → 逐进程拉起（占位符展开，含 {port}）
//                     → 就绪探测（先监听后重放）→ 上报运行状态
//   应用_OnTaskPacket 把数据包经**本任务各「配了重放代理」的工具**分别重放（未配置的不发）
//   应用_OnTaskEnd    drain：等自退进程退出（或 FinishWait 超时）→ 收集结果文件上报；
//                     close：关闭所有未保留进程、清本任务状态
//
// 命令模板占位符（18 个，GUI 页有同款说明表）：
//   {task_id} 任务Ide   {task_name} 任务名   {node_id} 节点UUID   {node_name} 节点名
//   {domain} 主域名     {target_url} 首个URL {domains_file} 域名清单
//   {urls_file} URL清单 {output_dir} 结果目录 {tools_dir} 工具目录  {plugin_dir} 插件目录
//   {python} python     {java} java          {proxy} 本工具重放代理
//   {sec_proxy} 任务安全测试代理（任务设置里配的那个上游代理，未配置为空）
//   {seq} 进程序号      {port} 本进程空闲端口   {timestamp} 启动时间戳（20060102-150405）
//
// 结果收集：每个工具进程可配置若干「结果文件相对路径」（相对 {output_dir}，支持占位符），
// 并单独指定渲染方式（自动/html/md/纯文本）、等级与「漏洞上报名称」；未配置任何相对路径时
// 回退——收集 {output_dir} 下每个内容非空文件（按扩展名自动渲染）。
//
// 构建（★ 必须 -buildmode=c-shared：宿主清空自动 _start、改调 _initialize 初始化 Go 运行时
// 后再直调 应用_* 导出钩子。普通命令模块产物只有 _start、没有 _initialize，加载后所有钩子
// 一调用即 "wasm export ... not initialized"）：
//
//	GOWORK=off GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o ../build/plugin-exttools.wasm .
//
//tss:buildmode c-shared
// ============================================================

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"
)

// ---- 平台宿主接口（env 模块）----

//go:wasmimport env app_log
func hostLog(msg string)

//go:wasmimport env app_config
func hostConfig(key string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_task_env
func hostTaskEnv(taskIde string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_node_info
func hostNodeInfo(out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_free_port
func hostFreePort(out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_spawn_tool
func hostSpawnTool(tool, runtimeName, argsJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_stop_tool
func hostStopTool(tool string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_tool_status
func hostToolStatus(tool string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_http_request
func hostHTTPRequest(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_http_replay
func hostHTTPReplay(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_list_dir
func hostListDir(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_read_file
func hostReadFile(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_write_file
func hostWriteFile(path string, data unsafe.Pointer, dataLen uint32, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env app_send_tcp_json
func hostSendTcpJson(cmd1, cmd2, cmd3, cmd4, commandA, dataJSON string)

//go:wasmimport env app_set_timeout
func hostSetTimeout(ms uint32)

// ---- 平台调用辅助 ----

const callBufSize = 256 * 1024

// readBigBuf 结果文件读取缓冲（app_read_file 单文件上限 4MB → base64 约 5.6MB）
var readBigBuf [6 << 20]byte

// callHost 调用「单 string 入参」的宿主函数，返回其写入 out 缓冲的文本
func callHost(fn func(string, unsafe.Pointer, uint32) uint32, in string) string {
	var buf [callBufSize]byte
	n := fn(in, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

// callHostOut 调用「无入参、只回写」的宿主函数（app_node_info / app_free_port）
func callHostOut(fn func(unsafe.Pointer, uint32) uint32) string {
	var buf [callBufSize]byte
	n := fn(unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

func cfgStr(key string) string {
	return callHost(hostConfig, key)
}

func cfgBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(cfgStr(key)))
	if v == "" {
		return def
	}
	return v == "true" || v == "1" || v == "yes"
}

// ---- stdin/stdout 行协议（与宿主 invokeHook 约定）----

func readReq(v any) {
	data, _ := io.ReadAll(os.Stdin)
	_ = json.Unmarshal(data, v)
}

func writeResp(resp any) {
	b, _ := json.Marshal(resp)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

func logf(format string, a ...any) {
	hostLog(fmt.Sprintf(format, a...))
}

// toSlash 统一路径分隔符为 / （宿主在 Windows 下发的是反斜杠绝对路径）
func toSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

// splitRelAfter 剥掉 root 前缀返回相对部分（两侧都已 toSlash；ok=false 表示不在 root 下）
func splitRelAfter(path, root string) (string, bool) {
	path, root = toSlash(strings.TrimSpace(path)), toSlash(strings.TrimSpace(root))
	if root == "" {
		return "", false
	}
	if path == root {
		return "", true
	}
	sep := "/"
	if strings.HasSuffix(root, "/") {
		sep = ""
	}
	if strings.HasPrefix(path, root+sep) {
		return path[len(root+sep):], true
	}
	return "", false
}

// sanitizeSeg 把任务 Ide 变成安全的文件名片段（状态文件名用；只保留字母数字与 _-）
func sanitizeSeg(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "unknown"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return string(out)
}

// ---- 插件配置（plugin.config.json 键）----
// Enabled    总开关（扁平键）
// ConfigJson 其余配置整包 JSON（GUI 插件页序列化；SavePluginConfig 是扁平键值模型）
//
// 2026-09-27 起的结构（工具级代理/等级/漏洞名；不考虑旧配置兼容）：
//   {
//     "Processes": [ { ...工具级字段..., "ReplayProxy": "http://127.0.0.1:{port}",
//                      "ResultRank": "3", "VulnName": "Xray 被动扫描",
//                      "Results": [ {"Path","RenderMode","Rank","VulnName"} ] } ],
//     "FinishWait": 600,       // 任务收口等待上限（秒）
//     "ProxyReadyWait": 10     // 有重放代理的工具启动后就绪等待上限（秒）
//   }

// extResultCfg 单个结果文件配置
type extResultCfg struct {
	Path       string `json:"Path"`       // 结果文件相对路径（相对 {output_dir}，支持占位符）
	RenderMode string `json:"RenderMode"` // auto/html/md/text（auto=按扩展名）
	Rank       string `json:"Rank"`       // ""=跟随工具默认等级
	VulnName   string `json:"VulnName"`   // ""=跟随工具漏洞上报名称
	VulnNameEn string `json:"VulnNameEn"` // 英文界面的上报名称（""=跟随工具英文名；都空则用结果文件名）
}

// extProcCfg 单个外部工具配置
type extProcCfg struct {
	Name        string         `json:"Name"`
	Command     string         `json:"Command"`
	Count       int            `json:"Count"`
	Python      bool           `json:"Python"`
	KeepAlive   bool           `json:"KeepAlive"`
	Enabled     bool           `json:"Enabled"`
	RunMode     string         `json:"RunMode"`     // exit=跑完自退 / resident=常驻
	WorkDir     string         `json:"WorkDir"`
	TimeoutSec  int            `json:"TimeoutSec"`
	EnvLines    string         `json:"EnvLines"`
	ReplayProxy string         `json:"ReplayProxy"` // 该工具的流量重放代理（空=本工具不接收任务流量）
	ResultRank  string         `json:"ResultRank"`  // 该工具结果默认等级（""=中危 3）
	VulnName    string         `json:"VulnName"`    // 漏洞上报名称（""=用结果文件名）
	VulnNameEn  string         `json:"VulnNameEn"`  // 英文界面的漏洞上报名称（""=跟随中文名；都空则用结果文件名）
	VulnDesc    string         `json:"VulnDesc"`    // 漏洞描述（""=用结果文件内容原文，2026-09-27）
	VulnDescEn  string         `json:"VulnDescEn"`  // 英文界面的漏洞描述（""=跟随中文描述）
	VulnFix     string         `json:"VulnFix"`     // 漏洞修复建议（可空）
	VulnFixEn   string         `json:"VulnFixEn"`   // 英文界面的漏洞修复建议（""=跟随中文）
	Results     []extResultCfg `json:"Results"`
}

// extConfig 插件配置整包
type extConfig struct {
	Processes      []extProcCfg `json:"Processes"`
	FinishWait     int          `json:"FinishWait"`
	ProxyReadyWait int          `json:"ProxyReadyWait"`
}

func loadConfig() *extConfig {
	cfg := &extConfig{FinishWait: 600, ProxyReadyWait: 10}
	if raw := strings.TrimSpace(cfgStr("ConfigJson")); raw != "" {
		_ = json.Unmarshal([]byte(raw), cfg)
	}
	if cfg.FinishWait <= 0 {
		cfg.FinishWait = 600
	}
	if cfg.FinishWait > 1800 {
		cfg.FinishWait = 1800
	}
	if cfg.ProxyReadyWait < 0 {
		cfg.ProxyReadyWait = 0
	}
	if cfg.ProxyReadyWait > 60 {
		cfg.ProxyReadyWait = 60
	}
	return cfg
}

// normalizedRank 等级取值收敛（非法值返回空串=跟随默认）
func normalizedRank(rank string) string {
	rank = strings.TrimSpace(rank)
	switch rank {
	case "1", "2", "3", "4":
		return rank
	}
	return ""
}

// ---- 任务环境（app_task_env 返回）----

type taskEnv struct {
	TaskIde      string `json:"taskIde"`
	TaskName     string `json:"taskName"`
	NodeUuid     string `json:"nodeUuid"`
	NodeName     string `json:"nodeName"`
	Domain       string `json:"domain"`
	TargetURL    string `json:"targetUrl"`
	DomainsFile  string `json:"domainsFile"`
	URLsFile     string `json:"urlsFile"`
	OutputDir    string `json:"outputDir"`
	OutputDirRel string `json:"outputDirRel"`
	PluginDir    string `json:"pluginDir"`
	ToolsDir     string `json:"toolsDir"`
	Python       string `json:"python"`
	Java         string `json:"java"`
	SecTestProxy string `json:"secTestProxy"` // 本任务「安全测试代理设置」地址（未配置为空）
}

func fetchTaskEnv(taskIde string) *taskEnv {
	var env taskEnv
	raw := callHost(hostTaskEnv, taskIde)
	if json.Unmarshal([]byte(raw), &env) != nil {
		return nil
	}
	return &env
}

// nodeInfo app_node_info 返回（状态上报要带 pluginId/nodeUuid）
type nodeInfo struct {
	UUID     string `json:"uuid"`
	NodeName string `json:"nodeName"`
	PluginID string `json:"pluginId"`
}

func fetchNodeInfo() *nodeInfo {
	var info nodeInfo
	if json.Unmarshal([]byte(callHostOut(hostNodeInfo)), &info) != nil {
		return nil
	}
	return &info
}

// ---- 占位符替换（17 个；GUI 页说明表保持同款清单）----

// portAlloc 分配一个空闲端口（宿主 bind:0 后释放；失败返回 0）
func allocPort() int {
	raw := strings.TrimSpace(callHostOut(hostFreePort))
	var resp struct {
		Port  int    `json:"port"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &resp) != nil || resp.Port <= 0 {
		if resp.Error != "" {
			logf("分配空闲端口失败：%s", resp.Error)
		}
		return 0
	}
	return resp.Port
}

// renderVars 一次渲染所需的全部上下文（每进程实例一份：{seq}/{port} 是实例级的）
type renderVars struct {
	Env       *taskEnv
	Seq       int
	Port      int
	Proxy     string // 本工具的（已展开 {port} 的）重放代理
	Timestamp string
}

func newRenderVars(env *taskEnv, seq, port int, proxy string) *renderVars {
	return &renderVars{Env: env, Seq: seq, Port: port, Proxy: proxy, Timestamp: time.Now().Format("20060102-150405")}
}

func (v *renderVars) replace(tpl string) string {
	env := v.Env
	port := ""
	if v.Port > 0 {
		port = strconv.Itoa(v.Port)
	}
	r := strings.NewReplacer(
		"{task_id}", env.TaskIde,
		"{task_name}", env.TaskName,
		"{node_id}", env.NodeUuid,
		"{node_name}", env.NodeName,
		"{domain}", env.Domain,
		"{target_url}", env.TargetURL,
		"{domains_file}", env.DomainsFile,
		"{urls_file}", env.URLsFile,
		"{output_dir}", env.OutputDir,
		"{tools_dir}", env.ToolsDir,
		"{plugin_dir}", env.PluginDir,
		"{python}", env.Python,
		"{java}", env.Java,
		"{sec_proxy}", env.SecTestProxy,
		"{proxy}", strings.TrimSpace(v.Proxy),
		"{seq}", strconv.Itoa(v.Seq),
		"{port}", port,
		"{timestamp}", v.Timestamp,
	)
	return r.Replace(tpl)
}

// needsPort 该工具的某实例是否需要分配端口（命令/工作目录/环境变量/重放代理里出现 {port}）
func needsPort(p *extProcCfg) bool {
	return strings.Contains(p.Command, "{port}") ||
		strings.Contains(p.WorkDir, "{port}") ||
		strings.Contains(p.EnvLines, "{port}") ||
		strings.Contains(p.ReplayProxy, "{port}")
}

// splitCommand 空格分词（支持双引号包裹参数；不经 shell，避免注入面）
func splitCommand(cmdline string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range cmdline {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ' ' && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// ---- 进程拉起计划 ----

type spawnPlan struct {
	Tool       string
	Entry      string
	Runtime    string // "" / python / java
	Args       []string
	Key        string
	Dir        string
	Env        map[string]string
	TimeoutSec int
}

// mapCommandToSpawn 把替换后的命令行映射到 app_spawn_tool 模型：
// 首个 token 必须指向插件 tools/ 目录内的工具（{tools_dir}/<tool>/<entry> 形态）；
// {python} 开头（或勾选 python 脚本）时 runtime=python，由宿主前置环境 python。
func mapCommandToSpawn(env *taskEnv, parts []string, pythonFlag bool, key string) (*spawnPlan, error) {
	if len(parts) == 0 {
		return nil, fmt.Errorf("命令为空")
	}
	runtimeName := ""
	entry := parts[0]
	args := parts[1:]
	switch {
	case strings.EqualFold(toSlash(entry), toSlash(env.Python)):
		// 命令以 {python} 开头：下一个 token 才是脚本入口
		runtimeName = "python"
		if len(parts) < 2 {
			return nil, fmt.Errorf("{python} 后缺少脚本路径")
		}
		entry = parts[1]
		args = parts[2:]
	case pythonFlag:
		runtimeName = "python"
	}
	// 入口必须位于插件 tools/ 目录内（平台白名单同源约束）
	rel := ""
	if r, ok := splitRelAfter(entry, env.ToolsDir); ok {
		rel = r
	} else if r, ok := splitRelAfter(entry, env.PluginDir); ok {
		r = toSlash(r)
		if strings.HasPrefix(r, "tools/") {
			rel = strings.TrimPrefix(r, "tools/")
		}
	} else if !strings.HasPrefix(toSlash(entry), "/") && !strings.Contains(entry, ":") {
		rel = toSlash(entry) // 相对路径按 tools/ 下的相对位置理解
	}
	rel = strings.TrimPrefix(rel, "tools/")
	seg := strings.Split(rel, "/")
	if len(seg) < 2 || seg[0] == "" || seg[0] == ".." || strings.Contains(rel, "..") {
		return nil, fmt.Errorf("工具必须在插件 tools/<工具名>/ 目录内（{tools_dir} 引用）: %s", entry)
	}
	plan := &spawnPlan{
		Tool:       seg[0],
		Entry:      strings.Join(seg[1:], "/"),
		Runtime:    runtimeName,
		Args:       args,
		Key:        key,
		TimeoutSec: 0,
	}
	return plan, nil
}

// parseEnvLines "KEY=VALUE" 每行一条（# 开头为注释），返回环境变量表
func parseEnvLines(lines string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(lines, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		if key == "" || strings.ContainsAny(key, " \t") {
			continue
		}
		out[key] = strings.TrimSpace(line[idx+1:])
	}
	return out
}

// ---- 跨钩子状态（**按任务隔离**：data/exttools-state-<taskIde>.json）----
//
// 并发隔离（2026-09-27）：同一个扫描节点同时跑两个任务时，两个任务各写各的状态文件，
// 否则后启动的任务会覆盖前一个任务的进程/结果清单（表现为重放发错端口、结果丢失）。

type procState struct {
	Key       string `json:"key"`
	Tool      string `json:"tool"`
	TaskIde   string `json:"taskIde"`
	Port      int    `json:"port"`
	KeepAlive bool   `json:"keepAlive"`
	Resident  bool   `json:"resident"`
	Proxy     string `json:"proxy"` // 该进程所属工具的（已展开）重放代理；空=不重放
}

type resultFile struct {
	Rel        string `json:"rel"`        // 相对插件目录（app_read_file 用）
	Label      string `json:"label"`      // 来源工具名（日志/摘要用）
	RenderMode string `json:"renderMode"` // auto/html/md/text
	Rank       string `json:"rank"`       // ""=工具默认
	VulnName   string `json:"vulnName"`   // ""=用结果文件名
	VulnNameEn string `json:"vulnNameEn"` // 英文界面上报名称（""=跟随工具英文名/中文名）
	VulnDesc   string `json:"vulnDesc"`   // 漏洞描述（""=用结果文件内容原文，2026-09-27）
	VulnDescEn string `json:"vulnDescEn"` // 英文界面漏洞描述（""=跟随中文）
	VulnFix    string `json:"vulnFix"`    // 漏洞修复建议（可空）
	VulnFixEn  string `json:"vulnFixEn"`  // 英文界面修复建议（""=跟随中文）
}

type extState struct {
	TaskIde      string       `json:"taskIde"`
	StartedAt    int64        `json:"startedAt"`
	OutputDirRel string       `json:"outputDirRel"`
	FinishWait   int          `json:"finishWait"`
	Procs        []procState  `json:"procs"`
	Results      []resultFile `json:"results"`
	Collected    bool         `json:"collected"`
}

const stateDir = "data"

func stateFileOf(taskIde string) string {
	return stateDir + "/exttools-state-" + sanitizeSeg(taskIde) + ".json"
}

// loadState 读本任务状态；不存在/损坏/空（任务已收尾清空）都返回 nil
func loadState(taskIde string) *extState {
	raw := callHost(hostReadFile, stateFileOf(taskIde))
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	// app_read_file 返回 JSON 信封 {ok,data(base64)}；直接解析失败时按裸内容兜底
	var env struct {
		OK   bool   `json:"ok"`
		Data string `json:"data"`
	}
	content := raw
	if json.Unmarshal([]byte(raw), &env) == nil && env.Data != "" {
		if b, err := base64.StdEncoding.DecodeString(env.Data); err == nil {
			content = string(b)
		}
	}
	var st extState
	if json.Unmarshal([]byte(content), &st) != nil || strings.TrimSpace(st.TaskIde) == "" {
		return nil
	}
	return &st
}

func saveState(st *extState) {
	b, _ := json.Marshal(st)
	var buf [callBufSize]byte
	hostWriteFile(stateFileOf(st.TaskIde), unsafe.Pointer(&b[0]), uint32(len(b)), unsafe.Pointer(&buf[0]), uint32(len(buf)))
}

// clearState 清空本任务状态（写 {} —— 宿主没提供删除文件接口；loadState 按空处理）
func clearState(taskIde string) {
	empty := []byte("{}")
	var buf [callBufSize]byte
	hostWriteFile(stateFileOf(taskIde), unsafe.Pointer(&empty[0]), uint32(len(empty)), unsafe.Pointer(&buf[0]), uint32(len(buf)))
}

// listStateFiles 列出全部任务状态文件（运行状况上报要汇总所有在跑任务）
func listStateFiles() []string {
	entries, ok := listDir(stateDir)
	if !ok {
		return nil
	}
	out := make([]string, 0, 4)
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		if strings.HasPrefix(e.Name, "exttools-state-") && strings.HasSuffix(e.Name, ".json") {
			out = append(out, stateDir+"/"+e.Name)
		}
	}
	sort.Strings(out)
	return out
}

// readFileText 读取沙箱内文件文本（解 app_read_file 的 base64 信封）
func readFileText(rel string) (string, bool) {
	raw := callHost(hostReadFile, rel)
	if strings.TrimSpace(raw) == "" {
		return "", false
	}
	var env struct {
		OK    bool   `json:"ok"`
		Data  string `json:"data"`
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &env) != nil || !env.OK {
		return "", false
	}
	b, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// ---- 漏洞上报（SaveScanVuln，与 POC 扫描同一入库通道）----

type requestData struct {
	RequestID    string `json:"RequestID"`
	Index        int    `json:"Index"`
	RequestData  string `json:"RequestData"`
	ResponseData string `json:"ResponseData"`
	SourceTag    string `json:"SourceTag"`
}

// vulnLangText 单一语言下的漏洞文案（与平台 VulnLangText 逐字镜像：JSON 键为大驼峰）
type vulnLangText struct {
	Name        string `json:"Name"`
	Description string `json:"Description"`
	Solution    string `json:"Solution"`
}

type vulnerabilityDetail struct {
	VulnIde           string                   `json:"VulnIde"`
	TaskIde           string                   `json:"TaskIde"`
	VulnHash          string                   `json:"VulnHash"`
	VulnID            string                   `json:"VulnID"`
	VulnName          string                   `json:"VulnName"`
	Rank              string                   `json:"Rank"`
	CurrentRank       string                   `json:"CurrentRank"`
	URL               string                   `json:"URL"`
	HttpMethod        string                   `json:"HttpMethod"`
	IssueDescription  string                   `json:"IssueDescription"`
	FixRecommendation string                   `json:"FixRecommendation"`
	RenderMode        string                   `json:"RenderMode"` // html/md/text；空=纯文本（GUI 漏洞详情按此渲染）
	// 多语言文本快照（2026-09-27）：漏洞名中英各一份，GUI 按查看者界面语言渲染
	DefaultLanguage string                  `json:"DefaultLanguage,omitempty"`
	Languages       map[string]vulnLangText `json:"Languages,omitempty"`
	Requests        []requestData           `json:"Requests"`
}

func randomHex8() string {
	return fmt.Sprintf("%08x%08x", time.Now().UnixNano(), time.Now().UnixNano()<<17)
}

// reportFinding 上报一条外部工具结果。hash 里带工具名：同一任务下不同工具即使
// 漏洞名相同也不互相去重（工具级粒度是本插件的结果归属单位）。
//
// 多语言（2026-09-27）：名称/描述/修复建议中英各一份随明细入库（Languages 快照 +
// DefaultLanguage=cn），英文界面直接展示英文文本；英文留空回退中文。
// 描述留空回退结果文件内容原文（content）；TextsSource 不打 template 标记——
// 外部工具结果不是模板库漏洞，上报文本即最终展示文本（GUI 详情按 RenderMode 渲染 content 原文不受影响）。
func reportFinding(taskIde, toolName, vulnName, vulnNameEn, content, renderMode, rank, vulnDesc, vulnDescEn, vulnFix, vulnFixEn string) {
	if rank == "" {
		rank = "3"
	}
	if strings.TrimSpace(vulnName) == "" {
		vulnName = "外部工具结果"
	}
	if strings.TrimSpace(vulnNameEn) == "" {
		// 中文名是默认值（用户没填）时给英文默认值；用户填了中文名则原样回退（不自作翻译）
		if vulnName == "外部工具结果" {
			vulnNameEn = "External tool result"
		} else {
			vulnNameEn = vulnName
		}
	}
	sum := sha1.Sum([]byte(taskIde + "|" + toolName + "|" + vulnName + "|" + renderMode))
	desc := strings.TrimSpace(vulnDesc)
	descEn := strings.TrimSpace(vulnDescEn)
	if descEn == "" {
		descEn = desc
	}
	vuln := vulnerabilityDetail{
		VulnIde:          "vuln-" + randomHex8(),
		TaskIde:          taskIde,
		VulnHash:         "exttool-" + hex.EncodeToString(sum[:8]),
		VulnID:           "exttool",
		VulnName:         vulnName,
		Rank:             rank,
		CurrentRank:      rank,
		IssueDescription: content,
		RenderMode:       renderMode,
		DefaultLanguage:  "cn",
		Languages: map[string]vulnLangText{
			"cn": {Name: vulnName, Description: firstNonEmpty(desc, content), Solution: vulnFix},
			"en": {Name: vulnNameEn, Description: firstNonEmpty(descEn, content), Solution: vulnFixEn},
		},
		Requests: []requestData{},
	}
	b, _ := json.Marshal(vuln)
	hostSendTcpJson("scan", "SaveScanVuln", "", "", "SaveScanVuln", string(b))
}

// renderModeOf 按扩展名判定渲染方式（auto 模式与历史行为一致）
func renderModeOf(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".html"), strings.HasSuffix(lower, ".htm"):
		return "html"
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".markdown"):
		return "md"
	}
	return "text"
}

// ---- 结果收集 ----

type dirEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"`
	IsDir   bool   `json:"isDir"`
}

func listDir(rel string) ([]dirEntry, bool) {
	raw := callHost(hostListDir, rel)
	var resp struct {
		OK      bool       `json:"ok"`
		Entries []dirEntry `json:"entries"`
		Error   string     `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &resp) != nil || !resp.OK {
		return nil, false
	}
	return resp.Entries, true
}

// readFileResult 读取结果文件（沙箱内相对路径）；ok=false / 空内容都视为无结果
func readFileResult(rel string) (string, bool) {
	raw := callHost(hostReadFile, rel)
	var resp struct {
		OK    bool   `json:"ok"`
		Data  string `json:"data"` // base64
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(raw), &resp) != nil || !resp.OK || resp.Data == "" {
		return "", false
	}
	data, err := base64.StdEncoding.DecodeString(resp.Data)
	if err != nil {
		return "", false
	}
	content := string(data)
	if strings.TrimSpace(content) == "" {
		return "", false // 空文件不算漏洞（用户明确要求）
	}
	if len(content) > 4<<20 {
		content = content[:4<<20]
	}
	return content, true
}

// collectResults 收集本任务结果文件并逐条上报；返回上报条数
func collectResults(st *extState) int {
	count := 0
	report := func(rel, label, renderMode, rank, vulnName, vulnNameEn, vulnDesc, vulnDescEn, vulnFix, vulnFixEn string) {
		content, ok := readFileResult(rel)
		if !ok {
			return
		}
		name := toSlash(rel)
		if idx := strings.LastIndex(name, "/"); idx >= 0 {
			name = name[idx+1:]
		}
		if dot := strings.LastIndex(name, "."); dot > 0 {
			name = name[:dot]
		}
		// 漏洞上报名称：结果文件级 > 工具级 > 结果文件名（2026-09-27 新增可配置项）
		// 英文名同理：结果文件级 > 工具级 > 中文名（reportFinding 里兜底）
		if strings.TrimSpace(vulnName) != "" {
			name = strings.TrimSpace(vulnName)
		}
		if renderMode == "" || renderMode == "auto" {
			renderMode = renderModeOf(rel)
		}
		reportFinding(st.TaskIde, label, name, strings.TrimSpace(vulnNameEn),
			content, renderMode, rank,
			strings.TrimSpace(vulnDesc), strings.TrimSpace(vulnDescEn), strings.TrimSpace(vulnFix), strings.TrimSpace(vulnFixEn))
		count++
	}

	if len(st.Results) > 0 {
		// 相对路径模式：每个工具声明的结果文件逐个收集
		for _, rf := range st.Results {
			if strings.TrimSpace(rf.Rel) == "" {
				continue
			}
			report(rf.Rel, rf.Label, rf.RenderMode, rf.Rank, rf.VulnName, rf.VulnNameEn, rf.VulnDesc, rf.VulnDescEn, rf.VulnFix, rf.VulnFixEn)
		}
		return count
	}

	// 回退模式：结果目录下每个内容非空文件 = 一条漏洞（按扩展名自动渲染）
	entries, ok := listDir(st.OutputDirRel)
	if !ok {
		return 0
	}
	for _, e := range entries {
		if e.IsDir || e.Size == 0 {
			continue
		}
		if strings.HasPrefix(e.Name, "targets-") {
			continue // 目标清单文件不算漏洞
		}
		if e.ModTime > 0 && e.ModTime+60 < st.StartedAt {
			continue // 同任务重跑的旧文件（本次启动前已存在）不重复收集
		}
		report(st.OutputDirRel+"/"+e.Name, "output_dir", "auto", "", "", "", "", "", "", "")
	}
	return count
}

// ---- 运行状态上报（通用 PluginStatusReport：GUI 插件页展示各扫描节点各工具运行状况）----

type statusProc struct {
	Tool        string `json:"tool"`
	Key         string `json:"key"`
	TaskIde     string `json:"taskIde"`
	Port        int    `json:"port"`
	Pid         int    `json:"pid"`
	Running     bool   `json:"running"`
	KeepAlive   bool   `json:"keepAlive"`
	Resident    bool   `json:"resident"`
	ReplayProxy string `json:"replayProxy"`
	StartedAt   int64  `json:"startedAt"`
}

type statusTool struct {
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Count       int    `json:"count"`
	RunMode     string `json:"runMode"`
	KeepAlive   bool   `json:"keepAlive"`
	ReplayProxy string `json:"replayProxy"`
	ResultRank  string `json:"resultRank"`
	VulnName    string `json:"vulnName"`
	VulnNameEn  string `json:"vulnNameEn"`
}

// firstNonEmpty 取第一个非空值（多语言名称的级联回退用）
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// collectStatus 汇总运行状况：进程存活取自 app_tool_status（宿主真值），
// 任务归属/端口/重放代理取自各任务状态文件；两者按 key 合并。
func collectStatus(cfg *extConfig) map[string]any {
	// 状态文件里的元信息（key → 元信息）
	meta := map[string]procState{}
	for _, f := range listStateFiles() {
		content, ok := readFileText(f)
		if !ok {
			continue
		}
		var st extState
		if json.Unmarshal([]byte(content), &st) != nil {
			continue
		}
		for _, p := range st.Procs {
			if p.Key != "" {
				meta[p.Key] = p
			}
		}
	}
	// 宿主真值：本插件的全部工具进程
	var status struct {
		Running int `json:"running"`
		Exited  int `json:"exited"`
		List    []struct {
			Key       string `json:"key"`
			Tool      string `json:"tool"`
			Pid       int    `json:"pid"`
			Running   bool   `json:"running"`
			StartedAt int64  `json:"startedAt"`
		} `json:"list"`
	}
	_ = json.Unmarshal([]byte(callHost(hostToolStatus, "")), &status)

	procs := make([]statusProc, 0, len(status.List))
	for _, ps := range status.List {
		item := statusProc{Tool: ps.Tool, Key: ps.Key, Pid: ps.Pid, Running: ps.Running, StartedAt: ps.StartedAt}
		if m, ok := meta[ps.Key]; ok {
			item.TaskIde = m.TaskIde
			item.Port = m.Port
			item.KeepAlive = m.KeepAlive
			item.Resident = m.Resident
			item.ReplayProxy = m.Proxy
		}
		procs = append(procs, item)
	}
	tools := make([]statusTool, 0, len(cfg.Processes))
	for i := range cfg.Processes {
		p := &cfg.Processes[i]
		tools = append(tools, statusTool{
			Name: p.Name, Enabled: p.Enabled, Count: p.Count, RunMode: p.RunMode,
			KeepAlive: p.KeepAlive, ReplayProxy: p.ReplayProxy,
			ResultRank: normalizedRank(p.ResultRank), VulnName: p.VulnName, VulnNameEn: p.VulnNameEn,
		})
	}
	return map[string]any{
		"enabled":    cfgBool("Enabled", false),
		"updatedAt":  time.Now().Format("2006-01-02 15:04:05"),
		"running":    status.Running,
		"exited":     status.Exited,
		"tasks":      len(listStateFiles()),
		"tools":      tools,
		"processes":  procs,
		"stateFiles": len(listStateFiles()),
	}
}

// lastStatusUnix 上次状态上报时间（节流；0=立即）
var lastStatusUnix int64

// reportStatus 上报运行状态快照（force=true 绕过节流）。platformId/nodeUuid 由 app_node_info 提供。
func reportStatus(force bool) {
	now := time.Now().Unix()
	if !force && now-lastStatusUnix < 3 {
		return
	}
	lastStatusUnix = now
	info := fetchNodeInfo()
	if info == nil || info.PluginID == "" || info.UUID == "" {
		return // 上报是尽力而为：拿不到身份就跳过（否则控制器会按无效丢弃）
	}
	payload, _ := json.Marshal(map[string]any{
		"pluginId": info.PluginID,
		"nodeUuid": info.UUID,
		"nodeName": info.NodeName,
		"data":     collectStatus(loadConfig()),
	})
	hostSendTcpJson("scan", "PluginStatusReport", "", "", "PluginStatusReport", string(payload))
}

// ---- 重放代理就绪探测（先监听、后重放）----

// proxyHostPort 从代理地址解析 host:port（解析失败返回空）
func proxyHostPort(raw string) (string, int) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", 0
	}
	port := 80
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			port = n
		}
	}
	return u.Hostname(), port
}

// probeOnce 对 host:port 发一次 HTTP GET（app_http_request 仅允许回环地址）；
// 拿到任何 HTTP 响应即视为已监听（4xx/5xx 也算，说明端口上确实有服务）。
func probeOnce(host string, port int) bool {
	if port <= 0 {
		return false
	}
	req, _ := json.Marshal(map[string]any{
		"method": "GET", "url": fmt.Sprintf("http://%s:%d/", host, port), "timeoutMs": 1500,
	})
	var resp struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal([]byte(callHost(hostHTTPRequest, string(req))), &resp) != nil {
		return false
	}
	return resp.Status > 0
}

// waitProxyReady 等代理监听就绪（预算 budgetSec 秒，500ms 一次）；
// 超时只是记日志继续——工具可能是非常规 HTTP 端口，不能因为探不到就不放行扫描。
func waitProxyReady(host string, port, budgetSec int) bool {
	if port <= 0 || budgetSec <= 0 {
		return false
	}
	deadline := time.Now().Add(time.Duration(budgetSec) * time.Second)
	for {
		if probeOnce(host, port) {
			return true
		}
		if time.Now().After(deadline) {
			logf("重放代理 %s:%d 在 %ds 内未探测到监听，仍继续（可能是非 HTTP 端口）", host, port, budgetSec)
			return false
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// ---- 钩子实现 ----

//go:wasmexport 应用_Init
func OnInit() {
	// 枚举插件自带工具目录，逐个声明（GUI 授权弹窗按这份清单逐工具确认）
	tools := make([]map[string]string, 0, 8)
	if entries, ok := listDir("tools"); ok {
		for _, e := range entries {
			if e.IsDir && e.Name != "" {
				tools = append(tools, map[string]string{"name": e.Name, "runtime": ""})
			}
		}
	}
	initOut := map[string]any{
		"capabilities": []string{
			"应用_OnTaskStart", "应用_OnTaskPacket", "应用_OnTaskEnd",
			"tools.exec", "fs.read", "fs.write", "tcp.send_json",
		},
		"tools": tools,
	}
	b, _ := json.Marshal(initOut)
	os.Stdout.WriteString("[INIT] " + string(b) + "\n")
	writeResp(map[string]any{"handled": false})
}

// orderedProcIndex 启动顺序：**有重放代理的工具优先**（先监听再重放），其余保持配置顺序
func orderedProcIndex(procs []extProcCfg) []int {
	idx := make([]int, 0, len(procs))
	for i := range procs {
		if procs[i].Enabled && strings.TrimSpace(procs[i].ReplayProxy) != "" {
			idx = append(idx, i)
		}
	}
	for i := range procs {
		if !procs[i].Enabled || strings.TrimSpace(procs[i].ReplayProxy) == "" {
			idx = append(idx, i)
		}
	}
	return idx
}

//go:wasmexport 应用_OnTaskStart
func OnTaskStart() {
	hostSetTimeout(120000) // 占位符替换 + 逐进程拉起 + 就绪探测，最多 2 分钟
	var req struct {
		TaskIde string `json:"taskIde"`
	}
	readReq(&req)

	cfg := loadConfig()
	enabled := cfgBool("Enabled", false)
	// 未启用/未配置也要报一次状态：GUI 运行状况页据此显示"未启用/无工具"
	reportStatus(true)
	if !enabled || len(cfg.Processes) == 0 {
		writeResp(map[string]any{"handled": false})
		return
	}
	env := fetchTaskEnv(req.TaskIde)
	if env == nil || env.OutputDir == "" {
		logf("获取任务环境失败，外部工具不启动（taskIde=%s）", req.TaskIde)
		writeResp(map[string]any{"handled": false})
		return
	}

	st := &extState{
		TaskIde:      req.TaskIde,
		StartedAt:    time.Now().Unix(),
		OutputDirRel: env.OutputDirRel,
		FinishWait:   cfg.FinishWait,
		Procs:        []procState{},
		Results:      []resultFile{},
	}

	launched := 0
	seqCounter := 0
	proxyWaits := make([]struct {
		host string
		port int
	}, 0, 4)
	for _, i := range orderedProcIndex(cfg.Processes) {
		p := &cfg.Processes[i]
		if !p.Enabled {
			logf("工具[%s]已禁用，跳过", p.Name)
			continue
		}
		count := p.Count
		if count <= 0 {
			count = 1
		}
		if count > 32 {
			count = 32
		}
		seqCounter++
		toolSeq := seqCounter // 本工具的全局序号（结果路径/日志用）
		// {port}：每个进程实例一个空闲端口（Count>1 时互不相同，避免自身撞端口）
		port := 0
		if needsPort(p) {
			port = allocPort()
			if port == 0 {
				logf("工具[%s]需要端口占位符 {port}，但分配空闲端口失败，跳过", p.Name)
				continue
			}
		}
		// 该工具（第 1 个实例）的重放代理：接口约定的「本工具代理」
		toolVars := newRenderVars(env, 1, port, "")
		toolProxy := strings.TrimSpace(toolVars.replace(p.ReplayProxy))

		for n := 1; n <= count; n++ {
			v := newRenderVars(env, n, port, toolProxy)
			replaced := v.replace(p.Command)
			parts := splitCommand(replaced)
			plan, err := mapCommandToSpawn(env, parts, p.Python, "")
			if err != nil {
				logf("工具[%s] 命令无法映射到工具目录: %v", p.Name, err)
				continue
			}
			// 实例键：tool#本工具序号-实例序号——同工具多实例并存、stop/status 按前缀归组
			key := plan.Tool + "#" + strconv.Itoa(toolSeq) + "-" + strconv.Itoa(n)
			plan.Key = key
			// 工作目录：配置了 WorkDir 用它（已占位符展开），否则结果目录
			plan.Dir = strings.TrimSpace(v.replace(p.WorkDir))
			if plan.Dir == "" {
				plan.Dir = env.OutputDir
			}
			plan.TimeoutSec = p.TimeoutSec
			plan.Env = parseEnvLines(v.replace(p.EnvLines))
			argsJSON, _ := json.Marshal(map[string]any{
				"entry": plan.Entry, "args": plan.Args, "key": plan.Key,
				"dir": plan.Dir, "env": plan.Env, "timeoutSec": plan.TimeoutSec,
			})
			raw := callHost3Spawn(plan.Tool, plan.Runtime, string(argsJSON))
			var resp struct {
				Pid   int    `json:"pid"`
				Key   string `json:"key"`
				Error string `json:"error"`
			}
			if json.Unmarshal([]byte(raw), &resp) != nil || resp.Error != "" {
				errMsg := resp.Error
				if errMsg == "" {
					errMsg = "spawn 返回解析失败"
				}
				logf("工具[%s] 启动失败: %s", p.Name, errMsg)
				continue
			}
			launched++
			st.Procs = append(st.Procs, procState{
				Key: key, Tool: plan.Tool, TaskIde: req.TaskIde, Port: port,
				KeepAlive: p.KeepAlive,
				Resident:  strings.EqualFold(strings.TrimSpace(p.RunMode), "resident"),
				Proxy:     toolProxy,
			})
			logf("工具[%s] 进程已启动 pid=%d key=%s port=%d cwd=%s", p.Name, resp.Pid, key, port, plan.Dir)
		}
		// 收集「重放代理」就绪探测目标（先监听、后重放；预算全局共享）
		if toolProxy != "" {
			if h, pt := proxyHostPort(toolProxy); pt > 0 {
				proxyWaits = append(proxyWaits, struct {
					host string
					port int
				}{h, pt})
			}
		}
		// 结果收集相对路径（占位符在启动时展开并固化——收集阶段 timestamp 等不能再变）
		rankDefault := normalizedRank(p.ResultRank)
		for _, r := range p.Results {
			pth := strings.TrimSpace(toolVars.replace(r.Path))
			if pth == "" {
				continue
			}
			rel := ""
			if rr, ok := splitRelAfter(pth, env.OutputDir); ok {
				rel = rr
			} else if !strings.HasPrefix(toSlash(pth), "/") && !strings.Contains(pth, ":") {
				rel = toSlash(strings.TrimPrefix(toSlash(pth), "./"))
			} else {
				logf("工具[%s] 结果路径必须在 {output_dir} 内，忽略: %s", p.Name, r.Path)
				continue
			}
			if rel == "" || strings.Contains(rel, "..") {
				continue
			}
			renderMode := strings.ToLower(strings.TrimSpace(r.RenderMode))
			if renderMode != "html" && renderMode != "md" && renderMode != "text" {
				renderMode = "auto"
			}
			rank := normalizedRank(r.Rank)
			if rank == "" {
				rank = rankDefault // 工具级默认等级
			}
			st.Results = append(st.Results, resultFile{
				Rel: env.OutputDirRel + "/" + rel, Label: p.Name,
				RenderMode: renderMode, Rank: rank, VulnName: strings.TrimSpace(r.VulnName),
				VulnNameEn: firstNonEmpty(strings.TrimSpace(r.VulnNameEn), strings.TrimSpace(p.VulnNameEn)),
				VulnDesc:   strings.TrimSpace(p.VulnDesc), VulnDescEn: strings.TrimSpace(p.VulnDescEn),
				VulnFix:    strings.TrimSpace(p.VulnFix), VulnFixEn: strings.TrimSpace(p.VulnFixEn),
			})
		}
	}
	// 先监听、后重放：对每个「配了重放代理」的工具做一次有界就绪探测
	if len(proxyWaits) > 0 && cfg.ProxyReadyWait > 0 {
		deadline := time.Now().Add(time.Duration(cfg.ProxyReadyWait) * time.Second)
		for _, w := range proxyWaits {
			budget := int(time.Until(deadline).Seconds())
			if budget <= 0 {
				break
			}
			if waitProxyReady(w.host, w.port, budget) {
				logf("重放代理 %s:%d 已就绪", w.host, w.port)
			}
		}
	}
	saveState(st)
	logf("外部工具插件就绪：启动 %d 个进程，结果目录 %s（相对路径收集 %d 个，其余回退整目录扫描）",
		launched, env.OutputDirRel, len(st.Results))
	reportStatus(true)
	writeResp(map[string]any{"handled": launched > 0})
}

// callHost3Spawn 三 string 入参的宿主调用（spawn）
func callHost3Spawn(tool, runtimeName, argsJSON string) string {
	var buf [callBufSize]byte
	n := hostSpawnTool(tool, runtimeName, argsJSON, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

//go:wasmexport 应用_OnTaskPacket
func OnTaskPacket() {
	hostSetTimeout(30000) // 快进快出：重放转后台，本钩子立即返回
	var req struct {
		TaskIde string `json:"taskIde"`
		Flow    struct {
			Method     string `json:"method"`
			URL        string `json:"url"`
			Domain     string `json:"domain"`
			ReqHeaders string `json:"reqHeaders"`
			ReqBody    string `json:"reqBody"`
		} `json:"flow"`
	}
	readReq(&req)

	cfg := loadConfig()
	if !cfgBool("Enabled", false) || req.Flow.URL == "" || len(cfg.Processes) == 0 {
		writeResp(map[string]any{"handled": false})
		return
	}
	// 只把包发给**本任务里配置了重放代理的工具**：一个任务可能同时跑多个外部工具，
	// 其中只有需要被动分析的那个（比如 xray）才收重放流量（2026-09-27 工具级代理）。
	st := loadState(req.TaskIde)
	if st == nil {
		writeResp(map[string]any{"handled": false})
		return
	}
	proxies := make([]string, 0, 2)
	seen := map[string]bool{}
	for _, p := range st.Procs {
		if strings.TrimSpace(p.Proxy) == "" || seen[p.Proxy] {
			continue
		}
		seen[p.Proxy] = true
		proxies = append(proxies, p.Proxy)
	}
	if len(proxies) == 0 {
		writeResp(map[string]any{"handled": false})
		return
	}

	target := strings.TrimSpace(req.Flow.URL)
	if !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
		target = "http://" + strings.TrimSpace(req.Flow.Domain) + target
	}
	// 还原请求头（Host/Content-Length/Connection 由 HTTP 库接管）
	headers := map[string]string{}
	for _, line := range strings.Split(req.Flow.ReqHeaders, "\n") {
		line = strings.TrimRight(line, "\r")
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		lower := strings.ToLower(name)
		if lower == "host" || lower == "content-length" || lower == "connection" || val == "" {
			continue
		}
		headers[name] = val
	}
	for _, proxy := range proxies {
		replayReq := map[string]any{
			"method":    strings.ToUpper(strings.TrimSpace(req.Flow.Method)),
			"url":       target,
			"headers":   headers,
			"proxy":     proxy,
			"timeoutMs": 30000,
			"async":     true, // 后台发送：绝不阻塞扫描分发循环
		}
		if body := req.Flow.ReqBody; body != "" && len(body) <= 4<<20 {
			replayReq["body"] = body
		}
		reqJSON, _ := json.Marshal(replayReq)
		callHost(hostHTTPReplay, string(reqJSON))
	}
	reportStatus(false)                       // 节流上报运行状况（GUI 轮询能看到进度）
	writeResp(map[string]any{"handled": false}) // 通知型：不拦截数据包
}

//go:wasmexport 应用_OnTaskEnd
func OnTaskEnd() {
	hostSetTimeout(290000) // 接近宿主硬上限（5 分钟）：一轮内完成收割/上报
	var req struct {
		TaskIde   string `json:"taskIde"`
		Cancelled bool   `json:"cancelled"`
		Phase     string `json:"phase"`
	}
	readReq(&req)

	st := loadState(req.TaskIde)
	if st == nil {
		// 本任务没启动过工具（或已收尾）：不参与，交给其它插件
		writeResp(map[string]any{"handled": true, "done": true})
		return
	}

	switch req.Phase {
	case "drain":
		if st.Collected {
			writeResp(map[string]any{"handled": true, "done": true})
			return
		}
		// 等待对象：非保留且非常驻的进程（保留 KeepAlive 与常驻 resident 都不等待）
		waiting := 0
		raw := callHost(hostToolStatus, "")
		var status struct {
			List []struct {
				Key     string `json:"key"`
				Running bool   `json:"running"`
			} `json:"list"`
		}
		_ = json.Unmarshal([]byte(raw), &status)
		waitKeys := map[string]bool{}
		for _, p := range st.Procs {
			if !p.KeepAlive && !p.Resident {
				waitKeys[p.Key] = true
			}
		}
		for _, ps := range status.List {
			if ps.Running && waitKeys[ps.Key] {
				waiting++
			}
		}
		elapsed := time.Now().Unix() - st.StartedAt
		if waiting == 0 || elapsed >= int64(st.FinishWait) {
			count := collectResults(st)
			st.Collected = true
			saveState(st)
			logf("外部工具结果收集完成：上报 %d 条（等待进程 %d，耗时 %ds）", count, waiting, elapsed)
			reportStatus(true)
			writeResp(map[string]any{"handled": true, "done": true})
			return
		}
		logf("仍有 %d 个工具进程未退出，等待宿主下一轮（已等 %ds/%ds）…", waiting, elapsed, st.FinishWait)
		reportStatus(true)
		writeResp(map[string]any{"handled": true, "done": false})
	case "close":
		// 最终清理：关闭所有未保留进程（含常驻型，防 xray 之类无限堆积）；保留 KeepAlive
		stopped := 0
		for _, p := range st.Procs {
			if p.KeepAlive {
				continue
			}
			var buf [callBufSize]byte
			hostStopTool(p.Key, unsafe.Pointer(&buf[0]), uint32(len(buf)))
			stopped++
		}
		reportStatus(true) // 先上报（此时 KeepAlive 进程仍在跑，状态才算得准）
		clearState(req.TaskIde)
		logf("外部工具收尾：已关闭 %d 个进程（KeepAlive 保留除外）", stopped)
		writeResp(map[string]any{"handled": true, "done": true})
	default:
		writeResp(map[string]any{"handled": false, "done": true})
	}
}

func main() {}
