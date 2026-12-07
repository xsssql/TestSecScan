package scanFun

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/scanfilter"
)

// withPassiveTraffic 临时替换全局被动流量表，测试结束后还原。
func withPassiveTraffic(t *testing.T, m map[string]conf.CapMap) {
	t.Helper()
	saved := conf.GConf.PassiveTraffic
	conf.GConf.PassiveTraffic = m
	t.Cleanup(func() { conf.GConf.PassiveTraffic = saved })
}

// withScanFilterCfg 临时替换节点本地规则集，测试结束后还原。
func withScanFilterCfg(t *testing.T, cfg scanfilter.Config) {
	t.Helper()
	saved := conf.GetScanFilter()
	conf.SetScanFilter(cfg)
	t.Cleanup(func() { conf.SetScanFilter(saved) })
}

// newTask 造一个带三类选中标识的任务。
func newTask() *conf.NewWebScanTaskConfig {
	return &conf.NewWebScanTaskConfig{
		TaskIde:                   "t-1",
		HttpSelectedScanUrlRowIde: []string{"h1", "h2", "h3"},
		WsSelectedScanUrlRowIde:   []string{"w1"},
		SSESelectedScanUrlRowIde:  []string{"s1"},
	}
}

// TestDropTaskFlowsRemovesSelectionAndMemory 剔除必须同时作用于「选中列表」与「内存流量表」。
//
// 只删选中列表会让数据包继续占内存，并被后续补包逻辑当成"已存在"。
func TestDropTaskFlowsRemovesSelectionAndMemory(t *testing.T) {
	withPassiveTraffic(t, map[string]conf.CapMap{
		"t-1": {
			AllHttpCap:      []*conf.HttpCapturedFlow{{IdeTraffic: "h1"}, {IdeTraffic: "h2"}},
			AllWebsocketCap: []*conf.WebSocketTraffic{{IdeTraffic: "w1"}},
			AllSSECap:       []*conf.SSETraffic{{IdeTraffic: "s1"}},
		},
	})
	task := newTask()
	dropTaskFlows(task, map[string]bool{"h1": true, "w1": true})

	if got := task.HttpSelectedScanUrlRowIde; len(got) != 2 || got[0] != "h2" || got[1] != "h3" {
		t.Fatalf("HTTP 选中列表应剩 h2,h3，实际 %v", got)
	}
	if len(task.WsSelectedScanUrlRowIde) != 0 {
		t.Fatalf("WS 选中列表应被清空，实际 %v", task.WsSelectedScanUrlRowIde)
	}
	if len(task.SSESelectedScanUrlRowIde) != 1 {
		t.Fatalf("SSE 选中列表不应变化，实际 %v", task.SSESelectedScanUrlRowIde)
	}
	capMap := conf.GConf.PassiveTraffic["t-1"]
	if len(capMap.AllHttpCap) != 1 || capMap.AllHttpCap[0].IdeTraffic != "h2" {
		t.Fatalf("HTTP 内存流量应只剩 h2，实际 %+v", capMap.AllHttpCap)
	}
	if len(capMap.AllWebsocketCap) != 0 || len(capMap.AllSSECap) != 1 {
		t.Fatalf("WS/SSE 内存流量剔除结果异常: ws=%d sse=%d", len(capMap.AllWebsocketCap), len(capMap.AllSSECap))
	}
}

// TestFilterTaskFlowsByScanFilter 任务级过滤端到端：写操作包与"写按钮链接"目标都被剔出扫描目标。
//
// 覆盖用户点名的三类：① 写操作 URL；② 上传包（POC 自身是写操作的场景）；
// ③ 响应 HTML 里的"清除"按钮链接（href 本身没有关键词）及其相似链接。
func TestFilterTaskFlowsByScanFilter(t *testing.T) {
	withScanFilterCfg(t, scanfilter.Default())
	withPassiveTraffic(t, map[string]conf.CapMap{
		"t-1": {
			AllHttpCap: []*conf.HttpCapturedFlow{
				{IdeTraffic: "h-del", URL: "http://a.com/api/deleteUser", Method: "POST"},
				{
					IdeTraffic: "h-up", URL: "http://a.com/api/avatar", Method: "POST",
					RawRequestModified: []byte("Content-Type: multipart/form-data; boundary=--x\r\n"),
					RequestBody:        []byte("--x\r\nContent-Disposition: form-data; name=\"f\"; filename=\"a.txt\"\r\n"),
				},
				{
					IdeTraffic: "h-page", URL: "http://a.com/admin/index", Method: "GET",
					ResponseBody: []byte(`<a href="/sys/doTask?id=9">清除缓存</a><a href="/admin/userList">用户列表</a>`),
				},
				{IdeTraffic: "h-link", URL: "http://a.com/sys/doTask?id=9", Method: "GET"},
				{IdeTraffic: "h-similar", URL: "http://a.com/sys/doTask/now", Method: "GET"},
				{IdeTraffic: "h-keep", URL: "http://a.com/admin/userList", Method: "GET"},
			},
		},
	})
	task := newTask()
	task.HttpSelectedScanUrlRowIde = []string{"h-del", "h-up", "h-page", "h-link", "h-similar", "h-keep"}

	filterTaskFlowsByScanFilter(task)

	kept := map[string]bool{}
	for _, ide := range task.HttpSelectedScanUrlRowIde {
		kept[ide] = true
	}
	for _, ide := range []string{"h-del", "h-up", "h-link", "h-similar"} {
		if kept[ide] {
			t.Errorf("%s 命中规则，应从扫描目标里剔除", ide)
		}
	}
	for _, ide := range []string{"h-page", "h-keep"} {
		if !kept[ide] {
			t.Errorf("%s 是只读目标，不应被剔除", ide)
		}
	}
	if n := len(conf.GConf.PassiveTraffic["t-1"].AllHttpCap); n != 2 {
		t.Fatalf("内存流量应只剩 2 个只读包，实际 %d", n)
	}
}

// TestFilterTaskFlowsByScanFilterNoRulesNoop 无规则（总开关关闭）时任务级过滤必须是空操作。
func TestFilterTaskFlowsByScanFilterNoRulesNoop(t *testing.T) {
	withScanFilterCfg(t, scanfilter.Empty())
	withPassiveTraffic(t, map[string]conf.CapMap{
		"t-1": {AllHttpCap: []*conf.HttpCapturedFlow{{IdeTraffic: "h1", URL: "http://a.com/api/deleteUser"}}},
	})
	task := newTask()
	task.HttpSelectedScanUrlRowIde = []string{"h1"}
	filterTaskFlowsByScanFilter(task)
	if len(task.HttpSelectedScanUrlRowIde) != 1 {
		t.Fatalf("无规则时不得剔除，实际 %v", task.HttpSelectedScanUrlRowIde)
	}
}
