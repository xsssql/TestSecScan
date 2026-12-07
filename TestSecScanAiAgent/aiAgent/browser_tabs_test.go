package aiAgent

import (
	"context"
	"strings"
	"testing"
)

// newTestBrowserSession 构造只含上下文管理的 BrowserSession（不启动真实 Chrome）
func newTestBrowserSession(t *testing.T) *BrowserSession {
	t.Helper()
	// 用可取消的普通 context 近似浏览器实例上下文即可测试标签页管理
	ctx, cancel := context.WithCancel(context.Background())
	return &BrowserSession{browserCtx: ctx, cancelAll: cancel}
}

// TestBrowserTabsLifecycle 多标签页生命周期：新建/切换/关闭/保底一个
func TestBrowserTabsLifecycle(t *testing.T) {
	bs := newTestBrowserSession(t)
	defer bs.CloseAll()

	// 首个活跃页懒创建
	if idx := bs.ActiveIndex(); idx != 0 {
		t.Fatalf("初始无活跃页, got %d", idx)
	}
	t1 := bs.activeTab().idx
	if t1 != 1 {
		t.Fatalf("首个标签页序号应为 1, got %d", t1)
	}
	// 新建第二个
	t2 := bs.NewTab()
	if t2 != 2 {
		t.Fatalf("第二个标签页序号应为 2, got %d", t2)
	}
	if bs.ActiveIndex() != 2 {
		t.Fatalf("新建后活跃页应为 2, got %d", bs.ActiveIndex())
	}
	// 切换回 1（正向切换）
	if err := bs.SwitchTab(1); err != nil {
		t.Fatalf("切换标签页失败: %v", err)
	}
	if bs.ActiveIndex() != 1 {
		t.Fatalf("切换后活跃页应为 1, got %d", bs.ActiveIndex())
	}
	// 首个标签页复用浏览器自带目标（browserCtx），因此不可单独关闭（拒绝）——
	// 2026-09-13：避免 Chrome 多出一个永久空白的 about:blank 标签页
	if bs.tabs[0].ctx != bs.browserCtx || bs.tabs[0].cancel != nil {
		t.Fatalf("首个标签页应复用 browserCtx 且 cancel 为 nil")
	}
	if err := bs.CloseTab(1); err == nil {
		t.Fatalf("首个标签页应拒绝关闭（复用了浏览器自带目标）")
	}
	// 关闭非首个的活跃页(2) → 自动切到剩余
	if err := bs.SwitchTab(2); err != nil {
		t.Fatalf("切换标签页失败: %v", err)
	}
	if err := bs.CloseTab(0); err != nil {
		t.Fatalf("关闭活跃页失败: %v", err)
	}
	if bs.ActiveIndex() != 1 {
		t.Fatalf("关闭活跃页后应切到剩余页 1, got %d", bs.ActiveIndex())
	}
}

// TestBrowserCloseLastTabRejected 最后一个标签页不允许关闭
func TestBrowserCloseLastTabRejected(t *testing.T) {
	bs := newTestBrowserSession(t)
	defer bs.CloseAll()
	bs.activeTab() // 建第一个
	if err := bs.CloseTab(0); err == nil {
		t.Fatal("仅剩一个标签页时关闭应被拒绝")
	}
}

// TestBrowserSwitchMissingTab 切换不存在的标签页应报错
func TestBrowserSwitchMissingTab(t *testing.T) {
	bs := newTestBrowserSession(t)
	defer bs.CloseAll()
	bs.activeTab()
	if err := bs.SwitchTab(99); err == nil {
		t.Fatal("切换到不存在的标签页应报错")
	}
}

// TestBrowserFormatTabs 标签页清单包含活跃标记
func TestBrowserFormatTabs(t *testing.T) {
	bs := newTestBrowserSession(t)
	defer bs.CloseAll()
	bs.activeTab()
	bs.NewTab()
	out := bs.FormatTabs()
	if !strings.Contains(out, "► #2") {
		t.Fatalf("清单应以 ► 标记当前活跃页(#2), got %q", out)
	}
	if !strings.Contains(out, "#1") {
		t.Fatalf("清单应包含首个标签页 #1, got %q", out)
	}
}

// TestBrowserReconcileExternallyClosedTab 用户在有头窗口里手动关闭标签页后，
// 列表校正应剔除该页；序号保持稳定（不重排），活跃页丢失则置空待重建。
func TestBrowserReconcileExternallyClosedTab(t *testing.T) {
	bs := newTestBrowserSession(t)
	defer bs.CloseAll()

	bs.activeTab() // #1（复用 browserCtx）
	bs.NewTab()    // #2

	// 模拟两者都已在真实浏览器里产生目标；并让活跃页正是将被关闭的 #1
	bs.mu.Lock()
	t1, t2 := bs.tabs[0], bs.tabs[1]
	t1.id = "target-1"
	t2.id = "target-2"
	bs.active = t1
	bs.mu.Unlock()

	live := map[string]bool{"target-2": true}
	bs.mu.Lock()
	removed := bs.reconcileLocked(live)
	active := bs.active
	bs.mu.Unlock()

	if removed != 1 {
		t.Fatalf("应剔除 1 个已被外部关闭的标签页, got %d", removed)
	}
	if active != nil {
		t.Fatal("活跃页被外部关闭后应置空（下次操作自动重建）")
	}
	bs.mu.Lock()
	left := len(bs.tabs)
	idx := -1
	if left == 1 {
		idx = bs.tabs[0].idx
	}
	bs.mu.Unlock()
	if left != 1 || idx != 2 {
		t.Fatalf("剩余应只有 1 个标签页且序号稳定为 #2, got left=%d idx=%d", left, idx)
	}

	// 目标列表查询失败（nil）时不得做任何剔除（防御性）
	bs.mu.Lock()
	n := bs.reconcileLocked(nil)
	bs.mu.Unlock()
	if n != 0 {
		t.Fatalf("live 为 nil 时不应剔除, got %d", n)
	}

	// 切到已消失的序号应给出明确错误
	if err := bs.SwitchTab(1); err == nil {
		t.Fatal("切换到已被关闭的标签页应报错")
	}
}
