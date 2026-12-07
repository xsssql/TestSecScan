package wasmApp

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadOnePluginRequiresFlatBuildLayout（2026-10-12）
// 落盘契约的另一半：scanFun.extractPluginPackage 已把商店包
// Plugin/scan/<插件id>/<内容> 扁平化为 <dir>/<内容>，本包必须能直接从 <dir>/build 定位 wasm。
// 两侧（scanFun 产出 + 本包消费）任一侧单独改动都会让 scan 插件静默加载不出来。
func TestLoadOnePluginRequiresFlatBuildLayout(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "plugin-src-0001")
	build := filepath.Join(dir, "build")
	if err := os.MkdirAll(build, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(build, "scan.wasm"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := loadOnePlugin(dir)
	if p == nil {
		t.Fatalf("扁平布局 <dir>/build/scan.wasm 未识别出插件（落盘与消费两端契约破裂）")
	}
	if p.WasmPath != filepath.Join(build, "scan.wasm") {
		t.Fatalf("wasm 路径错误: %s", p.WasmPath)
	}
	if p.Dir != dir {
		t.Fatalf("插件目录错误: %s（文件沙箱以此为基准，必须是扁平后的 dir）", p.Dir)
	}
}

// TestScanPluginRootRejectsNestedIDLayer（2026-10-12）
// 反向对照：旧的双层落盘（<root>/<uuid>/<插件id>/build/scan.wasm）**识别不出插件**，
// 这正是"scan 插件下发后一个都加载不出来"的根因。此处锁死"必须是扁平布局"这一约束：
// 若将来有人靠放宽 findWasmFile 去兼容双层，等于把落盘错误固化，本例会失败。
func TestScanPluginRootRejectsNestedIDLayer(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "plugin-src-0001", "plugin-src-0001", "build")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "scan.wasm"), []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scanPluginRoot(root); len(got) != 0 {
		t.Fatalf("双层布局不应被识别为插件，实际发现 %d 个（落盘必须是扁平结构）", len(got))
	}
}
