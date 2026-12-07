package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestParseFailReportJSON JSON 解析（含代码围栏/杂文本/纯 Markdown 兜底）
func TestParseFailReportJSON(t *testing.T) {
	// 1) 标准 JSON
	rep, con := parseFailReportJSON(`{"conclusion":"会话因轮数上限结束","report":"# 报告\n## 一、已确认\n- 无"}`)
	if !strings.Contains(rep, "# 报告") || con != "会话因轮数上限结束" {
		t.Errorf("标准 JSON 解析失败: rep=%q con=%q", rep, con)
	}
	// 2) 带 ``` 围栏
	rep2, _ := parseFailReportJSON("```json\n{\"conclusion\":\"c\",\"report\":\"# R2\"}\n```")
	if !strings.Contains(rep2, "# R2") {
		t.Errorf("围栏 JSON 解析失败: %q", rep2)
	}
	// 3) 非 JSON：整段当报告，结论取首个非空行
	rep3, con3 := parseFailReportJSON("# 我的报告\n正文内容")
	if !strings.Contains(rep3, "正文内容") || con3 != "我的报告" {
		t.Errorf("纯 Markdown 兜底失败: rep=%q con=%q", rep3, con3)
	}
}

// TestAnnotateDeterministicFallback 回退标注：必须写明"未调用 LLM"与失败原因
func TestAnnotateDeterministicFallback(t *testing.T) {
	out := annotateDeterministicFallback("# AI 渗透报告（会话未正常完成）\n\n> **失败原因**：x\n", "LLM 配置不完整")
	if !strings.Contains(out, "未调用 LLM") || !strings.Contains(out, "LLM 配置不完整") {
		t.Errorf("回退标注缺失: %s", out)
	}
	// 标注应位于标题之后（用户第一眼可见）
	if strings.Index(out, "未调用 LLM") > strings.Index(out, "失败原因") {
		t.Errorf("回退标注位置应在失败原因之前: %s", out)
	}
}

// TestEnrichFailResultFallback 无可用 LLM 时应保留确定性报告并标注"未调用 LLM"（不 panic）
func TestEnrichFailResultFallback(t *testing.T) {
	s := &Session{
		Task:              conf.AiPentestTask{SessionId: "ais-x", TaskIde: "t1"},
		reportedVulnNames: map[string]bool{"命令注入": true},
		Config:            conf.AiConfig{Provider: conf.AiProviderConfig{}}, // baseUrl/model 为空 → LLM 不可用
	}
	res := conf.AiTaskResult{Status: conf.AiTaskFailed, ErrorMsg: "已达到最大轮数(100)仍未得出结论"}
	res.Conclusion = buildFailConclusion(res.ErrorMsg)
	res.ReportMarkdown = buildFailReport(failReportInput{Status: res.Status, ErrMsg: res.ErrorMsg, ReportedVulns: []string{"命令注入"}})
	s.enrichFailResultWithLLM(&res)
	if !strings.Contains(res.ReportMarkdown, "未调用 LLM") {
		t.Errorf("LLM 不可用时应回退并标注未调用 LLM:\n%s", res.ReportMarkdown)
	}
	if !strings.Contains(res.Conclusion, "最大轮数") {
		t.Errorf("回退时 Conclusion 应保留失败原因，实际 %q", res.Conclusion)
	}
	// 无任何进展时不触发（等价于不处理）
	s2 := &Session{Task: conf.AiPentestTask{SessionId: "ais-y"}}
	res2 := conf.AiTaskResult{Status: conf.AiTaskFailed, ErrorMsg: "x", ReportMarkdown: "base"}
	s2.enrichFailResultWithLLM(&res2)
	if res2.ReportMarkdown != "base" {
		t.Errorf("无进展时不应改写报告，实际 %q", res2.ReportMarkdown)
	}
}

// TestBuildFailReportPrompt 提示词应包含目标/失败原因/已上报漏洞，并要求列出"推测但未上报"章节
func TestBuildFailReportPrompt(t *testing.T) {
	s := &Session{
		Task: conf.AiPentestTask{
			SessionId: "ais-z", TaskLevel: true,
			VulnDetail: conf.VulnerabilityDetail{URL: "http://t/ping.php", VulnName: "命令注入"},
			SeedUrls:   []string{"http://t/"},
		},
		reportedVulnNames: map[string]bool{"SQL注入-联合注入": true},
		StepTrace: []map[string]any{
			{"step": "action", "tool": "http_request", "url": "http://t/a.php", "success": true, "time": "10:00:01"},
		},
		HttpExchanges: []conf.AiHttpExchange{{Method: "GET", URL: "http://t/a.php", StatusCode: 200, TimeMs: 12}},
	}
	p := buildFailReportPrompt(s, conf.AiTaskFailed, "已达到最大轮数(100)仍未得出结论")
	for _, want := range []string{"会话目标", "失败原因"[:4], "SQL注入-联合注入", "http://t/a.php", "conclusion", "report"} {
		if !strings.Contains(p, want) {
			t.Errorf("提示词缺少 %q", want)
		}
	}
	// 系统提示词必须要求"推测但未上报"章节（人工确认的依据）
	if !strings.Contains(failReportSysPrompt, "推测但未上报") || !strings.Contains(failReportSysPrompt, "严禁编造") {
		t.Error("系统提示词缺少推测章节/禁编造要求")
	}
	if !strings.Contains(llmFailReportBanner("原因X"), "需人工确认") {
		t.Error("LLM 报告横幅应提示需人工确认")
	}
}
