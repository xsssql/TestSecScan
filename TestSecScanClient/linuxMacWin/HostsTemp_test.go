package linuxMacWin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readFileForTest 读文件全文（测试辅助；文件不存在直接失败）。
func readFileForTest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取测试 hosts 失败: %v", err)
	}
	return string(raw)
}

// TestWithTemporaryHostsOverlayAndRestore 核心语义：
//   - 任务条目（含一行多主机名/行内注释）写到头部注释块之后、所有原有数据行之前；
//   - 与任务域名冲突的原有数据行被临时移除（保证解析命中任务条目）；
//   - 无关条目、注释、空行原样保留；
//   - 会话结束后文件逐字节还原（含 CRLF、注释、别名、原顺序）。
func TestWithTemporaryHostsOverlayAndRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "# user header\r\n# second line\r\n\r\n" +
		"10.0.0.9 a.com www.a.com # user mapping\r\n" +
		"192.168.1.5 intranet.local\r\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	entries := "# task comment\n127.0.0.1 a.com\n10.10.10.188 b.com alias.b.com # inline\nbadline\n"

	var during string
	err := withTemporaryHostsAt(path, entries, func() {
		during = readFileForTest(t, path)
	})
	if err != nil {
		t.Fatalf("临时 Hosts 会话失败: %v", err)
	}

	if !strings.HasPrefix(during, "# user header\n# second line\n\n127.0.0.1\ta.com\n") {
		t.Errorf("任务条目应写在头部注释块之后、所有数据行之前, got:\n%s", during)
	}
	if !strings.Contains(during, "10.10.10.188\tb.com alias.b.com") {
		t.Errorf("一行多主机名应完整保留, got:\n%s", during)
	}
	if strings.Contains(during, "10.0.0.9 a.com") {
		t.Errorf("与任务域名冲突的旧行应被临时移除, got:\n%s", during)
	}
	if !strings.Contains(during, "192.168.1.5 intranet.local") {
		t.Errorf("无关条目应原样保留, got:\n%s", during)
	}
	if strings.Contains(during, "task comment") || strings.Contains(during, "inline") {
		t.Errorf("任务 Hosts 的注释不应写入系统 hosts, got:\n%s", during)
	}

	if after := readFileForTest(t, path); after != original {
		t.Errorf("会话结束后应逐字节还原用户 hosts\nwant: %q\ngot:  %q", original, after)
	}
}

// TestWithTemporaryHostsRestoresOnPanic 执行体 panic 也必须还原（defer 兜底），且锁不泄漏。
func TestWithTemporaryHostsRestoresOnPanic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "10.0.0.9 a.com\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Errorf("期望 panic 向上抛出")
			}
		}()
		_ = withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {
			panic("boom")
		})
	}()

	if after := readFileForTest(t, path); after != original {
		t.Errorf("panic 后应还原用户 hosts, want %q got %q", original, after)
	}

	// 锁未泄漏：还能再次进入临时会话
	if err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {}); err != nil {
		t.Errorf("panic 后再次执行临时会话失败: %v", err)
	}
	if after := readFileForTest(t, path); after != original {
		t.Errorf("第二次会话后应还原, got %q", after)
	}
}

// TestWithTemporaryHostsEmptyEntries 空/纯注释任务 Hosts = 不触碰文件，直接执行。
func TestWithTemporaryHostsEmptyEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "# only comments\n127.0.0.1 localhost\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	called := 0
	for _, entries := range []string{"", "   \n\t\n", "# only comment\n"} {
		if err := withTemporaryHostsAt(path, entries, func() { called++ }); err != nil {
			t.Fatalf("entries=%q 不应报错: %v", entries, err)
		}
	}
	if called != 3 {
		t.Errorf("无有效任务条目时应直接执行, called=%d", called)
	}
	if after := readFileForTest(t, path); after != original {
		t.Errorf("文件不应被改动, got %q", after)
	}
}

// TestWithTemporaryHostsCreatesAndRemoves 原 hosts 不存在：会话内创建，结束后删除（还原为"不存在"）。
func TestWithTemporaryHostsCreatesAndRemoves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")

	if err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {
		if got := readFileForTest(t, path); !strings.Contains(got, "127.0.0.1\ta.com") {
			t.Errorf("会话内应写入任务条目, got %q", got)
		}
	}); err != nil {
		t.Fatalf("临时会话失败: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("原文件不存在时应删除临时文件, stat err=%v", err)
	}
}

// TestWithTemporaryHostsKeepsConcurrentWrites 窗口内其它链路写入 hosts（如新任务启动
// SetHosts）：还原用户原文的同时，必须保留窗口内新增的条目，等价于"没有本次叠层时应有的结果"。
func TestWithTemporaryHostsKeepsConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "10.0.0.9\ta.com\n192.168.1.5\tintranet.local\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {
		// 模拟窗口内另一个任务启动：先加无关条目，再下发同名域名的冲突映射
		if err := setHostsAt(path, "10.9.9.9 c.com"); err != nil {
			t.Fatalf("窗口内写入 c.com 失败: %v", err)
		}
		if err := setHostsAt(path, "10.10.10.10 a.com"); err != nil {
			t.Fatalf("窗口内写入 a.com 冲突映射失败: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("临时 Hosts 会话失败: %v", err)
	}

	after := readFileForTest(t, path)
	if !strings.Contains(after, "10.9.9.9\tc.com") {
		t.Errorf("窗口内新增的无关条目必须保留, got:\n%s", after)
	}
	if !strings.Contains(after, "10.10.10.10\ta.com") {
		t.Errorf("窗口内的冲突写入应胜出（与无叠层时的合并结果一致）, got:\n%s", after)
	}
	if strings.Contains(after, "127.0.0.1\ta.com") || strings.Contains(after, "127.0.0.1 a.com") {
		t.Errorf("任务叠层条目必须被移除, got:\n%s", after)
	}
	if !strings.Contains(after, "192.168.1.5\tintranet.local") {
		t.Errorf("用户原有无关条目必须还原, got:\n%s", after)
	}
}

// TestWithTemporaryHostsKeepsIdenticalConcurrentWrite 边界：窗口内写入的条目与任务叠层
// 条目**完全相同**时，行级 diff 看不到任何变化——必须靠操作日志回放保留它。
func TestWithTemporaryHostsKeepsIdenticalConcurrentWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "10.0.0.9\ta.com\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {
		// 新任务启动写入与刷新任务完全相同的条目：文件内容不变，但这仍是一次真实写入
		if err := setHostsAt(path, "127.0.0.1 a.com"); err != nil {
			t.Fatalf("窗口内写入失败: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("临时 Hosts 会话失败: %v", err)
	}

	after := readFileForTest(t, path)
	if !strings.Contains(after, "127.0.0.1\ta.com") {
		t.Errorf("窗口内与叠层完全相同的写入也必须保留, got:\n%s", after)
	}
	if !strings.Contains(after, "10.0.0.9\ta.com") {
		t.Errorf("用户原有映射应保留（与无叠层时的合并结果一致）, got:\n%s", after)
	}
}

// TestWithTemporaryHostsKeepsConcurrentWholeWrite 窗口内整文覆盖（插件保存语义）：
// 回放后以整文内容为准，不被快照还原覆盖掉。
func TestWithTemporaryHostsKeepsConcurrentWholeWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := "# user header\n10.0.0.9\ta.com\n"
	if err := os.WriteFile(path, []byte(original), 0644); err != nil {
		t.Fatalf("准备 hosts 失败: %v", err)
	}

	whole := "10.1.1.1\tz.com\n# saved by plugin\n"
	err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() {
		if err := writeHostsContentAt(path, whole); err != nil {
			t.Fatalf("窗口内整文写入失败: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("临时 Hosts 会话失败: %v", err)
	}

	if after := readFileForTest(t, path); after != whole {
		t.Errorf("整文覆盖应胜出（等价于没有叠层时的结果）, want %q got %q", whole, after)
	}
}

// TestWithTemporaryHostsApplyFailureSkipsFn 叠层失败时不执行刷新（避免用错误域名发请求）。
func TestWithTemporaryHostsApplyFailureSkipsFn(t *testing.T) {
	// 目录不存在 → 读为"文件不存在"，写临时文件必然失败
	path := filepath.Join(t.TempDir(), "missing-dir", "hosts")

	called := false
	err := withTemporaryHostsAt(path, "127.0.0.1 a.com\n", func() { called = true })
	if err == nil {
		t.Fatalf("写入失败应返回 error")
	}
	if called {
		t.Errorf("叠层失败时不应执行刷新")
	}
	if _, ok := err.(*HostsRestoreError); ok {
		t.Errorf("叠层阶段失败不应是 HostsRestoreError: %v", err)
	}
}
