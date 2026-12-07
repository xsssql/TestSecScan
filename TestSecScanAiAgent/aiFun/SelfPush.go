package aiFun

// SelfPush.go —— AiAgent 侧：「接收 GUI 推送的自身更新包 + 下次启动自替换」（2026-09-25）
//
// 与扫描节点侧（TestSecScanClient/scanFun/SelfPush.go）**同构**，只有两处差异，都是通道约束决定的：
//
//	差异一：指令入口不同。AiAgent 按 CommandA 分发（aiFun/TCPData.go），
//	        且**只接受 aiagent 通道**的指令 —— 所以控制器必须用 AiAgent 通道下发（见控制器 SelfPush.go）。
//	差异二：回执通道不同。AiAgent 用**自己的** aiagent 通道回传（同 excCommand 的理由），
//	        由控制器代它转发给发起 GUI；若发在 relayData 上会被 v2 通道白名单静默丢弃。
//
// 替换与落包的实现全部来自共享包 selfpush，故两个端的"文件占用处理"必然一致。

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/selfpush"
)

// selfPushConfigKey 是否允许接收 GUI 推送的自身更新包（默认允许，加固部署可关闭）。
const selfPushConfigKey = "selfpush.enabled"

// SelfPushEnabled 是否允许接收推送（默认 true；只有显式配成 false 才关）。
func SelfPushEnabled() bool {
	return strings.ToLower(strings.TrimSpace(conf.GetYaml(selfPushConfigKey, "true"))) != "false"
}

// TrySelfSwap 启动最早期调用（见 cmd/main.go，排在日志初始化之后、其余初始化之前）。
//
// 失败不影响启动：继续以当前版本运行，原因写入状态记录（GUI 会读到并显示）。
func TrySelfSwap() {
	if !SelfPushEnabled() {
		return
	}
	exe, err := selfpush.SelfExePath()
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-02"}, "", "无法定位自身可执行文件: "+err.Error())
		return
	}
	// 子进程输出写**系统日志**（与 AiAgent 既有 restartSelfProcess 同一约定：
	// 它原先用 AiConfig/restart-child.log，实测长期 0 字节，已改为续写当天系统日志）。
	applied, err := selfpush.ApplyAtStartup(exe, os.Args[1:], conf.SystemLogPath(), selfpush.DefaultSpawn)
	if applied {
		conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-01"}, "", exe)
		os.Exit(0)
	}
	if err != nil && !errors.Is(err, selfpush.ErrNoPending) {
		conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-02"}, "", err.Error())
	}
}

// HandleSelfPushCommand 处理自推送指令（CommandA = 指令名），返回是否已处理。
func (fun *AiFunClient) HandleSelfPushCommand(conn net.Conn, tcpData conf.TcpDataType) bool {
	switch tcpData.JsonCommandAndData.CommandA {
	case selfpush.CmdGetSelfHash:
		reply := selfpush.Inspect(selfpush.ComponentAiAgent, AgentVersion)
		reply.Enabled = SelfPushEnabled()
		replySelfPush(conn, tcpData, selfpush.CmdSelfHashResult, reply)
		return true

	case selfpush.CmdPushChunk:
		var req selfpush.ChunkPush
		if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
			replySelfPush(conn, tcpData, selfpush.CmdPushResult,
				selfpush.ChunkResult{Error: "分片请求解析失败：" + err.Error()})
			return true
		}
		// 组件身份必须匹配（2026-11-05）：防止 controller/scanner 包覆盖 AiAgent 自身。
		if !strings.EqualFold(req.Component, selfpush.ComponentAiAgent) {
			replySelfPush(conn, tcpData, selfpush.CmdPushResult, selfpush.ChunkResult{
				Component: req.Component,
				Error:     "组件不匹配：本端是 aiagent，拒绝 " + req.Component + " 的升级包",
			})
			return true
		}
		if !SelfPushEnabled() {
			replySelfPush(conn, tcpData, selfpush.CmdPushResult, selfpush.ChunkResult{
				Component: req.Component,
				Error:     "本节点已关闭自推送接收（" + selfPushConfigKey + "=false）",
			})
			return true
		}
		exe, err := selfpush.SelfExePath()
		if err != nil {
			replySelfPush(conn, tcpData, selfpush.CmdPushResult,
				selfpush.ChunkResult{Component: req.Component, Error: "无法定位自身可执行文件：" + err.Error()})
			return true
		}
		res := selfpush.ReceiveChunk(exe, req)
		if res.Done {
			conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-03"}, "", req.Version, res.Written)
		}
		if res.Error != "" {
			conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-04"}, "", res.Error)
		}
		replySelfPush(conn, tcpData, selfpush.CmdPushResult, res)
		return true
	}
	return false
}

// replySelfPush 回执：走本端 aiagent 通道 + Command3=发起 GUI 的 UUID（沿用 excCommand 约定）。
func replySelfPush(conn net.Conn, tcpData conf.TcpDataType, cmd string, payload any) {
	if err := tcpClient.SendTcpDataJson(conn, conf.AiChannel, cmd, tcpData.Command4Str, "", cmd, payload); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.SelfPush-04"}, "", err)
	}
}
