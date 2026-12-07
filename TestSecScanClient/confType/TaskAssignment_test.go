package confType

// TaskAssignment_test.go —— "同一份分配只跑一遍"的去重护栏（2026-10-15）
//
// 背景见 TaskAssignment.go 文件头：控制器在节点上报完成前会把同一份分配重复下发
// （实测同一任务、同一批 3801 个 POC 连发 3 次），节点三份并发扫描 ⇒ 用户看到
// "GUI 已显示扫描完成、节点还在疯狂打印日志 2.5 分钟"。
//
// 本文件钉死三件事：
//  1. 同一份分配（任务+批次+POC+数据包全同）算同一个键 ⇒ 会被判为重复；
//  2. **任何一处不同就是另一份分配**（补扫、增量、多节点分片、任务再次扫描）⇒ 不能被误判为重复；
//  3. 生命周期：登记 → 在飞 → 清除，清除后同一份可以再跑（顺序重跑不受影响）。

import "testing"

func baseAssign() NewWebScanTaskConfig {
	return NewWebScanTaskConfig{
		TaskIde:                   "t-abc",
		TaskName:                  "测试",
		ScanBatch:                 "b-1",
		SelectedVulnIds:           []string{"vuln-1", "vuln-2", "vuln-3"},
		HttpSelectedScanUrlRowIde: []string{"capHttp-1", "capHttp-2"},
		WsSelectedScanUrlRowIde:   []string{"capWs-1"},
		SSESelectedScanUrlRowIde:  []string{"capSse-1"},
	}
}

func TestTaskAssignmentKeyStableAndSensitive(t *testing.T) {
	base := baseAssign()
	key := TaskAssignmentKey(base)
	if key == "" {
		t.Fatal("键不应为空")
	}
	// 同样的分配 → 同样的键（顺序一致时）
	if again := TaskAssignmentKey(baseAssign()); again != key {
		t.Fatalf("同一份分配两次计算应一致: %s vs %s", key, again)
	}

	// 任何一处不同 → 不同的键（否则会把"补扫/换一批包"误判为重复而不再扫描）
	cases := map[string]func(*NewWebScanTaskConfig){
		"任务号不同":   func(c *NewWebScanTaskConfig) { c.TaskIde = "t-other" },
		"批次不同":    func(c *NewWebScanTaskConfig) { c.ScanBatch = "b-2" },
		"POC 少一个": func(c *NewWebScanTaskConfig) { c.SelectedVulnIds = c.SelectedVulnIds[:2] },
		"POC 多一个": func(c *NewWebScanTaskConfig) {
			c.SelectedVulnIds = append(c.SelectedVulnIds, "vuln-4")
		},
		"数据包不同":   func(c *NewWebScanTaskConfig) { c.HttpSelectedScanUrlRowIde = []string{"capHttp-3"} },
		"WS 包不同":  func(c *NewWebScanTaskConfig) { c.WsSelectedScanUrlRowIde = nil },
		"SSE 包不同": func(c *NewWebScanTaskConfig) { c.SSESelectedScanUrlRowIde = []string{"capSse-2"} },
	}
	for name, mutate := range cases {
		cfg := baseAssign()
		mutate(&cfg)
		if got := TaskAssignmentKey(cfg); got == key {
			t.Errorf("[%s] 分配指纹应当不同，实际相同（会把另一份分配误判为重复）", name)
		}
	}
}

func TestTaskAssignmentInFlightLifecycle(t *testing.T) {
	cfg := baseAssign()
	key := TaskAssignmentKey(cfg)

	if TaskAssignmentInFlight(key) {
		t.Fatal("未登记时不应判为在飞")
	}
	MarkTaskAssignmentInFlight(key)
	if !TaskAssignmentInFlight(key) {
		t.Fatal("登记后应判为在飞（重复下发被忽略的依据）")
	}
	ClearTaskAssignmentInFlight(key)
	if TaskAssignmentInFlight(key) {
		t.Fatal("清除后同一份分配应可再次执行（顺序重跑不能被永久忽略）")
	}

	// 空键不参与（避免"字段全空的任务"互相判重）
	if TaskAssignmentInFlight("") {
		t.Fatal("空键不应判为在飞")
	}
	MarkTaskAssignmentInFlight("")
	if TaskAssignmentInFlight("") {
		t.Fatal("空键不应被登记")
	}
}
