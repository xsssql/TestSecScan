package scanVuln

// VersionRange_test.go —— VersionInRange 导出包装的单测（2026-10-24，主机组件模板消费）。
// 语义与模板函数 {{versionInRange}} 一致：保守取向——任一侧解析不出版本一律不命中。

import "testing"

func TestVersionInRangeBasic(t *testing.T) {
	cases := []struct {
		ver, min, max string
		want          bool
	}{
		{"7.0.11", "7.0.0", "7.0.12", true},  // 区间内
		{"7.0.12", "7.0.0", "7.0.12", false}, // 上界开区间（修复版本不命中）
		{"7.0.0", "7.0.0", "7.0.12", true},   // 下界闭区间
		{"6.2.6", "7.0.0", "7.0.12", false},  // 低于下界
		{"8.0.0", "7.0.0", "7.0.12", false},  // 高于上界
		{"2.4", "2.4.0", "2.5", true},        // 段缺失按 0 补齐
		{"2.4", "2.4.0", "2.4.1", true},      // 2.4 == 2.4.0
		{"1.10.0", "1.9.0", "1.11.0", true},  // 多段数字比较（字符串比较会得出错误结论）
		{"9.6p1", "8.5.0", "9.8.0", true},    // 字母后缀段被忽略，按数字段 9.6 比较 → 命中（OpenSSH 9.6p1 属 9.6 系列）
		{"9.6p1", "9.6.1", "9.7", false},     // 9.6(p1) < 9.6.1 → 不命中
		{"", "1.0", "2.0", false},            // 版本空 → 不命中
		{"mysql", "1.0", "2.0", false},       // 非版本串 → 不命中
		{"5.7.40", "", "5.8.0", true},        // 无下界
		{"5.8.0", "", "5.8.0", false},        // 无下界 + 上界开区间
		{"0.1", "0.1", "", true},             // 无上界
		{"5.1.73", "5.0.0", "5.2.0", true},   // 文档示例：MySQL CVE-2012-2122 口径
	}
	for _, c := range cases {
		if got := VersionInRange(c.ver, c.min, c.max); got != c.want {
			t.Errorf("VersionInRange(%q,%q,%q)=%v，期望 %v", c.ver, c.min, c.max, got, c.want)
		}
	}
	// 下界本身非法（解析不出）→ 保守不命中
	if VersionInRange("5.0.0", "abc", "9.0") {
		t.Error("下界非法应保守不命中")
	}
}
