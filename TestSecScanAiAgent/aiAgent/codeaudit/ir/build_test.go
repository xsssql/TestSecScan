package ir

// build_test.go —— 归一化 IR 的多语言单测（2026-09-14）
//
// 断言每个语言都能：识别出函数（名/形参）、赋值（左值/右值）、调用（点分被调路径）、return。
// 这是后续符号表/调用图/数据流的正确性基础。

import (
	"context"
	"strings"
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/wasmassets"
	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
)

var testRT *wasmrt.Runtime

func runtime(t *testing.T) *wasmrt.Runtime {
	t.Helper()
	if testRT != nil {
		return testRT
	}
	wasm, _, err := wasmassets.LoadWasm("")
	if err != nil {
		t.Fatalf("加载 wasm 失败: %v", err)
	}
	rt, err := wasmrt.New(context.Background(), wasm, 2)
	if err != nil {
		t.Fatalf("创建运行时失败: %v", err)
	}
	testRT = rt
	return rt
}

func buildFor(t *testing.T, path, src string) *File {
	t.Helper()
	lang := LangForPath(path)
	if lang == "" {
		t.Fatalf("无法从路径推断语言: %s", path)
	}
	rt := runtime(t)
	id, ok := rt.LangID(lang)
	if !ok {
		t.Fatalf("wasm 无语言: %s", lang)
	}
	tree, err := rt.Parse(id, []byte(src))
	if err != nil {
		t.Fatalf("解析失败(%s): %v", lang, err)
	}
	return BuildFile(tree, []byte(src), path, lang)
}

// findFunc 找指定名字的函数
func findFunc(f *File, name string) *Func {
	for _, fn := range f.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	return nil
}

// collectCalleePaths 收集函数内所有调用的点分路径
func collectCalleePaths(fn *Func) []string {
	var out []string
	var walkExpr func(e *Expr)
	walkExpr = func(e *Expr) {
		if e == nil {
			return
		}
		if e.Kind == ExprCall {
			if p := e.Callee.CalleePath(); p != "" {
				out = append(out, p)
			}
		}
		walkExpr(e.Callee)
		walkExpr(e.Base)
		walkExpr(e.Left)
		walkExpr(e.Right)
		walkExpr(e.Key)
		for _, a := range e.Args {
			walkExpr(a)
		}
	}
	for i := range fn.Stmts {
		s := &fn.Stmts[i]
		walkExpr(s.LHS)
		walkExpr(s.RHS)
		walkExpr(s.Expr)
	}
	return out
}

func hasPath(paths []string, want string) bool {
	for _, p := range paths {
		if p == want {
			return true
		}
	}
	return false
}

// TestIRBasicStructures 逐语言验证 IR 的函数/形参/赋值/调用/返回
func TestIRBasicStructures(t *testing.T) {
	cases := []struct {
		path    string
		src     string
		fnName  string
		params  []string
		callees []string
	}{
		{
			"App/Http/run.php",
			"<?php\nnamespace App\\Http;\nfunction run($a, $b) {\n  $sql = $_GET['id'];\n  $y = Helper::get($a);\n  $o->m($b);\n  mysqli_query($conn, $sql);\n  return $sql;\n}\n",
			"run", []string{"$a", "$b"}, []string{"Helper.get", "$o.m", "mysqli_query"},
		},
		{
			"app/run.py",
			"def run(a, b):\n    x = request.args.get('id')\n    y = helper.get(x)\n    os.system(x)\n    return x\n",
			"run", []string{"a", "b"}, []string{"request.args.get", "helper.get", "os.system"},
		},
		{
			"App.java",
			"class A {\n  String run(String a, int b) {\n    String x = request.getParameter(\"id\");\n    Runtime.getRuntime().exec(x);\n    return x;\n  }\n}\n",
			"run", []string{"a", "b"}, []string{"request.getParameter", "Runtime.getRuntime().exec"},
		},
		{
			"run.js",
			"function run(a, b) {\n  const x = req.query.id;\n  cp.exec(x);\n  return x;\n}\n",
			"run", []string{"a", "b"}, []string{"cp.exec"},
		},
		{
			"run.ts",
			"function run(a: string, b: number): string {\n  const x = req.query.id;\n  exec(x);\n  return x;\n}\n",
			"run", []string{"a", "b"}, []string{"exec"},
		},
		{
			"run.go",
			"package m\n\nfunc run(c *gin.Context, b string) string {\n  x := c.Query(\"id\")\n  exec.Command(x)\n  return x\n}\n",
			"run", []string{"c", "b"}, []string{"c.Query", "exec.Command"},
		},
		{
			"run.c",
			"int run(char* a, int b) {\n  char* x = getenv(\"ID\");\n  system(x);\n  return 0;\n}\n",
			"run", []string{"a", "b"}, []string{"getenv", "system"},
		},
		{
			"run.cpp",
			"int run(char* a, int b) {\n  char* x = getenv(\"ID\");\n  system(x);\n  return 0;\n}\n",
			"run", []string{"a", "b"}, []string{"getenv", "system"},
		},
		{
			"Handler.cs",
			"class A {\n  string Run(string a, int b) {\n    var x = Request.QueryString[\"id\"];\n    Process.Start(x);\n    return x;\n  }\n}\n",
			"Run", []string{"a", "b"}, []string{"Process.Start"},
		},
		{
			"run.rb",
			"def run(a, b)\n  x = params[:id]\n  helper.get(x)\n  system(x)\n  return x\nend\n",
			"run", []string{"a", "b"}, []string{"helper.get", "system"},
		},
	}

	for _, c := range cases {
		c := c
		t.Run(c.path, func(t *testing.T) {
			f := buildFor(t, c.path, c.src)
			fn := findFunc(f, c.fnName)
			if fn == nil {
				var names []string
				for _, x := range f.Funcs {
					names = append(names, x.Name)
				}
				t.Fatalf("未找到函数 %q；实际函数: %v", c.fnName, names)
			}
			if len(fn.Params) != len(c.params) {
				t.Fatalf("形参数不符: got %+v want %v", fn.Params, c.params)
			}
			for i, want := range c.params {
				if fn.Params[i].Name != want {
					t.Errorf("形参[%d] = %q, want %q (全部: %+v)", i, fn.Params[i].Name, want, fn.Params)
				}
			}
			paths := collectCalleePaths(fn)
			for _, want := range c.callees {
				if !hasPath(paths, want) {
					t.Errorf("未找到调用路径 %q；实际: %v", want, paths)
				}
			}
			// 必须存在赋值语句
			assigns := 0
			for i := range fn.Stmts {
				if fn.Stmts[i].Kind == StmtAssign {
					assigns++
				}
			}
			if assigns == 0 {
				t.Error("未识别出任何赋值语句")
			}
			// 必须有 return
			rets := 0
			for i := range fn.Stmts {
				if fn.Stmts[i].Kind == StmtReturn {
					rets++
				}
			}
			if rets == 0 {
				t.Error("未识别出 return 语句")
			}
		})
	}
}

// TestIRAssignTargetAndConcat 赋值左值路径与字符串拼接识别
func TestIRAssignTargetAndConcat(t *testing.T) {
	f := buildFor(t, "a.php", "<?php\nfunction f($a) {\n  $sql = \"select \" . $a;\n  $obj->field = $a;\n  return $sql;\n}\n")
	fn := findFunc(f, "f")
	if fn == nil {
		t.Fatal("未找到函数 f")
	}
	var foundSimple, foundMember, foundConcat bool
	for i := range fn.Stmts {
		s := &fn.Stmts[i]
		if s.Kind != StmtAssign || s.LHS == nil || s.RHS == nil {
			continue
		}
		switch s.LHS.CalleePath() {
		case "$sql":
			foundSimple = true
			if s.RHS.Kind == ExprBinary && s.RHS.Op == "." {
				foundConcat = true
			}
		case "$obj.field":
			foundMember = true
		}
	}
	if !foundSimple {
		t.Error("未识别简单变量赋值 $sql")
	}
	if !foundMember {
		t.Error("未识别成员赋值 $obj.field")
	}
	if !foundConcat {
		t.Error("未识别 PHP 的 . 字符串拼接")
	}
}

// TestIRImports 各语言导入解析
func TestIRImports(t *testing.T) {
	f := buildFor(t, "a.go", "package m\n\nimport (\n  \"os/exec\"\n  \"github.com/gin-gonic/gin\"\n)\n\nfunc run() {}\n")
	if f.Package != "m" {
		t.Errorf("Go 包名 = %q, want m", f.Package)
	}
	if len(f.Imports) != 2 {
		t.Fatalf("Go 导入数 = %d, want 2 (%+v)", len(f.Imports), f.Imports)
	}
	seen := map[string]bool{}
	for _, im := range f.Imports {
		seen[im.Path] = true
	}
	if !seen["os/exec"] || !seen["github.com/gin-gonic/gin"] {
		t.Errorf("Go 导入路径不完整: %+v", f.Imports)
	}

	fpy := buildFor(t, "a.py", "from flask import request\nimport os\n\ndef f():\n    pass\n")
	if len(fpy.Imports) < 2 {
		t.Errorf("Python 导入数偏少: %+v", fpy.Imports)
	}

	// Java 包名
	fj := buildFor(t, "A.java", "package com.app;\nimport java.util.List;\nclass A { void f() {} }\n")
	if fj.Package != "com.app" {
		t.Errorf("Java 包名 = %q, want com.app", fj.Package)
	}
}

// TestIRLangMapping 扩展名 → 语言映射
func TestIRLangMapping(t *testing.T) {
	cases := map[string]string{
		"a.php": "php", "a.PHP": "php", "a.py": "python", "a.java": "java",
		"a.js": "javascript", "a.jsx": "javascript", "a.vue": "javascript",
		"a.ts": "typescript", "a.tsx": "tsx", "a.go": "go",
		"a.c": "c", "a.h": "c", "a.cpp": "cpp", "a.hpp": "cpp",
		"a.cs": "csharp", "a.rb": "ruby",
	}
	for path, want := range cases {
		if got := LangForPath(path); got != want {
			t.Errorf("LangForPath(%s) = %q, want %q", path, got, want)
		}
	}
	if LangForPath("a.txt") != "" {
		t.Error("未知扩展名应返回空")
	}
	if RuleLang("tsx") != "js-ts" || RuleLang("javascript") != "js-ts" || RuleLang("php") != "php" {
		t.Error("RuleLang 映射错误")
	}
}

// ── 2026-09-14 修复的回归测试 ─────────────────────────────────────────────

// TestIRGlobalStmtsWithFuncs 文件内既有函数定义又有顶层代码时，顶层语句必须照样收集。
// 回归背景：BuildFile 此前只在 `len(Funcs)==0` 时才 flatten 顶层，
// 导致"函数 + 过程式代码"混排的文件（PHP/JS/Python 极常见）顶层代码被整体丢弃 →
// 顶层源→汇数据流完全分析不到（真实漏报）。
func TestIRGlobalStmtsWithFuncs(t *testing.T) {
	src := "<?php\nfunction helper($p) { return $p; }\n$cmd = helper($_GET['x']);\nsystem($cmd);\n"
	f := buildFor(t, "a.php", src)
	if len(f.Funcs) != 1 {
		t.Fatalf("应识别 1 个函数，实际 %d", len(f.Funcs))
	}
	if len(f.GlobalStmts) < 2 {
		t.Fatalf("函数之外的顶层语句必须被收集（赋值 + 调用），实际 %d 条: %+v",
			len(f.GlobalStmts), f.GlobalStmts)
	}
	// 顶层语句不得把函数体内的语句混进来（owner=nil 时 flatten 必须跳过函数节点）
	for _, st := range f.GlobalStmts {
		if st.Kind == StmtReturn {
			t.Errorf("函数体内的 return 不应出现在顶层语句里: %+v", st)
		}
	}
	// 函数体自身仍应正常收集
	if n := len(f.Funcs[0].Stmts); n != 1 {
		t.Errorf("函数体应有 1 条 return，实际 %d", n)
	}
}

// TestIRForEachBindsLoopVar 遍历循环必须把循环变量绑定到迭代表达式，
// 否则 `foreach ($_GET as $v) { $cmd = $v; }` 里的循环变量永远不会被污染。
func TestIRForEachBindsLoopVar(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		src      string
		wantVars []string // 期望出现的赋值左值（循环变量/key）
	}{
		{"php_带key", "a.php",
			"<?php\nforeach ($_GET as $k => $v) { $cmd = $v; }\n", []string{"$k", "$v"}},
		{"php_单变量", "a.php",
			"<?php\nforeach ($_GET as $v) { $cmd = $v; }\n", []string{"$v"}},
		{"python", "a.py",
			"def f():\n    for k in request.args:\n        cmd = k\n", []string{"k"}},
		{"javascript", "a.js",
			"function f() {\n  for (const x of req.body) { cmd(x); }\n}\n", []string{"x"}},
		{"java", "A.java",
			"class A { void f() {\n  for (String x : list) { cmd(x); }\n} }\n", []string{"x"}},
		{"csharp", "A.cs",
			"class A { void F() {\n  foreach (var x in list) { Cmd(x); }\n} }\n", []string{"x"}},
		{"ruby", "a.rb",
			"def f\n  for x in params do\n    cmd(x)\n  end\nend\n", []string{"x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := buildFor(t, c.path, c.src)
			stmts := f.GlobalStmts
			for _, fn := range f.Funcs {
				stmts = append(stmts, fn.Stmts...)
			}
			got := map[string]bool{}
			for _, st := range stmts {
				if st.Kind != StmtAssign || st.LHS == nil || st.RHS == nil {
					continue
				}
				if st.RHS.Kind != ExprIdent && st.RHS.Kind != ExprMember && st.RHS.Kind != ExprIndex {
					continue
				}
				if n, ok := st.LHS.SimpleName(); ok {
					got[n] = true
				}
			}
			for _, w := range c.wantVars {
				if !got[w] {
					t.Errorf("循环变量 %s 应被绑定为赋值（实际左值集合 %v）", w, got)
				}
			}
		})
	}
}

// TestIRClassQualifiedFunc 方法应带所属类（Qual = Class::method），
// 这是"跨方法字段污点按类隔离"的前提（避免不同类同名字段串味）。
func TestIRClassQualifiedFunc(t *testing.T) {
	cases := []struct{ name, path, src, cls, fn string }{
		{"php", "c.php", "<?php\nclass C {\n  function run() { return 1; }\n}\n", "C", "run"},
		{"java", "C.java", "class C {\n  void run() { int a = 1; }\n}\n", "C", "run"},
		{"python", "c.py", "class C:\n    def run(self):\n        return 1\n", "C", "run"},
		{"javascript", "c.js", "class C {\n  run() { return 1; }\n}\n", "C", "run"},
		{"csharp", "C.cs", "class C {\n  void Run() { int a = 1; }\n}\n", "C", "Run"},
		{"ruby", "c.rb", "class C\n  def run\n    1\n  end\nend\n", "C", "run"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := buildFor(t, c.path, c.src)
			fn := findFunc(f, c.fn)
			if fn == nil {
				t.Fatalf("未识别方法 %s（funcs=%d）", c.fn, len(f.Funcs))
			}
			if fn.Class != c.cls {
				t.Errorf("所属类应为 %s，实际 %q", c.cls, fn.Class)
			}
			if !strings.Contains(fn.Qual, c.cls+"::"+c.fn) {
				t.Errorf("限定名应含 %s::%s，实际 %q", c.cls, c.fn, fn.Qual)
			}
		})
	}
	// 自由函数不带类
	free := buildFor(t, "free.php", "<?php\nfunction helper() { return 1; }\n")
	if fn := findFunc(free, "helper"); fn == nil || fn.Class != "" {
		t.Errorf("自由函数 Class 应为空，实际 %+v", fn)
	}
}
