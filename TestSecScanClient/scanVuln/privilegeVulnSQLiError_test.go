package scanVuln

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// vuln-000009 SQL 报错注入：报错特征分级 + 原始包基线过滤（2026-10-30）
// ============================================================
// 用户报障：响应里出现 "db2" 这种单词就判报错注入，误报严重。
// 修复要点：
//   1. 裸 "db2" 降为弱特征（必须伴随数据库错误上下文）；
//   2. 任何命中特征都要与"不带 payload 的原始包响应"比对，原始包已有 → 不计入命中。

// newSqliErrorTestScanner 构造 vuln-000009 的静默扫描器（命中只存明细不上报）
func newSqliErrorTestScanner(t *testing.T, flowURL string) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	sc, err := NewScanner(ScannerOption{
		VulnForm: &conf.VulnFormYaml{
			VulnIde:       "vuln-000009",
			Name:          "SQL注入-报错注入",
			Enabled:       true,
			PrivilegeVuln: 1,
		},
		Flow:             &conf.HttpCapturedFlow{URL: flowURL, Method: "GET"},
		TaskIde:          "sqli-error-test",
		UUID:             "uuid-sqli-error-test",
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

// matchPatterns 提取命中特征串集合（便于断言"命中了哪条签名"）
func matchPatterns(hits []sqlErrorMatch) map[string]bool {
	m := make(map[string]bool, len(hits))
	for _, h := range hits {
		m[h.Pattern] = true
	}
	return m
}

// TestMatchSQLErrorDetailsDB2 裸 db2 不再单关键字判定；DB2 报错报文本身仍然命中
func TestMatchSQLErrorDetailsDB2(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		want   string // 期望命中的特征串；空=期望零命中
		hasHit bool
	}{
		{"裸 db2 无上下文（产品名）", "Welcome to DB2 documentation", "", false},
		{"裸 db2 无上下文（静态资源名）", "db2-backup-2026.tar.gz", "", false},
		{"JDBC 连接串", "jdbc:db2://127.0.0.1:50000/sample", "", false},
		{"DB2 报错报文", "DB2 SQL error: SQLCODE=-204, SQLSTATE=42704", "db2 sql error", true},
		{"IBM CLI 驱动报错", "[IBM][CLI Driver][DB2/LINUXX8664] SQL0204N invalid name", "[db2", true},
		{"DB2 JDBC 异常类名", "com.ibm.db2.jcc.am.SqlSyntaxErrorException: bad grammar", "com.ibm.db2", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hits := matchSQLErrorDetails(c.body)
			if !c.hasHit {
				if len(hits) != 0 {
					t.Fatalf("期望零命中，实际命中 %v", matchPatterns(hits))
				}
				return
			}
			if !matchPatterns(hits)[c.want] {
				t.Fatalf("期望命中特征 %q，实际命中 %v", c.want, matchPatterns(hits))
			}
		})
	}
}

// TestMatchSQLErrorDetailsWeakNeedsContext 弱特征必须伴随数据库错误上下文
func TestMatchSQLErrorDetailsWeakNeedsContext(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		hasHit bool
	}{
		{"前端 SyntaxError（JS 噪声）", "Uncaught SyntaxError: Unexpected token '<'", false},
		{"JSON 解析错误（无数据库上下文）", `{"message":"unexpected token"}`, false},
		{"单独 jdbc 连接示例", "jdbc:mysql://127.0.0.1:3306/test", false},
		{"单独 sql server 产品名", "Microsoft SQL Server 2019 documentation", false},
		{"语法错误 + 数据库上下文", "database driver: syntax error, unexpected end of input", true},
		{"PG 位置提示", `near "id": syntax error`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hits := matchSQLErrorDetails(c.body)
			if c.hasHit && len(hits) == 0 {
				t.Fatalf("期望命中，实际零命中: %s", c.body)
			}
			if !c.hasHit && len(hits) != 0 {
				t.Fatalf("期望零命中，实际命中 %v", matchPatterns(hits))
			}
		})
	}
}

// TestMatchSQLErrorDetailsStrongSignatures 强特征（多词报错报文）单独命中即可
func TestMatchSQLErrorDetailsStrongSignatures(t *testing.T) {
	cases := []struct{ body, want string }{
		{"You have an error in your SQL syntax; check the manual", "you have an error in your sql syntax"},
		{`ERROR: syntax error at or near "id"`, "syntax error at or near"},
		{"Syntax error in SQL statement \"SELECT * FROM T WHERE\"", "syntax error in sql"},
		{"Incorrect syntax near the keyword 'OR'.", "incorrect syntax near"},
	}
	for _, c := range cases {
		if !matchPatterns(matchSQLErrorDetails(c.body))[c.want] {
			t.Fatalf("期望命中特征 %q，实际 %v", c.want, matchPatterns(matchSQLErrorDetails(c.body)))
		}
	}
}

// TestFilterNewSQLSigMatches 基线里已存在的特征必须被剔除
func TestFilterNewSQLSigMatches(t *testing.T) {
	matches := []sqlErrorMatch{
		{Pattern: "db2", Text: "DB2"},
		{Pattern: "sql syntax", Text: "SQL syntax"},
	}
	got := filterNewSQLSigMatches(matches, map[string]bool{"db2": true})
	if len(got) != 1 || got[0].Pattern != "sql syntax" {
		t.Fatalf("应只保留注入后新增的 sql syntax，实际 %+v", got)
	}
	// 无基线（基线请求失败）时退化为不过滤
	if got := filterNewSQLSigMatches(matches, nil); len(got) != 2 {
		t.Fatalf("无基线时应原样返回，实际 %+v", got)
	}
}

// TestSqliErrorBasedScanIgnoresBaselineKeyword 页面本身含 "DB2 database"（弱特征+上下文）→ 不得上报，
// 且必须真的发过原始包基线请求（证明是基线比对拦下的，而不是弱特征规则误打误撞）
func TestSqliErrorBasedScanIgnoresBaselineKeyword(t *testing.T) {
	var plainReq, payloadReq int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if strings.ContainsAny(id, `'"`) {
			atomic.AddInt64(&payloadReq, 1)
		} else {
			atomic.AddInt64(&plainReq, 1)
		}
		// 与 payload 无关的静态内容：页面本身提到 DB2 数据库
		_, _ = w.Write([]byte("DB2 database product overview - version 11.5"))
	}))
	defer srv.Close()

	sc := newSqliErrorTestScanner(t, srv.URL+"/item?id=1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if found {
		t.Fatalf("页面固有 DB2 关键字不应判为报错注入（命中明细: %+v）", sc.LastFoundDetail())
	}
	if atomic.LoadInt64(&plainReq) == 0 {
		t.Fatalf("注入响应命中签名后应发出一次原始包基线请求")
	}
	if atomic.LoadInt64(&payloadReq) == 0 {
		t.Fatalf("应至少发出一个注入 payload 请求")
	}
}

// TestSqliErrorBasedScanHitsNewErrorSignature 原始包干净、注入后才出现报错 → 必须命中
// （回归保护：基线过滤不能把真实漏洞一起过滤掉）
func TestSqliErrorBasedScanHitsNewErrorSignature(t *testing.T) {
	var plainReq int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if strings.ContainsAny(id, `'"`) {
			_, _ = w.Write([]byte("You have an error in your SQL syntax; check the manual that corresponds to your MySQL server version"))
			return
		}
		atomic.AddInt64(&plainReq, 1)
		_, _ = w.Write([]byte("normal product page"))
	}))
	defer srv.Close()

	sc := newSqliErrorTestScanner(t, srv.URL+"/item?id=1")
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("扫描失败: %v", err)
	}
	if !found {
		t.Fatalf("注入后才出现的 SQL 报错应命中，实际未命中")
	}
	detail := sc.LastFoundDetail()
	if detail == nil {
		t.Fatalf("命中后应保存漏洞明细（SilentReport）")
	}
	keywords := strings.Join(detail.SensitiveKeywords, "|")
	if !strings.Contains(strings.ToLower(keywords), "you have an error in your sql syntax") {
		t.Fatalf("命中关键字应包含实际报错原文，实际 %q", keywords)
	}
	if !strings.Contains(detail.SensitiveMatchRule, "原始包响应中") {
		t.Fatalf("匹配公式应说明基线过滤口径，实际 %q", detail.SensitiveMatchRule)
	}
	if atomic.LoadInt64(&plainReq) != 1 {
		t.Fatalf("原始包基线请求应只发一次，实际 %d 次", plainReq)
	}
}
