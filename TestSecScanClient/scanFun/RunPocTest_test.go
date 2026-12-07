package scanFun

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestBuildRawRequestFromConfig 验证从 RequestConfig 构造原始请求报文
func TestBuildRawRequestFromConfig(t *testing.T) {
	rc := conf.RequestConfig{
		Method:   "POST",
		Url:      "/login",
		Headers:  "Host: example.com\nContent-Type: application/json",
		PostData: `{"user":"admin"}`,
	}
	raw := buildRawRequestFromConfig(rc)
	if !strings.HasPrefix(raw, "POST /login HTTP/1.1") {
		t.Errorf("请求行错误: %q", raw)
	}
	if !strings.Contains(raw, "Host: example.com") || !strings.Contains(raw, "Content-Type: application/json") {
		t.Errorf("缺少协议头: %q", raw)
	}
	if !strings.Contains(raw, `{"user":"admin"}`) {
		t.Errorf("缺少 Body: %q", raw)
	}
}

// TestBuildTestFlowFromRequest 验证流量构造优先级：RequestData > RequestConfigs[RequestIndex] > TargetURL
func TestBuildTestFlowFromRequest(t *testing.T) {
	form := &conf.VulnFormYaml{
		RequestConfigs: []conf.RequestConfig{
			{Method: "GET", Url: "/step1", Headers: "Host: a.com"},
			{Method: "POST", Url: "/step2", Headers: "Host: a.com", PostData: "x=1"},
		},
	}

	// 1. RequestData 优先
	f1 := buildTestFlowFromRequest(&conf.PocTestRequest{RequestData: "GET /custom HTTP/1.1\r\nHost: b.com"})
	if f1 == nil || !strings.Contains(f1.URL, "b.com/custom") {
		t.Errorf("RequestData 应优先: %+v", f1)
	}

	// 2. RequestData 为空 → 用 RequestConfigs[RequestIndex]
	f2 := buildTestFlowFromRequest(&conf.PocTestRequest{VulnForm: form, RequestIndex: 1})
	if f2 == nil {
		t.Fatal("RequestConfigs[1] 应构造出流量")
	}
	if f2.Method != "POST" || !strings.Contains(f2.URL, "a.com/step2") {
		t.Errorf("RequestIndex=1 应使用第2个请求包: method=%s url=%s", f2.Method, f2.URL)
	}
	if string(f2.RequestBody) != "x=1" {
		t.Errorf("RequestBody 应为 x=1: %q", f2.RequestBody)
	}

	// 3. 越界索引 → 退化为 nil（无 RequestData/TargetURL）
	if f3 := buildTestFlowFromRequest(&conf.PocTestRequest{VulnForm: form, RequestIndex: 99}); f3 != nil {
		t.Errorf("越界索引应返回 nil: %+v", f3)
	}

	// 4. TargetURL 兜底
	f4 := buildTestFlowFromRequest(&conf.PocTestRequest{TargetURL: "https://c.com/"})
	if f4 == nil || f4.URL != "https://c.com/" {
		t.Errorf("TargetURL 兜底失败: %+v", f4)
	}
}
