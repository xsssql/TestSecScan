package scanFun

import (
	"encoding/json"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// HookRulesScanNodeList 接收控制器发来的全部Hook规则
//
// TargetUUID 目标UUID,用于打印日志
func HookRulesScanNodeList(data []byte, TargetUUID string) {
	err := conf.IsJSONBytesAntiDoS(data, 10, 15, TargetUUID)
	if err != nil {
		//接收全局Hook规则,json数据长度异常:%v
		_ = conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.HookRulesScanNodeList-01"}, "", err)
		return
	}

	var hookRules conf.HookRules
	err = json.Unmarshal(data, &hookRules)
	if err != nil { //接收全局Hook规则解析json错误 %v
		_ = conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.HookRulesScanNodeList-02"}, "", err)
		return
	}

	line := ""
	if hookRules.Rules == nil {
		hookRules.Rules = make([]conf.HookList, 0)
	}

	for _, v := range hookRules.Rules {
		line = line + v.HookType + v.VulnIde + v.Keyword + T.ToStr(v.Selected)
	}

	hookRules.Crc32, _ = T.HashCalc(line, 1, 7)

	conf.LTask.Lock()
	conf.GConf.HookRules = hookRules
	conf.LTask.Unlock()

	//接收全局Hook规则成功
	conf.LogInfo(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.HookRulesScanNodeList-03"}, "")

	conf.LogDebug(conf.LogOption{LangKey: "scan.Hook-01"}, "", hookRules.Rules)
	return
}

// GetHookPacketDetail gui请求获取某个扫描节点的Hook流量数据包
//
// TargetUUID 目标UUID,用于打印日志
func GetHookPacketDetail(data []byte, TargetUUID string) {
	err := conf.IsJSONBytesAntiDoS(data, 10, 15, TargetUUID)
	if err != nil {
		//接收全局Hook规则,json数据长度异常:%v
		_ = conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.GetHookPacketDetail-01"}, "", err)
		return
	}

	//gui节点发来获取hook流量包基本结构体
	var hookTrafficPack conf.HookTrafficPackDetail
	err = json.Unmarshal(data, &hookTrafficPack)
	if err != nil { //接收全局Hook规则解析json错误 %v
		_ = conf.LogError(conf.LogOption{TargetUUID: TargetUUID, LangKey: "scan.GetHookPacketDetail-02"}, "", err)
		return
	}

	if conf.IsValidString(hookTrafficPack.TaskIde) == false {
		hookTrafficPack.TaskIde = ""
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-03", "")
		return
	}

	if conf.IsValidString(hookTrafficPack.PackIde) == false {
		hookTrafficPack.PackIde = ""
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-04", "")
		return
	}

	fileName := conf.GetDIr() + "/log/HookHttpPack/" + hookTrafficPack.TaskIde + "/" + hookTrafficPack.PackIde + ".json"

	if T.IsFileDirExists(fileName) == false {
		//获取Hook流量数据包失败,文件不存在
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-05", "")
		return
	}

	fileByte, err := T.ReadFile(fileName)
	if err != nil {
		//获取Hook流量数据包失败,读取Hook流量包文件失败:%v
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-06", "", err)
		return
	}
	var SaveHookPack conf.SaveHookPack
	err = json.Unmarshal(fileByte, &SaveHookPack)
	if err != nil {
		//获取Hook流量数据包失败,读取Hook流量包文件失败:%v
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-07", "", err)
		return
	}

	SaveHookPack.TaskIde = hookTrafficPack.TaskIde
	SaveHookPack.PackIde = hookTrafficPack.PackIde

	err = conf.Call.SendTcpDataJson(nil, "relayData", "HookPacketDetail", TargetUUID, "", "HookPacketDetail", SaveHookPack)
	if err != nil {
		//获取Hook流量数据包失败,读取Hook流量包文件失败:%v
		conf.MsgAlert(TargetUUID, 1, 3000, "Error", "scan.GetHookPacketDetail-08", "", err)
		return
	}

	return
}
