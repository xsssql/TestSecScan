package aiFun

// hostsDns.go —— Hosts/DNS 管理工具：AiAgent 侧读取/设置本机系统 Hosts 与 DNS
// （2026-09-27）。控制器经 aiagent 通道下发 HostsDnsOp（Command4=发起 GUI UUID），
// 本文件执行后**走本端自己的 aiagent 通道回传**——与 excCommand 回传同一口径：
// v2 白名单不给 ai 放开 relayData，由控制器代转给发起 GUI（dispatch/TcpData.go
// aiagent 分支的 HostsDnsOpResult 转发）。
// 读能力 GetHosts/GetDNSAdapters 与整文覆盖 WriteHostsContent 见 linuxMacWin 包
// （HostsDnsRead.go / DnsAdapters*.go）；写 DNS 复用 SetDNSServers（全局）与
// SetDNSAdapter（按网卡定向，2026-09-28 扩展）。

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"

	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/linuxMacWin"
)

// handleHostsDnsOp 处理 HostsDnsOp 指令：
// Data = {Action:"get"|"set", Hosts, Dns, DnsAdapters}（DnsAdapters=按网卡 DNS JSON，
// set 时非空优先于全局 Dns；get 响应回带 DnsAdapters 明细 + Dns 聚合列表）
func handleHostsDnsOp(conn net.Conn, tcpData conf.TcpDataType) {
	var req struct {
		Action      string `json:"Action"`
		Hosts       string `json:"Hosts"`
		Dns         string `json:"Dns"`
		DnsAdapters string `json:"DnsAdapters"`
		// ★ 来源插件（2026-10-13）：插件目录沙箱的能力门禁靠它把"谁要读"对上注册表
		Plugin     string `json:"Plugin"`
		PluginName string `json:"PluginName"`
	}
	_ = json.Unmarshal(tcpData.JsonCommandAndData.Data, &req)
	// 门禁在**业务执行之前**：拒绝时一个字节都不落地（读也不例外 —— 读也要授权）。
	// 此前这里直通 ⇒ 权限位一个没开、插件照样能读取本机 hosts（用户实测报障）。
	if reason := FsCapabilityGate(req.Plugin, req.PluginName, linuxMacWin.HostsPath(), req.Action); reason != "" {
		denied := map[string]any{"Success": false, "Error": reason}
		_ = tcpClient.SendTcpDataJson(conn, conf.AiChannel, "HostsDnsOpResult", tcpData.Command4Str, "", "HostsDnsOpResult", denied)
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
	// 回传发起 GUI：Command4Str = 发起 GUI UUID，走本端 aiagent 通道（控制器代转）
	_ = tcpClient.SendTcpDataJson(conn, conf.AiChannel, "HostsDnsOpResult", tcpData.Command4Str, "", "HostsDnsOpResult", result)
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
