package aiAgent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/engine"
	conf "github.com/AiAgent/confType"
)

// ============================================================================
// audit_engine —— 代码审计粗筛引擎（2026-08-29 新增）
// ============================================================================
// 定位：AI 渗透任务解压审计包后、Agent 循环前，用规则库对源码做 Semgrep 式
// 模式匹配粗筛，产出候选发现（AiAuditFinding）注入 AI 上下文逐条验证。
// 规则语义：
//   - MatchMode    regex（正则，缺省）/ keywords（多关键字：KeywordScope file=同一文件 /
//                  line=同一行；KeywordLogic all=全部 / any=任一；关键字按小写包含匹配）；
//   - PathInclude / PathExclude 文件路径 glob 过滤（** 任意层 / * 单层内任意 / ? 单字符），
//                  命中任一 include 且不命中任何 exclude 的文件才参与本规则；
//   - TaintSource 调用跟踪-污染源门控（实用形态，大幅降低误报）：换行分隔正则，
//                  文件内命中任一污染源（如 $_GET、request.getParameter）才参与本规则，
//                  无污染源的纯工具/配置文件直接跳过；
//   - TaintSanitizer 净化函数：换行分隔正则，命中行/命中文本命中任一净化函数
//                  （如 htmlspecialchars、EscapeString）→ 置信度减半并留痕 AI 注记；
//   - Confidence 置信度 0-100（缺省 50），随 finding 下发供 AI 验证排序；
//   - Pattern      主模式（Go 正则）；$NAME 为 metavariable，编译为命名捕获组
//                  (?P<NAME_n>.+?)，同名 $NAME 多次出现要求各捕获值一致（RE2 无反向
//                  引用，用匹配后比对实现；不一致丢弃该命中——已知轻微欠匹配限制）；
//   - Pattern      含 \n 时按整文件多行匹配（(?s)），否则逐行匹配；
//   - PatternNot   排除模式，换行分隔多条正则，对命中文本或所在行求值，命中任一即排除；
//   - PatternContext 文件级前置条件（全文正则一次预判，如 import 语句）。
//   - RuleType=combine 关联规则（企业版 2026-08-30）：自身无 Pattern，
//     RelatedRules 列出的全部子规则在同一文件内均有命中才成立，Position 取首条关联命中，
//     等级/名称用关联规则自身的定义（不允许 combine 嵌套 combine）。
// 抑制（误报）：内置默认（*_test.go、test/tests 等目录）+ 用户规则
// （path 正则 / fileGlob 文件名通配 / function 函数名 / lineContent 行内容 /
//   contentHash 规范化内容 SHA-256——换文件名或增删其它代码片段均不影响识别原误报），
// 命中不删除，Status=false_positive 留痕。
// 护栏：单文件 5MB 或含 NUL 字节跳过；单规则单文件 5 处命中；全任务上限 2000 条。
// ============================================================================

const (
	auditEngineMaxFileBytes       = 5 * 1024 * 1024 // 单文件大小上限
	auditEngineMaxHitsPerRuleFile = 5               // 单规则单文件命中上限
	auditEngineMaxFindings        = 2000            // 全任务 findings 上限
	auditEngineSnippetBytes       = 500             // snippet 截断
	auditEngineFunctionLookback   = 30              // 函数名向上搜索行数
	auditSanitizerLookback        = 5               // 净化函数向上搜索行数
)

// auditLangByExt 扩展名 → 规则语言标识
var auditLangByExt = map[string]string{
	".go": "go", ".java": "java", ".jsp": "java",
	".php": "php", ".phtml": "php",
	".py": "python",
	".js": "js-ts", ".ts": "js-ts", ".jsx": "js-ts", ".tsx": "js-ts", ".vue": "js-ts",
	".c": "c", ".h": "c",
	".cpp": "cpp", ".cc": "cpp", ".cxx": "cpp", ".hpp": "cpp", ".hh": "cpp",
	".cs": "csharp", ".aspx": "csharp", ".asax": "csharp",
	".rb": "other", ".jspf": "java",
}

// auditMetavarHeadRe metavariable 起始匹配（$NAME）
var auditMetavarHeadRe = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)`)

// compiledAuditRule 编译后的叶子规则
type compiledAuditRule struct {
	def      conf.AiAuditRule
	lineRe   *regexp.Regexp   // 逐行模式
	multiRe  *regexp.Regexp   // 跨行模式（pattern 含 \n）
	varNames []string         // metavariable 名（按出现顺序）
	notRes   []*regexp.Regexp // 排除模式（PatternNot 换行分隔多条）
	ctxRe    *regexp.Regexp
	// 多模式匹配（企业版 2026-08-30）
	matchMode string           // regex（缺省）/ keywords
	kws       []string         // 小写关键字
	kwAll     bool             // true=all（全部），false=any（任一）
	kwInLine  bool             // true=同一行，false=同一文件
	incRes    []*regexp.Regexp // 路径过滤 glob（命中任一才参与）
	excRes    []*regexp.Regexp // 排除路径 glob（命中任一跳过）
	taintRes  []*regexp.Regexp // 污染源门控（命中任一才参与）
	sanRes    []*regexp.Regexp // 净化函数（命中则降置信）
	conf      int              // 置信度 0-100（缺省 50）
}

// hasTaintSource 文件内容命中任一污染源正则
func hasTaintSource(res []*regexp.Regexp, content string) bool {
	for _, re := range res {
		if re.MatchString(content) {
			return true
		}
	}
	return false
}

// sanitizerHit 净化函数检测：命中行及向上 auditSanitizerLookback 行内命中任一净化函数
// （覆盖 $x = htmlspecialchars($in); sink($x); 这类先净化后使用的常见形态）
func sanitizerHit(res []*regexp.Regexp, lines []string, lineNo int) bool {
	lo := lineNo - 1 - auditSanitizerLookback
	if lo < 0 {
		lo = 0
	}
	for i := lineNo - 1; i >= lo && i < len(lines); i-- {
		for _, re := range res {
			if re.MatchString(lines[i]) {
				return true
			}
		}
	}
	return false
}

// auditGlobToRegex 路径 glob → 正则：** 任意层、* 单层内任意、? 单字符
func auditGlobToRegex(glob string) (*regexp.Regexp, error) {
	var sb strings.Builder
	sb.WriteString(`^`)
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				sb.WriteString(".*")
				i++
			} else {
				sb.WriteString(`[^/]*`)
			}
		case '?':
			sb.WriteString(`[^/]`)
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	sb.WriteString(`$`)
	return regexp.Compile(sb.String())
}

// compileAuditGlobs 编译换行分隔的多条 glob
func compileAuditGlobs(list string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, 2)
	for _, g := range strings.Split(list, "\n") {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		if re, err := auditGlobToRegex(g); err == nil {
			out = append(out, re)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-01"}, "", g, err)
		}
	}
	return out
}

// pathMatches 路径过滤：命中任一 include（未配置=全部纳入）且不命中任何 exclude
func (cr *compiledAuditRule) pathMatches(relPath string) bool {
	if len(cr.excRes) > 0 {
		for _, re := range cr.excRes {
			if re.MatchString(relPath) || re.MatchString(filepath.Base(relPath)) {
				return false
			}
		}
	}
	if len(cr.incRes) == 0 {
		return true
	}
	for _, re := range cr.incRes {
		if re.MatchString(relPath) || re.MatchString(filepath.Base(relPath)) {
			return true
		}
	}
	return false
}

// compiledSuppress 编译后的抑制规则
type compiledSuppress struct {
	def conf.AiAuditSuppress
	re  *regexp.Regexp
}

// auditHit 单次命中
type auditHit struct {
	line     int    // 起始行（1-based）
	endLine  int    // 结束行
	text     string // 命中文本
	lineText string // 所在行原文（跨行模式为首行）
}

// compileAuditPattern 编译 pattern：替换 $NAME 为命名捕获组并记录出现顺序
// 转义的 \$ 不视为 metavariable。multi=true 时加 (?s) 让 . 跨行。
func compileAuditPattern(pattern string, multi bool) (*regexp.Regexp, []string, error) {
	var sb strings.Builder
	names := make([]string, 0, 4)
	counter := 0
	i := 0
	for i < len(pattern) {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			sb.WriteByte(c)
			sb.WriteByte(pattern[i+1])
			i += 2
			continue
		}
		if c == '$' {
			if m := auditMetavarHeadRe.FindStringSubmatch(pattern[i:]); m != nil {
				counter++
				names = append(names, m[1])
				// 命名捕获组：非贪婪任意内容（用户用字面文本锚定上下文）
				sb.WriteString(fmt.Sprintf("(?P<%s_%d>.+?)", m[1], counter))
				i += len(m[0])
				continue
			}
		}
		sb.WriteByte(c)
		i++
	}
	expr := sb.String()
	if multi {
		expr = "(?s)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, nil, err
	}
	return re, names, nil
}

// metavarConsistent 校验同名 metavariable 各捕获组值一致（RE2 无反向引用的等价实现）
func metavarConsistent(re *regexp.Regexp, varNames []string, match []string) bool {
	if len(varNames) == 0 || match == nil {
		return true
	}
	groupIdx := make(map[string]int) // NAME_n → 下标
	for i, n := range re.SubexpNames() {
		if n != "" {
			groupIdx[n] = i
		}
	}
	values := make(map[string]string) // NAME → 首次捕获值
	for k, orig := range varNames {
		gi, ok := groupIdx[fmt.Sprintf("%s_%d", orig, k+1)]
		if !ok || gi <= 0 || gi >= len(match) {
			continue
		}
		v := match[gi]
		if first, seen := values[orig]; seen {
			if first != v {
				return false
			}
		} else {
			values[orig] = v
		}
	}
	return true
}

// compileAuditRules 编译全部叶子规则（类别节点跳过；单条失败记日志跳过）
func compileAuditRules(defs []conf.AiAuditRule) []*compiledAuditRule {
	out := make([]*compiledAuditRule, 0, len(defs))
	for _, d := range defs {
		if d.IsCategory {
			continue
		}
		cr := &compiledAuditRule{def: d}
		cr.matchMode = strings.TrimSpace(d.MatchMode)
		if cr.matchMode == "" {
			cr.matchMode = "regex"
		}
		if cr.matchMode == "keywords" {
			// 多关键字模式：关键字小写包含匹配；scope/logic 缺省 file/all
			for _, k := range d.Keywords {
				k = strings.ToLower(strings.TrimSpace(k))
				if k != "" {
					cr.kws = append(cr.kws, k)
				}
			}
			if len(cr.kws) == 0 {
				continue
			}
			cr.kwAll = strings.TrimSpace(d.KeywordLogic) != "any"
			cr.kwInLine = strings.TrimSpace(d.KeywordScope) == "line"
		} else {
			// 正则模式
			if strings.TrimSpace(d.Pattern) == "" {
				continue
			}
			multi := strings.Contains(d.Pattern, "\n")
			re, names, err := compileAuditPattern(d.Pattern, multi)
			if err != nil {
				conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-02"}, "", d.RuleIde, err)
				continue
			}
			if multi {
				cr.multiRe = re
			} else {
				cr.lineRe = re
			}
			cr.varNames = names
		}
		// 排除模式：换行分隔多条，命中任一即排除
		for _, ln := range strings.Split(d.PatternNot, "\n") {
			ln = strings.TrimSpace(ln)
			if ln == "" {
				continue
			}
			if r, err := regexp.Compile(ln); err == nil {
				cr.notRes = append(cr.notRes, r)
			} else {
				conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-03"}, "", d.RuleIde, ln, err)
			}
		}
		if d.PatternContext != "" {
			if r, err := regexp.Compile(d.PatternContext); err == nil {
				cr.ctxRe = r
			} else {
				conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-04"}, "", d.RuleIde, err)
			}
		}
		cr.incRes = compileAuditGlobs(d.PathInclude)
		cr.excRes = compileAuditGlobs(d.PathExclude)
		cr.taintRes = compileAuditLineRes(d.TaintSource)
		cr.sanRes = compileAuditLineRes(d.TaintSanitizer)
		cr.conf = d.Confidence
		if cr.conf <= 0 {
			cr.conf = 50
		}
		out = append(out, cr)
	}
	return out
}

// findKeywordHits 多关键字模式命中：scope=line 同一行包含(全部/任一)关键字；
// scope=file 同一文件包含全部/任一关键字，Position 取首条包含关键字的行
func (cr *compiledAuditRule) findKeywordHits(matchLines, rawLines []string) []auditHit {
	lines := rawLines
	lower := make([]string, len(matchLines))
	for i, l := range matchLines {
		lower[i] = strings.ToLower(l)
	}
	kwHit := func(l string) bool {
		n := 0
		for _, kw := range cr.kws {
			if strings.Contains(l, kw) {
				n++
			}
		}
		if cr.kwAll {
			return n == len(cr.kws)
		}
		return n > 0
	}
	if cr.kwInLine {
		for i, l := range lower {
			if kwHit(l) {
				return []auditHit{{line: i + 1, endLine: i + 1, text: lines[i], lineText: lines[i]}}
			}
		}
		return nil
	}
	allLower := strings.Join(lower, "\n")
	n := 0
	for _, kw := range cr.kws {
		if strings.Contains(allLower, kw) {
			n++
		}
	}
	if cr.kwAll && n != len(cr.kws) {
		return nil
	}
	if !cr.kwAll && n == 0 {
		return nil
	}
	// Position 取首条包含任一关键字的行（file 范围下 all/any 只决定文件是否命中）
	for i, l := range lower {
		for _, kw := range cr.kws {
			if strings.Contains(l, kw) {
				return []auditHit{{line: i + 1, endLine: i + 1, text: lines[i], lineText: lines[i]}}
			}
		}
	}
	return nil
}

// rulesForLanguage 按文件语言取规则：语言专属 + 通用（Language 为 other 或空）
func rulesForLanguage(all []*compiledAuditRule, lang string) []*compiledAuditRule {
	out := make([]*compiledAuditRule, 0, len(all))
	for _, cr := range all {
		l := cr.def.Language
		if l == "" || l == "other" || l == lang {
			out = append(out, cr)
		}
	}
	return out
}

// auditFileLanguage 按扩展名识别语言；未知返回 ""
func auditFileLanguage(relPath string) string {
	return auditLangByExt[strings.ToLower(filepath.Ext(relPath))]
}

// isAuditPathBuiltinSuppressed 内置默认路径抑制（测试/示例目录、Go 测试文件）
//   - *_test.go / *_test.py 测试文件后缀（避免误把同包同目录的 _test.go 与 _test.py 误判）
//   - .min.js / .min.css 压缩产物
//   - 目录：test/tests/__tests__/spec/examples/example/fixtures/mocks/vendor
var auditBuiltinSuppressDirRe = regexp.MustCompile(`(^|/)(test|tests|__tests__|spec|examples|example|fixtures|mocks?|vendor)(/|$)`)

func isAuditPathBuiltinSuppressed(relPath string) bool {
	if strings.HasSuffix(relPath, "_test.go") || strings.HasSuffix(relPath, "_test.py") {
		return true
	}
	if strings.HasSuffix(relPath, ".min.js") || strings.HasSuffix(relPath, ".min.css") {
		return true
	}
	return auditBuiltinSuppressDirRe.MatchString(relPath)
}

// compileAuditSuppresses 编译用户抑制规则（正则类；fileGlob 按需转换）
func compileAuditSuppresses(defs []conf.AiAuditSuppress) []*compiledSuppress {
	out := make([]*compiledSuppress, 0, len(defs))
	for _, d := range defs {
		cs := &compiledSuppress{def: d}
		if d.MatchType == "contentHash" {
			// contentHash 直接比对规范化内容哈希，无需编译正则
			out = append(out, cs)
			continue
		}
		pat := d.Pattern
		if d.MatchType == "fileGlob" {
			// 通配转正则：* → [^/]*，? → [^/]（只对文件名匹配，调用方负责取 base）
			var sb strings.Builder
			for _, c := range pat {
				switch c {
				case '*':
					sb.WriteString("[^/]*")
				case '?':
					sb.WriteString("[^/]")
				default:
					sb.WriteString(regexp.QuoteMeta(string(c)))
				}
			}
			pat = "^" + sb.String() + "$"
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-05"}, "", d.Pattern, err)
			continue
		}
		cs.re = re
		out = append(out, cs)
	}
	return out
}

// compileAuditLineRes 编译换行分隔的多条正则（污染源/净化函数通用）
func compileAuditLineRes(list string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, 2)
	for _, ln := range strings.Split(list, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if re, err := regexp.Compile(ln); err == nil {
			out = append(out, re)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-06"}, "", ln, err)
		}
	}
	return out
}

// projectTaintSourceUnion 汇总全部规则 TaintSource（跨文件建流用并集，去重）
func projectTaintSourceUnion(rules []*compiledAuditRule) string {
	seen := map[string]bool{}
	var lines []string
	for _, cr := range rules {
		for _, ln := range strings.Split(cr.def.TaintSource, "\n") {
			ln = strings.TrimSpace(ln)
			if ln == "" || seen[ln] {
				continue
			}
			seen[ln] = true
			lines = append(lines, ln)
		}
	}
	return strings.Join(lines, "\n")
}

// auditFuncNameRe 函数名启发式（向上找 def/function/func 声明）
var auditFuncNameRe = regexp.MustCompile(`(?i)(?:func|function|def|sub)\s+([A-Za-z_][A-Za-z0-9_]*)`)

// auditExtractFunction 从命中行向上搜索所在函数名（找不到返回 ""）
func auditExtractFunction(lines []string, lineNo int) string {
	lo := lineNo - 1 - auditEngineFunctionLookback
	if lo < 0 {
		lo = 0
	}
	for i := lineNo - 1; i >= lo && i < len(lines); i-- {
		if m := auditFuncNameRe.FindStringSubmatch(lines[i]); m != nil {
			return m[1]
		}
	}
	return ""
}

// readAuditTextFile 读取文本文件（大小 + NUL 二进制预检）
func readAuditTextFile(absPath string) ([]byte, bool) {
	fi, err := os.Stat(absPath)
	if err != nil || fi.IsDir() || fi.Size() > auditEngineMaxFileBytes {
		return nil, false
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, false
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, false // 二进制
	}
	return data, true
}

// findLineHits 逐行模式匹配（matchLine 为词法遮蔽后的行，rawLine 为原始行）
func (cr *compiledAuditRule) findLineHits(lineNo int, matchLine, rawLine string) []auditHit {
	hits := make([]auditHit, 0, 1)
	matches := cr.lineRe.FindAllStringSubmatch(matchLine, 4)
	for _, m := range matches {
		if !metavarConsistent(cr.lineRe, cr.varNames, m) {
			continue
		}
		hits = append(hits, auditHit{line: lineNo, endLine: lineNo, text: m[0], lineText: rawLine})
		break // 每行取第一个一致命中
	}
	return hits
}

// findMultiHits 跨行模式匹配（matchContent 为遮蔽后内容用于匹配，rawLines 用于取原始行文本）
func (cr *compiledAuditRule) findMultiHits(matchContent string, rawLines []string) []auditHit {
	content := matchContent
	hits := make([]auditHit, 0, 2)
	matches := cr.multiRe.FindAllStringSubmatchIndex(content, 8)
	for _, loc := range matches {
		m := make([]string, len(loc)/2)
		for i := 0; i < len(loc)/2; i++ {
			if loc[2*i] < 0 {
				m[i] = ""
			} else {
				m[i] = content[loc[2*i]:loc[2*i+1]]
			}
		}
		if !metavarConsistent(cr.multiRe, cr.varNames, m) {
			continue
		}
		start := loc[0]
		end := loc[1]
		line := 1 + strings.Count(content[:start], "\n")
		endLine := line + strings.Count(content[start:end], "\n")
		lineStart := strings.LastIndexByte(content[:start], '\n') + 1
		lineEnd := lineStart + strings.IndexByte(content[lineStart:], '\n')
		if lineEnd <= lineStart {
			lineEnd = len(content)
		}
		rawLine := ""
		if line-1 >= 0 && line-1 < len(rawLines) {
			rawLine = rawLines[line-1]
		}
		hits = append(hits, auditHit{
			line: line, endLine: endLine, text: m[0],
			lineText: rawLine,
		})
		break // 每文件取第一个一致命中（配合 per-rule 上限足够）
	}
	return hits
}

// auditContentHash 规范化文本的 SHA-256 hex（规范化 = 按空白切分后单空格连接，
// 与 GUI 端 contentHash 计算约定一致：trim + 连续空白折叠为单个空格）
func auditContentHash(text string) string {
	norm := strings.Join(strings.Fields(text), " ")
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// isSuppressed 判定命中是否被抑制（内置路径默认 → 用户规则）
func isSuppressed(relPath string, h auditHit, lines []string, sups []*compiledSuppress, ruleIde string) (string, bool) {
	if isAuditPathBuiltinSuppressed(relPath) {
		return "内置默认（测试/示例目录）", true
	}
	for _, sp := range sups {
		if sp.def.RuleIde != "" && sp.def.RuleIde != ruleIde {
			continue // 规则级抑制只对绑定规则生效
		}
		hit := false
		switch sp.def.MatchType {
		case "path":
			hit = sp.re.MatchString(relPath)
		case "fileGlob":
			hit = sp.re.MatchString(filepath.Base(relPath))
		case "lineContent":
			hit = sp.re.MatchString(h.lineText)
		case "function":
			fn := auditExtractFunction(lines, h.line)
			hit = fn != "" && sp.re.MatchString(fn)
		case "contentHash":
			// 规范化内容哈希：与命中文本比对（大小写不敏感），换文件名/增删其它代码不影响
			hit = strings.EqualFold(sp.def.Pattern, auditContentHash(h.text))
		}
		if hit {
			return sp.def.Reason, true
		}
	}
	return "", false
}

// resolveConfidence 计算命中置信度与污点路径（净化函数命中 → 置信度减半并返回注记）
func (cr *compiledAuditRule) resolveConfidence(h auditHit, lines []string, preFlow *taintFlow, rel string) (int, string, []conf.TaintStep, *conf.TaintGraph) {
	return resolveConfidenceFor(cr.def, h, lines, preFlow, rel)
}

func resolveConfidenceFor(def conf.AiAuditRule, h auditHit, lines []string, preFlow *taintFlow, rel string) (int, string, []conf.TaintStep, *conf.TaintGraph) {
	baseConf := def.Confidence
	if baseConf <= 0 {
		baseConf = 50
	}
	var notes []string
	var taintPath []conf.TaintStep
	var taintGraph *conf.TaintGraph
	// 污点数据流判定（轻量数据流引擎：词法遮蔽 + 变量传播 + 函数间摘要 + 多路径 DAG，见 taintflow.go）
	if strings.TrimSpace(def.TaintSource) != "" {
		// 污染源 = 规则自身 TaintSource ∪ 本文件命中的框架签名（2026-09-14）
		sources := mergeTaintSources(compileAuditLineRes(def.TaintSource), frameworkSourcesFor(def.Language, lines))
		flow := preFlow
		if flow == nil {
			flow = buildTaintFlow(lines, taintCfgFor(def.Language), sources, nil, rel)
		}
		if hit, ev, graph, path := flow.sinkGraphDetailed(h.text, h.lineText, sources, h.line); hit {
			notes = append(notes, "污点流命中："+ev)
			taintPath = path
			taintGraph = graph
			for i := range taintPath {
				if taintPath[i].Line == -1 {
					taintPath[i].Line = h.line // sink 占位行号由调用方填充
				}
				// 步骤位置标注（2026-09-13）：同文件步骤补 当前文件 + 所属函数；
				// 跨文件摘要步骤已在引擎里带定义文件与函数名，不覆盖。
				if taintPath[i].File == "" {
					taintPath[i].File = rel
				}
				if taintPath[i].Func == "" {
					taintPath[i].Func = auditExtractFunction(lines, taintPath[i].Line)
				}
			}
		} else {
			baseConf /= 3
			notes = append(notes, "低置信：未追踪到污染数据流，建议 AI 重点甄别")
		}
	}
	// 净化函数：命中行及向上若干行命中 → 置信度减半
	var sanRes []*regexp.Regexp
	for _, ln := range strings.Split(def.TaintSanitizer, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if re, err := regexp.Compile(ln); err == nil {
			sanRes = append(sanRes, re)
		}
	}
	if len(sanRes) > 0 && sanitizerHit(sanRes, lines, h.line) {
		baseConf /= 2
		notes = append(notes, "命中净化函数，置信度降低")
	}
	return baseConf, strings.Join(notes, "；"), taintPath, taintGraph
}

// taintVarRe 构造变量匹配正则：PHP 的 $ 前缀变量不能加前导 \b（$ 非单词字符），
// 只保留尾部边界（区分 $cmd 与 $cmdx）
func taintVarRe(v string) *regexp.Regexp {
	q := regexp.QuoteMeta(v)
	if strings.HasPrefix(v, "$") {
		return regexp.MustCompile(q + `\b`)
	}
	return regexp.MustCompile(`\b` + q + `\b`)
}

// taintInArgs sink 参数/命中文本是否引用了污染变量
func taintInArgs(tainted map[string]bool, text, lineText string) bool {
	for v := range tainted {
		if taintVarRe(v).MatchString(text) || taintVarRe(v).MatchString(lineText) {
			return true
		}
	}
	return false
}

// appendFinding 组装 finding（id 自增、snippet 截断；def 传规则定义，模式/关联规则通用）
func appendFinding(findings *[]conf.AiAuditFinding, fid *int, def conf.AiAuditRule, relPath, lang string, h auditHit, status, note, reason string, hitConf int, taintPath []conf.TaintStep, taintGraph *conf.TaintGraph) {
	*fid++
	snippet := strings.TrimSpace(h.lineText)
	if len(snippet) > auditEngineSnippetBytes {
		snippet = snippet[:auditEngineSnippetBytes] + "…"
	}
	matchText := h.text
	if len(matchText) > auditEngineSnippetBytes {
		matchText = matchText[:auditEngineSnippetBytes] + "…"
	}
	noteFull := note
	if reason != "" {
		if noteFull != "" {
			noteFull += "；"
		}
		noteFull += "抑制原因: " + reason
	}
	fconf := hitConf
	if fconf <= 0 {
		fconf = def.Confidence
	}
	if fconf <= 0 {
		fconf = 50
	}
	*findings = append(*findings, conf.AiAuditFinding{
		Id:         fmt.Sprintf("f-%04d", *fid),
		RuleIde:    def.RuleIde,
		RuleName:   def.Name,
		RiskLevel:  def.RiskLevel,
		Confidence: fconf,
		TaintPath:  taintPath,
		TaintGraph: taintGraph,
		CweId:      def.CweId,
		Language:   lang,
		File:       relPath,
		Line:       h.line,
		EndLine:    h.endLine,
		Snippet:    snippet,
		MatchText:  matchText,
		Status:     status,
		AiNote:     noteFull,
	})
}

// runAuditScan 粗筛主入口（Task.AuditEnabled/AuditRuleSet/AuditPackageDirs 任一缺失返回 nil；
// 2026-10-25 起例外：任务级「SCA 组件漏洞扫描」显式开启且不下发规则集时走仅 SCA 分支）
func runAuditScan(s *Session) []conf.AiAuditFinding {
	// 仅 SCA 扫描分支（2026-10-25）：任务只勾「SCA 组件漏洞扫描」不勾「代码审计粗筛」——
	// 控制器此形态不下发 AuditEnabled/AuditRuleSet，仅下发 ScaEnabled=true。此时跳过
	// 源码规则匹配与 AST 数据流，直接做依赖清单 → 漏洞库比对。规则集空导致
	// AuditEnabled 未置位的场景同样落到这里（任务级开了 SCA 就不该静默不跑）。
	if !s.Task.AuditEnabled || s.Task.AuditRuleSet == nil {
		if !scaTaskRequested(s.Task) || len(s.Task.AuditPackageDirs) == 0 {
			// 2026-09-13 可观测性：此前直接静默返回，用户"勾了代码审计却看不到规则匹配日志"时无从判断原因。
			// 明确打印三个前置条件，一眼看出缺的是"未开启审计 / 无规则集 / 无审计包"哪一项。
			s.LogInfo(conf.LogOption{LangKey: "ai.AuditEngine-01"}, "",
				s.Task.SessionId, s.Task.AuditEnabled, s.Task.AuditRuleSet != nil, len(s.Task.AuditPackageDirs))
			return nil
		}
		return scaOnlyScan(s)
	}
	if len(s.Task.AuditPackageDirs) == 0 {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditEngine-01"}, "",
			s.Task.SessionId, s.Task.AuditEnabled, s.Task.AuditRuleSet != nil, len(s.Task.AuditPackageDirs))
		return nil
	}
	compiled := compileAuditRules(s.Task.AuditRuleSet.Rules)
	// 关联规则（combine）：自身无 Pattern，不进 compiled，单独评估
	combineDefs := make([]conf.AiAuditRule, 0, 4)
	for _, d := range s.Task.AuditRuleSet.Rules {
		if strings.TrimSpace(d.RuleType) == "combine" && len(d.RelatedRules) > 0 {
			combineDefs = append(combineDefs, d)
		}
	}
	// 2026-09-13：粗筛开始日志（规则与审计包规模），控制台可直接看到"正在用审计规则做匹配"
	s.LogInfo(conf.LogOption{LangKey: "ai.AuditEngine-02"}, "",
		s.Task.SessionId, len(s.Task.AuditRuleSet.Rules), len(compiled), len(combineDefs), len(s.Task.AuditPackageDirs))
	if len(compiled) == 0 && len(combineDefs) == 0 {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditEngine-03"}, "", s.Task.SessionId)
		return nil
	}
	sups := compileAuditSuppresses(s.Task.AuditRuleSet.Suppress)
	findings := make([]conf.AiAuditFinding, 0, 64)
	fid := 0

	// 跨文件污点摘要（第三期两遍法）：第一遍全项目收集函数摘要（返回污染/形参污染），第二遍带全局知识判定
	type fileUnit struct {
		rel     string
		lines   []string
		content []byte // 原始字节（AST 引擎解析用，2026-09-14）
		lang    string
		srcs    []*regexp.Regexp // 本文件污点源 = 规则 TaintSource 并集 ∪ 框架签名（2026-09-14）
	}
	var units []fileUnit
	globalSummary := newCaGlobalSummary()
	projectSources := compileAuditLineRes(projectTaintSourceUnion(compiled))
	for _, root := range s.Task.AuditPackageDirs {
		files, err := collectAuditFiles(root, "")
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-07"}, "", root, err)
			continue
		}
		for _, rel := range files {
			abs := filepath.Join(root, filepath.FromSlash(rel))
			content, ok := readAuditTextFile(abs)
			if !ok {
				continue
			}
			lines := strings.Split(string(content), "\n")
			lang := auditFileLanguage(rel)
			units = append(units, fileUnit{rel: rel, lines: lines, content: content, lang: lang,
				srcs: mergeTaintSources(projectSources, frameworkSourcesFor(lang, lines))})
		}
	}
	// ── 污点分析引擎选择（2026-09-14）──
	// 默认用 AST 引擎（tree-sitter + 过程间字段敏感数据流）；解析/运行异常或显式配置时回退旧正则引擎。
	astRes := (*engine.Result)(nil)
	if !s.currentConfig().Agent.AuditRegexFallback {
		astFiles := make([]engine.File, 0, len(units))
		for ui := range units {
			astFiles = append(astFiles, engine.File{Path: units[ui].rel, Content: units[ui].content})
		}
		astRes = runAuditAST(astFiles, s.Task.AuditRuleSet, s.Task.TaskIde)
	}
	useAST := astRes != nil
	if useAST {
		conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-08"}, "")
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-09"}, "")
	}

	// 旧引擎的两遍法：仅在回退时构建（AST 模式不需要，省一次全项目分析）
	flows := make(map[int]*taintFlow, len(units))
	if !useAST {
		fwFiles := 0
		for round := 0; round < 3; round++ {
			gChanged := false
			for ui := range units {
				u := &units[ui]
				if round == 0 && len(u.srcs) > len(projectSources) {
					fwFiles++
				}
				flow := buildTaintFlow(u.lines, taintCfgFor(u.lang), u.srcs, globalSummary, u.rel)
				flows[ui] = flow
				if globalSummary.absorb(flow) {
					gChanged = true
				}
			}
			if !gChanged {
				break
			}
		}
		conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-10"}, "", len(globalSummary.retTaint), "个函数返回污染 /", len(globalSummary.paramT), "个函数形参污染；框架污染源命中文件:", fwFiles)
	}
	fuIdx := map[string]int{}
	for ui := range units {
		fuIdx[units[ui].rel] = ui
	}
scanLoop:
	for _, root := range s.Task.AuditPackageDirs {
		files, err := collectAuditFiles(root, "")
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-07"}, "", root, err)
			continue
		}
		for _, rel := range files {
			ui, uok := fuIdx[rel]
			abs := filepath.Join(root, filepath.FromSlash(rel))
			content, ok := readAuditTextFile(abs)
			if !ok || !uok {
				continue
			}
			preFlow := flows[ui] // 跨文件污点流（两遍法预计算）
			lang := auditFileLanguage(rel)
			rules := rulesForLanguage(compiled, lang)
			if len(rules) == 0 {
				continue
			}
			lines := strings.Split(string(content), "\n")
			// 框架污染源（2026-09-14）：文件命中框架签名时，规则门控不能仅因"规则自身 TaintSource 未命中"就跳过
			fileFwSrcs := frameworkSourcesFor(lang, lines)
			maskedContent := maskCode(string(content), auditMaskCfg())
			maskedLines := strings.Split(maskedContent, "\n")
			hitsByRule := make(map[string][]auditHit, len(rules))
			for _, cr := range rules {
				if cr.ctxRe != nil && !cr.ctxRe.MatchString(maskedContent) {
					continue // 文件级前置条件不满足（对遮蔽后内容判定）
				}
				if !cr.pathMatches(rel) {
					continue // 路径过滤（include/exclude glob）不满足
				}
				if len(cr.taintRes) > 0 && !hasTaintSource(cr.taintRes, string(content)) && len(fileFwSrcs) == 0 {
					continue // 调用跟踪门控：文件内无任何污染源（含框架签名），跳过（降误报）
				}
				var hits []auditHit
				if cr.matchMode == "keywords" {
					hits = cr.findKeywordHits(maskedLines, lines)
				} else if cr.lineRe != nil {
					for i, ml := range maskedLines {
						raw := ""
						if i < len(lines) {
							raw = lines[i]
						}
						hits = append(hits, cr.findLineHits(i+1, ml, raw)...)
					}
				} else {
					hits = cr.findMultiHits(maskedContent, lines)
				}
				count := 0
				accepted := make([]auditHit, 0, 1)
				for _, h := range hits {
					if count >= auditEngineMaxHitsPerRuleFile || len(findings) >= auditEngineMaxFindings {
						break
					}
					excluded := false
					for _, nre := range cr.notRes {
						if nre.MatchString(h.text) || nre.MatchString(h.lineText) {
							excluded = true
							break
						}
					}
					if excluded {
						continue
					}
					accepted = append(accepted, h)
					if reason, sup := isSuppressed(rel, h, lines, sups, cr.def.RuleIde); sup {
						appendFinding(&findings, &fid, cr.def, rel, lang, h, conf.AiAuditFindingFalsePositive, "", reason, 0, nil, nil)
					} else if useAST {
						// AST 引擎：按真实数据流判定该命中位置是否污点可达，并带出多路径污点图
						fconf, snote, tpath, tgraph := resolveConfidenceAST(cr.def, h, rel, astRes)
						appendFinding(&findings, &fid, cr.def, rel, lang, h, conf.AiAuditFindingPending, snote, "", fconf, tpath, tgraph)
					} else {
						fconf, snote, tpath, tgraph := cr.resolveConfidence(h, lines, preFlow, rel)
						appendFinding(&findings, &fid, cr.def, rel, lang, h, conf.AiAuditFindingPending, snote, "", fconf, tpath, tgraph)
					}
					count++
				}
				if len(accepted) > 0 {
					hitsByRule[cr.def.RuleIde] = accepted
				}
			}
			// 关联规则（企业版 2026-08-30）：RelatedRules 全部在同一文件内命中才成立，
			// Position 取首条关联命中；等级/名称/CWE 用关联规则自身定义
			for _, cd := range combineDefs {
				if len(findings) >= auditEngineMaxFindings {
					break
				}
				if l := cd.Language; l != "" && l != "other" && l != lang {
					continue
				}
				var first *auditHit
				allHit := true
				for _, ide := range cd.RelatedRules {
					hs, exist := hitsByRule[ide]
					if !exist || len(hs) == 0 {
						allHit = false
						break
					}
					if first == nil {
						first = &hs[0]
					}
				}
				if !allHit || first == nil {
					continue
				}
				h := *first
				if reason, sup := isSuppressed(rel, h, lines, sups, cd.RuleIde); sup {
					appendFinding(&findings, &fid, cd, rel, lang, h, conf.AiAuditFindingFalsePositive, "", reason, 0, nil, nil)
				} else {
					mconf, snote, mpath, mgraph := resolveConfidenceFor(cd, h, lines, preFlow, rel)
					appendFinding(&findings, &fid, cd, rel, lang, h, conf.AiAuditFindingPending, snote, "", mconf, mpath, mgraph)
				}
			}
			if len(findings) >= auditEngineMaxFindings {
				conf.LogDebug(conf.LogOption{LangKey: "ai.audit_engine-11"}, "", auditEngineMaxFindings, "条，提前结束规则匹配")
				break scanLoop
			}
		}
	}
	// AST 派生命中反生成候选（2026-09-14）：规则匹配阶段存在**文件级污染源门控**
	// （要求"源与被调 sink 同文件"），因此 `lib/run.php: runCmd($cmd){system($cmd)}` +
	// `web/a.php: runCmd($_GET 派生值)` 这种**跨文件 wrapper** 根本不产出候选 —— 真漏洞被漏掉。
	// AST 引擎不依赖该门控：它能判定"实参污染经形参到达被调方 sink"，并在**被调方 sink 行**给出命中
	// （带真实规则号，见 dataflow 的 paramSinkRule）。这里把这些"规则派生的已确认命中"补成候选，
	// 从而补齐跨文件 wrapper 的召回。去重键 = 文件+行+规则号，已由规则匹配产出的不再重复。
	if useAST {
		compiledById := make(map[string]*compiledAuditRule, len(compiled))
		for _, cr := range compiled {
			if cr.def.RuleIde != "" {
				compiledById[cr.def.RuleIde] = cr
			}
		}
		findings = appendMissingASTCandidates(s, findings, astRes, compiledById, &fid)
	}
	// 依赖成分分析（SCA，2026-09-14）：审计的"第三个维度"——
	// 规则库看源码写法、AST 数据流看污点可达，SCA 看引用的第三方组件版本有无已知漏洞。
	// 放在规则匹配之后：先保证源码发现，再用剩余配额补依赖发现（两者共享总量上限）。
	findings = append(findings, scaFindingsForSession(s, &fid)...)
	sort.SliceStable(findings, func(i, j int) bool {
		return findings[i].RiskLevel > findings[j].RiskLevel
	})
	if len(findings) > auditEngineMaxFindings {
		findings = findings[:auditEngineMaxFindings]
	}
	return findings
}

// appendMissingASTCandidates 把 AST 引擎的"规则派生已确认命中"补成候选发现（2026-09-14）。
//
// 背景：规则匹配阶段有**文件级污染源门控**（要求"源与被调 sink 同文件"），因此
// `lib/run.php: runCmd($cmd){system($cmd)}` + `web/a.php: runCmd($_GET 派生值)` 这种**跨文件 wrapper**
// 根本不产出候选 —— 真漏洞被漏掉。AST 引擎不受该门控限制：它能判定"实参污染经形参到达被调方 sink"，
// 并在**被调方 sink 行**给出带**真实规则号**的命中（dataflow 的 paramSinkRule 负责回填规则号）。
//
// 过滤口径**与正则候选路径保持一致**（否则会把规则刻意排除的用法加回来）：
// 规则可编译且对该语言/路径生效 → PatternContext 文件级前置 → PatternNot 行级排除 →
// 抑制规则（含路径/文件通配/行内容/内容哈希）→ 同 (文件,行,规则) 去重。
func appendMissingASTCandidates(s *Session, existing []conf.AiAuditFinding, astRes *engine.Result,
	compiledById map[string]*compiledAuditRule, fid *int) []conf.AiAuditFinding {
	if astRes == nil || len(astRes.Findings) == 0 || s.Task.AuditRuleSet == nil {
		return existing
	}
	defsById := make(map[string]conf.AiAuditRule, len(s.Task.AuditRuleSet.Rules))
	for _, r := range s.Task.AuditRuleSet.Rules {
		if r.RuleIde != "" {
			defsById[r.RuleIde] = r
		}
	}
	seen := make(map[string]bool, len(existing))
	for i := range existing {
		seen[existing[i].File+"|"+strconv.Itoa(existing[i].Line)+"|"+existing[i].RuleIde] = true
	}
	sups := compileAuditSuppresses(s.Task.AuditRuleSet.Suppress)
	fileCache := map[string][]string{} // 相对路径 → 文件行（避免同一文件重复读盘）
	readLines := func(rel string) []string {
		if ls, ok := fileCache[rel]; ok {
			return ls
		}
		var ls []string
		for _, root := range s.Task.AuditPackageDirs {
			if content, ok := readAuditTextFile(filepath.Join(root, filepath.FromSlash(rel))); ok {
				ls = strings.Split(string(content), "\n")
				break
			}
		}
		fileCache[rel] = ls
		return ls
	}

	out := existing
	added := 0
	for i := range astRes.Findings {
		fd := &astRes.Findings[i]
		if fd.File == "" || fd.RuleIde == "" || fd.Line <= 0 {
			continue
		}
		def, hasDef := defsById[fd.RuleIde]
		cr, hasRule := compiledById[fd.RuleIde]
		if !hasDef || !hasRule {
			continue // 合成规则号（跨函数/迭代回调等未经规则声明的）或规则未启用 → 不补
		}
		key := fd.File + "|" + strconv.Itoa(fd.Line) + "|" + fd.RuleIde
		if seen[key] {
			continue // 规则匹配已产出同一处，不重复
		}
		rel := fd.File
		lang := auditFileLanguage(rel)
		if l := def.Language; l != "" && l != "other" && l != lang {
			continue // 规则不适用于该语言
		}
		if !cr.pathMatches(rel) {
			continue // 路径过滤（include/exclude glob）
		}
		lines := readLines(rel)
		if len(lines) == 0 {
			continue // 读不到源码（文件不在审计包/已删）→ 不补，避免无源码依据的发现
		}
		lineText := ""
		if fd.Line-1 < len(lines) {
			lineText = strings.TrimSpace(lines[fd.Line-1])
		}
		content := strings.Join(lines, "\n")
		if cr.ctxRe != nil && !cr.ctxRe.MatchString(maskCode(content, auditMaskCfg())) {
			continue // 文件级前置条件不满足
		}
		h := auditHit{line: fd.Line, endLine: fd.EndLine, text: lineText, lineText: lineText}
		excluded := false
		for _, nre := range cr.notRes {
			if nre.MatchString(h.text) || nre.MatchString(h.lineText) {
				excluded = true
				break
			}
		}
		if excluded {
			continue // PatternNot 排除（与正则路径同口径）
		}
		if _, sup := isSuppressed(rel, h, lines, sups, def.RuleIde); sup {
			continue
		}
		seen[key] = true
		note := "AST 污点流命中（跨函数补报）：" + fd.Evidence
		if fd.Func != "" {
			note += "；位置 " + fd.Func
		}
		// AST 已确认污点可达 → 保持规则自身置信度（与"被 AST 确认"的既有语义一致）
		appendFinding(&out, fid, def, rel, lang, h, conf.AiAuditFindingPending, note, "",
			def.Confidence, astPathFromGraph(fd.Graph), astGraphToConf(fd.Graph))
		added++
		if len(out) >= auditEngineMaxFindings {
			break
		}
	}
	if added > 0 {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditEngine-04"}, "", added)
	}
	return out
}
