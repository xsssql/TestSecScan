package wasmApp

// ============================================================
// 插件自定义指令护栏（2026-10-22）
//
// 用户报障：插件页只能看运行状态，sqlmapapi 启动失败后没有「重启/停止」入口。
// 平台新增通用指令钩子 应用_OnPluginCommand（GUI → 控制器 → 节点 → 插件）。
// 本组护栏跑**真实 wasm 产物**，钉住：
//   ① stop 必须真正停止 sqlmapapi（进程层由 app_stop_tool 负责，测试断言结果与状态文件）；
//   ② 在途任务必须计入 Abandoned（进程被杀后结果无法回收，不能永远占着"检测中"）；
//   ③ 待提交队列必须保留（用户随后点重启可继续提交，不丢包）；
//   ④ 不支持的动作必须明确报错，不能假装成功。
// ============================================================

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestSqlmapPluginCommandStop(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	sent := captureTcpSends(t)

	// reportStatus 需要 nodeUuid 非空，否则控制器会按无效上报丢弃
	oldUUID := conf.GConf.UUID
	conf.GConf.UUID = "node-control-test"
	t.Cleanup(func() { conf.GConf.UUID = oldUUID })

	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-stop": {
			"tasks": []any{
				map[string]any{"id": "s1", "url": "http://target/a?id=1", "method": "GET", "started": 1},
			},
			"pending": []any{
				map[string]any{"url": "http://target/a?id=2", "method": "GET", "data": "{}", "attempts": 0},
			},
			"abandoned": 2,
		},
	})
	m := newTestManagerWithRoot(t, root)

	resp, err := m.PluginCommandHook("plugin-sqlmap", "stop", nil)
	if err != nil {
		t.Fatalf("stop 指令执行失败: %v", err)
	}
	if resp["success"] != true {
		t.Fatalf("stop 应返回 success=true，实际: %v", resp)
	}
	if resp["procState"] != "stopped" {
		t.Errorf("stop 后 procState 应为 stopped，实际: %v", resp["procState"])
	}
	if n, _ := resp["running"].(float64); n != 1 {
		t.Errorf("stop 应回报被中断的检测中数量 1，实际: %v", resp["running"])
	}
	if n, _ := resp["pending"].(float64); n != 1 {
		t.Errorf("stop 应回报保留的待提交数量 1，实际: %v", resp["pending"])
	}

	// 状态文件：tasks 清空并计入 abandoned，pending 必须保留
	raw, rerr := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-t-stop.json"))
	if rerr != nil {
		t.Fatalf("读取任务状态失败: %v", rerr)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("解析任务状态失败: %v", err)
	}
	if st["procState"] != "stopped" {
		t.Errorf("状态文件 procState 应为 stopped，实际: %v", st["procState"])
	}
	if n := stateListLen(t, st, "tasks"); n != 0 {
		t.Errorf("停止后 tasks 应清空（结果无法回收），实际仍有 %d 条", n)
	}
	if n := stateListLen(t, st, "pending"); n != 1 {
		t.Errorf("停止后待提交队列必须保留（用户可重启后继续），实际 %d 条", n)
	}
	if n, _ := st["abandoned"].(float64); n != 3 {
		t.Errorf("在途任务应计入 abandoned（原 2 + 本次 1），实际: %v", st["abandoned"])
	}

	// 状态上报：必须有 stopped 快照（GUI 顶部状态灯据此更新）
	last := lastPluginStatusReport(sent)
	if last == nil {
		t.Fatal("停止后没有 PluginStatusReport，GUI 面板不会更新")
	}
	if last["procState"] != "stopped" {
		t.Errorf("状态上报 procState 应为 stopped，实际: %v", last["procState"])
	}
	if n := statusNum(t, last, "running"); n != 0 {
		t.Errorf("停止后上报的检测中应为 0，实际: %v", n)
	}
}

func TestSqlmapPluginCommandRejectsUnknownCommand(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	root := sqlmapPluginDir(t, stub, nil)
	m := newTestManagerWithRoot(t, root)

	resp, err := m.PluginCommandHook("plugin-sqlmap", "reboot", nil)
	if err != nil {
		t.Fatalf("未知指令不应是执行错误（应返回 success=false）：%v", err)
	}
	if resp["success"] == true {
		t.Fatalf("未知指令不应返回成功: %v", resp)
	}
	if msg, _ := resp["error"].(string); msg == "" {
		t.Errorf("未知指令应带明确错误说明，实际: %v", resp)
	}
}

func TestPluginCommandHookUnknownPlugin(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	root := sqlmapPluginDir(t, stub, nil)
	m := newTestManagerWithRoot(t, root)

	if _, err := m.PluginCommandHook("no-such-plugin", "stop", nil); err == nil {
		t.Fatal("不存在的插件应返回错误，而不是静默成功")
	}
}
