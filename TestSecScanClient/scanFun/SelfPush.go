package scanFun

// SelfPush.go —— 扫描节点侧：「接收 GUI 推送的自身更新包 + 下次启动自替换」（2026-09-25）
//
// ============================================================================
// 节点侧只做三件事
// ============================================================================
//  1. 上报自身可执行文件的 sha256（GUI 据此判断"要不要推"）；
//  2. 接收分片并落成 <exe>.new（**不动正在运行的自己**）；
//  3. 启动时若有 <exe>.new，替换自身并拉起新进程。
//
// 为什么替换只能在启动期（用户需求里也点出的"文件占用"）：
//   Windows 上运行中的 exe **可以改名、不能覆盖、不能删除**；Linux 上写运行中的二进制会得到
//   ETXTBSY。所以"收到就替换"在任何平台上都不成立。详见共享包 selfpush 的 doc.go。
//
// 依赖的共享实现：github.com/xsssql/TestSecScan/TestSecTcpSec/selfpush
// （三端共用同一份协议结构体与替换算法，避免各写一份漂移）

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/selfpush"
)

// selfPushConfigKey 是否允许接收 GUI 推送的自身更新包（默认允许）。
//
// 保留开关的理由：这条通道能让管理端替换本节点的可执行文件，安全级别等同于"获得本机执行权限"。
// 默认允许是因为 GUI/控制器本来就是这个系统的可信管理侧（已能下发扫描配置、插件、MITM 根证书、
// 并在节点上执行命令）；加固部署时可置 selfpush.enabled=false 一键关掉。
const selfPushConfigKey = "selfpush.enabled"

// SelfPushEnabled 是否允许接收推送（默认 true；只有显式配成 false 才关）。
func SelfPushEnabled() bool {
	return strings.ToLower(strings.TrimSpace(conf.GetYamlStr(selfPushConfigKey, "true"))) != "false"
}

// TrySelfSwap 启动最早期调用（见 cmd/main.go 第一行）。
//
// 调用越早越好：替换成功会立刻 os.Exit(0)，越晚调用就越可能"已经连上控制器、起了任务协程"再退。
// 失败**不影响启动**：继续以当前版本运行，原因同时写入状态记录（GUI 会读到并显示）。
func TrySelfSwap() {
	if !SelfPushEnabled() {
		return
	}
	exe, err := selfpush.SelfExePath()
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-02"}, "", "无法定位自身可执行文件: "+err.Error())
		return
	}
	// 用 conf.RestartChildLogPath() 作子进程日志：与既有的「重启自身」共用一份日志约定，
	// 用户排障时不必再记第二个日志路径。
	applied, err := selfpush.ApplyAtStartup(exe, os.Args[1:], conf.RestartChildLogPath(), selfpush.DefaultSpawn)
	if applied {
		conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-01"}, "", exe)
		os.Exit(0)
	}
	if err != nil && !errors.Is(err, selfpush.ErrNoPending) {
		conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-02"}, "", err.Error())
	}
}

// HandleSelfPushCommand 处理自推送指令，返回是否已处理。
//
// 指令由控制器经 `relayData` 通道转发（与 excCommand 同路径），回执同样走 relayData，
// Command3 填发起 GUI 的 UUID，控制器据此转回 GUI。
func (fun *ScanFunClient) HandleSelfPushCommand(conn net.Conn, tcpData conf.TcpDataType) bool {
	switch tcpData.Command2Str {
	case selfpush.CmdGetSelfHash:
		reply := selfpush.Inspect(selfpush.ComponentScanner, NodeVersion)
		reply.Enabled = SelfPushEnabled()
		fun.replySelfPush(conn, tcpData, selfpush.CmdSelfHashResult, reply)
		return true

	case selfpush.CmdPushChunk:
		var req selfpush.ChunkPush
		if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
			fun.replySelfPush(conn, tcpData, selfpush.CmdPushResult,
				selfpush.ChunkResult{Error: "分片请求解析失败：" + err.Error()})
			return true
		}
		// 组件身份必须匹配（2026-11-05）：此前只校验"是不是已知组件名"，
		// 把 controller/aiagent 的包推给扫描节点也会被接收并替换自身。
		if !strings.EqualFold(req.Component, selfpush.ComponentScanner) {
			fun.replySelfPush(conn, tcpData, selfpush.CmdPushResult, selfpush.ChunkResult{
				Component: req.Component,
				Error:     "组件不匹配：本端是 scanner，拒绝 " + req.Component + " 的升级包",
			})
			return true
		}
		if !SelfPushEnabled() {
			fun.replySelfPush(conn, tcpData, selfpush.CmdPushResult, selfpush.ChunkResult{
				Component: req.Component,
				Error:     "本节点已关闭自推送接收（" + selfPushConfigKey + "=false）",
			})
			return true
		}
		exe, err := selfpush.SelfExePath()
		if err != nil {
			fun.replySelfPush(conn, tcpData, selfpush.CmdPushResult,
				selfpush.ChunkResult{Component: req.Component, Error: "无法定位自身可执行文件：" + err.Error()})
			return true
		}
		res := selfpush.ReceiveChunk(exe, req)
		if res.Done {
			// 只在"提交成功"时打一条：40MB 的包有 80 片，逐片打日志会把日志刷爆
			conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-03"}, "", req.Version, res.Written)
		}
		if res.Error != "" {
			conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-04"}, "", res.Error)
		}
		fun.replySelfPush(conn, tcpData, selfpush.CmdPushResult, res)
		return true
	}
	return false
}

// replySelfPush 回执：relayData + Command3=发起 GUI 的 UUID（沿用 excCommand 的回包约定）。
func (fun *ScanFunClient) replySelfPush(conn net.Conn, tcpData conf.TcpDataType, cmd string, payload any) {
	if err := fun.SendTcpDataJson(conn, "relayData", cmd, tcpData.Command4Str, "", cmd, payload); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.SelfPush-04"}, "", err)
	}
}
