package scanFun

import (
	"net"
	"testing"
	"time"
)

// panicConn 模拟"某条连接在读写时 panic"（例如底层实现踩到空指针）：
// 单个会话出错必须只结束它自己，不能带走整个扫描节点进程。
type panicConn struct {
	net.Conn
	panicOnRead bool
}

func (c panicConn) Read(b []byte) (int, error) {
	if c.panicOnRead {
		panic("测试用：连接读取时 panic")
	}
	return c.Conn.Read(b)
}

func (c panicConn) Write(b []byte) (int, error) {
	if !c.panicOnRead {
		panic("测试用：连接写入时 panic")
	}
	return c.Conn.Write(b)
}

func TestSafeGoContainsPanic(t *testing.T) {
	ran := make(chan struct{})
	cleaned := make(chan struct{})
	safeGo("test-panic", func() {
		defer close(cleaned) // 调用方自己的 defer 必须照常执行
		close(ran)
		panic("测试用：会话协程 panic")
	})

	select {
	case <-ran:
	case <-time.After(3 * time.Second):
		t.Fatal("协程没有启动")
	}
	// 进程还活着就说明 panic 被隔离了；同时清理逻辑必须已经跑过
	select {
	case <-cleaned:
	case <-time.After(3 * time.Second):
		t.Fatal("panic 后调用方的 defer 清理没有执行")
	}
}

func TestPipeSharedProxySurvivesPanickingConn(t *testing.T) {
	peer, peerFar := net.Pipe()
	defer peerFar.Close()
	proxy, proxyFar := net.Pipe()
	defer proxyFar.Close()

	// peer 侧一读就 panic：对应"共享会话里某条连接异常"
	returned := make(chan struct{})
	go func() {
		pipeSharedProxy(panicConn{Conn: peer, panicOnRead: true}, proxy, "task-a", "session-1")
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		t.Fatal("一条连接 panic 后双向转发卡死：等待方没有被唤醒，会话不会释放")
	}
}

// 常驻循环只隔离不复活会让节点变成"活着但不再干活"的僵尸：
// 第一次执行 panic 后必须自动重跑，直到某次正常返回才停止。
func TestSafeGoLoopRevivesAfterPanic(t *testing.T) {
	attempts := make(chan int, 8)
	stopped := make(chan struct{})
	safeGoLoop("test-loop", func() {
		attempts <- 1
		select {
		case <-stopped:
			return // 正常返回：不再重启
		default:
		}
		panic("测试用：常驻循环 panic")
	})

	// 第一次执行
	select {
	case <-attempts:
	case <-time.After(3 * time.Second):
		t.Fatal("常驻循环没有启动")
	}

	// 5 秒后应自动重跑一次（这里只验证"会复活"这一语义，等待时间与实现一致）
	select {
	case <-attempts:
	case <-time.After(12 * time.Second):
		t.Fatal("panic 后常驻循环没有自动重启（节点会变成不再干活的僵尸）")
	}

	close(stopped)
}
