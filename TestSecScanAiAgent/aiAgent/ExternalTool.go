package aiAgent

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// ExternalTool —— AI 渗透代理「外部工具调用」（2026-09-19 新增）
// ============================================================================
// 内置工具（http_request / browser_* / builtin_detect …）随二进制发布、不可增删；
// 外部工具是用户自行投放的扩展技能：一个工具一个目录（<AiConfig>/externaltools/<toolDir>/），
// 目录内是 tool.json（清单）+ sig.json（签名）+ 入口文件（可带任意依赖 DLL/资源）。
//
// 三条硬约束（缺一条这个机制就等于没有）：
//  1. **无签名不加载**：只有用**控制器当前公钥**验签通过的工具才进工具注册表，
//     AI 在工具表里根本看不到未签名工具（不是"看到了但拒绝执行"——那会被模型反复试探）。
//  2. **验签用外部公钥**：绝不信任 sig.json 里自带的 userPubkey。否则攻击者自造密钥对
//     自签一个恶意工具即可通过，等同无签名（控制器侧 wasmPlugin 的历史实现正是这个坑）。
//  3. **调用时复验**：每次执行前重算包摘要并复验签名。加载后到调用前存在时间窗
//     （TOCTOU），攻击者可在这段时间替换目录里的 DLL；只在加载时验签挡不住。
//  4. **公钥只在内存**：控制器公钥仅来自 AES-GCM 认证通道，绝不落盘 ——
//     磁盘副本会被本地攻击者替换（换成自己的公钥后即可用自己签的恶意工具通过验签），
//     而任何同机器同权限的 hash/HMAC 记录都挡不住这种替换。
//
// 签名对象是**整包摘要**（见 extToolPackageDigest）：目录内所有文件（除 sig.json）
// 按相对路径升序参与 SHA-256，因此多 DLL 工具里任何一个文件被替换/新增/删除都会验签失败。
//
// 运行时（AiAgent 保持纯 Go / CGO_ENABLED=0，故不支持直接 dlopen 原生库）：
//   - exec：把入口文件当子进程执行（多 DLL 工具 = 一个 exe + 同目录 DLL，由 exe 自己加载）；
//   - wasm：WASI 命令模块，用 wazero 执行（纯 Go，可交叉编译）。
//   两者统一 ABI：**参数 JSON 写 stdin，结果文本读 stdout**（与控制器 wasmPlugin 的
//   stdin/stdout 行协议同思路，工具作者无需学习新的宿主函数集）。
// ============================================================================

const (
	extToolMaxPackageBytes = 64 << 20                      //工具包（zip）上限 64MB
	extToolMaxFileBytes    = 32 << 20                      //单文件上限 32MB
	extToolMaxFileCount    = 512                           //目录文件数上限
	extToolMaxOutputBytes  = 64 << 10                      //回传给模型的输出上限 64KB
	extToolMaxNameLen      = 64                            //
	extToolDefaultTimeout  = 60                            //默认执行超时（秒）
	extToolAuthScope       = "TestSecScan-ExtTool-Sign-v1" //授权令牌签名域（与控制器逐字一致）
)

// extToolRootOverride 外部工具根目录覆盖（**仅供单测**）。
// conf.GetDIr() 取的是进程工作目录，测试里改工作目录会污染其它用例；
// 生产代码从不写这个变量（恒为空串），因此不影响真实路径解析。
var extToolRootOverride string

// extToolRootDir 外部工具根目录：<run>/AiConfig/externaltools
func extToolRootDir() string {
	if extToolRootOverride != "" {
		return extToolRootOverride
	}
	return filepath.Join(conf.GetDIr(), "AiConfig", "externaltools")
}

// extToolDirPath 单个外部工具目录
func extToolDirPath(toolDir string) string {
	return filepath.Join(extToolRootDir(), toolDir)
}

// extToolStagingDir 安装暂存目录（验签通过后才原子改名到正式目录）
func extToolStagingDir() string {
	return filepath.Join(extToolRootDir(), ".staging")
}

// ============================================================
// 注册表（内存态：只有验签通过的工具才在这里）
// ============================================================

// loadedExtTool 一个已加载（验签通过）的外部工具
type loadedExtTool struct {
	Dir      string
	Manifest conf.ExtToolManifest
	Pub      ed25519.PublicKey //验签用的控制器公钥（加载时快照）
}

var (
	extToolLock   sync.RWMutex
	extToolLoaded = make(map[string]*loadedExtTool) //键=toolDir
	// extToolPub 控制器当前签名公钥（收到 SetKey / Install 时更新并落盘）
	extToolPub ed25519.PublicKey
	// extToolLastReport 最近一次扫描的清单（含未签名项，GUI 告警依赖）
	extToolLastReport []conf.AiExtToolItem
)

// extToolPublicKey 当前控制器签名公钥（可能为 nil=尚未收到控制器下发）
func extToolPublicKey() ed25519.PublicKey {
	extToolLock.RLock()
	defer extToolLock.RUnlock()
	return extToolPub
}

// extToolSetPublicKey 更新控制器签名公钥（**仅内存，不落盘**）。
//
// 为什么不落盘（2026-09-19 决策，替换掉最初的"落盘以便离线验签"设计）：
// 磁盘上的公钥副本是这套信任链里**唯一可被本地攻击者单方面替换**的环节 ——
// 攻击者把 controller_ed25519.pub 换成自己的公钥，再放一个用自己私钥签的恶意工具，
// 节点就会"验签通过"。而任何与公钥同机器、同权限的完整性记录（hash / HMAC）都只是
// 提高门槛而非杜绝（能改公钥的进程同样能改记录）。
//
// 改为内存独有后**这个攻击面直接消失**：公钥只能来自控制器的 AES-GCM 认证通道，进程重启即清空。
// 代价是"节点重启后、控制器连上之前"外部工具不可用 —— 但那段窗口里节点本来也拉不到任务
// （任务由控制器下发），因此没有实际损失；且失败方向是"不可用"而不是"执行了恶意工具"，
// 属于正确的 fail-closed。
func extToolSetPublicKey(pubB64 string) error {
	pubB64 = strings.TrimSpace(pubB64)
	if pubB64 == "" {
		return fmt.Errorf("公钥为空")
	}
	b, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return fmt.Errorf("非法公钥格式（应为 base64 32 字节）")
	}
	extToolLock.Lock()
	extToolPub = ed25519.PublicKey(b)
	extToolLock.Unlock()
	return nil
}

// extToolClearPublicKey 清空内存公钥（**仅供单测**模拟"节点刚启动、控制器尚未下发公钥"）。
// 生产代码不调用：公钥只在收到控制器下发时写入，进程退出即随内存消失。
func extToolClearPublicKey() {
	extToolLock.Lock()
	extToolPub = nil
	extToolLock.Unlock()
}

// extToolPublicKeyB64 当前公钥的 base64 文本（上报给控制器核对，未加载返回空）
func extToolPublicKeyB64() string {
	pub := extToolPublicKey()
	if pub == nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(pub)
}

// ============================================================
// 包摘要（与控制器 config.ExtToolPackageDigest 逐字节一致）
// ============================================================

// extToolFindCaseCollision 在给定相对路径集合里查找"仅大小写不同"的冲突对（纯函数）。
// 抽成纯函数的原因：Windows 大小写不敏感，测试里造不出 `bin/Lib.dll` 与 `bin/lib.dll` 共存，
// 只有不碰文件系统才能确定性地验证判定逻辑。
func extToolFindCaseCollision(rels []string) (string, string, bool) {
	seen := make(map[string]string, len(rels))
	for _, rel := range rels {
		rel = filepath.ToSlash(strings.TrimSpace(rel))
		if rel == "" || rel == "sig.json" {
			continue
		}
		key := strings.ToLower(rel)
		if prev, dup := seen[key]; dup && prev != rel {
			return prev, rel, true
		}
		seen[key] = rel
	}
	return "", "", false
}

// extToolCheckPathCaseCollisions 检查工具目录内是否存在"仅大小写不同"的路径。
// 与控制器 config.CheckExtToolPathCaseCollisions 同口径：Windows 解压会互相覆盖，
// 导致节点上的文件集与签名内容不一致（表现为"验签失败"，根因却是跨平台大小写差异）。
func extToolCheckPathCaseCollisions(dir string) error {
	rels := make([]string, 0, 32)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		rels = append(rels, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return err
	}
	if prev, cur, hit := extToolFindCaseCollision(rels); hit {
		return fmt.Errorf("工具包内存在仅大小写不同的路径：%s 与 %s（Windows 解压会互相覆盖，导致验签失败）", prev, cur)
	}
	return nil
}

// extToolPackageDigest 计算工具目录的包摘要（32 字节）与参与文件数。
//
// 算法（必须与控制器侧完全一致，两侧各有固定夹具单测防漂移）：
//
//	h := sha256.New()
//	for _, f := range 目录内全部文件（相对路径按字节升序，排除 sig.json）:
//	    h.Write(斜杠分隔相对路径); h.Write("\n")
//	    h.Write(sha256hex(文件内容)); h.Write("\n")
//	digest = h.Sum(nil)
//
// **排序是承重结构**：`filepath.Walk` 只保证每个目录内按字典序，递归进入子目录会打乱全局顺序
// （例如 `a/b.txt` 会排在 `a.txt` 之前）。两侧若有一侧漏掉 sort，摘要就不一致、所有工具都装不上。
// 因此下面的 sort.Slice 不可删除；`TestExtToolPackageDigestSortIsLoadBearing` 专门用
// "Walk 顺序 ≠ 全局字典序"的夹具把这条不变量钉死。
func extToolPackageDigest(dir string) ([]byte, int, error) {
	type entry struct{ rel, path string }
	entries := make([]entry, 0, 16)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "sig.json" {
			return nil
		}
		if !extToolIsSafeRelPath(rel) {
			return fmt.Errorf("非法文件路径: %s", rel)
		}
		entries = append(entries, entry{rel: rel, path: path})
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if len(entries) == 0 {
		return nil, 0, fmt.Errorf("工具目录为空（无任何文件）")
	}
	if len(entries) > extToolMaxFileCount {
		return nil, 0, fmt.Errorf("工具文件数超过上限 %d", extToolMaxFileCount)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })

	h := sha256.New()
	for _, e := range entries {
		data, rerr := os.ReadFile(e.path)
		if rerr != nil {
			return nil, 0, rerr
		}
		if len(data) > extToolMaxFileBytes {
			return nil, 0, fmt.Errorf("文件超过 %dMB 上限: %s", extToolMaxFileBytes>>20, e.rel)
		}
		sum := sha256.Sum256(data)
		h.Write([]byte(e.rel))
		h.Write([]byte("\n"))
		h.Write([]byte(hex.EncodeToString(sum[:])))
		h.Write([]byte("\n"))
	}
	return h.Sum(nil), len(entries), nil
}

// extToolIsSafeRelPath 校验工具包内相对路径安全（拒绝绝对路径 / .. 越界 / 盘符前缀）
func extToolIsSafeRelPath(rel string) bool {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return false
	}
	// 前导分隔符一律拒绝（Windows 上 `\abs` 不被 IsAbs 判为绝对，但 zip 条目以分隔符
	// 开头本身即异常构造；与控制器 config.ExtToolIsSafeRelPath 保持同一口径）
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return false
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || clean == ".." {
		return false
	}
	if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" {
		return false
	}
	if strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// extToolPathWithin 判断 abs 是否位于 base 内部（解压越界防护第二道闸）
func extToolPathWithin(base, abs string) bool {
	base = filepath.Clean(base)
	abs = filepath.Clean(abs)
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// ============================================================
// 验签
// ============================================================

// extToolVerifyDir 校验工具目录签名，返回 (签名状态, sig.json 内容)。
// expectedPub 必须显式传入控制器公钥——**绝不使用 sig.json 自带的 userPubkey**。
func extToolVerifyDir(dir string, expectedPub ed25519.PublicKey) (string, *conf.ExtToolSigInfo) {
	sig, err := extToolReadSig(dir)
	if err != nil || sig == nil {
		return conf.ExtToolSignUnsigned, nil
	}
	if strings.TrimSpace(sig.UserSignature) == "" {
		return conf.ExtToolSignUnsigned, sig
	}
	if expectedPub == nil {
		// 尚无控制器公钥：一律判为未通过（宁可不可用，也不能无凭据放行）
		return conf.ExtToolSignFailed, sig
	}
	digest, _, derr := extToolPackageDigest(dir)
	if derr != nil {
		return conf.ExtToolSignFailed, sig
	}
	if !strings.EqualFold(hex.EncodeToString(digest), strings.TrimSpace(sig.PackageHash)) {
		// 摘要不符：目录内文件被增删改（典型场景=往已签名工具里塞了额外 DLL）
		return conf.ExtToolSignFailed, sig
	}
	sigBytes, derr2 := base64.StdEncoding.DecodeString(strings.TrimSpace(sig.UserSignature))
	if derr2 != nil || !ed25519.Verify(expectedPub, digest, sigBytes) {
		return conf.ExtToolSignFailed, sig
	}
	return conf.ExtToolSignVerified, sig
}

// extToolReadManifest 读取 tool.json（不存在返回 nil, nil）
func extToolReadManifest(dir string) (*conf.ExtToolManifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, "tool.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var m conf.ExtToolManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("tool.json 解析失败: %w", err)
	}
	return &m, nil
}

// extToolReadSig 读取 sig.json（不存在返回 nil, nil）
func extToolReadSig(dir string) (*conf.ExtToolSigInfo, error) {
	data, err := os.ReadFile(filepath.Join(dir, "sig.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var s conf.ExtToolSigInfo
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("sig.json 解析失败: %w", err)
	}
	return &s, nil
}

// extToolWriteSig 原子写 sig.json
func extToolWriteSig(dir string, sig *conf.ExtToolSigInfo) error {
	data, err := json.MarshalIndent(sig, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "sig.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "sig.json"))
}

// extToolWriteManifest 原子写 tool.json
func extToolWriteManifest(dir string, m *conf.ExtToolManifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "tool.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "tool.json"))
}

// extToolNormalizeName 规范化工具名（=目录名）；非法返回空串
func extToolNormalizeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if len(s) < 3 || len(s) > extToolMaxNameLen {
		return ""
	}
	if s[0] < 'a' || s[0] > 'z' {
		return ""
	}
	for _, c := range s {
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
		if !ok {
			return ""
		}
	}
	return s
}

// extToolNormalizeRuntime 规范化运行时类型（空值默认 exec；wasi 视为 wasm 别名，与控制器同口径）
func extToolNormalizeRuntime(rt string) string {
	switch strings.ToLower(strings.TrimSpace(rt)) {
	case conf.ExtToolRuntimeWasm, "wasi":
		return conf.ExtToolRuntimeWasm
	default:
		return conf.ExtToolRuntimeExec
	}
}

// extToolNormalizePerm 规范化权限等级到 0/1/2
func extToolNormalizePerm(p int) int {
	if p < 0 {
		return 0
	}
	if p > 2 {
		return 2
	}
	return p
}

// extToolNormalizeTimeout 规范化执行超时（秒）：默认 60，区间 [5, 600]
func extToolNormalizeTimeout(sec int) int {
	if sec <= 0 {
		return extToolDefaultTimeout
	}
	if sec < 5 {
		return 5
	}
	if sec > 600 {
		return 600
	}
	return sec
}

// ============================================================
// 加载 / 重扫
// ============================================================

// InitExternalTools 启动初始化（main 中在依赖注入之后调用）：
// 恢复磁盘上的控制器公钥 → 扫描外部工具目录 → 只把验签通过的工具注册进内存注册表。
// 未签名/验签失败的目录**不加载**，但会被记入最近一次清单，供控制器/GUI 告警与授权签名。
func InitExternalTools() {
	_ = os.MkdirAll(extToolRootDir(), 0o755)
	// 注意：这里**不加载任何磁盘公钥**（见 extToolSetPublicKey 的说明）。
	// 启动时内存公钥为空 → 所有已签名工具暂判 verify_failed、不注册；控制器连上并下发公钥
	//（AiExternalToolSetKey）后重扫即恢复。失败方向是"不可用"，不是"放行了别人的工具"。
	ReloadExternalTools()
}

// ReloadExternalTools 重扫外部工具目录并重建注册表（安装/删除/密钥变更/授权签名后调用）。
// 返回本次验签通过的工具数。
func ReloadExternalTools() int {
	pub := extToolPublicKey()
	root := extToolRootDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		extToolLock.Lock()
		extToolLoaded = make(map[string]*loadedExtTool)
		extToolLastReport = []conf.AiExtToolItem{}
		extToolLock.Unlock()
		return 0
	}

	loaded := make(map[string]*loadedExtTool)
	report := make([]conf.AiExtToolItem, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		toolDir := e.Name()
		if strings.HasPrefix(toolDir, ".") { //.staging 等内部目录
			continue
		}
		dir := filepath.Join(root, toolDir)
		item := conf.AiExtToolItem{ToolDir: toolDir, Name: toolDir, Runtime: conf.ExtToolRuntimeExec, TimeoutSec: extToolDefaultTimeout}
		man, merr := extToolReadManifest(dir)
		if merr != nil {
			item.Error = merr.Error()
		}
		if man != nil {
			if n := extToolNormalizeName(man.Name); n != "" {
				item.Name = n
			}
			item.Description = man.Description
			item.Usage = man.Usage
			item.Entry = man.Entry
			item.Runtime = extToolNormalizeRuntime(man.Runtime)
			item.Version = man.Version
			item.Perm = extToolNormalizePerm(man.Perm)
			item.TimeoutSec = extToolNormalizeTimeout(man.TimeoutSec)
		} else if item.Error == "" {
			item.Error = "缺少 tool.json"
		}
		status, sig := extToolVerifyDir(dir, pub)
		item.SignStatus = status
		if sig != nil {
			item.PackageHash = sig.PackageHash
			item.SignSource = sig.SignSource
			item.SignNote = sig.SignNote
			item.FileCount = sig.FileCount
		}
		if item.FileCount == 0 {
			if _, n, derr := extToolPackageDigest(dir); derr == nil {
				item.FileCount = n
			}
		}
		report = append(report, item)

		// 只有"验签通过 + 清单完整 + 入口存在"三者齐备才注册为可调用工具
		if status != conf.ExtToolSignVerified || man == nil {
			continue
		}
		if item.Error != "" || strings.TrimSpace(man.Entry) == "" {
			continue
		}
		entryPath := filepath.Join(dir, filepath.FromSlash(man.Entry))
		if !extToolPathWithin(dir, entryPath) {
			continue
		}
		if st, serr := os.Stat(entryPath); serr != nil || st.IsDir() {
			continue
		}
		name := extToolNormalizeName(man.Name)
		if name == "" {
			name = toolDir
		}
		m := *man
		m.Name = name
		m.Runtime = extToolNormalizeRuntime(man.Runtime)
		m.Perm = extToolNormalizePerm(man.Perm)
		m.TimeoutSec = extToolNormalizeTimeout(man.TimeoutSec)
		loaded[name] = &loadedExtTool{Dir: dir, Manifest: m, Pub: pub}
	}

	extToolLock.Lock()
	extToolLoaded = loaded
	extToolLastReport = report
	extToolLock.Unlock()

	conf.LogInfo(conf.LogOption{}, "[AiAgent] external tool scan: %d dir(s), %d registered (signature verified)", len(report), len(loaded))
	return len(loaded)
}

// ExternalToolInventory 生成上报给控制器的外部工具清单（含未通过验签的项）
func ExternalToolInventory() conf.AiExtToolInventory {
	extToolLock.RLock()
	report := make([]conf.AiExtToolItem, len(extToolLastReport))
	copy(report, extToolLastReport)
	extToolLock.RUnlock()
	return conf.AiExtToolInventory{
		NodeUUID: conf.GConf.UUID,
		KeyPub:   extToolPublicKeyB64(),
		RootDir:  extToolRootDir(),
		Tools:    report,
	}
}

// ExternalToolCatalog 外部工具目录（供 ToolCatalog 合并上报：GUI 据此展示签名状态）。
// 注意这里报告的是**磁盘实况**（含未签名项），而注册进 AI 工具表的只有验签通过的——
// GUI 需要看到未签名项才能提示用户"这些可能是恶意工具"。
func ExternalToolCatalog() []conf.AiToolInfo {
	extToolLock.RLock()
	defer extToolLock.RUnlock()
	out := make([]conf.AiToolInfo, 0, len(extToolLastReport))
	for _, it := range extToolLastReport {
		out = append(out, conf.AiToolInfo{
			Name:        it.Name,
			Description: it.Description,
			Perm:        it.Perm,
			External:    true,
			ToolDir:     it.ToolDir,
			SignStatus:  it.SignStatus,
			Runtime:     it.Runtime,
			Usage:       it.Usage,
		})
	}
	return out
}

// externalToolRegistry 把已加载（验签通过）的外部工具构造为 Tool 注册表条目。
// 每次 buildToolRegistry 都会调用（会话创建时），因此读的是内存快照，不做磁盘 IO。
func externalToolRegistry() []*Tool {
	extToolLock.RLock()
	defer extToolLock.RUnlock()
	if len(extToolLoaded) == 0 {
		return nil
	}
	names := make([]string, 0, len(extToolLoaded))
	for n := range extToolLoaded {
		names = append(names, n)
	}
	sort.Strings(names) //稳定顺序：模型看到的工具表不随 map 遍历抖动
	out := make([]*Tool, 0, len(names))
	for _, n := range names {
		et := extToolLoaded[n]
		dir := et.Dir
		toolDir := filepath.Base(dir)
		m := et.Manifest
		out = append(out, &Tool{
			Name:        m.Name,
			Description: extToolDescription(m),
			Parameters:  extToolParameters(m),
			Perm:        PermLevel(extToolNormalizePerm(m.Perm)),
			External:    true,
			ToolDir:     toolDir,
			Execute: func(ctx context.Context, args map[string]any, s *Session) ToolResult {
				return executeExternalTool(ctx, dir, m, args)
			},
		})
	}
	return out
}

// extToolDescription 组装给模型看的工具描述（描述 + 使用方法 + 外部工具来源提示）
func extToolDescription(m conf.ExtToolManifest) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(m.Description))
	if u := strings.TrimSpace(m.Usage); u != "" {
		b.WriteString("\n\n【使用方法】\n")
		b.WriteString(u)
	}
	b.WriteString("\n\n【参数】以 JSON 对象传入，工具从标准输入读取该 JSON。")
	if len(m.Parameters) == 0 {
		b.WriteString("本工具未声明参数结构，请按【使用方法】中的说明构造字段。")
	}
	b.WriteString("\n【返回】工具写入标准输出的文本即为观察结果（过长会被截断）。")
	if m.Runtime == conf.ExtToolRuntimeWasm {
		b.WriteString("\n【运行时】WASI wasm 模块（沙箱执行，无系统调用权限）。")
	}
	return b.String()
}

// extToolParameters 参数 schema（未声明时给一个宽松对象，避免模型因 schema 缺失而拒调）
func extToolParameters(m conf.ExtToolManifest) map[string]any {
	if len(m.Parameters) > 0 {
		return m.Parameters
	}
	return map[string]any{
		"type":                 "object",
		"properties":           map[string]any{},
		"additionalProperties": true,
	}
}

// ============================================================
// 执行
// ============================================================

// executeExternalTool 执行外部工具（调用时复验签名 + 超时 + 输出截断）。
//
// 为什么每次调用都复验：工具加载（验签）与真正执行之间存在时间窗，
// 攻击者可在这段时间把目录里的 DLL 换成恶意的。只验一次挡不住这种 TOCTOU。
func executeExternalTool(ctx context.Context, dir string, m conf.ExtToolManifest, args map[string]any) ToolResult {
	pub := extToolPublicKey()
	status, _ := extToolVerifyDir(dir, pub)
	if status != conf.ExtToolSignVerified {
		msg := "外部工具 [" + m.Name + "] 签名校验未通过（" + status + "），已拒绝执行。" +
			"该工具可能在加载后被修改，请在 GUI 中重新下发或授权签名。"
		conf.LogWarn(conf.LogOption{}, "[AiAgent] external tool [%s] refused at call time: signature status=%s", m.Name, status)
		return ToolResult{Success: false, Output: msg}
	}
	entryPath := filepath.Join(dir, filepath.FromSlash(m.Entry))
	if !extToolPathWithin(dir, entryPath) {
		return ToolResult{Success: false, Output: "外部工具入口路径非法: " + m.Entry}
	}
	if st, err := os.Stat(entryPath); err != nil || st.IsDir() {
		return ToolResult{Success: false, Output: "外部工具入口文件不存在: " + m.Entry}
	}
	// 参数 JSON 是 exec 与 wasm 两种运行时统一的输入 ABI
	argsJSON, jerr := json.Marshal(args)
	if jerr != nil || len(argsJSON) == 0 {
		argsJSON = []byte("{}")
	}

	timeout := time.Duration(extToolNormalizeTimeout(m.TimeoutSec)) * time.Second
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if m.Runtime == conf.ExtToolRuntimeWasm {
		return runExtToolWasm(runCtx, entryPath, dir, m, argsJSON)
	}
	return runExtToolExec(runCtx, entryPath, dir, m, argsJSON)
}

// runExtToolExec 以子进程方式执行外部工具（多 DLL 工具即"入口 exe + 同目录 DLL"）。
// 工作目录固定为工具目录，使相对路径依赖（DLL/配置/资源）能被入口程序自行找到。
func runExtToolExec(ctx context.Context, entryPath, dir string, m conf.ExtToolManifest, argsJSON []byte) ToolResult {
	args := make([]string, 0, len(m.Args))
	args = append(args, m.Args...)
	cmd := exec.CommandContext(ctx, entryPath, args...)
	cmd.Dir = dir
	// 参数 JSON 走 stdin（与 wasm 同一 ABI）；显式提供 stdin 防止子进程读到父进程终端输入
	cmd.Stdin = bytes.NewReader(argsJSON)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()

	out := stdout.String()
	errText := stderr.String()
	if ctx.Err() == context.DeadlineExceeded {
		return ToolResult{Success: false, Output: fmt.Sprintf("外部工具执行超时（%ds），已终止。\n%s", extToolNormalizeTimeout(m.TimeoutSec), truncateExtToolOutput(errText))}
	}
	if err != nil {
		return ToolResult{Success: false, Output: "外部工具执行失败: " + err.Error() + "\n" + truncateExtToolOutput(errText)}
	}
	if strings.TrimSpace(out) == "" && strings.TrimSpace(errText) != "" {
		// 有些工具把结果写到 stderr：回传给模型而不是丢弃
		out = errText
	}
	return ToolResult{Success: true, Output: truncateExtToolOutput(out)}
}

// runExtToolWasm 用 wazero 执行 WASI 命令模块（纯 Go，无 CGo）。
// ABI：模块从 stdin 读参数 JSON，向 stdout 写结果文本（与控制器 wasmPlugin 同思路）。
func runExtToolWasm(ctx context.Context, entryPath, dir string, m conf.ExtToolManifest, argsJSON []byte) ToolResult {
	wasmBytes, err := os.ReadFile(entryPath)
	if err != nil {
		return ToolResult{Success: false, Output: "读取 wasm 失败: " + err.Error()}
	}
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCloseOnContextDone(true))
	defer func() { _ = rt.Close(context.Background()) }()
	if _, ierr := wasi_snapshot_preview1.Instantiate(ctx, rt); ierr != nil {
		return ToolResult{Success: false, Output: "初始化 WASI 失败: " + ierr.Error()}
	}
	compiled, cerr := rt.CompileModule(ctx, wasmBytes)
	if cerr != nil {
		return ToolResult{Success: false, Output: "编译 wasm 失败: " + cerr.Error()}
	}
	defer func() { _ = compiled.Close(context.Background()) }()

	argsJSON2 := argsJSON
	var stdout, stderr bytes.Buffer
	cfg := wazero.NewModuleConfig().
		WithArgs(m.Name).
		// 真实时钟/睡眠（2026-10-15，见 CLAUDE.md 3.656）：wazero 默认是「假时钟 + Sleep 立即返回」，
		// 不开这三项时**插件/来宾 wasm 里的 time.Sleep 不等待、time.Now() 被冻结**。
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().
		WithStdin(bytes.NewReader(argsJSON2)).
		WithStdout(&stdout).
		WithStderr(&stderr).
		WithFSConfig(wazero.NewFSConfig().WithDirMount(dir, "/tool")) //工具目录挂到 /tool，便于读取自带资源
	mod, merr := rt.InstantiateModule(ctx, compiled, cfg)
	if merr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return ToolResult{Success: false, Output: fmt.Sprintf("外部工具执行超时（%ds），已终止。", extToolNormalizeTimeout(m.TimeoutSec))}
		}
		return ToolResult{Success: false, Output: "实例化 wasm 失败: " + merr.Error()}
	}
	defer func() { _ = mod.Close(context.Background()) }()

	out := stdout.String()
	if strings.TrimSpace(out) == "" {
		out = stderr.String()
	}
	return ToolResult{Success: true, Output: truncateExtToolOutput(out)}
}

// truncateExtToolOutput 截断外部工具输出（回传模型的文本有上限，避免撑爆上下文）
func truncateExtToolOutput(s string) string {
	if len(s) <= extToolMaxOutputBytes {
		return s
	}
	return s[:extToolMaxOutputBytes] + "\n...[输出过长已截断]"
}

// ============================================================
// 控制器指令处理
// ============================================================

// InstallExternalTool 安装（或覆盖）一个外部工具包（AiCmdExtToolInstall）。
//
// 关键顺序：先解压到暂存目录 → 写签名 → **在暂存目录内验签** → 才改名到正式目录。
// 先落盘后验签会让"未验签的工具"短暂出现在扫描范围内，故一律在暂存区完成验证。
//
// 另一条同样重要的约束：**验签之后绝不改写包内任何文件**。
// 包内 tool.json 就是签名覆盖的内容，若在这里用 req.Manifest 重新序列化写回，
// 字节可能与控制器写的不完全一致（字段归一化/缩进差异）→ 摘要失配 → 安装必然失败。
// 因此 req.Manifest 仅用于日志与一致性核对，**权威来源是包内 tool.json**。
func InstallExternalTool(req conf.AiExtToolInstallReq) error {
	toolDir := extToolNormalizeName(req.ToolDir)
	if toolDir == "" {
		return fmt.Errorf("工具名非法: %s", req.ToolDir)
	}
	if req.Sig == nil {
		return fmt.Errorf("安装载荷缺少 sig")
	}
	// 一致性核对（不写盘，只报警）：控制器下发的清单名应与目录名一致
	if req.Manifest != nil && strings.TrimSpace(req.Manifest.Name) != "" {
		if extToolNormalizeName(req.Manifest.Name) != toolDir {
			return fmt.Errorf("载荷清单名(%s)与工具目录名(%s)不一致", req.Manifest.Name, toolDir)
		}
	}
	zipData, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.ZipBase64))
	if err != nil || len(zipData) == 0 {
		return fmt.Errorf("工具包 base64 无效或为空")
	}
	if len(zipData) > extToolMaxPackageBytes {
		return fmt.Errorf("工具包超过 %dMB 上限", extToolMaxPackageBytes>>20)
	}
	// 控制器随包下发的公钥优先落盘：保证本次验签用的就是签发者的公钥
	if strings.TrimSpace(req.Pubkey) != "" {
		if perr := extToolSetPublicKey(req.Pubkey); perr != nil {
			return fmt.Errorf("控制器公钥非法: %w", perr)
		}
	}

	if err := os.MkdirAll(extToolStagingDir(), 0o755); err != nil {
		return err
	}
	staging := filepath.Join(extToolStagingDir(), toolDir+"-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	defer func() { _ = os.RemoveAll(staging) }()
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	if _, _, uerr := extToolUnpackZip(zipData, staging); uerr != nil {
		return fmt.Errorf("解压工具包失败: %w", uerr)
	}
	// 跨平台大小写冲突：Windows 解压会互相覆盖 → 文件集与签名内容不一致 → 验签必失败。
	// 在这里挡掉并说清原因，比让节点报一句"验签失败"让用户去猜便宜得多。
	if cerr := extToolCheckPathCaseCollisions(staging); cerr != nil {
		return cerr
	}
	if werr := extToolWriteSig(staging, req.Sig); werr != nil {
		return werr
	}
	// 暂存目录内验签：通过才允许进入正式目录
	status, _ := extToolVerifyDir(staging, extToolPublicKey())
	if status != conf.ExtToolSignVerified {
		return fmt.Errorf("工具包签名校验未通过（%s），已拒绝安装", status)
	}
	// 包内清单必须存在且可解析（否则注册不出工具，装上去也只是占位）
	man, merr := extToolReadManifest(staging)
	if merr != nil {
		return merr
	}
	if man == nil {
		return fmt.Errorf("工具包内缺少 tool.json（清单是签名内容的一部分，必须随包提供）")
	}
	entry := filepath.ToSlash(strings.TrimSpace(man.Entry))
	if entry == "" {
		return fmt.Errorf("工具包内 tool.json 未声明 entry（入口文件）")
	}
	if !extToolIsSafeRelPath(entry) {
		return fmt.Errorf("入口路径非法: %s", entry)
	}
	entryPath := filepath.Join(staging, filepath.FromSlash(entry))
	if !extToolPathWithin(staging, entryPath) {
		return fmt.Errorf("入口路径越界: %s", entry)
	}
	if st, serr := os.Stat(entryPath); serr != nil || st.IsDir() {
		return fmt.Errorf("入口文件不存在: %s", entry)
	}

	finalDir := extToolDirPath(toolDir)
	if err := os.RemoveAll(finalDir); err != nil {
		return err
	}
	if err := os.Rename(staging, finalDir); err != nil {
		return err
	}
	ReloadExternalTools()
	conf.LogInfo(conf.LogOption{}, "[AiAgent] external tool [%s] installed (name=%s runtime=%s entry=%s)",
		toolDir, man.Name, extToolNormalizeRuntime(man.Runtime), entry)
	return nil
}

// DeleteExternalTool 删除一个外部工具目录（AiCmdExtToolDelete）
func DeleteExternalTool(toolDirRaw string) error {
	toolDir := extToolNormalizeName(toolDirRaw)
	if toolDir == "" {
		return fmt.Errorf("工具名非法: %s", toolDirRaw)
	}
	dir := extToolDirPath(toolDir)
	if _, err := os.Stat(dir); err != nil {
		// 目录不存在视为删除成功（幂等：控制器广播删除时本节点可能从未安装）
		ReloadExternalTools()
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	ReloadExternalTools()
	conf.LogInfo(conf.LogOption{}, "[AiAgent] external tool [%s] deleted", toolDir)
	return nil
}

// ApplyExtToolKey 应用控制器下发的签名公钥（AiCmdExtToolSetKey）。
// 必须重扫：控制器换钥后，旧密钥签发的工具要立刻被重判为 verify_failed（不能继续放行）。
func ApplyExtToolKey(pubB64 string) error {
	if err := extToolSetPublicKey(pubB64); err != nil {
		return err
	}
	ReloadExternalTools()
	return nil
}

// ApplyExtToolSignGrant 应用控制器的补签名授权（AiCmdExtToolSignGrant）。
// 三步校验（缺一不可）：
//  1. 授权令牌 Auth 必须由控制器为本 toolDir + 本摘要签发且未过期；
//  2. 本地重算包摘要必须与授权里的 PackageHash 一致（防授权后文件被替换）；
//  3. Signature 必须对摘要验签有效。
//
// 这样"控制器授权签名"不会被挪用为任意内容的签名预言机：攻击者即使截获一次授权，
// 也只能给当时那一份内容补签名，且 10 分钟后令牌失效。
func ApplyExtToolSignGrant(g conf.AiExtToolSignGrant) error {
	toolDir := extToolNormalizeName(g.ToolDir)
	if toolDir == "" {
		return fmt.Errorf("工具名非法: %s", g.ToolDir)
	}
	pub := extToolPublicKey()
	if pub == nil {
		return fmt.Errorf("尚未收到控制器签名公钥，无法校验授权")
	}
	hash := strings.ToLower(strings.TrimSpace(g.PackageHash))
	// 1. 授权令牌：绑定 toolDir + digest + 过期时间，由控制器私钥签发
	if g.Expire < time.Now().Unix() {
		return fmt.Errorf("授权令牌已过期")
	}
	authSig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(g.Auth))
	if err != nil || len(authSig) != ed25519.SignatureSize {
		return fmt.Errorf("授权令牌格式非法")
	}
	if !ed25519.Verify(pub, []byte(extToolAuthMessage(toolDir, hash, g.Expire)), authSig) {
		return fmt.Errorf("授权令牌验签失败（非本机控制器签发或内容被篡改）")
	}
	// 2. 本地重算摘要：确保授权针对的就是当前磁盘上的这份内容
	dir := extToolDirPath(toolDir)
	if _, serr := os.Stat(dir); serr != nil {
		return fmt.Errorf("工具目录不存在: %s", toolDir)
	}
	digest, count, derr := extToolPackageDigest(dir)
	if derr != nil {
		return fmt.Errorf("计算包摘要失败: %w", derr)
	}
	if hex.EncodeToString(digest) != hash {
		return fmt.Errorf("包摘要与授权不一致（工具文件在授权后被修改，已拒绝签名）")
	}
	// 3. 摘要签名有效性
	sigBytes, derr2 := base64.StdEncoding.DecodeString(strings.TrimSpace(g.Signature))
	if derr2 != nil || !ed25519.Verify(pub, digest, sigBytes) {
		return fmt.Errorf("摘要签名校验失败")
	}
	man, _ := extToolReadManifest(dir)
	toolName := toolDir
	if man != nil && strings.TrimSpace(man.Name) != "" {
		toolName = man.Name
	}
	sig := &conf.ExtToolSigInfo{
		ToolName:      toolName,
		PackageHash:   hash,
		UserPubkey:    base64.StdEncoding.EncodeToString(pub),
		UserSignature: strings.TrimSpace(g.Signature),
		SignStatus:    conf.ExtToolSignVerified,
		SignSource:    conf.ExtToolSourceController,
		FileCount:     count,
		SignTime:      time.Now().Format(time.RFC3339),
		SignNote:      strings.TrimSpace(g.SignNote),
	}
	if err := extToolWriteSig(dir, sig); err != nil {
		return err
	}
	ReloadExternalTools()
	conf.LogInfo(conf.LogOption{}, "[AiAgent] external tool [%s] signed by controller grant (packageHash=%s)", toolDir, hash)
	return nil
}

// extToolAuthMessage 授权令牌签名原文（必须与控制器 config.extToolAuthMessage 逐字一致）
func extToolAuthMessage(toolDir, packageHash string, expireUnix int64) string {
	return extToolAuthScope + "|" + strings.ToLower(strings.TrimSpace(toolDir)) + "|" +
		strings.ToLower(strings.TrimSpace(packageHash)) + "|" + strconv.FormatInt(expireUnix, 10)
}

// extToolUnpackZip 安全解压（路径穿越 + 大小/数量上限），返回 (文件数, 总字节数)
func extToolUnpackZip(zipData []byte, dest string) (int, int64, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return 0, 0, fmt.Errorf("zip 解析失败: %w", err)
	}
	count := 0
	var total int64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rel := filepath.ToSlash(f.Name)
		if !extToolIsSafeRelPath(rel) {
			return count, total, fmt.Errorf("非法路径: %s", f.Name)
		}
		clean := filepath.Clean(filepath.FromSlash(rel))
		target := filepath.Join(dest, clean)
		if !extToolPathWithin(dest, target) {
			return count, total, fmt.Errorf("路径越界: %s", f.Name)
		}
		count++
		if count > extToolMaxFileCount {
			return count, total, fmt.Errorf("工具文件数超过上限 %d", extToolMaxFileCount)
		}
		rc, oerr := f.Open()
		if oerr != nil {
			return count, total, oerr
		}
		// 读上限+1 字节：超过上限即报错（而不是静默截断，截断会让签名与内容不一致）
		data, rerr := io.ReadAll(io.LimitReader(rc, extToolMaxFileBytes+1))
		_ = rc.Close()
		if rerr != nil {
			return count, total, rerr
		}
		if len(data) > extToolMaxFileBytes {
			return count, total, fmt.Errorf("解压文件超过 %dMB 上限: %s", extToolMaxFileBytes>>20, f.Name)
		}
		total += int64(len(data))
		if total > extToolMaxPackageBytes {
			return count, total, fmt.Errorf("解压后总大小超过 %dMB 上限", extToolMaxPackageBytes>>20)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return count, total, err
		}
		// 0644 而非 0755：不默认给可执行位。exec 工具由宿主显式执行（见 runExtToolExec），
		// 无需依赖文件系统执行权限；这样即使误投一个 shell 脚本也不会被别的进程顺手执行。
		if werr := os.WriteFile(target, data, 0o644); werr != nil {
			return count, total, werr
		}
	}
	if count == 0 {
		return 0, 0, fmt.Errorf("zip 内没有文件")
	}
	return count, total, nil
}
