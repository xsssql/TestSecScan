package aiAgent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadFileForVerifyPrefixBridge 历史前缀兼容（2026-09-14）：
// 统一平铺解压前入库的 ca_finding.File 可能带 `127.0.0.1/` 前缀，验证时也要能读到代码上下文。
func TestReadFileForVerifyPrefixBridge(t *testing.T) {
	dir := t.TempDir()
	content := "<?php\nshell_exec($_GET['host']);\n"
	if err := os.WriteFile(filepath.Join(dir, "ping.php"), []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}

	// 精确路径
	if got := readFileForVerify([]string{dir}, "ping.php", 2); !strings.Contains(got, "shell_exec") {
		t.Errorf("精确路径应读到内容，实际 %q", got)
	}
	// 带主机前缀（历史数据）→ 逐级剥离前导目录段后命中
	if got := readFileForVerify([]string{dir}, "127.0.0.1/ping.php", 2); !strings.Contains(got, "shell_exec") {
		t.Errorf("带前缀路径应被桥接读到内容，实际 %q", got)
	}
	// 多层前缀
	if got := readFileForVerify([]string{dir}, "a/b/ping.php", 2); !strings.Contains(got, "shell_exec") {
		t.Errorf("多层前缀应被桥接读到内容，实际 %q", got)
	}
	// 穿越与空路径拒绝
	for _, bad := range []string{"", "../secret.txt", "..\\..\\win.ini", "/etc/passwd"} {
		if got := readFileForVerify([]string{dir}, bad, 1); got != "" {
			t.Errorf("非法路径 %q 应返回空，实际 %q", bad, got)
		}
	}
	// 不存在的文件
	if got := readFileForVerify([]string{dir}, "nope.php", 1); got != "" {
		t.Errorf("不存在文件应返回空，实际 %q", got)
	}
}
