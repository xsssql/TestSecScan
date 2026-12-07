package ir

// lang.go —— 各语言的 AST 结构档案（LangProfile）与扩展名映射（2026-09-14）
//
// 每个 Profile 描述"在 tree-sitter 该语法里，什么东西是函数/调用/赋值/返回/成员访问…"，
// 由 build.go 统一消费，因此**新增语言只需在这里加一张表**。
// 表中的 kind 名与字段名来自实际 dump（见 wasmrt/probe_test.go），不是猜测。

// Profile 语言结构档案
type Profile struct {
	Lang string

	// 函数定义
	FuncKinds map[string]bool
	// AnonFuncKinds 匿名函数节点（箭头函数/函数表达式/lambda/闭包字面量，2026-09-14）：
	// 这类节点**没有名字**，若走"取第一个标识符当函数名"的兜底，会把**形参名**当函数名
	// （`arr.forEach(c => ...)` 变成名为 `c` 的函数），既污染符号表又造成同名冲突。
	// 命中此表时 funcName 返回空，由 buildFunc 合成唯一名（<anon@L行号>）——函数体照样被分析。
	AnonFuncKinds map[string]bool
	NameField     string // 函数名字段（多数为 name）
	ParamsField   string // 形参容器字段（parameters/params）
	BodyField     string // 函数体字段（body；PHP/Python 为 name）
	// 形参容器与形参节点（用于在字段缺失时兜底查找）
	ParamContainerKinds map[string]bool
	ParamKinds          map[string]bool

	// 调用
	CallKinds     map[string]bool
	CallFuncField string // 被调者字段（function/name/method）
	CallArgsField string // 实参容器字段（arguments）

	// 赋值
	AssignKinds      map[string]bool
	AssignLeftField  string
	AssignRightField string

	// 变量声明（声明式语言：var/let/局部变量）
	VarDeclKinds       map[string]bool // 容器（lexical_declaration/variable_declaration/local_variable_declaration）
	VarDeclaratorKinds map[string]bool // 声明项（variable_declarator/init_declarator）
	VarDeclNameField   string
	VarDeclValueField  string

	// 返回
	ReturnKinds map[string]bool

	// 表达式
	IdentKinds       map[string]bool
	MemberKinds      map[string]bool
	MemberObjField   string
	MemberPropField  string
	IndexKinds       map[string]bool
	IndexObjField    string
	IndexKeyField    string
	BinaryKinds      map[string]bool
	BinaryLeftField  string
	BinaryRightField string
	BinaryOpField    string // 运算符若为具名子节点则记其字段（多数语法无）
	StringKinds      map[string]bool

	// 结构
	BlockKinds  map[string]bool
	ImportKinds map[string]bool

	// 遍历循环（foreach / for-in / for-of / enhanced-for；2026-09-14 新增）
	// 必须把循环变量与迭代表达式绑定，否则 `foreach ($_GET as $v) { $cmd = $v; }`
	// 里的 $v 永远不会被污染 —— 这是真实代码里极常见的漏报形态。
	// 注意只收录"遍历容器"的循环，不含计数循环 for(i=0;...)（其变量来自计数器，非外部输入）。
	ForEachKinds      map[string]bool
	ForEachIterField  string // 迭代表达式的字段名（PHP 无字段名=取首个子节点；Ruby 需穿透 in 节点）
	ForEachValueField string // 循环变量字段名（PHP 无字段名=取 pair / 次个子节点）
	ForEachKeyField   string // key 变量字段名（仅 PHP 的 pair 场景使用）

	// ClassKinds 类/命名空间体节点（2026-09-14 新增）：用于给方法补"所属类"限定名，
	// 支撑跨方法字段污点（`__construct` 存 $this->cmd，另一方法 system($this->cmd)）。
	ClassKinds map[string]bool

	// 解构声明（2026-09-14 新增）：`const {cmd} = req.body` / `list($a) = $_GET` / `a, b = req.args`
	// 必须把解构出的每个变量绑定到右值，否则这些变量永远不脏（Node/Python/PHP 常见写法）。
	DestructureObjectKinds map[string]bool // 对象模式（按属性名绑定）
	DestructureArrayKinds  map[string]bool // 数组/元组模式（逐元素都绑定右值）

	// ConcatOps 视为"字符串拼接"的运算符（用于 concat 族判据）
	ConcatOps map[string]bool
	// SelfNames 表示"当前对象"的标识符（this/self/$this）——成员访问时视作接收者
	SelfNames map[string]bool
}

func set(keys ...string) map[string]bool {
	m := make(map[string]bool, len(keys))
	for _, k := range keys {
		m[k] = true
	}
	return m
}

var phpProfile = &Profile{
	Lang:                "php",
	FuncKinds:           set("function_definition", "method_declaration"),
	AnonFuncKinds:       set("anonymous_function", "arrow_function"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("formal_parameters"),
	ParamKinds:          set("simple_parameter", "variadic_parameter", "property_promotion_parameter"),
	CallKinds:           set("function_call_expression", "scoped_call_expression", "member_call_expression", "scoped_property_access_expression", "include_expression", "include_once_expression", "require_expression", "require_once_expression"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment_expression", "augmented_assignment_expression", "reference_assignment_expression"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("variable_declaration"),
	VarDeclaratorKinds:  set("variable_declarator"),
	VarDeclNameField:    "name",
	VarDeclValueField:   "value",
	ReturnKinds:         set("return_statement"),
	// relative_scope = `self`/`static`/`parent`；scoped_property_access_expression = 静态属性
	// `self::$cmd`（接收者在字段 scope、属性在字段 name）——2026-09-14 补齐，否则静态属性跨方法
	// 赋值/读取无法建立字段路径（表现为漏报）。
	IdentKinds:       set("variable_name", "name", "relative_scope"),
	MemberKinds:      set("member_access_expression", "nullsafe_member_access_expression", "scoped_property_access_expression"),
	MemberObjField:   "object",
	MemberPropField:  "name",
	IndexKinds:       set("subscript_expression"),
	IndexObjField:    "",
	IndexKeyField:    "",
	BinaryKinds:      set("binary_expression"),
	BinaryLeftField:  "left",
	BinaryRightField: "right",
	StringKinds:      set("string", "encapsed_string", "string_content", "heredoc"),
	BlockKinds:       set("compound_statement"),
	ImportKinds:      set("namespace_use_declaration"),
	// PHP foreach（字段名实测为空，靠子节点顺序：iterable → pair|valueVar → body）
	ForEachKinds: set("foreach_statement"),
	ClassKinds:   set("class_declaration", "trait_declaration", "interface_declaration"),
	// PHP list($a, $b) = $_GET（list_literal 子节点为 variable_name）
	DestructureArrayKinds: set("list_literal"),
	ConcatOps:             set("."),
	SelfNames:             set("$this", "self", "static", "parent"),
}

var pythonProfile = &Profile{
	Lang:                "python",
	FuncKinds:           set("function_definition"),
	AnonFuncKinds:       set("lambda"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("parameters", "lambda_parameters"),
	ParamKinds:          set("identifier", "typed_parameter", "default_parameter", "typed_default_parameter", "list_splat_pattern", "dictionary_splat_pattern"),
	CallKinds:           set("call"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment", "augmented_assignment"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier"),
	MemberKinds:         set("attribute"),
	MemberObjField:      "object",
	MemberPropField:     "attribute",
	IndexKinds:          set("subscript"),
	IndexObjField:       "value",
	IndexKeyField:       "subscript",
	BinaryKinds:         set("binary_operator", "binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string", "concatenated_string"),
	// Python for（实测 left=变量 right=可迭代）
	ForEachKinds: set("for_statement"),
	ClassKinds:   set("class_definition"),
	// Python 元组解包 a, b = request.args
	DestructureArrayKinds: set("pattern_list", "tuple_pattern"),
	ForEachIterField:      "right",
	ForEachValueField:     "left",
	BlockKinds:            set("block"),
	ImportKinds:           set("import_statement", "import_from_statement", "future_import_statement"),
	ConcatOps:             set("+"),
	SelfNames:             set("self", "cls"),
}

var javaProfile = &Profile{
	Lang:                "java",
	FuncKinds:           set("method_declaration", "constructor_declaration"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("formal_parameters"),
	ParamKinds:          set("formal_parameter", "spread_parameter", "receiver_parameter"),
	CallKinds:           set("method_invocation", "object_creation_expression"),
	CallFuncField:       "name",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment_expression"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("local_variable_declaration", "field_declaration"),
	VarDeclaratorKinds:  set("variable_declarator"),
	VarDeclNameField:    "name",
	VarDeclValueField:   "value",
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier"),
	MemberKinds:         set("field_access"),
	MemberObjField:      "object",
	MemberPropField:     "field",
	IndexKinds:          set("array_access"),
	IndexObjField:       "array",
	IndexKeyField:       "index",
	BinaryKinds:         set("binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string_literal", "string_fragment"),
	// Java 增强 for（实测 name=变量 value=可迭代）
	ForEachKinds:      set("enhanced_for_statement"),
	ClassKinds:        set("class_declaration", "interface_declaration", "enum_declaration"),
	ForEachIterField:  "value",
	ForEachValueField: "name",
	BlockKinds:        set("block"),
	ImportKinds:       set("import_declaration"),
	ConcatOps:         set("+"),
	SelfNames:         set("this"),
}

var jsProfile = &Profile{
	Lang:                "javascript",
	FuncKinds:           set("function_declaration", "generator_function_declaration", "method_definition", "function_expression", "arrow_function"),
	AnonFuncKinds:       set("function_expression", "arrow_function"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("formal_parameters"),
	ParamKinds:          set("identifier", "required_parameter", "optional_parameter", "rest_pattern", "assignment_pattern", "object_pattern", "array_pattern"),
	CallKinds:           set("call_expression", "new_expression"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment_expression", "augmented_assignment_expression"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("lexical_declaration", "variable_declaration"),
	VarDeclaratorKinds:  set("variable_declarator"),
	VarDeclNameField:    "name",
	VarDeclValueField:   "value",
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier", "property_identifier", "shorthand_property_identifier"),
	MemberKinds:         set("member_expression", "subscript_expression"),
	MemberObjField:      "object",
	MemberPropField:     "property",
	IndexKinds:          set("subscript_expression"),
	IndexObjField:       "object",
	IndexKeyField:       "index",
	BinaryKinds:         set("binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string", "template_string", "string_fragment"),
	// JS/TS for-in / for-of（实测 left=变量 right=可迭代；计数循环不收录）
	ForEachKinds: set("for_in_statement"),
	ClassKinds:   set("class_declaration"),
	// JS/TS 解构（实测 object_pattern 子节点为 shorthand_property_identifier_pattern / pair_pattern；
	// array_pattern 子节点为 identifier）
	DestructureObjectKinds: set("object_pattern"),
	DestructureArrayKinds:  set("array_pattern"),
	ForEachIterField:       "right",
	ForEachValueField:      "left",
	BlockKinds:             set("statement_block", "class_body"),
	ImportKinds:            set("import_statement"),
	ConcatOps:              set("+"),
	SelfNames:              set("this"),
}

var goProfile = &Profile{
	Lang:                "go",
	FuncKinds:           set("function_declaration", "method_declaration", "func_literal"),
	AnonFuncKinds:       set("func_literal"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("parameter_list"),
	ParamKinds:          set("parameter_declaration", "variadic_parameter_declaration"),
	CallKinds:           set("call_expression"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("short_var_declaration", "assignment_statement"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("var_declaration", "const_declaration"),
	VarDeclaratorKinds:  set("var_spec", "const_spec"),
	VarDeclNameField:    "name",
	VarDeclValueField:   "value",
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier", "field_identifier", "package_identifier"),
	MemberKinds:         set("selector_expression"),
	MemberObjField:      "operand",
	MemberPropField:     "field",
	IndexKinds:          set("index_expression"),
	IndexObjField:       "operand",
	IndexKeyField:       "index",
	BinaryKinds:         set("binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("interpreted_string_literal", "raw_string_literal", "interpreted_string_literal_content"),
	BlockKinds:          set("block"),
	ImportKinds:         set("import_declaration"),
	// Go for ... range（实测 range_clause.left 是 "k, v" 表达式列表，取最后一个为值变量）
	ForEachKinds:      set("range_clause"),
	ForEachIterField:  "right",
	ForEachValueField: "left",
	ConcatOps:         set("+"),
	SelfNames:         set(),
}

var cProfile = &Profile{
	Lang:                "c",
	FuncKinds:           set("function_definition"),
	NameField:           "declarator",
	ParamsField:         "declarator",
	BodyField:           "body",
	ParamContainerKinds: set("parameter_list"),
	ParamKinds:          set("parameter_declaration"),
	CallKinds:           set("call_expression"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment_expression"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("declaration"),
	VarDeclaratorKinds:  set("init_declarator"),
	VarDeclNameField:    "declarator",
	VarDeclValueField:   "value",
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier", "field_identifier"),
	MemberKinds:         set("field_expression"),
	MemberObjField:      "argument",
	MemberPropField:     "field",
	IndexKinds:          set("subscript_expression"),
	IndexObjField:       "argument",
	IndexKeyField:       "index",
	BinaryKinds:         set("binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string_literal", "string_content"),
	BlockKinds:          set("compound_statement"),
	ImportKinds:         set("preproc_include"),
	ConcatOps:           set(),
	SelfNames:           set("this"),
}

var csharpProfile = &Profile{
	Lang:                "csharp",
	FuncKinds:           set("method_declaration", "constructor_declaration", "local_function_statement"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("parameter_list"),
	ParamKinds:          set("parameter", "ref_parameter", "out_parameter"),
	CallKinds:           set("invocation_expression", "object_creation_expression"),
	CallFuncField:       "function",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment_expression"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	VarDeclKinds:        set("variable_declaration", "local_declaration_statement"),
	VarDeclaratorKinds:  set("variable_declarator", "single_variable_declaration"),
	VarDeclNameField:    "name",
	VarDeclValueField:   "", // C# 的 variable_declarator 值无字段（见 build.go 特例）
	ReturnKinds:         set("return_statement"),
	IdentKinds:          set("identifier"),
	MemberKinds:         set("member_access_expression"),
	MemberObjField:      "expression",
	MemberPropField:     "name",
	IndexKinds:          set("element_access_expression", "bracketed_argument_list"),
	IndexObjField:       "",
	IndexKeyField:       "",
	BinaryKinds:         set("binary_expression"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string_literal", "verbatim_string_literal", "string_literal_content"),
	// C# foreach（实测 left=变量 right=可迭代）
	ForEachKinds:      set("foreach_statement"),
	ForEachIterField:  "right",
	ForEachValueField: "left",
	ClassKinds:        set("class_declaration", "struct_declaration", "interface_declaration"),
	BlockKinds:        set("block", "declaration_list"),
	ImportKinds:       set("using_directive"),
	ConcatOps:         set("+"),
	SelfNames:         set("this", "base"),
}

var rubyProfile = &Profile{
	Lang:                "ruby",
	FuncKinds:           set("method", "singleton_method"),
	NameField:           "name",
	ParamsField:         "parameters",
	BodyField:           "body",
	ParamContainerKinds: set("method_parameters", "block_parameters"),
	ParamKinds:          set("identifier", "optional_parameter", "keyword_parameter", "splat_parameter"),
	CallKinds:           set("call", "method_call"),
	CallFuncField:       "method",
	CallArgsField:       "arguments",
	AssignKinds:         set("assignment", "operator_assignment"),
	AssignLeftField:     "left",
	AssignRightField:    "right",
	ReturnKinds:         set("return"),
	IdentKinds:          set("identifier", "instance_variable", "class_variable", "constant", "global_variable"),
	MemberKinds:         set("call"),
	MemberObjField:      "receiver",
	MemberPropField:     "method",
	IndexKinds:          set("element_reference"),
	IndexObjField:       "object",
	IndexKeyField:       "",
	BinaryKinds:         set("binary"),
	BinaryLeftField:     "left",
	BinaryRightField:    "right",
	StringKinds:         set("string", "string_content"),
	// Ruby for x in y（实测 pattern=变量 value=in 节点，可迭代在其子节点）
	ForEachKinds:      set("for"),
	ClassKinds:        set("class", "module"),
	ForEachIterField:  "value",
	ForEachValueField: "pattern",
	BlockKinds:        set("body_statement", "do_block", "block"),
	ImportKinds:       set(),
	ConcatOps:         set("+"),
	SelfNames:         set("self"),
}

// profiles 归一语言名 → Profile（tsx 复用 javascript 结构并覆盖节点差异）
var profiles = map[string]*Profile{
	"php":        phpProfile,
	"python":     pythonProfile,
	"java":       javaProfile,
	"javascript": jsProfile,
	"typescript": jsProfile,
	"tsx":        jsProfile,
	"go":         goProfile,
	"c":          cProfile,
	"cpp":        cProfile,
	"csharp":     csharpProfile,
	"ruby":       rubyProfile,
}

// ProfileFor 取某语言的档案（未知语言返回 nil）
func ProfileFor(lang string) *Profile { return profiles[lang] }

// tsxProfile Lang 显示名修正：tsx 用 js 结构，但 Lang 标为 tsx
func init() {
	t := *jsProfile
	t.Lang = "typescript"
	profiles["typescript"] = &t
	x := *jsProfile
	x.Lang = "tsx"
	profiles["tsx"] = &x
}

// extToLang 扩展名 → 解析器语言 + 归一语言名
// 归一语言名用于 Profile 查找与规则语言匹配（沿用现有规则库的 go/java/php/python/js-ts/
// c/cpp/csharp/other 口径，其中 js-ts 统一到 javascript）。
var extToLang = map[string]string{
	".php": "php", ".phtml": "php", ".php3": "php", ".php4": "php", ".php5": "php", ".inc": "php",
	".py": "python", ".pyw": "python",
	".java": "java",
	".js":   "javascript", ".mjs": "javascript", ".cjs": "javascript", ".vue": "javascript",
	".jsx": "javascript",
	".ts":  "typescript", ".mts": "typescript", ".cts": "typescript",
	".tsx": "tsx",
	".go":  "go",
	".c":   "c", ".h": "c",
	".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hpp": "cpp", ".hh": "cpp", ".hxx": "cpp",
	".cs": "csharp", ".aspx": "csharp", ".asax": "csharp",
	".rb": "ruby", ".rake": "ruby", ".gemspec": "ruby",
}

// LangForPath 由文件路径推断解析语言（未知返回空）
func LangForPath(path string) string {
	lower := toLower(path)
	// 取最后一个扩展名
	dot := -1
	for i := len(lower) - 1; i >= 0; i-- {
		if lower[i] == '.' {
			dot = i
			break
		}
		if lower[i] == '/' || lower[i] == '\\' {
			break
		}
	}
	if dot < 0 {
		return ""
	}
	return extToLang[lower[dot:]]
}

// RuleLang 归一语言名 → 规则库语言口径（js-ts 合并，tsx 归 js-ts）
func RuleLang(lang string) string {
	switch lang {
	case "javascript", "typescript", "tsx":
		return "js-ts"
	case "":
		return "other"
	}
	return lang
}

func toLower(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}
