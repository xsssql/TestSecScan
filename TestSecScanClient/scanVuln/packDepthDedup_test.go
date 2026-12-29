package scanVuln

// packDepthDedup_test.go —— 「同主机多个选中 URL，域名扫描 POC 只投递一次」护栏（2026-12-26）。
//
// 用户实机报障（任务 t-3c8ad846）：MITM 抓包勾选 2 个 URL（/ping.php?host=1 与 /111111/style.css），
// 1.5 万个 POC 却发出 41875 个请求，Burp 里同一个 POC 的同一地址被请求两遍。
//
// 根因：被动抓包的包是 URL=纯路径、Domain=scheme://host；ConvertPackByDepth 遇到纯路径原样返回，
// single-domain 从未收敛到 scheme://host/，两个包各算一个 Hash，分发去重落空。

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func mitmPack(path, headers string) conf.HttpCapturedFlow {
	return conf.HttpCapturedFlow{
		Method:            "GET",
		Domain:            "http://10.10.10.192:811",
		URL:               path,
		TLS:               "http",
		RequestHeadersRaw: []byte(headers),
	}
}

// single-domain：纯路径包必须收敛成 scheme://host/，同主机不同 URL/请求头的包去重键相同。
func TestSingleDomainCollapsesMitmPathOnlyPacks(t *testing.T) {
	a := mitmPack("/ping.php?host=1", "Referer: http://10.10.10.192:811/ping.php\r\nCache-Control: max-age=0\r\n")
	b := mitmPack("/111111/style.css", "Upgrade-Insecure-Requests: 1\r\n")

	poc := conf.VulnFormYaml{TestDepth: "single-domain", PocType: "yaml"}
	for _, p := range []conf.HttpCapturedFlow{a, b} {
		tp := ConvertPackByDepthForPoc(p, poc)
		if len(tp) != 1 {
			t.Fatalf("%s: single-domain 应产出 1 个包，实际 %d", p.URL, len(tp))
		}
		if tp[0].URL != "http://10.10.10.192:811/" {
			t.Fatalf("%s: 应收敛到域名根 http://10.10.10.192:811/，实际 %q", p.URL, tp[0].URL)
		}
	}

	ta, tb := ConvertPackByDepthForPoc(a, poc)[0], ConvertPackByDepthForPoc(b, poc)[0]
	if ka, kb := dispatchDedupKey(ta, poc), dispatchDedupKey(tb, poc); ka != kb {
		t.Fatalf("同主机两个 URL 的 single-domain 去重键应相同（否则每个 POC 投递两次）：\n%s\n%s", ka, kb)
	}
}

// 请求头与参数值都不进去重键：同路径同参数名、值不同 ⇒ 同一个目标。
func TestDedupKeyIgnoresHeadersAndParamValues(t *testing.T) {
	poc := conf.VulnFormYaml{TestDepth: "pack", PocType: "yaml"}
	a := mitmPack("/api/user?id=1&name=a", "Cookie: sid=1\r\nReferer: /x\r\n")
	b := mitmPack("/api/user?name=b&id=999", "Cookie: sid=2\r\nReferer: /y\r\n")

	if ka, kb := dispatchDedupKey(a, poc), dispatchDedupKey(b, poc); ka != kb {
		t.Fatalf("参数值/请求头不同不应导致目标不同：\n%s\n%s", ka, kb)
	}
	// 参数名不同 ⇒ 不同目标（完整包参数替换要逐参数各发一次）
	c := mitmPack("/api/user?id=1&pass=x", "")
	if ka, kc := dispatchDedupKey(a, poc), dispatchDedupKey(c, poc); ka == kc {
		t.Fatal("参数名不同应为不同目标")
	}
}

// single-dir（yaml 不裂变）：裂出来层级清单相同的包（根目录下的两个文件都只有域名根）只投递一次；
// 层级清单不同仍分开。已知限制：层级**部分重叠**（[/] 与 [/, /111111/]）不去重，域名根会被后者再探一遍。
func TestYamlSingleDirDedupsByDirLevels(t *testing.T) {
	poc := conf.VulnFormYaml{TestDepth: "single-dir", PocType: "yaml"}
	a := ConvertPackByDepthForPoc(mitmPack("/ping.php?host=1", ""), poc)[0]
	b := ConvertPackByDepthForPoc(mitmPack("/index.php", ""), poc)[0]
	c := ConvertPackByDepthForPoc(mitmPack("/app/index.php", ""), poc)[0]

	ka, kb, kc := dispatchDedupKey(a, poc), dispatchDedupKey(b, poc), dispatchDedupKey(c, poc)
	if ka != kb {
		t.Fatalf("/ping.php 与 /index.php 的目录层级都只有域名根，应只投递一次：\n%s\n%s", ka, kb)
	}
	if ka == kc {
		t.Fatalf("/app/index.php 多一级 /app/，应与只有域名根的包区分：\n%s\n%s", ka, kc)
	}
}

// 2026-12-16 护栏不回退：同路径不同主机的包仍必须各自扫（含纯路径 + 端口不同）。
func TestDedupKeyKeepsDifferentHosts(t *testing.T) {
	poc := conf.VulnFormYaml{TestDepth: "single-domain", PocType: "yaml"}
	a := mitmPack("/", "")
	b := mitmPack("/", "")
	b.Domain = "http://10.10.10.192"
	if ka, kb := dispatchDedupKey(a, poc), dispatchDedupKey(b, poc); ka == kb {
		t.Fatalf("两个不同主机的包去重键不能相同（%s）——第二个主机会被丢弃", ka)
	}
}

// 工作量估算与实际投递口径一致：两个同主机纯路径包的 single-domain 目标数 = 1。
func TestDistinctTargetsSingleDomainMitmPacks(t *testing.T) {
	packs := []conf.HttpCapturedFlow{
		mitmPack("/ping.php?host=1", "Referer: http://10.10.10.192:811/ping.php\r\n"),
		mitmPack("/111111/style.css", "Upgrade-Insecure-Requests: 1\r\n"),
	}
	if got := distinctTargetsByDepth(packs, "single-domain"); got != 1 {
		t.Fatalf("single-domain 去重目标数应为 1，实际 %d", got)
	}
	if got := distinctTargetsByDepth(packs, "pack"); got != 2 {
		t.Fatalf("pack 深度两个 URL 应各算一个目标，实际 %d", got)
	}
}

// Domain 不带 scheme 的历史数据：按 TLS 标记补协议后仍能收敛。
func TestPackAbsoluteURLDomainWithoutScheme(t *testing.T) {
	https := mitmPack("/a.php", "")
	https.Domain, https.TLS = "example.com", "https"
	if got := packAbsoluteURL(https); got != "https://example.com/a.php" {
		t.Fatalf("got %q", got)
	}
	http := mitmPack("/a.php", "")
	http.Domain = "example.com"
	if got := packAbsoluteURL(http); !strings.HasPrefix(got, "http://example.com/") {
		t.Fatalf("got %q", got)
	}
	none := mitmPack("/a.php", "")
	none.Domain = ""
	if got := packAbsoluteURL(none); got != "" {
		t.Fatalf("无 Domain 应返回空串，got %q", got)
	}
}
