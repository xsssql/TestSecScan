package scanVuln

// dirScanBaseDir_test.go —— 「目录扫描（TestDepth=single-dir）真正生效」的护栏（2026-10-15）。
//
// 用户报障链：勾选 http://host/app/index.php 时模版却请求 http://host/<探测路径>（目标 path 被丢掉）。
// 修复后口径（三处必须一致，故三处都有断言）：
//  1. `DirScanLevels` —— 层级清单（域名根 + 各级目录）的唯一口径；
//  2. 派发侧：yaml + single-dir **不裂变**（层级由引擎逐级展开，避免同一层扫两遍），go/wasm 仍裂变；
//  3. 引擎侧：每个目录层级各跑一趟整序列，请求地址 = ⟨该级目录⟩ + ⟨模版里的探测路径⟩；
//     并且 single-domain / pack 的拼接结果必须与修复前**逐字节一致**（全库 3617 份模版靠它）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// newDepthScanner 造一个只用于 URL 拼接/发包断言的扫描器。
func newDepthScanner(t *testing.T, depth, flowURL string) *Scanner {
	t.Helper()
	return newDepthScannerWithURL(t, depth, flowURL, "/probe")
}

func newDepthScannerWithURL(t *testing.T, depth, flowURL, tplURL string) *Scanner {
	t.Helper()
	form := &conf.VulnFormYaml{
		Name:      "dirscan-url",
		VulnIde:   "dirscan-url",
		Enabled:   true,
		Level:     "high",
		TestDepth: depth,
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: tplURL},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "status", ResponseIndex: -1, Target: "body", Condition: "equals", Content: "200"},
		},
	}
	sc, err := NewScanner(ScannerOption{
		VulnForm:     form,
		Flow:         &conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		TaskIde:      "dirscan-test",
		UUID:         "dirscan-uuid",
		Timeout:      5,
		SilentReport: true,
		// Run() 真正发包时会读 HookRules，为 nil 会 panic（见 Hook.go 的 DeepCopyHookRules）
		HookRules:      &conf.HookRules{Rules: make([]conf.HookList, 0)},
		AllowRedirects: true,
	})
	if err != nil {
		t.Fatalf("NewScanner(depth=%s, flow=%s): %v", depth, flowURL, err)
	}
	return sc
}

// TestDirScanLevels 层级清单（唯一口径）：域名根 + 各级目录，自顶向下。
func TestDirScanLevels(t *testing.T) {
	cases := []struct {
		url  string
		want []string
	}{
		{"http://h/app/index.php", []string{"/", "/app/"}},
		{"http://h/a/b/c.jsp", []string{"/", "/a/", "/a/b/"}},
		{"http://h/a/b/", []string{"/", "/a/", "/a/b/"}},
		{"http://h/api/users", []string{"/", "/api/", "/api/users/"}}, // 无扩展名的末段也当目录（沿用旧口径）
		{"http://h/index.php", []string{"/"}},
		{"http://h/", []string{"/"}},
		{"http://h", []string{"/"}},
		{"http://h/my%20app/index.php", []string{"/", "/my%20app/"}}, // 编码目录不得被解码
		{"", []string{"/"}},
		{"://bad", []string{"/"}},
	}
	for _, c := range cases {
		got := DirScanLevels(c.url)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("DirScanLevels(%q) = %v，期望 %v", c.url, got, c.want)
		}
	}
}

// TestConvertPackByDepthSingleDirKeepsRootAndDirs single-dir 裂变（供 go/wasm 与工作量估算）=
// 根 + 各级目录：少根目录 ⇒ 部署在主机根的组件（最常见）被漏检；少目录 ⇒ 上下文路径下的目标扫不到。
func TestConvertPackByDepthSingleDirKeepsRootAndDirs(t *testing.T) {
	cases := []struct {
		url  string
		want []string
	}{
		{"http://h/app/index.php", []string{"http://h/", "http://h/app/"}},
		{"http://h/a/b/c.jsp", []string{"http://h/", "http://h/a/", "http://h/a/b/"}},
		{"http://h/app/", []string{"http://h/", "http://h/app/"}},
		{"http://h/", []string{"http://h/"}},
		{"http://h/index.php", []string{"http://h/"}},
	}
	for _, c := range cases {
		packs := ConvertPackByDepth(conf.HttpCapturedFlow{URL: c.url, Method: "GET"}, "single-dir")
		got := make([]string, 0, len(packs))
		for _, p := range packs {
			got = append(got, p.URL)
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("single-dir %s: 裂变 %v，期望 %v", c.url, got, c.want)
		}
	}

	// single-domain / pack 不能受本轮改动影响
	if packs := ConvertPackByDepth(conf.HttpCapturedFlow{URL: "http://h/app/index.php"}, "single-domain"); len(packs) != 1 || packs[0].URL != "http://h/" {
		t.Errorf("single-domain 应只产出 1 个根包，实际 %v", packs)
	}
	if packs := ConvertPackByDepth(conf.HttpCapturedFlow{URL: "http://h/app/index.php"}, "pack"); len(packs) != 1 || packs[0].URL != "http://h/app/index.php" {
		t.Errorf("pack 应原样返回 1 个包，实际 %v", packs)
	}
	// 相对 URL（没有 scheme/host）不得被拼成 ":///…" 这种垃圾地址
	if packs := ConvertPackByDepth(conf.HttpCapturedFlow{URL: "/app/index.php"}, "single-dir"); len(packs) != 1 || packs[0].URL != "/app/index.php" {
		t.Errorf("相对 URL 应原样返回，实际 %v", packs)
	}
}

// TestConvertPackByDepthForPoc yaml + single-dir 在派发侧**不裂变**（层级交给引擎）；
// go/wasm 与其他深度保持原样。
func TestConvertPackByDepthForPoc(t *testing.T) {
	pack := conf.HttpCapturedFlow{URL: "http://h/app/index.php", Method: "GET"}

	yamlDir := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "single-dir", PocType: "yaml"})
	if len(yamlDir) != 1 || yamlDir[0].URL != pack.URL {
		t.Errorf("yaml+single-dir 应原样返回 1 个包（引擎逐级展开），实际 %v", yamlDir)
	}
	yamlEmpty := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "single-dir"})
	if len(yamlEmpty) != 1 || yamlEmpty[0].URL != pack.URL {
		t.Errorf("PocType 为空的 yaml 模版同样不裂变，实际 %v", yamlEmpty)
	}
	for _, tp := range []string{"go", "wasm"} {
		got := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "single-dir", PocType: tp})
		if len(got) != 2 {
			t.Errorf("%s+single-dir 仍应在派发侧裂变（2 个包），实际 %v", tp, got)
		}
	}
	// 特权模版（PrivilegeVuln=1）由特权检测器自己读流量包的 URL 路径 ⇒ 也必须保留派发侧裂变
	priv := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "single-dir", PocType: "yaml", PrivilegeVuln: 1})
	if len(priv) != 2 {
		t.Errorf("特权模版+single-dir 仍应在派发侧裂变（2 个包），实际 %v", priv)
	}
	// 其他深度对 yaml 的行为不变
	if got := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "single-domain", PocType: "yaml"}); len(got) != 1 || got[0].URL != "http://h/" {
		t.Errorf("yaml+single-domain 仍应收敛成域名包，实际 %v", got)
	}
	if got := ConvertPackByDepthForPoc(pack, conf.VulnFormYaml{TestDepth: "pack", PocType: "yaml"}); len(got) != 1 || got[0].URL != pack.URL {
		t.Errorf("yaml+pack 应原样返回，实际 %v", got)
	}
}

// TestRenderRequestURLPerPassDirPrefix 每趟的目录前缀 + 请求路径拼接（含分隔符边界与不变式）。
// 直接给 sc.baseDir 赋值模拟"某一趟"（runOnePass 就是按 pass.dirPrefix 赋的值）。
func TestRenderRequestURLPerPassDirPrefix(t *testing.T) {
	render := func(t *testing.T, sc *Scanner, rawURL string) string {
		t.Helper()
		got, err := sc.renderRequestURL(conf.RequestConfig{Method: "GET", Url: rawURL}, newTemplateContext())
		if err != nil {
			t.Fatalf("renderRequestURL(%q): %v", rawURL, err)
		}
		return got
	}

	// ── 各目录层级（single-dir）──
	levels := []struct {
		dir, want, wantBaseURL string
	}{
		{"/", "http://h/probe", "http://h"},
		{"/app/", "http://h/app/probe", "http://h/app"},
		{"/a/b/", "http://h/a/b/probe", "http://h/a/b"},
	}
	for _, lv := range levels {
		sc := newDepthScanner(t, "single-dir", "http://h/a/b/c.jsp")
		sc.baseDir = lv.dir
		if got := render(t, sc, "/probe"); got != lv.want {
			t.Errorf("dirPrefix=%q: 渲染 %q，期望 %q", lv.dir, got, lv.want)
		}
		// ① {{BaseURL}} 也吃目录前缀（不再只有相对路径吃前缀），且不产生 "//"
		gotBase := render(t, sc, "{{BaseURL}}/x")
		if gotBase != lv.wantBaseURL+"/x" {
			t.Errorf("dirPrefix=%q: {{BaseURL}}/x 渲染 %q，期望 %q", lv.dir, gotBase, lv.wantBaseURL+"/x")
		}
		if strings.Contains(gotBase, "//x") {
			t.Errorf("dirPrefix=%q: {{BaseURL}}/x 拼出了双斜杠：%q", lv.dir, gotBase)
		}
	}

	sc := newDepthScanner(t, "single-dir", "http://h/a/b/c.jsp")
	sc.baseDir = "/app/"
	for _, c := range []struct{ raw, want string }{
		{"actuator/env", "http://h/app/actuator/env"}, // 无前导斜杠
		{"/", "http://h/app/"},                        // 探目录本身
		{"?a=1", "http://h/app/?a=1"},
		{"#frag", "http://h/app/#frag"},
		{"http://other/x", "http://other/x"},      // 完整 URL 不受影响
		{"{{Scheme}}://{{Host}}/x", "http://h/x"}, // 显式主机根地址（不吃前缀）
		{"{{BaseURL}}", "http://h/app"},           // 单变量
		{"{{BaseURL}}?q=1", "http://h/app?q=1"},   // query 直接跟在 base 后
	} {
		if got := render(t, sc, c.raw); got != c.want {
			t.Errorf("Url=%q: 渲染 %q，期望 %q", c.raw, got, c.want)
		}
	}

	// ── 不变式：single-domain / pack（baseDir 恒为空）结果与修复前逐字节相同 ──
	for _, depth := range []string{"single-domain", "pack", ""} {
		sc := newDepthScanner(t, depth, "http://h/api/v1/users?id=1")
		if sc.baseDir != "" {
			t.Errorf("depth=%q: 非 single-dir 的 baseDir 必须为空，实际 %q", depth, sc.baseDir)
		}
		for _, c := range []struct{ raw, want string }{
			{"/actuator/env", "http://h/actuator/env"},
			{"actuator/env", "http://h/actuator/env"},
			{"?a=1", "http://h/?a=1"},
			{"#frag", "http://h/#frag"},
			{"{{BaseURL}}/x", "http://h/x"},
		} {
			if got := render(t, sc, c.raw); got != c.want {
				t.Errorf("depth=%q Url=%q: 渲染 %q，期望 %q（不得回归）", depth, c.raw, got, c.want)
			}
		}
	}
}

// newRecorder 起一个记录请求路径的本地 server（status 由参数决定）
func newRecorder(t *testing.T, status int) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.URL.String())
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

// TestSingleDirRunProbesEveryLevel 引擎自己逐级探测（不再依赖派发侧裂变）：
// 目标 http://h/a/b/c.jsp ⇒ 依次请求 /probe、/a/probe、/a/b/probe。
func TestSingleDirRunProbesEveryLevel(t *testing.T) {
	srv, requests := newRecorder(t, http.StatusNotFound)
	sc := newDepthScanner(t, "single-dir", srv.URL+"/a/b/c.jsp")

	n, found, err := sc.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []string{"/probe", "/a/probe", "/a/b/probe"}
	got := requests()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("实际请求 %v（requests=%d），期望 %v —— 少了任何一层都说明目录层级没被展开",
			got, n, want)
	}
	if found {
		t.Errorf("全是 404，不应命中，实际 found=true")
	}
}

// TestSingleDirRunStopsAfterHit 命中即停：域名根那一层就命中时，不再跑后续目录层级。
func TestSingleDirRunStopsAfterHit(t *testing.T) {
	srv, requests := newRecorder(t, http.StatusOK)
	sc := newDepthScanner(t, "single-dir", srv.URL+"/a/b/c.jsp")

	n, found, err := sc.Run()
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := requests()
	if len(got) != 1 || got[0] != "/probe" {
		t.Fatalf("命中即停：实际请求 %v（requests=%d），期望只有 [/probe]", got, n)
	}
	if !found {
		t.Errorf("响应 200 + 规则 status==200 应命中，实际 found=false")
	}
}

// TestSingleDirSnapshotsAccumulateForForensics 测试/取证路径（SilentReport）跨趟累积快照
// （GUI「测试验证」/ AI run_temp_poc 的逐包回传靠它看到"整次执行发了哪些包"）；
// 任务链路保持"只看本趟"，避免 层级×步骤 的响应体全留在内存里。
func TestSingleDirSnapshotsAccumulateForForensics(t *testing.T) {
	srv, _ := newRecorder(t, http.StatusNotFound)

	silent := newDepthScanner(t, "single-dir", srv.URL+"/a/b/c.jsp")
	if _, _, err := silent.Run(); err != nil {
		t.Fatalf("Run(silent): %v", err)
	}
	if got := len(silent.Snapshots()); got != 3 {
		t.Errorf("SilentReport 路径应跨趟累积 3 条快照（3 个目录层级），实际 %d", got)
	}

	task := newDepthScanner(t, "single-dir", srv.URL+"/a/b/c.jsp")
	task.opt.SilentReport = false
	if _, _, err := task.Run(); err != nil {
		t.Fatalf("Run(task): %v", err)
	}
	if got := len(task.Snapshots()); got != 1 {
		t.Errorf("任务链路应只有本趟快照（1 条），实际 %d", got)
	}
}

// TestDistinctTargetsByDepthCountsLevels 工作量估算必须与实际请求口径一致（层级 × 步骤）：
// 估算仍走 ConvertPackByDepth ⇒ single-dir 的一个 URL 按"根 + 各级目录"计目标数。
func TestDistinctTargetsByDepthCountsLevels(t *testing.T) {
	packs := []conf.HttpCapturedFlow{{URL: "http://h/a/b/c.jsp", Method: "GET"}}
	if got := distinctTargetsByDepth(packs, "single-dir"); got != 3 {
		t.Errorf("single-dir 去重目标数 = %d，期望 3（/、/a/、/a/b/）", got)
	}
	if got := distinctTargetsByDepth(packs, "single-domain"); got != 1 {
		t.Errorf("single-domain 去重目标数 = %d，期望 1", got)
	}
	if got := distinctTargetsByDepth(packs, "pack"); got != 1 {
		t.Errorf("pack 去重目标数 = %d，期望 1", got)
	}
}
