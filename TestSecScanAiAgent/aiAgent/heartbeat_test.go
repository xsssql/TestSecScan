package aiAgent

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

type mockSampler struct {
	cpu, mem    float64
	used, total int64
	err         error
	callCount   atomic.Int32
}

func (m *mockSampler) Sample() (float64, float64, int64, int64, error) {
	m.callCount.Add(1)
	return m.cpu, m.mem, m.used, m.total, m.err
}

// TestStartHeartbeatSendsReportsAtInterval 验证 StartHeartbeat 按周期上报
func TestStartHeartbeatSendsReportsAtInterval(t *testing.T) {
	ms := &mockSampler{cpu: 30.0, mem: 40.0, used: 100, total: 200}

	// 替换 sendHeartbeatFn 捕获数据
	var mu sync.Mutex
	var got []conf.AiHeartbeatReport
	origSend := sendHeartbeatFn
	sendHeartbeatFn = func(r conf.AiHeartbeatReport) {
		mu.Lock()
		got = append(got, r)
		mu.Unlock()
	}
	defer func() { sendHeartbeatFn = origSend }()

	// mock Manager stats
	origStats := getManagerStats
	getManagerStats = func() (int, int) { return 2, 7 }
	defer func() { getManagerStats = origStats }()

	stop := StartHeartbeat("ai-test", "node1", 50*time.Millisecond, ms)
	defer stop()

	time.Sleep(180 * time.Millisecond) // 期望至少 2-3 次
	mu.Lock()
	count := len(got)
	first := conf.AiHeartbeatReport{}
	if count > 0 {
		first = got[0]
	}
	mu.Unlock()

	if count < 2 {
		t.Fatalf("心跳发送次数不足: %d", count)
	}
	if first.NodeUUID != "ai-test" {
		t.Fatalf("首条 NodeUUID 错误: %s", first.NodeUUID)
	}
	if first.NodeName != "node1" {
		t.Fatalf("首条 NodeName 错误: %s", first.NodeName)
	}
	if first.CpuPercent != 30.0 {
		t.Fatalf("首条 CpuPercent 错误: %f", first.CpuPercent)
	}
	if first.RunningTasks != 2 || first.TotalTasks != 7 {
		t.Fatalf("首条 RunningTasks/TotalTasks 错误: %d/%d", first.RunningTasks, first.TotalTasks)
	}
	if first.SentAt == 0 {
		t.Fatalf("SentAt 应被填充")
	}
	if first.AgentVersion != agentVersion {
		t.Fatalf("AgentVersion 错误: %s", first.AgentVersion)
	}
	if ms.callCount.Load() < 2 {
		t.Fatalf("sampler 未被调用足够次数: %d", ms.callCount.Load())
	}
}

// TestStartHeartbeatStopReleasesGoroutine 验证 stop 函数幂等
func TestStartHeartbeatStopReleasesGoroutine(t *testing.T) {
	ms := &mockSampler{cpu: 0, mem: 0, used: 0, total: 0}
	stop := StartHeartbeat("ai-x", "n", 10*time.Millisecond, ms)
	stop()
	stop() // 多次调用 stop 不应 panic
	time.Sleep(20 * time.Millisecond)
}

// TestStartHeartbeatIgnoresSampleError 验证 Sample 失败不发送
func TestStartHeartbeatIgnoresSampleError(t *testing.T) {
	ms := &mockSampler{err: errMock}
	var got atomic.Int32
	origSend := sendHeartbeatFn
	sendHeartbeatFn = func(r conf.AiHeartbeatReport) { got.Add(1) }
	defer func() { sendHeartbeatFn = origSend }()

	stop := StartHeartbeat("ai-err", "n", 30*time.Millisecond, ms)
	defer stop()
	time.Sleep(120 * time.Millisecond)
	if got.Load() != 0 {
		t.Fatalf("采样失败时不应发送心跳，实际: %d", got.Load())
	}
}

var errMock = &mockErr{}

type mockErr struct{}

func (e *mockErr) Error() string { return "mock sampler error" }

// TestStartHeartbeatSendsFirstImmediately 验证启动立即发一次（不等首个 interval）
func TestStartHeartbeatSendsFirstImmediately(t *testing.T) {
	ms := &mockSampler{cpu: 1.0, mem: 2.0, used: 3, total: 4}
	var got atomic.Int32
	origSend := sendHeartbeatFn
	sendHeartbeatFn = func(r conf.AiHeartbeatReport) { got.Add(1) }
	defer func() { sendHeartbeatFn = origSend }()

	stop := StartHeartbeat("ai-immediate", "n", 1*time.Hour, ms)
	defer stop()
	time.Sleep(50 * time.Millisecond)
	if got.Load() < 1 {
		t.Fatalf("启动应立即发一次，实际: %d", got.Load())
	}
}
