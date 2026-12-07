package aiAgent

// 代码审计「源码级判定」提示词的共用定义（2026-09-13）。
//
// 手动「AI 验证」（caVerify.go）与「任务级审计自动构建 POC」（audit_auto_poc.go）必须使用
// **完全一致**的判定提示词，否则两条链路对同一发现的结论会漂移——故抽到此处共用。

import (
	"fmt"
	"strings"

	conf "github.com/AiAgent/confType"
)

// verifySourceSysPrompt 源码级判定的系统提示词
const verifySourceSysPrompt = "你是资深代码审计专家。给定一条静态审计发现的候选漏洞（规则、文件、行号、命中内容）与相关源码上下文，" +
	"请判断该发现是否为真实可利用的漏洞。只输出 JSON：{\"status\":\"confirmed|false_positive\",\"ai_note\":\"判定说明（简洁中文）\",\"fix_advice\":\"修复建议（简洁中文，含代码要点）\"}。" +
	"判定要点：参数是否可被外部输入影响、是否存在净化、调用链是否可达。无法判定时 status 用 confirmed 并在 ai_note 说明不确定原因。"

// buildVerifySourcePrompt 组装单条发现的源码级判定提示词
func buildVerifySourcePrompt(f conf.AiAuditFinding, codeCtx string) string {
	return fmt.Sprintf("【审计发现】\n规则: %s（%s）\n等级: %d  置信度: %d\n文件: %s 第 %d 行\n命中内容: %s\nAI 预注记: %s\n\n【源码上下文】\n%s\n\n请输出判定 JSON。",
		f.RuleName, f.CweId, f.RiskLevel, f.Confidence, f.File, f.Line, f.MatchText, f.AiNote, codeCtx)
}

// applyPocToAuditFinding 把 POC 验证结论写回审计发现（供控制器落库并自动推送扫描结果）
func applyPocToAuditFinding(f *conf.AiAuditFinding, v *conf.CaVerifyVerdict) {
	if v == nil {
		return
	}
	if !v.PocAttempted {
		f.PocError = v.PocError
		return
	}
	f.PocAttempted = 1
	// PocVerified 必须描述**本次（最后一次）尝试**，不能"粘住"上一次的成功：
	// PocRequest/PocResponse/PocPackets 全都会被本次尝试覆盖（见下方与 applyPocPacketsToFinding），
	// 若本次没验成功却保留 PocVerified=1，就会出现"标签写着 POC 成功、报文却是失败那次"的
	// 自相矛盾（用户提问的正是这个不变式：成功就必须有对应的成功报文）。
	// 典型触发场景：对已成功的发现再点一次「AI 验证」，第二次失败/额度不足。
	// 注意 `!v.PocAttempted` 的早退分支不重置——那次**根本没尝试**，旧结论与旧报文仍然配套。
	if v.PocVerified {
		f.PocVerified = 1
	} else {
		f.PocVerified = 0
	}
	f.PocMethod = v.PocMethod
	f.PocUrl = v.PocURL
	f.PocRequest = v.PocRequest
	f.PocResponse = v.PocResponse
	f.PocStatusCode = v.PocStatusCode
	f.PocError = v.PocError
	// POC 协议（2026-09-16）：tcp/udp 时上面的报文为 hex、PocUrl 为伪协议。
	// 归一空值 → "http"，保证落库 ca_finding.PocProtocol 与推送扫描结果
	// （RequestData.Protocol）口径明确，不出现"空协议"歧义。
	f.PocProtocol = normalizePocProtocolName(v.PocProtocol)
	// 危险操作·已构建但未发送（2026-09-16）：置位后由 `reconcile` 以「禁止AI测试项」口径上报，
	// 扫描结果据此打标签（用户诉求：这类 POC 不实测，交人工确认后手动发起）。
	if v.PocDryRun {
		f.PocDryRun = 1
	} else {
		f.PocDryRun = 0
	}
	// 逐轮报文（2026-09-16）：单值字段只留最后一轮，数组保留每轮，供结果面板 ‹ › 切换。
	// 放在这里而不是各调用点，是因为手动「AI 验证」（caVerify.go）与自动构建 POC
	// （audit_auto_poc.go）都经本函数回写——写在一处才不会漏掉某条链路。
	applyPocPacketsToFinding(f, v)
}

// normalizePocProtocolName 协议名归一（空/"https"/未知 → "http"），供回写与落库使用。
func normalizePocProtocolName(raw string) string {
	switch p := strings.ToLower(strings.TrimSpace(raw)); p {
	case "tcp", "udp":
		return p
	default:
		return "http"
	}
}

// ── 会话内 AI 自行实测的 POC 证据回填（2026-09-20） ───────────────────────────
//
// 背景（用户实测反馈）：审计结果面板里大量条目树上标「漏洞」、右侧写「AI判定为漏洞」，
// 但「请求报文 / 响应报文」两个页签**全空**，且「POC 验证结论」写「未构建 POC」——
// 用户据此提问："AI 都判成漏洞了，请求报文怎么可能是空的？"
//
// 真实数据核对（会话 ais-69d3bd71，177 条发现）：20 条 `confirmed` 中 8 条
// `PocAttempted=0` 且一行报文都没有，而它们的 `AiNote` 却写着"已实测验证"。
// 根因不在数据落库链路，而在**AI 的实测动作没有回填通道**：审计会话的 ReAct 循环里，
// AI 是用自己的 `http_request` 工具实测的（该会话 38 次 http_request），随后用
// `audit_findings update` 回写结论——而这个工具**只接受 status + 自由文本 note**，
// 没有把那次真实请求/响应落到 finding 上的参数。于是"AI 确实实测过"只存在于会话事件流，
// `ca_finding` 一行报文都没有：面板只能显示空报文 +「未构建 POC」。
//
// 本节的证据回填补上这条通道：`audit_findings update` 可携带
// poc_url / poc_method / poc_request / poc_response / poc_status / poc_verified，
// 写入既有的 Poc* 字段（与自动 POC 链路**同一组列**，GUI/控制器无需改动即可展示），
// 并让"有真实报文的 confirmed"按既有门槛（`PocAttempted==1 && PocRequest!=""`）进入扫描结果。

// auditPocEvidence 会话内 AI 自行实测后回填的一组 POC 证据
type auditPocEvidence struct {
	Method   string
	URL      string
	Request  string
	Response string
	Status   int
	Verified bool
}

// given 是否携带了任何证据字段——用于区分"回填实测证据"与"只改状态/备注"。
// 判据不含 Verified：只写 `poc_verified=true` 而不给报文，不构成证据（见 applyAuditPocEvidence）。
func (e auditPocEvidence) given() bool {
	return strings.TrimSpace(e.URL) != "" || strings.TrimSpace(e.Request) != "" ||
		strings.TrimSpace(e.Response) != "" || e.Status > 0
}

// applyAuditPocEvidence 把 AI 自行实测的证据写入审计发现（就地改写）。
//
// 只写"实测证据"这一组字段，**不动 Status/AiNote**（那是 updateAuditFinding 的职责），
// 也不写 PocError——AI 未验证成功时原因已写在它的 note 里，由代码编造原因反而误导。
func applyAuditPocEvidence(f *conf.AiAuditFinding, ev auditPocEvidence) {
	if f == nil || !ev.given() {
		return
	}
	f.PocAttempted = 1
	f.PocUrl = strings.TrimSpace(ev.URL)
	f.PocRequest = ev.Request
	f.PocResponse = ev.Response
	f.PocStatusCode = ev.Status
	// 协议按 URL 推断（tcp://、udp:// 伪协议；其余 http），与自动 POC 链路同一归一函数。
	f.PocProtocol = normalizePocProtocol(caPocSpec{URL: f.PocUrl})
	// 非 HTTP 协议不设方法（TCP/UDP 无 HTTP 方法语义），与 caVerifyPoc 同口径。
	f.PocMethod = ""
	if f.PocProtocol == "http" {
		f.PocMethod = strings.ToUpper(strings.TrimSpace(ev.Method))
	}
	// 验证结论以**是否真有请求报文**为准（护栏）：AI 可能声称 verified 却没给报文，
	// 那样落库就是"标成功却无报文"——正是本轮要消灭的自相矛盾。无请求一律记未验证成功。
	f.PocVerified = 0
	if ev.Verified && strings.TrimSpace(f.PocRequest) != "" {
		f.PocVerified = 1
	}
	// 逐轮报文：与自动 POC 链路同构（单值字段=最后一轮 + 数组累积），面板的 ‹ › 切换器据此工作。
	f.PocPackets = append(f.PocPackets, conf.CaPocPacket{
		Round:      len(f.PocPackets) + 1,
		Method:     f.PocMethod,
		URL:        f.PocUrl,
		Request:    f.PocRequest,
		Response:   f.PocResponse,
		StatusCode: f.PocStatusCode,
		Protocol:   f.PocProtocol,
	})
}
