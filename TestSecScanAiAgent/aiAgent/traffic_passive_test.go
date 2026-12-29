package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// R3：被动流量零请求分析（2026-12-19）
func sampleExchanges() []passiveExchange {
	return []passiveExchange{
		{Ref: "#0", Method: "GET", URL: "http://a.com/api/users/1024/orders?token=abc&debug=1", Headers: "Cookie: sid=AAAA\r\nHost: a.com", Body: "", Response: "HTTP/1.1 200 OK\r\n\r\n{\"ok\":1}"},
		{Ref: "#1", Method: "GET", URL: "http://a.com/api/users/2048/orders?token=abc", Headers: "Cookie: sid=BBBB\r\nHost: a.com", Body: "", Response: "HTTP/1.1 500 Internal Server Error\r\n\r\njava.lang.NullPointerException at stack trace"},
		{Ref: "#2", Method: "POST", URL: "http://a.com/api/login", Headers: "Host: a.com", Body: `{"user":"a","pass":"x"}`, Response: "HTTP/1.1 200 OK\r\n\r\nok"},
		{Ref: "#3", Method: "POST", URL: "http://a.com/api/login", Headers: "Host: a.com", Body: `{"user":"b","pass":"x"}`, Response: "HTTP/1.1 200 OK\r\n\r\nok"},
		{Ref: "#4", Method: "POST", URL: "http://a.com/upload/avatar", Headers: "Host: a.com", Response: "HTTP/1.1 302 Found\r\nLocation: /admin/index"},
		{Ref: "#5", Method: "GET", URL: "http://b.com/fetch?url=http://x", Headers: "", Response: ""},
	}
}

func TestBuildSurfaceTemplateAndParams(t *testing.T) {
	rows := buildSurface(sampleExchanges())
	var orders *surfaceRow
	for i := range rows {
		if rows[i].Path == "/api/users/{id}/orders" {
			orders = &rows[i]
		}
	}
	if orders == nil || orders.Host != "a.com" || orders.Method != "GET" || orders.Count != 2 {
		t.Fatalf("数字段应归一成 {id} 并合并：%+v", rows)
	}
	if strings.Join(orders.Params, ",") != "debug,token" {
		t.Fatalf("参数只给名字且排序：%v", orders.Params)
	}
	if orders.Status["200"] != 1 || orders.Status["500"] != 1 || len(orders.Samples) != 2 {
		t.Fatalf("状态码与样本错误：%+v", orders)
	}
	if orders.Path == "" || strings.Contains(strings.Join(orders.Samples, ","), "abc") {
		t.Fatal("不得输出参数值")
	}
	login := 0
	for _, r := range rows {
		if r.Path == "/api/login" {
			login = r.Count
		}
	}
	if login != 2 {
		t.Fatalf("相对路径应能解析并与绝对路径合并：%d", login)
	}
}

func TestIdentityDiffNoValues(t *testing.T) {
	exs := sampleExchanges()
	out := identityDiffText(exs[0], exs[1])
	if !strings.Contains(out, "cookie：不同") {
		t.Fatalf("不同 Cookie 应判不同：%s", out)
	}
	if strings.Contains(out, "AAAA") || strings.Contains(out, "BBBB") {
		t.Fatal("不得输出凭据值")
	}
	out = identityDiffText(exs[2], exs[3])
	if !strings.Contains(out, "凭据：两条流量都未观测到") || !strings.Contains(out, "取值不同的字段：user") {
		t.Fatalf("JSON 顶层字段差异应只给字段名：%s", out)
	}
	if strings.Contains(out, `"a"`) {
		t.Fatal("不得输出字段值")
	}
	out = identityDiffText(exs[0], exs[4])
	if !strings.Contains(out, "cookie：仅 #0 有") {
		t.Fatalf("仅一侧有凭据应如实说明：%s", out)
	}
}

func TestBuildSignals(t *testing.T) {
	items := buildSignals(sampleExchanges())
	kinds := map[string]int{}
	for _, it := range items {
		kinds[it.Kind]++
	}
	for _, k := range []string{"令牌参数", "调试参数", "回调参数(SSRF线索)", "报错特征", "上传点", "管理路径"} {
		if kinds[k] == 0 {
			t.Errorf("应识别线索 %s：%+v", k, items)
		}
	}
	for _, it := range items {
		if strings.Contains(it.Detail, "abc") || strings.Contains(it.Detail, "http://x") {
			t.Fatalf("线索里不得带参数值：%+v", it)
		}
	}
	if buildSignals(nil) != nil && len(buildSignals(nil)) != 0 {
		t.Fatal("无流量应无线索")
	}
}

func TestPassiveToolsReadSessionSources(t *testing.T) {
	s := newSession(conf.AiPentestTask{SessionId: "p1"}, conf.AiConfig{}, nil, "")
	s.Task.VulnDetail.Requests = []conf.RequestData{{RequestData: "GET /api/items/7?token=t1 HTTP/1.1\r\nHost: a.com\r\n\r\n", ResponseData: "HTTP/1.1 200 OK\r\n\r\nok"}}
	s.getObservations().record("http_request", `{"url":"http://a.com/admin.php","method":"GET"}`, "HTTP/1.1 200 OK\nok", "http://a.com/admin.php", true, 1)
	exs := s.passiveExchanges()
	if len(exs) != 2 || exs[0].Ref != "#0" || exs[1].Ref != "seq=1" || exs[1].Method != "GET" {
		t.Fatalf("应同时收集任务报文与观察日志：%+v", exs)
	}
	res := surfaceTool().Execute(nil, map[string]any{}, s)
	if !res.Success || !strings.Contains(res.Output, "/api/items/{id}") || !strings.Contains(res.Output, "未发任何请求") {
		t.Fatalf("surface 工具输出错误：%s", res.Output)
	}
	res = signalsTool().Execute(nil, map[string]any{}, s)
	if !res.Success || !strings.Contains(res.Output, "令牌参数") || !strings.Contains(res.Output, "管理路径") {
		t.Fatalf("signals 工具输出错误：%s", res.Output)
	}
	res = identityDiffTool().Execute(nil, map[string]any{"ref_a": "#0", "ref_b": "seq=1"}, s)
	if !res.Success || !strings.Contains(res.Output, "都未观测到") {
		t.Fatalf("identity_diff 工具输出错误：%s", res.Output)
	}
	res = identityDiffTool().Execute(nil, map[string]any{"ref_a": "#9", "ref_b": "seq=1"}, s)
	if !res.Success || !strings.Contains(res.Output, "找不到引用的流量") {
		t.Fatalf("引用不存在应友好提示：%s", res.Output)
	}
	empty := newSession(conf.AiPentestTask{SessionId: "p2"}, conf.AiConfig{}, nil, "")
	if res := surfaceTool().Execute(nil, map[string]any{}, empty); !res.Success || !strings.Contains(res.Output, "还没有已录流量") {
		t.Fatalf("无流量应提示：%s", res.Output)
	}
}

func TestPassiveToolsRegisteredAndKept(t *testing.T) {
	kept := filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"})
	for _, n := range []string{"traffic_surface", "traffic_identity_diff", "traffic_signals"} {
		if getToolByName(buildToolRegistry(), n) == nil || getToolByName(kept, n) == nil {
			t.Errorf("%s 应注册并被白名单强制保留", n)
		}
	}
}
