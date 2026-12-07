package wasmApp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFSBoxReadWrite(t *testing.T) {
	pluginDir := t.TempDir()
	// 写入
	n, err := writePluginFile(pluginDir, "data/out.txt", []byte("hello"))
	if err != nil || n != 5 {
		t.Fatalf("写入失败: n=%d err=%v", n, err)
	}
	// 读取
	data, err := readPluginFile(pluginDir, "data/out.txt", 0)
	if err != nil || string(data) != "hello" {
		t.Fatalf("读取失败: %q err=%v", data, err)
	}
	// 覆盖写
	if _, err := writePluginFile(pluginDir, "data/out.txt", []byte("hi")); err != nil {
		t.Fatalf("覆盖写失败: %v", err)
	}
}

func TestFSBoxTraversalRejected(t *testing.T) {
	pluginDir := t.TempDir()
	bad := []string{"../evil.txt", "..\\evil.txt", "/etc/passwd", "a/../../b.txt", ""}
	for _, p := range bad {
		if _, err := writePluginFile(pluginDir, p, []byte("x")); err == nil {
			t.Errorf("路径 %q 应被拒绝", p)
		}
		if _, err := readPluginFile(pluginDir, p, 0); err == nil {
			t.Errorf("读取路径 %q 应被拒绝", p)
		}
	}
	// 确保没有文件逃出插件目录
	if _, err := os.Stat(filepath.Join(filepath.Dir(pluginDir), "evil.txt")); err == nil {
		t.Error("文件不应逃出插件目录")
	}
}

func TestFSBoxSymlinkRejected(t *testing.T) {
	if !supportsSymlink() {
		t.Skip("当前环境不支持符号链接")
	}
	pluginDir := t.TempDir()
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644)
	_ = os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(pluginDir, "link.txt"))
	if _, err := readPluginFile(pluginDir, "link.txt", 0); err == nil {
		t.Error("符号链接逃逸应被拒绝")
	}
}

func supportsSymlink() bool {
	dir := os.TempDir()
	src := filepath.Join(dir, "wasmapp-sym-src")
	dst := filepath.Join(dir, "wasmapp-sym-dst")
	_ = os.Remove(src)
	_ = os.Remove(dst)
	_ = os.WriteFile(src, []byte("x"), 0o644)
	if err := os.Symlink(src, dst); err != nil {
		return false
	}
	_ = os.Remove(dst)
	return true
}
