package helper

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// TestReaderToBufferCapped 响应侧流式转发 + 截断捕获的读取语义（2026-11-12，PATCH.md #9）：
//   - 未达上限：全量缓冲（body 已到 EOF），stream 为 nil；
//   - 达到上限：返回前缀 + 「前缀+剩余流」拼接 Reader（流式转发首字节立即可发，
//     且转发出的完整字节 == 原始输入）。
func TestReaderToBufferCapped(t *testing.T) {
	// ① 小于上限：全量缓冲
	prefix, stream, err := ReaderToBufferCapped(strings.NewReader("hello"), 1024)
	if err != nil || stream != nil || string(prefix) != "hello" {
		t.Fatalf("未达上限应全量缓冲：prefix=%q stream=%v err=%v", prefix, stream, err)
	}

	// ② 超过上限：前缀 + 拼接流；拼接流读出的完整字节必须与原始输入一致
	body := strings.Repeat("A", 1000) + strings.Repeat("B", 3000)
	prefix, stream, err = ReaderToBufferCapped(strings.NewReader(body), 1000)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if stream == nil {
		t.Fatal("达到上限应返回拼接流（转流式转发）")
	}
	if len(prefix) != 1000 || !bytes.Equal(prefix, []byte(strings.Repeat("A", 1000))) {
		t.Fatalf("前缀应为前 1000 字节，实际长度 %d", len(prefix))
	}
	rest, rerr := io.ReadAll(stream)
	if rerr != nil {
		t.Fatalf("拼接流读取失败: %v", rerr)
	}
	if string(rest) != body {
		t.Fatalf("拼接流输出应与原始输入逐字节一致（got %d bytes, want %d）", len(rest), len(body))
	}

	// ③ 恰好等于上限：也走流式（拼接流只含前缀，读完即 EOF）
	prefix, stream, err = ReaderToBufferCapped(strings.NewReader("0123456789"), 10)
	if err != nil || stream == nil {
		t.Fatalf("恰好达到上限应返回拼接流: prefix=%d stream=%v err=%v", len(prefix), stream, err)
	}
	rest, _ = io.ReadAll(stream)
	if string(rest) != "0123456789" {
		t.Fatalf("恰好上限的拼接流应输出完整内容，实际 %.20q", rest)
	}
}
