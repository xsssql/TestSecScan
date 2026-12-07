// matrix.go —— 发布目标矩阵（2026-10-03 新增，收编自 build-release.bat）
//
// 矩阵口径与升级链路契约一致：
//   - os/arch 统一 GOOS/GOARCH（别名归一化只读 shared/upgrade-platform-vectors.json）；
//   - form：binary（三端与更新器，单文件）/ portable、installer（GUI）；
//   - 产物布局：release/<版本>/<组件>/<os>/<arch>/<form>/（升级服务托管布局同构，
//     契约见 md/打包与分发需求设计.md A5，**改动前必须评审**）。

package main

import (
	"path/filepath"
	"sort"
	"strings"
)

// 发布组件名（= 升级清单 / 升级服务的口径，不得改动）
const (
	CompController = "controller"
	CompScanner    = "scanner"
	CompAiAgent    = "aiagent"
	CompUpdater    = "updater"
	CompGui        = "gui"
)

// goComponent 描述一个纯 Go 组件的构建要素。
type goComponent struct {
	// Name 服务端口径组件名（产物目录名）
	Name string
	// Dir 仓库内的工程目录
	Dir string
	// Pkg 工程目录内被构建的包（**必须带 ./ 前缀**；空 = "."）。
	// AiAgent 的 main 包在 cmd/ 子目录。不带 ./ 的 "cmd" 在 workspace 模式下会匹配
	// 标准库 cmd/（cmd/go、cmd/compile…），报 "cannot write multiple packages to
	// non-directory"——已实机踩过。
	Pkg string
	// Base 可执行文件固定基名（更新器按名停进程，改错 = 文件占用替换失败，契约 A5-4）
	Base string
	// VersionVar -ldflags -X 注入版本号的变量（空 = 不注入，如更新器）。
	// 变量必须是 var（const 无法被 -ldflags -X 覆盖）。
	VersionVar string
	// BuildTags 额外构建标签（`go build -tags`）。
	//
	// 目前只用于控制器：`no_audit_pack` 让 service/auditpack 走"空规则包"替身，
	// 于是发布二进制**不含** go:embed 的 3MB 内置代码审计规则包
	// （2026-10-04 用户要求"打包的时候这些规则暂时先不打包进去，后续我改完再打包进去"）。
	// 规则改好后要内置回来：删掉下面对应组件的 BuildTags 即可（一行）。
	BuildTags []string
}

// goComponents 三端 + 独立更新器。
// ⚠️ Pkg 必须指向 **main 包**：对库包 `go build -o` 会写出 ar 归档且退出码 0
// （实机踩过：controller/scanner 产物是 998B/25KB 的 .a，进程根本起不来）。
var goComponents = []goComponent{
	// ⚠️ BuildTags：发布包按用户要求**不内置**代码审计规则包与提示词组配置
	//   - no_audit_pack  → service/auditpack 走空规则包替身（3MB builtin_rules.json 不进二进制）
	//   - no_prompt_pack → service 的出厂提示词 seed + 2000+ 组内置场景库返回空
	//   - no_skill_pack  → service 的出厂技能 seed（31 条）返回空
	// 三者都只影响控制器组件；恢复内置就是删掉对应标签（见各替身文件顶部注释）。
	{CompController, "TestSecController", "./cmd/TestSecController", "TestSecController",
		"github.com/xsssql/TestSecScan/TestSecController/common.ProductVersion",
		[]string{"no_audit_pack", "no_prompt_pack", "no_skill_pack"}},
	{CompScanner, "TestSecScanClient", "./cmd", "TestSecScanClient",
		"github.com/xsssql/TestSecScan/TestSecScanClient/scanFun.NodeVersion", nil},
	{CompAiAgent, "TestSecScanAiAgent", "./cmd", "TestSecScanAiAgent",
		"github.com/xsssql/TestSecScan/AiAgent/confType.Version", nil},
	{CompUpdater, "TestSecScanUpdater", ".", "TestSecScanUpdater", "", nil},
}

// crossTargets 交叉编译矩阵：Windows 三架构（客户端机器形态最多）+ Linux 两架构 + macOS 双架构。
// 纯 Go（CGO_ENABLED=0）在任意宿主上都可产出全部目标。
var crossTargets = [][2]string{
	{"windows", "amd64"}, {"windows", "386"}, {"windows", "arm64"},
	{"linux", "amd64"}, {"linux", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
}

// guiTargets 各宿主可产出的 GUI 目标（GOARCH 口径；**键 = 构建宿主 GOOS**）。
// electron-builder 的硬约束：
//   - macOS 产物只能在 macOS 宿主构建（Windows/Linux 宿主无法交叉出 darwin 包）；
//   - Windows 与 Linux 产物都可在 Windows 宿主构建（linux --dir 交叉实测可行，2026-10-04；
//     linux 宿主同样可出 linux 包）；
//   - linux GUI 形态 = 免安装 zip（AppImage/deb 与 linux 升级链路见需求设计 Q1/C，暂不产出）。
var guiTargets = map[string][]string{
	"windows": {"windows/amd64", "windows/386", "linux/amd64", "linux/arm64"},
	"darwin":  {"darwin/arm64"},
	"linux":   {"linux/amd64", "linux/arm64"},
}

// bundleDirNames GUI 包内捆绑三端的目录名（打包布局契约，见 md/打包与路径方案.md 第四节）。
var bundleDirNames = map[string]string{
	CompController: "Controller",
	CompScanner:    "ScanNode",
	CompAiAgent:    "AiAgent",
}

// componentAvailability 组件可用性（repoRoot 内工程目录是否存在）。main 启动时探测一次。
// 开源仓库可能不含全部组件（2026-11-18 用户需求：开源代码不带 TestSecController）——
// 缺失组件**整体跳过**：不进 Go 矩阵、不进 GUI 捆绑、布局校验随之放宽；
// GUI 缺组件时只打 GUI 自己，不再硬性要求三端齐备。
var componentAvailability = map[string]bool{}

// initComponentAvailability 按工程目录存在性探测各组件可用性，返回缺失组件名列表。
func initComponentAvailability(repoRoot string) []string {
	var missing []string
	for _, c := range goComponents {
		ok := dirExists(filepath.Join(repoRoot, c.Dir))
		componentAvailability[c.Name] = ok
		if !ok {
			missing = append(missing, c.Name)
		}
	}
	return missing
}

// availableGoComponents 当前仓库实际可构建的组件（工程目录存在的子集，保持原顺序）。
func availableGoComponents() []goComponent {
	var out []goComponent
	for _, c := range goComponents {
		if componentAvailability[c.Name] {
			out = append(out, c)
		}
	}
	return out
}

func exeName(base, goos string) string {
	if goos == "windows" {
		return base + ".exe"
	}
	return base
}

func targetID(component, goos, arch, form string) string {
	return component + "/" + goos + "/" + arch + "/" + form
}

// matchTarget 判断某目标是否被 --targets 过滤器选中。
//
// 匹配口径（2026-11-06 修正，见 README「目标过滤」）：
//   - 空过滤器 = 全选；
//   - 过滤器与目标 ID 都按 "/" 拆段，过滤器必须是目标 ID 的**连续子段**；
//     即"段级前缀 + 段级包含"，例如：
//       windows/amd64      → controller/windows/amd64/binary、gui/windows/amd64
//       gui/windows/amd64  → gui/windows/amd64
//       controller         → controller/{windows,linux,darwin}/.../binary
//
// 旧实现只做字符串前缀匹配，`--targets windows/amd64` 谁都匹配不上
// （Go 目标 ID 以组件名开头、GUI 目标以 gui/ 开头），却照样打印"构建完成"、
// 产出零文件 —— 用户实机报障，见 CLAUDE.md 3.986。
func matchTarget(filter []string, id string) bool {
	if len(filter) == 0 {
		return true
	}
	idSegs := strings.Split(id, "/")
	for _, f := range filter {
		if f == "" {
			continue
		}
		if matchTargetSegments(idSegs, strings.Split(f, "/")) {
			return true
		}
	}
	return false
}

// matchTargetSegments 判断 sub 是否为 id 的连续子段（sub 为空或超长 = 不命中）。
func matchTargetSegments(id, sub []string) bool {
	if len(sub) == 0 || len(sub) > len(id) {
		return false
	}
	for i := 0; i+len(sub) <= len(id); i++ {
		matched := true
		for j := range sub {
			if id[i+j] != sub[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// allGuiTargetIDs 全体 GUI 目标（含其它宿主可产出项），口径 "gui/<os>/<arch>"。
// 用于过滤器语义（是否要求 GUI）与"本宿主能否产出"校验。形态
// （portable/installer）不参与过滤：windows 目标一轮同时产出两种形态。
func allGuiTargetIDs() []string {
	seen := make(map[string]bool)
	var ids []string
	for _, targets := range guiTargets {
		for _, t := range targets {
			id := CompGui + "/" + t
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// knownTargetIDs 全部可点名的目标 ID：Go 矩阵（三端+更新器 × 全平台）+ 全体 GUI 目标。
func knownTargetIDs() []string {
	var ids []string
	for _, ga := range crossTargets {
		for _, c := range goComponents {
			ids = append(ids, targetID(c.Name, ga[0], ga[1], "binary"))
		}
	}
	return append(ids, allGuiTargetIDs()...)
}

// unmatchedFilters 返回未命中任何已知目标的过滤器项（2026-11-06）。
// 把"目标写错 → 零产物静默成功"变成硬错误（此前 --targets windows/amd64 即此坑）。
func unmatchedFilters(filter []string) []string {
	if len(filter) == 0 {
		return nil
	}
	ids := knownTargetIDs()
	var bad []string
	for _, f := range filter {
		hit := false
		for _, id := range ids {
			if matchTarget([]string{f}, id) {
				hit = true
				break
			}
		}
		if !hit {
			bad = append(bad, f)
		}
	}
	return bad
}

// guiPrereqTargets GUI 目标（gui/<os>/<arch>）依赖的三端 + 更新器 Go 目标 ID。
// GUI 包内 components-stage 直接取本轮 Go 产物，缺一个 stageComponents 就失败
// （2026-11-18 起：仓库未包含的组件不产生前置目标——开源版 GUI 只捆绑存在的组件）。
func guiPrereqTargets(guiID string) []string {
	parts := strings.Split(guiID, "/")
	if len(parts) != 3 {
		return nil
	}
	out := make([]string, 0, len(goComponents))
	for _, c := range availableGoComponents() {
		out = append(out, targetID(c.Name, parts[1], parts[2], "binary"))
	}
	return out
}

// augmentWithGUIPrereqs 把被点名的 GUI 目标的三端/更新器前置目标并入过滤器
// （2026-11-06）。此前 --targets gui/windows/amd64 会在 stageComponents 报
// "三端产物缺失（先跑 Go 矩阵再打 GUI）"，快速验证场景被迫手写 5 个目标。
// 只对本宿主可产出的 GUI 目标补齐，避免为不能产出的目标白跑 Go 构建。
func augmentWithGUIPrereqs(filter []string, hostGOOS string) []string {
	if len(filter) == 0 {
		return filter
	}
	hostGUI := make(map[string]bool, len(guiTargets[hostGOOS]))
	for _, t := range guiTargets[hostGOOS] {
		hostGUI[CompGui+"/"+t] = true
	}
	seen := make(map[string]bool, len(filter))
	for _, f := range filter {
		seen[f] = true
	}
	out := append([]string(nil), filter...)
	for _, id := range allGuiTargetIDs() {
		if !hostGUI[id] || !matchTarget(filter, id) {
			continue
		}
		for _, pre := range guiPrereqTargets(id) {
			if seen[pre] {
				continue
			}
			seen[pre] = true
			out = append(out, pre)
		}
	}
	return out
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}
