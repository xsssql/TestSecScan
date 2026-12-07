package scanVuln

// timeReconfirm_test.go —— 耗时对比（MatchType=time）漏洞延迟复验护栏（2026-10-22）
//
// 用户诉求：time 判据的命中可能只是"扫描把服务端拖慢"造成的假阳性，不能立即上报；
// 任务扫描结束后等 30 秒、扫描负载停下再复验一次，仍命中才上报。
//
// 断言重点：
//  1. `hitDependsOnTimeRule` 只对"去掉 time 规则后就不成立"的命中返回 true
//     （time 与文本规则 OR 串联且文本已命中时不得延迟）；
//  2. 正式扫描（SilentReport=false）命中 time 规则时**先发送 SaveScanVuln 入库**，
//     再登记候选（进程被杀/重启也不会漏掉真实漏洞）；
//  3. 任务结束复验：仍命中 → 保留已入库结果；干净未命中 → 发
//     `MarkScanVulnFalsePositive` 请求控制器标记误报；复验请求失败/不完整 → 保留结果、不误标；
//  4. 任务停止 ⇒ 丢弃候选（已入库结果保留）。

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestHitDependsOnTimeRule(t *testing.T) {
	cases := []struct {
		name string
		ev   []conf.MatchEvidence
		want bool
	}{
		{
			name: "只有 time 规则命中 → 依赖",
			ev:   []conf.MatchEvidence{{MatchType: "time", Hit: true}},
			want: true,
		},
		{
			name: "time 与文本 OR，文本已命中 → 不依赖 time",
			ev: []conf.MatchEvidence{
				{MatchType: "text", Hit: true, Logic: "and"},
				{MatchType: "time", Hit: true, Logic: "or"},
			},
			want: false,
		},
		{
			name: "time 与文本 AND，两者都命中 → 去掉 time 不成立，依赖",
			ev: []conf.MatchEvidence{
				{MatchType: "text", Hit: true, Logic: "and"},
				{MatchType: "time", Hit: true, Logic: "and"},
			},
			want: true,
		},
		{
			name: "time 规则没命中 → 不依赖",
			ev: []conf.MatchEvidence{
				{MatchType: "text", Hit: true, Logic: "and"},
				{MatchType: "time", Hit: false, Logic: "or"},
			},
			want: false,
		},
		{
			name: "没有 time 规则 → 不依赖",
			ev:   []conf.MatchEvidence{{MatchType: "regex", Hit: true}},
			want: false,
		},
	}
	for _, c := range cases {
		s := &Scanner{matchEvidence: c.ev}
		if got := s.hitDependsOnTimeRule(); got != c.want {
			t.Fatalf("%s: hitDependsOnTimeRule()=%v，期望 %v", c.name, got, c.want)
		}
	}
}

// captureSaveScanVuln 把正式漏洞上报/误报标记/复验状态换成"只记录"，避免测试真的走 TCP。
func captureSaveScanVuln(t *testing.T) (saved func() int, marked func() int, states func() []string, restore func()) {
	t.Helper()
	var mu sync.Mutex
	nSaved, nMarked := 0, 0
	stateList := make([]string, 0)
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, cmd2 string, _ string, _ string, _ string, data any) error {
		mu.Lock()
		switch cmd2 {
		case "SaveScanVuln":
			nSaved++
		case "MarkScanVulnFalsePositive":
			nMarked++
		case "UpdateScanVulnTimeReconfirm":
			if req, ok := data.(conf.ScanVulnTimeReconfirmState); ok {
				stateList = append(stateList, req.State)
			}
		}
		mu.Unlock()
		return nil
	}
	return func() int {
			mu.Lock()
			defer mu.Unlock()
			return nSaved
		}, func() int {
			mu.Lock()
			defer mu.Unlock()
			return nMarked
		}, func() []string {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), stateList...)
		}, func() {
			conf.Call.SendTcpDataJson = orig
		}
}

func resetTimeReconfirmForTest() {
	timeReconfirmMu.Lock()
	timeReconfirmByTask = make(map[string][]*timeReconfirmCandidate)
	timeReconfirmMu.Unlock()
	timeReconfirmQueryMu.Lock()
	timeReconfirmQueryWaiters = make(map[string]chan conf.TimeReconfirmQueryResult)
	timeReconfirmQueryMu.Unlock()
}

// disableTimeReconfirmQuery 单测不向控制器查询"重启前遗留"清单（否则每条用例要等超时）。
func disableTimeReconfirmQuery(t *testing.T) {
	t.Helper()
	old := timeReconfirmQueryTimeout
	timeReconfirmQueryTimeout = 0
	t.Cleanup(func() { timeReconfirmQueryTimeout = old })
}

func timeReconfirmPending(taskIde string) int {
	timeReconfirmMu.Lock()
	defer timeReconfirmMu.Unlock()
	return len(timeReconfirmByTask[taskIde])
}

// timeReconfirmTestServer 正常路径返回 "ok"（很短），随机 404 路径返回 "not found"，
// 避免 404 基线误报闸门把测试结果当成软 404 抑制掉。
// slowOnlyFirst=true 时只有第一次 mode=slow 请求慢（模拟"扫描期慢、复验期恢复"）。
func timeReconfirmTestServer(t *testing.T, slowOnlyFirst bool) *httptest.Server {
	t.Helper()
	var slowCount int32
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/probe") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
			return
		}
		if r.URL.Query().Get("mode") == "slow" {
			if !slowOnlyFirst || atomic.AddInt32(&slowCount, 1) == 1 {
				time.Sleep(250 * time.Millisecond)
			}
		}
		_, _ = w.Write([]byte("ok"))
	}))
}

func timeReconfirmForm() *conf.VulnFormYaml {
	return &conf.VulnFormYaml{
		Name:    "耗时对比复验",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/probe?mode=base", Remark: "基线：正常请求"},
			{Method: "GET", Url: "/probe?mode=slow", Remark: "注入：慢请求"},
		},
		MatchRules: []conf.MatchRule{
			{
				MatchType:     "time",
				ResponseIndex: 1,
				BaselineIndex: 0,
				Condition:     "gt_baseline",
				Content:       "100",
				Logic:         "and",
			},
		},
	}
}

func newTimeReconfirmTaskScanner(t *testing.T, srv *httptest.Server, taskIde string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm:         timeReconfirmForm(),
		Flow:             &conf.HttpCapturedFlow{URL: srv.URL + "/", Method: "GET"},
		HookRules:        hookRules,
		TaskIde:          taskIde,
		UUID:             "uuid-" + taskIde,
		Timeout:          10,
		MaxRetry:         0,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		// 正式任务扫描链路才启用延迟复验（与 scanInit.executeSinglePocScan 一致）
		EnableTimeDeferral: true,
		// SilentReport=false：走正式上报链路，才能验证"暂缓上报"
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

func TestTimeBasedHitReportedImmediatelyThenReconfirmed(t *testing.T) {
	resetTimeReconfirmForTest()
	disableTimeReconfirmQuery(t)
	oldDelay := timeReconfirmDelay
	timeReconfirmDelay = 0
	defer func() { timeReconfirmDelay = oldDelay }()

	reports, marks, states, restore := captureSaveScanVuln(t)
	defer restore()

	srv := timeReconfirmTestServer(t, false)
	defer srv.Close()

	const taskIde = "task-time-confirm"
	sc := newTimeReconfirmTaskScanner(t, srv, taskIde)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found {
		t.Fatal("慢请求应命中 time 规则")
	}
	// 先入库：进程被杀也不丢
	if got := reports(); got != 1 {
		t.Fatalf("耗时对比命中应先入库 1 条，实际上报 %d 条", got)
	}
	if n := timeReconfirmPending(taskIde); n != 1 {
		t.Fatalf("应登记 1 条待复验候选，实际 %d 条", n)
	}

	ReconfirmTimeBasedCandidates(taskIde, conf.NewWebScanTaskConfig{})
	if got := reports(); got != 1 {
		t.Fatalf("复验仍命中时不应重复上报，实际 SaveScanVuln=%d 条", got)
	}
	if got := marks(); got != 0 {
		t.Fatalf("复验仍命中时不得标记误报，实际 %d 条", got)
	}
	if st := states(); len(st) != 1 || st[0] != "passed" {
		t.Fatalf("复验仍命中应回写状态 passed，实际 %v", st)
	}
	if n := timeReconfirmPending(taskIde); n != 0 {
		t.Fatalf("复验后候选应清空，实际 %d 条", n)
	}
}

func TestTimeBasedHitMarkedFalsePositiveWhenRecheckMisses(t *testing.T) {
	resetTimeReconfirmForTest()
	disableTimeReconfirmQuery(t)
	oldDelay := timeReconfirmDelay
	timeReconfirmDelay = 0
	defer func() { timeReconfirmDelay = oldDelay }()

	reports, marks, states, restore := captureSaveScanVuln(t)
	defer restore()

	// 第一次慢（扫描期）→ 命中并入库；复验时已恢复（快）→ 标记误报
	srv := timeReconfirmTestServer(t, true)
	defer srv.Close()

	const taskIde = "task-time-drop"
	sc := newTimeReconfirmTaskScanner(t, srv, taskIde)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if !found {
		t.Fatal("第一次慢请求应命中 time 规则")
	}
	if got := reports(); got != 1 {
		t.Fatalf("命中应先入库 1 条，实际上报 %d 条", got)
	}
	if n := timeReconfirmPending(taskIde); n != 1 {
		t.Fatalf("应登记 1 条待复验候选，实际 %d 条", n)
	}

	ReconfirmTimeBasedCandidates(taskIde, conf.NewWebScanTaskConfig{})
	if got := reports(); got != 1 {
		t.Fatalf("复验不应重复上报 SaveScanVuln，实际 %d 条", got)
	}
	if got := marks(); got != 1 {
		t.Fatalf("复验干净未命中应请求标记误报 1 条，实际 %d 条", got)
	}
	if st := states(); len(st) != 0 {
		t.Fatalf("标记误报路径不应再发单独的状态回写，实际 %v", st)
	}
	if n := timeReconfirmPending(taskIde); n != 0 {
		t.Fatalf("复验后候选应清空，实际 %d 条", n)
	}
}

func TestTimeBasedHitStoppedTaskDiscardsCandidates(t *testing.T) {
	resetTimeReconfirmForTest()
	disableTimeReconfirmQuery(t)
	reports, marks, states, restore := captureSaveScanVuln(t)
	defer restore()

	srv := timeReconfirmTestServer(t, false)
	defer srv.Close()

	const taskIde = "task-time-stop"
	sc := newTimeReconfirmTaskScanner(t, srv, taskIde)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if got := reports(); got != 1 {
		t.Fatalf("命中应先入库 1 条，实际上报 %d 条", got)
	}
	if n := timeReconfirmPending(taskIde); n != 1 {
		t.Fatalf("应登记 1 条待复验候选，实际 %d 条", n)
	}

	MarkTaskStopped(taskIde)
	defer ClearTaskStopped(taskIde)
	ReconfirmTimeBasedCandidates(taskIde, conf.NewWebScanTaskConfig{})
	if got := marks(); got != 0 {
		t.Fatalf("任务已停止时不得标记误报，实际 %d 条", got)
	}
	if got := reports(); got != 1 {
		t.Fatalf("任务已停止时不得重复上报，实际 %d 条", got)
	}
	if st := states(); len(st) != 0 {
		t.Fatalf("任务已停止时不得回写复验状态，实际 %v", st)
	}
	if n := timeReconfirmPending(taskIde); n != 0 {
		t.Fatalf("停止后候选应清空，实际 %d 条", n)
	}
}

// TestTimeBasedRecheckInconclusiveKeepsSavedResult 复验请求全部失败（服务已关闭）：
// 不能因为"没看到慢"就标记误报——结果不可信，保留已入库结果。
func TestTimeBasedRecheckInconclusiveKeepsSavedResult(t *testing.T) {
	resetTimeReconfirmForTest()
	disableTimeReconfirmQuery(t)
	oldDelay := timeReconfirmDelay
	timeReconfirmDelay = 0
	defer func() { timeReconfirmDelay = oldDelay }()

	reports, marks, states, restore := captureSaveScanVuln(t)
	defer restore()

	srv := timeReconfirmTestServer(t, false)
	const taskIde = "task-time-inconclusive"
	sc := newTimeReconfirmTaskScanner(t, srv, taskIde)
	if _, _, err := sc.Run(); err != nil {
		t.Fatalf("扫描出错: %v", err)
	}
	if got := reports(); got != 1 {
		t.Fatalf("命中应先入库 1 条，实际上报 %d 条", got)
	}
	if n := timeReconfirmPending(taskIde); n != 1 {
		t.Fatalf("应登记 1 条待复验候选，实际 %d 条", n)
	}

	// 复验前目标下线：所有请求失败 ⇒ clean=false ⇒ 不得标记误报
	srv.Close()
	ReconfirmTimeBasedCandidates(taskIde, conf.NewWebScanTaskConfig{})
	if got := marks(); got != 0 {
		t.Fatalf("复验请求失败时不得标记误报，实际 %d 条", got)
	}
	if st := states(); len(st) != 1 || st[0] != "kept" {
		t.Fatalf("复验结果不可信应回写状态 kept，实际 %v", st)
	}
	if n := timeReconfirmPending(taskIde); n != 0 {
		t.Fatalf("复验后候选应清空，实际 %d 条", n)
	}
}

// TestTimeReconfirmPersistedCandidateRoundTrip 模拟"进程重启后续扫"：
// 控制器返回一条 TimeReconfirmState=pending 的历史漏洞（仅元数据），节点还原候选并重跑命中趟。
// 复验依然在任务结束点执行，不在节点启动时立即执行。
func TestTimeReconfirmPersistedCandidateRoundTrip(t *testing.T) {
	resetTimeReconfirmForTest()
	oldDelay := timeReconfirmDelay
	timeReconfirmDelay = 0
	defer func() { timeReconfirmDelay = oldDelay }()

	srv := timeReconfirmTestServer(t, false)
	defer srv.Close()

	// POC 库登记测试模版（candidateFromPersisted 按 VulnIde 取模版）
	form := timeReconfirmForm()
	form.VulnIde = "vuln-time-restart"
	conf.LTask.Lock()
	oldPocs := conf.GConf.POC.GoPoc
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{form.VulnIde: *form}
	conf.LTask.Unlock()
	defer func() {
		conf.LTask.Lock()
		conf.GConf.POC.GoPoc = oldPocs
		conf.LTask.Unlock()
	}()

	host := strings.TrimPrefix(srv.URL, "http://")
	result := conf.TimeReconfirmQueryResult{
		TaskIde: "task-time-restart",
		Vuls: []conf.TimeReconfirmTaskVuln{{
			VulnIde:     form.VulnIde,
			VulnHash:    "hash-time-restart",
			VulnName:    "耗时对比复验",
			URL:         srv.URL + "/probe?mode=slow",
			OldRank:     "3",
			HitAt:       time.Now().Add(-time.Minute).UnixMilli(), // 早已满 30 秒
			Step:        -1,
			FlowURL:     srv.URL + "/",
			FlowMethod:  "GET",
			FlowDomain:  host,
			FlowTLS:     "HTTP",
			FlowHeaders: "X-Test: 1",
		}},
	}

	// 发送查询时同步喂回执，模拟控制器应答
	oldSend := conf.Call.SendTcpDataJson
	oldTimeout := timeReconfirmQueryTimeout
	timeReconfirmQueryTimeout = 2 * time.Second
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, cmd2 string, _ string, _ string, _ string, _ any) error {
		if cmd2 == "GetTimeReconfirmVulns" {
			raw, _ := json.Marshal(result)
			HandleTimeReconfirmQueryResult(nil, conf.TcpDataType{
				JsonCommandAndData: conf.JsonCommandAndData{Data: raw},
			})
		}
		return nil
	}
	defer func() {
		conf.Call.SendTcpDataJson = oldSend
		timeReconfirmQueryTimeout = oldTimeout
	}()

	vuls := fetchPersistedTimeReconfirmVulns(result.TaskIde)
	if len(vuls) != 1 {
		t.Fatalf("应收到 1 条待复验漏洞，实际 %d 条", len(vuls))
	}
	c := candidateFromPersisted(vuls[0], conf.NewWebScanTaskConfig{TaskIde: result.TaskIde, SourceUUID: "uuid-restart", Timeout: 10})
	if c == nil {
		t.Fatal("应从持久化元数据还原候选")
	}
	hit, clean, err := c.verify()
	if err != nil {
		t.Fatalf("复验执行失败: %v", err)
	}
	if !hit || !clean {
		t.Fatalf("持久化候选应能重跑命中趟：hit=%v clean=%v", hit, clean)
	}
}
