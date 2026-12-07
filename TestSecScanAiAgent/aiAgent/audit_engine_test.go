package aiAgent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/wasmassets"
	"github.com/AiAgent/aiAgent/codeaudit/wasmrt"
	conf "github.com/AiAgent/confType"
)

func TestCompileAuditPatternMetavariable(t *testing.T) {
	re, names, err := compileAuditPattern(`db\.query\($SQL\)`, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "SQL" {
		t.Fatalf("metavariable 名解析错误: %v", names)
	}
	m := re.FindStringSubmatch(`db.query("select * from user where id=" + uid)`)
	if m == nil {
		t.Fatalf("未命中: %v", re)
	}
	idx := -1
	for i, n := range re.SubexpNames() {
		if n == "SQL_1" {
			idx = i
		}
	}
	if idx < 0 || m[idx] == "" {
		t.Fatalf("命名组未捕获")
	}
}

func TestCompileAuditPatternEscapedDollar(t *testing.T) {
	_, names, err := compileAuditPattern(`price = \$[0-9]+`, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("转义 $ 误判为 metavariable: %v", names)
	}
}

func TestMetavariableConsistencyRejected(t *testing.T) {
	re, names, _ := compileAuditPattern(`$X = $X`, false)
	if !metavarConsistent(re, names, re.FindStringSubmatch("a = a")) {
		t.Fatal("a = a 应一致")
	}
	if metavarConsistent(re, names, re.FindStringSubmatch("a = b")) {
		t.Fatal("a = b 不应一致")
	}
}

func ruleEngineTestSession(t *testing.T, dir string, ruleSet *conf.AiAuditRuleSet) *Session {
	t.Helper()
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditRuleSet = ruleSet
	s.Task.AuditPackageDirs = []string{dir}
	return s
}

func writeEngineFile(t *testing.T, dir, rel, content string) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunAuditScanHitAndSuppress(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "app/main.py", "import os\nos.system(cmd)\n")
	writeEngineFile(t, dir, "app/main_test.py", "import os\nos.system(cmd)\n") // 内置 test 抑制
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{
			{RuleIde: "cat-cmd", Name: "命令注入", IsCategory: true},
			{RuleIde: "r-cmd-py", ParentIde: "cat-cmd", Name: "Python os.system", Language: "python", RiskLevel: 4, Pattern: `os\.system\($ARG\)`},
		},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	// 内置抑制命中按 plan §3.2 留痕（Status=false_positive），不删除。
	// 期望 2 条：1 条正常命中 + 1 条 test 文件内置抑制（false_positive）。
	if len(findings) != 2 {
		t.Fatalf("期望 2 条（test 文件被内置抑制并留痕），实际 %d: %+v", len(findings), findings)
	}
	var mainHit, testHit *conf.AiAuditFinding
	for i := range findings {
		if findings[i].File == "app/main.py" {
			mainHit = &findings[i]
		}
		if findings[i].File == "app/main_test.py" {
			testHit = &findings[i]
		}
	}
	if mainHit == nil || mainHit.Status != conf.AiAuditFindingPending || mainHit.Line != 2 || mainHit.Language != "python" {
		t.Fatalf("main.py 命中字段错误: %+v", mainHit)
	}
	if testHit == nil || testHit.Status != conf.AiAuditFindingFalsePositive {
		t.Fatalf("test.py 应被内置抑制为 false_positive: %+v", testHit)
	}
	if !strings.Contains(mainHit.Snippet, "os.system") {
		t.Fatalf("snippet 错误: %q", mainHit.Snippet)
	}
}

func TestRunAuditScanPatternNotAndContext(t *testing.T) {
	dir := t.TempDir()
	// Context 满足 + Not 排除注释行
	writeEngineFile(t, dir, "a/db.go", "import database/sql\nq := fmt.Sprintf(\"SELECT * FROM u WHERE id=%s\", id)\n")
	writeEngineFile(t, dir, "a/nogodb.go", "q := fmt.Sprintf(\"SELECT * FROM u WHERE id=%s\", id)\n") // 无 context 不命中
	writeEngineFile(t, dir, "a/ok.go", "import database/sql\n// q := fmt.Sprintf(\"SELECT * FROM u WHERE id=%s\", id)\n")
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{{
			RuleIde:        "r-sqli-go",
			Name:           "Go SQL 拼接",
			Language:       "go",
			RiskLevel:      3,
			Pattern:        `fmt\.Sprintf\("SELECT.*%s`,
			PatternNot:     `^\s*//`,
			PatternContext: `import\s+database/sql`,
		}},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(findings) != 1 || findings[0].File != "a/db.go" {
		t.Fatalf("期望仅 a/db.go 命中，实际 %+v", findings)
	}
}

func TestRunAuditScanUserSuppressRule(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "s/a.py", "os.system(cmd)\n")
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{{RuleIde: "r1", Name: "cmd", Language: "python", RiskLevel: 3, Pattern: `os\.system\(`}},
		Suppress: []conf.AiAuditSuppress{
			{MatchType: "path", Pattern: `^s/`, Reason: "演示目录忽略"},
			{RuleIde: "r1", MatchType: "lineContent", Pattern: `os\.system\("ls"\)`, Reason: "ls 白名单"},
		},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(findings) != 1 || findings[0].Status != conf.AiAuditFindingFalsePositive {
		t.Fatalf("path 抑制应置 false_positive: %+v", findings)
	}
}

func TestRunAuditScanBinaryAndCap(t *testing.T) {
	dir := t.TempDir()
	// 二进制（NUL 字节）跳过
	writeEngineFile(t, dir, "b/bin.py", "os.system(\x00cmd)\n")
	big := strings.Repeat("os.system(x)\n", 3)
	writeEngineFile(t, dir, "b/many.py", big)
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{{RuleIde: "r1", Name: "cmd", Language: "python", RiskLevel: 3, Pattern: `os\.system\(`}},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	total := 0
	for _, f := range findings {
		if f.File == "b/many.py" {
			total++
		}
		if f.File == "b/bin.py" {
			t.Fatalf("二进制文件不应被扫描: %+v", f)
		}
	}
	if total != 3 {
		t.Fatalf("期望 3 条，实际 %d", total)
	}
}

func TestIsAuditPathBuiltinSuppressed(t *testing.T) {
	cases := map[string]bool{
		"app/main_test.go": true,
		"app/main.go":      false,
		"test/x.py":        true,
		"tests/x.py":       true,
		"vendor/x.go":      true,
		"src/app.py":       false,
	}
	for p, want := range cases {
		if got := isAuditPathBuiltinSuppressed(p); got != want {
			t.Fatalf("%s 期望 %v 实际 %v", p, want, got)
		}
	}
}

func TestAuditExtractFunction(t *testing.T) {
	lines := []string{"def do_login(u, p):", "    cmd = u", "    os.system(cmd)"}
	if got := auditExtractFunction(lines, 3); got != "do_login" {
		t.Fatalf("期望 do_login，实际 %q", got)
	}
}

// TestRunAuditScanCombineRule 关联规则：全部子规则同一文件内命中才成立（企业版 2026-08-30）
func TestRunAuditScanCombineRule(t *testing.T) {
	dir := t.TempDir()
	// both.py 两条规则都命中；only-a.py 只有规则 A 命中
	writeEngineFile(t, dir, "src/both.py", "import os\nos.system(cmd)\npassword = \"123456\"\n")
	writeEngineFile(t, dir, "src/only-a.py", "import os\nos.system(cmd)\n")
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{
			{RuleIde: "r-cmd", Name: "命令执行", Language: "python", RiskLevel: 3, Pattern: `os\.system\(`},
			{RuleIde: "r-hard", Name: "硬编码口令", Language: "python", RiskLevel: 2, Pattern: `password\s*=\s*"`},
			{RuleIde: "r-combo", Name: "命令执行+硬编码口令组合", Language: "python", RiskLevel: 4,
				RuleType: "combine", RelatedRules: []string{"r-cmd", "r-hard"}},
		},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	var combo *conf.AiAuditFinding
	countPending := 0
	for i := range findings {
		if findings[i].RuleIde == "r-combo" {
			combo = &findings[i]
		}
		if findings[i].Status == conf.AiAuditFindingPending {
			countPending++
		}
	}
	// 单规则命中：both.py 2 条 + only-a.py 1 条 = 3 条 pending；组合规则只在 both.py 成立 → 第 4 条
	if countPending != 4 {
		t.Fatalf("期望 4 条 pending（含 1 条组合），实际 %d: %+v", countPending, findings)
	}
	if combo == nil || combo.File != "src/both.py" || combo.RiskLevel != 4 {
		t.Fatalf("组合规则应在 both.py 以自身等级成立: %+v", combo)
	}
	if combo.Line != 2 {
		t.Fatalf("组合规则 Position 应取首条关联命中（第 2 行）: %+v", combo)
	}
}

// TestRunAuditScanContentHashSuppress contentHash 误报抑制：换文件名/增删其它代码不影响识别
func TestRunAuditScanContentHashSuppress(t *testing.T) {
	dir := t.TempDir()
	code := "os.system(cmd)\n"
	writeEngineFile(t, dir, "v1/login.py", code)              // 原始文件
	writeEngineFile(t, dir, "v2/auth.py", "import os\n"+code) // 改名 + 其它代码行新增
	// 用户提交的关键字带多余空白 → 规范化后应与命中文本一致
	keyword := "  os.system(cmd)\n" // 关键字带首尾空白，规范化后与命中文本一致
	rs := &conf.AiAuditRuleSet{
		Rules: []conf.AiAuditRule{{RuleIde: "r1", Name: "cmd", Language: "python", RiskLevel: 3, Pattern: `os\.system\(cmd\)`}},
		Suppress: []conf.AiAuditSuppress{
			{RuleIde: "r1", MatchType: "contentHash", Pattern: auditContentHash(keyword), FileName: "login.py", Reason: "运维脚本白名单"},
		},
	}
	findings := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(findings) != 2 {
		t.Fatalf("期望 2 条（两个文件均命中且均被 contentHash 抑制），实际 %d: %+v", len(findings), findings)
	}
	for _, f := range findings {
		if f.Status != conf.AiAuditFindingFalsePositive {
			t.Fatalf("%s 应被 contentHash 抑制（改名/增删代码不影响）: %+v", f.File, f)
		}
	}
}

// TestRunAuditScanKeywordsMode 多关键字模式：file/line 范围 + all/any 逻辑（企业版 2026-08-30）
func TestRunAuditScanKeywordsMode(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "k/both.go", "package main\nimport database/sql\nrows := db.Query(\"select * from user\")\n")
	writeEngineFile(t, dir, "k/one.go", "package main\nrows := db.Query(\"select * from user\")\n")
	mk := func(scope, logic string) *conf.AiAuditRuleSet {
		return &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
			RuleIde: "r-kw", Name: "关键字SQL", Language: "go", RiskLevel: 3,
			MatchMode: "keywords", Keywords: []string{"database/sql", "query("},
			KeywordScope: scope, KeywordLogic: logic,
		}}}
	}
	// file+all：both.go 两个关键字都有 → 命中；one.go 只有 query( → 不命中
	f1 := runAuditScan(ruleEngineTestSession(t, dir, mk("file", "all")))
	if len(f1) != 1 || f1[0].File != "k/both.go" {
		t.Fatalf("file+all 应仅 both.go 命中: %+v", f1)
	}
	// file+any：两个文件都命中
	f2 := runAuditScan(ruleEngineTestSession(t, dir, mk("file", "any")))
	if len(f2) != 2 {
		t.Fatalf("file+any 应两个文件都命中: %+v", f2)
	}
	// line+all：both.go 中两关键字不在同一行 → 不命中
	f3 := runAuditScan(ruleEngineTestSession(t, dir, mk("line", "all")))
	if len(f3) != 0 {
		t.Fatalf("line+all 不应命中（不同行）: %+v", f3)
	}
}

// TestRunAuditScanPathFilter 路径过滤：include 纳入 + exclude 排除
func TestRunAuditScanPathFilter(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "src/a/App.java", "Statement st = conn.createStatement();\n")
	writeEngineFile(t, dir, "lib/b/App.java", "Statement st = conn.createStatement();\n")
	writeEngineFile(t, dir, "src/c/App_test.java", "Statement st = conn.createStatement();\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-java", Name: "Java Statement", Language: "java", RiskLevel: 3,
		Pattern: `Statement\s*\(\)`, PathInclude: "src/**", PathExclude: "*_test.java",
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].File != "src/a/App.java" {
		t.Fatalf("应仅 src/a/App.java 命中（lib 被 include 排除、test 被 exclude 排除）: %+v", f)
	}
}

// TestRunAuditScanMultiLinePatternNot 排除模式多行：任一行命中即排除
func TestRunAuditScanMultiLinePatternNot(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "m/a.php", "mysql_query($q);\n// mysql_query($safe);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-php", Name: "PHP mysql_query", Language: "php", RiskLevel: 4,
		Pattern: `mysql_query\(`,
		PatternNot: `mysql_query\(\($safe
//\s*mysql_query`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].Line != 1 {
		t.Fatalf("应仅第 1 行报（第 2 行被注释类排除规则抑制）: %+v", f)
	}
}

// TestRunAuditScanTaintGate 调用跟踪-污染源门控：无污染源文件跳过（企业版降误报）
func TestRunAuditScanTaintGate(t *testing.T) {
	dir := t.TempDir()
	// system.php 污染源赋值给变量后进入 sink → 变量级污点流命中；helper.php 无污染源 → 门控跳过
	writeEngineFile(t, dir, "web/system.php", "<?php\n$cmd = $_GET['cmd'];\nsystem($cmd);\n")
	writeEngineFile(t, dir, "lib/helper.php", "<?php\nsystem('ls');\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-taint", Name: "命令注入(污染门控)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].File != "web/system.php" {
		t.Fatalf("污染门控应仅报 web/system.php: %+v", f)
	}
	if f[0].Confidence != 85 {
		t.Fatalf("变量级污点流命中应保持置信度 85: %+v", f[0])
	}
}

// TestRunAuditScanTaintPropagation 变量传播：a=污染源 → b=a → sink(b) 仍判定污点命中
func TestRunAuditScanTaintPropagation(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "p/a.php", "<?php\n$a = $_POST['x'];\n$b = $a;\nsystem($b);\n")
	writeEngineFile(t, dir, "p/b.php", "<?php\n$a = $_POST['x'];\n$b = $a;\nsystem('id');\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-prop", Name: "命令注入(传播)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	var pa, pb *conf.AiAuditFinding
	for i := range f {
		if f[i].File == "p/a.php" {
			pa = &f[i]
		} else {
			pb = &f[i]
		}
	}
	if pa == nil || pa.Confidence != 85 {
		t.Fatalf("两跳传播应保持置信度 85: %+v", pa)
	}
	if pb == nil || pb.Confidence != 28 {
		t.Fatalf("参数不含污点应降为低置信 28: %+v", pb)
	}
}

// TestRunAuditScanSanitizer 净化函数命中 → 置信度减半 + AI 注记
func TestRunAuditScanSanitizer(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "s/raw.php", "system($raw);\n")
	writeEngineFile(t, dir, "s/esc.php", "htmlspecialchars($x);\nsystem($esc);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-san", Name: "命令注入", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 80,
		TaintSanitizer: `htmlspecialchars`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 2 {
		t.Fatalf("期望 2 条命中: %+v", f)
	}
	var rawConf, escConf int
	for _, x := range f {
		if x.File == "s/raw.php" {
			rawConf = x.Confidence
		} else {
			escConf = x.Confidence
		}
	}
	if rawConf != 80 || escConf != 40 {
		t.Fatalf("raw 应 80 / 净化后应 40，实际 %d / %d", rawConf, escConf)
	}
}

// TestRunAuditScanInterprocedural 函数间摘要：实参污染 → 形参污染 → 函数体内 sink 命中
func TestRunAuditScanInterprocedural(t *testing.T) {
	dir := t.TempDir()
	// handle($_GET[...]) 实参污染 → 形参 $input 污染 → 体内 system($input) 命中（高置信）
	writeEngineFile(t, dir, "i/a.php", "<?php\nfunction handle($input) {\n  system($input);\n}\nhandle($_GET['x']);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-ipc", Name: "命令注入(函数间)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("期望 1 条命中（函数体内 sink）: %+v", f)
	}
	if f[0].Confidence != 85 {
		t.Fatalf("函数间污点流命中应保持置信度 85: %+v", f[0])
	}
}

// TestRunAuditScanReturnFlow 返回值流：F 返回污染值 → x = F(...) → sink(x) 命中
func TestRunAuditScanReturnFlow(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "r/a.php", "<?php\nfunction getIn() {\n  return $_GET['x'];\n}\n$in = getIn();\nsystem($in);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-ret", Name: "命令注入(返回值流)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].Confidence != 85 {
		t.Fatalf("返回值污点流应保持置信度 85: %+v", f)
	}
}

// TestRunAuditScanStringMasking 词法遮蔽：注释里的 sink 调用不应触发（注释被遮蔽）
func TestRunAuditScanStringMasking(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "m/a.php", "<?php\n// system($x) in comment\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-mask", Name: "命令注入", Language: "php", RiskLevel: 4, Pattern: `system\s*\(`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 0 {
		t.Fatalf("注释内容不应触发命中: %+v", f)
	}
}

// TestRunAuditScanTaintStepLocation 污点步骤位置标注（2026-09-13）：
// 同文件步骤 File=当前文件；跨文件"返回污染函数"步骤 File=函数定义文件 + Func=函数名，
// 供结果面板在代码块内做胶囊标注（跨文件显示 文件名 › 函数名）。
func TestRunAuditScanTaintStepLocation(t *testing.T) {
	dir := t.TempDir()
	// lib/source.php 定义 getInput() 返回污染值；web/use.php 调用它并送 sink
	// （use.php 自身也含一个污染源——污染源门控是"文件级"的，纯调用方文件会被门控跳过）
	writeEngineFile(t, dir, "lib/source.php", "<?php\nfunction getInput() {\n  return $_GET['x'];\n}\n")
	writeEngineFile(t, dir, "web/use.php", "<?php\n$seed = $_GET['seed'];\n$v = getInput();\nsystem($v);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-loc", Name: "命令注入(跨文件位置)", Language: "php", RiskLevel: 4,
		Pattern: `system\s*\(`, Confidence: 85,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 || f[0].File != "web/use.php" {
		t.Fatalf("期望仅 web/use.php 命中: %+v", f)
	}
	steps := f[0].TaintPath
	if len(steps) == 0 {
		t.Fatalf("应产出污点路径步骤: %+v", f[0])
	}
	// sink 步骤：File 为当前文件，Func 为空（顶层非函数）
	sink := steps[len(steps)-1]
	if sink.Kind != "sink" || sink.File != "web/use.php" {
		t.Fatalf("sink 步骤应标注当前文件: %+v", sink)
	}
	// 跨文件传播步骤：File 指向定义文件、Func 为被调函数名
	var cross *conf.TaintStep
	for i := range steps {
		if steps[i].Kind == "propagate" && steps[i].Func == "getInput" {
			cross = &steps[i]
		}
	}
	if cross == nil {
		t.Fatalf("应存在标注 getInput 的传播步骤: %+v", steps)
	}
	if cross.File != "lib/source.php" {
		t.Fatalf("跨文件步骤应标注定义文件 lib/source.php，实际 %q: %+v", cross.File, cross)
	}
	if !strings.Contains(cross.Desc, "跨文件") {
		t.Fatalf("跨文件步骤描述应含「跨文件」: %+v", cross)
	}
}

// ============================================================================
// AST 引擎接入测试（2026-09-14）
// ============================================================================

// withASTRuntime 在测试内构造 AST 运行时（用临时目录释放资源，避免污染仓库）
func withASTRuntime(t *testing.T) bool {
	t.Helper()
	base := t.TempDir()
	if _, err := wasmassets.EnsureExtracted(base); err != nil {
		t.Logf("释放 wasm 资源失败: %v", err)
		return false
	}
	wasm, _, err := wasmassets.LoadWasm(base)
	if err != nil || len(wasm) == 0 {
		t.Logf("加载 wasm 失败: %v", err)
		return false
	}
	rt, err := wasmrt.New(context.Background(), wasm, 2)
	if err != nil {
		t.Logf("创建 AST 运行时失败: %v", err)
		return false
	}
	auditRTMu.Lock()
	old := auditRT
	auditRT = rt
	auditRTMu.Unlock()
	t.Cleanup(func() {
		auditRTMu.Lock()
		auditRT = old
		auditRTMu.Unlock()
		_ = rt.Close()
	})
	return true
}

// TestRunAuditScanUsesASTEngine AST 引擎接入后：命中带出真实污点图与线性链
func TestRunAuditScanUsesASTEngine(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	writeEngineFile(t, dir, "web/a.php",
		"<?php\n$a = $_GET['x'];\n$sql = \"select \" . $a;\nmysqli_query($conn, $sql);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-ast", Name: "SQL注入(AST)", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `mysqli_query\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("期望 1 条命中: %+v", f)
	}
	if f[0].Confidence != 85 {
		t.Errorf("AST 确认污点可达应保持规则置信度 85，实际 %d", f[0].Confidence)
	}
	if f[0].TaintGraph == nil || len(f[0].TaintGraph.Nodes) == 0 {
		t.Fatalf("应带出 AST 污点图: %+v", f[0].TaintGraph)
	}
	var src, sink bool
	for _, n := range f[0].TaintGraph.Nodes {
		if n.Kind == "source" {
			src = true
		}
		if n.Kind == "sink" {
			sink = true
		}
	}
	if !src || !sink {
		t.Errorf("污点图应含 source 与 sink: %+v", f[0].TaintGraph.Nodes)
	}
	if len(f[0].TaintPath) == 0 {
		t.Errorf("应带出线性污点链（代码块胶囊用）")
	}
	if !strings.Contains(f[0].AiNote, "AST") {
		t.Errorf("注记应说明来自 AST 引擎: %q", f[0].AiNote)
	}
}

// TestRunAuditScanASTConfirmsSanitized AST 引擎下净化后应降为低置信（不确认污点可达）
func TestRunAuditScanASTSanitizedLowConf(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	writeEngineFile(t, dir, "s/esc.php",
		"<?php\n$x = $_GET['x'];\n$y = escapeshellarg($x);\nsystem($y);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-san", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 90,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
		TaintSanitizer: `escapeshellarg`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("规则仍应命中（由 AI 甄别），实际: %+v", f)
	}
	if f[0].Confidence >= 90 {
		t.Errorf("净化后 AST 未确认污点可达，应降置信度，实际 %d", f[0].Confidence)
	}
}

// TestRunAuditScanRegexFallbackSwitch 显式回退旧引擎时仍可命中（无 AST 注记）
func TestRunAuditScanRegexFallbackSwitch(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	// 强制回退：构造带 AuditRegexFallback 的会话配置
	dir := t.TempDir()
	writeEngineFile(t, dir, "web/b.php", "<?php\n$a = $_GET['x'];\nsystem($a);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-fb", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	s := ruleEngineTestSession(t, dir, rs)
	// 会话级配置（runAuditScan 读 s.currentConfig()）：显式回退旧引擎
	s.Config.Agent.AuditRegexFallback = true

	f := runAuditScan(s)
	if len(f) != 1 {
		t.Fatalf("回退引擎仍应命中: %+v", f)
	}
	if strings.Contains(f[0].AiNote, "AST 污点流命中") {
		t.Errorf("回退模式下不应有 AST 命中注记: %q", f[0].AiNote)
	}
}

// TestRunAuditScanASTNonTaintKeepsConfidence AST 模式下「未声明 TaintSource」的规则不得被污点降置信
//
// 回归背景（2026-09-14）：resolveConfidenceAST 曾对所有候选命中套用 base/3，
// 导致硬编码凭据（95→31）、组件指纹、配置缺陷等**语义不含数据流**的规则被压制，
// 并附上与规则语义无关的"污点不可达"注记；旧引擎 resolveConfidenceFor 仅在
// 规则声明了 TaintSource 时才降置信，此处对齐。
func TestRunAuditScanASTNonTaintKeepsConfidence(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	// 硬编码凭据：源码文件（AST 会解析该文件，但该行无任何源→汇数据流）
	writeEngineFile(t, dir, "conf/app.php",
		"<?php\n$cfg = [\n  'key' => \"AKIAIOSFODNN7EXAMPLE\",\n];\n")
	// 配置缺陷：*.yml 不被 AST 解析（engine.Analyze 记为 Unsupported）
	writeEngineFile(t, dir, "conf/docker-compose.yml",
		"services:\n  app:\n    privileged: true\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{
		{RuleIde: "r-secret", Name: "AWS AccessKey 硬编码", Language: "", RiskLevel: 4, Confidence: 95,
			Pattern: `AKIA[0-9A-Z]{16}`},
		{RuleIde: "r-cfg", Name: "容器 privileged 特权模式", Language: "other", RiskLevel: 3, Confidence: 80,
			Pattern: `privileged\s*:\s*true`, PathInclude: "**/docker-compose*.yml"},
		{RuleIde: "r-taint", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 90,
			Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`},
	}}
	writeEngineFile(t, dir, "conf/cmd.php", "<?php\n$x = $_GET['a'];\nsystem($x);\n")

	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	got := map[string]conf.AiAuditFinding{}
	for i := range f {
		got[f[i].RuleIde] = f[i]
	}
	if len(got) != 3 {
		t.Fatalf("期望 3 条命中（secret/cfg/taint），实际 %d: %+v", len(got), f)
	}
	// ① 硬编码凭据：保持规则置信度，且不得出现污点注记
	if s := got["r-secret"]; s.Confidence != 95 {
		t.Errorf("硬编码凭据应保持置信度 95（非污点规则不降置信），实际 %d（注记 %q）", s.Confidence, s.AiNote)
	} else if strings.Contains(s.AiNote, "污点") {
		t.Errorf("硬编码凭据不应带污点语义注记: %q", s.AiNote)
	}
	// ② 配置缺陷（*.yml 不被 AST 解析）：同样保持置信度
	if c := got["r-cfg"]; c.Confidence != 80 {
		t.Errorf("配置缺陷应保持置信度 80，实际 %d（注记 %q）", c.Confidence, c.AiNote)
	} else if strings.Contains(c.AiNote, "污点") {
		t.Errorf("配置缺陷不应带污点语义注记: %q", c.AiNote)
	}
	// ③ 真污点规则：仍应被 AST 确认并保持置信度（回归保护）
	if tt := got["r-taint"]; tt.Confidence != 90 || !strings.Contains(tt.AiNote, "AST 污点流命中") {
		t.Errorf("污点规则应被 AST 确认且保持 90，实际 conf=%d note=%q", tt.Confidence, tt.AiNote)
	}
}

// TestRunAuditScanASTTaintUnconfirmedStillDowngrades 声明了 TaintSource、文件内也有污染源
// （可过候选门控），但污点未到达该 sink 时仍应降为 1/3 并提示交 AI 甄别
// （本修复不得改变污点规则的既有语义）
func TestRunAuditScanASTTaintUnconfirmedStillDowngrades(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	// 有污染源（通过候选门控），但 sink 实参是常量 → 污点不可达
	writeEngineFile(t, dir, "s/unreachable.php",
		"<?php\n$a = $_GET['x'];\n$y = \"fixed value\";\nsystem($y);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-unconf", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 90,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	if len(f) != 1 {
		t.Fatalf("规则仍应命中: %+v", f)
	}
	if f[0].Confidence != 30 {
		t.Errorf("未确认污点可达应降为 90/3=30，实际 %d", f[0].Confidence)
	}
	if !strings.Contains(f[0].AiNote, "低置信") {
		t.Errorf("应带低置信注记: %q", f[0].AiNote)
	}
}

// TestRunAuditScanASTLoopAndGlobalScope 循环变量与顶层代码的污点应被 AST 确认（2026-09-14 修复）。
//
// 回归背景（两个真实漏报）：
//  1. 遍历循环变量从未绑定迭代表达式 → `foreach ($_GET as $v) { $cmd = $v; }` 追不到污点；
//  2. 文件内只要有函数定义，顶层代码就整体不被收集 → 顶层污点链分析不到。
//
// 两者都会让**真实漏洞**被降为低置信"交 AI 甄别"，是确认环节的漏报。
func TestRunAuditScanASTLoopAndGlobalScope(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	cases := []struct{ name, rel, src string }{
		{"循环变量", "s/loop.php", "<?php\nforeach ($_GET as $k => $v) { $cmd = $v; }\nsystem($cmd);\n"},
		{"顶层加函数", "s/mixed.php", "<?php\nfunction helper($p) { return $p; }\n$cmd = helper($_GET['x']);\nsystem($cmd);\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeEngineFile(t, dir, c.rel, c.src)
			rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
				RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
				Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
			}}}
			f := runAuditScan(ruleEngineTestSession(t, dir, rs))
			if len(f) != 1 {
				t.Fatalf("应命中 1 条，实际 %d: %+v", len(f), f)
			}
			if f[0].Confidence != 85 {
				t.Errorf("污点可达应保持规则置信度 85，实际 %d（注记 %q）", f[0].Confidence, f[0].AiNote)
			}
			if f[0].TaintGraph == nil || len(f[0].TaintGraph.Nodes) == 0 {
				t.Errorf("应带出 AST 污点图，实际 %+v", f[0].TaintGraph)
			}
		})
	}
}

// TestRunAuditScanASTRealWorldPatterns 真实代码常见写法应被 AST 确认为污点可达（2026-09-14 第二轮）。
//
// 覆盖本轮实测找出的漏报形态：字符串插值、解构、链式赋值、三元、循环变量、跨方法字段。
// 这些写法此前会让**真实漏洞**被降为低置信"交 AI 甄别"（确认环节漏报）。
func TestRunAuditScanASTRealWorldPatterns(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	cases := []struct{ name, rel, src string }{
		{"字符串插值", "s/interp.php",
			"<?php\n$sql = \"select * from t where id=$_GET[x]\";\nmysqli_query($conn, $sql);\n"},
		{"链式赋值", "s/chain.php",
			"<?php\n$a = $b = $_GET['x'];\nsystem($a);\n"},
		{"三元", "s/ternary.php",
			"<?php\n$x = isset($_GET['a']) ? $_GET['a'] : 'd';\nsystem($x);\n"},
		{"跨方法字段", "s/cls.php",
			"<?php\nclass C {\n  public $cmd;\n  function __construct() { $this->cmd = $_GET['x']; }\n  function run() { system($this->cmd); }\n}\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeEngineFile(t, dir, c.rel, c.src)
			rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
				RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
				Pattern: `\bsystem\s*\(|\bmysqli_query\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
			}}}
			f := runAuditScan(ruleEngineTestSession(t, dir, rs))
			if len(f) != 1 {
				t.Fatalf("应命中 1 条，实际 %d: %+v", len(f), f)
			}
			if f[0].Confidence != 85 {
				t.Errorf("污点可达应保持置信度 85，实际 %d（注记 %q）", f[0].Confidence, f[0].AiNote)
			}
			if f[0].TaintGraph == nil || len(f[0].TaintGraph.Nodes) == 0 {
				t.Errorf("应带出 AST 污点图")
			}
		})
	}
}

// TestRunAuditScanASTParamSinkSemantics 形参污染语义（2026-09-14 修正）在**完整流程**下的表现：
//   - 泛型 helper（只被字面量调用）→ 不得被 AST 确认（此前会被无条件确认，是一类系统性误报）；
//   - helper 被外部输入派生值调用 → 必须被 AST 确认（报在被调方 sink 行，与规则命中行对齐）；
//   - 跨文件同构场景同样成立。
func TestRunAuditScanASTParamSinkSemantics(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	rule := conf.AiAuditRule{
		RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}
	cases := []struct {
		name     string
		files    map[string]string
		wantConf int // 期望置信度（85=AST 确认；<85=未确认降置信）
		wantFile string
		wantNone bool // true=期望当前完全没有命中（用于固定已知限制）
	}{
		{
			// 文件内放一处无关的 $_GET，使"文件级污染源门控"放行 → 候选命中该 sink；
			// 此时正是修复点的关键场景：形参未获污染 → 不得被 AST 确认（此前会被无条件确认）。
			name: "泛型helper_字面量调用_不确认",
			files: map[string]string{
				"s/util.php": "<?php\n$unrelated = $_GET['noop'];\nfunction runCmd($cmd) { system($cmd); }\nrunCmd('ls -l');\n",
			},
			wantConf: 0, wantFile: "s/util.php", // 期望未确认（<85）
		},
		{
			name: "helper_外部输入调用_应确认",
			files: map[string]string{
				"s/a.php": "<?php\nfunction run($c) { system($c); }\n$p = $_GET['x'];\nrun($p);\n",
			},
			wantConf: 85, wantFile: "s/a.php",
		},
		{
			// 跨文件 wrapper（源只在调用方文件）：规则匹配的**文件级污染源门控**不会为该文件产出候选，
			// 但 AST 引擎能判定"实参污染经形参到达被调方 sink"，并在被调方 sink 行给出带真实规则号的命中
			// → 由 appendMissingASTCandidates 补成候选（2026-09-14 修复该召回缺口）。
			name: "跨文件helper_源仅在调用方_应确认",
			files: map[string]string{
				"s/lib/run.php": "<?php\nfunction runCmd($cmd) { system($cmd); }\n",
				"s/web/a.php":   "<?php\n$x = $_GET['x'];\nrunCmd($x);\n",
			},
			wantConf: 85, wantFile: "s/lib/run.php",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, src := range c.files {
				writeEngineFile(t, dir, rel, src)
			}
			rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{rule}}
			f := runAuditScan(ruleEngineTestSession(t, dir, rs))
			if c.wantNone {
				if len(f) != 0 {
					t.Fatalf("该场景当前预期漏报（见用例注释），实际命中 %+v", f)
				}
				return
			}
			if len(f) == 0 {
				t.Fatalf("应至少命中 1 条（规则命中不变），实际 0 条")
			}
			// 取被调方 sink 行那条（File 匹配）
			var got *conf.AiAuditFinding
			for i := range f {
				if f[i].File == c.wantFile {
					got = &f[i]
					break
				}
			}
			if got == nil {
				t.Fatalf("应命中 %s 中的 sink 行，实际: %+v", c.wantFile, f)
			}
			if c.wantConf == 0 {
				if got.Confidence >= 85 {
					t.Errorf("泛型 helper 只被字面量调用，不应被 AST 确认，实际置信度 %d（注记 %q）", got.Confidence, got.AiNote)
				}
				return
			}
			if got.Confidence != c.wantConf {
				t.Errorf("应被 AST 确认（置信度 %d），实际 %d（注记 %q）", c.wantConf, got.Confidence, got.AiNote)
			}
		})
	}
}

// TestASTCandidateSynthesisNoDuplicate AST 补报不得与规则匹配重复计数：
// 同文件 helper 场景规则匹配已产出该行候选，补报必须跳过（同一 (文件,行,规则) 只应有一条）。
func TestASTCandidateSynthesisNoDuplicate(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	writeEngineFile(t, dir, "s/a.php",
		"<?php\nfunction run($c) { system($c); }\n$p = $_GET['x'];\nrun($p);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	// 该文件只有一个 sink 行（第 2 行）→ 期望恰好 1 条（规则匹配产出，补报跳过）
	n := 0
	for i := range f {
		if f[i].File == "s/a.php" && f[i].Line == 2 {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("同一 (文件,行,规则) 应恰好 1 条，实际 %d 条: %+v", n, f)
	}
}

// TestASTCandidateSynthesisRespectsSuppress 补报同样受抑制规则约束（路径类抑制必须生效）
func TestASTCandidateSynthesisRespectsSuppress(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	// 被调方文件位于 tests/ 目录 → 内置默认抑制（测试目录）应拦住补报
	writeEngineFile(t, dir, "tests/helper.php", "<?php\nfunction runCmd($cmd) { system($cmd); }\n")
	writeEngineFile(t, dir, "web/a.php", "<?php\n$x = $_GET['x'];\nrunCmd($x);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `\bsystem\s*\(`, TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	for i := range f {
		if f[i].File == "tests/helper.php" {
			t.Fatalf("测试目录内的补报应被内置抑制拦住，实际 %+v", f[i])
		}
	}
}

// TestASTCandidateSynthesisRespectsPatternNot 补报必须与正则路径同口径地遵守规则自身的
// PatternNot 排除（否则会把规则**刻意排除**的用法通过补报重新加回来）。
func TestASTCandidateSynthesisRespectsPatternNot(t *testing.T) {
	if !withASTRuntime(t) {
		t.Skip("AST 运行时不可用")
	}
	dir := t.TempDir()
	// 被调方 sink 行带 `// ignored` 标记；规则用 PatternNot 明确排除这类行
	writeEngineFile(t, dir, "lib/run.php",
		"<?php\nfunction runCmd($cmd) { system($cmd); // ignored\n}\n")
	writeEngineFile(t, dir, "web/a.php", "<?php\n$x = $_GET['x'];\nrunCmd($x);\n")
	rs := &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{{
		RuleIde: "r-cmd", Name: "命令注入", Language: "php", RiskLevel: 4, Confidence: 85,
		Pattern: `\bsystem\s*\(`, PatternNot: `//\s*ignored`,
		TaintSource: `\$_(GET|POST|REQUEST)`,
	}}}
	f := runAuditScan(ruleEngineTestSession(t, dir, rs))
	for i := range f {
		if f[i].File == "lib/run.php" {
			t.Fatalf("被 PatternNot 排除的行不得经补报重新出现，实际 %+v", f[i])
		}
	}
}
