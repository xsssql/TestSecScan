package scanVuln

// dnslogRootDomain_test.go —— 节点侧反连根域名回退链护栏（2026-10-08，见 CLAUDE.md 3.545）
//
// 背景：离线（ConnectSuccess=false）DNSLog 检测靠 `v<标记>.<根域>` oracle 反查判定，
// 只需要根域名。但根域名此前只从 DnsLogUrl/PlatformUrl 推，而这两个字段**只有控制器
// 曾连上平台之后才有值** ⇒ 纯内网部署时根域为空，`scan.dnsLog-02 反连域名为空，跳过`
// —— 整段检测（延时 + oracle + 模板 OOB）全废。
//
// 现在回退链为：DnsLogUrl → PlatformUrl → 控制器下发的内置根域（cfg.DnslogRoot）。
// 本文件钉住这条链的优先级与归一化语义。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestDnslogRootDomainOfFallbackChain(t *testing.T) {
	// ① 平台可达：DnsLogUrl 是自动申请的 `<前缀>*.dns.secscan.cn` → 取根域
	if got := dnslogRootDomainOf(conf.DnsLogPluginConfig{
		DnsLogUrl: "asedfg*.dns.secscan.cn", DnslogRoot: "builtin.example.com",
	}); got != "dns.secscan.cn" {
		t.Fatalf("DnsLogUrl 应优先，实际 %q", got)
	}
	// ② DnsLogUrl 空 → PlatformUrl（用户自定义平台，带 *）
	if got := dnslogRootDomainOf(conf.DnsLogPluginConfig{
		PlatformUrl: "http://t*.dns.secscan.cn:81/aaa*", DnslogRoot: "builtin.example.com",
	}); got != "dns.secscan.cn" {
		t.Fatalf("PlatformUrl 应作为第二优先，实际 %q", got)
	}
	// ③ 两者皆空（纯内网 / 首启即离线）→ 控制器下发的内置根域
	if got := dnslogRootDomainOf(conf.DnsLogPluginConfig{DnslogRoot: "dns.secscan.cn"}); got != "dns.secscan.cn" {
		t.Fatalf("无平台字段时必须回退内置根域，实际 %q", got)
	}
	// ④ 全空 → 空串（调用方按"未配置"处理，不得凭空造根域）
	if got := dnslogRootDomainOf(conf.DnsLogPluginConfig{}); got != "" {
		t.Fatalf("全空应返回空串，实际 %q", got)
	}
}

func TestNormalizeDnslogRootDomain(t *testing.T) {
	cases := []struct{ in, want string }{
		{"dns.secscan.cn", "dns.secscan.cn"},
		{" DNS.SecScan.CN ", "dns.secscan.cn"},
		{"asedfg*.dns.secscan.cn", "dns.secscan.cn"},
		{"http://t*.dns.secscan.cn:81/aaa", "dns.secscan.cn"},
		{"*", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := normalizeDnslogRootDomain(c.in); got != c.want {
			t.Errorf("normalizeDnslogRootDomain(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestOobStarTemplateFallback：模板级 OOB 在"平台可达但自动申请尚未完成"以及"纯内网"两种
// 情况下都必须能拿到带 * 的模板，否则 $oobDomain 渲染成空串、OOB 判定恒否。
func TestOobStarTemplateFallback(t *testing.T) {
	// 正常：内置平台用 DnsLogUrl
	if got := oobStarTemplateOf(conf.DnsLogPluginConfig{
		Platform: "DNSLog", DnsLogUrl: "asedfg*.dns.secscan.cn", DnslogRoot: "dns.secscan.cn",
	}); got != "asedfg*.dns.secscan.cn" {
		t.Fatalf("应直接使用 DnsLogUrl，实际 %q", got)
	}
	// 纯内网：无 DnsLogUrl / PlatformUrl → 用内置根域拼 *.<root>
	if got := oobStarTemplateOf(conf.DnsLogPluginConfig{
		Platform: "DNSLog", DnslogRoot: "dns.secscan.cn",
	}); got != "*.dns.secscan.cn" {
		t.Fatalf("应回退为 *.dns.secscan.cn，实际 %q", got)
	}
	// 全空 → 空串（调用方跳过 OOB，不要发无意义的域名）
	if got := oobStarTemplateOf(conf.DnsLogPluginConfig{Platform: "DNSLog"}); got != "" {
		t.Fatalf("全空应返回空串，实际 %q", got)
	}
	// 非内置平台：PlatformUrl 无 * 时同样回退内置根域（远端平台不支持 oracle，但域名形态仍可用于延时兜底）
	if got := oobStarTemplateOf(conf.DnsLogPluginConfig{
		Platform: "Other", PlatformUrl: "https://oob.example.com/", DnslogRoot: "dns.secscan.cn",
	}); got != "*.dns.secscan.cn" {
		t.Fatalf("非内置平台无 * 时应回退内置根域，实际 %q", got)
	}
}
