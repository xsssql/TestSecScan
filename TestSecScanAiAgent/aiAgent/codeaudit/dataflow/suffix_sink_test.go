package dataflow

// suffix_sink_test.go —— 路径后缀形态 Sink 的匹配测试（2026-09-14）
//
// 背景：规则库 AST 声明用 `.name` 表示"任意接收者的实例方法"（实例方法接收者是变量名，
// 写不出完整路径）。PHP 的 `$db->query(`、Java 的 `stmt.executeQuery(` 都依赖这条通道，
// 故必须实测"IR 的 CalleePath 确实以 `.` 连接接收者与成员"以及后缀匹配真的生效。

import (
	"strings"
	"testing"
)

// cfgWithSuffix 后缀形态 sink `.query`（对应规则库声明 ".query"）
func cfgWithSuffix() Config {
	return Config{
		Sources: []Source{{Path: "$_GET"}},
		Sinks:   []Sink{{Path: "query", Suffix: true, ArgIndex: -1, RiskLevel: 4, Name: "SQL注入"}},
	}
}

// hitBySuffix 命中判定：发现存在且其 SinkPath 以 `.query` 结尾
// （发现带的是**实际被调路径**如 `$db.query`，不是声明本身——这也是后缀声明比正则更好排障的原因）
func hitBySuffix(fs []Finding) bool {
	for _, f := range fs {
		if p := normPath(f.SinkPath); p == "query" || strings.HasSuffix(p, ".query") {
			return true
		}
	}
	return false
}

// TestSuffixSinkMatchesPHPMemberCall PHP `$db->query($x)`：IR 路径为 `$db.query`，后缀 `query` 应命中
func TestSuffixSinkMatchesPHPMemberCall(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $x = $_GET['x'];\n  $db->query($x);\n}\n",
	})
	if fs := Analyze(p, cfgWithSuffix()); !hitBySuffix(fs) {
		t.Fatalf("PHP 成员调用应被后缀声明命中，实际: %+v", fs)
	}
}

// TestSuffixSinkMatchesAnyReceiver 任意接收者都命中（等价于正则 `\\.query\\s*\\(` 的口径）
func TestSuffixSinkMatchesAnyReceiver(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $x = $_GET['x'];\n  app()->db()->query($x);\n}\n",
	})
	if fs := Analyze(p, cfgWithSuffix()); !hitBySuffix(fs) {
		t.Fatalf("链式接收者也应命中，实际: %+v", fs)
	}
}

// TestSuffixSinkDoesNotMatchOtherNames 后缀不得误伤同前缀/同后缀无关方法
func TestSuffixSinkDoesNotMatchOtherNames(t *testing.T) {
	p := buildProject(t, map[string]string{
		"a.php": "<?php\nfunction f() {\n  $x = $_GET['x'];\n  $db->queryBuilder($x);\n  $db->myquery($x);\n}\n",
	})
	if fs := Analyze(p, cfgWithSuffix()); len(fs) != 0 {
		t.Fatalf("`queryBuilder` / `myquery` 不应被后缀 `query` 命中，实际: %+v", fs)
	}
}

// TestExactSinkNotMatchDeeperPath 精确声明不得前缀匹配更深路径（防 `os.system` 命中 `os.systemX.foo`）
func TestExactSinkNotMatchDeeperPath(t *testing.T) {
	cfg := Config{
		Sources: []Source{{Path: "$_GET"}},
		Sinks:   []Sink{{Path: "os.system", Exact: true, ArgIndex: -1, RiskLevel: 4}},
	}
	p := buildProject(t, map[string]string{
		"a.py": "import os\n\ndef f():\n    x = os.environ\n    os.systemX.foo(x)\n",
	})
	if fs := Analyze(p, cfg); len(fs) != 0 {
		t.Fatalf("精确声明不应命中 os.systemX.foo，实际: %+v", fs)
	}
}
