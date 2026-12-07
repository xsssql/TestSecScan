//go:build windows

package aiAgent

import (
	"testing"
	"time"
)

// TestWindowsSamplerSmoke Windows 采样器冒烟：内存为系统真实值，CPU 差分首次为 0、
// 空转后第二次采样在 [0,100] 区间且结构体不报错
func TestWindowsSamplerSmoke(t *testing.T) {
	s := newSystemSampler()

	cpu1, mem1, used1, total1, err := s.Sample()
	if err != nil {
		t.Fatalf("首次采样报错: %v", err)
	}
	if cpu1 != 0 {
		t.Logf("首次差分 CPU=%.2f（应为 0 或接近 0）", cpu1)
	}
	if mem1 < 0 || mem1 > 100 {
		t.Fatalf("内存百分比越界: %v", mem1)
	}
	if used1 <= 0 || total1 <= 0 || used1 > total1 {
		t.Fatalf("系统内存值异常: used=%dMB total=%dMB", used1, total1)
	}

	// 制造一点 CPU 消耗后二次采样
	busyStart := time.Now()
	x := 1
	for time.Since(busyStart) < 30*time.Millisecond {
		x = x*3 + 1
	}
	_ = x
	time.Sleep(20 * time.Millisecond)

	cpu2, _, _, _, err := s.Sample()
	if err != nil {
		t.Fatalf("二次采样报错: %v", err)
	}
	if cpu2 < 0 || cpu2 > 100 {
		t.Fatalf("CPU 百分比越界: %v", cpu2)
	}
}
