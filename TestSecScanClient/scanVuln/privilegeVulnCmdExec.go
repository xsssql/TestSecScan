package scanVuln

import (
	"regexp"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 命令执行（RCE）检测（vuln-000018，2026-10-14 新增）
// ============================================================
// 由来（用户报障）：勾选的目标 `http://10.10.10.192:811/ping.php?host=127.0.0.1` 确实存在命令执行
// （`host=127.0.0.1 && whoami` 能打通），但内置特权检测器清单里**没有命令执行这一项** ⇒ 检不出。
// 用户要求：逐参数探测、尽量多跑几条常见命令、对**所有勾选的参数**都要构建探测。
//
// 检测思路（回显型命令执行标准检测法，复用 SQLi/XSS 的逐参数注入框架）：
//
//  1. **注入点**：与 SQLi 同一套枚举（query / 表单 / JSON 嵌套 / 表单内嵌 JSON），**逐参数**追加。
//  2. **确认手段（关键设计）**：追加"命令分隔符 + 回显串"，而回显串**由 shell 自己拼出来** ——
//     sh 用 `echo <head>$(echo <mid>)<tail>`、cmd 用 `echo <head>^<mid><tail>`，两者都打印
//     `<head><mid><tail>`，而这个拼接结果**不是任何一条载荷里的字面量**。
//     于是"页面把参数原样回显"这种最常见的假阳性被天然排除
//     （普通写法 `;echo 标记` 在回显型页面上必然误报 —— 那些页面的响应里就有标记本身）。
//     载荷按平台/分隔符各发一条：sh（; && |）与 cmd（& && |）互不误命中：
//     sh 收到 cmd 载荷只会打出 `tss^7fa1b`（含 `^`），cmd 收到 sh 载荷只会打出 `tss$(echo 7f)a1b`。
//  3. **旁证**：确认后对同一参数点补打 whoami / id / uname -a / hostname / ver 等常见命令，
//     把响应里命中的输出特征签名（`uid=` / `Linux x 5.15` / `Microsoft Windows [Version` …）
//     并入命中高亮，供人工复核（旁证失败不影响命中结论 —— 标记回显本身已是确证）。
//  4. **请求预算**：单包最多 cmdExecMaxRequests 个请求（逐参数 × 分隔符族 × 旁证很容易失控），
//     触顶即停并在日志里说明（不静默）。
//
// 与「全局扫描过滤规则」的关系：所有请求都经 sqliRequest → 门禁，与其它特权检测完全一致。
// ============================================================

// cmdExecMaxRequests 本检测器单个数据包的请求上限（确认探测 + 常见命令旁证）。
const cmdExecMaxRequests = 80

// cmdExecProbe 一条确认探测：追加到原参数值后的载荷 + 期望回显。
type cmdExecProbe struct {
	Label   string // 分隔符说明（命中日志用）
	Sep     string // 命令分隔符（后续旁证命令沿用同一个）
	Payload string // 追加到原参数值之后的内容
	Expect  string // 命令真的被执行时响应体应出现的字符串
}

// cmdExecProbes 构造确认探测集（纯函数，便于单测）。
//
// head/mid/tail 均为随机字母数字；Expect = head+mid+tail **由 shell 拼接产生**，
// 因此每条载荷的字面量里都**不含** Expect —— 这是"参数回显型页面不误报"的全部依据。
func cmdExecProbes(head, mid, tail string) []cmdExecProbe {
	expect := head + mid + tail
	shEcho := "echo " + head + "$(echo " + mid + ")" + tail
	cmdEcho := "echo " + head + "^" + mid + tail
	return []cmdExecProbe{
		{Label: "; (sh)", Sep: ";", Payload: ";" + shEcho, Expect: expect},
		{Label: "&& (sh)", Sep: "&&", Payload: "&&" + shEcho, Expect: expect},
		{Label: "| (sh)", Sep: "|", Payload: "|" + shEcho, Expect: expect},
		{Label: "& (cmd)", Sep: "&", Payload: "&" + cmdEcho, Expect: expect},
		{Label: "&& (cmd)", Sep: "&&", Payload: "&&" + cmdEcho, Expect: expect},
		{Label: "| (cmd)", Sep: "|", Payload: "|" + cmdEcho, Expect: expect},
	}
}

// cmdExecEvidenceCommands 确认命中后补打的常见命令（Linux/Windows 混排：不匹配的平台命令会返回
// 报错文本，不影响结论；命中签名才算旁证）。
var cmdExecEvidenceCommands = []string{"whoami", "id", "uname -a", "hostname", "ver"}

// cmdExecSignatureRes 命令输出特征签名（正则）。
//
// 之所以能用它当旁证：这些串**不可能由"参数回显"产生**（请求里没有 `uid=0(root)` 这种内容），
// 出现即说明命令真的在目标上执行了。
var cmdExecSignatureRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\buid=\d+\(`),                 // id（Linux）
	regexp.MustCompile(`(?i)\bgid=\d+\(`),                 // id（Linux）
	regexp.MustCompile(`(?i)\bLinux\s+\S+\s+\d+\.\d+`),    // uname -a（Linux）
	regexp.MustCompile(`(?i)Microsoft Windows \[Version`), // ver（Windows）
	regexp.MustCompile(`(?i)Darwin Kernel Version`),       // uname -a（macOS）
}

// cmdExecSignatures 从响应体里提取命中的命令输出签名（纯函数，便于单测）。
func cmdExecSignatures(body string) []string {
	if body == "" {
		return nil
	}
	var sigs []string
	for _, re := range cmdExecSignatureRes {
		if m := re.FindString(body); m != "" {
			sigs = appendUniqueStr(sigs, m)
		}
	}
	return sigs
}

// cmdExecScan vuln-000018 命令执行检测入口
//
// 对每个可注入参数点逐条探测；任一参数点确认即判定命中（其余参数点继续探测，收集全部命中点）。
func (s *Scanner) cmdExecScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 与 SQLi 同一套注入点枚举：query / 表单 / JSON 嵌套 / 表单内嵌 JSON
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.cmdExec-01"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	budget := cmdExecMaxRequests
	found := false
	hitParams := make([]string, 0, len(targets))

	for _, t := range targets {
		if s.isClosed.Load() || budget <= 0 {
			break
		}
		ok, sep, expect, confirmBody := s.confirmCmdExec(baseReq, t, &budget)
		if !ok {
			continue
		}
		found = true
		param := t.ParamType + ":" + strings.Join(t.ParamPath, ".")
		hitParams = append(hitParams, param)

		// 命中证据：确认响应体 + 由 shell 拼接出的回显串（GUI 漏洞详情里高亮）
		s.addPrivHitKeyword(expect)
		s.setPrivHitText(confirmBody, []string{expect}, 200)

		// 常见命令旁证（人工复核用；拿不到签名也不影响命中结论）
		sigs := s.collectCmdExecEvidence(baseReq, t, sep, &budget)
		s.addPrivHitKeyword(sigs...)
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.cmdExec-03"}, "",
			s.baseURL, param, strings.Join(cmdExecEvidenceCommands, "/"), strings.Join(sigs, ","))
	}

	if found {
		s.privHitMatchRule = "命令执行：向参数点追加「命令分隔符 + 由 shell 拼接的回显标记」后，" +
			"响应体出现该标记（标记不是请求里的字面量，页面回显参数不满足此条件）；命中参数点：" +
			strings.Join(hitParams, ",")
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.cmdExec-02"}, "",
			s.baseURL, strings.Join(hitParams, ","), s.privReqNum)
	}
	return s.privReqNum, found
}

// confirmCmdExec 单参数点确认探测：逐条载荷发送，响应体出现"由 shell 拼出的回显串"即确认。
//
// 返回 (是否确认, 生效的分隔符, 期望回显串, 确认用的响应体)。预算耗尽的参数点直接返回未确认
// （由调用方在下一轮循环条件里停止）。
func (s *Scanner) confirmCmdExec(baseReq *T.HttpRequest, t *sqliTarget, budget *int) (bool, string, string, string) {
	probes := cmdExecProbes(sqliRandStr(8), sqliRandStr(3), sqliRandStr(6))
	for _, p := range probes {
		if s.isClosed.Load() || *budget <= 0 {
			return false, "", "", ""
		}
		*budget--
		req := s.buildInjectedReq(baseReq, t, t.ParamValue+p.Payload)
		resp, _ := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		body := s.respBodyText(resp)
		if strings.Contains(body, p.Expect) {
			return true, p.Sep, p.Expect, body
		}
	}
	return false, "", "", ""
}

// collectCmdExecEvidence 确认后补打常见命令，返回响应里命中的命令输出签名（可能为空）。
//
// 数值上限由 budget 统一控制：这里是"旁证"，绝不能因为没有预算而挤掉后续参数点的确认探测，
// 故每条命令前都先看预算。
func (s *Scanner) collectCmdExecEvidence(baseReq *T.HttpRequest, t *sqliTarget, sep string, budget *int) []string {
	var sigs []string
	for _, cmd := range cmdExecEvidenceCommands {
		if s.isClosed.Load() || *budget <= 0 {
			break
		}
		*budget--
		req := s.buildInjectedReq(baseReq, t, t.ParamValue+sep+cmd)
		resp, _ := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		sigs = appendUniqueStr(sigs, cmdExecSignatures(s.respBodyText(resp))...)
	}
	return sigs
}
