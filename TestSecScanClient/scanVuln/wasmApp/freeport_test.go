package wasmApp

import (
	"net"
	"testing"
	"time"
)

// ============================================================
// app_free_port（allocFreePort）单测（2026-09-27）
//
// 背景：外部工具插件的命令模板要能生成「随机端口绑定任务」（如
// `xray.exe webscan --listen 127.0.0.1:{port}`），同一扫描节点并发多个任务时
// 不能再撞固定端口 1800。宿主提供通用 app_free_port 分配空闲端口。
// ============================================================

// 分配到的端口必须是当前可 bind 的（真空闲）
func TestAllocFreePortIsBindable(t *testing.T) {
	port, err := allocFreePort()
	if err != nil {
		t.Fatalf("allocFreePort 失败: %v", err)
	}
	if port <= 1024 || port > 65535 {
		t.Fatalf("端口超出预期区间: %d", port)
	}
	// allocFreePort 内部已 close，这里应能立刻重新 bind（去重窗口只影响再分配，不影响真实占用）
	l, err := net.Listen("tcp", "127.0.0.1:"+itoa(port))
	if err != nil {
		t.Fatalf("分配到的端口 %d 实际不可 bind: %v", port, err)
	}
	_ = l.Close()
}

// 连续分配不得重复（去重窗口内），防止并发任务拿到同一端口
func TestAllocFreePortNoDuplicateWithinTTL(t *testing.T) {
	seen := map[int]bool{}
	for i := 0; i < 20; i++ {
		port, err := allocFreePort()
		if err != nil {
			t.Fatalf("第 %d 次分配失败: %v", i, err)
		}
		if seen[port] {
			t.Fatalf("去重窗口内重复发放端口: %d", port)
		}
		seen[port] = true
	}
	// 记录表应随时间清理（这里只验证逻辑：手工塞一条过期项，再分配应成功且表被裁剪）
	freePortReserved.Lock()
	freePortReserved.m[65000] = time.Now().Add(-2 * freePortReserveTTL)
	freePortReserved.Unlock()
	if _, err := allocFreePort(); err != nil {
		t.Fatalf("过期项存在时分配失败: %v", err)
	}
	freePortReserved.Lock()
	_, stillThere := freePortReserved.m[65000]
	freePortReserved.Unlock()
	if stillThere {
		t.Fatal("超期预留项应被清理")
	}
}

// itoa 避免为一个测试引入 strconv 之外的依赖噪音
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
