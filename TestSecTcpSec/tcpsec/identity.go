package tcpsec

// identity.go —— v2 传输的身份与授权（2026-09-19 新增）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 旧协议（v1）的「身份」是客户端在帧里**自报**的 UUID 与 Source 段，控制器原样采信：
// 任何拿到共享 TcpKey 的一方都能自报成任意节点（见 CLAUDE.md「TCP 协议重设计提案」第一章）。
//
// v2 把身份挪到**证书**上：节点注册后拿到一张由控制器内建 CA 签发的证书，证书 SAN 里写
// SPIFFE 风格 URI `spiffe://testsecscan/<role>/<uuid>`。控制器据此：
//   1. 用证书里的 UUID 覆盖帧里自报的 UUID 段（**戳记**，见 server.go stampIdentity）；
//   2. 用证书里的 role 覆盖 Source 段；
//   3. 按 role 做**通道级授权**（本文件 channelAllowed）—— 证书只回答「你是谁」，
//      授权才回答「你能发什么」，两者必须都有。
//
// 这样即使某个扫描节点被攻陷，它也发不出 GUI 管理类通道的指令。

import (
	"fmt"
	"strings"
)

// 角色取值。与证书 SAN、注册令牌的角色绑定、Source 段三者一一对应。
const (
	RoleGUI  = "gui"
	RoleScan = "scan"
	RoleAI   = "ai"
)

// uriPrefix SPIFFE 风格标识前缀。用 URI SAN 而不是 CN/DNS，是因为 URI SAN 是
// 「服务身份」的标准载体，且天然容纳「角色 + 实例」两段信息。
const uriPrefix = "spiffe://testsecscan/"

// BuildURI 生成证书 SAN 里的身份 URI。
func BuildURI(role, uuid string) string {
	return uriPrefix + role + "/" + uuid
}

// ParseURI 解析身份 URI，返回角色与 UUID。
func ParseURI(uri string) (role string, uuid string, err error) {
	rest, ok := strings.CutPrefix(uri, uriPrefix)
	if !ok {
		return "", "", fmt.Errorf("身份 URI 前缀不匹配: %q", uri)
	}
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("身份 URI 格式非法（应为 %s<role>/<uuid>）: %q", uriPrefix, uri)
	}
	role, uuid = parts[0], parts[1]
	if !ValidRole(role) {
		return "", "", fmt.Errorf("未知角色 %q（合法值: %s/%s/%s）", role, RoleGUI, RoleScan, RoleAI)
	}
	return role, uuid, nil
}

// ValidRole 角色是否合法。
func ValidRole(role string) bool {
	switch role {
	case RoleGUI, RoleScan, RoleAI:
		return true
	}
	return false
}

// sourceOfRole 角色 → 帧内 Source 段的取值。
// 口径与 config.TSCType.go 的 TcpServerMap.Source 注释一致：0=GUI 1=控制器 2=扫描节点 3=AiAgent。
// 注意 v1 下扫描节点自报的是 "1"（错的，见 scanFun/TcpClient.go 的 sourceByte），
// v2 一律由证书角色决定，不再采信自报值。
func sourceOfRole(role string) (string, bool) {
	switch role {
	case RoleGUI:
		return "0", true
	case RoleScan:
		return "2", true
	case RoleAI:
		return "3", true
	}
	return "", false
}

// channelAllow 角色 → 允许的一级通道（Command1Str）白名单，**默认拒绝**。
//
// 清单来源：控制器 dispatch/TcpData.go 的通道分发 switch，逐条核对各端实际发送的一级通道：
//   - GUI（electron）：MainGui
//   - 扫描节点（scanFun）：scan / relayData / ProcessedTraffic / waitHandle / other
//     （ProxyResponse / ProxyTunnelReady / ProxyTunnelData / ProxyTunnelClose 属于已下线的
//     "公网部署（tunnel）"隧道链路，2026-09-21 随该链路一起移除）
//   - AiAgent（aiFun）：aiagent
//
// HeartBeat 由 tcp.TcpServerReceivedData 独立处理（不落业务队列），对所有角色放行。
// 未列出的通道一律拒绝并告警——新增通道时必须同步这里，否则会被静默拦下（有测试兜底）。
var channelAllow = map[string]map[string]bool{
	RoleGUI: {
		"MainGui": true,
		// ProcessedTraffic 是**通用转发通道**（"控制器先处理、再按 Command3 转发到目标"），
		// 不是扫描节点独有的：GUI 的若干功能（内置插件配置保存、目录扫描模版删除、
		// 扫描过滤规则、日志页签的取列表/打包下载）本来就发在这个通道上。
		// 此前只放行 MainGui，导致这些帧被传输层静默丢弃（只留一条 Ctl.TcpSec-21），
		// 表现为"点了按钮没反应"（2026-09-22 定位）。
		//
		// 放开它为什么安全：该通道承载的是"请控制器处理"的请求，控制器会**自行决定**是否、
		// 以及转发给谁（Command3 目标由控制器侧校验）；真正能伪造节点身份的通道是 `scan` /
		// `relayData` / `aiagent`（假 SaveScanVuln、假 TaskScanCompleted…），那些仍然只对
		// 对应角色放行，本次不动。
		"ProcessedTraffic": true,
	},
	RoleScan: {
		"scan":             true,
		"relayData":        true,
		"ProcessedTraffic": true,
		"waitHandle":       true,
		"other":            true,
	},
	RoleAI: {
		"aiagent": true,
	},
}

// HeartbeatChannel 心跳通道：独立于业务通道，所有角色放行（与 v1 行为一致）。
const HeartbeatChannel = "HeartBeat"

// ChannelAllowed 该角色能否在给定一级通道上发送。
func ChannelAllowed(role, command1 string) bool {
	if command1 == HeartbeatChannel {
		return true
	}
	allow, ok := channelAllow[role]
	if !ok {
		return false
	}
	return allow[command1]
}
