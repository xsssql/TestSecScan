package scanVuln

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// vuln-000011 SQL 联合注入：数据库计算标记 + 原始包基线校验（2026-10-30）
// ============================================================
// 用户报障：部分接口提交什么就返回什么，标记被原样回显 → 误判联合注入。
// 修复要点：标记改为 REPLACE('sqli-<随机数字>','-','') 的计算结果，回显原文不含拼接后的标记。

// newSqliUnionTestScanner 构造 vuln-000011 的静默扫描器（命中只存明细不上报）
func newSqliUnionTestScanner(t *testing.T, flowURL string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde:       "vuln-000011",
			Name:          "SQL注入-联合注入",
			Enabled:       true,
			PrivilegeVuln: 1,
		},
		Flow:             &conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		TaskIde:          "sqli-union-test",
		UUID:             "uuid-sqli-union-test",
		Timeout:          10,
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		SilentReport:     true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// TestBuildUnionPayloadUsesComputedMarker 注入报文里不得出现拼接后的标记（否则回显即误报）
func TestBuildUnionPayloadUsesComputedMarker(t *testing.T) {
	const marker = "sqli1234567890"
	payload := buildUnionPayload("1", marker, 2)
	if !strings.Contains(payload, "REPLACE('sqli-1234567890','-','')") {
		t.Fatalf("payload 应注入 REPLACE 计算表达式，实际: %s", payload)
	}
	if strings.Contains(payload, marker) {
		t.Fatalf("payload 原文不得包含拼接后的标记 %q（接口回显原文会误命中）: %s", marker, payload)
	}
	if !strings.HasPrefix(payload, "1' UNION SELECT ") || !strings.HasSuffix(payload, "-- -") {
		t.Fatalf("payload 结构异常: %s", payload)
	}
}

// TestUnionReplaceArg 分隔符必须插在标记内部
func TestUnionReplaceArg(t *testing.T) {
	got := unionReplaceArg("sqli9876543210")
	if got != "sqli-9876543210" {
		t.Fatalf("unionReplaceArg 结果异常: %q", got)
	}
	if strings.Contains(got, "sqli9876543210") {
		t.Fatalf("REPLACE 参数形态不得包含拼接后的标记: %q", got)
	}
}

// TestSqliUnionIgnoresReflectedInput 接口原样回显提交内容 → 不得判联合注入
// （修复前：回显里含 'sqli12345678' 字面量，必然误报）
func TestSqliUnionIgnoresReflectedInput(t *testing.T) {
	var reqs int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&reqs, 1)
		// 模拟"提交什么就返回什么"的接口：把参数值原样放进页面
		_, _ = w.Write([]byte("<div>搜索结果: " + r.URL.Query().Get("id") + "</div>"))
	}))
	defer srv.Close()

	sc := newSqliUnionTestScanner(t, srv.URL+"/search?id=1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if found {
		t.Fatalf("接口原样回显提交内容不应判为联合注入（命中明细: %+v）", sc.LastFoundDetail())
	}
	if atomic.LoadInt64(&reqs) == 0 {
		t.Fatalf("应至少发出一次注入探测请求")
	}
}

// TestSqliUnionHitsComputedMarker 模拟数据库执行 REPLACE 并回显计算结果 → 必须命中
// （回归保护：标记改成计算值后真实漏洞仍要能检出）
func TestSqliUnionHitsComputedMarker(t *testing.T) {
	markerRe := regexp.MustCompile(`sqli-(\d{10})`)
	var plainReq int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if m := markerRe.FindStringSubmatch(id); len(m) == 2 && strings.Contains(id, "UNION SELECT") {
			// 模拟数据库：REPLACE('sqli-<数字>','-','') → sqli<数字>
			_, _ = w.Write([]byte("row: sqli" + m[1]))
			return
		}
		atomic.AddInt64(&plainReq, 1)
		_, _ = w.Write([]byte("welcome"))
	}))
	defer srv.Close()

	sc := newSqliUnionTestScanner(t, srv.URL+"/item?id=1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if !found {
		t.Fatalf("数据库回显 REPLACE 计算结果应判为联合注入，实际未命中")
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatalf("命中后应保存漏洞明细（SilentReport）")
	}
	keywords := strings.Join(detail.SensitiveKeywords, "|")
	if !regexp.MustCompile(`sqli\d{10}`).MatchString(keywords) {
		t.Fatalf("命中关键字应包含拼接后的标记，实际 %q", keywords)
	}
	if !strings.Contains(keywords, "sqli-") {
		t.Fatalf("命中关键字应包含 REPLACE 参数形态（请求包高亮），实际 %q", keywords)
	}
	if atomic.LoadInt64(&plainReq) != 1 {
		t.Fatalf("原始包基线请求应只发一次，实际 %d 次", plainReq)
	}
}

// TestSqliUnionHitsWhenEndpointEchoesInput 接口既回显提交内容、又真实存在联合注入 → 仍要命中
// （计算标记的价值：回显伪造不出拼接后的标记，不会为了降误报牺牲真实漏洞）
func TestSqliUnionHitsWhenEndpointEchoesInput(t *testing.T) {
	markerRe := regexp.MustCompile(`sqli-(\d{10})`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		body := "搜索结果: " + id // 原样回显提交内容
		if m := markerRe.FindStringSubmatch(id); len(m) == 2 && strings.Contains(id, "UNION SELECT") {
			body += " | row: sqli" + m[1] // 模拟数据库执行结果也进入响应
		}
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	sc := newSqliUnionTestScanner(t, srv.URL+"/search?id=1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if !found {
		t.Fatalf("回显接口上的真实联合注入应命中，实际未命中")
	}
}

// TestSqliRandDigits 随机数字串长度与字符集
func TestSqliRandDigits(t *testing.T) {
	s := sqliRandDigits(10)
	if len(s) != 10 {
		t.Fatalf("长度应为 10，实际 %q", s)
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			t.Fatalf("应只含数字，实际 %q", s)
		}
	}
	if sqliRandDigits(0) != "" {
		t.Fatalf("长度 0 应返回空串")
	}
}
