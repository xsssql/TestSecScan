package aiAgent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// ============================================================================
// finding_gate —— 发现质量门禁（2026-12-19 新增，借鉴 ARTEX 的 finding quality gates）
// ============================================================================
// 此前发现与结论的质量完全靠模型自觉：report_vuln 只要求 request 非空，不核对它是否真的
// 发过；evidence 是自由文本；finish 的 risk_confirmed 是布尔，声称"确认"不需要任何凭据。
//
// ARTEX 的做法：发现必须绑定真实捕获的流量才能"证明"目标；证据引文必须逐字出现在
// 已记录的活动里；结论带 PoE 等级、反证与置信理由。这里同构落地为三道门：
//   1. 报文溯源：report_vuln 的 request 要能对上本会话实际发送过的调用（路径 + 请求体）；
//   2. 结论凭据：finish 声称 risk_confirmed=true 时，evidence 必须至少有一行能在
//      本会话的工具输出里逐字找到（或已有经 report_vuln / 审计确认的发现）；
//   3. 结构化结论：四档 verdict + 证据强度 + 带分母的实测影响 + 反证 + 否定对照。
//
// 口径是**降级与指路，而不是一拒了之**（除第 2 道门）：核验不过的发现照常入库，
// 但带 EvidenceVerified=false 并在回执里告诉模型怎样补核验——把误报的判断权留给人工，
// 同时让"编出来的证据"无处藏身。
// ============================================================================

// 结论四档（ARTEX 的 verdict vocabulary：绝不从"没有信号"推出"不存在"）
const (
	verdictConfirmed    = "confirmed"    // 已证实：有可复现的证据
	verdictPresumed     = "presumed"     // 推定成立：证据指向成立但未完整复现
	verdictRejected     = "rejected"     // 已证伪：有否定证据
	verdictUnreachable  = "unreachable"  // 受阻：WAF/权限/网络原因未能验证（不等于不存在）
	verdictInconclusive = "inconclusive" // 无法判断
)

// 证据强度三档 + 无
const (
	poeLive   = "live"   // 在目标上实际执行并观察到结果
	poeLab    = "lab"    // 仅在本地/实验环境验证
	poeStatic = "static" // 仅静态分析/源码确认，未执行
	poeNone   = "none"   // 没有证据支撑
)

var verdictSet = map[string]bool{
	verdictConfirmed: true, verdictPresumed: true, verdictRejected: true,
	verdictUnreachable: true, verdictInconclusive: true,
}
var poeSet = map[string]bool{poeLive: true, poeLab: true, poeStatic: true, poeNone: true}

// findingVerdict 中文名
var verdictNames = map[string]string{
	verdictConfirmed: "已证实", verdictPresumed: "推定成立", verdictRejected: "已证伪",
	verdictUnreachable: "受阻未能验证", verdictInconclusive: "无法判断",
}
var poeNames = map[string]string{
	poeLive: "目标实测", poeLab: "实验环境实测", poeStatic: "仅静态分析", poeNone: "无证据",
}

// ---------------------------------------------------------------------------
// 1. 报文溯源
// ---------------------------------------------------------------------------

// findingRequestTokens 从上报的请求报文提取"应该能在发送记录里找到"的片段：
// HTTP：去 query 的路径 + 请求体各行；TCP/UDP：hex 串本身。
func findingRequestTokens(protocol, reqText string) []string {
	reqText = strings.TrimSpace(reqText)
	if protocol == "tcp" || protocol == "udp" {
		hexStr := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(reqText, "0x"), "hex:")))
		if len(hexStr) >= 4 {
			return []string{hexStr}
		}
		return nil
	}
	lines := strings.Split(reqText, "\n")
	var tokens []string
	first := strings.TrimSpace(lines[0])
	if fields := strings.Fields(first); len(fields) >= 2 && !strings.HasPrefix(fields[0], "/") && strings.HasPrefix(strings.ToUpper(fields[len(fields)-1]), "HTTP/") {
		path := fields[1]
		if u, err := url.Parse(path); err == nil {
			path = u.EscapedPath()
		}
		if path != "" && path != "/" {
			tokens = append(tokens, path)
		}
	}
	// 请求体：空行之后的内容；只有一行且不是请求行时，整行视作体
	bodyStart := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			bodyStart = i + 1
			break
		}
	}
	body := ""
	switch {
	case bodyStart >= 0 && bodyStart < len(lines):
		body = strings.Join(lines[bodyStart:], "\n")
	case len(lines) == 1 && !strings.Contains(first, "HTTP/"):
		body = first
	}
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(l)
		if len([]rune(l)) >= 4 {
			tokens = append(tokens, l)
		}
	}
	return tokens
}

// verifyFindingRequest 上报的请求报文是否能对上本会话实际发送过的调用。
// 返回 (是否对上, 说明)。没有可核验的片段时按"无法核验"处理而非通过。
func verifyFindingRequest(o *observationLog, protocol, reqText string) (bool, string) {
	tokens := findingRequestTokens(protocol, reqText)
	if len(tokens) == 0 {
		return false, "请求报文里没有可核验的路径/请求体片段"
	}
	ok, missing := o.verifyRequestSent(tokens)
	if ok {
		return true, ""
	}
	return false, fmt.Sprintf("以下 %d 个片段在本会话实际发送过的请求里找不到：%s", len(missing), ledgerQuoteList(missing))
}

// ---------------------------------------------------------------------------
// 2. 结论凭据
// ---------------------------------------------------------------------------

// hasConfirmedWork 本会话是否已有"经核验"的发现：已上报漏洞 / 已确认审计发现 / 台账里已验证的事实
func hasConfirmedWork(s *Session) bool {
	if s.reportedVulnCount() > 0 {
		return true
	}
	s.mu.Lock()
	audit := false
	for _, f := range s.AuditFindings {
		if f.Status == "confirmed" {
			audit = true
			break
		}
	}
	lg := s.ledger
	s.mu.Unlock()
	if audit {
		return true
	}
	if lg != nil {
		for _, f := range lg.snapshot().Facts {
			if f.Outcome == factOutVerified {
				return true
			}
		}
	}
	return false
}

// finishProofGate 结论凭据门：声称 risk_confirmed=true 时必须拿得出凭据。
// 返回空串 = 放行。代码审计类会话不受此门约束（证据是源码位置，不在工具输出里）。
func finishProofGate(s *Session, args map[string]any) string {
	if !argsGetBool(args, "risk_confirmed", false) {
		return ""
	}
	if s.Task.AuditOnly || s.Task.AuditEnabled {
		return ""
	}
	if hasConfirmedWork(s) {
		return ""
	}
	lines := []string{}
	for _, raw := range strings.Split(argsGetString(args, "evidence"), "\n") {
		for _, piece := range strings.Split(raw, "；") {
			if piece = strings.TrimSpace(piece); len([]rune(piece)) >= ledgerEvidenceMinRun {
				lines = append(lines, piece)
			}
		}
	}
	if len(lines) > 0 {
		if ok, _ := s.getObservations().verify(lines); ok {
			return ""
		}
	}
	return "【结论凭据不足】你声称 risk_confirmed=true，但本会话里找不到支撑它的凭据：evidence 里的内容没有一行能在" +
		"工具输出中逐字找到，也没有经 report_vuln 上报或经审计确认的发现。\n" +
		"请二选一：① 用 http_request / batch_request 等实际发送一次验证请求，把**工具返回的原文片段**逐字填进 evidence，再 finish；" +
		"② 证据其实不足的，如实改为 risk_confirmed=false，并在 verdict 里选 presumed / unreachable / inconclusive，说明卡在哪里。" +
		"「没有回显」「请求被拦截」都不是确认，也不能推出「不存在」。"
}

// ---------------------------------------------------------------------------
// 3. 结构化结论
// ---------------------------------------------------------------------------

// normalizeVerdict 归一并校验 verdict / poe；非法值归空
func normalizeVerdict(v, poe string) (string, string) {
	v = strings.ToLower(strings.TrimSpace(v))
	if !verdictSet[v] {
		v = ""
	}
	poe = strings.ToLower(strings.TrimSpace(poe))
	if !poeSet[poe] {
		poe = ""
	}
	return v, poe
}

// buildVerdictSection 把结构化结论渲染成报告里的一段（确定性文本，模型改不了口径）
func buildVerdictSection(verdict, poe, measuredImpact, counterevidence, negativeControl string) string {
	if verdict == "" && poe == "" && strings.TrimSpace(measuredImpact) == "" &&
		strings.TrimSpace(counterevidence) == "" && strings.TrimSpace(negativeControl) == "" {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n\n## 结论口径（系统按结构化字段生成）\n")
	if verdict != "" {
		sb.WriteString("- 结论：" + verdictNames[verdict] + "（" + verdict + "）\n")
	}
	if poe != "" {
		sb.WriteString("- 证据强度：" + poeNames[poe] + "（" + poe + "）\n")
	}
	if v := strings.TrimSpace(measuredImpact); v != "" {
		sb.WriteString("- 实测影响：" + v + "\n")
	}
	if v := strings.TrimSpace(counterevidence); v != "" {
		sb.WriteString("- 反证与不确定性：" + v + "\n")
	}
	if v := strings.TrimSpace(negativeControl); v != "" {
		sb.WriteString("- 否定对照：" + v + "\n")
	}
	if poe == poeNone && verdict == verdictConfirmed {
		sb.WriteString("- ⚠ 口径矛盾：结论为「已证实」但证据强度为「无」——请人工重点复核。\n")
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// 会话内发现指纹（同一漏洞不要换着名字重复上报）
// ---------------------------------------------------------------------------

// findingFingerprint 三轴指纹：归一化名称 × host × 归一化路径（任一轴为空则不产生指纹——
// 宁可不判重，也不制造假碰撞）
func findingFingerprint(name, rawURL string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	d := normalizeDirection(rawURL)
	if name == "" || d == "" {
		return ""
	}
	host := d
	path := ""
	if i := strings.Index(d, "/"); i >= 0 {
		host, path = d[:i], d[i:]
	}
	sum := sha256Hex(name + "\x00" + host + "\x00" + path)
	return "fp:" + sum[:16]
}

// sha256Hex SHA-256 十六进制摘要
func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sessionFindingExists(s *Session, fp string) (string, bool) {
	if fp == "" {
		return "", false
	}
	for _, r := range s.reportedVulnsSnapshot() {
		if findingFingerprint(r.Name, r.URL) == fp {
			return r.Name, true
		}
	}
	return "", false
}
