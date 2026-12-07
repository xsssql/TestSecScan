package aiAgent

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// makeZipFixture 创建一个临时 zip 文件（含若干条目），返回 (zipPath, sha256Hex, base64, size, cleanup)
func makeZipFixture(t *testing.T) (string, string, string, int64, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "audit-zip-")
	if err != nil {
		t.Fatalf("创建临时目录失败: %v", err)
	}
	zipPath := filepath.Join(tmpDir, "src.zip")

	buf := new(bytes.Buffer)
	w := zip.NewWriter(buf)
	files := map[string]string{
		"src/main/java/A.java": "public class A {}\n",
		"src/main/java/B.java": "public class B {}\n",
		"docs/readme.md":       "# Readme\n",
	}
	for name, content := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatalf("写入 zip 条目失败: %v", err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatalf("写入 zip 内容失败: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("关闭 zip 失败: %v", err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("保存 zip 失败: %v", err)
	}

	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	b64 := base64.StdEncoding.EncodeToString(raw)
	size := int64(len(raw))

	return zipPath, hash, b64, size, func() { _ = os.RemoveAll(tmpDir) }
}

func TestProcessOneAuditPackageSuccess(t *testing.T) {
	_, hash, b64, size, cleanup := makeZipFixture(t)
	defer cleanup()

	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	pkg := conf.AiAuditPackageFile{
		Hash: hash, Name: "src.zip", Size: size, Base64: b64,
	}
	dir, err := processOneAuditPackage(root, pkg)
	if err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if dir == "" {
		t.Fatalf("应返回解压目录")
	}
	// 验证解压后的文件存在
	for _, want := range []string{"src/main/java/A.java", "docs/readme.md"} {
		full := filepath.Join(dir, want)
		if _, err := os.Stat(full); err != nil {
			t.Fatalf("解压后文件不存在 %s: %v", full, err)
		}
	}
}

// TestProcessOneAuditPackageFlatLayout 统一解压口径回归（2026-09-14）。
// 关键不变量：解压产物**平铺在 pkgDir（root/<hash>）**，与控制器 common.ArchiveExtract 一致，
// 使 ca_finding.File 记录的就是"相对解压根的路径"（本用例即 src/main/java/A.java），
// 控制器按同一根定位必然命中；同时旧实现的嵌套目录 <pkgDir>/<归档名>/ 应被清理。
func TestProcessOneAuditPackageFlatLayout(t *testing.T) {
	_, hash, b64, size, cleanup := makeZipFixture(t)
	defer cleanup()

	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	pkgDir := filepath.Join(root, hash)
	// 预置旧实现留下的嵌套目录（含一个不应残留的文件），验证会被清理
	legacy := filepath.Join(pkgDir, "src")
	if err := os.MkdirAll(legacy, 0755); err != nil {
		t.Fatalf("预置 legacy 目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "stale.txt"), []byte("old"), 0644); err != nil {
		t.Fatalf("预置 stale 文件失败: %v", err)
	}

	pkg := conf.AiAuditPackageFile{Hash: hash, Name: "src.zip", Size: size, Base64: b64}
	dir, err := processOneAuditPackage(root, pkg)
	if err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	// 1) 返回的就是 pkgDir 本身（不再多一层 <归档名>/）
	if filepath.Clean(dir) != filepath.Clean(pkgDir) {
		t.Fatalf("解压目录应为 pkgDir 本身，实际 %s（期望 %s）", dir, pkgDir)
	}
	// 2) 相对路径 = zip 内的条目路径（与控制器一致）
	for _, want := range []string{"src/main/java/A.java", "docs/readme.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(want))); err != nil {
			t.Fatalf("平铺文件不存在 %s: %v", want, err)
		}
	}
	// 3) 旧嵌套残留已被清理（src 目录被移除后由解压重建，stale.txt 不应存在）
	if _, err := os.Stat(filepath.Join(pkgDir, "src", "stale.txt")); err == nil {
		t.Error("旧嵌套目录残留文件未被清理")
	}
	// 4) 写入解压完成标记（幂等复用依据）
	if _, err := os.Stat(filepath.Join(pkgDir, auditExtractMarker)); err != nil {
		t.Errorf("缺少解压完成标记: %v", err)
	}
	// 5) 再次处理应复用同一目录（幂等，不重复解压）
	dir2, err := processOneAuditPackage(root, pkg)
	if err != nil || filepath.Clean(dir2) != filepath.Clean(pkgDir) {
		t.Fatalf("二次处理应复用 pkgDir，实际 dir2=%s err=%v", dir2, err)
	}
}

func TestProcessOneAuditPackageReuseExistingDir(t *testing.T) {
	_, hash, b64, size, cleanup := makeZipFixture(t)
	defer cleanup()

	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	pkg := conf.AiAuditPackageFile{
		Hash: hash, Name: "src.zip", Size: size, Base64: b64,
	}
	dir1, err := processOneAuditPackage(root, pkg)
	if err != nil {
		t.Fatalf("首次处理失败: %v", err)
	}
	// 第二次处理（已存在）应直接复用，不报错
	dir2, err := processOneAuditPackage(root, pkg)
	if err != nil {
		t.Fatalf("二次处理失败: %v", err)
	}
	if dir1 != dir2 {
		t.Fatalf("应复用同一解压目录: %s != %s", dir1, dir2)
	}
}

func TestProcessOneAuditPackageRejectsBadHash(t *testing.T) {
	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	pkg := conf.AiAuditPackageFile{
		Hash: "not-a-valid-hash", Name: "src.zip", Size: 0, Base64: "",
	}
	_, err = processOneAuditPackage(root, pkg)
	if err == nil {
		t.Fatalf("非法 hash 应被拒绝")
	}
}

func TestProcessOneAuditPackageRejectsPathTraversalName(t *testing.T) {
	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	for _, evil := range []string{"../escape.zip", "../../etc/passwd", "/abs.zip"} {
		pkg := conf.AiAuditPackageFile{
			Hash: strings.Repeat("a", 64), Name: evil, Size: 0, Base64: "",
		}
		_, err := processOneAuditPackage(root, pkg)
		if err == nil {
			t.Fatalf("文件名 %q 应被拒绝", evil)
		}
	}
}

func TestProcessOneAuditPackageRejectsHashMismatch(t *testing.T) {
	_, _, b64, size, cleanup := makeZipFixture(t)
	defer cleanup()

	root, err := os.MkdirTemp("", "audit-root-")
	if err != nil {
		t.Fatalf("创建 root 失败: %v", err)
	}
	defer os.RemoveAll(root)

	wrongHash := strings.Repeat("0", 64) // 全 0 的 hash 必不可能匹配
	pkg := conf.AiAuditPackageFile{
		Hash: wrongHash, Name: "src.zip", Size: size, Base64: b64,
	}
	_, err = processOneAuditPackage(root, pkg)
	if err == nil {
		t.Fatalf("hash 不匹配应被拒绝")
	}
	if !strings.Contains(err.Error(), "hash") {
		t.Fatalf("错误信息应提及 hash: %v", err)
	}
}

func TestProcessOneAuditPackageExtractedReuse(t *testing.T) {
	// 模拟 controller 端 Extracted=true 场景：原 zip 文件 + 解压文件都在 pkgDir
	tmpDir, err := os.MkdirTemp("", "audit-pre-")
	if err != nil {
		t.Fatalf("创建 tmpDir 失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	hash := strings.Repeat("a", 64)
	pkgDir := filepath.Join(tmpDir, hash)
	if err := os.MkdirAll(pkgDir, 0755); err != nil {
		t.Fatalf("创建 pkgDir 失败: %v", err)
	}
	// 写一个占位文件 + 一个解压后的 README
	_ = os.WriteFile(filepath.Join(pkgDir, "src.zip"), []byte("dummy"), 0644)
	_ = os.WriteFile(filepath.Join(pkgDir, "README.md"), []byte("pre-extracted"), 0644)

	pkg := conf.AiAuditPackageFile{
		Hash: hash, Name: "src.zip", Size: 5, Base64: base64.StdEncoding.EncodeToString([]byte("dummy")),
		Extracted: true,
	}
	dir, err := processOneAuditPackage(tmpDir, pkg)
	if err != nil {
		t.Fatalf("Extracted 复用失败: %v", err)
	}
	if !strings.HasSuffix(dir, hash) {
		t.Fatalf("Extracted=true 应直接返回 pkgDir 本身，实际: %s", dir)
	}
}

func TestSaveAndExtractAuditPackagesMultiple(t *testing.T) {
	_, hash1, b641, size1, cleanup1 := makeZipFixture(t)
	defer cleanup1()
	_, hash2, b642, size2, cleanup2 := makeZipFixture(t)
	defer cleanup2()

	// 重写 hash2 避免重复（复用不同 hash）
	pkgs := []conf.AiAuditPackageFile{
		{Hash: hash1, Name: "a.zip", Size: size1, Base64: b641, Extracted: true},
		{Hash: hash2, Name: "b.zip", Size: size2, Base64: b642, Extracted: true},
	}
	task := &conf.AiPentestTask{TaskIde: "task-multi", AuditPackages: pkgs}

	dirs, err := saveAndExtractAuditPackages(task)
	if err != nil {
		t.Fatalf("处理失败: %v", err)
	}
	if len(dirs) != 2 {
		t.Fatalf("应返回 2 个目录，实际: %d (%v)", len(dirs), dirs)
	}
	// 验证 task.AuditPackageDirs 被填充（在 Manager.RunTask 中是手动追加的，这里确认 dirs 内容）
}

func TestSaveAndExtractAuditPackagesEmpty(t *testing.T) {
	task := &conf.AiPentestTask{TaskIde: "task-empty"}
	dirs, err := saveAndExtractAuditPackages(task)
	if err != nil {
		t.Fatalf("空任务应无错误: %v", err)
	}
	if len(dirs) != 0 {
		t.Fatalf("空任务应返回空 dirs")
	}
}

func TestSaveAndExtractAuditPackagesPartialFailure(t *testing.T) {
	// 第一个包正常，第二个包 hash 错误
	_, hash1, b641, size1, cleanup1 := makeZipFixture(t)
	defer cleanup1()

	pkgs := []conf.AiAuditPackageFile{
		{Hash: hash1, Name: "ok.zip", Size: size1, Base64: b641, Extracted: true},
		{Hash: strings.Repeat("f", 64), Name: "bad.zip", Size: 100, Base64: "xxxx", Extracted: true},
	}
	task := &conf.AiPentestTask{TaskIde: "task-partial", AuditPackages: pkgs}

	dirs, err := saveAndExtractAuditPackages(task)
	// 部分失败应返回非 nil 错误，但仍返回成功解压的目录
	if err == nil {
		t.Fatalf("部分失败应返回错误")
	}
	if len(dirs) != 1 {
		t.Fatalf("应只成功 1 个目录，实际: %d (%v)", len(dirs), dirs)
	}
}

func TestUnzipToDirRejectsPathTraversal(t *testing.T) {
	// 手工构造一个含 ../ 条目的 zip
	tmpDir, err := os.MkdirTemp("", "audit-trav-")
	if err != nil {
		t.Fatalf("创建 tmpDir 失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "evil.zip")
	buf := new(bytes.Buffer)
	w := zip.NewWriter(buf)
	fw, _ := w.Create("../escape.txt")
	_, _ = fw.Write([]byte("evil"))
	w.Close()
	if err := os.WriteFile(zipPath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("写 zip 失败: %v", err)
	}

	dstDir := filepath.Join(tmpDir, "dst")
	_ = os.MkdirAll(dstDir, 0755)
	if err := unzipToDir(zipPath, dstDir); err == nil {
		t.Fatalf("含 ../ 条目的 zip 应被拒绝")
	}
}

func TestDecodeBase64LooseToleratesWhitespaceAndPrefix(t *testing.T) {
	raw := []byte("hello world")
	b64 := base64.StdEncoding.EncodeToString(raw)

	// 含空白 + data: 前缀
	wrapped := "  data:application/octet-stream;base64,\n" + b64 + "  \n"
	out, err := decodeBase64Loose(wrapped)
	if err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if string(out) != string(raw) {
		t.Fatalf("解码结果不匹配: %s", out)
	}
}
