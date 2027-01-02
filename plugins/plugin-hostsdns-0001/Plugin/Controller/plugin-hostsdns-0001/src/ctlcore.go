//go:build ignore

// ctlcore.go — 控制器 WASM 插件运行时（自包含，仅标准库）
// 说明：
//   - 本文件由 VulnService 构建服务以 GOOS=wasip1 GOARCH=wasm 编译（编译前会剥离 //go:build ignore）；
//   - 宿主（控制器 wasmPlugin）每次调用 = 消息 JSON 写入 stdin → 执行 _start → 解析 stdout 的 [INIT]/[RESP]；
//   - ctl_* 函数由控制器在 env 命名空间实现；插件源码不可依赖第三方包，保证商店构建通过。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unsafe"
)

// Msg 控制器转发的 TCP 消息
type Msg struct {
	UUID     string `json:"uuid"`
	Source   string `json:"source"`
	Command1 string `json:"command1"`
	Command2 string `json:"command2"`
	Command3 string `json:"command3"`
	Command4 string `json:"command4"`
	CommandA string `json:"commandA"`
	Data     string `json:"data"`
}

type sub struct {
	Command1 string `json:"command1"`
	Command2 string `json:"command2"`
	CommandA string `json:"commandA"`
}

type initInfo struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Subscribe    []sub    `json:"subscribe"`
	Capabilities []string `json:"capabilities"`
}

type handleResult struct {
	Handled bool   `json:"handled"`
	Error   string `json:"error"`
}

// 插件声明（由各插件 main.go 的 init 填充）
var (
	pluginName    = "wasm-plugin"
	pluginVersion = "1.0.0"
	subs          []sub
	caps          = []string{"tcp.handle"}
	handler       func(msg Msg) (handled bool)
)

// SetInfo 设置插件名称与版本
func SetInfo(name, version string) { pluginName, pluginVersion = name, version }

// Subscribe 声明订阅的 TCP 指令模式（三者全空 = 订阅全部）
func Subscribe(c1, c2, ca string) { subs = append(subs, sub{c1, c2, ca}) }

// Capability 声明插件实现的能力点（未声明宿主不调用）
func Capability(name string) {
	for _, c := range caps {
		if c == name {
			return
		}
	}
	caps = append(caps, name)
}

// Handle 注册消息处理器
func Handle(fn func(msg Msg) (handled bool)) { handler = fn }

// ============ env 命名空间宿主函数（由控制器实现） ============

//go:wasmimport env ctl_log
func ctlLog(msg string)

//go:wasmimport env ctl_send_tcp
func ctlSendTcp(cmd1, cmd2, cmd3, cmd4, data string)

//go:wasmimport env ctl_command
func ctlCommand(name, argsJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env ctl_set_timeout
func ctlSetTimeout(ms uint32)

//go:wasmimport env ctl_dns_get
func ctlDnsGet(out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env ctl_dns_set
func ctlDnsSet(dataJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env ctl_read_file
func ctlReadFile(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env ctl_write_file
func ctlWriteFile(path string, data unsafe.Pointer, dataLen uint32, out unsafe.Pointer, outCap uint32) uint32

// Log 输出日志（控制器日志，GUI 可见）
func Log(msg string) { ctlLog(msg) }

// SendTCP 发送 TCP 数据（cmd3 路由：gui/scan/all/UUID）
func SendTCP(c1, c2, c3, c4, d string) { ctlSendTcp(c1, c2, c3, c4, d) }

// Command 调用控制器业务指令，返回与 GUI 一致的响应 JSON
func Command(name, argsJSON string) string {
	var out [65536]byte
	n := ctlCommand(name, argsJSON, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// SetTimeout 设置本次执行超时（毫秒，默认 1 分钟，硬上限 10 分钟）
func SetTimeout(ms int64) { ctlSetTimeout(uint32(ms)) }

// ============ 系统文件读写（2026-10-13 新增） ============
//
// ★ 授权：走「插件商店 > 设置 > 插件目录沙箱」注册表（与其它端同一套）——
// 按「来源端=controller + 本插件 id + 路径 + 权限位」判定。**登记 ≠ 放行**：
// 首次调用自动登记条目（默认全关）并拒绝，管理员按来源端开启权限后才放行。
//
// path 推荐用**逻辑键**（宿主按当前平台解析）：system.hosts / system.resolv /
// system.tmp / user.home；也可传绝对路径；相对路径一律拒绝。

// ReadFile 读本机文件，返回 {"ok":bool,"data":<base64>,"size":n,"error":""}
func ReadFile(path string) string {
	var out [65536]byte
	n := ctlReadFile(path, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// WriteFile 写本机文件（整文覆盖），返回 {"ok":bool,"size":n,"error":""}
func WriteFile(path string, data []byte) string {
	var out [4096]byte
	var dp unsafe.Pointer
	if len(data) > 0 {
		dp = unsafe.Pointer(&data[0])
	}
	n := ctlWriteFile(path, dp, uint32(len(data)), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// ============ DNS 语义化能力（2026-10-13 新增） ============
//
// 为什么文件读写不够：Windows 的 DNS 存在**注册表**（netsh/PowerShell 修改）、macOS 走
// scutil/networksetup —— **都不是文件**。本组把跨平台差异留在宿主，插件只表达语义。
//
// ★ 授权：与 ReadFile/WriteFile 同一套「插件目录沙箱」，条目键为逻辑键 `system.dns`，
// 读/写各自独立；**登记 ≠ 放行**。

// DnsAdapter 单网卡 DNS（Index 仅 Windows 有意义；Dns 为空数组 = 还原自动获取）
type DnsAdapter struct {
	Name  string   `json:"Name"`
	Index int      `json:"Index,omitempty"`
	Dns   []string `json:"Dns"`
}

// DnsGet 读本机 DNS，返回宿主 JSON：{"ok":bool,"dnsAdapters":[...],"error":""}
func DnsGet() string {
	var out [65536]byte
	n := ctlDnsGet(unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// DnsSet 设置本机 DNS（按网卡定向；空 Dns = 该网卡还原自动获取），返回 {"ok":bool,"error":""}
func DnsSet(adapters []DnsAdapter) string {
	b, _ := json.Marshal(adapters)
	var out [4096]byte
	n := ctlDnsSet(string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// main 入口：输出 [INIT] 声明 → 读 stdin 消息 → 调用 handler → 输出 [RESP]
func main() {
	initData, _ := json.Marshal(initInfo{
		Name:         pluginName,
		Version:      pluginVersion,
		Subscribe:    subs,
		Capabilities: caps,
	})
	fmt.Fprintln(os.Stdout, "[INIT] "+string(initData))

	msgData, err := io.ReadAll(os.Stdin)
	if err != nil || len(msgData) == 0 {
		return
	}
	var msg Msg
	if err := json.Unmarshal(msgData, &msg); err != nil {
		out, _ := json.Marshal(handleResult{Error: "消息 JSON 解析失败: " + err.Error()})
		fmt.Fprintln(os.Stdout, "[RESP] "+string(out))
		return
	}
	handled := false
	if handler != nil {
		func() {
			defer func() {
				if r := recover(); r != nil {
					handled = false
				}
			}()
			handled = handler(msg)
		}()
	}
	out, _ := json.Marshal(handleResult{Handled: handled})
	fmt.Fprintln(os.Stdout, "[RESP] "+string(out))
}

//go:wasmexport plugin_handle
func pluginHandle() {
	// 导出空函数仅用于宿主“导出函数自动检测能力”通道（tcp.handle 已在 caps 声明）
}
