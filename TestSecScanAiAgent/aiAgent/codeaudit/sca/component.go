// Package sca —— 软件成分分析（SCA，2026-09-14 新增）
//
// 定位：代码审计的**依赖维度**能力，与源码 SAST（codeaudit 的 AST/数据流引擎）互补。
// 源码审计回答"代码写得安不安全"，SCA 回答"用到的第三方组件有没有已知漏洞"——
// 后者靠规则库做不到（需要"清单解析 → 精确版本 → 漏洞库比对"三段链路）。
//
// 设计约束（与 AiAgent 全局约束一致）：
//   - 纯 Go、无 CGo、无外部进程：不依赖 osv-scanner/trivy 等外部二进制，保持单一可执行文件；
//   - 只认**精确版本**（锁文件/固定版本号），版本区间（^1.2.3、>=2 等）不猜——避免误报；
//   - 联网核查走 OSV 漏洞库（https://osv.dev，Google 维护，聚合 GHSA/CVE/OSV 等源），
//     结果按漏洞 ID 落盘缓存，跨任务复用；离线/超时可关闭（配置开关），不影响审计主流程。
//
// 本包只做"解析 + 查询 + 结构化结果"，与 AiAgent 会话/协议无关，便于单测（见 *_test.go）。
package sca

import "strings"

// Component 一个依赖组件（已取到精确版本）。
type Component struct {
	Ecosystem string `json:"ecosystem"` // OSV 生态名：Go/npm/PyPI/Packagist/Maven/RubyGems/NuGet
	Name      string `json:"name"`      // 包名（Maven 为 group:artifact）
	Version   string `json:"version"`   // 版本：精确版本，或区间清单推导出的**下界**（见 RangeDerived）
	Manifest  string `json:"manifest"`  // 清单文件相对路径（正斜杠）
	Line      int    `json:"line"`      // 清单内行号（1-based；无法定位时为 0）
	// VersionRange 原始版本声明（仅区间清单有值，如 `^1.2.3` / `>=2.0` / `~> 1.2`）。
	VersionRange string `json:"versionRange,omitempty"`
	// RangeDerived 版本来自**区间推导**（无锁文件，Version 取区间下界）。
	// 语义降级：只能说明"该声明范围内**存在**受影响版本"，不能说明实际安装的版本受影响 →
	// 下游必须降置信并标注"需人工确认"，且不参与自动构建 POC
	// （见 aiAgent/audit_sca.go 与 audit_auto_poc.go）。
	RangeDerived bool `json:"rangeDerived,omitempty"`
}

// Key 组件唯一键（跨清单/跨文件去重）。
// 区间推导项带 `|range` 后缀：同一组件的"精确版本"与"区间下界"必须分开参与去重，
// 否则锁文件与 package.json 同时在场时会被误判为同一项（谁先遍历到谁生效）。
// 精确项吸收区间项由 scan.go 的 NameKey 规则保证。
func (c Component) Key() string {
	k := c.Ecosystem + "|" + c.Name + "|" + c.Version
	if c.RangeDerived {
		k += "|range"
	}
	return k
}

// NameKey 组件身份键（生态 + 包名，不含版本）：用于"精确项吸收区间候选"的判定。
func (c Component) NameKey() string { return c.Ecosystem + "|" + c.Name }

// Display 展示名（Maven 直接用 group:artifact，其余同 Name）。
func (c Component) Display() string { return c.Name }

// Severity 严重度评级（OSV/GHSA 原文与 CVSS 数值的统一承载）。
type Severity struct {
	Label string  // GHSA 风格评级原文：CRITICAL/HIGH/MODERATE/LOW（空=未提供）
	Cvss  float64 // CVSS 基础分（0=未提供）
}

// Rank 把严重度映射为内部风险等级（4严重 3高 2中 1低）。
// ok=false 表示两级信息都缺失，调用方应给中性默认值并注明"未评级"。
func (s Severity) Rank() (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(s.Label)) {
	case "CRITICAL":
		return 4, true
	case "HIGH":
		return 3, true
	case "MODERATE", "MEDIUM":
		return 2, true
	case "LOW":
		return 1, true
	}
	switch {
	case s.Cvss >= 9.0:
		return 4, true
	case s.Cvss >= 7.0:
		return 3, true
	case s.Cvss >= 4.0:
		return 2, true
	case s.Cvss > 0:
		return 1, true
	}
	return 2, false // 未评级：中性默认中危，调用方需在注记里说明
}

// Finding 一条依赖漏洞发现（组件 × 漏洞）。
type Finding struct {
	Component       Component
	VulnId          string   // OSV/GHSA 主 ID（如 GHSA-xxxx）
	CveId           string   // CVE 别名（有则优先用于展示/检索）
	Aliases         []string // 全部别名
	Summary         string   // 漏洞摘要（英文，OSV 原文）
	Details         string   // 详情（英文，OSV 原文；落盘前由调用方截断）
	Severity        Severity
	CweIds          []string // OSV 提供的 CWE 列表（如 CWE-1333）
	Fixed           string   // 修复版本（affected.ranges 的首个 fixed 事件；空=未知）
	MaxFixed        string   // 该漏洞对当前包的最高 fixed 版本（多区间时取最大；组件级推荐版本用）
	MaxLastAffected string   // 该漏洞对当前包的最高 last_affected（无 fixed 时用于推导"必须高于"的版本）
	Refs            []string // 参考链接（前若干条）
}

// DisplayId 展示用漏洞号：优先 CVE，其次 OSV ID。
func (f Finding) DisplayId() string {
	if f.CveId != "" {
		return f.CveId
	}
	return f.VulnId
}
