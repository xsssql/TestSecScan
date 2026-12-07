package wasmApp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSanitizePathSeg 任务 Ide 充当目录名/进程键的净化
func TestSanitizePathSeg(t *testing.T) {
	cases := map[string]string{
		"task-123":   "task-123",
		`a\b:c*d?e`:  "a_b_c_d_e",
		"..":         "task",
		"":           "task",
		"  task 01 ": "task_01",
	}
	for in, want := range cases {
		if got := sanitizePathSeg(in); got != want {
			t.Errorf("sanitizePathSeg(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestMatchProcKey app_stop_tool/app_tool_status 的键匹配语义：
// 空=全部；精确键；tool 名匹配其全部 #n 实例
func TestMatchProcKey(t *testing.T) {
	cases := []struct {
		key, arg string
		want     bool
	}{
		{"nuclei#1", "", true},
		{"nuclei#2", "nuclei#2", true},
		{"nuclei#1", "nuclei", true},   // tool 名 → 全部实例
		{"nuclei#12", "nuclei#1", false}, // 前缀撞号不算
		{"sqlmap", "sqlmap", true},     // 无 Key 的旧用法（键=tool 名）
		{"nuclei#1", "xray", false},
		{"nuclei/a", "nuclei", true}, // 兼容 / 分隔键
	}
	for _, c := range cases {
		if got := matchProcKey(c.key, c.arg); got != c.want {
			t.Errorf("matchProcKey(%q,%q) = %v, want %v", c.key, c.arg, got, c.want)
		}
	}
}

// TestWithinPluginSandbox spawn 的 Dir 参数必须落在插件目录内
func TestWithinPluginSandbox(t *testing.T) {
	root := t.TempDir()
	if !withinPluginSandbox(root, filepath.Join(root, "data", "ext-results", "t1")) {
		t.Error("插件目录内子目录应放行")
	}
	if withinPluginSandbox(root, filepath.Join(root, "..", "escape")) {
		t.Error("越出插件目录应拒绝")
	}
	if withinPluginSandbox(root, "") {
		t.Error("空路径应拒绝")
	}
}

// TestListPluginDir app_list_dir 后端：条目/排序/越界拒绝
func TestListPluginDir(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "data", "ext-results", "t1")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.txt"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "a.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := listPluginDir(root, "data/ext-results/t1")
	if err != nil {
		t.Fatalf("listPluginDir: %v", err)
	}
	if len(entries) != 2 || entries[0].Name != "a.md" || entries[1].Name != "b.txt" {
		t.Fatalf("条目/排序异常: %+v", entries)
	}
	if entries[1].Size != 5 || entries[1].IsDir {
		t.Fatalf("b.txt 元数据异常: %+v", entries[1])
	}
	if _, err := listPluginDir(root, "../../escape"); err == nil {
		t.Error("路径穿越应被拒绝")
	}
	if _, err := listPluginDir(root, "data/ext-results"); err != nil {
		t.Errorf("目录应可列出: %v", err)
	}
}

// TestResolveRuntimePath 外部工具环境命中与回退
func TestResolveRuntimePath(t *testing.T) {
	dir := t.TempDir()
	py := filepath.Join(dir, "python.exe")
	if err := os.WriteFile(py, []byte("mz"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &ToolEnv{PythonPath: dir}
	if got := resolveRuntimePath(env, "python", []string{"python.exe", "python3.exe"}); got != py {
		t.Errorf("应命中环境目录下的 python.exe，得到 %q", got)
	}
	if got := resolveRuntimePath(env, "java", []string{"java.exe"}); got != "java" {
		t.Errorf("java 环境未配置应回退裸名，得到 %q", got)
	}
	if got := resolveRuntimePath(nil, "python", []string{"python.exe"}); got != "python" {
		t.Errorf("无环境应回退裸名，得到 %q", got)
	}
}

// TestReplayViaProxyValidate app_http_replay 的请求校验（不发真实网络请求）
func TestReplayViaProxyValidate(t *testing.T) {
	if r := replayViaProxy(replayRequest{URL: "example.com/a"}); !strings.Contains(r.Error, "http/https") {
		t.Errorf("缺协议应报错，得到 %+v", r)
	}
	if r := replayViaProxy(replayRequest{URL: "http://127.0.0.1:1/", Proxy: "::::bad-proxy"}); r.Error == "" {
		t.Error("坏代理应报错")
	}
	if r := replayViaProxy(replayRequest{URL: "http://127.0.0.1:1/", Body: strings.Repeat("x", replayBodyLimit+1)}); !strings.Contains(r.Error, "4MB") {
		t.Errorf("超限请求体应报错，得到 %+v", r)
	}
}
