package tcpsec

import (
	"bytes"
	"context"
	"io"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestProxyConcurrentRawStreamsAndClose(t *testing.T) {
	var mu sync.Mutex
	streams := make(chan net.Conn, 2)
	srv, err := NewServer(Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     filepath.Join(t.TempDir(), "pki"),
		OnProxy: func(meta ProxyMeta, conn net.Conn) {
			if meta.UUID != "scan-proxy" || meta.TaskIde != "task/one" {
				t.Errorf("unexpected proxy identity: %+v", meta)
			}
			mu.Lock()
			streams <- conn
			mu.Unlock()
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Shutdown() })

	secret, _, err := srv.Tokens().Create(RoleScan, time.Hour, 0, "proxy")
	if err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, ln.Addr().String(), RoleScan, "scan-proxy", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	p1, err := c.OpenProxy(ctx, "task/one", "session-1")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := c.OpenProxy(ctx, "task/one", "session-2")
	if err != nil {
		t.Fatal(err)
	}
	defer p1.Close()
	defer p2.Close()

	for i, p := range []net.Conn{p1, p2} {
		payload := []byte{byte('a' + i), 0, 1, 2, 3}
		serverConn := <-streams
		go func(c net.Conn) {
			buf := make([]byte, len(payload))
			if _, err := io.ReadFull(c, buf); err != nil {
				t.Errorf("server read: %v", err)
				return
			}
			if _, err := c.Write(buf); err != nil {
				t.Errorf("server write: %v", err)
			}
		}(serverConn)
		if _, err := p.Write(payload); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(payload))
		if _, err := io.ReadFull(p, got); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("stream %d payload mismatch: %v", i, got)
		}
	}

	if !srv.CloseProxy("scan-proxy", "session-1") {
		t.Fatal("CloseProxy should close registered stream")
	}
	if srv.CloseProxy("scan-proxy", "session-1") {
		t.Fatal("CloseProxy should be idempotent")
	}
	if got := srv.CloseProxiesForUUID("scan-proxy"); got != 1 {
		t.Fatalf("CloseProxiesForUUID = %d, want 1", got)
	}
	if got := srv.CloseProxiesForUUID("scan-proxy"); got != 0 {
		t.Fatalf("second CloseProxiesForUUID = %d", got)
	}
}

func TestProxyContextCancelAndShutdownCleanup(t *testing.T) {
	opened := make(chan net.Conn, 1)
	srv, err := NewServer(Config{
		ListenAddr: "127.0.0.1:0",
		PKIDir:     filepath.Join(t.TempDir(), "pki"),
		OnProxy:    func(_ ProxyMeta, conn net.Conn) { opened <- conn },
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	secret, _, err := srv.Tokens().Create(RoleAI, time.Hour, 0, "proxy")
	if err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, ln.Addr().String(), RoleAI, "ai-proxy", secret)
	if err := c.EnsureCertificate(context.Background()); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	p, err := c.OpenProxy(ctx, "task-cancel", "session-cancel")
	if err != nil {
		t.Fatal(err)
	}
	serverConn := <-opened
	cancel()
	_ = p.Close()
	_ = serverConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1)
	if _, err := serverConn.Read(buf); err == nil {
		t.Fatal("cancelled proxy should close server stream")
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := srv.Shutdown(); err != nil {
		t.Fatal("Shutdown should be idempotent: ", err)
	}
}
