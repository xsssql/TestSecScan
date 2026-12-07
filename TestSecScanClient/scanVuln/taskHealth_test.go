package scanVuln

// ============================================================
// 自适应并发状态机护栏（2026-10-20，见 CLAUDE.md 3.703；2026-10-21 重构）
// ============================================================
//
// 用户口径（原文）：域名数少于 100 时，同一域名连续失败 15 次 → 先做多轮原始包存活确认，
// 确认失败才并发折半 + 暂停 60 秒；10→5、5→3、3→2，再触发则挂起任务，每 5 分钟探测一次。
// 延迟基准必须是**随机抽取的 3-5 个原始请求包**（不是 POC 包），阈值 max(3×基准, 6秒)；
// 响应变慢只降并发、不挂起。

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func testProbes() []*HealthProbeRequest {
	return []*HealthProbeRequest{
		{Method: "GET", URL: "http://t.com/index.php", Domain: "t.com"},
	}
}

// deadProbe 模拟"原始包完全无法访问"（确认门失败）。
func deadProbe(*HealthProbeRequest) (bool, time.Duration) { return false, 0 }

func TestNextConcurrencyMatchesUserRule(t *testing.T) {
	cases := []struct {
		old         int
		wantNext    int
		wantSuspend bool
	}{
		{10, 5, false},
		{5, 3, false}, // 2.5 → 3（四舍五入）
		{4, 2, false},
		{3, 2, false}, // 1.5 → 2（四舍五入）
		{2, 2, true},  // 再降为 1 无意义 → 挂起
		{1, 1, true},
	}
	for _, c := range cases {
		got, suspend := nextConcurrency(c.old)
		if got != c.wantNext || suspend != c.wantSuspend {
			t.Fatalf("nextConcurrency(%d) = (%d,%v)，期望 (%d,%v)", c.old, got, suspend, c.wantNext, c.wantSuspend)
		}
	}
}

func TestNewTaskHealthDomainLimit(t *testing.T) {
	ctx := context.Background()
	base := TaskHealthOptions{Context: ctx, TaskIde: "t", Concurrency: 10, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true}
	// 少于 100 个域名：启用
	base.DomainCount = 99
	if h := NewTaskHealth(base); h == nil {
		t.Fatal("99 个域名应启用自适应并发")
	}
	// 100 个及以上：不启用（单个域名故障不该拖低整任务）
	base.DomainCount = 100
	if h := NewTaskHealth(base); h != nil {
		t.Fatal("100 个域名不应启用自适应并发")
	}
	// 并发 <= 0：不启用
	base.DomainCount = 1
	base.Concurrency = 0
	if h := NewTaskHealth(base); h != nil {
		t.Fatal("并发为 0 时不应启用")
	}
	// 没有可用的原始探测包：不启用（避免无确认直接降级）
	base.Concurrency = 10
	base.ProbeRequests = nil
	if h := NewTaskHealth(base); h != nil {
		t.Fatal("没有原始探测包时不应启用（无法确认目标是否真的不可用）")
	}
}

func TestHealthDomainAndCount(t *testing.T) {
	cases := map[string]string{
		"http://Example.COM:8080/a": "example.com",
		"https://a.b/c":             "a.b",
		"example.com:8080":          "example.com",
		"example.com":               "example.com",
		"":                          "",
	}
	for raw, want := range cases {
		if got := healthDomain(raw); got != want {
			t.Errorf("healthDomain(%q)=%q，期望 %q", raw, got, want)
		}
	}
	packs := []conf.HttpCapturedFlow{
		{Domain: "http://a.com:80", URL: "/1"},
		{Domain: "a.com", URL: "/2"}, // 与上一条同域名（去端口）
		{Domain: "http://b.com", URL: "/3"},
		{URL: "http://c.com/x"},
	}
	if got := countDistinctDomains(packs); got != 3 {
		t.Fatalf("去重域名数应为 3（a/b/c），实际 %d", got)
	}
}

// TestNewHealthProbeRequests 随机抽取原始请求包：只取可独立访问的目标、去重、非 GET 改 GET、
// 过滤 Content-Length、保留 Cookie/UA，并带上抓包耗时作为兜底基准。
//
// 2026-10-22：真实被动流量的 URL 只存路径（/x），完整地址在 Domain
// （http://a.com）；必须由 Domain+URL 拼装，否则几乎抽不到探针。
func TestNewHealthProbeRequests(t *testing.T) {
	packs := []conf.HttpCapturedFlow{
		{Method: "GET", Domain: "http://a.com", URL: "/x", RequestHeadersRaw: []byte("Host: a.com\r\nCookie: sid=1\r\nContent-Length: 10\r\n"), ElapsedMs: 120},
		{Method: "POST", Domain: "http://a.com", URL: "/y", RequestHeadersRaw: []byte("User-Agent: Foo\r\n"), RequestBody: []byte("a=1"), ElapsedMs: 80},
		{Method: "GET", URL: "/relative", RequestHeadersRaw: []byte("Host: a.com\r\n")}, // 无 Domain 的相对路径不可探测
		{Method: "GET", Domain: "http://a.com", URL: "/x"},                              // 与第 1 条重复
		{Method: "GET", Domain: "http://http", URL: "/bad"},                             // 畸形域名（http 被当成主机）必须跳过
		{Method: "GET", Domain: "https://b.com", URL: "/1"},
		{Method: "GET", Domain: "https://b.com", URL: "/2"},
		{Method: "GET", Domain: "https://b.com", URL: "/3"},
		{Method: "GET", Domain: "https://b.com", URL: "/4"},
	}
	probes := NewHealthProbeRequests(packs)
	if len(probes) < healthProbeMinCount || len(probes) > healthProbeMaxCount {
		t.Fatalf("应随机抽取 %d-%d 个原始包，实际 %d", healthProbeMinCount, healthProbeMaxCount, len(probes))
	}
	seen := map[string]bool{}
	for _, p := range probes {
		if p.Method != "GET" {
			t.Errorf("探测方法必须为 GET（避免重复提交副作用），实际 %q", p.Method)
		}
		if len(p.Body) != 0 {
			t.Errorf("GET 探测不应带 body，实际 %q", string(p.Body))
		}
		if !stringsHasScheme(p.URL) {
			t.Errorf("探测 URL 必须是绝对地址，实际 %q", p.URL)
		}
		if strings.Contains(p.URL, "http://http") {
			t.Errorf("畸形目标（http 被当成主机）绝不能进入探测集: %q", p.URL)
		}
		if seen[p.URL] {
			t.Errorf("探测 URL 不应重复: %s", p.URL)
		}
		seen[p.URL] = true
	}
	// 第 1 条 GET 是稳定候选：其 Cookie 保留、Content-Length 去掉、BaselineMs 透传。
	found := false
	for _, p := range probes {
		if p.URL == "http://a.com/x" {
			found = true
			if !stringsContains(p.Headers, "Cookie: sid=1") {
				t.Errorf("探测头应保留 Cookie，实际 %q", p.Headers)
			}
			if stringsContains(strings.ToLower(p.Headers), "content-length") {
				t.Errorf("探测头不能带 Content-Length，实际 %q", p.Headers)
			}
			if p.BaselineMs != 120 {
				t.Errorf("BaselineMs 应透传抓包耗时 120，实际 %d", p.BaselineMs)
			}
		}
	}
	if !found {
		t.Fatalf("随机抽样应覆盖到 http://a.com/x（不足 5 个时全部保留），实际 %+v", probes)
	}
	if got := NewHealthProbeRequests([]conf.HttpCapturedFlow{{Method: "GET", URL: "/relative"}}); got != nil {
		t.Fatalf("没有可探测目标时应返回 nil，实际 %+v", got)
	}
}

// TestNewHealthProbeRequestsPrefersSuccessfulOriginalFlows 探测样本直接取原始接口，
// 并优先抓包时有响应的接口；不能退化成域名根路径（2026-10-22 用户口径）。
func TestNewHealthProbeRequestsPrefersSuccessfulOriginalFlows(t *testing.T) {
	packs := []conf.HttpCapturedFlow{
		{Method: "GET", Domain: "http://only-interface.local", URL: "/api/health", IsRequestSuccess: true},
		{Method: "GET", Domain: "http://only-interface.local", URL: "/a", IsRequestSuccess: false},
		{Method: "GET", Domain: "http://only-interface.local", URL: "/b", IsRequestSuccess: false},
		{Method: "GET", Domain: "http://only-interface.local", URL: "/c", IsRequestSuccess: false},
		{Method: "GET", Domain: "http://only-interface.local", URL: "/d", IsRequestSuccess: false},
	}
	probes := NewHealthProbeRequests(packs)
	if len(probes) != healthProbeMaxCount {
		t.Fatalf("应抽取 %d 个原始接口，实际 %d", healthProbeMaxCount, len(probes))
	}
	foundInterface := false
	for _, p := range probes {
		if p.URL == "http://only-interface.local/api/health" {
			foundInterface = true
		}
		if p.URL == "http://only-interface.local/" {
			t.Errorf("不能把原始接口退化成域名根路径探测: %q", p.URL)
		}
	}
	if !foundInterface {
		t.Fatalf("抓包时有响应的原始接口必须优先入选，实际 %+v", probes)
	}
}

// TestAbsoluteFlowURL 探针地址必须由 Domain+URL 拼装，并拒绝畸形主机（2026-10-22）。
func TestAbsoluteFlowURL(t *testing.T) {
	cases := []struct {
		name string
		flow conf.HttpCapturedFlow
		want string
	}{
		{"路径+http域名", conf.HttpCapturedFlow{Domain: "http://10.10.10.192:811", URL: "/index.php?a=1"}, "http://10.10.10.192:811/index.php?a=1"},
		{"路径+纯host", conf.HttpCapturedFlow{Domain: "10.10.10.192:811", URL: "/x"}, "http://10.10.10.192:811/x"},
		{"路径+TLS补https", conf.HttpCapturedFlow{Domain: "10.10.10.192:811", URL: "/x", TLS: "HTTPS"}, "https://10.10.10.192:811/x"},
		{"空路径补/", conf.HttpCapturedFlow{Domain: "http://a.com"}, "http://a.com/"},
		{"已是绝对URL", conf.HttpCapturedFlow{Domain: "http://ignored", URL: "https://b.com/y"}, "https://b.com/y"},

		{"畸形域名http", conf.HttpCapturedFlow{Domain: "http://http", URL: "/x"}, ""},
		{"裸http域名", conf.HttpCapturedFlow{Domain: "http", URL: "/x"}, ""},
		{"相对路径无Domain", conf.HttpCapturedFlow{URL: "/x"}, ""},
		{"绝对URL主机为http", conf.HttpCapturedFlow{URL: "http://http/x"}, ""},
		{"空域名空URL", conf.HttpCapturedFlow{}, ""},
	}
	for _, c := range cases {
		if got := absoluteFlowURL(c.flow); got != c.want {
			t.Errorf("%s: absoluteFlowURL() = %q, 期望 %q", c.name, got, c.want)
		}
	}
}

// TestHealthDomainRejectsProtocolKeywordHost 域名标签不能是协议词（2026-10-22）。
// 旧实现把 "http" 原样当域名，日志出现 `域名[http]`，健康监测对不存在的主机累计失败。
func TestHealthDomainRejectsProtocolKeywordHost(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"http", ""},
		{"https", ""},
		{"HTTP", ""},
		{"http://http", ""},
		{"https://http/x", ""},
		{"http://", ""},
		{"/index.php", ""},
		{"?a=1", ""},
		{"#frag", ""},
		{"http:8080", ""},
		{"http://10.10.10.192:811/x", "10.10.10.192"},
		{"10.10.10.192:811", "10.10.10.192"},
		{"Example.COM", "example.com"},
		{"ws://example.com/ws", "example.com"},
	}
	for _, c := range cases {
		if got := healthDomain(c.raw); got != c.want {
			t.Errorf("healthDomain(%q) = %q, 期望 %q", c.raw, got, c.want)
		}
	}
}

// TestTaskHealthObserveIgnoresMalformedURL 畸形 URL 的失败不能计入域名失败（2026-10-22）。
func TestTaskHealthObserveIgnoresMalformedURL(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-bad-url", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()

	for i := 0; i < domainFailureThreshold*2; i++ {
		h.Observe("http", errors.New("dial tcp: lookup http: no such host"), 0, 0)
	}
	h.mu.Lock()
	bad := h.domains["http"]
	unknown := h.domains["unknown"]
	h.mu.Unlock()
	if bad != nil || unknown != nil {
		t.Fatalf("畸形 URL 不应创建域名失败计数（http=%v unknown=%v）", bad, unknown)
	}
	if h.suspended {
		t.Fatal("畸形 URL 累计失败不应把任务挂起")
	}

	// 正常目标仍然参与失败计数。
	h.Observe("http://good.example/x", errors.New("dial tcp: connection refused"), 0, 0)
	h.mu.Lock()
	d := h.domains["good.example"]
	h.mu.Unlock()
	if d == nil || d.failStreak != 1 {
		t.Fatalf("正常目标应累计 1 次失败，实际 %+v", d)
	}
}

func stringsHasScheme(u string) bool {
	return len(u) >= 7 && u[:7] == "http://" || len(u) >= 8 && u[:8] == "https://"
}

func stringsContains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// TestTaskHealthGatePauseAndResume 验证闸门：暂停/挂起期间 Acquire/WaitIfPaused 阻塞，
// 恢复后放行；ctx 取消时立即返回 false（用户停止任务不能被挂起卡住）。
func TestTaskHealthGatePauseAndResume(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t", Concurrency: 4, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用")
	}
	h.probeFn = deadProbe // 不访问真实网络
	if !h.Acquire(ctx) {
		t.Fatal("初始应能获取并发位")
	}
	h.Release()
	if !h.WaitIfPaused(ctx) {
		t.Fatal("未暂停时应放行")
	}

	// 直接置挂起（不触发 degrade 的网络/上报副作用）
	h.mu.Lock()
	h.suspended = true
	h.mu.Unlock()
	waitDone := make(chan bool, 1)
	go func() { waitDone <- h.WaitIfPaused(ctx) }()
	select {
	case <-waitDone:
		t.Fatal("挂起期间 WaitIfPaused 不应返回")
	case <-time.After(80 * time.Millisecond):
	}
	// 恢复：应放行
	h.mu.Lock()
	h.suspended = false
	h.cond.Broadcast()
	h.mu.Unlock()
	select {
	case ok := <-waitDone:
		if !ok {
			t.Fatal("恢复后应返回 true")
		}
	case <-time.After(time.Second):
		t.Fatal("恢复后 WaitIfPaused 未及时返回")
	}

	// ctx 取消：挂起中的等待必须返回 false
	h.mu.Lock()
	h.suspended = true
	h.mu.Unlock()
	cancel()
	if h.WaitIfPaused(ctx) {
		t.Fatal("ctx 已取消时应返回 false")
	}
}

// TestTaskHealthFailureHalvingSequence 端到端验证用户口径的降级序列：
// 10 → 5 → 3 → 2 → 挂起（每个阶段都需要同一域名连续失败 15 次 + 3 轮确认失败）。
func TestTaskHealthFailureHalvingSequence(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-seq", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = deadProbe
	h.confirmGap = 0

	trigger := func() {
		// 每轮触发前清掉确认冷却：否则同一域名 60 秒内只会确认一次。
		h.mu.Lock()
		if d := h.domains["t.com"]; d != nil {
			d.lastConfirmAt = time.Time{}
		}
		h.mu.Unlock()
		for i := 0; i < domainFailureThreshold; i++ {
			h.Observe("http://t.com/api", errors.New("dial timeout"), 0, 0)
		}
	}
	current := func() (int, bool) {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.limit, h.suspended
	}
	clearCooldown := func() {
		h.mu.Lock()
		h.pausedUntil = time.Time{}
		h.mu.Unlock()
	}

	trigger() // 10 → 5
	if got, suspended := current(); got != 5 || suspended {
		t.Fatalf("第 1 次降级后应为并发 5（未挂起），实际 %d/%v", got, suspended)
	}
	clearCooldown()
	trigger() // 5 → 3
	if got, suspended := current(); got != 3 || suspended {
		t.Fatalf("第 2 次降级后应为并发 3，实际 %d/%v", got, suspended)
	}
	clearCooldown()
	trigger() // 3 → 2
	if got, suspended := current(); got != 2 || suspended {
		t.Fatalf("第 3 次降级后应为并发 2，实际 %d/%v", got, suspended)
	}
	clearCooldown()
	trigger() // 2 → 挂起
	if got, suspended := current(); !suspended || got != 2 {
		t.Fatalf("第 4 次触发应挂起并保留并发 2，实际 %d/%v", got, suspended)
	}
}

// TestTaskHealthAliveConfirmationPreventsDegrade 覆盖用户报障：
// 目标站点仍能正常打开，但任务因连续单条 POC 超时被误判"无法访问"而降级。
// 确认门用原始包探测到目标可访问 → 不降并发、不挂起。
func TestTaskHealthAliveConfirmationPreventsDegrade(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-alive", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.confirmGap = 0

	calls := 0
	var probedURL string
	h.probeFn = func(p *HealthProbeRequest) (bool, time.Duration) {
		calls++
		probedURL = p.URL
		return true, 5 * time.Millisecond // 目标仍可访问
	}

	// 15 次传输失败（模拟时间盲注/单条 POC 超时）
	for i := 0; i < domainFailureThreshold; i++ {
		h.Observe("http://t.com/api", errors.New("timeout"), 0, 0)
	}

	h.mu.Lock()
	limit, suspended := h.limit, h.suspended
	h.mu.Unlock()
	if suspended {
		t.Fatal("目标确认可访问时不得挂起")
	}
	if limit != 10 {
		t.Fatalf("目标确认可访问时不得降并发，实际 %d", limit)
	}
	if calls != 1 {
		t.Fatalf("第一轮确认成功应提前结束，实际探测 %d 次", calls)
	}
	if probedURL != "http://t.com/index.php" {
		t.Errorf("确认应使用原始探测包 http://t.com/index.php，实际 %q", probedURL)
	}
}

// TestTaskHealthConfirmationRequiresMultipleRounds：目标确实不可访问时，
// 必须连续 3 轮（有间隔）都失败才降级，不能因一次瞬时波动立即降级。
func TestTaskHealthConfirmationRequiresMultipleRounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-rounds", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.confirmGap = 0 // 间隔本身由常量 confirmProbeGap=2s 保证

	calls := 0
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { calls++; return false, 0 }

	for i := 0; i < domainFailureThreshold; i++ {
		h.Observe("http://t.com/api", errors.New("dial timeout"), 0, 0)
	}

	if calls != confirmProbeRounds {
		t.Fatalf("应连续确认 %d 轮才降级，实际探测 %d 次", confirmProbeRounds, calls)
	}
	h.mu.Lock()
	limit, suspended := h.limit, h.suspended
	h.mu.Unlock()
	if suspended || limit != 5 {
		t.Fatalf("3 轮确认全失败后应 10→5 降级（不挂起），实际 limit=%d suspended=%v", limit, suspended)
	}
}

// TestTaskHealth5xxDoesNotCountAsFailure：单条 payload 打出 500 不代表主机不可用。
func TestTaskHealth5xxDoesNotCountAsFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-5xx", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = deadProbe

	for i := 0; i < domainFailureThreshold*2; i++ {
		h.Observe("http://t.com/index.php?x=<script>", nil, 500, 20*time.Millisecond)
	}
	h.mu.Lock()
	limit, suspended := h.limit, h.suspended
	streak := h.domains["t.com"].failStreak
	h.mu.Unlock()
	if limit != 10 || suspended || streak != 0 {
		t.Fatalf("5xx 不应累计失败：limit=%d suspended=%v failStreak=%d", limit, suspended, streak)
	}
}

// TestTaskHealthLatencyThresholdMaxThreeTimesOrSixSeconds：
// 延迟阈值 = max(3×基准, 6 秒)；每轮取原始包中位数；且延迟触发只降并发、不挂起。
func TestTaskHealthLatencyThresholdMaxThreeTimesOrSixSeconds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-lat", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true, disableRecovery: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()

	var current time.Duration
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { return true, current }
	h.latencyReady = true
	h.latencyBaselineMs = 1000 // 3× = 3s < 6s ⇒ 阈值按 6s

	clearCooldown := func() {
		h.mu.Lock()
		h.pausedUntil = time.Time{}
		h.mu.Unlock()
	}

	// 5s < 6s：连续 3 轮也不降
	current = 5 * time.Second
	for i := 0; i < latencyBreachesToDegrade; i++ {
		h.checkLatency()
	}
	h.mu.Lock()
	if h.limit != 10 {
		h.mu.Unlock()
		t.Fatalf("5s（<6s 阈值）不应降并发，实际 %d", h.limit)
	}
	h.mu.Unlock()

	// 10s > 6s：连续 3 轮降 10→5（不挂起）
	current = 10 * time.Second
	for i := 0; i < latencyBreachesToDegrade; i++ {
		h.checkLatency()
	}
	h.mu.Lock()
	limit, suspended := h.limit, h.suspended
	h.mu.Unlock()
	if suspended {
		t.Fatal("延迟触发不得挂起任务")
	}
	if limit != 5 {
		t.Fatalf("10s（>6s 阈值）应 10→5 降并发，实际 %d", limit)
	}

	// 基准 3s，3× = 9s > 6s ⇒ 阈值按 9s：8s 不触发
	clearCooldown()
	h.mu.Lock()
	h.latencyBaselineMs = 3000
	h.latencyBreaches = 0
	h.mu.Unlock()
	current = 8 * time.Second
	for i := 0; i < latencyBreachesToDegrade; i++ {
		h.checkLatency()
	}
	h.mu.Lock()
	if h.limit != 5 {
		h.mu.Unlock()
		t.Fatalf("8s（<9s 阈值）不应继续降并发，实际 %d", h.limit)
	}
	h.mu.Unlock()

	// 10s > 9s：继续降 5→3
	current = 10 * time.Second
	for i := 0; i < latencyBreachesToDegrade; i++ {
		h.checkLatency()
	}
	h.mu.Lock()
	limit, suspended = h.limit, h.suspended
	h.mu.Unlock()
	if suspended || limit != 3 {
		t.Fatalf("10s（>9s 阈值）应 5→3 降并发且不挂起，实际 limit=%d suspended=%v", limit, suspended)
	}
}

// TestTaskHealthLatencyDoesNotSuspendAtMinimum 并发已到 2 时延迟触发只冷却、不挂起。
func TestTaskHealthLatencyDoesNotSuspendAtMinimum(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-min", Concurrency: 2, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { return true, 10 * time.Second }
	h.latencyReady = true
	h.latencyBaselineMs = 1000
	for i := 0; i < latencyBreachesToDegrade; i++ {
		h.checkLatency()
	}
	h.mu.Lock()
	limit, suspended := h.limit, h.suspended
	h.mu.Unlock()
	if suspended || limit != 2 {
		t.Fatalf("延迟触发在并发 2 时应保持 2 且不挂起，实际 limit=%d suspended=%v", limit, suspended)
	}
}

// TestTaskHealthCurrentLimit 当前生效并发随降级更新（任务列表「并发数」列的数据源）。
func TestTaskHealthCurrentLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-limit", Concurrency: 10, DomainCount: 1, ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = deadProbe
	if got := h.CurrentLimit(); got != 10 {
		t.Fatalf("初始并发应为 10，实际 %d", got)
	}
	if got := taskCurrentConcurrency("t-limit", 10); got != 10 {
		t.Fatalf("taskCurrentConcurrency 应读健康监测的 limit，实际 %d", got)
	}
	h.mu.Lock()
	h.limit = 5
	h.mu.Unlock()
	if got := h.CurrentLimit(); got != 5 {
		t.Fatalf("降级后并发应为 5，实际 %d", got)
	}
	if got := taskCurrentConcurrency("no-such-task", 7); got != 7 {
		t.Fatalf("未启用健康监测时应回退配置并发 7，实际 %d", got)
	}
}

// ── 智能调节线程开关 / 逐步恢复（2026-10-21）────────────────────────────

// TestNewTaskHealthSmartThreadAdjustSwitch 任务关闭「智能调节线程」时不创建监测器：
// 任务始终使用固定并发，不再降级/挂起（GUI 开关语义）。
func TestNewTaskHealthSmartThreadAdjustSwitch(t *testing.T) {
	ctx := context.Background()
	opts := TaskHealthOptions{Context: ctx, TaskIde: "t-switch", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true}
	// 未显式关闭（默认）= 启用
	if h := NewTaskHealth(opts); h == nil {
		t.Fatal("默认应启用智能调节线程")
	}
	opts.SmartThreadAdjustDisabled = true
	if h := NewTaskHealth(opts); h != nil {
		t.Fatal("关闭开关后不应创建健康监测器（应使用固定并发）")
	}
}

// TestTaskHealthGradualRecovery 降级后目标持续正常 → 并发按步长逐级回升到用户设置值，
// 且永远不超过用户设置的上限。
func TestTaskHealthGradualRecovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-recover", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { return true, 100 * time.Millisecond }
	h.mu.Lock()
	h.latencyReady = true
	h.latencyBaselineMs = 1000 // 阈值 max(3s, 6s) = 6s，100ms 属于正常
	h.limit = 2                // 模拟已经降级到 2
	h.mu.Unlock()

	// 连续 3 轮正常才回升一级（步长 = max(1, 10/10) = 1）：2 → 3
	for i := 0; i < recoveryHealthyRounds; i++ {
		h.checkLatency()
	}
	if got := h.CurrentLimit(); got != 3 {
		t.Fatalf("连续 %d 轮正常后应 2→3，实际 %d", recoveryHealthyRounds, got)
	}

	// 持续正常 → 最终回到用户设置的 10，且不越界
	for i := 0; i < 200; i++ {
		h.checkLatency()
	}
	if got := h.CurrentLimit(); got != 10 {
		t.Fatalf("目标持续正常应恢复到用户设置并发 10，实际 %d", got)
	}
	// 已在上限：继续正常也不会越界
	for i := 0; i < 50; i++ {
		h.checkLatency()
	}
	if got := h.CurrentLimit(); got != 10 {
		t.Fatalf("恢复上限应为用户设置并发 10，实际 %d", got)
	}
}

// TestTaskHealthRecoveryResetsOnSlowRound 恢复过程中只要出现一轮变慢/无响应就清零计数，
// 必须重新累计连续正常轮次，避免目标抖动时并发反复冲高。
func TestTaskHealthRecoveryResetsOnSlowRound(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-recover-slow", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()

	var elapsed time.Duration
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { return true, elapsed }
	h.mu.Lock()
	h.latencyReady = true
	h.latencyBaselineMs = 1000
	h.limit = 2
	h.mu.Unlock()

	elapsed = 100 * time.Millisecond
	h.checkLatency()
	h.checkLatency() // 已累计 2 轮正常，还差 1 轮才回升

	elapsed = 10 * time.Second // 超过阈值 6s：本轮变慢
	h.checkLatency()

	h.mu.Lock()
	healthy, breaches := h.healthyRounds, h.latencyBreaches
	h.mu.Unlock()
	if healthy != 0 {
		t.Fatalf("变慢轮次应清零恢复计数，实际 %d", healthy)
	}
	if breaches != 1 {
		t.Fatalf("变慢轮次应累计超限次数 1，实际 %d", breaches)
	}

	// 再正常 2 轮不应回升（计数已清零，需要重新连续 3 轮）
	elapsed = 100 * time.Millisecond
	h.checkLatency()
	h.checkLatency()
	if got := h.CurrentLimit(); got != 2 {
		t.Fatalf("计数清零后仅 2 轮正常不应回升，实际 %d", got)
	}
	h.checkLatency() // 第 3 轮
	if got := h.CurrentLimit(); got != 3 {
		t.Fatalf("重新连续 %d 轮正常后应 2→3，实际 %d", recoveryHealthyRounds, got)
	}
}

// TestTaskHealthRecoveryResetsWhenProbeSilent 原始包完全无响应（目标又不可访问）时
// 清零恢复计数，不凭空回升并发。
func TestTaskHealthRecoveryResetsWhenProbeSilent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-recover-dead", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()

	alive := true
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) {
		if alive {
			return true, 100 * time.Millisecond
		}
		return false, 0
	}
	h.mu.Lock()
	h.latencyReady = true
	h.latencyBaselineMs = 1000
	h.limit = 2
	h.mu.Unlock()

	h.checkLatency()
	h.checkLatency() // 2 轮正常
	alive = false
	h.checkLatency() // 无响应 → 清零

	h.mu.Lock()
	healthy := h.healthyRounds
	h.mu.Unlock()
	if healthy != 0 {
		t.Fatalf("目标无响应时应清零恢复计数，实际 %d", healthy)
	}
	if got := h.CurrentLimit(); got != 2 {
		t.Fatalf("目标无响应时不得回升并发，实际 %d", got)
	}
}

// TestTaskHealthAutoResumeHonorsScheduleWindow 挂起后的自动恢复必须仍在执行时间段内（2026-10-21）。
// 用户口径：扫描时间 18:00~06:00，挂起后探测到网站恢复，但超过 06:00 不允许继续扫描；
// 控制器会把状态 8→3（暂停），节点侧也不能 resume。
func TestTaskHealthAutoResumeHonorsScheduleWindow(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 10, 21, h, m, 0, 0, time.Local) }
	night := conf.ScheduleTask{Type: "daily", StartTime: "18:00", EndTime: "06:00"}

	cases := []struct {
		name     string
		taskType string
		special  string
		schedule conf.ScheduleTask
		now      time.Time
		want     bool
	}{
		{"窗口内晚间", "scheduled", "check", night, at(20, 0), true},
		{"跨午夜凌晨窗口内", "scheduled", "check", night, at(5, 59), true},
		{"结束时刻端点（含端点）", "scheduled", "check", night, at(6, 0), true},
		{"超过结束时间", "scheduled", "check", night, at(6, 1), false},
		{"白天非执行时间段", "scheduled", "check", night, at(12, 0), false},
		{"用户立即扫描不受窗口限制", "scheduled", "user", night, at(12, 0), true},
		{"普通任务不受窗口限制", "normal", "check", night, at(12, 0), true},
		{"全天窗口不限制", "scheduled", "check", conf.ScheduleTask{StartTime: "00:00", EndTime: "23:59"}, at(12, 0), true},
		{"起止相同不限制", "scheduled", "check", conf.ScheduleTask{StartTime: "18:00", EndTime: "18:00"}, at(12, 0), true},
		{"时间格式非法不限制", "scheduled", "check", conf.ScheduleTask{StartTime: "8:00", EndTime: "06:00"}, at(12, 0), true},
		{"同日窗口内", "scheduled", "check", conf.ScheduleTask{StartTime: "09:00", EndTime: "17:00"}, at(12, 0), true},
		{"同日窗口外", "scheduled", "check", conf.ScheduleTask{StartTime: "09:00", EndTime: "17:00"}, at(18, 0), false},
	}
	for _, c := range cases {
		h := &TaskHealth{taskType: c.taskType, specialFlag: c.special, scheduleTask: c.schedule}
		if got := h.autoResumeAllowed(c.now); got != c.want {
			t.Errorf("%s: autoResumeAllowed=%v want %v", c.name, got, c.want)
		}
	}
}

// 任务因目标不可用被挂起后，只要目标恢复响应且仍在扫描周期内，就自动恢复扫描；
// 恢复后沿用低并发，并由健康探测逐步回升（不是直接跳回用户设置值）。
// TestTaskHealthSuspendedAutoResumeAndRecover 覆盖用户口径（2026-10-21）：
// 任务因目标不可用被挂起后，只要目标恢复响应且仍在扫描周期内，就自动恢复扫描；
// 恢复后沿用低并发，并由健康探测逐步回升（不是直接跳回用户设置值）。
func TestTaskHealthSuspendedAutoResumeAndRecover(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-resume", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()
	h.probeFn = func(*HealthProbeRequest) (bool, time.Duration) { return true, 100 * time.Millisecond }

	// 模拟降级到 2 后被挂起（degrade 的挂起分支：suspended=true，limit 保持 2）
	h.mu.Lock()
	h.limit = 2
	h.suspended = true
	h.latencyReady = true
	h.latencyBaselineMs = 1000
	h.mu.Unlock()

	// probeLoop 探测到目标恢复 → resume（自动继续扫描，闸门放行）
	h.resume()
	if !h.WaitIfPaused(ctx) {
		t.Fatal("目标恢复后应自动解除挂起并继续扫描")
	}
	if got := h.CurrentLimit(); got != 2 {
		t.Fatalf("恢复响应后应沿用挂起前的低并发 2（再逐步回升），实际 %d", got)
	}

	// 恢复后持续正常 → 逐步回升
	for i := 0; i < recoveryHealthyRounds; i++ {
		h.checkLatency()
	}
	if got := h.CurrentLimit(); got != 3 {
		t.Fatalf("挂起恢复后连续 %d 轮正常应 2→3，实际 %d", recoveryHealthyRounds, got)
	}
}

// TestTaskHealthSuspendedHeartbeatReportsEight 挂起期间必须周期性补报 8=已挂起（2026-10-22）。
//
// 用户报障：任务从昨晚起一直显示「正在扫描」而节点日志最后一条是「挂起」。节点只在
// 进入挂起时上报一次 8，控制器重启（BootRestore 把 8 重排为 5）或旧调度快照把状态
// 覆盖回 2 之后，界面就再也收不到挂起状态。probeLoop 每个探测周期补报一次即可自愈。
func TestTaskHealthSuspendedHeartbeatReportsEight(t *testing.T) {
	origSend := conf.Call.SendTcpDataJson
	defer func() { conf.Call.SendTcpDataJson = origSend }()

	var reports []conf.TaskThrottleReport
	conf.Call.SendTcpDataJson = func(_ net.Conn, _, c2, _, _, _ string, data any) error {
		if c2 == "TaskThrottleReport" {
			if r, ok := data.(conf.TaskThrottleReport); ok {
				reports = append(reports, r)
			}
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := NewTaskHealth(TaskHealthOptions{Context: ctx, TaskIde: "t-suspend-beat", Concurrency: 10, DomainCount: 1,
		ProbeRequests: testProbes(), probeFn: deadProbe, disableLatencyProbe: true})
	if h == nil {
		t.Fatal("1 个域名应启用自适应并发")
	}
	defer h.Stop()

	h.mu.Lock()
	h.limit = 2
	h.suspended = true
	h.mu.Unlock()

	h.reportSuspendedHeartbeat()

	if len(reports) != 1 {
		t.Fatalf("挂起补报应恰好发一条 TaskThrottleReport，实际 %d 条", len(reports))
	}
	if reports[0].TaskStatus != 8 {
		t.Errorf("挂起补报状态应为 8，实际 %d", reports[0].TaskStatus)
	}
	if reports[0].Concurrency != 2 {
		t.Errorf("挂起补报应带当前并发 2，实际 %d", reports[0].Concurrency)
	}
}
