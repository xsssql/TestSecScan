package scanFun

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// HttpBrute_largepayload_test.go —— 百万条载荷的「接得住、算得对」（2026-10-05 新增）
//
// 背景：GUI 把载荷按换行连接成一个字符串下发（省掉 JSON 转义开销），100 万条约 7MB。
// 这条路径要确认三件事：
//  ① 传输/协议层不会"悄悄拒大包"（已核对：单帧上限 300MB，且 httpBrute 走的 handleCommand2
//     没有 IsJSONBytesAntiDoS 那种大小熔断 —— 但"读过代码"不算验证，这里跑真实解码）；
//  ② 真实 JSON 解码 + newBruteTask（拆行 / 模板校验 / 计划计算）在可接受时间内完成；
//  ③ 组合数与上限口径一致（超过结果上限要拒，避免白跑）。
//
// 刻意不发真实 HTTP：100 万次请求要几十秒，那是 e2e 用例（60 条）负责的事。

func TestHttpBruteLargePayloadDecode(t *testing.T) {
	const n = 1000000
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		if i > 1 {
			sb.WriteByte('\n')
		}
		sb.WriteString(strconv.Itoa(i))
	}
	payloads := sb.String()
	if len(payloads) < 6*1024*1024 {
		t.Fatalf("样例载荷应约 7MB，实际 %d 字节", len(payloads))
	}

	spec := &conf.HttpBruteData{
		ID:              "t-large",
		RequestTemplate: "GET /item?id=§v§ HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n",
		Vars:            []conf.HttpBruteVarData{{Name: "v", Format: "lines", Payloads: payloads}},
		AttackMode:      "clusterBomb",
		Threads:         32,
		TimeoutSec:      10,
		MaxResults:      1000000, // 与界面的"结果保留上限"同口径
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal 大载荷失败: %v", err)
	}
	if len(raw) < 6*1024*1024 {
		t.Fatalf("整帧应约 7MB，实际 %d 字节", len(raw))
	}

	started := time.Now()
	// 真实解码路径：json.Unmarshal → newBruteTask（拆行 / 模板校验 / 计划计算）
	var decoded conf.HttpBruteData
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("解码大载荷失败: %v", err)
	}
	task, err := newBruteTask(&decoded, "node", "gui")
	if err != nil {
		t.Fatalf("百万条载荷建任务失败: %v", err)
	}
	elapsed := time.Since(started)

	if task.total != n {
		t.Fatalf("组合总数应为 %d，实际 %d", n, task.total)
	}
	if len(task.payloads[0]) != n {
		t.Fatalf("载荷条数应为 %d，实际 %d", n, len(task.payloads[0]))
	}
	if task.payloads[0][0] != "1" || task.payloads[0][n-1] != strconv.Itoa(n) {
		t.Fatalf("首尾载荷不对：%q ... %q", task.payloads[0][0], task.payloads[0][n-1])
	}
	if elapsed > 10*time.Second {
		t.Fatalf("百万条载荷的解码+建任务耗时过长：%v", elapsed)
	}
	t.Logf("百万条载荷：整帧 %.1fMB，解码+建任务 %.2fs", float64(len(raw))/1048576, elapsed.Seconds())

	// 组合数超过结果上限（=界面可存行数）应被拒，避免白跑
	over := *spec
	over.MaxResults = 500000
	rawOver, _ := json.Marshal(&over)
	var dOver conf.HttpBruteData
	_ = json.Unmarshal(rawOver, &dOver)
	if _, err := newBruteTask(&dOver, "node", "gui"); err == nil {
		t.Fatalf("组合数超过结果上限应被拒")
	}
}
