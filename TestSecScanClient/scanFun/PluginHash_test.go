package scanFun

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writePluginHashFixture 构建固定夹具插件树（与控制器侧 dispatch/PluginHashSync_test.go 逐字同构）。
// 黄金值锁死算法：任何一侧改算法/排除规则都会导致黄金值或两侧一致性破坏。
func writePluginHashFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"build/scan.wasm":     "wasm-payload-v1",
		"build/index.html":    "<html>v1</html>",
		"plugin.config.json":  "{\"Enabled\":\"true\"}",
		"data/state.json":     "{\"a\":1}",
		"sig.json":            "sig-bytes",  // 排除项（签名元数据，2026-11-12 重签名不算内容变化）
		"tools/demo/tool.txt": "TOOL",
		"tools/demo/sub/x.md": "X-MD",
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestPluginDirHashGolden 黄金值必须与控制器侧（dispatch/PluginHashSync_test.go）完全一致——
// 两侧指纹可比的前提是算法逐字节一致；本测试被破坏说明某一侧算法被单方面修改。
func TestPluginDirHashGolden(t *testing.T) {
	root := writePluginHashFixture(t)
	got, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	const want = "94ecc0f097a1a847abb4b42a9091ccae"
	if got != want {
		t.Fatalf("黄金值不匹配: got=%s want=%s（若算法有意变更，需两侧同步更新）", got, want)
	}
	if len(got) != 32 {
		t.Fatalf("指纹应为 32 位 hex: %s", got)
	}
}

// TestPluginDirHashExcludesRuntimeFiles 排除项：根级 plugin.config.json 与 data/ 不参与指纹
func TestPluginDirHashExcludesRuntimeFiles(t *testing.T) {
	a, err := pluginDirHash(writePluginHashFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	root := writePluginHashFixture(t)
	if err := os.WriteFile(filepath.Join(root, "plugin.config.json"), []byte("{\"Enabled\":\"false\"}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, content := range map[string]string{
		"data/toollogs/nuclei.log": "runtime-log",
		"data/ext-results/t1.html": "<b>result</b>",
	} {
		dp := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dp, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("运行时文件不应影响指纹: %s != %s", a, b)
	}
}

// TestPluginDirHashSensitivity 镜像语义：内容/改名/增删都必须改变指纹
func TestPluginDirHashSensitivity(t *testing.T) {
	base, err := pluginDirHash(writePluginHashFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	diff := func(name string, mutate func(root string)) {
		t.Helper()
		root := writePluginHashFixture(t)
		mutate(root)
		got, err := pluginDirHash(root)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got == base {
			t.Fatalf("%s: 指纹应当变化", name)
		}
	}
	diff("内容变化", func(root string) {
		_ = os.WriteFile(filepath.Join(root, "build", "scan.wasm"), []byte("wasm-payload-v2"), 0o644)
	})
	diff("文件改名", func(root string) {
		_ = os.Rename(filepath.Join(root, "tools", "demo", "tool.txt"), filepath.Join(root, "tools", "demo", "tool2.txt"))
	})
	diff("新增文件", func(root string) {
		_ = os.WriteFile(filepath.Join(root, "tools", "demo", "new.txt"), []byte("new"), 0o644)
	})
	diff("删除文件", func(root string) {
		_ = os.Remove(filepath.Join(root, "tools", "demo", "sub", "x.md"))
	})
	// 缓存失效：改内容并强制 mtime 前移，第二次计算必须拿到新值
	root := writePluginHashFixture(t)
	p := filepath.Join(root, "build", "index.html")
	h1, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("<html>v2-much-longer</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	h2, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if h1 == h2 {
		t.Fatal("缓存未失效：内容变化后指纹应变化")
	}
}

// TestPluginDirHashIgnoresResign 重签名不改指纹（2026-11-12，与控制器侧同构测试）：
// sig.json 是签名元数据，改内容/删除/新增都不应被对账当成"插件内容变化"。
func TestPluginDirHashIgnoresResign(t *testing.T) {
	base, err := pluginDirHash(writePluginHashFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	same := func(name string, mutate func(root string)) {
		t.Helper()
		root := writePluginHashFixture(t)
		mutate(root)
		got, err := pluginDirHash(root)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != base {
			t.Fatalf("%s: 重签名不应影响指纹", name)
		}
	}
	same("改 sig.json 内容（重签名）", func(root string) {
		_ = os.WriteFile(filepath.Join(root, "sig.json"), []byte("sig-bytes-v2"), 0o644)
	})
	same("删除 sig.json", func(root string) {
		_ = os.Remove(filepath.Join(root, "sig.json"))
	})
	same("新增嵌套 sig.json（Controller/scan 目标布局）", func(root string) {
		p := filepath.Join(root, "Plugin", "scan", "demo", "sig.json")
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("sig-bytes"), 0o644)
	})
}

// TestPluginDirHashEmpty 空目录/不存在目录返回 ""
func TestPluginDirHashEmpty(t *testing.T) {
	empty := t.TempDir()
	if got, err := pluginDirHash(empty); err != nil || got != "" {
		t.Fatalf("空目录应返回空指纹: %q %v", got, err)
	}
	if got, err := pluginDirHash(filepath.Join(empty, "not-exist")); err != nil || got != "" {
		t.Fatalf("不存在目录应返回空指纹: %q %v", got, err)
	}
}

// TestPluginDirHashOrderIndependent 同一组文件在不同创建顺序下指纹一致（排序的初衷）
func TestPluginDirHashOrderIndependent(t *testing.T) {
	files := map[string]string{
		"b.txt":        "B",
		"a.txt":        "A",
		"dir/z.txt":    "Z",
		"dir/c.txt":    "C",
		"dir/sub/y.md": "Y",
	}
	build := func(t *testing.T, reverse bool) string {
		t.Helper()
		root := t.TempDir()
		names := make([]string, 0, len(files))
		for k := range files {
			names = append(names, k)
		}
		if reverse {
			for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
				names[i], names[j] = names[j], names[i]
			}
		}
		for _, rel := range names {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(files[rel]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := pluginDirHash(root)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if build(t, false) != build(t, true) {
		t.Fatal("创建顺序不同不应影响指纹")
	}
}

// TestPluginDirHashExcludesPackSkippedDirs 打包时被剔除的目录不得参与指纹（2026-10-21）。
//
// 现场事故：控制器源目录里的 __pycache__ 计入指纹、但打包不发这些文件 ⇒ 节点侧永远
// 算不出相同指纹 ⇒ 控制器每 5 分钟重发整包 ⇒ 重发清掉 plugin.config.json，插件以
// Enabled=false 静默运行，sqlmapapi 运行状态页（检测中/待提交/累计提交）全空。
func TestPluginDirHashExcludesPackSkippedDirs(t *testing.T) {
	base := writePluginHashFixture(t)
	a, err := pluginDirHash(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"__pycache__/mod.cpython-311.pyc",
		"tools/demo/__pycache__/tool.cpython-311.pyc",
		"node_modules/pkg/index.js",
		".git/HEAD",
		".cache/blob",
		".vite-temp/tmp.js",
	} {
		p := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("cache"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := pluginDirHash(base)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("打包时被剔除的目录不应影响指纹: %s != %s", a, b)
	}
}
