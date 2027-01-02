//tss:buildmode c-shared
//
// ↑ 构建模式自声明：扫描节点宿主会清空自动 _start、改调 _initialize 后直调 应用_* 导出，
//   必须 c-shared（与 plugin-sqlmap 同一套口径，缺这行钩子一调用就 wasm unreachable）。
//
// ============================================================================
// 无头浏览器爬虫插件 —— 扫描节点侧（wasm 应用插件，2026-11-06）
// ============================================================================
//
// 职责（单一）：把 GUI 插件页保存的「接管配置」登记进宿主的爬虫接管注册表
// （宿主函数 app_crawler_takeover，HostApiVersion>=5），让内置自动化爬虫切换为
// 「无头浏览器主导、HTTP GET 兜底」引擎。本插件**不做任何爬取**——浏览器由内置
// 爬虫引擎在任务内按既有沙箱语义（安全测试代理透传、全局扫描过滤规则、超时）拉起。
//
// 生效链路（无独立状态，配置真源在控制器 plugin.config.json）：
//   GUI 保存 → 控制器落盘并广播 AddPluginConfig → 节点写 scan-poc/plugin/<uuid>/
//   plugin.config.json → Manager.Reload() → LoadAll 对导出 应用_Init 的插件各调一次
//   → 本钩子按配置调 app_crawler_takeover(set/clear)。节点重启走同一条 LoadAll 路径
//   ⇒ 「重启后恢复上次保存的状态」天然成立；插件包被删除 ⇒ LoadAll 清空注册表 ⇒
//   接管自动失效（不会悬挂）。
//
// 配置键（plugin.config.json，扁平字符串）：
//   Enabled           插件总开关（true 才接管；缺省 false ⇒ 安装后默认关闭）
//   TakeoverAutoCrawl 接管「启用自动化爬虫」总开关（true=浏览器主导；缺省 false）
//   BrowserPath       浏览器可执行文件路径（空=自动探测：内置候选 > 环境变量，跨三平台）
//   Headless          true=无头（缺省）/ false=有头窗口
//   ReplayBody        true=非GET种子按原方法+请求体重放渲染（缺省 true，过全局过滤规则门禁）
//
// 自定义指令（tss.plugin.command → 应用_OnPluginCommand）：
//   get-status    各节点回报当前接管状态与浏览器探测结果
//   apply-config  重新读取 plugin.config.json 并重新登记（不等 Reload 的即时生效入口）

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"unsafe"
)

// ---- 平台宿主接口（env 模块）----

//go:wasmimport env app_log
func hostLog(msg string)

//go:wasmimport env app_config
func hostConfig(key string, out unsafe.Pointer, outCap uint32) uint32

// app_node_info：本节点信息（uuid/nodeName/pluginId…），get-status 用 pluginId 标识归属
//
//go:wasmimport env app_node_info
func hostNodeInfo(out unsafe.Pointer, outCap uint32) uint32

// app_crawler_takeover：登记/查询「自动化爬虫接管」配置（宿主 HostApiVersion>=5）。
// 入参 JSON：{"action":"set","browserPath":"","headless":true,"replayBody":true}
//                        | {"action":"clear"} | {"action":"status"}
// 出参 JSON：{"success":..,"error":"","active":[..],"detectedBrowser":".."}
//
//go:wasmimport env app_crawler_takeover
func hostCrawlerTakeover(reqJSON string, out unsafe.Pointer, outCap uint32) uint32

// ---- 平台调用辅助 ----

const callBufSize = 256 * 1024

func callHost(fn func(string, unsafe.Pointer, uint32) uint32, in string) string {
	var buf [callBufSize]byte
	n := fn(in, unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

func callHostOut(fn func(unsafe.Pointer, uint32) uint32) string {
	var buf [callBufSize]byte
	n := fn(unsafe.Pointer(&buf[0]), uint32(len(buf)))
	if n > uint32(len(buf)) {
		n = uint32(len(buf))
	}
	return string(buf[:n])
}

func cfgStr(key string) string {
	return callHost(hostConfig, key)
}

func cfgBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(cfgStr(key)))
	if v == "" {
		return def
	}
	return v == "true" || v == "1" || v == "yes"
}

// selfPluginID 本插件自己的 uuid（宿主按节点配置注入，不用源码里写死）
func selfPluginID() string {
	var info struct {
		PluginID string `json:"pluginId"`
	}
	if err := json.Unmarshal([]byte(callHostOut(hostNodeInfo)), &info); err != nil {
		return ""
	}
	return strings.TrimSpace(info.PluginID)
}

// ---- stdin/stdout 行协议（与宿主 invokeHook 约定）----

func readReq(v any) {
	data, _ := io.ReadAll(os.Stdin)
	_ = json.Unmarshal(data, v)
}

func writeResp(resp any) {
	b, _ := json.Marshal(resp)
	os.Stdout.WriteString("[RESP] " + string(b) + "\n")
}

func logf(format string, a ...any) {
	hostLog(fmt.Sprintf(format, a...))
}

// takeoverResp app_crawler_takeover 的出参
type takeoverResp struct {
	Success         bool   `json:"success"`
	Error           string `json:"error"`
	DetectedBrowser string `json:"detectedBrowser"`
}

// applyTakeover 按当前 plugin.config.json 登记/注销接管配置。
// 返回给调用方的状态描述（日志与 get-status/apply-config 共用）。
func applyTakeover() map[string]any {
	if !cfgBool("Enabled", false) {
		callHost(hostCrawlerTakeover, `{"action":"clear"}`)
		return map[string]any{"active": false, "reason": "plugin disabled"}
	}
	if !cfgBool("TakeoverAutoCrawl", false) {
		callHost(hostCrawlerTakeover, `{"action":"clear"}`)
		return map[string]any{"active": false, "reason": "takeover off"}
	}
	headless := cfgBool("Headless", true)
	replayBody := cfgBool("ReplayBody", true)
	browserPath := strings.TrimSpace(cfgStr("BrowserPath"))
	reqJSON, _ := json.Marshal(map[string]any{
		"action":      "set",
		"browserPath": browserPath,
		"headless":    headless,
		"replayBody":  replayBody,
	})
	raw := callHost(hostCrawlerTakeover, string(reqJSON))
	var resp takeoverResp
	_ = json.Unmarshal([]byte(raw), &resp)
	if resp.Error != "" {
		logf("登记爬虫接管配置失败: %s", resp.Error)
	}
	mode := "headless"
	if !headless {
		mode = "headed"
	}
	logf("爬虫接管已登记：mode=%s browser=%q detected=%q replayBody=%v", mode, browserPath, resp.DetectedBrowser, replayBody)
	return map[string]any{
		"active":          resp.Success,
		"headless":        headless,
		"browserPath":     browserPath,
		"detectedBrowser": resp.DetectedBrowser,
		"replayBody":      replayBody,
	}
}

// ---- 钩子实现 ----

//go:wasmexport 应用_Init
func OnInit() {
	os.Stdout.WriteString(`[INIT] {"capabilities":["应用_OnPluginCommand"]}` + "\n")
	//启动探测即按配置登记（节点重启/配置更新都走这里，见文件头生效链路）
	applyTakeover()
	writeResp(map[string]any{"handled": true})
}

//go:wasmexport 应用_OnPluginCommand
func OnPluginCommand() {
	var req struct {
		Command string          `json:"command"`
		Payload json.RawMessage `json:"payload"`
	}
	readReq(&req)
	switch strings.TrimSpace(req.Command) {
	case "get-status":
		raw := callHost(hostCrawlerTakeover, `{"action":"status"}`)
		var resp struct {
			Success         bool             `json:"success"`
			Error           string           `json:"error"`
			Active          []map[string]any `json:"active"`
			DetectedBrowser string           `json:"detectedBrowser"`
		}
		_ = json.Unmarshal([]byte(raw), &resp)
		self := selfPluginID()
		mine := map[string]any{"active": false}
		for _, entry := range resp.Active {
			if id, _ := entry["pluginUUID"].(string); self == "" || id == self {
				mine = entry
			}
		}
		writeResp(map[string]any{
			"success":         resp.Success && resp.Error == "",
			"takeover":        mine,
			"detectedBrowser": resp.DetectedBrowser,
			"error":           resp.Error,
		})
	case "apply-config":
		//即时生效入口：重新读配置并重新登记（与 Init 同一条代码路径）
		writeResp(map[string]any{"success": true, "takeover": applyTakeover()})
	default:
		writeResp(map[string]any{"success": false, "error": "unsupported command: " + req.Command})
	}
}

// c-shared 构建模式仍要求 main 包存在 main 符号（与 plugin-sqlmap 同款空实现）
func main() {}
