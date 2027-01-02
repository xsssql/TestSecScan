//go:build ignore

// aiacore.go —— AiAgent WASM 插件运行时（自包含，仅标准库）
//
// 与控制器插件的 ctlcore.go **同构**（订阅式 + stdin/stdout 行协议），
// 宿主函数前缀换成 aia_（AiAgent 侧）。
//
// 说明：
//   - 本文件由插件商店构建服务以 GOOS=wasip1 GOARCH=wasm 编译（编译前剥离 //go:build ignore）；
//   - 宿主（AiAgent pluginHost）每次投递 = 消息 JSON 写 stdin → 调用 plugin_handle 导出 → 解析 stdout 的 [INIT]/[RESP]；
//   - aia_* 由 AiAgent 在 env 命名空间实现；插件源码不可依赖第三方包。
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unsafe"
)

// Msg AiAgent 投递的 TCP 消息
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
	caps          []string
	handler       func(msg Msg) bool
)

// SetInfo 声明插件名与版本（写入 [INIT]）
func SetInfo(name, version string) { pluginName, pluginVersion = name, version }

// Subscribe 声明订阅的消息（空字段 = 通配）
func Subscribe(command1, command2, commandA string) {
	subs = append(subs, sub{Command1: command1, Command2: command2, CommandA: commandA})
}

// Capability 声明能力点（元数据，供宿主/界面展示）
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

// ============ env 命名空间宿主函数（由 AiAgent 实现） ============

//go:wasmimport env aia_log
func aiaLog(msg string)

//go:wasmimport env aia_read_file
func aiaReadFile(path string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env aia_write_file
func aiaWriteFile(path string, data unsafe.Pointer, dataLen uint32, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env aia_register_fs_entry
func aiaRegisterFsEntry(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env aia_set_timeout
func aiaSetTimeout(ms uint32)

//go:wasmimport env aia_dns_get
func aiaDnsGet(out unsafe.Pointer, outCap uint32) uint32

//go:wasmimport env aia_dns_set
func aiaDnsSet(dataJSON string, out unsafe.Pointer, outCap uint32) uint32

// Log 输出日志（AiAgent 日志）
func Log(msg string) { aiaLog(msg) }

// SetTimeout 请求执行超时（毫秒；AiAgent 侧按宿主默认超时执行，此项为意图声明）
func SetTimeout(ms int64) { aiaSetTimeout(uint32(ms)) }

// FsEntry 沙箱登记条目
type FsEntry struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// RegisterFsEntry 运行时登记「插件目录沙箱」条目（登记 ≠ 放行）
func RegisterFsEntry(e FsEntry) string {
	b, _ := json.Marshal(e)
	var out [2048]byte
	n := aiaRegisterFsEntry(string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// ReadFile 读本机文件，返回 {"ok":bool,"data":<base64>,"size":n,"error":""}
func ReadFile(path string) string {
	var out [65536]byte
	n := aiaReadFile(path, unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// WriteFile 写本机文件，返回 {"ok":bool,"size":n,"error":""}
func WriteFile(path string, data []byte) string {
	var out [4096]byte
	var dp unsafe.Pointer
	if len(data) > 0 {
		dp = unsafe.Pointer(&data[0])
	}
	n := aiaWriteFile(path, dp, uint32(len(data)), unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// ============ DNS 语义化能力（2026-10-13 新增） ============
//
// 为什么文件能力不够：Windows 的 DNS 在**注册表**、macOS 走 scutil —— 不是文件。
// 本组把跨平台差异留给宿主，插件只表达"读/写本机 DNS"。
// ★ 授权：与 ReadFile/WriteFile 同一套沙箱，条目键为逻辑键 `system.dns`，读/写各自独立。

// DnsAdapter 单网卡 DNS（Index 仅 Windows 有意义；Dns 为空数组 = 还原自动获取）
type DnsAdapter struct {
	Name  string   `json:"Name"`
	Index int      `json:"Index,omitempty"`
	Dns   []string `json:"Dns"`
}

// DnsGet 读本机 DNS，返回宿主 JSON：{"ok":bool,"dnsAdapters":[...],"error":""}
func DnsGet() string {
	var out [65536]byte
	n := aiaDnsGet(unsafe.Pointer(&out[0]), uint32(len(out)))
	return string(out[:n])
}

// DnsSet 设置本机 DNS（按网卡定向），返回 {"ok":bool,"error":""}
func DnsSet(adapters []DnsAdapter) string {
	b, _ := json.Marshal(adapters)
	var out [4096]byte
	n := aiaDnsSet(string(b), unsafe.Pointer(&out[0]), uint32(len(out)))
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

// 说明：本插件不导出 plugin_handle —— AiAgent 宿主以 **_start** 驱动（与控制器 wasmPlugin
// 同一形态：实例化时自动执行 main，main 内完成"读 stdin → 处理 → 写 stdout"）。
// 早先尝试过 `//go:wasmexport plugin_handle` + 宿主手调，但 Go 1.24+ 的 wasmexport 运行守卫
// 会在 _start 之前调用它并 abort（"wasmexport function called before runtime initialization"）。
