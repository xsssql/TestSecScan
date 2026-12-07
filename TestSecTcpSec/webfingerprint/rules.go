package webfingerprint

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

//go:embed rules.json
var rulesFS embed.FS

// MatchRule 单条指纹识别规则（JSON 字段见 rules.json）。
//
// source：
//   - header：响应头；Header 为空时匹配全部头值，否则只匹配指定头
//   - cookie：请求 Cookie + 响应 Set-Cookie 的完整字符串
//   - body：响应正文
//   - title：页面标题
//   - url：请求 URL
//   - response：状态行+响应头+正文拼接全文（kscan Response= 语义，2026-10-23）
//   - favicon：favicon 图标（配合 match=hash）
//
// match：contains / contains_any / regex / prefix / suffix / equals / exists /
//        hash（favicon mmh3）/ md5（正文 MD5，配 Path 深度探测）/ not_contains（仅限 All 组内）
// dim：lang / app / server / os / waf / cdn / device（2026-10-23 扩容）
type MatchRule struct {
	ID        string   `json:"id"`
	Dim       string   `json:"dim"`
	Tech      string   `json:"tech"`
	Source    string   `json:"source"`
	Header    string   `json:"header,omitempty"`
	Match     string   `json:"match"`
	Value     string   `json:"value,omitempty"`
	Values    []string `json:"values,omitempty"`
	All       []MatchRule `json:"all,omitempty"` // AND 组：子条件全部命中才计分（不嵌套）
	Path      string   `json:"path,omitempty"`   // 需要主动探测的路径
	Deep      bool     `json:"deep,omitempty"`   // 深度探测规则（默认不执行）
	Weight    int      `json:"weight"`
	Exclusive bool     `json:"exclusive,omitempty"`

	re *regexp.Regexp
	// rePre 正则预过滤字面量（小写）：先做 strings.Contains 预筛，命中才跑正则。
	// 预筛是命中超集（小写正文包含任何原文子串的小写形式），不会漏。
	rePre string
}

// RuleSet 规则集（内置默认 + 可从控制器同步的字节流加载）。
type RuleSet struct {
	Version   int          `json:"version"`
	UpdatedAt string       `json:"updatedAt"`
	Rules     []*MatchRule `json:"rules"`

	indexOnce sync.Once
	idx       *ruleIndex
}

// DefaultRules 返回内置规则集（单例，已预编译正则）。
func DefaultRules() (*RuleSet, error) {
	raw, err := rulesFS.ReadFile("rules.json")
	if err != nil {
		return nil, fmt.Errorf("webfingerprint: 读取 rules.json 失败: %w", err)
	}
	return LoadRuleSetFromBytes(raw)
}

// LoadRuleSetFromBytes 从 JSON 字节构建规则集（控制器下发/节点缓存文件共用）。
func LoadRuleSetFromBytes(raw []byte) (*RuleSet, error) {
	var rs RuleSet
	if err := json.Unmarshal(raw, &rs); err != nil {
		return nil, fmt.Errorf("webfingerprint: 解析 rules.json 失败: %w", err)
	}
	if err := rs.compile(); err != nil {
		return nil, err
	}
	return &rs, nil
}

// MustRules 测试/内置场景使用。
func MustRules() *RuleSet {
	rs, err := DefaultRules()
	if err != nil {
		panic(err)
	}
	return rs
}

// DefaultRulesRaw 内置规则 JSON 原文（控制器种子导入用）。
func DefaultRulesRaw() ([]byte, error) { return rulesFS.ReadFile("rules.json") }

// validDims 允许的技术维度（2026-10-23 扩容：os/waf/cdn/device）。
var validDims = map[string]bool{
	"lang": true, "app": true, "server": true,
	"os": true, "waf": true, "cdn": true, "device": true,
}

// validSources 允许的证据来源。
var validSources = map[string]bool{
	"header": true, "cookie": true, "body": true, "title": true,
	"url": true, "favicon": true, "response": true,
}

// validMatches 允许的匹配方式。
var validMatches = map[string]bool{
	"contains": true, "contains_any": true, "regex": true, "prefix": true,
	"suffix": true, "equals": true, "exists": true, "hash": true,
	"md5": true, "not_contains": true,
}

var reMD5Hex = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (rs *RuleSet) compile() error {
	ids := make(map[string]bool, len(rs.Rules))
	for _, r := range rs.Rules {
		if r == nil {
			return fmt.Errorf("webfingerprint: rules.json 存在空规则")
		}
		r.ID = strings.TrimSpace(r.ID)
		r.Dim = strings.ToLower(strings.TrimSpace(r.Dim))
		r.Tech = strings.ToLower(strings.TrimSpace(r.Tech))
		r.Source = strings.ToLower(strings.TrimSpace(r.Source))
		r.Match = strings.ToLower(strings.TrimSpace(r.Match))
		if r.ID == "" {
			return fmt.Errorf("webfingerprint: 规则缺少 id")
		}
		if ids[r.ID] {
			return fmt.Errorf("webfingerprint: 规则 id 重复: %s", r.ID)
		}
		ids[r.ID] = true
		if !validDims[r.Dim] {
			return fmt.Errorf("webfingerprint: 规则 %s 的 dim=%q 非法", r.ID, r.Dim)
		}
		if !validSources[r.Source] {
			return fmt.Errorf("webfingerprint: 规则 %s 的 source=%q 非法", r.ID, r.Source)
		}
		if !validMatches[r.Match] {
			return fmt.Errorf("webfingerprint: 规则 %s 的 match=%q 非法", r.ID, r.Match)
		}
		if r.Weight <= 0 {
			return fmt.Errorf("webfingerprint: 规则 %s 的 weight 必须大于 0", r.ID)
		}
		if r.Match == "regex" {
			re, err := regexp.Compile(r.Value)
			if err != nil {
				return fmt.Errorf("webfingerprint: 规则 %s 正则非法: %w", r.ID, err)
			}
			r.re = re
			r.rePre = regexPrefilter(r.Value)
		}
		if r.Match == "md5" && !reMD5Hex.MatchString(strings.ToLower(r.Value)) {
			return fmt.Errorf("webfingerprint: 规则 %s 的 md5 值非法", r.ID)
		}
		if r.Match == "not_contains" {
			// 独立 not_contains 无意义（除该值外全部命中）；只允许出现在 AND 组内
			return fmt.Errorf("webfingerprint: 规则 %s 的 not_contains 只能出现在 all 组内", r.ID)
		}
		if r.Match == "contains_any" && len(r.Values) == 0 && r.Value != "" {
			r.Values = strings.Split(r.Value, "\n")
		}
		if len(r.All) > 0 {
			if r.Match != "contains" && r.Match != "regex" {
				return fmt.Errorf("webfingerprint: 规则 %s 的 all 组要求 match=contains/regex", r.ID)
			}
			for i := range r.All {
				sub := &r.All[i]
				sub.Source = strings.ToLower(strings.TrimSpace(sub.Source))
				sub.Match = strings.ToLower(strings.TrimSpace(sub.Match))
				if !validSources[sub.Source] {
					return fmt.Errorf("webfingerprint: 规则 %s all[%d] source=%q 非法", r.ID, i, sub.Source)
				}
				if sub.Match != "contains" && sub.Match != "regex" && sub.Match != "not_contains" && sub.Match != "contains_any" {
					return fmt.Errorf("webfingerprint: 规则 %s all[%d] match=%q 非法", r.ID, i, sub.Match)
				}
				if sub.Match == "regex" {
					re, err := regexp.Compile(sub.Value)
					if err != nil {
						return fmt.Errorf("webfingerprint: 规则 %s all[%d] 正则非法: %w", r.ID, i, err)
					}
					sub.re = re
					sub.rePre = regexPrefilter(sub.Value)
				}
				if sub.Match == "contains_any" && len(sub.Values) == 0 && sub.Value != "" {
					sub.Values = strings.Split(sub.Value, "\n")
				}
			}
		}
		if r.Path != "" && !strings.HasPrefix(r.Path, "/") {
			return fmt.Errorf("webfingerprint: 规则 %s 的 path=%q 必须以 / 开头", r.ID, r.Path)
		}
	}
	return nil
}

// reFlagsStrip 去掉正则开头的内联 flag（(?i) 等），便于提取字面量。
var reFlagsStrip = regexp.MustCompile(`^\(\?[a-zA-Z]+\)`)

// regexMetachars 正则元字符集合。
const regexMetachars = ".*+?()[]{}|^$"

// regexPrefilter 从正则里提取一个"必然出现"的字面量（小写）作为预过滤。
// 提取不到（长度 <3 或全是元字符/字符类）返回空串——该正则退回直接求值。
// 语义保证：若正则命中原文，则原文必含该字面量，故小写正文必含其小写形式（预筛不漏）。
//
// 关键约束——交替（|）破坏"必然出现"性质：`(a|b)c` 里 c 才是必然的，a/b 不是。
// 实现：两遍扫描。第一遍算出每个分组内是否有直接层级的 `|`；第二遍提取字面量段，
// 只有当前所有活跃帧（含顶层）都无交替时，该段才可用。
// 另处理：(?: / (?i) 等组前缀语法不产生字面量；[...] 字符类内容整段跳过。
func regexPrefilter(pattern string) string {
	p := reFlagsStrip.ReplaceAllString(pattern, "")

	type frame struct{ hasPipe bool }
	// —— 第一遍：分组配对与各帧 pipe 标记 ——
	stack := make([]*frame, 0, 4)
	base := &frame{}
	cur := base
	inClass := false
	spans := map[int]*frame{} // '(' 下标 -> 帧
	closeFrame := map[int]*frame{} // ')' 下标 -> 帧
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\':
			i++
		case inClass:
			if c == ']' {
				inClass = false
			}
		case c == '[':
			inClass = true
		case c == '(':
			f := &frame{}
			spans[i] = f
			// 跳过组前缀：(?:  (?=  (?!  (?<=  (?<!  (?i)  (?P<name>  (?<name>
			if i+1 < len(p) && p[i+1] == '?' {
				j := i + 2
				for j < len(p) {
					ch := p[j]
					if ch == ':' || ch == '=' || ch == '!' || ch == '>' || ch == ')' {
						j++
						break
					}
					j++
				}
				i = j - 1
			}
			stack = append(stack, f)
			cur = f
		case c == ')':
			if len(stack) > 0 {
				f := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				closeFrame[i] = f
				if len(stack) > 0 {
					cur = stack[len(stack)-1]
				} else {
					cur = base
				}
			}
		case c == '|':
			cur.hasPipe = true
		}
	}

	// —— 第二遍：提取字面量 ——
	run := make([]rune, 0, 16)
	best := ""
	flush := func() {
		if len(run) > len(best) {
			best = string(run)
		}
		run = run[:0]
	}
	usable := func() bool {
		if base.hasPipe {
			return false
		}
		for _, f := range stack {
			if f.hasPipe {
				return false
			}
		}
		return true
	}
	inClass = false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\':
			if i+1 < len(p) {
				next := p[i+1]
				// 字符类简写（\d \w \s 等）不是字面量，截断
				if strings.ContainsRune("dDwWsSbB", rune(next)) {
					flush()
				} else if !inClass && usable() {
					run = append(run, rune(next))
				} else {
					flush()
				}
				i++
			} else {
				flush()
			}
		case inClass:
			if c == ']' {
				inClass = false
			}
		case c == '[':
			flush()
			inClass = true
		case c == '(':
			flush()
			if f, ok := spans[i]; ok {
				stack = append(stack, f)
			}
			// 跳过组前缀（与第一遍同款）：(?:  (?=  (?!  (?<=  (?<!  (?i)  (?P<name>  (?<name>
			if i+1 < len(p) && p[i+1] == '?' {
				j := i + 2
				for j < len(p) {
					ch := p[j]
					if ch == ':' || ch == '=' || ch == '!' || ch == '>' || ch == ')' {
						j++
						break
					}
					j++
				}
				i = j - 1
			}
		case c == ')':
			flush()
			if f, ok := closeFrame[i]; ok {
				// 弹栈到该帧
				for len(stack) > 0 && stack[len(stack)-1] != f {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
		case c == '|':
			flush()
		case strings.IndexByte(regexMetachars, c) >= 0:
			flush()
		default:
			if usable() {
				run = append(run, rune(c))
			} else {
				flush()
			}
		}
	}
	flush()
	best = strings.TrimSpace(best)
	if len([]rune(best)) < 3 {
		return ""
	}
	return strings.ToLower(best)
}

func (r *MatchRule) matchString(s string) bool {
	switch r.Match {
	case "exists":
		return strings.TrimSpace(s) != ""
	case "contains":
		return strings.Contains(strings.ToLower(s), strings.ToLower(r.Value))
	case "contains_any":
		ls := strings.ToLower(s)
		for _, v := range r.Values {
			v = strings.TrimSpace(v)
			if v != "" && strings.Contains(ls, strings.ToLower(v)) {
				return true
			}
		}
		return false
	case "not_contains":
		return !strings.Contains(strings.ToLower(s), strings.ToLower(r.Value))
	case "prefix":
		return strings.HasPrefix(strings.ToLower(s), strings.ToLower(r.Value))
	case "suffix":
		return strings.HasSuffix(strings.ToLower(s), strings.ToLower(r.Value))
	case "equals":
		return strings.EqualFold(strings.TrimSpace(s), strings.TrimSpace(r.Value))
	case "regex":
		if r.re == nil {
			return false
		}
		if r.rePre != "" && !strings.Contains(strings.ToLower(s), r.rePre) {
			return false
		}
		return r.re.MatchString(s)
	default:
		return false
	}
}

// matchStringSub AND 组子条件求值（无 md5/hash；md5 只做整规则级）。
func (r *MatchRule) matchStringSub(s string) bool { return r.matchString(s) }

// index 惰性构建匹配索引（AC 自动机 + 直评清单）。
func (rs *RuleSet) index() *ruleIndex {
	rs.indexOnce.Do(func() { rs.idx = buildRuleIndex(rs) })
	return rs.idx
}
