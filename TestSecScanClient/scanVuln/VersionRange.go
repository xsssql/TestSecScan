package scanVuln

// VersionRange.go —— 版本区间判断的导出包装（2026-10-24，主机漏洞模板消费）。
//
// 语义与模板函数 {{versionInRange:...}} 完全一致（template_funcs.go）：
//   · 区间 [min, max) 左闭右开（厂商通告通常写 "< 修复版本 受影响"）；
//   · min/max 为空表示该侧无界；
//   · **保守取向：任一侧（或版本本身）解析不出数字段一律返回 false**——
//     版本没取到时绝不能"默认命中"，否则每次探测都会变成误报；
//   · 段缺失按 0 补齐（2.4 == 2.4.0）；字母后缀段（如 9.6p1 的 "p1"）解析不出 → 不命中。

import "strings"

// VersionInRange 判断版本号是否落在受影响区间 [minVer, maxVer)（供 scanFun 主机扫描执行器调用）。
func VersionInRange(version, minVer, maxVer string) bool {
	version = strings.TrimSpace(version)
	if version == "" {
		return false
	}
	v, ok := parseVersionParts(version)
	if !ok {
		return false
	}
	if min := strings.TrimSpace(minVer); min != "" {
		m, mok := parseVersionParts(min)
		if !mok || compareVersionParts(v, m) < 0 {
			return false
		}
	}
	if max := strings.TrimSpace(maxVer); max != "" {
		m, mok := parseVersionParts(max)
		if !mok || compareVersionParts(v, m) >= 0 {
			return false
		}
	}
	return true
}
