package engine

// engine_test.go —— 规则库 → AST 声明 → 数据流 的端到端测试（2026-09-14）

import (
	"context"
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/wasmassets"
	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
	conf "github.com/AiAgent/confType"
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

// phpRule 一条 PHP 命令注入规则（沿用规则库的字段语义）
func phpRule() *conf.AiAuditRuleSet {
	return &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "audit-rule-php-taint-system", Name: "PHP 命令执行：system（污点可达）",
		Language: "php", RiskLevel: 4, CweId: "CWE-78", Confidence: 85,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
		TaintSanitizer: `escapeshellarg|intval`,
	}}}
}

func TestEngineRuleToASTTaint(t *testing.T) {
	files := []File{{Path: "web/a.php", Content: []byte("<?php\nfunction f() {\n  $x = $_GET['id'];\n  system($x);\n}\n")}}
	res, err := Analyze(runtime(t), files, phpRule(), Options{UseModels: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) == 0 {
		t.Fatalf("应命中 system，统计=%+v", res.Stats)
	}
	var got *struct {
		RuleIde, File string
		Line          int
	}
	for i := range res.Findings {
		f := &res.Findings[i]
		if f.RuleIde == "audit-rule-php-taint-system" {
			got = &struct {
				RuleIde, File string
				Line          int
			}{f.RuleIde, f.File, f.Line}
		}
	}
	if got == nil {
		t.Fatalf("命中未回填规则号；实际: %+v", res.Findings)
	}
	fd := res.At("web/a.php", got.Line)
	if fd == nil || fd.Graph == nil || len(fd.Graph.Nodes) == 0 {
		t.Fatalf("应产出污点图，实际: %+v", fd)
	}
	var src, sink bool
	for _, n := range fd.Graph.Nodes {
		if n.Kind == "source" {
			src = true
		}
		if n.Kind == "sink" {
			sink = true
		}
	}
	if !src || !sink {
		t.Fatalf("图应含 source 与 sink 节点: %+v", fd.Graph)
	}
}

// TestEngineSanitizerFromRule 规则库的 TaintSanitizer 生效（净化后不报）
func TestEngineSanitizerFromRule(t *testing.T) {
	files := []File{{Path: "web/a.php", Content: []byte("<?php\nfunction f() {\n  $x = $_GET['id'];\n  $y = escapeshellarg($x);\n  system($y);\n}\n")}}
	res, err := Analyze(runtime(t), files, phpRule(), Options{UseModels: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("净化后不应命中，实际: %+v", res.Findings)
	}
}

// TestEngineJsTsLangExpansion 规则语言 js-ts 应同时作用于 .js 与 .ts
func TestEngineJsTsLangExpansion(t *testing.T) {
	rules := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "audit-rule-js-ts-taint-exec", Name: "命令执行", Language: "js-ts",
		RiskLevel: 4, Confidence: 80, Pattern: `\bexec\s*\(`, TaintSource: `req\.query`,
	}}}
	files := []File{
		{Path: "a.js", Content: []byte("function f() { const x = req.query.c; exec(x); }\n")},
		{Path: "b.ts", Content: []byte("function f() { const x: string = req.query.c; exec(x); }\n")},
	}
	res, err := Analyze(runtime(t), files, rules, Options{UseModels: false})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range res.Findings {
		seen[f.File] = true
	}
	if !seen["a.js"] || !seen["b.ts"] {
		t.Fatalf("js-ts 规则应同时命中 .js 与 .ts，实际: %+v", res.Findings)
	}
}

// TestEngineFrameworkModel 框架模型（无规则库）也能识别框架入口
func TestEngineFrameworkModel(t *testing.T) {
	files := []File{{Path: "app/handler.py", Content: []byte("import os\n\ndef run():\n    cmd = request.args.get('cmd')\n    os.system(cmd)\n")}}
	empty := &conf.AiAuditRuleSet{}
	res, err := Analyze(runtime(t), files, empty, Options{UseModels: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) == 0 {
		t.Fatalf("框架模型应识别 request.args → os.system，统计=%+v", res.Stats)
	}
}

// TestEngineUnsupportedSkipped 不支持的语言文件被跳过且不报错
func TestEngineUnsupportedSkipped(t *testing.T) {
	files := []File{
		{Path: "readme.txt", Content: []byte("system($_GET)")},
		{Path: "a.php", Content: []byte("<?php\n$x=$_GET['a'];\nsystem($x);\n")},
	}
	res, err := Analyze(runtime(t), files, phpRule(), Options{UseModels: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.Unsupported != 1 {
		t.Errorf("应有 1 个不支持文件，实际 %d", res.Stats.Unsupported)
	}
	if len(res.Findings) == 0 {
		t.Error("php 文件仍应命中")
	}
}
