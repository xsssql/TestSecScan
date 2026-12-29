package aiAgent

import (
	"context"
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// R4：解析后校验 + 嵌入写法 + network_access 工具（2026-12-19）
func TestIsDeniedIPIncludesEmbeddedForms(t *testing.T) {
	for _, s := range []string{"169.254.169.254", "100.100.100.200", "fe80::1", "fd00:ec2::254",
		"64:ff9b::a9fe:a9fe", // NAT64 嵌入 169.254.169.254
		"2002:a9fe:a9fe::1",  // 6to4 嵌入 169.254.169.254
		"::ffff:169.254.169.254",
	} {
		if !isDeniedIP(net.ParseIP(s)) {
			t.Errorf("%s 应被拒绝", s)
		}
	}
	for _, s := range []string{"10.0.0.1", "127.0.0.1", "100.64.0.1", "8.8.8.8", "64:ff9b::808:808", "fe80::/10x", "2002:0808:0808::1"} {
		if isDeniedIP(net.ParseIP(s)) {
			t.Errorf("%s 不应被拒绝", s)
		}
	}
}

func TestResolvedHostPointingAtMetadataDenied(t *testing.T) {
	prev := lookupHostIPs
	lookupHostIPs = func(_ context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "rebind.target.com":
			return []net.IPAddr{{IP: net.ParseIP("64:ff9b::a9fe:a9fe")}}, nil // 解析到元数据的 NAT64 写法
		case "ok.target.com":
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.8")}}, nil
		}
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	t.Cleanup(func() { lookupHostIPs = prev; resetResolveCache() })
	resetResolveCache()
	scope := []string{"target.com"}
	if IsURLAllowed("http://rebind.target.com/latest/meta-data/", scope) {
		t.Fatal("解析到元数据地址的域名应被拒绝")
	}
	err := CheckURLAllowed("http://rebind.target.com/x", scope)
	if err == nil || !strings.Contains(err.Error(), "平台管控") || !strings.Contains(err.Error(), "下一步") {
		t.Fatalf("拒绝文案应为三段式，实际：%v", err)
	}
	if !IsURLAllowed("http://ok.target.com/x", scope) {
		t.Fatal("解析到普通地址的域名应放行")
	}
	if !IsURLAllowed("http://nx.target.com/x", scope) {
		t.Fatal("解析失败不应拦截（让请求自然失败）")
	}
	// 开关关闭时只判字面量
	t.Setenv(envResolveCheck, "0")
	if !IsURLAllowed("http://rebind.target.com/x", scope) {
		t.Fatal("关闭解析后校验时不应按解析结果拒绝")
	}
}

func TestNetworkAccessToolStates(t *testing.T) {
	prev := conf.Call.SendTcpDataJson
	t.Cleanup(func() { conf.Call.SendTcpDataJson = prev })
	var lastCommand, lastHost string
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, command2, reqID, _ string, _ string, data any) error {
		lastCommand = command2
		if m, ok := data.(map[string]string); ok {
			lastHost = m["Host"]
		}
		// 同步应答：in_scope
		ResolveOobResponse(reqID, []byte(`{"Status":"in_scope","Host":"extra.target.com"}`))
		return nil
	}
	s := newSession(conf.AiPentestTask{SessionId: "na-1", TaskIde: "t1", TargetScope: []string{"target.com"}}, conf.AiConfig{}, nil, "")

	// 元数据：本地直接 denied，不打扰控制器
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, command2, reqID, _ string, _ string, data any) error {
		t.Errorf("元数据地址不应发到控制器：%s", command2)
		return nil
	}
	res := executeNetworkAccess(nil, map[string]any{"host": "169.254.169.254", "reason": "读凭据"}, s)
	if res.Success != true || !strings.HasPrefix(res.Output, "denied：") {
		t.Fatalf("应为 denied，实际：%+v", res)
	}

	// 范围外：控制器判 in_scope → 加入会话白名单
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, command2, reqID, _ string, _ string, data any) error {
		lastCommand = command2
		if m, ok := data.(map[string]string); ok {
			lastHost = m["Host"]
		}
		ResolveOobResponse(reqID, []byte(`{"Status":"in_scope","Host":"extra.target.com"}`))
		return nil
	}
	res = executeNetworkAccess(nil, map[string]any{"host": "Extra.Target.com", "reason": "需要跳板验证 SSRF"}, s)
	if lastCommand != conf.AiCmdNetworkAccess || lastHost != "extra.target.com" {
		t.Fatalf("应向控制器发起范围申请，实际 %s %s", lastCommand, lastHost)
	}
	if !strings.HasPrefix(res.Output, "in_scope：") {
		t.Fatalf("应为 in_scope，实际：%s", res.Output)
	}
	if !IsURLAllowed("http://extra.target.com/x", s.Task.TargetScope) {
		t.Fatal("in_scope 后该主机应进入会话白名单")
	}

	// approval_pending：不加白名单，提示不要轮询
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, command2, reqID, _ string, _ string, data any) error {
		ResolveOobResponse(reqID, []byte(`{"Status":"approval_pending","Host":"other.net"}`))
		return nil
	}
	res = executeNetworkAccess(nil, map[string]any{"host": "other.net", "reason": "x"}, s)
	if !strings.HasPrefix(res.Output, "approval_pending：") || !strings.Contains(res.Output, "不要轮询") || !strings.Contains(res.Output, "blocked") {
		t.Fatalf("应为 approval_pending 并指路，实际：%s", res.Output)
	}
	if IsURLAllowed("http://other.net/x", s.Task.TargetScope) {
		t.Fatal("未批准的主机不应进入白名单")
	}
	// 缺参
	if res := executeNetworkAccess(nil, map[string]any{"host": "a.com"}, s); res.Success {
		t.Fatal("缺 reason 应报错")
	}
}

func TestNetworkAccessRegisteredAndKept(t *testing.T) {
	if getToolByName(buildToolRegistry(), "network_access") == nil {
		t.Fatal("network_access 应注册")
	}
	if getToolByName(filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"}), "network_access") == nil {
		t.Fatal("network_access 应被白名单强制保留")
	}
}
