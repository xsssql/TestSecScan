// Package knowledge 内嵌小型安全分类知识包（2026-12-19 新增，借鉴 ARTEX knowledge/）。
//
// 内容：MITRE CWE（956 条）与 OWASP WSTG（133 条），只读、不联网、不是语料。
// 数据文件 data/cwe.json、data/wstg.json 由官方来源生成，保留各自许可证
// （CWE：MITRE CWE Terms of Use；WSTG：CC-BY-SA-4.0），见 NOTICE 与 licenses/。
// 描述为构建时截断的短文本，全文见条目的 URL。更新数据时整文件替换即可。
package knowledge

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed data/cwe.json data/wstg.json
var dataFS embed.FS

// Entry 一条分类记录
type Entry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    []string `json:"category,omitempty"`
	Status      string   `json:"status,omitempty"`
	Description string   `json:"description,omitempty"`
	Truncated   bool     `json:"truncated,omitempty"`
	URL         string   `json:"url,omitempty"`
}

// Limit 单次查询返回条数上限
const Limit = 20

type source struct {
	info    SourceInfo
	entries []Entry
	byID    map[string]int
}

// SourceInfo 内嵌来源的元信息
type SourceInfo struct {
	Source      string `json:"source"`
	Title       string `json:"title"`
	License     string `json:"license"`
	LicenseURL  string `json:"license_url"`
	SourceURL   string `json:"source_url"`
	RetrievedAt string `json:"retrieved_at"`
	Entries     int    `json:"entries"`
}

// Pack 已加载的知识包
type Pack struct {
	sources map[string]*source
	names   []string
}

var (
	once    sync.Once
	pack    *Pack
	packErr error
)

// Default 返回内嵌知识包（只加载一次）
func Default() (*Pack, error) {
	once.Do(func() { pack, packErr = Load() })
	return pack, packErr
}

// Load 解析内嵌数据（导出供测试使用）
func Load() (*Pack, error) {
	p := &Pack{sources: map[string]*source{}}
	for _, name := range []string{"cwe", "wstg"} {
		raw, err := dataFS.ReadFile("data/" + name + ".json")
		if err != nil {
			return nil, fmt.Errorf("knowledge: read %s: %w", name, err)
		}
		var file struct {
			Source      string  `json:"source"`
			Title       string  `json:"title"`
			License     string  `json:"license"`
			LicenseURL  string  `json:"license_url"`
			SourceURL   string  `json:"source_url"`
			RetrievedAt string  `json:"retrieved_at"`
			Entries     []Entry `json:"entries"`
		}
		if err := json.Unmarshal(raw, &file); err != nil {
			return nil, fmt.Errorf("knowledge: parse %s: %w", name, err)
		}
		if file.Source != name || len(file.Entries) == 0 {
			return nil, fmt.Errorf("knowledge: %s.json 声明为 %q、共 %d 条", name, file.Source, len(file.Entries))
		}
		s := &source{
			info: SourceInfo{file.Source, file.Title, file.License, file.LicenseURL, file.SourceURL, file.RetrievedAt, len(file.Entries)},
			byID: make(map[string]int, len(file.Entries)),
		}
		for i, e := range file.Entries {
			id := strings.ToUpper(strings.TrimSpace(e.ID))
			if id == "" || strings.TrimSpace(e.Name) == "" {
				return nil, fmt.Errorf("knowledge: %s 第 %d 条缺 id 或 name", name, i)
			}
			if _, dup := s.byID[id]; dup {
				return nil, fmt.Errorf("knowledge: %s 重复 id %s", name, id)
			}
			s.byID[id] = i
		}
		s.entries = file.Entries
		p.sources[name] = s
		p.names = append(p.names, name)
	}
	return p, nil
}

// Sources 返回各来源元信息（顺序固定：cwe、wstg）
func (p *Pack) Sources() []SourceInfo {
	out := make([]SourceInfo, 0, len(p.names))
	for _, n := range p.names {
		out = append(out, p.sources[n].info)
	}
	return out
}

// Has 判断某来源下是否存在该 ID（大小写不敏感；source 为空时两个来源都查）
func (p *Pack) Has(source, id string) bool {
	id = strings.ToUpper(strings.TrimSpace(id))
	if isDigits(id) {
		id = "CWE-" + id // 纯数字按 CWE 编号理解
	}
	if source == "" {
		for _, n := range p.names {
			if _, ok := p.sources[n].byID[id]; ok {
				return true
			}
		}
		return false
	}
	s, ok := p.sources[strings.ToLower(strings.TrimSpace(source))]
	if !ok {
		return false
	}
	_, ok = s.byID[id]
	return ok
}

// Lookup 按 ID 或关键词查询。source 取 cwe / wstg / 空（全部）；limit≤0 用默认，>Limit 截到 Limit。
// ID 精确命中排在最前；关键词对 ID / 名称 / 描述做不区分大小写的子串匹配，名称命中优先。
func (p *Pack) Lookup(source, query string, limit int) []Entry {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	if limit <= 0 || limit > Limit {
		limit = Limit
	}
	names := p.names
	if source = strings.ToLower(strings.TrimSpace(source)); source != "" {
		if _, ok := p.sources[source]; !ok {
			return nil
		}
		names = []string{source}
	}
	type hit struct {
		e     Entry
		rank  int
		order int
	}
	var hits []hit
	order := 0
	q := strings.ToLower(query)
	qNorm := strings.ToUpper(strings.TrimPrefix(q, "cwe-"))
	for _, n := range names {
		s := p.sources[n]
		if i, ok := s.byID[strings.ToUpper(query)]; ok {
			hits = append(hits, hit{s.entries[i], 0, order})
			order++
		}
		for _, e := range s.entries {
			id := strings.ToUpper(strings.TrimSpace(e.ID))
			if id == strings.ToUpper(query) {
				continue
			}
			// 纯数字查询按 CWE 编号匹配（"89" → CWE-89）
			if n == "cwe" && isDigits(q) && strings.TrimPrefix(id, "CWE-") == q {
				hits = append(hits, hit{e, 0, order})
				order++
				continue
			}
			rank := 0
			switch {
			case strings.Contains(strings.ToLower(e.Name), q):
				rank = 1
			case strings.Contains(strings.ToLower(e.Description), q):
				rank = 2
			case len([]rune(q)) >= 3 && !isDigits(qNorm) && strings.HasPrefix(id, qNorm):
				// ID 前缀匹配（"wstg-athn"）；纯数字不做子串匹配，避免 "89" 命中 CWE-289
				rank = 3
			default:
				continue
			}
			hits = append(hits, hit{e, rank, order})
			order++
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return hits[i].order < hits[j].order
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]Entry, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.e)
	}
	return out
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
