package wasmApp

// pluginVerify.go —— 插件产出漏洞的「重新验证」支持（2026-11-07，见 CLAUDE.md 3.999）
//
// 背景（真机报障）：GUI「扫描结果 > 漏洞详情 > 验证漏洞」此前只支持 POC 库模板漏洞——
// 控制器 VerifyVuln 要求 detail.VulnID ∈ POC.AllVulnIde（否则 poc_missing 直接拒绝），
// 节点 VerifyVuln 只查 POC.GoPoc。**插件产出**的漏洞（sqlmap / exttools，VulnID 是插件
// 自报的 "sqlmap"/"exttool"）两条都过不去，用户点验证永远得到"POC 模板已不存在"。
//
// 插件漏洞的验证语义（与 POC 漏洞不同，必须诚实）：
//   - 插件经 应用_OnTaskPacket 钩子消费流量包，sqlmap 这类外部工具**异步**出结果
//     （OnTaskPacket 只是把目标提交进插件内部队列，结果数分钟后经 SaveScanVuln 上报）；
//   - 因此验证 = **重触发插件检测** + 短窗口观察 SaveScanVuln 是否再次命中同一 VulnHash
//     （插件产出的 VulnHash 是确定性哈希，同目标同参数重跑会得到同一个值）；
//   - 窗口内再命中 → Found=true（漏洞仍在，恢复等级）；未命中 → 回 verify_inconclusive，
//     **绝不标"已修复"**——插件异步检测没在窗口内再命中 ≠ 漏洞不存在（可能还在队列里跑）。
//
// VulnID ↔ 插件映射：插件上报 VulnID 时取「插件目录名去掉 plugin- 前缀」的约定
// （plugin-sqlmap → "sqlmap"、plugin-exttools → "exttool"），FindPluginByVulnID 按此反查。

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// 插件上报漏洞走的通道（与 POC 扫描同一入库通道，见 plugin-sqlmap 的上报注释）
const pluginReportCommandA = "SaveScanVuln"

// pluginVerifyWatch 插件验证观察器（全局单例：验证是低频用户动作，同一时刻至多一个在等）
type pluginVerifyWatch struct {
	mu       sync.Mutex
	vulnHash string    // 期待再次出现的漏洞哈希（空=无观察中）
	deadline time.Time // 窗口截止时间
	found    bool      // 窗口内是否再次命中
}

var pluginVerify = &pluginVerifyWatch{}

// StartPluginVerifyWatch 开始一次插件验证观察：在 window 窗口内盯 SaveScanVuln 上报。
func StartPluginVerifyWatch(vulnHash string, window time.Duration) {
	pluginVerify.mu.Lock()
	defer pluginVerify.mu.Unlock()
	pluginVerify.vulnHash = vulnHash
	pluginVerify.deadline = time.Now().Add(window)
	pluginVerify.found = false
}

// ObservePluginReport 插件宿主转发通道的观察点（hostSendTcpJson 每次转发都过这里）：
// 观察窗口内出现目标 VulnHash 的 SaveScanVuln 上报 → 记命中。上报本身照常放行
// （VulnHash 入库去重，重复上报无害）。
func ObservePluginReport(commandA string, data any) {
	pluginVerify.mu.Lock()
	defer pluginVerify.mu.Unlock()
	if pluginVerify.vulnHash == "" || commandA != pluginReportCommandA {
		return
	}
	if time.Now().After(pluginVerify.deadline) {
		pluginVerify.vulnHash = "" // 窗口已过，顺手清理
		return
	}
	if hashOfReport(data) == pluginVerify.vulnHash {
		pluginVerify.found = true
	}
}

// PluginVerifyPeek 非破坏性读取窗口内是否已再次命中（等待循环轮询用）。
func PluginVerifyPeek() bool {
	pluginVerify.mu.Lock()
	defer pluginVerify.mu.Unlock()
	return pluginVerify.found
}

// PluginVerifyTakeResult 结束观察并返回窗口内是否再次命中。
func PluginVerifyTakeResult() bool {
	pluginVerify.mu.Lock()
	defer pluginVerify.mu.Unlock()
	found := pluginVerify.found
	pluginVerify.vulnHash = ""
	pluginVerify.deadline = time.Time{}
	pluginVerify.found = false
	return found
}

// hashOfReport 从插件上报载荷里取 VulnHash（字段缺失/类型不符返回空串）
func hashOfReport(data any) string {
	m, ok := data.(map[string]any)
	if !ok {
		return ""
	}
	if s, ok := m["VulnHash"].(string); ok {
		return s
	}
	return ""
}

// FindPluginByVulnID 按漏洞 VulnID 反查产出它的插件（约定：插件目录名 = "plugin-" + VulnID）。
// 仅返回「已签名验证通过 + 声明并实际导出了 应用_OnTaskPacket」的插件——其余视为不可验证。
func (m *PluginManager) FindPluginByVulnID(vulnID string) *Plugin {
	vulnID = strings.TrimSpace(vulnID)
	if vulnID == "" {
		return nil
	}
	wantUUID := "plugin-" + vulnID
	for _, p := range m.pluginsSnapshot() {
		if p.UUID != wantUUID || p.SignStatus != SignVerified {
			continue
		}
		if m.pluginHasCapability(p, HookTaskPacket) {
			return p
		}
	}
	return nil
}

// RunPluginTaskPacket 对**单个**插件触发一次 应用_OnTaskPacket（验证重触发用；
// TaskPacketHook 是面向全部插件的通知型广播，验证只需要目标插件）。
func (m *PluginManager) RunPluginTaskPacket(p *Plugin, taskIde string, flow TaskPacketFlow) error {
	if !m.enabled {
		return fmt.Errorf("插件宿主未启用")
	}
	if p == nil {
		return fmt.Errorf("插件不存在")
	}
	req := TaskPacketRequest{TaskIde: taskIde, Flow: flow}
	reqJSON, _ := json.Marshal(req)
	out, err := m.invoke(p, HookTaskPacket, reqJSON)
	if err != nil {
		return err
	}
	pluginTaskLogs(taskIde, p.UUID, out.logs)
	return nil
}
