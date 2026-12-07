package wasmApp

// ============================================================
// plugin-sqlmap 运行状态计数护栏（2026-10-21）
//
// 用户报障（现场 `CtlConfig/pluginStatus.json` 快照）：
//
//	顶层 data: submitted=0 done=0 findings=0 running=2 recent=[一堆 succeeded]
//	同一条快照的 data.task: submitted=63 done=61 findings=9
//
// 根因：顶层「累计提交/已完成/发现注入」只取了 `data/sqlmap-totals.json`（历史已收口任务），
// 而 totals **只在任务 close 阶段累加** ⇒ 任务运行中这三个数恒为 0；「检测中」取的是本任务
// `tasks` 长度，所以只有它先动。这与「最近任务」里已有多条 succeeded 自相矛盾。
//
// 本护栏跑**真实 wasm 产物**，钉住两件事：
//   ① 运行中（drain 阶段）上报的累计 = 历史 totals + 本任务实时量；
//   ② 收口（close 阶段）先把本任务并入 totals 之前就上报，绝不重复计数。
// ============================================================

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// writeSqlmapTotals 预置节点级历史累计（data/sqlmap-totals.json，跨任务、收口不清）
func writeSqlmapTotals(t *testing.T, root string, totals map[string]any) {
	t.Helper()
	p := filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-totals.json")
	b, err := json.Marshal(totals)
	if err != nil {
		t.Fatalf("序列化累计统计失败: %v", err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatalf("写累计统计失败（%s）: %v", p, err)
	}
}

// lastPluginStatusReport 取最后一次插件状态上报的 data 体（无上报返回 nil）
func lastPluginStatusReport(sent *[]map[string]any) map[string]any {
	var last map[string]any
	for _, s := range *sent {
		if s["__commandA"] != "PluginStatusReport" {
			continue
		}
		if d, ok := s["data"].(map[string]any); ok {
			last = d
		}
	}
	return last
}

func statusNum(t *testing.T, data map[string]any, key string) float64 {
	t.Helper()
	v, ok := data[key].(float64)
	if !ok {
		t.Fatalf("状态上报缺少数值字段 %q（实际: %v）", key, data)
	}
	return v
}

// ① 运行中：顶层累计必须包含本任务实时量（历史 totals + st.*），而不是只报 totals。
func TestSqlmapStatusLiveCountersWhileRunning(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	// 上报要求 pluginId + nodeUuid 都非空（fetchNodeInfo）；测试环境节点 UUID 默认为空。
	oldUUID := conf.GConf.UUID
	conf.GConf.UUID = "node-status-test"
	t.Cleanup(func() { conf.GConf.UUID = oldUUID })

	// 本任务已提交 63 / 完成 61 / 发现 9（现场数字）；历史已收口任务另有 10/7/3。
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-live": {"submitted": 63, "done": 61, "findings": 9},
	})
	writeSqlmapTotals(t, root, map[string]any{
		"submitted": 10, "done": 7, "findings": 3, "failed": 0, "tasks": 2,
	})

	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	// drain 阶段：无待提交、无在途任务 ⇒ 只上报、不改文件（force=true 不会被 3 秒节流吞掉）
	req, _ := json.Marshal(map[string]any{"taskIde": "t-live", "cancelled": false, "phase": "drain"})
	if _, err := m.invoke(m.Plugins()[0], HookTaskEnd, req); err != nil {
		t.Fatalf("收口 drain 调用失败: %v", err)
	}

	data := lastPluginStatusReport(sent)
	if data == nil {
		t.Fatalf("没有收到 PluginStatusReport（节点 UUID 可能为空或 pluginId 缺失）。上报报文: %v", *sent)
	}
	if got := statusNum(t, data, "submitted"); got != 73 {
		t.Errorf("运行中「累计提交」= %v，期望 73（历史 10 + 本任务 63）—— "+
			"只报 totals 会让任务运行中的面板恒为 0（用户报障）", got)
	}
	if got := statusNum(t, data, "done"); got != 68 {
		t.Errorf("运行中「已完成」= %v，期望 68（历史 7 + 本任务 61）", got)
	}
	if got := statusNum(t, data, "findings"); got != 12 {
		t.Errorf("运行中「发现注入」= %v，期望 12（历史 3 + 本任务 9）", got)
	}
	// 历史累计单独一份，便于区分"本次/历史"
	totals, ok := data["totals"].(map[string]any)
	if !ok {
		t.Fatalf("状态上报缺少 totals 子对象（历史累计）: %v", data)
	}
	if got := statusNum(t, totals, "submitted"); got != 10 {
		t.Errorf("totals.submitted = %v，期望 10（只含历史已收口任务）", got)
	}
}

// ② 收口：先上报（旧 totals + 本任务）再把本任务并入 totals —— 上报值等于并入后的累计值，
//
//	不得因为"已并入 + 又加一次 st.*"而翻倍。
func TestSqlmapStatusCloseDoesNotDoubleCount(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	oldUUID := conf.GConf.UUID
	conf.GConf.UUID = "node-status-test"
	t.Cleanup(func() { conf.GConf.UUID = oldUUID })

	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-close": {"submitted": 3, "done": 2, "findings": 1},
	})
	writeSqlmapTotals(t, root, map[string]any{
		"submitted": 10, "done": 7, "findings": 3, "failed": 0, "tasks": 2,
	})

	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	req, _ := json.Marshal(map[string]any{"taskIde": "t-close", "cancelled": false, "phase": "close"})
	if _, err := m.invoke(m.Plugins()[0], HookTaskEnd, req); err != nil {
		t.Fatalf("收口 close 调用失败: %v", err)
	}

	data := lastPluginStatusReport(sent)
	if data == nil {
		t.Fatalf("收口没有收到 PluginStatusReport。上报报文: %v", *sent)
	}
	if got := statusNum(t, data, "submitted"); got != 13 {
		t.Errorf("收口上报的「累计提交」= %v，期望 13（10 + 3）；若为 16 说明重复计数", got)
	}
	if got := statusNum(t, data, "done"); got != 9 {
		t.Errorf("收口上报的「已完成」= %v，期望 9（7 + 2）", got)
	}
	if got := statusNum(t, data, "findings"); got != 4 {
		t.Errorf("收口上报的「发现注入」= %v，期望 4（3 + 1）", got)
	}

	// 落盘的历史累计同样必须是 13/9/4（且任务数 +1），不能与上报值不一致
	b, err := os.ReadFile(filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-totals.json"))
	if err != nil {
		t.Fatalf("收口后累计统计文件不存在: %v", err)
	}
	var tot map[string]any
	if err := json.Unmarshal(b, &tot); err != nil {
		t.Fatalf("累计统计不是合法 JSON: %v", err)
	}
	if got := statusNum(t, tot, "submitted"); got != 13 {
		t.Errorf("落盘 totals.submitted = %v，期望 13", got)
	}
	if got := statusNum(t, tot, "done"); got != 9 {
		t.Errorf("落盘 totals.done = %v，期望 9", got)
	}
	if got := statusNum(t, tot, "tasks"); got != 3 {
		t.Errorf("落盘 totals.tasks = %v，期望 3（原 2 + 本次收口）", got)
	}
}
