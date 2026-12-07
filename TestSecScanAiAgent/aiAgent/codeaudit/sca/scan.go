package sca

import (
	"context"
	"sort"
	"strings"
	"time"
)

// ============================================================================
// SCA 扫描编排（2026-09-14）
// ============================================================================
// 任务：审计包目录 → 依赖清单 → 精确版本组件 → OSV 漏洞库 → 结构化发现。
// 约定：
//   - 任何失败都不向上抛错（审计主流程不能因 SCA 中断）：错误写入 Stats.Err，发现照常返回；
//   - 输出稳定有序（按风险等级、组件名、漏洞号排序），便于与历史对比与落库；
//   - 组件与漏洞详情抓取都有上限兜底，防超大仓库把网络与内存打满。
// ============================================================================

// Options SCA 运行选项（零值即可用，内部填默认）。
type Options struct {
	MaxComponents     int           // 最多分析多少个组件（默认 500）
	MaxVulnLookups    int           // 最多抓取多少条漏洞详情（默认 400）
	Timeout           time.Duration // 整体时间预算（默认 20s；0=不限，由调用方 ctx 决定）
	Client            *Client       // 自定义客户端（测试注入；空=按 ApiBase/ProxyURL/CachePath 构建）
	ApiBase           string        // 漏洞库地址（空=OSV 公共库；内网可填镜像）
	CachePath         string        // 详情缓存路径（Client 为空时生效）
	ProxyURL          string        // 出网代理（http/socks5://host:port）
	AllowedEcosystems []string      // 生态白名单（空=全部）
	Logf              func(format string, args ...any)
	// Resolver 离线漏洞库解析器（2026-10-24，可空）：非空时优先用它解析组件漏洞，
	// 未命中的组件再走在线 Client 兜底；Resolver 出错整体回退在线流程。
	// 版本区间匹配由 Resolver 实现负责（返回的 ids 已是"受影响该精确版本"的漏洞）。
	Resolver Resolver
}

// Resolver 组件漏洞解析抽象：给定组件清单，返回每个组件受影响的漏洞 ID 列表与
// 可直接使用的漏洞详情（避免二次拉取）。miss 为**未解析出漏洞来源**的组件下标，
// 由 Scan 对这部分走在线兜底。
type Resolver interface {
	Resolve(ctx context.Context, comps []Component) (ids [][]string, details map[string]*osvVuln, miss []int, err error)
}

// Stats SCA 运行统计（供日志与 GUI 说明"为什么没有依赖发现"）。
type Stats struct {
	Manifests   int // 命中的清单文件数
	Components  int // 解析出的组件数（去重后）
	Filtered    int // 因生态白名单/上限被跳过的组件数
	WithVulns   int // 命中漏洞的组件数
	Vulns       int // 唯一漏洞数
	DetailFails int // 详情抓取失败数
	Findings    int // 产出发现数
	// RangeDerived 区间推导候选数（无锁文件时取下界查询；2026-09-14）
	RangeDerived int
	// RangeAbsorbed 被精确项吸收而丢弃的区间候选数（锁文件在场即生效）
	RangeAbsorbed int
	Err           string // 首个错误（联网失败/解析异常等），空=正常
}

// Scan 在 roots 下做依赖成分分析，返回发现与统计。
func Scan(ctx context.Context, roots []string, opt Options) ([]Finding, Stats) {
	var st Stats
	if opt.MaxComponents <= 0 {
		opt.MaxComponents = 500
	}
	if opt.MaxVulnLookups <= 0 {
		opt.MaxVulnLookups = 400
	}
	if opt.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opt.Timeout)
		defer cancel()
	}
	logf := opt.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}

	// 1) 解析清单（确定性顺序：先按路径，再按生态/包名/版本排序）
	all := make([]Component, 0, 128)
	manifests := map[string]bool{}
	for _, root := range roots {
		for _, c := range Discover(root) {
			all = append(all, c)
			manifests[c.Manifest] = true
		}
	}
	st.Manifests = len(manifests)
	if len(all) == 0 {
		return nil, st
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Manifest != all[j].Manifest {
			return all[i].Manifest < all[j].Manifest
		}
		if all[i].Ecosystem != all[j].Ecosystem {
			return all[i].Ecosystem < all[j].Ecosystem
		}
		if all[i].Name != all[j].Name {
			return all[i].Name < all[j].Name
		}
		return all[i].Version < all[j].Version
	})

	// 2) 生态过滤 + 去重 + 上限
	allow := map[string]bool{}
	for _, e := range opt.AllowedEcosystems {
		allow[strings.ToLower(strings.TrimSpace(e))] = true
	}
	// **精确项吸收区间候选**（2026-09-14）：锁文件在场时，同"生态+包名"的区间推导项一律丢弃——
	// 精确版本永远优先，否则同一组件会同时报"精确命中"与"区间推断"两条（后者是低置信噪声）。
	// 只有完全没有精确来源的组件才保留区间候选（这才是本能力的价值场景）。
	exactNames := map[string]bool{}
	for _, c := range all {
		if !c.RangeDerived {
			exactNames[c.NameKey()] = true
		}
	}
	seen := map[string]bool{}
	comps := make([]Component, 0, len(all))
	for _, c := range all {
		if len(allow) > 0 && !allow[strings.ToLower(c.Ecosystem)] {
			st.Filtered++
			continue
		}
		if c.RangeDerived {
			if exactNames[c.NameKey()] {
				st.RangeAbsorbed++
				continue
			}
			st.RangeDerived++
		}
		if seen[c.Key()] {
			continue
		}
		seen[c.Key()] = true
		if len(comps) >= opt.MaxComponents {
			st.Filtered++
			continue
		}
		comps = append(comps, c)
	}
	st.Components = len(comps)
	if len(comps) == 0 {
		return nil, st
	}

	// 3) 组件 → 漏洞 ID + 详情：Resolver（离线库）优先，未命中/失败走在线 Client
	client := opt.Client
	if client == nil {
		client = NewClient(opt.ApiBase, opt.ProxyURL, 20*time.Second, opt.CachePath)
	}
	idsByComp := make([][]string, len(comps))
	details := map[string]*osvVuln{}
	resolverOK := false
	if opt.Resolver != nil {
		resIDs, resDetails, miss, rerr := opt.Resolver.Resolve(ctx, comps)
		if rerr == nil {
			resolverOK = true
			idsByComp = resIDs
			for id, v := range resDetails {
				details[id] = v
			}
			// 库未命中的组件在线兜底：失败只影响未命中部分，本地命中的照常产出
			// （这是离线链路相对旧逻辑的关键差异——不再"一处失败全盘放弃"）
			if len(miss) > 0 {
				missComps := make([]Component, 0, len(miss))
				for _, i := range miss {
					missComps = append(missComps, comps[i])
				}
				missIDs, qerr := client.QueryComponents(ctx, missComps)
				if qerr != nil {
					logf("[SCA] 离线库未命中组件的在线兜底失败: %v（%d 个组件跳过依赖漏洞比对）", qerr, len(miss))
				} else {
					for k, i := range miss {
						idsByComp[i] = missIDs[k]
					}
				}
			}
		} else {
			logf("[SCA] 离线库查询失败: %v（回退在线漏洞库）", rerr)
		}
	}
	if !resolverOK {
		onlineIDs, err := client.QueryComponents(ctx, comps)
		if err != nil {
			st.Err = "漏洞库查询失败: " + err.Error()
			logf("[SCA] %s（组件 %d 个，跳过依赖漏洞分析）", st.Err, len(comps))
			return nil, st
		}
		idsByComp = onlineIDs
	}

	// 4) 补拉缺失详情（离线 Resolver 已带回的不再请求；抓取上限仍生效）
	lookups := 0
	for i := range comps {
		for _, id := range idsByComp[i] {
			if _, ok := details[id]; ok {
				continue
			}
			if lookups >= opt.MaxVulnLookups {
				st.DetailFails++
				continue
			}
			lookups++
			v, ok := client.VulnDetail(ctx, id)
			if !ok {
				st.DetailFails++
				continue
			}
			details[id] = v
		}
	}

	// 5) 组装发现（组件 × 漏洞）
	findings := make([]Finding, 0, len(details))
	withVulns := map[string]bool{}
	vulnSeen := map[string]bool{}
	for i := range comps {
		for _, id := range idsByComp[i] {
			v, ok := details[id]
			if !ok {
				continue
			}
			vulnSeen[id] = true
			findings = append(findings, toFinding(comps[i], v))
			withVulns[comps[i].Key()] = true
		}
	}
	st.WithVulns = len(withVulns)
	st.Vulns = len(vulnSeen)
	st.Findings = len(findings)
	sortFindings(findings)
	if st.DetailFails > 0 {
		logf("[SCA] 有 %d 条漏洞详情抓取失败（限流/网络），这些条目不产出发现", st.DetailFails)
	}
	return findings, st
}

// sortFindings 稳定排序：风险高在前，其次组件名、漏洞号（输出可复现）。
func sortFindings(list []Finding) {
	sort.SliceStable(list, func(i, j int) bool {
		ri, _ := list[i].Severity.Rank()
		rj, _ := list[j].Severity.Rank()
		if ri != rj {
			return ri > rj
		}
		if list[i].Component.Name != list[j].Component.Name {
			return list[i].Component.Name < list[j].Component.Name
		}
		return list[i].DisplayId() < list[j].DisplayId()
	})
}
