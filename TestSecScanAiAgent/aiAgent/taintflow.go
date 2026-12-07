package aiAgent

// ============================================================================
// taintflow —— 轻量数据流污点分析引擎（2026-08-30 设计阶段扩展）
// ============================================================================
// 定位：正则行级匹配之上的第二层分析，纯 Go 实现多语言支持（无外部解析器依赖）：
//   1) 词法遮蔽：字符串/注释内容替换为空格（保持行偏移），消除字符串内容误判；
//   2) 结构识别：函数定义（名称/形参/函数体行区间）、赋值语句、调用点（含实参 token）；
//   3) 污点不动点传播：
//      · 污染源正则命中的赋值右值 → 左值污染（证据=源行号）；
//      · 右值引用污染变量 → 继续传播；
//      · 调用已知名函数且实参污染 → 对应形参污染（函数间摘要）；
//      · 函数体 return 污染值 → 该函数返回值视为污染（x = F(...) 继续传播）；
//   4) sink 判定：命中行上引用污染变量 / 直接命中污染源 / 调用返回污染的函数 → 污点命中。
// 已知边界（后续路线：tree-sitter AST / 跨文件 / 字段敏感 / 别名与容器传播）：
//   - 仅同文件内分析；对象属性/数组元素按整变量粒度近似；
//   - 函数体区间按行近似（花括号语言按下一个 def，Python 按下一个 def）。
// ============================================================================

import (
	"regexp"
	"strconv"
	"strings"

	conf "github.com/AiAgent/confType"
)

// taintLangCfg 语言相关的词法/结构配置
type taintLangCfg struct {
	LineComments []string
	BlockOpen    string
	BlockClose   string
	StrDelims    []byte
	VarRef       *regexp.Regexp // 变量引用 token
	CallRe       *regexp.Regexp // 调用点：分组1=被调名（PHP 裸函数与 $obj->method 都要覆盖）
	Assign       *regexp.Regexp // 赋值：分组1=左值变量
	FuncDef      *regexp.Regexp // 函数定义：分组1=函数名
	CtrlKeywords map[string]bool
}

var taintReCache = map[string]*regexp.Regexp{}

func taintCachedRe(key, pattern string) *regexp.Regexp {
	if re, ok := taintReCache[key]; ok {
		return re
	}
	re := regexp.MustCompile(pattern)
	taintReCache[key] = re
	return re
}

func taintCtrlKeys(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// taintGraphMaxNodes 单条发现的污点图节点上限（2026-09-14）：防大审计包爆图/爆内存，
// 超限在 subGraph 反向 BFS 时截断（先保留靠近 sink 的层），并在图 Desc 侧不做额外标记。
const taintGraphMaxNodes = 400

var taintLangCfgs = map[string]*taintLangCfg{
	"php": {
		LineComments: []string{"//", "#"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'"', '\''},
		VarRef:       taintCachedRe("php-var", `\$[A-Za-z_]\w*`),
		CallRe:       taintCachedRe("php-call", `([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("php-asn", `(\$[A-Za-z_]\w*)\s*=[^=>]`),
		FuncDef:      taintCachedRe("php-fn", `function\s+&?(\w+)\s*\(`),
		CtrlKeywords: taintCtrlKeys("if", "elseif", "while", "for", "foreach", "switch", "catch", "match", "fn", "function"),
	},
	"go": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'"', '\'', '`'},
		VarRef:       taintCachedRe("go-var", `\b[A-Za-z_]\w*\b`),
		CallRe:       taintCachedRe("go-call", `\b([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("go-asn", `([A-Za-z_]\w*)\s*:?=[^=]`),
		FuncDef:      taintCachedRe("go-fn", `func\s+(?:\([^)]*\)\s*)?(\w+)\s*\(`),
		CtrlKeywords: taintCtrlKeys("if", "for", "switch", "func"),
	},
	"python": {
		LineComments: []string{"#"},
		StrDelims:    []byte{'"', '\''},
		VarRef:       taintCachedRe("py-var", `\b[A-Za-z_]\w*\b`),
		CallRe:       taintCachedRe("py-call", `\b([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("py-asn", `([A-Za-z_]\w*)\s*=[^=]`),
		FuncDef:      taintCachedRe("py-fn", `def\s+(\w+)\s*\(`),
		CtrlKeywords: taintCtrlKeys("if", "elif", "while", "for", "def", "with", "except"),
	},
	"java": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'\''},
		VarRef:       taintCachedRe("j-var", `\b[A-Za-z_]\w*\b`),
		CallRe:       taintCachedRe("j-call", `\b([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("j-asn", `([A-Za-z_]\w*)\s*=[^=]`),
		FuncDef:      taintCachedRe("j-fn", `\b([A-Za-z_]\w*)\s*\([^)]*\)\s*\{`),
		CtrlKeywords: taintCtrlKeys("if", "for", "while", "switch", "catch", "synchronized", "new", "return"),
	},
	"js-ts": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'"', '\'', '`'},
		VarRef:       taintCachedRe("js-var", `[A-Za-z_$][\w$]*`),
		CallRe:       taintCachedRe("js-call", `([A-Za-z_$][\w$]*)\s*\(`),
		Assign:       taintCachedRe("js-asn", `([A-Za-z_$][\w$]*)\s*=[^=>]`),
		FuncDef:      taintCachedRe("js-fn", `function\s+(\w+)\s*\(|(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s+)?\(`),
		CtrlKeywords: taintCtrlKeys("if", "for", "while", "switch", "catch", "function", "return"),
	},
	// ── 2026-09-14：以下为独立词法（此前 csharp/c/cpp 复用 java、ruby/未知复用 go，属近似）──
	"csharp": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims: []byte{'"', '\''},
		VarRef:    taintCachedRe("cs-var", `\b[A-Za-z_]\w*\b`),
		CallRe:    taintCachedRe("cs-call", `\b([A-Za-z_]\w*)\s*\(`),
		// 分组1=赋值左值标识符；`var x = / string x = / x =` 都能命中（正则自左向右在 x 处匹配）
		Assign:       taintCachedRe("cs-asn", `\b([A-Za-z_]\w*)\s*=[^=]`),
		FuncDef:      taintCachedRe("cs-fn", `\b([A-Za-z_]\w*)\s*\([^;{}]*\)\s*\{`),
		CtrlKeywords: taintCtrlKeys("if", "for", "foreach", "while", "switch", "catch", "return", "using", "lock", "get", "set", "new"),
	},
	"c": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'"', '\''},
		VarRef:       taintCachedRe("c-var", `\b[A-Za-z_]\w*\b`),
		CallRe:       taintCachedRe("c-call", `\b([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("c-asn", `\b([A-Za-z_]\w*)\s*=[^=]`),
		FuncDef:      taintCachedRe("c-fn", `\b([A-Za-z_]\w*)\s*\([^;{}]*\)\s*\{`),
		CtrlKeywords: taintCtrlKeys("if", "for", "while", "switch", "return", "sizeof", "do", "else"),
	},
	"cpp": {
		LineComments: []string{"//"},
		BlockOpen:    "/*", BlockClose: "*/",
		StrDelims:    []byte{'"', '\''},
		VarRef:       taintCachedRe("cpp-var", `\b[A-Za-z_]\w*\b`),
		CallRe:       taintCachedRe("cpp-call", `\b([A-Za-z_]\w*)\s*\(`),
		Assign:       taintCachedRe("cpp-asn", `\b([A-Za-z_]\w*)\s*=[^=]`),
		FuncDef:      taintCachedRe("cpp-fn", `\b([A-Za-z_]\w*)\s*\([^;{}]*\)\s*(?:const\s*)?\{`),
		CtrlKeywords: taintCtrlKeys("if", "for", "while", "switch", "return", "sizeof", "do", "else", "catch", "new", "delete", "template", "class", "struct", "namespace"),
	},
	"ruby": {
		LineComments: []string{"#"},
		BlockOpen:    "=begin", BlockClose: "=end",
		StrDelims:    []byte{'"', '\''},
		VarRef:       taintCachedRe("rb-var", `[@$]?[A-Za-z_]\w*[!?]?`),
		CallRe:       taintCachedRe("rb-call", `([A-Za-z_]\w*[!?]?)\s*\(`),
		Assign:       taintCachedRe("rb-asn", `([@$]?[A-Za-z_]\w*)\s*=[^=~>]`),
		FuncDef:      taintCachedRe("rb-fn", `def\s+(?:self\.)?([A-Za-z_]\w*[!?=]?)`),
		CtrlKeywords: taintCtrlKeys("if", "elsif", "unless", "while", "until", "for", "case", "when", "def", "do", "begin", "rescue", "ensure", "return"),
	},
}

// taintCfgFor 按语言取配置。
// 2026-09-14：csharp/c/cpp/ruby 均有独立词法；仅未知语言回退通用（go 词法，通用标识符/赋值/调用）。
func taintCfgFor(lang string) *taintLangCfg {
	if c, ok := taintLangCfgs[lang]; ok {
		return c
	}
	return taintLangCfgs["go"]
}

// maskCode 词法遮蔽：字符串/注释内容替换为空格（保持偏移与换行）
func maskCode(content string, cfg *taintLangCfg) string {
	out := []byte(content)
	i, n := 0, len(content)
	inStr := byte(0)
	for i < n {
		c := content[i]
		if inStr != 0 {
			out[i] = ' '
			if c == '\\' && i+1 < n { // 转义字符同样遮蔽
				out[i+1] = ' '
				i += 2
				continue
			}
			if c == inStr {
				inStr = 0
			}
			i++
			continue
		}
		handled := false
		for _, lc := range cfg.LineComments {
			if strings.HasPrefix(content[i:], lc) {
				for i < n && content[i] != '\n' {
					out[i] = ' '
					i++
				}
				handled = true
				break
			}
		}
		if handled {
			continue
		}
		if cfg.BlockOpen != "" && strings.HasPrefix(content[i:], cfg.BlockOpen) {
			end := strings.Index(content[i:], cfg.BlockClose)
			if end < 0 {
				end = n - i
			} else {
				end += len(cfg.BlockClose)
			}
			for j := 0; j < end && i < n; j++ {
				if content[i] != '\n' {
					out[i] = ' '
				}
				i++
			}
			continue
		}
		for _, d := range cfg.StrDelims {
			if c == d {
				inStr = d
				out[i] = ' '
				i++
				handled = true
				break
			}
		}
		if handled {
			continue
		}
		i++
	}
	return string(out)
}

// taintFuncDef 函数定义摘要
type taintFuncDef struct {
	name      string
	params    []string
	bodyStart int // 0-based，含 def 行
	bodyEnd   int // 0-based，不含
}

// taintAssign 赋值语句
type taintAssign struct {
	lhs    string
	rhs    string
	lineNo int // 1-based
}

// taintCallSite 调用点
type taintCallSite struct {
	callee string
	args   []string // 实参片段（遮蔽后）
	lineNo int
}

// taintFlow 单文件污点数据流（不动点结果）
type taintFlow struct {
	tainted    map[string]int              // 变量 → 污染源证据行号
	retTaint   map[string]int              // 函数名 → return 污染证据行号
	paramT     map[string]map[int]bool     // 函数名 → 形参下标 → 是否污染
	evi        map[string]string           // 变量 → 证据描述
	steps      map[string][]conf.TaintStep // 变量 → 污点路径步骤（source→propagate，最长链，供旧 TaintPath）
	funcs      map[string]*taintFuncDef    // 函数定义（跨文件摘要收集用）
	calls      []taintCallSite             // 调用点
	callsOrder []string                    // 函数定义顺序
	rel        string                      // 本文件相对路径（2026-09-13：步骤 File 标注）
	fnFile     map[string]string           // 函数名 → 定义文件（跨文件摘要步骤定位）

	// ── 多路径溯源（2026-09-14）──
	prov    *taintProv                          // 完整多路径 DAG（供 TaintGraph）
	retProv map[string][]conf.TaintStep         // 函数名 → return 污染最佳链（跨文件摘要传递用）
	parProv map[string]map[int][]conf.TaintStep // 函数名 → 形参下标 → 污染链（跨文件摘要传递用）
}

// caGlobalSummary 跨文件污点摘要（项目级，两遍法共享）
type caGlobalSummary struct {
	retTaint map[string]int                      // 函数名 → return 污染
	paramT   map[string]map[int]bool             // 函数名 → 形参下标 → 污染
	fnFile   map[string]string                   // 函数名 → 定义文件（2026-09-13：跨文件步骤带文件名）
	retProv  map[string][]conf.TaintStep         // 函数名 → return 污染链（2026-09-14：跨文件携带完整链）
	parProv  map[string]map[int][]conf.TaintStep // 函数名 → 形参下标 → 污染链
}

func newCaGlobalSummary() *caGlobalSummary {
	return &caGlobalSummary{
		retTaint: map[string]int{},
		paramT:   map[string]map[int]bool{},
		fnFile:   map[string]string{},
		retProv:  map[string][]conf.TaintStep{},
		parProv:  map[string]map[int][]conf.TaintStep{},
	}
}

// absorb 把单文件流的新增摘要吸收进全局（返回是否有变化）
func (g *caGlobalSummary) absorb(tf *taintFlow) bool {
	changed := false
	for fn, line := range tf.retTaint {
		if line > 0 && g.retTaint[fn] == 0 {
			g.retTaint[fn] = line
			changed = true
		}
	}
	for fn, m := range tf.paramT {
		for idx := range m {
			if g.paramT[fn] == nil {
				g.paramT[fn] = map[int]bool{}
			}
			if !g.paramT[fn][idx] {
				g.paramT[fn][idx] = true
				changed = true
			}
		}
	}
	// 函数定义文件（跨文件步骤标注用）：首次记录为准
	if tf.rel != "" {
		for fn := range tf.funcs {
			if g.fnFile[fn] == "" {
				g.fnFile[fn] = tf.rel
			}
		}
	}
	// 跨文件完整链摘要（2026-09-14）：首次记录为准（后续轮次若已存在不覆盖，避免抖动）
	for fn, steps := range tf.retProv {
		if len(steps) > 0 && len(g.retProv[fn]) == 0 {
			g.retProv[fn] = steps
			changed = true
		}
	}
	for fn, m := range tf.parProv {
		for idx, steps := range m {
			if len(steps) == 0 {
				continue
			}
			if g.parProv[fn] == nil {
				g.parProv[fn] = map[int][]conf.TaintStep{}
			}
			if len(g.parProv[fn][idx]) == 0 {
				g.parProv[fn][idx] = steps
				changed = true
			}
		}
	}
	return changed
}

// splitTopArgs 提取 open 位置之后第一层括号内的实参（顶层逗号切分）
func splitTopArgs(ln string, open int, stopAtClose bool) []string {
	var args []string
	depth := 0
	var cur strings.Builder
	for j := open; j < len(ln); j++ {
		c := ln[j]
		switch c {
		case '(':
			depth++
			if depth == 1 {
				continue
			}
		case ')':
			depth--
			if depth == 0 {
				if strings.TrimSpace(cur.String()) != "" {
					args = append(args, cur.String())
				}
				if stopAtClose {
					return args
				}
				cur.Reset()
				depth = 0
				continue
			}
			cur.WriteByte(c)
		case ',':
			if depth == 1 {
				if strings.TrimSpace(cur.String()) != "" {
					args = append(args, cur.String())
				}
				cur.Reset()
				continue
			}
			cur.WriteByte(c)
		default:
			if depth >= 1 {
				cur.WriteByte(c)
			}
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		args = append(args, cur.String())
	}
	return args
}

// buildTaintFlow 构建同文件污点数据流（不动点迭代，≤4 轮）
// rel：本文件相对审计包路径（写进步骤 File，供面板做跨文件标注；空串表示未参与项目级分析）。
func buildTaintFlow(lines []string, cfg *taintLangCfg, sources []*regexp.Regexp, g *caGlobalSummary, rel string) *taintFlow {
	masked := make([]string, len(lines))
	for i, ln := range lines {
		masked[i] = maskCode(ln, cfg)
	}

	// 1) 函数定义（名称/形参/函数体区间）
	funcs := map[string]*taintFuncDef{}
	var order []string
	for i, ln := range masked {
		m := cfg.FuncDef.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		fname := m[1]
		if fname == "" || cfg.CtrlKeywords[fname] {
			continue
		}
		var params []string
		if open := strings.Index(ln, "("); open >= 0 {
			for _, seg := range splitTopArgs(ln, open, false) {
				for _, tok := range cfg.VarRef.FindAllString(seg, -1) {
					if !cfg.CtrlKeywords[tok] {
						params = append(params, tok)
					}
				}
			}
		}
		if _, dup := funcs[fname]; !dup {
			order = append(order, fname)
		}
		funcs[fname] = &taintFuncDef{name: fname, params: params, bodyStart: i}
	}
	// 函数体区间：到下一个 def 行或文件尾
	for i, fname := range order {
		end := len(lines)
		for j := i + 1; j < len(order); j++ {
			if e := funcs[order[j]].bodyStart; e > funcs[fname].bodyStart {
				end = e
				break
			}
		}
		funcs[fname].bodyEnd = end
	}

	tf := &taintFlow{
		tainted:  map[string]int{},
		retTaint: map[string]int{},
		paramT:   map[string]map[int]bool{},
		evi:      map[string]string{},
		steps:    map[string][]conf.TaintStep{},
		funcs:    map[string]*taintFuncDef{},
		calls:    []taintCallSite{},
		rel:      rel,
		fnFile:   map[string]string{},
		prov:     newTaintProv(),
		retProv:  map[string][]conf.TaintStep{},
		parProv:  map[string]map[int][]conf.TaintStep{},
	}
	// 跨文件摘要种子：全局已知的返回污染/形参污染灌入本文件流
	if g != nil {
		for fn, line := range g.retTaint {
			tf.retTaint[fn] = line
		}
		for fn, m := range g.paramT {
			if tf.paramT[fn] == nil {
				tf.paramT[fn] = map[int]bool{}
			}
			for idx := range m {
				tf.paramT[fn][idx] = true
			}
		}
		for fn, file := range g.fnFile {
			tf.fnFile[fn] = file
		}
		// 跨文件完整链（2026-09-14）：他文件的 return/形参污染链，供本文件物化为跨文件节点
		for fn, steps := range g.retProv {
			if len(tf.retProv[fn]) == 0 {
				tf.retProv[fn] = steps
			}
		}
		for fn, m := range g.parProv {
			if tf.parProv[fn] == nil {
				tf.parProv[fn] = map[int][]conf.TaintStep{}
			}
			for idx, steps := range m {
				if len(tf.parProv[fn][idx]) == 0 {
					tf.parProv[fn][idx] = steps
				}
			}
		}
	}
	tf.funcs = funcs
	tf.callsOrder = order

	// 2) 收集赋值与调用点
	var assigns []taintAssign
	callRe := cfg.CallRe // CallRe 自带 \( 与分组
	for i, ln := range masked {
		if am := cfg.Assign.FindStringSubmatch(ln); am != nil && strings.TrimSpace(am[1]) != "" {
			idx := strings.Index(ln, "=")
			assigns = append(assigns, taintAssign{lhs: am[1], rhs: ln[idx+1:], lineNo: i + 1})
		}
		for _, loc := range callRe.FindAllStringSubmatchIndex(ln, -1) {
			name := ln[loc[2]:loc[3]]
			if cfg.CtrlKeywords[name] {
				continue
			}
			tf.calls = append(tf.calls, taintCallSite{callee: name, args: splitTopArgs(ln, loc[3], true), lineNo: i + 1})
		}
	}

	// 3) 每行污染源预判
	lineHasSource := make([]bool, len(lines))
	for i, ln := range masked {
		for _, re := range sources {
			if re.MatchString(ln) {
				lineHasSource[i] = true
				break
			}
		}
	}

	// 3) 不动点传播（≤4 轮）
	for round := 0; round < 4; round++ {
		changed := false
		// 3a) 赋值传播：右值含污染源 / 污染变量 / 返回污染函数 → 左值污染。
		// 2026-09-14：收集"全部贡献者"（不再命中第一个就 break），多贡献者 → 多父节点 → 多路径可达 DAG；
		// 同一变量多次赋值也累积（重赋值不丢路径），靠节点/边去重与 ≤4 轮不动点收敛。
		for _, a := range assigns {
			trimmed := strings.TrimSpace(a.rhs)
			if len(trimmed) > 120 {
				trimmed = trimmed[:120] + "…"
			}
			created := false
			var parents []int
			var propSteps []conf.TaintStep // 继承的最优父链
			srcLine := 0
			fromSourceOnly := false

			// (1) 右值直接含污染源
			for _, re := range sources {
				if !re.MatchString(a.rhs) {
					continue
				}
				desc := "污染源赋值: " + trimmed
				id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "source", Label: "污染源: " + trimmed,
					Desc: desc, File: tf.rel, Func: tf.funcAt(a.lineNo), Line: a.lineNo})
				created = created || isNew
				parents = append(parents, id)
				propSteps = []conf.TaintStep{{Line: a.lineNo, Kind: "source", Desc: desc, File: tf.rel, Func: tf.funcAt(a.lineNo)}}
				srcLine = a.lineNo
				fromSourceOnly = true
				break // 同一右值命中多个源正则只记一次（源类型去重）
			}
			// (2) 右值引用污染变量（收集全部变量与其全部节点 → 多路径）
			for v, evLine := range tf.tainted {
				if !taintVarRe(v).MatchString(a.rhs) {
					continue
				}
				fromSourceOnly = false
				ids := tf.prov.varNodes[v]
				if len(ids) == 0 {
					id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "propagate", Label: v,
						Desc: "污染变量 " + v, File: tf.rel, Func: tf.funcAt(a.lineNo), Line: a.lineNo})
					created = created || isNew
					ids = []int{id}
				}
				parents = append(parents, ids...)
				if srcLine == 0 || (evLine > 0 && evLine < srcLine) {
					srcLine = evLine
				}
				if len(tf.steps[v]) > len(propSteps) {
					propSteps = append([]conf.TaintStep{}, tf.steps[v]...)
				}
			}
			// (3) 右值调用"返回污染"函数（同文件取节点；跨文件物化摘要链）
			for fn, evLine := range tf.retTaint {
				if evLine <= 0 || !taintVarRe(fn).MatchString(a.rhs) {
					continue
				}
				fromSourceOnly = false
				ids := tf.prov.retNodes[fn]
				if len(ids) == 0 {
					if s := tf.retProv[fn]; len(s) > 0 {
						ids = tf.prov.materializeSteps(s)
					}
					if len(ids) == 0 {
						id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "source", Label: "跨文件 " + fn + "()",
							Desc: "跨文件：调用 " + fn + "()，其返回值受污染", File: tf.fnFile[fn], Func: fn})
						created = created || isNew
						ids = []int{id}
					}
				}
				parents = append(parents, ids...)
				if srcLine == 0 || (evLine > 0 && evLine < srcLine) {
					srcLine = evLine
				}
				if len(propSteps) == 0 {
					f := tf.fnFile[fn]
					desc := "经返回污染函数调用传播"
					if f != "" && f != tf.rel {
						desc = "跨文件：调用 " + fn + "()（定义于 " + f + "），其返回值受污染"
					}
					propSteps = []conf.TaintStep{{Line: a.lineNo, Kind: "propagate", Desc: desc, File: f, Func: fn}}
				}
			}
			if len(parents) == 0 {
				continue
			}
			// 左值节点：仅由"本行污染源"赋值 → source；其余（传播/重赋值/函数返回）→ propagate
			nodeKind := "propagate"
			nodeDesc := "经赋值传播: " + trimmed
			if fromSourceOnly && srcLine == a.lineNo {
				nodeKind = "source"
				nodeDesc = "污染源赋值: " + trimmed
			}
			lhsID, isNewNode := tf.prov.addNode(conf.TaintNode{Kind: nodeKind, Label: a.lhs,
				Desc: nodeDesc, File: tf.rel, Func: tf.funcAt(a.lineNo), Line: a.lineNo})
			created = created || isNewNode
			for _, pid := range dedupInts(parents) {
				if tf.prov.link(pid, lhsID) {
					created = true
				}
			}
			tf.prov.addVarNodes(a.lhs, lhsID)
			if tf.tainted[a.lhs] == 0 {
				if srcLine > 0 {
					tf.tainted[a.lhs] = srcLine
				} else {
					tf.tainted[a.lhs] = a.lineNo
				}
				created = true
			}
			tf.evi[a.lhs] = "源@L" + strconv.Itoa(tf.tainted[a.lhs]) + " → 赋值@L" + strconv.Itoa(a.lineNo)
			// 线性链（旧 TaintPath）：取最长父链 + 当前赋值
			cur := conf.TaintStep{Line: a.lineNo, Kind: nodeKind, Desc: nodeDesc, File: tf.rel, Func: tf.funcAt(a.lineNo)}
			if nodeKind == "source" {
				tf.steps[a.lhs] = []conf.TaintStep{cur}
			} else if len(tf.steps[a.lhs]) < len(propSteps)+1 {
				tf.steps[a.lhs] = append(append([]conf.TaintStep{}, propSteps...), cur)
			}
			if created {
				changed = true
			}
		}
		// 3b) 实参污染 → 形参污染（函数间摘要；同时记录溯源节点供多路径图）
		for _, c := range tf.calls {
			fdef, ok := tf.funcs[c.callee]
			if !ok {
				continue
			}
			for ai, arg := range c.args {
				if ai >= len(fdef.params) {
					break
				}
				infected := lineHasSource[c.lineNo-1]
				var pids []int
				if infected {
					id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "source", Label: "污染源(调用行)",
						Desc: "调用行含污染源", File: tf.rel, Func: tf.funcAt(c.lineNo), Line: c.lineNo})
					if isNew {
						changed = true
					}
					pids = append(pids, id)
				}
				for v := range tf.tainted {
					if taintVarRe(v).MatchString(arg) {
						infected = true
						pids = append(pids, tf.prov.varNodes[v]...)
					}
				}
				if !infected {
					continue
				}
				if tf.paramT[c.callee] == nil {
					tf.paramT[c.callee] = map[int]bool{}
				}
				if !tf.paramT[c.callee][ai] {
					tf.paramT[c.callee][ai] = true
					changed = true
				}
				if tf.prov.parNodes[c.callee] == nil {
					tf.prov.parNodes[c.callee] = map[int][]int{}
				}
				tf.prov.parNodes[c.callee][ai] = dedupInts(append(tf.prov.parNodes[c.callee][ai], pids...))
			}
		}
		// 3c) 函数间摘要落地：污染形参进污点表 + DAG；return 污染 → 返回值污染（多 return 累积多路径）
		for _, fname := range tf.callsOrder {
			fdef := tf.funcs[fname]
			for pi, p := range fdef.params {
				if !tf.paramT[fname][pi] {
					continue
				}
				id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "source", Label: "形参 " + p,
					Desc: "形参（函数间摘要：调用点实参污染）", File: tf.rel, Func: fname, Line: fdef.bodyStart + 1})
				if isNew {
					changed = true
				}
				for _, pid := range tf.prov.parNodes[fname][pi] {
					if tf.prov.link(pid, id) {
						changed = true
					}
				}
				tf.prov.addVarNodes(p, id)
				if tf.parProv[fname] == nil {
					tf.parProv[fname] = map[int][]conf.TaintStep{}
				}
				if len(tf.parProv[fname][pi]) == 0 {
					tf.parProv[fname][pi] = []conf.TaintStep{{Line: fdef.bodyStart + 1, Kind: "source",
						Desc: "形参（函数间摘要：调用点实参污染）", File: tf.rel, Func: fname}}
				}
				if tf.tainted[p] == 0 {
					tf.tainted[p] = fdef.bodyStart + 1
					tf.evi[p] = "形参（函数间摘要：调用点实参污染）"
					tf.steps[p] = []conf.TaintStep{{Line: fdef.bodyStart + 1, Kind: "source",
						Desc: "形参（函数间摘要：调用点实参污染）", File: tf.rel, Func: fname}}
					changed = true
				}
			}
			// return 污染：每个 return 行都建节点（多 return → 多路径），不再"已有即跳过"
			for li := fdef.bodyStart; li < fdef.bodyEnd && li < len(lines); li++ {
				ln := masked[li]
				if !strings.Contains(ln, "return") {
					continue
				}
				retHit := lineHasSource[li]
				var pids []int
				if retHit {
					id, isNew := tf.prov.addNode(conf.TaintNode{Kind: "source", Label: "污染源(return 行)",
						Desc: "return 行含污染源", File: tf.rel, Func: fname, Line: li + 1})
					if isNew {
						changed = true
					}
					pids = append(pids, id)
				}
				var best []conf.TaintStep
				for v := range tf.tainted {
					if !taintVarRe(v).MatchString(ln) {
						continue
					}
					retHit = true
					pids = append(pids, tf.prov.varNodes[v]...)
					if len(tf.steps[v]) > len(best) {
						best = append([]conf.TaintStep{}, tf.steps[v]...)
					}
				}
				if !retHit {
					continue
				}
				rid, isNew := tf.prov.addNode(conf.TaintNode{Kind: "propagate", Label: "return " + fname,
					Desc: "函数 " + fname + " 返回值受污染", File: tf.rel, Func: fname, Line: li + 1})
				if isNew {
					changed = true
				}
				for _, pid := range dedupInts(pids) {
					if tf.prov.link(pid, rid) {
						changed = true
					}
				}
				tf.prov.retNodes[fname] = dedupInts(append(tf.prov.retNodes[fname], rid))
				if tf.retTaint[fname] == 0 {
					tf.retTaint[fname] = li + 1
					changed = true
				}
				if len(tf.retProv[fname]) == 0 {
					tf.retProv[fname] = append(append([]conf.TaintStep{}, best...),
						conf.TaintStep{Line: li + 1, Kind: "propagate", Desc: "return 污染", File: tf.rel, Func: fname})
				}
			}
		}
		if !changed {
			break
		}
	}
	return tf
}

// funcAt 返回包含指定行（1-based）的函数名（取同文件函数定义表中区间最小的最内层函数）；
// 找不到返回空串。2026-09-13：供步骤 Func 标注（面板胶囊显示「函数名 : L行」）。
func (t *taintFlow) funcAt(lineNo int) string {
	if t == nil || lineNo <= 0 {
		return ""
	}
	best := ""
	bestStart := -1
	for _, f := range t.funcs {
		if f == nil {
			continue
		}
		if lineNo-1 >= f.bodyStart && lineNo-1 < f.bodyEnd && f.bodyStart > bestStart {
			best, bestStart = f.name, f.bodyStart
		}
	}
	return best
}

// ============================================================================
// 多路径溯源图（2026-09-14 新增）
// ============================================================================
// 目的：把"变量 → 一条最长步骤链"升级为"变量 → 若干污染事实节点 + 贡献边"的有向图，
// 从而表达「多路径可达」：同一 sink 可由多个入口/多次赋值/跨文件调用到达，共享前缀只存一份。
// 方向：Edge.From → Edge.To 即 source → propagate → sink 的正向数据流方向。

// taintProv 单文件污点溯源图
type taintProv struct {
	nodes    []conf.TaintNode
	edges    []conf.TaintEdge
	nodeIdx  map[string]int           // 去重键 → 节点下标
	edgeSet  map[[2]int]bool          // 边去重
	varNodes map[string][]int         // 变量 → 污染它的节点集合（多路径）
	retNodes map[string][]int         // 函数名 → return 污染节点集合
	parNodes map[string]map[int][]int // 函数名 → 形参下标 → 污染节点集合
}

func newTaintProv() *taintProv {
	return &taintProv{
		nodeIdx:  map[string]int{},
		edgeSet:  map[[2]int]bool{},
		varNodes: map[string][]int{},
		retNodes: map[string][]int{},
		parNodes: map[string]map[int][]int{},
	}
}

// provKey 节点去重键（同文件同位置同类型同标签视为同一节点）
func provKey(n conf.TaintNode) string {
	return n.Kind + "\x00" + n.File + "\x00" + strconv.Itoa(n.Line) + "\x00" + n.Func + "\x00" + n.Label
}

// addNode 新增/复用节点，返回节点下标与"是否新建"
func (p *taintProv) addNode(n conf.TaintNode) (int, bool) {
	if p == nil {
		return -1, false
	}
	k := provKey(n)
	if id, ok := p.nodeIdx[k]; ok {
		return id, false
	}
	id := len(p.nodes)
	n.Id = id
	p.nodes = append(p.nodes, n)
	p.nodeIdx[k] = id
	return id, true
}

// link 建边（去重、禁自环），返回"是否新建"
func (p *taintProv) link(from, to int) bool {
	if p == nil || from < 0 || to < 0 || from == to {
		return false
	}
	key := [2]int{from, to}
	if p.edgeSet[key] {
		return false
	}
	p.edgeSet[key] = true
	p.edges = append(p.edges, conf.TaintEdge{From: from, To: to})
	return true
}

// addVarNodes 把节点并入变量映射（去重）
func (p *taintProv) addVarNodes(varName string, ids ...int) {
	if p == nil || varName == "" {
		return
	}
	for _, id := range ids {
		if id < 0 {
			continue
		}
		dup := false
		for _, e := range p.varNodes[varName] {
			if e == id {
				dup = true
				break
			}
		}
		if !dup {
			p.varNodes[varName] = append(p.varNodes[varName], id)
		}
	}
}

// materializeSteps 把一串步骤按序物化为节点并链式连边，返回按序节点下标。
// 用于跨文件摘要传递：步骤自带 File/Func，故跨文件节点会带上定义文件。
func (p *taintProv) materializeSteps(steps []conf.TaintStep) []int {
	if p == nil || len(steps) == 0 {
		return nil
	}
	ids := make([]int, 0, len(steps))
	var prev = -1
	for _, st := range steps {
		label := st.Desc
		if label == "" {
			label = st.Kind
		}
		id, _ := p.addNode(conf.TaintNode{
			Kind: st.Kind, Label: label, Desc: st.Desc, File: st.File, Func: st.Func, Line: st.Line,
		})
		if prev >= 0 {
			p.link(prev, id)
		}
		ids = append(ids, id)
		prev = id
	}
	return ids
}

// subGraph 由 sink 节点反向可达得到子图（source→sink 正向边），并重排下标。
// 上限 taintGraphMaxNodes；超限时截断（先保留靠近 sink 的层）。
func (p *taintProv) subGraph(sinkNode conf.TaintNode, sinkParents []int) *conf.TaintGraph {
	if p == nil {
		return nil
	}
	sinkID, _ := p.addNode(sinkNode)
	for _, pid := range sinkParents {
		p.link(pid, sinkID)
	}
	// 反向 BFS（沿 To→From），收集可达节点
	rev := map[int][]int{}
	for _, e := range p.edges {
		rev[e.To] = append(rev[e.To], e.From)
	}
	seen := map[int]bool{sinkID: true}
	queue := []int{sinkID}
	order := []int{sinkID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, pa := range rev[cur] {
			if !seen[pa] {
				seen[pa] = true
				order = append(order, pa)
				if len(order) >= taintGraphMaxNodes {
					break
				}
				queue = append(queue, pa)
			}
		}
		if len(order) >= taintGraphMaxNodes {
			break
		}
	}
	// 重排下标
	remap := make(map[int]int, len(order))
	nodes := make([]conf.TaintNode, 0, len(order))
	for _, old := range order {
		remap[old] = len(nodes)
		n := p.nodes[old]
		n.Id = len(nodes)
		nodes = append(nodes, n)
	}
	edges := make([]conf.TaintEdge, 0, len(p.edges))
	for _, e := range p.edges {
		f, okF := remap[e.From]
		t, okT := remap[e.To]
		if okF && okT {
			edges = append(edges, conf.TaintEdge{From: f, To: t})
		}
	}
	if len(nodes) == 0 {
		return nil
	}
	return &conf.TaintGraph{Nodes: nodes, Edges: edges}
}

// bestPathForVars 从多个变量里取最长步骤链（旧 TaintPath 的"最佳线性路径"语义）
func (t *taintFlow) bestPathForVars(vars []string) []conf.TaintStep {
	var best []conf.TaintStep
	for _, v := range vars {
		if s := t.steps[v]; len(s) > len(best) {
			best = append([]conf.TaintStep{}, s...)
		}
	}
	return best
}

// sinkGraphDetailed 判定命中 + 产出多路径图（source→sink）与最长线性链。
// hitLineNo：命中行号（sink 节点行号，1-based）。
func (t *taintFlow) sinkGraphDetailed(hitText, hitLine string, sources []*regexp.Regexp, hitLineNo int) (bool, string, *conf.TaintGraph, []conf.TaintStep) {
	// 命中行直接含污染源：建单节点图（source=sink 同点场景仍给出一跳链）
	direct := false
	for _, re := range sources {
		if re.MatchString(hitText) || re.MatchString(hitLine) {
			direct = true
			break
		}
	}
	// 收集命中行引用到的污染变量及其溯源节点
	var hitVars []string
	var parents []int
	for v := range t.tainted {
		if taintVarRe(v).MatchString(hitText) || taintVarRe(v).MatchString(hitLine) {
			hitVars = append(hitVars, v)
			parents = append(parents, t.prov.varNodes[v]...)
		}
	}
	if len(parents) == 0 && !direct {
		// 兜底：命中行引用了污染变量但该变量没有溯源节点（异常/历史种子）→
		// 用最长线性链物化一个最小图，避免"有污点却判定未命中"导致置信度被误降。
		best := t.bestPathForVars(hitVars)
		if len(best) == 0 {
			return false, "", nil, nil
		}
		p := newTaintProv()
		ids := p.materializeSteps(best)
		if len(ids) == 0 {
			return false, "", nil, nil
		}
		sinkNode := conf.TaintNode{Kind: "sink", Label: taintSinkLabel(hitText, hitLine), Line: hitLineNo,
			File: t.rel, Func: t.funcAt(hitLineNo), Desc: "sink 命中"}
		g := p.subGraph(sinkNode, []int{ids[len(ids)-1]})
		return true, "污点流追踪命中（线性链降级）", g,
			append(append([]conf.TaintStep{}, best...), conf.TaintStep{Line: -1, Kind: "sink", Desc: "sink 命中"})
	}
	if len(parents) == 0 && direct {
		// 污染源直接出现在参数中：无溯源链，给一个最小图（source → sink）
		p := newTaintProv()
		srcID, _ := p.addNode(conf.TaintNode{Kind: "source", Label: "污染源(调用参数内联)", Line: -1})
		sink := conf.TaintNode{Kind: "sink", Label: taintSinkLabel(hitText, hitLine), Line: hitLineNo, File: t.rel, Func: t.funcAt(hitLineNo),
			Desc: "污染源直接出现在调用参数中（高可信）"}
		g := p.subGraph(sink, []int{srcID})
		return true, "污染源直接出现在调用参数中（高可信）", g, nil
	}
	sinkLabel := taintSinkLabel(hitText, hitLine)
	sinkNode := conf.TaintNode{Kind: "sink", Label: sinkLabel, Line: hitLineNo, File: t.rel, Func: t.funcAt(hitLineNo), Desc: "sink 命中"}
	g := t.prov.subGraph(sinkNode, dedupInts(parents))
	best := t.bestPathForVars(hitVars)
	if len(best) > 0 {
		best = append(best, conf.TaintStep{Line: -1, Kind: "sink", Desc: "sink 命中"})
	}
	ev := "污点流追踪命中"
	if len(hitVars) > 1 {
		ev += "（多路径可达：" + strconv.Itoa(len(hitVars)) + " 个污染变量）"
	}
	return true, ev, g, best
}

// taintSinkLabel 从命中文本提取 sink 短标签（函数名优先，否则截断文本）
func taintSinkLabel(hitText, hitLine string) string {
	src := strings.TrimSpace(hitText)
	if src == "" {
		src = strings.TrimSpace(hitLine)
	}
	if m := regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*\(`).FindStringSubmatch(src); m != nil {
		return m[1] + "()"
	}
	if len(src) > 40 {
		src = src[:40] + "…"
	}
	if src == "" {
		return "sink"
	}
	return src
}

// dedupInts 去重并保序
func dedupInts(in []int) []int {
	if len(in) == 0 {
		return in
	}
	seen := make(map[int]bool, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v < 0 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// sinkHitDetailed 判定 + 返回完整污点路径（source→propagate→sink 步骤，最长链，供旧 TaintPath）
func (t *taintFlow) sinkHitDetailed(hitText, hitLine string, sources []*regexp.Regexp) (bool, string, []conf.TaintStep) {
	for _, re := range sources {
		if re.MatchString(hitText) || re.MatchString(hitLine) {
			return true, "污染源直接出现在调用参数中（高可信）", nil
		}
	}
	var best []conf.TaintStep
	for v := range t.tainted {
		if taintVarRe(v).MatchString(hitText) || taintVarRe(v).MatchString(hitLine) {
			if len(t.steps[v]) > len(best) {
				steps := append([]conf.TaintStep{}, t.steps[v]...)
				steps = append(steps, conf.TaintStep{Line: -1, Kind: "sink", Desc: "sink 命中"})
				best = steps
			}
		}
	}
	if len(best) == 0 {
		return false, "", nil
	}
	return true, "污点流追踪命中", best
}

// sinkHit 判定命中行是否处于污染数据流上；返回命中与否 + 证据描述
func (t *taintFlow) sinkHit(hitText, hitLine string, sources []*regexp.Regexp) (bool, string) {
	for _, re := range sources {
		if re.MatchString(hitText) || re.MatchString(hitLine) {
			return true, "污染源直接出现在调用参数中（高可信）"
		}
	}
	for v, srcLine := range t.tainted {
		if taintVarRe(v).MatchString(hitText) || taintVarRe(v).MatchString(hitLine) {
			ev := "污点流：" + v
			if srcLine > 0 {
				ev += "（源@L" + strconv.Itoa(srcLine) + "）"
			}
			if e, ok := t.evi[v]; ok && e != "" {
				ev += " " + e
			}
			return true, ev
		}
	}
	return false, ""
}

// auditMaskCfg 模式匹配遮蔽配置：仅注释（// 与 #、/* */）。
// 注意：字符串内容不遮蔽——SQL/格式串等漏洞特征本身就在字符串里。
func auditMaskCfg() *taintLangCfg {
	return &taintLangCfg{
		LineComments: []string{"//", "#"},
		BlockOpen:    "/*", BlockClose: "*/",
	}
}
