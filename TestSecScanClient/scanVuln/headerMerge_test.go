package scanVuln

// 附加协议头合并护栏（2026-10-21）
//
// 用户口径：无论测试深度是域名扫描/目录扫描/完整包，POC 请求都必须以被动流量（MITM）
// 原始协议头为基准；模板「请求包配置 > 附加协议头」只覆盖同名的头，未声明的头
// （Cookie/Token 等认证态）必须原样保留。

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func headerValueCI(m map[string]string, name string) (string, bool) {
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}

func TestMergeAdditionalHeadersKeepsOriginalAndOverridesSameName(t *testing.T) {
	base := "Host: 10.10.10.192:811\r\nUser-Agent: Mozilla/5.0\r\nkey: 444\r\nCookie: sid=abc"
	got := mergeAdditionalHeaders(base, "key: 123\nX-Added: yes")

	want := map[string]string{
		"Host":       "10.10.10.192:811",
		"User-Agent": "Mozilla/5.0",
		"key":        "123",
		"Cookie":     "sid=abc",
		"X-Added":    "yes",
	}
	for k, v := range want {
		if gotV, ok := headerValueCI(parseRawHeaders(got), k); !ok || gotV != v {
			t.Errorf("%s 应为 %q, got=%q (text=%q)", k, v, gotV, got)
		}
	}
	if strings.Count(strings.ToLower(got), "key:") != 1 {
		t.Errorf("同名头只应保留一条: %q", got)
	}
}

func TestMergeAdditionalHeadersIsCaseInsensitive(t *testing.T) {
	got := mergeAdditionalHeaders("User-Agent: flow\nAccept: */*", "USER-AGENT: poc")
	m := parseRawHeaders(got)
	if v, _ := headerValueCI(m, "User-Agent"); v != "poc" {
		t.Fatalf("大小写不同的同名头应覆盖，got=%q text=%q", v, got)
	}
	if v, _ := headerValueCI(m, "Accept"); v != "*/*" {
		t.Fatalf("未声明的头应保留，got=%q", v)
	}
}

func TestMergeAdditionalHeadersDuplicateOriginal(t *testing.T) {
	got := mergeAdditionalHeaders("X-A: 1\r\nX-A: 2\r\nX-B: keep", "X-A: 3")
	if strings.Count(got, "X-A:") != 1 || !strings.Contains(got, "X-A: 3") {
		t.Fatalf("重复的原始头应被附加头单条替换，got=%q", got)
	}
	if !strings.Contains(got, "X-B: keep") {
		t.Fatalf("其它头应保留，got=%q", got)
	}
}

func TestMergePocAdditionalHeadersGoWasmPath(t *testing.T) {
	flow := conf.HttpCapturedFlow{
		RequestHeadersRaw: []byte("Host: h\r\nCookie: sid=123\r\nkey: 444"),
	}
	form := conf.VulnFormYaml{RequestConfigs: []conf.RequestConfig{
		{Headers: "key: 111\nX-Step: one"},
		{Headers: "key: 222"},
	}}
	MergePocAdditionalHeaders(&flow, &form)
	m := parseRawHeaders(string(flow.RequestHeadersRaw))
	if v, _ := headerValueCI(m, "key"); v != "222" {
		t.Fatalf("后一步的同名附加头应覆盖前一步，got=%q", v)
	}
	if v, _ := headerValueCI(m, "Cookie"); v != "sid=123" {
		t.Fatalf("未声明的 Cookie 必须保留，got=%q", v)
	}
	if v, _ := headerValueCI(m, "X-Step"); v != "one" {
		t.Fatalf("新增附加头应存在，got=%q", v)
	}
}

// TestOriginalHeadersSurviveAllTestDepths 所有测试深度都只能改 URL，不能丢协议头；
// POC 附加头只覆盖同名项。
func TestOriginalHeadersSurviveAllTestDepths(t *testing.T) {
	base := conf.HttpCapturedFlow{
		URL:               "/123/aaa/111.php",
		Domain:            "http://10.10.10.192:811",
		Method:            "GET",
		RequestHeadersRaw: []byte("Host: 10.10.10.192:811\r\nUser-Agent: Mozilla/5.0\r\nkey: 444\r\nCookie: sid=abc"),
	}
	for _, depth := range []string{"single-domain", "single-dir", "pack"} {
		packs := ConvertPackByDepth(base, depth)
		if len(packs) == 0 {
			t.Fatalf("%s: 转换后不应为空", depth)
		}
		for _, pack := range packs {
			s := &Scanner{opt: ScannerOption{Flow: &pack}}
			merged := s.mergeHeaders("key: 123")
			if v, _ := headerValueCI(merged, "key"); v != "123" {
				t.Errorf("%s %s: 附加头 key 应覆盖为 123, got=%q", depth, pack.URL, v)
			}
			if v, _ := headerValueCI(merged, "User-Agent"); v != "Mozilla/5.0" {
				t.Errorf("%s %s: 原始 User-Agent 应保留, got=%q", depth, pack.URL, v)
			}
			if v, _ := headerValueCI(merged, "Cookie"); v != "sid=abc" {
				t.Errorf("%s %s: 原始 Cookie 应保留, got=%q", depth, pack.URL, v)
			}
			if v, _ := headerValueCI(merged, "Host"); v != "10.10.10.192:811" {
				t.Errorf("%s %s: 原始 Host 应保留, got=%q", depth, pack.URL, v)
			}
		}
	}
}
