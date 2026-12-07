package tcpsec

// root.go —— 四端统一的"运行根目录"解析（2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 三端 Go 程序原来都把配置路径解析成 **相对当前工作目录（CWD）**：
//   · 控制器 `common.GetDIr()` = `T.GetRunPath(true)` = `os.Getwd()`
//   · 扫描节点 `GConf.YamlFile`（相对路径直接 `os.ReadFile`）
//   · AiAgent `confType.GetDIr()` = `os.Getwd()`
// 后果不是报错，而是**静默用错配置**：`GetYaml*(key, default)` 在键缺失时会把默认值写进配置文件，
// 于是"从非预期目录启动"会凭空生成一份空白配置（真机表现：节点全连不上、设置全丢）。
// 开发态更是如此 —— `go run` / IDE 运行时 CWD 各不相同（真机证据：`go test` 的 CWD 是包目录，
// 跑一次就在 `<包>/CtlConfig/` 下建出 140KB 的配置副本）。
//
// 本文件给出**优先级链**，四端口径一致（GUI 沿用其既有实现，见 electron/main.ts 的 getRootDir）：
//
//	1. 环境变量 TSS_ROOT（显式覆盖：多实例 / 排障 / CI）
//	2. 开发态（exe 是 Go 工具链/IDE 的构建产物，或 CWD 处于仓库布局内）：**只信 CWD 链**——
//	   CWD 旁有本端配置目录 → 用 CWD（= IDE 运行配置 / cmd 终端的工作目录语义）；
//	   否则向上找仓库标记 go.work → 仓库布局；都没有 → CWD 兜底。
//	   **绝不信 exe 目录旁的配置目录**：IDE 构建产物目录（如 GoLand tmp）可能残留历史运行
//	   自动生成的空白配置，一旦存在就会把每次开发态运行锁死在那份配置上
//	   （真机事故 2026-11-15：GoLand 临时目录残留 CtlConfig ⇒ 数据库回落空 SQLite、
//	   全局 POC 加载 0 个 ⇒ GUI 模版列表/SCA 组件库/CVE 库全部空白）。
//	3. 打包态：CWD 旁有本端配置目录 → 用 CWD（双击 exe 时 Explorer 把 CWD 设为 exe
//	   目录，与 exe 目录语义一致）；否则 exe 目录旁有本端配置目录 → 用 exe 目录
//	   （快捷方式/服务/别的目录启动，用户要求"编译版用程序所在目录"）。
//	4. exe 目录向上逐级找仓库标记 go.work → 仓库布局（源码树内编译后从别处启动的兼容）。
//	5. CWD（旧行为，最后兜底）+ 目录不可写时回退系统用户配置目录。
//
// 判定依据（How）会返回给调用方打日志——排障第一句话就是"我用的到底是哪份配置"。

import (
	"os"
	"path/filepath"
	"strings"
)

// 逻辑端名（四端通用）。
const (
	EndController = "controller"
	EndScanNode   = "scannode"
	EndAiAgent    = "aiagent"
	EndGui        = "gui"
)

// endDirCandidates 逻辑端名 → 候选目录名（**打包名在前、开发态仓库名在后**）。
//
// 打包布局（见 md/打包与路径方案.md 第四节）：
//
//	<Root>/SecScan/{Controller,ScanNode,AiAgent}   ← 三端程序目录
//	<Root>/SecScan/                                ← GUI 与其资源
//
// 开发态仓库布局则是 `TestSecController/` 等同级目录，因此用候选列表同时覆盖两种。
var endDirCandidates = map[string][]string{
	EndController: {"Controller", "TestSecController"},
	EndScanNode:   {"ScanNode", "TestSecScanClient"},
	EndAiAgent:    {"AiAgent", "TestSecScanAiAgent"},
	EndGui:        {"Gui", "TestSecScanGui"},
}

// RootInfo 根目录解析结果。
type RootInfo struct {
	// Root 安装/仓库根（其下含 Controller/ScanNode/AiAgent 或 TestSecXxx 各端目录）
	Root string
	// EndDir 本端目录：配置/日志/证书/数据的基准（**不再随 CWD 变化**）
	EndDir string
	// How 判定依据，供启动日志输出
	How string
}

// ResolveRoot 按优先级链解析本端的运行目录。
//
// logicalEnd 取 EndController/EndScanNode/EndAiAgent/EndGui；
// configDirName 是本端的配置目录名（CtlConfig / ScanConfig / AiConfig / GuiConfig），
// 用于识别"程序旁边就是本端目录"这一布局特征。
func ResolveRoot(logicalEnd, configDirName string) RootInfo {
	// 1) 显式覆盖
	if v := strings.TrimSpace(os.Getenv("TSS_ROOT")); v != "" {
		if info, ok := resolveUnderRoot(v, logicalEnd, configDirName); ok {
			info.How = "环境变量 TSS_ROOT=" + v
			return info
		}
	}

	cwd, _ := os.Getwd()
	exePath := resolveExePath()
	var exeDir string
	if exePath != "" {
		exeDir = filepath.Dir(exePath)
	}

	// 2) 开发态：exe 是 Go 工具链/IDE 构建产物，或 CWD 就在仓库布局内 → 只信 CWD 链。
	//    exe 目录旁即使残留着"配置目录"也绝不采信（IDE 产物目录被历史运行污染后，
	//    旧逻辑"exe 优先"会把每次开发态运行永久锁进那份空白配置，见文件头事故说明）。
	if exeIsBuildArtifact(exePath) || (cwd != "" && repoRootOf(cwd) != "") {
		if configDirName != "" && cwd != "" && dirExists(filepath.Join(cwd, configDirName)) {
			// 工作目录旁就有本端配置目录 → 工作目录即本端目录（cmd 终端 / IDE 运行配置的语义）
			return RootInfo{Root: filepath.Dir(cwd), EndDir: cwd,
				How: "开发态：配置目录 " + configDirName + " 与工作目录同目录: " + cwd}
		}
		if root, ok := findRepoRoot(cwd); ok {
			if info, ok2 := resolveUnderRoot(root, logicalEnd, configDirName); ok2 {
				info.How = "开发态：由工作目录向上找到仓库标记 go.work 判定: " + root
				return info
			}
		}
		// 工作目录既无配置目录也不在仓库内（如自更新通道以 exe 目录为 CWD 重启 IDE
		// 产物）：不回 exe 目录探测，直接落 CWD 兜底——宁可空配也不锁进残留。
		if cwd != "" {
			info := RootInfo{Root: filepath.Dir(cwd), EndDir: cwd,
				How: "开发态回退到当前工作目录: " + cwd}
			return withWritableFallback(info, logicalEnd)
		}
		return RootInfo{Root: ".", EndDir: ".", How: "全部探测失败，回退到 ."}
	}

	// 3) 打包态：CWD 优先、exe 目录兜底。双击 exe 时 CWD=exe 目录（二者一致）；
	//    快捷方式/服务/别的目录启动时由 exe 目录命中（编译版用程序所在目录）。
	for _, base := range []string{cwd, exeDir} {
		if base == "" {
			continue
		}
		if configDirName != "" && dirExists(filepath.Join(base, configDirName)) {
			return RootInfo{Root: filepath.Dir(base), EndDir: base, How: "配置目录 " + configDirName + " 与程序同目录: " + base}
		}
	}

	// 4) exe 目录向上找仓库标记 go.work（源码树内编译后从别处启动的兼容）。
	//    CWD 在仓库内的情形已在步骤 2 消费，这里不再重复查 CWD。
	if exeDir != "" {
		if root, ok := findRepoRoot(exeDir); ok {
			if info, ok2 := resolveUnderRoot(root, logicalEnd, configDirName); ok2 {
				info.How = "由仓库标记 go.work 判定: " + root
				return info
			}
		}
	}

	// 5) CWD 兜底（旧行为）
	if cwd != "" {
		info := RootInfo{Root: filepath.Dir(cwd), EndDir: cwd, How: "回退到当前工作目录: " + cwd}
		return withWritableFallback(info, logicalEnd)
	}
	return RootInfo{Root: ".", EndDir: ".", How: "全部探测失败，回退到 ."}
}

// exePathHook / buildArtHook 单测注入点（nil=走真实探测）：单测无法伪造 os.Executable
// （它指向 go test 二进制），用 hook 模拟"打包态 exe"与"IDE 构建产物 exe"两种形态。
var (
	exePathHook  func() string
	buildArtHook func(exePath string) bool
)

// resolveExePath 取当前可执行文件路径（带单测注入点）。
func resolveExePath() string {
	if exePathHook != nil {
		return exePathHook()
	}
	if exe, err := os.Executable(); err == nil {
		return exe
	}
	return ""
}

// exeIsBuildArtifact 判断 exe 是否为 Go 工具链/IDE 构建产物（开发态信号，带单测注入点）。
func exeIsBuildArtifact(exePath string) bool {
	if buildArtHook != nil {
		return buildArtHook(exePath)
	}
	return looksLikeBuildArtifact(exePath)
}

// repoRootOf findRepoRoot 的语义别名：从给定目录向上找 go.work，找不到返回空串。
func repoRootOf(start string) string {
	root, ok := findRepoRoot(start)
	if !ok {
		return ""
	}
	return root
}

// looksLikeBuildArtifact 判断 exe 是否为 Go 工具链/IDE 的构建产物（开发态判定依据）：
//   - GoLand 运行配置的构建输出固定带 ___ 前缀（___1go_build_TestSecController.exe、
//     ___2scan.exe、___go_build_main_go.exe 等，2026-11-15 真机目录实证）；
//   - go run / go build 缓存输出位于 %TEMP%\go-buildXXXX 之下；
//   - go test 二进制以 .test 结尾。
//
// 误判代价可控：被当成开发态只是"优先工作目录"（打包双击时工作目录本来就是 exe 目录）。
func looksLikeBuildArtifact(exePath string) bool {
	if exePath == "" {
		return false
	}
	name := strings.ToLower(filepath.Base(exePath))
	if strings.HasPrefix(name, "___") || strings.Contains(name, "go_build") || strings.HasSuffix(name, ".test") {
		return true
	}
	for _, seg := range strings.Split(filepath.ToSlash(filepath.Dir(exePath)), "/") {
		if strings.HasPrefix(strings.ToLower(seg), "go-build") {
			return true
		}
	}
	return false
}

// withWritableFallback 若候选目录**不可写**，改用系统用户配置目录。
//
// 为什么必须有（跨系统关键）：
//
//	· macOS 的 .app 包内（`Foo.app/Contents/MacOS/`）**不可写**——配置/证书/日志都不能放那儿；
//	· Windows 装到 `Program Files`、Linux 装到 `/opt` 或 `/usr/local` 时同样不可写；
//	· 只读介质（光盘/只读挂载）也一样。
//
// 用户配置目录由 `os.UserConfigDir()` 给出，各系统约定不同：
//
//	Windows `%AppData%`、Linux `~/.config`、macOS `~/Library/Application Support`。
//
// 这是跨平台唯一"一定可写且属于本用户"的位置。
func withWritableFallback(info RootInfo, logicalEnd string) RootInfo {
	if dirWritable(info.EndDir) {
		return info
	}
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		dir := filepath.Join(base, "TestSecScan", string(logicalEnd))
		if os.MkdirAll(dir, 0o700) == nil && dirWritable(dir) {
			return RootInfo{Root: filepath.Dir(dir), EndDir: dir,
				How: "安装目录不可写，改用用户配置目录: " + dir}
		}
	}
	return info // 实在没有可写位置：保持原判定，由调用方报错
}

// dirWritable 通过"建一个临时文件再删掉"探测目录可写性（与 GUI 侧 __perm_test__ 同思路）。
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".tss_wtest_*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// resolveUnderRoot 在给定根下按候选目录名找本端目录；找不到本端目录时把根自身当作本端目录
// （部署时有人把某一端单独拷到别处、其配置就在同级，这是合法布局）。
func resolveUnderRoot(root, logicalEnd, configDirName string) (RootInfo, bool) {
	if root == "" {
		return RootInfo{}, false
	}
	for _, name := range endDirCandidates[logicalEnd] {
		d := filepath.Join(root, name)
		if dirExists(d) {
			return RootInfo{Root: root, EndDir: d}, true
		}
	}
	// 根下没有候选目录：若根自身就像本端目录（有配置目录或什么都没），就用根
	if configDirName == "" || dirExists(filepath.Join(root, configDirName)) || !hasAnyEndDir(root) {
		return RootInfo{Root: filepath.Dir(root), EndDir: root}, true
	}
	return RootInfo{}, false
}

// EndDirIn 在已解析的根下取**另一个**端的目录（供控制器写三端配置、GUI 找控制器配置用）。
// 返回空串表示该端目录不存在（分布式部署时它不在本机）。
func EndDirIn(root, logicalEnd string) string {
	for _, name := range endDirCandidates[logicalEnd] {
		d := filepath.Join(root, name)
		if dirExists(d) {
			return d
		}
	}
	return ""
}

// findRepoRoot 从 start 向上逐级找含 go.work 的目录。
func findRepoRoot(start string) (string, bool) {
	dir := start
	for i := 0; i < 8; i++ { // 最多上溯 8 层，避免在异常路径上无界循环
		if fileExists(filepath.Join(dir, "go.work")) {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", false
}

// hasAnyEndDir 该目录下是否存在任一端的候选目录（用于判断"这里像不像一个部署根"）。
func hasAnyEndDir(root string) bool {
	for _, names := range endDirCandidates {
		for _, n := range names {
			if dirExists(filepath.Join(root, n)) {
				return true
			}
		}
	}
	return false
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ============================================================================
// 2026-10-03 接入说明（三端 GetDIr 已切到 ResolveRoot）
// ============================================================================
// 为什么**不做**进程内缓存（曾实现过 ResolveEndDirCached，同日撤回）：
//   - 生产环境里 CWD/exe 在进程生命周期内不变，缓存只是省几次 stat，收益趋近于零；
//   - 单测大量使用 t.Chdir(t.TempDir()) 模拟"配置在旁边"的布局（如 DBSQL 的 sql_source_test），
//     进程级缓存会把首次解析结果冻死，t.Chdir 后 GetDIr 仍返回旧根，测试被破坏；
//   - 结论：每次调用重新解析（几次 stat，微秒级），语义最简且对测试友好。
// ============================================================================
