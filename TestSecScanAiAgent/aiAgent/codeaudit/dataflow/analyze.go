// Package dataflow —— 过程间、字段敏感的污点数据流分析（2026-09-14）
//
// 与旧引擎（taintflow.go 的正则+行级近似）的根本区别：
//   - 输入是**真实 AST 归一化 IR**（ir.Project），不是文本行；
//   - 变量以**访问路径**为粒度（`$obj.field`、`a.b`），不再"整变量近似"；
//   - 调用点按 **Import/包/同名解析到定义**（限定名），底层是真实调用图，
//     同名但不同包/不同文件的函数不再互相串味；
//   - 跨文件传播通过**函数摘要**（形参→返回、形参→sink）在调用图上迭代到不动点；
//   - 产物是**多路径可达图**（同一 sink 可被多条路径到达，共享前缀只存一份）。
//
// 源/汇/净化器均由调用方以**AST 原生声明**给出（按被调路径或表达式路径匹配），
// 见 Source/Sink 定义；框架模型库（阶段五）与规则库（阶段六）都编译成这些声明。
package dataflow

import (
	"regexp"
	"sort"
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/ir"
)

// Source 污染源声明。两种形态可混用：
//   - 路径形态：Path 为表达式路径（调用写被调路径 os.system；非调用写前缀 $_GET / req.query），Call 限定仅调用
//   - 正则形态：Re 非空时为**正则源**，按表达式源码文本匹配；此时 Path 保存原始模式串（用于分桶与展示）
type Source struct {
	Lang  string          // 适用语言（空=全部；规则库口径用 Langs 展开）
	Langs map[string]bool // 具体语言集合（nil=全部）；用于把 js-ts 展开成 javascript/typescript/tsx
	Path  string          // 路径或正则模式串
	Call  bool            // true=仅匹配调用（仅路径形态）
	Re    *regexp.Regexp  // 正则形态（非空则按文本匹配）
	Label string
}

// Sink 危险点声明
type Sink struct {
	Lang  string
	Langs map[string]bool
	Path  string // 被调路径（前缀匹配）或正则模式串（Re 非空时）
	Exact bool
	// Suffix 路径**后缀**匹配（2026-09-14）：Path 只看被调路径的结尾（`x.y.z` 命中声明 `y.z` 或 `z`）。
	// 用途：实例方法型危险点（Java `.executeQuery(`、C# `.ExecuteNonQuery(`、JS `.exec(`）的接收者
	// 是变量名、无法在声明里写出完整路径；后缀形态与"任意接收者"的正则口径等价，但按**被调路径**
	// 匹配而非原始文本，不会命中字符串/注释里的文本（比正则更精确）。
	Suffix     bool
	Re         *regexp.Regexp // 正则形态：按调用源码文本/被调路径匹配（复用现有规则库 Pattern）
	ArgIndex   int            // 危险参数下标；-1=任一参数危险即命中
	RuleIde    string
	Name       string
	RiskLevel  int
	Confidence int
}

// Sanitizer 净化器声明（其返回值视为已净化）
type Sanitizer struct {
	Lang  string
	Langs map[string]bool
	Path  string // 函数路径或正则模式串
	Exact bool
	Re    *regexp.Regexp // 正则形态：按被调路径/调用文本匹配
}

// Step 污点路径上的一个节点
type Step struct {
	File   string
	Func   string
	Symbol string // 限定符号（pkg::func / Class::method / 被调路径）
	Line   int
	Kind   string // source / propagate / sink
	Desc   string
}

// Node 图节点（Id 为图内下标）
type Node struct {
	Id int
	Step
}

// Edge 有向边（From → To 即数据流方向）
type Edge struct{ From, To int }

// Graph 污点路径图
type Graph struct {
	Nodes []Node
	Edges []Edge
}

// Finding 一条命中
type Finding struct {
	RuleIde    string
	Name       string
	RiskLevel  int
	Confidence int
	File       string
	Line       int
	EndLine    int
	Func       string // 限定函数名
	ArgIndex   int    // 命中的参数下标
	SinkPath   string // 被调路径
	Graph      *Graph // 多路径污点图（可为空：仅"直接调用"无污点链时）
	Evidence   string // 证据描述（供 AI/人工判断）
}

// Config 分析配置
type Config struct {
	Sources    []Source
	Sinks      []Sink
	Sanitizers []Sanitizer
	// PropagateUnknown：未知函数调用是否把实参污染传播到返回值（默认 true，偏保守）
	PropagateUnknown bool
	// MaxIter 函数摘要迭代上限（默认 6）
	MaxIter int
	// MaxNodes 单条发现的图节点上限（仅内存护栏，默认 5000）
	MaxNodes int
}

// ---------- 项目索引（符号表 + 调用图解析基础） ----------

type index struct {
	byQual map[string]*ir.Func // 限定名 → 函数
	byFile map[string][]*ir.Func
	// 本文件内可见的名字 → 函数（用于同文件解析）
	local map[string]map[string]*ir.Func
	// 包 → 名字 → 函数（同包跨文件解析）
	pkg map[string]map[string]*ir.Func
	// 文件 → 导入别名 → 模块/包路径
	imports map[string]map[string]string
	// 文件路径 → File IR
	files map[string]*ir.File
	// 函数名 → 全部同名定义（PHP/C/C++/Ruby 等"全局函数"语言按名字解析）
	byName map[string][]*ir.Func
}

func newIndex(p *ir.Project) *index {
	ix := &index{
		byQual:  map[string]*ir.Func{},
		byFile:  map[string][]*ir.Func{},
		local:   map[string]map[string]*ir.Func{},
		pkg:     map[string]map[string]*ir.Func{},
		imports: map[string]map[string]string{},
		files:   map[string]*ir.File{},
		byName:  map[string][]*ir.Func{},
	}
	for _, f := range p.Files {
		ix.files[f.Path] = f
		ix.local[f.Path] = map[string]*ir.Func{}
		if f.Package != "" {
			if ix.pkg[f.Package] == nil {
				ix.pkg[f.Package] = map[string]*ir.Func{}
			}
		}
		im := map[string]string{}
		for _, imp := range f.Imports {
			alias := imp.Alias
			if alias == "" {
				alias = lastSegment(imp.Path)
			}
			if alias != "" {
				im[alias] = imp.Path
			}
		}
		ix.imports[f.Path] = im
		for _, fn := range f.Funcs {
			ix.byFile[f.Path] = append(ix.byFile[f.Path], fn)
			ix.byQual[fn.Qual] = fn
			ix.local[f.Path][fn.Name] = fn
			ix.byName[fn.Name] = append(ix.byName[fn.Name], fn)
			if f.Package != "" {
				ix.pkg[f.Package][fn.Name] = fn
			}
		}
	}
	return ix
}

func lastSegment(s string) string {
	s = strings.TrimSuffix(s, "/")
	if i := strings.LastIndexAny(s, "/\\"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// resolve 把调用点解析到定义函数（返回 nil 表示解析不到 = 外部/未知）
//   - 裸名 `foo(`：本文件 → 同包 → 导入模块（限一层）
//   - 点分 `a.b(`：a 为导入别名时，尝试 包路径.函数名；否则无法解析
func (ix *index) resolve(file, lang, path string) *ir.Func {
	if path == "" {
		return nil
	}
	path = strings.ReplaceAll(path, "()", "")
	parts := strings.Split(path, ".")
	fnName := parts[len(parts)-1]
	// 裸名：本文件 → 同包（不早退，未命中时继续走后面的全局名回退）
	if len(parts) == 1 {
		if fn := ix.local[file][fnName]; fn != nil {
			return fn
		}
		if f := ix.fileOf(file); f != nil && f.Package != "" {
			if fn := ix.pkg[f.Package][fnName]; fn != nil {
				return fn
			}
		}
	} else if mod, ok := ix.imports[file][parts[len(parts)-2]]; ok {
		// 点分且首/次段是导入别名：按"导入模块路径"解析（避免跨包同名串味）
		qualCandidates := []string{
			strings.ReplaceAll(mod, "/", ".") + "::" + fnName,
			strings.ReplaceAll(mod, "/", ".") + "." + fnName,
		}
		for _, q := range qualCandidates {
			if fn := ix.byQual[q]; fn != nil {
				return fn
			}
		}
		if fn := ix.pkg[lastSegment(mod)][fnName]; fn != nil {
			return fn
		}
	}
	// 同文件/同包的 Class::method 形式（PHP/Java/C#/Ruby 的对象方法）：按最后一段函数名在同类内解析
	if f := ix.fileOf(file); f != nil {
		if fn := ix.local[file][fnName]; fn != nil {
			return fn
		}
		if f.Package != "" {
			if fn := ix.pkg[f.Package][fnName]; fn != nil {
				return fn
			}
		}
	}
	// 全局函数语言（PHP/C/C++/Ruby 默认全局链接，Python/JS 模块级同名亦可）：
	// 项目内唯一同名定义则解析到它；多个同名视为歧义（返回 nil，避免串味）
	if globalNameLang(lang) {
		name := path
		if i := strings.Index(name, "."); i > 0 {
			name = name[i+1:]
		}
		if cands := ix.byName[name]; len(cands) == 1 {
			return cands[0]
		}
	}
	return nil
}

// globalNameLang 该语言的函数是否默认全局可见（无需 import 即可跨文件解析）
func globalNameLang(lang string) bool {
	switch lang {
	case "php", "c", "cpp", "ruby":
		return true
	}
	return false
}

func (ix *index) fileOf(path string) *ir.File { return ix.files[path] }

// ---------- 分析器 ----------

type analyzer struct {
	p   *ir.Project
	ix  *index
	cfg Config
	// 函数摘要：Qual → 返回污染是否依赖某形参 / 形参是否到达 sink
	retDeps   map[string]map[int]bool
	paramSink map[string]map[int]bool
	// retSteps：函数返回值"内在污染"的溯源链（其内部有污染源），供跨文件携带
	retSteps map[string][]Step
	// paramSinkHit 形参可达的**一个**危险点命中（2026-09-14 由单值改多值）。
	// 此前 paramSinkLine/Path/Rule 都是单值 map，同一形参到达多个 sink 时**后写覆盖前写**，
	// 跨函数/迭代回调补报只报得出一条 → 同函数多 sink 场景系统性漏报。
	paramSinkHits map[string]map[int][]paramSinkHit
	// paramSinkNum 各函数的命中**累计条数**（新增时才自增）：定点收敛判定用。
	// 只比 len(paramSink[qual])（"有多少形参到达 sink"）发现不了"同一形参又新增了一个 sink"，
	// 会导致迭代提前收敛 → 深链路上的第二、三个 sink 永不补报。
	paramSinkNum map[string]int
	// closureFuncs 按"行区间最小优先"排序的函数字面量表：用于判断某表达式落在哪个闭包内
	closureFuncs []*ir.Func
	// captureEnv 外层函数的"末态变量环境"（仅对有嵌套函数的函数保存），供嵌套闭包捕获使用；
	// parentFuncs 标记哪些函数含嵌套函数（只为它们保存快照，控制内存）。
	captureEnv  map[string]map[string]taintVal
	parentFuncs map[string]bool
	// fieldSteps：对象字段"内在污染"的溯源链（2026-09-14），键 = 文件|类|字段路径，
	// 供**同类其它方法**读取（构造器存 $this->cmd、另一方法用 $this->cmd）。
	fieldSteps map[string][]Step
	findings   []Finding
	seen       map[string]bool
	// summaryPass=true 时不产出命中，只计算函数摘要（形参→sink / 形参→返回）
	summaryPass bool
	mx          *matchers
}

// Analyze 对项目做污点分析，返回命中列表
func Analyze(p *ir.Project, cfg Config) []Finding {
	if cfg.MaxIter <= 0 {
		// 默认 20（2026-09-14 由 6 提高）：实测"摘要收敛轮数 == 跨文件链深度"（2/4/6/8/12/16 跳
		// 分别需要 2/4/6/8/12/16 轮），故本值即**可解析的跨文件链深度上限**——原 6 意味着
		// 超过 6 层的 wrapper/DAO 链一律不收敛（系统性漏报）。浅链路项目靠"无变化即 break"
		// 提前退出，成本不变；深链路项目才付出更多轮次（每轮为摘要遍 + 产出遍两次全量遍历）。
		cfg.MaxIter = 20
	}
	if cfg.MaxNodes <= 0 {
		cfg.MaxNodes = 5000
	}
	// 闭包索引：按行区间从小到大排序，便于"取最内层包含该行的函数字面量"
	var closures []*ir.Func
	for _, f := range p.Files {
		for _, fn := range f.Funcs {
			closures = append(closures, fn)
		}
	}
	sort.SliceStable(closures, func(i, j int) bool {
		ri := closures[i].EndLine - closures[i].StartLine
		rj := closures[j].EndLine - closures[j].StartLine
		return ri < rj
	})
	// 标记"含嵌套函数"的父函数（嵌套函数用行区间包含关系判定；闭包按源码顺序出现在父函数内）
	parentFuncs := map[string]bool{}
	for _, f := range p.Files {
		for _, inner := range f.Funcs {
			if pq := innermostParent(closures, inner); pq != "" {
				parentFuncs[pq] = true
			}
		}
	}
	a := &analyzer{
		p: p, ix: newIndex(p), cfg: cfg,
		closureFuncs:  closures,
		parentFuncs:   parentFuncs,
		retDeps:       map[string]map[int]bool{},
		paramSink:     map[string]map[int]bool{},
		retSteps:      map[string][]Step{},
		fieldSteps:    map[string][]Step{},
		paramSinkHits: map[string]map[int][]paramSinkHit{},
		paramSinkNum:  map[string]int{},
		captureEnv:    map[string]map[string]taintVal{},
		seen:          map[string]bool{},
		mx:            buildMatchers(cfg),
	}
	// 迭代到摘要稳定（最多 MaxIter 轮）：每轮先跑"摘要遍"（形参置污，算 paramSink/retDeps），
	// 再跑"产出遍"（真实源污点，记录命中）。摘要随迭代逐步精确，实现跨文件多跳传播。
	for i := 0; i < cfg.MaxIter; i++ {
		changed := false
		// —— 摘要遍 ——
		a.summaryPass = true
		for _, f := range p.Files {
			for _, fn := range f.Funcs {
				if a.analyzeFunc(f, fn) {
					changed = true
				}
			}
			if len(f.GlobalStmts) > 0 {
				a.analyzeStmts(f, &ir.Func{Name: "<global>", Qual: f.Path + "::<global>"}, f.GlobalStmts)
			}
		}
		// —— 产出遍 ——
		a.summaryPass = false
		a.findings = nil
		a.seen = map[string]bool{}
		for _, f := range p.Files {
			for _, fn := range f.Funcs {
				// 产出遍**也会写摘要**（StmtReturn 的 retSteps/retDeps 不受 summaryPass 限制），
				// 故其变化必须计入收敛判定：此前这里忽略返回值，深链路（返回污染多跳）会在
				// 链尾尚未传到时提前 break，漏掉下游命中。
				if a.analyzeFunc(f, fn) {
					changed = true
				}
			}
			if len(f.GlobalStmts) > 0 {
				a.analyzeStmts(f, &ir.Func{Name: "<global>", Qual: f.Path + "::<global>"}, f.GlobalStmts)
			}
		}
		if !changed {
			break
		}
	}
	sort.SliceStable(a.findings, func(i, j int) bool {
		if a.findings[i].File != a.findings[j].File {
			return a.findings[i].File < a.findings[j].File
		}
		return a.findings[i].Line < a.findings[j].Line
	})
	return a.findings
}

// paramSinkHit 形参可达的**一个**危险点命中（同一形参可有多条：同函数内多个 sink）。
// 三者必须成组携带，否则补报出去的 (行号, SinkPath, RuleIde) 会互相错配：
//   - Line    sink 所在行（跨函数命中要报在被调方的 sink 行，才能与规则命中行对齐）
//   - Path    真正的危险点被调路径（如 system / Runtime.getRuntime.exec）
//   - RuleIde sink 所属规则号（供上层按规则派生命中反向生成候选）
type paramSinkHit struct {
	Line    int
	Path    string
	RuleIde string
}

// addParamSinkHit 追加一条"形参可达危险点"记录，返回是否新增。
// 去重口径：同 (行, 路径, 规则号) 视为同一条——定点迭代里同一 sink 会被反复记录，
// 不去重会让 paramSinkNum 无限增长、迭代永不收敛。切片按行号排序，保证补报顺序确定。
func (a *analyzer) addParamSinkHit(qual string, param int, h paramSinkHit) bool {
	m := a.paramSinkHits[qual]
	if m == nil {
		m = map[int][]paramSinkHit{}
		a.paramSinkHits[qual] = m
	}
	for _, old := range m[param] {
		if old.Line == h.Line && old.Path == h.Path && old.RuleIde == h.RuleIde {
			return false
		}
	}
	m[param] = append(m[param], h)
	sort.SliceStable(m[param], func(i, j int) bool { return m[param][i].Line < m[param][j].Line })
	return true
}

// markParamSink 记一条"形参可达危险点"：置 paramSink 布尔表 + 追加命中（去重），
// 并维护 paramSinkNum 供定点收敛判定。返回是否新增命中。
// 两个来源共用本方法：① 直接被调 sink（recordSink）；② 被调方摘要上提（evalCall 的传递闭包）。
func (a *analyzer) markParamSink(qual string, param int, h paramSinkHit) bool {
	m := a.paramSink[qual]
	if m == nil {
		m = map[int]bool{}
		a.paramSink[qual] = m
	}
	m[param] = true
	if !a.addParamSinkHit(qual, param, h) {
		return false
	}
	a.paramSinkNum[qual]++
	return true
}

// paramSinkHitsOf 取某函数某形参的全部危险点命中；无命中时返回 nil。
// 兜底：paramSink 已标记"该形参到达 sink"但命中表缺失（理论上不会，两条同时写）时，
// 返回一条 Line=0 的占位命中，让调用方沿用"报在调用点"的旧行为，不至于整条漏报。
func (a *analyzer) paramSinkHitsOf(qual string, param int) []paramSinkHit {
	if m := a.paramSinkHits[qual]; m != nil {
		if hits := m[param]; len(hits) > 0 {
			return hits
		}
	}
	return []paramSinkHit{{}}
}

// sortedParams 升序返回某函数"到达 sink"的形参下标（map 迭代顺序随机，
// 而定序输出既便于测试断言，也避免同一份代码两次扫描报出不同的代表位置）。
func (a *analyzer) sortedParams(qual string) []int {
	m := a.paramSink[qual]
	if len(m) == 0 {
		return nil
	}
	out := make([]int, 0, len(m))
	for p := range m {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// analyzeFunc 分析单个函数，返回摘要是否变化
func (a *analyzer) analyzeFunc(f *ir.File, fn *ir.Func) bool {
	beforeRet := len(a.retDeps[fn.Qual])
	beforeSink := len(a.paramSink[fn.Qual])
	beforeNum := a.paramSinkNum[fn.Qual]
	a.analyzeStmts(f, fn, fn.Stmts)
	// 三个信号取或：返回污染依赖的形参集合、到达 sink 的形参集合、命中**条数**
	// （条数用于捕捉"同一形参新增了第二个 sink"，只看集合大小会提前收敛）。
	return len(a.retDeps[fn.Qual]) != beforeRet ||
		len(a.paramSink[fn.Qual]) != beforeSink ||
		a.paramSinkNum[fn.Qual] != beforeNum
}

// analyzeStmts 分析语句序列（summaryPass 时只更新摘要，不产出命中）
func (a *analyzer) analyzeStmts(f *ir.File, fn *ir.Func, stmts []ir.Stmt) bool {
	st := newState(fn)
	if a.summaryPass {
		// 形参置污（各自带 param 编号），据此得到"形参→sink / 形参→返回"摘要。
		// 接收者名（Python 的 self/cls 等）**不置污**：它不是调用方传入的用户数据，
		// 置污会让方法内 `sink(self.属性)` 一律命中（系统性误报）。
		for _, p := range fn.Params {
			if ir.IsSelfName(f.Lang, p.Name) {
				continue
			}
			st.env[p.Name] = taintVal{params: []int{p.Index}}
		}
	} else {
		// 产出遍：形参**默认不带污染**（2026-09-14 语义修正）。
		// 理由：形参是否污染取决于调用方，引擎靠"摘要遍算 paramSink + 调用点按实参回报"来覆盖跨函数传播；
		// 若产出遍也把形参当污染，会**把任何"危险点收到形参"都判为漏洞**——
		// 泛型 helper（`function run(cmd){ exec(cmd) }` 只被字面量调用）会被系统性误报。
		// 唯一例外：**形参声明本身即输入入口**（框架注解 `@RequestParam String cmd`、
		// `[FromQuery] string q` 等命中已声明 Source 模式）——这类参数没有调用方也必须报，
		// 否则会漏掉框架驱动的真实漏洞。
		for _, p := range fn.Params {
			if ir.IsSelfName(f.Lang, p.Name) {
				continue
			}
			if p.Text == "" || a.mx.matchSourceText(f.Lang, p.Text) == nil {
				continue
			}
			st.env[p.Name] = taintVal{nodes: []int{st.prov.add(Step{
				File: f.Path, Func: fn.Qual, Line: 0, Kind: "source",
				Desc: "参数即输入入口: " + clipText(p.Text, 60),
			}, nil)}}
		}
	}
	// 嵌套闭包捕获（2026-09-14）：内层函数引用外层局部变量（`const cmd = ...; function inner(){ exec(cmd) }`）
	// 时，内层是独立 Func、默认看不到外层变量 → 漏报。这里用外层函数的**末态环境**做一次捕获注入。
	// 只注入 nodes（不带 params）：params 是"形参下标"，外层下标与内层下标语义不同，
	// 混用会在调用点误把实参映射到内层的形参上（详见文末说明）。
	if pq := innermostParent(a.closureFuncs, fn); pq != "" {
		if env := a.captureEnv[pq]; len(env) > 0 {
			for k, v := range env {
				if _, exists := st.env[k]; exists {
					continue // 自身形参/局部优先
				}
				if len(v.nodes) == 0 {
					continue
				}
				st.env[k] = taintVal{nodes: append([]int{}, v.nodes...)}
			}
		}
	}
	changed := false
	for i := range stmts {
		s := &stmts[i]
		switch s.Kind {
		case ir.StmtAssign:
			t := a.eval(f, fn, st, s.RHS)
			path := pathOf(s.LHS)
			st.set(path, t)
			// 对象字段摘要：把"本类某字段被污染"记下来，供同类其它方法读取
			// （`__construct` 里 `$this->cmd = $_GET['x']`，`run()` 里 `system($this->cmd)`）。
			if a.recordFieldSteps(st, f, fn, path, t) {
				changed = true
			}
		case ir.StmtExpr:
			a.eval(f, fn, st, s.Expr)
		case ir.StmtReturn:
			t := a.eval(f, fn, st, s.RHS)
			// 返回值"内在污染"（依赖函数内部的源而非形参）→ 记摘要链，供跨文件传播
			if len(t.nodes) > 0 && len(a.retSteps[fn.Qual]) == 0 {
				a.retSteps[fn.Qual] = st.prov.stepsOf(t.nodes)
			}
			// 记录返回污染依赖的形参
			for _, p := range t.params {
				m := a.retDeps[fn.Qual]
				if m == nil {
					m = map[int]bool{}
					a.retDeps[fn.Qual] = m
				}
				if !m[p] {
					m[p] = true
					changed = true
				}
			}
		}
	}
	// 出口：含嵌套函数的父函数保存末态环境，供其内层闭包下一次分析时捕获
	if a.parentFuncs[fn.Qual] {
		snap := make(map[string]taintVal, len(st.env))
		for k, v := range st.env {
			snap[k] = v
		}
		a.captureEnv[fn.Qual] = snap
	}
	return changed
}

// innermostParent 返回包含 inner 的**最内层**外层函数的限定名（closureFuncs 已按区间从小到大排序）；
// 无嵌套关系时返回空串。
func innermostParent(closures []*ir.Func, inner *ir.Func) string {
	if inner == nil || inner.StartLine <= 0 {
		return ""
	}
	for _, cand := range closures {
		if cand == inner || cand.Qual == inner.Qual {
			continue
		}
		if cand.StartLine <= inner.StartLine && inner.EndLine <= cand.EndLine {
			return cand.Qual // 已按区间升序 → 第一个命中的就是最内层
		}
	}
	return ""
}

// fieldKey 跨方法字段状态的键：文件 + 类 + 字段路径。
// 带上文件与类是为了**按类隔离**——不同类的同名属性不得互相影响（避免"串味"误报）；
// 类未知（自由函数）时返回 ok=false，不参与字段摘要。
func (a *analyzer) fieldKey(f *ir.File, fn *ir.Func, path string) (string, bool) {
	if fn == nil || fn.Class == "" || path == "" {
		return "", false
	}
	if !ir.IsSelfPath(f.Lang, path) {
		return "", false
	}
	return f.Path + "|" + fn.Class + "|" + path, true
}

// fieldPathOf 由字段状态键还原出路径（键以文件+类开头，本函数只接受当前文件+类的键）
func (a *analyzer) fieldPathOf(f *ir.File, fn *ir.Func, key string) (string, bool) {
	if fn == nil || fn.Class == "" {
		return "", false
	}
	prefix := f.Path + "|" + fn.Class + "|"
	if !strings.HasPrefix(key, prefix) {
		return "", false
	}
	return key[len(prefix):], true
}

// recordFieldSteps 记录/更新对象字段的污染摘要，返回摘要是否变化。
// 只保存**链更完整**的那次（链长不回退），保证迭代收敛。
func (a *analyzer) recordFieldSteps(st *state, f *ir.File, fn *ir.Func, path string, t taintVal) bool {
	key, ok := a.fieldKey(f, fn, path)
	if !ok || len(t.nodes) == 0 {
		return false
	}
	steps := st.prov.stepsOf(t.nodes)
	if len(steps) == 0 {
		return false
	}
	if old, exists := a.fieldSteps[key]; exists && len(old) >= len(steps) {
		return false
	}
	a.fieldSteps[key] = steps
	return true
}

// taintVal 表达式求值结果
type taintVal struct {
	nodes  []int // 溯源节点 id（空=未污染）
	params []int // 依赖的形参下标（用于函数摘要）
}

// state 函数内的污点环境：访问路径 → 求值结果
type state struct {
	fn   *ir.Func
	env  map[string]taintVal
	prov *provBuilder
}

func newState(fn *ir.Func) *state {
	return &state{fn: fn, env: map[string]taintVal{}, prov: newProv()}
}

func (s *state) set(path string, v taintVal) {
	if path == "" {
		return
	}
	if len(v.nodes) == 0 && len(v.params) == 0 {
		delete(s.env, path) // 净化/覆盖为未污染
		return
	}
	s.env[path] = v
}

// lookup 取某路径当前的污点（支持前缀回退：`$obj.field` 未记录时看 `$obj`）
func (s *state) lookup(path string) taintVal {
	if v, ok := s.env[path]; ok {
		return v
	}
	if i := strings.LastIndex(path, "."); i > 0 {
		return s.lookup(path[:i])
	}
	return taintVal{}
}

func pathOf(e *ir.Expr) string {
	if e == nil {
		return ""
	}
	return e.CalleePath()
}

var _ = ir.ExprOther
