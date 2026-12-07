package aiAgent

// ============================================================================
// browser_pool —— 进程级共享浏览器实例池（2026-09-13 新增）
// ============================================================================
// 背景：此前 `Session.Browser` 是**会话私有**实例，每个并发会话各起一个 Chrome 进程——
// 用户设置 N 个并发会话就会弹出 N 个浏览器窗口、占用 N 份内存。
//
// 本池让**同一类会话共享一个 Chrome 实例**，每个会话仍只持有自己的标签页集合
// （`BrowserSession.tabs`），互不干扰：
//   · 实例标识 key = (代理, 自定义UA, Chrome路径, 无头) —— 这四项都是**启动参数**，
//     其中代理来自任务级 `TaskProxy`，一旦启动不可变，故必须按代理隔离实例；
//   · 同一 key 下最多 `BrowserConfig.MaxSessionsPerInstance`（默认 4）个会话共享一个实例，
//     超出则自动再起一个实例（避免单进程标签页/内存无限增长）；
//   · 引用计数归零后延迟 `BrowserConfig.IdleCloseSec`（默认 120s）关闭实例——
//     让紧邻的前后两个任务复用同一个窗口，而不是反复弹关。
//
// 为什么不能"所有会话共用一个浏览器"：代理按任务配置不同、共享 profile 会让不同任务
// 串 Cookie/缓存、单进程崩溃会带走全部会话。故采用「按 key 分组 + 会话上限」的折中。

import (
	"context"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/chromedp/chromedp"
)

const (
	defaultBrowserMaxSessions  = 4   // 单实例默认最多共享会话数
	defaultBrowserIdleCloseSec = 120 // 引用归零后默认延迟关闭秒数
)

// browserInstanceKey 共享浏览器实例的标识（会话按此 key 归组共享）。
type browserInstanceKey struct {
	Proxy      string // 任务级代理（--proxy-server）；空=直连
	UserAgent  string // 自定义 UA；空=浏览器默认
	ChromePath string // Chrome/Edge 路径；空=自动探测
	Headless   bool   // 无头/有头
}

// String 便于日志展示。
func (k browserInstanceKey) String() string {
	mode := "有头(可见窗口)"
	if k.Headless {
		mode = "无头"
	}
	proxy := k.Proxy
	if proxy == "" {
		proxy = "直连"
	}
	chrome := k.ChromePath
	if chrome == "" {
		chrome = "自动探测"
	}
	ua := k.UserAgent
	if ua == "" {
		ua = "浏览器默认"
	}
	return "模式=" + mode + " 代理=" + proxy + " chrome=" + chrome + " ua=" + ua
}

// browserInstance 进程级共享浏览器实例（一个 Chrome，被 1..N 个会话引用）。
type browserInstance struct {
	mu             sync.Mutex
	key            browserInstanceKey
	allocCtx       context.Context
	browserCtx     context.Context
	cancelAll      context.CancelFunc
	refs           int
	primaryClaimed bool // 浏览器自带 about:blank 目标是否已被认领为某会话的「首标签页」
	closed         bool
	idleTimer      *time.Timer
}

// claimPrimary 认领浏览器自带目标（仅首个调用者成功）。
//
// 复用该目标可避免窗口多出一个永久空白的标签页；但同一实例只能被认领一次——
// 否则多个会话会操作同一个页面，破坏会话隔离。
func (in *browserInstance) claimPrimary() (context.Context, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.primaryClaimed || in.browserCtx == nil {
		return nil, false
	}
	in.primaryClaimed = true
	return in.browserCtx, true
}

// browserPoolState 进程级实例池。
type browserPoolState struct {
	mu        sync.Mutex
	instances map[browserInstanceKey][]*browserInstance
}

var browserPool = &browserPoolState{instances: make(map[browserInstanceKey][]*browserInstance)}

// newBrowserInstanceFunc 创建实例的函数（变量化便于单测注入桩，无需真实 Chrome）。
var newBrowserInstanceFunc = newRealBrowserInstance

// newRealBrowserInstance 按 key 构建真实的 chromedp 实例（此时尚未启动 Chrome，首次 Run 才启动）。
func newRealBrowserInstance(parent context.Context, key browserInstanceKey) (*browserInstance, error) {
	opts := make([]chromedp.ExecAllocatorOption, 0, 16)
	opts = append(opts, chromedp.DefaultExecAllocatorOptions[:10]...)
	opts = append(opts,
		chromedp.Flag("headless", key.Headless),
		chromedp.Flag("disable-gpu", key.Headless),
		chromedp.Flag("hide-scrollbars", key.Headless),
		chromedp.Flag("window-size", "1366,900"),
	)
	if key.ChromePath != "" {
		opts = append(opts, chromedp.ExecPath(key.ChromePath))
	} else if p := detectChromePath(); p != "" {
		opts = append(opts, chromedp.ExecPath(p))
	}
	if key.UserAgent != "" {
		opts = append(opts, chromedp.UserAgent(key.UserAgent))
	}
	// 任务「安全测试代理」：浏览器出网必须走任务的代理出口（实例级不可变，故按代理隔离实例）
	if key.Proxy != "" {
		opts = append(opts, chromedp.Flag("proxy-server", key.Proxy))
	}

	allocCtx, cancelAll := chromedp.NewExecAllocator(parent, opts...)
	browserCtx, _ := chromedp.NewContext(allocCtx) // 实例上下文；懒启动
	return &browserInstance{
		key:        key,
		allocCtx:   allocCtx,
		browserCtx: browserCtx,
		cancelAll:  cancelAll,
	}, nil
}

// browserMaxSessionsPerInstance 单实例最多共享会话数（配置 browser.maxSessionsPerInstance，默认 4）。
func browserMaxSessionsPerInstance() int {
	n := conf.GConf.AiConfig.Browser.MaxSessionsPerInstance
	if n <= 0 {
		return defaultBrowserMaxSessions
	}
	return n
}

// browserIdleCloseDuration 引用归零后的延迟关闭时长（配置 browser.idleCloseSec，默认 120s）。
func browserIdleCloseDuration() time.Duration {
	sec := conf.GConf.AiConfig.Browser.IdleCloseSec
	if sec <= 0 {
		sec = defaultBrowserIdleCloseSec
	}
	return time.Duration(sec) * time.Second
}

// acquireBrowserInstance 取一个共享实例：同 key 且未达会话上限则复用，否则新建。
func acquireBrowserInstance(parent context.Context, key browserInstanceKey, maxSessions int) (*browserInstance, error) {
	if maxSessions <= 0 {
		maxSessions = defaultBrowserMaxSessions
	}

	browserPool.mu.Lock()
	in := pickUnfullInstanceLocked(key, maxSessions)
	browserPool.mu.Unlock()
	if in != nil {
		in.mu.Lock()
		if in.idleTimer != nil { // 取消空闲关闭（有会话复用）
			in.idleTimer.Stop()
			in.idleTimer = nil
		}
		in.refs++
		refs := in.refs
		in.mu.Unlock()
		conf.LogDebug(conf.LogOption{LangKey: "ai.BrowserPool-01"}, "", refs, key.String())
		return in, nil
	}

	// 新建实例（不持池锁：chromedp 初始化耗时，避免阻塞其它 key 的分配）
	created, err := newBrowserInstanceFunc(parent, key)
	if err != nil {
		return nil, err
	}
	created.mu.Lock()
	created.refs = 1
	created.mu.Unlock()

	browserPool.mu.Lock()
	browserPool.instances[key] = append(browserPool.instances[key], created)
	browserPool.mu.Unlock()

	conf.LogInfo(conf.LogOption{LangKey: "ai.BrowserPool-02"}, "", key.String())
	return created, nil
}

// pickUnfullInstanceLocked 在池中挑一个同 key 且未满的实例（调用方须持 browserPool.mu）。
// 注意：refs==0（引用已归零、正在等空闲关闭）的实例**仍可复用**——这正是「前后紧邻任务
// 复用同一窗口」的前提；一旦空闲关闭完成（closed=true）即不再可用。
func pickUnfullInstanceLocked(key browserInstanceKey, maxSessions int) *browserInstance {
	for _, in := range browserPool.instances[key] {
		in.mu.Lock()
		usable := !in.closed && in.refs < maxSessions
		in.mu.Unlock()
		if usable {
			return in
		}
	}
	return nil
}

// releaseBrowserInstance 引用计数 -1；归零后延迟关闭（期间新会话可复用同一窗口）。
func releaseBrowserInstance(in *browserInstance) {
	if in == nil {
		return
	}
	in.mu.Lock()
	if in.refs > 0 {
		in.refs--
	}
	refs := in.refs
	needTimer := refs == 0 && !in.closed && in.idleTimer == nil
	if needTimer {
		in.idleTimer = time.AfterFunc(browserIdleCloseDuration(), func() { closeIdleBrowserInstance(in) })
	}
	in.mu.Unlock()
	if refs == 0 {
		conf.LogDebug(conf.LogOption{LangKey: "ai.BrowserPool-03"}, "", browserIdleCloseDuration())
	}
}

// closeIdleBrowserInstance 空闲超时关闭实例并从池中移除（若期间被复用则放弃关闭）。
func closeIdleBrowserInstance(in *browserInstance) {
	in.mu.Lock()
	if in.refs != 0 || in.closed {
		in.mu.Unlock()
		return
	}
	in.closed = true
	in.idleTimer = nil
	cancelAll := in.cancelAll
	key := in.key
	in.mu.Unlock()

	browserPool.mu.Lock()
	list := browserPool.instances[key]
	for i, x := range list {
		if x == in {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(browserPool.instances, key)
	} else {
		browserPool.instances[key] = list
	}
	browserPool.mu.Unlock()

	if cancelAll != nil {
		cancelAll() // 关闭 Chrome 进程
	}
	conf.LogInfo(conf.LogOption{LangKey: "ai.BrowserPool-04"}, "", key.String())
}

// browserInstanceSnapshot 当前池状态（诊断/测试用）。
func browserInstanceSnapshot() map[string]int {
	out := make(map[string]int)
	browserPool.mu.Lock()
	defer browserPool.mu.Unlock()
	for k, list := range browserPool.instances {
		n := 0
		for _, in := range list {
			in.mu.Lock()
			if !in.closed {
				n++
			}
			in.mu.Unlock()
		}
		if n > 0 {
			out[k.String()] = n
		}
	}
	return out
}

// browserInstanceKeyOf 由任务/配置解析实例 key（供 acquireBrowser 与测试共用）。
func browserInstanceKeyOf(proxy, userAgent, chromePath string, headless bool) browserInstanceKey {
	return browserInstanceKey{
		Proxy:      strings.TrimSpace(proxy),
		UserAgent:  strings.TrimSpace(userAgent),
		ChromePath: strings.TrimSpace(chromePath),
		Headless:   headless,
	}
}
