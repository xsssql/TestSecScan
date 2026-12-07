// guibuild.go —— GUI 打包编排（2026-10-03 新增，收编 build-release.bat 步骤②③）
//
// 单架构一轮的流程（**刻意不用一次 --x64 --ia32 同时出两包**：那样 extraResources 只能装
// 一个架构的三端，必然出现架构错配）：
//
//	① vite build（一次，架构无关）
//	② 按架构把三端二进制 + manifest.json 装进 TestSecScanGui/components-stage/
//	   （package.json build.extraResources 已把该目录映射进产物 resources/components/）
//	③ electron-builder --win dir / nsis（或 --mac zip），-c.extraMetadata.version 注入版本
//	   —— 修正 bat 缺陷②（产物版本恒为 package.json 的 1.0.0）
//	④ dir 产物根补放 TestSecScanUpdater.exe → pack-portable.mjs 打免安装 zip
//	   （copyFile.js 只拷 GuiConfig，updater 从来没人放进 unpacked —— 本步骤补上）
//	⑤ NSIS 安装包按架构归位 + .sha256.txt（修正 bat 缺陷①：x64/ia32 全塞进 amd64/installer）

package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// stageDirName 构建期暂存目录（GUI 工程内，extraResources 指向它；构建后清理）。
const stageDirName = "components-stage"

// builderOutDir electron-builder 输出目录（与 package.json build.directories.output 对齐）。
// 2026-10-04 从 dist 分离：vite 的 dist 会整个进 asar（files 含 dist/**/*），而 electron-builder
// 的 win-unpacked/setup.exe 等也写在 dist——多目标连续构建时 asar 互相嵌套滚雪球（实机 5GB
// 导致 zip 超 2GiB 写入失败）。分离后 asar 只含渲染层产物。
const builderOutDir = "dist_electron"

// guiStageDirName 脱敏 GuiConfig 的暂存目录（package.json extraResources 从这里取）。
const guiStageDirName = "pkg-stage"

// electronArch GUI 目标 GOARCH → electron-builder 架构名。
var electronArch = map[string]string{
	"amd64": "x64",
	"386":   "ia32",
	"arm64": "arm64",
}

// runTool 在指定目录执行命令，失败时带完整输出报错。
func runTool(dir, name string, args ...string) error {
	return runToolEnv(dir, nil, name, args...)
}

// runToolEnv 同 runTool，可附加环境变量（不改变继承的父环境）。
func runToolEnv(dir string, extraEnv []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s（在 %s）失败: %w", name, strings.Join(args, " "), dir, err)
	}
	return nil
}

// buildVite 前端构建（一次即可，产物与目标架构无关）。
func buildVite(guiDir string) error {
	fmt.Println("  [gui] npx vite build ...")
	if err := runTool(guiDir, "npx", "vite", "build"); err != nil {
		return err
	}
	// 产物哨兵（2026-11-19）：dist/index.html 必须挂载渲染层入口。实测事故：仓库拷贝时
	// 根级 index.html 被 vite-plugin-electron 脚手架占位页顶掉（内容只有一句
	// "An entry file for electron renderer process."），vite 照样构建成功 →
	// electron-builder 照样打包 → 产物启动白屏且整屏只有那句话，全程零报错。
	// 口径注意：**只能校验编译产物里会存留的标记**——`/src/main.ts` 在编译后会被替换成
	// ./assets/index-*.js，不能当哨兵（首版踩过：全量构建在 vite 阶段必然假红）。
	// 这里校验：①挂载点 id="app" ②不含占位文案 ③至少引用一个构建出的 assets JS。
	idx, err := os.ReadFile(filepath.Join(guiDir, "dist", "index.html"))
	if err != nil {
		return fmt.Errorf("vite build 后 dist/index.html 不存在（渲染层入口丢失，检查根级 index.html）: %w", err)
	}
	s := string(idx)
	const placeholderMark = "An entry file for electron renderer process"
	if !strings.Contains(s, `id="app"`) || strings.Contains(s, placeholderMark) || !strings.Contains(s, "./assets/") {
		return fmt.Errorf("dist/index.html 不是有效的渲染层入口（缺 id=\"app\" / 是脚手架占位页 %q / 未引用构建产物）"+
			"—— 根级 index.html 很可能被 vite-plugin-electron 占位页顶掉，请恢复为挂载 #app + /src/main.ts 的真实入口后重试",
			placeholderMark)
	}
	return nil
}

// guiDepsOnce 依赖自愈只跑一次（buildGUIForTarget 按架构逐轮调用，pnpm install 空跑虽快，
// 双架构也无需重复；同一进程内幂等即可，本工具串行构建无并发）。
var guiDepsOnce bool

// ensureGuiDeps 构建 GUI 前的依赖自愈（2026-11-18）：仓库目录不再固定（开发者拉取/拷贝的
// 路径任意），node_modules 可能整体缺失，或 pnpm 的符号链接在目录拷贝时断裂——实测事故：
// pnpm-workspace.yaml 的安全压制把 inflight/picomatch 指到仓库根 vendor/（link:../vendor/*），
// 拷贝仓库时 vendor/inflight 丢失 → glob@7 的 inflight 链接悬空 → electron-builder 打包阶段
// 报 "Cannot find module 'inflight'"。因此每次构建统一自愈：
//  ① vendor/ 压制目录完整性预检（inflight / picomatch 缺失时给出明确指引，而不是等
//     electron-builder 在深处报 MODULE_NOT_FOUND——那两条 link: override 是硬依赖）；
//  ② 本机无 pnpm → 用 npm 全局补装（npm 随 Node 提供，无需预装）；
//  ③ 无条件跑一次 pnpm install：全新目录=正常安装；已有目录=校验并修复断链（无变化时秒级空跑）。
// 同时 package.json 已声明 packageManager=pnpm，双锁文件时代 electron-builder 误判成 npm
// 按扁平布局收集模块的问题一并消除（package-lock.json 已删除，只保留 pnpm-lock.yaml）。
func ensureGuiDeps(repoRoot, guiDir string) error {
	if guiDepsOnce {
		return nil
	}
	// ① vendor 压制目录完整性（pnpm-workspace.yaml overrides 的 link: 指向仓库根 vendor/）
	for _, vend := range []string{"inflight", "picomatch"} {
		if !fileExists(filepath.Join(repoRoot, "vendor", vend, "package.json")) {
			return fmt.Errorf("仓库 vendor/ 目录不完整，缺少 vendor/%s —— pnpm-workspace.yaml 的安全压制 "+
				"inflight/picomatch 用 link:../vendor/* 指向它，目录拷贝/检出时必须带上；"+
				"请从完整仓库补齐 vendor/%s（含 index.js 与 package.json）后重试", vend, vend)
		}
	}
	// ② pnpm 缺失 → npm 全局补装
	if _, err := exec.LookPath("pnpm"); err != nil {
		fmt.Println("  [gui] 未检测到 pnpm，npm 全局安装 pnpm ...")
		if err := runTool(guiDir, "npm", "install", "-g", "pnpm"); err != nil {
			return fmt.Errorf("npm 全局安装 pnpm 失败（请检查网络/registry 配置）: %w", err)
		}
	}
	// ③ 依赖安装/自愈（幂等：已有 node_modules 且锁文件未变时为秒级空跑）。
	// CI=true：无 TTY 场景（TestSecBuild 被 bat/CI 拉起）自动确认 pnpm 的模块目录重建提示；
	// CI 模式下 pnpm 固定 --frozen-lockfile —— 发布构建按 pnpm-lock.yaml 可复现，锁文件与
	// package.json 不同步时直接报错（那应该先在开发目录正常 pnpm install 更新锁文件）。
	fmt.Println("  [gui] pnpm install ...")
	if err := runToolEnv(guiDir, []string{"CI=true"}, "pnpm", "install"); err != nil {
		return fmt.Errorf("pnpm install 失败（GUI 依赖缺失或网络不通）: %w", err)
	}
	guiDepsOnce = true
	return nil
}

// stageComponents 把指定架构的三端二进制 + manifest 装进 staging 目录。
// 三端产物来自本轮已完成的 Go 矩阵输出（outRoot/<组件>/<os>/<arch>/binary/）。
// 2026-11-18 开源裁剪：仓库未包含的组件（componentAvailability=false）直接跳过——
// GUI 只捆绑存在的组件；存在但产物缺失仍硬报错（那是构建顺序问题，不许带病出包）。
func stageComponents(guiDir, outRoot, version, goos, arch string) ([]bundleEntry, error) {
	stageDir := filepath.Join(guiDir, stageDirName)
	if err := os.RemoveAll(stageDir); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return nil, err
	}

	var entries []bundleEntry
	for _, c := range availableGoComponents() {
		dirName, ok := bundleDirNames[c.Name]
		if !ok {
			continue // updater 不进 components/（免安装版经 pack-portable 落 zip 根）
		}
		src := filepath.Join(outRoot, c.Name, goos, arch, "binary", exeName(c.Base, goos))
		if !fileExists(src) {
			return nil, fmt.Errorf("组件产物缺失（先跑 Go 矩阵再打 GUI）: %s", src)
		}
		rel := dirName + "/" + exeName(c.Base, goos)
		dst := filepath.Join(stageDir, dirName, exeName(c.Base, goos))
		if err := copyFile(src, dst); err != nil {
			return nil, err
		}
		hexStr, size, err := sha256File(dst)
		if err != nil {
			return nil, err
		}
		entries = append(entries, bundleEntry{
			Name: c.Name, Dir: dirName, File: rel,
			Version: version, Sha256: hexStr, Size: size,
		})
	}
	// 独立更新器也装进 staging（2026-11-05）：package.json 的 win/linux/mac.extraFiles
	// 从这里把它映射到安装根。此前只在 --dir 产物出来后手工拷一份进 win-unpacked /
	// linux-unpacked，NSIS 安装版重新打包时拿不到它 —— 安装版用户「缺少更新器」只能等
	// 下一版修（实测报障）。放进 staging 后 dir 产物与 NSIS 共用同一 extraFiles 映射。
	// 开源裁剪：仓库未包含更新器时跳过装填，后续拷贝/校验/extraFiles 同步省略。
	if componentAvailability[CompUpdater] {
		updaterName := exeName("TestSecScanUpdater", goos)
		updaterSrc := filepath.Join(outRoot, CompUpdater, goos, arch, "binary", updaterName)
		if !fileExists(updaterSrc) {
			return nil, fmt.Errorf("更新器产物缺失: %s", updaterSrc)
		}
		if err := copyFile(updaterSrc, filepath.Join(stageDir, updaterName)); err != nil {
			return nil, err
		}
	} else {
		fmt.Println("  [gui] 仓库未包含 TestSecScanUpdater，发布包不带独立更新器")
	}
	if err := writeBundleManifest(stageDir, version, goos, arch, entries); err != nil {
		return nil, err
	}
	// 随包携带内置 POC 模板库（2026-10-20，见 pocship.go / CLAUDE.md 3.695）：
	// 自举下线后，发布包必须自己带 `poc/yaml`，否则全新部署的控制器 POC 列表为空、
	// 运维也没有"可拷贝的 poc 目录"。必须在 sanitizeStage **之前**拷（清理是按清单删）。
	repoRootForPoc := filepath.Dir(guiDir)
	if _, err := stagePocYaml(repoRootForPoc, stageDir); err != nil {
		return nil, err
	}
	// 打包前按「暂不打包」清单清理（2026-10-04 用户要求：扫描过滤规则 / 目录字典等
	// 运行态规则文件暂不进发布包）。见 stageexclude.go（`Controller/poc/pathScanTemplate`
	// 仍在此清单里：目录字典由控制器启动时自建，不需要进包）。
	if _, err := sanitizeStage(stageDir); err != nil {
		return nil, err
	}
	return entries, nil
}

// extraFilesOverrideArgs 开源裁剪（2026-11-18）：仓库缺组件/更新器时，package.json 的
// win/linux/mac.extraFiles 仍指向 components-stage 下缺失的源目录 —— electron-builder 对
// 缺失源硬报错（app-builder-lib: "\"...\" does not exist. Seems like a wrong configuration"，
// 已核对 26.15.3 源码）。这里按实际可用组件动态生成 extraFiles 覆盖项（-c.<platform>.extraFiles=<JSON>，
// yargs 对 [/{ 开头的值自动 JSON.parse）；组件齐备时返回 nil，走 package.json 原配置，零行为变化。
func extraFilesOverrideArgs(goos string) ([]string, error) {
	full := componentAvailability[CompUpdater]
	compCount := 0
	for _, c := range availableGoComponents() {
		if _, ok := bundleDirNames[c.Name]; ok {
			compCount++
		}
	}
	if full && compCount == len(bundleDirNames) {
		return nil, nil // 组件齐备：不覆盖
	}

	items := []map[string]any{}
	if goos == "linux" {
		// 与 package.json build.linux.extraFiles 第一项对齐：启动器/桌面快捷方式
		items = append(items, map[string]any{"from": "build/linux", "to": ".", "filter": []string{"**/*"}})
	}
	for _, c := range availableGoComponents() {
		dirName, ok := bundleDirNames[c.Name]
		if !ok {
			continue
		}
		items = append(items, map[string]any{
			"from": "components-stage/" + dirName, "to": dirName, "filter": []string{"**/*"},
		})
	}
	if componentAvailability[CompUpdater] {
		switch goos {
		case "windows":
			items = append(items, map[string]any{"from": "components-stage/TestSecScanUpdater.exe", "to": "TestSecScanUpdater.exe"})
		case "linux":
			items = append(items, map[string]any{"from": "components-stage/TestSecScanUpdater", "to": "TestSecScanUpdater"})
		case "darwin":
			items = append(items, map[string]any{"from": "components-stage/TestSecScanUpdater", "to": "MacOS/TestSecScanUpdater"})
		}
	}

	key := map[string]string{"windows": "win", "linux": "linux", "darwin": "mac"}[goos]
	if key == "" {
		return nil, fmt.Errorf("extraFiles 覆盖不支持的平台: %s", goos)
	}
	data, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	fmt.Printf("  [gui] %s 缺组件，动态覆盖 %s.extraFiles（捆绑: %d 组件, 更新器: %v）\n",
		goos, key, compCount, componentAvailability[CompUpdater])
	return []string{"-c." + key + ".extraFiles=" + string(data)}, nil
}

// buildGUIForTarget 构建一个 GUI 目标（windows portable+installer / darwin zip）。
func buildGUIForTarget(repoRoot, outRoot, version, goos, arch string) error {
	guiDir := filepath.Join(repoRoot, "TestSecScanGui")
	ea := electronArch[arch]
	if ea == "" {
		return fmt.Errorf("GUI 目标架构不支持: %s/%s", goos, arch)
	}
	start := time.Now()

	// ① 依赖自愈（目录不固定：pnpm 缺失自动补装、node_modules 缺失/断链自动修复）
	if err := ensureGuiDeps(repoRoot, guiDir); err != nil {
		return err
	}

	// ② 按架构装填三端 + manifest + 脱敏 GuiConfig
	if _, err := stageComponents(guiDir, outRoot, version, goos, arch); err != nil {
		return err
	}
	if _, err := stageGuiConfig(guiDir); err != nil {
		return err
	}
	verArg := "-c.extraMetadata.version=" + version

	switch goos {
	case "windows":
		// 开源裁剪：缺组件/更新器时动态覆盖 extraFiles（组件齐备返回 nil 不覆盖）
		xfOverride, err := extraFilesOverrideArgs("windows")
		if err != nil {
			return err
		}
		// ③ 免安装版：--dir 产物
		dirArgs := []string{"electron-builder", "--win", "--dir", "--" + ea, verArg}
		dirArgs = append(dirArgs, xfOverride...)
		if err := runTool(guiDir, "npx", dirArgs...); err != nil {
			return err
		}
		unpacked := filepath.Join(guiDir, builderOutDir, "win-unpacked")
		if arch == "386" {
			unpacked = filepath.Join(guiDir, builderOutDir, "win-ia32-unpacked")
		}
		// ③.5 布局校验：三端必须已按规划目录铺到解包根（package.json build.win.extraFiles
		// 把 components-stage/{Controller,ScanNode,AiAgent} 映射到安装根；NSIS 安装版与
		// 免安装版 zip 共用这一映射，见 md/打包与路径方案.md 第四节布局契约）。
		// dir 产物校验通过 = extraFiles 配置正确 = NSIS 同样生效（同一 extraFiles 同时进两种形态）。
		if err := verifyLaidOutComponents(unpacked, goos); err != nil {
			return err
		}
		// ④ updater 补进 unpacked 根（免安装 zip 根契约，A5-2）；开源裁剪时整个省略
		if componentAvailability[CompUpdater] {
			updaterBin := filepath.Join(outRoot, CompUpdater, goos, arch, "binary", exeName("TestSecScanUpdater", goos))
			if !fileExists(updaterBin) {
				return fmt.Errorf("更新器产物缺失: %s", updaterBin)
			}
			if err := copyFile(updaterBin, filepath.Join(unpacked, exeName("TestSecScanUpdater", goos))); err != nil {
				return err
			}
		}
		// 免安装 zip。注意下面的 `node --experimental-strip-types` 会**直接加载**
		// TestSecScanGui/electron/**/*.ts（pack-portable.mjs 里 import 了 zipPack.ts），
		// 因此输出里可能出现 [MODULE_TYPELESS_PACKAGE_JSON] 警告：它**不是构建失败**（退出码 0），
		// 只在 TestSecScanGui/electron/package.json（"type":"module"）丢失时出现 —— 补回该文件即可，
		// **不要**给 GUI 根 package.json 加 "type":"module"（会把 CJS 主进程产物改坏，见 CLAUDE.md 3.549）。
		//
		// 不传 --drop-name（2026-11-05 用户要求）：它额外产出的 TestSecScan-update.zip 与版本
		// zip 字节完全相同，属于重复产物；升级包由发布人员直接上传版本 zip。更新器运行期的
		// 固定名契约不变（在线下载仍落固定名），离线丢包场景可手工把版本 zip 重命名后放入安装根。
		// 详见 CLAUDE.md 3.969。
		portableOut := filepath.Join(outRoot, CompGui, goos, arch, "portable")
		portableArgs := []string{"scripts/pack-portable.mjs",
			"--in", unpacked, "--version", version, "--os", goos, "--arch", arch,
			"--out", portableOut,
		}
		if componentAvailability[CompUpdater] {
			portableArgs = append(portableArgs, "--updater", filepath.Join(unpacked, exeName("TestSecScanUpdater", goos)))
		}
		if err := runTool(guiDir, "node", append([]string{"--experimental-strip-types"}, portableArgs...)...); err != nil {
			return err
		}
		// ⑤ 安装版：NSIS（每架构单独一轮，staging 里的三端才是配套架构）
		nsisName := "-c.artifactName=${productName}-${version}-${arch}-setup.${ext}"
		nsisArgs := []string{"electron-builder", "--win", "nsis", "--" + ea, verArg, nsisName}
		nsisArgs = append(nsisArgs, xfOverride...)
		if err := runTool(guiDir, "npx", nsisArgs...); err != nil {
			return err
		}
		if err := archiveNSISArtifacts(guiDir, outRoot, version, arch, start); err != nil {
			return err
		}
	case "linux":
		xfOverride, err := extraFilesOverrideArgs("linux")
		if err != nil {
			return err
		}
		// ③ 免安装版：--dir 产物（AppImage/deb 暂不产出：linux 自动升级链路属 P1/C 块，
		//    zip 免安装形态与 mac 同构，见 md/打包与分发需求设计.md Q1 收敛记录）
		dirArgs := []string{"electron-builder", "--linux", "--dir", "--" + ea, verArg}
		dirArgs = append(dirArgs, xfOverride...)
		if err := runTool(guiDir, "npx", dirArgs...); err != nil {
			return err
		}
		unpacked := filepath.Join(guiDir, builderOutDir, "linux-unpacked")
		if arch == "arm64" {
			unpacked = filepath.Join(guiDir, builderOutDir, "linux-arm64-unpacked")
		}
		// ③.5 布局校验（与 windows 同一契约：三端预铺解包根）
		if err := verifyLaidOutComponents(unpacked, goos); err != nil {
			return err
		}
		// ④ 更新器补进 unpacked 根（linux 产物无 .exe 后缀）；开源裁剪时整个省略
		if componentAvailability[CompUpdater] {
			updaterBin := filepath.Join(outRoot, CompUpdater, goos, arch, "binary", "TestSecScanUpdater")
			if !fileExists(updaterBin) {
				return fmt.Errorf("更新器产物缺失: %s", updaterBin)
			}
			if err := copyFile(updaterBin, filepath.Join(unpacked, "TestSecScanUpdater")); err != nil {
				return err
			}
		}
		// 不传 --drop-name：与 windows 分支同口径，不再产出字节相同的固定名副本（见 CLAUDE.md 3.969）。
		portableOut := filepath.Join(outRoot, CompGui, goos, arch, "portable")
		portableArgs := []string{"scripts/pack-portable.mjs",
			"--in", unpacked, "--version", version, "--os", goos, "--arch", arch,
			"--out", portableOut,
		}
		if componentAvailability[CompUpdater] {
			updaterBin := filepath.Join(outRoot, CompUpdater, goos, arch, "binary", "TestSecScanUpdater")
			portableArgs = append(portableArgs, "--updater", updaterBin, "--updater-name", "TestSecScanUpdater")
		}
		if err := runTool(guiDir, "node", append([]string{"--experimental-strip-types"}, portableArgs...)...); err != nil {
			return err
		}
	case "darwin":
		xfOverride, err := extraFilesOverrideArgs("darwin")
		if err != nil {
			return err
		}
		// macOS 未签名 zip（mac 宿主产出；Gatekeeper 首启右键放行，见需求设计 Q3）
		macArgs := []string{"electron-builder", "--mac", "zip", "--" + ea, verArg}
		macArgs = append(macArgs, xfOverride...)
		if err := runTool(guiDir, "npx", macArgs...); err != nil {
			return err
		}
		if err := archiveMacZip(guiDir, outRoot, start); err != nil {
			return err
		}
	}

	// 清理 staging：不把捆绑产物留在仓库工作区（.gitignore 同时兜底）
	if err := os.RemoveAll(filepath.Join(guiDir, stageDirName)); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(guiDir, guiStageDirName))
}

// stageGuiConfig 拷贝一份**脱敏**的 GuiConfig 到 pkg-stage/GuiConfig（2026-10-03 联机调试实锤）：
// 直接打包开发机的 GuiConfig 会把**真实引导令牌 / 私钥 node.key / 日志 / 运行状态**带进
// 发布包——违反"发布包不带任何用户数据"（md/打包与路径方案.md 第四节），且包内非空的
// 陈旧令牌会让引导补写器跳过 GUI（令牌非空 → 跳过）→ 干净机器上 GUI 永远连不上控制器。
// 剥离项：certs*（私钥/证书）、plugins（商店已安装插件=用户数据，实机 179MB 且不可压缩）、
// update/（升级运行态 2026-11-14：manifest-cache / trusted-keys / post-install，带出开发机的
// 云端公钥信任表会让干净机器的 TOFU 信任链出错）、*.log、install.json（pack-portable 注入
// 新鲜值/安装版不该有）、components-released.json（运行状态）、config.yaml 与 config.json 里
// 的 EnrollToken 值。
func stageGuiConfig(guiDir string) (string, error) {
	src := filepath.Join(guiDir, "GuiConfig")
	dstRoot := filepath.Join(guiDir, guiStageDirName)
	if err := os.RemoveAll(dstRoot); err != nil {
		return "", err
	}
	dst := filepath.Join(dstRoot, "GuiConfig")
	skipNames := map[string]bool{
		"install.json":             true,
		"components-released.json": true,
	}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, "certs") {
				return filepath.SkipDir // 私钥/证书绝不进包
			}
			if rel == "update" {
				// 升级运行态（2026-11-14）：manifest-cache.json / trusted-keys.json /
				// post-install.json 都是本机运行期产物，绝不进包
				return filepath.SkipDir
			}
			if name == "plugins" {
				// 商店已安装插件 = 用户数据（2026-10-04）：实机该目录 179MB 且几乎不可压缩
				// （插件包本身已是 zip），是发布包体积的最大单项。插件由用户在插件商店按需
				// 安装（安装流程递归建目录，加载侧 scanPluginDir 对目录缺失已容错），
				// 发布包不应携带开发机的插件集合——与"发布包不带任何用户数据"同一原则（3.444）。
				return filepath.SkipDir
			}
			return nil
		}
		if skipNames[name] || strings.HasSuffix(name, ".log") {
			return nil
		}
		dstPath := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if name == "config.yaml" || name == "config.json" {
			data = stripEnrollToken(data)
		}
		return os.WriteFile(dstPath, data, 0o644)
	})
	return dst, err
}

// stripEnrollToken 把配置文件里 EnrollToken 的值清空（保留键结构：GUI/补写器把它
// 视为"未引导"，首启由控制器按需补写）。
func stripEnrollToken(data []byte) []byte {
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "EnrollToken"); idx >= 0 {
			if ci := strings.Index(line, ":"); ci > idx {
				lines[i] = line[:ci+1] + ` ""`
			}
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// verifyLaidOutComponents 校验解包根（--dir 产物根）下已按布局契约铺好三端目录。
// 缺失 = extraFiles 映射失效（目录名改了 / components-stage 没装填），
// 此时免安装 zip 与 NSIS 安装包都会缺三端根目录 —— 构建期直接失败，禁止带病出包。
// 2026-11-18 开源裁剪：只校验仓库实际包含的组件（stageComponents 与 extraFiles
// 覆盖同口径），缺失组件不再参与校验。
func verifyLaidOutComponents(unpacked, goos string) error {
	var missing []string
	for _, c := range availableGoComponents() {
		dirName, ok := bundleDirNames[c.Name]
		if !ok {
			continue // updater 不参与布局（免安装版 zip 根放更新器另有步骤④）
		}
		if !fileExists(filepath.Join(unpacked, dirName, exeName(c.Base, goos))) {
			missing = append(missing, dirName+"/"+exeName(c.Base, goos))
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("解包根缺少按规划目录铺放的组件（extraFiles 映射失效？）: %s",
			strings.Join(missing, ", "))
	}
	// 独立更新器必须躺在安装根（2026-11-05）：免安装 zip 与 NSIS 安装版都靠它完成替换。
	// 缺了它，用户点「立即升级」只会得到「缺少更新器」——构建期就失败，别等用户发现。
	// 开源裁剪：仓库未包含更新器时跳过该校验（发布包不带更新器是预期形态）。
	if componentAvailability[CompUpdater] && !fileExists(filepath.Join(unpacked, exeName("TestSecScanUpdater", goos))) {
		return fmt.Errorf("解包根缺少独立更新器（extraFiles 映射失效？）: %s", exeName("TestSecScanUpdater", goos))
	}
	// Linux 额外校验启动器与桌面快捷方式（2026-10-13，用户需求）：
	// 两者都由 package.json build.linux.extraFiles 从 build/linux/ 映射到解包根 ——
	// 少了启动器，chrome-sandbox 未配 SUID 的机器上用户一点就 FATAL 退出；
	// 少了 .desktop，用户就没有"双击即启动"的入口（也就拿不到启动器那套补权限逻辑）。
	// 在**构建期**失败，远好于让用户拿到一个"点了没反应"的包。
	if goos == "linux" {
		var lx []string
		for _, rel := range []string{"testsecscan.sh", "testsecscan.desktop"} {
			if !fileExists(filepath.Join(unpacked, rel)) {
				lx = append(lx, rel)
			}
		}
		if len(lx) > 0 {
			return fmt.Errorf("Linux 解包根缺少启动器/桌面快捷方式（build/linux/ 未映射到解包根？）: %s",
				strings.Join(lx, ", "))
		}
	}
	return nil
}

// archiveNSISArtifacts 把本轮产出的 NSIS 安装包按架构归位（修正 bat 缺陷①）。
// 只认 mtime 晚于 start 的文件，避免把上一轮/历史构建的包误归档。
func archiveNSISArtifacts(guiDir, outRoot, version, arch string, start time.Time) error {
	distDir := filepath.Join(guiDir, builderOutDir)
	ents, err := os.ReadDir(distDir)
	if err != nil {
		return err
	}
	found := false
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".exe") ||
			!strings.Contains(strings.ToLower(e.Name()), "setup") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Before(start) {
			continue
		}
		src := filepath.Join(distDir, e.Name())
		// electron-builder 的 ${arch} 渲染为 x64/ia32；归档目录统一 GOARCH 口径
		dstArch := "amd64"
		if strings.Contains(strings.ToLower(e.Name()), "ia32") {
			dstArch = "386"
		}
		if dstArch != arch {
			continue // 另一架构的历史产物，不归档
		}
		dstDir := filepath.Join(outRoot, CompGui, "windows", dstArch, "installer")
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return err
		}
		dst := filepath.Join(dstDir, e.Name())
		if err := copyFile(src, dst); err != nil {
			return err
		}
		hexStr, _, err := sha256File(dst)
		if err != nil {
			return err
		}
		if err := writeSha256Sidecar(dst, hexStr); err != nil {
			return err
		}
		fmt.Println("  [gui] NSIS 安装包归位:", dst)
		found = true
	}
	if !found {
		return fmt.Errorf("NSIS 构建完成但未在 %s 找到本轮(%s)的 Setup 产物", distDir, arch)
	}
	return nil
}

// archiveMacZip 归档 electron-builder --mac zip 产物到 portable 布局。
func archiveMacZip(guiDir, outRoot string, start time.Time) error {
	distDir := filepath.Join(guiDir, builderOutDir)
	ents, err := os.ReadDir(distDir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().Before(start) {
			continue
		}
		dstDir := filepath.Join(outRoot, CompGui, "darwin", "arm64", "portable")
		if err := os.MkdirAll(dstDir, 0o755); err != nil {
			return err
		}
		dst := filepath.Join(dstDir, e.Name())
		if err := copyFile(filepath.Join(distDir, e.Name()), dst); err != nil {
			return err
		}
		hexStr, _, err := sha256File(dst)
		if err != nil {
			return err
		}
		if err := writeSha256Sidecar(dst, hexStr); err != nil {
			return err
		}
		fmt.Println("  [gui] mac zip 归位:", dst)
		return nil
	}
	return fmt.Errorf("mac 构建完成但未在 %s 找到本轮 zip 产物", distDir)
}
