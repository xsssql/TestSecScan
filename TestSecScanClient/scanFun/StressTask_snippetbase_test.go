package scanFun

// StressTask_snippetbase_test.go —— 响应基线 + 引用压缩（2026-11-02）：
// 同任务内相同 Snippet 只回传一次全文（基线），后续行只带 BaseID 引用；
// 基线满后回退独立存储，不能丢数据。

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestStressSnippetBaseEncoding(t *testing.T) {
	tk := &stressTask{snippet: true}
	mk := func(s string) conf.StressResultRow {
		r := conf.StressResultRow{Seq: 1, Status: 200, Snippet: s}
		tk.encodeSnippetBase(&r)
		return r
	}

	// 第一条：登记基线 0，携带全文
	r1 := mk("same-body")
	if r1.BaseID != 0 || r1.Snippet != "same-body" {
		t.Fatalf("首条应登记基线 0 并保留全文，got BaseID=%d Snippet=%q", r1.BaseID, r1.Snippet)
	}
	// 相同响应：只回传引用
	r2 := mk("same-body")
	if r2.BaseID != 0 || r2.Snippet != "" {
		t.Fatalf("相同响应应只回传 BaseID=0 引用，got BaseID=%d Snippet=%q", r2.BaseID, r2.Snippet)
	}
	// 不同响应：登记基线 1
	r3 := mk("other-body")
	if r3.BaseID != 1 || r3.Snippet != "other-body" {
		t.Fatalf("新响应应登记基线 1，got BaseID=%d Snippet=%q", r3.BaseID, r3.Snippet)
	}
	// 无 Snippet（未采集/错误行）
	r4 := mk("")
	if r4.BaseID != -1 {
		t.Fatalf("无 Snippet 应 BaseID=-1，got %d", r4.BaseID)
	}

	// 基线满：第 stressSnippetBaseMax 个新响应之后回退独立存储（BaseID=-1，Snippet 保留）
	for i := 0; i < stressSnippetBaseMax; i++ {
		_ = mk("body-" + strings.Repeat("x", i))
	}
	rFull := mk("overflow-body")
	if rFull.BaseID != -1 || rFull.Snippet != "overflow-body" {
		t.Fatalf("基线满后应回退独立存储（BaseID=-1/Snippet 保留），got BaseID=%d Snippet=%q", rFull.BaseID, rFull.Snippet)
	}
	// 命中已有基线仍然生效（不受影响）
	if hit := mk("same-body"); hit.BaseID != 0 || hit.Snippet != "" {
		t.Fatalf("基线满后已有基线引用仍应生效，got BaseID=%d Snippet=%q", hit.BaseID, hit.Snippet)
	}
}

func TestStressSnippetBaseDisabledWhenNotSampling(t *testing.T) {
	tk := &stressTask{snippet: false}
	r := conf.StressResultRow{Seq: 1, Status: 200}
	tk.encodeSnippetBase(&r)
	if r.BaseID != -1 {
		t.Fatalf("未开启 Snippet 采集时 BaseID 应为 -1，got %d", r.BaseID)
	}
}
