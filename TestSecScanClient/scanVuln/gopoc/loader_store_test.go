package gopoc

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStoreFileNameAndVulnIde 存储文件名与 VulnIde 互推（兼容新旧扩展名）
func TestStoreFileNameAndVulnIde(t *testing.T) {
	if got := StoreFileName("vuln-01a"); got != "vuln-01a"+EncFileExt {
		t.Fatalf("StoreFileName = %q", got)
	}
	if EncFileExt == ".go" {
		t.Fatal("加密存储扩展名不能是 .go（会被 Go 工具链当源码编译）")
	}
	cases := map[string]string{
		"vuln-01a" + EncFileExt: "vuln-01a", // 新扩展名
		"vuln-01a.go":           "vuln-01a", // 旧扩展名（迁移期兼容）
		"vuln-01a":              "vuln-01a", // 无扩展名兜底
	}
	for base, want := range cases {
		if got := vulnIdeFromFileName(base); got != want {
			t.Errorf("vulnIdeFromFileName(%q) = %q, want %q", base, got, want)
		}
	}
}

// TestMigrateLegacyStore 历史 .go 密文改名为 .gopoc；明文源码不参与迁移
func TestMigrateLegacyStore(t *testing.T) {
	dir := t.TempDir()

	// 模拟历史加密密文（二进制，不含 package 声明）
	encBytes := []byte{0xB0, 0x07, 0xC3, 0xF8, 0x1A, 0x3E, 0x7B, 0x29, 0x00, 0xFF, 0x10, 0x81}
	if err := os.WriteFile(filepath.Join(dir, "vuln-enc.go"), encBytes, 0644); err != nil {
		t.Fatal(err)
	}
	// 模拟真实源码模板（含 package 与 build 约束）——不应被改名
	srcPath := filepath.Join(dir, "vuln-src.go")
	if err := os.WriteFile(srcPath, []byte("//go:build ignore\n\npackage main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// 目标已存在的情况：旧文件应被删除而非覆盖
	if err := os.WriteFile(filepath.Join(dir, "vuln-dup.go"), encBytes, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vuln-dup"+EncFileExt), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}

	n := MigrateLegacyStore(dir)
	if n != 2 {
		t.Fatalf("应迁移 2 个密文文件，实际 %d", n)
	}
	// 密文已迁移
	if _, err := os.Stat(filepath.Join(dir, "vuln-enc"+EncFileExt)); err != nil {
		t.Errorf("vuln-enc 应已改名为 %s: %v", EncFileExt, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vuln-enc.go")); err == nil {
		t.Error("旧 .go 密文应已不存在")
	}
	// 目标已存在 → 旧文件被删除，新文件保留
	if _, err := os.Stat(filepath.Join(dir, "vuln-dup.go")); err == nil {
		t.Error("vuln-dup.go 应被删除（目标已存在）")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "vuln-dup"+EncFileExt)); err != nil || string(data) != "new" {
		t.Errorf("目标文件不应被覆盖: %q %v", data, err)
	}
	// 明文源码保持原名（不能被改名，否则模板失效）
	if _, err := os.Stat(srcPath); err != nil {
		t.Errorf("明文源码模板不应被迁移: %v", err)
	}
	// 迁移后目录不再有 .go 密文 → 不会再污染 go build
	if left, _ := filepath.Glob(filepath.Join(dir, "vuln-enc.go")); len(left) != 0 {
		t.Errorf("迁移后仍残留 .go 密文: %v", left)
	}
}

// TestLoadGoPocDirSkipsGarbage 目录下非法/损坏文件不应导致 panic，且不产出条目
func TestLoadGoPocDirSkipsGarbage(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "garbage"+EncFileExt), []byte{0x00, 0x01, 0x02}, 0644)
	_ = os.WriteFile(filepath.Join(dir, "empty"+EncFileExt), nil, 0644)

	forms := LoadGoPocDir(dir, nil)
	if len(forms) != 0 {
		t.Fatalf("损坏文件不应产出条目，实际 %d", len(forms))
	}
	// 不存在的目录也不应 panic
	if got := LoadGoPocDir(filepath.Join(dir, "nope"), nil); len(got) != 0 {
		t.Fatalf("不存在的目录应返回空，实际 %d", len(got))
	}
}
