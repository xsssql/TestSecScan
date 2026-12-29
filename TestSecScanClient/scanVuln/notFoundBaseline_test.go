package scanVuln

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================================
// 任务级 404 基线采样与误报闸门 护栏 —— 2026-09-25
// ============================================================================
// 覆盖：随机 URL 生成（php/aspx/无后缀/根路径）、认证头去除、HTTP 响应体剥离、
// 响应体截断、域名匹配、任务基线闸门（预置基线避免真实发包）、POC 发现证据提取。

// TestBuildRandomProbeURLsPhp 带 .php 的 URL → 三个变体（同目录无后缀/同目录带后缀/上级目录带后缀）
func TestBuildRandomProbeURLsPhp(t *testing.T) {
	variants := buildRandomProbeURLs("/11/22/index.php?a=1")
	if len(variants) != 3 {
		t.Fatalf("应生成3个随机URL,实际%d个: %v", len(variants), variants)
	}
	for _, v := range variants {
		if v == "/11/22/index.php" || v == "/11/22" {
			t.Fatalf("随机URL不得与原路径相同: %v", variants)
		}
		if strings.Contains(v, "?") {
			t.Fatalf("随机URL不得携带query: %v", variants)
		}
	}
	if !strings.HasPrefix(variants[0], "/11/22/") || strings.Contains(variants[0], ".php") {
		t.Fatalf("变体1应为同目录无后缀随机路径,实际: %s", variants[0])
	}
	if !strings.HasPrefix(variants[1], "/11/22/") || !strings.HasSuffix(variants[1], ".php") {
		t.Fatalf("变体2应为同目录带.php随机路径,实际: %s", variants[1])
	}
	if !strings.HasPrefix(variants[2], "/11/") || strings.HasPrefix(variants[2], "/11/22/") || !strings.HasSuffix(variants[2], ".php") {
		t.Fatalf("变体3应为上级目录带.php随机路径,实际: %s", variants[2])
	}
}

// TestBuildRandomProbeURLsAspx aspx 站点 → 随机URL必须带 .aspx，不得引入 .php
func TestBuildRandomProbeURLsAspx(t *testing.T) {
	variants := buildRandomProbeURLs("/a/b/page.aspx")
	for _, v := range variants[1:] {
		if strings.Contains(v, ".php") {
			t.Fatalf("aspx站点不得生成.php随机URL: %v", variants)
		}
	}
	if !strings.HasSuffix(variants[1], ".aspx") || !strings.HasSuffix(variants[2], ".aspx") {
		t.Fatalf("aspx站点的变体2/3应带.aspx: %v", variants)
	}
}

// TestBuildRandomProbeURLsNoExt 无扩展名 URL → 生成的随机URL全部不带扩展名
func TestBuildRandomProbeURLsNoExt(t *testing.T) {
	variants := buildRandomProbeURLs("/11/22/list")
	if len(variants) != 3 {
		t.Fatalf("无扩展名也应生成3个变体: %v", variants)
	}
	for _, v := range variants {
		if strings.Contains(v, ".") && !strings.EqualFold(v, "/11/22/list") {
			t.Fatalf("无扩展名站点生成的随机URL不得带后缀: %v", variants)
		}
	}
}

// TestBuildRandomProbeURLsRoot 根路径文件 / 根路径 → 不产生空路径或双斜杠
func TestBuildRandomProbeURLsRoot(t *testing.T) {
	for _, in := range []string{"/index.php", "/", "", "/a.php"} {
		variants := buildRandomProbeURLs(in)
		for _, v := range variants {
			if v == "" || strings.Contains(v, "//") {
				t.Fatalf("输入[%s]生成的随机URL存在空路径/双斜杠: %v", in, variants)
			}
			if !strings.HasPrefix(v, "/") {
				t.Fatalf("随机URL必须是绝对路径: %v", variants)
			}
		}
	}
}

// TestStripAuthHeaders 认证类头部必须被去除，普通头部保留
func TestStripAuthHeaders(t *testing.T) {
	in := "Host: abc.com\r\nCookie: PHPSESSID=abc123\r\nAuthorization: Basic YWRtaW46MTIz\r\nX-Auth-Token: t1\r\nX-Token: t2\r\nX-Api-Key: k1\r\nUser-Agent: Moz\r\nAccept: */*"
	out := stripAuthHeaders(in)
	lower := strings.ToLower(out)
	for _, banned := range []string{"cookie", "authorization", "token", "api-key"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("认证头[%s]未被去除: %s", banned, out)
		}
	}
	for _, keep := range []string{"Host: abc.com", "User-Agent: Moz", "Accept: */*"} {
		if !strings.Contains(out, keep) {
			t.Fatalf("普通头部[%s]被误删: %s", keep, out)
		}
	}
}

// TestStripHttpResponseHeaders 完整响应报文 → 取响应体；非报文形态原样返回
func TestStripHttpResponseHeaders(t *testing.T) {
	full := []byte("HTTP/1.1 404 Not Found\r\nContent-Type: text/html\r\n\r\n<html>404 page</html>")
	body := stripHttpResponseHeaders(full)
	if string(body) != "<html>404 page</html>" {
		t.Fatalf("应剥离响应头取响应体,实际: %q", body)
	}
	bare := []byte("<html>404 page</html>")
	if string(stripHttpResponseHeaders(bare)) != string(bare) {
		t.Fatal("非HTTP报文形态应原样返回")
	}
}

// TestTruncateBaselineBody 超长响应体截断至 NotFoundBaselineBodyCap
func TestTruncateBaselineBody(t *testing.T) {
	big := make([]byte, conf.NotFoundBaselineBodyCap+100)
	if got := truncateBaselineBody(big); len(got) != conf.NotFoundBaselineBodyCap {
		t.Fatalf("应截断至%d字节,实际%d", conf.NotFoundBaselineBodyCap, len(got))
	}
	small := []byte("small")
	if got := truncateBaselineBody(small); string(got) != "small" {
		t.Fatal("短响应体不得截断")
	}
}

// TestSameBaselineDomain scheme 差异与 host:port 形态必须判定为同一域名
func TestSameBaselineDomain(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"http://abc.com", "http://abc.com", true},
		{"http://abc.com", "https://abc.com", true},   // scheme 不同
		{"abc.com:8080", "http://abc.com:8080", true}, // baseHost 形态 vs Domain 形态
		{"http://abc.com:8080/x", "abc.com:8080", true},
		// 2026-12-14：端口**不**参与同域比较（漏洞 DomainName 来自流量包、不带端口；
		// 比端口会让同域样本全部失配 → 闸门静默失效）。跨端口风险由 sameBaselineOrigin 兜住。
		{"http://127.0.0.1:9001", "127.0.0.1:9002", true},
		{"http://abc.com", "http://def.com", false},
		{"", "http://abc.com", false},
	}
	for _, c := range cases {
		if got := sameBaselineDomain(c.a, c.b); got != c.want {
			t.Fatalf("sameBaselineDomain(%q,%q)=%v,期望%v", c.a, c.b, got, c.want)
		}
	}
}

// TestSuppressByTaskBaselines 任务基线闸门：与基线相似 → 抑制；不同 → 保留；无任务 → 不启用
func TestSuppressByTaskBaselines(t *testing.T) {
	taskIde := "task-fp-unit-1"
	host := "fp-task.example.com"
	baseline := []byte("<html><body>统一404页：页面不存在Not Found</body></html>")

	// 预置任务基线（避免真实发包）
	conf.LTask.Lock()
	conf.GConf.TaskRun[taskIde] = conf.ScanTaskInfo{
		Config: conf.NewWebScanTaskConfig{TaskIde: taskIde},
		Baselines: &conf.NotFoundBaselineStore{Samples: []conf.NotFoundBaselineSample{
			{Domain: "http://" + host, URL: "http://" + host + "/xxxxx", Method: "GET", Kind: conf.NotFoundBaselineKindDomain, StatusCode: 404, Body: baseline},
		}},
	}
	conf.LTask.Unlock()
	defer func() {
		conf.LTask.Lock()
		delete(conf.GConf.TaskRun, taskIde)
		conf.LTask.Unlock()
	}()

	// 1. 与基线一致 → 抑制
	sim, hasBaseline, suppress := suppressByTaskBaselines(taskIde, host, baseline)
	if !hasBaseline || !suppress {
		t.Fatalf("响应与任务基线一致必须抑制: sim=%.2f hasBaseline=%v suppress=%v", sim, hasBaseline, suppress)
	}

	// 2. baseHost 形态（无 scheme）也要能匹配上样本
	_, hasBaseline, _ = suppressByTaskBaselines(taskIde, host, baseline)
	if !hasBaseline {
		t.Fatal("host:port 形态的域名应能匹配基线样本")
	}

	// 3. 真实漏洞证据页（与基线完全不同）→ 保留
	evidence := []byte("<html><body>phpinfo() PHP Version 8.0.2 System: Windows NT mysql.default_socket root:123456</body></html>")
	_, _, suppress = suppressByTaskBaselines(taskIde, host, evidence)
	if suppress {
		t.Fatal("与基线完全不同的真实证据页不得抑制")
	}

	// 3.1 同构但**不相等**的页面（2026-12-14 口径）→ 保留。
	// 真实事故：S3 兄弟桶列表页 XML 只差桶名，相似度 0.95 ≥ 0.80 被整条误杀；
	// 收紧后只按"逐字节完全相同"判定。
	sibling := []byte("<html><body>统一404页：页面不存在Not Found！</body></html>")
	if sim, hasBaseline, suppress := suppressByTaskBaselines(taskIde, host, sibling); !hasBaseline || suppress {
		t.Fatalf("同域相似但不相同的页面不得抑制: sim=%.2f hasBaseline=%v suppress=%v", sim, hasBaseline, suppress)
	}

	// 3.2 跨端口：别的服务（8081）没有自己的基线样本时，不得用 8080 的基线（即使正文逐字节相同）
	const otherPortHost = "fp-task.example.com:8081"
	srcURL := "http://" + otherPortHost + "/probe"
	if sim, hasBaseline, suppress := classifyByTaskBaselines(taskIde, otherPortHost, srcURL, baseline); hasBaseline || suppress {
		t.Fatalf("跨端口样本不得判定抑制: sim=%.2f hasBaseline=%v suppress=%v", sim, hasBaseline, suppress)
	}
	// 3.3 同端口（同源）逐字节相同 → 抑制
	srcURL2 := "http://" + host + "/probe"
	if _, hasBaseline, suppress := classifyByTaskBaselines(taskIde, host, srcURL2, baseline); !hasBaseline || !suppress {
		t.Fatalf("同源样本逐字节相同必须抑制: hasBaseline=%v suppress=%v", hasBaseline, suppress)
	}

	// 4. 无任务基线 → hasBaseline=false（调用方回退旧逻辑）
	sim, hasBaseline, suppress = suppressByTaskBaselines("task-no-baseline", host, baseline)
	if hasBaseline || suppress || sim != 0 {
		t.Fatalf("无基线任务应返回 hasBaseline=false: sim=%.2f hasBaseline=%v suppress=%v", sim, hasBaseline, suppress)
	}
}

// TestFpFindingBody Go/WASM 发现证据提取：优先 Response 报文体，回退 Evidence
func TestFpFindingBody(t *testing.T) {
	f := conf.GoVulnFinding{
		Response: "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n\r\n<html>hit</html>",
		Evidence: "evidence-fallback",
	}
	if got := string(fpFindingBody(f)); got != "<html>hit</html>" {
		t.Fatalf("应优先取Response报文体,实际:%q", got)
	}
	f2 := conf.GoVulnFinding{Evidence: "<html>evi</html>"}
	if got := string(fpFindingBody(f2)); got != "<html>evi</html>" {
		t.Fatalf("Response为空应回退Evidence,实际:%q", got)
	}
	if body := fpFindingBody(conf.GoVulnFinding{}); body != nil {
		t.Fatal("两者都为空应返回nil")
	}
}
