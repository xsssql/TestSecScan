package webfingerprint

// ac.go —— Aho-Corasick 多模式字面量匹配器（2026-10-23 指纹库扩容配套）。
//
// 背景：合并后的内置库有 2 万+ 条 contains 规则，逐条对正文做 strings.Contains
// 是 O(规则数 × 正文长度)，单样本要扫数 GB，不可接受。AC 自动机把全部字面量
// 压进一次 O(正文长度) 的扫描，命中后再只对命中的候选规则做精确校验。
//
// 使用约定：全部模式按**小写**入 automaton，匹配文本也先转小写（contains 语义）。
// 构建一次、只读使用（并发安全）。

import "sort"

type acNode struct {
	next    map[byte]int
	fail    int
	pattern []int // 以此节点结尾的模式索引（可能多个，含后缀重叠）
}

type acMatcher struct {
	nodes    []acNode
	patterns []string
}

func newACMatcher() *acMatcher {
	return &acMatcher{nodes: []acNode{{next: map[byte]int{}}}}
}

func (m *acMatcher) add(pattern string) int {
	idx := len(m.patterns)
	m.patterns = append(m.patterns, pattern)
	cur := 0
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		nxt, ok := m.nodes[cur].next[c]
		if !ok {
			nxt = len(m.nodes)
			m.nodes = append(m.nodes, acNode{next: map[byte]int{}})
			m.nodes[cur].next[c] = nxt
		}
		cur = nxt
	}
	m.nodes[cur].pattern = append(m.nodes[cur].pattern, idx)
	return idx
}

// childEdges 返回某节点的全部子边（按字符序，保证构建确定性）。
func (m *acMatcher) childEdges(node int) ([]byte, []int) {
	keys := make([]byte, 0, len(m.nodes[node].next))
	for c := range m.nodes[node].next {
		keys = append(keys, c)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	targets := make([]int, len(keys))
	for i, k := range keys {
		targets[i] = m.nodes[node].next[k]
	}
	return keys, targets
}

// build 用 BFS 构造 fail 指针与输出合并。
func (m *acMatcher) build() {
	queue := make([]int, 0, 64)
	// 深度 1 的 fail 都指向根
	_, roots := m.childEdges(0)
	queue = append(queue, roots...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		chars, targets := m.childEdges(cur)
		for i, nxt := range targets {
			c := chars[i]
			queue = append(queue, nxt)
			// fail：沿 cur.fail 链找同字符转移
			f := m.nodes[cur].fail
			for {
				if target, ok := m.nodes[f].next[c]; ok && target != nxt {
					m.nodes[nxt].fail = target
					break
				}
				if f == 0 {
					m.nodes[nxt].fail = 0
					break
				}
				f = m.nodes[f].fail
			}
			// 输出合并：把 fail 节点的模式并进来（BFS 序保证 fail 节点先处理完）
			if f := m.nodes[nxt].fail; f != 0 && len(m.nodes[f].pattern) > 0 {
				m.nodes[nxt].pattern = append(m.nodes[nxt].pattern, m.nodes[f].pattern...)
			}
		}
	}
}

// find 一次扫描，对每个命中的模式索引回调 sink。
func (m *acMatcher) find(text string, sink func(patternIdx int)) {
	cur := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		for {
			if nxt, ok := m.nodes[cur].next[c]; ok {
				cur = nxt
				break
			}
			if cur == 0 {
				break
			}
			cur = m.nodes[cur].fail
		}
		if len(m.nodes[cur].pattern) > 0 {
			for _, p := range m.nodes[cur].pattern {
				sink(p)
			}
		}
	}
}
