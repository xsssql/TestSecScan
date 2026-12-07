package scanVuln

import (
	"strconv"
	"strings"
)

// ============================================================
// 表达式求值器 - 用于 MatchType="expr" 的 Content 表达式计算
// ============================================================
//
// 支持的语法:
//
//	布尔字面量: true / false
//	数值比较:   a > b  |  a < b  |  a >= b  |  a <= b  |  a == b  |  a != b
//	字符串比较: "str1" == "str2"（自动识别）
//	逻辑运算:   expr1 && expr2  |  expr1 || expr2
//	分组括号:   (expr1 || expr2) && expr3
//
// 典型用法（配合模版函数渲染后的结果）:
//
//	Content: "{{isIP:$extracted}} == true && {{len:$body}} > 100"
//	Content: "{{resp:0:status}} == 200 || {{resp:0:status}} == 302"
//	Content: "{{isLinuxUname:$banner}} == true"
//	Content: "{{gt:$score:90}} == true && {{isNotEmpty:$token}} == true"

// EvalExpr 对已渲染完成的表达式字符串求值，返回 true/false
// expr: 渲染后的表达式，所有 {{...}} 和 $var 均已替换为实际值
func EvalExpr(expr string) bool {
	result, _ := evalOr(strings.TrimSpace(expr))
	return result
}

// evalOr 处理 || 运算（最低优先级）
func evalOr(expr string) (bool, string) {
	left, rest := evalAnd(expr)
	for {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, "||") {
			break
		}
		rest = strings.TrimSpace(rest[2:])
		right, newRest := evalAnd(rest)
		left = left || right
		rest = newRest
	}
	return left, rest
}

// evalAnd 处理 && 运算
func evalAnd(expr string) (bool, string) {
	left, rest := evalUnary(expr)
	for {
		rest = strings.TrimSpace(rest)
		if !strings.HasPrefix(rest, "&&") {
			break
		}
		rest = strings.TrimSpace(rest[2:])
		right, newRest := evalUnary(rest)
		left = left && right
		rest = newRest
	}
	return left, rest
}

// evalUnary 处理一元运算（非 !）和括号分组
func evalUnary(expr string) (bool, string) {
	expr = strings.TrimSpace(expr)

	// ! 非运算
	if strings.HasPrefix(expr, "!") && !strings.HasPrefix(expr, "!=") {
		val, rest := evalUnary(expr[1:])
		return !val, rest
	}

	// 括号分组
	if strings.HasPrefix(expr, "(") {
		val, rest := evalOr(expr[1:])
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, ")") {
			rest = rest[1:]
		}
		return val, rest
	}

	return evalComparison(expr)
}

// evalComparison 处理比较运算和原子值
func evalComparison(expr string) (bool, string) {
	expr = strings.TrimSpace(expr)

	// 提取左操作数
	left, rest := extractAtom(expr)
	rest = strings.TrimSpace(rest)

	// 检测比较运算符（按长度降序匹配，避免 >= 被识别为 >）
	var op string
	for _, candidate := range []string{">=", "<=", "!=", "==", ">", "<"} {
		if strings.HasPrefix(rest, candidate) {
			op = candidate
			rest = strings.TrimSpace(rest[len(candidate):])
			break
		}
	}

	if op == "" {
		// 无比较运算符，直接判断原子值的真假
		return isTruthy(left), rest
	}

	// 提取右操作数
	right, rest := extractAtom(rest)

	return compareValues(left, op, right), rest
}

// extractAtom 从表达式头部提取一个原子值（字符串字面量、数字、标识符）
// 返回值和剩余表达式
func extractAtom(expr string) (string, string) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", ""
	}

	// 带引号的字符串字面量："..." 或 '...'
	if expr[0] == '"' || expr[0] == '\'' {
		quote := expr[0]
		i := 1
		for i < len(expr) {
			if expr[i] == '\\' {
				i += 2
				continue
			}
			if expr[i] == quote {
				return expr[1:i], expr[i+1:]
			}
			i++
		}
		return expr[1:], "" // 未闭合引号，消费剩余
	}

	// 找到下一个操作符或括号的位置作为边界
	i := 0
	for i < len(expr) {
		c := expr[i]
		// && || 双字符操作符
		if i+1 < len(expr) && ((c == '&' && expr[i+1] == '&') || (c == '|' && expr[i+1] == '|')) {
			break
		}

		// 停止条件：遇到运算符分隔符
		if c == '>' || c == '<' || c == '=' || c == '!' || c == '&' || c == '|' || c == ')' {
			// != >= <= == 整体是操作符
			if i == 0 {
				// 单字符操作符，返回空原子
				return "", expr
			}
			break
		}

		i++
	}
	return strings.TrimSpace(expr[:i]), strings.TrimSpace(expr[i:])
}

// compareValues 比较两个值，支持布尔比较、数值比较和字符串比较
func compareValues(left, op, right string) bool {
	l := strings.TrimSpace(left)
	r := strings.TrimSpace(right)

	// 布尔字面量比较：true/false 按布尔处理（修复 false != true 被当字符串比较的错误）
	lb, lBool := parseBoolLiteral(l)
	rb, rBool := parseBoolLiteral(r)
	if lBool && rBool {
		switch op {
		case "==":
			return lb == rb
		case "!=":
			return lb != rb
		}
	}

	// 尝试数值比较
	lf, lerr := strconv.ParseFloat(l, 64)
	rf, rerr := strconv.ParseFloat(r, 64)
	if lerr == nil && rerr == nil {
		switch op {
		case ">":
			return lf > rf
		case "<":
			return lf < rf
		case ">=":
			return lf >= rf
		case "<=":
			return lf <= rf
		case "==":
			return lf == rf
		case "!=":
			return lf != rf
		}
	}

	// 字符串比较
	switch op {
	case "==":
		return l == r
	case "!=":
		return l != r
	case ">":
		return l > r
	case "<":
		return l < r
	case ">=":
		return l >= r
	case "<=":
		return l <= r
	}
	return false
}

// parseBoolLiteral 判断字符串是否为布尔字面量 true/false（大小写不敏感）
func parseBoolLiteral(s string) (bool, bool) {
	switch strings.ToLower(s) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// isTruthy 判断单个值的真假
// "true"、"1"、非空字符串（非"false"/"0"）均视为真
func isTruthy(s string) bool {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no", "":
		return false
	default:
		// 非空字符串视为真
		return s != ""
	}
}
