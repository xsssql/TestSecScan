package main

// matrix_test.go —— 构建工具契约单测（2026-10-03）
//
// 这里的断言大多是**对外契约**：产物布局、版本号规则、manifest schema、NSIS 归档口径。
// 改动任何断言前先确认升级链路（清单生成 / GUI 校验 / 更新器）不受影响。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMain 组件可用性默认全齐（完整仓库口径）。单测大多断言"完整仓库"的对外契约；
// 开源裁剪路径由 TestComponentAvailabilityTrimming 单独覆盖。
func TestMain(m *testing.M) {
	initComponentAvailability("..")
	os.Exit(m.Run())
}

// TestComponentAvailabilityTrimming 开源裁剪口径（2026-11-18）：仓库缺组件工程目录时，
// 该组件不进可用集合 → 不产生 GUI 前置目标（GUI 只捆绑存在的组件）。
func TestComponentAvailabilityTrimming(t *testing.T) {
	emptyRoot := t.TempDir()
	missing := initComponentAvailability(emptyRoot)
	if len(missing) != len(goComponents) {
		t.Fatalf("空仓库应报告全部组件缺失，实际缺失: %v", missing)
	}
	if got := availableGoComponents(); len(got) != 0 {
		t.Fatalf("空仓库不应有可用组件，实际: %d", len(got))
	}
	if got := guiPrereqTargets("gui/windows/amd64"); len(got) != 0 {
		t.Fatalf("空仓库 GUI 不应产生前置目标，实际: %v", got)
	}
	if extra, err := extraFilesOverrideArgs("windows"); err != nil || extra == nil {
		t.Fatalf("缺组件时应生成 extraFiles 覆盖项（err=%v, extra=%v）", err, extra)
	}
	// 恢复完整仓库口径，避免影响其他用例（TestMain 初始化的是真实仓库根）
	initComponentAvailability("..")
}

func TestVersionRegex(t *testing.T) {
	for _, ok := range []string{"1.3.0", "0.0.1", "10.20.30"} {
		if !versionRe.MatchString(ok) {
			t.Fatalf("%q 应通过版本校验", ok)
		}
	}
	for _, bad := range []string{"", "1.3", "v1.3.0", "1.3.0-rc.1", "1.3.0.0", " 1.3.0"} {
		if versionRe.MatchString(bad) {
			t.Fatalf("%q 应被版本校验拒绝", bad)
		}
	}
}

func TestMatchTarget(t *testing.T) {
	if !matchTarget(nil, "gui/windows/amd64/portable") {
		t.Fatal("空过滤器应全选")
	}
	filter := []string{"gui/windows/amd64"}
	if !matchTarget(filter, "gui/windows/amd64/portable") {
		t.Fatal("前缀应命中")
	}
	if matchTarget(filter, "gui/windows/386/portable") {
		t.Fatal("不同架构不应命中")
	}
}

// TestMatchTargetPlatformSegment —— 平台式过滤（2026-11-06 用户报障回归）。
//
// 旧实现只做字符串前缀匹配：目标 ID 以组件名（controller/…）或 gui/ 开头，
// 于是 `--targets windows/amd64` 谁都匹配不上，构建零产物却打印"构建完成"。
// 新口径 = 段级连续子段匹配，平台过滤必须同时命中三端/更新器与 GUI。
func TestMatchTargetPlatformSegment(t *testing.T) {
	cases := []struct {
		filter string
		id     string
		want   bool
	}{
		{"windows/amd64", "controller/windows/amd64/binary", true},
		{"windows/amd64", "scanner/windows/amd64/binary", true},
		{"windows/amd64", "updater/windows/amd64/binary", true},
		{"windows/amd64", "gui/windows/amd64", true},
		{"windows/amd64", "gui/windows/386", false},
		{"windows/amd64", "controller/linux/amd64/binary", false},
		{"amd64", "aiagent/darwin/amd64/binary", true},
		{"gui", "gui/windows/amd64", true},
		{"gui/windows", "gui/windows/amd64", true},
		{"controller", "gui/windows/amd64", false},
		{"window", "controller/windows/amd64/binary", false}, // 段必须完整匹配
	}
	for _, c := range cases {
		if got := matchTarget([]string{c.filter}, c.id); got != c.want {
			t.Fatalf("matchTarget(%q, %q) = %v，期望 %v", c.filter, c.id, got, c.want)
		}
	}
}

// TestFilterWantsGUIPlatform —— 平台过滤必须触发 GUI（旧版只认 gui/ 前缀，
// 平台过滤会静默跳过 GUI）。
func TestFilterWantsGUIPlatform(t *testing.T) {
	if !filterWantsGUI([]string{"windows/amd64"}) {
		t.Fatal("windows/amd64 命中 gui/windows/amd64，应产出 GUI")
	}
	if !filterWantsGUI([]string{"darwin/arm64"}) {
		t.Fatal("darwin/arm64 命中 gui/darwin/arm64（目标存在，只是本宿主产不出）")
	}
	if filterWantsGUI([]string{"scanner/linux/arm64"}) {
		t.Fatal("只点名扫描节点不应产出 GUI")
	}
}

// TestUnmatchedFilters —— 写错目标必须被识别为硬错误（禁止静默零产物）。
func TestUnmatchedFilters(t *testing.T) {
	if bad := unmatchedFilters(nil); len(bad) != 0 {
		t.Fatalf("空过滤器应全选，实际被拒: %v", bad)
	}
	if bad := unmatchedFilters([]string{"windows/amd64"}); len(bad) != 0 {
		t.Fatalf("windows/amd64 应命中，实际被拒: %v", bad)
	}
	for _, f := range []string{"windows/amd65", "window", "nonsense"} {
		if bad := unmatchedFilters([]string{"controller", f}); len(bad) != 1 || bad[0] != f {
			t.Fatalf("%q 应被识别为未命中，实际: %v", f, bad)
		}
	}
}

// TestAugmentWithGUIPrereqs —— 点名 GUI 时自动补齐该平台三端+更新器前置目标
// （否则 stageComponents 必报"三端产物缺失（先跑 Go 矩阵再打 GUI）"）。
func TestAugmentWithGUIPrereqs(t *testing.T) {
	got := augmentWithGUIPrereqs([]string{"gui/windows/amd64"}, "windows")
	if len(got) != 5 {
		t.Fatalf("应补齐 4 个 Go 前置目标，实际: %v", got)
	}
	present := map[string]bool{}
	for _, f := range got {
		present[f] = true
	}
	for _, want := range []string{
		"controller/windows/amd64/binary", "scanner/windows/amd64/binary",
		"aiagent/windows/amd64/binary", "updater/windows/amd64/binary",
	} {
		if !present[want] {
			t.Fatalf("缺少 GUI 前置目标 %s，实际: %v", want, got)
		}
	}
	// 前置目标已命中时不重复追加（windows/amd64 本就覆盖三端）
	got = augmentWithGUIPrereqs([]string{"windows/amd64"}, "windows")
	if len(got) != 5 {
		t.Fatalf("补齐后应仍为 5 项（无重复），实际: %v", got)
	}
	// 本宿主产不出的 GUI 目标不补前置（避免白跑 Go 构建）
	if got := augmentWithGUIPrereqs([]string{"gui/windows/amd64"}, "darwin"); len(got) != 1 {
		t.Fatalf("darwin 宿主不应为 windows GUI 补前置，实际: %v", got)
	}
	// 空过滤器 = 全量，保持原样
	if got := augmentWithGUIPrereqs(nil, "windows"); len(got) != 0 {
		t.Fatalf("空过滤器应保持空，实际: %v", got)
	}
}

// filterWantsGUI 语义钉死（两版过滤 bug 均栽在这里：空过滤器曾判 false、
// stringsHasPrefix 参数序曾写反导致 --targets gui/... 反而跳过 GUI）
func TestFilterWantsGUI(t *testing.T) {
	if !filterWantsGUI(nil) {
		t.Fatal("无过滤 = 全量，应含 GUI")
	}
	if !filterWantsGUI([]string{"gui/windows/amd64"}) {
		t.Fatal("点名 GUI 目标应产出 GUI")
	}
	if filterWantsGUI([]string{"controller"}) {
		t.Fatal("只点名 go 组件不应产出 GUI")
	}
	if !filterWantsGUI([]string{"controller", "gui/windows/amd64"}) {
		t.Fatal("混合过滤器点名了 GUI，应产出 GUI")
	}
}

func TestExeNameAndTargetID(t *testing.T) {
	if got := exeName("TestSecScanUpdater", "windows"); got != "TestSecScanUpdater.exe" {
		t.Fatalf("windows 可执行名错误: %q", got)
	}
	if got := exeName("TestSecScanUpdater", "linux"); got != "TestSecScanUpdater" {
		t.Fatalf("linux 可执行名错误: %q", got)
	}
	if got := targetID("gui", "windows", "amd64", "portable"); got != "gui/windows/amd64/portable" {
		t.Fatalf("目标 ID 口径错误: %q", got)
	}
}

// 捆绑清单：写读往返 + 字段校验（GUI 侧释放逻辑将镜像本 schema）
func TestBundleManifestRoundtrip(t *testing.T) {
	dir := t.TempDir()
	entries := []bundleEntry{{
		Name: CompController, Dir: "Controller", File: "Controller/TestSecController.exe",
		Version: "1.4.0", Sha256: strings.Repeat("a", 64), Size: 123,
	}}
	if err := writeBundleManifest(dir, "1.4.0", "windows", "amd64", entries); err != nil {
		t.Fatal(err)
	}
	m, err := readBundleManifest(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Schema != bundleSchemaV1 || m.GuiVersion != "1.4.0" || len(m.Components) != 1 ||
		m.Components[0].Name != CompController {
		t.Fatalf("清单往返不一致: %+v", m)
	}

	// 坏条目必须被拒绝（sha256 长度错）
	bad := []bundleEntry{{
		Name: CompController, Dir: "Controller", File: "x", Version: "1", Sha256: "zz", Size: 1,
	}}
	if err := writeBundleManifest(dir, "1.4.0", "windows", "amd64", bad); err != nil {
		t.Fatal(err)
	}
	if _, err := readBundleManifest(filepath.Join(dir, "manifest.json")); err == nil {
		t.Fatal("损坏条目应被拒绝")
	}
}

// NSIS 归档：按架构归位 + 只认本轮产物（mtime 晚于 start）
func TestArchiveNSISArtifacts(t *testing.T) {
	guiDir := t.TempDir()
	distDir := filepath.Join(guiDir, builderOutDir)
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now().Add(-time.Minute)
	files := map[string]string{
		"TestSecScan-1.4.0-x64-setup.exe":  "amd64",
		"TestSecScan-1.4.0-ia32-setup.exe": "386",
	}
	for name := range files {
		if err := os.WriteFile(filepath.Join(distDir, name), []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 上一轮的历史产物（mtime 早于 start）不应被归档
	old := filepath.Join(distDir, "TestSecScan-0.9.0-x64-setup.exe")
	if err := os.WriteFile(old, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old, start.Add(-time.Hour), start.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	outRoot := t.TempDir()
	if err := archiveNSISArtifacts(guiDir, outRoot, "1.4.0", "amd64", start); err != nil {
		t.Fatal(err)
	}
	got := filepath.Join(outRoot, "gui", "windows", "amd64", "installer", "TestSecScan-1.4.0-x64-setup.exe")
	if !fileExists(got) {
		t.Fatalf("amd64 安装包未归位: %s", got)
	}
	if _, err := os.Stat(got + ".sha256.txt"); err != nil {
		t.Fatal("缺少伴随校验文件")
	}
	wrong := filepath.Join(outRoot, "gui", "windows", "amd64", "installer", "TestSecScan-1.4.0-ia32-setup.exe")
	if fileExists(wrong) {
		t.Fatal("ia32 安装包不应进 amd64 目录（bat 缺陷①回归）")
	}
	if fileExists(filepath.Join(outRoot, "gui", "windows", "amd64", "installer", "TestSecScan-0.9.0-x64-setup.exe")) {
		t.Fatal("历史产物不应被归档")
	}
}

// TestGuiTargetsForOtherHostsSkipsOnlyUnproducible（2026-10-04 修正回归）：
// SKIP 口径 = 全体目标 − 本宿主可产出。Windows 宿主已开放 linux GUI，不得再把
// gui/linux/* 列入 SKIP（实机日志与清单自相矛盾）；darwin 仍必须列。
func TestGuiTargetsForOtherHostsSkipsOnlyUnproducible(t *testing.T) {
	skips := guiTargetsForOtherHosts("windows")
	if len(skips) != 1 || skips[0] != "gui/darwin/arm64" {
		t.Fatalf("Windows 宿主 SKIP 应仅 darwin/arm64，实际: %v", skips)
	}
	for _, s := range skips {
		if stringsHasPrefix(s, "gui/linux/") {
			t.Fatalf("linux GUI 已可在 Windows 宿主产出，不应列入 SKIP: %v", skips)
		}
	}
	// darwin 宿主：应列出 windows 与 linux 的全部 GUI 目标（共 4 个）
	if got := len(guiTargetsForOtherHosts("darwin")); got != 4 {
		t.Fatalf("darwin 宿主 SKIP 应为 4 项（windows×2 + linux×2），实际 %d", got)
	}
}

// TestVerifyLaidOutComponentsLinuxNeedsLauncherAndDesktop —— Linux 解包根必须带启动器与桌面快捷方式。
//
// 由来（2026-10-13 用户需求）：Linux 免安装包原先只有 testsecscan.sh；用户要求再随包带
// testsecscan.desktop（双击即启动的快捷方式）。两者都由 package.json build.linux.extraFiles
// 从 build/linux/ 映射到解包根 —— 少了它们用户机器上的表现是"双击没反应 / 一点就吐核"，
// 属于"构建期能拦就该拦"的一类。
func TestVerifyLaidOutComponentsLinuxNeedsLauncherAndDesktop(t *testing.T) {
	root := t.TempDir()
	// 三端按布局铺好（Linux 无 .exe 后缀）
	for comp, dir := range bundleDirNames {
		base := comp
		switch comp {
		case CompController:
			base = "TestSecController"
		case CompScanner:
			base = "TestSecScanClient"
		case CompAiAgent:
			base = "TestSecScanAiAgent"
		}
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, base), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 更新器也属于安装根契约（2026-11-05）。先放好，本用例专注启动器/桌面项。
	if err := os.WriteFile(filepath.Join(root, "TestSecScanUpdater"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	// ① 缺启动器/桌面项 → 报错，且错误里点名两个文件
	err := verifyLaidOutComponents(root, "linux")
	if err == nil {
		t.Fatal("Linux 解包根缺启动器与桌面项时必须报错")
	}
	if !strings.Contains(err.Error(), "testsecscan.sh") || !strings.Contains(err.Error(), "testsecscan.desktop") {
		t.Fatalf("错误信息要点名缺了哪两个文件，实际: %v", err)
	}

	// ② 补上就通过
	for _, rel := range []string{"testsecscan.sh", "testsecscan.desktop"} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := verifyLaidOutComponents(root, "linux"); err != nil {
		t.Fatalf("补齐后应通过，实际: %v", err)
	}

	// ③ Windows 目标不要求这两个文件（它们只随 linux 包分发）
	if err := verifyLaidOutComponents(root, "windows"); err == nil {
		t.Fatal("windows 目标在缺 .exe 时本来就该报错（本用例前提）")
	}
	winRoot := t.TempDir()
	for comp, dir := range bundleDirNames {
		base := map[string]string{CompController: "TestSecController", CompScanner: "TestSecScanClient", CompAiAgent: "TestSecScanAiAgent"}[comp]
		if err := os.MkdirAll(filepath.Join(winRoot, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(winRoot, dir, base+".exe"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// 更新器同样必须在（2026-11-05：缺它 = 用户点立即升级得到「缺少更新器」）
	if err := os.WriteFile(filepath.Join(winRoot, "TestSecScanUpdater.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyLaidOutComponents(winRoot, "windows"); err != nil {
		t.Fatalf("windows 目标不该要求 linux 的启动器/桌面项，实际: %v", err)
	}
}

// TestVerifyLaidOutComponentsRequiresUpdater —— 安装根缺独立更新器必须构建期失败。
// 2026-11-05 用户报障：NSIS 安装版没有打包更新器，面板显示「缺少更新器」。
func TestVerifyLaidOutComponentsRequiresUpdater(t *testing.T) {
	root := t.TempDir()
	for comp, dir := range bundleDirNames {
		base := map[string]string{CompController: "TestSecController", CompScanner: "TestSecScanClient", CompAiAgent: "TestSecScanAiAgent"}[comp]
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, base+".exe"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := verifyLaidOutComponents(root, "windows")
	if err == nil || !strings.Contains(err.Error(), "TestSecScanUpdater.exe") {
		t.Fatalf("缺更新器时必须报错并点名文件，实际: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "TestSecScanUpdater.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyLaidOutComponents(root, "windows"); err != nil {
		t.Fatalf("补上更新器后应通过，实际: %v", err)
	}
}

// TestGuiPackageJsonBundlesUpdaterEverywhere —— 三种 GUI 形态都必须随包带独立更新器。
//
// 2026-11-05 用户报障：NSIS 安装版没有把 TestSecScanUpdater.exe 打进安装根，
// 面板「独立更新器」显示「缺少更新器」。TestSecBuild 现将更新器装进 components-stage，
// 由 package.json 的 win/linux/mac.extraFiles 映射到安装根；这里把该映射钉死。
func TestGuiPackageJsonBundlesUpdaterEverywhere(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "TestSecScanGui", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	type fileSet struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	var cfg struct {
		Build struct {
			Win   struct{ ExtraFiles []fileSet `json:"extraFiles"` } `json:"win"`
			Linux struct{ ExtraFiles []fileSet `json:"extraFiles"` } `json:"linux"`
			Mac   struct{ ExtraFiles []fileSet `json:"extraFiles"` } `json:"mac"`
		} `json:"build"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		sets []fileSet
		want string
	}{
		{"windows", cfg.Build.Win.ExtraFiles, "TestSecScanUpdater.exe"},
		{"linux", cfg.Build.Linux.ExtraFiles, "TestSecScanUpdater"},
		{"mac", cfg.Build.Mac.ExtraFiles, "MacOS/TestSecScanUpdater"},
	}
	for _, c := range cases {
		found := false
		for _, f := range c.sets {
			if strings.HasSuffix(filepath.ToSlash(f.From), "/"+filepath.Base(c.want)) ||
				filepath.Base(f.From) == filepath.Base(c.want) {
				if filepath.ToSlash(f.To) == c.want {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("%s 的 extraFiles 未把更新器映射到 %q（当前: %+v）", c.name, c.want, c.sets)
		}
	}
}
