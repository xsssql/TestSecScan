package scanFun

import (
	"bytes"
	"encoding/json"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	T "github.com/xsssql/tools/tools"
	"strings"
)

// SaveDnsLogPluginConfig 保存DnsLog Payload到文件并将配置解析到全局配置conf.GConf.POC.DnsLogPluginConfig，默认保存路径为 conf.GetDIr()+"/ScanConfig/dnsLogScan.yaml"
//
// TargetUUID 目标UUID,用于打印日志
func SaveDnsLogPluginConfig(data []byte, TargetUUID string) error {
	if len(bytes.TrimSpace(data)) == 0 {
		// 空 body = 控制器那边也没有 DNSLog 配置可下发（首启常见），
		// 不是"解析失败"，别拿 ERROR 吓人（实测首启必打一条 unexpected end of JSON input）。
		conf.LogDebug(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.SaveDnsLogPluginConfig-06"}, "")
		return nil
	}
	err := conf.IsJSONBytesAntiDoS(data, 10, 15, TargetUUID)
	if err != nil {
		return err
	}
	var dnsLog conf.DnsLogPluginConfig
	err = json.Unmarshal(data, &dnsLog)
	if err != nil { //保存DNSLog配置解析json错误 %v
		return conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.SaveDnsLogPluginConfig-01"}, "", err)
	}

	if dnsLog.PlatformUrl == "" {
		// 平台 URL 为空：可能是反连平台未连接时的运行时同步（ConnectSuccess=false），
		// 不再拒绝，仅提示并继续更新命中/连接状态等运行时字段。
		// 注释已说明"不再拒绝，仅提示"，级别却仍是 ERROR → 与随后必然出现的 -05 成功日志自相矛盾。
		conf.LogWarn(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.SaveDnsLogPluginConfig-02"}, "")
	}

	if len(dnsLog.Payloads) == 0 {
		// Payload 为空：自动申请/运行时同步阶段允许（用户尚未配置 Payload），仅提示。
		conf.LogWarn(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.SaveDnsLogPluginConfig-03"}, "")
	}

	newPayload := make([]string, 0)
	for _, payload := range dnsLog.Payloads {
		if strings.HasPrefix(payload, "0x") {
			tempPayload, err := T.HexStringToBytes(payload) //使用Hex解码后直接放内存
			if err == nil {
				payload = T.ToStr(tempPayload)
			}
		}

		if payload != "" {
			newPayload = append(newPayload, payload)
		}
	}

	dnsLog.Payloads = newPayload

	conf.LTask.Lock()
	oldCfg := conf.GConf.POC.DnsLogPluginConfig
	conf.GConf.POC.DnsLogPluginConfig = dnsLog
	conf.LTask.Unlock()

	// 控制器转发的 dnslog/icmp/tcp/udp 命中记录（WebSocket 实时推送 → 广播到全部扫描节点）：
	// 拿新到达的记录去最近 500 条 DNSlog 探测存储回溯"是哪个包发的"，
	// 回溯命中后异步执行 3 轮确认，全部命中才上报漏洞。
	scanVuln.ProcessIncomingDnsLogHits(dnsLog.Hits, oldCfg.Hits)

	//远程发送需要保存到配置
	err = T.WriteToFile(conf.GetDIr()+"/ScanConfig/dnsLogScan.yaml", data, 0)

	conf.LogInfo(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.SaveDnsLogPluginConfig-05"}, "")
	return nil
}
