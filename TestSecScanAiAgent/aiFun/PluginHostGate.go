package aiFun

// PluginHostGate.go —— AiAgent 插件宿主的「文件能力门禁」注入实现（2026-10-13 新增）
//
// aiAgent/pluginHost 不能 import aiFun（aiFun 已 import aiAgent，会成环），故插件宿主
// 定义 FsGate 接口，由本文件在启动时注入实现。实现**复用本端已有的插件目录沙箱**
// （aiFun/PluginFsSandbox.go 的 FsCapabilityGate + 注册表副本），口径与其它三端一致：
//   · 按「来源端=aiagent + 插件 id + 路径 + 权限位」判定；
//   · 未登记 ⇒ 自动登记（权限位按总开关初始化）+ 拒绝（登记 ≠ 放行）；
//   · 注册表读不到 ⇒ fail-closed 拒绝。

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/AiAgent/aiAgent/pluginHost"
	conf "github.com/AiAgent/confType"
	"github.com/AiAgent/linuxMacWin"
)

// aiPluginFsGate 实现 pluginHost.FsGate
type aiPluginFsGate struct{}

// logicalToPath AiAgent 侧逻辑键 → 本机路径（与四端同一口径）
func logicalToPath(logical string) (string, bool) {
	switch logical {
	case "system.hosts":
		return linuxMacWin.HostsPath(), true
	case "system.resolv":
		if runtime.GOOS == "windows" {
			return "", false
		}
		return "/etc/resolv.conf", true
	case "system.tmp":
		return os.TempDir(), true
	case "user.home":
		h, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		return h, true
	}
	return "", false
}

func isKnownLogical(raw string) bool {
	switch raw {
	case "system.hosts", "system.resolv", "system.tmp", "user.home":
		return true
	}
	return false
}

// ReadFile 经沙箱判定后读本机文件
func (aiPluginFsGate) ReadFile(plugin, rawPath string) ([]byte, string) {
	target, errMsg := aiResolve(plugin, "get", rawPath)
	if errMsg != "" {
		return nil, errMsg
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, "读取失败: " + err.Error()
	}
	if len(data) > 4*1024*1024 {
		return nil, "文件过大（>4MB），拒绝读取"
	}
	return data, ""
}

// WriteFile 经沙箱判定后写本机文件（整文覆盖）
func (aiPluginFsGate) WriteFile(plugin, rawPath string, data []byte) string {
	target, errMsg := aiResolve(plugin, "set", rawPath)
	if errMsg != "" {
		return errMsg
	}
	if err := os.WriteFile(target, data, 0644); err != nil {
		return "写入失败: " + err.Error()
	}
	return ""
}

// RegisterEntry 运行时登记沙箱条目（登记 ≠ 放行）
func (aiPluginFsGate) RegisterEntry(plugin, kind, p, reason string) string {
	if kind == "" {
		kind = "file"
	}
	scanPath := p
	if isKnownLogical(p) {
		if v, ok := logicalToPath(p); ok {
			scanPath = v
		}
	}
	// 复用已有的自动登记上路（走控制器 RegisterPluginFsEntry）
	if err := reportFsCapabilityEntry(plugin, plugin, scanPath); err != nil {
		return ""
	}
	return ""
}

// aiResolve 逻辑键/绝对路径 → 本机路径，并过门禁（FsCapabilityGate）。
//
// ★ 相对路径 = 插件自身目录内的文件（沙箱内），**不需要外部授权** —— 与扫描节点
// wasmApp 的 safeJoin 语义一致（插件自己的 data/ 目录读写不该要管理员批）。
// 绝对路径 / 逻辑键则必须过「插件目录沙箱」注册表。
func aiResolve(plugin, action, rawPath string) (string, string) {
	if plugin == "" {
		return "", "请求未携带插件标识"
	}
	// 相对路径：限定在插件自身目录内（防路径穿越）
	if rawPath != "" && !isKnownLogical(rawPath) && !isAbsPath(rawPath) {
		base := filepath.Join(pluginHost.DefaultRoot(), plugin)
		joined := filepath.Join(base, filepath.FromSlash(rawPath))
		if !strings.HasPrefix(filepath.Clean(joined), filepath.Clean(base)+string(os.PathSeparator)) &&
			filepath.Clean(joined) != filepath.Clean(base) {
			return "", "相对路径越出插件目录：" + rawPath
		}
		return joined, ""
	}
	target := rawPath
	if isKnownLogical(rawPath) {
		v, ok := logicalToPath(rawPath)
		if !ok {
			return "", fmt.Sprintf("逻辑位置 %s 在当前平台无对应文件", rawPath)
		}
		target = v
	}
	if target == "" {
		return "", "目标路径为空"
	}
	if reason := FsCapabilityGate(plugin, plugin, target, action); reason != "" {
		return "", reason
	}
	return target, ""
}

// DispatchToPlugins 把一条 TCP 消息投递给订阅命中的插件（异步，不阻塞收包线程）。
//
// 调用点：aiFun/TcpData 入口。无插件/无订阅命中时开销极小（一次遍历 + 匹配）。
func DispatchToPlugins(tcpData conf.TcpDataType) {
	m := pluginHost.Default()
	if m == nil || len(m.Plugins()) == 0 {
		return
	}
	data := ""
	if len(tcpData.Data) > 0 {
		data = string(tcpData.Data)
	}
	go m.HandleMessage(pluginHost.Msg{
		UUID:     tcpData.UUID,
		Source:   tcpData.Source,
		Command1: tcpData.Command1Str,
		Command2: tcpData.Command2Str,
		Command3: tcpData.Command3Str,
		Command4: tcpData.Command4Str,
		CommandA: tcpData.JsonCommandAndData.CommandA,
		Data:     data,
	})
}

// InitPluginHostFsGate 注入文件门禁 + 启动加载插件（AiAgent 启动流程调用）。
func InitPluginHostFsGate(root string) {
	pluginHost.SetFsGate(aiPluginFsGate{})
	conf.LogInfo(conf.LogOption{LangKey: "ai.PluginHost-05"}, "插件文件能力门禁已就绪（来源端=aiagent）")
	m := pluginHost.NewManager(root)
	loaded, skipped := m.LoadAll()
	conf.LogInfo(conf.LogOption{LangKey: "ai.PluginHost-04"},
		"插件加载完成：已加载 %d 个（跳过 %d 个）", len(loaded), len(skipped))
	pluginHost.SetDefault(m)
}

// isAbsPath 是否绝对路径（兼容 Windows 盘符与 / 开头）
func isAbsPath(p string) bool {
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return true
	}
	if len(p) >= 2 && p[1] == ':' {
		return true
	}
	return filepath.IsAbs(p)
}

// CheckCapability 只做门禁判定、不执行读写（供"能力型"操作如 DNS 使用）。
// 能力键（system.dns）在 aiResolve 里会被当逻辑键解析 —— 这里绕开路径解析，直接拿键做匹配。
func (aiPluginFsGate) CheckCapability(plugin, action, capabilityKey string) string {
	if plugin == "" {
		return "请求未携带插件标识"
	}
	switch capabilityKey {
	case "system.dns":
		// 能力键：直接用键名当注册表匹配键（管理员界面上看到的就是这条）
		return FsCapabilityGate(plugin, plugin, capabilityKey, action)
	}
	_, errMsg := aiResolve(plugin, action, capabilityKey)
	return errMsg
}
