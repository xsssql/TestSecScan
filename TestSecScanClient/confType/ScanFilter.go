package confType

import (
	"sync"

	"github.com/TestSecTcpSec/scanfilter"
)

// ============================================================================
// 全局扫描过滤规则（扫描前门禁）—— 扫描节点侧（2026-09-21 新增）
// ============================================================================
// 规则由控制器下发（注册时全量下发 + 每次拉任务时按指纹比对补发），节点本地缓存到
// ScanConfig/scanFilterRules.json，进程重启后先按本地缓存跑，等控制器下发再覆盖。
//
// 【为什么不用 LTask 锁】
// 门禁在"每条请求发送前"被调用（scanVuln 的 yaml/go 引擎与特权漏洞引擎），是真正的热路径；
// LTask 被任务分发/进度上报/心跳等大量代码持有，热路径去抢它会把扫描吞吐拖下来。
// 因此这里给 ScanFilter 单独一把 RWMutex：读多写极少（只在收到控制器下发时写一次）。
//
// 【无规则即放行】
// 规则为空或总开关关闭时 GateBlocked 一律返回 false，与"未配置该功能"的历史行为一致。
// ============================================================================

// scanFilterMu 全局扫描过滤规则专用读写锁（读=热路径门禁，写=控制器下发/启动加载）
var scanFilterMu sync.RWMutex

// GetScanFilter 读当前规则（返回深拷贝，调用方可安全遍历）
func GetScanFilter() scanfilter.Config {
	scanFilterMu.RLock()
	cfg := GConf.ScanFilter
	scanFilterMu.RUnlock()
	cfg.Rules = append([]scanfilter.Rule(nil), cfg.Rules...)
	return cfg
}

// SetScanFilter 写当前规则（控制器下发/启动加载）
func SetScanFilter(cfg scanfilter.Config) {
	scanFilterMu.Lock()
	GConf.ScanFilter = cfg
	scanFilterMu.Unlock()
}

// ScanFilterHash 当前本地规则指纹（随 RequestTask 上报给控制器做 hash 比对）
func ScanFilterHash() string {
	scanFilterMu.RLock()
	cfg := GConf.ScanFilter
	scanFilterMu.RUnlock()
	return scanfilter.Fingerprint(cfg)
}

// GateBlocked 门禁判定：命中且动作为 skip 时返回 (命中规则, true)，调用方应跳过该请求。
//
// url/method/headers/body 传原始请求内容；headers 传请求头原文即可。
// 规则为空 / 总开关关闭 → 一律 (Rule{}, false)，完全放行。
func GateBlocked(url, method, headers, body string) (scanfilter.Rule, bool) {
	scanFilterMu.RLock()
	cfg := GConf.ScanFilter
	scanFilterMu.RUnlock()
	if !cfg.Enabled || len(cfg.Rules) == 0 {
		return scanfilter.Rule{}, false
	}
	return scanfilter.Blocked(cfg, scanfilter.Ctx{URL: url, Method: method, Headers: headers, Body: body})
}
