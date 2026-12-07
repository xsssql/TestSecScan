package sca

import (
	"encoding/json"
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ============================================================================
// 依赖清单解析（2026-09-14）
// ============================================================================
// 只解析能给出**精确版本**的清单/锁文件：
//   go.mod              → Go
//   package-lock.json   → npm（v1 dependencies 递归 / v2·v3 packages 映射）
//   composer.lock       → Packagist（composer.json 是版本区间，不解析）
//   requirements.txt    → PyPI（仅 `name==1.2.3`；`>=`/`~=` 等区间跳过）
//   Gemfile.lock        → RubyGems
//   pom.xml             → Maven（跳过 ${...} 占位与 dependencyManagement）
//   packages.config / *.csproj(PackageReference) → NuGet
// 版本区间一律不猜：宁可少报，不制造"可能受影响"的噪声。
// ============================================================================

// maxManifestBytes 单清单文件体积上限（超过跳过，避免误读二进制/超大产物）
const maxManifestBytes = 8 << 20

// manifestSkipDirs 与审计源码遍历保持一致的跳过目录
var manifestSkipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".idea": true, ".vscode": true,
}

// IsManifest 判断相对路径是否为受支持的清单文件。
func IsManifest(relPath string) bool {
	base := strings.ToLower(filepath.Base(relPath))
	switch base {
	case "go.mod", "package-lock.json", "composer.lock", "requirements.txt",
		"gemfile.lock", "pom.xml", "packages.config", "packages.lock.json",
		// 区间类清单（2026-09-14 新增；产出 RangeDerived 候选，锁文件在场时被精确项吸收）
		"package.json", "composer.json", "gemfile", "build.gradle", "build.gradle.kts":
		return true
	}
	ext := strings.ToLower(filepath.Ext(base))
	return ext == ".csproj" || ext == ".fsproj" || ext == ".vbproj"
}

// ParseManifest 按文件名分派解析；非清单或解析失败返回 nil（调用方忽略即可）。
// relPath 用正斜杠（写入 Component.Manifest）。
func ParseManifest(relPath string, data []byte) []Component {
	base := strings.ToLower(filepath.Base(relPath))
	switch base {
	case "go.mod":
		return parseGoMod(relPath, data)
	case "package-lock.json":
		return parsePackageLock(relPath, data)
	case "composer.lock":
		return parseComposerLock(relPath, data)
	case "requirements.txt":
		return parseRequirements(relPath, data)
	case "gemfile.lock":
		return parseGemfileLock(relPath, data)
	case "pom.xml":
		return parsePom(relPath, data)
	case "packages.config":
		return parseNuGetConfig(relPath, data)
	case "packages.lock.json":
		return parseNuGetLock(relPath, data)
	// 区间类清单：产出 RangeDerived 候选（取区间下界），锁文件在场时由 scan.go 吸收
	case "package.json":
		return parsePackageJSON(relPath, data)
	case "composer.json":
		return parseComposerJSON(relPath, data)
	case "gemfile":
		return parseGemfile(relPath, data)
	case "build.gradle", "build.gradle.kts":
		return parseGradle(relPath, data)
	}
	if ext := strings.ToLower(filepath.Ext(base)); ext == ".csproj" || ext == ".fsproj" || ext == ".vbproj" {
		return parseCsproj(relPath, data)
	}
	return nil
}

// Discover 遍历 root 下所有受支持的清单并解析出组件（跳过 node_modules/vendor/.git 等）。
// 返回的 Manifest 为相对 root 的正斜杠路径。
func Discover(root string) []Component {
	out := make([]Component, 0, 64)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 跳过不可读项继续
		}
		if d.IsDir() {
			if p != root && manifestSkipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !IsManifest(p) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || info.Size() > maxManifestBytes {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		out = append(out, ParseManifest(rel, data)...)
		return nil
	})
	return out
}

// ── go.mod ──────────────────────────────────────────────────────────────────

var goModPseudoZero = regexp.MustCompile(`^v0\.0\.0-00010101000000-000000000000$`)

func parseGoMod(rel string, data []byte) []Component {
	out := make([]Component, 0, 32)
	inBlock := false
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if inBlock {
			if line == ")" {
				inBlock = false
				continue
			}
			if c, ok := goModLine(line, rel, i+1); ok {
				out = append(out, c)
			}
			continue
		}
		if !strings.HasPrefix(line, "require") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "require"))
		switch {
		case rest == "(":
			inBlock = true
		case rest == ")":
			inBlock = false
		default:
			// 单行形式：require example.com/m v1.2.3
			if c, ok := goModLine(rest, rel, i+1); ok {
				out = append(out, c)
			}
		}
	}
	return out
}

func goModLine(line, rel string, lineNo int) (Component, bool) {
	if idx := strings.Index(line, "//"); idx >= 0 {
		line = line[:idx] // 去掉 // indirect 等行尾注释
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return Component{}, false
	}
	name, ver := fields[0], fields[1]
	if i := strings.Index(ver, "=>"); i >= 0 {
		ver = strings.TrimSpace(ver[:i]) // 兼容 "v1.0.0 => ./local"
	}
	ver = strings.TrimSuffix(ver, "+incompatible")
	ver = strings.TrimPrefix(ver, "v") // OSV 的 Go 生态版本规范为无 v 前缀（v1.2.3 → 1.2.3；实测两者都能查，统一成规范式便于去重）
	if !looksLikeVersion(ver) || goModPseudoZero.MatchString("v"+ver) {
		return Component{}, false // 本地 replace 占位/非法版本不入库
	}
	return Component{Ecosystem: "Go", Name: name, Version: ver, Manifest: rel, Line: lineNo}, true
}

// ── package-lock.json（npm v1 / v2 / v3）─────────────────────────────────────

type npmPackageEntry struct {
	Version string `json:"version"`
	Link    bool   `json:"link"`
}

type npmDependency struct {
	Version      string                   `json:"version"`
	Dependencies map[string]npmDependency `json:"dependencies"`
}

type npmLockFile struct {
	Packages     map[string]npmPackageEntry `json:"packages"`
	Dependencies map[string]npmDependency   `json:"dependencies"`
}

func parsePackageLock(rel string, data []byte) []Component {
	var lf npmLockFile
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil
	}
	out := make([]Component, 0, 64)
	// v2/v3：packages 映射，键形如 node_modules/<name>（可能多层嵌套）
	for key, entry := range lf.Packages {
		if key == "" || entry.Link || !looksLikeVersion(entry.Version) {
			continue
		}
		idx := strings.LastIndex(key, "node_modules/")
		if idx < 0 {
			continue
		}
		name := key[idx+len("node_modules/"):]
		if name == "" {
			continue
		}
		out = append(out, Component{Ecosystem: "npm", Name: name, Version: entry.Version, Manifest: rel})
	}
	// v1：dependencies 递归
	var walkV1 func(m map[string]npmDependency)
	walkV1 = func(m map[string]npmDependency) {
		for name, dep := range m {
			if looksLikeVersion(dep.Version) {
				out = append(out, Component{Ecosystem: "npm", Name: name, Version: dep.Version, Manifest: rel})
			}
			if len(dep.Dependencies) > 0 {
				walkV1(dep.Dependencies)
			}
		}
	}
	if len(lf.Dependencies) > 0 {
		walkV1(lf.Dependencies)
	}
	return out
}

// ── composer.lock ───────────────────────────────────────────────────────────

func parseComposerLock(rel string, data []byte) []Component {
	type pkg struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	var lf struct {
		Packages    []pkg `json:"packages"`
		PackagesDev []pkg `json:"packages-dev"`
	}
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil
	}
	out := make([]Component, 0, len(lf.Packages)+len(lf.PackagesDev))
	add := func(list []pkg) {
		for _, p := range list {
			v := strings.TrimPrefix(p.Version, "v")
			if p.Name == "" || !looksLikeVersion(v) {
				continue // dev-main / 1.0.x-dev 等非发布版本跳过
			}
			out = append(out, Component{Ecosystem: "Packagist", Name: strings.ToLower(p.Name), Version: v, Manifest: rel})
		}
	}
	add(lf.Packages)
	add(lf.PackagesDev)
	return out
}

// ── requirements.txt ────────────────────────────────────────────────────────

var reqPinnedRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*==\s*([^\s;#\\]+)`)

// reqRangeRe 区间型依赖（2026-09-14 新增）：`name>=1.2` / `name~=1.2.3` / `name>1.0`。
// 取区间下界作为候选版本并标记 RangeDerived（降置信 + 不参与自动 POC）。
// 刻意**不**接受 `<`/`<=`（上界）与 `!=`：前者无法给出下界，后者不是区间。
var reqRangeRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*(===|>=|~=|>)\s*([^\s;#\\]+)`)

func parseRequirements(rel string, data []byte) []Component {
	out := make([]Component, 0, 32)
	lines := strings.Split(string(data), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		// 反斜杠续行（如 --hash 多行）拼接为一条逻辑行
		lineNo := i + 1
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			line = strings.TrimSuffix(line, "\\")
			i++
			line += " " + strings.TrimSpace(lines[i])
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue // 注释与 pip 选项（-r/-e/--index-url 等）
		}
		m := reqPinnedRe.FindStringSubmatch(line)
		if m != nil && looksLikeVersion(m[2]) {
			out = append(out, Component{Ecosystem: "PyPI", Name: m[1], Version: m[2], Manifest: rel, Line: lineNo})
			continue
		}
		// 区间型（2026-09-14）：`>=1.2` / `~=1.2.3` / `>1.0` → 下界候选（RangeDerived）
		if rm := reqRangeRe.FindStringSubmatch(line); rm != nil {
			if c, ok := rangeComponent("PyPI", rm[1], rm[3], rel, lineNo); ok {
				out = append(out, c)
			}
			continue
		}
	}
	return out
}

// ── Gemfile.lock ────────────────────────────────────────────────────────────

var (
	gemSpecRe      = regexp.MustCompile(`^ {4}(\S+) \(([^)]+)\)`)
	gemPlatformRe  = regexp.MustCompile(`^(x86_64|x64|arm64|aarch64|java|jruby|universal|darwin|linux|mingw32|mingw-ucrt|ruby)(-[\w.]+)*$`)
	gemVersionBase = regexp.MustCompile(`^(\d[\w.]*)-([a-z][\w.-]*)$`)
)

// stripGemPlatform 去掉 Gemfile.lock 里的平台后缀（nokogiri (1.13.9-x86_64-linux) → 1.13.9）。
// 仅剥离**已知平台名**后缀，避免把 1.0.0-beta1 这类预发布版本误伤为 1.0.0。
func stripGemPlatform(v string) string {
	m := gemVersionBase.FindStringSubmatch(v)
	if m == nil {
		return v
	}
	if gemPlatformRe.MatchString(m[2]) {
		return m[1]
	}
	return v
}

// parseGemfileLock 只取 `specs:` 段内**恰 4 空格缩进**的条目：
//
//	4 空格 = 直接依赖（要）
//	6 空格 = 上面那条依赖的子依赖（它们自己也会以 4 空格出现在 specs 里，重复取会重复计数）
//	<4 空格的非空行 = 离开 specs 段（如 PLATFORMS/DEPENDENCIES）
func parseGemfileLock(rel string, data []byte) []Component {
	out := make([]Component, 0, 32)
	inSpecs := false
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, "\r")
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if !inSpecs {
			if strings.TrimSpace(line) == "specs:" {
				inSpecs = true
			}
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if indent < 4 {
			inSpecs = false // 出现更浅缩进的节标题，specs 段结束
			continue
		}
		if indent != 4 {
			continue // 子依赖行，跳过
		}
		m := gemSpecRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ver := stripGemPlatform(m[2])
		if !looksLikeVersion(ver) {
			continue
		}
		out = append(out, Component{Ecosystem: "RubyGems", Name: m[1], Version: ver, Manifest: rel, Line: i + 1})
	}
	return out
}

// ── pom.xml（Maven）─────────────────────────────────────────────────────────

func parsePom(rel string, data []byte) []Component {
	out := make([]Component, 0, 16)
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var group, artifact, version string
	inDep := false
	depth, mgmtDepth := 0, -1 // dependencyManagement 内只声明默认版本，不代表实际依赖，跳过
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "dependencyManagement":
				mgmtDepth = depth
			case "dependency":
				inDep, group, artifact, version = true, "", "", ""
			case "groupId":
				if inDep {
					group = readXMLText(dec)
				}
			case "artifactId":
				if inDep {
					artifact = readXMLText(dec)
				}
			case "version":
				if inDep {
					version = readXMLText(dec)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "dependencyManagement":
				mgmtDepth = -1
			case "dependency":
				if inDep {
					inDep = false
					if mgmtDepth < 0 && group != "" && artifact != "" && looksLikeVersion(version) {
						out = append(out, Component{
							Ecosystem: "Maven", Name: group + ":" + artifact,
							Version: version, Manifest: rel,
						})
					}
				}
			}
			depth--
		}
	}
	return out
}

// readXMLText 读取当前元素的字符内容（用于 pom 多行文本节点）
func readXMLText(dec *xml.Decoder) string {
	var sb strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if cd, ok := tok.(xml.CharData); ok {
			sb.Write(cd)
			continue
		}
		if _, ok := tok.(xml.EndElement); ok {
			break
		}
	}
	return strings.TrimSpace(sb.String())
}

// ── NuGet ───────────────────────────────────────────────────────────────────

func parseNuGetConfig(rel string, data []byte) []Component {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	return collectNuGetPackages(dec, rel, "package", "id", "version")
}

func parseCsproj(rel string, data []byte) []Component {
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	return collectNuGetPackages(dec, rel, "PackageReference", "Include", "Version")
}

func parseNuGetLock(rel string, data []byte) []Component {
	// packages.lock.json（NuGet 锁定文件，v1）：
	// {"dependencies":{"net6.0":{"Newtonsoft.Json":{"resolved":"13.0.1"}}}}
	var lf struct {
		Dependencies map[string]map[string]struct {
			Resolved string `json:"resolved"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil
	}
	out := make([]Component, 0, 32)
	for _, byFramework := range lf.Dependencies {
		for name, info := range byFramework {
			if !looksLikeVersion(info.Resolved) {
				continue
			}
			out = append(out, Component{Ecosystem: "NuGet", Name: name, Version: info.Resolved, Manifest: rel})
		}
	}
	return out
}

// collectNuGetPackages 从 XML 流里收集 <elemName attrId="name" attrVer="ver"> 形态的包引用。
// Version 也支持子元素形式（<PackageReference Include="X"><Version>1.2.3</Version></PackageReference>）。
func collectNuGetPackages(dec *xml.Decoder, rel, elemName, attrID, attrVer string) []Component {
	out := make([]Component, 0, 16)
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != elemName {
			continue
		}
		var name, ver string
		for _, a := range start.Attr {
			switch a.Name.Local {
			case attrID:
				name = a.Value
			case attrVer:
				ver = a.Value
			}
		}
		// 子元素形式的版本号
		depth := 0
		for ver == "" {
			t, err := dec.Token()
			if err != nil {
				break
			}
			switch tt := t.(type) {
			case xml.StartElement:
				if tt.Name.Local == "Version" {
					ver = readXMLText(dec)
				}
			case xml.EndElement:
				if tt.Name.Local == elemName {
					depth = -1
				}
			}
			if depth == -1 {
				break
			}
		}
		if name != "" && looksLikeVersion(ver) {
			out = append(out, Component{Ecosystem: "NuGet", Name: name, Version: ver, Manifest: rel})
		}
	}
}

// looksLikeVersion 版本号形态校验：可选 v 前缀 + 数字开头，且不含占位符/通配。
func looksLikeVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || strings.ContainsAny(v, "${}*") {
		return false
	}
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if v == "" || v[0] < '0' || v[0] > '9' {
		return false
	}
	return true
}
