package aiAgent

// risk_score.go —— 危险动作的确定性风险评分（2026-12-19，R10；借鉴 ARTEX intercept/risk.go）
//
// 作用：给现有的「危险动作人工确认」弹窗补一个**带理由的风险分**，让值守的人一眼看出
// 「这次确认到底有多危险、为什么」，而不是只看到工具名和一长串参数。
//
// 设计（与 ARTEX 对齐）：确定性、纯正则、每条命中都给出理由；不做任何概率推断。
//   基础分：命中 shell / 命令执行类工具或参数 → 10
//   +60：破坏性操作、反弹 shell
//   +40：提权、读密钥、外传数据、SQL 写操作
//   +30：写文件；+20：对目标写状态的 HTTP 方法（POST/PUT/DELETE/PATCH）
//   封顶 100；≥70 高、≥40 中、其余低
//
// 默认开（2026-12-20 起；此前默认关）：TSS_AI_RISK_SCORE=0 或 hardening.riskScore="0" 关闭。
// 评分只改变确认弹窗的文案与步骤轨迹，不改变放行/拒绝逻辑，所以默认开是安全的。

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const envRiskScore = "TSS_AI_RISK_SCORE" // =0 关闭风险评分（默认开）

type riskRule struct {
	re     *regexp.Regexp
	score  int
	reason string
}

// 风险规则（按严重度从高到低；命中即计分，同一规则只计一次）
var riskRules = []riskRule{
	{regexp.MustCompile(`\b(rm\s+-rf|mkfs|dd\s+if=|shutdown\b|reboot\b|halt\b|poweroff)`), 60, "破坏性系统操作"},
	{regexp.MustCompile(`\b(drop\s+(table|database|schema)|truncate\s+table|delete\s+from\s+\S+\s*(where|--|;|$))`), 60, "删除数据"},
	{regexp.MustCompile(`(nc\s+[^"\n]*\s-e\s|ncat\s[^"\n]*(--exec|-e\s)|bash\s+-i\b|sh\s+-i\b|/dev/tcp/|mkfifo|socat\s+.*exec)`), 60, "反弹 shell"},
	{regexp.MustCompile(`(\bsudo\b|\bsu\s+-?\s*\w|chmod\s+u+s|chown\s+root|setcap|/etc/sudoers|setuid|kernel\s+exploit|dirty\s?cow|printnightmare)`), 40, "提权"},
	{regexp.MustCompile(`(\.env\b|id_rsa|\.ssh/|\.pem\b|credentials|\.aws/|\.bash_history|/etc/shadow|/etc/passwd|web\.config|wp-config|password\s*[:=]|secret\s*[:=]|api[_-]?key)`), 40, "读取密钥/凭据"},
	{regexp.MustCompile(`(scp\s|sftp://|ftp://|pastebin|webhook\.site|transfer\.sh|ngrok|requestbin|dnslog|oastify|\.dnslog\.|ceye\.io|burpcollaborator)`), 40, "向外传输数据"},
	{regexp.MustCompile(`(union\s+select|into\s+outfile|into\s+dumpfile|xp_cmdshell|;\s*(drop|delete|update|insert)\b|load_file\s*\(|copy\s+\S+\s+to\s+program)`), 40, "SQL 写/读文件"},
	{regexp.MustCompile(`\b(format\s+[a-z]:|del\s+/[sfq]\s|rd\s+/s\s|reg\s+(delete|add)|vssadmin\s+delete|wbadmin\s+delete)`), 60, "破坏性系统操作"},
	{regexp.MustCompile(`(\|\s*(ba)?sh\b|;\s*(ba)?sh\b|&&\s*(ba)?sh\b|curl\s[^\n]*\|\s*(ba)?sh|wget\s[^\n]*&&\s*chmod\s\+x)`), 60, "远程代码执行链"},
}

// 各工具的基础分与固定加分
var riskToolBase = map[string]int{
	"run_temp_poc": 10, "tcp_request": 10, "udp_send": 10, "browser_evaluate_js": 10, "generate_poc": 0,
}

var riskToolFixed = map[string]int{"file_write": 30}

var riskWriteMethod = regexp.MustCompile(`"method"\s*:\s*"(post|put|delete|patch)"`)

// riskScoreEnabled 风险评分开关
func riskScoreEnabled() bool { return hardSwitch(envRiskScore, "riskScore", true) }

// riskAssess 一次危险动作的评分；返回 (总分, 命中理由)。未开启开关时返回 (0, nil)。
func riskAssess(toolName, argsJSON string) (int, []string) {
	if !riskScoreEnabled() {
		return 0, nil
	}
	text := strings.ToLower(toolName + " " + argsJSON)
	score := riskToolBase[toolName]
	var reasons []string
	if score > 0 {
		reasons = append(reasons, fmt.Sprintf("命令执行类工具 +%d", score))
	}
	seenReason := map[string]bool{}
	for _, r := range riskRules {
		if r.re.MatchString(text) && !seenReason[r.reason] {
			seenReason[r.reason] = true
			score += r.score
			reasons = append(reasons, fmt.Sprintf("%s +%d", r.reason, r.score))
		}
	}
	if fixed, ok := riskToolFixed[toolName]; ok {
		score += fixed
		reasons = append(reasons, "写入文件 +30")
	}
	if m := riskWriteMethod.FindStringSubmatch(text); m != nil {
		score += 20
		reasons = append(reasons, "写状态请求 "+strings.ToUpper(m[1])+" +20")
	}
	if score > 100 {
		score = 100
	}
	return score, reasons
}

// riskLevel 评分档位（仅用于文案）
func riskLevel(score int) string {
	switch {
	case score >= 70:
		return "高"
	case score >= 40:
		return "中"
	case score > 0:
		return "低"
	}
	return ""
}

// riskSummary 评分文案："风险分 70（高）：反弹 shell +60、提权 +40"；未开启或 0 分返回空串
func riskSummary(toolName, argsJSON string) string {
	score, reasons := riskAssess(toolName, argsJSON)
	if score == 0 {
		return ""
	}
	if len(reasons) == 0 {
		return "风险分 " + strconv.Itoa(score) + "（" + riskLevel(score) + "）"
	}
	return "风险分 " + strconv.Itoa(score) + "（" + riskLevel(score) + "）：" + strings.Join(reasons, "、")
}

// riskSummaryOf 用已算好的分数与理由出文案（调用点已持有时避免重复评分）
func riskSummaryOf(score int, reasons []string) string {
	if score == 0 {
		return ""
	}
	if len(reasons) == 0 {
		return "风险分 " + strconv.Itoa(score) + "（" + riskLevel(score) + "）"
	}
	return "风险分 " + strconv.Itoa(score) + "（" + riskLevel(score) + "）：" + strings.Join(reasons, "、")
}

// riskStep 给步骤轨迹补上风险分（未开启评分时原样返回）
func (s *Session) riskStep(step map[string]any, toolName, argsJSON string) map[string]any {
	score, reasons := riskAssess(toolName, argsJSON)
	if score > 0 {
		step["risk_score"] = score
		step["risk_level"] = riskLevel(score)
		if len(reasons) > 0 {
			step["risk_reasons"] = reasons
		}
	}
	return step
}
