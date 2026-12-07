package scanFun

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// 浏览器全关之后不能还每 500ms 白跑一趟（并打一行日志）——这是"关掉浏览器日志还在刷屏"的直接来源。
func TestForTrafficSkipsWorkWhenNothingPending(t *testing.T) {
	saved := conf.GConf.PassiveTraffic
	defer func() { conf.GConf.PassiveTraffic = saved }()

	conf.GConf.PassiveTraffic = map[string]conf.CapMap{}
	if got := countPendingTraffic(); got != 0 {
		t.Fatalf("空任务表应无待发包，实际 %d", got)
	}

	// 已发送过的包不算待发
	conf.GConf.PassiveTraffic = map[string]conf.CapMap{
		"t-1": {AllHttpCap: []*conf.HttpCapturedFlow{{SendSuss: true}}},
	}
	if got := countPendingTraffic(); got != 0 {
		t.Fatalf("SendSuss=true 的包不应计入待发，实际 %d", got)
	}

	// 未发送的 HTTP / WS / SSE 各计一个
	conf.GConf.PassiveTraffic = map[string]conf.CapMap{
		"t-1": {
			AllHttpCap:      []*conf.HttpCapturedFlow{{SendSuss: false}},
			AllWebsocketCap: []*conf.WebSocketTraffic{{SendSuss: false}},
			AllSSECap:       []*conf.SSETraffic{{SendSuss: false}},
		},
	}
	if got := countPendingTraffic(); got != 3 {
		t.Fatalf("待发包数 = %d，期望 3", got)
	}
}

// 限速记账只看大字段长度，不做 JSON 编码（编码本身就是要省的开销）。
func TestEstimateFlowBytesCountsPayloads(t *testing.T) {
	httpFlow := &conf.HttpCapturedFlow{
		RawRequestModified:  make([]byte, 100),
		RawResponseModified: make([]byte, 200),
		ResponseBody:        make([]byte, 50),
	}
	if got := estimateHttpFlowBytes(httpFlow); got < 350 {
		t.Fatalf("HTTP 体积估算 = %d，至少应包含三个载荷长度 350", got)
	}

	wsFlow := &conf.WebSocketTraffic{
		RawRequestOriginal:       string(make([]byte, 30)),
		WebSocketSendMessage:     make([]byte, 40),
		WebSocketResponseMessage: make([]byte, 50),
	}
	if got := estimateWsFlowBytes(wsFlow); got < 120 {
		t.Fatalf("WebSocket 体积估算 = %d，至少应为 120", got)
	}

	sseFlow := &conf.SSETraffic{
		RawRequestOriginal: string(make([]byte, 10)),
		SSEEventData:       string(make([]byte, 20)),
	}
	if got := estimateSseFlowBytes(sseFlow); got < 30 {
		t.Fatalf("SSE 体积估算 = %d，至少应为 30", got)
	}
}
