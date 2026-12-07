package scanFun

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestSharedProxyCommandValuesAndCompositeKey(t *testing.T) {
	var req sharedProxyCommand
	if err := json.Unmarshal([]byte(`{"taskIde":"task-a","ProxySessionID":"session-1"}`), &req); err != nil {
		t.Fatal(err)
	}
	task, session := req.values()
	if task != "task-a" || session != "session-1" {
		t.Fatalf("values=%q,%q", task, session)
	}
	if sharedProxyKey("task-a", "session-1") == sharedProxyKey("task-a", "session-2") {
		t.Fatal("不同会话不能共享复合键")
	}
	if sharedProxyKey("task-a", "session-1") == sharedProxyKey("task-b", "session-1") {
		t.Fatal("不同任务不能共享复合键")
	}
}

func TestSharedProxyDialAddrPrefersMultiProtocolGateway(t *testing.T) {
	mitmEnginesLock.Lock()
	saved := mitmEngines
	mitmEngines = map[string]*MITMProxyEngine{
		"0.0.0.0:8899": {
			taskIde:         "task-a",
			isRunning:       true,
			mitmListenPort:  8892,
			gatewayDialAddr: "127.0.0.1:8891",
		},
		"0.0.0.0:8800": {
			taskIde:        "task-b",
			isRunning:      true,
			mitmListenPort: 8801,
		},
	}
	mitmEnginesLock.Unlock()
	defer func() {
		mitmEnginesLock.Lock()
		mitmEngines = saved
		mitmEnginesLock.Unlock()
	}()

	// 配了网关地址就必须回连网关，否则 socks4/socks5 与代理认证全部失效
	if got := sharedProxyDialAddr("task-a"); got != "127.0.0.1:8891" {
		t.Fatalf("shared 回连地址 = %q，期望多协议网关 127.0.0.1:8891", got)
	}
	// 没填网关地址的实例退回内部 go-mitmproxy 端口
	if got := sharedProxyDialAddr("task-b"); got != "127.0.0.1:8801" {
		t.Fatalf("shared 回连地址 = %q，期望内部端口 127.0.0.1:8801", got)
	}
	// 任务没有运行中的实例时不能瞎连
	if got := sharedProxyDialAddr("task-missing"); got != "" {
		t.Fatalf("未知任务返回了回连地址 %q", got)
	}
}

// 共享代理的两个转发方向都会结束（浏览器关连接、节点侧网关关连接），
// 若两个协程都去 close 同一个 channel，第二个方向结束时节点会 panic: close of closed channel。
func TestPipeSharedProxySurvivesBothDirectionsEnding(t *testing.T) {
	peer, peerFar := net.Pipe()
	proxy, proxyFar := net.Pipe()

	returned := make(chan struct{})
	go func() {
		pipeSharedProxy(peer, proxy, "task-a", "session-1")
		close(returned)
	}()

	// 先确认双向转发仍然可用
	go func() { _, _ = peerFar.Write([]byte("hello")) }()
	buf := make([]byte, 16)
	n, err := proxyFar.Read(buf)
	if err != nil || string(buf[:n]) != "hello" {
		t.Fatalf("控制器→节点方向转发失败: n=%d err=%v", n, err)
	}

	// 两个方向先后结束：第一个方向唤醒 pipeSharedProxy，第二个方向结束后不得 panic
	_ = peerFar.Close()
	_ = proxyFar.Close()
	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		t.Fatal("双向转发在两个方向结束后没有返回")
	}
}

func TestCloseSharedProxyRemovesSessionAndClosesConnections(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()
	s := &sharedProxySession{key: sharedProxyKey("task", "session")}
	s.ctx, s.stop = context.WithCancel(context.Background())
	s.peer = left
	sharedProxySessions.Lock()
	sharedProxySessions.items[s.key] = s
	sharedProxySessions.Unlock()
	(&ScanFunClient{}).closeSharedProxy(s)
	sharedProxySessions.Lock()
	_, exists := sharedProxySessions.items[s.key]
	sharedProxySessions.Unlock()
	if exists {
		t.Fatal("会话关闭后仍留在会话表")
	}
	if _, err := left.Write([]byte("x")); err == nil {
		t.Fatal("对端连接未关闭")
	}
}
