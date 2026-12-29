package aiAgent

// egress.go —— 出站噪声治理（2026-12-19，R8；借鉴 ARTEX egress/ 与 traffic/pace.go）
//
// 给 http_request / batch_request / crawl_site / POC 验证共用的出站请求加一层节流：
//   每 host 令牌桶 + 并发上限、全局并发上限、发送前随机抖动（≤250ms）、
//   429/503 后按 Retry-After 对该 host 退避（取不到头则 5s，封顶 60s）。
// 四档：off（默认，零改动）/ quiet / balanced / aggressive，环境变量 TSS_AI_EGRESS_MODE 选择。
//
// 没做的：ARTEX 的「同任务相同 GET 合并」——这里的响应体按任务页面编码、按请求头变化，
// 合并后返回同一份响应容易把编码/cookie 差异抹平，收益小于风险，暂不做。
// 扫描节点（POC 扫描）的出站不经过这里，另算。

import (
	"context"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	envEgressMode = "TSS_AI_EGRESS_MODE" // off（默认）/ quiet / balanced / aggressive
	envAssessUa   = "TSS_AI_ASSESS_UA"   // =1 评估 UA（默认关）
)

type egressProfile struct {
	perHostRate float64       // 每 host 平均速率（次/秒）
	burst       int           // 每 host 突发
	perHostConc int           // 每 host 并发上限
	globalConc  int           // 全局并发上限
	jitter      time.Duration // 发送前最大抖动
}

var egressProfiles = map[string]egressProfile{
	"quiet":      {perHostRate: 2, burst: 1, perHostConc: 2, globalConc: 4, jitter: 250 * time.Millisecond},
	"balanced":   {perHostRate: 6, burst: 3, perHostConc: 4, globalConc: 12, jitter: 100 * time.Millisecond},
	"aggressive": {perHostRate: 20, burst: 8, perHostConc: 8, globalConc: 32, jitter: 0},
}

const (
	egressBackoffDefault = 5 * time.Second
	egressBackoffMax     = 60 * time.Second
)

// egressEnabled 当前是否启用节流
func egressEnabled() bool {
	_, ok := egressProfiles[strings.ToLower(strings.TrimSpace(hardString(envEgressMode, "egressMode")))]
	return ok
}

type egressHost struct {
	tokens  float64   // 令牌桶当前令牌数
	last    time.Time // 上次补充令牌的时间
	sem     chan struct{}
	backoff time.Time // 该 host 的退避截止时间
}

// take 按令牌桶取一个令牌：够则立刻取走并返回 0；不够返回需要等待的时长（不修改状态）
func (h *egressHost) take(now time.Time, p egressProfile) time.Duration {
	if h.last.IsZero() {
		h.last = now
		h.tokens = float64(p.burst)
	} else {
		h.tokens += now.Sub(h.last).Seconds() * p.perHostRate
		if h.tokens > float64(p.burst) {
			h.tokens = float64(p.burst)
		}
		h.last = now
	}
	if h.tokens >= 1 {
		h.tokens--
		return 0
	}
	return time.Duration((1 - h.tokens) / p.perHostRate * float64(time.Second))
}

var (
	egressMu     sync.Mutex
	egressHosts  = map[string]*egressHost{}
	egressGlobal chan struct{}
	egressMode   string
)

func egressProfileNow() (egressProfile, string, bool) {
	mode := strings.ToLower(strings.TrimSpace(hardString(envEgressMode, "egressMode")))
	p, ok := egressProfiles[mode]
	return p, mode, ok
}

func egressHostFor(host string, p egressProfile) *egressHost {
	egressMu.Lock()
	defer egressMu.Unlock()
	h := egressHosts[host]
	if h == nil {
		h = &egressHost{sem: make(chan struct{}, p.perHostConc)}
		egressHosts[host] = h
	}
	return h
}

func egressGlobalSem(p egressProfile) chan struct{} {
	egressMu.Lock()
	defer egressMu.Unlock()
	if egressGlobal == nil || cap(egressGlobal) != p.globalConc {
		egressGlobal = make(chan struct{}, p.globalConc)
	}
	return egressGlobal
}

// egressHostOf 从 URL 取 host（小写、去端口）
func egressHostOf(rawURL string) string {
	if !strings.Contains(rawURL, "://") {
		rawURL = "http://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimSpace(rawURL))
	}
	return strings.ToLower(u.Hostname())
}

// egressAcquire 发送前调用：按 profile 等待令牌与并发槽位。ctx 取消时提前返回。
// 返回释放函数（成功取得时非 nil，用完必须调用）。未启用节流时直接返回 nil 释放函数。
func (s *Session) egressAcquire(rawURL string) (release func()) {
	p, _, ok := egressProfileNow()
	if !ok {
		return nil
	}
	host := egressHostOf(rawURL)
	h := egressHostFor(host, p)
	// 抖动
	if p.jitter > 0 {
		j := time.Duration(rand.Int63n(int64(p.jitter) + 1))
		if !sleepCtx(s.Ctx, j) {
			return nil
		}
	}
	// host 退避（429/503 之后）
	egressMu.Lock()
	wait := time.Until(h.backoff)
	egressMu.Unlock()
	if wait > 0 && !sleepCtx(s.Ctx, wait) {
		return nil
	}
	// 每 host 令牌桶（取不到就等，ctx 取消则放弃）
	for {
		egressMu.Lock()
		wait := h.take(time.Now(), p)
		egressMu.Unlock()
		if wait == 0 {
			break
		}
		if !sleepCtx(s.Ctx, wait) {
			return nil
		}
	}
	select {
	case h.sem <- struct{}{}:
	default:
		select {
		case h.sem <- struct{}{}:
		case <-ctxDone(s.Ctx):
			return nil
		}
	}
	g := egressGlobalSem(p)
	select {
	case g <- struct{}{}:
	default:
		select {
		case g <- struct{}{}:
		case <-ctxDone(s.Ctx):
			<-h.sem
			return nil
		}
	}
	return func() {
		<-h.sem
		egressMu.Lock()
		g := egressGlobal
		egressMu.Unlock()
		if g != nil {
			<-g
		}
	}
}

// egressObserve 响应后调用：429/503 记下该 host 的退避窗口
func (s *Session) egressObserve(rawURL string, statusCode int, headers map[string][]string) {
	if statusCode != http.StatusTooManyRequests && statusCode != http.StatusServiceUnavailable {
		return
	}
	d := egressBackoffDefault
	for k, v := range headers {
		if strings.EqualFold(k, "Retry-After") && len(v) > 0 {
			if sec, err := strconv.Atoi(strings.TrimSpace(v[0])); err == nil && sec > 0 {
				d = time.Duration(sec) * time.Second
			}
		}
	}
	if d > egressBackoffMax {
		d = egressBackoffMax
	}
	host := egressHostOf(rawURL)
	egressMu.Lock()
	defer egressMu.Unlock()
	h := egressHosts[host]
	if h == nil {
		h = &egressHost{}
		egressHosts[host] = h
	}
	if until := time.Now().Add(d); until.After(h.backoff) {
		h.backoff = until
	}
}

// ctxDone 无 ctx 时返回永不触发的通道（统一写法）
func ctxDone(ctx context.Context) <-chan struct{} {
	if ctx == nil {
		return make(chan struct{})
	}
	return ctx.Done()
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if ctx == nil {
		time.Sleep(d)
		return true
	}
	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

// taskUserAgent 任务级评估 UA（R8）：TSS_AI_ASSESS_UA=1 且任务 ID 非空时打
// 「TestSecScan-Assessment/<ver> (engagement=<TaskIde>)」，让 SOC 能把流量归因到授权测试；默认不变。
func (s *Session) taskUserAgent() string {
	return assessmentUserAgent(s.Task.TaskIde)
}

func assessmentUserAgent(taskIde string) string {
	if !hardSwitch(envAssessUa, "assessUa", false) || strings.TrimSpace(taskIde) == "" {
		return defaultUserAgent()
	}
	return "TestSecScan-Assessment/" + conf.Version + " (engagement=" + strings.TrimSpace(taskIde) + ")"
}
