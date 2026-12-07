package scanFun

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// HttpBruteChain_test.go —— 步骤链（3.506）单测
//
// 覆盖：提取器（body/headers/status/空正则/非法正则/捕获组）、链式渲染变量优先级、
// StopIfNot 中止判定、判定步（Judge）语义、once 步骤（整轮一次 + 全组合共享提取值）、
// newBruteTask 的链式校验。整链端到端（真实 HTTP 目标）在 doChain 上用 httptest 跑。

// ───────────────────────── 提取器 ─────────────────────────

// TestStepHTTPS 步骤级 https（3.523）：nil 回退顶层、显式 true/false 生效。
func TestStepHTTPS(t *testing.T) {
	fallback := true
	if !conf.StepHTTPS(nil, fallback) {
		t.Fatalf("nil 步骤应回退顶层")
	}
	s := &conf.HttpBruteStepData{} //IsHttps 缺省 nil
	if !conf.StepHTTPS(s, fallback) {
		t.Fatalf("IsHttps 未传应回退顶层")
	}
	v := false
	s.IsHttps = &v
	if conf.StepHTTPS(s, fallback) {
		t.Fatalf("显式 false 应生效（每步可独立为 http）")
	}
	v = true
	if !conf.StepHTTPS(s, fallback) {
		t.Fatalf("显式 true 应生效")
	}
}

func TestBruteExtractFrom(t *testing.T) {
	out := &stepOutcome{
		statusLine: "HTTP/1.1 200 OK",
		rawHeaders: "Set-Cookie: PHPSESSID=abc123; Path=/\r\nLocation: /home\r\n",
		bodyText:   `{"token":"tok-99","user":"admin"}`,
	}

	cases := []struct {
		name string
		ex   conf.HttpBruteExtractorData
		want string
	}{
		{"body 正则捕获组", conf.HttpBruteExtractorData{Name: "tok", From: "body", Regex: `"token":"([^"]+)"`, Group: 1}, "tok-99"},
		{"body 整个匹配", conf.HttpBruteExtractorData{Name: "tok", From: "body", Regex: `"user":"[a-z]+"`}, `"user":"admin"`},
		{"headers 提取 Set-Cookie", conf.HttpBruteExtractorData{Name: "sid", From: "headers", Regex: `PHPSESSID=([^;]+)`, Group: 1}, "abc123"},
		{"status 提取状态码", conf.HttpBruteExtractorData{Name: "code", From: "status", Regex: `\d{3}`}, "200"},
		{"空正则取整个来源", conf.HttpBruteExtractorData{Name: "all", From: "status"}, "HTTP/1.1 200 OK"},
		{"非法正则返回空", conf.HttpBruteExtractorData{Name: "bad", From: "body", Regex: `([a-z+`}, ""},
		{"未命中返回空", conf.HttpBruteExtractorData{Name: "none", From: "body", Regex: "nope"}, ""},
		{"组越界回落整个匹配", conf.HttpBruteExtractorData{Name: "oob", From: "body", Regex: `tok-\d+`, Group: 5}, "tok-99"},
		{"大小写不敏感的 From", conf.HttpBruteExtractorData{Name: "h", From: "Headers", Regex: `Location: (\S+)`, Group: 1}, "/home"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := bruteExtractFrom(out, c.ex); got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

// ───────────────────────── 链式渲染 ─────────────────────────

func TestRenderChainStepPriority(t *testing.T) {
	task := &bruteTask{
		names:    []string{"user", "tok"},
		payloads: [][]string{{"admin"}, {"PAYLOAD-TOK"}},
		runVars:  map[string]string{"$0.session": "RUN-SES"},
	}
	// 同名时提取变量优先于载荷变量（$0.tok 是提取变量，tok 是载荷变量）
	tpl := "u=§user§&s=§$0.session§&t=§$0.tok§&p=§tok§"
	combo := map[string]string{"$0.tok": "COMBO-TOK"}
	got := task.renderChainStep(&conf.HttpBruteStepData{Template: tpl}, []int32{0, 0}, combo)
	want := "u=admin&s=RUN-SES&t=COMBO-TOK&p=PAYLOAD-TOK"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// 缺失的组合级变量回落到 runVars / 载荷
	got2 := task.renderChainStep(&conf.HttpBruteStepData{Template: "s=§$0.session§&x=§$9.none§&u=§user§"}, []int32{0, 0}, nil)
	if got2 != "s=RUN-SES&x=§$9.none§&u=admin" {
		t.Fatalf("缺失提取变量应保持原样: %q", got2)
	}
	// CRLF 归一
	got3 := task.renderChainStep(&conf.HttpBruteStepData{Template: "GET /a HTTP/1.1\nHost: x\n"}, []int32{0, 0}, nil)
	if !strings.Contains(got3, "GET /a HTTP/1.1\r\nHost: x\r\n") {
		t.Fatalf("应统一 CRLF: %q", got3)
	}
}

// ───────────────────────── StopIfNot ─────────────────────────

func TestBruteStopIfNotHit(t *testing.T) {
	if !bruteStopIfNotHit("HTTP/1.1 200 OK\r\n\r\nwelcome", "welcome") {
		t.Fatalf("命中应通过")
	}
	if bruteStopIfNotHit("HTTP/1.1 200 OK\r\n\r\nother", "welcome") {
		t.Fatalf("未命中应不通过")
	}
	if !bruteStopIfNotHit("anything", "([bad") {
		t.Fatalf("非法正则应放行")
	}
	if !bruteStopIfNotHit("anything", "  ") {
		t.Fatalf("空条件应放行")
	}
}

// ───────────────────────── doChain 端到端（httptest） ─────────────────────────

// chainTarget 起一个本地目标：/login 发 token，/panel 校验 token，/stop 模拟"条件不满足"
func chainTarget(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "SID=tok-77; Path=/")
		_, _ = w.Write([]byte(`{"ok":true,"token":"tok-77"}`))
	})
	mux.HandleFunc("/panel", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tok") != "tok-77" {
			w.WriteHeader(403)
			_, _ = w.Write([]byte("denied"))
			return
		}
		_, _ = w.Write([]byte("welcome to panel"))
	})
	mux.HandleFunc("/wall", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("no marker here"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func bruteHostHeader(srv *httptest.Server) string {
	return strings.TrimPrefix(srv.URL, "http://")
}

func TestDoChainExtractAndJudge(t *testing.T) {
	srv := chainTarget(t)
	host := bruteHostHeader(srv)

	steps := []conf.HttpBruteStepData{
		{
			Template:   "POST /login HTTP/1.1\r\nHost: " + host + "\r\nContent-Length: 0\r\n\r\n",
			Extractors: []conf.HttpBruteExtractorData{{Name: "tok", From: "body", Regex: `"token":"([^"]+)"`, Group: 1}},
		},
		{
			Template: "GET /panel HTTP/1.1\r\nHost: " + host + "\r\nX-Tok: §$0.tok§\r\n\r\n",
			Judge:    true,
		},
	}
	task := &bruteTask{
		cfg: conf.HttpBruteData{
			Steps:          steps,
			Keywords:       "welcome",
			AttackMode:     "clusterBomb",
			MaxPacketChars: 65536,
		},
		names:     []string{"u"},
		payloads:  [][]string{{"a"}},
		sizes:     []int{1},
		judgeStep: 1,
		runVars:   map[string]string{},
	}

	trace := []conf.HttpBruteDryRunStepData{}
	it := task.doChain(0, &trace)

	if it.Err != "" {
		t.Fatalf("不应出错: %q", it.Err)
	}
	if it.Status != 200 {
		t.Fatalf("判定步状态应 200: %d", it.Status)
	}
	if !strings.Contains(it.Full, "welcome to panel") {
		t.Fatalf("Full 应为判定步响应: %q", it.Full)
	}
	if len(it.Hits) != 1 || it.Hits[0] != 0 {
		t.Fatalf("应命中关键字 welcome: %v", it.Hits)
	}
	if len(it.Steps) != 2 {
		t.Fatalf("应有两条步骤摘要: %v", it.Steps)
	}
	if len(trace) != 2 {
		t.Fatalf("trace 应记录两步: %d", len(trace))
	}
	if got := trace[0].Extracts["$0.tok"]; got != "tok-77" {
		t.Fatalf("第一步应提取到 tok-77: %q", got)
	}
	if !strings.Contains(trace[1].Request, "X-Tok: tok-77") {
		t.Fatalf("第二步请求应带上第一步提取值: %q", trace[1].Request)
	}
	if it.Flags&bruteFlagStepAbort != 0 {
		t.Fatalf("不应有中止标志")
	}
}

func TestDoChainStopIfNotAborts(t *testing.T) {
	srv := chainTarget(t)
	host := bruteHostHeader(srv)

	steps := []conf.HttpBruteStepData{
		{
			Template:   "GET /wall HTTP/1.1\r\nHost: " + host + "\r\n\r\n",
			Extractors: []conf.HttpBruteExtractorData{{Name: "v", From: "body", Regex: "x"}},
			StopIfNot:  "expected-marker", // /wall 响应里没有 → 中止
		},
		{
			Template: "GET /panel HTTP/1.1\r\nHost: " + host + "\r\n\r\n",
			Judge:    true,
		},
	}
	task := &bruteTask{
		cfg: conf.HttpBruteData{
			Steps: steps, Keywords: "welcome", AttackMode: "clusterBomb", MaxPacketChars: 65536,
		},
		names: []string{"u"}, payloads: [][]string{{"a"}}, sizes: []int{1},
		judgeStep: 1, runVars: map[string]string{},
	}

	it := task.doChain(0, nil)
	if it.Flags&bruteFlagStepAbort == 0 {
		t.Fatalf("应有中止标志")
	}
	if len(it.Hits) != 0 {
		t.Fatalf("中止行不应命中关键字")
	}
	if it.Err != "" {
		t.Fatalf("中止不是失败: %q", it.Err)
	}
	// Full = 中止那一步的响应（/wall 的），不是判定步的
	if strings.Contains(it.Full, "welcome") || !strings.Contains(it.Full, "no marker here") {
		t.Fatalf("中止行 Full 应为中止步响应: %q", it.Full)
	}
}

func TestDoChainOnceStepShared(t *testing.T) {
	srv := chainTarget(t)
	host := bruteHostHeader(srv)

	steps := []conf.HttpBruteStepData{
		{
			Template:   "POST /login HTTP/1.1\r\nHost: " + host + "\r\nContent-Length: 0\r\n\r\n",
			Once:       true,
			Extractors: []conf.HttpBruteExtractorData{{Name: "tok", From: "headers", Regex: `SID=([^;]+)`, Group: 1}},
		},
		{
			Template: "GET /panel HTTP/1.1\r\nHost: " + host + "\r\nX-Tok: §$0.tok§\r\n\r\n",
			Judge:    true,
		},
	}
	task := &bruteTask{
		cfg: conf.HttpBruteData{
			Steps: steps, Keywords: "welcome", AttackMode: "clusterBomb", MaxPacketChars: 65536,
		},
		names: []string{"u"}, payloads: [][]string{{"a"}}, sizes: []int{1},
		judgeStep: 1,
	}

	// once 步骤在 run() 里执行；这里直接调 runOnceSteps 验证提取进 runVars
	task.runOnceSteps(nil)
	if got := task.runVars["$0.tok"]; got != "tok-77" {
		t.Fatalf("once 提取应进 runVars: %q", got)
	}

	// 多个组合都引用同一个 runVars 值
	for idx := 0; idx < 2; idx++ {
		it := task.doChain(idx, nil)
		if len(it.Hits) != 1 {
			t.Fatalf("组合 %d 应命中（once 提取全组合共享）: hits=%v err=%q", idx, it.Hits, it.Err)
		}
	}
}

func TestDoChainStepError(t *testing.T) {
	// 目标不存在 → 第一步网络错误，整链标失败
	steps := []conf.HttpBruteStepData{
		{Template: "GET / HTTP/1.1\r\nHost: 127.0.0.1:1\r\n\r\n"},
		{Template: "GET /x HTTP/1.1\r\nHost: 127.0.0.1:1\r\n\r\n", Judge: true},
	}
	task := &bruteTask{
		cfg:   conf.HttpBruteData{Steps: steps, AttackMode: "clusterBomb", TimeoutSec: 1, MaxPacketChars: 65536},
		names: []string{"u"}, payloads: [][]string{{"a"}}, sizes: []int{1},
		judgeStep: 1, runVars: map[string]string{},
	}
	it := task.doChain(0, nil)
	if it.Err == "" {
		t.Fatalf("网络错误应标 Err")
	}
	if len(it.Hits) != 0 {
		t.Fatalf("失败行不应命中")
	}
}

// ───────────────────────── newBruteTask 链式校验 ─────────────────────────

func TestNewBruteTaskChainValidation(t *testing.T) {
	base := func(steps []conf.HttpBruteStepData, template string) *conf.HttpBruteData {
		return &conf.HttpBruteData{
			ID: "t1", RequestTemplate: template, AttackMode: "clusterBomb", MaxResults: 100,
			Vars:  []conf.HttpBruteVarData{{Name: "p", Format: "lines", Payloads: "1\n2"}},
			Steps: steps,
		}
	}

	// 变量只出现在第二步 → 合法（旧校验只查 RequestTemplate 会误拒）
	spec := base([]conf.HttpBruteStepData{
		{Template: "GET /a HTTP/1.1\r\nHost: h\r\n\r\n"},
		{Template: "GET /b?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n"},
	}, "GET /a HTTP/1.1\r\nHost: h\r\n\r\n")
	if _, err := newBruteTask(spec, "n1", "g1"); err != nil {
		t.Fatalf("链内任一步骤出现变量应合法: %v", err)
	}

	// 变量哪儿都没有 → 拒绝
	spec2 := base([]conf.HttpBruteStepData{
		{Template: "GET /a HTTP/1.1\r\nHost: h\r\n\r\n"},
	}, "GET /a HTTP/1.1\r\nHost: h\r\n\r\n")
	if _, err := newBruteTask(spec2, "n1", "g1"); err == nil {
		t.Fatalf("变量未出现在任何模板应拒绝")
	}

	// 空模板步骤 → 拒绝
	spec3 := base([]conf.HttpBruteStepData{
		{Template: "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n"},
		{Template: "   "},
	}, "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n")
	if _, err := newBruteTask(spec3, "n1", "g1"); err == nil {
		t.Fatalf("空模板步骤应拒绝")
	}

	// Host 解析用第一个非 once 步骤（once 步骤指向别处也能过）
	spec4 := base([]conf.HttpBruteStepData{
		{Template: "POST /login HTTP/1.1\r\nHost: auth.example\r\n\r\n", Once: true},
		{Template: "GET /a?p=§p§ HTTP/1.1\r\nHost: h2\r\n\r\n"},
	}, "GET /a?p=§p§ HTTP/1.1\r\nHost: h2\r\n\r\n")
	if task, err := newBruteTask(spec4, "n1", "g1"); err != nil {
		t.Fatalf("Host 取第一个非 once 步骤: %v", err)
	} else if !task.hasOnce || task.judgeStep != 1 {
		t.Fatalf("hasOnce/judgeStep 解析错误: hasOnce=%v judgeStep=%d", task.hasOnce, task.judgeStep)
	}

	// 判定步：显式 Judge 取之；无 Judge 落最后一步
	spec5 := base([]conf.HttpBruteStepData{
		{Template: "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n"},
		{Template: "GET /b HTTP/1.1\r\nHost: h\r\n\r\n", Judge: true},
		{Template: "GET /c HTTP/1.1\r\nHost: h\r\n\r\n"},
	}, "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n")
	if task, err := newBruteTask(spec5, "n1", "g1"); err != nil {
		t.Fatalf("spec5 应合法: %v", err)
	} else if task.judgeStep != 1 {
		t.Fatalf("显式 Judge 应取 1: %d", task.judgeStep)
	}

	spec6 := base([]conf.HttpBruteStepData{
		{Template: "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n"},
		{Template: "GET /b HTTP/1.1\r\nHost: h\r\n\r\n"},
	}, "GET /a?p=§p§ HTTP/1.1\r\nHost: h\r\n\r\n")
	if task, err := newBruteTask(spec6, "n1", "g1"); err != nil {
		t.Fatalf("spec6 应合法: %v", err)
	} else if task.judgeStep != 1 {
		t.Fatalf("缺省判定步应为最后一步: %d", task.judgeStep)
	}
}

// TestDoChainRunsEndToEnd 真实 run()（含 once + worker 池 + 攒批）走一遍链式，
// 验证结果行带 Steps 摘要、判定步报文回传。
func TestDoChainRunsEndToEnd(t *testing.T) {
	srv := chainTarget(t)
	host := bruteHostHeader(srv)

	spec := &conf.HttpBruteData{
		ID:              "chain-e2e",
		RequestTemplate: "POST /login HTTP/1.1\r\nHost: " + host + "\r\n\r\n",
		IsHttps:         false,
		Vars:            []conf.HttpBruteVarData{{Name: "p", Format: "lines", Payloads: "1\n2\n3"}},
		AttackMode:      "clusterBomb",
		Steps: []conf.HttpBruteStepData{
			{
				Template:   "POST /login HTTP/1.1\r\nHost: " + host + "\r\nContent-Length: 0\r\n\r\n",
				Once:       true,
				Extractors: []conf.HttpBruteExtractorData{{Name: "tok", From: "body", Regex: `"token":"([^"]+)"`, Group: 1}},
			},
			{
				Template: "GET /panel HTTP/1.1\r\nHost: " + host + "\r\nX-Tok: §$0.tok§\r\nX-Combo: §p§\r\n\r\n",
				Judge:    true,
			},
		},
		Threads: 2, Keywords: "welcome", MaxPacketChars: 65536, MaxResults: 100, TimeoutSec: 5,
	}

	collector := &bruteFrameCollector{}
	restore := stubBruteSend(collector)
	defer restore()

	startBruteDirect(spec)
	fin := waitFinished(t, collector, 15e9)

	if fin.Done != 3 {
		t.Fatalf("应完成 3 个组合: %d", fin.Done)
	}
	if fin.Hits != 3 {
		t.Fatalf("3 个组合都应命中（once 提取共享）: %d", fin.Hits)
	}

	// 检查结果行带 Steps 摘要
	sawSteps := false
	for _, f := range collector.all() {
		for _, it := range f.Items {
			if len(it.Steps) == 2 && it.Steps[1].Status == 200 {
				sawSteps = true
			}
		}
	}
	if !sawSteps {
		t.Fatalf("结果行应携带每步摘要（判定步 200）")
	}
}
