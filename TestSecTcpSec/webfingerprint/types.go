// Package webfingerprint 站点技术画像与 POC 适用性判定（2026-10-22）。
//
// 设计目标：
//  1. 从扫描节点已抓到的响应（被动证据）中识别站点语言、应用框架/CMS/OA、服务器；
//  2. 把识别结果与 POC 的 Lang/Tech 标签做保守匹配，输出 Run / Skip / RunUntagged；
//  3. 不依赖任何外部服务、不发起请求（主动探测由调用方另行提供 Sample）。
//
// 安全原则：只有“确认是另一种语言/框架”才允许 Skip；完全未知或未标注一律 Run。
// 详细设计与词表见 TestSecVulnService/md/ARCHITECTURE.md 与 webfingerprint/vocab.json。
package webfingerprint

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Sample 一条可供指纹识别的 HTTP 响应快照（与具体协议结构解耦，控制器/节点都能构造）。
type Sample struct {
	URL               string
	StatusCode        int
	HeaderText        string // 响应头原文（可含状态行）
	RequestHeaderText string // 请求头原文（可含请求行，用于读取 Cookie）
	ContentType       string
	Title             string
	Body              []byte
}

// Evidence 一条命中证据（排障/展示用，日志里只截取片段）。
type Evidence struct {
	RuleID  string
	Tech    string
	Dim     string
	Source  string
	Matched string
	URL     string
	Weight  int
}

// Score 单个技术维度的累计得分。
type Score struct {
	Value     int
	Confirmed bool
	Rules     []string
	Sources   []string
}

// Profile 一个域名（scheme://host:port）的站点技术画像。
// 2026-10-23 扩容：新增 os/waf/cdn/device 维度（POC 过滤路径仍只消费 Lang/Apps/Servers）。
type Profile struct {
	Domain        string
	Lang          map[string]*Score
	Apps          map[string]*Score
	Servers       map[string]*Score
	Oses          map[string]*Score
	Wafs          map[string]*Score
	Cdns          map[string]*Score
	Devices       map[string]*Score
	Evidence      []Evidence
	Coverage      string
	SampleCount   int
	Full          bool
	ExcludedLangs map[string]bool
	UpdatedAt     time.Time
}

func newProfile(domain string) *Profile {
	return &Profile{
		Domain:        domain,
		Lang:          make(map[string]*Score),
		Apps:          make(map[string]*Score),
		Servers:       make(map[string]*Score),
		Oses:          make(map[string]*Score),
		Wafs:          make(map[string]*Score),
		Cdns:          make(map[string]*Score),
		Devices:       make(map[string]*Score),
		ExcludedLangs: make(map[string]bool),
		UpdatedAt:     time.Now(),
	}
}

func scoreOf(m map[string]*Score, tech string) *Score {
	if s, ok := m[tech]; ok {
		return s
	}
	s := &Score{}
	m[tech] = s
	return s
}

func confirmedSet(m map[string]*Score) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		if v != nil && v.Confirmed {
			out[k] = true
		}
	}
	return out
}

// ConfirmedLangs 已确认的语言集合。
func (p *Profile) ConfirmedLangs() map[string]bool { return confirmedSet(p.Lang) }

// ConfirmedApps 已确认的应用框架/CMS/产品集合。
func (p *Profile) ConfirmedApps() map[string]bool { return confirmedSet(p.Apps) }

// ConfirmedServers 已确认的服务器集合。
func (p *Profile) ConfirmedServers() map[string]bool { return confirmedSet(p.Servers) }

// ExcludedCovers 判断一组语言是否全部被“激进负证据”排除。
func (p *Profile) ExcludedCovers(langs []string) bool {
	if len(langs) == 0 {
		return false
	}
	for _, l := range langs {
		if !p.ExcludedLangs[strings.ToLower(strings.TrimSpace(l))] {
			return false
		}
	}
	return true
}

// Summary 生成一行可读摘要（日志用；不含 Cookie/正文等敏感内容）。
func (p *Profile) Summary() string {
	if p == nil {
		return ""
	}
	langs := make([]string, 0, len(p.ConfirmedLangs()))
	for k := range p.ConfirmedLangs() {
		langs = append(langs, k)
	}
	apps := make([]string, 0, len(p.ConfirmedApps()))
	for k := range p.ConfirmedApps() {
		apps = append(apps, k)
	}
	servers := make([]string, 0, len(p.ConfirmedServers()))
	for k := range p.ConfirmedServers() {
		servers = append(servers, k)
	}
	extra := ""
	for dim, m := range map[string]map[string]*Score{"os": p.Oses, "waf": p.Wafs, "cdn": p.Cdns, "device": p.Devices} {
		var names []string
		for k, v := range m {
			if v != nil && v.Confirmed {
				names = append(names, k)
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			extra += fmt.Sprintf(" %s=%v", dim, names)
		}
	}
	return fmt.Sprintf("lang=%v app=%v server=%v%s coverage=%s samples=%d", langs, apps, servers, extra, p.Coverage, p.SampleCount)
}

// Tags POC 的适用性标签（与 VulnFormYaml 的 Lang/Tech/Tags/TagStatus 字段一一对应）。
type Tags struct {
	Lang   []string
	Tech   []string
	Tags   []string
	Status string
	Source string
}

// Normalize 去空、去重、转小写，保证标签比较口径一致。
func (t Tags) Normalize() Tags {
	return Tags{
		Lang:   normalizeList(t.Lang),
		Tech:   normalizeList(t.Tech),
		Tags:   normalizeList(t.Tags),
		Status: strings.ToLower(strings.TrimSpace(t.Status)),
		Source: strings.TrimSpace(t.Source),
	}
}

func normalizeList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, v := range in {
		s := strings.ToLower(strings.TrimSpace(v))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// IsUntagged Lang 与 Tech 都为空：未标注 POC，默认对所有站点生效。
func (t Tags) IsUntagged() bool { return len(t.Lang) == 0 && len(t.Tech) == 0 }

// LangAll 是否显式声明适用全部语言。
func (t Tags) LangAll() bool {
	for _, l := range t.Lang {
		if strings.EqualFold(strings.TrimSpace(l), "all") {
			return true
		}
	}
	return false
}

// Verdict 判定结果。
type Verdict int

const (
	// VerdictRun 适用，照常扫描。
	VerdictRun Verdict = iota
	// VerdictSkip 不适用，可跳过（调用方决定是否 DryRun）。
	VerdictSkip
	// VerdictRunUntagged 未标注，照常扫描并单独计数。
	VerdictRunUntagged
)

func (v Verdict) String() string {
	switch v {
	case VerdictSkip:
		return "skip"
	case VerdictRunUntagged:
		return "run-untagged"
	default:
		return "run"
	}
}

// NegativeMode 负证据策略：
//   - NegativeOff：不使用“没有某语言证据”来排除；
//   - NegativeStrong：仅在存在另一种语言的强证据时排除（通常已被语言确认覆盖）；
//   - NegativeAggressive：完整采样后无 PHP/ASP/ASPX 证据时排除（有漏扫风险，默认不启用）。
type NegativeMode int

const (
	NegativeOff NegativeMode = iota
	NegativeStrong
	NegativeAggressive
)

// Policy 过滤策略。默认保守：只跳过“已确认是另一种语言/框架”的 POC。
type Policy struct {
	SkipOnLangMismatch   bool
	SkipOnTechMismatch   bool
	Negative             NegativeMode
	SkipFrameworkUnknown bool
	DryRun               bool
}

// DefaultPolicy 生产默认策略（保守）。
func DefaultPolicy() Policy {
	return Policy{
		SkipOnLangMismatch:   true,
		SkipOnTechMismatch:   true,
		Negative:             NegativeStrong,
		SkipFrameworkUnknown: false,
		DryRun:               true,
	}
}

// Decision 单条判定结果。
type Decision struct {
	Verdict Verdict
	Reason  string
	Detail  string
}

func run(reason string) Decision { return Decision{Verdict: VerdictRun, Reason: reason} }
func skip(reason, detail string) Decision {
	return Decision{Verdict: VerdictSkip, Reason: reason, Detail: detail}
}
