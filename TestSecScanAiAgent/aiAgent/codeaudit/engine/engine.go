package engine

// engine.go —— 代码审计 AST 引擎（2026-09-14）
//
// 职责：把「审计包文件 + 规则库快照」变成「带真实数据流链路的发现」。
//  1) 用 wasmrt（tree-sitter wasm + wazero）把每个文件解析成 AST；
//  2) 用 ir 层构造成语言无关的 IR 工程；
//  3) 把规则库（AiAuditRule 的 Pattern/TaintSource/TaintSanitizer）**编译成 AST 原生声明**
//     —— 正则只用来判定"这个表达式是不是源""这个调用是不是危险点"，污点传播完全在 AST 上做；
//  4) 叠加框架模型（models.go）的 Source/Sink/Sanitizer 提高精度；
//  5) 运行过程间字段敏感数据流，产出多路径污点图。
//
// 与旧引擎的关系：旧 `taintflow.go` 是"正则 + 行级近似"，本引擎是"AST + 过程间字段敏感"。
// 两者可并存；由调用方决定用哪个（见 aiAgent/audit_engine.go 的 AST 分支与回退）。

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/AiAgent/aiAgent/codeaudit/dataflow"
	"github.com/AiAgent/aiAgent/codeaudit/ir"
	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
	conf "github.com/AiAgent/confType"
)

// File 待分析文件
type File struct {
	Path    string // 审计包内相对路径（正斜杠）
	Content []byte
}

// Options 引擎选项
type Options struct {
	UseModels        bool // 是否叠加框架模型（默认 true）
	PropagateUnknown bool // 未知调用保守传播（默认 true）
	MaxIter          int
	MaxNodes         int
	Concurrency      int // 解析/构建 IR 的并发度（默认 4）
}

// Findings 分析结果：扁平列表 + 按 (文件, 行) 索引（供把规则命中回连到数据流结论）
type Result struct {
	Findings []dataflow.Finding
	byLine   map[string]map[int]*dataflow.Finding
	Stats    Stats
}

// Stats 运行统计（日志/可观测）
type Stats struct {
	Files       int
	Parsed      int
	ParseFailed int
	Funcs       int
	Rules       int
	Sources     int
	Sinks       int
	Sanitizers  int
	Findings    int
	Unsupported int
}

// At 取某文件某行最佳命中（同一行多条时取置信度最高者）
func (r *Result) At(file string, line int) *dataflow.Finding {
	if r == nil || r.byLine == nil {
		return nil
	}
	m := r.byLine[file]
	if m == nil {
		return nil
	}
	return m[line]
}

// Analyze 解析文件 → 构建 IR → 编译规则为 AST 声明 → 运行数据流分析
func Analyze(rt *wasmrt.Runtime, files []File, rules *conf.AiAuditRuleSet, opt Options) (*Result, error) {
	if rt == nil {
		return nil, fmt.Errorf("AST 运行时未初始化")
	}
	if opt.Concurrency <= 0 {
		opt.Concurrency = 4
	}
	if !opt.UseModels && !opt.PropagateUnknown {
		// 两者都为 false 是调用方显式关闭；此处不覆盖
	}
	res := &Result{byLine: map[string]map[int]*dataflow.Finding{}}

	// 1) 解析 + 构建 IR（并发；每文件独立，失败仅跳过该文件）
	type job struct {
		idx  int
		file File
		lang string
		id   int
	}
	var jobs []job
	for _, f := range files {
		lang := ir.LangForPath(f.Path)
		if lang == "" {
			res.Stats.Unsupported++
			continue
		}
		id, ok := rt.LangID(lang)
		if !ok {
			res.Stats.Unsupported++
			continue
		}
		jobs = append(jobs, job{idx: len(jobs), file: f, lang: lang, id: id})
	}
	res.Stats.Files = len(files)

	parsed := make([]*ir.File, len(jobs))
	sem := make(chan struct{}, opt.Concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			tree, err := rt.Parse(j.id, j.file.Content)
			if err != nil {
				mu.Lock()
				res.Stats.ParseFailed++
				mu.Unlock()
				return
			}
			f := ir.BuildFile(tree, j.file.Content, j.file.Path, j.lang)
			mu.Lock()
			parsed[j.idx] = f
			mu.Unlock()
		}(jobs[i])
	}
	wg.Wait()

	project := &ir.Project{}
	for _, f := range parsed {
		if f == nil {
			continue
		}
		project.Files = append(project.Files, f)
		res.Stats.Parsed++
		res.Stats.Funcs += len(f.Funcs)
	}
	if len(project.Files) == 0 {
		return res, nil
	}

	// 2) 规则库 → AST 声明 + 框架模型
	cfg := BuildConfig(rules, opt)
	res.Stats.Rules = len(cfg.Sources) + len(cfg.Sinks) + len(cfg.Sanitizers)
	res.Stats.Sources = len(cfg.Sources)
	res.Stats.Sinks = len(cfg.Sinks)
	res.Stats.Sanitizers = len(cfg.Sanitizers)

	// 3) 数据流分析
	res.Findings = dataflow.Analyze(project, cfg)
	res.Stats.Findings = len(res.Findings)
	for i := range res.Findings {
		fd := &res.Findings[i]
		m := res.byLine[fd.File]
		if m == nil {
			m = map[int]*dataflow.Finding{}
			res.byLine[fd.File] = m
		}
		if old := m[fd.Line]; old == nil || fd.Confidence > old.Confidence {
			m[fd.Line] = fd
		}
	}
	return res, nil
}

// BuildConfig 把规则库 + 框架模型编译成 dataflow.Config。
// 规则库语义映射：
//   - rule.Pattern        → 正则 Sink（危险调用）
//   - rule.AstSinks       → AST 原生声明（路径形态，2026-09-14）：完整路径精确匹配，
//     以 `.` 开头表示**路径后缀**匹配（实例方法型）；与正则**并集**，非替换
//   - rule.TaintSource    → 正则 Source（污染源）
//   - rule.TaintSanitizer → 正则 Sanitizer（净化）
//   - rule.Language       → 具体语言集合（js-ts 展开为 javascript/typescript/tsx；空/other=全部）
//
// 规则的语言/风险/规则号随 Sink 一起带出，命中的发现可直接回填 ruleIde。
func BuildConfig(rules *conf.AiAuditRuleSet, opt Options) dataflow.Config {
	var cfg dataflow.Config
	cfg.MaxIter = opt.MaxIter
	cfg.MaxNodes = opt.MaxNodes
	cfg.PropagateUnknown = opt.PropagateUnknown

	if opt.UseModels {
		cfg.Sources = append(cfg.Sources, FrameworkSources()...)
		cfg.Sinks = append(cfg.Sinks, FrameworkSinks()...)
		cfg.Sanitizers = append(cfg.Sanitizers, FrameworkSanitizers()...)
	}
	if rules == nil {
		return cfg
	}
	for i := range rules.Rules {
		r := &rules.Rules[i]
		if r.IsCategory {
			continue
		}
		langs := ruleLangs(r.Language)
		// Sink：主模式（正则形态）
		if p := strings.TrimSpace(r.Pattern); p != "" {
			if re := compileRe(p); re != nil {
				cfg.Sinks = append(cfg.Sinks, dataflow.Sink{
					Langs: langs, Path: p, Re: re, ArgIndex: -1,
					RuleIde: r.RuleIde, Name: r.Name,
					RiskLevel: r.RiskLevel, Confidence: r.Confidence,
				})
			}
		}
		// Sink：AST 原生声明（路径形态，2026-09-14）。**与上面的正则并集**，不是替换——
		// 声明写错最多"这一条路径匹配不上"（自动退回正则），不会让原本能命中的规则失效，
		// 因此策展是零漏报风险的增量工作；反之还能补上正则表达不出的形态
		// （如 Java 显示名 `Runtime.exec`，实际被调路径为 `Runtime.getRuntime.exec`，正则写 `Runtime\.exec` 匹配不到）。
		// 行格式：`os.system` = 完整路径精确匹配；`.executeQuery` = 路径后缀匹配
		// （实例方法型危险点的接收者是变量名、写不出完整路径，与"任意接收者"的正则口径等价，
		// 但按被调路径而非原始文本匹配，不会命中字符串/注释中的同名文本）。
		for _, line := range splitLines(r.AstSinks) {
			s := dataflow.Sink{
				Langs: langs, ArgIndex: -1,
				RuleIde: r.RuleIde, Name: r.Name,
				RiskLevel: r.RiskLevel, Confidence: r.Confidence,
			}
			if strings.HasPrefix(line, ".") {
				s.Path, s.Suffix = strings.TrimPrefix(line, "."), true
			} else {
				s.Path, s.Exact = line, true
			}
			if s.Path == "" {
				continue
			}
			cfg.Sinks = append(cfg.Sinks, s)
		}
		// Source：污染源（可能多行）
		for _, line := range splitLines(r.TaintSource) {
			if re := compileRe(line); re != nil {
				cfg.Sources = append(cfg.Sources, dataflow.Source{Langs: langs, Path: line, Re: re})
			}
		}
		// Sanitizer：净化函数（可能多行）
		for _, line := range splitLines(r.TaintSanitizer) {
			if re := compileRe(line); re != nil {
				cfg.Sanitizers = append(cfg.Sanitizers, dataflow.Sanitizer{Langs: langs, Path: line, Re: re})
			}
		}
	}
	return cfg
}

// ruleLangs 规则语言 → 具体 IR 语言集合（nil = 全部语言）
func ruleLangs(ruleLang string) map[string]bool {
	switch strings.TrimSpace(ruleLang) {
	case "", "other":
		return nil // 通用：作用于所有语言
	case "js-ts":
		return map[string]bool{"javascript": true, "typescript": true, "tsx": true}
	default:
		return map[string]bool{ruleLang: true}
	}
}

func splitLines(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if strings.HasPrefix(ln, "#") {
			continue // 注释行
		}
		out = append(out, ln)
	}
	return out
}

func compileRe(pat string) *regexp.Regexp {
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return nil
	}
	r, err := regexp.Compile(pat)
	if err != nil {
		return nil
	}
	return r
}

// SortFindings 稳定排序（文件、行），便于测试与展示
func SortFindings(fs []dataflow.Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].File != fs[j].File {
			return fs[i].File < fs[j].File
		}
		return fs[i].Line < fs[j].Line
	})
}
