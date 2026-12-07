package scanFun

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// zipFixture 构造插件包 zip（条目名 → 内容）
func zipFixture(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// relFilesSorted 列出目录下全部文件的相对路径（/ 分隔，按字节序排序）
func relFilesSorted(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return rerr
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// TestExtractPluginPackageFlattensPluginIDLayer（2026-10-12）
// 不变量：控制器 pluginPackDir 打出的条目形如 Plugin/scan/<插件id>/build/scan.wasm，
// 节点解压必须**剥掉 <插件id> 这一层**落盘为 <dest>/build/scan.wasm。
// 旧实现只剥到 Plugin/scan/ ⇒ 落盘成 <dest>/<插件id>/build/scan.wasm 双层，
// 实测后果有二：① wasmApp.scanPluginRoot 只认 <dest>/build/... ⇒ 双层结构发现 0 个插件
// （标准结构 1 个），scan 插件下发后永远加载不出来；② 节点指纹 rel 多一层 id，
// 与控制器（基准为 <...>/Plugin/scan/<id> 之下）恒不等 ⇒ 每轮对账全量重发。
func TestExtractPluginPackageFlattensPluginIDLayer(t *testing.T) {
	dest := t.TempDir()
	data := zipFixture(t, map[string]string{
		"Plugin/scan/plugin-src-0001/build/scan.wasm":  "fake-wasm",
		"Plugin/scan/plugin-src-0001/fsaccess.json":    "{}",
		"Plugin/scan/plugin-src-0001/language-cn.json": "{}",
		"Plugin/gui/plugin-src-0001/index.html":        "<html>",
		"Plugin/Controller/plugin-src-0001/main.go":    "package main",
	})
	if err := extractPluginPackage(data, dest); err != nil {
		t.Fatal(err)
	}

	got := relFilesSorted(t, dest)
	want := []string{"build/scan.wasm", "fsaccess.json", "language-cn.json"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("落盘结构错误:\n got=%v\nwant=%v（必须剥掉插件 id 层，且只保留 scan 目标）", got, want)
	}
	for _, rel := range got {
		if strings.HasPrefix(rel, "plugin-src-0001/") {
			t.Fatalf("落盘残留插件 id 层: %s（必须扁平为 <dest>/build/scan.wasm）", rel)
		}
		if strings.HasPrefix(rel, "Plugin/") {
			t.Fatalf("落盘残留 Plugin/ 前缀: %s", rel)
		}
	}
}

// TestExtractPluginPackageKeepsNestedDirs（2026-10-12）
// 剥层只针对顶层 id 目录，包内更深的子目录（src/、tools/）必须原样保留，
// 否则"扁平化"会退化成"全平铺"，把 src/a.go 与 build/a.go 撞成同一个文件。
func TestExtractPluginPackageKeepsNestedDirs(t *testing.T) {
	dest := t.TempDir()
	data := zipFixture(t, map[string]string{
		"Plugin/scan/plugin-src-0001/build/scan.wasm": "fake-wasm",
		"Plugin/scan/plugin-src-0001/src/main.go":     "package main",
		"Plugin/scan/plugin-src-0001/tools/demo/t.sh": "#!/bin/sh",
	})
	if err := extractPluginPackage(data, dest); err != nil {
		t.Fatal(err)
	}
	got := relFilesSorted(t, dest)
	want := []string{"build/scan.wasm", "src/main.go", "tools/demo/t.sh"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("包内子目录层级被破坏:\n got=%v\nwant=%v", got, want)
	}
}

// TestPreservePluginRuntimeFilesAcrossPackageReplace 整包替换必须保留 data/ 与 plugin.config.json。
//
// 2026-10-21 sqlmapapi 报障：控制器每 5 分钟重发整包 → RemoveAll 清掉刚下发的配置 →
// 插件 cfgBool("Enabled") 读到缺省 false → 任务钩子直接返回、不上报状态，GUI 全空；
// 同时 data/ 里累计计数与待提交队列也被清空。这里钉住"换包前后运行期内容不变、包内容更新"。
func TestPreservePluginRuntimeFilesAcrossPackageReplace(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "plugin-sqlmap")
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("build/scan.wasm", "old-wasm")
	write("data/sqlmap-totals.json", `{"submitted":42,"done":40}`)
	write("data/toollogs/sqlmap.log", "old-log")
	write("plugin.config.json", `{"Enabled":"true","Port":"8775"}`)

	tmp := preservePluginRuntimeFiles(dest)
	if tmp == "" {
		t.Fatal("有 data/ 与 plugin.config.json 时必须产生暂存目录")
	}
	if err := os.RemoveAll(dest); err != nil { // 模拟重发时的整目录删除
		t.Fatal(err)
	}
	write("build/scan.wasm", "new-wasm") // 模拟解压新包
	restorePluginRuntimeFiles(dest, tmp)

	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("缺少 %s: %v", rel, err)
		}
		return string(b)
	}
	if got := read("build/scan.wasm"); got != "new-wasm" {
		t.Fatalf("包内容应被更新，实际 %q", got)
	}
	if got := read("data/sqlmap-totals.json"); got != `{"submitted":42,"done":40}` {
		t.Fatalf("累计计数必须保留，实际 %q", got)
	}
	if got := read("data/toollogs/sqlmap.log"); got != "old-log" {
		t.Fatalf("工具日志目录必须保留，实际 %q", got)
	}
	if got := read("plugin.config.json"); got != `{"Enabled":"true","Port":"8775"}` {
		t.Fatalf("插件配置必须保留（否则插件以 Enabled=false 静默运行），实际 %q", got)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("暂存目录应在恢复后清理，实际 err=%v", err)
	}
}

// TestPreservePluginRuntimeFilesNoopOnFreshInstall 首次安装（无 data/、无配置）返回空串。
func TestPreservePluginRuntimeFilesNoopOnFreshInstall(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "plugin-new")
	if err := os.MkdirAll(filepath.Join(dest, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := preservePluginRuntimeFiles(dest); got != "" {
		t.Fatalf("首次安装不应产生暂存目录，实际 %q", got)
	}
	restorePluginRuntimeFiles(dest, "") // 空 tmp 必须是安全的 no-op
}
