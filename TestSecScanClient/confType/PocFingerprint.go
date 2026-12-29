package confType

// ============================================================
// PocFingerprint.go POC 内容指纹（方案A POC 同步，2026-09-07）
// ============================================================
// 镜像约束：本文件的指纹算法与控制器侧（TestSecController/config/PocFingerprint.go）
// 必须保持逐字一致（同协议结构体镜像规则），否则两侧指纹永远对不上、同步永远触发。
// 指纹只取两侧 VulnFormYaml 共同定义的"扫描引擎核心字段"，排除 SearchText/Hash/Checked/
// AddTime/TestConfig/签名状态等运行时或非扫描字段；SpecialRule(map) 遍历前按键排序保证确定性。
//
// 2026-09-27 单文件多语言改造：语言文本不再取平面字段（那是运行时解析字段），
// 改为取 DefaultLanguage + Languages 全语言块（语言码排序后逐条计入）——任一语言的
// 翻译变化都会改变指纹，保证翻译更新能同步到扫描节点；语言码排序保证遍历确定性。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// PocFingerprintOf 计算单个 yaml POC 的内容指纹（规范化字段串的 SHA-256，64 位小写 hex）
func PocFingerprintOf(form VulnFormYaml) string {
	var sb strings.Builder
	sb.WriteString("I|" + form.VulnIde + "\n")
	sb.WriteString("C|" + form.CVEId + "\n")
	sb.WriteString("P|" + strconv.Itoa(form.PrivilegeVuln) + "\n")
	// 扫描类别（2026-10-24）：类别变更必须触发 POC 同步（主机扫描按模板启停联动）。
	sb.WriteString("SC|" + form.ScanCategory + "\n")
	// 检测方式（2026-11-01）：方式变更必须触发 POC 同步（节点命中上报携带该字段，GUI 展示消费）。
	sb.WriteString("DM|" + form.DetectMethod + "\n")
	sb.WriteString("E|" + strconv.FormatBool(form.Enabled) + "\n")
	sb.WriteString("L|" + form.Level + "\n")
	sb.WriteString("D|" + form.TestDepth + "\n")
	sb.WriteString("V|" + form.Verification + "\n")
	sb.WriteString("F|" + strconv.Itoa(form.Confidence) + "\n")
	sb.WriteString("A|" + form.Author + "\n")
	sb.WriteString("W|" + form.CweId + "\n")
	sb.WriteString("S|" + form.CvssScore + "\n")
	sb.WriteString("G|" + form.Fingerprint + "\n")
	// 适用性标签（2026-10-22）：标签变更必须触发 POC 同步，否则节点仍用旧标签做指纹过滤。
	sb.WriteString("LANG|" + strings.Join(form.Lang, ",") + "\n")
	sb.WriteString("TECH|" + strings.Join(form.Tech, ",") + "\n")
	sb.WriteString("TAGS|" + strings.Join(form.Tags, ",") + "\n")
	sb.WriteString("TAGSTATUS|" + form.TagStatus + "\n")
	sb.WriteString("TAGSOURCE|" + form.TagSource + "\n")
	sb.WriteString("T|" + form.CvssVector + "\n")
	sb.WriteString("Z|" + form.References + "\n")
	sb.WriteString("O|" + form.PocType + "\n")
	sb.WriteString("DL|" + form.DefaultLanguage + "\n")
	for _, lang := range form.SortedLangCodes() { // 语言块按语言码排序保证确定性
		lt := form.Languages[lang]
		sb.WriteString(fmt.Sprintf("LT|%s|%s|%s|%s|%s\n",
			lang, lt.Name, lt.Description, lt.Solution, lt.AffectedProducts))
	}
	for _, rc := range form.RequestConfigs {
		// 2026-12-16：追加 PayloadJudge 三字段——判定提示改动也要驱动节点同步拉取
		//（否则改了提示节点侧漏洞详情不更新）。与控制器 config/PocFingerprint.go 逐字镜像。
		sb.WriteString(fmt.Sprintf("RC|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s\n",
			rc.Method, rc.Url, rc.Headers, rc.PostData, rc.AdditionalParams, rc.ExecuteCondition, rc.Remark,
			rc.PayloadJudgeKind, rc.PayloadJudgeHint, rc.PayloadJudgeItem))
	}
	for _, mr := range form.MatchRules {
		sb.WriteString(fmt.Sprintf("MR|%s|%d|%s|%s|%s|%s|%s|%t|%s\n",
			mr.MatchType, mr.ResponseIndex, mr.Target, mr.Condition, mr.Content, mr.Logic, mr.AdditionalParams,
			mr.CaseSensitive, mr.ResponseType))
		for _, sr := range mr.SpecialRules { // SpecialRule 为 map[string]string，按键排序保证确定性
			keys := make([]string, 0, len(sr))
			for k := range sr {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				sb.WriteString("SR|" + k + "|" + sr[k] + "\n")
			}
		}
	}
	// 主机漏洞模板（2026-10-24）：探针步骤链/CVE 规则变更必须触发 POC 同步（节点组件探测消费）。
	// 2026-11-07：补齐此前漏入指纹的 DelayMs/IdentifyStep/VersionStep/Match，并纳入 SSH 方言五字段
	//（SSHUser/SSHPassword/SSHRepeat/SSHExpect/SSHExec）——全部参与节点侧判定，变更必须触发重同步。
	// ⚠️ 与 TestSecController/config/PocFingerprint.go 逐字镜像，两侧必须同步修改。
	if form.HostProbe != nil {
		hp := form.HostProbe
		sb.WriteString(fmt.Sprintf("HP|%s|%s|%s|%s|%d|%d|%s|%s\n",
			hp.ServiceName, hp.Network, hp.TLSMode, hp.Ports, hp.IdentifyStep, hp.VersionStep, hp.Identify, hp.VersionExtract))
		for _, st := range hp.Steps {
			sb.WriteString(fmt.Sprintf("HPS|%s|%s|%d|%d|%s|%s|%d|%s|%s\n",
				st.SendHex, st.Wait, st.ReadTimeout, st.DelayMs,
				st.SSHUser, st.SSHPassword, st.SSHRepeat, st.SSHExpect, st.SSHExec))
		}
	}
	for _, hr := range form.HostRules {
		sb.WriteString(fmt.Sprintf("HR|%s|%s|%s|%s|%s|%s|%s\n", hr.CVEId, hr.MinVer, hr.MaxVer, hr.Level, hr.Title, hr.FixedHint, hr.Match))
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

// PocFingerprintTotal 汇总指纹：明细按 VulnIde 排序拼接为 "VulnIde=Hash\n" 后再取 SHA-256
func PocFingerprintTotal(details map[string]string) string {
	ides := make([]string, 0, len(details))
	for ide := range details {
		ides = append(ides, ide)
	}
	sort.Strings(ides)
	var sb strings.Builder
	for _, ide := range ides {
		sb.WriteString(ide + "=" + details[ide] + "\n")
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

// BuildPocSyncRequest 组装 POC 指纹上报请求（方案A，2026-09-08）：从全局指纹表
// GConf.POC.YamlHashes 构建明细与汇总指纹，供节点各触发点（连接成功/收到任务/切换语言）共用。
//
// 2026-10-23：额外上报 AllIdes（本机全部类型 POC 标识，含 go/wasm）。yaml 指纹只覆盖
// VulnType=0，控制器删除 Go/WASM 后离线节点重连时无法靠指纹差集清理；控制器用
// controller.AllVulnIde − AllIdes 得出多余项，经 PocSyncDelete（节点侧已支持三类删除）下发。
func BuildPocSyncRequest() PocSyncRequest {
	LTask.Lock()
	req := PocSyncRequest{
		Key:     GConf.POC.Key,
		Details: make([]PocHashDetail, 0, len(GConf.POC.YamlHashes)),
	}
	detailMap := make(map[string]string, len(GConf.POC.YamlHashes))
	for ide, h := range GConf.POC.YamlHashes {
		req.Details = append(req.Details, PocHashDetail{VulnIde: ide, Hash: h})
		detailMap[ide] = h
	}
	// GoPoc 是节点侧**全类型** POC 索引（yaml + go + wasm），AllVulnIde 只是逗号串。
	allIdes := make([]string, 0, len(GConf.POC.GoPoc))
	for ide := range GConf.POC.GoPoc {
		if ide != "" {
			allIdes = append(allIdes, ide)
		}
	}
	LTask.Unlock()
	sort.Strings(allIdes)
	req.AllIdes = allIdes
	req.TotalHash = PocFingerprintTotal(detailMap)
	return req
}
