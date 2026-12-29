package aiAgent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// R9：LLM 熔断与故障转移
func sseServer(t *testing.T, text string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"" + text + "\"}}]}\n\ndata: [DONE]\n\n"))
	}))
}

func statusServer(t *testing.T, code int, body string, hits *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			*hits++
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
}

func cfgOf(url, model string) conf.AiProviderConfig {
	return conf.AiProviderConfig{BaseUrl: url, Model: model, ApiKey: "k"}
}

func withFailoverEnv(t *testing.T, on bool) {
	t.Helper()
	old, had := os.LookupEnv(envLLMFailover)
	if on {
		os.Setenv(envLLMFailover, "1")
	} else {
		os.Unsetenv(envLLMFailover)
	}
	t.Cleanup(func() {
		if had {
			os.Setenv(envLLMFailover, old)
		} else {
			os.Unsetenv(envLLMFailover)
		}
	})
}

func TestLLMClassifyStatus(t *testing.T) {
	cases := []struct {
		code int
		body string
		want llmFailKind
	}{
		{400, `{"error":{"code":"content_policy_violation"}}`, llmFailRefusal},
		{400, `{"error":{"message":"messages.2.role invalid"}}`, llmFailNoSwitch},
		{401, "unauthorized", llmFailHard},
		{404, "model not found", llmFailHard},
		{429, `{"error":{"code":"insufficient_quota"}}`, llmFailHard},
		{429, `{"error":{"code":"RATE_LIMITED"}}`, llmFailSoft},
		{503, "overloaded", llmFailSoft},
		{408, "", llmFailNoSwitch},
	}
	for _, c := range cases {
		if got := llmClassifyStatus(c.code, c.body); got != c.want {
			t.Errorf("classify(%d,%s)=%v want %v", c.code, c.body, got, c.want)
		}
	}
	if llmClassifyFailure(fmt.Errorf("LLM 请求失败: %w", &llmNetError{err: errors.New("dial")})) != llmFailSoft {
		t.Error("网络错误应为软失败")
	}
	if llmClassifyFailure(errLLMConfigIncomplete) != llmFailNone {
		t.Error("未知错误不计入熔断")
	}
	se := &llmStatusError{Code: 429, Body: strings.Repeat("x", 1000)}
	if len(se.Error()) > 600 || !strings.HasPrefix(se.Error(), "LLM 返回 HTTP 429: ") {
		t.Errorf("错误文案应保持原格式并截断：%d", len(se.Error()))
	}
}

func TestLLMBreakerLadder(t *testing.T) {
	cfg := cfgOf("http://a", "m")
	for i := 1; i < 3; i++ {
		if llmBreakerRecord(cfg, llmFailHard) || llmBreakerRecord(cfg, llmFailRefusal) {
			t.Error("硬失败/内容拒绝不应计入熔断")
		}
		if llmBreakerRecord(cfg, llmFailSoft) {
			t.Errorf("第 %d 次软失败不应熔断", i)
		}
	}
	if !llmBreakerRecord(cfg, llmFailSoft) || !llmBreakerOpen(cfg) {
		t.Fatal("第 3 次软失败应熔断")
	}
	e := llmBreakerMap[llmEndpointKey(cfg)]
	if d := time.Until(e.openUntil); d > llmBreakerLadder[0] || d < llmBreakerLadder[0]-time.Minute {
		t.Fatalf("首次熔断应为 1 分钟档，实际 %v", d)
	}
	// 第二次熔断升到 5 分钟档
	for i := 0; i < 3; i++ {
		llmBreakerRecord(cfg, llmFailSoft)
	}
	if d := time.Until(e.openUntil); d <= llmBreakerLadder[0] {
		t.Fatalf("再次熔断应升档到 5 分钟，实际 %v", d)
	}
	llmBreakerSuccess(cfg)
	if llmBreakerOpen(cfg) {
		t.Fatal("成功后应清除熔断")
	}
}

func TestLLMFailoverChain(t *testing.T) {
	cfg := cfgOf("http://a", "m")
	cfg.Fallbacks = []conf.AiProviderConfig{cfgOf("http://a", "m"), {Model: "x"}, cfgOf("http://b", "f1"), cfgOf("http://c", "f2"), cfgOf("http://d", "f3")}
	withFailoverEnv(t, false)
	if n := len(llmFailoverChain(cfg)); n != 1 {
		t.Fatalf("未开启时只含主模型，实际 %d", n)
	}
	if llmPromptCacheKey("task1") != "" {
		t.Fatal("未开启时不应带 prompt_cache_key")
	}
	withFailoverEnv(t, true)
	chain := llmFailoverChain(cfg)
	if len(chain) != 3 || chain[1].Model != "f1" || chain[2].Model != "f2" {
		t.Fatalf("应为主模型 + 最多 2 个有效备用：%+v", chain)
	}
	if len(llmPromptCacheKey("task1")) != 64 || llmPromptCacheKey("") != "" {
		t.Fatal("开启时 prompt_cache_key 应为会话 ID 的 SHA-256")
	}
}

func TestLLMChatFailoverOn401(t *testing.T) {
	var hits int32
	primary := statusServer(t, http.StatusUnauthorized, "bad key", &hits)
	backup := sseServer(t, "来自备用模型")
	defer primary.Close()
	defer backup.Close()
	cfg := cfgOf(primary.URL, "p")
	cfg.Fallbacks = []conf.AiProviderConfig{cfgOf(backup.URL, "b")}
	withFailoverEnv(t, true)

	msg, _, err := newLLMClientFor("task-failover").Chat(newTestCtx(t), cfg, []chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil || msg.Content != "来自备用模型" {
		t.Fatalf("401 应切换备用模型：err=%v content=%q", err, msg.Content)
	}
	if hits != 1 {
		t.Fatalf("401 不应原地重试，主模型应只被调用 1 次，实际 %d", hits)
	}
	if llmBreakerOpen(cfg) {
		t.Fatal("鉴权失败不应计入熔断")
	}
}

func TestLLMChatFailoverSkipsOpenBreakerAndRespectsCancel(t *testing.T) {
	primary := statusServer(t, http.StatusOK, "", nil) // 不应被调用
	backup := sseServer(t, "backup")
	defer primary.Close()
	defer backup.Close()
	cfg := cfgOf(primary.URL, "p-open")
	cfg.Fallbacks = []conf.AiProviderConfig{cfgOf(backup.URL, "b")}
	withFailoverEnv(t, true)
	for i := 0; i < 3; i++ {
		llmBreakerRecord(cfg, llmFailSoft)
	}
	defer llmBreakerSuccess(cfg)
	msg, _, err := newLLMClient().Chat(newTestCtx(t), cfg, []chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil || msg.Content != "backup" {
		t.Fatalf("熔断中的主模型应被跳过：err=%v content=%q", err, msg.Content)
	}

	// 调用方取消：不转移（备用模型再好也不切）
	canceled, cancel := context.WithCancel(newTestCtx(t))
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		w.WriteHeader(http.StatusUnauthorized) // sendWithRetry 对 401 不重试，直接返回
	}))
	defer slow.Close()
	c2 := cfgOf(slow.URL, "p-cancel")
	c2.Fallbacks = []conf.AiProviderConfig{cfgOf(backup.URL, "b")}
	_, _, err = newLLMClient().Chat(canceled, c2, []chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("调用方取消应直接返回取消错误：%v", err)
	}
}

func TestLLMChatFailoverOffByDefault(t *testing.T) {
	primary := statusServer(t, http.StatusUnauthorized, "bad key", nil)
	backup := sseServer(t, "backup")
	defer primary.Close()
	defer backup.Close()
	cfg := cfgOf(primary.URL, "p")
	cfg.Fallbacks = []conf.AiProviderConfig{cfgOf(backup.URL, "b")}
	withFailoverEnv(t, false)
	_, _, err := newLLMClient().Chat(newTestCtx(t), cfg, []chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	var se *llmStatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("未开启时不应转移，应返回主模型的 401：%v", err)
	}
}
