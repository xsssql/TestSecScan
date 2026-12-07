package wasmApp

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ============================================================
// 外部工具执行器（app_exec_tool 后端）
//
// 安全边界：
//   - 工具必须位于插件目录 scan-poc/plugin/<uuid>/tools/<name>/ 下；
//   - 禁止调用 cmd / powershell / sh / bash 等终端；
//   - 禁止插件设置环境变量 / PATH；宿主按工具 runtime（python/java）自动前置
//     GUI 配置的环境绝对路径到 PATH（插件无法在最前面注入自己的路径）；
//   - 直接 exec 启动（不经 shell），参数不会被解释为命令；
//   - 独立超时 + stdout/stderr 输出上限。
// ============================================================

const (
	execOutputLimit    = 4 * 1024 * 1024 // stdout/stderr 单通道上限 4MB
	defaultToolTimeout = 60 * time.Second
)

// ToolEnv GUI 环境设置（java/python 默认路径，控制器下发）
type ToolEnv struct {
	PythonPath string `json:"pythonPath"` // 包含 python 可执行文件的目录，如 C:\py\3.12
	JavaPath   string `json:"javaPath"`   // 包含 java 可执行文件的目录，如 C:\java\jdk17\bin
}

// ExecResult app_exec_tool 返回
type ExecResult struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	Error    string `json:"error"`
}

// toolNamePattern 工具名白名单（仅字母数字 _-.，不允许路径分隔符）
var toolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_\-\.]+$`)

// terminalTools 禁止调用的终端/解释器黑名单
var terminalTools = map[string]bool{
	"cmd": true, "cmd.exe": true,
	"powershell": true, "powershell.exe": true, "pwsh": true, "pwsh.exe": true,
	"sh": true, "bash": true, "zsh": true, "dash": true, "csh": true, "fish": true,
	"conhost": true, "conhost.exe": true, "wscript": true, "wscript.exe": true,
	"cscript": true, "cscript.exe": true,
}

// isTerminalTool 判断工具名是否命中终端黑名单
func isTerminalTool(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if terminalTools[name] {
		return true
	}
	// 去掉扩展名再查一次（cmd.exe → cmd）
	if ext := filepath.Ext(name); ext != "" {
		return terminalTools[strings.TrimSuffix(name, ext)]
	}
	return false
}

// toolExecutable 在插件目录 tools/<name>/ 下定位工具产物（脚本/jar/可执行文件）
func toolExecutable(pluginDir, tool string) (string, error) {
	if !toolNamePattern.MatchString(tool) {
		return "", fmt.Errorf("非法工具名: %s", tool)
	}
	if strings.HasPrefix(tool, ".") || strings.HasPrefix(tool, "-") {
		return "", fmt.Errorf("非法工具名: %s", tool)
	}
	if isTerminalTool(tool) {
		return "", fmt.Errorf("禁止调用终端工具: %s", tool)
	}
	base := filepath.Join(pluginDir, "tools", tool)
	candidates := []string{
		filepath.Join(base, "bin", tool),
		filepath.Join(base, tool),
		filepath.Join(base, "bin", tool+".exe"),
		filepath.Join(base, tool+".exe"),
	}
	// bin 下仅有一个文件时兜底采用
	if entries, err := os.ReadDir(filepath.Join(base, "bin")); err == nil {
		var files []string
		for _, e := range entries {
			if !e.IsDir() {
				files = append(files, e.Name())
			}
		}
		if len(files) == 1 {
			candidates = append(candidates, filepath.Join(base, "bin", files[0]))
		}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("工具不存在或不可执行: %s", tool)
}

// buildExecPath 按工具 runtime 构造执行环境 PATH：
//   - runtime=python → 前置 GUI 的 python 环境路径
//   - runtime=java   → 前置 GUI 的 java 环境路径
//   - 其他 → 原样使用系统 PATH（插件无法注入自己的路径）
func buildExecPath(runtime string, env *ToolEnv, sysPath string) string {
	switch runtime {
	case "python":
		if env != nil && strings.TrimSpace(env.PythonPath) != "" {
			return strings.TrimSpace(env.PythonPath) + string(os.PathListSeparator) + sysPath
		}
	case "java":
		if env != nil && strings.TrimSpace(env.JavaPath) != "" {
			return strings.TrimSpace(env.JavaPath) + string(os.PathListSeparator) + sysPath
		}
	}
	return sysPath
}

// execTool 执行插件目录内工具（runtime: python/java/""），返回结构化结果
func execTool(pluginDir, tool, runtime string, args []string, env *ToolEnv, timeout time.Duration) ExecResult {
	artifact, err := toolExecutable(pluginDir, tool)
	if err != nil {
		return ExecResult{Error: err.Error()}
	}
	if timeout <= 0 {
		timeout = defaultToolTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	sysPath := os.Getenv("PATH")
	var cmd *exec.Cmd
	switch runtime {
	case "python":
		cmd = exec.CommandContext(ctx, "python", artifact)
		cmd.Env = append(os.Environ(), "PATH="+buildExecPath("python", env, sysPath))
	case "java":
		cmd = exec.CommandContext(ctx, "java", "-jar", artifact)
		cmd.Env = append(os.Environ(), "PATH="+buildExecPath("java", env, sysPath))
	default:
		cmd = exec.CommandContext(ctx, artifact)
		cmd.Env = os.Environ()
	}
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = pluginDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	out := capExecOutput(stdout.String(), stderr.String(), execOutputLimit)
	if ctx.Err() != nil {
		out.Error = fmt.Sprintf("外部工具执行超时（%s）", timeout)
		return out
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			out.ExitCode = ee.ExitCode()
		} else {
			out.Error = err.Error()
		}
	}
	return out
}

// capExecOutput 截断 stdout/stderr 到上限
func capExecOutput(stdout, stderr string, limit int64) ExecResult {
	if int64(len(stdout)) > limit {
		stdout = stdout[:limit]
	}
	if int64(len(stderr)) > limit {
		stderr = stderr[:limit]
	}
	return ExecResult{Stdout: stdout, Stderr: stderr}
}
