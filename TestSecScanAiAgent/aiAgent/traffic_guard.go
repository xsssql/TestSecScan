package aiAgent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/scanfilter"
)

// ============================================================================
// traffic_guard —— 流量拦截监控（2027-01-01 新增）
// ============================================================================
// 此前「全局扫描过滤规则」命中即硬拒绝，没有审批回路；页面自己发起的请求（XHR / 子资源 /
// 重定向）不经过任何门禁；代理侧也没有一份"发了什么、放行还是拦截、因为哪条规则"的流水。
//
// 三层：
//   监控  —— 会话级流量流水（环形 1000 条）：工具级请求 + 浏览器全部请求（见 browser_traffic.go）；
//   判定  —— 全局扫描过滤规则 > 已学到的写链接 > LLM 审查器（llm_judge.go）> 白名单（不可审批）；
//   处置  —— 工具级命中 → 待审批（复用人工确认弹窗）；浏览器页面级命中 → 网络层直接阻断。
//
// 开关 hardening.trafficGuard / TSS_AI_TRAFFIC_GUARD，**默认关**：关闭时与历史行为完全一致
// （规则命中仍是硬拒绝）。方案：TestSecVulnService/md/AI-ARTEX融合设计方案-第五轮.md。
// ============================================================================

const envTrafficGuard = "TSS_AI_TRAFFIC_GUARD"

// trafficLogMax 流水上限（超出丢最早的）
const trafficLogMax = 1000

// 流水判定值
const (
	trafficPassed   = "passed"   // 未命中任何规则，已放行
	trafficAllowed  = "allowed"  // 命中规则但此前已获批（同会话相同请求不再问）
	trafficApproved = "approved" // 命中规则，本次人工批准
	trafficRejected = "rejected" // 命中规则，人工拒绝 / 超时 / 无人值守
	trafficBlocked  = "blocked"  // 浏览器页面级请求在网络层被阻断
	trafficDenied   = "denied"   // LLM 审查器判 DENY
	trafficJudgeAsk = "asked"    // LLM 审查器判 ASK（随后走审批）
	trafficFailed   = "failed"   // 工具执行失败（与拦截无关，如实记录）
)

// trafficEntry 一条流量记录
type trafficEntry struct {
	Seq     int    `json:"seq"`
	Time    string `json:"time"`
	Source  string `json:"source"` // tool | browser
	Tool    string `json:"tool,omitempty"`
	Method  string `json:"method,omitempty"`
	URL     string `json:"url"`
	Status  string `json:"status,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Verdict string `json:"verdict"`
	Rule    string `json:"rule,omitempty"`
	Comment string `json:"comment,omitempty"`
}

func trafficGuardEnabled() bool { return hardSwitch(envTrafficGuard, "trafficGuard", false) }

// recordTraffic 追加一条流量记录并返回带序号的副本（加锁；流水超上限丢最早的）
func (s *Session) recordTraffic(e trafficEntry) trafficEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trafficSeq++
	e.Seq = s.trafficSeq
	if e.Time == "" {
		e.Time = time.Now().Format("15:04:05")
	}
	e.URL = truncateRunes(e.URL, 300)
	s.trafficLog = append(s.trafficLog, e)
	if len(s.trafficLog) > trafficLogMax {
		s.trafficLog = s.trafficLog[len(s.trafficLog)-trafficLogMax:]
	}
	return e
}

// trafficLogSnapshot 流水快照；verdict 非空时只取该判定值；limit ≤0 取全部
func (s *Session) trafficLogSnapshot(verdict string, limit int) []trafficEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]trafficEntry, 0, len(s.trafficLog))
	for i := len(s.trafficLog) - 1; i >= 0; i-- {
		e := s.trafficLog[i]
		if verdict != "" && e.Verdict != verdict {
			continue
		}
		out = append(out, e)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// trafficCounts 各判定值的计数（newest→oldest 遍历后聚合）
func (s *Session) trafficCounts() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]int{}
	for _, e := range s.trafficLog {
		m[e.Verdict]++
	}
	return m
}

// trafficFingerprint 请求指纹（工具 + 方法 + URL）：同会话内完全相同的请求批准一次即可
func trafficFingerprint(toolName, method, rawURL string) string {
	h := sha256.Sum256([]byte(strings.ToLower(toolName) + "\x00" + strings.ToUpper(strings.TrimSpace(method)) + "\x00" + strings.TrimSpace(rawURL)))
	return hex.EncodeToString(h[:12])
}

func (s *Session) isTrafficApproved(fp string) bool {
	if fp == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trafficApproved[fp]
}

func (s *Session) rememberTrafficApproval(fp string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.trafficApproved == nil {
		s.trafficApproved = make(map[string]bool, 8)
	}
	if len(s.trafficApproved) < 200 {
		s.trafficApproved[fp] = true
	}
}

// askApproval 发人工确认并等待裁决。无人值守任务按 unattendedPolicy（allow 放行留痕，其余拒绝）。
// 复用沙盒确认弹窗（AiEventConfirmReq）：GUI 不需要新的弹窗类型。
func (s *Session) askApproval(pendingID, askMsg, toolName, argsJSON, url string, score int, reasons []string, stepName string) bool {
	if s.Task.Unattended {
		switch s.unattendedPolicy() {
		case "allow":
			s.SendProgress(conf.AiEventWarn, conf.LangStr("ai.Traffic-11", "无人值守模式：已拦截的请求按策略自动放行（留痕）"), toolName, argsJSON, url, "", "")
			s.addStep(map[string]any{"step": stepName + "_unattended_allow", "tool": toolName, "args": argsJSON, "time": time.Now().Format("15:04:05")})
			return true
		default:
			s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.Traffic-12", "无人值守模式：已拦截的请求未获批准，拒绝"), toolName, argsJSON, url, "", "")
			s.addStep(map[string]any{"step": stepName + "_unattended_deny", "tool": toolName, "args": argsJSON, "time": time.Now().Format("15:04:05")})
			return false
		}
	}
	if riskNote := riskSummaryOf(score, reasons); riskNote != "" {
		askMsg += "（" + riskNote + "）"
	}
	s.sendEvent(conf.AiProgressEvent{
		Type: conf.AiEventConfirmReq, Content: askMsg, Tool: toolName, Args: argsJSON, Url: url,
		PendingActionId: pendingID, RiskScore: score, RiskReasons: reasons,
	})
	return s.AwaitConfirm(pendingID)
}

// trafficGate 工具级请求的门禁与处置（替代此前"命中即硬拒绝"的两段代码）。
//
// 返回 handled=true 表示调用方应直接把 result 回给模型；handled=false 时 preApproved 表示
// "已有人批准过，后面的沙盒确认不必再问一次"。
func (s *Session) trafficGate(toolName string, args map[string]any, argsJSON, callID string) (result *ToolResult, preApproved, handled bool) {
	rule, hitRule := GateToolCall(toolName, args)
	var linkSrc string
	if !hitRule {
		for _, c := range toolCallContexts(toolName, args) {
			if src, blocked := s.LearnedLinkBlocked(c.URL); blocked {
				linkSrc, hitRule = src, true
				break
			}
		}
	}
	if !hitRule {
		return nil, false, false
	}
	var desc, step string
	switch {
	case linkSrc != "":
		desc, step = linkSrc, "scan_filter_link_block"
		// 相似写链接：保留原文案里"来源"的说明
		desc = conf.LangStr("ai.Traffic-13", "与页面写操作链接相似（来源：") + linkSrc + "）"
	default:
		desc, step = scanfilter.Describe(rule), "scan_filter_block"
	}
	var method, rawURL string
	if cs := toolCallContexts(toolName, args); len(cs) > 0 {
		method, rawURL = cs[0].Method, cs[0].URL
	}
	if rawURL == "" {
		rawURL = argsGetString(args, "url")
	}

	// ── 开关关闭：历史行为（硬拒绝）──
	if !trafficGuardEnabled() {
		msg := s.deterministicBlockMessage(toolName, rule, linkSrc != "", linkSrc, rawURL)
		s.blockEventAndStep(toolName, argsJSON, rule, linkSrc != "", rawURL, step, desc, linkSrc)
		return &ToolResult{Success: false, Output: msg}, false, true
	}

	// ── 开关开启：拦截 → 等待审批 ──
	fp := trafficFingerprint(toolName, method, rawURL)
	if s.isTrafficApproved(fp) {
		s.recordTraffic(trafficEntry{Source: "tool", Tool: toolName, Method: method, URL: rawURL, Verdict: trafficAllowed, Rule: desc})
		s.addStep(map[string]any{"step": "traffic_allowed_cached", "tool": toolName, "url": rawURL, "rule": desc, "time": time.Now().Format("15:04:05")})
		return nil, true, false
	}
	score, reasons := riskAssess(toolName, argsJSON)
	s.recordTraffic(trafficEntry{Source: "tool", Tool: toolName, Method: method, URL: rawURL, Verdict: "pending", Rule: desc})
	askMsg := fmt.Sprintf(conf.LangStr("ai.Traffic-01", "请求被拦截，等待审批：[%s] 命中全局扫描过滤规则「%s」"), toolName, desc)
	pendingID := fmt.Sprintf("%s-tg-%s", s.Task.SessionId, callID)
	s.SendProgress(conf.AiEventWarn, conf.LangStr("ai.Traffic-02", "流量拦截: 请求待审批 - ")+toolName+" - "+truncateRunes(desc, 80), toolName, argsJSON, rawURL, "", "")
	approved := s.askApproval(pendingID, askMsg, toolName, argsJSON, rawURL, score, reasons, "traffic")
	if approved {
		s.rememberTrafficApproval(fp)
		s.recordTraffic(trafficEntry{Source: "tool", Tool: toolName, Method: method, URL: rawURL, Verdict: trafficApproved, Rule: desc})
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.Traffic-03", "用户已批准被拦截的请求: ")+toolName, toolName, "", rawURL, "", "")
		s.addStep(s.riskStep(map[string]any{"step": "traffic_approved", "tool": toolName, "args": argsJSON, "url": rawURL, "rule": desc, "time": time.Now().Format("15:04:05")}, toolName, argsJSON))
		return nil, true, false
	}
	s.recordTraffic(trafficEntry{Source: "tool", Tool: toolName, Method: method, URL: rawURL, Verdict: trafficRejected, Rule: desc})
	s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.Traffic-04", "被拦截的请求未获批准: ")+toolName, toolName, "", rawURL, "", "")
	s.addStep(s.riskStep(map[string]any{"step": "traffic_rejected", "tool": toolName, "args": argsJSON, "url": rawURL, "rule": desc, "time": time.Now().Format("15:04:05")}, toolName, argsJSON))
	msg := fmt.Sprintf(conf.LangStr("ai.Traffic-05", "请求被拦截：未获批准。工具 [%s] 命中全局扫描过滤规则「%s」（目标 %s）。该请求未发送。请改用只读方式验证，或调用 finish 总结已有发现。"),
		toolName, desc, truncateRunes(rawURL, 120))
	return &ToolResult{Success: false, Output: msg}, false, true
}

// deterministicBlockMessage 开关关闭时的硬拒绝文案（与 2026-09-21 起的历史文案一致）
func (s *Session) deterministicBlockMessage(toolName string, rule scanfilter.Rule, link bool, linkSrc, rawURL string) string {
	if link {
		return "工具 [" + toolName + "] 被全局扫描过滤规则拦截：目标地址 " + rawURL +
			" 与此前从页面里枚举出的写操作链接相似（来源：" + linkSrc + "）。" +
			"访问它可能改动/清空目标数据，已跳过未发送。请改用只读方式验证，或调用 finish 总结已有发现。"
	}
	return "工具 [" + toolName + "] 被全局扫描过滤规则拦截（规则：" + scanfilter.Describe(rule) + "）。" +
		"该请求可能导致目标数据被写入/删除/导入/修改，已跳过未发送。请改用只读方式验证，或调用 finish 总结已有发现。"
}

func (s *Session) blockEventAndStep(toolName, argsJSON string, rule scanfilter.Rule, link bool, rawURL, step, desc, linkSrc string) {
	if link {
		s.SendProgress(conf.AiEventWarn,
			conf.LangStr("ai.ScanFilter-06", "全局扫描过滤规则拦截(相似写链接): ")+toolName+" - "+rawURL,
			toolName, argsJSON, rawURL, "", "")
		s.addStep(map[string]any{"step": step, "tool": toolName, "args": argsJSON, "url": rawURL, "source": linkSrc, "time": time.Now().Format("15:04:05")})
		return
	}
	s.SendProgress(conf.AiEventWarn,
		conf.LangStr("ai.ScanFilter-05", "全局扫描过滤规则拦截: ")+toolName+" - "+scanfilter.Describe(rule),
		toolName, argsJSON, rawURL, "", "")
	s.addStep(map[string]any{"step": step, "tool": toolName, "args": argsJSON, "rule": desc, "time": time.Now().Format("15:04:05")})
}

// recordToolTraffic 工具执行后补记结果（放行的请求也要入账：发了什么、回了什么）
func (s *Session) recordToolTraffic(toolName, method, rawURL string, ok bool, bytes int) {
	if strings.TrimSpace(rawURL) == "" {
		return
	}
	v := trafficPassed
	if !ok {
		v = trafficFailed
	}
	s.recordTraffic(trafficEntry{Source: "tool", Tool: toolName, Method: method, URL: rawURL, Bytes: bytes, Verdict: v})
}

// trafficLogTool 只读工具：查看本会话流量流水
func trafficLogTool() *Tool {
	return &Tool{
		Name:        "traffic_log",
		Description: conf.LangStr("ai.Traffic-20", "查看本会话的请求流量流水（工具级请求与浏览器页面发起的全部请求）。verdict 过滤：passed 已放行 / allowed 已获批 / approved 本次批准 / rejected 未获批准 / blocked 网络层阻断 / failed 执行失败。用于回答「刚才到底发了哪些请求、哪些被拦」"),
		Perm:        PermSafe,
		Execute: func(ctx context.Context, args map[string]any, s *Session) ToolResult {
			limit := argsGetInt(args, "limit", 50)
			if limit <= 0 || limit > 200 {
				limit = 50
			}
			entries := s.trafficLogSnapshot(strings.ToLower(strings.TrimSpace(argsGetString(args, "verdict"))), limit)
			var sb strings.Builder
			c := s.trafficCounts()
			fmt.Fprintf(&sb, "%s", fmt.Sprintf(conf.LangStr("ai.Traffic-21", "本会话流量流水（共 %d 条）："), len(s.trafficLogSnapshot("", 0))))
			for _, k := range []string{trafficPassed, trafficAllowed, trafficApproved, trafficRejected, trafficBlocked, trafficFailed} {
				if c[k] > 0 {
					fmt.Fprintf(&sb, " %s=%d", k, c[k])
				}
			}
			sb.WriteString("\n")
			if len(entries) == 0 {
				sb.WriteString(conf.LangStr("ai.Traffic-22", "（没有符合条件的记录）"))
			}
			for _, e := range entries {
				line := fmt.Sprintf("#%d %s [%s] %s %s %s %s", e.Seq, e.Time, e.Source, e.Tool, e.Method, e.URL, e.Verdict)
				if e.Status != "" {
					line += " " + e.Status
				}
				if e.Rule != "" {
					line += " ← " + truncateRunes(e.Rule, 80)
				}
				sb.WriteString(line + "\n")
			}
			return ToolResult{Success: true, Output: sb.String()}
		},
	}
}
