package scanFun

// ============================================================
// FingerLib.go —— 扫描节点指纹库同步的 TCP 处理（2026-10-23，2026-10-24 缓存逻辑迁 confType）
// ============================================================
// 库的唯一权威在控制器 finger_rule 表；节点缓存与引擎加载在 confType/FingerLibCache.go
// （scanVuln 的任务级 POC 过滤与 scanFun 的独立指纹任务共用一份，避免包循环依赖）。
// 本文件只做三件事：
//   - fingerLibSync：控制器下发全量库（gzip+AES，节点 POC 同款密钥）→ 解密解压 → 应用；
//   - sendFingerLibCheck：TCP 连接成功后上报本地 hash（不一致控制器会主动推库）；
//   - fingerLibReloadIfStale：任务执行前校验（控制器 hash 不一致现场 check 一次并短暂等待）。

import (
	"encoding/json"
	"net"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// fingerLibSync 控制器下发全量库（fingerLibSync 指令入口）。
// 控制器侧 SendTcpDataJson 传 []byte 会按 base64 编码进 JSON 字符串，
// 必须用 JsonCommandAndDataByte（Data []byte）二次反序列化拿到**解码后**的密文字节，
// 与 AddVuln 同口径。直接用 tcpData.JsonCommandAndData.Data（json.RawMessage）会把
// 带引号的 base64 文本原文当密文，GCM 认证永远失败（2026-10-24 修复）。
func fingerLibSync(conn net.Conn, tcpData conf.TcpDataType) {
	var wire conf.JsonCommandAndDataByte
	if err := json.Unmarshal(tcpData.Data, &wire); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Finger-03"}, "", err)
		return
	}
	enc := wire.Data
	if len(enc) == 0 {
		return
	}
	if err := conf.FingerLibApplyWire(enc, conf.GConf.POC.Key); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.Finger-03"}, "", err)
	}
}

// fingerLibReloadIfStale 任务执行前校验：控制器 hash 与本地不一致时现场 check 一次并短暂等待新库落地。
func fingerLibReloadIfStale(controllerHash string) {
	if controllerHash == "" {
		return
	}
	local := conf.FingerLibHash()
	if local == controllerHash {
		return
	}
	// 发 check 让控制器推库（异步到达），最多等 8 秒
	_ = conf.Call.SendTcpDataJson(nil, "scan", "fingerLibCheck", "", "", "fingerLibCheck", conf.FingerLibCheck{
		Hash: local, Version: conf.FingerLibShortVersion(local), Key: conf.GConf.POC.Key,
	})
	for i := 0; i < 16; i++ {
		time.Sleep(500 * time.Millisecond)
		if conf.FingerLibHash() == controllerHash {
			return
		}
	}
	conf.LogWarn(conf.LogOption{LangKey: "scan.Finger-07"}, "", conf.FingerLibShortVersion(local), conf.FingerLibShortVersion(controllerHash))
}

// sendFingerLibCheck TCP 连接成功后上报本地库 hash（不一致时控制器会主动推库）。
func sendFingerLibCheck() {
	hash := conf.FingerLibHash()
	req := conf.FingerLibCheck{Hash: hash, Version: conf.FingerLibShortVersion(hash), Key: conf.GConf.POC.Key}
	if err := conf.Call.SendTcpDataJson(nil, "scan", "fingerLibCheck", "", "", "fingerLibCheck", req); err != nil {
		conf.LogError(conf.LogOption{LangKey: "scan.Finger-04"}, "", err)
		return
	}
	if hash == "" {
		conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-05"}, "")
	} else {
		conf.LogInfo(conf.LogOption{LangKey: "scan.Finger-06"}, "", conf.FingerLibShortVersion(hash))
	}
}
