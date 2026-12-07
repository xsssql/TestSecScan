package scanFun

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	T "github.com/xsssql/tools/tools"
)

// pluginInnerPayload 取剥掉 `{CommandA, Data}` 两层包裹后的**内层 Data**。
//
// 2026-10-14 根因修复（见 CLAUDE.md 3.640）：控制器一律经 `SendTcpDataJson` 下发
// （body = `{"CommandA":"...","Data":{...}}`，见 tcp/TcpServer.go SendTcpDataJson），
// 而 `tcpData.Data` 是**整帧原文**（`scanFun/TCPData.go` 整段塞入，内层另存于
// `tcpData.JsonCommandAndData.Data`）。此前各 handler 直接在整帧顶层取 `uuid` /
// `zipBase64` / `config` —— 这三个键都在内层 `Data` 之下，**永远取不到** ⇒ 每个 handler
// 都在第一道校验处**静默 return**：插件包从未落盘、配置被写成整帧原文。
// 现场表现：用户已启用插件、任务也扫完了，插件却完全没动静，日志里**没有任何失败原因**。
//
// 兼容：未包裹形态（内层取不到）时退回整帧，保持旧行为。
func pluginInnerPayload(tcpData conf.TcpDataType) []byte {
	if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
		return []byte(inner)
	}
	return tcpData.Data
}

// AddPluginPackage 接收控制器下发的插件 zip 包，保存到 scan-poc/plugin/<uuid>。
func (fun *ScanFunClient) AddPluginPackage(conn net.Conn, tcpData conf.TcpDataType) {
	// 插件 uuid 一律取**内层 Data.uuid**：Command3Str 是"发往哪个节点"（= 本节点 UUID），
	// 拿它当插件 uuid 会把插件装到以节点 UUID 命名的目录里（同 pluginInnerPayload 注释）。
	payload := pluginInnerPayload(tcpData)
	uuid := strings.TrimSpace(T.JsonGetByPathStr(payload, "uuid"))
	b64 := strings.TrimSpace(T.JsonGetByPathStr(payload, "zipBase64"))
	// uuid 参与拼接落盘路径 → 白名单校验（2026-09-27 补：此前直接 RemoveAll/MkdirAll 拼接，
	// 恶意 uuid（如 "../.."）可逃出插件目录；控制器侧已校验，这里做双保险）
	if !validPluginUUID(uuid) {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, "uuid 非法或缺失")
		return
	}
	if b64 == "" {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, "zipBase64 为空")
		return
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, err)
		return
	}
	dest := filepath.Join(conf.PocRootDir(), "plugin", uuid)
	// 2026-10-21：整包替换前保留运行时状态（data/）与独立下发的配置（plugin.config.json）。
	// 二者都不属于包内容（指纹/打包均已排除）；直接 RemoveAll 会清掉累计计数、待提交队列，
	// 并可能删掉刚下发的配置 ⇒ 插件以 Enabled=false 静默运行、运行状态页恒空。
	preserved := preservePluginRuntimeFiles(dest)
	if err := os.RemoveAll(dest); err != nil {
		restorePluginRuntimeFiles(dest, preserved)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, err)
		return
	}
	if err := os.MkdirAll(dest, 0755); err != nil {
		restorePluginRuntimeFiles(dest, preserved)
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, err)
		return
	}
	if err := extractPluginPackage(data, dest); err != nil {
		restorePluginRuntimeFiles(dest, preserved)
		// 文案带两个参数（uuid + 具体原因）：失败必须落日志，否则又是"没有任何失败原因"
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-02"}, "", uuid, err)
		return
	}
	restorePluginRuntimeFiles(dest, preserved)
	_ = conf.LoadPluginLanguages(filepath.Join(conf.PocRootDir(), "plugin"))
	// 新插件已落盘，重载应用插件管理器（旧运行时关闭、新插件生效）
	loaded, skipped := wasmApp.Manager.Reload()
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginPackage-01"}, "", uuid, T.ToStr(loaded), T.ToStr(skipped))
}

// preservePluginRuntimeFiles 整包替换前把运行时状态目录 data/ 与独立下发的
// plugin.config.json 暂存到同级目录（dest + ".preserve"），返回暂存目录。
//
// 返回空串 = 没有可保留内容或暂存失败（此时按旧行为继续，绝不能因此阻断插件升级）。
// 这两项都不在分发包里（打包与指纹均已排除），换包后必须原样恢复：
//   - data/：累计提交/已完成/发现注入、待提交队列、工具日志等运行期状态；
//   - plugin.config.json：AddPluginConfig 独立通道下发的 Enabled 等配置。
//
// 不保留的后果（2026-10-21 sqlmapapi 真机报障）：控制器指纹不一致时会周期重发整包，
// RemoveAll 把刚下发的配置清掉 ⇒ 插件 cfgBool("Enabled") 读到缺省 false ⇒ 任务钩子直接
// 返回、不上报运行状态，GUI「检测中/待提交/累计提交」全空。
func preservePluginRuntimeFiles(dest string) string {
	tmp := dest + ".preserve"
	_ = os.RemoveAll(tmp)
	moved := make([]string, 0, 2)
	for _, name := range []string{"data", "plugin.config.json"} {
		src := filepath.Join(dest, name)
		if _, err := os.Stat(src); err != nil {
			continue // 不存在（首次安装）或不可读：跳过
		}
		if len(moved) == 0 {
			if err := os.MkdirAll(tmp, 0755); err != nil {
				return ""
			}
		}
		if err := os.Rename(src, filepath.Join(tmp, name)); err != nil {
			// 暂存失败（文件被占用等）：把已移动的项移回原位，按旧行为继续
			for _, done := range moved {
				_ = os.Rename(filepath.Join(tmp, done), filepath.Join(dest, done))
			}
			_ = os.RemoveAll(tmp)
			return ""
		}
		moved = append(moved, name)
	}
	if len(moved) == 0 {
		_ = os.RemoveAll(tmp)
		return ""
	}
	return tmp
}

// restorePluginRuntimeFiles 把 preservePluginRuntimeFiles 暂存的运行时内容移回插件目录。
// 空 tmp 直接返回；无论成功失败都清理暂存目录。
func restorePluginRuntimeFiles(dest, tmp string) {
	if tmp == "" {
		return
	}
	defer os.RemoveAll(tmp)
	for _, name := range []string{"data", "plugin.config.json"} {
		src := filepath.Join(tmp, name)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		dst := filepath.Join(dest, name)
		_ = os.RemoveAll(dst) // 包内容本不应包含这两项，防御性覆盖
		_ = os.Rename(src, dst)
	}
}

// extractPluginPackage 安全解压插件包，只保留 Plugin/scan/<插件id> 子树，
// 并**剥掉 <插件id> 这一层**平铺到 dest 根（落盘布局 = <dest>/build/scan.wasm）。
func extractPluginPackage(data []byte, dest string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("解析插件 zip 失败: %w", err)
	}
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if !strings.HasPrefix(strings.ToLower(name), "plugin/scan/") {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("非法插件路径: %s", f.Name)
		}
		rel := strings.TrimPrefix(name, "Plugin/scan/")
		if rel == "" || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") {
			continue
		}
		// 商店包契约固定为 Plugin/<target>/<插件id>/<内容>，<插件id> 这一层必须剥掉：
		// 落盘才是 <dest>/build/scan.wasm（wasmApp 标准布局，与控制器指纹 rel 口径一致）。
		// 旧实现只剥到 Plugin/scan/ ⇒ 落盘成 <dest>/<插件id>/build/scan.wasm 双层，
		// 而 scanPluginRoot 只认 <dest>/build/... ⇒ 实测双层结构发现 0 个插件（标准结构 1 个），
		// 插件永远加载不出来；且节点指纹 rel 多一层 id ⇒ 与控制器恒不等 ⇒ 每轮对账全量重发。
		if i := strings.Index(rel, "/"); i > 0 && i < len(rel)-1 {
			rel = rel[i+1:]
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) && target != filepath.Clean(dest) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(io.LimitReader(rc, 20*1024*1024))
		_ = rc.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0644); err != nil {
			return err
		}
	}
	return nil
}

// DeletePluginPackage 删除控制器已下发的插件目录（scan-poc/plugin/<uuid>，2026-09-27 新增）。
//
// 触发场景：① 控制器删除本地插件（DeletePluginLocal）时广播；
// ② 控制器指纹对账发现本节点仍残留「控制器已删除」的插件时定点下发（覆盖删除时本节点离线）。
// 删除后重载应用插件管理器，使该插件立即从扫描能力中摘除（无需重启节点）。
// Data: {uuid}（内层）。Command3Str 是"发往哪个节点/广播标记"，不是插件 uuid。
func (fun *ScanFunClient) DeletePluginPackage(conn net.Conn, tcpData conf.TcpDataType) {
	uuid := strings.TrimSpace(T.JsonGetByPathStr(pluginInnerPayload(tcpData), "uuid"))
	if uuid == "" {
		// 兜底：老的广播形态曾把 uuid 放在 Command3Str（当时并非节点 UUID）
		uuid = strings.TrimSpace(tcpData.Command3Str)
		if uuid == "scan" || uuid == "aiagent" {
			uuid = ""
		}
	}
	// 路径穿越防护：uuid 参与拼接删除路径，必须先白名单校验（控制器侧同样校验，双保险）
	if !validPluginUUID(uuid) {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.DeletePluginPackage-01"}, "", uuid, "非法 uuid")
		return
	}
	dest := filepath.Join(conf.PocRootDir(), "plugin", uuid)
	if err := os.RemoveAll(dest); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.DeletePluginPackage-01"}, "", uuid, err)
		return
	}
	_ = conf.LoadPluginLanguages(filepath.Join(conf.PocRootDir(), "plugin"))
	loaded, skipped := wasmApp.Manager.Reload()
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.DeletePluginPackage-02"}, "", uuid, T.ToStr(loaded), T.ToStr(skipped))
}

// pluginUUIDFromCommand3 从 Command3Str 兜底取插件 uuid（**仅兼容旧形态**）。
//
// Command3Str 在多数指令里是"发往哪个目标"：角色名（scan/aiagent/all/gui）或**本节点 UUID**。
// 把它们当插件 uuid 会把配置写到 `scan-poc/plugin/<节点UUID>/` 这种垃圾目录里
// （这正是 AddPluginPackage 旧实现的错法），故一律先排除掉。
func pluginUUIDFromCommand3(tcpData conf.TcpDataType) string {
	v := strings.TrimSpace(tcpData.Command3Str)
	switch strings.ToLower(v) {
	case "", "scan", "aiagent", "all", "gui":
		return ""
	}
	if v == conf.GConf.UUID {
		return ""
	}
	return v
}

// validPluginUUID 插件 uuid 白名单（字母数字 _-，长度 ≤128）：防路径注入。
// 与 AddPluginPackage 共用（下发/删除都会用它拼接 scan-poc/plugin/<uuid> 路径）。
func validPluginUUID(uuid string) bool {
	if uuid == "" || len(uuid) > 128 {
		return false
	}
	for _, r := range uuid {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if !ok {
			return false
		}
	}
	return true
}

// AddPluginConfig 接收并保存控制器下发的插件配置 JSON。
//
// 载荷形态（2026-10-14 起，控制器 `SavePluginConfig` / 指纹对账的补推都用这一套）：
// Command3Str = **路由目标**（"scan"=广播全部扫描节点 / 具体节点 UUID）；
// 内层 Data = `{uuid, config}`，config 是配置 JSON 文本。
// 兼容旧形态：内层直接是配置文本（此时 uuid 只能从 Command3Str 兜底取）。
//
// 为什么要改（见 CLAUDE.md 3.640，两个独立缺陷叠加）：
//  1. 旧实现把**插件 uuid**填在 Command3Str 上，而控制器 `matchTarget` 只认角色名
//     （scan/aiagent/all/gui）或节点 UUID ⇒ 配置**一个节点都收不到**；
//  2. 本 handler 又按顶层 `config` 取（取不到）后回退成**整帧原文** ⇒ 即便收到，
//     plugin.config.json 里存的也是包装体，wasm 读 `Enabled` 取不到、按缺省 **false**
//     处理 ⇒ 插件静默不工作。
func (fun *ScanFunClient) AddPluginConfig(conn net.Conn, tcpData conf.TcpDataType) {
	inner := pluginInnerPayload(tcpData)
	uuid := strings.TrimSpace(T.JsonGetByPathStr(inner, "uuid"))
	raw := strings.TrimSpace(T.JsonGetByPathStr(inner, "config"))
	if raw == "" {
		// 兼容旧形态：内层直接是配置文本
		raw = strings.TrimSpace(string(inner))
		if uuid == "" {
			uuid = pluginUUIDFromCommand3(tcpData)
		}
	}
	if !validPluginUUID(uuid) {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginConfig-01"}, "", uuid, "uuid 非法或缺失")
		return
	}
	if raw == "" || !json.Valid([]byte(raw)) {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginConfig-01"}, "", uuid, "配置体为空或不是合法 JSON")
		return
	}
	dir := filepath.Join(conf.PocRootDir(), "plugin", uuid)
	if err := os.MkdirAll(dir, 0755); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginConfig-01"}, "", uuid, err)
		return
	}
	cfgPath := filepath.Join(dir, "plugin.config.json")
	// 内容未变化则既不写盘也不重载：控制器在"插件指纹对账"轮次里会周期性重推配置
	// （保证长期离线后上线的节点也能补齐配置），若每次都 Reset 插件运行时，
	// 会把正在跑的插件工具（如 sqlmapapi 进程）一起打断。
	if old, rerr := os.ReadFile(cfgPath); rerr == nil && string(old) == raw {
		return
	}
	if err := os.WriteFile(cfgPath, []byte(raw), 0644); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginConfig-01"}, "", uuid, err)
		return
	}
	// 配置已更新，重载应用插件管理器使新配置生效（运行时重建时读取最新 plugin.config.json）
	wasmApp.Manager.Reload()
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.AddPluginConfig-02"}, "", uuid)
}

// SetToolEnv 接收 GUI 下发的工具环境设置（java/python 默认路径），
// 更新 wasmApp 管理器并持久化到 ScanConfig/pluginToolEnv.json。
func (fun *ScanFunClient) SetToolEnv(conn net.Conn, tcpData conf.TcpDataType) {
	var env wasmApp.ToolEnv
	raw := string(tcpData.Data)
	if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
		raw = inner
	}
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: ""}, "解析工具环境设置失败: %v", err)
		return
	}
	wasmApp.Manager.SetToolEnv(&env)
	if data, err := json.MarshalIndent(env, "", "  "); err == nil {
		_ = os.WriteFile(conf.GetDIr()+"/ScanConfig/pluginToolEnv.json", data, 0o644)
	}
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: ""}, "工具环境已更新: java=%s python=%s", env.JavaPath, env.PythonPath)
}
