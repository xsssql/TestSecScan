//go:build windows

package aiAgent

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ============================================================================
// Windows 采样器（2026-08-29 优化#9：CPU 采样落地）
// 之前因 stdlib syscall.GetProcessTimes 与 Go 1.25 不兼容而退化为 CPU=0；
// 现改用 golang.org/x/sys/windows：
//   - CPU：GetProcessTimes(当前进程) 两次采样差分 / 实际经过时间 / NumCPU，
//     得到本进程 CPU 百分比（调度评分 CpuPercent*0.5 的输入恢复有效）；
//   - 内存：GlobalMemoryStatusEx 的 MemoryLoad（系统级真实占用）+ TotalPhys/AvailPhys，
//     替代之前 runtime.MemStats 的堆比例（TotalMB 之前是 Go 堆上限，无参考意义）。
// ============================================================================

// windowsSampler 进程时间差分采样器（进程级单例，由 heartbeat.go samplerOnce 保护）
type windowsSampler struct {
	mu         sync.Mutex
	lastSample time.Time
	lastCpuNs  uint64 // 上次采样的 kernel+user 累计时间（纳秒）
	numCPU     float64
}

// memoryStatusEx MEMORYSTATUS 结构（kernel32 GlobalMemoryStatusEx，x/sys 未封装故本地声明）
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// globalMemoryStatusEx 调 kernel32!GlobalMemoryStatusEx（失败返回 false）
func globalMemoryStatusEx(ms *memoryStatusEx) bool {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	r1, _, _ := proc.Call(uintptr(unsafe.Pointer(ms)))
	return r1 != 0
}

func newSystemSampler() HeartbeatSampler {
	return &windowsSampler{numCPU: float64(runtime.NumCPU())}
}

// filetimeNs Filetime → 纳秒
func filetimeNs(ft *windows.Filetime) uint64 {
	return uint64(ft.Nanoseconds())
}

func (s *windowsSampler) Sample() (float64, float64, int64, int64, error) {
	// ---------- 内存：系统级真实占用 ----------
	memPercent := 0.0
	var memUsedMB, memTotalMB int64
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	if globalMemoryStatusEx(&ms) && ms.TotalPhys > 0 {
		memPercent = float64(ms.MemoryLoad) // 系统内存占用百分比，Windows 直接给出
		memTotalMB = int64(ms.TotalPhys / (1024 * 1024))
		memUsedMB = int64((ms.TotalPhys - ms.AvailPhys) / (1024 * 1024))
	} else {
		// 极端情况兜底：退回 Go 堆统计（与旧行为一致）
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		memPercent = float64(m.Alloc) / float64(m.Sys) * 100
		memUsedMB = int64(m.Alloc) / (1024 * 1024)
		memTotalMB = int64(m.Sys) / (1024 * 1024)
	}
	if memPercent > 100 {
		memPercent = 100
	}

	// ---------- CPU：进程 kernel+user 时间差分 ----------
	cpuPercent := 0.0
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err == nil {
		totalCpuNs := filetimeNs(&kernel) + filetimeNs(&user)

		s.mu.Lock()
		now := time.Now()
		if !s.lastSample.IsZero() {
			elapsed := now.Sub(s.lastSample)
			if elapsed > 0 && s.lastCpuNs > 0 && totalCpuNs > s.lastCpuNs {
				cpuPercent = float64(totalCpuNs-s.lastCpuNs) / (float64(elapsed.Nanoseconds()) * s.numCPU) * 100
				if cpuPercent > 100 {
					cpuPercent = 100
				}
			}
		}
		s.lastSample = now
		s.lastCpuNs = totalCpuNs
		s.mu.Unlock()
	}

	return cpuPercent, memPercent, memUsedMB, memTotalMB, nil
}
