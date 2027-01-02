package aiAgent

import (
	"context"
	"encoding/base64"
	"fmt"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/scanfilter"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// ============================================================================
// browser_traffic —— 浏览器请求的监控与网络层拦截（2027-01-01 新增）
// ============================================================================
// 工具级门禁只看得到 AI 自己发起的那一次调用；页面加载后自己发的 XHR / fetch / 子资源 /
// 重定向此前不经过任何门禁。这里给每个标签页挂 CDP 监听：
//   - Network.requestWillBeSent / responseReceived：**全部**请求入流水（开关关也记，成本极低）；
//   - trafficGuard 开启时启用 Fetch 域：请求在**发出之前**被 requestPaused 挂起，命中
//     「全局扫描过滤规则 / 已学到的写链接」的请求用 FailRequest 在网络层阻断，其余放行。
// 为什么用 Fetch 而不是只听 Network：Network 只能观察，请求已经发出去了。代价是每个请求多一次
// CDP 往返，所以只在本开关开启时启用（关闭时行为与此前完全一致）。
// 页面级请求**不走人工审批、不过 LLM**：一个页面并发几十个请求，逐个挂起等人会把页面拖死。
// 方案：TestSecVulnService/md/AI-ARTEX融合设计方案-第五轮.md（T）。
// ============================================================================

// browserTrafficHooks 标签页监听 → 会话流水的回调（由 attachBrowserTraffic 注入；nil = 不监控）
type browserTrafficHooks struct {
	// onRequest 新请求入账；requestKey = CDP RequestID，供 onResponse 回填状态码
	onRequest  func(tabIdx int, requestKey, method, url string)
	onResponse func(requestKey, status string)
	// decide 页面级请求的拦截判定（true = 在网络层阻断）
	decide    func(method, url, headers, body string) (rule string, block bool)
	onBlocked func(tabIdx int, url, rule string)
}

// installTrafficMonitor 给一个标签页注册流量监听。必须在首次导航之前调用（addTabLocked 里）。
func installTrafficMonitor(ctx context.Context, tabIdx int, hooks *browserTrafficHooks) {
	// 必须是 chromedp 上下文：ListenTarget 对普通 context 直接 panic（单测会用普通 context）。
	if hooks == nil || chromedp.FromContext(ctx) == nil {
		return
	}
	withFetch := trafficGuardEnabled()

	// 启用域名要**同步**做：标签页是懒创建的，若放到 goroutine 里，紧接着的导航可能抢在
	// Fetch.enable 之前发出，首批请求就漏拦了。
	// ★ 不能用派生的带超时子上下文：chromedp 在首个 Run 时才真正创建标签页目标，并把该上下文
	//   当作目标生命周期的一部分——子上下文一 cancel，整个标签页随即失效（导航报 context canceled）。
	//   这里直接用标签页自身的上下文；浏览器实例已在池里，启用域名通常只需几毫秒。
	acts := []chromedp.Action{network.Enable()}
	if withFetch {
		acts = append(acts, fetch.Enable().WithPatterns([]*fetch.RequestPattern{{URLPattern: "*"}}))
	}
	_ = chromedp.Run(ctx, acts...)

	chromedp.ListenTarget(ctx, func(ev interface{}) {
		switch e := ev.(type) {
		case *network.EventRequestWillBeSent:
			if e == nil || e.Request == nil || !isHTTPURL(e.Request.URL) {
				return
			}
			// Fetch 拦截开启时以 requestPaused 为准入账点（那里才知道放行还是阻断）
			if withFetch {
				return
			}
			hooks.onRequest(tabIdx, string(e.RequestID), e.Request.Method, e.Request.URL)
		case *network.EventResponseReceived:
			if e == nil || e.Response == nil {
				return
			}
			hooks.onResponse(string(e.RequestID), fmt.Sprintf("%d", e.Response.Status))
		case *fetch.EventRequestPaused:
			if e == nil || e.Request == nil {
				return
			}
			req := e.Request
			if !isHTTPURL(req.URL) {
				go continuePaused(ctx, e.RequestID)
				return
			}
			// 监听回调跑在 chromedp 的事件分派协程上，里面同步 chromedp.Run 会互等（死锁）——
			// 取请求体 / 放行 / 阻断全部放到独立协程；请求在此之前保持挂起，不会漏出去。
			hdrs := headerLines(req.Headers)
			go func(id fetch.RequestID, method, u, inline string, hasBody bool) {
				body := inline
				if body == "" && hasBody {
					body = getPausedRequestBody(ctx, id)
				}
				if rule, block := hooks.decide(method, u, hdrs, body); block {
					hooks.onBlocked(tabIdx, u, rule)
					_ = chromedp.Run(ctx, fetch.FailRequest(id, network.ErrorReasonAccessDenied))
					return
				}
				hooks.onRequest(tabIdx, string(id), method, u)
				_ = chromedp.Run(ctx, fetch.ContinueRequest(id))
			}(e.RequestID, req.Method, req.URL, postDataEntriesText(req), req.HasPostData)
		}
	})
}

// postDataEntriesText 把请求体分片（base64 字节）拼回文本；没有分片返回空串
func postDataEntriesText(req *network.Request) string {
	if req == nil || len(req.PostDataEntries) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, en := range req.PostDataEntries {
		if en == nil {
			continue
		}
		if b, err := base64.StdEncoding.DecodeString(en.Bytes); err == nil {
			sb.Write(b)
		} else {
			sb.WriteString(en.Bytes)
		}
	}
	return truncateRunes(sb.String(), 64*1024)
}

// getPausedRequestBody 分片为空时按协议再取一次请求体（大 body Chromium 不内联）；取不到按空处理
func getPausedRequestBody(ctx context.Context, id fetch.RequestID) string {
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body := ""
	_ = chromedp.Run(cctx, chromedp.ActionFunc(func(ctx context.Context) error {
		b, err := network.GetRequestPostData(network.RequestID(id)).Do(ctx)
		if err == nil {
			body = string(b)
		}
		return err
	}))
	return truncateRunes(body, 64*1024)
}

func headerLines(h network.Headers) string {
	hdrs := make([]string, 0, len(h))
	for k, v := range h {
		hdrs = append(hdrs, k+": "+fmt.Sprintf("%v", v))
	}
	sort.Strings(hdrs)
	return strings.Join(hdrs, "\n")
}

func continuePaused(ctx context.Context, id fetch.RequestID) {
	_ = chromedp.Run(ctx, fetch.ContinueRequest(id))
}

func failPaused(ctx context.Context, id fetch.RequestID) {
	_ = chromedp.Run(ctx, fetch.FailRequest(id, network.ErrorReasonAccessDenied))
}

// isHTTPURL 只监控 / 拦截 http(s) 请求；data: / about: / blob: 不算
func isHTTPURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// attachBrowserTraffic 会话取到浏览器后注入流水钩子（acquireBrowser 调用）
func (s *Session) attachBrowserTraffic(bs *BrowserSession) {
	if bs == nil {
		return
	}
	bs.traffic = &browserTrafficHooks{
		onRequest: func(tabIdx int, requestKey, method, url string) {
			e := s.recordTraffic(trafficEntry{Source: "browser", Tool: fmt.Sprintf("browser_tab%d", tabIdx), Method: method, URL: url, Verdict: trafficPassed})
			s.mu.Lock()
			if s.browserReqSeq == nil {
				s.browserReqSeq = make(map[string]int, 64)
			}
			if len(s.browserReqSeq) < 2000 {
				s.browserReqSeq[requestKey] = e.Seq
			}
			s.mu.Unlock()
		},
		onResponse: func(requestKey, status string) { s.updateTrafficStatusByKey(requestKey, status) },
		decide: func(method, url, headers, body string) (string, bool) {
			if !trafficGuardEnabled() {
				return "", false
			}
			scanFilterMu.RLock()
			cfg := scanFilterCfg
			scanFilterMu.RUnlock()
			if cfg.Enabled && len(cfg.Rules) > 0 {
				if r, blocked := scanfilter.Blocked(cfg, scanfilter.Ctx{URL: url, Method: method, Headers: headers, Body: body}); blocked {
					return scanfilter.Describe(r), true
				}
			}
			if src, blocked := s.LearnedLinkBlocked(url); blocked {
				return src, true
			}
			return "", false
		},
		onBlocked: func(tabIdx int, url, rule string) {
			s.recordTraffic(trafficEntry{Source: "browser", Tool: fmt.Sprintf("browser_tab%d", tabIdx), URL: url, Verdict: trafficBlocked, Rule: rule})
			s.SendProgress(conf.AiEventWarn,
				conf.LangStr("ai.Traffic-06", "流量拦截: 浏览器页面发起的请求已在网络层阻断 - ")+truncateRunes(url, 120)+" - "+truncateRunes(rule, 80),
				"browser", "", url, "", "")
			s.addStep(map[string]any{"step": "traffic_browser_blocked", "url": url, "rule": rule, "tab": tabIdx, "time": time.Now().Format("15:04:05")})
		},
	}
}

// updateTrafficStatusByKey 按 CDP RequestID 回填状态码
func (s *Session) updateTrafficStatusByKey(requestKey, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seq, ok := s.browserReqSeq[requestKey]
	if !ok {
		return
	}
	for i := len(s.trafficLog) - 1; i >= 0; i-- {
		if s.trafficLog[i].Seq == seq {
			s.trafficLog[i].Status = status
			return
		}
	}
}
