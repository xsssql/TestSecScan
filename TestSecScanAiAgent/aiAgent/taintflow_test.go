package aiAgent

// ============================================================================
// taintflow_test —— 多路径污点图 / 各语言独立词法 / 框架污染源签名 单测（2026-09-14）
// ============================================================================

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// countSourceSinkPaths 统计图中 source → sink 的路径条数（DAG，带深度保护防异常环）
func countSourceSinkPaths(g *conf.TaintGraph) int {
	if g == nil {
		return 0
	}
	adj := map[int][]int{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
	}
	count := 0
	var dfs func(id, depth int)
	dfs = func(id, depth int) {
		if depth > 50 || id < 0 || id >= len(g.Nodes) {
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
		if g.Nodes[i].Kind == "source" {
			dfs(i, 0)
		}
	}
	return count
}

func graphHasFile(g *conf.TaintGraph, file string) bool {
	if g == nil {
		return false
	}
	for _, n := range g.Nodes {
		if strings.EqualFold(strings.ReplaceAll(n.File, "\\", "/"), file) {
			return true
		}
	}
	return false
}

// TestTaintGraphMultiPath 同一变量两次赋值、两个污染源 → 图应含多条 source→sink 路径
func TestTaintGraphMultiPath(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "p/multi.php",
		"<?php\n$sql = $_GET['a'];\n$sql = $_POST['b'];\nmysqli_query($conn, $sql);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-multi", Name: "SQL注入(多路径)", Language: "php", RiskLevel: 4,
		Pattern: `mysqli_query\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("期望 1 条命中: %+v", f)
	}
	g := f[0].TaintGraph
	if g == nil || len(g.Nodes) == 0 {
		t.Fatalf("应产出污点路径图: %+v", f[0])
	}
	srcCnt := 0
	for _, n := range g.Nodes {
		if n.Kind == "source" {
			srcCnt++
		}
	}
	if srcCnt < 2 {
		t.Fatalf("两次赋值/两个源应至少有 2 个 source 节点，实际 %d: %+v", srcCnt, g.Nodes)
	}
	if paths := countSourceSinkPaths(g); paths < 2 {
		t.Fatalf("多路径可达应至少 2 条 source→sink 路径，实际 %d: %+v", paths, g)
	}
	// 旧字段 TaintPath（最长链）仍应存在，且以 sink 结尾
	if len(f[0].TaintPath) == 0 || f[0].TaintPath[len(f[0].TaintPath)-1].Kind != "sink" {
		t.Fatalf("TaintPath 应以 sink 步骤结尾: %+v", f[0].TaintPath)
	}
}

// TestTaintGraphSharedPrefixMerge 两条路径共享前缀时，共享节点只出现一次（图而非路径列表）
func TestTaintGraphSharedPrefixMerge(t *testing.T) {
	dir := t.TempDir()
	// $a 污染 → $b=$a → $c1=$b / $c2=$b → sink($c1,$c2)：$b 之前为共享前缀
	writeEngineFile(t, dir, "p/share.php",
		"<?php\n$a = $_GET['x'];\n$b = $a;\n$c1 = $b;\n$c2 = $b;\nsystem($c1 . $c2);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-share", Name: "命令注入(共享前缀)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].TaintGraph == nil {
		t.Fatalf("期望 1 条带图的命中: %+v", f)
	}
	g := f[0].TaintGraph
	// 去重键 = kind|file|line|func|label：同一行同一标签不应重复出现
	seen := map[string]int{}
	for _, n := range g.Nodes {
		k := n.Kind + "|" + n.File + "|" + n.Label
		seen[k]++
		if seen[k] > 1 {
			t.Fatalf("图节点未去重（共享前缀应合并）: %s 出现 %d 次", k, seen[k])
		}
	}
	if paths := countSourceSinkPaths(g); paths < 2 {
		t.Fatalf("共享前缀应展开为 >=2 条路径，实际 %d: %+v", paths, g)
	}
}

// TestTaintGraphCrossFileNode 跨文件调用返回污染函数 → 图应含定义文件节点
func TestTaintGraphCrossFileNode(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "lib/source.php", "<?php\nfunction getInput() {\n  return $_GET['x'];\n}\n")
	writeEngineFile(t, dir, "web/use.php", "<?php\n$seed = $_GET['seed'];\n$v = getInput();\nsystem($v);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-cross", Name: "命令注入(跨文件图)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].File != "web/use.php" {
		t.Fatalf("期望仅 web/use.php 命中: %+v", f)
	}
	if !graphHasFile(f[0].TaintGraph, "lib/source.php") {
		t.Fatalf("跨文件调用应产生定义文件节点 lib/source.php: %+v", f[0].TaintGraph)
	}
}

// TestFrameworkSourcesGatedByMarker 框架签名仅在标记命中时启用
func TestFrameworkSourcesGatedByMarker(t *testing.T) {
	flask := []string{"from flask import Flask, request", "cmd = request.args.get('c')"}
	if got := frameworkSourcesFor("python", flask); len(got) == 0 {
		t.Fatalf("含 from flask 标记应启用 flask 污染源签名")
	}
	plain := []string{"print('hello')", "cmd = request.args.get('c')"}
	if got := frameworkSourcesFor("python", plain); len(got) != 0 {
		t.Fatalf("无框架标记不应启用签名，实际 %d 条", len(got))
	}
	// 语言不匹配也不应启用
	if got := frameworkSourcesFor("php", flask); len(got) != 0 {
		t.Fatalf("php 语言不应命中 python 的 flask 签名，实际 %d 条", len(got))
	}
}

// TestFrameworkSourceEndToEndFrameworkOnly 仅靠框架签名建立污点链（规则 TaintSource 无关）
func TestFrameworkSourceEndToEndFrameworkOnly(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "app/handler.py",
		"from flask import Flask, request\nimport os\n\napp = Flask(__name__)\n\n@app.route('/run')\ndef run():\n    cmd = request.args.get('cmd')\n    os.system(cmd)\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-fw", Name: "命令注入(框架入口)", Language: "python", RiskLevel: 4,
		Pattern: `os\.system\s*\(`, Confidence: 85,
		// 故意配置一个与本文件无关的源：只有框架签名补上 request.args 才能命中
		TaintSource: `sys\.argv`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].Confidence != 85 {
		t.Fatalf("框架污染源应建立 request.args → os.system 的污点链: %+v", f)
	}
	if f[0].TaintGraph == nil || !graphHasFile(f[0].TaintGraph, "app/handler.py") {
		t.Fatalf("应产出本文件污点图: %+v", f[0].TaintGraph)
	}
}

// TestTaintLangCfgIndependent 各语言使用独立词法（不再复用 java/go 近似）
func TestTaintLangCfgIndependent(t *testing.T) {
	java := taintCfgFor("java")
	for _, lang := range []string{"csharp", "c", "cpp", "ruby"} {
		if taintCfgFor(lang) == java {
			t.Fatalf("%s 不应复用 java 词法", lang)
		}
	}
	goCfg := taintCfgFor("go")
	for _, lang := range []string{"csharp", "c", "cpp", "ruby", "java", "php", "python", "js-ts"} {
		if taintCfgFor(lang) == goCfg {
			t.Fatalf("%s 不应复用 go 通用词法", lang)
		}
	}
	if taintCfgFor("unknown-lang") != goCfg {
		t.Fatalf("未知语言应回退 go 通用词法")
	}
}

// TestTaintGraphCSharpEndToEnd 新增 C# 独立词法端到端
func TestTaintGraphCSharpEndToEnd(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "web/Handler.cs",
		"public class Handler {\n  public void Run() {\n    var q = Request.QueryString[\"id\"];\n    var cmd = \"ping \" + q;\n    System.Diagnostics.Process.Start(cmd);\n  }\n}\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-cs", Name: "命令注入(C#)", Language: "csharp", RiskLevel: 4,
		Pattern: `Process\.Start\s*\(`, Confidence: 85,
		TaintSource: `Request\.QueryString`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("C# 文件应命中 1 条: %+v", f)
	}
	if f[0].Confidence != 85 || f[0].TaintGraph == nil {
		t.Fatalf("C# 污点链应命中并产出图: %+v", f[0])
	}
}
