package webfingerprint

import (
	"fmt"
	"sort"
	"strings"
)

const (
	maxBodyScanBytes   = 512 * 1024
	maxEvidenceSnippet = 160
	confirmStrongScore = 80
	confirmMultiScore  = 100
)

// BuildProfile 从若干响应快照构建站点画像（纯被动，不发请求）。
//
// 同一规则在同一画像内只计一次分（避免同域名多个页面重复累加把弱证据抬成强证据）；
// 不同 URL 的证据会记录到 Score.Sources，便于排障。
//
// 2026-10-23 扩容：规则库达 2.7 万条后逐条匹配不可行，改为索引驱动
// （AC 字面量自动机 + 正则预过滤 + 小集合直评，见 index.go）；
// 带 Path / match=md5 的主动探测规则不参与被动画像（由独立指纹任务的探测链路求值）。
func BuildProfile(domain string, samples []Sample, rules *RuleSet, vocab *Vocab) *Profile {
	if vocab == nil {
		vocab = MustVocab()
	}
	if rules == nil {
		rules = MustRules()
	}
	p := newProfile(strings.TrimSpace(domain))
	p.SampleCount = len(samples)

	seenRules := make(map[string]map[string]bool) // dim|tech -> ruleID
	htmlSamples := 0
	idx := rules.index()
	for _, s := range samples {
		hdr := parseHeaderText(s.HeaderText)
		reqHdr := parseHeaderText(s.RequestHeaderText)
		cookies := collectCookies(reqHdr, hdr)
		body := string(s.Body)
		if len(body) > maxBodyScanBytes {
			body = body[:maxBodyScanBytes]
		}
		if isHTMLContentType(s.ContentType) && len(s.Body) > 0 {
			htmlSamples++
		}
		scanBody := body
		if isBinaryContentType(s.ContentType) {
			scanBody = ""
		}

		// —— 1. 生成候选规则集合 ——
		candidate := make(map[int]bool)
		texts := sourceTexts(&s, hdr, scanBody, cookies)
		for source, text := range texts {
			if text == "" {
				continue
			}
			m, ok := idx.acs[source]
			if !ok {
				continue
			}
			tags := idx.tags[source]
			m.find(strings.ToLower(text), func(pi int) {
				tag := tags[pi]
				candidate[tag.rule] = true
			})
		}
		for source, list := range idx.direct {
			if texts[source] == "" {
				continue
			}
			for _, ri := range list {
				candidate[ri] = true
			}
		}
		for ri, r := range rules.Rules {
			if r.Source == "favicon" {
				candidate[ri] = true
			}
		}

		// —— 2. 求值候选 ——
		var faviconHashOnce string
		for ri := range candidate {
			r := rules.Rules[ri]
			key := r.Dim + "|" + r.Tech
			if seenRules[key] == nil {
				seenRules[key] = make(map[string]bool)
			}
			if seenRules[key][r.ID] {
				continue
			}
			var ok bool
			var snippet string
			switch {
			case len(r.All) > 0:
				ok, snippet = ruleMatchGroup(r, &s, hdr, scanBody, cookies)
			case r.Source == "favicon":
				if r.Match != "hash" || !faviconTarget(&s) {
					continue
				}
				if faviconHashOnce == "" {
					faviconHashOnce = FaviconHash(s.Body)
				}
				ok, snippet = faviconRuleMatch(r, faviconHashOnce)
			default:
				ok, snippet = ruleMatchSample(r, &s, hdr, scanBody, cookies)
			}
			if !ok {
				continue
			}
			seenRules[key][r.ID] = true
			tech := vocab.NormalizeTech(r.Tech)
			if tech == "" {
				continue
			}
			addScore(p, r.Dim, tech, r, s.URL, snippet)
		}
	}

	applyImplications(p, vocab)
	finalizeProfile(p, htmlSamples)
	return p
}

func addScore(p *Profile, dim, tech string, r *MatchRule, sourceURL, snippet string) {
	var target map[string]*Score
	switch dim {
	case "lang":
		target = p.Lang
	case "app":
		target = p.Apps
	case "server":
		target = p.Servers
	case "os":
		target = p.Oses
	case "waf":
		target = p.Wafs
	case "cdn":
		target = p.Cdns
	case "device":
		target = p.Devices
	default:
		return
	}
	sc := scoreOf(target, tech)
	sc.Value += r.Weight
	sc.Rules = appendUnique(sc.Rules, r.ID)
	sc.Sources = appendUnique(sc.Sources, sourceURL)
	p.Evidence = append(p.Evidence, Evidence{
		RuleID: r.ID, Tech: tech, Dim: dim, Source: r.Source,
		Matched: truncateSnippet(snippet), URL: sourceURL, Weight: r.Weight,
	})
}

// ruleMatchGroup AND 组求值：子条件必须全部命中（子条件支持 header/body/title/url/cookie/response 文本）。
func ruleMatchGroup(r *MatchRule, s *Sample, hdr map[string][]string, body, cookies string) (bool, string) {
	for j := range r.All {
		sub := &r.All[j]
		text := subSourceText(sub.Source, s, hdr, body, cookies)
		if !sub.matchStringSub(text) {
			return false, ""
		}
	}
	// 取第一个子条件的命中上下文作为证据片段
	first := &r.All[0]
	return true, truncateSnippet(subSourceText(first.Source, s, hdr, body, cookies))
}

// subSourceText 取子条件来源对应的匹配文本。
func subSourceText(source string, s *Sample, hdr map[string][]string, body, cookies string) string {
	switch source {
	case "header":
		return joinHeaderText(hdr)
	case "cookie":
		return cookies
	case "body":
		return body
	case "title":
		return s.Title
	case "url":
		return s.URL
	case "response":
		resp := s.HeaderText
		if resp != "" && !strings.HasSuffix(resp, "\n") {
			resp += "\n"
		}
		return resp + body
	default:
		return ""
	}
}

// applyImplications 把技术父子关系/语言归属补齐：
//   - woocommerce → wordpress → php
//   - spring-boot → spring → java
//   - tomcat/weblogic/jboss → java
//   - php → apache/nginx/iis（2026-10-24：语言→候选服务器，见 lang→server 种子数据）
//
// 只补父级，不反向补子级（识别出 spring 不代表一定是 spring-boot）；
// 语言→服务器是"候选"关系（php 站点可能跑 apache/nginx/iis，绝不可能跑 tomcat），
// 推导出的服务器带 implied 标记、不传播置信度（不算 Confirmed）——Decide 的服务器
// 匹配口径不受影响，链路视图与后续按候选启停 POC 的策略消费它。
// app/server→语言则是确定推导（WordPress 必是 PHP），照常传播置信度参与确认。
func applyImplications(p *Profile, vocab *Vocab) {
	for round := 0; round < 8; round++ {
		changed := false
		changed = applyImplicationsFrom(p, vocab, p.Apps, true) || changed
		changed = applyImplicationsFrom(p, vocab, p.Servers, true) || changed
		changed = applyImplicationsFrom(p, vocab, p.Lang, false) || changed
		changed = applyImplicationsFrom(p, vocab, p.Oses, true) || changed
		changed = applyImplicationsFrom(p, vocab, p.Wafs, true) || changed
		changed = applyImplicationsFrom(p, vocab, p.Cdns, true) || changed
		changed = applyImplicationsFrom(p, vocab, p.Devices, true) || changed
		if !changed {
			return
		}
	}
}

// propagateValue：true = 确定推导（app→lang / server→lang 等），置信度随来源传播参与确认；
// 语言→服务器候选边（php→apache）无论从哪个维度出发都不传播（candidates 集合标注），
// 候选服务器只有推导证据时绝不能过确认阈值（见 applyImplications 注释）。
func applyImplicationsFrom(p *Profile, vocab *Vocab, src map[string]*Score, propagateValue bool) bool {
	changed := false
	keys := make([]string, 0, len(src))
	for k := range src {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, tech := range keys {
		sc := src[tech]
		if sc == nil {
			continue
		}
		closure, candidates := vocab.ImpliesClosureDetail([]string{tech})
		for _, imp := range closure[1:] {
			if vocab.IsLang(imp) {
				if addImpliedScore(p.Lang, imp, sc, "implied:"+tech, !candidates[imp]) {
					changed = true
				}
				continue
			}
			def, ok := vocab.LookupTech(imp)
			if !ok {
				continue
			}
			var target map[string]*Score
			switch def.Category {
			case "app":
				target = p.Apps
			case "server":
				target = p.Servers
			case "os":
				target = p.Oses
			case "waf":
				target = p.Wafs
			case "cdn":
				target = p.Cdns
			case "device":
				target = p.Devices
			default:
				continue
			}
			if addImpliedScore(target, def.ID, sc, "implied:"+tech, propagateValue && !candidates[imp]) {
				changed = true
			}
		}
	}
	return changed
}

// addImpliedScore 登记一条推导证据。propagateValue=false（候选推导，lang→server）时
// 只记规则标记不抬 Value——候选服务器绝不能凭推导过确认阈值（否则 Decide 把候选当
// 确认做 tech-match，实测 WordPress 站会把 Apache POC 判为匹配）。
func addImpliedScore(target map[string]*Score, tech string, from *Score, ruleID string, propagateValue bool) bool {
	sc := scoreOf(target, tech)
	changed := false
	if !containsString(sc.Rules, ruleID) {
		sc.Rules = append(sc.Rules, ruleID)
		changed = true
	}
	if propagateValue && from != nil && from.Value > sc.Value {
		sc.Value = from.Value
		changed = true
	}
	if from != nil && len(from.Sources) > 0 && !containsString(sc.Sources, from.Sources[0]) {
		sc.Sources = append(sc.Sources, from.Sources[0])
	}
	return changed
}

func finalizeProfile(p *Profile, htmlSamples int) {
	p.Full = p.SampleCount >= 1 && (htmlSamples >= 1 || p.SampleCount >= 2)
	allMaps := []map[string]*Score{p.Lang, p.Apps, p.Servers, p.Oses, p.Wafs, p.Cdns, p.Devices}
	for _, m := range allMaps {
		for _, sc := range m {
			if sc == nil {
				continue
			}
			// 只数**直发规则**（"implied:" 前缀是链路推导）——候选服务器（php→apache）
			// 只有推导证据时绝不能算"已确认"（2026-10-24 lang→server 候选上线后必须区分）。
			uniq := make(map[string]bool, len(sc.Rules))
			for _, r := range sc.Rules {
				if strings.HasPrefix(r, "implied:") {
					continue
				}
				uniq[r] = true
			}
			sc.Confirmed = sc.Value >= confirmStrongScore || (len(uniq) >= 2 && sc.Value >= confirmMultiScore)
		}
	}
	p.Coverage = fmt.Sprintf("passive(%d)", p.SampleCount)
	// 激进负证据：完整采样后完全没有 PHP/ASP/ASPX 的任何证据，才把它们放入 ExcludedLangs。
	// 默认策略 NegativeStrong 不会用到 ExcludedLangs；只有显式开 Aggressive 才参与 Skip。
	if p.Full {
		for _, lang := range []string{"php", "asp", "aspx"} {
			if _, ok := p.Lang[lang]; !ok {
				p.ExcludedLangs[lang] = true
			}
		}
	}
}

func ruleMatchSample(r *MatchRule, s *Sample, hdr map[string][]string, body, cookies string) (bool, string) {
	switch r.Source {
	case "header":
		if r.Header != "" {
			vals, ok := hdr[strings.ToLower(strings.TrimSpace(r.Header))]
			if !ok || len(vals) == 0 {
				return false, ""
			}
			if r.Match == "exists" {
				return true, strings.Join(vals, "; ")
			}
			for _, v := range vals {
				if r.matchString(v) {
					return true, strings.Join(vals, "; ")
				}
			}
			return false, ""
		}
		var sb strings.Builder
		for k, vs := range hdr {
			sb.WriteString(k)
			sb.WriteString(": ")
			sb.WriteString(strings.Join(vs, ", "))
			sb.WriteString("\n")
		}
		if r.matchString(sb.String()) {
			return true, sb.String()
		}
		return false, ""
	case "cookie":
		if r.matchString(cookies) {
			return true, cookies
		}
		return false, ""
	case "body":
		if r.matchString(body) {
			return true, snippetAround(body, r)
		}
		return false, ""
	case "title":
		if r.matchString(s.Title) {
			return true, s.Title
		}
		return false, ""
	case "url":
		if r.matchString(s.URL) {
			return true, s.URL
		}
		return false, ""
	case "response":
		resp := s.HeaderText
		if resp != "" && !strings.HasSuffix(resp, "\n") {
			resp += "\n"
		}
		resp += body
		if r.matchString(resp) {
			return true, snippetAround(resp, r)
		}
		return false, ""
	default:
		return false, ""
	}
}

// faviconRuleMatch 按"样本级已算好的哈希"比对 favicon 规则。
func faviconRuleMatch(r *MatchRule, hash string) (bool, string) {
	if hash == "" {
		return false, ""
	}
	candidates := r.Values
	if len(candidates) == 0 && r.Value != "" {
		candidates = []string{r.Value}
	}
	for _, v := range candidates {
		if strings.EqualFold(strings.TrimSpace(v), hash) {
			return true, "favicon:" + hash
		}
	}
	return false, ""
}

func snippetAround(src string, r *MatchRule) string {
	if len(src) <= maxEvidenceSnippet {
		return src
	}
	idx := -1
	switch r.Match {
	case "contains":
		idx = strings.Index(strings.ToLower(src), strings.ToLower(r.Value))
	case "contains_any":
		ls := strings.ToLower(src)
		for _, v := range r.Values {
			if v = strings.TrimSpace(v); v != "" {
				if i := strings.Index(ls, strings.ToLower(v)); i >= 0 {
					idx = i
					break
				}
			}
		}
	case "regex":
		if r.re != nil {
			if loc := r.re.FindStringIndex(src); loc != nil {
				idx = loc[0]
			}
		}
	}
	if idx < 0 {
		return truncateSnippet(src)
	}
	start := idx - maxEvidenceSnippet/2
	if start < 0 {
		start = 0
	}
	end := start + maxEvidenceSnippet
	if end > len(src) {
		end = len(src)
	}
	return src[start:end]
}

func truncateSnippet(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if len(s) <= maxEvidenceSnippet {
		return s
	}
	return s[:maxEvidenceSnippet] + "..."
}

// ParseHeaderText 解析原始响应头（导出给节点深度探测复用；小写键，容忍状态行/折行）。
func ParseHeaderText(raw string) map[string][]string { return parseHeaderText(raw) }

// MatchOnText 对任意文本直接求值本规则（节点深度探测的非 md5 规则用；不含 favicon/hash 语义）。
func (r *MatchRule) MatchOnText(s string) bool { return r.matchString(s) }

// parseHeaderText 解析原始请求/响应头（容忍状态行、请求行、CRLF/LF、折行）。
func parseHeaderText(raw string) map[string][]string {
	out := make(map[string][]string)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	lastKey := ""
	for _, line := range lines {
		if line == "" {
			break
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if lastKey != "" && len(out[lastKey]) > 0 {
				out[lastKey][len(out[lastKey])-1] += " " + strings.TrimSpace(line)
			}
			continue
		}
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue // 状态行/请求行/非法行
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		if key == "" {
			continue
		}
		out[key] = append(out[key], val)
		lastKey = key
	}
	return out
}

func collectCookies(reqHdr, respHdr map[string][]string) string {
	var parts []string
	for _, v := range reqHdr["cookie"] {
		for _, item := range strings.Split(v, ";") {
			if item = strings.TrimSpace(item); item != "" {
				parts = append(parts, item)
			}
		}
	}
	for _, v := range respHdr["set-cookie"] {
		if strings.TrimSpace(v) != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "; ")
}

func isHTMLContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	return strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml")
}

func isBinaryContentType(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct == "" {
		return false
	}
	for _, p := range []string{"image/", "audio/", "video/", "font/", "application/octet-stream", "application/zip", "application/pdf"} {
		if strings.HasPrefix(ct, p) {
			return true
		}
	}
	return false
}

func appendUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	if containsString(list, v) {
		return list
	}
	return append(list, v)
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
