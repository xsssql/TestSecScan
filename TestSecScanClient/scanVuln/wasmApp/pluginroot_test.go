package wasmApp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 应用插件根目录护栏（2026-10-15）
//
// 由来（真机排查的真实缺陷）：`appPluginRoot()` 曾返回 `conf.PocRootDir()`
// （= `<运行目录>/scan-poc`），而插件实际落在 `<运行目录>/scan-poc/plugin/<uuid>/`
// —— 比真实位置**少一层 `/plugin`**。于是 `LoadAll` 扫的是 `scan-poc` 那一层
// （里面只有 go/、plugin/、yaml/ …），一个插件都加载不出来。
//
// 为什么值得单独一条护栏：`LoadAll` 加载不到插件时是**完全静默**的——`m.plugins` 为空
// ⇒ 所有钩子在第一道 capability 判断处返回，连"编译失败/执行失败"都不会打。现场表现
// 是"GUI 里插件已启用、节点日志里一条插件记录都没有、插件完全不生效"，排查时极易被
// 误判成"插件没调用/接口不对"。本轮 sqlmap 注入检测插件正是这样一条日志都没有。
//
// 本文件把"宿主扫描的根"与"落盘的根"钉成同一个：落盘口径见 scanFun.PluginPackage
// （filepath.Join(conf.PocRootDir(), "plugin", uuid)）与 scanFun.Init（PocRootDir()+"/plugin"）。
// ============================================================

// isolateScanRoot 把节点运行根重定向到临时目录（TSS_ROOT 是 tcpsec 的显式覆盖口），
// 并建好 ScanConfig（resolveUnderRoot 需要它确认"根"）。用法同 scanFun 的线协议护栏。
func isolateScanRoot(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	if err := os.MkdirAll(filepath.Join(tmp, "ScanConfig"), 0o755); err != nil {
		t.Fatalf("准备临时节点根目录失败: %v", err)
	}
	t.Setenv("TSS_ROOT", tmp)
	if got := conf.PocRootDir(); !strings.HasPrefix(got, tmp) {
		t.Fatalf("PocRootDir 未被 TSS_ROOT 重定向：%s（期望以 %s 开头）", got, tmp)
	}
	return tmp
}

// TestAppPluginRootIsPluginSubdir 宿主扫描根必须等于插件落盘根（PocRootDir()/plugin）。
// 反向注入：把 appPluginRoot() 改回 conf.PocRootDir() → 本例立即失败。
func TestAppPluginRootIsPluginSubdir(t *testing.T) {
	isolateScanRoot(t)
	want := filepath.Join(conf.PocRootDir(), "plugin")
	if got := filepath.Clean(appPluginRoot()); got != filepath.Clean(want) {
		t.Fatalf("appPluginRoot()=%s，但插件实际落盘在 %s —— 差一层 `/plugin` 会让 LoadAll "+
			"一个插件都加载不出来，且完全静默（所有钩子空转、无任何失败日志）", got, want)
	}
}

// TestLoadAllFindsPluginAtPackagedLayout 按**真实落盘布局**（扁平 <uuid>/build/<uuid>.wasm，
// 见 scanFun.extractPluginPackage）放一个插件，断言宿主按 appPluginRoot() 能扫到它。
//
// 这条是"能扫到"的端到端证据：只钉路径字符串的话，将来落盘口径改了（例如又多一层）
// 仍会静默失效。反向注入：把插件放到 <root>/scan-poc/<uuid>/build/（少一层 plugin）
// 或 <root>/scan-poc/plugin/<uuid>/<uuid>/build/（多一层）→ 本例都会失败。
func TestLoadAllFindsPluginAtPackagedLayout(t *testing.T) {
	root := isolateScanRoot(t)

	// 与 scanFun.PluginPackage 完全同款的落盘位置
	pluginDir := filepath.Join(conf.PocRootDir(), "plugin", "plugin-layout-probe")
	buildDir := filepath.Join(pluginDir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		t.Fatalf("建插件目录失败: %v", err)
	}
	// 内容不重要（元数据级加载只读文件字节算签名状态），但必须存在
	if err := os.WriteFile(filepath.Join(buildDir, "plugin-layout-probe.wasm"), []byte("fake"), 0o644); err != nil {
		t.Fatalf("写 wasm 失败: %v", err)
	}

	m := &PluginManager{
		plugins:    map[string]*Plugin{},
		holders:    map[string]*runtimeHolder{},
		enabled:    true,
		dir:        appPluginRoot(), // 用被测函数本身，保证测的是"宿主真实用的根"
		maxPlugins: 50,
	}
	// 授权表/工具环境写临时路径，避免污染真实 ScanConfig
	m.SetToolAuthFile(filepath.Join(t.TempDir(), "pluginToolAuth.json"))

	loaded, skipped := m.LoadAll()
	t.Logf("加载根=%s → loaded=%v skipped=%v", root, loaded, skipped)
	found := false
	for _, p := range m.Plugins() {
		if p.UUID == "plugin-layout-probe" {
			found = true
		}
	}
	if !found {
		t.Fatalf("appPluginRoot()=%s 下未扫到按真实布局落盘的插件（loaded=%v）—— "+
			"说明宿主扫描根与 scanFun 落盘根已经分叉，插件会静默不生效", m.dir, loaded)
	}
}
