package proxy

// 回归：Hijack 时必须保留 http.Server 已预读的客户端字节（2026-11-02）。
//
// 事故背景：Burp 经 upstream proxy 批量重放 HTTPS 请求时，CONNECT 全部收到
// 200 Connection Established，但一个 HTTP 请求都没进入抓包；单个请求正常、高并发必现。
// 根因是 http.Server 在解析 CONNECT 时可能把紧随其后的 TLS ClientHello 预读进
// Hijack 返回的 bufio.Reader，旧实现直接丢弃它 ⇒ 内层 TLS 服务端等不到 ClientHello，
// 客户端等不到 ServerHello，握手超时后 RST。

import (
	"bufio"
	"bytes"
	"io"
	"testing"
)

func TestWrapClientConnPrependKeepsHijackBufferedBytes(t *testing.T) {
	const full = "CLIENT-HELLO-AFTER-CONNECT"
	c := &wrapClientConn{r: bufio.NewReader(bytes.NewBufferString(full))}

	// 模拟 http.Server 解析 CONNECT 时预读走的前 13 字节。
	pre := make([]byte, 13)
	if _, err := io.ReadFull(c.r, pre); err != nil {
		t.Fatalf("预读失败: %v", err)
	}
	if string(pre) != full[:13] {
		t.Fatalf("预读内容 = %q", pre)
	}

	// Hijack 后必须把这批字节放回读取路径的最前面。
	c.prepend(pre)

	out := make([]byte, len(full))
	if _, err := io.ReadFull(c, out); err != nil {
		t.Fatalf("读回失败: %v", err)
	}
	if string(out) != full {
		t.Fatalf("读回内容 = %q，期望 %q（预读字节被丢弃会让 TLS 握手卡死）", out, full)
	}
}

func TestWrapClientConnPrependVisibleToPeek(t *testing.T) {
	const full = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
	c := &wrapClientConn{r: bufio.NewReader(bytes.NewBufferString(full))}

	pre := make([]byte, 4)
	if _, err := io.ReadFull(c.r, pre); err != nil {
		t.Fatal(err)
	}
	c.prepend(pre)

	got, err := c.Peek(4)
	if err != nil {
		t.Fatalf("Peek 失败: %v", err)
	}
	if string(got) != "PRI " {
		t.Fatalf("Peek = %q，期望 %q（Peek 也必须看到放回的字节）", got, "PRI ")
	}
}
