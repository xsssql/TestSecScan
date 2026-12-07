package webfingerprint

// index.go —— 规则匹配索引（2026-10-23 指纹库扩容配套）。
//
// 2 万+ 规则逐条 strings.Contains 不可接受，索引按三个手段把每个样本的匹配
// 降到近似线性：
//   1. Aho-Corasick：全部 contains/contains_any 字面量 + AND 组子条件字面量 +
//      正则预过滤字面量，一次扫描命中候选；
//   2. 正则预过滤：正则提取必然出现的字面量（regexPrefilter），AC 命中才跑正则；
//   3. 无字面量可用的小集合（exists/prefix/suffix/equals/hash、无预过滤正则）直评。
//
// md5 / 带 Path 的探测规则不进被动索引（由独立指纹任务的主动探测链路求值）。

import (
	"strings"
)

type acTagKind byte

const (
	tagLiteral acTagKind = iota // contains/contains_any 字面量：命中即视为该（子）条件成立
	tagPrefilter                // 正则预过滤：命中只是候选，仍需完整正则求值
)

type acTag struct {
	rule int
	sub  int // -1 = 单规则；>=0 = All 组子条件
	kind acTagKind
}

type ruleIndex struct {
	acs    map[string]*acMatcher // source -> AC
	tags   map[string][]acTag    // source -> 模式标签（与 add 顺序一致）
	direct map[string][]int      // source -> 必定求值的单规则下标
	groups []int                 // 含 All 的规则下标
	groupSubLiterals [][]int     // groups[i] -> 每个子条件的字面量模式号（-1=无字面量）
}

// buildRuleIndex 构建索引。Path/md5 规则不进索引。
func buildRuleIndex(rs *RuleSet) *ruleIndex {
	idx := &ruleIndex{
		acs:    map[string]*acMatcher{},
		tags:   map[string][]acTag{},
		direct: map[string][]int{},
	}
	addPattern := func(source, pattern string, tag acTag) int {
		m, ok := idx.acs[source]
		if !ok {
			m = newACMatcher()
			idx.acs[source] = m
			idx.tags[source] = nil
		}
		m.add(pattern)
		idx.tags[source] = append(idx.tags[source], tag)
		return len(idx.tags[source]) - 1
	}
	for i, r := range rs.Rules {
		if r.Match == "md5" || r.Path != "" {
			continue // 主动探测规则，被动画像不参与
		}
		if len(r.All) > 0 {
			idx.groups = append(idx.groups, i)
			lits := make([]int, len(r.All))
			for j := range r.All {
				sub := &r.All[j]
				lits[j] = -1
				switch sub.Match {
				case "contains", "contains_any":
					for _, v := range subLiterals(sub) {
						lits[j] = addPattern(sub.Source, strings.ToLower(v), acTag{rule: i, sub: j, kind: tagLiteral})
					}
				case "regex":
					if sub.rePre != "" {
						lits[j] = addPattern(sub.Source, sub.rePre, acTag{rule: i, sub: j, kind: tagPrefilter})
					}
				}
				// not_contains / 无字面量正则：不进 AC（组级直评兜底）
			}
			idx.groupSubLiterals = append(idx.groupSubLiterals, lits)
			continue
		}
		switch r.Match {
		case "contains", "contains_any":
			for _, v := range ruleLiterals(r) {
				addPattern(r.Source, strings.ToLower(v), acTag{rule: i, sub: -1, kind: tagLiteral})
			}
		case "regex":
			if r.rePre != "" {
				addPattern(r.Source, r.rePre, acTag{rule: i, sub: -1, kind: tagPrefilter})
			} else {
				idx.direct[r.Source] = append(idx.direct[r.Source], i)
			}
		case "exists", "prefix", "suffix", "equals", "hash":
			idx.direct[r.Source] = append(idx.direct[r.Source], i)
		}
	}
	for _, m := range idx.acs {
		m.build()
	}
	return idx
}

// ruleLiterals 单规则的 AC 字面量（contains 一条；contains_any 每值一条）。
func ruleLiterals(r *MatchRule) []string {
	if r.Match == "contains" {
		return []string{r.Value}
	}
	return r.Values
}

// subLiterals 子条件的 AC 字面量。
func subLiterals(s *MatchRule) []string {
	if s.Match == "contains" || s.Match == "not_contains" {
		return []string{s.Value}
	}
	return s.Values
}

// sourceTexts 计算一个样本在各来源上的匹配文本（source=原文，另给小写副本由调用方生成）。
func sourceTexts(s *Sample, hdr map[string][]string, body, cookies string) map[string]string {
	// response = 状态行/响应头原文 + 正文（kscan Response= 语义）
	resp := s.HeaderText
	if resp != "" && !strings.HasSuffix(resp, "\n") {
		resp += "\n"
	}
	resp += body
	return map[string]string{
		"header":   joinHeaderText(hdr),
		"cookie":   cookies,
		"body":     body,
		"title":    s.Title,
		"url":      s.URL,
		"response": resp,
	}
}

// joinHeaderText 与 ruleMatchSample 的全头拼接保持同格式（k: v\n）。
func joinHeaderText(hdr map[string][]string) string {
	if len(hdr) == 0 {
		return ""
	}
	keys := make([]string, 0, len(hdr))
	for k := range hdr {
		keys = append(keys, k)
	}
	// parseHeaderText 保序解析，这里按出现顺序拼接（map 无序，拼接结果仅用于 contains 匹配，顺序不影响命中）
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteString(": ")
		sb.WriteString(strings.Join(hdr[k], ", "))
		sb.WriteString("\n")
	}
	return sb.String()
}
