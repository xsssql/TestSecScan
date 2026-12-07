package confType

// AuditLog_test.go —— 扫描节点审计日志（2026-09-22 新增）
//
// 重点钉住两条**跨模块契约**（出错都不报错、只是静默失效）：
//  1. 文件名必须符合 `<端>-<种类>-<日期>.log`（控制器按此枚举收集，名字对不上就永远收不到）；
//  2. 一行一个 JSON 事件（详情里的换行必须被压掉，否则一条事件会被下游拆成多条）。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TestSecTcpSec/nodelog"
)

func TestAuditLogFileNameMatchesCollectionContract(t *testing.T) {
	date := time.Now().Format("2006-01-02")
	base := filepath.Base(AuditLogPath(date))
	end, kind, gotDate, ok := nodelog.ParseLogFileName(base)
	if !ok {
		t.Fatalf("审计文件名 %q 不符合收集约定 <端>-<种类>-<日期>.log（会导致本端审计日志永远收不到）", base)
	}
	if end != ComponentTag || kind != nodelog.KindAudit || gotDate != date {
		t.Fatalf("文件名契约不符：end=%q kind=%q date=%q（期望 %q/%q/%q）",
			end, kind, gotDate, ComponentTag, nodelog.KindAudit, date)
	}
	if !strings.HasSuffix(filepath.ToSlash(filepath.Dir(AuditLogPath(date))), "/log") {
		t.Fatalf("审计日志应与系统日志同目录（<运行目录>/log），实际 %q", AuditLogPath(date))
	}
}

func TestAuditWritesOneJSONEventPerLine(t *testing.T) {
	// 审计文件句柄是包级单例：先关掉，让写入落到当前运行目录的 log/ 下，
	// 用完删文件（与包内其它用例同款做法，避免污染仓库）。
	FlushAuditLog()
	date := time.Now().Format("2006-01-02")
	path := AuditLogPath(date)
	_, statErr := os.Stat(path)
	t.Cleanup(func() {
		FlushAuditLog()
		if statErr != nil { // 本次新建的才删
			_ = os.Remove(path)
		}
	})

	Audit(AuditEvent{
		Actor:  "scan-node-1",
		Action: AuditActionTaskStart,
		Target: "task-abc123",
		Result: AuditResultOK,
		Detail: "第一行\r\n第二行",
	})
	FlushAuditLog()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("审计文件应已创建: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) == 0 {
		t.Fatal("审计文件不应为空")
	}
	last := lines[len(lines)-1]
	var ev AuditEvent
	if err := json.Unmarshal([]byte(last), &ev); err != nil {
		t.Fatalf("审计行必须是合法 JSON: %v\n%s", err, last)
	}
	if ev.End != ComponentTag || ev.Actor != "scan-node-1" || ev.Action != AuditActionTaskStart ||
		ev.Target != "task-abc123" || ev.Result != AuditResultOK || ev.Time == "" {
		t.Fatalf("审计事件字段不齐全/不符：%+v", ev)
	}
	if strings.ContainsAny(ev.Detail, "\r\n") {
		t.Fatalf("详情里的换行必须被压成空格，实际 %q", ev.Detail)
	}
}

// TestAuditFillsDefaults 缺省字段必须有兜底（否则审计记录无法归属到人）
func TestAuditFillsDefaults(t *testing.T) {
	ev := AuditEvent{}
	if ev.Actor != "" {
		t.Fatal("前置条件：空事件不应自带字段")
	}
	// 直接验证写入后的兜底（借用同一套逻辑）
	FlushAuditLog()
	date := time.Now().Format("2006-01-02")
	path := AuditLogPath(date)
	_, statErr := os.Stat(path)
	t.Cleanup(func() {
		FlushAuditLog()
		if statErr != nil {
			_ = os.Remove(path)
		}
	})

	Audit(ev)
	FlushAuditLog()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("审计文件应已创建: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	var got AuditEvent
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &got); err != nil {
		t.Fatalf("审计行必须是合法 JSON: %v", err)
	}
	if got.Actor == "" || got.Result == "" || got.Action == "" || got.End == "" || got.Time == "" {
		t.Fatalf("缺省字段必须有兜底值，实际 %+v", got)
	}
}
