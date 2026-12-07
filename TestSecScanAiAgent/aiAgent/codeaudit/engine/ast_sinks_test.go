package engine

// ast_sinks_test.go —— 规则库「AST 原生声明」接入测试（2026-09-14）
//
// 覆盖三件事：
//  1) AstSinks 与正则**并集**：正则写错/写窄时，原生声明仍能命中（这是"策展零漏报风险"的前提）；
//  2) 后缀形态（`.name`）：实例方法型危险点接收者是变量名，只有后缀匹配能覆盖；
//  3) 未声明规则的既有正则行为不变（防接入回归）。

import (
	"testing"

	"github.com/AiAgent/aiAgent/codeaudit/dataflow"
	conf "github.com/AiAgent/confType"
)

// buildRuleSet 单条规则的最小规则集
func buildRuleSet(r conf.AiAuditRule) *conf.AiAuditRuleSet {
	return &conf.AiAuditRuleSet{Rules: []conf.AiAuditRule{r}}
}

// TestAstSinksUnionWithRegex 正则匹配不到、但 AST 原生声明能命中的形态必须命中。
// 场景取自真实语料：Java 显示名是 `Runtime.exec`，实际被调路径为 `Runtime.getRuntime().exec`；
// 若正则写成 `Runtime\.exec` 就永远匹配不上（漏报），而声明 `Runtime.getRuntime.exec` 可以。
func TestAstSinksUnionWithRegex(t *testing.T) {
	rule := conf.AiAuditRule{
		RuleIde: "audit-rule-java-direct-runtime-exec", Language: "java",
		Pattern:   `Runtime\.exec`,           // 故意写窄（匹配不到真实调用文本）
		AstSinks:  "Runtime.getRuntime.exec", // 原生声明补上
		RiskLevel: 4, Confidence: 90,
	}
	cfg := BuildConfig(buildRuleSet(rule), Options{UseModels: false})
	if len(cfg.Sinks) != 2 {
		t.Fatalf("并集应同时产出正则 Sink 与路径 Sink，实际 %d 个", len(cfg.Sinks))
	}
	var pathSink *dataflow.Sink
	for i := range cfg.Sinks {
		if cfg.Sinks[i].Re == nil {
			pathSink = &cfg.Sinks[i]
		}
	}
	if pathSink == nil {
		t.Fatal("未产出路径形态 Sink")
	}
	if pathSink.Path != "Runtime.getRuntime.exec" || !pathSink.Exact {
		t.Errorf("路径声明应为精确匹配 Runtime.getRuntime.exec，实际 path=%q exact=%v", pathSink.Path, pathSink.Exact)
	}
	if pathSink.RuleIde != rule.RuleIde || pathSink.RiskLevel != 4 || pathSink.Confidence != 90 {
		t.Errorf("规则号/等级/置信度应随声明带出，实际 %+v", pathSink)
	}
}

// TestAstSinksSuffixForm 以 `.` 开头 = 路径后缀匹配（实例方法型）
func TestAstSinksSuffixForm(t *testing.T) {
	rule := conf.AiAuditRule{
		RuleIde: "audit-rule-java-direct-executequery", Language: "java",
		Pattern: `\.executeQuery\s*\(`, AstSinks: ".executeQuery",
		RiskLevel: 3,
	}
	cfg := BuildConfig(buildRuleSet(rule), Options{UseModels: false})
	var got *dataflow.Sink
	for i := range cfg.Sinks {
		if cfg.Sinks[i].Re == nil {
			got = &cfg.Sinks[i]
		}
	}
	if got == nil {
		t.Fatal("未产出路径形态 Sink")
	}
	if got.Path != "executeQuery" || !got.Suffix {
		t.Errorf("后缀声明应解析为 path=executeQuery suffix=true，实际 path=%q suffix=%v", got.Path, got.Suffix)
	}
	if got.Exact {
		t.Error("后缀形态不应同时置 Exact")
	}
}

// TestAstSinksEmptyNoPathSink 未声明 AstSinks 时行为与接入前一致（只有正则 Sink）
func TestAstSinksEmptyNoPathSink(t *testing.T) {
	rule := conf.AiAuditRule{
		RuleIde: "audit-rule-php-direct-system", Language: "php",
		Pattern: `\bsystem\s*\(`, RiskLevel: 4,
	}
	cfg := BuildConfig(buildRuleSet(rule), Options{UseModels: false})
	if len(cfg.Sinks) != 1 || cfg.Sinks[0].Re == nil {
		t.Fatalf("未声明时只应有正则 Sink，实际 %+v", cfg.Sinks)
	}
}

// TestAstSinksMultiLineAndComments 多行声明逐条生效，`#` 注释行被跳过
func TestAstSinksMultiLineAndComments(t *testing.T) {
	rule := conf.AiAuditRule{
		RuleIde: "audit-rule-go-direct-exec", Language: "go",
		Pattern:   `\bexec\.Command\s*\(`,
		AstSinks:  "# 命令执行\nexec.Command\nexec.CommandContext\n",
		RiskLevel: 4,
	}
	cfg := BuildConfig(buildRuleSet(rule), Options{UseModels: false})
	paths := map[string]bool{}
	for i := range cfg.Sinks {
		if cfg.Sinks[i].Re == nil {
			paths[cfg.Sinks[i].Path] = true
		}
	}
	if !paths["exec.Command"] || !paths["exec.CommandContext"] {
		t.Errorf("两条声明都应产出，实际 %v", paths)
	}
	if len(paths) != 2 {
		t.Errorf("注释行不应产出声明，实际 %v", paths)
	}
}
