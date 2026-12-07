package wasmApp

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 插件系统文件访问声明（fsaccess.json）
//
// 安全模型：插件「声明」、管理员「授权」、宿主「放行」三段分离。
//   - 声明随插件包分发（随包、可见、可审核），位于插件目录根 fsaccess.json；
//   - 授权不随包：由管理员在 GUI 逐条开启，存控制器后下发到节点，默认全关；
//   - 宿主是唯一出口：越界访问无论放行还是拒绝都记审计日志。
//
// 三档路径表达（跨平台由宿主统一处理，插件不必知道自己跑在哪台机器上）：
//  ① 逻辑位置 logical：system.hosts / user.home ... 宿主按平台解析（首选）；
//  ② 变量模板 path：${USER_HOME}/.config/foo.ini；
//  ③ 原始绝对路径 path + platforms：必须带平台标记，平台不符即拒。
//
// 硬拒绝（命中即拒，授权了也不放行）：文件系统根、宿主自身配置目录、
// 私钥/凭据类文件与目录（.ssh/.aws/.gnupg/certs/CtlConfig/ScanConfig 等）。
// ============================================================

// FsAccessFileName 插件包内的文件访问声明文件名（插件目录根，与 plugin.config.json 同级）
const FsAccessFileName = "fsaccess.json"

// maxFsAccessEntries 单个插件允许声明的条目上限（防滥用：声明表本身要落地展示与逐条授权）
const maxFsAccessEntries = 50

// 访问模式
const (
	FsModeRead      = "read"      // 只读
	FsModeWrite     = "write"     // 只写
	FsModeReadWrite = "readwrite" // 读写
)

// FsAccessEntry 单条文件访问声明
type FsAccessEntry struct {
	ID        string   `json:"id"`                  // 条目唯一 id（授权表以此为主键，必须稳定）
	Logical   string   `json:"logical,omitempty"`   // 逻辑位置键（与 path 二选一）
	Path      string   `json:"path,omitempty"`      // 路径（可含 ${VAR}，可带 platforms）
	Mode      string   `json:"mode"`                // read / write / readwrite
	Platforms []string `json:"platforms,omitempty"` // windows/linux/darwin；空=全平台
	Reason    string   `json:"reason,omitempty"`    // 用途说明（GUI 展示 + 人工审核）
}

// FsAccessFile fsaccess.json 结构
type FsAccessFile struct {
	Version int             `json:"version"`
	Entries []FsAccessEntry `json:"entries"`
}

// 逻辑位置静态表：logical → goos → 路径
var fsLogicalPaths = map[string]map[string]string{
	"system.hosts": {
		"windows": `C:\Windows\System32\drivers\etc\hosts`,
		"linux":   "/etc/hosts",
		"darwin":  "/etc/hosts",
	},
	"system.resolv": { // Windows 用注册表管 DNS，无对应文件 → 该平台不提供
		"linux":  "/etc/resolv.conf",
		"darwin": "/etc/resolv.conf",
	},
}

// 动态目录取值（测试可替换）
var (
	fsUserHomeDir  = func() string { h, _ := os.UserHomeDir(); return h }
	fsSystemTmpDir = func() string { return os.TempDir() }
	fsNodeDir      = func() string { return confGetDir() }
)

// fsLogicalValue 解析逻辑位置到当前平台路径；ok=false 表示该平台不支持此逻辑位置
func fsLogicalValue(logical, goos string) (string, bool) {
	if tbl, ok := fsLogicalPaths[logical]; ok {
		if p, ok := tbl[goos]; ok && p != "" {
			return p, true
		}
		return "", false
	}
	switch logical {
	case "system.tmp":
		return fsSystemTmpDir(), true
	case "user.home":
		return fsUserHomeDir(), true
	case "node.data":
		return fsNodeDir(), true
	}
	return "", false
}

// isKnownFsLogicalKey 判断 raw 是否为宿主已知的逻辑位置键。
//
// 必须按"已知键"判定而**不能**靠形态猜（如"含点且无路径分隔符"）：普通文件名
// （local.txt / data.json / cache.db）完全符合那种形态，猜的后果是插件连自己目录内的
// 文件都被推进授权流程 ⇒ 未声明即拒绝 ⇒ 既有沙箱读写能力被大面积打断（2026-10-12 实测）。
func isKnownFsLogicalKey(raw string) bool {
	if _, ok := fsLogicalPaths[raw]; ok {
		return true
	}
	switch raw {
	case "system.tmp", "user.home", "node.data":
		return true
	}
	return false
}

// fsVarValue 路径变量取值（与 fsLogicalValue 同源，供 ${VAR} 模板使用）
func fsVarValue(name, goos string) (string, bool) {
	switch name {
	case "SYSTEM_HOSTS", "SYSTEM_RESOLV":
		key := "system.hosts"
		if name == "SYSTEM_RESOLV" {
			key = "system.resolv"
		}
		return fsLogicalValue(key, goos)
	case "SYSTEM_TMP":
		return fsSystemTmpDir(), true
	case "USER_HOME":
		return fsUserHomeDir(), true
	case "NODE_DIR":
		return fsNodeDir(), true
	}
	return "", false
}

// 已知平台（platforms 字段取值白名单）
var fsKnownPlatforms = map[string]bool{"windows": true, "linux": true, "darwin": true}

// 硬拒绝：目录段（命中任一路径段即拒）
var fsForbiddenDirSegments = map[string]bool{
	".ssh": true, ".aws": true, ".gnupg": true, ".kube": true, ".docker": true,
	"certs": true, "cert": true, "private": true,
	// 宿主自身配置/凭据目录：插件拿到等于拿到整台机器的身份与配置
	"ctlconfig": true, "scanconfig": true, "guiconfig": true, "aiconfig": true,
}

// 硬拒绝：文件名（精确，小写比较）
var fsForbiddenNames = map[string]bool{
	"shadow": true, "gshadow": true, "sam": true, "system": true,
	".env": true, "credentials": true, ".htpasswd": true, ".netrc": true,
	"id_rsa": true, "id_dsa": true, "id_ecdsa": true, "id_ed25519": true,
}

// 硬拒绝：扩展名（私钥/密钥库）
var fsForbiddenExts = map[string]bool{
	".pem": true, ".key": true, ".p12": true, ".pfx": true, ".kdbx": true,
	".keystore": true, ".jks": true, ".ppk": true,
}

// validFsMode 访问模式合法性
func validFsMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case FsModeRead, FsModeWrite, FsModeReadWrite:
		return true
	}
	return false
}

// fsModeAllows 判定某模式是否包含指定操作
func fsModeAllows(mode, op string) bool {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch op {
	case "read":
		return mode == FsModeRead || mode == FsModeReadWrite
	case "write":
		return mode == FsModeWrite || mode == FsModeReadWrite
	}
	return false
}

// loadFsAccess 读取插件的文件访问声明；文件不存在视为「无声明」（不是错误）
func loadFsAccess(pluginDir string) (*FsAccessFile, error) {
	data, err := os.ReadFile(filepath.Join(pluginDir, FsAccessFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return &FsAccessFile{Version: 1}, nil
		}
		return nil, err
	}
	var f FsAccessFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", FsAccessFileName, err)
	}
	if len(f.Entries) > maxFsAccessEntries {
		return nil, fmt.Errorf("%s 条目数 %d 超过上限 %d", FsAccessFileName, len(f.Entries), maxFsAccessEntries)
	}
	seen := map[string]bool{}
	for _, e := range f.Entries {
		if strings.TrimSpace(e.ID) == "" {
			return nil, fmt.Errorf("%s 存在缺少 id 的条目", FsAccessFileName)
		}
		if seen[e.ID] {
			return nil, fmt.Errorf("%s 条目 id 重复: %s（id 是授权主键，必须唯一且稳定）", FsAccessFileName, e.ID)
		}
		seen[e.ID] = true
	}
	return &f, nil
}

// resolveFsAccessPath 把一条声明解析为当前平台的绝对路径（**只解析，不做授权判定**）。
// goos 显式入参而非 runtime.GOOS，便于三平台断言不依赖真机。
func resolveFsAccessPath(e FsAccessEntry, goos string) (string, error) {
	if strings.TrimSpace(e.ID) == "" {
		return "", fmt.Errorf("声明条目缺少 id")
	}
	if !validFsMode(e.Mode) {
		return "", fmt.Errorf("条目 %s 的 mode 非法: %q（应为 read/write/readwrite）", e.ID, e.Mode)
	}
	for _, p := range e.Platforms {
		if !fsKnownPlatforms[strings.ToLower(strings.TrimSpace(p))] {
			return "", fmt.Errorf("条目 %s 的 platforms 含未知平台: %s", e.ID, p)
		}
	}
	if len(e.Platforms) > 0 && !fsPlatformMatches(e.Platforms, goos) {
		return "", fmt.Errorf("条目 %s 未声明支持当前平台 %s（已声明: %v）", e.ID, goos, e.Platforms)
	}
	// logical 与 path 二选一：混用会让"宿主解析"与"作者写死"两条路纠缠，审核时也说不清
	if e.Logical != "" && e.Path != "" {
		return "", fmt.Errorf("条目 %s 的 logical 与 path 只能二选一", e.ID)
	}
	if e.Logical == "" && strings.TrimSpace(e.Path) == "" {
		return "", fmt.Errorf("条目 %s 既无 logical 也无 path", e.ID)
	}

	raw := ""
	if e.Logical != "" {
		v, ok := fsLogicalValue(e.Logical, goos)
		if !ok {
			return "", fmt.Errorf("逻辑位置 %s 在平台 %s 上无对应路径", e.Logical, goos)
		}
		raw = v
	} else {
		v, err := expandFsVars(e.Path, goos)
		if err != nil {
			return "", fmt.Errorf("条目 %s 的路径变量展开失败: %w", e.ID, err)
		}
		raw = v
	}
	abs, err := normalizeFsPath(raw, goos)
	if err != nil {
		return "", fmt.Errorf("条目 %s: %w", e.ID, err)
	}
	if err := checkFsForbidden(abs, goos); err != nil {
		return "", fmt.Errorf("条目 %s: %w", e.ID, err)
	}
	return abs, nil
}

// expandFsVars 展开 ${VAR} 模板（未定义变量直接报错，不静默留空）
func expandFsVars(tpl, goos string) (string, error) {
	out := tpl
	for {
		start := strings.Index(out, "${")
		if start < 0 {
			break
		}
		end := strings.Index(out[start:], "}")
		if end < 0 {
			return "", fmt.Errorf("变量未闭合: %s", tpl)
		}
		name := strings.TrimSpace(out[start+2 : start+end])
		val, ok := fsVarValue(name, goos)
		if !ok || val == "" {
			return "", fmt.Errorf("未定义的路径变量: %s", name)
		}
		out = out[:start] + val + out[start+end+1:]
	}
	return out, nil
}

// fsPlatformMatches 平台匹配（大小写不敏感）
func fsPlatformMatches(platforms []string, goos string) bool {
	for _, p := range platforms {
		if strings.EqualFold(strings.TrimSpace(p), goos) {
			return true
		}
	}
	return false
}

// normalizeFsPath 校验并归一化绝对路径：拒绝相对路径、拒绝跨平台错配形态
func normalizeFsPath(raw, goos string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", fmt.Errorf("路径为空")
	}
	p := strings.ReplaceAll(raw, "\\", "/")
	isWindows := goos == "windows"
	if isWindows {
		// Windows 合法形态：盘符 C:/... 或 UNC //server/share
		if !(len(p) >= 2 && p[1] == ':' && isAsciiLetter(p[0])) && !strings.HasPrefix(p, "//") {
			return "", fmt.Errorf("Windows 上不接受 POSIX 绝对路径: %s（请用盘符路径或逻辑位置）", raw)
		}
	} else {
		if strings.HasPrefix(p, "//") {
			return "", fmt.Errorf("非 Windows 平台不接受 UNC 路径: %s", raw)
		}
		if !strings.HasPrefix(p, "/") {
			return "", fmt.Errorf("必须是绝对路径: %s", raw)
		}
		if len(p) >= 2 && p[1] == ':' {
			return "", fmt.Errorf("非 Windows 平台不接受盘符路径: %s（请为条目声明 platforms: [\"windows\"]）", raw)
		}
	}
	// 统一以 / 归一并返回：本函数要能在任意机器上断言三平台结果，
	// 不能依赖所在机器的 filepath 语义；真正落盘交互处再 filepath.FromSlash
	return normalizeSlashes(p), nil
}

// normalizeSlashes 路径归一（始终 / 分隔）。UNC 前缀 // 必须保留，
// 而 path.Clean 会把它折叠成单斜杠 —— 先记再补回。
func normalizeSlashes(p string) string {
	unc := strings.HasPrefix(p, "//")
	cleaned := path.Clean(p)
	if unc && !strings.HasPrefix(cleaned, "//") {
		cleaned = "/" + cleaned
	}
	return cleaned
}

// isAsciiLetter 单字节字母判定（盘符首字符）
func isAsciiLetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// checkFsForbidden 硬拒绝检查（授权也不能放行的部分）
func checkFsForbidden(abs, goos string) error {
	const sep = "/" // abs 已统一 / 分隔；ReplaceAll 仅为防御调用方直接传入反斜杠路径
	p := strings.ReplaceAll(abs, `\`, "/")
	segs := strings.Split(strings.Trim(p, "/"), "/")

	// ① 文件系统根：放行等于交出整台机器
	if len(segs) == 1 && segs[0] == "" {
		return fmt.Errorf("拒绝声明文件系统根: %s", abs)
	}
	if goos == "windows" {
		if len(segs) == 1 && len(segs[0]) == 2 && segs[0][1] == ':' {
			return fmt.Errorf("拒绝声明盘符根: %s", abs)
		}
	}
	// ② 目录段黑名单（不含末段本身，末段按文件名判定）
	for _, s := range segs {
		if fsForbiddenDirSegments[strings.ToLower(s)] {
			return fmt.Errorf("拒绝声明受保护目录: %s（命中 %s%s%s）", abs, sep, s, sep)
		}
	}
	// ③ 文件名 / 扩展名黑名单
	base := segs[len(segs)-1]
	if fsForbiddenNames[strings.ToLower(base)] {
		return fmt.Errorf("拒绝声明受保护文件: %s", abs)
	}
	if ext := strings.ToLower(filepath.Ext(base)); ext != "" && fsForbiddenExts[ext] {
		return fmt.Errorf("拒绝声明私钥/密钥库类文件: %s", abs)
	}
	return nil
}

// fsAudit 审计日志：放行与拒绝都记录（宿主是唯一出口，天然可审计）
func fsAudit(format string, args ...any) {
	conf.LogInfo(conf.LogOption{LangKey: ""}, format, args...)
}
