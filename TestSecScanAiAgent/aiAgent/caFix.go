package aiAgent

// ============================================================================
// caFix —— AI 修复代码生成（2026-08-30 第二期）
// ============================================================================
// 控制器读取命中文件上下文后随 CaFixTask 下发；本侧单次 LLM 调用生成修复代码
// （整段修复后的函数/代码块），经 CaFixResult 回传控制器落库 ca_finding.FixCode。
// ============================================================================

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

// RunCaFix 修复代码生成执行（aiFun 入口解析后调用，内部异步运行）
func RunCaFix(task conf.CaFixTask) {
	if task.FindingId == "" {
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.caFix-01"}, "", task.FindingId, "file=", task.File)
	go runCaFix(task)
}

func runCaFix(task conf.CaFixTask) {
	llm := newLLMClient()
	cfg := Manager.GetConfig()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// 调用器（2026-09-16）：AI 修复代码同样享受 LLM 重试（默认 10 次 × 6 秒），
	// 服务商抖动不再直接变成"修复失败"。
	caller := newLLMCaller(llm, cfg.Agent, cfg.Provider, nil, nil, nil)

	result := conf.CaFixResult{SessionId: task.SessionId, FindingId: task.FindingId, Ok: false}
	sys := "你是资深安全开发专家。给定静态审计发现的漏洞（规则/CWE/命中代码上下文），" +
		"生成修复后的完整代码段（修复所在函数或代码块，保持语言与风格一致，附必要注释）。" +
		"只输出 JSON：{\"fix_advice\":\"一句话修复要点（中文）\",\"fix_code\":\"修复后的完整代码段\"}，" +
		"fix_code 内的换行用 \\n 转义。"
	user := fmt.Sprintf("【漏洞】%s（%s）\n【语言】%s\n【文件】%s 第 %d 行\n【命中内容】%s\n【规则描述】%s\n【规则修复建议】%s\n\n【源码上下文】\n%s\n\n请输出修复 JSON。",
		task.RuleName, task.CweId, task.Language, task.File, task.Line, task.MatchText,
		task.RuleDescription, task.RuleSolution, task.CodeContext)

	resp, _, err := caller.CallNoTools(ctx, []chatMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}, nil, nil)
	if err != nil {
		result.FixAdvice = "LLM 调用失败: " + err.Error()
		if conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdCaFixResult, result)
		}
		return
	}
	// 解析 JSON（容忍 ```json 包裹）
	text := resp.Content
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		result.FixAdvice = "LLM 输出无法解析"
		if conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdCaFixResult, result)
		}
		return
	}
	var out struct {
		FixAdvice string `json:"fix_advice"`
		FixCode   string `json:"fix_code"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		result.FixAdvice = "LLM 输出解析失败: " + err.Error()
		if conf.Call.SendTaskEventToController != nil {
			_ = conf.Call.SendTaskEventToController(conf.AiCmdCaFixResult, result)
		}
		return
	}
	result.Ok = true
	result.FixAdvice = strings.TrimSpace(out.FixAdvice)
	result.FixCode = strings.TrimSpace(out.FixCode)
	if conf.Call.SendTaskEventToController != nil {
		_ = conf.Call.SendTaskEventToController(conf.AiCmdCaFixResult, result)
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.caFix-02"}, "", task.FindingId)
}
