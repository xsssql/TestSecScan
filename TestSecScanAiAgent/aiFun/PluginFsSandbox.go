package aiFun

// PluginFsSandbox.go —— 插件目录沙箱「注册表副本 + 能力门禁」（AiAgent 侧，2026-10-13 新增）
//
// 为什么 AiAgent 也要有：Hosts/DNS 这类能力是**四端各自的本机**能力 —— GUI 本机走主进程 IPC、
// 控制器本机走 dispatch/HostsDnsOp、扫描节点走 scanFun/nodeHostsDns.go、AiAgent 走本文件所在
// 的 aiFun/hostsDns.go。控制器/AiAgent 在 2026-09-27 就实现了各自的本机执行，但**都没有**
// 按插件目录沙箱注册表校验 —— 权限位一个都没开，插件照样能读到 hosts（用户实测报障）。
//
// 与节点侧 wasmApp/fssandbox.go 的关系：同构镜像（结构体字段、归一算法、判定口径逐项对齐），
// 但**只保留能力门禁需要的部分** —— AiAgent 没有 wasm 插件运行时，不需要"外部路径读写/授权表"
// 那一整套。注册表由控制器 fsSandboxBroadcast 下发（Command2="PluginFsSandbox"）。
//
// 判定口径（与控制器 fsSandboxCapabilityCheck、节点 wasmApp.FsCapabilityGate 一致）：
//   - 必须同时命中：同插件 + 来源端=aiagent + kind=file|capability + 平台适用 + 路径归一后相等；
//   - 命中但权限位没开 ⇒ 拒绝；完全没登记 ⇒ 自动登记（走控制器，权限位按总开关初始化）+ 拒绝；
//   - ★ 登记 ≠ 放行：自动登记只是把"申请"写进注册表让管理员看见，不产生任何授权。
// ============================================================

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	conf "github.com/AiAgent/confType"
)

// fsRuntimeGOOS 当前运行平台（包级变量，便于测试替换做三平台断言；
// 与扫描节点 wasmApp.fsRuntimeGOOS 同一手法）
var fsRuntimeGOOS = runtime.GOOS

// FsSandboxPerm 四个权限位（与控制器 FsPerm 同名同义）
type FsSandboxPerm struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Create bool `json:"create"`
	Exec   bool `json:"exec"`
}

// FsSandboxEntry 注册表条目（与控制器 FsSandboxEntry 同构；只声明本端用得到的字段）
type FsSandboxEntry struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Kind       string        `json:"kind"`      // file | dir | capability
	Path       string        `json:"path"`      // 路径（已归一）
	Platforms  []string      `json:"platforms"` // 适用平台；空=全部平台
	Host       string        `json:"host"`      // 登记来源端：gui / controller / scan / aiagent
	Needs      []string      `json:"needs"`     // 插件声明的所需权限（本端不参与判定，仅透传）
	Perm       FsSandboxPerm `json:"perm"`      // 管理员授予的权限位
	Source     string        `json:"source"`
	Plugin     string        `json:"plugin"`
	PluginName string        `json:"pluginName"`
}

// FsSandboxConfig 注册表总配置
type FsSandboxConfig struct {
	Master  FsSandboxPerm    `json:"master"`
	Entries []FsSandboxEntry `json:"entries"`
}

var fsSandboxState struct {
	mu     sync.RWMutex
	cfg    FsSandboxConfig
	loaded bool
}

// fsSandboxFileName 注册表落盘文件名（AiConfig 目录下，与扫描节点的
// ScanConfig/pluginFsSandbox.json 同级同位）
const fsSandboxFileName = "pluginFsSandbox.json"

// ApplyFsSandboxConfigJSON 应用控制器下发的注册表（兼容整帧与内层 Data 两种形态）。
// 整体覆盖是刻意的：管理员删掉的条目必须同时在本端消失，否则"取消授权"永远不生效。
//
// ★ 判别"整帧"不能靠"反序列化是否报错"：整帧 `{CommandA, Data:{...}}` 反序列化到
// FsSandboxConfig **不会报错**（未知名段被忽略 ⇒ 得到一份空配置），于是"退一层再试"的
// 兜底分支永远进不去 —— 现场表现成"下发成功、注册表却空的"（授权静默全失效）。
// 必须**显式看有没有 Data 段**（与节点侧 fssandbox.go 的判别口径一致）。
func ApplyFsSandboxConfigJSON(raw []byte) error {
	var probe struct {
		Data json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return err
	}
	body := raw
	if len(probe.Data) > 0 {
		body = probe.Data // 整帧形态：只取内层
	}
	var cfg FsSandboxConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return err
	}
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	fsSandboxState.mu.Unlock()
	fsSandboxPersist(cfg)
	conf.LogInfo(conf.LogOption{LangKey: "ai.PluginFsSandbox-02"},
		"插件目录沙箱注册表已更新：条目 %d", len(cfg.Entries))
	return nil
}

// CurrentFsSandbox 当前注册表快照
func CurrentFsSandbox() FsSandboxConfig {
	fsSandboxState.mu.RLock()
	defer fsSandboxState.mu.RUnlock()
	return fsSandboxState.cfg
}

// LoadFsSandboxFromDisk 启动时从磁盘恢复（控制器下发前的空窗期用上次的表）
func LoadFsSandboxFromDisk() {
	p := nodeFsSandboxPath()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var cfg FsSandboxConfig
	if json.Unmarshal(data, &cfg) != nil {
		return
	}
	fsSandboxState.mu.Lock()
	fsSandboxState.cfg = cfg
	fsSandboxState.loaded = true
	fsSandboxState.mu.Unlock()
}

// fsSandboxPersist 落盘（AiConfig/pluginFsSandbox.json）
func fsSandboxPersist(cfg FsSandboxConfig) {
	p := nodeFsSandboxPath()
	if p == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	data, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(p, data, 0o644)
}

// nodeFsSandboxPath 注册表文件路径
func nodeFsSandboxPath() string {
	dir := conf.GetDIr()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, fsSandboxFileName)
}

// ============================================================
// 能力门禁
// ============================================================

// FsCapabilityGate 判定一次「宿主能力访问本机文件」是否放行。
//
// 返回空串 = 放行；非空 = 拒绝原因（调用方原样回给插件，插件侧可见）。
// host 恒为 "aiagent"（本端身份）；path 由调用方给**本机解析后的真实路径**
// （如 linuxMacWin.HostsPath()），这样跨平台路径差异不会影响匹配。
func FsCapabilityGate(plugin, pluginName, path, action string) string {
	plugin = strings.TrimSpace(plugin)
	if plugin == "" {
		return "请求未携带插件标识，无法按注册表放行"
	}
	op := "read"
	if strings.EqualFold(strings.TrimSpace(action), "set") {
		op = "write"
	}
	want, _ := fsSandboxNormalizePath(path)
	if want == "" {
		return "目标路径为空"
	}
	cfg := CurrentFsSandbox()
	matchedID := ""
	for _, e := range cfg.Entries {
		if !strings.EqualFold(strings.TrimSpace(e.Plugin), plugin) {
			continue
		}
		// ★ 按来源端过滤：GUI/控制器/扫描节点登记的条目不是给本端批的
		if e.Host != "aiagent" {
			continue
		}
		// 能力门禁同时接受 file 与 capability（capability 的 path 就是能力键，如 system.dns）
		ek := strings.ToLower(strings.TrimSpace(e.Kind))
		if ek != "file" && ek != "capability" {
			continue
		}
		if !fsSandboxPlatformsApply(e.Platforms, fsRuntimeGOOS) {
			continue
		}
		got, _ := fsSandboxNormalizePath(e.Path)
		if got != want {
			continue
		}
		if matchedID == "" {
			matchedID = e.ID
		}
		if fsSandboxPermAllows(e.Perm, op) {
			return ""
		}
	}
	if matchedID != "" {
		conf.LogWarn(conf.LogOption{LangKey: "ai.PluginFsSandbox-03"},
			"插件能力访问被拒（已登记但未开启该权限）：插件=%s 路径=%s 操作=%s", plugin, path, op)
		return "条目「" + matchedID + "」已登记但未开启「" + fsOpLabel(op) + "」权限（请在「插件商店 > 设置 > 插件目录沙箱」aiagent 端开启）"
	}
	// 未登记：自动登记（登记 ≠ 放行）+ 拒绝
	if err := reportFsCapabilityEntry(plugin, pluginName, want); err != nil {
		conf.LogWarn(conf.LogOption{LangKey: "ai.PluginFsSandbox-04"},
			"插件能力访问未登记，自动登记上报失败：插件=%s 路径=%s 错误=%v", plugin, path, err)
		return "插件尚未登记该访问，且自动登记上报失败：" + err.Error()
	}
	conf.LogWarn(conf.LogOption{LangKey: "ai.PluginFsSandbox-04"},
		"插件能力访问未登记：已自动登记并拒绝本次访问：插件=%s 路径=%s", plugin, path)
	return "插件尚未登记该访问：已自动登记「" + want + "」，请在「插件商店 > 设置 > 插件目录沙箱」开启对应权限后重试"
}

// reportFsCapabilityEntry 把一条能力访问自动登记到控制器（走 aiagent 通道）。
// 由控制器派生条目 id 与权限位（本端不自行授权，登记只是"申请"）。
func reportFsCapabilityEntry(plugin, pluginName, path string) error {
	if conf.Call.SendTcpDataJson == nil {
		return fmt.Errorf("发送通道不可用")
	}
	name := fsSandboxNameFromPath(path)
	return conf.Call.SendTcpDataJson(nil, conf.AiChannel, "RegisterPluginFsEntry", "", "",
		"RegisterPluginFsEntry", map[string]any{
			"plugin":     plugin,
			"pluginName": pluginName,
			"name":       name,
			"kind":       "file",
			"path":       path,
			// needs：能力访问只涉及读/写（create/exec 与 hosts 无关）
			"needs":  []string{"read", "write"},
			"reason": "插件通过宿主能力访问本机系统文件（运行时自动登记）",
		})
}

// ============================================================
// 归一与判定（与控制器 / 节点同名函数逐项对齐，勿单侧修改）
// ============================================================

// fsSandboxNormalizePath 路径归一（返回归一结果与平台推断）。
// 反斜杠统一转正斜杠 → 压缩连续斜杠（UNC 保留前导 //）→ 去尾斜杠。
// ★ 禁用 filepath.Clean：本端可能登记的是另一平台形态的路径（跨端注册表）。
func fsSandboxNormalizePath(p string) (string, []string) {
	s := strings.TrimSpace(p)
	if s == "" {
		return "", nil
	}
	hadBackslash := strings.Contains(s, `\`)
	s = strings.ReplaceAll(s, `\`, "/")
	unc := strings.HasPrefix(s, "//")
	var b strings.Builder
	prevSlash := false
	for _, r := range s {
		if r == '/' {
			if prevSlash {
				continue
			}
			prevSlash = true
			b.WriteRune('/')
			continue
		}
		prevSlash = false
		b.WriteRune(r)
	}
	s = b.String()
	if s == "" {
		return "", nil
	}
	clean := strings.TrimSuffix(s, "/")
	if clean == "" {
		clean = "/"
	}
	if unc {
		clean = "//" + strings.TrimLeft(strings.TrimSuffix(strings.TrimPrefix(s, "//"), "/"), "/")
	}
	return clean, fsSandboxInferPlatforms(clean, hadBackslash)
}

// fsSandboxInferPlatforms 由路径形态推断适用平台（nil = 全平台）
func fsSandboxInferPlatforms(clean string, hadBackslash bool) []string {
	low := strings.ToLower(clean)
	if len(low) >= 2 && low[1] == ':' && low[0] >= 'a' && low[0] <= 'z' {
		return []string{"windows"}
	}
	if strings.HasPrefix(low, "//") {
		return []string{"windows"}
	}
	if hadBackslash {
		return []string{"windows"}
	}
	if strings.HasPrefix(clean, "/") {
		return []string{"linux", "darwin"}
	}
	return nil
}

// fsSandboxPlatformsApply 条目是否适用于该平台（空平台表 = 全部平台适用）
func fsSandboxPlatformsApply(plats []string, goos string) bool {
	if len(plats) == 0 {
		return true
	}
	g := strings.ToLower(strings.TrimSpace(goos))
	for _, p := range plats {
		if strings.EqualFold(strings.TrimSpace(p), g) {
			return true
		}
	}
	return false
}

// fsSandboxPermAllows 权限位是否允许该操作
func fsSandboxPermAllows(perm FsSandboxPerm, op string) bool {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "read":
		return perm.Read
	case "write":
		return perm.Write
	case "create":
		return perm.Create
	case "exec":
		return perm.Exec
	}
	return false
}

// fsOpLabel 操作名展示文案（报错与日志都用它）
func fsOpLabel(op string) string {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "read":
		return "读"
	case "write":
		return "写"
	case "create":
		return "创建"
	case "exec":
		return "执行"
	}
	return op
}

// fsSandboxNameFromPath 由路径末段兜底一个展示名（与控制器同名函数同一口径）
func fsSandboxNameFromPath(cleanPath string) string {
	if cleanPath == "" {
		return ""
	}
	segs := strings.Split(strings.Trim(cleanPath, "/"), "/")
	last := segs[len(segs)-1]
	if last == "" {
		return cleanPath
	}
	if len(segs) >= 2 && len(last) <= 12 {
		return segs[len(segs)-2] + "/" + last
	}
	return last
}
