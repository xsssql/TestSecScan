package wasmApp

// ============================================================
// toolEnvDetect.go —— 外部工具运行时（java / python）目录自动探测（2026-10-19）
//
// 为什么需要（用户反馈）：「设置 > 运行配置 > 常用功能 > 外部工具环境」的 java/python
// 默认路径此前**只能手填**：控制器不知道节点上 java/python 装在哪，界面里两个输入框
// 永远是空的（占位符只是示例路径）。现在节点启动后自行探测本机运行时目录，随注册
// 上报给控制器（RegScanInfo.JavaPath/PythonPath），GUI 直接展示探测结果，用户不必手敲。
//
// 探测口径（返回**包含可执行文件的目录**，与 ToolEnv 的语义一致）：
//  1. PATH 命中的可执行文件所在目录（LookPath，Windows 会按 PATHEXT 补 .exe）；
//  2. 常见安装目录（JAVA_HOME、各 JDK/Python 发行版的默认安装位置，允许通配符）。
//
// 找不到时返回空串：GUI 显示「未探测到」，运行时回退 PATH 解析（与旧行为一致）。
// ============================================================

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// 候选可执行文件名（Windows 上先试带 .exe 的）
var (
	javaExeNames   = []string{"java.exe", "java"}
	pythonExeNames = []string{"python.exe", "python3.exe", "python3", "python"}
)

// 探测结果进程内缓存：运行时安装位置在一次进程生命周期内不会变，
// 而注册可能多次触发（重连），没必要反复扫盘。
var (
	toolEnvDetectOnce sync.Once
	detectedJavaDir   string
	detectedPythonDir string
)

// DetectedToolEnv 返回本机自动探测到的 java/python 目录（探测不到时为空串）。
// 这是**纯探测**结果，不含用户/控制器下发的显式配置 —— 显式优先的合并见 EffectiveToolEnv。
func DetectedToolEnv() ToolEnv {
	toolEnvDetectOnce.Do(func() {
		detectedJavaDir = pickRuntimeDir(javaExeNames, javaSearchDirs())
		detectedPythonDir = pickRuntimeDir(pythonExeNames, pythonSearchDirs())
	})
	return ToolEnv{JavaPath: detectedJavaDir, PythonPath: detectedPythonDir}
}

// pickRuntimeDir 先看 PATH，再按常见安装目录逐个试，返回第一个真正含可执行文件的目录。
func pickRuntimeDir(exeNames []string, searchDirs []string) string {
	for _, name := range exeNames {
		p, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		if dir := filepath.Dir(p); dirHasExecutable(dir, exeNames) {
			return dir
		}
	}
	for _, pat := range searchDirs {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if !strings.ContainsAny(pat, "*?[") {
			if dirHasExecutable(pat, exeNames) {
				return pat
			}
			continue
		}
		matches, err := filepath.Glob(pat)
		if err != nil {
			continue
		}
		// glob 结果无序：取字典序最末的一个（如 jdk-21 > jdk-17；同族版本号多为字典序可比）。
		// 仅作"多个版本并存时挑一个"的启发式，选错也只是默认值不同，用户仍可手填覆盖。
		sort.Strings(matches)
		for i := len(matches) - 1; i >= 0; i-- {
			if dirHasExecutable(matches[i], exeNames) {
				return matches[i]
			}
		}
	}
	return ""
}

// dirHasExecutable 目录内是否有候选可执行文件（只认普通文件；目录同名不算）
func dirHasExecutable(dir string, exeNames []string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	for _, n := range exeNames {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

// javaSearchDirs java 常见安装目录（JAVA_HOME 优先，其后是各发行版默认路径）
func javaSearchDirs() []string {
	dirs := make([]string, 0, 12)
	if home := strings.TrimSpace(os.Getenv("JAVA_HOME")); home != "" {
		dirs = append(dirs, filepath.Join(home, "bin"))
	}
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
			if strings.TrimSpace(base) == "" {
				continue
			}
			dirs = append(dirs,
				filepath.Join(base, "Java", "*", "bin"),
				filepath.Join(base, "Eclipse Adoptium", "*", "bin"),
				filepath.Join(base, "Microsoft", "jdk*", "bin"),
				filepath.Join(base, "Amazon Corretto", "*", "bin"),
				filepath.Join(base, "Zulu", "*", "bin"),
			)
		}
	case "darwin":
		dirs = append(dirs, "/Library/Java/JavaVirtualMachines/*/Contents/Home/bin")
	default:
		dirs = append(dirs,
			"/usr/lib/jvm/*/bin",
			"/usr/java/*/bin",
			"/opt/java/*/bin",
			"/usr/local/jdk*/bin",
			"/usr/bin",
		)
	}
	return dirs
}

// pythonSearchDirs python 常见安装目录（Windows 官方安装包、Linux/macOS 系统与 brew/conda 常见位置）
func pythonSearchDirs() []string {
	dirs := make([]string, 0, 12)
	switch runtime.GOOS {
	case "windows":
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			dirs = append(dirs,
				filepath.Join(local, "Programs", "Python", "Python*"),
				filepath.Join(local, "Microsoft", "WindowsApps"),
			)
		}
		if pf := strings.TrimSpace(os.Getenv("ProgramFiles")); pf != "" {
			dirs = append(dirs, filepath.Join(pf, "Python*"))
		}
		dirs = append(dirs, `C:\Python*`)
	case "darwin":
		dirs = append(dirs,
			"/Library/Frameworks/Python.framework/Versions/*/bin",
			"/opt/homebrew/bin",
			"/usr/local/bin",
			"/usr/bin",
		)
	default:
		dirs = append(dirs,
			"/opt/python/*/bin",
			"/usr/local/opt/python*/bin",
			"/usr/local/bin",
			"/usr/bin",
		)
	}
	return dirs
}
