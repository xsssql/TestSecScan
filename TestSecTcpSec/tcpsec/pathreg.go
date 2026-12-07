package tcpsec

// pathreg.go —— 各端运行路径注册表（2026-09-19 新增）
//
// ============================================================================
// 解决什么问题
// ============================================================================
// 控制器要给同机的其它端写引导令牌，就必须知道**它们的配置文件在哪**。原方案是"按约定布局
// 猜目录名"（`SecScan/ScanNode/...` 或 `TestSecScanClient/...`），一旦用户改了目录名、
// 用了便携版、或把某一端单独拷到别处，就猜不中。
//
// 用户提的做法更简单可靠：**各端启动时把自己的绝对路径写进同一份注册表**，
// 控制器直接按路径写；节点连不上时每次连之前重读自己的配置，因此控制器写入后
// 下一轮重连即生效、**不需要重启节点**。
//
// 注册表位置：`<Root>/paths.json`（Root 由 root.go 解析，打包态是含各端目录的那层）。
// 内容是**路径与标识，不含任何秘密**（令牌仍只落在各端自己的配置里）。
//
// 安全边界（重要）：控制器**只写注册表里报告的路径**，因此写入前必须校验
//   ① 条目 Root 与控制器同部署（多套部署隔离，2026-11-15；旧条目无 Root 按旧口径）；
//   ② 文件名是预期的那几个（ScanConfig.yaml / AiAgent.yaml / config.yaml）。
// 见 controller 侧 dispatch/TcpSecBootstrap.go 的 validateReportedPath 与 provisionOnce。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// PathRegistryFile 注册表文件名（放在 Root 下）。
const PathRegistryFile = "paths.json"

// EndEntry 一个端的路径登记项。
type EndEntry struct {
	End        string `json:"end"`        // controller / scannode / aiagent / gui
	EndDir     string `json:"endDir"`     // 该端运行目录（绝对路径）
	ConfigPath string `json:"configPath"` // 该端配置文件绝对路径（不存在时为空）
	// Root 该端**自己解析出的部署根**（2026-11-15 新增）：控制器据此做多套部署隔离——
	// 只给"与自己同 Root"的端补写引导令牌，绝不碰同机其它部署的端（多套标准安装目录
	// 共存时，旧的无条件补写会把 A 套的令牌写进 B 套的端，B 套的端因此全连错控制器）。
	// 旧版本注册表里没有该字段（空串）：按旧口径处理（不隔离），端重启一次上报后即带上。
	Root       string `json:"root,omitempty"`
	UUID       string `json:"uuid,omitempty"`
	UpdatedAt  string `json:"updatedAt"`
}

// pathRegistryDoc 注册表文件结构。
type pathRegistryDoc struct {
	Entries []EndEntry `json:"entries"`
}

// 同一进程内串行化写入，避免多端同时启动时互相覆盖（跨进程仍靠"读-改-写"的短窗口，
// 注册表只用于引导，偶发竞争由控制器每轮重读 + 各端重写兜住）。
var pathRegMu sync.Mutex

// RegisterEnd 把本端路径写入 `<root>/paths.json`（按 End+UUID 幂等更新自己的条目）。
//
// 任何失败都**不影响本端启动**（注册表只是给控制器用的便利设施）：调用方应忽略错误或仅记日志。
func RegisterEnd(root, end, endDir, configPath, uuid string) error {
	if root == "" || end == "" {
		return nil
	}
	pathRegMu.Lock()
	defer pathRegMu.Unlock()

	doc := readRegistryDoc(root)
	now := time.Now().Format(time.RFC3339)
	found := false
	for i := range doc.Entries {
		if doc.Entries[i].End == end && doc.Entries[i].UUID == uuid {
			doc.Entries[i].EndDir = endDir
			doc.Entries[i].ConfigPath = configPath
			doc.Entries[i].Root = root
			doc.Entries[i].UpdatedAt = now
			found = true
			break
		}
	}
	if !found {
		doc.Entries = append(doc.Entries, EndEntry{
			End: end, EndDir: endDir, ConfigPath: configPath, Root: root, UUID: uuid, UpdatedAt: now,
		})
	}
	return writeRegistryDoc(root, doc)
}

// ReadRegistry 读注册表（文件不存在返回空列表，不报错）。
func ReadRegistry(root string) []EndEntry {
	pathRegMu.Lock()
	defer pathRegMu.Unlock()
	return readRegistryDoc(root).Entries
}

// RegistryPath 注册表文件的路径。
//
// **放在机器级用户配置目录**（而不是安装根），原因：
//
//	· "各端 Root 必须解析到同一处"是个脆弱前提（便携版、多副本、从不同 CWD 启动都可能不一致）；
//	· 机器级位置对同机四端天然共享，且**跨系统都有确定位置**：
//	  Windows `%AppData%`、Linux `~/.config`、macOS `~/Library/Application Support`；
//	· 安装目录可能只读（macOS .app 包内 / Program Files / 只读介质），用户配置目录一定可写。
//
// 多实例/自定义可用环境变量 TSS_REGISTRY 覆盖（如两台控制器共存时各自一份注册表）。
func RegistryPath(root string) string {
	if v := strings.TrimSpace(os.Getenv("TSS_REGISTRY")); v != "" {
		return v
	}
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		return filepath.Join(base, "TestSecScan", PathRegistryFile)
	}
	return filepath.Join(root, PathRegistryFile) // 兜底：拿不到用户配置目录时退回安装根
}

// PruneRegistryDead 清理注册表里的**死条目**：EndDir 位于本 Root 之下、但目录已在磁盘上
// 消失的条目（测试/卸载残留）。返回删除的条数（0 = 无变化不写回）。
//
// 为什么只清"本 Root 之下"的：注册表是**机器级共享**的，可能同时存在多套部署（便携版
// 多副本、测试根），别的部署的条目由它们自己的控制器负责——本控制器越界清理会破坏多部署
// 共存。为什么以"目录消失"为准而不是"进程不在"：进程时有时无（崩溃/升级窗口）不可靠，
// 目录消失才是"这一套部署没了"的稳定信号；目录还在的部署下次启动会原地更新条目。
//
// 2026-10-04 新增：联机调试发现机器级注册表跨轮累积（一轮联机实验后 27 条，其中大量
// 指向已删除的临时目录），validateReportedPath 虽会拒绝越界路径（安全无虞），但文件会
// 长期变肥。
func PruneRegistryDead(root string) int {
	pathRegMu.Lock()
	defer pathRegMu.Unlock()
	doc := readRegistryDoc(root)
	if len(doc.Entries) == 0 {
		return 0
	}
	kept := doc.Entries[:0]
	removed := 0
	// 2026-10-04 起**全局清理**：任何 EndDir 已消失的条目都删（不再限本 Root 之下）。
	// 动机：补写循环改常驻后，残留死条目会被每轮循环反复按"校验未通过"报错刷屏（实机抓到：
	// 已卸载的 Programs 安装残留每 10 秒刷两条 Ctl.TcpSec-92）。以"目录消失"为准是安全的——
	// 目录还在的部署（别的 Root/拷贝）不受影响，下次启动会原地更新条目。
	for _, e := range doc.Entries {
		if !dirExistsEntry(e.EndDir) {
			removed++
			continue
		}
		kept = append(kept, e)
	}
	if removed == 0 {
		return 0
	}
	doc.Entries = kept
	if err := writeRegistryDoc(root, doc); err != nil {
		return 0 // 清理失败不影响引导主流程
	}
	return removed
}

// underRoot 判断 p 是否位于 root 之下（长短路径/分隔符差异用 filepath.Rel 归一，
// 与控制器 validateReportedPath 同口径）。
func underRoot(p, root string) bool {
	absP, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	absR, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absR, absP)
	if err != nil {
		return false
	}
	return rel == "." || (rel != "" && !strings.HasPrefix(rel, ".."))
}

func dirExistsEntry(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func readRegistryDoc(root string) pathRegistryDoc {
	var doc pathRegistryDoc
	raw, err := os.ReadFile(RegistryPath(root))
	if err != nil {
		return doc
	}
	if json.Unmarshal(raw, &doc) != nil {
		return pathRegistryDoc{}
	}
	return doc
}

func writeRegistryDoc(root string, doc pathRegistryDoc) error {
	// 必须建**注册表文件真实父目录**的目录，而不是安装根：
	// RegistryPath 正常返回 `<UserConfigDir>/TestSecScan/paths.json`（机器级共享），
	// 该目录在全新机器/headless 上并不存在；只 MkdirAll(root) 时写入会以 ENOENT 失败，
	// 且调用方只记 DEBUG 日志 → 三端静默不上报路径，控制器的"预共享令牌零操作"失效。
	// 实机复现：Linux 节点日志 `TcpSec.Client-22 open /root/.config/TestSecScan/paths.json.tmp:
	// no such file or directory`（2026-10-04 多机联调）。
	// 注：RegistryPath 拿不到用户配置目录时会退回 `<root>/paths.json`，此时父目录即 root，
	// 同一行代码两种情形都覆盖。
	if err := os.MkdirAll(filepath.Dir(RegistryPath(root)), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	// 先写临时文件再改名：避免控制器恰好读到写了一半的注册表
	tmp := RegistryPath(root) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, RegistryPath(root))
}
