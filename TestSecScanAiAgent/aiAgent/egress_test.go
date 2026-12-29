package aiAgent

import (
	conf "github.com/AiAgent/confType"
	"net/http"
	"os"
	"testing"
	"time"
)

func withEnv(t *testing.T, k, v string) {
	t.Helper()
	old, had := os.LookupEnv(k)
	os.Setenv(k, v)
	t.Cleanup(func() {
		if had {
			os.Setenv(k, old)
		} else {
			os.Unsetenv(k)
		}
	})
}

func resetEgress() {
	egressMu.Lock()
	egressHosts = map[string]*egressHost{}
	egressGlobal = nil
	egressMu.Unlock()
}

// R8：出站节流
func TestEgressOffByDefault(t *testing.T) {
	t.Setenv(envEgressMode, "")
	if egressEnabled() {
		t.Fatal("默认应为 off")
	}
	s := &Session{}
	if r := s.egressAcquire("http://10.0.0.1/"); r != nil {
		t.Fatal("off 档不应限速")
	}
}

func TestEgressTokenBucketAndBackoff(t *testing.T) {
	t.Setenv(envEgressMode, "balanced")
	resetEgress()
	p, _, ok := egressProfileNow()
	if !ok {
		t.Fatal("balanced 档应可用")
	}
	h := &egressHost{}
	now := time.Now()
	for i := 0; i < p.burst; i++ {
		if d := h.take(now, p); d != 0 {
			t.Fatalf("突发额度内的第 %d 个请求不应等待：%v", i, d)
		}
	}
	if d := h.take(now, p); d <= 0 || d > time.Second {
		t.Fatalf("超出突发后应等待约 1/rate：%v", d)
	}
	// 补充令牌
	if d := h.take(now.Add(2*time.Second), p); d != 0 {
		t.Fatalf("间隔足够后应立刻取到令牌：%v", d)
	}

	s := &Session{}
	s.egressObserve("http://a.example/x", http.StatusOK, nil)
	s.egressObserve("http://a.example/x", http.StatusTooManyRequests, map[string][]string{"Retry-After": {"7"}})
	egressMu.Lock()
	until := egressHosts["a.example"].backoff
	egressMu.Unlock()
	if d := time.Until(until); d < 5*time.Second || d > 8*time.Second {
		t.Fatalf("应按 Retry-After 退避约 7s，实际 %v", d)
	}
	s.egressObserve("http://b.example/", http.StatusServiceUnavailable, nil)
	egressMu.Lock()
	until = egressHosts["b.example"].backoff
	egressMu.Unlock()
	if d := time.Until(until); d < 3*time.Second || d > 6*time.Second {
		t.Fatalf("无 Retry-After 应默认退避 5s，实际 %v", d)
	}
}

func TestAssessmentUserAgent(t *testing.T) {
	os.Unsetenv("TSS_AI_ASSESS_UA")
	if assessmentUserAgent("task-1") != defaultUserAgent() {
		t.Fatal("默认不应改变 UA")
	}
	t.Setenv("TSS_AI_ASSESS_UA", "1")
	if got := assessmentUserAgent("task-1"); got != "TestSecScan-Assessment/"+conf.Version+" (engagement=task-1)" {
		t.Fatalf("评估 UA 不符：%s", got)
	}
	if assessmentUserAgent("") != defaultUserAgent() {
		t.Fatal("无任务 ID 时回落默认 UA")
	}
}
