package aiAgent

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// R4：拨号时锁定（2026-12-19）——依赖 xsssql/tools v1.0.25 的拨号过滤器
func TestDialFilterStripsDeniedAddresses(t *testing.T) {
	id := registerDialScope([]string{"target.com"})
	t.Cleanup(func() { unregisterDialScope(id) })
	fn := dialFilterForTest()
	if fn == nil {
		t.Skip("共享库未提供拨号过滤器（需 xsssql/tools v1.0.25）")
	}
	// 解析到 元数据 + 普通地址：只放行普通地址
	ips := []net.IP{net.ParseIP("169.254.169.254"), net.ParseIP("64:ff9b::a9fe:a9fe"), net.ParseIP("10.0.0.8")}
	got, err := fn(nil, "tcp", "rebind.target.com:80", ips)
	if err != nil || len(got) != 1 || !got[0].Equal(net.ParseIP("10.0.0.8")) {
		t.Fatalf("应只放行普通地址：%v %v", got, err)
	}
	// 全是元数据地址 → 拒绝
	if _, err := fn(nil, "tcp", "rebind.target.com:80", ips[:2]); err == nil {
		t.Fatal("全部落在拒绝清单应拒绝")
	}
	// 白名单逐字列出 → 不拦（管理员确实要做元数据测试）
	id2 := registerDialScope([]string{"169.254.169.254"})
	t.Cleanup(func() { unregisterDialScope(id2) })
	if got, err := fn(nil, "tcp", "169.254.169.254:80", ips[:1]); err != nil || len(got) != 1 {
		t.Fatalf("逐字授权的主机不应被过滤：%v %v", got, err)
	}
	t.Setenv(envPinDial, "0")
	if got, _ := fn(nil, "tcp", "rebind.target.com:80", ips[:1]); len(got) != 1 {
		t.Fatal("关闭开关后不应过滤")
	}
}

func TestDialDeniedTextMentionsPlatformControl(t *testing.T) {
	if !strings.Contains(dialDeniedText("http://a.com/x"), "平台管控") || !strings.Contains(dialDeniedText("http://a.com/x"), "DNS 重绑定") {
		t.Fatal("拨号拒绝文案应说明原因与下一步")
	}
	if isDialDeniedErr(nil) || isDialDeniedErr(http.ErrServerClosed) {
		t.Fatal("普通错误不应被当成拨号拒绝")
	}
}

// 真实 HTTP：域名解析到被拒地址时，连接在拨号时被拒。用 localhost + 测试钩子（把回环当作拒绝地址）
// 模拟"白名单里的域名解析到了元数据地址"——这正是 DNS 重绑定的形态，请求前校验拦不住。
func TestDialFilterBlocksRealConnection(t *testing.T) {
	if dialFilterForTest() == nil {
		t.Skip("共享库未提供拨号过滤器（需 xsssql/tools v1.0.25）")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "close")
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()
	prev := deniedIPOverride
	deniedIPOverride = func(ip net.IP) bool { return ip.IsLoopback() }
	t.Cleanup(func() { deniedIPOverride = prev })
	url := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	s := newSession(conf.AiPentestTask{SessionId: "pd", TargetScope: []string{"localhost"}}, conf.AiConfig{}, nil, "")
	id := registerDialScope(s.Task.TargetScope)
	defer unregisterDialScope(id)
	res := executeHTTPRequest(nil, map[string]any{"url": url, "method": "GET"}, s)
	if res.Success || !strings.Contains(res.Output, "平台管控") {
		t.Fatalf("拨号时应被拒并给出平台文案：%+v", res)
	}
	if strings.Contains(res.Output, "secret") {
		t.Fatal("被拒的连接不应拿到响应体")
	}
	// 关闭开关后同一请求放行（证明是过滤器在起作用）
	t.Setenv(envPinDial, "0")
	if res := executeHTTPRequest(nil, map[string]any{"url": url, "method": "GET"}, s); !res.Success || !strings.Contains(res.Output, "secret") {
		t.Fatalf("关闭拨号锁定后应正常拿到响应：%s", res.Output)
	}
}
