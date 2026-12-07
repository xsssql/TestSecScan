package scanFun

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
)

// ============================================================
// 被动流量实时敏感信息匹配（2026-10-09 新增，任务开关 RealtimeSensitiveMatch）
// ============================================================
// 调用点：ForTraffic()（scanFun/MitmHTTP.go）里对**尚未推送给 GUI**的 HTTP / WebSocket / SSE
// 流量各调一次。为什么不在 MitmAddon.Response(f *proxy.Flow) 里做（用户明确要求）：
//   - Response 是 go-mitmproxy 的**同步回调**，用户浏览器正等这一跳返回；
//     上百条正则（vuln-000007 的规则集很大）跑在那里会直接拖慢网页加载；
//   - ForTraffic 由后台协程每 500ms 批量跑一次，匹配慢一点只影响"被动流量推给 GUI"的节奏。
//
// 三个必须记住的约束：
//  1. **只在未发送的流量上匹配**（SendSuss=false）+ 已匹配去重集合 ⇒ 同一条流量不会被反复匹配；
//  2. 单条内容超过 passiveSensitiveMaxBodyBytes 截断（大文件/大响应体不值得付正则代价）；
//  3. 规则按"任务"缓存并带 TTL —— POC 模板可能被控制器在任务运行中同步更新。

const (
	// 单条流量最多匹配的字节数（超出截断：正则在大文本上是纯开销，且命中高亮也没意义）
	passiveSensitiveMaxBodyBytes = 512 * 1024
	// 规则缓存有效期（POC 同步后可自愈）
	passiveSensitiveCacheTTL = 5 * time.Minute
	// 已匹配流量键上限（超过则整体清空：宁可重复匹配一次，也不让内存无界增长）
	passiveSensitiveSeenMax = 20000
)

type passiveMatcherEntry struct {
	matcher  *scanVuln.PassiveSensitiveMatcher
	loadedAt time.Time
}

var (
	passiveMatcherMu    sync.Mutex
	passiveMatcherCache = map[string]passiveMatcherEntry{}

	passiveSeenMu sync.Mutex
	passiveSeen   = map[string]struct{}{}
)

// passiveSensitiveRules 取该任务的匹配器（带缓存）。返回 nil 表示"本任务无需匹配"。
func passiveSensitiveRules(taskConf conf.NewWebScanTaskConfig) *scanVuln.PassiveSensitiveMatcher {
	if !taskConf.RealtimeSensitiveMatch || taskConf.TaskIde == "" {
		return nil
	}
	now := time.Now()
	passiveMatcherMu.Lock()
	if e, ok := passiveMatcherCache[taskConf.TaskIde]; ok && now.Sub(e.loadedAt) < passiveSensitiveCacheTTL {
		passiveMatcherMu.Unlock()
		return e.matcher
	}
	passiveMatcherMu.Unlock()

	m := scanVuln.LoadPassiveSensitiveMatcher(taskConf)

	passiveMatcherMu.Lock()
	passiveMatcherCache[taskConf.TaskIde] = passiveMatcherEntry{matcher: m, loadedAt: now}
	passiveMatcherMu.Unlock()
	return m
}

// ClearPassiveSensitiveCache 清空规则缓存（任务停止 / POC 模板同步后调用，让新规则立刻生效）
func ClearPassiveSensitiveCache(taskIde string) {
	passiveMatcherMu.Lock()
	if taskIde == "" {
		passiveMatcherCache = map[string]passiveMatcherEntry{}
	} else {
		delete(passiveMatcherCache, taskIde)
	}
	passiveMatcherMu.Unlock()
}

// passiveAlreadyChecked 该流量是否已匹配过（首次返回 false 并登记）
func passiveAlreadyChecked(key string) bool {
	passiveSeenMu.Lock()
	defer passiveSeenMu.Unlock()
	if _, ok := passiveSeen[key]; ok {
		return true
	}
	if len(passiveSeen) >= passiveSensitiveSeenMax {
		passiveSeen = map[string]struct{}{} // 有界：清空重来，最坏结果是重复匹配一次
	}
	passiveSeen[key] = struct{}{}
	return false
}

// passiveFlowKey 流量去重键：kind + 连接/流量 ID + 内容摘要
// （同一条流量在预算不足时会连续几轮没发出去，键相同即只匹配一次）
func passiveFlowKey(kind, ideTraffic, content string) string {
	sum := sha256.Sum256([]byte(content))
	return kind + "|" + ideTraffic + "|" + hex.EncodeToString(sum[:8])
}

// clipPassiveContent 截断超长内容（返回截断后的文本）
func clipPassiveContent(content string) string {
	if len(content) <= passiveSensitiveMaxBodyBytes {
		return content
	}
	return content[:passiveSensitiveMaxBodyBytes]
}

// checkPassiveSensitive 核心入口：匹配 + 命中即上报
//
//	kind    "http" / "websocket" / "sse"（仅用于日志与去重键）
//	method  请求方法（HTTP=真实方法；WS/SSE 固定 GET，与握手一致）
//	rawURL  完整 URL
//	content 要匹配的响应内容
func checkPassiveSensitive(taskConf conf.NewWebScanTaskConfig, kind, ideTraffic, method, rawURL, content string, reqRaw, respRaw []byte) {
	// 未开开关：一次比较就返回（ForTraffic 是热路径，这里的短路必须最省）
	if !taskConf.RealtimeSensitiveMatch {
		return
	}
	m := passiveSensitiveRules(taskConf)
	if m.Empty() || strings.TrimSpace(content) == "" {
		return
	}
	content = clipPassiveContent(content)
	if passiveAlreadyChecked(passiveFlowKey(kind, ideTraffic, content)) {
		return
	}
	hits := m.Check(method, rawURL, content)
	if len(hits) == 0 {
		return
	}
	// 临时结果会随通知帧再走一遍 TCP；原始报文只用于展示，超过匹配上限的部分截掉，
	// 避免大响应体把通知帧撑大（完整原始包仍可由 GUI 按 DomainID 从控制器拉取）。
	reqRaw = clipPassivePacket(reqRaw)
	respRaw = clipPassivePacket(respRaw)
	for _, hit := range hits {
		detail := m.BuildPassiveSensitiveDetail(taskConf, method, rawURL, content, hit, "", ideTraffic, reqRaw, respRaw)
		// 只推给 GUI 做**临时展示**（用户 2026-10-09 明确：无需入库，GUI 重启即清空）：
		// 因此**不**走 SaveScanVuln（那条路会写进控制器数据库、重启后仍在），
		// 而是走与被动流量同一条通道直推目标 GUI —— 由 GUI 自己在内存里保存。
		if err := notifyPassiveSensitive(taskConf, kind, rawURL, hit, detail); err != nil {
			conf.TaskError(taskConf.TaskIde, conf.LogOption{TargetUUID: taskConf.SourceUUID, LangKey: "scan.sensitive-04"}, "", rawURL, hit.Describe, err)
			continue
		}
		conf.TaskInfo(taskConf.TaskIde, conf.LogOption{TargetUUID: taskConf.SourceUUID, LangKey: "scan.sensitive-05"}, "", rawURL, hit.Describe)
	}
}

// clipPassivePacket 临时通知里的原始报文上限（与匹配上限一致）；超长直接截断。
func clipPassivePacket(b []byte) []byte {
	if len(b) <= passiveSensitiveMaxBodyBytes {
		return b
	}
	return b[:passiveSensitiveMaxBodyBytes]
}

// passiveRawRequest 取 HTTP 被动流量的完整请求报文；MITM 快照缺失时按字段重建。
// 目的：实时敏感信息结果在 GUI「原始包」里也要有内容，不能只剩一个空的 Requests。
func passiveRawRequest(f *conf.HttpCapturedFlow) []byte {
	if f == nil {
		return nil
	}
	if len(f.RawRequestOriginal) > 0 {
		return f.RawRequestOriginal
	}
	if len(f.RequestHeadersRaw) == 0 && len(f.RequestBody) == 0 {
		return nil
	}
	method := strings.TrimSpace(f.Method)
	if method == "" {
		method = "GET"
	}
	proto := strings.TrimSpace(f.Proto)
	if proto == "" {
		proto = "HTTP/1.1"
	}
	target := passiveRequestTarget(f.URL)
	host := passiveRequestHost(f)

	var sb strings.Builder
	sb.WriteString(method + " " + target + " " + proto + "\r\n")
	headers := normalizeHeaderBlock(string(f.RequestHeadersRaw))
	if !headerBlockHas(headers, "Host") && host != "" {
		sb.WriteString("Host: " + host + "\r\n")
	}
	if headers != "" {
		sb.WriteString(headers)
	}
	sb.WriteString("\r\n")
	if len(f.RequestBody) > 0 {
		sb.Write(f.RequestBody)
	}
	return []byte(sb.String())
}

// passiveRawResponse 取 HTTP 被动流量的完整响应报文；MITM 快照缺失时按字段重建。
func passiveRawResponse(f *conf.HttpCapturedFlow) []byte {
	if f == nil {
		return nil
	}
	if len(f.RawResponseOriginal) > 0 {
		return f.RawResponseOriginal
	}
	if len(f.ResponseHeadersRaw) == 0 && len(f.ResponseBody) == 0 {
		return nil
	}
	proto := strings.TrimSpace(f.Proto)
	if proto == "" {
		proto = "HTTP/1.1"
	}
	statusText := http.StatusText(f.StatusCode)
	statusLine := strings.TrimRight(proto+" "+strconv.Itoa(f.StatusCode)+" "+statusText, " ")

	var sb strings.Builder
	sb.WriteString(statusLine + "\r\n")
	if headers := normalizeHeaderBlock(f.ResponseHeadersRaw); headers != "" {
		sb.WriteString(headers)
	}
	sb.WriteString("\r\n")
	if len(f.ResponseBody) > 0 {
		sb.Write(f.ResponseBody)
	}
	return []byte(sb.String())
}

// passiveRequestTarget 请求行里的 request-target：完整 URL 取 RequestURI，相对路径原样补 '/'。
func passiveRequestTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" && u.Host != "" {
		if uri := u.RequestURI(); uri != "" {
			return uri
		}
	}
	if raw == "" {
		return "/"
	}
	if !strings.HasPrefix(raw, "/") {
		return "/" + raw
	}
	return raw
}

// passiveRequestHost 优先取 Host 头，其次 Domain（可能是 scheme://host），最后取 URL 主机。
func passiveRequestHost(f *conf.HttpCapturedFlow) string {
	for _, line := range strings.Split(string(f.RequestHeadersRaw), "\n") {
		line = strings.TrimRight(line, "\r")
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), "Host") {
				return strings.TrimSpace(line[idx+1:])
			}
		}
	}
	if u, err := url.Parse(strings.TrimSpace(f.Domain)); err == nil && u.Host != "" {
		return u.Host
	}
	if u, err := url.Parse(strings.TrimSpace(f.URL)); err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimSpace(f.Domain)
}

// normalizeHeaderBlock 把协议头文本统一成 CRLF 分隔、以 CRLF 结尾的块（不含末尾空行）。
func normalizeHeaderBlock(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	var sb strings.Builder
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sb.WriteString(line + "\r\n")
	}
	return sb.String()
}

// headerBlockHas 判断 CRLF 协议头块里是否存在指定头名（大小写不敏感）。
func headerBlockHas(headers, name string) bool {
	for _, line := range strings.Split(headers, "\n") {
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
				return true
			}
		}
	}
	return false
}

// checkPassiveSensitiveHTTP HTTP 被动流量（响应体）
func checkPassiveSensitiveHTTP(taskConf conf.NewWebScanTaskConfig, f *conf.HttpCapturedFlow) {
	if f == nil {
		return
	}
	body := string(f.ResponseBody)
	if f.IsRequestModified && len(f.RawResponseModified) > 0 {
		body = string(f.RawResponseModified)
	}
	checkPassiveSensitive(taskConf, "http", f.IdeTraffic, f.Method, f.URL, body,
		passiveRawRequest(f), passiveRawResponse(f))
}

// checkPassiveSensitiveWS WebSocket 被动流量（服务端→客户端的消息帧 = "响应内容"）
func checkPassiveSensitiveWS(taskConf conf.NewWebScanTaskConfig, f *conf.WebSocketTraffic) {
	if f == nil {
		return
	}
	checkPassiveSensitive(taskConf, "websocket", f.IdeTraffic, "GET", f.URL, string(f.WebSocketResponseMessage),
		[]byte(f.RawRequestOriginal), f.WebSocketResponseMessage)
}

// checkPassiveSensitiveSSE SSE 被动流量（事件 data 字段）
func checkPassiveSensitiveSSE(taskConf conf.NewWebScanTaskConfig, f *conf.SSETraffic) {
	if f == nil {
		return
	}
	url := f.SSEUrl
	if url == "" {
		url = f.URL
	}
	checkPassiveSensitive(taskConf, "sse", f.IdeTraffic, "GET", url, f.SSEEventData,
		[]byte(f.RawRequestOriginal), []byte(f.SSEEventData))
}

// passiveSensitiveNotice 推给 GUI 的"实时发现"通知（底部状态栏提示 + 总览>扫描结果临时条目）。
// 走与被动流量同一条通道（ProcessedTraffic / 同 SourceUUID→TargetUUID 路由）；
// 载荷 = 完整漏洞明细（字段与 GUI 现有结果条目同构，直接复用渲染）+ 规则描述（状态栏文案用）。
type passiveSensitiveNotice struct {
	TaskIde  string                   `json:"TaskIde"`
	Kind     string                   `json:"Kind"`
	URL      string                   `json:"URL"`
	Describe string                   `json:"Describe"`
	Detail   conf.VulnerabilityDetail `json:"Detail"`
}

func notifyPassiveSensitive(taskConf conf.NewWebScanTaskConfig, kind, rawURL string, hit scanVuln.PassiveSensitiveHit, detail conf.VulnerabilityDetail) error {
	payload, err := conf.ToJson("proxySensitiveLeak", taskConf.TaskIde, passiveSensitiveNotice{
		TaskIde:  taskConf.TaskIde,
		Kind:     kind,
		URL:      rawURL,
		Describe: hit.Describe,
		Detail:   detail,
	})
	if err != nil {
		return err
	}
	return conf.Call.SendTcpData(nil, "ProcessedTraffic", "proxySensitiveLeak", taskConf.SourceUUID, taskConf.TargetUUID, payload)
}
