package wasmApp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// buildTestPlugin 把 testdata/src 编译为 testdata/pluginroot/plugin-0001/build/scan.wasm
func buildTestPlugin(t *testing.T) string {
	t.Helper()
	abs, _ := filepath.Abs(".")
	srcDir := filepath.Join(abs, "testdata", "src")
	outDir := filepath.Join(abs, "testdata", "pluginroot", "plugin-0001", "build")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatalf("创建 build 目录失败: %v", err)
	}
	outPath := filepath.Join(outDir, "scan.wasm")
	// -buildmode=c-shared：wasip1 库模式，宿主调用 _initialize 初始化运行时后即可直调导出函数
	// （普通可执行文件模式要求先调 _start 且 main 不能返回，不适合宿主按需调用钩子）
	cmd := exec.Command("go", "build", "-buildmode=c-shared", "-o", outPath, ".")
	cmd.Dir = srcDir
	cmd.Env = append(os.Environ(),
		"GOOS=wasip1",
		"GOARCH=wasm",
		"GOWORK=off",
		"GOCACHE="+filepath.Join(os.TempDir(), "gocache-wasmapp-test"),
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("编译测试应用插件失败: %v\n%s", err, out)
	}
	return outPath
}

// newTestManager 构造一个隔离的 PluginManager（避免污染全局 Manager）
func newTestManager(t *testing.T) *PluginManager {
	t.Helper()
	root := filepath.Join("testdata", "pluginroot")
	return newTestManagerWithRoot(t, root)
}

// newTestManagerWithRoot 构造隔离的 PluginManager（root 为插件根目录；授权文件用临时路径）
func newTestManagerWithRoot(t *testing.T, root string) *PluginManager {
	t.Helper()
	m := &PluginManager{
		plugins:      map[string]*Plugin{},
		holders:      map[string]*runtimeHolder{},
		enabled:      true,
		dir:          root,
		timeout:      30 * time.Second,
		maxTimeout:   5 * time.Minute,
		maxPlugins:   50,
		toolAuthFile: filepath.Join(t.TempDir(), "pluginToolAuth.json"),
	}
	loaded, skipped := m.LoadAll()
	t.Logf("加载插件: %v, 跳过: %v", loaded, skipped)
	if len(loaded) == 0 {
		t.Fatalf("未能加载任何测试插件, 跳过列表: %v", skipped)
	}
	return m
}

// copyDir 递归复制目录（测试隔离用）
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// TestCapabilityDetection 验证能力检测：只识别「应用_」导出函数，且未实现的钩子不在能力表中
func TestCapabilityDetection(t *testing.T) {
	wasmPath := buildTestPlugin(t)
	p := &Plugin{
		UUID:         "plugin-0001",
		Name:         "plugin-0001",
		WasmPath:     wasmPath,
		SignStatus:   SignUnsigned,
		Capabilities: map[string]bool{},
	}
	m := &PluginManager{
		plugins:    map[string]*Plugin{},
		holders:    map[string]*runtimeHolder{},
		enabled:    true,
		dir:        filepath.Join("testdata", "pluginroot"),
		timeout:    30 * time.Second,
		maxTimeout: 5 * time.Minute,
		maxPlugins: 50,
	}
	h, err := m.holderFor(p)
	if err != nil {
		t.Fatalf("创建运行时失败: %v", err)
	}
	// 实现的钩子必须在能力表中
	if !h.caps[HookTcpDataReceived] {
		t.Errorf("能力表缺少 %s（插件已实现）", HookTcpDataReceived)
	}
	if !h.caps[HookTaskFilterVulns] {
		t.Errorf("能力表缺少 %s（插件已实现）", HookTaskFilterVulns)
	}
	if !h.caps[HookMitmHttpRequest] {
		t.Errorf("能力表缺少 %s（插件已实现）", HookMitmHttpRequest)
	}
	// 未实现的钩子绝不能出现在能力表中（核心需求：不调用未实现的能力）
	if h.caps[HookTcpDataSend] {
		t.Errorf("能力表误包含 %s（插件未实现，不应调用）", HookTcpDataSend)
	}
	if h.caps[HookTaskFilterFlows] {
		t.Errorf("能力表误包含 %s（插件未实现，不应调用）", HookTaskFilterFlows)
	}
}

// TestInvokeHook 验证钩子调用：stdin 注入请求 JSON，stdout 解析 [LOG]/[RESP]
func TestInvokeHook(t *testing.T) {
	wasmPath := buildTestPlugin(t)
	p := &Plugin{UUID: "plugin-0001", Name: "plugin-0001", WasmPath: wasmPath}
	m := &PluginManager{
		plugins:    map[string]*Plugin{},
		holders:    map[string]*runtimeHolder{},
		enabled:    true,
		dir:        filepath.Join("testdata", "pluginroot"),
		timeout:    30 * time.Second,
		maxTimeout: 5 * time.Minute,
		maxPlugins: 50,
	}
	h, err := m.holderFor(p)
	if err != nil {
		t.Fatalf("创建运行时失败: %v", err)
	}
	req := []byte(`{"data":"abc","commandA":"test"}`)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := invokeHook(ctx, h, HookTcpDataReceived, req)
	if err != nil {
		t.Fatalf("钩子调用失败: %v", err)
	}
	// 验证日志收集
	if len(out.logs) == 0 {
		t.Error("未收集到插件日志")
	} else {
		t.Logf("插件日志: %v", out.logs)
	}
	// 验证 [RESP] 解析：插件把 data 追加 _modified
	var resp TcpDataResponse
	if err := jsonUnmarshalBytes(out.respJSON, &resp); err != nil {
		t.Fatalf("解析 [RESP] 失败: %v, 原始: %s", err, out.respJSON)
	}
	if resp.Data != "abc_modified" {
		t.Errorf("插件修改数据不匹配: 期望 abc_modified, 实际 %q", resp.Data)
	}
}

// TestManagerHooks 验证管理器级钩子：
//   - TcpDataReceivedHook 修改数据
//   - TaskFilterVulnsHook 过滤漏洞
//   - MitmHttpRequestHook 替换 URL
//   - TcpDataSendHook 未实现 → 原样返回（不调用）
func TestManagerHooks(t *testing.T) {
	buildTestPlugin(t)
	m := newTestManager(t)

	// 1. TCP 收到数据钩子：data 被插件修改为 abc_modified
	consumed, newData, changed := m.TcpDataReceivedHook(conf.TcpDataType{
		Command1Str:        "scan",
		Command2Str:        "QueueTask",
		Source:             "1",
		Data:               []byte("abc"),
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "test"},
	})
	if !changed {
		t.Error("TcpDataReceivedHook 未检测到数据修改")
	}
	if string(newData) != "abc_modified" {
		t.Errorf("TcpDataReceivedHook 修改结果错误: %q", newData)
	}
	if consumed {
		t.Error("插件未声明消费，consumed 应为 false")
	}

	// 2. 漏洞过滤钩子：vuln-000002 应被剔除
	filter := m.TaskFilterVulnsHook("task-1", []TaskVulnBrief{
		{VulnIde: "vuln-000001", Name: "SQLi", Level: "4"},
		{VulnIde: "vuln-000002", Name: "XSS", Level: "3"},
	})
	if !filter["vuln-000002"] {
		t.Error("TaskFilterVulnsHook 未过滤 vuln-000002")
	}
	if filter["vuln-000001"] {
		t.Error("TaskFilterVulnsHook 误过滤 vuln-000001")
	}

	// 3. MITM HTTP 请求钩子：URL 被插件替换
	modify := m.MitmHttpRequestHook(&MitmHttpRequest{
		TaskIde: "task-1",
		Method:  "GET",
		URL:     "http://target.example/",
		Host:    "target.example",
	})
	if modify.URL != "http://plugin.example/" {
		t.Errorf("MitmHttpRequestHook 修改 URL 错误: %q", modify.URL)
	}

	// 4. 发送 TCP 数据钩子：插件未实现 → 数据原样返回
	orig := []byte(`{"a":1}`)
	got := m.TcpDataSendHook("scan", "HeartBeat", "", "", orig)
	if string(got) != string(orig) {
		t.Errorf("未实现的 TcpDataSendHook 不应修改数据: %s", got)
	}
}

// TestCapabilityDeclaration 验证 [INIT] 能力声明通道（与控制器 wasmPlugin 机制一致）：
//   - 钩子执行后 [INIT] 声明被解析并刷新到 p.Declared；
//   - 声明了但未导出对应钩子函数（应用_OnTcpDataSend）→ 宿主不调用（数据原样返回）。
func TestCapabilityDeclaration(t *testing.T) {
	buildTestPlugin(t) // 重新编译测试插件（含 [INIT] 声明），覆盖 pluginroot 下的产物
	m := newTestManager(t)
	p := m.plugins["plugin-0001"]
	if p == nil {
		t.Fatal("期望测试插件已加载")
	}
	// 触发一次已实现钩子（OnTcpDataReceived 开头输出 [INIT] 声明）
	consumed, newData, changed := m.TcpDataReceivedHook(conf.TcpDataType{
		Command1Str:        "scan",
		Command2Str:        "QueueTask",
		Source:             "1",
		Data:               []byte("abc"),
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "test"},
	})
	if !changed || string(newData) != "abc_modified" || consumed {
		t.Errorf("已实现钩子应正常处理, changed=%v newData=%q consumed=%v", changed, newData, consumed)
	}
	// [INIT] 声明应被解析并刷新
	if !p.Declared[HookTcpDataReceived] {
		t.Errorf("期望 Declared 包含 %s, got %v", HookTcpDataReceived, p.Declared)
	}
	if !p.Declared[HookTcpDataSend] {
		t.Errorf("期望 Declared 记录声明但未导出的 %s, got %v", HookTcpDataSend, p.Declared)
	}
	// 声明了但未导出 → 双通道判定 hasCapability=true，但实际调用被导出表拦下：
	// TcpDataSendHook 应原样返回数据（不调用未导出的钩子）
	orig := []byte(`{"a":1}`)
	got := m.TcpDataSendHook("scan", "HeartBeat", "", "", orig)
	if string(got) != string(orig) {
		t.Errorf("声明但未导出的 TcpDataSendHook 不应被调用: %s", got)
	}
}

// TestToolAndFSHostFunctions 端到端验证外部工具/文件能力：
//   - 未授权时 app_exec_tool 返回授权错误（不执行）；
//   - app_write_file / app_read_file 目录沙箱内正常往返；
//   - 授权后工具执行进入执行层（工具文件不可执行 → 返回执行错误而非授权错误）。
func TestToolAndFSHostFunctions(t *testing.T) {
	buildTestPlugin(t)
	// 拷贝 fixture 到临时目录，避免钩子内文件读写污染测试数据
	tmpRoot := t.TempDir()
	if err := copyDir(filepath.Join("testdata", "pluginroot"), filepath.Join(tmpRoot, "pluginroot")); err != nil {
		t.Fatalf("复制插件 fixture 失败: %v", err)
	}
	m := newTestManagerWithRoot(t, filepath.Join(tmpRoot, "pluginroot"))
	p := m.plugins["plugin-0001"]
	if p == nil {
		t.Fatal("期望测试插件已加载")
	}
	// 触发 OnTaskStart 钩子（内部调用 app_write_file/read_file/exec_tool）
	out, err := m.invoke(p, HookTaskStart, []byte(`{}`))
	if err != nil {
		t.Fatalf("OnTaskStart 调用失败: %v", err)
	}
	var resp struct {
		Write string `json:"write"`
		Read  string `json:"read"`
		Exec  string `json:"exec"`
	}
	if err := jsonUnmarshalBytes(out.respJSON, &resp); err != nil {
		t.Fatalf("解析 [RESP] 失败: %v, 原始: %s", err, out.respJSON)
	}
	// 1) 未授权 → 授权错误
	if !strings.Contains(resp.Exec, "未获用户授权") {
		t.Errorf("未授权工具应返回授权错误, got %s", resp.Exec)
	}
	// 2) 文件写读往返
	if !strings.Contains(resp.Write, `"ok":true`) || !strings.Contains(resp.Read, `"ok":true`) {
		t.Errorf("文件写读应成功, write=%s read=%s", resp.Write, resp.Read)
	}
	// 3) 授权后进入执行层：造一个假工具文件使 hash 可计算并授权
	toolDir := filepath.Join(p.Dir, "tools", "demo_tool", "bin")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dummy := filepath.Join(toolDir, "demo_tool")
	if err := os.WriteFile(dummy, []byte("not-an-executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := toolExecutable(p.Dir, "demo_tool")
	if err != nil {
		t.Fatalf("定位工具失败: %v", err)
	}
	hash, _ := sha256File(exe)
	m.ensureToolAuth().MarkAllowed(p.UUID, "demo_tool", hash, "gui-test")
	out2, err := m.invoke(p, HookTaskStart, []byte(`{}`))
	if err != nil {
		t.Fatalf("授权后 OnTaskStart 调用失败: %v", err)
	}
	var resp2 struct {
		Exec string `json:"exec"`
	}
	if err := jsonUnmarshalBytes(out2.respJSON, &resp2); err != nil {
		t.Fatalf("解析授权后 [RESP] 失败: %v", err)
	}
	if strings.Contains(resp2.Exec, "未获用户授权") {
		t.Errorf("授权后不应再返回授权错误, got %s", resp2.Exec)
	}
	if !strings.Contains(resp2.Exec, "error") && !strings.Contains(resp2.Exec, "exitCode") {
		t.Errorf("授权后应进入执行层并返回执行结果, got %s", resp2.Exec)
	}
}
