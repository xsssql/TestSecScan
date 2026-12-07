package aiAgent

import (
	"os"
	"strings"
	"testing"

	"github.com/TestSecTcpSec/scanfilter"
)

// withScanFilter 临时设置包级规则集，测试结束后还原（避免污染同包其它用例）。
func withScanFilter(t *testing.T, cfg scanfilter.Config) {
	t.Helper()
	scanFilterMu.Lock()
	old := scanFilterCfg
	scanFilterCfg = cfg
	scanFilterMu.Unlock()
	t.Cleanup(func() {
		scanFilterMu.Lock()
		scanFilterCfg = old
		scanFilterMu.Unlock()
	})
}

// TestLearnWriteLinksFromBodyAndBlockSimilar AI 侧的"写链接学习 → 相似链接拦截"闭环。
//
// 场景：AI 打开一个后台首页，页面里有个"清除缓存"按钮，但它的 href（/sys/doTask?id=9）
// 里没有任何写关键词——只靠 URL 规则发现不了。学完之后，AI 只要去请求这个链接或与它
// 相似的链接，就必须被拦下。
func TestLearnWriteLinksFromBodyAndBlockSimilar(t *testing.T) {
	withScanFilter(t, scanfilter.Default())
	s := &Session{}

	page := `<html><body>
	  <a href="/admin/userList">用户列表</a>
	  <a href="/sys/doTask?id=9" class="btn">清除缓存</a>
	</body></html>`
	if n := s.LearnWriteLinksFromBody("http://a.com/admin/index", page); n == 0 {
		t.Fatal("应从未访问过的页面里枚举出写链接")
	}
	if s.LearnedWriteLinkCount() == 0 {
		t.Fatal("学习结果应被记住")
	}

	blocked := []string{
		"http://a.com/sys/doTask?id=9", // 完全命中
		"http://a.com/sys/doTask/now",  // 相似（路径段连续子序列）
		"http://b.com/sys/doTask?id=9", // 跨 host 同路径
	}
	for _, u := range blocked {
		if src, ok := s.LearnedLinkBlocked(u); !ok {
			t.Errorf("%s 应被拦截（学到的写链接）", u)
		} else if src == "" {
			t.Errorf("%s 拦截时应给出命中来源", u)
		}
	}
	allowed := []string{
		"http://a.com/admin/userList",
		"http://a.com/api/product/detail?id=1",
	}
	for _, u := range allowed {
		if src, ok := s.LearnedLinkBlocked(u); ok {
			t.Errorf("%s 不应被拦截，来源=%s", u, src)
		}
	}
}

// TestLearnWriteLinksEnglishAnchor 英文锚文本（Clear Cache）同样要能枚举与拦截。
func TestLearnWriteLinksEnglishAnchor(t *testing.T) {
	withScanFilter(t, scanfilter.Default())
	s := &Session{}
	if n := s.LearnWriteLinksFromBody("http://a.com/home", `<a href="/x/task?a=1">Clear Cache</a>`); n == 0 {
		t.Fatal("英文锚文本应能枚举出写链接")
	}
	if _, ok := s.LearnedLinkBlocked("http://a.com/x/task?a=1"); !ok {
		t.Fatal("英文写链接目标应被拦截")
	}
}

// TestLearnWriteLinksSkipsNonHTML 非 HTML 输出（JSON/纯文本）不应产生任何学习结果。
func TestLearnWriteLinksSkipsNonHTML(t *testing.T) {
	withScanFilter(t, scanfilter.Default())
	s := &Session{}
	if n := s.LearnWriteLinksFromBody("http://a.com/api/list", `{"code":0,"data":[{"id":1}]}`); n != 0 {
		t.Fatalf("JSON 响应不该学到链接，实际 %d 条", n)
	}
	if _, ok := s.LearnedLinkBlocked("http://a.com/api/list"); ok {
		t.Fatal("无学习结果时不得拦截")
	}
}

// TestLearnedLinkGateRespectsMasterSwitch 总开关关闭 / 无规则时，学习与拦截都必须是空操作。
func TestLearnedLinkGateRespectsMasterSwitch(t *testing.T) {
	withScanFilter(t, scanfilter.Empty())
	s := &Session{}
	if n := s.LearnWriteLinksFromBody("http://a.com/home", `<a href="/clear">清除</a>`); n != 0 {
		t.Fatal("总开关关闭时不应学习")
	}
	// 即使手动塞了记录，总开关关闭也必须放行
	s.learnedWriteLinks = map[string]string{"http://a.com/clear": "http://a.com/clear [l1]"}
	if _, ok := s.LearnedLinkBlocked("http://a.com/clear"); ok {
		t.Fatal("总开关关闭时必须放行")
	}
}

// TestLearnedLinkBlockedNilSafe 空会话/空 URL 不得 panic（门禁在每个工具调用前都会跑）。
func TestLearnedLinkBlockedNilSafe(t *testing.T) {
	var s *Session
	if _, ok := s.LearnedLinkBlocked("http://a.com/x"); ok {
		t.Fatal("nil 会话应放行")
	}
	if n := s.LearnWriteLinksFromBody("http://a.com/x", "<a href='/a'>删除</a>"); n != 0 {
		t.Fatal("nil 会话不应学习")
	}
	if s.LearnedWriteLinkCount() != 0 {
		t.Fatal("nil 会话计数应为 0")
	}
	withScanFilter(t, scanfilter.Default())
	if _, ok := (&Session{}).LearnedLinkBlocked(""); ok {
		t.Fatal("空 URL 应放行")
	}
}

// TestLearnWriteLinksFromRenderedDOMShape 学习器必须能吃下"渲染后的 DOM"文本。
//
// 场景（JS 渲染）：原始响应只是个空壳 `<div id="app"></div>`，写按钮的链接是 JS 渲染出来的。
// 浏览器工具读到的 outerHTML 就是渲染后的 DOM——这里用一份"渲染后 DOM"的样本来验证
// 学习链路（真正的 chromedp 取 DOM 见 learnWriteLinksFromRenderedDOM，e2e 依赖真实浏览器，
// 单测只覆盖它下游的纯逻辑）。
func TestLearnWriteLinksFromRenderedDOMShape(t *testing.T) {
	withScanFilter(t, scanfilter.Default())
	s := &Session{}

	// 渲染后的 DOM：菜单与按钮都由 JS 生成（原始 HTML 里没有）
	renderedDOM := `<html><head><base href="/app/"></head><body>
	  <div id="app">
	    <nav><a href="/user/list">用户列表</a></nav>
	    <button class="danger" onclick="clearCache()">清除缓存</button>
	    <a href="/sys/doTask?id=9"><span>一键</span>清除</a>
	    <script>function clearCache(){fetch('/sys/doTask?id=9',{method:'POST'})}</script>
	  </div>
	</body></html>`
	if n := s.LearnWriteLinksFromBody("http://a.com/app/index", renderedDOM); n == 0 {
		t.Fatal("渲染后的 DOM 里应能学到写链接")
	}
	// 相对路径按 <base href="/app/"> 解析后入库
	if _, ok := s.LearnedLinkBlocked("http://a.com/app/sys/doTask?id=9"); !ok {
		t.Fatalf("渲染 DOM 里枚举出的写链接应被拦截，已学 %d 条", s.LearnedWriteLinkCount())
	}
	if _, ok := s.LearnedLinkBlocked("http://a.com/app/user/list"); ok {
		t.Fatal("只读菜单链接不应被拦截")
	}
}

// TestLearnWriteLinksWiringGuard 接线守卫：浏览器导航/点击后必须调用渲染 DOM 学习。
//
// 这条链路没有编译期约束——删掉那一行调用不会报错，只会静默失去"JS 渲染页面的写链接保护"。
// 与控制器 dispatch/aiChannelWrap_test.go 同属源码级回归守卫。
func TestLearnWriteLinksWiringGuard(t *testing.T) {
	src, err := os.ReadFile("tool_browser.go")
	if err != nil {
		t.Fatalf("读 tool_browser.go 失败: %v", err)
	}
	code := string(src)
	if n := strings.Count(code, "learnWriteLinksFromRenderedDOM("); n < 3 {
		t.Fatalf("learnWriteLinksFromRenderedDOM 应至少有 3 处出现（定义 + 导航 + 点击），实际 %d 处", n)
	}
	if !strings.Contains(code, `chromedp.OuterHTML("html"`) {
		t.Fatal("渲染 DOM 学习必须通过 chromedp.OuterHTML 取渲染后的 DOM")
	}
	// 学习必须在 readyCtx 被 cancel 之前调用，否则 chromedp 会直接超时返回
	nav := code[strings.Index(code, "func executeBrowserNavigate"):]
	nav = nav[:strings.Index(nav, "\n}\n")]
	learnAt := strings.Index(nav, "learnWriteLinksFromRenderedDOM(")
	cancelAt := strings.Index(nav, "readyCancel()")
	if learnAt < 0 || cancelAt < 0 || learnAt > cancelAt {
		t.Fatal("导航路径上的 DOM 学习必须在 readyCancel() 之前（否则 ctx 已取消，读 DOM 必失败）")
	}
}

// TestLearnedLinkMaxCap 学习记录有上限，长任务不能把内存吃满。
//
// 注意语义：上限只阻止**新增**，不会淘汰已有记录（已学到的写链接最需要保留）。
func TestLearnedLinkMaxCap(t *testing.T) {
	withScanFilter(t, scanfilter.Default())
	s := &Session{learnedWriteLinks: make(map[string]string, learnedLinkMax)}
	for i := 0; i < learnedLinkMax; i++ {
		s.learnedWriteLinks["http://a.com/clear/"+itoa(i)] = "x"
	}
	if n := s.LearnWriteLinksFromBody("http://a.com/home", `<a href="/clear/new">清除</a>`); n != 0 {
		t.Fatalf("达到上限后不应再新增，实际新增 %d 条", n)
	}
	if s.LearnedWriteLinkCount() != learnedLinkMax {
		t.Fatalf("学习记录数应保持 %d，实际 %d", learnedLinkMax, s.LearnedWriteLinkCount())
	}
}
