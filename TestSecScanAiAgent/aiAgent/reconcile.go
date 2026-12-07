package aiAgent

// ============================================================================
// reconcile —— 会话收尾对账（2026-09-13 新增，2026-09-16 收紧口径）
// ============================================================================
// 背景：用户实测「AI 渗透任务报告里有一条漏洞（存储型XSS+SQLi / comment.php / medium / 源码确认），
// 但扫描结果里根本没有这条」——AI 发现了却没调用 report_vuln，结果静默丢失。
// 本文件在会话结束（finish）时做一次**确定性对账**，把本会话"已确认且带真实报文"的发现补报，
// 确保"报告里验证过的漏洞，扫描结果里也有"。
//
// 候选与去重口径（2026-09-16 起）：
//   - 候选：代码审计粗筛发现中状态为 confirmed **且带真实 POC 报文**（PocAttempted==1 且 PocRequest 非空）的条目；
//   - 跳过 1：本会话已通过 report_vuln 上报过的（Session.reportedVulnNames）；
//   - 跳过 2：任务扫描结果里已有同名漏洞的（查控制器 vuln_list，避免与扫描节点结果重复）。
//
// 为什么要求报文（2026-09-16，用户实测反馈）：扫描结果树里此前会出现「代码审计发现未包含 HTTP 报文」
// 的条目——请求包是系统**未发送**的"建议请求"，响应恒空。用户既无法据此复现、也无法判断是否误报。
// 现在：**没有真实发送并抓取到的 POC 报文的发现一律不上报扫描结果**，仅保留在「代码审计结果」
// 面板供人工复核（可对该发现执行 AI 验证构建 POC 后再推送）。这样扫描结果树里的每条都必然可复现。
//
// 说明：补报等级取审计发现的 RiskLevel，描述标注【代码审计】与命中位置；不修改任何既有漏洞的等级。
// ============================================================================

import (
	"encoding/json"
	"fmt"
	conf "github.com/AiAgent/confType"
	"strconv"
	"strings"
)

// reconcileSessionFindings 执行收尾对账，返回补报条数与说明（无补报时返回 0, ""）。
// 幂等：同一会话最多执行一次（markReconcileOnce）——finish 路径与失败/终止收尾路径共用，
// 保证"报告里有的漏洞，扫描结果里也有"。
func reconcileSessionFindings(s *Session) (int, string) {
	if s == nil || !s.Task.TaskLevel || s.Task.TaskIde == "" {
		return 0, ""
	}
	if !s.markReconcileOnce() {
		return 0, ""
	}
	findings := s.auditFindingsSnapshot()
	if len(findings) == 0 {
		return 0, ""
	}

	// 任务扫描结果里已有的漏洞名（小写去空格），用于跨来源去重
	existing := map[string]bool{}
	if resp, err := systemSendQuery(conf.AiSysQryVulnList, map[string]any{"taskIde": s.Task.TaskIde}); err == nil && resp.Success {
		for _, it := range systemResultSlice(resp.Result, "items") {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			if n := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", m["vulnName"]))); n != "" && n != "<nil>" {
				existing[n] = true
			}
		}
	}

	reported := 0
	names := make([]string, 0, 4)
	for _, f := range pickUnreportedFindings(findings, existing, s.isVulnReported) {
		ok, info := reportAuditFindingNow(s, f, "代码审计 POC 已实测（会话收尾自动补报）")
		if !ok {
			s.LogInfo(conf.LogOption{LangKey: "ai.Reconcile-01"}, "", s.Task.SessionId, auditFindingName(f), info)
			continue
		}
		reported++
		names = append(names, info)
	}
	if reported == 0 {
		return 0, ""
	}
	return reported, strings.Join(names, "、")
}

// reportAuditFindingNow 立即把一条代码审计发现上报到本任务扫描结果（report_vuln 同款控制器 RPC）。
// 调用方：会话收尾对账补报（reconcileSessionFindings）。
// 返回 (是否成功, 说明)；已上报过同名发现时直接返回成功（不重复发送）。
//
// 2026-09-16 收紧（用户实测反馈）：扫描结果树里出现「代码审计发现未包含 HTTP 报文」的条目，
// 用户无从判断是否误报。现要求**上报必须携带真实发送过并抓取到的 POC 报文**——
// 未尝试 POC（PocAttempted != 1）或请求报文为空（PocRequest == ""）的发现**一律不上报**，
// 仅保留在「代码审计结果」面板供人工复核/先跑 AI 验证构建 POC。
func reportAuditFindingNow(s *Session, f conf.AiAuditFinding, reason string) (bool, string) {
	if s == nil {
		return false, "会话为空"
	}
	name := auditFindingName(f)
	if name == "" {
		return false, "发现缺少名称，跳过"
	}
	loc := fmt.Sprintf("%s:%d", strings.TrimSpace(f.File), f.Line)
	// 报文门槛：没有真实 POC 请求报文的发现不进扫描结果（不可复现 = 不作为漏洞上报）
	if !auditFindingHasPacket(f) {
		return false, fmt.Sprintf("%s(%s) 无真实 POC 请求报文，不上报扫描结果（请在「代码审计结果」执行 AI 验证后再推送）", name, loc)
	}
	if s.isVulnReported(name) {
		return true, fmt.Sprintf("%s(%s)", name, loc)
	}
	rep := buildAuditFindingReport(s, f, reason)
	data, err := oobSendRequest(conf.AiCmdReportFinding, rep)
	if err != nil {
		return false, err.Error()
	}
	// 必须解析控制器的**业务应答**（2026-09-17 修复）：oobSendRequest 只要收到任何应答就返回 nil error，
	// 此前不看 success 就 markVulnReported，于是控制器拒绝（会话不存在/报文缺失/等级非法/落库失败）时
	// AI 仍会宣布"已补报成功"，用户以为进了扫描结果其实没有——与"反连命中查不出来"同类的静默丢失。
	var resp conf.AiFindingReportResult
	if uerr := json.Unmarshal(data, &resp); uerr != nil {
		return false, "上报应答解析失败: " + uerr.Error()
	}
	if !resp.Success {
		msg := strings.TrimSpace(resp.Error)
		if msg == "" {
			msg = "控制器未说明原因"
		}
		return false, "上报被控制器拒绝: " + msg
	}
	s.markVulnReported(name)
	// 记录完整负载（2026-09-16）：报告附录要引用其 POC 请求/响应报文
	// （否则用户看到的报告只有漏洞名，没有可复现报文）。
	s.recordReportedVuln(rep)
	return true, fmt.Sprintf("%s(%s)", name, loc)
}

// auditFindingHasPacket 判断审计发现是否带有「真实发送过」的 POC 请求报文。
//
// 判定口径（与控制器 buildCaFindingVulnDetail / AiReportFinding 的门槛一致）：
//   - PocAttempted == 1（确实构造并发送过 POC）；
//   - 且 PocRequest 非空（有抓取到的请求报文，可复现）。
//
// 只看 PocRequest 不看 PocResponse：连接失败/目标无响应时仍会记录请求报文与错误原因，
// 这类发现对人工判断仍有价值（能看出请求发到了哪里、失败在什么环节）。
func auditFindingHasPacket(f conf.AiAuditFinding) bool {
	return f.PocAttempted == 1 && strings.TrimSpace(f.PocRequest) != ""
}

// auditFindingName 审计发现的展示/去重名称（规则名优先，回退规则 Ide）
func auditFindingName(f conf.AiAuditFinding) string {
	if n := strings.TrimSpace(f.RuleName); n != "" {
		return n
	}
	return strings.TrimSpace(f.RuleIde)
}

// buildAuditFindingReport 由审计发现组装 AiFindingReport（与手动 report_vuln 上报同结构）。
//
// 2026-09-16 重写（用户实测反馈）：此前对「从未实测」的发现会**合成一份"建议验证请求"**
// （`buildSuggestedAuditRequest`，明写"未发送"）塞进 `Request`，Response 恒为空。
// 结果是扫描结果树里出现「代码审计发现未包含 HTTP 报文」但看起来又有请求包的条目，
// 用户既无法据此复现、也无法判断是否误报。
//
// 现在的口径：**只上报带真实 POC 报文的发现**（门槛在 `reportAuditFindingNow` / `pickUnreportedFindings` 拦截）。
// 本函数只负责把已有的真实报文（`PocRequest`/`PocResponse`）与实测状态组装成上报结构，
// 不再构造任何"未发送"的占位报文；未实测的发现不会走到这里。
func buildAuditFindingReport(s *Session, f conf.AiAuditFinding, reason string) conf.AiFindingReport {
	loc := fmt.Sprintf("%s:%d", strings.TrimSpace(f.File), f.Line)
	url := s.reportBaseURL()
	if url == "" {
		url = "代码审计://" + loc
	}
	rank := f.RiskLevel
	if rank < 1 || rank > 4 {
		rank = 2 // 等级缺失时按中危占位，供人工复核
	}
	desc := strings.TrimSpace(f.AiNote)
	if desc == "" {
		desc = "代码审计粗筛确认存在该漏洞"
	}

	// 报文：只取真实抓取到的 POC 请求/响应（门槛已保证 PocRequest 非空）
	req := strings.TrimSpace(f.PocRequest)
	resp := strings.TrimSpace(f.PocResponse)
	verified := f.PocVerified == 1
	tested := f.PocAttempted == 1 || req != "" || resp != ""

	evidence := "源码确认：" + loc + "\n命中内容：" + strings.TrimSpace(f.MatchText)
	switch {
	case verified:
		evidence += "\n\n[实测] AI 已构造并真实发送 POC，验证成功（报文见请求/响应）。"
	case tested:
		evidence += "\n\n[实测] AI 已构造并真实发送 POC，但未验证成功"
		if pe := strings.TrimSpace(f.PocError); pe != "" {
			evidence += "：" + pe
		}
	default:
		// 兜底：报文门槛在外层（reportAuditFindingNow / pickUnreportedFindings）拦截，
		// 正常不会走到这里；保留此分支是为了万一被直接调用时**不产生"已发送"的错误描述**。
		evidence += "\n\n[未实测] 未发送请求（该发现无 POC 报文，不应上报扫描结果）。"
	}
	// POC 真实目标地址优先（比源码级伪 URL 更利于人工复现）
	if u := strings.TrimSpace(f.PocUrl); u != "" {
		url = u
	}

	rep := conf.AiFindingReport{
		SessionId:   s.Task.SessionId,
		Name:        auditFindingName(f),
		URL:         url,
		Rank:        strconv.Itoa(rank),
		Method:      strings.TrimSpace(f.PocMethod),
		Description: "【代码审计】" + desc,
		Evidence:    evidence,
		Request:     req,
		Response:    resp,
	}
	if rep.Method == "" {
		rep.Method = "GET"
	}
	// 危险操作「已构建但未发送」（2026-09-16，用户诉求）：POC 按审计规则构建了但**没发出去**
	// （防数据脏写/大量文件写入），所以必然无响应。这类发现仍应上报（源码级确认存在漏洞 +
	// 附可复现 POC 供人工发起），但必须打「禁止AI测试项」标签，否则用户会当成"已实测"。
	//
	// 注意与 3.122 的边界区别：3.122 移除的是"**从未尝试**却合成占位请求包"（假证据）；
	// dry-run 交付的是**具体可执行的**真实请求（AI 构造、含真实参数与载荷），只是未发送。
	if f.PocDryRun == 1 {
		rep.NotTested = true
		rep.BlockedReason = "危险操作：POC 已构建但未发送（防止目标数据脏写/大量文件写入），需人工确认后手动发起"
	}
	_ = reason
	return rep
}

// reportBaseURL 上报使用的目标 URL：任务种子 URL 优先，其次漏洞明细 URL（都没有则空，由调用方回退）
//
// 注：2026-09-16 起仅作为**兜底**使用——带真实 POC 报文的发现优先用 `PocUrl`（真实测试目标），
// 只有 POC 未记录 URL 时才回退到任务种子 URL / 源码级伪 URL。
func (s *Session) reportBaseURL() string {
	for _, u := range s.Task.SeedUrls {
		if strings.TrimSpace(u) != "" {
			return strings.TrimSpace(u)
		}
	}
	return strings.TrimSpace(s.Task.VulnDetail.URL)
}

// pickUnreportedFindings 从审计发现中挑出「已确认、带真实报文且尚未进入扫描结果」的补报候选（纯函数，便于单测）。
//   - 只取 Status=confirmed（误报/忽略/待验证不上报）；
//   - **必须有真实 POC 报文**（PocAttempted==1 且 PocRequest 非空）——无报文的发现不进扫描结果，
//     避免出现用户无法复现、无法判断误报的条目（2026-09-16 收紧）；
//   - 名称在 existingNames（扫描结果已有）或 isReported（本会话已上报）中则跳过；
//   - 无规则名与规则 Ide 的条目跳过。
func pickUnreportedFindings(findings []conf.AiAuditFinding, existingNames map[string]bool, isReported func(string) bool) []conf.AiAuditFinding {
	out := make([]conf.AiAuditFinding, 0, len(findings))
	for _, f := range findings {
		if !strings.EqualFold(strings.TrimSpace(f.Status), "confirmed") {
			continue
		}
		if !auditFindingHasPacket(f) {
			continue
		}
		name := strings.TrimSpace(f.RuleName)
		if name == "" {
			name = strings.TrimSpace(f.RuleIde)
		}
		if name == "" {
			continue
		}
		if existingNames[strings.ToLower(name)] {
			continue
		}
		if isReported != nil && isReported(name) {
			continue
		}
		out = append(out, f)
	}
	return out
}
