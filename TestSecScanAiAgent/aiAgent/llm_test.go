package aiAgent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	conf "github.com/AiAgent/confType"
)

func TestBuildLLMHeaders(t *testing.T) {
	withKey := buildLLMHeaders(conf.AiProviderConfig{ApiKey: "sk-1"})
	if withKey != "Content-Type: application/json\nAuthorization: Bearer sk-1" {
		t.Fatalf("buildLLMHeaders(带Key) = %q", withKey)
	}
	noKey := buildLLMHeaders(conf.AiProviderConfig{})
	if noKey != "Content-Type: application/json" {
		t.Fatalf("buildLLMHeaders(无Key) = %q", noKey)
	}
}

func TestLLMChatViaMockServer(t *testing.T) {
	var gotAuth string
	// 2026-09-05：Chat 已改流式（stream=true + SSE），mock 服务端需按 SSE 分块回包
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		chunks := []string{
			`{"choices":[{"delta":{"content":"ok-"}}]}`,
			`{"choices":[{"delta":{"content":"answer"}}],"usage":{"total_tokens":42}}`,
			`[DONE]`,
		}
		for _, c := range chunks {
			_, _ = w.Write([]byte("data: " + c + "\n\n"))
			fl.Flush()
		}
	}))
	defer ts.Close()

	var deltas string
	c := newLLMClient()
	msg, tokens, err := c.Chat(context.Background(),
		conf.AiProviderConfig{BaseUrl: ts.URL, Model: "test-model", ApiKey: "sk-1"},
		[]chatMessage{{Role: "user", Content: "hi"}}, nil,
		func(d string) { deltas += d }, nil)
	if err != nil {
		t.Fatalf("Chat 失败: %v", err)
	}
	if msg.Content != "ok-answer" || tokens != 42 {
		t.Fatalf("msg=%+v tokens=%d", msg, tokens)
	}
	// 2026-09-11 Role 修复回归：返回的 assistant 消息必须带 Role，
	// 否则该消息入历史后下一轮请求会触发服务商 400「messages.N.role 取值无效」
	if msg.Role != "assistant" {
		t.Fatalf("返回消息 Role = %q, 期望 assistant", msg.Role)
	}
	if deltas != "ok-answer" {
		t.Fatalf("流式增量拼装错误: %q", deltas)
	}
	if gotAuth != "Bearer sk-1" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
}

// TestLLMChatRetryOn429 429 限流自动重试回归（2026-09-11）：
// 首次请求返回 429（带 data.retryAfterSeconds），第二次才成功——Chat 应自动退避重试并成功，
// 不再把限流当终态错误导致会话失败。
func TestLLMChatRetryOn429(t *testing.T) {
	calls := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":"RATE_LIMITED","message":"请求过于频繁","data":{"limit":20,"retryAfterSeconds":0}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		for _, c := range []string{
			`{"choices":[{"delta":{"content":"recovered"}}]}`,
			`[DONE]`,
		} {
			_, _ = w.Write([]byte("data: " + c + "\n\n"))
			fl.Flush()
		}
	}))
	defer ts.Close()

	c := newLLMClient()
	msg, _, err := c.Chat(context.Background(),
		conf.AiProviderConfig{BaseUrl: ts.URL, Model: "test-model"},
		[]chatMessage{{Role: "user", Content: "hi"}}, nil, nil, nil)
	if err != nil {
		t.Fatalf("429 后 Chat 未自动重试成功: %v", err)
	}
	if msg.Content != "recovered" || msg.Role != "assistant" {
		t.Fatalf("msg=%+v", msg)
	}
	if calls != 2 {
		t.Fatalf("服务端应被调用 2 次，实际 %d", calls)
	}
}

// TestParseRetryAfterSeconds 限流建议等待秒数解析（顶层/嵌套 data 两种格式）
func TestParseRetryAfterSeconds(t *testing.T) {
	if got := parseRetryAfterSeconds(`{"data":{"retryAfterSeconds":5}}`); got != 5 {
		t.Fatalf("嵌套格式解析 = %d", got)
	}
	if got := parseRetryAfterSeconds(`{"retryAfterSeconds":7}`); got != 7 {
		t.Fatalf("顶层格式解析 = %d", got)
	}
	if got := parseRetryAfterSeconds(`{"code":"RATE_LIMITED"}`); got != 0 {
		t.Fatalf("无字段解析 = %d", got)
	}
	if got := parseRetryAfterSeconds(`not-json`); got != 0 {
		t.Fatalf("非法 JSON 解析 = %d", got)
	}
}
