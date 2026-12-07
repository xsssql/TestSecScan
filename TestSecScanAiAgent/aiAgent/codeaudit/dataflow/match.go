package dataflow

// match.go —— 源/汇/净化器声明匹配（2026-09-14）
//
// 声明两种形态，可混用：
//  1) 路径形态（AST 原生；框架模型与将来 AST 化规则库使用）：Path/Call/Exact，按 CalleePath 匹配。
//  2) 正则形态（现有 2215 条规则库直接复用）：Re；**分析仍在 AST 上进行**，正则只用于判定
//     "这个表达式是源 / 这个调用是危险点"。比原先按行匹配精确（注释与其它行文本不会误入）。
//
// 性能：正则形态先用模式的**字面量片段**做预筛——文本里一个片段都不出现就直接跳过，
// 只有可能命中的声明才跑正则。这样 2000 条规则在每次匹配上只付出少量 Contains 的代价。

import (
	"regexp"
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/ir"
)

// reEntry 一个正则形态声明 + 其字面量片段（预筛用）
type reEntry[T any] struct {
	decl *T
	re   *regexp.Regexp
	runs []string
}

type matchers struct {
	sources []Source
	sinks   []Sink
	sans    []Sanitizer
	srcRe   []reEntry[Source]
	snkRe   []reEntry[Sink]
	sanRe   []reEntry[Sanitizer]
}

func buildMatchers(cfg Config) *matchers {
	m := &matchers{sources: cfg.Sources, sinks: cfg.Sinks, sans: cfg.Sanitizers}
	for i := range m.sources {
		if m.sources[i].Re != nil {
			m.srcRe = append(m.srcRe, reEntry[Source]{decl: &m.sources[i], re: m.sources[i].Re, runs: literalRuns(m.sources[i].Path)})
		}
	}
	for i := range m.sinks {
		if m.sinks[i].Re != nil {
			m.snkRe = append(m.snkRe, reEntry[Sink]{decl: &m.sinks[i], re: m.sinks[i].Re, runs: literalRuns(m.sinks[i].Path)})
		}
	}
	for i := range m.sans {
		if m.sans[i].Re != nil {
			m.sanRe = append(m.sanRe, reEntry[Sanitizer]{decl: &m.sans[i], re: m.sans[i].Re, runs: literalRuns(m.sans[i].Path)})
		}
	}
	return m
}

// langOfOK 语言过滤（Lang 空=全部；Langs 非空=集合内）
func langOfOK(lang string, dLang string, langs map[string]bool) bool {
	if dLang != "" && dLang != lang {
		return false
	}
	if len(langs) > 0 && !langs[lang] {
		return false
	}
	return true
}

// exprText 取表达式用于正则匹配的文本：优先节点源码文本，其次标识符名/被调路径
func exprText(e *ir.Expr) string {
	if e == nil {
		return ""
	}
	if e.Text != "" {
		return e.Text
	}
	if e.Kind == ir.ExprIdent {
		return e.Name
	}
	return e.CalleePath()
}

// ---------- 匹配入口 ----------

// matchSourceText 用**原始文本**判定是否为污染源（2026-09-14）。
// 用途：形参声明原文（`@RequestParam String cmd` / `[FromQuery] string q`）本身就是输入入口，
// 需要在不构造表达式的情况下判定它是否命中已声明的 Source 模式。
func (m *matchers) matchSourceText(lang, text string) *Source {
	if m == nil || text == "" {
		return nil
	}
	lower := strings.ToLower(text)
	for i := range m.srcRe {
		en := &m.srcRe[i]
		if !langOfOK(lang, en.decl.Lang, en.decl.Langs) {
			continue
		}
		if !containsAny(lower, en.runs) {
			continue
		}
		if en.re.MatchString(text) {
			return en.decl
		}
	}
	// 路径形态（Path 非空、Re 为空）：文本里以**词边界**出现该路径即算命中。
	// 用途同上（形参声明即入口），例：`@RequestParam String cmd` 命中声明 Source{Path:"@RequestParam"}。
	for i := range m.sources {
		src := &m.sources[i]
		if src.Re != nil || src.Path == "" {
			continue
		}
		if !langOfOK(lang, src.Lang, src.Langs) {
			continue
		}
		if pathInText(text, normPath(src.Path)) {
			return src
		}
	}
	return nil
}

// pathInText 判断 path 是否以"词边界"出现在 text 中（避免 `$_GET` 误配 `$_GETX` 这类前缀碰撞）。
// 标识符字符集含 $ . : [ ] _ 与字母数字，覆盖各语言常见路径写法。
func pathInText(text, path string) bool {
	if text == "" || path == "" {
		return false
	}
	idx := 0
	for {
		i := strings.Index(text[idx:], path)
		if i < 0 {
			return false
		}
		i += idx
		l, r := i-1, i+len(path)
		if (l < 0 || !isPathChar(text[l])) && (r >= len(text) || !isPathChar(text[r])) {
			return true
		}
		idx = i + 1
	}
}

func isPathChar(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9':
		return true
	}
	switch b {
	case '_', '$', '.', ':', '[', ']', '@', '\\':
		return true
	}
	return false
}

func (m *matchers) matchSource(lang string, e *ir.Expr) *Source {
	if e == nil || m == nil {
		return nil
	}
	isCall := e.Kind == ir.ExprCall
	path := normPath(calleePath(e))
	text := exprText(e)
	lower := strings.ToLower(text)

	for i := range m.srcRe {
		en := &m.srcRe[i]
		if !langOfOK(lang, en.decl.Lang, en.decl.Langs) {
			continue
		}
		if !containsAny(lower, en.runs) {
			continue
		}
		if en.re.MatchString(text) || (isCall && en.re.MatchString(path)) {
			return en.decl
		}
	}
	for i := range m.sources {
		s := &m.sources[i]
		if s.Re != nil || s.Path == "" {
			continue
		}
		if !langOfOK(lang, s.Lang, s.Langs) {
			continue
		}
		want := normPath(s.Path)
		if s.Call {
			if isCall && path == want {
				return s
			}
			continue
		}
		if path == want || strings.HasPrefix(path, want+".") || strings.HasPrefix(path, want+"[") {
			return s
		}
	}
	return nil
}

func (m *matchers) matchSink(lang string, e *ir.Expr) *Sink {
	if e == nil || e.Kind != ir.ExprCall || m == nil {
		return nil
	}
	path := normPath(calleePath(e))
	text := exprText(e)
	lower := strings.ToLower(text)

	for i := range m.snkRe {
		en := &m.snkRe[i]
		if !langOfOK(lang, en.decl.Lang, en.decl.Langs) {
			continue
		}
		if !containsAny(lower, en.runs) {
			continue
		}
		if en.re.MatchString(text) || en.re.MatchString(path) {
			return en.decl
		}
	}
	for i := range m.sinks {
		s := &m.sinks[i]
		if s.Re != nil || s.Path == "" {
			continue
		}
		if !langOfOK(lang, s.Lang, s.Langs) {
			continue
		}
		want := normPath(s.Path)
		if s.Suffix {
			// 后缀形态（实例方法型）：`stmt.executeQuery` 命中声明 `executeQuery`；
			// 也支持带点后缀（声明 `getRuntime.exec` 命中 `a.getRuntime.exec`）。
			if path == want || strings.HasSuffix(path, "."+want) {
				return s
			}
			continue
		}
		if path == want || (!s.Exact && strings.HasPrefix(path, want+".")) {
			return s
		}
	}
	return nil
}

func (m *matchers) matchSanitizer(lang string, e *ir.Expr) *Sanitizer {
	if e == nil || e.Kind != ir.ExprCall || m == nil {
		return nil
	}
	path := normPath(calleePath(e))
	text := exprText(e)
	lower := strings.ToLower(text)

	for i := range m.sanRe {
		en := &m.sanRe[i]
		if !langOfOK(lang, en.decl.Lang, en.decl.Langs) {
			continue
		}
		if !containsAny(lower, en.runs) {
			continue
		}
		if en.re.MatchString(text) || en.re.MatchString(path) {
			return en.decl
		}
	}
	for i := range m.sans {
		s := &m.sans[i]
		if s.Re != nil || s.Path == "" {
			continue
		}
		if !langOfOK(lang, s.Lang, s.Langs) {
			continue
		}
		want := normPath(s.Path)
		if path == want || (!s.Exact && strings.HasPrefix(path, want+".")) {
			return s
		}
	}
	return nil
}

// ---------- 字面量片段抽取（正则预筛） ----------

// literalRuns 抽取正则模式中的字面量片段（长度>=2，小写去重）。
// 仅把 `\$` 与 `\\` 视为字面量转义；`\b \s \d \w \. \(` 等一律视为正则元字符（不作为片段），
// 避免把 `\b` 的 b 当成字面量导致预筛永远失败。
func literalRuns(pattern string) []string {
	var runs []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() >= 2 {
			runs = append(runs, strings.ToLower(cur.String()))
		}
		cur.Reset()
	}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '\\':
			if i+1 < len(pattern) {
				n := pattern[i+1]
				if n == '$' || n == '\\' {
					cur.WriteByte(n)
				} else {
					flush()
				}
				i++
			} else {
				flush()
			}
		case '(', ')', '[', ']', '{', '}', '|', '+', '*', '?', '^', '.', ',', ';', '=', '<', '>', '"', '\'', ' ', '\t', '\n', ':', '-', '/', '&', '!', '~', '@', '#', '%':
			flush()
		default:
			cur.WriteByte(c)
		}
	}
	flush()
	seen := map[string]bool{}
	out := runs[:0]
	for _, r := range runs {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

// containsAny 文本（小写）是否含任一片段（片段为空视为"无法预筛"，返回 true）
func containsAny(lowerText string, runs []string) bool {
	if len(runs) == 0 {
		return true
	}
	for _, r := range runs {
		if strings.Contains(lowerText, r) {
			return true
		}
	}
	return false
}
