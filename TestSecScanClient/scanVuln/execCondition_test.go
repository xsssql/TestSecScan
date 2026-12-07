package scanVuln

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestEvalExprNestedParens 验证多层括号嵌套表达式求值（EvalExpr 支持 (a AND b) OR c）
func TestEvalExprNestedParens(t *testing.T) {
	cases := []struct {
		expr string
		want bool
	}{
		{"(true && true) || false", true},
		{"(true && false) || true", true},
		{"(true && false) || false", false},
		{"(true && (false || true)) && true", true},
		{"!((true && false) || false)", true},
		{"(true == true AND false == true) OR true != false", true}, // AND/OR 归一化后
	}
	for _, c := range cases {
		got := EvalExpr(normalizeAndOr(c.expr))
		if got != c.want {
			t.Errorf("EvalExpr(%q) = %v, want %v", c.expr, got, c.want)
		}
	}
}

// TestEvalBareCallsNested 验证裸函数调用解析支持多层括号嵌套（内层调用先求值）
func TestEvalBareCallsNested(t *testing.T) {
	s := &Scanner{}
	cases := []struct {
		cond string
		want bool
	}{
		// 嵌套：GetBody() 内层先求值，matchRegex 外层用其返回值
		// 无流量时 GetBody()="" → matchRegex("", "admin")=false
		{"matchRegex(GetBody(), \"admin\")==true", false},
		{"matchRegex(GetBody(), \"admin\")!=true", true},
		// 嵌套 + 字符串函数：len(GetBody())==0（空请求体）
		{"len(GetBody())==0", true},
		// 深层嵌套：contains(GetBody(), GetBody())（两内层调用都为空串）
		{"contains(GetBody(), GetBody())==true", true},
		// 多层括号嵌套表达式 + 嵌套函数调用
		{"(matchRegex(GetBody(), \"a\")==true OR isJson()==false)", true},
		// 引号参数去壳
		{"isNotEmpty(\"hello\")==true", true},
		// 数字字面量参数
		{"isNotEmpty(42)==true", true},
		// 未加引号的正则量词参数 {1,2}（{} 深度保护，逗号不被误切分）
		{"matchRegex(GetBody(), \"a{1,2}\")==false", true},
	}
	for _, c := range cases {
		got := s.EvalExecCondition(c.cond, &conf.RequestConfig{})
		if got != c.want {
			t.Errorf("EvalExecCondition(%q) = %v, want %v", c.cond, got, c.want)
		}
	}
}

// TestEvalExecCondition 验证 POC 执行条件整体求值（含多层括号 + 裸函数调用）
func TestEvalExecCondition(t *testing.T) {
	s := &Scanner{}
	cases := []struct {
		cond string
		want bool
	}{
		// 无流量时 isJson/isXml/isForm 均为 false
		{"isJson()==true", false},
		// 多层括号： (false&&false) || (false==true) → false
		{"(isJson()==true AND isXml()==true) OR isForm()==true", false},
		// 多层括号 + !=： (false&&false) || (false!=true) → true（false 确实不等于 true）
		{"(isJson()==true AND isXml()==true) OR isForm()!=true", true},
		// OR + ==false： (false||false) || (false==false) → true
		{"(isJson()==true OR isXml()==true) OR isForm()==false", true},
		// 嵌套括号三层： !(false && (false || true)) → !false → true
		{"!(isJson()==true AND (isXml()==true OR isForm()!=true))", true},
		{"{isJson}==true", false}, // 旧花括号语法向后兼容
		{"", true},                // 空条件视为满足
	}
	for _, c := range cases {
		got := s.EvalExecCondition(c.cond, &conf.RequestConfig{})
		if got != c.want {
			t.Errorf("EvalExecCondition(%q) = %v, want %v", c.cond, got, c.want)
		}
	}
}

// TestNormalizeAndOr 验证 AND/OR → &&/|| 归一化（不替换引号字符串内部）
func TestNormalizeAndOr(t *testing.T) {
	in := "(a==true AND b==true) OR c!=true"
	out := normalizeAndOr(in)
	if !strings.Contains(out, "&&") || !strings.Contains(out, "||") || strings.Contains(out, "AND") {
		t.Errorf("normalizeAndOr(%q) = %q", in, out)
	}
}
