package dataflow

// eval.go —— 表达式求值（污点传播）与命中记录（2026-09-14）

import (
	"fmt"
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/ir"
)

// ---------- 溯源图构建器 ----------

type pnode struct {
	step    Step
	parents []int
}

type provBuilder struct {
	nodes []pnode
	key   map[string]int // 去重键
}

func newProv() *provBuilder { return &provBuilder{key: map[string]int{}} }

func (p *provBuilder) add(step Step, parents []int) int {
	k := fmt.Sprintf("%s|%s|%d|%s|%s", step.Kind, step.File, step.Line, step.Func, step.Desc)
	if id, ok := p.key[k]; ok {
		return id
	}
	id := len(p.nodes)
	p.nodes = append(p.nodes, pnode{step: step, parents: dedupInts(parents)})
	p.key[k] = id
	return id
}

// buildGraph 以 sink 节点为起点反向裁剪出子图（多路径合并、下标重排）
func (p *provBuilder) buildGraph(sinkStep Step, sinkParents []int, maxNodes int) *Graph {
	sinkID := p.add(sinkStep, sinkParents)
	rev := make([][]int, len(p.nodes))
	for i, n := range p.nodes {
		for _, pa := range n.parents {
			rev[i] = append(rev[i], pa)
		}
	}
	seen := map[int]bool{sinkID: true}
	order := []int{sinkID}
	queue := []int{sinkID}
	for len(queue) > 0 && len(order) < maxNodes {
		cur := queue[0]
		queue = queue[1:]
		for _, pa := range rev[cur] {
			if !seen[pa] {
				seen[pa] = true
				order = append(order, pa)
				queue = append(queue, pa)
			}
		}
	}
	remap := make(map[int]int, len(order))
	g := &Graph{}
	// 反向收集的顺序是 sink→...→source，翻转成 source→...→sink 更直观
	for i := len(order) - 1; i >= 0; i-- {
		old := order[i]
		remap[old] = len(g.Nodes)
		g.Nodes = append(g.Nodes, Node{Id: len(g.Nodes), Step: p.nodes[old].step})
	}
	edgeSeen := map[[2]int]bool{}
	for i := range p.nodes {
		f, okF := remap[i]
		if !okF {
			continue
		}
		for _, pa := range p.nodes[i].parents {
			t, okT := remap[pa]
			if !okT {
				continue
			}
			key := [2]int{t, f} // 父→子 = 数据流方向
			if edgeSeen[key] {
				continue
			}
			edgeSeen[key] = true
			g.Edges = append(g.Edges, Edge{From: t, To: f})
		}
	}
	return g
}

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

// stepsOf 取这些节点及其祖先的步骤，按"源→汇"顺序返回（供跨文件摘要携带完整链）
func (p *provBuilder) stepsOf(ids []int) []Step {
	seen := map[int]bool{}
	var order []int
	var walk func(int)
	walk = func(i int) {
		if i < 0 || i >= len(p.nodes) || seen[i] {
			return
		}
		seen[i] = true
		for _, pa := range p.nodes[i].parents {
			walk(pa)
		}
		order = append(order, i)
	}
	for _, i := range ids {
		walk(i)
	}
	out := make([]Step, 0, len(order))
	for _, i := range order {
		out = append(out, p.nodes[i].step)
	}
	return out
}

// materialize 把一串步骤物化为节点并链式连边（跨文件时步骤自带定义文件/函数）
func materialize(st *state, steps []Step) []int {
	var ids []int
	prev := -1
	for _, sp := range steps {
		var parents []int
		if prev >= 0 {
			parents = []int{prev}
		}
		id := st.prov.add(sp, parents)
		ids = append(ids, id)
		prev = id
	}
	return ids
}

// calleePath 取"被调者路径"：调用表达式用其 callee 的路径（不含该调用自身的 "()"）
func calleePath(e *ir.Expr) string {
	if e == nil {
		return ""
	}
	if e.Kind == ir.ExprCall {
		return e.Callee.CalleePath()
	}
	return e.CalleePath()
}

// normPath 匹配用归一：去掉嵌套调用的 "()"，使声明 "Runtime.getRuntime.exec" 能匹配实际路径
func normPath(s string) string { return strings.ReplaceAll(s, "()", "") }

// ---------- 求值 ----------

// eval 对表达式求值，返回其污点（溯源节点 + 依赖形参）
func (a *analyzer) eval(f *ir.File, fn *ir.Func, st *state, e *ir.Expr) taintVal {
	if e == nil {
		return taintVal{}
	}
	// 迭代回调优先处理（2026-09-14）：`req.body.list.forEach(x => exec(x))` 这类调用的
	// **被调者路径本身**含污染源（req.body…），会在下面的源匹配处整体短路成"一个污染源"，
	// 从而永远不会进入 evalCall —— 回调体内的危险点也因此永远不会被检查（实测漏报）。
	// 故对"迭代方法 + 回调"形态先行处理：集合污染 + 回调形参到达危险点 → 在 sink 行报告。
	if e.Kind == ir.ExprCall {
		if v, handled := a.evalIterationCallback(f, fn, st, e); handled {
			return v
		}
	}

	// 污染源判定放在最前：源既可能是调用（os.system/c.Query），也可能是表达式路径
	// （$_GET['id']、req.query.id、params[:id]）。在其外层命中即不再下钻，避免重复计节点。
	if src := a.mx.matchSource(f.Lang, e); src != nil {
		return taintVal{nodes: []int{st.prov.add(Step{
			File: f.Path, Func: fn.Qual, Symbol: calleePath(e), Line: e.Line,
			Kind: "source", Desc: "污染源: " + clipText(e.Text, 60),
		}, nil)}}
	}
	switch e.Kind {
	case ir.ExprIdent:
		// 形参：标记依赖（用于函数摘要）
		v := st.lookup(e.Name)
		// 接收者名（Python 的 self/cls、PHP 的 $this/self …）不算"携带污染的形参"：
		// 它在 Python 里是显式形参，若不排除会让 `sink(self.属性)` 一律判为污点可达（系统性误报，
		// 属性值可能只是字面量）。接收者字段的污染由字段状态决定，见 fieldSteps。
		// 形参依赖只在**摘要遍**标记（2026-09-14）：产出遍把形参当污染会让"危险点收到形参"
		// 一律判为漏洞（泛型 helper 系统性误报）。跨函数传播由摘要 + 调用点回报承担。
		if a.summaryPass && !ir.IsSelfName(f.Lang, e.Name) {
			if idx, ok := paramIndex(fn, e.Name); ok {
				v.params = appendUnique(v.params, idx)
			}
		}
		return v

	case ir.ExprMember, ir.ExprIndex:
		// 字段/下标敏感：先看精确路径，再回退基对象
		path := pathOf(e)
		if v, ok := st.env[path]; ok {
			return v
		}
		// 跨方法字段（2026-09-14）：本函数状态里没有，但**同类**其它方法已把该字段记为污染
		// （典型：构造器里 $this->cmd = $_GET['x']，业务方法里 system($this->cmd)）。
		if key, ok := a.fieldKey(f, fn, path); ok {
			if steps := a.fieldSteps[key]; len(steps) > 0 {
				return taintVal{nodes: materialize(st, steps)}
			}
		}
		return a.eval(f, fn, st, e.Base)

	case ir.ExprBinary:
		l := a.eval(f, fn, st, e.Left)
		r := a.eval(f, fn, st, e.Right)
		return taintVal{nodes: dedupInts(append(append([]int{}, l.nodes...), r.nodes...)),
			params: dedupInts(append(append([]int{}, l.params...), r.params...))}

	case ir.ExprCall:
		return a.evalCall(f, fn, st, e)

	case ir.ExprString:
		// 字符串插值/模板串：合并其中的子表达式污染（PHP `"id=$x"`、Python f-string、
		// JS 模板串）。纯字面量无 Parts → 空污染（2026-09-14）。
		return a.evalParts(f, fn, st, e.Parts)

	case ir.ExprLiteral:
		return taintVal{}

	default:
		// 未识别：把子表达式并起来（括号/模板/容器/三元/类型转换）
		var out taintVal
		for _, sub := range []*ir.Expr{e.Base, e.Left, e.Right, e.Key} {
			if sub == nil {
				continue
			}
			sv := a.eval(f, fn, st, sub)
			out.nodes = dedupInts(append(out.nodes, sv.nodes...))
			out.params = dedupInts(append(out.params, sv.params...))
		}
		// Parts：容器/插值节点捕获的全部子表达式（IR 侧保留，见 ir.Expr.Parts）
		pv := a.evalParts(f, fn, st, e.Parts)
		out.nodes = dedupInts(append(out.nodes, pv.nodes...))
		out.params = dedupInts(append(out.params, pv.params...))
		return out
	}
}

// evalParts 合并一组子表达式的污染（任一子表达式带污染 → 结果带污染）
func (a *analyzer) evalParts(f *ir.File, fn *ir.Func, st *state, parts []*ir.Expr) taintVal {
	var out taintVal
	for _, p := range parts {
		if p == nil {
			continue
		}
		sv := a.eval(f, fn, st, p)
		out.nodes = dedupInts(append(out.nodes, sv.nodes...))
		out.params = dedupInts(append(out.params, sv.params...))
	}
	return out
}

func (a *analyzer) evalCall(f *ir.File, fn *ir.Func, st *state, e *ir.Expr) taintVal {
	// 1) 净化器：返回值视为干净（同时"切断"实参传播）
	if a.mx.matchSanitizer(f.Lang, e) != nil {
		return taintVal{}
	}
	// 2) 实参求值（含各参数依赖）
	var argVals []taintVal
	var allNodes []int
	var allParams []int
	for _, ar := range e.Args {
		av := a.eval(f, fn, st, ar)
		argVals = append(argVals, av)
		allNodes = append(allNodes, av.nodes...)
		allParams = append(allParams, av.params...)
	}
	allNodes = dedupInts(allNodes)
	allParams = dedupInts(allParams)

	// 4) 危险点（sink）：记录命中
	if sink := a.mx.matchSink(f.Lang, e); sink != nil {
		a.recordSink(f, fn, st, e, sink, argVals)
	}

	// 5) 已知函数：按返回摘要决定返回值是否污染
	if callee := a.ix.resolve(f.Path, f.Lang, calleePath(e)); callee != nil {
		var out taintVal
		// 被调函数返回值"内在污染"（其内部有污染源）：把其摘要链物化到本函数
		if steps := a.retSteps[callee.Qual]; len(steps) > 0 {
			out.nodes = append(out.nodes, materialize(st, steps)...)
		}
		if deps := a.retDeps[callee.Qual]; len(deps) > 0 {
			for k := range deps {
				if k >= 0 && k < len(argVals) {
					out.nodes = append(out.nodes, argVals[k].nodes...)
					out.params = append(out.params, argVals[k].params...)
				}
			}
		}
		out.nodes = dedupInts(out.nodes)
		out.params = dedupInts(out.params)
		if len(out.nodes) > 0 || len(out.params) > 0 {
			id := st.prov.add(Step{
				File: f.Path, Func: fn.Qual, Symbol: callee.Qual, Line: e.Line,
				Kind: "propagate", Desc: "跨函数返回污染: " + calleePath(e),
			}, out.nodes)
			out.nodes = []int{id}
		}
		// 形参→sink 摘要的**传递闭包**（2026-09-14，深链路跨文件收敛的真正根因修复）：
		// 纯转发 wrapper（`function a1($x) { a2($x); }`）自身不含任何 sink，
		// 此前永不被记入 paramSink → 跨文件链**在第二跳就断**（实测：跳数≥2 时无论迭代预算多大都不命中，
		// 因为摘要根本不传播，与预算无关）。做法：把被调方该形参的 sink 命中"上提"给本函数对应形参，
		// 多跳由定点迭代逐层闭合（每轮多传一跳，故预算需 ≥ 链深）。
		if a.summaryPass {
			for k, av := range argVals {
				if len(av.params) == 0 {
					continue
				}
				for _, hit := range a.paramSinkHitsOf(callee.Qual, k) {
					if hit.Line == 0 && hit.Path == "" {
						continue // 占位命中（被调方确无记录）不上提
					}
					for _, p := range av.params {
						a.markParamSink(fn.Qual, p, hit)
					}
				}
			}
		}

		// 形参→sink 的跨文件命中：调用方传入污染实参，被调方内部到达 sink
		// （2026-09-14 多值：被调方同一形参可达**多个** sink 时逐个补报，此前只报一个）
		for _, k := range a.sortedParams(callee.Qual) {
			if k < 0 || k >= len(argVals) {
				continue
			}
			if len(argVals[k].nodes) == 0 && len(argVals[k].params) == 0 {
				continue
			}
			for _, hit := range a.paramSinkHitsOf(callee.Qual, k) {
				// 报在**被调方的 sink 行**（2026-09-14 语义修正）：规则命中就在被调方的 sink 行，
				// 报在调用点会让该行确认落空（表现为"真漏洞被判低置信"）；同时把调用点写进证据。
				sinkFile, sinkLine := callee.File, hit.Line
				sinkPath := hit.Path
				if sinkPath == "" {
					sinkPath = calleePath(e)
				}
				// 规则号：优先用被调方 sink 的规则号（让上层能反生成规则候选）；取不到再退回合成号
				ruleIde := hit.RuleIde
				if ruleIde == "" {
					ruleIde = "cross-file-sink"
				}
				if sinkFile == "" {
					sinkFile = f.Path
				}
				if sinkLine <= 0 {
					sinkLine = e.Line
				}
				id := st.prov.add(Step{
					File: sinkFile, Func: callee.Qual, Symbol: callee.Qual, Line: sinkLine,
					Kind: "propagate",
					Desc: fmt.Sprintf("实参 #%d 经 %s 传入，其内部到达危险点", k+1, calleePath(e)),
				}, argVals[k].nodes)
				a.report(Finding{
					RuleIde:    ruleIde,
					Name:       "跨函数污点到达危险点",
					RiskLevel:  3,
					Confidence: 80,
					File:       sinkFile,
					Line:       sinkLine,
					Func:       callee.Qual,
					ArgIndex:   k,
					SinkPath:   sinkPath,
					Graph:      st.prov.buildGraph(Step{File: sinkFile, Func: callee.Qual, Symbol: callee.Qual, Line: sinkLine, Kind: "propagate", Desc: "调用 " + callee.Qual}, []int{id}, a.cfg.MaxNodes),
					Evidence:   fmt.Sprintf("调用点实参污染（%s:%d），且被调函数内部该形参可达危险点", f.Path, e.Line),
				})
			}
		}
		return out
	}

	// 6) 容器/构建器方法（2026-09-14）：标准库方法（StringBuilder.append / list.append /
	//    sb.toString …）解析不到项目内定义，此前只能靠"实参污染传到返回值"的保守传播，
	//    于是 `sb.append(tainted); exec(sb.toString())` 这类链式调用在 `toString()` 处断掉（漏报）。
	//    做法：把已知"变更器"的实参污染**记到接收者路径**上；已知"取值器"读接收者路径的状态。
	//    仅对白名单方法名生效，避免把任意未知调用都当成容器操作。
	if recv := calleeReceiver(e); recv != "" {
		name := strings.ToLower(lastPathSegment(calleePath(e)))
		if builderMutators[name] {
			// 接收者现值 = env 里的状态 ∪ 接收者表达式自身的污染（源/集合元素等）
			cur := mergeTwoTaint(st.lookup(recv), a.eval(f, fn, st, e.Callee.Base))
			merged := mergeTaint(cur, allNodes, allParams)
			st.set(recv, merged) // 变更器就地修改接收者（链式调用返回自身）
			return merged
		}
		if builderAccessors[name] {
			cur := mergeTwoTaint(st.lookup(recv), a.eval(f, fn, st, e.Callee.Base))
			return mergeTaint(cur, allNodes, allParams)
		}
	}

	// 7) 未知函数：可选保守传播（默认开）
	if a.cfg.PropagateUnknown && (len(allNodes) > 0 || len(allParams) > 0) {
		id := st.prov.add(Step{
			File: f.Path, Func: fn.Qual, Symbol: e.CalleePath(), Line: e.Line,
			Kind: "propagate", Desc: "经未知函数调用传播: " + calleePath(e),
		}, allNodes)
		return taintVal{nodes: []int{id}, params: allParams}
	}
	return taintVal{params: allParams}
}

// recordSink 记录一条危险点命中（若参数含污点）
func (a *analyzer) recordSink(f *ir.File, fn *ir.Func, st *state, e *ir.Expr, sink *Sink, args []taintVal) {
	// summaryPass 由调用方设置：只用于计算形参→sink 摘要，不产出命中
	if a.summaryPass {
		for k, av := range args {
			if sink.ArgIndex >= 0 && k != sink.ArgIndex {
				continue
			}
			if len(av.nodes) == 0 && len(av.params) == 0 {
				continue
			}
			h := paramSinkHit{Line: e.Line, Path: sink.Path, RuleIde: sink.RuleIde}
			for _, p := range av.params {
				// 多值记录：同一形参可达的**每个** sink 都留一条（2026-09-14 前是单值覆盖写，
				// 只留得下最后一个 → 同函数多 sink 只补报一个）。
				a.markParamSink(fn.Qual, p, h)
			}
		}
		return
	}
	hitIdx := -1
	var hitVal taintVal
	for k, av := range args {
		if sink.ArgIndex >= 0 && k != sink.ArgIndex {
			continue
		}
		if len(av.nodes) == 0 && len(av.params) == 0 {
			continue
		}
		hitIdx = k
		hitVal = av
		break
	}
	if hitIdx < 0 {
		return
	}
	name := sink.Name
	if name == "" {
		name = sink.Path
	}
	sinkStep := Step{File: f.Path, Func: fn.Qual, Symbol: e.CalleePath(), Line: e.Line, Kind: "sink",
		Desc: "危险点: " + clipText(e.Text, 60)}
	g := st.prov.buildGraph(sinkStep, hitVal.nodes, a.cfg.MaxNodes)
	conf := sink.Confidence
	if conf <= 0 {
		conf = 85
	}
	rule := sink.RuleIde
	if rule == "" {
		rule = "ast-sink-" + strings.ReplaceAll(sink.Path, ".", "-")
	}
	a.report(Finding{
		RuleIde: rule, Name: name, RiskLevel: sink.RiskLevel, Confidence: conf,
		File: f.Path, Line: e.Line, Func: fn.Qual, ArgIndex: hitIdx, SinkPath: calleePath(e),
		Graph:    g,
		Evidence: fmt.Sprintf("第 %d 个参数存在污点数据流可达（被调 %s）", hitIdx+1, calleePath(e)),
	})
}

// report 去重后记录命中
func (a *analyzer) report(fd Finding) {
	key := fmt.Sprintf("%s|%s|%d|%s", fd.RuleIde, fd.File, fd.Line, fd.SinkPath)
	if a.seen[key] {
		return
	}
	a.seen[key] = true
	a.findings = append(a.findings, fd)
}

func paramIndex(fn *ir.Func, name string) (int, bool) {
	for _, p := range fn.Params {
		if p.Name == name {
			return p.Index, true
		}
	}
	return -1, false
}

// clipText 截断过长文本（仅用于展示描述）
func clipText(s string, n int) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func appendUnique(in []int, v int) []int {
	for _, x := range in {
		if x == v {
			return in
		}
	}
	return append(in, v)
}

// ── 容器/构建器方法识别（2026-09-14）──────────────────────────────────────────
//
// 这些方法名取自各语言标准库的"就地修改容器/构建器"与"取出内容"两类调用。
// 只按方法名匹配（不看类型，因为没有类型系统）：命中后把实参污染记到接收者路径上，
// 使 `sb.append(x); exec(sb.toString())` 这类链式调用不断链。
// 保守方向的取舍：可能把"名叫 append 但语义无关"的调用也当作变更器；但由于只有
// 实参确实带污染时才会传播，且这些方法名在实践中高度专用于容器/构建器，误报风险可控。
var builderMutators = map[string]bool{
	"append": true, "write": true, "add": true, "addall": true, "push": true,
	"put": true, "insert": true, "extend": true, "appendchild": true,
	"concat": true, "merge": true, "writestring": true, "writebytes": true,
}

var builderAccessors = map[string]bool{
	"tostring": true, "toarray": true, "tojson": true, "tolist": true,
	"get": true, "build": true, "join": true, "values": true, "items": true,
	"first": true, "last": true, "peek": true, "pop": true, "read": true,
}

// calleeReceiver 取"方法调用的接收者路径"（仅当被调者形如 recv.method 时非空）
func calleeReceiver(e *ir.Expr) string {
	if e == nil || e.Callee == nil || e.Callee.Kind != ir.ExprMember {
		return ""
	}
	return pathOf(e.Callee.Base)
}

// lastPathSegment 取点分路径的最后一段（`sb.toString` → toString）
func lastPathSegment(p string) string {
	if i := strings.LastIndex(p, "."); i >= 0 {
		return p[i+1:]
	}
	return p
}

// mergeTaint 合并"接收者已有污染"与"本次实参污染"
func mergeTaint(cur taintVal, nodes, params []int) taintVal {
	return taintVal{
		nodes:  dedupInts(append(append([]int{}, cur.nodes...), nodes...)),
		params: dedupInts(append(append([]int{}, cur.params...), params...)),
	}
}

// ── 迭代回调（2026-09-14）────────────────────────────────────────────────────

// iterCallbackArg 迭代方法 → 回调实参下标（0 = 第一个实参是回调）
var iterCallbackArg = map[string]int{
	"foreach": 0, "map": 0, "filter": 0, "some": 0, "every": 0,
	"find": 0, "findindex": 0, "flatmap": 0, "reduce": 0, "reduceright": 0,
	"each": 0, "foreachseries": 0, "sort": 0, "walk": 0,
}

// valueIterMethods 取值型迭代：返回值由元素派生 → 结果继承集合污染
var valueIterMethods = map[string]bool{
	"map": true, "filter": true, "flatmap": true, "reduce": true,
	"reduceright": true, "sort": true, "slice": true, "concat": true,
}

// argLine 取第 idx 个实参的起始行（越界返回 0）
func argLine(e *ir.Expr, idx int) int {
	if e == nil || idx < 0 || idx >= len(e.Args) || e.Args[idx] == nil {
		return 0
	}
	return e.Args[idx].Line
}

// closureFuncAtLine 找**最内层**包含该行的函数字面量（closureFuncs 已按区间从小到大排序）。
// 用于把 `arr.forEach(x => ...)` 的回调实参定位到它对应的 Func（摘要挂在那个 Func 上）。
func (a *analyzer) closureFuncAtLine(line int) *ir.Func {
	if line <= 0 {
		return nil
	}
	for _, fn := range a.closureFuncs {
		if fn.StartLine > 0 && line >= fn.StartLine && line <= fn.EndLine {
			return fn
		}
	}
	return nil
}

// mergeTwoTaint 合并两份污染值
func mergeTwoTaint(a, b taintVal) taintVal {
	return taintVal{
		nodes:  dedupInts(append(append([]int{}, a.nodes...), b.nodes...)),
		params: dedupInts(append(append([]int{}, a.params...), b.params...)),
	}
}

// evalIterationCallback 处理"迭代方法 + 回调"形态（2026-09-14）。
// 返回 (污染值, 是否已处理)：未处理时调用方按原逻辑继续（源匹配 → evalCall）。
//
// 为什么必须在源匹配之前：`req.body.list.forEach(x => exec(x))` 的被调者路径含污染源，
// 源匹配会把整句短路成一个"污染源"，导致回调体内的 sink 永远不被检查（实测漏报）。
func (a *analyzer) evalIterationCallback(f *ir.File, fn *ir.Func, st *state, e *ir.Expr) (taintVal, bool) {

	//    —— 集合元素会作为回调的第一个实参逐项传入。回调（尤其箭头函数）是独立 Func，
	//    其形参在产出遍不带污染，因此这里按函数摘要补上集合的污染：
	//      ① 回调体内该形参到达危险点（paramSink）→ 在**sink 所在行**报告命中，与规则命中行对齐；
	//      ② 取值型迭代（map/filter/reduce…）→ 结果继承集合污染。
	if recv := calleeReceiver(e); recv != "" {
		lname := strings.ToLower(lastPathSegment(calleePath(e)))
		if argIdx, ok := iterCallbackArg[lname]; ok {
			// 注意：源的污染是在 eval 时识别的（$ _GET/req.body…），env 里通常没有接收者变量，
			// 因此这里必须 eval 接收者表达式，而不能只查 env。
			recvTaint := a.eval(f, fn, st, e.Callee.Base)
			if len(recvTaint.nodes) > 0 || len(recvTaint.params) > 0 {
				cb := a.closureFuncAtLine(argLine(e, argIdx))
				if cb != nil {
					var out taintVal
					// 多值补报（2026-09-14）：回调内同一形参可达**多个** sink 时逐个报
					// （此前 `break` 只报一个，且 for p := range 顺序随机 → 报哪个不确定）。
					for _, p := range a.sortedParams(cb.Qual) {
						for _, hit := range a.paramSinkHitsOf(cb.Qual, p) {
							line := hit.Line
							if line <= 0 {
								line = argLine(e, argIdx)
							}
							// SinkPath 用回调内**真正的危险点**（hit.Path），便于下游按危险点归类/确认；
							// 迭代方法名写进证据。同时给出一条最小污点链（集合源 → 危险点），供 GUI 展示。
							sinkPath := hit.Path
							if sinkPath == "" {
								sinkPath = calleePath(e)
							}
							iterRule := hit.RuleIde
							if iterRule == "" {
								iterRule = "iteration-callback-sink"
							}
							srcStep := Step{File: f.Path, Func: fn.Qual, Symbol: recv, Line: e.Line,
								Kind: "source", Desc: "集合（含外部输入）: " + clipText(recv, 60)}
							sinkStep := Step{File: f.Path, Func: cb.Qual, Symbol: sinkPath, Line: line,
								Kind: "sink", Desc: "危险点: " + sinkPath}
							id := st.prov.add(sinkStep, func() []int {
								return []int{st.prov.add(srcStep, nil)}
							}())
							a.report(Finding{
								RuleIde: iterRule, Name: "集合元素经迭代回调到达危险点",
								RiskLevel: 3, Confidence: 80,
								File: f.Path, Line: line, Func: cb.Qual, ArgIndex: p,
								SinkPath: sinkPath,
								Graph:    st.prov.buildGraph(srcStep, []int{id}, a.cfg.MaxNodes),
								Evidence: "集合（含外部输入）经 " + calleePath(e) + " 逐项传入回调，回调内该元素到达危险点",
							})
						}
					}
					if valueIterMethods[lname] {
						if deps := a.retDeps[cb.Qual]; len(deps) > 0 {
							out = recvTaint
						}
						if steps := a.retSteps[cb.Qual]; len(steps) > 0 {
							out.nodes = dedupInts(append(out.nodes, materialize(st, steps)...))
						}
					}
					if len(out.nodes) > 0 || len(out.params) > 0 {
						return out, true
					}
				}
			}
		}
	}

	return taintVal{}, false
}
