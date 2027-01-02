//go:build ignore

package main

// ============================================================
// Hosts/DNS 管理工具 —— 控制器 wasm 插件（第三方参考实现）
//
// 定位：控制器端的 hosts 能力，**只用平台公开的插件接口**，不依赖任何内置 hostsdns 指令。
//
// 同一个插件 id（plugin-hostsdns-0001）在四个端各有一份实现：
//   - gui/<id>/        Vue 页面插件（iframe + tss-sdk）
//   - Controller/<id>/ 本文件：控制器 wasm 插件（订阅式；ctl_read_file / ctl_write_file）
//   - scan/<id>/       扫描节点 wasm 应用插件（app_read_file / app_write_file）
//   - aiagent/<id>/    AiAgent wasm 插件
// 四端各自在**自己机器上**读写本机 hosts —— 正是「插件目录沙箱」按来源端（Host）分条登记的设计初衷。
//
// 控制器插件的运行模型（与扫描端不同）：
//   宿主把每条 TCP 消息以 JSON 写入 stdin → 调用本插件 → 插件读 stdin、写 stdout（[INIT]/[RESP]）。
//   插件在 init 里用 Subscribe 声明"我关心哪些消息"，命中的才被投递。
//
// 本插件订阅**自有指令** "HostsDnsLocalOp"（不占用任何内置指令 —— 平台侧无本插件专属代码），
// 演示控制器端读写本机 hosts 并回包：
//
//	请求 Data: {"Action":"get"|"set"|"dns-get"|"dns-set","Hosts":"...","DnsAdapters":"..."}
//	回包 CommandA: "HostsDnsLocalOpResult"（走 MainGui 通道回发起方）
//
// ★ 授权（与其它端同一套）：ctl_read_file / ctl_write_file 走「插件目录沙箱」注册表，
// 按「来源端=controller + 本插件 + 路径 + 权限位」判定；**登记 ≠ 放行**（首次会自动登记并拒绝，
// 管理员在「插件商店 > 设置 > 插件目录沙箱」controller 端开启后才放行）。
//
// 构建（自包含，仅标准库；VulnService 插件商店构建服务可原样复编）：
//
//	cd src && GOOS=wasip1 GOARCH=wasm go build -o ../build/controller.wasm .
//
//tss:buildmode command
//
// ↑ 这行"构建模式自声明"是给**插件商店构建服务 / build-plugins.sh** 读的：本端宿主以
//   _start 驱动（实例化即执行 main），必须**普通命令模块**，不能加 -buildmode=c-shared。
//   同一份源码换到 scan 端就要 c-shared —— 两种都能编译成功、只有真加载才炸，故显式声明。
//
// 说明：src 下的 //go:build ignore 由**构建服务在编译前剥离**（本地手工编译时先去掉该行），
// 目的是让 `go build ./...` 不把插件源码当主模块的一部分编译。
// ============================================================

import (
	"encoding/base64"
	"encoding/json"
)

// 逻辑键：跨平台读写本机 hosts（宿主按当前平台解析成 /etc/hosts 或 C:\...\etc\hosts）
const hostsKey = "system.hosts"

func init() {
	SetInfo("Hosts/DNS 管理工具（控制器端）", "1.0.0")
	// 订阅自有指令（CommandA 精确匹配）。用自有指令而非内置指令：内置指令意味着
	// "插件逻辑被集成进平台"，本插件只走公开 SDK 能力，指令也由插件自己定义。
	Subscribe("", "", "HostsDnsLocalOp")
	Capability("tcp.handle")

	Handle(func(msg Msg) bool {
		if msg.CommandA != "HostsDnsLocalOp" {
			return false
		}
		var req struct {
			Action      string `json:"Action"`
			Hosts       string `json:"Hosts"`
			DnsAdapters string `json:"DnsAdapters"` // set 时：按网卡 DNS（JSON 数组文本）
		}
		_ = json.Unmarshal([]byte(msg.Data), &req)

		result := map[string]any{"Success": false}
		switch req.Action {
		case "get":
			raw := ReadFile(hostsKey)
			var r struct {
				OK    bool   `json:"ok"`
				Data  string `json:"data"`
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(raw), &r); err != nil {
				result["Error"] = "读取回包解析失败: " + err.Error()
				break
			}
			if !r.OK {
				// 未登记 / 未授权 / 权限不足都到这里；原文回给调用方便于提示
				result["Error"] = r.Error
				break
			}
			content, derr := base64.StdEncoding.DecodeString(r.Data)
			if derr != nil {
				result["Error"] = "内容解码失败: " + derr.Error()
				break
			}
			result["Success"] = true
			result["Hosts"] = string(content)
		case "set":
			if req.Hosts == "" {
				result["Error"] = "hosts 内容为空"
				break
			}
			wraw := WriteFile(hostsKey, []byte(req.Hosts))
			var w struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(wraw), &w); err != nil {
				result["Error"] = "写入回包解析失败: " + err.Error()
				break
			}
			if !w.OK {
				result["Error"] = w.Error
				break
			}
			result["Success"] = true
		case "dns-get":
			raw := DnsGet()
			var r struct {
				OK          bool         `json:"ok"`
				DnsAdapters []DnsAdapter `json:"dnsAdapters"`
				Error       string       `json:"error"`
			}
			if err := json.Unmarshal([]byte(raw), &r); err != nil {
				result["Error"] = "读取回包解析失败: " + err.Error()
				break
			}
			if !r.OK {
				result["Error"] = r.Error
				break
			}
			result["Success"] = true
			result["DnsAdapters"] = r.DnsAdapters
		case "dns-set":
			var adapters []DnsAdapter
			if jerr := json.Unmarshal([]byte(req.DnsAdapters), &adapters); jerr != nil {
				result["Error"] = "DnsAdapters 解析失败: " + jerr.Error()
				break
			}
			wraw := DnsSet(adapters)
			var w struct {
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			}
			if err := json.Unmarshal([]byte(wraw), &w); err != nil {
				result["Error"] = "写入回包解析失败: " + err.Error()
				break
			}
			if !w.OK {
				result["Error"] = w.Error
				break
			}
			result["Success"] = true
		default:
			result["Error"] = "invalid action: " + req.Action
		}

		out, _ := json.Marshal(result)
		// 回包给发起方：msg.Command4 是发起 GUI 的 UUID（控制器下发时带回）
		SendTCP("MainGui", "HostsDnsLocalOpResult", msg.Command4, "", string(out))
		return true // 已消费：控制器不再转发
	})
}
