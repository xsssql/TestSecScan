package aiAgent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// ============================================================================
// loopguard —— 反循环 / 恒定门 / 停滞检测（2026-12-19 新增，借鉴 ARTEX）
// ============================================================================
// 此前模型空转只能靠"每 5 轮提醒上报"和"没调用工具"两条提示，以下几种最常见的浪费
// 轮次的形态没有任何确定性检测：
//   - 同工具同参数反复调用（结果不变还一直调）；
//   - 同一调用连续失败还一直重试（fail loop）；
//   - 对一个"对任何输入都返回同一响应"的端点不停换 payload 枚举（蛮力扫恒定端点）；
//   - 长时间没有任何新进展（没有新事实、新端点、新上报）。
//
// ARTEX 的恒定门尤其值得移植：它从**流量形状**判断蛮力——同 (host, path)、不同输入、
// 响应哈希连续相同。这里同构实现，阈值：5 次提醒并写入台账，8 次起拒绝后续同端点请求。
//
// 所有检测都是纯函数式的状态机，便于单测；写回类工具（finish / report_vuln / ledger /
// audit_findings）永不拦截——收尾动作必须始终可达（ARTEX："write-back tools are exempt"）。
// ============================================================================

const (
	loopRepeatWindow    = 12 // 在最近多少次调用内统计重复
	loopRepeatMax       = 3  // 同签名在窗口内已出现这么多次 → 第 N+1 次拦截
	constantGateWarnAt  = 5  // 恒定响应连续这么多次（输入不同）→ 提醒 + 写台账
	constantGateBlockAt = 8  // 这么多次以后 → 拒绝对该端点的后续请求
	stagnationAfterStep = 6  // 连续多少轮无进展 → 停滞提醒
	endpointTrackMax    = 200
)

// loopGuardWriteTools 永不拦截的写回类工具
var loopGuardWriteTools = map[string]bool{
	"finish": true, "report_vuln": true, "ledger": true, "audit_findings": true, "request_vuln_verify": true,
}

// volatileHeaderRe 恒定门计算响应哈希时要剔除的易变头/值（时间、会话、随机 token）
var volatileHeaderRe = regexp.MustCompile(
	`(?im)^(date|set-cookie|x-request-id|x-trace-id|x-correlation-id|etag|last-modified|age|cf-ray|x-amzn-requestid|x-amzn-trace-id):.*$` +
		`|(?i)(csrf[_-]?token|xsrf[_-]?token|_token|nonce|timestamp|requestid)["'=:\s]+[a-z0-9_-]{8,}` +
		`|(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// CRNL 换行字符集合（firstLine 用）
const CRNL = "\r\n"

type endpointState struct {
	lastHash  string
	streak    int    // 连续"不同输入、相同响应"的次数
	warned    bool   // 已提醒过（提醒只发一次，避免刷屏）
	inputSeen string // 上一次的输入签名（用于判断"输入不同"）
	blocked   bool
}

type loopGuard struct {
	mu         sync.Mutex
	recent     []string // 最近 loopRepeatWindow 次调用签名
	recentFail map[string]int
	recentAll  map[string]int
	endpoints  map[string]*endpointState
	epOrder    []string

	lastProgressStep int
	lastStallWarn    int
	inited           bool
}

func newLoopGuard() *loopGuard {
	return &loopGuard{recentFail: map[string]int{}, recentAll: map[string]int{}, endpoints: map[string]*endpointState{}}
}

// getLoopGuard 懒加载
func (s *Session) getLoopGuard() *loopGuard {
	s.mu.Lock()
	if s.loops == nil {
		s.loops = newLoopGuard()
	}
	g := s.loops
	s.mu.Unlock()
	return g
}

// callSignature 工具 + 归一化参数（JSON 键序无关：encoding/json 对 map 键排序）
func callSignature(tool string, args map[string]any) string {
	return tool + " " + strings.ToLower(strings.TrimSpace(argsToString(args)))
}

// endpointOf 从参数提取 (host, 归一化路径)；不是请求类工具返回空
func endpointOf(tool string, args map[string]any) string {
	switch tool {
	case "http_request", "browser_navigate":
		return normalizeDirection(argsGetString(args, "url"))
	case "tcp_request", "udp_send":
		return strings.ToLower(argsGetString(args, "host")) + ":" + argsGetString(args, "port")
	case "batch_request", "run_temp_poc", "builtin_detect":
		return normalizeDirection(argsGetString(args, "url"))
	}
	return ""
}

// responseHash 剔除易变内容后的响应指纹（数字折叠，时间戳/随机 ID 不影响）
func responseHash(output string) string {
	body := output
	if len(body) > 8192 {
		body = body[:8192]
	}
	body = strings.ToLower(body)
	body = volatileHeaderRe.ReplaceAllString(body, "")
	body = digitRe.ReplaceAllString(body, "N")
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:8])
}

var digitRe = regexp.MustCompile(`[0-9]+`)

// beforeCall 执行前检查。返回非空字符串 = 拦截并告知模型原因。
func (g *loopGuard) beforeCall(tool string, args map[string]any) string {
	if loopGuardWriteTools[tool] {
		return ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	// ── 重复调用 / 失败循环 ──
	sig := callSignature(tool, args)
	if n := g.recentAll[sig]; n >= loopRepeatMax {
		if g.recentFail[sig] >= loopRepeatMax {
			return fmt.Sprintf("【系统拦截·失败循环】你已经用完全相同的参数连续 %d 次调用 %s 且每次都失败。"+
				"同样的做法不会突然成功：请换一种方法（换参数/换编码/换工具），或用 ledger 记录 outcome=blocked 的事实后转向其它目标，或调用 finish。", n, tool)
		}
		return fmt.Sprintf("【系统拦截·重复调用】你在最近 %d 次调用里已经用完全相同的参数调用过 %s %d 次，结果不会改变。"+
			"若在等待异步结果，请改用其它手段确认或按「已有结果」下结论；否则请改变输入或调用 finish。", loopRepeatWindow, tool, n)
	}
	// ── 恒定门硬拦截 ──
	if ep := endpointOf(tool, args); ep != "" {
		if st, ok := g.endpoints[ep]; ok && (st.blocked || st.streak+2 >= constantGateBlockAt) {
			return fmt.Sprintf("【系统拦截·恒定响应端点】%s 对你之前 %d 种不同输入都返回了同一响应，继续枚举没有意义（这通常是统一错误页/登录跳转/WAF 拦截页）。"+
				"请换一个端点或换一类漏洞假设；确有理由继续的，先用 http_request 取一次完整响应确认它到底返回什么。", ep, constantGateBlockAt)
		}
	}
	return ""
}

// afterCall 执行后更新状态。返回非空字符串 = 需要附加到工具结果里的提醒。
func (g *loopGuard) afterCall(tool string, args map[string]any, result ToolResult) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	sig := callSignature(tool, args)
	g.recent = append(g.recent, sig)
	g.recentAll[sig]++
	if !result.Success {
		g.recentFail[sig]++
	}
	// 窗口滑动：移出最老的一条并扣减计数
	if len(g.recent) > loopRepeatWindow {
		old := g.recent[0]
		g.recent = g.recent[1:]
		if g.recentAll[old] > 0 {
			g.recentAll[old]--
		}
		if g.recentFail[old] > 0 {
			g.recentFail[old]--
		}
	}
	if loopGuardWriteTools[tool] {
		return ""
	}
	// ── 恒定门 ──
	ep := endpointOf(tool, args)
	if ep == "" || !result.Success {
		return ""
	}
	// 没有输入差异就没有"枚举"可言：完全相同的调用由重复检测负责
	if g.endpoints[ep] != nil && g.endpoints[ep].inputSeen == sig {
		return ""
	}
	st := g.endpoints[ep]
	if st == nil {
		st = &endpointState{}
		g.endpoints[ep] = st
		g.epOrder = append(g.epOrder, ep)
		if len(g.epOrder) > endpointTrackMax {
			delete(g.endpoints, g.epOrder[0])
			g.epOrder = g.epOrder[1:]
		}
	}
	h := responseHash(result.Output)
	st.inputSeen = sig
	if h == st.lastHash && st.lastHash != "" {
		st.streak++
	} else {
		st.streak = 0
	}
	st.lastHash = h

	if st.streak+1 >= constantGateBlockAt {
		st.blocked = true
	}
	if st.streak+1 >= constantGateWarnAt && !st.warned {
		st.warned = true
		return fmt.Sprintf("【系统提醒·恒定响应】%s 对你已经 %d 次**不同输入**返回了完全相同的响应。这个端点大概率对任何输入都回同一内容（统一错误页/登录跳转/WAF 拦截/静态兜底页）。"+
			"请停止在该端点上枚举 payload/参数，换一类漏洞假设或换端点；再用 ledger 把该观察登记为事实（outcome=negative 或 blocked，scope.untested 写明没测的维度）。再继续 %d 次系统将拒绝该端点的请求。",
			ep, st.streak+1, constantGateBlockAt-st.streak-1)
	}
	return ""
}

// noteProgress 记录一次进展（新事实 / 新上报 / 新端点），停滞计时归零
func (g *loopGuard) noteProgress(step int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastProgressStep = step
	g.inited = true
}

// stalled 判断并登记一次停滞提醒。返回 true = 本轮应注入停滞提醒。
func (g *loopGuard) stalled(step int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.inited {
		g.lastProgressStep = step
		g.inited = true
		return false
	}
	if step-g.lastProgressStep < stagnationAfterStep {
		return false
	}
	if step-g.lastStallWarn < stagnationAfterStep {
		return false
	}
	g.lastStallWarn = step
	return true
}

// clearStall 有进展时清掉停滞计时
func (g *loopGuard) clearStall(step int) {
	g.lastProgressStep = step
}

// firstLine 取首行并限长（事件流里只展示概要，全文在工具返回里给模型）
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, CRNL); i >= 0 {
		s = s[:i]
	}
	return truncateRunes(s, 120)
}

// noteToolProgress 工具成功后的进展登记：写回类工具成功 = 有进展；请求类工具首次访问新端点 = 有进展
func (s *Session) noteToolProgress(tool string, args map[string]any, result ToolResult) {
	if !result.Success {
		return
	}
	g := s.getLoopGuard()
	step := s.currentStep()
	if loopGuardWriteTools[tool] {
		g.noteProgress(step)
		return
	}
	g.progressOnNewEndpoint(tool, args, step)
}

// progressOnNewEndpoint 首次访问某个端点算进展（把"一直在换地方试"与"原地打转"区分开）
func (g *loopGuard) progressOnNewEndpoint(tool string, args map[string]any, step int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	ep := endpointOf(tool, args)
	if ep == "" {
		return false
	}
	if _, ok := g.endpoints[ep]; !ok {
		g.endpoints[ep] = &endpointState{}
		g.epOrder = append(g.epOrder, ep)
		g.clearStall(step)
		return true
	}
	return false
}

// loopBlockEventText 拦截事件文案（重复调用 / 失败循环 / 恒定端点）：只取提醒首句
func loopBlockEventText(msg string) string { return firstLine(msg) }

// constantGateEventText 恒定门提醒的事件文案：只取提醒首句
func constantGateEventText(nudge string) string { return firstLine(nudge) }
