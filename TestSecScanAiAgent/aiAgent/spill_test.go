package aiAgent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 溢出 / 取回 / token 感知裁剪（2026-12-19）单测
// ============================================================================

func TestSpillLeavesSmallOutputUntouched(t *testing.T) {
	out := strings.Repeat("a", spillThresholdBytes)
	if got := spillForContext(3, out); got != out {
		t.Fatal("不超过阈值的输出必须原样保留（与旧行为一致）")
	}
}

func TestSpillKeepsHeadTailAndMarker(t *testing.T) {
	head := "HTTP/1.1 200 OK\nContent-Type: text/html\n\n<html>"
	tail := "</html>"
	middle := strings.Repeat("MIDDLE-CONTENT-", 2000)
	out := head + middle + tail
	got := spillForContext(42, out)
	if len(got) >= len(out) {
		t.Fatalf("溢出后应显著变短：%d → %d", len(out), len(got))
	}
	for _, want := range []string{head, tail, "seq=42", "search_output", fmt.Sprintf("共 %d 字节", len(out))} {
		if !strings.Contains(got, want) {
			t.Errorf("溢出结果应包含 %q", want)
		}
	}
	if strings.Contains(got, middle) {
		t.Error("中间内容应被省略")
	}
}

func TestCutBytesRespectsUTF8Boundary(t *testing.T) {
	// 每个中文 3 字节；在 3n+1 处切断会产生半个字符
	s := strings.Repeat("中", 100)
	got := cutBytes(s, 10) // 10 = 3*3+1
	if !strings.HasSuffix(got, "中") || len([]rune(got))*3 != len(got) {
		t.Fatalf("截断应落在完整 UTF-8 序列上，实际 len=%d runes=%d", len(got), len([]rune(got)))
	}
}

func newSpillSession(t *testing.T) *Session {
	t.Helper()
	prev := conf.Call.SendTaskEventToController
	conf.Call.SendTaskEventToController = func(_ string, _ any) error { return nil }
	t.Cleanup(func() { conf.Call.SendTaskEventToController = prev })
	return newSession(conf.AiPentestTask{SessionId: "spill-1"}, conf.AiConfig{}, nil, "")
}

// 大输出工具：返回 head + 可检索的中间内容 + tail
func bigOutputTool(marker string) *Tool {
	return &Tool{
		Name: "big", Perm: PermSafe,
		Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
		Execute: func(_ context.Context, _ map[string]any, _ *Session) ToolResult {
			return ToolResult{Success: true, URL: "http://a.com/big",
				Output: "HEAD-OF-OUTPUT\n" + strings.Repeat("padding-", 2000) + "\n" + marker + "\n" + strings.Repeat("padding-", 2000) + "\nTAIL-OF-OUTPUT"}
		},
	}
}

func TestExecuteToolCallSpillsAndKeepsFullObservation(t *testing.T) {
	s := newSpillSession(t)
	s.Tools = []*Tool{bigOutputTool("THE-HIDDEN-NEEDLE-IN-MIDDLE")}
	res := s.executeToolCall(llmToolCall{ID: "c1", Type: "function", Function: llmToolFunction{Name: "big"}})
	if strings.Contains(res.Output, "THE-HIDDEN-NEEDLE-IN-MIDDLE") {
		t.Fatal("进入上下文的结果不应包含被省略的中间内容")
	}
	if !strings.Contains(res.Output, "HEAD-OF-OUTPUT") || !strings.Contains(res.Output, "TAIL-OF-OUTPUT") {
		t.Fatal("进入上下文的结果应保留开头与结尾")
	}
	// 完整输出留在观察日志里
	obs, ok := s.getObservations().get(1)
	if !ok || !strings.Contains(obs.Output, "THE-HIDDEN-NEEDLE-IN-MIDDLE") {
		t.Fatal("观察日志应保留完整输出")
	}
}

func TestSearchOutputRetrievesMiddleByPattern(t *testing.T) {
	s := newSpillSession(t)
	s.Tools = []*Tool{bigOutputTool("THE-HIDDEN-NEEDLE-IN-MIDDLE"), searchOutputTool()}
	s.executeToolCall(llmToolCall{ID: "c1", Type: "function", Function: llmToolFunction{Name: "big"}})

	res := s.executeToolCall(llmToolCall{ID: "c2", Type: "function",
		Function: llmToolFunction{Name: "search_output", Arguments: `{"source":1,"pattern":"[A-Z-]+NEEDLE-IN-MIDDLE","context":10}`}})
	if !res.Success || !strings.Contains(res.Output, ">>>THE-HIDDEN-NEEDLE-IN-MIDDLE<<<") {
		t.Fatalf("应能从观察日志检索到被省略的中间内容，实际：%s", res.Output)
	}
	if len(res.Output) > 400 {
		t.Fatalf("带 context 的检索应只返回匹配附近内容，实际 %d 字节", len(res.Output))
	}

	// 切片读取
	res = s.executeToolCall(llmToolCall{ID: "c3", Type: "function",
		Function: llmToolFunction{Name: "search_output", Arguments: `{"source":1,"offset":16000,"length":200}`}})
	if !res.Success || !strings.Contains(res.Output, "16000") {
		t.Fatalf("切片读取应返回指定范围，实际：%s", res.Output)
	}

	// 清单
	res = s.executeToolCall(llmToolCall{ID: "c4", Type: "function",
		Function: llmToolFunction{Name: "search_output", Arguments: `{"list":true}`}})
	if !res.Success || !strings.Contains(res.Output, "seq=1") {
		t.Fatalf("list 应列出观察，实际：%s", res.Output)
	}
}

func TestSearchOutputRejectsUnknownSeq(t *testing.T) {
	s := newSpillSession(t)
	res := executeSearchOutput(nil, map[string]any{"source": 99.0, "pattern": "x"}, s)
	if res.Success || !strings.Contains(res.Output, "不存在") {
		t.Fatalf("不存在的序号应明确告知，实际：%s", res.Output)
	}
	if res := executeSearchOutput(nil, map[string]any{"pattern": "x"}, s); res.Success {
		t.Fatal("缺 source 应拒绝并提示用 list")
	}
}

func TestSearchOutputRegisteredAndKept(t *testing.T) {
	if getToolByName(buildToolRegistry(), "search_output") == nil {
		t.Fatal("search_output 应注册")
	}
	if getToolByName(filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"}), "search_output") == nil {
		t.Fatal("search_output 应被白名单强制保留")
	}
}

// ---------- token 感知裁剪 ----------

func newFatSession(n, size int) *Session {
	s := &Session{Task: conf.AiPentestTask{SessionId: "fat"}}
	s.Messages = []chatMessage{{Role: "system", Content: "sys"}, {Role: "user", Content: "task"}}
	for i := 0; i < n; i++ {
		s.Messages = append(s.Messages, chatMessage{Role: "user", Content: strings.Repeat("x", size)})
	}
	return s
}

func TestTrimMessagesForTokensShrinksTail(t *testing.T) {
	s := newFatSession(30, 3000) // 每条 ≈1000 token，共 ≈30000 token
	before := len(s.Messages)
	s.TrimMessagesForTokens(1000, 0) // 阈值远小于占用
	if len(s.Messages) >= before {
		t.Fatalf("占用超阈值时应裁剪：%d → %d", before, len(s.Messages))
	}
	if len(s.Messages) > 2+1+contextTrimKeepRecentMin {
		t.Fatalf("尾部最多保留 %d 条 + 1 条摘要，实际 %d 条", contextTrimKeepRecentMin, len(s.Messages))
	}
	if s.Messages[0].Role != "system" || s.Messages[2].Role != "user" || !strings.Contains(s.Messages[2].Content, "已被省略摘要") {
		t.Fatalf("应保留首 2 条并插入摘要，实际 roles=%s,%s,%s", s.Messages[0].Role, s.Messages[1].Role, s.Messages[2].Role)
	}
}

func TestTrimMessagesForTokensNoopUnderLimit(t *testing.T) {
	s := newFatSession(5, 300)
	s.TrimMessagesForTokens(100000, 0)
	if len(s.Messages) != 7 {
		t.Fatalf("占用未超阈值时不应裁剪，实际 %d 条", len(s.Messages))
	}
	s.TrimMessagesForTokens(0, 0) // limit<=0 = 关闭
	if len(s.Messages) != 7 {
		t.Fatal("limit<=0 应视为关闭")
	}
}

func TestTrimSummaryCarriesLedgerState(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "digest"}, conf.AiConfig{}, nil, "")
	l := s.getLedger()
	hid, _, _ := l.upsertHypothesis(ledgerHypothesis{Statement: "id 参数可注入"}, 1)
	l.addFact(ledgerFact{Summary: "匿名 GET /admin 403", Outcome: factOutNegative, HypothesisID: hid,
		Scope: &factScope{Untested: []string{"role=admin"}}}, 2, nil)
	// 填充到超过条数阈值，触发裁剪
	s.AppendAssistant(chatMessage{Role: "assistant", Content: "start"})
	for i := 0; i < maxHistoryMessages; i++ {
		s.AppendToolResult(fmt.Sprintf("c%d", i), "http_request", "resp")
	}
	s.TrimMessages()
	var summary string
	for _, m := range s.Messages {
		if strings.Contains(m.Content, "已被省略摘要") {
			summary = m.Content
		}
	}
	for _, want := range []string{"开放假设", "id 参数可注入", "最近事实", "匿名 GET /admin 403", "role=admin"} {
		if !strings.Contains(summary, want) {
			t.Errorf("裁剪摘要应包含 %q，实际：\n%s", want, summary)
		}
	}
}

func TestContextUsageTelemetryRecorded(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "tele"}, conf.AiConfig{}, nil, "")
	for i := 1; i <= 3; i++ {
		s.recordContextUsage(i, 1234*i, 12, 5000, 1500)
	}
	var exported stepTraceExport
	if err := json.Unmarshal([]byte(s.StepsJSON()), &exported); err != nil {
		t.Fatalf("StepsJson 应为合法 JSON: %v", err)
	}
	if len(exported.ContextUsage) != 3 || exported.ContextUsage[2]["round"] != float64(3) ||
		exported.ContextUsage[0]["est_tokens"] != float64(1234) || exported.ContextUsage[0]["llm_tokens"] != float64(1500) {
		t.Fatalf("遥测应随 contextUsage 键导出且字段正确，实际：%v", exported.ContextUsage)
	}
	// 遥测不得混进步骤轨迹——轨迹是"本会话做过事没有"的判据
	for _, st := range s.StepTrace {
		if st["step"] == "context_usage" {
			t.Fatal("遥测不应写入 StepTrace")
		}
	}
	// 没有遥测时不带该键
	fresh := newSession(conf.AiPentestTask{SessionId: "tele2"}, conf.AiConfig{}, nil, "")
	if strings.Contains(fresh.StepsJSON(), "contextUsage") {
		t.Fatal("无遥测时不应导出 contextUsage 键")
	}
}

func TestContextTokenLimitFollowsModelWindow(t *testing.T) {
	s := &Session{Config: conf.AiConfig{Provider: conf.AiProviderConfig{Model: "deepseek-chat"}}}
	if got := s.contextTokenLimit(); got != int(65536*contextTrimRatio) {
		t.Fatalf("应按模型窗口 × 比例，实际 %d", got)
	}
	s.Config.Provider.Model = "totally-unknown-model"
	if got := s.contextTokenLimit(); got != int(defaultContextLimit*contextTrimRatio) {
		t.Fatalf("未知模型应回退默认窗口，实际 %d", got)
	}
}
