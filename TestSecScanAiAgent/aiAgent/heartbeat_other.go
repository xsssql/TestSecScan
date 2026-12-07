//go:build !windows

package aiAgent

import "runtime"

// 其他平台采样器：仅采内存，CPU 返回 0
// 跨平台 stdlib 没有准确的进程 CPU 占用；Linux 可用 /proc/stat 差分（未来扩展）
type memOnlySampler struct{}

func newSystemSampler() HeartbeatSampler {
	return &memOnlySampler{}
}

func (s *memOnlySampler) Sample() (float64, float64, int64, int64, error) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	memPercent := float64(m.Alloc) / float64(m.Sys) * 100
	if memPercent > 100 {
		memPercent = 100
	}
	return 0, memPercent, int64(m.Alloc) / (1024 * 1024), int64(m.Sys) / (1024 * 1024), nil
}
