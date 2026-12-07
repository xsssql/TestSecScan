package wasmApp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ============================================================
// 外部工具授权状态机
//
// 安全模型（用户授权）：
//   - 扫描节点启动时收集插件声明的工具清单 → 发 TCP 请求给 GUI 弹窗确认；
//   - 用户允许 → allowed（记录 机器指纹 + 工具 hash），下次启动一致则直接信任跳过弹窗；
//   - 用户拒绝 / 一直不确认 → 工具相关函数一律不执行；
//   - 机器指纹或工具 hash 任一变化 → 重新要求授权。
// ============================================================

// 授权状态
const (
	AuthUnauthorized = "unauthorized" // 未授权（默认；hash/机器变化后）
	AuthAllowed      = "allowed"      // 已允许（信任续用）
	AuthDenied       = "denied"       // 用户拒绝
)

// ToolAuthUser 单个 GUI 用户对某工具的决策
type ToolAuthUser struct {
	Allowed bool   `json:"allowed"` // true=信任该工具
	At      string `json:"at"`      // 决策时间
}

// ToolAuthEntry 单工具授权记录（按 GUI 用户区分决策）
type ToolAuthEntry struct {
	Tool           string                   `json:"tool"`            // 工具名
	Hash           string                   `json:"hash"`            // 工具文件 SHA-256
	Allowed        bool                     `json:"allowed"`         // 兼容旧版本：任一用户允许
	AllowedMachine string                   `json:"allowedMachine"`  // 授权时的机器指纹
	AllowedAt      string                   `json:"allowedAt"`       // 授权时间
	Users          map[string]*ToolAuthUser `json:"users,omitempty"` // guiUuid → 用户决策
}

// toolAuthFile 授权文件结构（ScanConfig/pluginToolAuth.json）
type toolAuthFile struct {
	MachineFp string                    `json:"machineFp"`
	Tools     map[string]*ToolAuthEntry `json:"tools"`
}

// ToolAuth 全局工具授权表（带持久化）
type ToolAuth struct {
	mu        sync.Mutex
	filePath  string
	machineFp string
	tools     map[string]*ToolAuthEntry // key: <pluginUUID>/<tool>
}

// NewToolAuth 加载（或新建）授权表；filePath 为授权文件路径
func NewToolAuth(filePath string) *ToolAuth {
	a := &ToolAuth{
		filePath:  filePath,
		machineFp: machineFingerprint(),
		tools:     map[string]*ToolAuthEntry{},
	}
	if data, err := os.ReadFile(filePath); err == nil {
		var f toolAuthFile
		if json.Unmarshal(data, &f) == nil {
			if f.MachineFp != "" {
				a.machineFp = f.MachineFp
			}
			if f.Tools != nil {
				a.tools = f.Tools
			}
		}
	}
	return a
}

// Status 返回工具当前授权状态（按 插件/工具/hash/机器指纹 综合判定）
func (a *ToolAuth) Status(pluginUUID, tool, hash string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	e, ok := a.tools[pluginUUID+"/"+tool]
	if !ok {
		return AuthUnauthorized
	}
	if e.Hash != hash {
		return AuthUnauthorized // 工具文件被替换 → 重新授权
	}
	if e.AllowedMachine != a.machineFp {
		return AuthUnauthorized // 换了机器 → 重新授权
	}
	// 多用户判定：任一 GUI 用户信任 → allowed；全部拒绝 → denied；
	// 无用户记录 → 兼容旧版本 Allowed 字段。
	if len(e.Users) > 0 {
		hasAllowed := false
		hasDenied := false
		for _, u := range e.Users {
			if u.Allowed {
				hasAllowed = true
				break
			}
			hasDenied = true
		}
		if hasAllowed {
			return AuthAllowed
		}
		if hasDenied {
			return AuthDenied
		}
	}
	if e.Allowed {
		return AuthAllowed
	}
	return AuthDenied
}

// MarkAllowed 记录某 GUI 用户信任该工具（持久化；同 机器指纹+hash 下次直接信任跳过弹窗）
func (a *ToolAuth) MarkAllowed(pluginUUID, tool, hash, guiUuid string) {
	if guiUuid == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().Format("2006-01-02 15:04:05")
	key := pluginUUID + "/" + tool
	e := a.tools[key]
	if e == nil {
		e = &ToolAuthEntry{Tool: tool, AllowedMachine: a.machineFp}
		a.tools[key] = e
	}
	e.Hash = hash
	e.Allowed = true
	e.AllowedMachine = a.machineFp
	e.AllowedAt = now
	if e.Users == nil {
		e.Users = map[string]*ToolAuthUser{}
	}
	e.Users[guiUuid] = &ToolAuthUser{Allowed: true, At: now}
	a.saveLocked()
}

// MarkDenied 记录某 GUI 用户拒绝该工具（持久化；该用户视角不再执行）
func (a *ToolAuth) MarkDenied(pluginUUID, tool, hash, guiUuid string) {
	if guiUuid == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().Format("2006-01-02 15:04:05")
	key := pluginUUID + "/" + tool
	e := a.tools[key]
	if e == nil {
		e = &ToolAuthEntry{Tool: tool, AllowedMachine: a.machineFp}
		a.tools[key] = e
	}
	e.Hash = hash
	e.AllowedMachine = a.machineFp
	e.AllowedAt = now
	if e.Users == nil {
		e.Users = map[string]*ToolAuthUser{}
	}
	e.Users[guiUuid] = &ToolAuthUser{Allowed: false, At: now}
	// 该用户拒绝后，若这是唯一/全部用户决策且都为拒绝 → Allowed=false
	anyAllowed := false
	for _, u := range e.Users {
		if u.Allowed {
			anyAllowed = true
			break
		}
	}
	e.Allowed = anyAllowed
	a.saveLocked()
}

// saveLocked 原子写授权文件（调用方需持有 mu）
func (a *ToolAuth) saveLocked() {
	if a.filePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(a.filePath), 0o755)
	f := toolAuthFile{MachineFp: a.machineFp, Tools: a.tools}
	data, _ := json.MarshalIndent(f, "", "  ")
	_ = os.WriteFile(a.filePath, data, 0o644)
}

// machineFingerprint 计算当前计算机特征（hostname + 非回环活动网卡 MAC 的 SHA-256）
func machineFingerprint() string {
	host, _ := os.Hostname()
	var macs []string
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if len(iface.HardwareAddr) > 0 &&
				iface.Flags&net.FlagLoopback == 0 &&
				iface.Flags&net.FlagUp != 0 {
				macs = append(macs, iface.HardwareAddr.String())
			}
		}
	}
	sum := sha256.Sum256([]byte(host + "|" + strings.Join(macs, ",")))
	return hex.EncodeToString(sum[:16])
}

// sha256File 计算文件 SHA-256（十六进制）
func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
