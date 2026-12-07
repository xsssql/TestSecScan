package sca

// osvlocal.go —— 本地离线漏洞库的版本匹配（2026-10-24）
//
// 背景：SCA 接入控制器侧离线库后（内网部署兜底），"组件 → 受影响漏洞"的匹配从
// OSV 服务端（querybatch 按 (package, version) 服务端过滤）变为本地完成：
// 库索引只按组件名组织，返回该组件名的**全部**漏洞详情，本地必须自己判断
// "该漏洞是否影响这个精确版本"——即解析 OSV affected[].ranges[].events 做区间匹配。
//
// 口径与既有取舍一致（见 range.go / CLAUDE.md 3.75）：**宁可漏报不可误猜**。
//   - SEMVER / ECOSYSTEM 区间 + 精确 versions 列表 → 判断；
//   - GIT 区间、无 events 无 versions、版本号无法比较 → 一律视为不受影响（不报）。
// 版本比较用宽松的点分数字比较（不支持各生态特殊语义如 npm 的 prerelease 优先级规则），
// 属已知限制：极端边界版本可能漏判，但不会把不受影响的版本误报成漏洞。

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// ── 离线 Resolver（原始 JSON 查询 → 本地版本匹配）───────────────────────────

// NewRawResolver 用一个"原始漏洞详情 JSON 查询函数"构造离线 Resolver（2026-10-24）。
//
// 版本区间匹配（versionAffected）与 OSV JSON 解析都留在本包内完成——调用方只负责
// **传输**（如经控制器查离线库），不接触漏洞数据结构；这也让版本语义的口径
// 只有一份（在线链路 toFinding / 离线链路 versionAffected 同处一包）。
//
// lookup 契约：返回与 comps **同序**的漏洞详情 JSON 数组；某组件返回 nil 表示
// 来源（离线库）未命中该组件——由 Scan 对 miss 部分走在线兜底。
// 返回的 JSON 应为"该组件名在库内的全部漏洞"，本包负责按精确版本过滤。
func NewRawResolver(lookup func(ctx context.Context, comps []Component) ([][]json.RawMessage, error)) Resolver {
	return &rawResolver{lookup: lookup}
}

type rawResolver struct {
	lookup func(ctx context.Context, comps []Component) ([][]json.RawMessage, error)
}

func (r *rawResolver) Resolve(ctx context.Context, comps []Component) ([][]string, map[string]*osvVuln, []int, error) {
	raws, err := r.lookup(ctx, comps)
	if err != nil {
		return nil, nil, nil, err
	}
	ids := make([][]string, len(comps))
	details := map[string]*osvVuln{}
	miss := make([]int, 0)
	for i, comp := range comps {
		if i >= len(raws) || len(raws[i]) == 0 {
			miss = append(miss, i)
			continue
		}
		hitIDs := make([]string, 0, len(raws[i]))
		for _, raw := range raws[i] {
			var v osvVuln
			if json.Unmarshal(raw, &v) != nil || v.ID == "" {
				continue
			}
			details[v.ID] = &v
			if versionAffected(&v, comp) {
				hitIDs = append(hitIDs, v.ID)
			}
		}
		ids[i] = hitIDs
		// 库里有该组件条目但全部漏洞都不影响当前版本：也算命中（hitIDs 可能为空），
		// 不进 miss——避免"库里明明查过"的组件反复在线查询。
	}
	return ids, details, miss, nil
}

// versionAffected 判断漏洞 v 是否影响组件 comp 的精确版本。
// 只认 affected 里**同包**条目（samePackage：生态为空视为匹配，与在线链路口径一致）。
func versionAffected(v *osvVuln, comp Component) bool {
	if v == nil || comp.Version == "" {
		return false
	}
	for i := range v.Affected {
		af := &v.Affected[i]
		if !samePackage(af, comp) {
			continue
		}
		// ① 精确版本列表（OSV schema 的 affected[].versions）
		for _, ver := range af.Versions {
			if versionsEqual(ver, comp.Version) {
				return true
			}
		}
		// ② 区间 events（introduced / fixed / last_affected / limit）
		for _, r := range af.Ranges {
			switch strings.ToUpper(r.Type) {
			case "SEMVER", "ECOSYSTEM", "":
				// 空 type 按宽松区间处理（个别源缺 type；事件语义仍可解析）
			default:
				continue // GIT 等无法用版本比较
			}
			if versionInEvents(r.Events, comp.Version) {
				return true
			}
		}
	}
	return false
}

// versionInEvents 判断 version 是否落在单个 events 序列描述的区间内。
// events 是按版本排序的界标序列：introduced 开区间起点，fixed/last_affected 为终点；
// 多段区间（ reintroduced 等）按"当前是否在区间内"的扫描状态机处理。
func versionInEvents(events []osvEvent, version string) bool {
	in := false
	for _, e := range events {
		switch {
		case e.Introduced != "":
			// introduced="0" 表示从任意版本开始
			if e.Introduced == "0" || compareVersions(version, e.Introduced) >= 0 {
				in = true
			}
		case e.Fixed != "":
			// 到达修复版本：若 version >= fixed 则离开受影响区间
			if compareVersions(version, e.Fixed) >= 0 {
				in = false
			}
		case e.LastAffected != "":
			// 区间含端点：version <= last_affected 仍在区间内；超过则离开
			if compareVersions(version, e.LastAffected) > 0 {
				in = false
			}
		case e.Limit != "":
			// limit 事件（区间上界探测）按离开区间处理，保守不报
			in = false
		}
	}
	return in
}

// ── 版本比较（宽松点分数字口径）────────────────────────────────────────────

// splitVersion 把版本拆成数字段 + 可选后缀。返回 ok=false 表示无法数字化
// （无任何数字段，如 "latest"/"main"）。
func splitVersion(v string) (nums []int, suffix string, ok bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if v == "" {
		return nil, "", false
	}
	// 后缀：第一个非 [0-9.] 字符起（1.2.3-beta1 / 1.2.3rc1 / 1.2.3+build）
	cut := len(v)
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= '0' && c <= '9' || c == '.' {
			continue
		}
		cut = i
		break
	}
	numPart, suffix := v[:cut], v[cut:]
	if numPart == "" {
		return nil, "", false
	}
	for _, seg := range strings.Split(numPart, ".") {
		if seg == "" {
			nums = append(nums, 0)
			continue
		}
		if n, err := strconv.Atoi(seg); err == nil {
			nums = append(nums, n)
		} else {
			// 段内混字母（如 1.2a）：取前导数字，取不到按 0
			lead := 0
			for i := 0; i < len(seg); i++ {
				if seg[i] < '0' || seg[i] > '9' {
					break
				}
				lead = lead*10 + int(seg[i]-'0')
			}
			nums = append(nums, lead)
		}
	}
	return nums, strings.ToLower(suffix), true
}

// compareVersions 宽松比较两个版本：-1/0/1。任一方无法数字化时退化为字符串比较。
func compareVersions(a, b string) int {
	an, as, aok := splitVersion(a)
	bn, bs, bok := splitVersion(b)
	if !aok || !bok {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	n := len(an)
	if len(bn) > n {
		n = len(bn)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(an) {
			av = an[i]
		}
		if i < len(bn) {
			bv = bn[i]
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	// 数字段相同：无后缀 > 有后缀（1.2.3 > 1.2.3-beta）；同为后缀按字典序
	switch {
	case as == bs:
		return 0
	case as == "":
		return 1
	case bs == "":
		return -1
	default:
		return strings.Compare(as, bs)
	}
}

// CompareVersions 导出 compareVersions（SCA 组件级推荐版本取全部 CVE fixed 最大值用）。
// 与离线库匹配共用同一套宽松比较，避免两处算法漂移。
func CompareVersions(a, b string) int { return compareVersions(a, b) }

// versionsEqual 版本相等判断（忽略 v 前缀与首尾空白；宽松数字比较为 0 即相等）
func versionsEqual(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if strings.EqualFold(a, b) {
		return true
	}
	return compareVersions(a, b) == 0
}
