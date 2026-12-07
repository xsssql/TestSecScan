package scanVuln

// urlStrayPercent_test.go —— 双重编码穿越 URL 必须能真正发出去（2026-10-15 用户实机报障）
//
// 报障形态（任务日志 t-edf324bb）：
//
//	Func[scan.Scanner.executeRequest-05]-HTTP请求失败: 请求第 1 步
//	  [http://10.10.10.192:811/cgi-bin/.%%32%65/.%%32%65/…/etc/passwd] 重试 3 次后仍失败:
//	  parse "…": invalid URL escape "%%3"
//
// 根因：Apache CVE-2021-41773 类**双重编码**路径里带**字面量百分号**（`%%32%65` 经目标一次解码
// 得到 `%2e`，再解一次才是 `.`），而 Go 的 url.Parse/net/http 直接拒收裸 `%` ⇒ 整步请求初始化失败。
//
// 修法：把"孤立的 `%`"（后面不是两位十六进制数字）转义成 `%25`。服务端解码一次得到的路径
// 与原样发送完全一致，因此**判定语义不变**（`%%32%65` 与 `%25%32%65` 都解码成 `%2e`）。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestEscapeStrayPercent(t *testing.T) {
	cases := []struct{ in, want string }{
		{"http://h/a/b", "http://h/a/b"},                             // 无百分号
		{"http://h/a%2eb", "http://h/a%2eb"},                         // 合法转义不动
		{"http://h/a%25b", "http://h/a%25b"},                         // 已转义的 % 不动（不会二次转义）
		{"http://h/a%%32%65/b", "http://h/a%25%32%65/b"},             // 双重编码：孤立 % 转 %25
		{"http://h/a%2e%2e/%%32%65/", "http://h/a%2e%2e/%25%32%65/"}, // 与合法转义混用
		{"http://h/trailing%", "http://h/trailing%25"},               // 结尾裸 %
		{"http://h/%zz", "http://h/%25zz"},                           // 非法转义
		{"http://h/100%擦", "http://h/100%25擦"},                       // 非十六进制字符
	}
	for _, c := range cases {
		if got := escapeStrayPercent(c.in); got != c.want {
			t.Errorf("escapeStrayPercent(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

// TestDoubleEncodedTraversalURLSent 双重编码穿越路径：请求真的发出去，且目标解码后仍是 %2e 穿越串
func TestDoubleEncodedTraversalURLSent(t *testing.T) {
	var gotPath, gotURI string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path  // 服务端**解码一次**后的路径 = 目标真正看到的路径
		gotURI = r.RequestURI // 线上的原始请求行
		_, _ = w.Write([]byte("root:x:0:0:root:/root:/bin/bash"))
	}))
	defer srv.Close()

	form := &conf.VulnFormYaml{
		Name:    "双重编码穿越",
		Enabled: true,
		RequestConfigs: []conf.RequestConfig{
			{
				Method: "GET",
				// 模版原文（poc/yaml/cve 里的 Apache 类模版同形）
				Url:    "/cgi-bin/.%%32%65/.%%32%65/etc/passwd",
				Remark: "双重编码路径穿越",
			},
		},
		MatchRules: []conf.MatchRule{
			{MatchType: "text", ResponseIndex: 0, Target: "body", Condition: "contains", Content: "root:x:0:0:"},
		},
	}

	sc := newLocalScanner(t, srv, form, 0)
	_, found, err := sc.Run()
	if err != nil {
		t.Fatalf("双重编码 URL 不应让整步请求失败: %v", err)
	}
	if !found {
		t.Fatalf("请求应发出并命中，实际未命中（服务端收到 path=%q uri=%q）", gotPath, gotURI)
	}
	// 目标解码一次后应当看到 `%2e`（这就是"双重编码"的全部意义）
	if gotPath != "/cgi-bin/.%2e/.%2e/etc/passwd" {
		t.Fatalf("目标解码后的路径 = %q，期望 %%2e 形态的穿越串", gotPath)
	}
	// 线上发出的原始请求行里是 %25（= 孤立百分号被合法转义）
	if !strings.Contains(gotURI, "%25%32%65") {
		t.Fatalf("线上请求行 = %q，期望含 %%25%%32%%65", gotURI)
	}
}
