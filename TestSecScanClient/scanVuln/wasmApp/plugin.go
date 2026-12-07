package wasmApp

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 应用插件（WASM）元数据与加载
//
// 与「漏洞 WASM POC」（wasmScan 包）不同，应用插件是**常驻业务插件**：
//   1. 由控制器从插件商店下载后经 AddPluginPackage 下发，保存到 scan-poc/plugin/<uuid>/；
//   2. 通过「导出函数名」声明自己实现的能力，宿主只调用**确实导出了**的钩子函数；
//   3. 钩子函数统一使用「应用_」前缀命名（如 应用_OnTcpDataReceived），
//      没有导出对应函数的插件不会被调用，避免无效调用占用资源与时间。
//
// 目录布局（与控制器/插件商店标准结构对齐）：
//   scan-poc/plugin/<uuid>/build/scan.wasm        ← 扫描目标构建产物（必填）
//   scan-poc/plugin/<uuid>/plugin.config.json     ← 插件 Key/Value 配置（可缺省）
//   scan-poc/plugin/<uuid>/language-<lang>.json   ← 插件语言包（confType 已加载）
//   scan-poc/plugin/<uuid>/sig.json               ← 可选签名信息（市场签名后）
//
// 兼容历史布局：scan-poc/plugin/<uuid>/Plugin/scan/<uuid>/build/scan.wasm
// ============================================================

// 签名状态常量（与 wasmScan / 控制器 wasmPlugin 保持一致）
const (
	SignVerified = "verified"      // 签名验证通过，可加载执行
	SignFailed   = "verify_failed" // 签名验证失败，禁止加载
	// SignUnsigned 无签名（2026-11-07 起安装链路已闭环：控制器在插件下载后自动用本机
	// 密钥签名，InstallPlugin 对未签名/签名不匹配的插件拒绝分发——正常链路不会再有
	// unsigned 包到达节点；本状态保留放行是为了兼容手工拷贝目录的存量场景）
	SignUnsigned = "unsigned"
)

// 应用插件新增能力点（[INIT] capabilities 声明，双通道机制沿用）
const (
	CapToolsExec = "tools.exec" // 调用外部工具（app_exec_tool，需 GUI 授权）
	CapFSRead    = "fs.read"    // 读取插件目录内文件（app_read_file）
	CapFSWrite   = "fs.write"   // 写入插件目录内文件（app_write_file）
)

// WasmSigInfo 插件签名信息（字段与 wasmScan.WasmSigInfo 一致）
type WasmSigInfo struct {
	UserPubkey    string `json:"userPubkey"`    // Ed25519 公钥 base64
	UserSignature string `json:"userSignature"` // 对 wasm 全部字节的 Ed25519 签名 base64
	SignStatus    string `json:"signStatus"`    // 列表展示用（signed/unsigned）
}

// Plugin 一个已加载的应用 WASM 插件
type Plugin struct {
	UUID       string            // 插件唯一标识（poc/plugin 下的目录名）
	Name       string            // 插件名称（暂用 UUID 兜底，info.yaml 在扫描节点未下发）
	Dir        string            // 插件根目录（文件沙箱/工具目录基准）
	WasmPath   string            // build/*.wasm 绝对路径
	SignStatus string            // verified / verify_failed / unsigned
	Config     map[string]string // plugin.config.json 配置（可缺省）
	// Capabilities 已检测到的钩子能力表（key 为完整导出名，如 "应用_OnTcpDataReceived"）。
	// 由运行时编译后写入；调用钩子前先查这张表，**没有实现的能力绝不调用**。
	Capabilities map[string]bool
	// Declared [INIT] 能力声明表（key 为能力名，如 "应用_OnTcpDataReceived"）。
	// 与控制器 wasmPlugin 一致：插件在 [INIT] 行声明实现的能力点，宿主每次钩子
	// 执行后解析刷新；最终是否调用仍以「实际导出了对应钩子」为准。
	Declared map[string]bool
	// Tools [INIT] 声明的外部工具清单（{name, runtime}，工具位于 Dir/tools/<name>/）
	Tools []ToolDecl
	// FsAccess 插件声明的系统文件访问清单（fsaccess.json，可缺省；缺省=无外部访问能力）
	FsAccess *FsAccessFile
	// FsGrants 该插件已获授权的条目（entryID → 授权模式 read/write/readwrite）。
	// 由控制器下发、管理员逐条开启；**不随插件包分发**，缺省为空表（全关）。
	FsGrants map[string]string
}

// ToolDecl 插件声明的外部工具
type ToolDecl struct {
	Name    string `json:"name"`    // 工具名（tools/<name>/ 目录）
	Runtime string `json:"runtime"` // python / java / ""（决定 PATH 前缀）
}

// appPluginRoot 返回扫描节点应用插件根目录：<运行目录>/scan-poc/plugin。
//
// ⚠️ 2026-10-15 修（真机排查的真实缺陷）：此前返回 `conf.PocRootDir()`，而它等于
// `<运行目录>/scan-poc` —— 比插件实际所在的目录**少一层 `/plugin`**：
//   - 落盘：`scanFun.PluginPackage` 解压到 `filepath.Join(conf.PocRootDir(), "plugin", uuid)`；
//   - 初始化：`scanFun.Init` 建 `conf.PocRootDir()+"/plugin"`；
//   - 语言包：`conf.LoadPluginLanguages(conf.PocRootDir()+"/plugin")`。
//
// 于是 `LoadAll` 扫的是 `scan-poc` 这一层（里面只有 `go/`、`plugin/`、`yaml/` …），
// 把 `plugin/` 当成"插件目录"去找 `plugin/build/*.wasm` ⇒ **一个插件都加载不出来**。
//
// 为什么难发现：`LoadAll` 是**完全静默**的——`m.plugins` 为空时所有钩子
// （TaskStart/TaskPacket/TaskEnd/MITM/TCP）在第一道 capability 判断处就返回，
// 连"编译失败/执行失败"都不会打，日志里一条插件相关记录都没有。现场表现是
// "GUI 里插件已启用、节点日志里毫无痕迹、插件完全不生效"（用户报障：sqlmap 注入检测）。
// 本轮受影响的不止 sqlmap，`plugin-exttools`、`plugin-hostsdns-0001` 同样从未加载过。
//
// 护栏：scanVuln/wasmApp/pluginroot_test.go。
func appPluginRoot() string {
	return conf.PocRootDir() + "/plugin"
}

// confGetDir 读取扫描节点运行目录（走 confType.GetDIr，避免与 scanFun 产生包循环）
func confGetDir() string {
	return conf.GetDIr()
}

// scanPluginRoot 扫描应用插件根目录，返回发现的全部扫描目标插件。
// 兼容两种布局：
//
//	root/<uuid>/build/scan.wasm                         （AddPluginPackage 标准解压结果）
//	root/<uuid>/Plugin/scan/<uuid>/build/scan.wasm      （历史完整 zip 解压位置）
func scanPluginRoot(root string) []*Plugin {
	var out []*Plugin
	seen := map[string]bool{}
	collect := func(scanDir string) {
		entries, err := os.ReadDir(scanDir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || seen[e.Name()] {
				continue
			}
			p := loadOnePlugin(filepath.Join(scanDir, e.Name()))
			if p != nil {
				seen[p.UUID] = true
				out = append(out, p)
			}
		}
	}
	top, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	for _, e := range top {
		if !e.IsDir() {
			continue
		}
		if e.Name() == "Plugin" {
			// 历史布局：root/Plugin/scan/<uuid>
			collect(filepath.Join(root, "Plugin", "scan"))
			continue
		}
		// 标准布局：root/<uuid>/build/scan.wasm
		p := loadOnePlugin(filepath.Join(root, e.Name()))
		if p != nil {
			seen[p.UUID] = true
			out = append(out, p)
			continue
		}
		// 兼容布局：root/<uuid>/Plugin/scan/<uuid>
		collect(filepath.Join(root, e.Name(), "Plugin", "scan"))
	}
	return out
}

// loadOnePlugin 读取单个插件目录，构造 Plugin（签名状态按 sig.json 计算）。
// 找不到 build/*.wasm 时返回 nil（不是扫描目标插件）。
func loadOnePlugin(dir string) *Plugin {
	uuid := filepath.Base(dir)
	p := &Plugin{
		UUID:         uuid,
		Name:         uuid,
		Dir:          dir,
		Capabilities: map[string]bool{},
	}
	// 定位构建产物 build/*.wasm（优先标准命名 scan.wasm / scan.wasm 通配）
	buildDir := filepath.Join(dir, "build")
	wasmPath := findWasmFile(buildDir)
	if wasmPath == "" {
		// 历史布局：dir/Plugin/scan/<uuid>/build
		wasmPath = findWasmFile(filepath.Join(dir, "Plugin", "scan", uuid, "build"))
	}
	if wasmPath == "" {
		return nil // 不是扫描目标 WASM 插件
	}
	p.WasmPath = wasmPath

	// 签名校验：优先读取 build 目录同级 sig.json，其次插件根目录
	wasmBytes, err := os.ReadFile(wasmPath)
	if err != nil {
		p.SignStatus = SignUnsigned
		return p
	}
	sigPath := ""
	if fileExists(filepath.Join(buildDir, "sig.json")) {
		sigPath = filepath.Join(buildDir, "sig.json")
	} else if fileExists(filepath.Join(dir, "sig.json")) {
		sigPath = filepath.Join(dir, "sig.json")
	}
	if sigPath == "" {
		// 无签名：当前插件商店构建流程暂未生成 sig.json，
		// 插件包经控制器 AES-GCM 加密 TCP 通道下发，信任该通道（与 go POC 同信任模型）。
		p.SignStatus = SignUnsigned
	} else {
		sigData, err := os.ReadFile(sigPath)
		if err != nil {
			p.SignStatus = SignUnsigned
		} else {
			var sig WasmSigInfo
			if json.Unmarshal(sigData, &sig) != nil {
				p.SignStatus = SignUnsigned
			} else {
				p.SignStatus = verifyWasm(wasmBytes, &sig)
			}
		}
	}

	// 读取插件配置 plugin.config.json（位于插件 uuid 根目录，可缺省）
	if cfgData, err := os.ReadFile(filepath.Join(dir, "plugin.config.json")); err == nil {
		_ = json.Unmarshal(cfgData, &p.Config)
	}
	// 读取系统文件访问声明 fsaccess.json（随包分发、可见可审核；可缺省）。
	// 加载失败按"无声明"处理并记审计日志：声明写错不应让插件整个加载不出来，
	// 但也不能静默放行——没有声明就等于没有任何外部文件权限。
	if fa, ferr := loadFsAccess(dir); ferr != nil {
		fsAudit("插件 %s 的 %s 加载失败，按无声明处理: %v", uuid, FsAccessFileName, ferr)
	} else {
		p.FsAccess = fa
	}
	return p
}

// findWasmFile 在 build 目录中查找 .wasm 构建产物，优先标准命名。
func findWasmFile(buildDir string) string {
	entries, err := os.ReadDir(buildDir)
	if err != nil {
		return ""
	}
	wasmPath := ""
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".wasm") {
			wasmPath = filepath.Join(buildDir, e.Name())
			if strings.EqualFold(e.Name(), "scan.wasm") {
				return wasmPath // 标准命名优先
			}
		}
	}
	return wasmPath
}

// fileExists 判断文件是否存在
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// verifyWasm 校验 wasm 签名（用 sig.json 自带的 userPubkey）
func verifyWasm(wasmBytes []byte, sig *WasmSigInfo) string {
	if sig == nil || sig.UserSignature == "" {
		return SignUnsigned
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig.UserPubkey))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return SignFailed
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig.UserSignature))
	if err != nil {
		return SignFailed
	}
	if ed25519.Verify(ed25519.PublicKey(pub), wasmBytes, s) {
		return SignVerified
	}
	return SignFailed
}
