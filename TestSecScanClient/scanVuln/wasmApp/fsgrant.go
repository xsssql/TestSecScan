package wasmApp

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ============================================================
// 插件系统文件访问授权表（节点侧副本）+ 宿主放行判定
//
// 权威在控制器：管理员在 GUI 逐条开启 → 存控制器配置 → 随插件下发通道推到节点。
// 本文件里的是节点上的**副本**，用于节点离线/重启后仍按上次授权放行。
//
// 关键约束（本模型的安全底线）：
//   - 授权**不随插件包分发**——包里只有"声明"，缺省即全关；
//   - 宿主是唯一出口：放行与拒绝都记审计日志；
//   - 硬拒绝（fsaccess.go 的 checkFsForbidden）优先于授权，授权了也不放行。
// ============================================================

// FsGrantFileName 节点侧授权表文件（ScanConfig 下）
const FsGrantFileName = "pluginFsGrant.json"

// fsRuntimeGOOS 当前运行平台（测试可替换，用于三平台断言）
var fsRuntimeGOOS = runtime.GOOS

// FsGrantEntry 单条授权记录
type FsGrantEntry struct {
	EntryID   string `json:"entryId"`             // 对应 fsaccess.json 条目的 id（授权主键）
	Resolved  string `json:"resolved,omitempty"`  // 宿主解析后的绝对路径（审计/排障用）
	Mode      string `json:"mode"`                // 实际授权模式：read / write / readwrite
	Allowed   bool   `json:"allowed"`             // 是否开启
	AllowedBy string `json:"allowedBy,omitempty"` // 授权者（GUI uuid）
	AllowedAt string `json:"allowedAt,omitempty"`
}

// fsGrantFile 授权表文件结构（key: <插件UUID>/<条目ID>）
type fsGrantFile struct {
	MachineFp string                   `json:"machineFp"`
	Grants    map[string]*FsGrantEntry `json:"grants"`
}

// FsGrant 授权表（带持久化）
type FsGrant struct {
	mu        sync.Mutex
	filePath  string
	machineFp string
	grants    map[string]*FsGrantEntry
}

// NewFsGrant 加载（或新建）授权表
func NewFsGrant(filePath string) *FsGrant {
	g := &FsGrant{
		filePath:  filePath,
		machineFp: machineFingerprint(),
		grants:    map[string]*FsGrantEntry{},
	}
	if data, err := os.ReadFile(filePath); err == nil {
		var f fsGrantFile
		if json.Unmarshal(data, &f) == nil {
			if f.MachineFp != "" {
				g.machineFp = f.MachineFp
			}
			if f.Grants != nil {
				g.grants = f.Grants
			}
		}
	}
	return g
}

// grantKey 授权表主键：<插件UUID>/<条目ID>
func grantKey(pluginUUID, entryID string) string { return pluginUUID + "/" + entryID }

// Snapshot 取某插件已开启的授权（entryID → mode）；未授权的条目不在结果里
func (g *FsGrant) Snapshot(pluginUUID string) map[string]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := map[string]string{}
	for id, e := range g.grants {
		if e == nil || !e.Allowed {
			continue
		}
		if prefix, rest, ok := cutGrantKey(id); ok && prefix == pluginUUID {
			out[rest] = e.Mode
		}
	}
	return out
}

// Replace 整体替换某插件的授权（控制器下发后调用；先清后写，避免残留已删除条目的授权）
func (g *FsGrant) Replace(pluginUUID string, entries []FsGrantEntry) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k := range g.grants {
		if prefix, _, ok := cutGrantKey(k); ok && prefix == pluginUUID {
			delete(g.grants, k)
		}
	}
	for _, e := range entries {
		if e.EntryID == "" || !e.Allowed {
			continue
		}
		cp := e
		g.grants[grantKey(pluginUUID, e.EntryID)] = &cp
	}
	g.saveLocked()
}

func cutGrantKey(key string) (string, string, bool) {
	i := strings.Index(key, "/")
	if i <= 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

// saveLocked 原子写授权文件（调用方需持有 mu）
func (g *FsGrant) saveLocked() {
	if g.filePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(g.filePath), 0o755)
	data, _ := json.MarshalIndent(fsGrantFile{MachineFp: g.machineFp, Grants: g.grants}, "", "  ")
	_ = os.WriteFile(g.filePath, data, 0o644)
}

// ============================================================
// 放行判定（宿主唯一出口）
// ============================================================

// isFsExternalRequest 判断插件传入的路径是否指向"插件目录之外"。
// 只有看起来像绝对路径/盘符路径/逻辑键的请求才走授权流程；
// 其余一律按相对路径留在插件目录沙箱内（既有行为不变）。
func isFsExternalRequest(raw string) bool {
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) {
		return true
	}
	if len(raw) >= 2 && raw[1] == ':' && isAsciiLetter(raw[0]) {
		return true
	}
	// 逻辑键必须是宿主**已知**的键（system.hosts / user.home 等），不能按形态猜：
	// 普通文件名 local.txt、data.json 同样"含点且无分隔符"，一猜就会把插件目录内的
	// 读写误推进授权流程 ⇒ 未声明即拒绝 ⇒ 打断既有沙箱能力（2026-10-12 实测回归）
	return isKnownFsLogicalKey(raw)
}

// resolvePluginPath 解析插件传入的路径，是读写的**唯一判定入口**。
// 返回：目标绝对路径 target、授权子树根 root、是否走了外部授权、错误。
//
// 注意 target 与 root 必须分开返回：root 是声明条目解析出的授权根（os.Root 的打开对象），
// target 是本次实际要读写的文件。早先只返回 target 并按它的父目录开 Root，
// 遇到"授权目录 + 新子目录"时父目录尚不存在 ⇒ 打开失败（2026-10-12 实测）。
func resolvePluginPath(p *Plugin, raw, op string) (target, root string, external bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false, fmt.Errorf("路径不能为空")
	}
	if !isFsExternalRequest(raw) {
		full, jerr := safeJoin(p.Dir, raw)
		return full, "", false, jerr
	}
	// ① 中央注册表优先（控制器下发的「插件目录沙箱」）。
	// 用户口径：所有插件访问自身目录以外的路径都必须在注册表里登记 —— 注册表非空即代表
	// 管理员已接管，此时**未登记一律拒绝**，不再退回插件包内声明（插件应当用自动注册
	// 函数把条目登记进来，而不是靠包内声明自带权限）。
	if fsSandboxHasEntries() {
		tgt, rt, ok, reason := fsSandboxAllows(raw, op, fsRuntimeGOOS)
		if ok {
			fsAudit("插件 %s 按沙箱注册表放行 %s（%s）", p.UUID, tgt, op)
			return tgt, rt, true, nil
		}
		if reason != "" {
			fsAudit("插件 %s 请求外部路径 %s 被拒：%s", p.UUID, raw, reason)
			return "", "", true, fmt.Errorf("插件目录沙箱：%s", reason)
		}
		fsAudit("插件 %s 请求外部路径 %s 被拒：未在插件目录沙箱中登记", p.UUID, raw)
		return "", "", true, fmt.Errorf("路径 %s 未在「插件目录沙箱」中登记：需管理员在「插件商店 > 设置」添加该条目并开启对应权限", raw)
	}
	// ② 注册表为空（控制器尚未下发过）时退回插件包内声明，保证既有插件不因升级而失效
	if p.FsAccess == nil || len(p.FsAccess.Entries) == 0 {
		fsAudit("插件 %s 请求外部路径 %s 被拒：未在 %s 中声明任何条目", p.UUID, raw, FsAccessFileName)
		return "", "", true, fmt.Errorf("插件未声明任何系统文件访问条目（%s），拒绝访问 %s", FsAccessFileName, raw)
	}
	e, grantedRoot, tgt, err := matchFsAccessEntry(p, raw)
	if err != nil {
		fsAudit("插件 %s 请求外部路径 %s 被拒：%v", p.UUID, raw, err)
		return "", "", true, err
	}
	mode, ok := p.FsGrants[e.ID]
	if !ok || mode == "" {
		fsAudit("插件 %s 请求条目 %s（%s）被拒：未授权", p.UUID, e.ID, tgt)
		return "", "", true, fmt.Errorf("条目 %s 未获授权：需管理员在「插件管理 > 文件访问」中开启", e.ID)
	}
	if !fsModeAllows(mode, op) {
		fsAudit("插件 %s 请求条目 %s 的 %s 被拒：已授权模式为 %s", p.UUID, e.ID, op, mode)
		return "", "", true, fmt.Errorf("条目 %s 的授权模式为 %s，不允许 %s 操作", e.ID, mode, op)
	}
	fsAudit("插件 %s 放行条目 %s → %s（%s，模式 %s）", p.UUID, e.ID, tgt, op, mode)
	return tgt, grantedRoot, true, nil
}

// matchFsAccessEntry 把插件传入的路径匹配到一条已声明条目，返回条目与目标绝对路径。
// 既支持按逻辑键传入（system.hosts），也支持按解析后的绝对路径传入。
func matchFsAccessEntry(p *Plugin, raw string) (*FsAccessEntry, string, string, error) {
	req := normalizeSlashes(strings.ReplaceAll(raw, `\`, "/"))
	for i := range p.FsAccess.Entries {
		e := &p.FsAccess.Entries[i]
		if e.Logical != "" && strings.EqualFold(strings.TrimSpace(e.Logical), strings.TrimSpace(raw)) {
			abs, err := resolveFsAccessPath(*e, fsRuntimeGOOS)
			if err != nil {
				continue // 该条目不适用于当前平台，继续找
			}
			return e, abs, abs, nil
		}
		if e.Path == "" {
			continue
		}
		abs, err := resolveFsAccessPath(*e, fsRuntimeGOOS)
		if err != nil {
			continue
		}
		// 声明为目录时放行整棵子树（root=abs，target=请求路径）；声明为文件时只放行它自己
		if fsPathEqual(abs, req) || fsPathUnder(abs, req) {
			return e, abs, req, nil
		}
	}
	return nil, "", "", fmt.Errorf("%s 未声明该路径：%s", FsAccessFileName, raw)
}

// fsPathEqual 路径相等（Windows 大小写不敏感；已统一 / 分隔）
func fsPathEqual(a, b string) bool {
	if fsRuntimeGOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// fsPathUnder 判断 target 是否位于 root 之内（root 为目录时放行整棵子树）
func fsPathUnder(root, target string) bool {
	prefix := strings.TrimSuffix(root, "/") + "/"
	if fsRuntimeGOOS == "windows" {
		return len(target) > len(prefix) && strings.EqualFold(target[:len(prefix)], prefix)
	}
	return strings.HasPrefix(target, prefix)
}

// ============================================================
// 授权子树内的读写（os.Root 抗 ../ 与符号链接逃逸）
// ============================================================

// authorizedRootDir 取授权条目的根目录：声明为目录则用其自身，声明为文件则用其父目录。
// os.Root 只能挂在目录上，所以"声明单个文件"必须退化成"其父目录 + 只允许这一个名字"。
func authorizedRootDir(granted string) string {
	if info, err := os.Stat(filepath.FromSlash(granted)); err == nil && info.IsDir() {
		return granted
	}
	return normalizeSlashes(granted + "/..")
}

// readAuthorizedFile 在授权子树内读文件（越出子树由 os.Root 拒绝）
func readAuthorizedFile(granted, target string, maxLen int64) ([]byte, error) {
	rootDir := authorizedRootDir(granted)
	root, err := os.OpenRoot(filepath.FromSlash(rootDir))
	if err != nil {
		return nil, fmt.Errorf("打开授权目录失败: %w", err)
	}
	defer root.Close()
	rel, err := filepath.Rel(filepath.FromSlash(rootDir), filepath.FromSlash(target))
	if err != nil {
		return nil, err
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if maxLen > 0 {
		return io.ReadAll(io.LimitReader(f, maxLen))
	}
	return io.ReadAll(f)
}

// writeAuthorizedFile 在授权子树内写文件（越出子树由 os.Root 拒绝）
func writeAuthorizedFile(granted, target string, data []byte) (int, error) {
	rootDir := authorizedRootDir(granted)
	root, err := os.OpenRoot(filepath.FromSlash(rootDir))
	if err != nil {
		return 0, fmt.Errorf("打开授权目录失败: %w", err)
	}
	defer root.Close()
	rel, err := filepath.Rel(filepath.FromSlash(rootDir), filepath.FromSlash(target))
	if err != nil {
		return 0, err
	}
	if dir := filepath.Dir(rel); dir != "." && dir != "" {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return 0, err
		}
	}
	f, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return f.Write(data)
}

// readPluginPath 插件读文件入口：相对路径走插件目录沙箱，外部路径走授权判定
func readPluginPath(p *Plugin, raw string, maxLen int64) ([]byte, error) {
	target, root, external, err := resolvePluginPath(p, raw, "read")
	if err != nil {
		return nil, err
	}
	if !external {
		return readPluginFile(p.Dir, raw, maxLen)
	}
	return readAuthorizedFile(root, target, maxLen)
}

// writePluginPath 插件写文件入口（同上）。
//
// 额外一道「创建」判定：目标文件**尚不存在**时，除了 write 还要求 create 权限位。
// 两者分开是为了让管理员能只放行"改写已有文件"而不放行"凭空新建"（用户要的三维之一）。
func writePluginPath(p *Plugin, raw string, data []byte) (int, error) {
	target, root, external, err := resolvePluginPath(p, raw, "write")
	if err != nil {
		return 0, err
	}
	if !external {
		return writePluginFile(p.Dir, raw, data)
	}
	if fsSandboxHasEntries() && fsSandboxNeedCreate(target) {
		if _, _, ok, reason := fsSandboxAllows(raw, "create", fsRuntimeGOOS); !ok {
			if reason == "" {
				reason = "条目未开启「创建」权限"
			}
			fsAudit("插件 %s 新建 %s 被拒：%s", p.UUID, target, reason)
			return 0, fmt.Errorf("目标不存在，新建需要「创建」权限：%s", reason)
		}
	}
	return writeAuthorizedFile(root, target, data)
}

// fsRevokeAll 清空某插件的全部授权（插件删除/卸载时调用，防止授权残留）
func (g *FsGrant) fsRevokeAll(pluginUUID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k := range g.grants {
		if prefix, _, ok := cutGrantKey(k); ok && prefix == pluginUUID {
			delete(g.grants, k)
		}
	}
	g.saveLocked()
	fsAudit("已撤销插件 %s 的全部文件访问授权（%s）", pluginUUID, time.Now().Format("2006-01-02 15:04:05"))
}

// nodeFsGrantPath 节点侧授权表文件路径（ScanConfig 下，与 pluginToolAuth.json 同级）
func nodeFsGrantPath() string {
	return filepath.Join(confGetDir(), "ScanConfig", FsGrantFileName)
}
