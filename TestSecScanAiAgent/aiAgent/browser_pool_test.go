package aiAgent

import (
	"context"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// resetBrowserPool 清空实例池（测试隔离）。
func resetBrowserPool() {
	browserPool.mu.Lock()
	browserPool.instances = make(map[browserInstanceKey][]*browserInstance)
	browserPool.mu.Unlock()
}

// stubBrowserInstances 用桩替换真实 chromedp 创建，统计创建次数并记录被关闭次数。
func stubBrowserInstances(t *testing.T) (created *int, closed *int) {
	t.Helper()
	c, cl := 0, 0
	orig := newBrowserInstanceFunc
	newBrowserInstanceFunc = func(_ context.Context, key browserInstanceKey) (*browserInstance, error) {
		c++
		return &browserInstance{
			key:        key,
			browserCtx: context.Background(),
			cancelAll:  func() { cl++ },
		}, nil
	}
	t.Cleanup(func() { newBrowserInstanceFunc = orig })
	return &c, &cl
}

// TestBrowserPoolSharesInstanceByKey 同 key 的会话共享同一实例（引用计数累加、只创建一次）。
func TestBrowserPoolSharesInstanceByKey(t *testing.T) {
	resetBrowserPool()
	created, _ := stubBrowserInstances(t)
	key := browserInstanceKeyOf("", "", "", true)

	a, err := acquireBrowserInstance(context.Background(), key, 4)
	if err != nil {
		t.Fatalf("acquire a: %v", err)
	}
	b, err := acquireBrowserInstance(context.Background(), key, 4)
	if err != nil {
		t.Fatalf("acquire b: %v", err)
	}
	if a != b {
		t.Fatal("同 key 的第二个会话应复用同一实例")
	}
	if *created != 1 {
		t.Fatalf("只应创建 1 个实例, got %d", *created)
	}
	if a.refs != 2 {
		t.Fatalf("引用计数应为 2, got %d", a.refs)
	}
}

// TestBrowserPoolCapCreatesNewInstance 达到单实例会话上限后应另起实例（避免单进程无界增长）。
func TestBrowserPoolCapCreatesNewInstance(t *testing.T) {
	resetBrowserPool()
	created, _ := stubBrowserInstances(t)
	key := browserInstanceKeyOf("", "", "", true)

	a, _ := acquireBrowserInstance(context.Background(), key, 1) // 上限 1
	b, _ := acquireBrowserInstance(context.Background(), key, 1)
	if a == b {
		t.Fatal("超过单实例会话上限后应新建实例")
	}
	if *created != 2 {
		t.Fatalf("应创建 2 个实例, got %d", *created)
	}
}

// TestBrowserPoolSeparatesByProxy 代理不同必须隔离实例（--proxy-server 启动后不可变）。
func TestBrowserPoolSeparatesByProxy(t *testing.T) {
	resetBrowserPool()
	created, _ := stubBrowserInstances(t)

	a, _ := acquireBrowserInstance(context.Background(), browserInstanceKeyOf("", "", "", true), 4)
	b, _ := acquireBrowserInstance(context.Background(), browserInstanceKeyOf("http://127.0.0.1:8080", "", "", true), 4)
	if a == b {
		t.Fatal("代理不同不应共享实例")
	}
	if *created != 2 {
		t.Fatalf("应创建 2 个实例, got %d", *created)
	}
}

// TestBrowserPoolClaimPrimaryOnce 浏览器自带目标只能被认领一次（多会话不得共用同一页面）。
func TestBrowserPoolClaimPrimaryOnce(t *testing.T) {
	resetBrowserPool()
	stubBrowserInstances(t)
	in, _ := acquireBrowserInstance(context.Background(), browserInstanceKeyOf("", "", "", true), 4)

	if _, ok := in.claimPrimary(); !ok {
		t.Fatal("首个认领应成功")
	}
	if _, ok := in.claimPrimary(); ok {
		t.Fatal("第二次认领应失败（避免两个会话操作同一页面）")
	}
}

// TestBrowserPoolReleaseAndIdleClose 引用归零后延迟关闭；空闲关闭会移出池并释放浏览器。
func TestBrowserPoolReleaseAndIdleClose(t *testing.T) {
	resetBrowserPool()
	_, closed := stubBrowserInstances(t)
	key := browserInstanceKeyOf("", "", "", true)

	in, _ := acquireBrowserInstance(context.Background(), key, 4)
	releaseBrowserInstance(in)
	if in.refs != 0 {
		t.Fatalf("引用应归零, got %d", in.refs)
	}
	// 空闲关闭前池中仍有该实例
	if got := browserInstanceSnapshot(); len(got) != 1 {
		t.Fatalf("空闲关闭前池中应有 1 个实例, got %v", got)
	}
	closeIdleBrowserInstance(in) // 直接触发空闲关闭（免等待）
	if *closed != 1 {
		t.Fatalf("空闲关闭应释放浏览器 cancelAll, got %d", *closed)
	}
	if got := browserInstanceSnapshot(); len(got) != 0 {
		t.Fatalf("空闲关闭后池应清空, got %v", got)
	}
	// 关闭后再 acquire 应新建（旧实例已 closed，不可复用）
	in2, _ := acquireBrowserInstance(context.Background(), key, 4)
	if in2 == in {
		t.Fatal("已关闭实例不应被复用")
	}
}

// TestBrowserPoolIdleReuseCancelsTimer 引用归零期间被新会话复用，应取消空闲关闭、复用同一窗口。
func TestBrowserPoolIdleReuseCancelsTimer(t *testing.T) {
	resetBrowserPool()
	_, closed := stubBrowserInstances(t)
	// 放宽空闲时间，确保测试窗口内不会真的关闭
	orig := conf.GConf.AiConfig.Browser.IdleCloseSec
	conf.GConf.AiConfig.Browser.IdleCloseSec = 60
	t.Cleanup(func() { conf.GConf.AiConfig.Browser.IdleCloseSec = orig })

	key := browserInstanceKeyOf("", "", "", true)
	in, _ := acquireBrowserInstance(context.Background(), key, 4)
	releaseBrowserInstance(in)
	if in.idleTimer == nil {
		t.Fatal("引用归零应挂上空闲关闭定时器")
	}
	again, _ := acquireBrowserInstance(context.Background(), key, 4)
	if again != in {
		t.Fatal("空闲期内应复用同一实例")
	}
	if again.idleTimer != nil {
		t.Fatal("复用后应取消空闲关闭定时器")
	}
	if *closed != 0 {
		t.Fatal("复用后不应关闭浏览器")
	}
	time.Sleep(10 * time.Millisecond) // 给潜在的误触发留窗口
	if *closed != 0 {
		t.Fatal("复用后定时器不应再触发关闭")
	}
}

// TestIsTargetGoneErr 目标消失类错误识别（用户手动关闭标签页/页面崩溃）。
func TestIsTargetGoneErr(t *testing.T) {
	gone := []string{
		"target closed",
		"chrome failed: Target crashed",
		"session closed",
		"no such target",
		"Inspector.detached",
	}
	for _, s := range gone {
		if !isTargetGoneErr(errStr(s)) {
			t.Errorf("%q 应判定为目标消失", s)
		}
	}
	for _, s := range []string{"", "context deadline exceeded", "net::ERR_CONNECTION_REFUSED"} {
		if isTargetGoneErr(errStr(s)) {
			t.Errorf("%q 不应判定为目标消失", s)
		}
	}
}

type errStr string

func (e errStr) Error() string { return string(e) }
