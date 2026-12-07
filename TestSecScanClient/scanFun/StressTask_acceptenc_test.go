package scanFun

// 压测请求头剥离 Accept-Encoding 测试（2026-11-02）：
// 压测 Transport 关闭自动解压，若模板头带 Accept-Encoding，服务端返回压缩体，
// 成功断言（关键字/正则）匹配压缩字节全部误判失败（实测错误率 100%）。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestStressStripsAcceptEncoding(t *testing.T) {
	plan := conf.StressNodePlan{
		TaskIde: "t-ae", NodeUUID: "n",
		Targets: []string{"http://127.0.0.1:9/"},
		VUs:     1,
		Conf: conf.StressConf{
			Method: "GET", SuccessStatusCodes: "200-399",
			Headers: "Host: example.com\nAccept-Encoding: gzip, deflate\nAccept: */*\nX-Test: 1",
		},
	}
	tk, err := newStressTask(plan, "gui")
	if err != nil {
		t.Fatal(err)
	}
	if got := tk.header.Get("Accept-Encoding"); got != "" {
		t.Fatalf("Accept-Encoding 应被剥离，got %q", got)
	}
	if tk.header.Get("Accept") == "" || tk.header.Get("X-Test") != "1" {
		t.Fatal("其它请求头应保留")
	}
	if tk.hostHeader != "example.com" {
		t.Fatalf("Host 应照常提取，got %q", tk.hostHeader)
	}
}
