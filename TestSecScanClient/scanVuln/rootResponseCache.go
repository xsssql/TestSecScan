package scanVuln

// ============================================================
// 根页面响应缓存（2026-10-20）
// ============================================================
//
// 用户报障：很多 POC 模板的**第一个请求就是 `Url: /`**（等价于访问域名首页），
// 几千份模板逐个跑一遍 ⇒ 同一域名首页被重复请求成百上千次，既慢又容易把目标打挂。
//
// 缓存口径（只缓存"根页面"这种稳定、幂等的请求）：
//   - 方法只允许 GET；URL 路径必须是 `/`（或空）且**没有 query**；请求体为空；
//   - 按 **任务 + scheme://host + Cookie + Authorization** 分键（不同认证态首页内容不同）；
//   - 只缓存可响应的结果（2xx/3xx）；4xx/5xx 不缓存，避免把临时错误固化；
//   - TTL 10 分钟（任务结束也会清空）；命中时直接复用响应，不再发包、不再触发
//     AutoHook/全局检测（第一次真实请求已经检查过，重复检查只会产生重复记录）。
//
// 注意：缓存的是"响应快照"，不是"漏洞结论"。模板的 MatchRules 仍会逐条对这份响应求值，
// 所以不同模板复用同一份首页响应不会互相影响判定。

import (
	"crypto/sha1"
	"encoding/hex"
	"net/url"
	"strings"
	"sync"
	"time"

	T "github.com/xsssql/tools/tools"
)

const rootResponseCacheTTL = 10 * time.Minute

type cachedRootResponse struct {
	resp    *T.HttpResponse
	elapsed time.Duration
	at      time.Time
}

type rootResponseCache struct {
	mu sync.Mutex
	m  map[string]cachedRootResponse
}

var rootResponseCaches sync.Map // TaskIde -> *rootResponseCache

// ClearRootResponseCache 清掉某任务的根页面缓存（任务开始时调用）。
func ClearRootResponseCache(taskIde string) {
	if taskIde == "" {
		return
	}
	rootResponseCaches.Delete(taskIde)
}

func rootCacheOf(taskIde string) *rootResponseCache {
	if taskIde == "" {
		return nil
	}
	if v, ok := rootResponseCaches.Load(taskIde); ok {
		if c, _ := v.(*rootResponseCache); c != nil {
			return c
		}
	}
	c := &rootResponseCache{m: make(map[string]cachedRootResponse)}
	actual, _ := rootResponseCaches.LoadOrStore(taskIde, c)
	if a, _ := actual.(*rootResponseCache); a != nil {
		return a
	}
	return c
}

// rootRequestKey 判断是否"根页面 GET"并返回缓存键。
//
// 只认：GET + 路径 `/` + 无 query + 无请求体。带 payload 的注入请求（query/body 非空）
// 绝不进缓存 —— 它们要的是每一次的真实响应。
func rootRequestKey(req *T.HttpRequest) (string, bool) {
	if req == nil {
		return "", false
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method != "GET" {
		return "", false
	}
	if len(req.PostData) > 0 {
		return "", false
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || u.Host == "" {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	if p := strings.TrimSpace(u.Path); p != "" && p != "/" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	// 协议头也必须进键：POC 可能把 payload 放在自定义头里（不同 payload 的根页面响应可能不同），
	// 只按 URL/Cookie 分键会把上一次的响应错误地复用给下一次。取哈希避免键过长。
	headSum := sha1.Sum([]byte(req.Headers))
	key := method + "|" + scheme + "://" + strings.ToLower(u.Host) + "/|" + req.Cookie + "|" + hex.EncodeToString(headSum[:8])
	return key, true
}

// getRootCachedResponse 取根页面缓存（命中返回响应副本与原耗时）。
func getRootCachedResponse(taskIde string, req *T.HttpRequest) (*T.HttpResponse, time.Duration, bool) {
	key, ok := rootRequestKey(req)
	if !ok {
		return nil, 0, false
	}
	c := rootCacheOf(taskIde)
	if c == nil {
		return nil, 0, false
	}
	c.mu.Lock()
	item, found := c.m[key]
	if found && time.Since(item.at) > rootResponseCacheTTL {
		delete(c.m, key)
		found = false
	}
	c.mu.Unlock()
	if !found || item.resp == nil {
		return nil, 0, false
	}
	// 返回浅拷贝：调用方只读，但避免把同一指针塞进多个快照后被意外改写。
	cp := *item.resp
	return &cp, item.elapsed, true
}

// putRootCachedResponse 写入根页面缓存（只缓存可响应的 2xx/3xx）。
func putRootCachedResponse(taskIde string, req *T.HttpRequest, resp *T.HttpResponse, elapsed time.Duration) {
	if resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return
	}
	key, ok := rootRequestKey(req)
	if !ok {
		return
	}
	c := rootCacheOf(taskIde)
	if c == nil {
		return
	}
	cp := *resp
	c.mu.Lock()
	c.m[key] = cachedRootResponse{resp: &cp, elapsed: elapsed, at: time.Now()}
	c.mu.Unlock()
}
