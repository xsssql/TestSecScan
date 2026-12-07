package scanFun

// MitmRootCert.go —— 扫描节点侧 MITM 根证书的接收 / 上报 / 安装（2026-09-23 新增）
//
// ============================================================================
// 协议（控制器 ↔ 扫描节点）
// ============================================================================
// 所有帧都走 `scan` 一级通道、`SendTcpDataJson` 两层包裹：
//
//	分发名（Command2/CommandA）        方向          载荷
//	SaveMitmRootCert                  控制器 → 节点  mitmca.Bundle（证书 + 私钥）
//	InstallMitmRootCert               控制器 → 节点  MitmCertInstallRequest（要装到哪台机器）
//	MitmCertStatus                    节点 → 控制器  RootCertStatus（本机证书指纹/是否就绪）
//
// `SaveMitmRootCert` 由控制器在**节点注册时**推送（保证所有节点用同一张根证书），
// 节点侧也可以主动用 `MitmCertStatus` 上报自己的指纹供控制器核对。
//
// ============================================================================
// 为什么"安装"要下发指令而不是节点自己装
// ============================================================================
// 用户点的是 GUI 上的「自动安装根证书」，所以要装的是**用户自己那台机器**的信任库
// （用户浏览器跑在那里），而不是扫描节点。但安装动作必须由扫描节点执行（证书在它磁盘上、
// 且抓包也由它做）。因此控制器把"请把这台机器的证书装到你的系统信任库"下发给节点，
// 节点执行后把结果回传，控制器聚合后展示给 GUI。

import (
	"encoding/json"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/mitmca"
)

// 键名常量：控制器侧同名常量见 dispatch/MitmRootCert.go，必须逐字一致。
const (
	// cmdMitmCertNeedUpload 控制器 → 节点：控制器没有根证书，请上传你本机那份
	cmdMitmCertNeedUpload = "MitmCertNeedUpload"
	// cmdUploadMitmRootCert 节点 → 控制器：上传本机根证书
	cmdUploadMitmRootCert = "UploadMitmRootCert"
	// cmdSaveMitmGMRootCert 控制器 → 节点：下发国密根证书（2026-11-03）
	cmdSaveMitmGMRootCert = "SaveMitmGMRootCert"
)

// InitMitmRootCert 启动时准备根证书（本地有就用，没有就兜底自签）。
//
// 兜底自签的理由见 mitmProxyCA.go：可用性优先，且控制器注册下发会立刻覆盖。
func InitMitmRootCert() {
	generated, err := EnsureMitmRootCert()
	if err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-03"}, "", err)
		return
	}
	st := CurrentRootCertStatus()
	if generated {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmCert-04"}, "", st.Dir, st.Fingerprint)
	} else {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmCert-05"}, "", st.Fingerprint)
	}
}

// InitMitmGMRootCert 启动时准备国密根证书（2026-11-03）。
//
// 与 RSA 那套同口径：本地有就用，没有就兜底自签；控制器注册下发会覆盖。
// 国密证书缺失不影响普通 HTTPS 抓包，因此生成失败只记日志、不阻断启动。
func InitMitmGMRootCert() {
	generated, err := EnsureMitmGMRootCert()
	if err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-23"}, "", err)
		return
	}
	st := CurrentGMRootCertStatus()
	if generated {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmCert-24"}, "", st.Dir, st.Fingerprint)
	} else {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmCert-25"}, "", st.Fingerprint)
	}
}

// SaveMitmRootCert 接收控制器下发的根证书（Command2 = "SaveMitmRootCert"）。
//
// 指纹一致时不做任何事（不写盘、不重启代理）——节点每次注册都会收到这条指令，
// 若无条件重启，用户会看到"节点一上线被动代理就断一下"。
func SaveMitmRootCert(data []byte, targetUUID string) error {
	if err := conf.IsJSONBytesAntiDoS(data, 10, 15, targetUUID); err != nil {
		return err
	}

	var bundle mitmca.Bundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-06"}, "", err)
	}

	applied, restarted, err := ApplyRootCert(&bundle)
	if err != nil {
		return conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-07"}, "", err)
	}

	st := CurrentRootCertStatus()
	if !applied {
		conf.LogInfo(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-08"}, "", st.Fingerprint)
		return nil
	}

	conf.LogInfo(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-09"}, "",
		st.Fingerprint, restarted, st.Dir)
	return nil
}

// SaveMitmGMRootCert 接收控制器下发的国密根证书（Command2 = "SaveMitmGMRootCert"，2026-11-03）。
//
// 与 RSA 证书同口径：指纹一致时不做任何事，避免节点每次注册都重启被动代理。
func SaveMitmGMRootCert(data []byte, targetUUID string) error {
	if err := conf.IsJSONBytesAntiDoS(data, 10, 15, targetUUID); err != nil {
		return err
	}

	var bundle mitmca.GMBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-26"}, "", err)
	}

	applied, restarted, err := ApplyGMRootCert(&bundle)
	if err != nil {
		return conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-27"}, "", err)
	}

	st := CurrentGMRootCertStatus()
	if !applied {
		conf.LogInfo(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-28"}, "", st.Fingerprint)
		return nil
	}

	conf.LogInfo(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-29"}, "",
		st.Fingerprint, restarted, st.Dir)
	return nil
}

// UploadMitmRootCert 把本机根证书上传给控制器（Command2 = "UploadMitmRootCert"）。
//
// 触发时机：节点启动/重连后上报 MitmCertStatus，控制器发现自己没有证书时回
// `MitmCertNeedUpload`；节点收到后调用本函数。控制器只采纳**第一份**上传，
// 随后把它广播给所有节点 —— 这样即使控制器生成失败，10 个节点最终仍只有一张证书。
func UploadMitmRootCert(fun *ScanFunClient, replyTo string) {
	if _, err := EnsureMitmRootCert(); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-22"}, "", err)
		return
	}
	st := CurrentRootCertStatus()
	bundle := mitmca.CurrentBundle()
	if !st.Ready || bundle == nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-22"}, "", "本机没有可用的根证书")
		return
	}

	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmCert-20"}, "", st.Dir, st.Fingerprint)
	payload := struct {
		NodeUUID string         `json:"NodeUUID"`
		NodeName string         `json:"NodeName"`
		Bundle   *mitmca.Bundle `json:"Bundle"`
	}{
		NodeUUID: conf.GConf.UUID,
		NodeName: nodeDisplayName(),
		Bundle:   bundle,
	}
	conn := fun.GetTcpConn()
	if conn == nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-21"}, "", "TCP 连接为空")
		return
	}
	if err := fun.SendTcpDataJson(conn, "scan", cmdUploadMitmRootCert, "", replyTo, cmdUploadMitmRootCert, payload); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-21"}, "", err)
	}
}

// MitmCertInstallRequest 控制器下发的证书安装请求。
//
// 之所以带 ReqID：安装是同步动作（要执行命令、可能耗时数秒），控制器侧用等待表按
// ReqID 收结果再聚合给 GUI——与日志收集（NodeLogCollect.go）同一手法。
type MitmCertInstallRequest struct {
	// ReqID 请求 ID，节点回执时原样带回
	ReqID string `json:"ReqID"`
	// SourceUUID 发起安装的 GUI UUID（回执里带回，便于控制器定向转发）
	SourceUUID string `json:"SourceUUID"`
}

// MitmCertInstallResult 节点回传的安装结果。
//
// 协议结构体镜像：与控制器 `dispatch.MitmCertInstallResult` **逐字镜像**（2026-10-16 加 Code 时同步）。
type MitmCertInstallResult struct {
	ReqID string `json:"ReqID"`
	// NodeUUID/NodeName 哪个节点执行的（多节点聚合展示用）
	NodeUUID string `json:"NodeUUID"`
	NodeName string `json:"NodeName"`
	// OK 是否安装成功
	OK bool `json:"OK"`
	// NeedRoot 失败是否因权限不足（GUI 据此提示"请用管理员/root 重试"）
	NeedRoot bool `json:"NeedRoot"`
	// Platform windows/darwin/linux
	Platform string `json:"Platform"`
	// Method 实际生效方式（cryptoapi/certutil/system-keychain/ca-certificates…）
	Method string `json:"Method"`
	// Code 结果短代码（语言无关，GUI 按界面语言渲染文案；取值见 mitmca.Code* 常量）
	Code string `json:"Code"`
	// Message 面向用户的中文说明（GUI 认不出 Code 时的兜底；节点日志也用它）
	Message string `json:"Message"`
	// Fingerprint 本节点当前根证书指纹（多节点一致性核对）
	Fingerprint string `json:"Fingerprint"`
	// Tried 已尝试过的方式（失败排查用）
	Tried []string `json:"Tried,omitempty"`
}

// InstallMitmRootCert 处理控制器的"自动安装根证书"指令（Command2 = "InstallMitmRootCert"）。
//
// 执行流程：本地证书齐全 → 调 mitmca.InstallSystemRoot 装进系统信任库 → 回执。
// 无论成功失败都回执（用户明确要求：安装与否都要提示）。
func InstallMitmRootCert(fun *ScanFunClient, data []byte, targetUUID string) {
	// replyTo 是请求帧的 Command4（控制器放入的 reqID）：回执时原样带回，
	// 控制器据此把结果交回等待者（与日志收集同一约定，见 NodeLog.go）。
	replyTo := targetUUID

	var req MitmCertInstallRequest
	if err := json.Unmarshal(data, &req); err != nil {
		// 请求体解析失败也要回执：否则控制器侧的等待会一直挂到超时，用户看不到任何反馈
		conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-10"}, "", err)
		fun.replyMitmCertInstall("", replyTo, MitmCertInstallResult{
			NodeUUID: conf.GConf.UUID,
			NodeName: nodeDisplayName(),
			OK:       false,
			Code:     mitmca.CodeFailed,
			Message:  "安装请求数据格式错误: " + err.Error(),
		})
		return
	}

	// 证书不在本地（既没被下发也没兜底生成）时先补一份：否则安装动作无从下手
	if st := CurrentRootCertStatus(); !st.Ready {
		if _, err := EnsureMitmRootCert(); err != nil {
			conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-11"}, "", err)
			fun.replyMitmCertInstall(req.ReqID, replyTo, MitmCertInstallResult{
				NodeUUID: conf.GConf.UUID,
				NodeName: nodeDisplayName(),
				OK:       false,
				Code:     mitmca.CodeNoCert,
				Message:  "本机没有可用的根证书，且生成失败: " + err.Error(),
			})
			return
		}
	}

	st := CurrentRootCertStatus()
	out := mitmca.InstallSystemRoot(st.Dir)

	result := MitmCertInstallResult{
		ReqID:       req.ReqID,
		NodeUUID:    conf.GConf.UUID,
		NodeName:    nodeDisplayName(),
		OK:          out.OK,
		NeedRoot:    out.NeedRoot,
		Platform:    out.Platform,
		Method:      out.Method,
		Code:        out.Code,
		Message:     out.Message,
		Fingerprint: st.Fingerprint,
		Tried:       out.Tried,
	}

	if out.OK {
		conf.LogInfo(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-12"}, "",
			out.Platform, out.Method, st.Fingerprint)
	} else {
		conf.LogError(conf.LogOption{TargetUUID: targetUUID, LangKey: "scan.MitmCert-13"}, "",
			out.Platform, out.Message)
	}

	fun.replyMitmCertInstall(req.ReqID, replyTo, result)
}

// replyMitmCertInstall 回传安装结果。
//
// 走 `scan` 一级通道（与控制器的分发分支一致）：回执必须由**控制器**处理（按 ReqID
// 唤醒等待方并聚合），走 relayData 会被当成"转发给别的节点"原样送走，永远到不了等待表。
// Command4 传请求帧带回来的 reqID（replyTo），控制器按它路由回等待表；
// 留空会被 SendTcpDataJson 自动填成本节点 UUID，控制器查不到等待者 → 结果被静默丢弃。
func (fun *ScanFunClient) replyMitmCertInstall(reqID string, replyTo string, result MitmCertInstallResult) {
	conn := fun.GetTcpConn()
	if conn == nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-16"}, "", reqID)
		return
	}
	if err := fun.SendTcpDataJson(conn, "scan", "MitmCertInstallResult", "", replyTo, "MitmCertInstallResult", result); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-17"}, "", reqID, err)
	}
}

// ReportMitmCertStatus 主动上报本机证书状态（注册后调用，供控制器核对指纹一致性）。
func (fun *ScanFunClient) ReportMitmCertStatus() {
	conn := fun.GetTcpConn()
	if conn == nil {
		return
	}
	st := CurrentRootCertStatus()
	gmSt := CurrentGMRootCertStatus()
	payload := struct {
		NodeUUID    string `json:"NodeUUID"`
		NodeName    string `json:"NodeName"`
		Ready       bool   `json:"Ready"`
		Fingerprint string `json:"Fingerprint"`
		Source      string `json:"Source"`
		Dir         string `json:"Dir"`
		CreatedAt   string `json:"CreatedAt"`
		// 国密根证书状态（2026-11-03）：控制器据此比对并补发
		GMReady       bool   `json:"GMReady"`
		GMFingerprint string `json:"GMFingerprint"`
	}{
		NodeUUID:      conf.GConf.UUID,
		NodeName:      nodeDisplayName(),
		Ready:         st.Ready,
		Fingerprint:   st.Fingerprint,
		Source:        st.Source,
		Dir:           st.Dir,
		CreatedAt:     st.CreatedAt,
		GMReady:       gmSt.Ready,
		GMFingerprint: gmSt.Fingerprint,
	}
	if err := fun.SendTcpDataJson(conn, "scan", "MitmCertStatus", "", "", "MitmCertStatus", payload); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.MitmCert-18"}, "", err)
	}
}

// nodeDisplayName 节点显示名（未配置时退回 UUID 前 8 位，保证多节点聚合时能区分）
func nodeDisplayName() string {
	name := conf.GetYamlStr("scan.NodeName", "")
	if name != "" {
		return name
	}
	uuid := conf.GConf.UUID
	if len(uuid) > 8 {
		return uuid[:8]
	}
	return uuid
}

// 保证 time 被引用（回执时间戳留给后续扩展；当前由控制器侧记录接收时间）
var _ = time.Now
