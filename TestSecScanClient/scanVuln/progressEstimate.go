package scanVuln

import (
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// progressEstimate.go 扫描工作量估算（2026-09-10 新增，任务进度新算法的节点侧真相源）
//
// 任务进度 = 已完成工作量 / 总工作量，工作量单位为"估算 HTTP 请求量"：
//   - 普通 POC（yaml/go/wasm）：一个 POC 对一个数据包的请求量 ≈ 模板请求步骤数（RequestConfigs 长度，至少 1）
//   - 特权漏洞（PrivilegeVuln=1）：SQL 注入/目录浏览/XSS 这类内置检测会对同一个包发成百上千个请求，
//     按内置基准表 × ScanSeed 线性放大估算，否则这些 POC 会把进度"压扁"（看起来半天不动）
//
// 总工作量在任务启动时一次性预计算（数据包 × POC，含 TestDepth 裁剪后的去重目标数），
// 运行期固定不变 → 节点进度严格单调递增；每个 (包,POC) 扫描完成后累加该 POC 的权重。

// privilegeBaseRequestEstimate 特权漏洞单包请求量估算基准（ScanSeed=1 时的估算值）。
// 键为内置特权漏洞 VulnIde，值 = 该漏洞对单个数据包的预计 HTTP 请求量。
// 估算依据：SQLi 错误/布尔/时间盲注 + 联合注入多参数多轮 payload（高 ScanSeed 下每参数 15+ 请求）；
// XSS 完整原样反射检测多上下文 payload；目录浏览按路径字典规模；未授权/S3 为少量重放；
// 应用错误/敏感信息为响应被动匹配（几乎不产生额外请求）。
var privilegeBaseRequestEstimate = map[string]int64{
	"vuln-000001": 150, // SQL 注入
	"vuln-000002": 30,  // XSS
	"vuln-000003": 2,   // 未授权访问
	"vuln-000004": 30,  // 目录浏览
	"vuln-000005": 2,   // S3/OSS 存储桶
	"vuln-000006": 1,   // 应用错误
	"vuln-000007": 1,   // 敏感信息
}

// defaultPrivilegeWeight 未在基准表中的特权漏洞默认请求量估算
const defaultPrivilegeWeight int64 = 10

// pocRequestWeight 估算单个 POC 对单个数据包的扫描请求量（工作量权重）
func pocRequestWeight(poc conf.VulnFormYaml, scanSeed int64) int64 {
	var weight int64
	if poc.PrivilegeVuln == 1 {
		base, ok := privilegeBaseRequestEstimate[poc.VulnIde]
		if !ok {
			base = defaultPrivilegeWeight
		}
		// ScanSeed 范围 1-5，越大扫描越慢（payload 轮次/字典越多），请求量线性放大
		seed := scanSeed
		if seed < 1 {
			seed = 1
		}
		weight = base * seed
	} else {
		// 普通 POC：请求步骤数（模板里几个请求步骤就发几个请求），至少 1
		weight = int64(len(poc.RequestConfigs))
		if weight < 1 {
			weight = 1
		}
	}
	return weight
}

// distinctTargetsByDepth 预计算某个 TestDepth 分组下去重后的目标数据包数量。
// 分发协程对每个 POC 按其 TestDepth 把原始包裁剪（single-domain 收敛为域名根包——已标记根域名的包收敛到
// `scheme://host + RootPath` / single-dir 裂变为目录包 / pack 原包），
// 再按裁剪后包的结构 Hash 局部去重——裁剪与 Hash 只依赖（原始包，TestDepth），与 POC 本身无关，
// 因此同一 TestDepth 的所有 POC 去重结果一致，按分组预计算一次即可（O(包数)，避免 包数×POC数 的干跑开销）。
func distinctTargetsByDepth(packs []conf.HttpCapturedFlow, depth string) int64 {
	if depth != "single-domain" && depth != "single-dir" {
		// pack/默认：原包直接扫，scanAllPack 入队前已按 Hash 全局去重
		return int64(len(packs))
	}
	seen := make(map[string]bool)
	for i := range packs {
		for _, targetPack := range ConvertPackByDepth(packs[i], depth) {
			targetHash := T.CalcRequestPackHash(
				targetPack.Method,
				targetPack.URL,
				common.ParseHeaders(T.ToStr(targetPack.RequestHeadersRaw)),
				targetPack.RequestBody,
			)
			seen[targetHash] = true
		}
	}
	return int64(len(seen))
}

// estimateTaskWorkUnits 估算本节点本次扫描的总工作量，并返回 POC 权重表（VulnIde → 单包请求量）。
// 总工作量 = Σ 每个 POC 的权重 × 该 POC 实际会产生的去重目标包数；
// completedPocsMap（断点续传已全部扫完的 POC）不再产生工作量，与分发协程的跳过逻辑保持一致。
func estimateTaskWorkUnits(newTaskWebConf conf.NewWebScanTaskConfig, scanAllPack []conf.HttpCapturedFlow, normalPocs []conf.VulnFormYaml, wasmPocs []conf.VulnFormYaml, completedPocsMap map[string]bool) (map[string]int64, int64) {
	weightByPocId := make(map[string]int64, len(normalPocs)+len(wasmPocs))
	var total int64

	// 同一 TestDepth 分组的去重目标数一致，缓存避免重复干跑
	depthCache := make(map[string]int64)
	distinctFor := func(depth string) int64 {
		if v, ok := depthCache[depth]; ok {
			return v
		}
		v := distinctTargetsByDepth(scanAllPack, depth)
		depthCache[depth] = v
		return v
	}

	addPoc := func(poc conf.VulnFormYaml) {
		if completedPocsMap[poc.VulnIde] { // 断点续传：该 POC 已全部扫完，分发协程会跳过
			return
		}
		w := pocRequestWeight(poc, newTaskWebConf.ScanSeed)
		weightByPocId[poc.VulnIde] = w
		if poc.PocType == "wasm" {
			// WASM 批处理直接逐个扫原始包（不做 TestDepth 裁剪），目标数 = 去重后原始包数
			total += w * int64(len(scanAllPack))
			return
		}
		total += w * distinctFor(poc.TestDepth)
	}

	for _, poc := range normalPocs {
		addPoc(poc)
	}
	for _, poc := range wasmPocs {
		addPoc(poc)
	}
	return weightByPocId, total
}

// mergeStringSlices 合并两个字符串切片并去重（base 既有元素保持在前，add 中新元素追加在后）
func mergeStringSlices(base []string, add []string) []string {
	if len(add) == 0 {
		return base
	}
	seen := make(map[string]bool, len(base)+len(add))
	merged := make([]string, 0, len(base)+len(add))
	for _, s := range base {
		if s != "" && !seen[s] {
			seen[s] = true
			merged = append(merged, s)
		}
	}
	for _, s := range add {
		if s != "" && !seen[s] {
			seen[s] = true
			merged = append(merged, s)
		}
	}
	return merged
}
