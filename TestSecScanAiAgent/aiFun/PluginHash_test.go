package aiFun

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writePluginHashFixture 构建固定夹具插件树（与控制器 dispatch/PluginHashSync_test.go、
// 扫描节点 scanFun/PluginHash_test.go、GUI tests/pluginFingerprint.test.ts 逐字同构）。
// 黄金值锁死算法：任何一侧改算法/排除规则都会导致黄金值或四侧一致性破坏。
func writePluginHashFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"build/scan.wasm":     "wasm-payload-v1",
		"build/index.html":    "<html>v1</html>",
		"plugin.config.json":  "{\"Enabled\":\"true\"}",
		"data/state.json":     "{\"a\":1}",
		"sig.json":            "sig-bytes",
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

// TestPluginDirHashGolden 黄金值必须与其余三侧完全一致——四侧指纹可比的前提是算法逐字节
// 一致；本测试被破坏说明某一侧算法被单方面修改。
func TestPluginDirHashGolden(t *testing.T) {
	root := writePluginHashFixture(t)
	got, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	const want = "3fe2b44449cf66ff49dc405984745d83"
	if got != want {
		t.Fatalf("黄金值不匹配: got=%s want=%s（若算法有意变更，需四侧同步更新）", got, want)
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
	if err := os.MkdirAll(filepath.Join(root, "data", "toollogs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "toollogs", "x.log"), []byte("runtime"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := pluginDirHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("运行时文件不应影响指纹: %s != %s", a, b)
	}
}

// TestPluginDirHashSensitivity 内容/改名/增删都会改变指纹（目录镜像语义）
func TestPluginDirHashSensitivity(t *testing.T) {
	base, err := pluginDirHash(writePluginHashFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, mutate func(root string)) {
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
	check("内容变化", func(root string) {
		_ = os.WriteFile(filepath.Join(root, "build", "scan.wasm"), []byte("wasm-payload-v2"), 0o644)
	})
	check("文件改名", func(root string) {
		_ = os.Rename(filepath.Join(root, "tools", "demo", "tool.txt"), filepath.Join(root, "tools", "demo", "tool2.txt"))
	})
	check("新增文件", func(root string) {
		_ = os.WriteFile(filepath.Join(root, "new.txt"), []byte("n"), 0o644)
	})
	check("删除文件", func(root string) {
		_ = os.Remove(filepath.Join(root, "sig.json"))
	})
	// 缓存失效：内容变化后第二次计算必须拿到新值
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

// TestPluginDirHashEmpty 空目录 / 不存在目录返回 ""
func TestPluginDirHashEmpty(t *testing.T) {
	empty := t.TempDir()
	if got, err := pluginDirHash(empty); err != nil || got != "" {
		t.Fatalf("空目录应返回空指纹: %q %v", got, err)
	}
	if got, err := pluginDirHash(filepath.Join(empty, "not-exist")); err != nil || got != "" {
		t.Fatalf("不存在目录应返回空指纹: %q %v", got, err)
	}
}

// TestListLocalPluginUUIDsFromHashes 上报键集合：排序稳定（回包可逐字节比对），空表返回 nil
func TestListLocalPluginUUIDsFromHashes(t *testing.T) {
	got := listLocalPluginUUIDsFromHashes(map[string]string{
		"plugin-b": "h2", "plugin-a": "h1", "plugin-c": "",
	})
	want := []string{"plugin-a", "plugin-b", "plugin-c"}
	if len(got) != len(want) {
		t.Fatalf("键集合数量不符: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("键集合应升序: got=%v want=%v", got, want)
		}
	}
	if listLocalPluginUUIDsFromHashes(nil) != nil {
		t.Fatal("空表应返回 nil（控制器按未上报处理）")
	}
}
