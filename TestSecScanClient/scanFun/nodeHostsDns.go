package scanFun

// nodeHostsDns.go —— Hosts/DNS 管理工具：扫描节点侧读取/设置本机系统 Hosts 与 DNS
// （2026-09-27）。控制器经 ToGuiChannel 转发 HostsDnsOp（Command3=节点 UUID，
// Command4=发起 GUI UUID），本文件执行后按 relayData 原路回传发起 GUI
// （与 excCommand 回包同一模式：relayData → 控制器通用中转 → GUI）。
// 读能力 GetHosts/GetDNSAdapters 与整文覆盖 WriteHostsContent 见 linuxMacWin 包
// （HostsDnsRead.go / DnsAdapters*.go）；写 DNS 复用 SetDNSServers（全局）与
// SetDNSAdapter（按网卡定向，2026-09-28 扩展）。

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/linuxMacWin"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
)

// handleHostsDnsOp 处理 Hosts/DnsOp 指令：
// Data = {Action:"get"|"set", Hosts, Dns, DnsAdapters, Plugin, PluginName}
// （DnsAdapters=按网卡 DNS JSON，set 时非空优先于全局 Dns；get 响应回带 DnsAdapters 明细 + Dns 聚合列表）
//
// ★ 2026-10-13 加插件目录沙箱的能力门禁：本机 hosts 是"插件目录以外"的系统文件，
// 按注册表（来源端=scan + 插件 + 路径 + 权限位）判定，未登记自动登记并拒绝
// （此前直通 ⇒ 权限位一个没开也能读到 hosts，用户实测报障）。
// DNS 与 hosts 同属一次能力访问，用同一个 hosts 路径做门禁键（注册表是路径维度的，
// 各端 DNS 实现路径不统一——Windows 走注册表、Linux 走 resolv.conf——无法作为门禁键）。
func (fun *ScanFunClient) handleHostsDnsOp(conn net.Conn, tcpData conf.TcpDataType) {
	var req struct {
		Action      string `json:"Action"`
		Hosts       string `json:"Hosts"`
		Dns         string `json:"Dns"`
		DnsAdapters string `json:"DnsAdapters"`
		Plugin      string `json:"Plugin"`
		PluginName  string `json:"PluginName"`
	}
	_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &req)
	// 门禁在**业务执行之前**：拒绝时一个字节都不落地（读也不例外 —— 读也要授权）
	if reason := wasmApp.FsCapabilityGate(req.Plugin, req.PluginName, linuxMacWin.HostsPath(), req.Action); reason != "" {
		result := map[string]any{"Success": false, "Error": reason}
		_ = fun.SendTcpDataJson(conn, "relayData", "HostsDnsOpResult", tcpData.Command4Str, "", "HostsDnsOpResult", result)
		return
	}
	result := map[string]any{"Success": false}
	switch req.Action {
	case "get":
		hosts, herr := linuxMacWin.GetHosts()
		adapters, derr := linuxMacWin.GetDNSAdapters()
		if herr != nil {
			result["Error"] = herr.Error()
		}
		if derr != nil && result["Error"] == nil {
			result["Error"] = derr.Error()
		}
		result["Hosts"] = hosts
		if derr == nil {
			result["Dns"] = linuxMacWin.AggregateAdapterDns(adapters)
			result["DnsAdapters"] = adapters
		} else {
			result["Dns"] = []string{}
		}
		result["Success"] = herr == nil && derr == nil
	case "set":
		var firstErr error
		if strings.TrimSpace(req.Hosts) != "" {
			if err := linuxMacWin.WriteHostsContent(req.Hosts); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if strings.TrimSpace(req.DnsAdapters) != "" {
			if err := applyDnsAdapters(req.DnsAdapters); err != nil && firstErr == nil {
				firstErr = err
			}
		} else if strings.TrimSpace(req.Dns) != "" {
			if err := linuxMacWin.SetDNSServers(req.Dns); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		result["Success"] = firstErr == nil
		if firstErr != nil {
			result["Error"] = firstErr.Error()
		}
	default:
		result["Error"] = "invalid action: " + req.Action
	}
	// 回传发起 GUI：Command4Str = 发起 GUI UUID（控制器下发时已带回），
	// 经 relayData → 控制器通用中转 → GUI（与 excCommand 回包同一模式）
	_ = fun.SendTcpDataJson(conn, "relayData", "HostsDnsOpResult", tcpData.Command4Str, "", "HostsDnsOpResult", result)
}

// applyDnsAdapters 解析按网卡 DNS JSON（[{Name,Index,Dns}]）并逐网卡定向设置；
// 单个网卡失败不中断其余网卡，返回第一个错误。
func applyDnsAdapters(jsonText string) error {
	var list []linuxMacWin.DNSAdapter
	if err := json.Unmarshal([]byte(jsonText), &list); err != nil {
		return fmt.Errorf("DnsAdapters 解析失败: %w", err)
	}
	var firstErr error
	for _, a := range list {
		if err := linuxMacWin.SetDNSAdapter(a, a.Dns); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
