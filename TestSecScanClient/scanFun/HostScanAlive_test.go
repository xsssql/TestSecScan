package scanFun

// ============================================================================
// HostScanAlive_test.go —— 存活探测 fail-open 与组件模板端口预筛（2026-10-28）
//
// 背景（真机故障）：节点由 IDE 启动时 PATH 不含 %SystemRoot%\System32，
// exec.LookPath("ping") 失败被当成"主机不存活"，PingBeforeScan=true 的主机任务
// 对 127.0.0.1 6ms 空跑、资产表零行、漏洞列表没有任何端口/指纹。
// 本文件钉住两条约束：
//   ① ping 不可用（探测工具没跑起来）⇒ 必须照扫，不能判死；
//   ② 组件模板按 Ports/ServiceName 预筛，避免 37 份模板对每个开放端口全量真连。
// ============================================================================

import (
	"errors"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestHostProbePortMatches 模板端口预筛：命中/不命中/空 Ports（通用模板）。
func TestHostProbePortMatches(t *testing.T) {
	cases := []struct {
		ports string
		port  int
		want  bool
	}{
		{"3306", 3306, true},
		{"3306", 3307, false},
		{"80,443,8080,8443", 8443, true},
		{"80,443,8080,8443", 81, false},
		{"9000-9100", 9050, true},
		{"9000-9100", 9101, false},
		{"", 12345, true}, // 空 Ports = 通用模板
	}
	for _, c := range cases {
		p := &conf.HostProbe{Ports: c.ports}
		if got := hostProbePortMatches(p, c.port); got != c.want {
			t.Fatalf("Ports=%q port=%d 期望 %v，实际 %v", c.ports, c.port, c.want, got)
		}
	}
	if !hostProbePortMatches(nil, 80) {
		t.Fatal("nil 模板应按通用模板处理")
	}
}

// TestHostScanAliveCheckFailOpenWhenPingUnavailable ping 不可用时必须照扫（fail-open）。
func TestHostScanAliveCheckFailOpenWhenPingUnavailable(t *testing.T) {
	orig := hostPingLookup
	hostPingLookup = func() (string, error) { return "", errors.New("ping 不可用（测试注入）") }
	t.Cleanup(func() {
		hostPingLookup = orig
		hostPingProbeWarned.Delete("t-alive-failopen")
	})

	task := conf.NewWebScanTaskConfig{TaskIde: "t-alive-failopen", TaskName: "alive-failopen"}
	tgt := hostTarget{Host: "10.0.0.1", IP: "10.0.0.1"}
	if !hostScanAliveCheck(task, tgt, true, false, nil) {
		t.Fatal("ping 不可用时不能把主机判为不存活，必须照扫")
	}
	// 第二次调用不应重复告警（任务级去重），但结论不变
	if !hostScanAliveCheck(task, tgt, true, false, nil) {
		t.Fatal("重复判定结论应保持照扫")
	}
}

// TestHostPingAliveLoopback 真实 ping 回环：命令可用时必须给出明确结论（存活）。
func TestHostPingAliveLoopback(t *testing.T) {
	alive, conclusive, err := hostPingAlive("127.0.0.1")
	if err != nil || !conclusive {
		t.Skipf("本机 ping 不可用，跳过: %v", err)
	}
	if !alive {
		t.Fatal("127.0.0.1 应 ping 通")
	}
}
