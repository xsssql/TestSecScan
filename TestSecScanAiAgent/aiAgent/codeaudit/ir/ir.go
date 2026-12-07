// Package ir —— AST 归一化中间表示（2026-09-14）
//
// 定位：把 tree-sitter 的多语言 AST（wasmrt.Tree）归一化成**语言无关**的 IR，
// 供后续的符号表/调用图/污点数据流分析使用。屏蔽各语法在节点命名（function_definition
// vs method_declaration vs method）与结构包装（PHP 的 argument、C 的 declarator 链、
// C# 的 variable_declarator 值无字段等）上的差异。
//
// 设计取舍：
//   - 控制流**按源码顺序扁平化**（不建 CFG）：赋值"最后写生效"、调用顺序等语义得以保留，
//     足以支撑字段敏感的污点传播；分支敏感性（if/循环路径）留待后续引入 CFG。
//   - 未知节点不丢弃：以 ExprOther 表示并继续下钻，保证"最多漏精度、不丢调用/源"。
//   - 每种语言的差异集中在 lang.go 的 Profile 表里；新增语言只改那张表。
package ir

// ExprKind 表达式类别
type ExprKind int

const (
	ExprOther   ExprKind = iota // 未识别（仍可能是容器）
	ExprIdent                   // 变量/标识符
	ExprLiteral                 // 字面量（数字/布尔/null）
	ExprString                  // 字符串字面量/模板串
	ExprMember                  // 成员访问 obj.prop
	ExprIndex                   // 下标 obj[key]
	ExprCall                    // 调用 callee(args)
	ExprBinary                  // 二元运算（含字符串拼接）
)

// Expr 归一化表达式
type Expr struct {
	Kind ExprKind
	Node int32  // wasmrt 节点下标（用于取字节区间/行列）
	Line int    // 起始行号（1-based）
	Text string // 关键文本（标识符名/字面量/拼接运算符等）

	// ExprIdent
	Name string

	// ExprMember / ExprIndex
	Base *Expr
	Prop string // Member：属性名
	Key  *Expr  // Index：下标表达式

	// ExprCall
	Callee *Expr
	Args   []*Expr

	// ExprBinary
	Left, Right *Expr
	Op          string

	// Parts 容器/插值类表达式的子表达式（2026-09-14 新增）
	// 用途：字符串插值（PHP `"id=$x"`、Python `f"{x}"`、JS 模板串 `` `${x}` ``）、
	// 三元 `a ? b : c`、括号、类型转换等"值由子表达式合成"的节点，此前这些子表达式
	// 在 IR 里被整体丢弃 → 污点在此中断（PHP/Python/JS 里极常见的真实漏报）。
	// 语义：Parts 中**任一**子表达式带污染，则本表达式的值即视为带污染（保守但正确）。
	Parts []*Expr
}

// SimpleName 返回该表达式的"最内层标识符名"（Ident 自身；Member 返回属性名；Call 递归到 callee）
func (e *Expr) SimpleName() (string, bool) {
	if e == nil {
		return "", false
	}
	switch e.Kind {
	case ExprIdent:
		return e.Name, true
	case ExprMember:
		return e.Prop, true
	case ExprCall:
		return e.Callee.SimpleName()
	}
	return "", false
}

// CalleePath 返回调用目标的点分路径（如 os.system / c.Query / system / helper.get）。
// 嵌套调用会带 "()"（如 Runtime.getRuntime().exec），以便区分 a.b().c() 与 a.b.c()。
func (e *Expr) CalleePath() string {
	if e == nil {
		return ""
	}
	switch e.Kind {
	case ExprIdent:
		return e.Name
	case ExprMember:
		base := e.Base.CalleePath()
		if base == "" {
			return e.Prop
		}
		return base + "." + e.Prop
	case ExprIndex:
		base := e.Base.CalleePath()
		if base == "" {
			return "[]"
		}
		return base + "[]"
	case ExprCall:
		return e.Callee.CalleePath() + "()"
	}
	return ""
}

// StmtKind 语句类别
type StmtKind int

const (
	StmtOther  StmtKind = iota
	StmtAssign          // lhs = rhs（含 var/let/取声明）
	StmtExpr            // 表达式语句（含独立调用）
	StmtReturn          // return expr
)

// Stmt 归一化语句
type Stmt struct {
	Kind StmtKind
	Node int32
	Line int   // 起始行号（1-based）
	LHS  *Expr // Assign 目标（Ident/Member/Index）
	RHS  *Expr // Assign 右值 / Return 值
	Expr *Expr // Expr 语句的表达式
}

// Param 形参
type Param struct {
	Name  string
	Index int
	Node  int32
	// Text 形参声明原文（2026-09-14）：用于判断"该形参本身就是输入入口"——
	// 如 Spring 的 `@RequestParam String cmd`、Go 的 `c *gin.Context`。
	// 有了它，数据流层才能只对"注解/框架入口形参"在产出遍置污，
	// 而不是把所有形参都当成携带污染（后者会把泛型 helper 误报成漏洞）。
	Text string
}

// Func 归一化函数
type Func struct {
	Name   string
	Class  string // 所属类/模块名（2026-09-14 新增；无则空），供跨方法字段污点按类隔离
	Qual   string // 限定名：Package[.Class]::Name
	Params []Param
	Stmts  []Stmt // 已按源码顺序扁平化
	Node   int32
	Start  uint32 // 字节区间（用于排序/定位）
	End    uint32
	// StartLine/EndLine 源码行号范围（2026-09-14）：用于"按行区间判断嵌套/闭包归属"——
	// 数据流层只有 IR、拿不到 AST 字节偏移，行号区间足以判断"某个表达式落在哪个函数字面量内"。
	StartLine int
	EndLine   int
	// File 该函数所在文件（2026-09-14）：跨文件"形参→被调方 sink"命中需要报在被调方文件的行上
	// （规则命中就在被调方的 sink 行，报在调用点会让规则命中行确认落空）。
	File string
}

// Import 一条导入
type Import struct {
	Path  string // 原始路径（模块名）
	Alias string // 本地别名（无则空）
}

// File 单文件 IR
type File struct {
	Path        string
	Lang        string // 归一语言名（php/java/javascript/...）
	Package     string // 命名空间/包名（可空）
	Imports     []Import
	Funcs       []*Func
	GlobalStmts []Stmt // 顶层（脚本语言）语句
}

// Package 项目级 IR 集合
type Project struct {
	Files []*File
}
