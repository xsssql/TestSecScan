// range.go —— 版本区间清单的**下界推导**与解析（2026-09-14）
//
// 背景与口径（见 CLAUDE.md 3.75 / 3.87）：
// 此前只解析能给出**精确版本**的锁文件；没有锁文件时（npm 只有 package.json、Python 只有
// requirements.txt 的 `>=` 写法、Ruby 只有 Gemfile…）整个依赖维度直接空白，依赖漏洞漏报。
//
// 本文件补上"无锁文件时的区间清单覆盖"，但**刻意降级**：
//   - 只取区间的**下界**作为版本去查漏洞库（`^1.2.3` → 1.2.3）：能确定"声明范围内存在受影响版本"，
//     **不能**确定实际安装版本受影响（用户可能装了已修复的高版本）；
//   - 因此必须标记 `RangeDerived=true`：下游降置信、注明"需人工确认"，且**不参与自动构建 POC**；
//   - 锁文件在场时，精确项按"生态+包名"**吸收**同名的区间候选（精确永远优先）。
//
// 为什么不做真正的区间语义推断（拿 OSV 的 affected 范围与声明范围求交）：
// 那需要把 OSV 的 events 区间（introduced/fixed/last_affected）与语义化版本区间做区间运算，
// 各生态语义差异大（npm ^ / Python ~= / Maven [1.0,2.0) / Ruby ~>），是误报重灾区
// （3.75 已明确记录该取舍）。取**下界 + 降置信 + 人工确认**是"宁可标注不可猜"的折中。
package sca

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
)

// ── 下界推导 ────────────────────────────────────────────────────────────────

// 非版本型声明：无法推导下界，直接跳过（不算漏报——它们本来就没有可比对的版本语义）
var (
	nonVersionSpecRe = regexp.MustCompile(`^(?:\*|latest|x|next|beta|alpha|dev-[\w.-]*|>=?\s*\*)$`)
	urlSpecRe        = regexp.MustCompile(`^(?:https?|git|git\+|ssh|file|link|workspace|portal|npm|patch|github|gitlab|bitbucket)[:\+]`)
	// 语义化版本片段：数字开头（可带 v 前缀）
	semverLeadRe = regexp.MustCompile(`^v?\d`)
)

// LowerBound 从版本声明推导**下界**版本；ok=false 表示声明不是可推导的版本区间
// （`*`/`latest`/git URL/`file:`/`workspace:`/空 等——这类不产出候选，属"无版本语义"）。
//
// 支持形态（各生态常见写法）：
//
//	精确      1.2.3 / =1.2.3 / v1.2.3
//	npm 区间  ^1.2.3  ~1.2.3  >=1.2.3  >1.2.3  1.2.x  1.x  1.2.*  1.2.3 - 2.0.0
//	Python    >=1.2.3  ~=1.2.3  ==1.2.*
//	Ruby      ~> 1.2  >= 1.2.3
//	Maven     [1.0,2.0)  [1.0,)  1.2.3+  1.2.+
//	通配      1.2.3.RELEASE（取前导数字段）
func LowerBound(spec string) (string, bool) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return "", false
	}
	// 去掉注释（Ruby/Gradle 里常见行尾注释）与引号
	if i := strings.Index(s, "#"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.Trim(s, `"'`)
	s = strings.TrimSpace(s)
	if s == "" || nonVersionSpecRe.MatchString(strings.ToLower(s)) || urlSpecRe.MatchString(strings.ToLower(s)) {
		return "", false
	}
	// Maven 区间 [1.0,2.0) / [1.0,) / (,2.0]：取下界；下界为空（如 (,2.0]）则无法定下界
	if strings.HasPrefix(s, "[") || strings.HasPrefix(s, "(") {
		inner := strings.Trim(s, "[]()")
		parts := strings.SplitN(inner, ",", 2)
		lo := strings.TrimSpace(parts[0])
		if lo == "" {
			return "", false
		}
		return normalizeVersion(lo)
	}
	// 连字区间 `1.2.3 - 2.0.0`（npm）
	if i := strings.Index(s, " - "); i > 0 {
		return normalizeVersion(strings.TrimSpace(s[:i]))
	}
	// 去掉比较运算符与空白
	s = strings.TrimLeft(s, "=<>~^!")
	s = strings.TrimSpace(s)
	// 去掉 Gradle 的 `+` 结尾（1.2.+ / 1.2.3+）
	s = strings.TrimSuffix(s, "+")
	s = strings.TrimSpace(s)
	// 去掉通配尾（1.2.x / 1.2.* / 1.*）
	for {
		trimmed := strings.TrimRight(s, ".")
		lower := strings.ToLower(trimmed)
		if strings.HasSuffix(lower, ".x") || strings.HasSuffix(lower, ".*") {
			s = trimmed[:len(trimmed)-2]
			continue
		}
		break
	}
	return normalizeVersion(s)
}

// normalizeVersion 归一化下界版本：补足到三段（1.2 → 1.2.0，1 → 1.0.0），去 v 前缀。
// 三元组补零是各生态查库的实际需求（OSV 的 npm/PyPI 等按三段比对），
// 单段/两段声明（`~1` / `~> 1.2`）若不补零会查不到任何漏洞而静默漏。
func normalizeVersion(v string) (string, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" || !semverLeadRe.MatchString(v) {
		return "", false
	}
	// 只保留前导的数字点片段（丢弃 -beta、.RELEASE、+build 等后缀）
	core := v
	if i := strings.IndexAny(core, "-+ "); i > 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	out := make([]string, 0, 3)
	for _, p := range parts {
		if p == "" || !isDigits(p) {
			break
		}
		out = append(out, p)
		if len(out) == 3 {
			break
		}
	}
	if len(out) == 0 {
		return "", false
	}
	for len(out) < 3 {
		out = append(out, "0")
	}
	return strings.Join(out, "."), true
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// exactSpecRe **精确**版本声明：纯版本号（可带 `=`/`v` 前缀、可带预发布或构建后缀），
// 不含比较运算符、通配符、区间括号、逗号。区间清单里出现精确写法时按精确处理
// （高置信、不补零、不做区间标注）——否则 `"express": "4.16.0"` 会被降级成低置信候选。
var exactSpecRe = regexp.MustCompile(`^=?\s*v?\d[\w.\-+]*$`)

// componentFromSpec 由版本声明构造组件：精确写法 → 精确组件；区间写法 → 下界候选。
// 这是区间清单解析的统一入口（四类清单共用），保证"精确/区间"两条路径的判定口径一致。
func componentFromSpec(eco, name, spec, rel string, line int) (Component, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Component{}, false
	}
	s := strings.TrimSpace(spec)
	if s == "" {
		return Component{}, false
	}
	if exactSpecRe.MatchString(s) {
		ver := strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(s, "=")), "v")
		if ver == "" {
			return Component{}, false
		}
		// 精确写法**原样保留**（不补零）：Maven 的 `30.1-jre`、npm 的 `1.2.3-beta.1`
		// 都是发布时的真实版本串，补零反而查不到。
		return Component{Ecosystem: eco, Name: name, Version: ver, Manifest: rel, Line: line}, true
	}
	return rangeComponent(eco, name, spec, rel, line)
}

// rangeComponent 构造一个"区间推导"组件；下界推不出时返回 false（调用方跳过）。
func rangeComponent(eco, name, spec, rel string, line int) (Component, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Component{}, false
	}
	ver, ok := LowerBound(spec)
	if !ok {
		return Component{}, false
	}
	return Component{
		Ecosystem: eco, Name: name, Version: ver,
		Manifest: rel, Line: line,
		VersionRange: strings.TrimSpace(spec), RangeDerived: true,
	}, true
}

// ── package.json（npm 区间）────────────────────────────────────────────────

// npmRangeSections package.json 里含依赖声明的四个字段（bundled/overrides 语义不同，不取）
var npmRangeSections = []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"}

func parsePackageJSON(rel string, data []byte) []Component {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	// 行号定位：package.json 是 JSON，逐行找 `"name"` 出现位置（近似但足够定位）
	lineOfName := jsonLineIndex(string(data))
	out := make([]Component, 0, 32)
	for _, sec := range npmRangeSections {
		raw, ok := doc[sec]
		if !ok {
			continue
		}
		var deps map[string]string
		if err := json.Unmarshal(raw, &deps); err != nil {
			continue
		}
		for name, spec := range deps {
			if c, ok := componentFromSpec("npm", name, spec, rel, lineOfName(name)); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

// jsonLineIndex 返回"首次出现 `"key"` 的行号"查表函数（找不到返回 0）
func jsonLineIndex(text string) func(string) int {
	lines := strings.Split(text, "\n")
	return func(key string) int {
		needle := `"` + key + `"`
		for i, ln := range lines {
			if strings.Contains(ln, needle) {
				return i + 1
			}
		}
		return 0
	}
}

// ── composer.json（Packagist 区间）────────────────────────────────────────

// composerPlatformRe 平台/虚拟包（php、ext-*、lib-*）不是可查库的依赖，跳过
// 必须是**整名**匹配：`php` 前缀会误杀 `phpunit/phpunit`（真实依赖），
// 故 ext-/lib- 也要求后面跟具体包名而非裸前缀。
var composerPlatformRe = regexp.MustCompile(`^(php|hhvm|composer-plugin-api|composer-runtime-api|ext-[a-z0-9_.-]+|lib-[a-z0-9_.-]+)$`)

func parseComposerJSON(rel string, data []byte) []Component {
	var doc struct {
		Require    map[string]string `json:"require"`
		RequireDev map[string]string `json:"require-dev"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	lineOfName := jsonLineIndex(string(data))
	out := make([]Component, 0, 32)
	for _, m := range []map[string]string{doc.Require, doc.RequireDev} {
		for name, spec := range m {
			if composerPlatformRe.MatchString(strings.ToLower(name)) {
				continue
			}
			if c, ok := componentFromSpec("Packagist", name, spec, rel, lineOfName(name)); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

// ── Gemfile（RubyGems 区间）───────────────────────────────────────────────

var gemfileGemRe = regexp.MustCompile(`^\s*gem\s+["']([^"']+)["'](?:\s*,\s*["']([^"']*)["'])?`)

func parseGemfile(rel string, data []byte) []Component {
	out := make([]Component, 0, 16)
	for i, ln := range strings.Split(string(data), "\n") {
		m := gemfileGemRe.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		spec := m[2]
		if spec == "" {
			continue // 未声明版本 → 无版本语义
		}
		if c, ok := componentFromSpec("RubyGems", m[1], spec, rel, i+1); ok {
			out = append(out, c)
		}
	}
	return out
}

// ── build.gradle / build.gradle.kts（Maven 区间）──────────────────────────

var gradleDepRe = regexp.MustCompile(`(?:implementation|api|compile|compileOnly|runtimeOnly|testImplementation|testCompile)\s*[( ]\s*["']([^"':]+):([^"':]+):([^"']+)["']`)

func parseGradle(rel string, data []byte) []Component {
	out := make([]Component, 0, 16)
	for i, ln := range strings.Split(string(data), "\n") {
		for _, m := range gradleDepRe.FindAllStringSubmatch(ln, -1) {
			if c, ok := componentFromSpec("Maven", m[1]+":"+m[2], m[3], rel, i+1); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

// isRangeManifest 区间类清单（需二次确认：锁文件在场时被精确项吸收）
func isRangeManifest(base string) bool {
	switch base {
	case "package.json", "composer.json", "gemfile", "build.gradle", "build.gradle.kts":
		return true
	}
	return false
}

// IsRangeManifestPath 供 Discover/Scan 判断该清单是否为"区间类"（用于统计与日志）
func IsRangeManifestPath(relPath string) bool {
	return isRangeManifest(strings.ToLower(filepath.Base(relPath)))
}
