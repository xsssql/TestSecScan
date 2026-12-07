package scanFun

// ============================================================================
// StressTask_e2e_test.go —— 压测节点引擎端到端测试（2026-10-30）
// ============================================================================
// 真实 httptest 靶站 + 替换 conf.Call.SendTcpDataJson 收集指标帧：
// 验证「启动 → 并发施压 → 每秒/最终帧 → 配额停止」整条链路。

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

func TestStressTaskE2EQuotaStops(t *testing.T) {
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	now := time.Now().UnixMilli()
	plan := conf.StressNodePlan{
		TaskIde: "st-e2e", NodeUUID: "node-e2e",
		Targets: []string{srv.URL}, VUs: 4, RequestQuota: 20,
		StartAtMs: now, ControllerNowMs: now,
		Conf: conf.StressConf{
			LoadMode: conf.StressLoadTotal, VUs: 4, TotalRequests: 20,
			DurationSec: 5, TimeoutMs: 1000, SampleIntervalMs: 500,
			SuccessStatusCodes: "200", Method: "GET",
		},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var frames []conf.StressMetricsFrame
	oldSend := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jsonCommand1 string, data any) error {
		if f, ok := data.(*conf.StressMetricsFrame); ok && f != nil {
			mu.Lock()
			frames = append(frames, *f)
			mu.Unlock()
		}
		return nil
	}
	defer func() { conf.Call.SendTcpDataJson = oldSend }()

	stressTaskStart(nil, conf.TcpDataType{
		Command2Str:        "stressTaskStart",
		Command4Str:        "gui-e2e",
		JsonCommandAndData: conf.JsonCommandAndData{CommandA: "stressTaskStart", Data: raw},
	})

	deadline := time.Now().Add(15 * time.Second)
	var final *conf.StressMetricsFrame
	for time.Now().Before(deadline) {
		mu.Lock()
		for i := range frames {
			if frames[i].Finished {
				f := frames[i]
				final = &f
				break
			}
		}
		mu.Unlock()
		if final != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if final == nil {
		t.Fatalf("15s 内未收到结束帧；已收帧数=%d", len(frames))
	}
	if !final.Stopped {
		t.Errorf("配额用尽应标记 Stopped=true")
	}
	if final.TotalSent != 20 {
		t.Errorf("配额 20，实际发送 %d", final.TotalSent)
	}
	if final.TotalSuccess != 20 {
		t.Errorf("靶站全 200，成功应为 20，实际 %d", final.TotalSuccess)
	}
	if got := atomic.LoadInt64(&hits); got != 20 {
		t.Errorf("靶站实际收到 %d 次请求，期望 20", got)
	}
	if final.Phase == "" {
		t.Errorf("结束帧缺少阶段标识")
	}
	// 至少应有一帧带状态码统计
	hasStatus := false
	mu.Lock()
	for _, f := range frames {
		if len(f.CumStatusCodes) > 0 {
			hasStatus = true
			break
		}
	}
	mu.Unlock()
	if !hasStatus {
		t.Errorf("指标帧缺少累计状态码统计")
	}
	// 注册表应清理
	stressTaskRegistry.Lock()
	_, still := stressTaskRegistry.m["st-e2e"]
	stressTaskRegistry.Unlock()
	if still {
		t.Errorf("任务结束后注册表未清理")
	}
}
