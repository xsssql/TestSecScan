package aiFun

// passiveClean_test.go —— AiAgent 侧被动流量缓存释放单元测试（2026-10-09）
//
// 只测 `DropCachedPassiveTraffic` 的匹配与幂等语义（不动网络、不起 goroutine）。
//
// 运行：cd TestSecScanAiAgent && GOWORK=off go test ./aiFun/ -run "PassiveClean|DropCached"

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

func TestDropCachedPassiveTrafficByTaskIde(t *testing.T) {
	old := taskReceiver
	defer func() { taskReceiver = old }()

	r := NewAiTaskReceiver(nil)
	taskReceiver = r

	r.mu.Lock()
	r.currentTask = &conf.AiTaskPayload{
		SessionId:        "s1",
		TaskIde:          "task-A",
		TrafficBatchData: []conf.TrafficPair{{Url: "http://a"}, {Url: "http://b"}},
	}
	r.mu.Unlock()

	r.batchMu.Lock()
	r.pendingBatch["s1"] = []conf.TrafficPair{{Url: "http://pending-1"}}
	r.pendingBatch["s2"] = []conf.TrafficPair{{Url: "http://other-session"}}
	r.batchMu.Unlock()

	// 清"别的任务"：什么都不该动（否则会误伤在途会话）
	if n := DropCachedPassiveTraffic("task-B"); n != 0 {
		t.Fatalf("清其它任务应释放 0 条，实际 %d", n)
	}
	r.mu.Lock()
	kept := len(r.currentTask.TrafficBatchData)
	r.mu.Unlock()
	if kept != 2 {
		t.Fatalf("清其它任务时不应释放当前任务缓存，剩余 %d 条", kept)
	}

	// 清目标任务：currentTask 2 条 + 同会话 pendingBatch 1 条 = 3
	if n := DropCachedPassiveTraffic("task-A"); n != 3 {
		t.Fatalf("应释放 3 条，实际 %d", n)
	}
	r.mu.Lock()
	left := len(r.currentTask.TrafficBatchData)
	r.mu.Unlock()
	if left != 0 {
		t.Fatalf("currentTask 缓存应清空，剩余 %d 条", left)
	}
	r.batchMu.Lock()
	_, s1Still := r.pendingBatch["s1"]
	_, s2Still := r.pendingBatch["s2"]
	r.batchMu.Unlock()
	if s1Still {
		t.Error("该会话的 pendingBatch 应被释放")
	}
	if !s2Still {
		t.Error("其它会话的 pendingBatch 不应被释放（TaskIde 精确匹配时）")
	}

	// 空 TaskIde = 全部释放（超期兜底）
	if n := DropCachedPassiveTraffic(""); n != 1 {
		t.Fatalf("空 TaskIde 应释放剩余 1 条，实际 %d", n)
	}
	// 幂等：再清一次返回 0
	if n := DropCachedPassiveTraffic(""); n != 0 {
		t.Fatalf("重复清理应为 0（幂等），实际 %d", n)
	}
}

func TestDropCachedPassiveTrafficNoReceiver(t *testing.T) {
	old := taskReceiver
	defer func() { taskReceiver = old }()
	taskReceiver = nil
	if n := DropCachedPassiveTraffic("task-A"); n != 0 {
		t.Fatalf("无 receiver 时应安全返回 0，实际 %d", n)
	}
}
