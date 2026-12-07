package aiAgent

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// blockingReadCloser 模拟"连接已建立但服务端迟迟不发数据"的 SSE 流：Read 一直阻塞直到 Close。
type blockingReadCloser struct{ done chan struct{} }

func newBlockingReadCloser() *blockingReadCloser {
	return &blockingReadCloser{done: make(chan struct{})}
}
func (b *blockingReadCloser) Read([]byte) (int, error) {
	<-b.done
	return 0, io.EOF
}
func (b *blockingReadCloser) Close() error {
	select {
	case <-b.done:
	default:
		close(b.done)
	}
	return nil
}

// TestIdleGuardReaderStalled 流长时间无数据必须被判定为空闲超时（而不是挂到会话总超时）。
// 场景来源：会话 ais-dc5c273a 第一次 LLM 调用 14 分钟无数据 → 会话 900s 总超时报废。
func TestIdleGuardReaderStalled(t *testing.T) {
	body := newBlockingReadCloser()
	g := newIdleGuardReader(body, 80*time.Millisecond)
	defer g.Stop()

	start := time.Now()
	_, err := g.Read(make([]byte, 16))
	if !errors.Is(err, errStreamIdle) {
		t.Fatalf("期望 errStreamIdle，实际 %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("空闲检测太慢: %v", elapsed)
	}
}

// TestIdleGuardReaderFlowing 有数据流动时不应误报空闲超时。
func TestIdleGuardReaderFlowing(t *testing.T) {
	g := newIdleGuardReader(io.NopCloser(strings.NewReader("data: hello\n\n")), 200*time.Millisecond)
	defer g.Stop()
	buf := make([]byte, 64)
	n, err := g.Read(buf)
	if n == 0 {
		t.Fatalf("应读到数据，实际 n=0 err=%v", err)
	}
	if errors.Is(err, errStreamIdle) {
		t.Fatal("有数据到达不应判定空闲超时")
	}
}

// TestIsRetryableStreamErr 重试判定：流空闲/读超时/连接异常可重试；业务错误/会话取消不重试。
func TestIsRetryableStreamErr(t *testing.T) {
	retryable := []error{
		errStreamIdle,
		errors.New("LLM 流读取失败: unexpected EOF"),
		errors.New("read on closed response body"),
		errors.New("connection reset by peer"),
	}
	for _, e := range retryable {
		if !isRetryableStreamErr(e) {
			t.Errorf("应可重试: %v", e)
		}
	}
	for _, e := range []error{nil, errors.New("LLM 业务错误: invalid api key"), errors.New("400 Bad Request")} {
		if isRetryableStreamErr(e) {
			t.Errorf("不应重试: %v", e)
		}
	}
}

// TestIsBlankBrowserPage 空白页判定（截图/取文本/JS 前的守卫依据）。
func TestIsBlankBrowserPage(t *testing.T) {
	blank := []string{"", "   ", "about:blank", "about:srcdoc", "chrome://newtab/", "devtools://x"}
	for _, u := range blank {
		if !isBlankBrowserPage(u) {
			t.Errorf("%q 应判定为空白页", u)
		}
	}
	real := []string{"http://10.0.0.1:811/index.php", "https://example.com/a?b=1", "HTTP://X/"}
	for _, u := range real {
		if isBlankBrowserPage(u) {
			t.Errorf("%q 不应判定为空白页", u)
		}
	}
}
