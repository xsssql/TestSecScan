//go:build ignore

package main

// ============================================================
// Hosts/DNS 管理工具 —— AiAgent wasm 插件（第三方参考实现）
//
// 定位：AiAgent 端的 hosts 能力，**只用平台公开的插件接口**，不依赖任何内置 hostsdns 指令。
//
// 同一个插件 id（plugin-hostsdns-0001）在四个端各有一份实现：
//   - gui/<id>/        Vue 页面插件（iframe + tss-sdk）
//   - Controller/<id>/ 控制器 wasm 插件（ctl_read_file / ctl_write_file）
//   - scan/<id>/       扫描节点 wasm 应用插件（app_read_file / app_write_file）
//   - aiagent/<id>/    本文件：AiAgent wasm 插件（aia_read_file / aia_write_file）
// 四端各自在**自己机器上**读写本机 hosts —— 正是「插件目录沙箱」按来源端（Host）分条登记的设计初衷。
//
// AiAgent 插件运行模型（与控制器插件的 ctlcore 同构，写法可直接迁移）：
//   宿主把每条 TCP 消息 JSON 写 stdin → 实例化即调 _start（执行 main）→ 插件写 stdout（[INIT]/[RESP]）。
//   插件 init 里用 Subscribe 声明关心哪些消息，命中的才被投递。
//
// 本插件订阅**自有指令** "HostsDnsLocalOp"（不占用任何内置指令），演示本机 hosts/DNS 读写：
//
//	请求 Data: {"Action":"get"|"set","Hosts":"<set 时生效>"}
//	回包：SendTCP 未提供（AiAgent 侧回包由业务指令自身走 aiagent 通道）——
//	     故本插件只演示"读并记日志"，把结果写入插件目录内文件供排查（沙箱内相对路径无需授权）。
//
// ★ 授权：aia_read_file / aia_write_file 走「插件目录沙箱」注册表，
// 按「来源端=aiagent + 本插件 + 路径 + 权限位」判定；登记 ≠ 放行。
//
// 构建（自包含，仅标准库）：
//
//	cd src && GOOS=wasip1 GOARCH=wasm go build -o ../build/aiagent.wasm .
//
//tss:buildmode command
//
// ↑ 这行"构建模式自声明"是给**插件商店构建服务 / build-plugins.sh** 读的：AiAgent 宿主以
//   **_start** 驱动（实例化时自动执行 main，main 内完成"读 stdin → 处理 → 写 stdout"），
//   故本端必须**普通命令模块**，**不要**加 -buildmode=c-shared。
//   （对照：扫描节点**应用插件**恰恰相反，必须 c-shared；两种都能编过、只有真加载才炸。）
// ============================================================

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// 逻辑键：跨平台读写本机 hosts（宿主按当前平台解析）
const hostsKey = "system.hosts"

// readStateFile 记录用文件（插件目录内相对路径 —— 沙箱内读写无需外部授权）
const readStateFile = "data/hosts-read-state.json"

func init() {
	SetInfo("Hosts/DNS 管理工具（AiAgent 端）", "1.0.0")
	Subscribe("", "", "HostsDnsLocalOp")
	Capability("tcp.handle")

	Handle(func(msg Msg) bool {
		if msg.CommandA != "HostsDnsLocalOp" {
			return false
		}
		var req struct {
			Action      string `json:"Action"`      // get | dns-get
			DnsAdapters string `json:"DnsAdapters"` // dns-set 时：按网卡 DNS（JSON 数组文本）
		}
		_ = json.Unmarshal([]byte(msg.Data), &req)

		state := map[string]any{"action": req.Action, "ok": false}
		// DNS 分支（2026-10-13）：DNS 不是文件（Windows 注册表 / macOS scutil），
		// 走宿主的语义化能力 DnsGet/DnsSet（授权键 system.dns）。
		// 2026-10-23：hosts 读取移到 else 分支——此前无论 action 是什么都先读一遍 hosts，
		// dns-get 也白读一次（日志里重复的 hosts 读取记录来源之一）。
		if req.Action == "dns-get" {
			raw := DnsGet()
			var r struct {
				OK          bool         `json:"ok"`
				DnsAdapters []DnsAdapter `json:"dnsAdapters"`
				Error       string       `json:"error"`
			}
			if json.Unmarshal([]byte(raw), &r) == nil && r.OK {
				state["ok"] = true
				state["dnsAdapters"] = r.DnsAdapters
			} else if r.Error != "" {
				state["error"] = r.Error
				Log("读取 DNS 被拒（需管理员在「插件商店 > 设置 > 插件目录沙箱」为 aiagent 端开启 system.dns 读权限）: " + r.Error)
			}
		} else {
			// 演示：读取本机 hosts（走沙箱授权），统计有效行数并落一份状态文件到插件目录
			raw := ReadFile(hostsKey)
			var r struct {
				OK    bool   `json:"ok"`
				Data  string `json:"data"`
				Error string `json:"error"`
			}
			if json.Unmarshal([]byte(raw), &r) == nil && r.OK {
				content, _ := base64.StdEncoding.DecodeString(r.Data)
				state["ok"] = true
				state["lines"] = countHostsLines(string(content))
			} else if r.Error != "" {
				state["error"] = r.Error
				Log("读取本机 hosts 被拒（需管理员在「插件商店 > 设置 > 插件目录沙箱」为 aiagent 端开启读权限）: " + r.Error)
			}
		}
		if b, err := json.Marshal(state); err == nil {
			// 插件目录内相对路径：沙箱内，不需要外部授权
			_ = WriteFile(readStateFile, b)
		}
		return false // 不消费：主流程照常处理该指令（AiAgent 侧 hostDns 业务仍会执行）
	})
}

// countHostsLines 统计有效记录行数（跳过注释与空行）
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
