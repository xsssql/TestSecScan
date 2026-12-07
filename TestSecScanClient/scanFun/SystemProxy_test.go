package scanFun

// SystemProxy_test.go —— 扫描节点「系统代理探测」护栏（2026-10-15；2026-10-17 增补）
//
// 为什么必须有：这是"**探测不到就静默不提示**"的功能——一旦 normalizeProxyAddress 的
// 解析规则被改坏（例如把 `socks5://` 前缀吃掉、把 `127.0.0.1:8080` 当成非法），
// 功能不会报错，只会"什么都不显示"，用户根本不会发现。
// 所以这里把输入→输出的约定钉死，并配负向用例（喂人造非法输入，证明规则真的在起作用）。
//
// 2026-10-17 增补：用户要求**取消自动填入**「被动流量代理设置」（自动填入会让用户以为是 bug，
// 且系统代理本就是本 MITM 的 ip:端口时会形成**回环**），改为只提示；例外是"探测到的代理端口
// == 本任务 MITM 监听端口 ⇒ 不提示"。这个判定的正负用例都在下面（IsOwnMitmPort）。

import (
	"os"
	"testing"
)

func TestNormalizeProxyAddress(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// ---- 环境变量里最常见的形态 ----
		{"裸 host:port（HTTP_PROXY 典型）", "127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"已带 http://", "http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"已带 socks5://", "socks5://127.0.0.1:1080", "socks5://127.0.0.1:1080"},
		{"带认证信息", "http://user:pass@proxy.corp:8080", "http://user:pass@proxy.corp:8080"},
		{"带域名的 http 代理", "http://proxy.example.com:3128", "http://proxy.example.com:3128"},
		{"大写协议", "HTTP://127.0.0.1:8888", "http://127.0.0.1:8888"},
		{"前后空白", "  127.0.0.1:8080  ", "http://127.0.0.1:8080"},

		// ---- 缺端口：按协议补默认端口 ----
		{"http 缺端口 → 8080", "http://127.0.0.1", "http://127.0.0.1:8080"},
		{"socks5 缺端口 → 1080", "socks5://127.0.0.1", "socks5://127.0.0.1:1080"},
		{"裸主机缺端口 → 8080", "127.0.0.1", "http://127.0.0.1:8080"},

		// ---- 显式"关闭代理"的写法 ⇒ 视作未配置 ----
		{"no 视作未配置", "no", ""},
		{"none 视作未配置", "none", ""},
		{"off 视作未配置", "off", ""},
		{"空串视作未配置", "", ""},
		{"纯空白视作未配置", "   ", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeProxyAddress(c.in)
			if got != c.want {
				t.Fatalf("normalizeProxyAddress(%q) = %q，期望 %q", c.in, got, c.want)
			}
		})
	}
}

// DetectSystemProxy 必须优先取 HTTP_PROXY（用户报障里点名的那一个），
// 且大小写两种写法都要认。
func TestDetectSystemProxy_PrefersHTTPProxy(t *testing.T) {
	// 每个用例独立设置环境变量，测完恢复
	saved := map[string]string{}
	keys := []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"}
	for _, k := range keys {
		saved[k] = os.Getenv(k)
		_ = os.Unsetenv(k)
	}
	defer func() {
		for k, v := range saved {
			if v == "" {
				_ = os.Unsetenv(k)
			} else {
				_ = os.Setenv(k, v)
			}
		}
	}()

	// 同时设 HTTP_PROXY 与 ALL_PROXY ⇒ 必须取 HTTP_PROXY（顺序优先）
	_ = os.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	_ = os.Setenv("HTTP_PROXY", "127.0.0.1:8080")
	got := DetectSystemProxy()
	if !got.Found() {
		t.Fatal("应探测到 HTTP_PROXY，实际未探测到")
	}
	if got.EnvName != "HTTP_PROXY" {
		t.Fatalf("应优先取 HTTP_PROXY，实际 EnvName=%q", got.EnvName)
	}
	if got.Address != "http://127.0.0.1:8080" {
		t.Fatalf("Address = %q，期望 http://127.0.0.1:8080", got.Address)
	}
	if got.Source != "env" {
		t.Fatalf("Source = %q，期望 env", got.Source)
	}

	// 去掉 HTTP_PROXY ⇒ 回落到 ALL_PROXY
	_ = os.Unsetenv("HTTP_PROXY")
	got2 := DetectSystemProxy()
	if got2.EnvName != "ALL_PROXY" {
		t.Fatalf("去掉 HTTP_PROXY 后应回落 ALL_PROXY，实际 %q", got2.EnvName)
	}
	if got2.Address != "socks5://127.0.0.1:1080" {
		t.Fatalf("Address = %q", got2.Address)
	}
}

// 负向：显式 `HTTP_PROXY=no` 必须视作"没有代理"，不得把它当成地址上报。
func TestDetectSystemProxy_ExplicitNoMeansNone(t *testing.T) {
	saved := os.Getenv("HTTP_PROXY")
	defer func() {
		if saved == "" {
			_ = os.Unsetenv("HTTP_PROXY")
		} else {
			_ = os.Setenv("HTTP_PROXY", saved)
		}
	}()
	for _, k := range []string{"http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		_ = os.Unsetenv(k)
	}
	_ = os.Setenv("HTTP_PROXY", "no")

	got := DetectSystemProxy()
	if got.Found() {
		t.Fatalf("HTTP_PROXY=no 应视作未配置，实际上报 %+v", got)
	}
}

// ============================================================================
// 2026-10-17：IsOwnMitmPort —— 「探测到的系统代理 == 本任务 MITM 监听端口」判定
// ============================================================================
// 语义：命中 ⇒ 用户是**刻意**把系统代理指向本 MITM 以便抓包（抓包的前提），
//       GUI 不应提示"下游可能从系统代理出口发出"，节点也**不得**代填被动代理设置（会回环）。

func TestProxyPort(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"带协议", "http://127.0.0.1:8891", "8891"},
		{"裸 host:port", "127.0.0.1:8891", "8891"},
		{"socks5", "socks5://127.0.0.1:1080", "1080"},
		{"带认证信息", "http://user:pass@proxy.corp:8080", "8080"},
		{"无端口", "http://127.0.0.1", ""},
		{"空串", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ProxyPort(c.in); got != c.want {
				t.Fatalf("ProxyPort(%q) = %q，期望 %q", c.in, got, c.want)
			}
		})
	}
}

func TestListenSpecPort(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"纯端口", "8891", "8891"},
		{"0.0.0.0 形式", "0.0.0.0:8891", "8891"},
		{"回环形式", "127.0.0.1:8891", "8891"},
		{"前后空白", "  8891  ", "8891"},
		{"空串", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := listenSpecPort(c.in); got != c.want {
				t.Fatalf("listenSpecPort(%q) = %q，期望 %q", c.in, got, c.want)
			}
		})
	}
}

func TestIsOwnMitmPort(t *testing.T) {
	// 命中：系统代理端口 == 节点端口（裸端口 / 0.0.0.0:port 两种写法）
	self := SystemProxyInfo{Address: "http://127.0.0.1:8891"}
	if !self.IsOwnMitmPort("8891", "8899") {
		t.Fatal("系统代理 8891 == ScanNodeMitmProxyPort 8891，应判为指向本 MITM")
	}
	if !self.IsOwnMitmPort("0.0.0.0:8891") {
		t.Fatal("ScanNodeMitmProxyPort 写成 0.0.0.0:8891 时也必须命中")
	}
	// 命中控制器代理端口（共享管道模式下用户把系统代理指向控制器端口）
	shared := SystemProxyInfo{Address: "http://10.0.0.5:8899"}
	if !shared.IsOwnMitmPort("8891", "8899") {
		t.Fatal("系统代理 8899 == ControllerProxyListenPort 8899，应判为指向本 MITM 入口")
	}
	// 未命中：真实外部代理（企业代理 3128）⇒ 必须提示
	corp := SystemProxyInfo{Address: "http://proxy.corp:3128"}
	if corp.IsOwnMitmPort("8891", "8899") {
		t.Fatal("企业代理 3128 不是本 MITM 端口，不得判为命中（否则漏掉提示）")
	}
	// 负向：端口未配置（空串）不得因为"两边都空"而误命中
	if corp.IsOwnMitmPort("", "") {
		t.Fatal("任务端口未填（空串）时不得命中")
	}
	// 负向：未探测到代理时，不得因为端口巧合而命中
	empty := SystemProxyInfo{}
	if empty.IsOwnMitmPort("8891") {
		t.Fatal("未探测到系统代理时不得命中")
	}
	// 负向：无端口的目标（http://127.0.0.1 → ProxyPort 为空）不得与空串任务端口配对命中
	if (SystemProxyInfo{Address: "http://127.0.0.1"}).IsOwnMitmPort("") {
		t.Fatal("代理无端口 + 任务端口为空时不得命中")
	}
}

// OwnMitmPortSpec 必须回**命中的那个原值**（日志要能说清命中哪一个端口的配置）。
func TestOwnMitmPortSpec(t *testing.T) {
	shared := SystemProxyInfo{Address: "http://10.0.0.5:8899"}
	if got := shared.OwnMitmPortSpec("8891", "0.0.0.0:8899"); got != "0.0.0.0:8899" {
		t.Fatalf("应回命中的原值 0.0.0.0:8899，实际 %q", got)
	}
	corp := SystemProxyInfo{Address: "http://proxy.corp:3128"}
	if got := corp.OwnMitmPortSpec("8891", "8899"); got != "" {
		t.Fatalf("未命中应回空串，实际 %q", got)
	}
}
