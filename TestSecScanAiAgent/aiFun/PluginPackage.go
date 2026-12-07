package aiFun

// PluginPackage.go —— AiAgent 插件包接收（2026-09-26 插件化改造新增）
//
// 与扫描节点 scanFun/PluginPackage.go 同构：控制器按 info.yaml installTargets 含
// "aiagent" 的插件广播 AddPluginPackage（整包 zip base64），本侧安全解压**只保留
// Plugin/aiagent/<uuid> 子树**到 AiConfig/plugins/<uuid>/。
// 2026-10-13：本端已接入 wasm 插件宿主（aiAgent/pluginHost），落盘后即重载执行 ——
// 不再是"只落盘不执行"（此前那段注释描述的是接入前的状态）。

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/AiAgent/aiAgent/pluginHost"
	conf "github.com/AiAgent/confType"
	T "github.com/xsssql/tools/tools"
)

// pluginInnerPayload 取剥掉 `{CommandA, Data}` 两层包裹后的**内层 Data**（2026-10-14，
// 见 CLAUDE.md 3.640）。控制器一律经 `SendTcpDataJson` 下发，`tcpData.Data` 是整帧原文，
// 内层才是 `{uuid, zipBase64}`。此前直接在整帧顶层取这两个键 ⇒ 永远取不到 ⇒
// 三个 handler 全部在第一道校验处**静默 return**（插件包从未落盘、且没有任何失败日志）。
// 与扫描节点 `scanFun.PluginInnerPayload` 同构。
func pluginInnerPayload(tcpData conf.TcpDataType) []byte {
	if inner := T.JsonGetByPathStr(tcpData.Data, "Data"); inner != "" {
		return []byte(inner)
	}
	return tcpData.Data
}

// AddPluginPackage 接收控制器下发的插件 zip 包，解压 Plugin/aiagent/<uuid> 子树到
// AiConfig/plugins/<uuid>/（内层 Data: {uuid, zipBase64}；Command3Str 是"发往哪个代理"，不是插件 uuid）。
func AddPluginPackage(conn interface{}, tcpData conf.TcpDataType) {
	payload := pluginInnerPayload(tcpData)
	uuid := strings.TrimSpace(T.JsonGetByPathStr(payload, "uuid"))
	b64 := strings.TrimSpace(T.JsonGetByPathStr(payload, "zipBase64"))
	if !validPluginUuid(uuid) {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, "uuid 非法或缺失")
		return
	}
	if b64 == "" {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, "zipBase64 为空")
		return
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, err)
		return
	}
	dest := filepath.Join(conf.GetDIr(), "AiConfig", "plugins", uuid)
	if err := os.RemoveAll(dest); err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, err)
		return
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, err)
		return
	}
	if err := extractAiPluginPackage(data, dest); err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-01"}, "", uuid, err)
		return
	}
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.AddPluginPackage-02"}, "", uuid)
	// 落盘后重载插件宿主（2026-10-13）：此前解压完就结束（"只落盘不执行"），
	// 新到/更新的插件要能被立即加载，否则得等下次进程重启（那正是用户报的"插件不生效"）。
	ReloadPluginHost()
}

// ReloadPluginHost 重新扫描并加载 AiAgent 插件（落盘/删除后调用，幂等）。
func ReloadPluginHost() {
	m := pluginHost.Default()
	if m == nil {
		return
	}
	loaded, skipped := m.LoadAll()
	conf.LogInfo(conf.LogOption{LangKey: "ai.PluginHost-04"},
		"插件加载完成：已加载 %d 个（跳过 %d 个）", len(loaded), len(skipped))
}

// DeletePluginPackage 删除控制器已下发的插件目录（AiConfig/plugins/<uuid>，2026-09-27 新增）。
//
// 触发场景：① 控制器删除本地插件时广播；② AiAgent 注册（含重连）时控制器补发待删除清单——
// AiAgent 没有插件指纹回报通道，删除那一刻若本代理离线就会永久残留，故注册即对账
// （删除不存在的目录是空操作，重复收到无害）。
// Data: {uuid}（内层）。Command3Str 是"发往哪个代理/广播标记"，不是插件 uuid。
func DeletePluginPackage(conn interface{}, tcpData conf.TcpDataType) {
	uuid := strings.TrimSpace(T.JsonGetByPathStr(pluginInnerPayload(tcpData), "uuid"))
	if uuid == "" {
		uuid = strings.TrimSpace(tcpData.Command3Str)
		if uuid == "aiagent" || uuid == "scan" {
			uuid = ""
		}
	}
	// uuid 参与拼接删除路径 → 白名单校验（与 AddPluginPackage 同一套，防路径注入）
	if !validPluginUuid(uuid) {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.DeletePluginPackage-01"}, "", uuid, "非法 uuid")
		return
	}
	dest := filepath.Join(conf.GetDIr(), "AiConfig", "plugins", uuid)
	if err := os.RemoveAll(dest); err != nil {
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.DeletePluginPackage-01"}, "", uuid, err)
		return
	}
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "ai.DeletePluginPackage-02"}, "", uuid)
}

// extractAiPluginPackage 安全解压：只保留 Plugin/aiagent/<uuid> 子树（路径穿越防护与
// TestSecScanClient/scanFun extractPluginPackage 镜像一致）。
func extractAiPluginPackage(data []byte, dest string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("解析插件 zip 失败: %w", err)
	}
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if !strings.HasPrefix(strings.ToLower(name), "plugin/aiagent/") {
			continue
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("非法插件路径: %s", f.Name)
		}
		rel := strings.TrimPrefix(name, "Plugin/aiagent/")
		if rel == "" || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") {
			continue
		}
		// 商店包契约固定为 Plugin/aiagent/<插件id>/<内容>，<插件id> 这一层必须剥掉：
		// 落盘才是 <dest>/build/aiagent.wasm（pluginHost 标准布局）。
		// ★ 2026-10-13 修：此前只剥到 Plugin/aiagent/ ⇒ 落成 <dest>/<插件id>/build/…
		// **双层**，pluginHost.findWasm 只认 <dest>/build/… ⇒ 插件永远加载不出来。
		// 与扫描端 3.589 修的是**同一类**缺陷（那边剥了、这边漏了）—— 因为本端此前
		// "只落盘不执行"，双层从来没有被消费方暴露出来。
		if i := strings.Index(rel, "/"); i > 0 && i < len(rel)-1 {
			rel = rel[i+1:]
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) && target != filepath.Clean(dest) {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(io.LimitReader(rc, 20*1024*1024))
		_ = rc.Close()
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// 本地已装插件清单改为**目录内容指纹**口径（2026-09-28）：见 aiFun/PluginHash.go 的
// listLocalPluginHashes（指纹表）+ listLocalPluginUUIDsFromHashes（键集合，兼容只认清单的
// 老控制器）。原来的 listLocalPluginUUIDs 只枚举目录名，插件的"内容被改/副本陈旧"看不出来，
// 已删除（避免两套口径并存后悄悄漂移）。

// validPluginUuid 插件 uuid 白名单（字母数字 _-，防路径注入）
func validPluginUuid(uuid string) bool {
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
