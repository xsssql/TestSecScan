package tcpsec

// pathreg_test.go —— 运行路径注册表契约单测（2026-10-04 新增）
//
// 钉死 PruneRegistryDead 的清理边界：**清"目录已消失"的条目（不限 Root，2026-10-04 起全局）**。
// 注册表是机器级共享的（多部署共存）；进程时有时无不可靠，目录消失才是部署没了的稳定信号。
// 全局清理的动机：补写循环常驻化后，残留死条目会被每轮循环反复报"校验未通过"刷屏
// （实机抓到：已卸载部署的残留每 10 秒刷两条 Ctl.TcpSec-92）。
//
// 测试用 TSS_REGISTRY 把注册表指到一次性临时文件，绝不触碰真实用户目录。

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPruneRegistryDead(t *testing.T) {
	t.Setenv("TSS_REGISTRY", filepath.Join(t.TempDir(), "paths.json"))
	root := t.TempDir()

	// ① 本 Root 之下、目录存在的条目 → 保留
	live := filepath.Join(root, "ScanNode")
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RegisterEnd(root, EndScanNode, live, filepath.Join(live, "ScanConfig", "ScanConfig.yaml"), "uuid-live"); err != nil {
		t.Fatal(err)
	}

	// ② 本 Root 之下、目录已消失（注册后不创建）→ 清理
	dead := filepath.Join(root, "Controller")
	if err := RegisterEnd(root, EndController, dead, filepath.Join(dead, "CtlConfig", "CtlConfig.yaml"), "uuid-dead"); err != nil {
		t.Fatal(err)
	}

	// ③ Root 之外、目录也不存在 → **同样清理**（2026-10-04 全局语义：目录消失 = 部署没了）
	outside := filepath.Join(t.TempDir(), "other-root", "AiAgent")
	if err := RegisterEnd(root, EndAiAgent, outside, filepath.Join(outside, "AiConfig", "AiAgent.yaml"), "uuid-outside"); err != nil {
		t.Fatal(err)
	}

	if n := PruneRegistryDead(root); n != 2 {
		t.Fatalf("应清理 2 个死条目（本 Root 1 个 + 跨 Root 1 个），实际 %d", n)
	}

	ents := ReadRegistry(root)
	if len(ents) != 1 {
		t.Fatalf("清理后应剩 1 条，实际 %d: %+v", len(ents), ents)
	}
	if ents[0].UUID != "uuid-live" {
		t.Fatalf("存活条目应保留: %+v", ents)
	}

	// 无变化时再跑一次：不重复写、返回 0
	if n := PruneRegistryDead(root); n != 0 {
		t.Fatalf("无死条目时应返回 0，实际 %d", n)
	}
}

// RegisterEnd 幂等性：同 end+uuid 重复注册只更新不新增
func TestRegisterEndIdempotent(t *testing.T) {
	t.Setenv("TSS_REGISTRY", filepath.Join(t.TempDir(), "paths.json"))
	root := t.TempDir()
	if err := RegisterEnd(root, EndGui, root, "cfg-a", "uuid-g"); err != nil {
		t.Fatal(err)
	}
	if err := RegisterEnd(root, EndGui, root, "cfg-b", "uuid-g"); err != nil {
		t.Fatal(err)
	}
	ents := ReadRegistry(root)
	if len(ents) != 1 {
		t.Fatalf("同 end+uuid 应只有 1 条，实际 %d", len(ents))
	}
	if ents[0].ConfigPath != "cfg-b" {
		t.Fatalf("应更新为新路径: %+v", ents[0])
	}
}

// EndEntry.Root 字段（2026-11-15）：各端上报自己的部署根，控制器据此做多套部署隔离。
// 钉住：落盘往返一致 + 同 end+uuid 幂等更新时 Root 同步刷新。
func TestRegisterEndStoresRoot(t *testing.T) {
	t.Setenv("TSS_REGISTRY", filepath.Join(t.TempDir(), "paths.json"))
	root := t.TempDir()
	if err := RegisterEnd(root, EndScanNode, filepath.Join(root, "ScanNode"), filepath.Join(root, "ScanNode", "ScanConfig", "ScanConfig.yaml"), "uuid-r1"); err != nil {
		t.Fatal(err)
	}
	ents := ReadRegistry(root)
	if len(ents) != 1 || ents[0].Root != root {
		t.Fatalf("Root 字段应随注册落盘: %+v", ents)
	}
	// 幂等更新：换 Root 重报（目录被搬走重解析）→ Root 刷新为新值
	if err := RegisterEnd(root, EndScanNode, filepath.Join(root, "ScanNode"), filepath.Join(root, "ScanNode", "ScanConfig", "ScanConfig.yaml"), "uuid-r1"); err != nil {
		t.Fatal(err)
	}
	ents = ReadRegistry(root)
	if len(ents) != 1 || ents[0].Root != root {
		t.Fatalf("幂等更新应同步刷新 Root: %+v", ents)
	}
}
