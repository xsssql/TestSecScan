package aiAgent

// ============================================================================
// ca_poc_packets_test.go —— 逐轮 POC 报文累积（2026-09-16 新增）
// ============================================================================
// 用户反馈："请求报文和响应报文里面现在好像只能看到 1 个数据包，如果存在多个数据包
// 应该添加上 <> 上一个、下一个数据包切换的功能"。
//
// 根因：PocRequest/PocResponse 是**单值字段**，多轮尝试时每轮互相覆盖，最终只剩最后一轮。
// 本轮新增 PocPackets 数组逐轮累积。本文件固化"每轮都进数组、且所有分支都进"。
// ============================================================================

import (
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestAppendPocPacketAccumulates 每轮累积一条（不再互相覆盖）
func TestAppendPocPacketAccumulates(t *testing.T) {
	v := &conf.CaVerifyVerdict{}
	appendPocPacket(v, conf.CaPocPacket{Round: 1, Method: "GET", URL: "http://a/1", Request: "R1", Response: "S1", StatusCode: 404})
	appendPocPacket(v, conf.CaPocPacket{Round: 2, Method: "POST", URL: "http://a/2", Request: "R2", Response: "S2", StatusCode: 200})
	if len(v.PocPackets) != 2 {
		t.Fatalf("两轮尝试应有 2 条报文，实际 %d", len(v.PocPackets))
	}
	if v.PocPackets[0].Round != 1 || v.PocPackets[1].Round != 2 {
		t.Errorf("轮次应保序，实际 %d,%d", v.PocPackets[0].Round, v.PocPackets[1].Round)
	}
	if v.PocPackets[0].Request != "R1" {
		t.Errorf("第 1 轮的请求不应被第 2 轮覆盖，实际 %q", v.PocPackets[0].Request)
	}
}

// TestAppendPocPacketKeepsFailureRound 发送失败的轮次也要记一条（否则用户看不到"这轮试了什么"）
func TestAppendPocPacketKeepsFailureRound(t *testing.T) {
	v := &conf.CaVerifyVerdict{}
	appendPocPacket(v, conf.CaPocPacket{Round: 1, Method: "GET", URL: "http://a/x", Request: "R1", Error: "POC 请求发送失败: 连接超时"})
	if len(v.PocPackets) != 1 {
		t.Fatalf("失败的轮次也应记录，实际 %d 条", len(v.PocPackets))
	}
	if v.PocPackets[0].Error == "" {
		t.Error("失败轮次应带 Error 说明")
	}
	if v.PocPackets[0].Response != "" {
		t.Error("失败轮次没有响应内容")
	}
}

// TestAppendPocPacketCapKeepsLatest 超上限时丢最早的（最近几轮最可能是用户想看的）
func TestAppendPocPacketCapKeepsLatest(t *testing.T) {
	v := &conf.CaVerifyVerdict{}
	for i := 1; i <= caPocMaxPackets+3; i++ {
		appendPocPacket(v, conf.CaPocPacket{Round: i, Request: "R" + itoa(i)})
	}
	if len(v.PocPackets) != caPocMaxPackets {
		t.Fatalf("应封顶到 %d 条，实际 %d", caPocMaxPackets, len(v.PocPackets))
	}
	last := caPocMaxPackets + 3
	if v.PocPackets[len(v.PocPackets)-1].Round != last {
		t.Errorf("最后一条应是最新的第 %d 轮，实际 %d", last, v.PocPackets[len(v.PocPackets)-1].Round)
	}
	if v.PocPackets[0].Round != 4 {
		t.Errorf("应丢弃最早的 3 轮（保留第 4 轮起），实际首条是第 %d 轮", v.PocPackets[0].Round)
	}
}

// TestAppendPocPacketNilSafe nil 安全（其他分支可能传 nil）
func TestAppendPocPacketNilSafe(t *testing.T) {
	appendPocPacket(nil, conf.CaPocPacket{Round: 1}) // 不应 panic
}

// TestApplyPocToAuditFindingCarriesPackets 回写发现时必须带上逐轮报文。
//
// 这条覆盖"两条链路都要生效"：手动「AI 验证」与自动构建 POC 都经 applyPocToAuditFinding，
// 因此把 applyPocPacketsToFinding 放在该函数里而不是各调用点（写一处才不会漏一条链路）。
func TestApplyPocToAuditFindingCarriesPackets(t *testing.T) {
	f := &conf.AiAuditFinding{}
	v := &conf.CaVerifyVerdict{
		PocAttempted: true, PocVerified: false,
		PocMethod: "GET", PocURL: "http://a/x", PocError: "未验证成功",
		PocPackets: []conf.CaPocPacket{
			{Round: 1, Request: "R1", Response: "S1", StatusCode: 404},
			{Round: 2, Request: "R2", Response: "S2", StatusCode: 200},
		},
	}
	applyPocToAuditFinding(f, v)
	if len(f.PocPackets) != 2 {
		t.Fatalf("发现应携带 2 条逐轮报文，实际 %d", len(f.PocPackets))
	}
	if f.PocRequest != v.PocRequest || f.PocResponse != v.PocResponse {
		t.Error("单值字段仍应保留为最后一轮（兼容既有展示与落库）")
	}
}

// TestApplyPocToAuditFindingNoPacketsKeeps empty 无报文时不动该字段（避免把历史值清掉）
func TestApplyPocToAuditFindingNoPacketsKeeps(t *testing.T) {
	f := &conf.AiAuditFinding{PocPackets: []conf.CaPocPacket{{Round: 9, Request: "旧"}}}
	applyPocToAuditFinding(f, &conf.CaVerifyVerdict{PocAttempted: true, PocMethod: "GET"})
	if len(f.PocPackets) != 1 || f.PocPackets[0].Round != 9 {
		t.Error("本次没有逐轮报文时不应清空既有值")
	}
}

// itoa 测试内小工具（避免为一行引入 strconv 到测试文件顶部 import 干扰）
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
