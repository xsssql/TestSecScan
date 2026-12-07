package ir

// build.go —— 由 tree-sitter AST 构建归一化 IR（2026-09-14）
//
// 核心流程：扫全树 → 收集函数定义（跳过嵌套重复）→ 逐函数按源码顺序扁平化语句 →
// 把表达式归一化为 Expr 树。所有语言差异都通过 Profile 表与少量显式特例（C 的
// declarator 链、C# 的 variable_declarator 值无字段、PHP 的 argument 包装）消化。

import (
	"strings"

	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
)

// literalKinds 各语言的字面量 kind（识别为 ExprLiteral 而非 Other）
var literalKinds = set(
	"integer", "float", "true", "false", "null", "none", "nil",
	"int_literal", "float_literal", "decimal_integer_literal", "number",
	"boolean_literal", "null_literal", "character_literal", "char_literal",
	"rune_literal", "imaginary_literal", "real_literal",
)

// argsContainerKinds 实参容器 kind（字段缺失时的兜底查找）
var argsContainerKinds = set("arguments", "argument_list", "bracketed_argument_list")

type builder struct {
	t    *wasmrt.Tree
	src  []byte
	p    *Profile
	file *File
}

// BuildFile 把一棵 AST 构建为 File IR。path 用于诊断，lang 为归一语言名。
func BuildFile(t *wasmrt.Tree, src []byte, path, lang string) *File {
	p := ProfileFor(lang)
	f := &File{Path: path, Lang: lang}
	if p == nil || t == nil || t.Root < 0 {
		return f
	}
	b := &builder{t: t, src: src, p: p, file: f}
	f.Package = b.detectPackage()
	b.collectImports()
	b.collectFuncs(t.Root, false)
	// 顶层语句**始终**收集（2026-09-14 修复）：此前只在"文件内无函数"时才收集，
	// 导致只要文件里定义了任意一个函数，其余顶层代码就被整体丢弃 —— PHP/JS/Python 里
	// "函数定义 + 过程式代码"混排极常见（如 ThinkPHP 老项目、Node 脚本、Python 模块级
	// 配置与 __main__ 块），这些顶层代码的源→汇数据流因此完全分析不到（真实漏报）。
	// 安全性：flatten 在 owner==nil 时会跳过函数节点（见其内注释），不会把函数体重复计入。
	b.flatten(t.Root, 0, &f.GlobalStmts, nil)
	return f
}

// ---------- 基础访问 ----------

func (b *builder) kind(i int32) string {
	if i < 0 || int(i) >= len(b.t.Nodes) {
		return ""
	}
	return b.t.Nodes[i].Kind
}

// line 节点起始行号（1-based）
func (b *builder) line(i int32) int {
	if i < 0 || int(i) >= len(b.t.Nodes) {
		return 0
	}
	return int(b.t.Nodes[i].StartRow) + 1
}

func (b *builder) text(i int32) string {
	if i < 0 || int(i) >= len(b.t.Nodes) {
		return ""
	}
	n := b.t.Nodes[i]
	if int(n.End) > len(b.src) || n.End < n.Start {
		return ""
	}
	return strings.TrimSpace(string(b.src[n.Start:n.End]))
}

// childField 返回字段名匹配的子节点下标（无则 -1）
func (b *builder) childField(parent int32, field string) int32 {
	if parent < 0 || field == "" {
		return -1
	}
	for _, c := range b.t.Children[parent] {
		if b.t.Nodes[c].Field == field {
			return c
		}
	}
	return -1
}

// firstChildKindOf 在子树里找第一个指定 kind 的节点（限定深度，避免误抓）
func (b *builder) firstChildKindOf(idx int32, kinds map[string]bool, maxDepth int) int32 {
	if idx < 0 || maxDepth < 0 {
		return -1
	}
	if kinds[b.kind(idx)] {
		return idx
	}
	if maxDepth == 0 {
		return -1
	}
	for _, c := range b.t.Children[idx] {
		if r := b.firstChildKindOf(c, kinds, maxDepth-1); r >= 0 {
			return r
		}
	}
	return -1
}

// unwrapToIdent 在 C 的 declarator 链（pointer_declarator/function_declarator/array_declarator）
// 中找出真正的标识符节点
func (b *builder) unwrapToIdent(idx int32) int32 {
	if idx < 0 {
		return -1
	}
	k := b.kind(idx)
	if b.p.IdentKinds[k] {
		return idx
	}
	if c := b.childField(idx, "declarator"); c >= 0 {
		return b.unwrapToIdent(c)
	}
	// C 里 identifier#declarator 亦可能直接出现
	for _, c := range b.t.Children[idx] {
		if b.p.IdentKinds[b.kind(c)] {
			return c
		}
	}
	return -1
}

// ---------- 包 / 导入 ----------

func (b *builder) detectPackage() string {
	switch b.p.Lang {
	case "php":
		n := b.firstChildKindOf(b.t.Root, set("namespace_definition"), 2)
		if n >= 0 {
			if nm := b.childField(n, "name"); nm >= 0 {
				return b.text(nm)
			}
		}
	case "java":
		n := b.firstChildKindOf(b.t.Root, set("package_declaration"), 2)
		if n >= 0 {
			for _, c := range b.t.Children[n] {
				if b.kind(c) == "scoped_identifier" || b.kind(c) == "identifier" {
					return b.text(c)
				}
			}
		}
	case "csharp":
		n := b.firstChildKindOf(b.t.Root, set("namespace_declaration", "file_scoped_namespace_declaration"), 2)
		if n >= 0 {
			if nm := b.childField(n, "name"); nm >= 0 {
				return b.text(nm)
			}
		}
	case "go":
		n := b.firstChildKindOf(b.t.Root, set("package_clause"), 2)
		if n >= 0 {
			if nm := b.firstChildKindOf(n, set("package_identifier"), 1); nm >= 0 {
				return b.text(nm)
			}
		}
	}
	return ""
}

func (b *builder) collectImports() {
	var walk func(int32)
	walk = func(idx int32) {
		if idx < 0 {
			return
		}
		if b.p.ImportKinds[b.kind(idx)] {
			b.file.Imports = append(b.file.Imports, b.parseImport(idx)...)
			return
		}
		for _, c := range b.t.Children[idx] {
			walk(c)
		}
	}
	// 只在文件顶层两层内找 import，避免把函数体内的 require 当文件导入（那些在执行流里处理）
	for _, c := range b.t.Children[b.t.Root] {
		walk(c)
	}
}

func (b *builder) parseImport(idx int32) []Import {
	switch b.p.Lang {
	case "go":
		var out []Import
		var specs func(int32)
		specs = func(n int32) {
			if n < 0 {
				return
			}
			if b.kind(n) == "import_spec" {
				p := b.childField(n, "path")
				if p < 0 {
					p = b.firstChildKindOf(n, set("interpreted_string_literal", "raw_string_literal"), 1)
				}
				name := ""
				if a := b.childField(n, "name"); a >= 0 {
					name = b.text(a)
				}
				out = append(out, Import{Path: unquote(b.text(p)), Alias: name})
				return
			}
			for _, c := range b.t.Children[n] {
				specs(c)
			}
		}
		specs(idx)
		return out
	case "java", "csharp", "php":
		// import_declaration / namespace_use_declaration：取其中的路径文本
		txt := b.text(idx)
		txt = strings.TrimPrefix(txt, "import ")
		txt = strings.TrimPrefix(txt, "use ")
		txt = strings.TrimSuffix(txt, ";")
		return []Import{{Path: strings.TrimSpace(txt)}}
	case "python":
		txt := b.text(idx)
		return parsePythonImport(txt)
	case "javascript", "typescript", "tsx":
		if s := b.firstChildKindOf(idx, b.p.StringKinds, 1); s >= 0 {
			return []Import{{Path: unquote(b.text(s))}}
		}
	case "c", "cpp":
		if s := b.firstChildKindOf(idx, set("string_literal", "system_lib_string"), 1); s >= 0 {
			return []Import{{Path: unquote(b.text(s))}}
		}
	}
	return nil
}

func (b *builder) collectFuncs(idx int32, inside bool) {
	if idx < 0 {
		return
	}
	k := b.kind(idx)
	if b.p.FuncKinds[k] {
		if fn := b.buildFunc(idx); fn != nil {
			b.file.Funcs = append(b.file.Funcs, fn)
		}
		// 仍然继续下钻：类中方法/嵌套函数各自成为独立 Func，但 flatten 不会再进入它们
	}
	for _, c := range b.t.Children[idx] {
		b.collectFuncs(c, inside)
	}
}

func (b *builder) buildFunc(idx int32) *Func {
	name := b.funcName(idx)
	if name == "" {
		if !b.p.AnonFuncKinds[b.kind(idx)] {
			return nil
		}
		// 匿名函数：合成唯一名（含行号），保证体代码仍被分析且不与同名标识符冲突
		name = "<anon@L" + itoaBuild(b.line(idx)) + ">"
	}
	fn := &Func{Name: name, Node: idx}
	fn.Start = b.t.Nodes[idx].Start
	fn.End = b.t.Nodes[idx].End
	fn.StartLine = b.line(idx)
	fn.EndLine = int(b.t.Nodes[idx].EndRow) + 1
	fn.File = b.file.Path
	fn.Params = b.funcParams(idx)
	// 所属类（2026-09-14）：沿父链找类体节点，供"跨方法字段污点"按类隔离状态，
	// 同时让限定名（Qual）能显示成 Class::method，便于污点路径阅读。
	fn.Class = b.enclosingClass(idx)
	fn.Qual = name
	if fn.Class != "" {
		fn.Qual = fn.Class + "::" + name
	}
	if b.file.Package != "" {
		fn.Qual = b.file.Package + "::" + fn.Qual
	}
	// 函数体
	body := b.funcBody(idx)
	if body >= 0 {
		var stmts []Stmt
		b.flatten(body, 0, &stmts, fn)
		fn.Stmts = stmts
	}
	return fn
}

// enclosingClass 沿父链找最近的类体节点名（无则空）。
// 各语法的类节点 kind 由 Profile.ClassKinds 给出；深度上限防御异常树。
func (b *builder) enclosingClass(idx int32) string {
	if idx < 0 || len(b.p.ClassKinds) == 0 {
		return ""
	}
	cur := b.t.Nodes[idx].Parent
	for depth := 0; cur >= 0 && depth < 8; depth++ {
		if b.p.ClassKinds[b.kind(cur)] {
			if nm := b.childField(cur, b.p.NameField); nm >= 0 {
				return b.text(nm)
			}
			return ""
		}
		cur = b.t.Nodes[cur].Parent
	}
	return ""
}

// IsSelfName 判断标识符是否为"当前对象/接收者"名（self / $this / this / cls …）。
// 用途：Python 的 self 是**显式形参**，若不排除，`os.system(self.anything)` 会因为
// "self 是第 0 个形参"而被当成污点可达 —— 实际属性值可能来自字面量，属系统性误报。
// 接收者本身永远不是"用户输入"，其字段的污染只应由字段状态（fieldSteps/成员赋值）决定。
func IsSelfName(lang, name string) bool {
	if name == "" {
		return false
	}
	p := ProfileFor(lang)
	if p == nil || len(p.SelfNames) == 0 {
		return false
	}
	return p.SelfNames[name]
}

// IsSelfPath 判断访问路径是否为"当前对象"的字段（$this->cmd / self::$x / this.cmd / self.x）。
// 供数据流按类隔离字段状态：非 self 路径（局部变量）不走字段摘要。
func IsSelfPath(lang, path string) bool {
	if path == "" {
		return false
	}
	p := ProfileFor(lang)
	if p == nil || len(p.SelfNames) == 0 {
		return false
	}
	seg := path
	if i := strings.IndexAny(seg, ".[:"); i > 0 {
		seg = seg[:i]
	}
	return p.SelfNames[seg]
}

// funcName 取函数名（C/C++ 需穿透 function_declarator → identifier）
func (b *builder) funcName(idx int32) string {
	// 匿名函数（箭头/函数表达式/lambda）：**不得**走"取第一个标识符"的兜底，
	// 否则会拿形参名当函数名（2026-09-14 修复）。
	if b.p.AnonFuncKinds[b.kind(idx)] {
		if nm := b.childField(idx, b.p.NameField); nm >= 0 {
			return b.text(nm) // 具名函数表达式 `function named(){}` 仍有名字
		}
		return ""
	}
	switch b.p.Lang {
	case "c", "cpp":
		decl := b.childField(idx, "declarator")
		if id := b.unwrapToIdent(decl); id >= 0 {
			return b.text(id)
		}
		return ""
	default:
		if nm := b.childField(idx, b.p.NameField); nm >= 0 {
			// PHP/Go/Java/JS/Python/C# 的名字字段直接指向标识符
			if id := b.firstChildKindOf(nm, b.p.IdentKinds, 1); id >= 0 && b.text(nm) == b.text(id) {
				return b.text(nm)
			}
			return b.text(nm)
		}
		// 兜底：找第一个标识符子节点
		if id := b.firstChildKindOf(idx, b.p.IdentKinds, 2); id >= 0 {
			return b.text(id)
		}
		return ""
	}
}

func (b *builder) funcBody(idx int32) int32 {
	if b.p.Lang == "c" || b.p.Lang == "cpp" {
		if bd := b.childField(idx, "body"); bd >= 0 {
			return bd
		}
	}
	if bd := b.childField(idx, b.p.BodyField); bd >= 0 {
		return bd
	}
	return b.firstChildKindOf(idx, b.p.BlockKinds, 2)
}

func (b *builder) funcParams(idx int32) []Param {
	var container int32 = -1
	if b.p.Lang == "c" || b.p.Lang == "cpp" {
		decl := b.childField(idx, "declarator")
		container = b.childField(decl, "parameters")
		if container < 0 {
			container = b.firstChildKindOf(decl, b.p.ParamContainerKinds, 2)
		}
	}
	if container < 0 {
		container = b.childField(idx, b.p.ParamsField)
	}
	if container < 0 {
		// 单参数简写的箭头函数：tree-sitter-javascript 用**单数字段名** `parameter`
		// （`c => {...}`），而 `parameters` 只在带括号时出现。此前只读 `parameters`
		// 导致这类回调函数**没有任何形参** → 形参→sink 摘要为空 → 回调体内的危险点永远追不到
		// （2026-09-14 实测：`req.body.list.forEach(c => exec(c))` 漏报的最终根因）。
		for _, f := range []string{"parameter", "params"} {
			if cand := b.childField(idx, f); cand >= 0 {
				container = cand
				break
			}
		}
	}
	if container < 0 {
		container = b.firstChildKindOf(idx, b.p.ParamContainerKinds, 2)
	}
	if container < 0 {
		return nil
	}
	// 单参数简写时 container 直接就是参数节点本身（不是容器），此时按单参处理。
	// 必须排除"参数容器"节点（Ruby 的 method_parameters 等），否则会把容器误当单参吞掉其余形参。
	if !b.p.ParamContainerKinds[b.kind(container)] {
		if nm := b.paramName(container); nm != "" {
			return []Param{{Name: nm, Index: 0, Node: container, Text: b.text(container)}}
		}
	}
	var out []Param
	for _, c := range b.t.Children[container] {
		if nm := b.paramName(c); nm != "" {
			out = append(out, Param{Name: nm, Index: len(out), Node: c, Text: b.text(c)})
		}
	}
	return out
}

// paramName 取形参名（各语言差异集中在此）
func (b *builder) paramName(p int32) string {
	k := b.kind(p)
	// 直接是标识符（Python/JS/Ruby/Go 的 b string 里的 b）
	if b.p.IdentKinds[k] {
		return cleanVar(b.text(p))
	}
	// 名字字段（Java/C#/Go 的 parameter_declaration/formal_parameter/parameter）
	if nm := b.childField(p, "name"); nm >= 0 {
		return cleanVar(b.text(nm))
	}
	// C：declarator 链
	if decl := b.childField(p, "declarator"); decl >= 0 {
		if id := b.unwrapToIdent(decl); id >= 0 {
			return cleanVar(b.text(id))
		}
	}
	// JS/TS 的 required_parameter/assignment_pattern 等：pattern 字段
	if pat := b.childField(p, "pattern"); pat >= 0 {
		if id := b.firstChildKindOf(pat, b.p.IdentKinds, 2); id >= 0 {
			return cleanVar(b.text(id))
		}
	}
	// 兜底：子树里第一个标识符
	if id := b.firstChildKindOf(p, b.p.IdentKinds, 2); id >= 0 {
		return cleanVar(b.text(id))
	}
	return ""
}

// ---------- 语句扁平化 ----------

func (b *builder) flatten(idx int32, depth int, out *[]Stmt, owner *Func) {
	if idx < 0 || depth > 64 {
		return
	}
	k := b.kind(idx)
	// 不进入函数体（其语句属于该函数自己）。
	// owner==nil 是"顶层收集"场景：同样必须跳过，否则会把函数体语句误当成顶层语句重复计入。
	if b.p.FuncKinds[k] && (owner == nil || idx != owner.Node) {
		return
	}
	switch {
	case b.p.ForEachKinds[k]:
		// 遍历循环：先把"循环变量 ← 迭代表达式"建成赋值，再下钻收集循环体。
		// 不做这一步的话，`foreach ($_GET as $v) { $cmd = $v; }` 里的 $v 永远不脏
		// （循环变量从未被赋值）——真实代码里极常见的漏报形态。2026-09-14。
		b.forEachBind(idx, out)
		for _, c := range b.t.Children[idx] {
			b.flatten(c, depth+1, out, owner)
		}
		return
	case b.p.AssignKinds[k]:
		targetNode := b.assignTarget(idx)
		rhsNode := b.childField(idx, b.p.AssignRightField)
		// 解构赋值（PHP `list($a,$b) = $_GET`、Python `a, b = request.args`）：
		// 这类语言没有"声明"语句，解构出现在普通赋值路径上（2026-09-14）。
		if b.isDestructure(targetNode) {
			b.destructureStmts(targetNode, rhsNode, out, b.line(idx))
			return
		}
		lhs := b.expr(targetNode)
		rhs := b.expr(rhsNode)
		if lhs != nil && rhs != nil {
			*out = append(*out, Stmt{Kind: StmtAssign, Node: idx, Line: b.line(idx), LHS: lhs, RHS: rhs})
		}
		// 链式赋值 `$a = $b = $_GET['x']`：右值本身是赋值表达式时，内层左值也须被赋值，
		// 否则 `$b` 永远不脏（2026-09-14 修复）。
		for rhsNode >= 0 && b.p.AssignKinds[b.kind(rhsNode)] {
			innerL := b.expr(b.assignTarget(rhsNode))
			innerR := b.expr(b.childField(rhsNode, b.p.AssignRightField))
			if innerL == nil || innerR == nil {
				break
			}
			*out = append(*out, Stmt{Kind: StmtAssign, Node: rhsNode, Line: b.line(rhsNode), LHS: innerL, RHS: innerR})
			rhsNode = b.childField(rhsNode, b.p.AssignRightField)
		}
		return
	case b.p.VarDeclKinds[k]:
		b.varDeclStmts(idx, out)
		return
	case b.p.ReturnKinds[k]:
		val := b.returnValue(idx)
		*out = append(*out, Stmt{Kind: StmtReturn, Node: idx, Line: b.line(idx), RHS: b.expr(val)})
		return
	case k == "expression_statement":
		// 表达式语句：内含调用/赋值等，交给子节点处理
		for _, c := range b.t.Children[idx] {
			b.flatten(c, depth+1, out, owner)
		}
		return
	case b.p.CallKinds[k]:
		*out = append(*out, Stmt{Kind: StmtExpr, Node: idx, Line: b.line(idx), Expr: b.expr(idx)})
		return
	}
	for _, c := range b.t.Children[idx] {
		b.flatten(c, depth+1, out, owner)
	}
}

// forEachBind 把遍历循环的循环变量绑定到迭代表达式（`foreach ($_GET as $v)` ⇒ `$v = $_GET`）。
// 各语法差异集中在此：
//   - 多数语言有字段名（JS/TS for-in: left/right；Python for: left/right；
//     Java enhanced_for: name/value；C# foreach: left/right）；
//   - PHP 的 foreach_statement 子节点**无字段名**，只能按顺序取：iterable → pair|valueVar → body，
//     其中 pair 的两个子节点依次是 key、value；
//   - Ruby 的 for 的 value 字段指向一个 `in` 节点，可迭代表达式在其子节点里。
//
// key 变量同样绑定迭代表达式：数组键来自同一份外部输入，`foreach ($_GET as $k => $v)` 里
// $k 被攻击者控制是常态（$k 进 sink 的注入同样真实）。
func (b *builder) forEachBind(idx int32, out *[]Stmt) {
	iter, keys, vals := b.forEachParts(idx)
	iterExpr := b.expr(iter)
	if iterExpr == nil {
		return
	}
	emit := func(targets []int32) {
		for _, t := range targets {
			if lhs := b.expr(t); lhs != nil {
				*out = append(*out, Stmt{Kind: StmtAssign, Node: idx, Line: b.line(idx), LHS: lhs, RHS: iterExpr})
			}
		}
	}
	emit(vals)
	emit(keys)
}

// forEachParts 解析出 (迭代表达式, key 变量列表, value 变量列表) 的节点下标；无法识别返回 -1/nil。
func (b *builder) forEachParts(idx int32) (int32, []int32, []int32) {
	p := b.p
	switch p.Lang {
	case "php":
		// 子节点顺序：[iterable, pair|valueVar, body]（均无字段名）
		var named []int32
		for _, c := range b.t.Children[idx] {
			if b.t.Nodes[c].Named && b.t.Nodes[c].Field != "body" {
				named = append(named, c)
			}
		}
		if len(named) < 2 {
			return -1, nil, nil
		}
		iter, target := named[0], named[1]
		if b.kind(target) == "pair" {
			var kv []int32
			for _, c := range b.t.Children[target] {
				if b.t.Nodes[c].Named {
					kv = append(kv, c)
				}
			}
			if len(kv) >= 2 {
				return iter, []int32{kv[0]}, []int32{kv[1]}
			}
			if len(kv) == 1 {
				return iter, nil, []int32{kv[0]}
			}
			return iter, nil, nil
		}
		return iter, nil, []int32{target}
	case "ruby":
		// value 字段指向 in 节点，真正的可迭代在其子节点
		v := b.childField(idx, p.ForEachIterField)
		if v >= 0 && b.kind(v) == "in" {
			for _, c := range b.t.Children[v] {
				if b.t.Nodes[c].Named {
					v = c
					break
				}
			}
		}
		return v, nil, []int32{b.childField(idx, p.ForEachValueField)}
	default:
		iter := b.childField(idx, p.ForEachIterField)
		var vals []int32
		if f := p.ForEachValueField; f != "" {
			if v := b.childField(idx, f); v >= 0 {
				vals = append(vals, v)
			}
		}
		var keys []int32
		if f := p.ForEachKeyField; f != "" {
			if k := b.childField(idx, f); k >= 0 {
				keys = append(keys, k)
			}
		}
		// 多值绑定（Go `for k, v := range x` 的 range_clause.left 是表达式列表 "k, v"）：
		// 目标不是一个可赋值表达式时，取最后一个具名子节点作为值变量，其余作为 key 变量。
		vals = b.unwrapMultiTarget(vals, &keys)
		return iter, keys, vals
	}
}

// unwrapMultiTarget 展开多值绑定目标：容器（expression_list 等）拆出末位为"值变量"，
// 前面的作为"key 变量"；非容器原样返回。
func (b *builder) unwrapMultiTarget(vals []int32, keys *[]int32) []int32 {
	out := make([]int32, 0, len(vals))
	for _, v := range vals {
		if b.isAssignable(v) {
			out = append(out, v)
			continue
		}
		var named []int32
		for _, c := range b.t.Children[v] {
			if b.t.Nodes[c].Named {
				named = append(named, c)
			}
		}
		if len(named) == 0 {
			continue
		}
		if len(named) > 1 {
			*keys = append(*keys, named[:len(named)-1]...)
		}
		out = append(out, named[len(named)-1])
	}
	return out
}

// isAssignable 该节点能否直接作为赋值目标（变量/成员/下标）
func (b *builder) isAssignable(idx int32) bool {
	if idx < 0 {
		return false
	}
	k := b.kind(idx)
	return b.p.IdentKinds[k] || b.p.MemberKinds[k] || b.p.IndexKinds[k] ||
		b.p.VarDeclaratorKinds[k] || k == "variable_name" || k == "identifier"
}

// varDeclStmts 变量声明 → 若干赋值语句
func (b *builder) varDeclStmts(idx int32, out *[]Stmt) {
	var emitDeclarator func(d int32)
	emitDeclarator = func(d int32) {
		if d < 0 {
			return
		}
		k := b.kind(d)
		if b.p.VarDeclaratorKinds[k] {
			nameNode := b.childField(d, b.p.VarDeclNameField)
			if nameNode < 0 && b.p.VarDeclNameField == "declarator" {
				nameNode = b.childField(d, "declarator")
			}
			valNode := b.varDeclValue(d, nameNode)
			// 解构声明（`const {cmd} = req.body`）：按模式逐项绑定，否则解构出的变量不脏
			if b.isDestructure(nameNode) {
				b.destructureStmts(nameNode, valNode, out, b.line(d))
				return
			}
			lhs := b.expr(nameNode)
			rhs := b.expr(valNode)
			if lhs != nil && rhs != nil {
				*out = append(*out, Stmt{Kind: StmtAssign, Node: d, Line: b.line(d), LHS: lhs, RHS: rhs})
			}
			return
		}
		for _, c := range b.t.Children[d] {
			emitDeclarator(c)
		}
	}
	for _, c := range b.t.Children[idx] {
		emitDeclarator(c)
	}
}

// isDestructure 是否为解构/模式左值（对象模式/数组模式/元组模式）
func (b *builder) isDestructure(idx int32) bool {
	if idx < 0 {
		return false
	}
	k := b.kind(idx)
	return b.p.DestructureObjectKinds[k] || b.p.DestructureArrayKinds[k]
}

// destructureStmts 把解构左值展开为逐项赋值（2026-09-14 新增）。
//   - 对象模式：`const {cmd} = req.body` → `cmd = req.body.cmd`（按属性名，值取右值的该属性）；
//     属性名/目标来自实测的 JS 语法：shorthand_property_identifier_pattern（同名）、
//     pair_pattern（key=属性名 value=目标变量）；
//   - 数组/元组模式：`list($a,$b) = $_GET`、`a, b = request.args` → 每个元素直接绑定右值
//     （用户可控容器的元素同为用户可控，逐元素绑定右值即可，无需构造下标）。
func (b *builder) destructureStmts(pattern, valNode int32, out *[]Stmt, line int) {
	if pattern < 0 {
		return
	}
	rhs := b.expr(valNode)
	if rhs == nil {
		return
	}
	if b.p.DestructureObjectKinds[b.kind(pattern)] {
		for _, c := range b.t.Children[pattern] {
			if !b.t.Nodes[c].Named {
				continue
			}
			var propNode, targetNode int32 = -1, c
			shorthand := false
			switch b.kind(c) {
			case "pair_pattern": // `{a: alias}`：key=属性名，value=目标
				propNode = b.childField(c, "key")
				if v := b.childField(c, "value"); v >= 0 {
					targetNode = v
				}
			case "object_assignment_pattern": // `{a = 1}`：取首个具名子节点为目标，属性名同目标名
				for _, cc := range b.t.Children[c] {
					if b.t.Nodes[cc].Named {
						targetNode = cc
						break
					}
				}
			default: // shorthand：`{cmd}`：属性名 = 目标名 = 节点文本
				propNode = c
				shorthand = true
			}
			prop := b.text(propNode)
			if prop == "" {
				continue
			}
			var target *Expr
			if shorthand {
				// shorthand_property_identifier_pattern 不在 IdentKinds 里，须显式构造标识符，
				// 否则左值路径为空 → 绑定落到空键上（等于没绑定）。
				target = &Expr{Kind: ExprIdent, Node: c, Line: line, Name: cleanVar(prop), Text: prop}
			} else {
				target = b.expr(targetNode)
			}
			if target == nil {
				continue
			}
			// 值 = 右值的该属性（构造成员访问，使"源在右值上"的场景可匹配）
			member := &Expr{Kind: ExprMember, Node: valNode, Line: line, Base: rhs,
				Prop: prop, Text: strings.TrimSuffix(rhs.Text, "…") + "." + prop}
			*out = append(*out, Stmt{Kind: StmtAssign, Node: pattern, Line: line, LHS: target, RHS: member})
		}
		return
	}
	// 数组/元组模式：逐元素绑定右值
	for _, c := range b.t.Children[pattern] {
		if !b.t.Nodes[c].Named {
			continue
		}
		if b.isDestructure(c) { // 嵌套模式（`[a, [b]]`）
			b.destructureStmts(c, valNode, out, line)
			continue
		}
		lhs := b.expr(c)
		if lhs == nil {
			continue
		}
		*out = append(*out, Stmt{Kind: StmtAssign, Node: c, Line: line, LHS: lhs, RHS: rhs})
	}
}

// varDeclValue 取声明项的值（C# 的 variable_declarator 值无字段，取非名字子节点）
func (b *builder) varDeclValue(decl, nameNode int32) int32 {
	if b.p.VarDeclValueField != "" {
		if v := b.childField(decl, b.p.VarDeclValueField); v >= 0 {
			return v
		}
	}
	for _, c := range b.t.Children[decl] {
		if c == nameNode {
			continue
		}
		if b.p.IdentKinds[b.kind(c)] && b.t.Nodes[c].Field == b.p.VarDeclNameField {
			continue
		}
		return c
	}
	return -1
}

// assignTarget 取赋值左值（Go 为 expression_list，取首个表达式）
func (b *builder) assignTarget(idx int32) int32 {
	l := b.childField(idx, b.p.AssignLeftField)
	if l < 0 {
		return -1
	}
	if b.kind(l) == "expression_list" && len(b.t.Children[l]) > 0 {
		return b.t.Children[l][0]
	}
	return l
}

// returnValue 取 return 的值（Ruby 为 argument_list 容器）
func (b *builder) returnValue(idx int32) int32 {
	if v := b.childField(idx, "argument"); v >= 0 {
		return v
	}
	kids := b.t.Children[idx]
	if len(kids) == 1 {
		c := kids[0]
		if b.kind(c) == "argument_list" && len(b.t.Children[c]) == 1 {
			return b.t.Children[c][0]
		}
		if b.kind(c) == "expression_list" && len(b.t.Children[c]) == 1 {
			return b.t.Children[c][0]
		}
		return c
	}
	if len(kids) > 0 {
		return kids[0]
	}
	return -1
}

// ---------- 表达式归一化 ----------

func (b *builder) expr(idx int32) *Expr {
	if idx < 0 {
		return nil
	}
	n := b.t.Nodes[idx]
	k := n.Kind
	e := &Expr{Node: idx, Line: b.line(idx)}

	switch {
	case b.p.IndexKinds[k]:
		e.Kind = ExprIndex
		e.Base = b.expr(b.childField(idx, b.p.IndexObjField))
		if e.Base == nil {
			// 结构差异（PHP subscript / C# bracketed_argument_list）：取首个表达式子节点
			if rs := b.t.Children[idx]; len(rs) > 0 {
				e.Base = b.expr(rs[0])
			}
		}
		if kf := b.childField(idx, b.p.IndexKeyField); kf >= 0 {
			e.Key = b.expr(kf)
		} else if rs := b.t.Children[idx]; len(rs) > 1 {
			e.Key = b.expr(rs[len(rs)-1])
		}
		e.Text = b.text(idx)
		return e
	case b.p.MemberKinds[k] && k != "call":
		e.Kind = ExprMember
		e.Base = b.expr(b.childField(idx, b.p.MemberObjField))
		if e.Base == nil {
			// 结构差异兜底（2026-09-14）：不同语法把接收者放在别的字段名上，例如
			// PHP 的 `self::$cmd`（scoped_property_access_expression）用 `scope`。
			// 逐个尝试常见字段名；全部不中则维持原行为（Base 为空 → 上层按容器下钻）。
			for _, f := range []string{"scope", "expression", "receiver", "value", "class", "target"} {
				if f == b.p.MemberObjField {
					continue
				}
				if e.Base = b.expr(b.childField(idx, f)); e.Base != nil {
					break
				}
			}
		}
		if pn := b.childField(idx, b.p.MemberPropField); pn >= 0 {
			e.Prop = b.text(pn)
		}
		e.Text = b.text(idx)
		return e
	case b.p.CallKinds[k]:
		e.Kind = ExprCall
		e.Callee = b.callCallee(idx, k)
		e.Args = b.callArgs(idx)
		e.Text = b.text(idx)
		return e
	case b.p.BinaryKinds[k]:
		e.Kind = ExprBinary
		e.Left = b.expr(b.childField(idx, b.p.BinaryLeftField))
		e.Right = b.expr(b.childField(idx, b.p.BinaryRightField))
		if e.Left == nil || e.Right == nil {
			// 结构差异（Go 的 binary_expression 无字段）：按位置取
			kids := b.t.Children[idx]
			if len(kids) >= 2 {
				if e.Left == nil {
					e.Left = b.expr(kids[0])
				}
				if e.Right == nil {
					e.Right = b.expr(kids[len(kids)-1])
				}
			}
		}
		if e.Left != nil && e.Right != nil {
			if int(e.Left.Node) >= 0 && int(e.Right.Node) >= 0 {
				ls, le := b.t.Nodes[e.Left.Node].End, b.t.Nodes[e.Right.Node].Start
				if le >= ls && int(le) <= len(b.src) {
					e.Op = strings.TrimSpace(string(b.src[ls:le]))
				}
			}
		}
		e.Text = b.text(idx)
		return e
	case b.p.StringKinds[k]:
		e.Kind = ExprString
		e.Text = b.text(idx)
		// 字符串插值：捕获其中的子表达式（PHP `"id=$x"` / encapsed_string、
		// Python f-string 的 interpolation、JS 模板串的 template_substitution）。
		// 不捕获的话 `$sql = "select ... where id=$_GET[x]"` 这类污染会在此断掉。
		e.Parts = b.childExprs(idx)
		return e
	case literalKinds[k]:
		e.Kind = ExprLiteral
		e.Text = b.text(idx)
		return e
	case b.p.IdentKinds[k]:
		e.Kind = ExprIdent
		e.Name = cleanVar(b.text(idx))
		if e.Name == "" {
			// 某些语法 identifier 文本为空（异常节点）→ 下钻
			for _, c := range b.t.Children[idx] {
				if r := b.expr(c); r != nil && r.Kind == ExprIdent {
					return r
				}
			}
		}
		return e
	}

	// 未识别：单子节点则透传（括号、expression_list 等），否则作为容器保留**全部**子表达式。
	// 2026-09-14 修复：此前多子节点的容器直接丢掉子表达式（只留 Text），导致三元条件
	// `$x = isset($_GET['a']) ? $_GET['a'] : 'd'`、类型转换、括号包裹等场景污点在此中断。
	kids := b.t.Children[idx]
	if len(kids) == 0 {
		e.Kind = ExprOther
		e.Text = b.text(idx)
		return e
	}
	if len(kids) == 1 {
		if r := b.expr(kids[0]); r != nil {
			return r
		}
	}
	e.Kind = ExprOther
	e.Text = b.text(idx)
	e.Parts = b.childExprs(idx)
	return e
}

// childExprs 构建全部具名子节点的表达式（容器语义：任一子表达式带污染 → 本值带污染）。
// 用于未识别容器节点与字符串插值。
func (b *builder) childExprs(idx int32) []*Expr {
	var out []*Expr
	for _, c := range b.t.Children[idx] {
		if !b.t.Nodes[c].Named {
			continue
		}
		if r := b.expr(c); r != nil {
			out = append(out, r)
		}
	}
	return out
}

// callCallee 解析被调者，并把"接收者 + 方法名"合成为点分路径。
// 各语法差异：
//   - PHP：function_call_expression 用 function；scoped_call_expression 用 scope::name；
//     member_call_expression 用 object->name；include_expression 是语言构造无 function 字段
//   - Java：method_invocation 用 name，另有 object（Runtime.getRuntime().exec → object.name）
//   - Ruby：call 用 method，另有 receiver（helper.get → receiver.method）
//   - 其余：function/name 字段直接指向被调者表达式
func (b *builder) callCallee(idx int32, kind string) *Expr {
	// PHP 显式分支
	if b.p.Lang == "php" {
		switch kind {
		case "scoped_call_expression", "scoped_property_access_expression":
			base := b.childField(idx, "scope")
			prop := b.childField(idx, "name")
			return b.memberFrom(base, b.text(prop))
		case "member_call_expression":
			base := b.childField(idx, "object")
			prop := b.childField(idx, "name")
			return b.memberFrom(base, b.text(prop))
		case "include_expression", "include_once_expression", "require_expression", "require_once_expression":
			// PHP include/require 是语言构造，关键字是未命名节点，无 function 字段
			// Callee 用固定的标识符，数据流引擎通过规则库的 AstSinks（如 "include\nrequire"）匹配
			// 规则库中使用的是 "include"、"require" 等简化的名字，不是 tree-sitter 节点名
			name := "include"
			switch kind {
			case "include_once_expression":
				name = "include_once"
			case "require_expression":
				name = "require"
			case "require_once_expression":
				name = "require_once"
			}
			return &Expr{Kind: ExprIdent, Name: name, Node: -1}
		}
	}
	callee := b.childField(idx, b.p.CallFuncField)
	if callee < 0 {
		// 兜底：首个非实参容器的具名子节点
		for _, c := range b.t.Children[idx] {
			if argsContainerKinds[b.kind(c)] || b.kind(c) == "type_arguments" {
				continue
			}
			callee = c
			break
		}
	}
	if callee < 0 {
		return nil
	}
	// Java object / Ruby receiver：方法名需与接收者合成路径
	if obj := b.childField(idx, "object"); obj >= 0 && b.p.Lang == "java" {
		return b.memberFrom(obj, b.text(callee))
	}
	if recv := b.childField(idx, "receiver"); recv >= 0 && b.p.Lang == "ruby" {
		return b.memberFrom(recv, b.text(callee))
	}
	return b.expr(callee)
}

// memberFrom 合成 obj.prop 形式的成员表达式（Node 无字节区间时置 -1）
func (b *builder) memberFrom(base int32, prop string) *Expr {
	if prop == "" {
		if base >= 0 {
			return b.expr(base)
		}
		return nil
	}
	if base < 0 {
		return &Expr{Kind: ExprIdent, Name: prop, Node: -1}
	}
	return &Expr{Kind: ExprMember, Base: b.expr(base), Prop: prop, Node: -1}
}
func (b *builder) callArgs(callIdx int32) []*Expr {
	// PHP include/require 语言构造：参数在 value 字段（`include $var` / `include($var)`）
	if b.p.Lang == "php" {
		if k := b.kind(callIdx); k == "include_expression" || k == "include_once_expression" ||
			k == "require_expression" || k == "require_once_expression" {
			if v := b.childField(callIdx, "value"); v >= 0 {
				if e := b.expr(v); e != nil {
					return []*Expr{e}
				}
			}
		}
	}
	container := b.childField(callIdx, b.p.CallArgsField)
	if container < 0 {
		for _, c := range b.t.Children[callIdx] {
			if argsContainerKinds[b.kind(c)] {
				container = c
				break
			}
		}
	}
	if container < 0 {
		return nil
	}
	var out []*Expr
	for _, c := range b.t.Children[container] {
		// 解包 argument / bracketed_argument_list 一类容器
		if (b.kind(c) == "argument" || b.kind(c) == "bracketed_argument_list") && len(b.t.Children[c]) == 1 {
			c = b.t.Children[c][0]
		}
		if e := b.expr(c); e != nil {
			out = append(out, e)
		}
	}
	return out
}

// ---------- 文本工具 ----------

// cleanVar 规范化变量名：保留 PHP 的 $ 前缀，去掉类型标注等噪音
func cleanVar(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// PHP: $a
	if s[0] == '$' {
		return s
	}
	// Ruby: @field / @@field
	if s[0] == '@' {
		return s
	}
	// 复合（如 "a, b" 或带类型）取首个标识符
	if i := strings.IndexAny(s, " \t,.:;("); i > 0 {
		return s[:i]
	}
	return s
}

// unquote 去掉字符串字面量两侧引号
func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') ||
			(s[0] == '`' && s[len(s)-1] == '`') || (s[0] == '<' && s[len(s)-1] == '>') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func parsePythonImport(txt string) []Import {
	txt = strings.TrimSpace(txt)
	var out []Import
	switch {
	case strings.HasPrefix(txt, "from "):
		rest := strings.TrimPrefix(txt, "from ")
		parts := strings.SplitN(rest, " import ", 2)
		if len(parts) == 2 {
			mod := strings.TrimSpace(parts[0])
			for _, n := range strings.Split(parts[1], ",") {
				n = strings.TrimSpace(n)
				if n == "" {
					continue
				}
				out = append(out, Import{Path: mod, Alias: n})
			}
		}
	case strings.HasPrefix(txt, "import "):
		for _, n := range strings.Split(strings.TrimPrefix(txt, "import "), ",") {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			alias := ""
			if i := strings.Index(n, " as "); i > 0 {
				alias = strings.TrimSpace(n[i+4:])
				n = strings.TrimSpace(n[:i])
			}
			out = append(out, Import{Path: n, Alias: alias})
		}
	}
	return out
}

// itoaBuild 极简整数转字符串（避免为构建器引入 strconv 依赖）
func itoaBuild(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
