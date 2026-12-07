package scanFun

// portscan（TCP 端口扫描）参数解析与扫描逻辑单测（2026-09-06 新增）。
// 网络部分只测 127.0.0.1 回环：起临时 listener 判 open，用已关闭端口判 closed，不依赖外部网络。

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestParsePortScanArgs_OK(t *testing.T) {
	// 单端口 + 逗号列表 + 混合范围
	host, ports, err := parsePortScanArgs("127.0.0.1 80,443,8000-8100")
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("parse 失败: host=%q err=%v", host, err)
	}
	if len(ports) != 103 || ports[0] != 80 || ports[1] != 443 || ports[2] != 8000 {
		t.Fatalf("端口数/顺序错误: n=%d first3=%v", len(ports), ports[:min(3, len(ports))])
	}
	// 纯范围 + 去重 + 升序
	_, ports, err = parsePortScanArgs("localhost 443,80,80,10-12")
	if err != nil {
		t.Fatalf("parse 失败: %v", err)
	}
	if len(ports) != 5 || ports[0] != 10 || ports[4] != 443 {
		t.Fatalf("去重/升序错误: %v", ports)
	}
}

func TestParsePortScanArgs_Reject(t *testing.T) {
	cases := []string{
		"",                      // 空
		"127.0.0.1",             // 缺端口段
		"127.0.0.1 80 extra",    // 参数过多
		"127.0.0.1 80;rm -rf /", // 注入字符
		"127.0.0.1 0",           // 端口下界
		"127.0.0.1 65536",       // 端口上界
		"127.0.0.1 100-50",      // 范围颠倒
		"127.0.0.1 1-2000",      // 超出总数上限
		"127.0.0.1 80,,443",     // 空段
		"127.0.0.1 80-90-100",   // 非法范围
	}
	for _, c := range cases {
		if _, _, err := parsePortScanArgs(c); err == nil {
			t.Errorf("应拒绝但通过了: %q", c)
		}
	}
}

func TestTcpPortScan_OpenAndClosed(t *testing.T) {
	// open：回环临时 listener
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("本机无法监听回环端口: %v", err)
	}
	openPort := ln.Addr().(*net.TCPAddr).Port
	// closed：取一个当前空闲端口后不监听
	cln, _ := net.Listen("tcp", "127.0.0.1:0")
	closedPort := cln.Addr().(*net.TCPAddr).Port
	_ = cln.Close()
	defer ln.Close()

	out, code := tcpPortScan("127.0.0.1", []int{openPort, closedPort})
	if code != 0 {
		t.Fatalf("扫描完成应 exit=0, got %d", code)
	}
	if !strings.Contains(out, strconv.Itoa(openPort)+"/tcp open") {
		t.Fatalf("未检出 open 端口 %d: %s", openPort, out)
	}
	if strings.Contains(out, strconv.Itoa(closedPort)+"/tcp open") {
		t.Fatalf("关闭端口 %d 被误判 open: %s", closedPort, out)
	}
	if !strings.Contains(out, "open 1，closed/filtered 1") {
		t.Fatalf("汇总统计错误: %s", out)
	}
	fmt.Println(out)
}

func TestCheckNetwork_PortScan_EndToEnd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("本机无法监听回环端口: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	out := CheckNetwork("portscan", "127.0.0.1 "+strconv.Itoa(port))
	if !strings.Contains(out, ">>> portscan 127.0.0.1") || !strings.Contains(out, "/tcp open") {
		t.Fatalf("端到端结果异常: %s", out)
	}
	// 参数错误路径
	if out := CheckNetwork("portscan", "127.0.0.1 80;rm"); !strings.Contains(out, "[ERROR] 参数校验失败") {
		t.Fatalf("注入参数未被拦截: %s", out)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
