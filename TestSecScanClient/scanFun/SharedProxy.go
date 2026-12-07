package scanFun

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"

	conf "github.com/TestSecScanClient/confType"
)

// sharedProxySession is one controller-to-MITM raw byte bridge.
type sharedProxySession struct {
	key   string
	ctx   context.Context
	stop  context.CancelFunc
	once  sync.Once
	mu    sync.Mutex
	peer  net.Conn
	proxy net.Conn
}

var sharedProxySessions = struct {
	sync.Mutex
	items map[string]*sharedProxySession
}{items: make(map[string]*sharedProxySession)}

func sharedProxyKey(taskIde, sessionID string) string { return taskIde + "\x00" + sessionID }

// sharedProxyDialAddr 返回 shared 会话该回连的本机地址。
// 优先回连**多协议网关**：http/socks5/socks4 的协议解析与代理认证都在网关里，
// 直连内部 go-mitmproxy 端口只认 HTTP 代理协议，SOCKS 会握手失败。
// 网关地址缺失时退回内部端口，至少保住 HTTP 代理可用。
func sharedProxyDialAddr(taskIde string) string {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	for _, engine := range mitmEngines {
		if engine.taskIde != taskIde || !engine.isRunning {
			continue
		}
		if engine.gatewayDialAddr != "" {
			return engine.gatewayDialAddr
		}
		return fmt.Sprintf("127.0.0.1:%d", engine.mitmListenPort)
	}
	return ""
}

// sharedProxyCommand is intentionally tolerant of the controller's casing during rollout.
type sharedProxyCommand struct {
	TaskIde         string `json:"TaskIde"`
	TaskIdeLower    string `json:"taskIde"`
	SessionID       string `json:"SessionID"`
	SessionIDLower  string `json:"sessionID"`
	ProxySessionID  string `json:"ProxySessionID"`
	ProxySessionLow string `json:"proxySessionID"`
}

func (c sharedProxyCommand) values() (string, string) {
	task, session := c.TaskIde, c.SessionID
	if task == "" {
		task = c.TaskIdeLower
	}
	if session == "" {
		session = c.SessionIDLower
	}
	if session == "" {
		session = c.ProxySessionID
	}
	if session == "" {
		session = c.ProxySessionLow
	}
	return strings.TrimSpace(task), strings.TrimSpace(session)
}

func (fun *ScanFunClient) handleSharedProxyOpen(data []byte) {
	var req sharedProxyCommand
	if err := json.Unmarshal(data, &req); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-24"}, "", err)
		return
	}
	taskIde, sessionID := req.values()
	if taskIde == "" || sessionID == "" {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-25"}, "", taskIde, sessionID)
		return
	}
	key := sharedProxyKey(taskIde, sessionID)
	sharedProxySessions.Lock()
	if _, exists := sharedProxySessions.items[key]; exists {
		sharedProxySessions.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &sharedProxySession{key: key, ctx: ctx, stop: cancel}
	sharedProxySessions.items[key] = s
	sharedProxySessions.Unlock()
	safeGo("shared-proxy-session", func() { fun.runSharedProxy(s, taskIde, sessionID) })
}

func (fun *ScanFunClient) runSharedProxy(s *sharedProxySession, taskIde, sessionID string) {
	defer fun.closeSharedProxy(s)
	dialAddr := sharedProxyDialAddr(taskIde)
	if dialAddr == "" {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-26"}, "", taskIde)
		return
	}
	secClientMu.Lock()
	client := secClient
	secClientMu.Unlock()
	if client == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-27"}, "", taskIde, sessionID)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-30"}, "", taskIde, sessionID, dialAddr)
	proxyConn, err := client.OpenProxy(s.ctx, taskIde, sessionID)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-28"}, "", taskIde, sessionID, err)
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-31"}, "", taskIde, sessionID)

	s.mu.Lock()
	s.proxy = proxyConn
	s.mu.Unlock()
	peer, err := net.Dial("tcp", dialAddr)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-29"}, "", taskIde, dialAddr, err)
		return
	}
	s.mu.Lock()
	s.peer = peer
	s.mu.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-32"}, "", taskIde, sessionID, dialAddr)
	pipeSharedProxy(peer, proxyConn, taskIde, sessionID)
}

// pipeSharedProxy 在节点侧连接（peer，多协议网关）与控制器侧代理流（proxyConn）之间做双向转发，
// 任一方向结束就返回；连接由调用方负责关闭。
func pipeSharedProxy(peer, proxyConn net.Conn, taskIde, sessionID string) {
	// 两个方向各自结束都要唤醒这里，所以用带缓冲的 channel 发送而不是 close：
	// close 只能有一次，两个协程都 close 会在第二个方向结束时 panic（close of closed channel，见 CLAUDE.md 3.243）。
	// 唤醒动作放在 fn 内的 defer 里：即使 io.Copy 自身 panic，safeGo 恢复之前这个 defer 也会先执行，
	// 等待方不会卡死，会话清理照常进行。
	copyDone := make(chan struct{}, 2)
	safeGo("shared-proxy-relay-to-gateway", func() {
		defer func() { copyDone <- struct{}{} }()
		n, err := io.Copy(peer, proxyConn)
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-33"}, "", taskIde, sessionID, n, err)
	})
	safeGo("shared-proxy-relay-to-controller", func() {
		defer func() { copyDone <- struct{}{} }()
		n, err := io.Copy(proxyConn, peer)
		conf.LogDebug(conf.LogOption{LangKey: "scan.TCPData-34"}, "", taskIde, sessionID, n, err)
	})
	<-copyDone
}

func (fun *ScanFunClient) handleSharedProxyClose(data []byte) {
	var req sharedProxyCommand
	if err := json.Unmarshal(data, &req); err != nil {
		return
	}
	taskIde, sessionID := req.values()
	if taskIde == "" || sessionID == "" {
		return
	}
	sharedProxySessions.Lock()
	s := sharedProxySessions.items[sharedProxyKey(taskIde, sessionID)]
	sharedProxySessions.Unlock()
	if s != nil {
		fun.closeSharedProxy(s)
	}
}

func (fun *ScanFunClient) closeSharedProxy(s *sharedProxySession) {
	s.once.Do(func() {
		s.stop()
		s.mu.Lock()
		peer, proxy := s.peer, s.proxy
		s.mu.Unlock()
		if peer != nil {
			_ = peer.Close()
		}
		if proxy != nil {
			_ = proxy.Close()
		}
		sharedProxySessions.Lock()
		if sharedProxySessions.items[s.key] == s {
			delete(sharedProxySessions.items, s.key)
		}
		sharedProxySessions.Unlock()
	})
}

// closeAllSharedProxySessions is called when the controller control stream ends.
func closeAllSharedProxySessions() {
	sharedProxySessions.Lock()
	all := make([]*sharedProxySession, 0, len(sharedProxySessions.items))
	for _, s := range sharedProxySessions.items {
		all = append(all, s)
	}
	sharedProxySessions.Unlock()
	for _, s := range all {
		(&ScanFunClient{}).closeSharedProxy(s)
	}
}
