package wasmApp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToolAuthStateMachine(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "pluginToolAuth.json")
	auth := NewToolAuth(filePath)

	// 默认未授权
	if st := auth.Status("plugin-1", "sqlmap", "hashA"); st != AuthUnauthorized {
		t.Errorf("默认应为 unauthorized, got %s", st)
	}
	// 标记允许
	auth.MarkAllowed("plugin-1", "sqlmap", "hashA", "gui-1")
	if st := auth.Status("plugin-1", "sqlmap", "hashA"); st != AuthAllowed {
		t.Errorf("授权后应为 allowed, got %s", st)
	}
	// 另一个用户拒绝不影响已信任用户
	auth.MarkDenied("plugin-1", "sqlmap", "hashA", "gui-2")
	if st := auth.Status("plugin-1", "sqlmap", "hashA"); st != AuthAllowed {
		t.Errorf("任一用户信任即 allowed, got %s", st)
	}
	// 工具 hash 变化 → 重新要求授权
	if st := auth.Status("plugin-1", "sqlmap", "hashB"); st != AuthUnauthorized {
		t.Errorf("hash 变化后应重新授权, got %s", st)
	}
	// 全部拒绝 → denied
	auth.MarkDenied("plugin-1", "xray", "hashX", "gui-1")
	if st := auth.Status("plugin-1", "xray", "hashX"); st != AuthDenied {
		t.Errorf("拒绝后应为 denied, got %s", st)
	}
}

func TestToolAuthPersistAndTrustSkip(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "pluginToolAuth.json")
	auth := NewToolAuth(filePath)
	auth.MarkAllowed("plugin-1", "nuclei", "hashN", "gui-1")
	machineFp := auth.machineFp

	// 重新加载（模拟下次启动）：同一机器 + 同一 hash → 直接信任跳过
	auth2 := NewToolAuth(filePath)
	if auth2.machineFp != machineFp {
		t.Fatal("机器指纹应保持不变")
	}
	if st := auth2.Status("plugin-1", "nuclei", "hashN"); st != AuthAllowed {
		t.Errorf("同机器同 hash 应信任续用, got %s", st)
	}
}

func TestToolAuthMachineChanged(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "pluginToolAuth.json")
	auth := NewToolAuth(filePath)
	auth.MarkAllowed("plugin-1", "nuclei", "hashN", "gui-1")

	// 模拟机器变化：直接改文件里的 machineFp
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	_ = data
	// 强制换机器指纹
	auth.machineFp = "different-machine"
	if st := auth.Status("plugin-1", "nuclei", "hashN"); st != AuthUnauthorized {
		t.Errorf("机器变化后应重新授权, got %s", st)
	}
}
