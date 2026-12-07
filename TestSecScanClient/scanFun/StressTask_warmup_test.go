package scanFun

// StressTask_warmup_test.go —— 起压屏障等待期连接预热测试（2026-11-01）：
// 靶站按请求方法区分预热（GET）与正式施压（POST），断言预热请求全部落在
// 起压屏障窗口内（正式施压尚未开始），且预热不影响正式请求的配额执行。

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// TestStressMonitorFirstStepImmediate 起压第一步即生效目标 VU（2026-11-02）：
// 首个 100ms ticker 前 worker 不应空转——超短任务损失可观施压时间。
func TestStressMonitorFirstStepImmediate(t *testing.T) {
	tk := &stressTask{
		baseVUs: 100,
		plan:    conf.StressNodePlan{Conf: conf.StressConf{VUs: 100}},
	}
	tk.ctx = t.Context()
	if !tk.monitorStep(0) {
		t.Fatal("无截止/配额/熔断时 monitorStep 不应返回停止")
	}
	if got := atomic.LoadInt64(&tk.curVUs); got != 100 {
		t.Fatalf("首次 monitorStep 应立即把目标 VU 设为 100，got %d", got)
	}
	if got := atomic.LoadInt64(&tk.curRPS); got != 0 {
		t.Fatalf("TargetRPS=0 时 curRPS 应为 0，got %d", got)
	}
}

func TestStressWarmUpBeforeStart(t *testing.T) {
	var mu sync.Mutex
	var warm, real int64
	var firstWarmAt, firstRealAt time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		mu.Lock()
		if r.Method == http.MethodGet {
			warm++
			if firstWarmAt.IsZero() {
				firstWarmAt = now
			}
		} else {
			real++
			if firstRealAt.IsZero() {
				firstRealAt = now
			}
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	now := time.Now()
	barrier := 1500 // 屏障 1.5s：预热预算 1.4s，正式施压在 1.5s 后才开始
	plan := conf.StressNodePlan{
		TaskIde: "st-warm", NodeUUID: "node-warm",
		Targets: []string{srv.URL + "/warmup"}, VUs: 4, RequestQuota: 10,
		StartAtMs: now.UnixMilli() + int64(barrier), ControllerNowMs: now.UnixMilli(),
		Conf: conf.StressConf{
			LoadMode: conf.StressLoadTotal, VUs: 4, TotalRequests: 10,
			DurationSec: 60, TimeoutMs: 5000, SampleIntervalMs: 500,
			SuccessStatusCodes: "200", Method: http.MethodPost,
		},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}

	oldSend := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jsonCommand1 string, data any) error {
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = oldSend }()

	stressTaskStart(nil, conf.TcpDataType{
		Command2Str:        "stressTaskStart",
		Command4Str:        "gui-warm",
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "stressTaskStart", Data: raw},
	})

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := real >= 10
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if real != 10 {
		t.Fatalf("20s 内正式请求只完成 %d/10", real)
	}
	if warm < 1 {
		t.Fatalf("起压屏障窗口内没有预热请求到达靶站（warm=%d）", warm)
	}
	if warm > 4 {
		t.Errorf("预热请求数 %d 超过 min(maxWorkers,64)=4", warm)
	}
	if !firstRealAt.After(firstWarmAt) {
		t.Errorf("首个正式请求(%v)应晚于首个预热请求(%v)", firstRealAt, firstWarmAt)
	}
	t.Logf("预热 %d 次（首个 %v），正式 %d 次（首个 %v，起压后 %.0fms）",
		warm, firstWarmAt, real, firstRealAt, float64(firstRealAt.Sub(time.UnixMilli(now.UnixMilli())).Milliseconds()))
}
