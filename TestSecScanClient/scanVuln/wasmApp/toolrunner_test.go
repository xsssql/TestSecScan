package wasmApp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupToolPlugin 构造一个带 tools/<name> 的测试插件目录，返回插件目录
func setupToolPlugin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	toolDir := filepath.Join(dir, "tools", "sqli_tool")
	if err := os.MkdirAll(filepath.Join(toolDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// 用当前测试进程的可执行文件充当「外部工具」？不行——这里只做路径/黑名单/授权逻辑测试，
	// 真正的执行测试放到 wasmapp_test.go（调用 go test 自身不行），这里验证校验层。
	_ = os.WriteFile(filepath.Join(toolDir, "bin", "sqli_tool"), []byte("#!/bin/sh\necho hi\n"), 0o755)
	return dir
}

func TestToolPathValidation(t *testing.T) {
	pluginDir := setupToolPlugin(t)
	// 合法工具名
	if _, err := toolExecutable(pluginDir, "sqli_tool"); err != nil {
		t.Errorf("合法工具应能找到: %v", err)
	}
	// 路径穿越
	if _, err := toolExecutable(pluginDir, "../evil"); err == nil {
		t.Error("路径穿越工具名应被拒绝")
	}
	if _, err := toolExecutable(pluginDir, "a/b"); err == nil {
		t.Error("含路径分隔符的工具名应被拒绝")
	}
	// 绝对路径
	if _, err := toolExecutable(pluginDir, "/bin/sh"); err == nil {
		t.Error("绝对路径工具名应被拒绝")
	}
	// 不存在
	if _, err := toolExecutable(pluginDir, "not_exist"); err == nil {
		t.Error("不存在的工具应报错")
	}
}

func TestTerminalBlacklist(t *testing.T) {
	terminals := []string{"cmd", "cmd.exe", "powershell", "pwsh", "sh", "bash", "zsh", "dash", "csh", "fish", "conhost"}
	for _, name := range terminals {
		if !isTerminalTool(name) {
			t.Errorf("终端 %s 应被黑名单拦截", name)
		}
	}
	if isTerminalTool("sqlmap") || isTerminalTool("xray") || isTerminalTool("nuclei") {
		t.Error("正常工具不应被误拦截")
	}
}

func TestExecPathPrefix(t *testing.T) {
	env := &ToolEnv{PythonPath: "C:\\py\\3.12", JavaPath: "C:\\java\\jdk17\\bin"}
	// python 工具 → PATH 前缀 python 路径
	path := buildExecPath("python", env, "C:\\orig")
	if !strings.HasPrefix(path, "C:\\py\\3.12"+string(os.PathListSeparator)) {
		t.Errorf("python 工具应前置 python 路径, got %s", path)
	}
	// jar / java → 前置 java 路径
	path = buildExecPath("java", env, "C:\\orig")
	if !strings.HasPrefix(path, "C:\\java\\jdk17\\bin"+string(os.PathListSeparator)) {
		t.Errorf("java 工具应前置 java 路径, got %s", path)
	}
	// 普通工具 → 原 PATH
	path = buildExecPath("sqlmap", env, "C:\\orig")
	if path != "C:\\orig" {
		t.Errorf("普通工具不应修改 PATH, got %s", path)
	}
}

func TestExecResultSizeCap(t *testing.T) {
	// 输出上限：构造 5MB 输出应被截断到 4MB
	big := strings.Repeat("x", 5*1024*1024)
	res := capExecOutput(big, big, execOutputLimit)
	if len(res.Stdout) > int(execOutputLimit) || len(res.Stderr) > int(execOutputLimit) {
		t.Errorf("输出应被截断到 %d, stdout=%d stderr=%d", execOutputLimit, len(res.Stdout), len(res.Stderr))
	}
}

var _ = time.Second
