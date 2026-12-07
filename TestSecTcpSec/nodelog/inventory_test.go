package nodelog

// inventory_test.go —— 日志清单/读取/哈希/级别归并的护栏（2026-09-22 新增）
//
// 为什么要有：这套逻辑决定"哪些文件会被收走""删之前哈希比对对不对"，
// 出错的方式都是**静默**的（少收一天、误删一份日志、级别列恒显示同一个值）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseLogFileName 文件名契约：`<端>-<种类>-<日期>.log`，白名单外一律不认。
func TestParseLogFileName(t *testing.T) {
	cases := []struct {
		name            string
		end, kind, date string
		ok              bool
	}{
		{"ctl-system-2026-09-21.log", EndCtl, KindSystem, "2026-09-21", true},
		{"scan-system-2026-09-21.log", EndScan, KindSystem, "2026-09-21", true},
		{"aiagent-audit-2026-09-22.log", EndAiAgent, KindAudit, "2026-09-22", true},
		{"gui-system-2026-01-01.log", EndGui, KindSystem, "2026-01-01", true},
		// crash（2026-09-25）：错误崩溃日志与系统/审计并列为一类
		{"ctl-crash-2026-09-25.log", EndCtl, KindCrash, "2026-09-25", true},
		{"scan-crash-2026-09-25.log", EndScan, KindCrash, "2026-09-25", true},
		{"aiagent-crash-2026-09-25.log", EndAiAgent, KindCrash, "2026-09-25", true},
		{"gui-crash-2026-09-25.log", EndGui, KindCrash, "2026-09-25", true},
		// 非约定文件不得被当成日志收走
		{"task-t-abc123.log", "", "", "", false},
		{"restart-child.log", "", "", "", false},
		{"scan-2026-09-21.log", "", "", "", false},
		{"other-system-2026-09-21.log", "", "", "", false},
		{"scan-trace-2026-09-21.log", "", "", "", false},
		{"scan-system-2026-9-1.log", "", "", "", false}, // 日期必须补零
		// 控制器侧落地名带**节点标识**后缀（2026-10-13）：同一端多台机器文件名一样，
		// 用户要求"各节点在文件名上打标识"；解析结果的三段必须与不带后缀时完全一致。
		{"scan-system-2026-10-21.a1b2c3d4.log", EndScan, KindSystem, "2026-10-21", true},
		{"gui-audit-2026-10-21.GUIa6e7.log", EndGui, KindAudit, "2026-10-21", true},
		{"ctl-crash-2026-10-21.ctl.log", EndCtl, KindCrash, "2026-10-21", true},
		{"scan-system-2026-10-21.a1b2c3d4e5f6a7b8.log", EndScan, KindSystem, "2026-10-21", true}, // 标识最长 16 位
		{"scan-system-2026-10-21.a1b2c3d4e5f6a7b8c.log", "", "", "", false},                      // 超过 16 位不认
		{"scan-system-2026-10-21.a1b2-c3d4.log", "", "", "", false},                              // 标识不得含分隔符
	}
	for _, c := range cases {
		end, kind, date, ok := ParseLogFileName(c.name)
		if ok != c.ok || end != c.end || kind != c.kind || date != c.date {
			t.Errorf("ParseLogFileName(%q) = (%q,%q,%q,%v)，期望 (%q,%q,%q,%v)",
				c.name, end, kind, date, ok, c.end, c.kind, c.date, c.ok)
		}
	}
}

// TestListLocalLogFiles 清单只收约定文件，并按日期升序排列。
func TestListLocalLogFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("scan-system-2026-09-21.log", "[INFO ] a\n")
	write("scan-audit-2026-09-21.log", "{}\n")
	write("scan-system-2026-09-20.log", "[ERROR] b\n")
	write("task-t-1.log", "not a system log\n")      // 不该被收
	write("restart-child.log", "not a system log\n") // 不该被收
	// system/ 子目录（扫描节点真实布局）：必须被列出（2026-11-12 修复——此前遍历到了
	// 却用相对路径过正则，子目录文件在清单阶段就被丢弃 ⇒ 系统日志永远收集不到）
	if err := os.MkdirAll(filepath.Join(dir, "system"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join("system", "scan-system-2026-09-22.log"), "[WARN ] c\n")

	files := ListLocalLogFiles(dir)
	if len(files) != 4 {
		t.Fatalf("应识别 4 个约定文件（含 system/ 子目录），实际 %d：%+v", len(files), files)
	}
	if files[0].Date != "2026-09-20" || files[2].Date != "2026-09-21" || files[3].Date != "2026-09-22" {
		t.Fatalf("应按日期升序排列，实际 %+v", files)
	}
	// 子目录文件：Date/Kind 按裸名解析、Name 保留相对路径（读取/删除按它拼 dir）
	last := files[3]
	if last.Name != "system/scan-system-2026-09-22.log" || last.Kind != KindSystem || last.Date != "2026-09-22" {
		t.Fatalf("子目录文件应保留相对名并解析出契约字段: %+v", last)
	}
	for _, f := range files {
		if f.Size <= 0 {
			t.Errorf("大小应被填充：%+v", f)
		}
		if f.Sha256 != "" {
			t.Errorf("清单阶段不应计算哈希（要轻）：%+v", f)
		}
	}
}

// TestFilterFiles 读取请求的过滤语义：空清单=全部。
func TestFilterFiles(t *testing.T) {
	files := []FileInfo{
		{Date: "2026-09-20", Kind: KindSystem},
		{Date: "2026-09-21", Kind: KindSystem},
		{Date: "2026-09-21", Kind: KindAudit},
	}
	if got := FilterFiles(files, nil, nil); len(got) != 3 {
		t.Fatalf("空过滤应返回全部，实际 %d", len(got))
	}
	if got := FilterFiles(files, []string{"2026-09-21"}, nil); len(got) != 2 {
		t.Fatalf("按日期过滤应返回 2 个，实际 %d", len(got))
	}
	if got := FilterFiles(files, nil, []string{KindAudit}); len(got) != 1 {
		t.Fatalf("按种类过滤应返回 1 个，实际 %d", len(got))
	}
	if got := FilterFiles(files, []string{"2026-09-21"}, []string{KindSystem}); len(got) != 1 {
		t.Fatalf("日期+种类应返回 1 个，实际 %d", len(got))
	}
	if got := FilterFiles(files, []string{"2026-01-01"}, nil); len(got) != 0 {
		t.Fatalf("不存在的日期应返回空，实际 %d", len(got))
	}
}

// TestSnapshotAndHash 快照读取与哈希：哈希必须随内容变化（删除前校验的依据）。
func TestSnapshotAndHash(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "scan-system-2026-09-21.log")
	if err := os.WriteFile(p, []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h1, err := HashFile(p)
	if err != nil {
		t.Fatalf("哈希失败: %v", err)
	}
	if len(h1) != 64 {
		t.Fatalf("SHA-256 应为 64 位 hex，实际 %q", h1)
	}
	if b, _ := Snapshot(p); string(b) != "line1\n" {
		t.Fatalf("快照内容不符: %q", b)
	}
	// 追加内容后哈希必须变化 —— 这正是"当天日志不能被据以删除"的原因
	if err := os.WriteFile(p, []byte("line1\nline2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h2, _ := HashFile(p)
	if h1 == h2 {
		t.Fatal("内容变化后哈希必须变化（否则会误删已改写的日志）")
	}
	if HashBytes([]byte("line1\nline2\n")) != h2 {
		t.Fatal("HashBytes 与 HashFile 口径必须一致")
	}
}

// TestDetectLevel 级别归并：GUI 的"级别"列必须来自真实内容，而不是恒定值。
func TestDetectLevel(t *testing.T) {
	cases := []struct {
		body string
		want string
	}{
		{"", LevelEmpty},
		{"[2026-09-21 10:00:00.000] [INFO ] [ctl] x\n", LevelInfo},
		{"[INFO ] a\n[WARN ] b\n", LevelWarn},
		{"[WARN ] a\n[ERROR] b\n[INFO ] c\n", LevelError},
		{"[DEBUG] only debug\n", LevelDebug},
		{"no level tag at all\n", levelUnknown},
	}
	for _, c := range cases {
		if got := DetectLevel([]byte(c.body)); got != c.want {
			t.Errorf("DetectLevel(%q) = %q，期望 %q", c.body, got, c.want)
		}
	}
	// 归并取更严重者
	if got := MergeLevel(LevelInfo, LevelError); got != LevelError {
		t.Errorf("归并应取更严重者，实际 %q", got)
	}
	if got := MergeLevel(LevelError, LevelInfo); got != LevelError {
		t.Errorf("归并应取更严重者（顺序无关），实际 %q", got)
	}
	if got := MergeLevel("", LevelWarn); got != LevelWarn {
		t.Errorf("空值不应覆盖已有级别，实际 %q", got)
	}
}

// TestStorageLayout 存储布局契约（2026-09-22 改版：系统日志与任务日志分层）。
//
//	log/NodeLog/system/<日期>/...   系统日志（按天，可主动收集）
//	log/NodeLog/Task/<日期>/<TaskIde>/...  任务日志（完成即上报，只增不改）
//	log/NodeLog/temp/               当天日志下载的临时目录
func TestStorageLayout(t *testing.T) {
	root := filepath.Join("log", "NodeLog")
	if got := SystemDayDir(root, "2026-09-21"); !strings.HasSuffix(got, filepath.Join("NodeLog", "system", "2026-09-21")) {
		t.Errorf("系统日志按天目录不符：%s", got)
	}
	if got := TempDir(root); !strings.HasSuffix(got, filepath.Join("NodeLog", "temp")) {
		t.Errorf("临时目录不符：%s", got)
	}
	if got := TaskDayDir(root, "2026-09-21"); !strings.HasSuffix(got, filepath.Join("NodeLog", "Task", "2026-09-21")) {
		t.Errorf("任务日志按天目录不符：%s", got)
	}
	// TaskDir 接收的是 **NodeLog 根**（它自己补 Task 层）：传 Task 根会拼出 Task/Task
	if got := TaskDir(root, "2026-09-21", "task-abc"); !strings.HasSuffix(got, filepath.Join("NodeLog", "Task", "2026-09-21", "task-abc")) {
		t.Errorf("任务目录不符（注意不要重复 Task 层）：%s", got)
	}
	// 同一天同一任务多次扫描靠 runKey 区分；任务号做路径安全化（防穿越）
	if k1, k2 := TaskRunKey("scan", "2026-09-22 10:00:00"), TaskRunKey("scan", "2026-09-22 15:30:00"); k1 == k2 {
		t.Error("不同开始时间必须产生不同 runKey（否则同一天多次扫描会互相覆盖）")
	}
	// 任务号来自控制器下发，仍按不可信处理：结果必须是**单个安全路径段**
	// （不含分隔符、不等于 `.`/`..`），这样无论里面出现多少个 `..` 都无法穿越。
	if got := TaskDir(root, "2026-09-21", "../../etc"); filepath.Base(got) != filepath.Base(got) ||
		filepath.Base(got) == ".." || filepath.Base(got) == "." ||
		strings.ContainsAny(filepath.Base(got), `/\`) {
		t.Errorf("任务号必须被安全化成单个安全路径段，实际 %s", got)
	}
}

// TestStoredLogName 落地名带节点标识：可从任意形态（原名/已带标识）安全地算出，且幂等。
func TestStoredLogName(t *testing.T) {
	const uuid = "3f2a1b8c-4d5e-4f60-a1b2-scan00001"
	cases := []struct{ in, want string }{
		{"scan-system-2026-10-12.log", "scan-system-2026-10-12.3f2a1b8c.log"},
		{"scan-audit-2026-10-12.log", "scan-audit-2026-10-12.3f2a1b8c.log"},
		// 幂等：已经带标识的名字再算一次不得叠加成 `...3f2a1b8c.3f2a1b8c.log`
		{"scan-system-2026-10-12.3f2a1b8c.log", "scan-system-2026-10-12.3f2a1b8c.log"},
		// 非约定名原样返回（不归我们管）
		{"task-t1.log", "task-t1.log"},
	}
	for _, c := range cases {
		if got := StoredLogName(c.in, uuid); got != c.want {
			t.Errorf("StoredLogName(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
	// 标识：只取字母数字、最多 8 位
	for uuidIn, want := range map[string]string{
		"GUI-a6e7a5aa":                            "GUIa6e7a",
		"3f2a1b8c-4d5e-4f60-a1b2-scan00001":       "3f2a1b8c",
		"scan":                                    "scan",
		"":                                        "",
	} {
		if got := NodeMark(uuidIn); got != want {
			t.Errorf("NodeMark(%q) = %q，期望 %q", uuidIn, got, want)
		}
	}
	// UUID 为空时不得破坏文件名
	if got := StoredLogName("scan-system-2026-10-12.log", ""); got != "scan-system-2026-10-12.log" {
		t.Errorf("空 UUID 应原样返回，实际 %q", got)
	}
}

// TestParseLogRelPath 相对名解析（2026-11-12，用户报障：节点 log/system/ 的系统日志
// 永远收集不到——清单 Name 带 `system/` 前缀，控制器/删除两侧此前都只认裸名）。
// 契约：裸名与一层子目录前缀都合法；`..` 穿越 / 绝对路径 / 多层子目录一律拒绝。
func TestParseLogRelPath(t *testing.T) {
	cases := []struct {
		name            string
		base            string
		end, kind, date string
		ok              bool
	}{
		{"scan-system-2026-11-11.log", "scan-system-2026-11-11.log", EndScan, KindSystem, "2026-11-11", true},
		{"system/scan-system-2026-11-11.log", "scan-system-2026-11-11.log", EndScan, KindSystem, "2026-11-11", true},
		{"scan-crash-2026-11-11.log", "scan-crash-2026-11-11.log", EndScan, KindCrash, "2026-11-11", true},
		{"../escape-scan-system-2026-11-11.log", "", "", "", "", false},
		{"C:\\log\\scan-system-2026-11-11.log", "", "", "", "", false},
		{"a/b/scan-system-2026-11-11.log", "", "", "", "", false},       // 子目录深度 > 1
		{"system/task-t-abc.log", "", "", "", "", false},                // 非契约文件名
		{"", "", "", "", "", false},
	}
	for _, c := range cases {
		base, end, kind, date, ok := ParseLogRelPath(c.name)
		if ok != c.ok || base != c.base || end != c.end || kind != c.kind || date != c.date {
			t.Errorf("ParseLogRelPath(%q) = (%q,%q,%q,%q,%v)，期望 (%q,%q,%q,%q,%v)",
				c.name, base, end, kind, date, ok, c.base, c.end, c.kind, c.date, c.ok)
		}
	}
}
