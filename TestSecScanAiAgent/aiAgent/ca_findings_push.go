package aiAgent

// ca_findings_push.go 代码审计粗筛发现增量上报（2026-09-17）
//
// 用户报障："通过 任务列表 > 查看代码审计结果 根本看不到任何结果，应该是代码审计扫描完成就应该可以看结果"。
// 根因：粗筛（runAuditScan + auditAutoVerify）在 AiAgent 侧完成，但发现只随**会话终态结果**回传，
// 控制器直到那时才写 ca_scan；而随后的逐条 POC 构建/验证可能再耗几十分钟，会话失败/被停止
// 时更是永远不落库 → 结果面板一直空着。
//
// 修复：粗筛一完成就推一次（Phase=screen），会话终态仍照旧随 AiAgentResult 推（Phase=final）；
// 控制器按 SessionId 清空重放，先粗筛可见、终态覆盖，不会重复计数。
//
// 失败不阻断会话：推不上去只记日志（终态还有一次机会），审计照常继续。

import (
	conf "github.com/AiAgent/confType"
)

// pushCaFindingsToController 把当前会话的审计发现推给控制器落库
//   - phase: "screen"=粗筛完成 / "final"=会话终态
//
// 返回是否推送成功（仅用于日志/提示，不影响会话流程）
func pushCaFindingsToController(s *Session, findings []conf.AiAuditFinding, phase string) bool {
	if s == nil || s.Task.TaskIde == "" || len(findings) == 0 {
		// 0 条不推：控制器侧"0 条也要落一轮"由会话终态路径负责（避免粗筛阶段先写一条空轮，
		// 会话结束再覆盖时把"确实没发现"与"还没扫完"混在一起）
		return false
	}
	if conf.Call.SendTcpDataJson == nil {
		return false
	}
	payload := conf.AiCaFindingsPush{
		SessionId: s.Task.SessionId,
		TaskIde:   s.Task.TaskIde,
		Findings:  findings,
		Phase:     phase,
	}
	if err := conf.Call.SendTcpDataJson(nil, conf.AiChannel, conf.AiCmdCaFindingsPush, s.Task.SessionId, "", conf.AiCmdCaFindingsPush, payload); err != nil {
		s.SendProgress(conf.AiEventWarn, conf.LangStr("ai.ca_findings_pushEv-01", "代码审计粗筛结果同步失败（将在会话结束时重试）: ")+err.Error(), "", "", "", "", "")
		return false
	}
	s.SendProgress(conf.AiEventInfo, caFindingsPushNotice(phase, len(findings)), "", "", "", "", "")
	return true
}

// caFindingsPushNotice 给用户看的事件文案（纯函数，便于单测）
func caFindingsPushNotice(phase string, findings int) string {
	prefix := "代码审计粗筛完成"
	if phase == "final" {
		prefix = "代码审计会话结束"
	}
	return prefix + "：发现 " + itoaSmall(findings) + " 条已同步到「代码审计结果」（任务列表 → 右键查看代码审计结果）"
}

// itoaSmall 极简整数转字符串（提示文案用，避免引入 strconv）
func itoaSmall(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		return "-" + string(buf)
	}
	return string(buf)
}
