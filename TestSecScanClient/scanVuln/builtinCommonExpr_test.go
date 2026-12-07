package scanVuln

// builtinCommonExpr_test.go —— 内置通用模版的 expr 规则"能真正求值"护栏（2026-09-20）
//
// 为什么单独测：`MatchType: expr` 的判据走"模板函数先渲染 → 再把渲染结果当布尔表达式求值"两步。
// 渲染这一步**失败是静默的**：
//   · 写了不存在的函数名（或把函数名拼错）→ 原样留在文本里；
//   · 参数里含逗号/引号导致参数被切碎（如 `contains($json, {"a":1,"b":2})`）→ 渲染结果不是布尔值；
//   · 嵌套 `{{...}}`（`{{base64Decode:{{splitIndex:...}}}}`）—— 引擎的正则不支持嵌套花括号，
//     内层替换后外层不再求值，残留字面量。
//
// 以上任一种都会让 EvalExpr 退化成"字符串比较恒为 false"——模版永远不命中、也不报错，
// 是这批迁移模版最容易踩的坑（P2 JSON 取值 / P15 多值组合 / P16 布尔盲注 / P17 JWT 解码都是 expr）。
//
// 本测试断言：渲染后**不残留括号/花括号**（说明所有函数都真的被求值了），且求值不 panic。
// 它不判断"判定逻辑对不对"（那要靠真机），只保证 expr 这条链在引擎里真的跑得通。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// TestBuiltinCommonExprRulesRenderClean 通用模版里每条 expr 规则渲染后必须是干净的布尔表达式
func TestBuiltinCommonExprRulesRenderClean(t *testing.T) {
	const commonDir = builtinYamlPocRoot + "/common"
	entries, err := os.ReadDir(commonDir)
	if err != nil {
		t.Skipf("通用模版目录不可读（独立部署节点时属正常），跳过: %v", err)
	}

	te := newTemplateEngine()
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(commonDir, e.Name()))
		if err != nil {
			t.Fatalf("读取模版 %s 失败: %v", e.Name(), err)
		}
		var form conf.VulnFormYaml
		if err := yaml.Unmarshal(raw, &form); err != nil {
			t.Fatalf("模版 %s 解析失败: %v", e.Name(), err)
		}

		for i, mr := range form.MatchRules {
			if !strings.EqualFold(strings.TrimSpace(mr.MatchType), "expr") {
				continue
			}
			ctx := fakeTemplateContext()
			// 与 evalMatchRules 同序：先解析规则级 AdditionalParams（变量定义），再渲染 Content
			if err := te.ParseAdditionalParams(mr.AdditionalParams, ctx); err != nil {
				t.Fatalf("模版 %s 第 %d 条规则(expr)的 AdditionalParams 渲染失败: %v", e.Name(), i+1, err)
			}
			rendered, err := te.Render(mr.Content, ctx)
			if err != nil {
				t.Fatalf("模版 %s 第 %d 条规则(expr)渲染失败: %v", e.Name(), i+1, err)
			}
			if strings.ContainsAny(rendered, "(){}") {
				t.Fatalf("模版 %s 第 %d 条规则(expr)渲染后仍残留括号/花括号——说明模板函数没被求值，"+
					"求值结果会恒为 false（模版静默失效）\n  原文:   %s\n  渲染后: %s",
					e.Name(), i+1, mr.Content, rendered)
			}
			if strings.Contains(rendered, "$") {
				t.Fatalf("模版 %s 第 %d 条规则(expr)渲染后仍残留未解析变量 $：%s", e.Name(), i+1, rendered)
			}
			// 求值本身不能 panic（结果不参与断言：假上下文下该是 false）
			_ = EvalExpr(rendered)
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("通用模版库里没有 expr 类规则可校验（规则写法变了？请确认本测试仍然有效）")
	}
	t.Logf("通用模版 expr 规则渲染校验通过：%d 条", checked)
}
