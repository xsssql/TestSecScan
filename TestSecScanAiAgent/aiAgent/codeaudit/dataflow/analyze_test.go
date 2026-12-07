package dataflow

// analyze_test.go —— 过程间字段敏感污点数据流测试（2026-09-14）
//
// 覆盖：同文件多跳、字段敏感、净化截断、跨文件返回污染、跨包同名不串味、
// 多语言源→汇，以及多路径可达图。

import (
	"context"
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/ir"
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

// buildProject 把 path→源码 构建为项目 IR
func buildProject(t *testing.T, files map[string]string) *ir.Project {
	t.Helper()
	rt := runtime(t)
	p := &ir.Project{}
	// 固定顺序，保证可复现
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sortStrings(paths)
	for _, path := range paths {
		src := files[path]
		lang := ir.LangForPath(path)
		if lang == "" {
			t.Fatalf("无法推断语言: %s", path)
		}
		id, ok := rt.LangID(lang)
		if !ok {
			t.Fatalf("wasm 无语言: %s", lang)
		}
		tree, err := rt.Parse(id, []byte(src))
		if err != nil {
			t.Fatalf("解析失败(%s): %v", lang, err)
		}
		p.Files = append(p.Files, ir.BuildFile(tree, []byte(src), path, lang))
	}
	return p
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// phpConfig 一组常用声明
func phpConfig() Config {
	return Config{
		Sources:    []Source{{Path: "$_GET"}, {Path: "$_POST"}, {Path: "$_REQUEST"}},
		Sinks:      []Sink{{Path: "mysqli_query", ArgIndex: -1, RiskLevel: 4, Name: "SQL注入"}, {Path: "system", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
		Sanitizers: []Sanitizer{{Path: "escapeshellarg"}, {Path: "intval"}},
	}
}

func hasFinding(fs []Finding, file, sink string) bool {
	want := normPath(sink)
	for _, f := range fs {
		if f.File == file && normPath(f.SinkPath) == want {
			return true
		}
	}
	return false
}

// TestSameFileMultiHop 同文件多跳：$_GET → $sql → mysqli_query
func TestSameFileMultiHop(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $id = $_GET['id'];\n  $sql = \"select \" . $id;\n  mysqli_query($conn, $sql);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	if !hasFinding(fs, "a.php", "mysqli_query") {
		t.Fatalf("应命中 mysqli_query，实际: %+v", fs)
	}
	for _, f := range fs {
		if f.SinkPath == "mysqli_query" {
			if f.Graph == nil || len(f.Graph.Nodes) < 2 {
				t.Fatalf("应产出污点图（源→sink），实际: %+v", f.Graph)
			}
			// 图里必须有一个 source 节点和一个 sink 节点
			var src, sink bool
			for _, n := range f.Graph.Nodes {
				if n.Kind == "source" {
					src = true
				}
				if n.Kind == "sink" {
					sink = true
				}
			}
			if !src || !sink {
				t.Fatalf("图缺少 source/sink 节点: %+v", f.Graph)
			}
		}
	}
}

// TestFieldSensitive 字段敏感：$o->f 被污染 → system($o->f) 命中；未污染的字段不命中
func TestFieldSensitive(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $o->safe = 'abc';\n  $o->danger = $_GET['x'];\n  system($o->danger);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	if !hasFinding(fs, "a.php", "system") {
		t.Fatalf("字段敏感应命中 system，实际: %+v", fs)
	}
}

// TestSanitizerCutsTaint 净化器截断：escapeshellarg 之后不再命中
func TestSanitizerCutsTaint(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $x = $_GET['x'];\n  $y = escapeshellarg($x);\n  system($y);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	if hasFinding(fs, "a.php", "system") {
		t.Fatalf("净化后不应命中，实际: %+v", fs)
	}
}

// TestCrossFileReturn 跨文件返回污染：helper 返回污染值 → 调用方 sink
func TestCrossFileReturn(t *testing.T) {
	p := buildProject(t, map[string]string{
		"lib/helper.php": "<?php\nfunction getInput() {\n  return $_GET['x'];\n}\n",
		"web/use.php":    "<?php\nfunction f() {\n  $v = getInput();\n  system($v);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	if !hasFinding(fs, "web/use.php", "system") {
		t.Fatalf("跨文件返回污染应命中，实际: %+v", fs)
	}
}

// TestCrossFileParamToSink 跨文件形参→sink：sink 在被调函数内
func TestCrossFileParamToSink(t *testing.T) {
	p := buildProject(t, map[string]string{
		"lib/run.php": "<?php\nfunction runCmd($cmd) {\n  system($cmd);\n}\n",
		"web/a.php":   "<?php\nfunction f() {\n  $x = $_GET['x'];\n  runCmd($x);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	if !hasFinding(fs, "lib/run.php", "system") && !hasFinding(fs, "web/a.php", "runCmd") {
		t.Fatalf("形参→sink 跨文件应命中（被调方或调用方），实际: %+v", fs)
	}
}

// TestPackageIsolation 跨包同名函数不串味：只认导入的那个包
func TestPackageIsolation(t *testing.T) {
	p := buildProject(t, map[string]string{
		"p1/p1.go":     "package p1\n\nimport \"os\"\n\nfunc Get() string {\n  return os.Getenv(\"X\")\n}\n",
		"p2/p2.go":     "package p2\n\nfunc Get() string {\n  return \"safe\"\n}\n",
		"bad/bad.go":   "package bad\n\nimport \"example.com/p1\"\n\nfunc F() {\n  v := p1.Get()\n  exec.Command(v)\n}\n",
		"good/good.go": "package good\n\nimport \"example.com/p2\"\n\nfunc F() {\n  v := p2.Get()\n  exec.Command(v)\n}\n",
	})
	cfg := Config{
		Sources: []Source{{Path: "os.Getenv"}},
		Sinks:   []Sink{{Path: "exec.Command", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}
	fs := Analyze(p, cfg)
	if !hasFinding(fs, "bad/bad.go", "exec.Command") {
		t.Errorf("导入 p1（污染源）应命中，实际: %+v", fs)
	}
	if hasFinding(fs, "good/good.go", "exec.Command") {
		t.Errorf("导入 p2（安全实现）不应命中（同名串味），实际: %+v", fs)
	}
}

// TestMultiPathGraph 多路径可达：同一 sink 由两个源经不同变量到达
func TestMultiPathGraph(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $a = $_GET['a'];\n  $b = $_POST['b'];\n  system($a . $b);\n}\n",
	})
	fs := Analyze(p, phpConfig())
	var target *Finding
	for i := range fs {
		if fs[i].SinkPath == "system" {
			target = &fs[i]
		}
	}
	if target == nil {
		t.Fatalf("应命中 system，实际: %+v", fs)
	}
	if target.Graph == nil {
		t.Fatal("应产出图")
	}
	srcCnt := 0
	for _, n := range target.Graph.Nodes {
		if n.Kind == "source" {
			srcCnt++
		}
	}
	if srcCnt < 2 {
		t.Fatalf("两个源应产生 >=2 个 source 节点（多路径），实际 %d: %+v", srcCnt, target.Graph)
	}
	// source → sink 的路径应 >= 2 条
	if paths := countPaths(target.Graph); paths < 2 {
		t.Errorf("多路径可达应 >=2 条，实际 %d", paths)
	}
}

// countPaths 统计 source→sink 路径数（DAG，带深度保护）
func countPaths(g *Graph) int {
	if g == nil {
		return 0
	}
	adj := map[int][]int{}
	indeg := map[int]int{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	count := 0
	var dfs func(id, depth int)
	dfs = func(id, depth int) {
		if depth > 40 {
			return
		}
		if g.Nodes[id].Kind == "sink" {
			count++
			return
		}
		for _, to := range adj[id] {
			dfs(to, depth+1)
		}
	}
	for i := range g.Nodes {
		if g.Nodes[i].Kind == "source" && indeg[i] == 0 {
			dfs(i, 0)
		}
	}
	return count
}

// TestOtherLanguages 各语言 源→汇 基本命中
func TestOtherLanguages(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		cfg   Config
		file  string
		sink  string
	}{
		{
			"python", map[string]string{"a.py": "import os\ndef f():\n    x = request.args.get('c')\n    os.system(x)\n"},
			Config{Sources: []Source{{Path: "request.args"}}, Sinks: []Sink{{Path: "os.system", ArgIndex: -1, RiskLevel: 4}}},
			"a.py", "os.system",
		},
		{
			"java", map[string]string{"A.java": "class A {\n  void f() {\n    String x = request.getParameter(\"c\");\n    Runtime.getRuntime().exec(x);\n  }\n}\n"},
			Config{Sources: []Source{{Path: "request.getParameter"}}, Sinks: []Sink{{Path: "Runtime.getRuntime.exec", ArgIndex: -1, RiskLevel: 4}}},
			"A.java", "Runtime.getRuntime.exec",
		},
		{
			"javascript", map[string]string{"a.js": "function f() {\n  const x = req.query.c;\n  cp.exec(x);\n}\n"},
			Config{Sources: []Source{{Path: "req.query"}}, Sinks: []Sink{{Path: "cp.exec", ArgIndex: -1, RiskLevel: 4}}},
			"a.js", "cp.exec",
		},
		{
			"typescript", map[string]string{"a.ts": "function f() {\n  const x: string = req.query.c;\n  exec(x);\n}\n"},
			Config{Sources: []Source{{Path: "req.query"}}, Sinks: []Sink{{Path: "exec", ArgIndex: -1, RiskLevel: 4}}},
			"a.ts", "exec",
		},
		{
			"go", map[string]string{"a.go": "package m\n\nimport \"os/exec\"\n\nfunc f(c *gin.Context) {\n  x := c.Query(\"c\")\n  exec.Command(x)\n}\n"},
			Config{Sources: []Source{{Path: "c.Query"}}, Sinks: []Sink{{Path: "exec.Command", ArgIndex: -1, RiskLevel: 4}}},
			"a.go", "exec.Command",
		},
		{
			"c", map[string]string{"a.c": "int f(char** argv) {\n  char* x = getenv(\"ID\");\n  system(x);\n  return 0;\n}\n"},
			Config{Sources: []Source{{Path: "getenv"}}, Sinks: []Sink{{Path: "system", ArgIndex: -1, RiskLevel: 4}}},
			"a.c", "system",
		},
		{
			"cpp", map[string]string{"a.cpp": "int f(char** argv) {\n  char* x = getenv(\"ID\");\n  system(x);\n  return 0;\n}\n"},
			Config{Sources: []Source{{Path: "getenv"}}, Sinks: []Sink{{Path: "system", ArgIndex: -1, RiskLevel: 4}}},
			"a.cpp", "system",
		},
		{
			"csharp", map[string]string{"A.cs": "class A {\n  void F() {\n    var x = Request.QueryString[\"id\"];\n    Process.Start(x);\n  }\n}\n"},
			Config{Sources: []Source{{Path: "Request.QueryString"}}, Sinks: []Sink{{Path: "Process.Start", ArgIndex: -1, RiskLevel: 4}}},
			"A.cs", "Process.Start",
		},
		{
			"ruby", map[string]string{"a.rb": "def f\n  x = params[:id]\n  system(x)\nend\n"},
			Config{Sources: []Source{{Path: "params"}}, Sinks: []Sink{{Path: "system", ArgIndex: -1, RiskLevel: 4}}},
			"a.rb", "system",
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, c.files)
			fs := Analyze(p, c.cfg)
			if !hasFinding(fs, c.file, c.sink) {
				t.Fatalf("应命中 %s@%s，实际: %+v", c.sink, c.file, fs)
			}
		})
	}
}

// ── 2026-09-14 修复的回归测试 ─────────────────────────────────────────────

// TestGlobalScopeTaintFlow 顶层（全局作用域）代码的源→汇必须被分析。
// 回归背景：IR 此前只在"文件内无函数"时收集顶层语句，导致"函数 + 过程式代码"的文件
// （PHP/JS/Python 常见）顶层数据流完全丢失。
func TestGlobalScopeTaintFlow(t *testing.T) {
	p := buildProject(t, map[string]string{
		// 文件里既有函数定义，又有顶层代码：顶层那条链必须命中
		"a.php": "<?php\nfunction helper($p) { return $p; }\n$cmd = helper($_GET['x']);\nsystem($cmd);\n",
	})
	fs := Analyze(p, phpConfig())
	if !hasFinding(fs, "a.php", "system") {
		t.Fatalf("顶层代码 + 函数共存时，顶层污点链应命中 system，实际: %+v", fs)
	}
}

// TestForEachLoopVarTaint 遍历循环变量应承接迭代表达式的污染（多语言）。
// 回归背景：循环变量此前从未被赋值 → `foreach ($_GET as $v) { $cmd = $v; }` 恒不命中。
func TestForEachLoopVarTaint(t *testing.T) {
	cases := []struct {
		name, path, src, sink string
		cfg                   Config
	}{
		{"php_值变量", "a.php",
			"<?php\nforeach ($_GET as $k => $v) { $cmd = $v; }\nsystem($cmd);\n",
			"system", phpConfig()},
		{"php_键变量", "a.php",
			"<?php\nforeach ($_GET as $k => $v) { $cmd = $k; }\nsystem($cmd);\n",
			"system", phpConfig()},
		{"php_循环体内直接调用", "a.php",
			"<?php\nforeach ($_GET as $v) { system($v); }\n",
			"system", phpConfig()},
		{"python", "a.py",
			"import os\ndef f():\n    for k in request.args:\n        os.system(k)\n",
			"os.system", pyConfig()},
		{"javascript", "a.js",
			"function f() {\n  for (const x of req.body) { child_process.exec(x); }\n}\n",
			"child_process.exec", jsConfig()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{c.path: c.src})
			fs := Analyze(p, c.cfg)
			if !hasFinding(fs, c.path, c.sink) {
				t.Fatalf("循环变量应承接污染并命中 %s，实际: %+v", c.sink, fs)
			}
		})
	}
}

// TestForEachCleanIterableNoFP 迭代表达式本身干净时不得误报（循环绑定不能引入假阳性）
func TestForEachCleanIterableNoFP(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\n$safe = ['a', 'b'];\nforeach ($safe as $v) { system($v); }\n",
	})
	fs := Analyze(p, phpConfig())
	if hasFinding(fs, "a.php", "system") {
		t.Fatalf("干净数组不应命中（避免循环绑定引入误报），实际: %+v", fs)
	}
}

// pyConfig / jsConfig 多语言最小配置（源→汇）
func pyConfig() Config {
	return Config{
		Sources:    []Source{{Path: "request.args"}, {Path: "request.form"}},
		Sinks:      []Sink{{Path: "os.system", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
		Sanitizers: []Sanitizer{{Path: "shlex.quote"}},
	}
}

func jsConfig() Config {
	return Config{
		Sources:    []Source{{Path: "req.body"}, {Path: "req.query"}, {Path: "req.params"}},
		Sinks:      []Sink{{Path: "child_process.exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
		Sanitizers: []Sanitizer{{Path: "parseInt"}},
	}
}

// ── 2026-09-14 第二轮修复的回归测试（实测找出的 7 类漏报）─────────────────────

// TestTaintThroughInterpolation 字符串插值/模板串中的污点必须保留。
// 回归背景：ExprString 此前直接返回"无污染"，导致 PHP `"id=$x"`、Python f-string、
// JS 模板串里的污染在此断掉（三种语言里都极常见）。
func TestTaintThroughInterpolation(t *testing.T) {
	php := phpConfig()
	cases := []struct {
		name, path, src, sink string
		cfg                   Config
	}{
		{"php_简单插值", "a.php",
			"<?php\n$sql = \"select * from t where id=$_GET[x]\";\nmysqli_query($conn, $sql);\n",
			"mysqli_query", php},
		{"php_大括号插值", "a.php",
			"<?php\n$a = $_GET['x'];\n$sql = \"select * from t where id={$a}\";\nmysqli_query($conn, $sql);\n",
			"mysqli_query", php},
		{"php_三元", "a.php",
			"<?php\n$x = isset($_GET['a']) ? $_GET['a'] : 'd';\nsystem($x);\n",
			"system", php},
		{"php_链式赋值", "a.php",
			"<?php\n$a = $b = $_GET['x'];\nsystem($a);\n",
			"system", php},
		{"python_fstring", "a.py",
			"import os\ndef f():\n    x = f\"{request.args['id']}\"\n    os.system(x)\n",
			"os.system", pyConfig()},
		{"javascript_模板串", "a.js",
			"function f() {\n  const x = `${req.body.cmd}`;\n  child_process.exec(x);\n}\n",
			"child_process.exec", jsConfig()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{c.path: c.src})
			if fs := Analyze(p, c.cfg); !hasFinding(fs, c.path, c.sink) {
				t.Fatalf("插值/容器表达式的污点应到达 %s，实际: %+v", c.sink, fs)
			}
		})
	}
}

// TestDestructuringBindsTaint 解构声明的每个变量都要绑定右值。
func TestDestructuringBindsTaint(t *testing.T) {
	cases := []struct {
		name, path, src, sink string
		cfg                   Config
	}{
		{"js_对象解构_简写", "a.js",
			"function f() {\n  const { cmd } = req.body;\n  child_process.exec(cmd);\n}\n",
			"child_process.exec", jsConfig()},
		{"js_对象解构_改名", "a.js",
			"function f() {\n  const { a: alias } = req.body;\n  child_process.exec(alias);\n}\n",
			"child_process.exec", jsConfig()},
		{"js_数组解构", "a.js",
			"function f() {\n  const [x, y] = req.body.list;\n  child_process.exec(y);\n}\n",
			"child_process.exec", jsConfig()},
		{"php_list", "a.php",
			"<?php\nlist($a, $b) = $_GET;\nsystem($b);\n",
			"system", phpConfig()},
		{"python_元组解包", "a.py",
			"import os\ndef f():\n    a, b = request.args\n    os.system(b)\n",
			"os.system", pyConfig()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{c.path: c.src})
			if fs := Analyze(p, c.cfg); !hasFinding(fs, c.path, c.sink) {
				t.Fatalf("解构变量应承接污染并到达 %s，实际: %+v", c.sink, fs)
			}
		})
	}
}

// TestGoRangeLoopVarTaint Go `for k, v := range` 的值变量应承接迭代表达式的污染。
func TestGoRangeLoopVarTaint(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.go": "package main\nfunc f() {\n  for _, v := range r.URL.Query() {\n    exec.Command(v)\n  }\n}\n",
	})
	cfg := Config{
		Sources: []Source{{Path: "r.URL"}},
		Sinks:   []Sink{{Path: "exec.Command", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}
	if fs := Analyze(p, cfg); !hasFinding(fs, "a.go", "exec.Command") {
		t.Fatalf("Go range 值变量应承接污染，实际: %+v", fs)
	}
}

// TestCrossMethodFieldTaint 构造器写入的对象字段应能被同类其它方法读到。
func TestCrossMethodFieldTaint(t *testing.T) {
	p := buildProject(t, map[string]string{
		"c.php": "<?php\nclass C {\n  public $cmd;\n  function __construct() { $this->cmd = $_GET['x']; }\n  function run() { system($this->cmd); }\n}\n",
	})
	if fs := Analyze(p, phpConfig()); !hasFinding(fs, "c.php", "system") {
		t.Fatalf("同类其它方法应读到构造器写入的污染字段，实际: %+v", fs)
	}
}

// TestCrossClassFieldNoCrosstalk 不同类的同名字段不得互相污染（字段摘要按"文件+类"隔离）。
// 这是本轮新增字段摘要功能最重要的**防误报**测试。
func TestCrossClassFieldNoCrosstalk(t *testing.T) {
	p := buildProject(t, map[string]string{
		"c.php": "<?php\n" +
			"class Safe {\n  public $cmd;\n  function run() { system($this->cmd); }\n}\n" + // 从未赋值 → 不应命中
			"class Dirty {\n  public $cmd;\n  function __construct() { $this->cmd = $_GET['x']; }\n}\n",
	})
	fs := Analyze(p, phpConfig())
	// Safe::run 里 system($this->cmd) 的字段从未被赋过值：不应命中。
	// Dirty 类只是把源存进字段，没有到达 sink：也不应命中。
	if len(fs) != 0 {
		t.Fatalf("跨类同名字段不得串味（预期 0 命中），实际: %+v", fs)
	}
}

// TestNoFalsePositiveOnSafePatterns 安全写法不得命中——本轮新增能力（容器合并/解构/循环绑定/
// 字段摘要）都不得引入假阳性。这是与上面各"漏报修复"配套的**反向约束**测试。
func TestNoFalsePositiveOnSafePatterns(t *testing.T) {
	phpConst := Config{
		Sources:    []Source{{Path: "$_GET"}},
		Sinks:      []Sink{{Path: "system", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
		Sanitizers: []Sanitizer{{Path: "escapeshellarg"}},
	}
	cases := []struct {
		name, path, src string
		cfg             Config
	}{
		{"php_常量变量插值", "a.php", "<?php\n$s = 'abc';\n$y = \"prefix $s\";\nsystem($y);\n", phpConst},
		{"php_纯字面量插值", "a.php", "<?php\n$y = \"prefix fixed\";\nsystem($y);\n", phpConst},
		{"php_净化后插值", "a.php", "<?php\n$x = escapeshellarg($_GET['a']);\n$y = \"ls $x\";\nsystem($y);\n", phpConst},
		{"php_常量三元", "a.php", "<?php\n$x = true ? 'a' : 'b';\nsystem($x);\n", phpConst},
		{"php_安全解构", "a.php", "<?php\nlist($a, $b) = ['x','y'];\nsystem($b);\n", phpConst},
		{"php_未赋值的类字段", "a.php", "<?php\nclass C {\n  public $cmd;\n  function run() { system($this->cmd); }\n}\n", phpConst},
		{"python_字面量fstring", "a.py", "import os\ndef f():\n    x = f\"{'lit'}\"\n    os.system(x)\n", pyConfig()},
		{"javascript_字面量模板串", "a.js", "function f() {\n  const x = `literal`;\n  child_process.exec(x);\n}\n", jsConfig()},
		{"javascript_安全解构", "a.js", "function f() {\n  const { cmd } = { cmd: 'ls' };\n  child_process.exec(cmd);\n}\n", jsConfig()},
		{"go_安全range", "a.go", "package main\nfunc f() {\n  for _, v := range []string{\"ls\"} {\n    exec.Command(v)\n  }\n}\n",
			Config{Sources: []Source{{Path: "r.URL"}}, Sinks: []Sink{{Path: "exec.Command", ArgIndex: -1, RiskLevel: 4}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{c.path: c.src})
			if fs := Analyze(p, c.cfg); len(fs) > 0 {
				t.Fatalf("安全写法不得命中，实际 %+v", fs)
			}
		})
	}
}

// ── 2026-09-14 第三轮实测修复的回归测试 ─────────────────────────────────────
//
// 探针第三轮又量出 1 类系统性**误报**（Python）与 4 类漏报，本组测试把修复固化。
// 两条固有局限（构造器存形参、Java 无 this 的字段）不在此列 —— 见 CLAUDE.md 已知限制。

// TestPythonSelfIsNotTaint Python 的 self/cls 是显式形参，但**不是用户数据**：
// `sink(self.attr)` 不得因为"self 是第 0 个形参"而被判为污点可达（系统性误报，实测修复）。
func TestPythonSelfIsNotTaint(t *testing.T) {
	cases := []struct{ name, src string }{
		{"字面量字段", "import os\nclass C:\n    def __init__(self):\n        self.cmd = 'ls'\n    def run(self):\n        os.system(self.cmd)\n"},
		{"字面量拼接", "import os\nclass C:\n    def run(self):\n        os.system('echo ' + str(self.n))\n"},
		{"无赋值字段", "import os\nclass C:\n    def run(self):\n        os.system(self.whatever)\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{"a.py": c.src})
			if fs := Analyze(p, pyConfig()); len(fs) > 0 {
				t.Fatalf("self 属性来自字面量/未赋值时不得命中，实际 %+v", fs)
			}
		})
	}
	// 反向保护：self 字段**确实**来自外部输入时仍必须命中
	p := buildProject(t, map[string]string{
		"a.py": "import os\nclass C:\n    def __init__(self):\n        self.cmd = request.args['x']\n    def run(self):\n        os.system(self.cmd)\n",
	})
	if fs := Analyze(p, pyConfig()); !hasFinding(fs, "a.py", "os.system") {
		t.Fatalf("self 字段来自外部输入时应命中（跨方法字段污点），实际 %+v", fs)
	}
}

// TestIterationCallbackTaint 迭代方法（forEach/map…）的回调：集合污染应传到回调形参。
// 修复要点：① 无括号单参箭头函数的形参在 tree-sitter 里叫 `parameter`（单数），此前解析不到 →
// 回调没有形参 → 摘要为空；② `req.body.list.forEach(...)` 整句会被源匹配短路，
// 故迭代形态必须在源匹配**之前**处理。
func TestIterationCallbackTaint(t *testing.T) {
	cases := []struct{ name, src string }{
		{"箭头回调_块体", "function f() {\n  req.body.list.forEach(c => { child_process.exec(c); });\n}\n"},
		{"箭头回调_单表达式", "function f() {\n  req.body.list.map(x => child_process.exec(x));\n}\n"},
		{"箭头回调_带括号", "function f() {\n  req.body.list.forEach((c) => child_process.exec(c));\n}\n"},
		{"回调结果再使用", "function f() {\n  const out = req.body.list.map(x => x);\n  child_process.exec(out[0]);\n}\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := buildProject(t, map[string]string{"a.js": c.src})
			if fs := Analyze(p, jsConfig()); !hasFinding(fs, "a.js", "child_process.exec") {
				t.Fatalf("集合污染应经迭代回调到达危险点，实际 %+v", fs)
			}
		})
	}
	// 反向保护：集合干净时，**迭代回调链路本身**不得产出命中。
	// 注意：引擎对"危险点收到函数形参"是保守命中（形参在摘要遍置污，产出遍的 paramIndex 依赖
	// 同样被判为污染），故 `c => exec(c)` 这类回调无论集合是否污染都会被报告 —— 这是既有设计
	// （跨函数流程靠它兜底），代价是"泛型 helper 形参直传 sink"会被报出，由规则族置信度
	// （direct=40）+ AI 甄别收敛。因此这里只断言迭代链路自己的规则号不出现。
	clean := buildProject(t, map[string]string{
		"a.js": "function f() {\n  const safe = ['ls', '-l'];\n  safe.forEach(c => child_process.exec(c));\n}\n",
	})
	for _, fd := range Analyze(clean, jsConfig()) {
		if fd.RuleIde == "iteration-callback-sink" {
			t.Fatalf("集合干净时迭代回调链路不应命中，实际 %+v", fd)
		}
	}
}

// TestNestedClosureCapture 嵌套函数引用外层局部变量（闭包捕获）应保持污染。
func TestNestedClosureCapture(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.js": "function f() {\n  const cmd = req.body.a;\n  function inner() { child_process.exec(cmd); }\n  inner();\n}\n",
	})
	if fs := Analyze(p, jsConfig()); !hasFinding(fs, "a.js", "child_process.exec") {
		t.Fatalf("闭包捕获的外层变量应保持污染，实际 %+v", fs)
	}
	// 反向保护：外层变量干净 → 闭包内也不应命中（捕获不得凭空造污染）
	clean := buildProject(t, map[string]string{
		"a.js": "function f() {\n  const cmd = 'ls';\n  function inner() { child_process.exec(cmd); }\n  inner();\n}\n",
	})
	if fs := Analyze(clean, jsConfig()); len(fs) > 0 {
		t.Fatalf("外层变量干净时闭包内不应命中，实际 %+v", fs)
	}
}

// TestBuilderChainTaint 构建器/容器链式方法：`sb.append(tainted); exec(sb.toString())`
// （标准库方法解析不到定义，此前在 toString() 处断链）。
func TestBuilderChainTaint(t *testing.T) {
	javaCfg := Config{
		Sources: []Source{{Path: "request.getParameter"}},
		Sinks:   []Sink{{Path: "Runtime.getRuntime.exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}
	p := buildProject(t, map[string]string{
		"A.java": "class A { void f() {\n  StringBuilder sb = new StringBuilder();\n  sb.append(request.getParameter(\"a\"));\n  Runtime.getRuntime().exec(sb.toString());\n} }\n",
	})
	if fs := Analyze(p, javaCfg); !hasFinding(fs, "A.java", "Runtime.getRuntime.exec") {
		t.Fatalf("构建器链应保持污染，实际 %+v", fs)
	}
	// 反向保护：只 append 干净内容不得命中
	clean := buildProject(t, map[string]string{
		"A.java": "class A { void f() {\n  StringBuilder sb = new StringBuilder();\n  sb.append(\"ls\");\n  Runtime.getRuntime().exec(sb.toString());\n} }\n",
	})
	if fs := Analyze(clean, javaCfg); len(fs) > 0 {
		t.Fatalf("构建器内容干净时不应命中，实际 %+v", fs)
	}
}

// TestPhpStaticPropertyCrossMethod PHP 静态属性 `self::$cmd` 跨方法赋值/读取。
// 修复要点：IR 需识别 scoped_property_access_expression（接收者在字段 scope）。
func TestPhpStaticPropertyCrossMethod(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nclass C {\n  static $cmd;\n  static function set() { self::$cmd = $_GET['x']; }\n  static function run() { system(self::$cmd); }\n}\n",
	})
	if fs := Analyze(p, phpConfig()); !hasFinding(fs, "a.php", "system") {
		t.Fatalf("静态属性跨方法应保持污染，实际 %+v", fs)
	}
	// 反向保护：静态属性来自字面量 → 不命中
	clean := buildProject(t, map[string]string{
		"a.php": "<?php\nclass C {\n  static $cmd = 'ls';\n  static function run() { system(self::$cmd); }\n}\n",
	})
	if fs := Analyze(clean, phpConfig()); len(fs) > 0 {
		t.Fatalf("静态属性为字面量时不应命中，实际 %+v", fs)
	}
}

// ── 2026-09-14 形参污染语义修正的回归测试 ───────────────────────────────────
//
// 语义（修正后）：**形参是否污染取决于调用方**，故产出遍默认不把形参当污染；
// 跨函数传播由"摘要遍算 paramSink + 调用点按实参回报（报在被调方 sink 行）"承担。
// 唯一例外：形参声明本身命中已声明的 Source（框架注解入口，如 @RequestParam）。

// TestParamSinkSemantics 形参语义：泛型 helper 不再误报，真污染调用仍必须报
func TestParamSinkSemantics(t *testing.T) {
	php := Config{
		Sources: []Source{{Path: "$_GET"}, {Path: "$_POST"}},
		Sinks:   []Sink{{Path: "system", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}
	js := Config{
		Sources: []Source{{Path: "req.body"}},
		Sinks:   []Sink{{Path: "child_process.exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}
	java := Config{
		Sources: []Source{{Path: "request.getParameter"}, {Path: "@RequestParam"}},
		Sinks:   []Sink{{Path: "Runtime.getRuntime.exec", ArgIndex: -1, RiskLevel: 4, Name: "命令注入"}},
	}

	t.Run("泛型helper只被字面量调用_不报", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"a.php": "<?php\nfunction runCmd($cmd) { system($cmd); }\nrunCmd('ls -l');\n",
		})
		if fs := Analyze(p, php); len(fs) != 0 {
			t.Fatalf("危险点只收到未被污染的形参时不应命中（这是本轮消除的误报类），实际 %+v", fs)
		}
	})

	t.Run("js_helper只被字面量调用_不报", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"u.js": "function sh(cmd) { child_process.exec(cmd); }\nfunction main() { sh('ls'); }\n",
		})
		if fs := Analyze(p, js); len(fs) != 0 {
			t.Fatalf("同上（JS 形态），实际 %+v", fs)
		}
	})

	t.Run("同文件helper_污染调用_报在被调方sink行", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"a.php": "<?php\nfunction run($c) { system($c); }\n$p = $_GET['x'];\nrun($p);\n",
		})
		fs := Analyze(p, php)
		if !hasFinding(fs, "a.php", "system") {
			t.Fatalf("调用方传入污染派生值时必须命中，实际 %+v", fs)
		}
		for _, f := range fs {
			if f.SinkPath == "system" && f.Line != 2 {
				t.Errorf("应报在被调方 sink 行（第 2 行），实际第 %d 行", f.Line)
			}
		}
	})

	t.Run("跨文件helper_污染调用_报在被调方文件sink行", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"lib/run.php": "<?php\nfunction runCmd($cmd) { system($cmd); }\n",
			"web/a.php":   "<?php\n$x = $_GET['x'];\nrunCmd($x);\n",
		})
		if fs := Analyze(p, php); !hasFinding(fs, "lib/run.php", "system") {
			t.Fatalf("跨文件传污染时必须在被调方 sink 行可确认（规则命中就在该行），实际 %+v", fs)
		}
	})

	t.Run("框架注解入口_无调用方也报", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"A.java": "class A {\n  void f(@RequestParam String cmd) {\n    Runtime.getRuntime().exec(cmd);\n  }\n}\n",
		})
		if fs := Analyze(p, java); !hasFinding(fs, "A.java", "Runtime.getRuntime.exec") {
			t.Fatalf("形参声明即输入入口（框架注解）时必须命中，实际 %+v", fs)
		}
	})

	t.Run("形参在函数内被源覆盖_仍报", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"a.php": "<?php\nfunction run($c) { $c = $_GET['x']; system($c); }\n",
		})
		if fs := Analyze(p, php); !hasFinding(fs, "a.php", "system") {
			t.Fatalf("函数内把源赋给该形参时必须命中，实际 %+v", fs)
		}
	})

	t.Run("形参透传返回值_仍报", func(t *testing.T) {
		p := buildProject(t, map[string]string{
			"a.php": "<?php\nfunction pass($p) { return $p; }\n$y = pass($_GET['x']);\nsystem($y);\n",
		})
		if fs := Analyze(p, php); !hasFinding(fs, "a.php", "system") {
			t.Fatalf("实参污染经返回值到达 sink 时必须命中，实际 %+v", fs)
		}
	})
}

// TestPathInTextBoundary 形参声明文本的"入口"判定：词边界匹配，防前缀碰撞
func TestPathInTextBoundary(t *testing.T) {
	cases := []struct {
		text, path string
		want       bool
	}{
		{"@RequestParam String cmd", "@RequestParam", true},
		{"@RequestParamX String cmd", "@RequestParam", false}, // 前缀碰撞不得命中
		{"String cmd", "@RequestParam", false},
		{"[FromQuery] string q", "[FromQuery]", true},
		{"", "@RequestParam", false},
		{"c *gin.Context", "gin.Context", true},
	}
	for _, c := range cases {
		if got := pathInText(c.text, c.path); got != c.want {
			t.Errorf("pathInText(%q, %q)=%v，期望 %v", c.text, c.path, got, c.want)
		}
	}
}
