package scanVuln

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// rootDomain_test.go 根域名标记护栏（2026-10-21）
//
// 用户口径："有些网站部署的根目录是 http://a.com/pass/，整个应用在 pass/ 路径下才是网站根目录。
// 标记后，测试深度=域名扫描的 POC 应该拼接到 http://a.com/pass/ + POC 请求 URL；
// 同一任务可能包含多个 URL，用户只标记了某个/某几个时，其他未标记的域名仍按主机根拼接。"
//
// 这些缺陷都不报错，只表现为"扫错目录 / 漏扫"，故用单测钉住：
//  ① NormalizeRootPath 的规整口径（路径 / 完整 URL / 入口文件 / 空值）；
//  ② 标记按 IdeTraffic 逐包生效，未标记的包 RootPath 保持空；
//  ③ ConvertPackByDepth(single-domain) 对已标记包产出子目录根地址，对未标记包仍是主机根；
//  ④ Scanner 对 single-domain 把 RootPath 当作唯一目录前缀（模板路径拼到其后）。

func TestNormalizeRootPath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"http://a.com/pass/", "/pass/"},
		{"https://a.com/pass/app", "/pass/app/"},
		{"http://a.com/pass/index.php", "/pass/"},
		{"http://a.com/pass/index.php?x=1#frag", "/pass/"},
		{"http://a.com", "/"},
		{"http://a.com/", "/"},
		{"", "/"},
		{"/", "/"},
		{"pass", "/pass/"},
		{"/pass", "/pass/"},
		{"/pass/", "/pass/"},
		{"/a/b/c.jsp", "/a/b/"},
	}
	for _, c := range cases {
		if got := NormalizeRootPath(c.in); got != c.want {
			t.Errorf("NormalizeRootPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestApplyRootDomainMarks(t *testing.T) {
	packs := []conf.HttpCapturedFlow{
		{IdeTraffic: "cap-marked", URL: "http://a.com/pass/index.php"},
		{IdeTraffic: "cap-unmarked", URL: "http://b.com/index.php"},
		{IdeTraffic: "cap-legacy", URL: "http://c.com/app/home.jsp"},
	}
	marks := map[string]string{
		"cap-marked": "/pass/",
		"cap-legacy": "1", // 兼容只传纯标记值：按包自身 URL 推导根路径
	}
	ApplyRootDomainMarks(marks, packs)

	if packs[0].RootPath != "/pass/" {
		t.Errorf("已标记包 RootPath = %q, want /pass/", packs[0].RootPath)
	}
	if packs[1].RootPath != "" {
		t.Errorf("未标记包 RootPath 不应被赋值，实际 %q", packs[1].RootPath)
	}
	if packs[2].RootPath != "/app/" {
		t.Errorf("纯标记值兜底推导 RootPath = %q, want /app/", packs[2].RootPath)
	}
}

// TestConvertPackByDepthSingleDomainRootPath 域名扫描的目标地址：
//   - 已标记 http://a.com/pass/ ⇒ http://a.com/pass/
//   - 未标记 b.com               ⇒ http://b.com/
//   - 未标记 c.com               ⇒ http://c.com/   （同一任务混合两种口径）
func TestConvertPackByDepthSingleDomainRootPath(t *testing.T) {
	marked := conf.HttpCapturedFlow{
		IdeTraffic: "cap-a", Method: "GET", URL: "http://a.com/pass/index.php",
		RootPath: "/pass/", RequestBody: []byte("a=1"),
	}
	unmarkedB := conf.HttpCapturedFlow{
		IdeTraffic: "cap-b", Method: "GET", URL: "http://b.com/api/list?id=1",
		RequestBody: []byte("b=2"),
	}
	unmarkedC := conf.HttpCapturedFlow{
		IdeTraffic: "cap-c", Method: "GET", URL: "http://c.com/",
	}

	cases := []struct {
		name string
		flow conf.HttpCapturedFlow
		want string
	}{
		{"已标记", marked, "http://a.com/pass/"},
		{"未标记 b", unmarkedB, "http://b.com/"},
		{"未标记 c", unmarkedC, "http://c.com/"},
	}
	for _, c := range cases {
		got := ConvertPackByDepth(c.flow, "single-domain")
		if len(got) != 1 {
			t.Fatalf("%s: 应产出 1 个包，实际 %d 个", c.name, len(got))
		}
		if got[0].URL != c.want {
			t.Errorf("%s: URL = %q, want %q", c.name, got[0].URL, c.want)
		}
		if len(got[0].RequestBody) != 0 {
			t.Errorf("%s: 域名扫描应清空 Body，实际 %q", c.name, got[0].RequestBody)
		}
	}
	// 已标记包的 RootPath 必须继续随转换后的包传下去（Scanner 要用它拼模板路径）
	if got := ConvertPackByDepth(marked, "single-domain"); got[0].RootPath != "/pass/" {
		t.Errorf("转换后 RootPath = %q, want /pass/", got[0].RootPath)
	}
}

func TestScannerSingleDomainRootPath(t *testing.T) {
	s := &Scanner{opt: ScannerOption{
		VulnForm: &conf.VulnFormYaml{TestDepth: "single-domain"},
		Flow:     &conf.HttpCapturedFlow{URL: "http://a.com/pass/", RootPath: "/pass/"},
	}}
	levels := s.dirScanPassLevels()
	if len(levels) != 1 || levels[0] != "/pass/" {
		t.Fatalf("single-domain 已标记层级 = %v, want [/pass/]", levels)
	}
	s.baseURL = "http://a.com"
	s.baseDir = levels[0]
	if got := s.absolutizeRequestPath("/actuator/env"); got != "http://a.com/pass/actuator/env" {
		t.Errorf("模板路径拼接 = %q, want http://a.com/pass/actuator/env", got)
	}
	if got := s.templateBaseURL(); got != "http://a.com/pass" {
		t.Errorf("templateBaseURL = %q, want http://a.com/pass", got)
	}

	// 趟次展开必须把根路径带进 dirPrefix（runOnePass 会把它落到 baseDir）
	s.opt.VulnForm.RequestConfigs = []conf.RequestConfig{{Url: "/x"}}
	passes, err := s.buildPayloadPasses()
	if err != nil {
		t.Fatalf("buildPayloadPasses: %v", err)
	}
	if len(passes) != 1 || passes[0].dirPrefix != "/pass/" {
		t.Fatalf("single-domain 已标记趟次 = %+v, want dirPrefix=/pass/", passes)
	}

	// 未标记：行为与历史完全一致（主机根）
	plain := &Scanner{opt: ScannerOption{
		VulnForm: &conf.VulnFormYaml{TestDepth: "single-domain"},
		Flow:     &conf.HttpCapturedFlow{URL: "http://b.com/"},
	}}
	if levels := plain.dirScanPassLevels(); len(levels) != 1 || levels[0] != "" {
		t.Fatalf("single-domain 未标记层级 = %v, want [\"\"]", levels)
	}
	plain.baseURL = "http://b.com"
	plain.baseDir = ""
	if got := plain.absolutizeRequestPath("/actuator/env"); got != "http://b.com/actuator/env" {
		t.Errorf("未标记包拼接 = %q, want http://b.com/actuator/env", got)
	}
}
