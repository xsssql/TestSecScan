// TestSecBuild —— TestSecScan 四端发布构建工具（2026-10-03 新增，收编 build-release.bat）
//
// 为什么必须有统一构建工具（而不是各端各自 go build）：
//   自动升级用「本端版本 vs 清单里的目标版本」判断是否升级。若四端版本号各自手改，
//   必然出现"某端忘了改 → 该端永不升级 / 升到错误版本"。本工具把同一个 VERSION 注入
//   全部产物（版本治理见 md/打包与分发需求设计.md A3）。
//
// 与 bat 的差异（收编时修正的两个缺陷，见同文档 A6）：
//   1. NSIS 安装包按架构归位（bat 把 x64/ia32 的 Setup 全塞进 amd64/installer）；
//   2. GUI 产物版本经 -c.extraMetadata.version 注入（bat 时代恒为 package.json 的 1.0.0）；
//      另补放 TestSecScanUpdater.exe 进免安装包（copyFile.js 从未做过这件事）。
//
// 用法（任意宿主、任意目录，路径无关）：
//   go run ./TestSecBuild --version 1.4.0 [--skip-gui] [--targets windows/amd64] [--out D:\x] [--list]
//
// 目标过滤（2026-11-06 修正）：过滤器按 "/" 拆段，是目标 ID 的连续子段即命中 ——
//   --targets windows/amd64      该平台全部（三端+更新器 binary + GUI 安装版/免安装版）
//   --targets gui/windows/amd64  只出 GUI（自动补齐该平台三端+更新器前置目标）
//   --targets controller         只出控制器全平台
// 未命中任何已知目标的过滤项直接报错退出（旧版静默零产物）。
//
// 宿主分工（需求 A7）：
//   windows 宿主 → Go 全矩阵 + windows GUI（双形态双架构）
//   darwin  宿主 → Go 全矩阵 + darwin GUI（未签名 zip）
//   不可产出目标显式列入 SKIP 汇总，禁止静默漏产。

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// failErr 致命错误输出（2026-11-19）：**同时写 stdout 与 stderr**。实测事故：部分运行器
// （IDE 任务面板/bat 重定向）只回显 stdout，错误只写 stderr 时用户看到的就是
// "退出代码为 1" 但没有任何提示——误导成"工具没提示就挂了"。
func failErr(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stdout, msg)
	fmt.Fprintln(os.Stderr, msg)
}

func main() {
	version := flag.String("version", "", "发布版本号（x.y.z，注入全部产物并参与升级判断）")
	skipGUI := flag.Bool("skip-gui", false, "只构建三端与更新器（快速验证）")
	targets := flag.String("targets", "", "逗号分隔的目标过滤（段级子串匹配，如 windows/amd64 或 gui/windows/amd64）")
	outDir := flag.String("out", "", "产物根目录（默认 <仓库根>/release）")
	listOnly := flag.Bool("list", false, "只打印本轮将构建的目标（含自动补齐的 GUI 前置三端），不实际构建")
	flag.Parse()

	if !versionRe.MatchString(*version) {
		failErr("[错误] 版本号格式不合法: %q（应为 x.y.z，如 1.4.0）", *version)
		os.Exit(1)
	}

	cwd, err := os.Getwd()
	if err != nil {
		failErr("[错误] 无法获取工作目录: %v", err)
		os.Exit(1)
	}
	repoRoot, err := findRepoRoot(cwd)
	if err != nil {
		failErr("[错误] %v", err)
		os.Exit(1)
	}
	outRoot := *outDir
	if outRoot == "" {
		outRoot = filepath.Join(repoRoot, "release", *version)
	} else if abs, err := filepath.Abs(outRoot); err == nil {
		// --out 归一化成**绝对路径**（2026-10-13 实测坑）：组件构建用 `go build -o <out>`
		// 且把 `cmd.Dir` 设到各自工程目录，于是相对 out 会被解析成"组件目录/out/..." ——
		// 父目录不存在时 go 报 `open out\...\binary\X: The system cannot find the file specified`
		// （看着像产物缺失，其实是**相对路径基准不对**）。默认 out 本就是绝对路径，
		// 只有手敲 `--out out/x` 才会踩到；统一成绝对后对默认路径行为零影响。
		outRoot = abs
	}

	hostGOOS := runtime.GOOS

	// 组件可用性探测（2026-11-18）：开源仓库可能不含全部组件（如 TestSecController）——
	// 缺失组件整体跳过：不进 Go 矩阵、不进 GUI 捆绑、布局校验随之放宽；GUI 只打 GUI 自己。
	missingComps := initComponentAvailability(repoRoot)
	if len(missingComps) > 0 {
		fmt.Println("仓库未包含的组件（相关目标将自动跳过）:")
		for _, c := range goComponents {
			if !componentAvailability[c.Name] {
				fmt.Printf("  - %s（缺目录 %s）\n", c.Name, c.Dir)
			}
		}
	}

	// 过滤器归一化：转小写（目标 ID 全小写）+ 拆分 + 去空白与首尾 "/"；全空 = 不过滤
	// （不能把 [""] 当成有效过滤器，否则空 --targets 会把整个矩阵筛没 —— 首跑实机踩过）
	filter := []string{}
	for _, f := range strings.Split(*targets, ",") {
		if f = strings.Trim(strings.ToLower(strings.TrimSpace(f)), "/"); f != "" {
			filter = append(filter, f)
		}
	}

	// 过滤器必须命中已知目标（2026-11-06）：旧 matchTarget 只做字符串前缀匹配，
	// `--targets windows/amd64` 谁都匹配不上（Go 目标 ID 以组件名开头、GUI 以 gui/ 开头），
	// 却照样打印"构建完成"、产出零文件。这里把"目标写错"变成硬错误。
	if bad := unmatchedFilters(filter); len(bad) > 0 {
		failErr("[错误] --targets 未命中任何目标: %s", strings.Join(bad, ", "))
		fmt.Println(`  目标口径: <组件>/<os>/<arch>[/<form>] 或 gui/<os>/<arch>（按 "/" 拆段，连续子段即命中）`)
		fmt.Println("  示例: windows/amd64（该平台全部组件 + GUI 两形态）、gui/windows/amd64、controller、scanner/linux/arm64")
		fmt.Println("  不带 --targets = 全量构建；不确定时先加 --list 查看本轮目标。")
		os.Exit(1)
	}

	wantGUI := !*skipGUI && filterWantsGUI(filter)
	displayFilter := append([]string(nil), filter...)
	if wantGUI {
		// 显式点名 gui/... 但本宿主产不出 → 硬失败（沿用原语义，禁止静默漏产）。
		// 平台式过滤（如 Windows 宿主上的 darwin/arm64）不硬失败：Go 二进制照常交叉编译，
		// 不可产出的 GUI 目标进 SKIP 汇总。
		for _, f := range filter {
			if !stringsHasPrefix(f, "gui/") {
				continue
			}
			producible := false
			for _, t := range guiTargets[hostGOOS] {
				if matchTarget([]string{f}, CompGui+"/"+t) {
					producible = true
					break
				}
			}
			if !producible {
				failErr("[错误] 本宿主(%s)无法产出 GUI 目标: %s（请在对应宿主构建）", hostGOOS, f)
				os.Exit(1)
			}
		}
		// GUI 包内的三端/更新器来自本轮 Go 产物：点名 GUI 时自动补齐前置目标，
		// 这样 `--targets gui/windows/amd64` 一条命令即可跑通（旧版必报"三端产物缺失"）。
		filter = augmentWithGUIPrereqs(filter, hostGOOS)
	}

	fmt.Println("============================================================")
	fmt.Printf("TestSecScan 发布构建  版本 %s\n宿主: %s  仓库根: %s\n产物: %s\n", *version, hostGOOS, repoRoot, outRoot)
	// 只有"用户原过滤器未覆盖"的补齐项才在标题里标注，避免平台过滤（windows/amd64）
	// 因为等价的完整 ID 补齐而误显示"自动补齐"。
	autoPrereq := false
	for _, f := range filter[len(displayFilter):] {
		if !matchTarget(displayFilter, f) {
			autoPrereq = true
			break
		}
	}
	if len(filter) == 0 {
		fmt.Println("目标: 全量（未指定 --targets）")
	} else if autoPrereq {
		fmt.Println("目标过滤:", strings.Join(displayFilter, ", "), "（自动补齐 GUI 前置三端/更新器）")
	} else {
		fmt.Println("目标过滤:", strings.Join(displayFilter, ", "))
	}
	fmt.Println("============================================================")

	if *listOnly {
		printSelectedTargets(filter, hostGOOS, *skipGUI)
		return
	}

	skipList := []string{}
	fail := false

	// ① 纯 Go 矩阵（三端 + 更新器；任意宿主全量可产）
	for _, goosArch := range crossTargets {
		goos, arch := goosArch[0], goosArch[1]
		for _, c := range goComponents {
			id := targetID(c.Name, goos, arch, "binary")
			if !matchTarget(filter, id) {
				continue
			}
			if !componentAvailability[c.Name] {
				skipList = append(skipList, id+"（仓库未包含 "+c.Dir+"，开源版自动跳过）")
				continue
			}
			bin, err := buildGoComponent(repoRoot, outRoot, *version, c, goos, arch)
			if err != nil {
				failErr("[错误] %v", err)
				fail = true
				continue
			}
			fmt.Println("  [go ]", bin)
		}
	}
	if fail {
		os.Exit(1)
	}
	fmt.Println("  三端与更新器构建完成")

	// ② GUI（按宿主能力）
	// 过滤语义：无过滤 = 全量（含 GUI）；点名 go 组件 = 只出点名项；
	// 点名 gui/xxx 但本宿主不可产 = 构建前已报错退出（禁止静默漏产）。
	// 历史 bug：空过滤器被 anyMatchGUI 判成 false（静默跳过 GUI）、
	// stringsHasPrefix 参数序写反导致 --targets gui/... 不生效 —— 均有单测钉死。
	if wantGUI {
		hostTargets := guiTargets[hostGOOS]
		// 清空 electron-builder 输出目录（构建中间物）：保证每个产物只含**本轮**内容。
		// 为什么必须做：该目录是 electron-builder 的复用工作区，上一轮的残留（例如曾经
		// 打进包的 GuiConfig/plugins）会被随后的 pack-portable / NSIS 原样再打一遍——
		// "改了剥离规则但包没瘦"这类问题就出在这里（2026-10-04）。
		if err := os.RemoveAll(filepath.Join(repoRoot, "TestSecScanGui", builderOutDir)); err != nil {
			failErr("[错误] 清理构建中间目录失败: %v", err)
			os.Exit(1)
		}
		if len(hostTargets) == 0 {
			skipList = append(skipList, "gui/*（宿主 "+hostGOOS+" 未开放 GUI 目标，见需求设计 Q1）")
		} else {
			if err := buildVite(filepath.Join(repoRoot, "TestSecScanGui")); err != nil {
				failErr("[错误] vite build 失败: %v", err)
				os.Exit(1)
			}
			for _, t := range hostTargets {
				parts := strings.Split(t, "/")
				if !matchTarget(filter, CompGui+"/"+parts[0]+"/"+parts[1]) {
					continue
				}
				if err := buildGUIForTarget(repoRoot, outRoot, *version, parts[0], parts[1]); err != nil {
					failErr("[错误] GUI 构建失败: %v", err)
					os.Exit(1)
				}
				fmt.Printf("  [gui] %s 完成\n", t)
			}
		}
	}

	// ③ 显式 SKIP 汇总（不可产出的目标必须让人看见，禁止静默漏产）
	for _, t := range guiTargetsForOtherHosts(hostGOOS) {
		if matchTarget(filter, t) {
			skipList = append(skipList, t+"（需在对应宿主构建）")
		}
	}
	if *skipGUI {
		for _, t := range guiTargets[hostGOOS] {
			if matchTarget(filter, CompGui+"/"+t) {
				skipList = append(skipList, CompGui+"/"+t+"（--skip-gui 显式跳过）")
			}
		}
	}

	fmt.Println("============================================================")
	fmt.Println("构建完成，产物目录:", outRoot)
	fmt.Println("下一步（发布，见 md/打包与分发需求设计.md D4）:")
	fmt.Println("  1. 登录升级服务后台 → 升级管理，按 release/<版本>/<组件>/<os>/<arch>/<form> 逐个上传；")
	fmt.Println("     每个产物旁有 .sha256.txt，上传后把校验值填进表单。")
	fmt.Println("  2. 发布后在「清单预览」确认各组件 latest 已更新，再点「发布」。")
	if len(skipList) > 0 {
		fmt.Println("本轮 SKIP（未产出，需在对应宿主补产）:")
		for _, s := range skipList {
			fmt.Println("  -", s)
		}
	}
	fmt.Println("============================================================")
}

// filterWantsGUI 过滤器是否要求产出 GUI：无过滤 = 全量含 GUI（true）；
// 命中任一 GUI 目标 = true；只点名 go 组件 = false。
// 2026-11-06 起改用与 matchTarget 同一套段级匹配，因此 `--targets windows/amd64`
// 也会产出 GUI（此前只认 gui/ 前缀，平台过滤会静默跳过 GUI）。
func filterWantsGUI(filter []string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, id := range allGuiTargetIDs() {
		if matchTarget(filter, id) {
			return true
		}
	}
	return false
}

// printSelectedTargets --list 的输出：只列目标，不构建。
// GUI 前置三端已由 augmentWithGUIPrereqs 并入 filter，因此这里看到的就是真实构建集合。
func printSelectedTargets(filter []string, hostGOOS string, skipGUI bool) {
	fmt.Println("本轮目标（--list，不实际构建）:")
	n := 0
	hostGUI := make(map[string]bool, len(guiTargets[hostGOOS]))
	for _, t := range guiTargets[hostGOOS] {
		hostGUI[CompGui+"/"+t] = true
	}
	for _, goosArch := range crossTargets {
		for _, c := range goComponents {
			id := targetID(c.Name, goosArch[0], goosArch[1], "binary")
			if !matchTarget(filter, id) {
				continue
			}
			if !componentAvailability[c.Name] {
				fmt.Println("  [skip]", id, "（仓库未包含 "+c.Dir+"，自动跳过）")
				continue
			}
			fmt.Println("  [go ]", id)
			n++
		}
	}
	for _, id := range allGuiTargetIDs() {
		if !matchTarget(filter, id) {
			continue
		}
		switch {
		case !hostGUI[id]:
			fmt.Println("  [skip]", id, "（本宿主无法产出，需在对应宿主构建）")
		case skipGUI:
			fmt.Println("  [skip]", id, "（--skip-gui 显式跳过）")
		default:
			fmt.Println("  [gui ]", id, "（"+guiForms(id)+"）")
			n++
		}
	}
	fmt.Printf("共 %d 个构建目标（SKIP 不计入）\n", n)
}

// guiForms GUI 目标本轮产出的形态描述（与 buildGUIForTarget 分支对齐）。
func guiForms(guiID string) string {
	if stringsHasPrefix(guiID, CompGui+"/windows/") {
		return "portable + installer"
	}
	return "portable"
}

// guiTargetsForOtherHosts 本宿主**产不出**的 GUI 目标（用于 SKIP 汇总）。
//
// 口径 = 全体目标 − 本宿主可产出目标（2026-10-04 修正）：此前按"其它宿主的目标"取，
// 在 Windows 宿主开放 linux GUI（3.453）后仍把 gui/linux/* 列入 SKIP，与实际产物矛盾
// （实机：日志显示 linux 两个包已产出，SKIP 清单却仍列它们"需在对应宿主构建"）。
func guiTargetsForOtherHosts(hostGOOS string) []string {
	producible := make(map[string]bool)
	for _, t := range guiTargets[hostGOOS] {
		producible[t] = true
	}
	seen := make(map[string]bool)
	var out []string
	for _, targets := range guiTargets {
		for _, t := range targets {
			if producible[t] || seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, "gui/"+t)
		}
	}
	sort.Strings(out)
	return out
}
