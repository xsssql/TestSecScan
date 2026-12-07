package scanVuln

// pocStaticTarget_test.go —— 静态资源目标筛选 + 探测去重 + 命中特征词提取的护栏（2026-10-20，见 CLAUDE.md 3.692）
//
// 用户报障（原文）：
//   ① "js、css、png、jpg、jpeg、xlsx 这种资源文件，大部分 poc 没必要使用目录扫描和完整包参数包替换"，
//      除了目录浏览 vuln-000004 与敏感信息泄露外都可以跳过；
//   ② "vuln-000004 在匹配结果里面根本看不到检测的关键字"，希望能把关键字单独提取出来放进匹配结果，
//      否则误报调优必须更新扫描节点；
//   ③ "vuln-000005 可以同时和 vuln-000004 一起检测，没有必要再重新遍历访问一遍目录，节省请求次数"；
//   ④ 现象是"选择 600 个数据包扫描一晚上都未能完成扫描"。
//
// 这些判定的失效方式都是**静默**的：多跳一个资源文件 = 白烧请求（不报错），
// 少跳一个 = 漏报（也不报错）；去重键写错 = 漏探（同样不报错）。所以全部钉在这里。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// ── ① 资源文件判定 ────────────────────────────────────────────────────────────

func TestIsStaticResourceURL(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		// 用户点名的类型
		{"http://h/static/app.js", true},
		{"https://h/a/b/site.css", true},
		{"http://h/img/logo.png", true},
		{"http://h/img/photo.JPG", true},  // 大小写不敏感
		{"http://h/img/photo.jpeg", true}, // 大小写不敏感
		{"http://h/x/report.xlsx", true},
		// 带 query / fragment / 矩阵参数
		{"http://h/static/app.js?v=20261020", true},
		{"http://h/static/app.js#hash", true},
		{"http://h/static/app.js;jsessionid=ABC", true},
		// 其它资源类
		{"http://h/f/font.woff2", true},
		{"http://h/m/video.mp4", true},
		{"http://h/d/pack.zip", true},
		{"http://h/d/manual.pdf", true},
		// 不是资源：路径没有扩展名（参数里出现 .js 不算）
		{"http://h/api/getFile?name=a.js", false},
		{"http://h/api/v2/users", false},
		{"http://h/admin/", false},
		{"http://h/", false},
		{"", false},
		// 刻意**不**算资源：接口类文本响应（可能是敏感信息载体）
		{"http://h/api/config.json", false},
		{"http://h/api/list.xml", false},
		{"http://h/robots.txt", false},
	}
	for _, c := range cases {
		if got := IsStaticResourceURL(c.url); got != c.want {
			t.Errorf("IsStaticResourceURL(%q)=%v want %v", c.url, got, c.want)
		}
	}
}

// ── ② 该不该跳过（POC × 目标）────────────────────────────────────────────────

func normalPoc(depth string) conf.VulnFormYaml {
	return conf.VulnFormYaml{VulnIde: "vuln-000009", TestDepth: depth}
}

func TestShouldSkipStaticResourceTarget_ByDepthAndPoc(t *testing.T) {
	jsURL := "http://h/static/app.js"
	apiURL := "http://h/api/v2/users"

	cases := []struct {
		name string
		form conf.VulnFormYaml
		url  string
		want bool
	}{
		{"pack + 普通漏洞 + js → 跳过（用户报障主因）", normalPoc("pack"), jsURL, true},
		{"single-dir + 普通漏洞 + png → 跳过", normalPoc("single-dir"), "http://h/img/a.png", true},
		{"pack + 普通漏洞 + 接口 URL → 不跳", normalPoc("pack"), apiURL, false},
		{"single-domain + js → 不跳（域名级探测与目标是不是资源无关）", normalPoc("single-domain"), jsURL, false},
		{"目录浏览 vuln-000004 + js → 不跳（要逐级探目录）", conf.VulnFormYaml{VulnIde: "vuln-000004", TestDepth: "pack"}, jsURL, false},
		{"空测试深度（旧模板）+ js → 不跳（从严，宁可多扫不误跳）", conf.VulnFormYaml{VulnIde: "vuln-000009"}, jsURL, false},
	}
	for _, c := range cases {
		if got := ShouldSkipStaticResourceTarget(c.form, c.url); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// 敏感信息泄露类靠**模板数据**识别（不写死 id）：用户自建/改过的敏感信息模板同样生效 ——
// 这正是用户"后续调优不想每次都更新扫描节点"的诉求。
func TestShouldSkipStaticResourceTarget_SensitiveTemplateIsDataDriven(t *testing.T) {
	sensitive := func(isOpen string) conf.VulnFormYaml {
		return conf.VulnFormYaml{
			VulnIde:   "vuln-custom-sensitive", // 刻意用一个非内置 id
			TestDepth: "pack",
			MatchRules: []conf.MatchRule{{
				MatchType: "text", Target: "body", Condition: "contains",
				SpecialRules: []conf.SpecialRule{{"match": "keyword", "keyword": "password\nAKIA", "isOpen": isOpen}},
			}},
		}
	}
	if ShouldSkipStaticResourceTarget(sensitive("true"), "http://h/static/app.js") {
		t.Error("模板声明了启用的敏感信息规则 ⇒ 必须保留资源文件目标（要在 js/css 内容里匹配敏感信息）")
	}
	if !ShouldSkipStaticResourceTarget(sensitive("false"), "http://h/static/app.js") {
		t.Error("敏感信息规则被显式关闭（isOpen=false）⇒ 资源文件没有保留价值，应跳过")
	}
	// 只写了 match 没有 keyword（空规则）不算
	empty := conf.VulnFormYaml{VulnIde: "x", TestDepth: "pack",
		MatchRules: []conf.MatchRule{{SpecialRules: []conf.SpecialRule{{"match": "keyword", "keyword": "  "}}}}}
	if !ShouldSkipStaticResourceTarget(empty, "http://h/static/app.js") {
		t.Error("空关键字的规则不算敏感信息模板，应跳过")
	}
}

// ── ③ 探测去重 ────────────────────────────────────────────────────────────────

func TestProbeCaches_DedupAndReset(t *testing.T) {
	ResetProbeCaches("t-cache")
	auth := map[string]string{"Cookie": "sid=1"}
	noAuth := map[string]string{}

	// 目录探测：首次不跳过，重复即跳过
	if DirProbeAlreadyDone("t-cache", "vuln-000004", "GET", "http://h/a/", auth) {
		t.Error("第一次目录探测不该被判为已探测")
	}
	if !DirProbeAlreadyDone("t-cache", "vuln-000004", "GET", "http://h/a/", auth) {
		t.Error("同一（漏洞+URL+认证）第二次探测必须跳过（600 个数据包重复跑同一字典就是用户报障的成本）")
	}
	// 不同漏洞不共用（各检测器对同一响应各判各的，共用会漏报）
	if DirProbeAlreadyDone("t-cache", "vuln-000016", "GET", "http://h/a/", auth) {
		t.Error("不同漏洞之间不得共用目录探测去重（会漏报另一个检测器的结论）")
	}
	// 认证上下文不同不共用（Cookie 不同 ⇒ 响应可能不同）
	if DirProbeAlreadyDone("t-cache", "vuln-000004", "GET", "http://h/a/", noAuth) {
		t.Error("认证上下文不同（Cookie 不同）不得共用去重（登录态看到的目录列表不一样）")
	}

	// S3 检查：跨检测器共用（判定只依赖响应体 + 模板）—— 这正是"和目录浏览一起检测时不再重复遍历"的依据
	if S3CheckAlreadyDone("t-cache", "GET", "http://h/a/", auth) {
		t.Error("第一次 S3 检查不该被判为已检查")
	}
	if !S3CheckAlreadyDone("t-cache", "GET", "http://h/a/", auth) {
		t.Error("已做过的 S3 判定必须跳过（vuln-000005 不必重发一次相同请求）")
	}

	// 任务开始时清空：跨"同一任务号的两次扫描"必须重新探测
	ResetProbeCaches("t-cache")
	if DirProbeAlreadyDone("t-cache", "vuln-000004", "GET", "http://h/a/", auth) {
		t.Error("任务开始（ResetProbeCaches）后应重新探测")
	}
	if S3CheckAlreadyDone("t-cache", "GET", "http://h/a/", auth) {
		t.Error("任务开始（ResetProbeCaches）后 S3 检查应重新判定")
	}

	// 无任务号：绝不因为缓存把扫描停掉
	if DirProbeAlreadyDone("", "vuln-000004", "GET", "http://h/a/", auth) ||
		S3CheckAlreadyDone("", "GET", "http://h/a/", auth) {
		t.Error("无任务号时不得启用去重（宁可重复探测，也不能漏探）")
	}
}

// TestDirScanUnitAllowed 目录扫描"域名单趟门禁"（2026-11-07）：
// 同（漏洞×域名×认证上下文）只跑第一趟；同（漏洞×域名）的认证上下文数达到上限后跳过。
// 背景：200 个不同 Cookie 的数据包把 per-URL 缓存打穿，9637 条字典 × 200 上下文 ≈ 193 万请求。
func TestDirScanUnitAllowed(t *testing.T) {
	ResetProbeCaches("t-dir-gate")
	defer ResetProbeCaches("t-dir-gate")

	// 同域名同上下文：第一趟放行，第二趟跳过（每个域名默认就扫描一次）
	if !DirScanUnitAllowed("t-dir-gate", "vuln-000016", "h.example.com", "-") {
		t.Error("第一趟目录扫描应放行")
	}
	if DirScanUnitAllowed("t-dir-gate", "vuln-000016", "h.example.com", "-") {
		t.Error("同（漏洞×域名×认证上下文）第二趟必须跳过（这是 200 万请求放大源的主闸门）")
	}

	// 不同认证上下文：上限内放行（登录态目录可见性可能不同，保留代表性差异）
	if !DirScanUnitAllowed("t-dir-gate", "vuln-000016", "h.example.com", "sid=2") {
		t.Errorf("第 2 个认证上下文（上限 %d 内）应放行", DirScanMaxAuthContexts)
	}
	// 超出上限：Cookie 多样性不再线性放大请求量
	if DirScanUnitAllowed("t-dir-gate", "vuln-000016", "h.example.com", "sid=3") {
		t.Errorf("第 3 个认证上下文（超上限 %d）必须跳过", DirScanMaxAuthContexts)
	}

	// 不同漏洞 / 不同域名互不影响（各自的字典探测各跑一次）
	if !DirScanUnitAllowed("t-dir-gate", "vuln-000004", "h.example.com", "-") {
		t.Error("不同漏洞（000004/000016 各判各的）不得互相挡")
	}
	if !DirScanUnitAllowed("t-dir-gate", "vuln-000016", "other.example.com", "-") {
		t.Error("不同域名的目录扫描必须各自跑一次")
	}

	// 任务开始（ResetProbeCaches）后重新放行
	ResetProbeCaches("t-dir-gate")
	if !DirScanUnitAllowed("t-dir-gate", "vuln-000016", "h.example.com", "-") {
		t.Error("任务开始后应重新放行（跨扫描复用会漏探）")
	}

	// 无任务号 / 空域名：绝不因为缓存把扫描停掉
	if !DirScanUnitAllowed("", "vuln-000016", "h.example.com", "-") ||
		!DirScanUnitAllowed("t-dir-gate", "vuln-000016", "", "-") {
		t.Error("无任务号/空域名时不得启用门禁（宁可重复探测，也不能漏探）")
	}
}

// ── ④ 命中特征词（要写进匹配结果的关键字）─────────────────────────────────────

func TestDirListingSignature(t *testing.T) {
	// 强特征：命中即判定，并返回特征词本身
	sig, ok := dirListingSignature("<html><title>Index of /admin</title></html>")
	if !ok || sig != "index of /" {
		t.Errorf("强特征应命中并返回特征词，got (%q,%v)", sig, ok)
	}
	// 组合特征 ≥3：返回 combo: 形式（用户可在结果里看到到底哪几个词凑成的判定）
	// 入参刻意避开强特征词（last modified / to parent directory / parent directory</a> 都算强特征）
	sig, ok = dirListingSignature("Files here - parent directory listing<ul><li>[dir] <a href='/x'>x</a>")
	if !ok {
		t.Fatal("组合特征（parent directory + [dir] + <a href）应判定为目录列表")
	}
	if len(sig) < len("combo:") || sig[:len("combo:")] != "combo:" {
		t.Errorf("组合特征命中应返回 combo: 前缀，got %q", sig)
	}
	// 组合特征只有 2 个：不判定（减少误报）
	if _, ok := dirListingSignature("parent directory [dir]"); ok {
		t.Error("组合特征不足 3 个不该判定命中")
	}
	// 普通页面：不判定
	if _, ok := dirListingSignature("<html><body>welcome</body></html>"); ok {
		t.Error("普通页面不该被判为目录列表")
	}
}

func TestS3ListingSignature(t *testing.T) {
	sig, ok := s3ListingSignature("<?xml?><ListBucketResult><Contents><Key>a</Key></Contents></ListBucketResult>")
	if !ok || sig == "" {
		t.Errorf("S3 强特征应命中并返回特征词，got (%q,%v)", sig, ok)
	}
	sig, ok = s3ListingSignature("x-amz-request-id: 1\ns3.amazonaws.com")
	if !ok {
		t.Fatal("组合特征 ≥2 应判定为 S3 桶列表")
	}
	if len(sig) < 6 || sig[:6] != "combo:" {
		t.Errorf("组合命中应返回 combo: 前缀，got %q", sig)
	}
	if _, ok := s3ListingSignature("<html>hello</html>"); ok {
		t.Error("普通页面不该被判为 S3 桶列表")
	}
}
