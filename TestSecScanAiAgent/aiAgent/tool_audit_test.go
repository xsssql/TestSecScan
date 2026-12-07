package aiAgent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// makeAuditFixture 创建一个临时审计包根目录，写入若干测试文件，返回 (root, cleanup)
func makeAuditFixture(t *testing.T) (string, func()) {
	t.Helper()
	root, err := os.MkdirTemp("", "audit-test-")
	if err != nil {
		t.Fatalf("创建临时目录失败: %v", err)
	}
	files := map[string]string{
		"README.md": "# Test\nThis is a test audit package.\n",
		"src/main/java/Controller.java": "package com.example;\npublic class Controller {\n" +
			"  public void login() { /* check auth */ }\n" +
			"  public String query(String sql) { return db.exec(sql); }\n" +
			"}\n",
		"src/main/java/User.java":            "package com.example;\npublic class User {}\n",
		"src/main/resources/application.yml": "server:\n  port: 8080\n",
		"docs/security.md":                   "# Security Notes\nTODO: review login flow\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(full), 0755)
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("写入测试文件失败 %s: %v", rel, err)
		}
	}
	return root, func() { _ = os.RemoveAll(root) }
}

func TestAuditRootsEmpty(t *testing.T) {
	s := &Session{}
	if roots := s.auditRoots(); len(roots) != 0 {
		t.Fatalf("空任务应返回空 roots，实际: %v", roots)
	}
}

func TestExecuteListAuditFilesNoPackage(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{}}
	res := executeListAuditFiles(context.Background(), map[string]any{}, s)
	if res.Success {
		t.Fatalf("无审计包应返回 failure，实际: %+v", res)
	}
	if !strings.Contains(res.Output, "未关联") {
		t.Fatalf("错误信息应提示未关联审计包: %s", res.Output)
	}
}

func TestExecuteListAuditFilesSuccess(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeListAuditFiles(context.Background(), map[string]any{}, s)
	if !res.Success {
		t.Fatalf("列出文件失败: %s", res.Output)
	}
	want := []string{"README.md", "src/main/java/Controller.java"}
	for _, w := range want {
		if !strings.Contains(res.Output, w) {
			t.Fatalf("输出缺少 %s: %s", w, res.Output)
		}
	}
}

func TestExecuteListAuditFilesSubdir(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeListAuditFiles(context.Background(), map[string]any{"subdir": "src/main/java"}, s)
	if !res.Success {
		t.Fatalf("列出子目录失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "Controller.java") {
		t.Fatalf("输出缺少 Controller.java: %s", res.Output)
	}
	if strings.Contains(res.Output, "README.md") {
		t.Fatalf("subdir 限定应排除 README.md: %s", res.Output)
	}
}

func TestExecuteListAuditFilesSubdirTraversalRejected(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	for _, evil := range []string{"..", "../", "../etc", "src/../../etc"} {
		res := executeListAuditFiles(context.Background(), map[string]any{"subdir": evil}, s)
		// 实现选择：当子目录非法时返回 success=true 但在输出里嵌入错误，
		// 因为本函数职责是"列出文件"（错误也是文件元信息的一种），让模型看到原因。
		// 校验：输出必须包含 "拒绝" 关键词
		if !strings.Contains(res.Output, "拒绝") {
			t.Fatalf("subdir %q 应被拒绝（输出缺少'拒绝'），实际: %s", evil, res.Output)
		}
	}
}

func TestExecuteReadAuditFileBasic(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeReadAuditFile(context.Background(), map[string]any{
		"path": "src/main/java/Controller.java",
	}, s)
	if !res.Success {
		t.Fatalf("读取文件失败: %s", res.Output)
	}
	for _, want := range []string{"package com.example", "public class Controller", "public void login()"} {
		if !strings.Contains(res.Output, want) {
			t.Fatalf("输出缺少 %q: %s", want, res.Output)
		}
	}
	if !strings.Contains(res.Output, "1\t") {
		t.Fatalf("输出应包含行号: %s", res.Output)
	}
}

func TestExecuteReadAuditFileStartLine(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeReadAuditFile(context.Background(), map[string]any{
		"path":      "src/main/java/Controller.java",
		"startLine": 3,
		"lineCount": 2,
	}, s)
	if !res.Success {
		t.Fatalf("读取文件失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "3\t") {
		t.Fatalf("输出应从第 3 行开始: %s", res.Output)
	}
	if strings.Contains(res.Output, "1\tpackage") {
		t.Fatalf("输出不应包含第 1 行: %s", res.Output)
	}
}

func TestExecuteReadAuditFileLineCountClamped(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	// 测试 1: 极大 lineCount 应被截到 auditMaxLineCount（500），不报错
	res := executeReadAuditFile(context.Background(), map[string]any{
		"path":      "src/main/java/Controller.java",
		"startLine": 1,
		"lineCount": 99999,
	}, s)
	if !res.Success {
		t.Fatalf("读取文件失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "行数 500") {
		t.Fatalf("lineCount 应被截到 500，实际输出: %s", res.Output)
	}

	// 测试 2: 小于文件行数的 lineCount 应触发截断提示
	res2 := executeReadAuditFile(context.Background(), map[string]any{
		"path":      "src/main/java/Controller.java",
		"startLine": 1,
		"lineCount": 2,
	}, s)
	if !res2.Success {
		t.Fatalf("读取文件失败: %s", res2.Output)
	}
	if !strings.Contains(res2.Output, "行数上限") {
		t.Fatalf("lineCount=2 应触发截断提示，实际: %s", res2.Output)
	}
}

func TestExecuteReadAuditFileNotFound(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeReadAuditFile(context.Background(), map[string]any{
		"path": "nonexistent.java",
	}, s)
	if res.Success {
		t.Fatalf("读取不存在的文件应失败，实际: %+v", res)
	}
}

func TestExecuteReadAuditFileRejectsPathTraversal(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	// 临时根目录之外的真实文件，访问应被拒绝
	outside := filepath.Join(os.TempDir(), "outside-secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0644); err != nil {
		t.Fatalf("写入外部文件失败: %v", err)
	}
	defer os.Remove(outside)

	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	// 通过 ../ 试图访问外部文件
	rel, _ := filepath.Rel(root, outside)
	res := executeReadAuditFile(context.Background(), map[string]any{
		"path": rel,
	}, s)
	if res.Success {
		t.Fatalf("路径穿越应被拒绝，实际成功: %s", res.Output)
	}
}

func TestExecuteReadAuditFileRejectsAbsolutePath(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	// Unix 风格的绝对路径（Linux/macOS 实际访问 /etc/passwd）；
	// Windows 上 /etc/passwd 是相对路径，会被归类到 root/etc/passwd 然后因不存在被拒绝。
	// 两种平台都应被拒绝（Success=false），错误信息应含"路径不在审计包内"或"绝对路径"。
	res := executeReadAuditFile(context.Background(), map[string]any{
		"path": "/etc/passwd",
	}, s)
	if res.Success {
		t.Fatalf("绝对路径应被拒绝，实际成功: %s", res.Output)
	}
	if !strings.Contains(res.Output, "路径不在审计包内") && !strings.Contains(res.Output, "绝对路径") {
		t.Fatalf("错误信息应提示路径被拒绝: %s", res.Output)
	}
}

func TestExecuteReadAuditFileRejectsDotDot(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	for _, evil := range []string{"..", "../README.md", "src/../../etc"} {
		res := executeReadAuditFile(context.Background(), map[string]any{
			"path": evil,
		}, s)
		if res.Success {
			t.Fatalf("path %q 应被拒绝，实际成功: %s", evil, res.Output)
		}
	}
}

func TestExecuteReadAuditFileRejectsEmptyPath(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeReadAuditFile(context.Background(), map[string]any{"path": ""}, s)
	if res.Success {
		t.Fatalf("空 path 应被拒绝")
	}
}

func TestExecuteSearchAuditCodeBasic(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern": "login",
	}, s)
	if !res.Success {
		t.Fatalf("搜索失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "Controller.java") {
		t.Fatalf("搜索应命中 Controller.java: %s", res.Output)
	}
	if !strings.Contains(res.Output, "security.md") {
		t.Fatalf("搜索应命中 security.md: %s", res.Output)
	}
}

func TestExecuteSearchAuditCodeWithExtensions(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern":    "login",
		"extensions": ".java",
	}, s)
	if !res.Success {
		t.Fatalf("搜索失败: %s", res.Output)
	}
	if !strings.Contains(res.Output, "Controller.java") {
		t.Fatalf("搜索应命中 Controller.java: %s", res.Output)
	}
	if strings.Contains(res.Output, "security.md") {
		t.Fatalf("限定 .java 应排除 security.md: %s", res.Output)
	}
}

func TestExecuteSearchAuditCodeNoMatch(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern": "totally_non_existent_pattern_xyz_12345",
	}, s)
	if !res.Success {
		t.Fatalf("无匹配应返回 success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "无匹配") {
		t.Fatalf("无匹配应提示: %s", res.Output)
	}
}

func TestExecuteSearchAuditCodeInvalidPattern(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	// 2026-09-01 起默认为分词关键字模式（非法正则不再是错误），
	// is_regex=true 时才走正则编译，非法正则被拒绝
	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern":  "[invalid",
		"is_regex": true,
	}, s)
	if res.Success {
		t.Fatalf("无效正则应被拒绝: %s", res.Output)
	}
	if !strings.Contains(res.Output, "正则无效") {
		t.Fatalf("错误信息应提示正则无效: %s", res.Output)
	}
}

// TestExecuteSearchAuditCodeTokenized 分词关键字搜索（默认模式，AND 语义）
func TestExecuteSearchAuditCodeTokenized(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	s := &Session{Task: conf.AiPentestTask{AuditPackageDirs: []string{root}}}

	// 单分词命中（fixture 中存在 "public void login()" 行）
	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern": "void login",
	}, s)
	if !res.Success || !strings.Contains(res.Output, "命中") {
		t.Fatalf("分词搜索应命中: %s", res.Output)
	}
	// 多分词（含逗号分隔）AND 语义：不应命中只含其中一词的行
	res2 := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern": "login, totally_missing_token_xyz",
	}, s)
	if !res2.Success || !strings.Contains(res2.Output, "无匹配") {
		t.Fatalf("AND 分词不应命中单次出现: %s", res2.Output)
	}
}

func TestExecuteSearchAuditCodeNoPackage(t *testing.T) {
	s := &Session{Task: conf.AiPentestTask{}}
	res := executeSearchAuditCode(context.Background(), map[string]any{
		"pattern": "anything",
	}, s)
	if res.Success {
		t.Fatalf("无审计包应返回 failure")
	}
}

func TestResolveAuditPathRejectsTraversal(t *testing.T) {
	root, cleanup := makeAuditFixture(t)
	defer cleanup()
	roots := []string{root}
	// 跨平台都拒绝的相对路径
	for _, evil := range []string{"../etc/passwd", "..", "../../etc"} {
		_, _, err := resolveAuditPath(evil, roots)
		if err == nil {
			t.Fatalf("resolveAuditPath(%q) 应报错", evil)
		}
	}
	// Unix 风格绝对路径（macOS/Linux 视为绝对，Windows 视为相对+不存在）
	_, _, err := resolveAuditPath("/etc/passwd", roots)
	if err == nil {
		t.Fatalf("resolveAuditPath(\"/etc/passwd\") 应报错")
	}
}
