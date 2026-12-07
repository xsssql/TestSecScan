package scanVuln

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
	"strings"
	"time"
)

// DeepCopyHookRules 深拷贝全局Hook规则,已带LTask锁
func DeepCopyHookRules(rules *conf.HookRules) {
	conf.LTask.Lock()
	if conf.GConf.HookRules.Rules == nil {
		conf.GConf.HookRules.Rules = make([]conf.HookList, 0)
	}

	crc32 := conf.GConf.HookRules.Crc32
	conf.LTask.Unlock()

	if rules.Crc32 != "" {
		if rules.Crc32 == crc32 { //规则没有变化,无需重复拷贝
			return
		}

	}

	rules.Rules = make([]conf.HookList, 0)
	conf.LTask.Lock()
	for _, v := range conf.GConf.HookRules.Rules {
		rules.Rules = append(rules.Rules, v)
	}
	conf.LTask.Unlock()

}

// ToReqStr 将所有请求字段的内容直接粘连成一个长字符串，专门用于关键字检索
func ToReqStr(r *T.HttpRequest) string {
	var sb strings.Builder
	// 预分配内存，减少扩容开销
	sb.Grow(len(r.Method) + len(r.URL) + len(r.Headers) + len(r.PostData))

	sb.WriteString(r.Method)
	sb.WriteString(r.URL)
	sb.WriteString(r.Headers)
	if len(r.PostData) > 0 {
		sb.WriteString(string(r.PostData))
	}

	return sb.String()
}

// ToResBytes bytes.Contains 检索，彻底避免大 Body 的 string 拷贝
func ToResBytes(r *T.HttpResponse) []byte {
	var buf bytes.Buffer
	buf.Grow(len(r.StatusLine) + len(r.RawHeaders) + len(r.Body))

	buf.WriteString(r.StatusLine)
	buf.WriteString(r.RawHeaders)
	buf.Write(r.Body) // 直接写入字节，不发生内存拷贝

	return buf.Bytes()
}

// CheckMatchHookRules 检查匹配Hook规则,如果匹配上将自动将数据包保存到扫描节点,内部函数已带LTask锁
//
// httpReq http请求数据包
//
// httpRes http响应数据包
//
// vuln 单个漏洞信息
//
// rules hook规则
//
// 返回值 bool: 成功匹配返回true
// 返回值 string: 返回数据包或漏洞中存在的关键
func CheckMatchHookRules(httpReq *T.HttpRequest, httpRes *T.HttpResponse, vuln conf.VulnFormYaml, rules *conf.HookRules) (bool, string) {
	DeepCopyHookRules(rules) //深拷贝全局Hook规则,在扫描的过程中用户可能手动修改了Hook规则，此处需要进行识别

	//  如果 rules 为空或没有规则，直接返回
	HookMatchKeyword := ""
	if rules == nil || len(rules.Rules) == 0 {
		return false, HookMatchKeyword
	}

	// 2. 将原本耗时的字符串拼接/转换延迟到“真正需要”的时候才去执行（惰性求值）
	var reqText string
	var resBytes []byte
	var reqTextInitialized, resBytesInitialized bool

	save := false

	for _, oneRule := range rules.Rules {
		if oneRule.Enabled == false { //规则未启用,不考虑
			continue
		}

		// 性能优化：提前将关键字转为小写，避免在后面的多个 if 中重复转换
		keywordLower := strings.ToLower(oneRule.Keyword)
		hookType := oneRule.HookType

		// --- 1. vuln / all 规则校验 ---
		if hookType == "vuln" || hookType == "all" {
			if oneRule.VulnIde != "" {
				if strings.Contains(oneRule.VulnIde, vuln.VulnIde) {
					fmt.Println("=====================================", vuln.VulnIde)
					save = true
					HookMatchKeyword = vuln.VulnIde + vuln.Name
				}
			} else {
				if strings.Contains(vuln.SearchText, keywordLower) {
					save = true
					HookMatchKeyword = keywordLower + vuln.VulnIde + vuln.Name
				}
			}
		}

		// ---  url / all 规则校验 ---
		if !save && (hookType == "url" || hookType == "all") {
			if strings.Contains(httpReq.URL, keywordLower) {
				save = true
				HookMatchKeyword = keywordLower
			}
		}

		// ---  request / all 规则校验 ---
		if !save && (hookType == "request" || hookType == "all") {
			// 惰性初始化：只有当确实需要匹配 request 且还没初始化时，才去拼接
			if !reqTextInitialized {
				reqText = ToReqStr(httpReq)
				reqTextInitialized = true
			}
			if strings.Contains(reqText, keywordLower) {
				save = true
				HookMatchKeyword = keywordLower + vuln.VulnIde + vuln.Name
			}
		}

		// ---  response / all 规则校验 ---
		if !save && (hookType == "response" || hookType == "all") {
			// 惰性初始化：利用 bytes 替代 string 匹配，解决大流量下的性能瓶颈
			if !resBytesInitialized {
				resBytes = ToResBytes(httpRes)
				resBytesInitialized = true
			}
			// 将 keywordLower 转回 []byte 查找，对 CPU 极其友好
			if bytes.Contains(resBytes, []byte(keywordLower)) {
				save = true
				HookMatchKeyword = keywordLower + vuln.VulnIde + vuln.Name
			}
		}

		// “只要命中一条就结束”
		if save {
			break
		}
	}

	return save, HookMatchKeyword
}

// DelHookScanTaskPack 初始化删除全局Hook流量数据目录
func DelHookScanTaskPack(TaskIde string) {
	dir := conf.GetDIr() + "/log/HookHttpPack/" + TaskIde
	if T.IsFileDirExists(dir) {
		err := T.DeleteFileOrDir(dir)
		if err != nil {
			//任务启动初始化 %s,删除全局Hook流量数据目录%s错误:%v
			_ = conf.TaskError(TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.DelHookScanTaskPack-01"}, "", TaskIde, dir, err)
			return
		}
		//任务启动初始化 %s,删除全局Hook流量数据目录%s成功
		_ = conf.TaskError(TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.DelHookScanTaskPack-02"}, "", TaskIde, dir)
	}

	return
}

// SaveHookScanTaskPack 保存 Hook流量扫描劫持数据包
func SaveHookScanTaskPack(httpReq *T.HttpRequest, httpRes *T.HttpResponse, vuln conf.VulnFormYaml, rules *conf.HookRules, TaskIde string, HookMatchKeyword string) {
	var SaveHookPack conf.SaveHookPack

	SaveHookPack.HttpRequest, _ = common.BuildBurpRequest(*httpReq)
	SaveHookPack.HttpResponse = common.BuildBurpResponse(*httpRes)

	SaveHookPack.PackIde = conf.UUID("hook-")
	SaveHookPack.TaskIde = TaskIde
	SaveHookPack.PackType = "HookHttpPack"
	SaveHookPack.HookMatchKeyword = HookMatchKeyword
	var err error
	conf.LogDebug(conf.LogOption{LangKey: "scan.Hook-02"}, "", vuln.VulnIde, "SaveHookPack.TaskIde:", SaveHookPack.TaskIde)
	if SaveHookPack.TaskIde == "" {
		//err = fmt.Errorf(conf.LangStr("scan.SaveHookScanPack-01", ""))
		_ = conf.TaskError(SaveHookPack.TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.SaveHookScanPack-01"}, "")
		return
	}

	saveDirPath := conf.GetDIr() + "/log/" + SaveHookPack.PackType + "/" + TaskIde
	if T.IsFileDirExists(saveDirPath) == false {
		err = T.CreateDir(saveDirPath)
		if err != nil {
			//保存Hook流量劫持任务%s数据包创建目录失败 %v
			_ = conf.TaskError(SaveHookPack.TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.SaveHookScanPack-02"}, "", SaveHookPack.TaskIde, err)
			return
		}

	}

	saveByte, err := json.Marshal(SaveHookPack)
	if err != nil {
		//保持Hook流量劫持任务%s数据包失败,json转换为byte错误 %v
		_ = conf.TaskError(SaveHookPack.TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.SaveHookScanPack-03"}, "", SaveHookPack.TaskIde, err)
		return
	}
	err = T.WriteToFile(saveDirPath+"/"+SaveHookPack.PackIde+".json", saveByte, 0)
	if err != nil {
		//保存Hook流量劫持任务%s数据包失败,写到文件错误 %v
		_ = conf.TaskError(SaveHookPack.TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.SaveHookScanPack-04"}, "", SaveHookPack.TaskIde, err)
	}

	//保存Hook流量劫持任务%s数据包%s成功
	conf.TaskInfo(SaveHookPack.TaskIde, conf.LogOption{TargetUUID: "", LangKey: "scan.SaveHookScanPack-05"}, "", SaveHookPack.TaskIde, SaveHookPack.PackIde)

	var tableHookData conf.HookTableLogRecord
	tableHookData.PackIde = SaveHookPack.PackIde
	tableHookData.TaskIde = SaveHookPack.TaskIde
	tableHookData.WebsiteTitle = common.GetTitleFromRawPacket(httpRes.Body, httpReq.Headers) // 网站标题
	tableHookData.RequestURL = httpReq.URL                                                   // 完整的请求 URL

	tableHookData.Domain = common.GetDomain(httpReq.URL) // 目标 Host / IP
	tableHookData.RequestMethod = httpReq.Method         // 请求方法 (GET/POST等)
	tableHookData.HookMatchKeyword = HookMatchKeyword    // 命中的 Hook 关键字

	tableHookData.ReqMIME = common.GetContentTypeFromString(httpReq.Headers) // 请求的 MIME 类型

	tableHookData.RequestLength = common.FormatBytes(int64(len(httpReq.PostData))) // 请求大小描述 (如 1.2KB)
	tableHookData.RequestTime = time.Now().String()                                // 请求发生时间
	tableHookData.RequestDuration = httpRes.CostTime                               // 请求耗时 (如 125ms)
	tableHookData.StatusCode = httpRes.StatusCode                                  // 状态码 (如 200)
	tableHookData.Selected = true
	tableHookData.RawRequest = []byte("")  // 原始请求包 (Base64 编码的字节流),默认列表不包含这个数据
	tableHookData.RawResponse = []byte("") // 原始响应包 (Base64 编码的字节流),默认列表不包含这个数据

	_ = conf.Call.SendTcpDataJson(nil, "scan", "SaveHookScanTaskList", "", "", "SaveHookScanTaskList", tableHookData)

}

// AutoHookHttpRequest 自动Hook Http请求包,深拷贝Hook规则请使用 DeepCopyHookRules(rules) ,内部已加LTask锁
func AutoHookHttpRequest(httpReq *T.HttpRequest, httpRes *T.HttpResponse, vuln conf.VulnFormYaml, rules *conf.HookRules, TaskIde string) {
	matchSuss, HookMatchKeyword := CheckMatchHookRules(httpReq, httpRes, vuln, rules) //检查是否匹配成功

	if matchSuss { //true 表名命中hook规则,将hook到的规则简写为列表的形式发送给控制器,因为可能多节点扫描,多节点都符合Hook规则

		SaveHookScanTaskPack(httpReq, httpRes, vuln, rules, TaskIde, HookMatchKeyword)
	}
}
