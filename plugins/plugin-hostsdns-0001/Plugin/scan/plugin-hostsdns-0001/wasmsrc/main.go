//go:build wasip1

package main

// ============================================================
// Hosts/DNS 管理工具 —— 扫描节点 wasm 应用插件（Go wasip1，第三方参考实现）
//
// 定位：**只用平台公开的插件接口**读写本机 hosts，不依赖任何内置 hostsdns 指令，
// 也不 import 平台内部 Go 包 —— 第三方开发者拿到这个目录就能独立编译、独立发布。
//
// 同一个插件 id（plugin-hostsdns-0001）在四个端各有一份实现：
//   - gui/<id>/        Vue 页面插件（iframe + tss-sdk）
//   - Controller/<id>/ 控制器 wasm 插件（订阅式；ctl_read_file / ctl_write_file）
//   - scan/<id>/       本文件：扫描节点 wasm 应用插件（app_read_file / app_write_file）
//   - aiagent/<id>/    AiAgent wasm 插件
// 四端各自在**自己机器上**读写本机 hosts —— 这正是「插件目录沙箱」按来源端（Host）
// 分条登记的设计初衷（同一路径在不同端是两条独立授权）。
//
// ---------------------------------------------------------------------------
// 用到的平台公开接口（宿主 env 模块；完整清单见 ARCHITECTURE.md 插件章节）
//
//	app_read_file(path)       读文件。**传逻辑键 "system.hosts"** 时由宿主按当前平台
//	                          解析为 /etc/hosts 或 C:\Windows\System32\drivers\etc\hosts；
//	                          回包 {"ok":bool,"data":<base64>,"size":n,"error":"..."}
//	app_write_file(path,data) 写文件（同一套逻辑键解析）。回包 {"ok":bool,"size":n,"error":""}
//	app_register_fs_entry(req) 运行时登记「插件目录沙箱」条目（登记 ≠ 放行）
//	app_log(msg)              调试日志
//
// ---------------------------------------------------------------------------
// ★ 安全模型（三段式；插件作者不必自己造轮子）
//
//	① 声明：包根 fsaccess.json 声明要访问 system.hosts（随包可见、可审核）；
//	        同时 Init 里用 app_register_fs_entry 把条目登记进控制器「插件目录沙箱」。
//	② 授权：**登记 ≠ 放行** —— 权限位默认全关，必须管理员在
//	        「插件商店 > 设置 > 插件目录沙箱」按来源端（scan）逐条开启。
//	③ 放行/拒绝：宿主是唯一出口；越界访问一律拒绝并写审计日志。
//
// 注意：中央注册表非空时**以注册表为准**（未登记即拒）；包内声明只是注册表为空时的兜底。
//
// ---------------------------------------------------------------------------
// 构建（★ 必须 -buildmode=c-shared，否则导出函数运行时报
// "wasmexport function called before runtime initialization / call _start first"）
//
//	GOWORK=off GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o ../build/plugin-hostsdns-0001.wasm .
//
//tss:buildmode c-shared
//
// ↑ 这行"构建模式自声明"是给**插件商店构建服务 / build-plugins.sh** 读的：本端宿主会清空
//   自动 _start、改调 _initialize 初始化 Go 运行时后再直调 应用_* 导出钩子，故必须 c-shared。
//   换到 controller / aiagent 端则要普通命令模块 —— 两种都能编过、只有真加载才炸。
//
// ============================================================

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unsafe"
)

// ---- 宿主函数（env 命名空间，由扫描节点提供）----

//go:wasmimport env app_log
func hostLog(msg string)

//go:wasmimport env app_read_file
func hostReadFile(path string, out unsafe.Pointer, cap uint32) uint32

//go:wasmimport env app_register_fs_entry
func hostRegisterFsEntry(reqJSON string, out unsafe.Pointer, cap uint32) uint32

//go:wasmimport env app_dns_get
func hostDnsGet(out unsafe.Pointer, cap uint32) uint32

// ---- 行协议（宿主解析 stdout 的 [INIT]/[RESP] 行）----

func writeResp(v any) {
	b, _ := json.Marshal(v)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

func logf(format string, args ...any) { hostLog(fmt.Sprintf(format, args...)) }

// ---- 逻辑位置键：跨平台的关键 ----
//
// 插件**不必知道自己跑在 Windows 还是 Linux**：传逻辑键，宿主按当前平台解析成正确路径。
// 比在插件里判 `runtime.GOOS` 可靠得多（wasm 里拿到的也不是宿主真实平台）。
const hostsKey = "system.hosts"
const dnsKey = "system.dns"

// fsEntry 一条沙箱登记（与控制器 / 扫描节点 / AiAgent「插件目录沙箱」结构一致）
type fsEntry struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"` // file | dir
	Path      string   `json:"path"`
	Platforms []string `json:"platforms,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

// registerFsEntry 登记一条沙箱条目（登记 ≠ 放行）
func registerFsEntry(e fsEntry) {
	b, _ := json.Marshal(e)
	var out [2048]byte
	_ = hostRegisterFsEntry(string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
}

// readFile 读文件；返回 (内容, 错误文案)
func readFile(path string) (string, string) {
	var out [65536]byte
	n := hostReadFile(path, unsafe.Pointer(&out[0]), uint32(len(out)))
	var r struct {
		OK    bool   `json:"ok"`
		Data  string `json:"data"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(out[:n], &r); err != nil {
		return "", "回包解析失败: " + err.Error()
	}
	if !r.OK {
		return "", r.Error
	}
	raw, err := base64.StdEncoding.DecodeString(r.Data)
	if err != nil {
		return "", "内容解码失败: " + err.Error()
	}
	return string(raw), ""
}

// --- 钩子：Init（宿主加载插件后调用一次）---
//
//go:wasmexport 应用_Init
func 应用_Init() {
	// 登记两条（一条 = 一个路径 + 一组平台）：hosts 在 Windows 与类 Unix 是不同路径。
	// 显式写清平台比留空让宿主推断更利于人工审核。
	registerFsEntry(fsEntry{
		Name: "系统 hosts 文件", Kind: "file",
		Path:      `C:\Windows\System32\drivers\etc\hosts`,
		Platforms: []string{"windows"},
		Reason:    "扫描节点本机 hosts：按任务需要读取本机域名解析记录",
	})
	registerFsEntry(fsEntry{
		Name: "系统 hosts 文件", Kind: "file",
		Path:      "/etc/hosts",
		Platforms: []string{"linux", "darwin"},
		Reason:    "扫描节点本机 hosts：按任务需要读取本机域名解析记录",
	})
	// DNS 能力键（非文件：Windows 注册表 / macOS scutil）——登记 ≠ 放行
	registerFsEntry(fsEntry{
		Name: "系统 DNS", Kind: "capability",
		Path:   dnsKey,
		Reason: "扫描节点本机 DNS：按任务需要读取/设置本机 DNS",
	})

	init, _ := json.Marshal(map[string]any{"capabilities": []string{"应用_OnTaskStart"}})
	os.Stdout.WriteString("[INIT] " + string(init) + "\n")

	writeResp(map[string]any{"initialized": true})
}

// hostsReadOnce 演示读只做一次（2026-10-23）：任务启动钩子**每个任务**都会跑，
// 每次都读 hosts 只会在节点日志里反复刷同一条「本机 hosts 已读取」；改为本次插件加载后
// 首次任务触发时读一次即可（需要最新内容时走 GUI 插件页的「重新读取」→ HostsDnsOp）。
var hostsReadOnce bool

// --- 钩子：任务启动 ---
//
// 演示"插件在扫描节点本机做点实事"：读取本机 hosts、统计有效记录行数并记日志。
// 读失败（未登记 / 未授权 / 权限不足）**不阻断任务** —— 记一条可照做的日志后放行主流程。
//
//go:wasmexport 应用_OnTaskStart
func 应用_OnTaskStart() {
	// 宿主把任务上下文 JSON 注入 stdin；本插件只用到 taskIde，多余字段被忽略。
	var req struct {
		TaskIde string `json:"taskIde"`
	}
	if data, err := io.ReadAll(os.Stdin); err == nil {
		_ = json.Unmarshal(data, &req)
	}

	// 已经读过就不再读（标志先置位：未授权时也只在首次记录一次拒绝原因，避免任务日志刷屏）
	if hostsReadOnce {
		writeResp(map[string]any{"handled": false})
		return
	}
	hostsReadOnce = true
	content, errMsg := readFile(hostsKey)
	if errMsg != "" {
		logf("读取本机 hosts 被拒（需管理员在「插件商店 > 设置 > 插件目录沙箱」为 scan 端开启读权限）: %s", errMsg)
		writeResp(map[string]any{"handled": false})
		return
	}
	logf("本机 hosts 已读取：%d 行有效记录（任务=%s）", countHostsLines(content), req.TaskIde)
	writeResp(map[string]any{"handled": false}) // 不消费任务启动事件，主流程照常继续
}

// countHostsLines 统计有效记录行数（跳过注释与空行）；演示用，不修改任何内容
func countHostsLines(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		n++
	}
	return n
}

// main 应用插件是**常驻**的，宿主以导出函数（应用_*）驱动，main 只占位。
func main() {}
