package scanFun

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// HttpBrute_e2e_test.go —— 爆破引擎的**端到端**测试（2026-10-05 新增）
//
// 为什么需要它：`HttpBrute_test.go` 覆盖的是纯函数（差异、组合、渲染、charset），
// 而"引擎真的把请求发出去、真的按批推回、真的能停/能暂停、补丁真的能还原出服务端返回的报文"
// 这些只有把 ①真实 HTTP 目标 ②真实 worker 协程 ③真实攒批 串起来才能验。
// 做法：用 httptest 起本地目标，把 `conf.Call.SendTcpDataJson`（这就是节点发 TCP 的出口）换成"收集帧"的桩，
// 于是整条链路除了控制器转发之外全部是真的。

// ───────────────────────── 测试辅助 ─────────────────────────

// bruteFrameCollector 收集节点推回的分帧（并发安全）
type bruteFrameCollector struct {
	mu     sync.Mutex
	frames []*conf.HttpBrutePushData
}

func (c *bruteFrameCollector) add(d *conf.HttpBrutePushData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// 深拷贝一份关键字段（引擎可能复用/改写）
	cp := *d
	if d.Items != nil {
		cp.Items = append([]conf.HttpBruteItemData(nil), d.Items...)
	}
	c.frames = append(c.frames, &cp)
}

func (c *bruteFrameCollector) all() []*conf.HttpBrutePushData {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*conf.HttpBrutePushData(nil), c.frames...)
}

// stubBruteSend 把节点出口换成收集器，返回还原函数
func stubBruteSend(c *bruteFrameCollector) func() {
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, jc string, data any) error {
		if d, ok := data.(*conf.HttpBrutePushData); ok {
			c.add(d)
		}
		return nil
	}
	return func() { conf.Call.SendTcpDataJson = orig }
}

// startBruteDirect 直接调用分发入口（内部会起 goroutine），返回任务 ID
func startBruteDirect(spec *conf.HttpBruteData) {
	raw, _ := json.Marshal(spec)
	httpBrute(nil, conf.TcpDataType{
		Command1Str: "relayData",
		Command2Str: "httpBrute",
		Command3Str: "node-uuid",
		Command4Str: "gui-uuid",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "httpBrute", Data: raw},
	})
}

// waitFinished 等结束帧（超时即失败）
func waitFinished(t *testing.T, c *bruteFrameCollector, timeout time.Duration) *conf.HttpBrutePushData {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, f := range c.all() {
			if f.Finished {
				return f
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等结束帧超时（%v）", timeout)
	return nil
}

func seqPayloadLines(from, to int) string {
	parts := make([]string, 0, to-from+1)
	for i := from; i <= to; i++ {
		parts = append(parts, strconv.Itoa(i))
	}
	return strings.Join(parts, "\n")
}

// ───────────────────────── 端到端：跑完 + 补丁还原 ─────────────────────────

func TestHttpBruteEndToEndByTools(t *testing.T) {
	// 目标：按 ?id= 返回"大多相同、个别不同"的页面（正是差异压缩要处理的形态）
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		body := strings.Join([]string{
			"<html><head><title>item " + id + "</title></head>",
			"<body>",
			strings.Repeat("<div class=\"row\">fixed</div>\n", 30),
			"<span>value=" + id + "</span>",
			"</body></html>",
		}, "\n")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	col := &bruteFrameCollector{}
	restore := stubBruteSend(col)
	defer restore()

	spec := &conf.HttpBruteData{
		ID:              "t-e2e-run",
		RequestTemplate: "GET /item?id=§v§ HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n",
		Vars:            []conf.HttpBruteVarData{{Name: "v", Format: "lines", Payloads: seqPayloadLines(1, 60)}},
		AttackMode:      "clusterBomb",
		Threads:         6,
		TimeoutSec:      10,
		MaxPacketChars:  65536,
		MaxResults:      10000,
	}
	startBruteDirect(spec)
	fin := waitFinished(t, col, 30*time.Second)

	if fin.Total != 60 || fin.Done != 60 {
		t.Fatalf("总数/完成数不对：total=%d done=%d", fin.Total, fin.Done)
	}
	if fin.Success != 60 || fin.Failed != 0 {
		t.Fatalf("成功/失败数不对：success=%d failed=%d", fin.Success, fin.Failed)
	}
	if fin.Stopped {
		t.Fatalf("不应是被用户停止而结束")
	}

	// 收齐所有结果：按 Idx 排序，校验每条都能用「基线 + 补丁」还原出服务端的原文
	items := map[int32]conf.HttpBruteItemData{}
	base := ""
	for _, f := range col.all() {
		for _, it := range f.Items {
			items[it.Idx] = it
			if it.Full != "" && it.BaseID >= 0 {
				base = it.Full
			}
		}
	}
	if len(items) != 60 {
		t.Fatalf("结果条数不对：%d", len(items))
	}
	if base == "" {
		t.Fatalf("没收到基线整包")
	}
	baseLines := splitBruteLines(base)
	patched := 0
	for idx := int32(0); idx < 60; idx++ {
		it, ok := items[idx]
		if !ok {
			t.Fatalf("缺少第 %d 条结果", idx)
		}
		if it.Status != 200 {
			t.Fatalf("第 %d 条状态码应为 200，实际 %d（err=%s）", idx, it.Status, it.Err)
		}
		got := string(joinBruteLines(ApplyBrutePatch(baseLines, it.Patch)))
		if it.Full != "" {
			got = it.Full
		}
		wantID := strconv.Itoa(int(idx + 1))
		if !strings.Contains(got, "value="+wantID) {
			t.Fatalf("第 %d 条还原后不是服务端返回的内容（缺 value=%s）", idx, wantID)
		}
		if it.Patch != "" {
			patched++
		}
	}
	if patched == 0 {
		t.Fatalf("60 条响应各不相同（含 id），却一条补丁都没用上 —— 差异压缩没生效")
	}
	// 分帧：60 条至少要分成 2 帧（每帧最多 32 条）
	if len(col.all()) < 3 { // 起始帧 + 至少 2 个结果帧
		t.Fatalf("分帧数偏少：%d（应至少 3 帧）", len(col.all()))
	}
}

// ───────────────────────── 端到端：停止 ─────────────────────────

func TestHttpBruteEndToEndStop(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond) // 放慢，保证"停止"时还有大量未跑
		_, _ = w.Write([]byte("ok"))
	}))
	defer slow.Close()
	host := strings.TrimPrefix(slow.URL, "http://")

	col := &bruteFrameCollector{}
	restore := stubBruteSend(col)
	defer restore()

	spec := &conf.HttpBruteData{
		ID:              "t-e2e-stop",
		RequestTemplate: "GET /s?n=§v§ HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n",
		Vars:            []conf.HttpBruteVarData{{Name: "v", Format: "lines", Payloads: seqPayloadLines(1, 300)}},
		AttackMode:      "clusterBomb",
		Threads:         4,
		TimeoutSec:      10,
		MaxResults:      10000,
	}
	startBruteDirect(spec)

	// 等第一条结果帧后下发停止
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		items := 0
		for _, f := range col.all() {
			items += len(f.Items)
		}
		if items > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	raw, _ := json.Marshal(map[string]any{"ID": "t-e2e-stop"})
	httpBruteStop(nil, conf.TcpDataType{
		Command1Str: "relayData", Command2Str: "httpBrute-stop", Command3Str: "node-uuid", Command4Str: "gui-uuid",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "httpBrute-stop", Data: raw},
	})

	fin := waitFinished(t, col, 20*time.Second)
	if !fin.Stopped {
		t.Fatalf("结束帧应标记为用户停止")
	}
	if fin.Done >= 300 {
		t.Fatalf("停止无效：300 条全跑完了（done=%d）", fin.Done)
	}
	if fin.Done == 0 {
		t.Fatalf("一条都没跑就停了")
	}
}

// ───────────────────────── 端到端：暂停 / 继续 ─────────────────────────

func TestHttpBruteEndToEndPauseResume(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(30 * time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	}))
	defer slow.Close()
	host := strings.TrimPrefix(slow.URL, "http://")

	col := &bruteFrameCollector{}
	restore := stubBruteSend(col)
	defer restore()

	spec := &conf.HttpBruteData{
		ID:              "t-e2e-pause",
		RequestTemplate: "GET /p?n=§v§ HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n",
		Vars:            []conf.HttpBruteVarData{{Name: "v", Format: "lines", Payloads: seqPayloadLines(1, 80)}},
		AttackMode:      "clusterBomb",
		Threads:         3,
		TimeoutSec:      10,
		MaxResults:      10000,
	}
	startBruteDirect(spec)

	// 等第一条结果帧后暂停
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		items := 0
		for _, f := range col.all() {
			items += len(f.Items)
		}
		if items > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	pauseReq, _ := json.Marshal(map[string]any{"ID": "t-e2e-pause", "Paused": true})
	httpBrutePause(nil, conf.TcpDataType{
		Command1Str: "relayData", Command2Str: "httpBrute-pause", Command3Str: "node-uuid", Command4Str: "gui-uuid",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "httpBrute-pause", Data: pauseReq},
	})

	// 暂停回帧必须**带当前计数**：GUI 侧"暂停态"和"计数"来自同一帧，
	// 若这一帧缺计数（Done=0），而它又晚于某个数据帧到达，界面进度会被清零
	//（2026-10-05 在线联调实证）。
	var ack *conf.HttpBrutePushData
	for _, f := range col.all() {
		if f.Paused {
			ack = f
		}
	}
	if ack == nil {
		t.Fatalf("暂停后应立即回一帧 Paused=true 的状态帧")
	}
	if ack.Total != 80 || ack.Done <= 0 {
		t.Fatalf("暂停回帧必须带当前进度：total=%d done=%d", ack.Total, ack.Done)
	}

	// 暂停后：等 500ms 让在途请求落地，再取两个时间点比较"完成数"是否冻结
	time.Sleep(600 * time.Millisecond)
	doneAtPause := int32(0)
	for _, f := range col.all() {
		if f.Done > doneAtPause {
			doneAtPause = f.Done
		}
	}
	time.Sleep(500 * time.Millisecond)
	doneLater := int32(0)
	for _, f := range col.all() {
		if f.Done > doneLater {
			doneLater = f.Done
		}
	}
	if doneLater != doneAtPause {
		t.Fatalf("暂停期间仍在推进：%d → %d", doneAtPause, doneLater)
	}
	if doneAtPause >= 80 {
		t.Fatalf("暂停太晚，已跑完（done=%d）", doneAtPause)
	}

	// 继续 → 应把剩下的跑完
	resumeReq, _ := json.Marshal(map[string]any{"ID": "t-e2e-pause", "Paused": false})
	httpBrutePause(nil, conf.TcpDataType{
		Command1Str: "relayData", Command2Str: "httpBrute-pause", Command3Str: "node-uuid", Command4Str: "gui-uuid",
		JsonCommandAndData: struct {
			CommandA string          `json:"CommandA"`
			Data     json.RawMessage `json:"Data"`
		}{CommandA: "httpBrute-pause", Data: resumeReq},
	})

	fin := waitFinished(t, col, 30*time.Second)
	if fin.Done != 80 || fin.Stopped {
		t.Fatalf("继续后应把剩余跑完：done=%d stopped=%v", fin.Done, fin.Stopped)
	}
	if fin.Paused {
		t.Fatalf("结束帧不应仍是暂停态")
	}
}

// ───────────────────────── 端到端：启动参数非法 ─────────────────────────

func TestHttpBruteEndToEndReject(t *testing.T) {
	col := &bruteFrameCollector{}
	restore := stubBruteSend(col)
	defer restore()

	// 模板没有 Host → 应被拒（且通过 httpBrute-err 回执，不是崩溃）
	spec := &conf.HttpBruteData{
		ID:              "t-e2e-bad",
		RequestTemplate: "GET / HTTP/1.1\r\n\r\n",
		Vars:            []conf.HttpBruteVarData{{Name: "v", Format: "lines", Payloads: "1\n2"}},
		Threads:         2,
	}
	startBruteDirect(spec)
	time.Sleep(200 * time.Millisecond)

	// 没有结果帧（只有一条 httpBrute-err 回执，走 SendTcpDataJson 桩但 data 是 *HttpBruteData）
	got := col.all()
	if len(got) != 0 {
		t.Fatalf("非法参数不应产生结果帧，实际 %d 帧", len(got))
	}
}
