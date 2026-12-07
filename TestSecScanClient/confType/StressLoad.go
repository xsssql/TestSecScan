package confType

// ============================================================================
// StressLoad.go —— 压测运行期节点负载记账（2026-10-30 新增）
// ============================================================================
// 目的：压测 VU 是"节点上真实存在的并发"，必须计入空闲任务拉取的准入判断，
// 否则压测把节点打满的同时节点还会继续拉新的扫描任务，最终两边都过载。
//
// 为什么放在 confType：ScanTask 包（拉任务判断）与 scanFun 包（压测引擎）都要读，
// 而 scanFun 已 import ScanTask（不能反向 import），只有 confType 是两边都可依赖的底层包。

import "sync/atomic"

// stressActiveVUs 当前节点上正在施压的 VU 总数（原子）。
var stressActiveVUs int64

// AddStressActiveVUs 调整压测活跃 VU（启动 +N，结束 -N）。
func AddStressActiveVUs(delta int64) { atomic.AddInt64(&stressActiveVUs, delta) }

// StressActiveVUs 读取当前压测活跃 VU。
func StressActiveVUs() int64 { return atomic.LoadInt64(&stressActiveVUs) }
