package wasmApp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/linuxMacWin"
	"github.com/TestSecScanClient/scanVuln/wasmScan"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// ============================================================
// 应用插件宿主环境（env 命名空间，app_* 主机函数）
//
// 注入给 WASM 插件的全部能力：
//   - conf.Call 全部回调（扫描节点共 3 个）：
//       app_send_tcp          → conf.Call.SendTcpData
//       app_send_tcp_json     → conf.Call.SendTcpDataJson
//       app_tcp_received_data → conf.Call.TcpServerReceivedData（重注入一条 TCP 数据）
//   - 通用工具：
//       app_log               → 输出调试日志
//       app_call              → 内置工具函数（复用 wasmScan 安全函数表）
//       app_t                 → 语言包文本
//       app_config            → 插件配置
//       app_node_info         → 当前扫描节点信息
//       app_free_port         → 分配一个当前空闲的本地端口（2026-09-27，见下）
//       app_set_timeout       → 动态设置本插件执行超时
//   - 外部工具与任务环境（2026-09-26 插件化改造）：
//       app_exec_tool         → 同步执行插件目录内工具（授权+调度）
//       app_spawn_tool        → 后台拉起插件工具进程（stdout/stderr 落 toollogs）
//       app_stop_tool         → 停止本插件拉起的工具进程
//       app_tool_status       → 本插件进程存活状态（收口等待用）
//       app_http_request      → 本机回环 HTTP（与自启本地服务交互）
//       app_http_replay       → 经代理重放 HTTP 请求（喂给 xray 等被动分析器）
//       app_task_env          → 任务级环境事实（目标清单/结果目录/路径锚点/运行时）
//       app_read_file         → 读文件：相对路径读插件沙箱内；逻辑键/绝对路径需先声明再授权
//       app_write_file        → 写文件（同上；写权限单独授权，默认关闭）
//       app_list_dir          → 列插件沙箱内目录
//       app_crawler_takeover  → 登记/查询「自动化爬虫接管」配置（2026-11-06，内置爬虫读快照）
//
// 文件访问的三段式（2026-10-12）：插件在 fsaccess.json 里**声明**要访问哪些系统文件
// （随包分发、可见可审核）→ 管理员在 GUI 上逐条**授权**（存控制器、下发到节点，默认全关）
// → 宿主在 app_read_file/app_write_file 这里**放行**（唯一出口，放行与拒绝都记审计日志）。
// 硬拒绝（文件系统根、.ssh、私钥、宿主配置目录等）优先于授权，授权了也不放行。
//
// 安全边界（与 wasmScan 一致，防 RCE）：
//   不暴露文件读写、进程/系统命令、DNS/任意网络；HTTP 统一由插件自身的业务钩子处理，
//   或经 app_send_tcp_json 发 TCP 指令让宿主代为执行。
// ============================================================

// hostEnv 一次插件执行的宿主环境（每次执行前 reset 收集器）
type hostEnv struct {
	mu         sync.Mutex
	plugin     *Plugin
	manager    *PluginManager
	logs       []string       // 插件 app_log 输出
	timeout    time.Duration  // 当前执行超时（app_set_timeout 可调整）
	setTimeout func(ms int64) // 超时重置回调（manager watchdog timer 提供）
}

// newHostEnv 创建宿主环境
func newHostEnv(p *Plugin, m *PluginManager) *hostEnv {
	return &hostEnv{plugin: p, manager: m, timeout: m.timeout}
}

// reset 每次执行前重置收集器与默认超时
func (e *hostEnv) reset() {
	e.logs = e.logs[:0]
	e.timeout = e.manager.timeout
}

// registerHostFunctions 注册 env 命名空间全部主机函数（闭包绑定本次执行环境）
func registerHostFunctions(ctx context.Context, r wazero.Runtime, env *hostEnv) error {
	_, err := r.NewHostModuleBuilder("env").
		NewFunctionBuilder().WithFunc(hostLog(env)).Export("app_log").
		NewFunctionBuilder().WithFunc(hostSendTcp(env)).Export("app_send_tcp").
		NewFunctionBuilder().WithFunc(hostSendTcpJson(env)).Export("app_send_tcp_json").
		NewFunctionBuilder().WithFunc(hostTcpReceivedData(env)).Export("app_tcp_received_data").
		NewFunctionBuilder().WithFunc(hostCall(env)).Export("app_call").
		NewFunctionBuilder().WithFunc(hostT(env)).Export("app_t").
		NewFunctionBuilder().WithFunc(hostConfig(env)).Export("app_config").
		NewFunctionBuilder().WithFunc(hostNodeInfo(env)).Export("app_node_info").
		NewFunctionBuilder().WithFunc(hostFreePort(env)).Export("app_free_port").
		NewFunctionBuilder().WithFunc(hostSetTimeout(env)).Export("app_set_timeout").
		NewFunctionBuilder().WithFunc(hostExecTool(env)).Export("app_exec_tool").
		NewFunctionBuilder().WithFunc(hostReadFile(env)).Export("app_read_file").
		NewFunctionBuilder().WithFunc(hostWriteFile(env)).Export("app_write_file").
		// DNS 语义化能力（2026-10-13）：Windows 在注册表、macOS 走 scutil —— 不是文件，
		// 文件接口覆盖不了；跨平台差异留在宿主（linuxMacWin），插件只表达语义。
		NewFunctionBuilder().WithFunc(hostDnsGet(env)).Export("app_dns_get").
		NewFunctionBuilder().WithFunc(hostDnsSet(env)).Export("app_dns_set").
		NewFunctionBuilder().WithFunc(hostSpawnTool(env)).Export("app_spawn_tool").
		NewFunctionBuilder().WithFunc(hostStopTool(env)).Export("app_stop_tool").
		NewFunctionBuilder().WithFunc(hostToolStatus(env)).Export("app_tool_status").
		NewFunctionBuilder().WithFunc(hostHTTPRequest(env)).Export("app_http_request").
		NewFunctionBuilder().WithFunc(hostHTTPReplay(env)).Export("app_http_replay").
		NewFunctionBuilder().WithFunc(hostRegisterFsEntry(env)).Export("app_register_fs_entry").
		NewFunctionBuilder().WithFunc(hostTaskEnv(env)).Export("app_task_env").
		NewFunctionBuilder().WithFunc(hostListDir(env)).Export("app_list_dir").
		// 爬虫接管（2026-11-06）：插件登记「无头浏览器主导爬取」配置的公开扩展点，
		// 内置自动化爬虫每轮开始时读取快照（scanFun/AutoCrawl.go）。登记表随 LoadAll 重建。
		NewFunctionBuilder().WithFunc(hostCrawlerTakeover(env)).Export("app_crawler_takeover").
		Instantiate(ctx)
	return err
}

// ---- app_log：输出调试日志 ----
func hostLog(env *hostEnv) func(ctx context.Context, m api.Module, ptr, length uint32) {
	return func(ctx context.Context, m api.Module, ptr, length uint32) {
		msg := readWasmString(m, ptr, length)
		env.mu.Lock()
		env.logs = append(env.logs, msg)
		env.mu.Unlock()
	}
}

// ---- app_send_tcp：conf.Call.SendTcpData（conn 恒为 nil，按 cmd3 路由） ----
func hostSendTcp(env *hostEnv) func(ctx context.Context, m api.Module, c1p, c1l, c2p, c2l, c3p, c3l, c4p, c4l, dp, dl uint32) {
	return func(ctx context.Context, m api.Module, c1p, c1l, c2p, c2l, c3p, c3l, c4p, c4l, dp, dl uint32) {
		cmd1 := readWasmString(m, c1p, c1l)
		cmd2 := readWasmString(m, c2p, c2l)
		cmd3 := readWasmString(m, c3p, c3l)
		cmd4 := readWasmString(m, c4p, c4l)
		data := readWasmString(m, dp, dl)
		if conf.Call.SendTcpData != nil {
			_ = conf.Call.SendTcpData(nil, cmd1, cmd2, cmd3, cmd4, []byte(data))
		}
	}
}

// ---- app_send_tcp_json：conf.Call.SendTcpDataJson ----
func hostSendTcpJson(env *hostEnv) func(ctx context.Context, m api.Module, c1p, c1l, c2p, c2l, c3p, c3l, c4p, c4l, cap, cql, dp, dl uint32) {
	return func(ctx context.Context, m api.Module, c1p, c1l, c2p, c2l, c3p, c3l, c4p, c4l, cap, cql, dp, dl uint32) {
		cmd1 := readWasmString(m, c1p, c1l)
		cmd2 := readWasmString(m, c2p, c2l)
		cmd3 := readWasmString(m, c3p, c3l)
		cmd4 := readWasmString(m, c4p, c4l)
		commandA := readWasmString(m, cap, cql)
		dataStr := readWasmString(m, dp, dl)
		if conf.Call.SendTcpDataJson != nil {
			var data any
			_ = json.Unmarshal([]byte(dataStr), &data)
			// 插件验证观察点（2026-11-07，见 pluginVerify.go）：验证窗口内盯目标 VulnHash
			// 的 SaveScanVuln 再命中；上报本身照常放行（入库去重，重复无害）
			ObservePluginReport(commandA, data)
			_ = conf.Call.SendTcpDataJson(nil, cmd1, cmd2, cmd3, cmd4, commandA, data)
		}
	}
}

// ---- app_tcp_received_data：conf.Call.TcpServerReceivedData ----
// 插件把一条 TcpDataType（JSON）重注入宿主，宿主按 7 段 wire 格式重组后走正常收包流程。
// 深度限制防止插件之间/插件与宿主之间无限循环转发。
func hostTcpReceivedData(env *hostEnv) func(ctx context.Context, m api.Module, p, l uint32) {
	return func(ctx context.Context, m api.Module, p, l uint32) {
		tcpDataJSON := readWasmString(m, p, l)
		if conf.Call.TcpServerReceivedData == nil || !env.manager.enterReinject() {
			return
		}
		defer env.manager.leaveReinject()
		var td conf.TcpDataType
		if json.Unmarshal([]byte(tcpDataJSON), &td) != nil {
			return
		}
		// 重组 wire 数据：uuid<!|!>cmd1<!|!>cmd2<!|!>cmd3<!|!>cmd4<!|!>source<!|!>data
		sep := []byte("<!|!>")
		wire := bytes.Join([][]byte{
			[]byte(td.UUID),
			[]byte(td.Command1Str),
			[]byte(td.Command2Str),
			[]byte(td.Command3Str),
			[]byte(td.Command4Str),
			[]byte(td.Source),
			td.Data,
		}, sep)
		conf.Call.TcpServerReceivedData(nil, wire)
	}
}

// ---- app_call：内置基础工具函数统一入口（复用 wasmScan 安全函数表） ----
func hostCall(env *hostEnv) func(ctx context.Context, m api.Module, id, ap, al, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, id, ap, al, op, oc uint32) uint32 {
		argsJSON := readWasmString(m, ap, al)
		var args []any
		_ = json.Unmarshal([]byte(argsJSON), &args)
		resStr, err := wasmScan.CallBuiltinByID(int(id), args)
		var out []byte
		if err != nil {
			out, _ = json.Marshal(map[string]string{"error": err.Error()})
		} else {
			out = []byte(resStr)
		}
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_t：语言包文本（键空间 <语言>.<插件UUID>.<key>） ----
func hostT(env *hostEnv) func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
		key := readWasmString(m, kp, kl)
		lang := conf.GConf.Language
		if lang == "" {
			lang = "cn"
		}
		text := conf.LangStr(lang+"."+env.plugin.UUID+"."+key, key)
		data := []byte(text)
		if uint32(len(data)) > oc {
			data = data[:oc]
		}
		writeWasmBytes(m, op, data)
		return uint32(len(data))
	}
}

// ---- app_config：读取插件配置 ----
func hostConfig(env *hostEnv) func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, kp, kl, op, oc uint32) uint32 {
		key := readWasmString(m, kp, kl)
		val := ""
		if env.plugin.Config != nil {
			val = env.plugin.Config[key]
		}
		data := []byte(val)
		if uint32(len(data)) > oc {
			data = data[:oc]
		}
		writeWasmBytes(m, op, data)
		return uint32(len(data))
	}
}

// ---- app_node_info：当前扫描节点信息 ----
func hostNodeInfo(env *hostEnv) func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
		info := map[string]any{
			"uuid":     conf.GConf.UUID,
			"nodeName": conf.GetYaml("scan.NodeName", ""),
			"language": conf.GConf.Language,
			"appId":    conf.GConf.AppID,
			"pluginId": env.plugin.UUID, // 2026-09-26：插件上报运行状态时标识自己（PluginStatusReport）
		}
		out, _ := json.Marshal(info)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_crawler_takeover：登记/查询「自动化爬虫接管」配置（2026-11-06 新增）----
//
// 语义：插件把「无头浏览器主导爬取」的配置登记进宿主注册表（crawlerTakeover.go），
// 内置自动化爬虫在每轮爬取开始时读取快照并切换引擎策略。平台只提供**通用登记表**：
// 配置内容、何时登记/注销完全由插件自己决定（通常在 应用_Init 里按自身配置执行）。
//
//   - 入参（JSON 字符串）：
//     {"action":"set","browserPath":"","headless":true,"replayBody":true}
//     {"action":"clear"}
//     {"action":"status"}
//   - 出参（JSON）：{"success":true,"error":"","active":[...],"detectedBrowser":"..."}
//     active = 当前注册表快照（CrawlerTakeoverConfig 数组）；
//     detectedBrowser = 按显式配置>环境变量>系统候选清单探测到的浏览器路径（可为空）。
//
// 安全性：登记表按**调用方插件 uuid** 强制归属（插件冒充不了别人）；本函数不执行任何
// 进程/网络操作，浏览器由内置爬虫引擎在任务内按既有沙箱语义（代理透传、超时、过滤
// 规则）拉起。注册表随 Manager.LoadAll 重建，插件被删除后残留登记自动清零。
func hostCrawlerTakeover(env *hostEnv) func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
		resp := map[string]any{"success": false, "error": "", "active": CrawlerTakeoverStatus()}
		var req struct {
			Action      string `json:"action"`
			BrowserPath string `json:"browserPath"`
			Headless    bool   `json:"headless"`
			ReplayBody  bool   `json:"replayBody"`
		}
		if err := json.Unmarshal([]byte(readWasmString(m, rp, rl)), &req); err != nil {
			resp["error"] = "请求体不是合法 JSON: " + err.Error()
		} else {
			switch strings.TrimSpace(req.Action) {
			case "set":
				SetCrawlerTakeover(env.plugin.UUID, CrawlerTakeoverConfig{
					BrowserPath: strings.TrimSpace(req.BrowserPath),
					Headless:    req.Headless,
					ReplayBody:  req.ReplayBody,
				})
				resp["success"] = true
				pluginLogf("插件[%s] 已登记自动化爬虫接管配置（headless=%v replayBody=%v 显式路径=%q）",
					env.plugin.UUID, req.Headless, req.ReplayBody, strings.TrimSpace(req.BrowserPath))
			case "clear":
				ClearCrawlerTakeover(env.plugin.UUID)
				resp["success"] = true
			case "status":
				resp["success"] = true
			default:
				resp["error"] = "未知 action: " + req.Action + "（支持 set/clear/status）"
			}
		}
		resp["active"] = CrawlerTakeoverStatus()
		resp["detectedBrowser"] = DetectBrowserPath("")
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_free_port：分配一个当前空闲的本地端口（2026-09-27 新增，通用接口）----
//
// 语义：宿主在 127.0.0.1:0 上真实 bind 一次，读到内核分配的端口后立刻释放并返回。
// 用途：外部工具类插件把「监听端口」写进命令模板时，避免多任务/多实例撞端口
// （典型：同一扫描节点并发两个任务，两个 xray 都绑 127.0.0.1:1800 → 后者启动失败、
// 且两者结果无法区分任务归属）。插件拿到端口后自己决定绑在哪个工具参数上。
//
// 去重窗口：bind:0 之后端口已被释放，内核可能把同一端口再次分给下一次 bind，而调用方
// 还没来得及把它交给外部工具进程（TOCTOU）。故分配结果在 freePortReserveTTL 内不再重发。
//
// 返回：{"port":34567} 或 {"error":"..."}。
// 安全说明：只在回环上瞬时 bind+close，不接受任何入参、不发数据包，不构成任意网络能力。
const freePortReserveTTL = 30 * time.Second

var freePortReserved = struct {
	sync.Mutex
	m map[int]time.Time
}{m: map[int]time.Time{}}

// allocFreePort 取一个未在近期发放过的空闲端口（最多重试 20 次）
func allocFreePort() (int, error) {
	freePortReserved.Lock()
	defer freePortReserved.Unlock()
	now := time.Now()
	for port, at := range freePortReserved.m {
		if now.Sub(at) > freePortReserveTTL {
			delete(freePortReserved.m, port)
		}
	}
	for i := 0; i < 20; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, err
		}
		addr, _ := l.Addr().(*net.TCPAddr)
		_ = l.Close()
		if addr == nil || addr.Port <= 0 {
			continue
		}
		if _, dup := freePortReserved.m[addr.Port]; dup {
			continue
		}
		freePortReserved.m[addr.Port] = now
		return addr.Port, nil
	}
	return 0, fmt.Errorf("连续 20 次未取到未占用的空闲端口")
}

func hostFreePort(env *hostEnv) func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
		out := map[string]any{}
		if port, err := allocFreePort(); err == nil {
			out["port"] = port
		} else {
			out["error"] = err.Error()
		}
		bs, _ := json.Marshal(out)
		if uint32(len(bs)) > oc {
			bs = bs[:oc]
		}
		writeWasmBytes(m, op, bs)
		return uint32(len(bs))
	}
}

// ---- app_set_timeout：插件动态设置本插件执行超时（毫秒），硬上限 maxTimeout ----
func hostSetTimeout(env *hostEnv) func(ctx context.Context, m api.Module, ms uint32) {
	return func(ctx context.Context, m api.Module, ms uint32) {
		if ms <= 0 {
			return
		}
		d := time.Duration(ms) * time.Millisecond
		if d > env.manager.maxTimeout {
			d = env.manager.maxTimeout
		}
		env.mu.Lock()
		env.timeout = d
		env.mu.Unlock()
		if env.setTimeout != nil {
			env.setTimeout(int64(d.Milliseconds()))
		}
	}
}

// ---- app_exec_tool：调用插件目录内外部工具（需 GUI 授权 + 全局任务队列调度） ----
// 参数：tool, runtime(python/java/""), argsJSON(字符串数组)，结果 JSON 写 out。
func hostExecTool(env *hostEnv) func(ctx context.Context, m api.Module, tp, tl, rp, rl, ap, al, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, tp, tl, rp, rl, ap, al, op, oc uint32) uint32 {
		tool := readWasmString(m, tp, tl)
		runtime := readWasmString(m, rp, rl)
		argsJSON := readWasmString(m, ap, al)
		var args []string
		_ = json.Unmarshal([]byte(argsJSON), &args)
		if err := env.manager.canExecTool(env.plugin, tool, runtime); err != nil {
			out, _ := json.Marshal(ExecResult{Error: err.Error()})
			if uint32(len(out)) > oc {
				out = out[:oc]
			}
			writeWasmBytes(m, op, out)
			return uint32(len(out))
		}
		res := env.manager.execToolScheduled(env.plugin, tool, runtime, args)
		out, _ := json.Marshal(res)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_read_file：读取插件目录内文件（目录沙箱），返回 {ok,data(base64),size,error} ----
func hostReadFile(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
		path := readWasmString(m, pp, pl)
		resp := map[string]any{"ok": false, "size": 0}
		data, err := readPluginPath(env.plugin, path, 4*1024*1024)
		if err != nil {
			resp["error"] = err.Error()
		} else {
			resp["ok"] = true
			resp["data"] = base64.StdEncoding.EncodeToString(data)
			resp["size"] = len(data)
		}
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_register_fs_entry：插件运行时**自动登记**沙箱条目 ----
//
// 语义（2026-10-12）：插件在初始化阶段声明"我要访问哪些外部路径"，宿主把这条申请原样
// 上报控制器登记进「插件目录沙箱」。登记**不自带权限** —— 权限位由控制器按总开关初始化，
// 仍需管理员逐条开启后才会放行。这样插件作者不用改配置、管理员也不用盲批。
//
// 返回 {ok,id,error}：ok=true 只表示"已登记/已存在"，不代表已获授权。
func hostRegisterFsEntry(env *hostEnv) func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, rp, rl, op, oc uint32) uint32 {
		reqJSON := readWasmString(m, rp, rl)
		resp := map[string]any{"ok": false}
		var req struct {
			Name      string   `json:"name"`
			Kind      string   `json:"kind"`
			Path      string   `json:"path"`
			Platforms []string `json:"platforms"`
			Reason    string   `json:"reason"`
		}
		if err := json.Unmarshal([]byte(reqJSON), &req); err != nil {
			resp["error"] = "请求解析失败：" + err.Error()
			return writeFsEntryResp(m, op, oc, resp)
		}
		if env.plugin == nil || env.plugin.UUID == "" {
			resp["error"] = "无法识别调用插件（env.plugin 为空）"
			return writeFsEntryResp(m, op, oc, resp)
		}
		cleanPath, _ := fsSandboxNormalizePath(req.Path)
		// 来源端恒为 "scan"：必须与控制器 fsSandboxHostFromChannel("scan") 的推导一致，
		// 否则两端对同一条目派生出不同 id（宿主回给插件的 id 对不上注册表里的 id）。
		id := fsSandboxDeriveID(env.plugin.UUID, req.Name, cleanPath, "scan")
		if id == "" {
			resp["error"] = "缺少 name 与 path，无法派生条目 id"
			return writeFsEntryResp(m, op, oc, resp)
		}
		// 上报控制器：控制器负责登记、校验（危险路径拒绝）与广播回各节点。
		//
		// 通道必须用 "scan"：传输层按**角色**做通道级授权（tcpsec.channelAllow），
		// 扫描节点只有 scan / relayData / ProcessedTraffic / waitHandle / other 五个通道；
		// 用 "MainGui" 会被传输层静默丢弃（dispatch/guiChannel_test.go 护栏实测拦截）。
		// Command3 留空 = 只给控制器，不走转发；Command4 留空 = 自动填本节点 UUID。
		//
		// ★ 失败必须如实回给插件（2026-10-12 三修）：此前把发送返回值丢掉、无论成败都回
		// ok=true，插件以为登记成功了，实际控制器一个字都没收到 —— 现场就是"整条链路
		// 没有任何报错"。现在未连接 / 发送失败都回 ok=false + error。
		if conf.Call.SendTcpDataJson == nil {
			resp["error"] = "节点未连接控制器（SendTcpDataJson 不可用），本次登记未上报"
			return writeFsEntryResp(m, op, oc, resp)
		}
		if err := conf.Call.SendTcpDataJson(nil, "scan", "RegisterPluginFsEntry", "", "",
			"RegisterPluginFsEntry", map[string]any{
				"plugin":     env.plugin.UUID,
				"pluginName": env.plugin.Name,
				"name":       req.Name,
				"kind":       req.Kind,
				"path":       req.Path,
				"platforms":  req.Platforms,
				"reason":     req.Reason,
			}); err != nil {
			resp["error"] = "上报登记失败：" + err.Error()
			return writeFsEntryResp(m, op, oc, resp)
		}
		fsAudit("插件 %s 自动登记沙箱条目 %s（kind=%s）", env.plugin.UUID, id, req.Kind)
		// ok=true 只表示"已上报成功"，控制器仍会做危险路径校验，且登记**不等于放行**。
		resp["ok"] = true
		resp["id"] = id
		return writeFsEntryResp(m, op, oc, resp)
	}
}

// writeFsEntryResp 写回 {ok,...} 响应（统一截断保护）
func writeFsEntryResp(m api.Module, op, oc uint32, resp map[string]any) uint32 {
	out, _ := json.Marshal(resp)
	if uint32(len(out)) > oc {
		out = out[:oc]
	}
	writeWasmBytes(m, op, out)
	return uint32(len(out))
}

// ---- app_write_file：写入插件目录内文件（目录沙箱），返回 {ok,size,error} ----
func hostWriteFile(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl, dp, dl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, pp, pl, dp, dl, op, oc uint32) uint32 {
		path := readWasmString(m, pp, pl)
		data := readWasmBytes(m, dp, dl)
		resp := map[string]any{"ok": false, "size": 0}
		n, err := writePluginPath(env.plugin, path, data)
		if err != nil {
			resp["error"] = err.Error()
		} else {
			resp["ok"] = true
			resp["size"] = n
		}
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_list_dir：列出插件目录内一个目录的直接子项（目录沙箱），返回 {ok,entries,error} ----
// 2026-09-26 插件化改造新增（通用能力）：结果收集/状态检查需要"目录里有哪些文件、
// 多大、何时更新"，app_read_file 只能按名读文件，缺目录枚举能力。
func hostListDir(env *hostEnv) func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, pp, pl, op, oc uint32) uint32 {
		path := readWasmString(m, pp, pl)
		resp := map[string]any{"ok": false, "entries": []PluginDirEntry{}}
		entries, err := listPluginDir(env.plugin.Dir, path)
		if err != nil {
			resp["error"] = err.Error()
		} else {
			resp["ok"] = true
			resp["entries"] = entries
		}
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- wasm 内存读写辅助 ----
func readWasmString(m api.Module, ptr, length uint32) string {
	if length == 0 {
		return ""
	}
	data, ok := m.Memory().Read(ptr, length)
	if !ok {
		return ""
	}
	return string(data)
}

func readWasmBytes(m api.Module, ptr, length uint32) []byte {
	if length == 0 {
		return nil
	}
	data, ok := m.Memory().Read(ptr, length)
	if !ok {
		return nil
	}
	return data
}

func writeWasmBytes(m api.Module, ptr uint32, data []byte) {
	if len(data) == 0 {
		return
	}
	_ = m.Memory().Write(ptr, data)
}

// ---- app_dns_get：读本机 DNS（走插件目录沙箱能力键 system.dns）----
// 返回 JSON {"ok":bool,"dnsAdapters":[{"Name","Index","Dns":[]}],"error":""}
func hostDnsGet(env *hostEnv) func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, op, oc uint32) uint32 {
		resp := map[string]any{"ok": false}
		if _, _, ok, reason := fsSandboxAllows("system.dns", "read", fsRuntimeGOOS); !ok {
			if reason == "" {
				reason = "路径 system.dns 未在「插件目录沙箱」中登记：需管理员在「插件商店 > 设置」添加该条目并开启读权限"
			}
			resp["error"] = reason
		} else if adapters, err := linuxMacWin.GetDNSAdapters(); err != nil {
			resp["error"] = err.Error()
		} else {
			resp["ok"] = true
			resp["dnsAdapters"] = adapters
		}
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}

// ---- app_dns_set：设置本机 DNS（按网卡定向；空 Dns = 该网卡还原自动获取）----
// 入参 [{"Name":..,"Index":..,"Dns":[..]}]。返回 {"ok":bool,"error":""}
func hostDnsSet(env *hostEnv) func(ctx context.Context, m api.Module, dp, dl, op, oc uint32) uint32 {
	return func(ctx context.Context, m api.Module, dp, dl, op, oc uint32) uint32 {
		resp := map[string]any{"ok": false}
		if _, _, ok, reason := fsSandboxAllows("system.dns", "write", fsRuntimeGOOS); !ok {
			if reason == "" {
				reason = "路径 system.dns 未在「插件目录沙箱」中登记：需管理员在「插件商店 > 设置」添加该条目并开启写权限"
			}
			resp["error"] = reason
		} else {
			raw := readWasmString(m, dp, dl)
			var list []linuxMacWin.DNSAdapter
			if err := json.Unmarshal([]byte(raw), &list); err != nil {
				resp["error"] = "DnsAdapters 解析失败: " + err.Error()
			} else if len(list) == 0 {
				resp["error"] = "DnsAdapters 为空"
			} else {
				var firstErr error
				for _, a := range list {
					if err := linuxMacWin.SetDNSAdapter(a, a.Dns); err != nil && firstErr == nil {
						firstErr = err
					}
				}
				if firstErr != nil {
					resp["error"] = firstErr.Error()
				} else {
					resp["ok"] = true
				}
			}
		}
		out, _ := json.Marshal(resp)
		if uint32(len(out)) > oc {
			out = out[:oc]
		}
		writeWasmBytes(m, op, out)
		return uint32(len(out))
	}
}
