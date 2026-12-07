package tcpsec

// streamconn.go —— 把一条 HTTP/2 流包装成 net.Conn（2026-09-19 新增）
//
// ============================================================================
// 为什么需要它（这是让改造可控的关键）
// ============================================================================
// 控制器的业务层（dispatch/ 下 184 个 GUI 指令 + 扫描/AI 通道）到处把 `conn net.Conn`
// 当**身份句柄**与**写目标**传递：
//   · `conf.GConf.TcpNet[conn]` / `TcpServerMap.TcpServer` 用 conn 作 map 键与比对；
//   · `SendTcpDataJson(conn, ...)` 最终 `conn.Write(...)`；
//   · 少数地方用 `conn.RemoteAddr()/LocalAddr()` 记日志与节点 IP。
// （已核验：全工程没有把 conn 当真实 socket 用的其他用法，也没有类型断言。）
//
// 因此只要让「一条 h2 流」满足 net.Conn，业务层**一行都不用改**：
// 245 个发送调用点、全部 dispatch 代码保持原样，只替换传输实现。
//
// 帧格式（v2，跑在 TLS 之上）：
//
//	[8 字节大端长度][7 段明文 <!|!> 数据]
//
// 与 v1 相比**去掉了 CRC32 与 AES-GCM**：TLS 1.3 的 AEAD 已经提供完整性（替代 CRC32）
// 与机密性（替代 AES-GCM），再叠一层只是重复劳动且掩盖了「共享密钥当身份」这个根本缺陷。
// 保留 8 字节长度前缀是为了让接收侧知道"一帧到哪结束"——TLS 是字节流，不保留消息边界。
//
// 写串行化：每个 streamConn 自带一把写锁。这顺带修掉了 v1 的**控制器全局写锁**问题
// （v1 是包级 `tcpWriteMutex` 跨所有连接，任一大帧写出会阻塞对所有节点的发送）。

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// errDeadline 与 net.Conn 的超时语义对齐（可被 errors.Is(err, os.ErrDeadlineExceeded) 识别）。
var errDeadline = errors.New("i/o timeout")

// streamAddr 让 streamConn 能满足 net.Conn 的地址接口。
type streamAddr struct{ s string }

func (a streamAddr) Network() string { return "tcp" }
func (a streamAddr) String() string  { return a.s }

// streamConn 一条 HTTP/2 流（服务端视角：ResponseWriter 负责下行，Body 负责上行）。
type streamConn struct {
	w       io.Writer
	flusher interface{ Flush() }
	body    io.ReadCloser
	remote  net.Addr
	local   net.Addr

	writeMu sync.Mutex // 写串行化（替代 v1 的全局 tcpWriteMutex）

	mu            sync.Mutex
	closed        bool
	closeErr      error
	readDeadline  time.Time
	writeDeadline time.Time
}

// newStreamConn 构造流连接。remote 用真实对端地址（TLS 层），
// 这样节点 IP 记录（NodeIPPort）与 v1 语义一致，IP 白名单/日志都不用改。
func newStreamConn(w io.Writer, flusher interface{ Flush() }, body io.ReadCloser, remote, local net.Addr) *streamConn {
	return &streamConn{w: w, flusher: flusher, body: body, remote: remote, local: local}
}

// WritePlainFrame 写一帧：8 字节长度 + 明文载荷，一次 flush。
//
// 该方法让 streamConn 满足 tcp.PlainFrameWriter —— tcp.SendTcpDataUUID 据此走
// 「明文帧」分支（跳过 AES-GCM 与 CRC32），业务层的 SendTcpDataJson/SendTcpData 无需改动。
//
// 2026-11-06 修复：此前注释说"一次 flush"但**没有调用 flusher.Flush()**，导致小帧
// （如 GetSelfFileHash 查询）滞留在 HTTP/2 输出缓冲区，节点收不到 → 升级批次超时。
// Go HTTP/2 的 ResponseWriter.Write 只写入内部 buffer，不主动发送到网络，
// 必须显式调用 Flush() 才能把数据推给对端。
func (c *streamConn) WritePlainFrame(payload []byte) error {
	frame, err := EncodeFrame(payload)
	if err != nil {
		return err
	}
	_, err = c.Write(frame)
	if err != nil {
		return err
	}
	c.flushFrame()
	return nil
}

// flushFrame 在有 flusher 时刷出缓冲数据（安全调用：flusher 为 nil 时不 panic）。
func (c *streamConn) flushFrame() {
	if c.flusher != nil {
		c.flusher.Flush()
	}
}

func (c *streamConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	c.mu.Lock()
	if c.closed {
		err := c.closeErr
		c.mu.Unlock()
		if err == nil {
			err = net.ErrClosed
		}
		return 0, err
	}
	deadline := c.writeDeadline
	c.mu.Unlock()

	// 写超时只作用于**本次**写：与 net.Conn 语义一致。
	// （若像某些实现那样"设一次超时管很久"，则 SendTcpDataUUID 每次写前设的 30s 会在
	//  空闲 30s 后把健康连接关掉——这是个容易踩的坑。）
	stop := c.armTimer(deadline)
	defer stop()

	n, err := c.w.Write(p)
	if err == nil && c.flusher != nil {
		c.flusher.Flush()
	}
	if err != nil {
		if c.timedOut() {
			return n, errDeadline
		}
		return n, err
	}
	return n, nil
}

func (c *streamConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if c.closed {
		err := c.closeErr
		c.mu.Unlock()
		if err == nil {
			err = net.ErrClosed
		}
		return 0, err
	}
	deadline := c.readDeadline
	c.mu.Unlock()

	stop := c.armTimer(deadline)
	defer stop()

	n, err := c.body.Read(p)
	if err != nil {
		if c.timedOut() {
			return n, errDeadline
		}
		return n, err
	}
	return n, nil
}

// armTimer 到点后关闭流，从而解除阻塞中的 Read/Write（h2 流没有 deadline API，
// 关闭是唯一能中断挂起 I/O 的手段）。返回停止函数。
func (c *streamConn) armTimer(deadline time.Time) func() {
	if deadline.IsZero() {
		return func() {}
	}
	d := time.Until(deadline)
	if d <= 0 {
		c.closeWith(errDeadline)
		return func() {}
	}
	t := time.AfterFunc(d, func() { c.closeWith(errDeadline) })
	return func() { t.Stop() }
}

func (c *streamConn) timedOut() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closeErr == errDeadline
}

func (c *streamConn) Close() error {
	c.closeWith(net.ErrClosed)
	return nil
}

func (c *streamConn) closeWith(err error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.closeErr = err
	c.mu.Unlock()

	// 关闭 Body 会让 HTTP/2 服务端结束该流的读取侧，handler 随之返回、流被复位。
	_ = c.body.Close()
}

func (c *streamConn) LocalAddr() net.Addr  { return c.local }
func (c *streamConn) RemoteAddr() net.Addr { return c.remote }

func (c *streamConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

func (c *streamConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.mu.Unlock()
	return nil
}

func (c *streamConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.writeDeadline = t
	c.mu.Unlock()
	return nil
}
