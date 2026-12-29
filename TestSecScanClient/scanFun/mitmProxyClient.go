package scanFun

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/linuxMacWin"
	"github.com/TestSecTcpSec/mitmca"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	T "github.com/xsssql/tools/tools"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MitmAddon 扫描插件（实现go-mitmproxy的Addon接口）
type MitmAddon struct {
	proxy.BaseAddon        // 内嵌BaseAddon，提供所有接口的默认空实现
	ControllerPort  string //仅用于日志/兼容查询（配置改从本实例取，见 currentTaskConfig）
	engine          *MITMProxyEngine
	// 新增：用于缓存已认证通过的连接
	authCache sync.Map
}

// currentTaskConfig 取本实例启动时随任务下发的配置。
//
// 2026-10-20 起的口径：**一个实例只认自己的配置**。历史实现是
// `GetNewWebScanTaskConfig(s.ControllerPort)`（按"控制器端口"查全局表），有两种失效方式：
//  1. 多任务共用同一控制器端口（GUI 默认 8899，且 auto/local 模式下该输入框不显示）时，
//     表项被后启动的任务覆盖 ⇒ 先启动、仍在服务的实例抓到包会带上**别的任务**的 TaskIde；
//  2. 表项被删除（如该任务已停止）时旧实现直接空指针崩溃，被 recoverPanic 吞掉后表现为
//     "浏览器能上网、但扫描URL一条都不进来"。
//
// 两者在 GUI 侧的效果相同：`NewWebTask.vue` 对 TaskIde 不匹配的数据包**整条丢弃**
// （用户报障："扫描URL 列表一直是空的"）。按实例取配置后，跨任务串号与崩溃都不可能发生。
func (s *MitmAddon) currentTaskConfig() conf.NewWebScanTaskConfig {
	if s == nil {
		return conf.NewWebScanTaskConfig{}
	}
	if s.engine != nil {
		return s.engine.currentTaskConfig()
	}
	return GetNewWebScanTaskConfig(s.ControllerPort) //兜底：未挂引擎的老构造路径（已是 nil 安全）
}

// ProxyAuthGateway 在TCP层完成代理认证，然后透明转发给后端go-mitmproxy
type ProxyAuthGateway struct {
	ListenAddr  string
	BackendAddr string
	AuthUser    string
	AuthPass    string
	AllowIPs    []string
	// TaskIde 网关所属任务（畸形 / 走私类请求原样透传时，整段录制的被动流量归属它，见 rawRelay.go）。
	TaskIde string
	// NoIPAuthCache 关闭"按来源 IP 记住已认证"的缓存。
	// shared 模式下所有浏览器流量都由控制器经 TCP 管道送来，网关看到的来源恒为回环地址，
	// 用 IP 做认证缓存等于"一个人输过密码，24 小时内谁都不用输"，必须关掉。
	NoIPAuthCache bool
	authCache     sync.Map // clientIP -> time.Time 过期时间
}

// ── 全局 CapturedFlow 暂存 map ──
// key = flow.Id（uuid），value = *CapturedFlow
// Request 阶段存入，Response 阶段取出后删除
var (
	capturedFlowsMu sync.Map // 用 sync.Map 代替 map+锁，并发安全
)

// ==================== peekConn：可以偷看第一字节的连接包装 ====================

type peekConn struct {
	net.Conn
	peeked []byte // 已偷看但未消费的字节
}

// ==================== 协议类型 ====================

type proxyProtocol int

const (
	protoHTTP   proxyProtocol = iota // HTTP CONNECT / GET / POST ...
	protoSOCKS4                      // 0x04
	protoSOCKS5                      // 0x05
	protoTLS                         // 0x16 TLS ClientHello：直接以 https:// 访问代理端口
	protoUnknown
)

// tlsRecordHandshake TLS 记录层握手类型（ClientHello 的首字节）
const tlsRecordHandshake = 0x16

// flowContextKey 用于在 go-mitmproxy Flow 上下文里存储 CapturedFlow
const flowContextKey = "capturedFlow"

func (s *MitmAddon) Responseheaders(f *proxy.Flow) {
	defer recoverPanic("mitm-Responseheaders")
	// 响应头到达，Body为空，适合判断Content-Type决定是否需要处理Body
}

// 停止发送被动流量到gui
func StopForwardTraffic() {
	conf.L.Lock()
	stopChan := conf.GConf.ChanStop.CapMapStopChan
	conf.GConf.ChanStop.CapMapStopChan = nil
	conf.L.Unlock()

	//  关闭操作放在锁外（非常重要）
	if stopChan != nil {
		close(stopChan)
	}
}

// storeCapturedFlow 在 Request 阶段把 CapturedFlow 存起来
func storeCapturedFlow(flowID string, cf *conf.HttpCapturedFlow) {
	capturedFlowsMu.Store(flowID, cf)
}

// loadAndDeleteCapturedFlow 在 Response 阶段取出并删除（防止内存泄漏）
func loadAndDeleteCapturedFlow(flowID string) (*conf.HttpCapturedFlow, bool) {
	val, ok := capturedFlowsMu.LoadAndDelete(flowID)
	if !ok {
		return nil, false
	}
	cf, ok := val.(*conf.HttpCapturedFlow)
	return cf, ok
}

// ── 工具函数 ──

// cloneHeader 深拷贝 http.Header，避免后续修改影响快照
func cloneHeader(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	clone := make(http.Header, len(h))
	for k, vs := range h {
		newVs := make([]string, len(vs))
		copy(newVs, vs)
		clone[k] = newVs
	}
	return clone
}

// cloneHeaderToString 深拷贝返回协议头
func cloneHeaderToString(h http.Header) []byte {
	if h == nil {
		return []byte("")
	}

	clone := make(http.Header, len(h))
	for k, vs := range h {
		newVs := make([]string, len(vs))
		copy(newVs, vs)
		clone[k] = newVs
	}

	var buf []byte
	for k, vs := range clone {
		for _, v := range vs {
			buf = append(buf, k...)
			buf = append(buf, ':', ' ')
			buf = append(buf, v...)
			buf = append(buf, '\r', '\n') // ✅ 标准HTTP换行
		}
	}

	return buf
}

// cloneBytes 深拷贝 []byte，避免后续修改影响快照
func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	clone := make([]byte, len(b))
	copy(clone, b)
	return clone
}

// BuildRawRequest 把 go-mitmproxy 的请求对象组装成完整的原始请求数据包字符串
// 格式：请求行\r\n协议头\r\n\r\n请求体
func BuildRawRequest(req *proxy.Request) string {
	if req == nil {
		return ""
	}
	var sb strings.Builder

	// 第一行：请求行，例如 POST /login.php HTTP/1.1
	sb.WriteString(fmt.Sprintf("%s %s %s\r\n", req.Method, req.URL.RequestURI(), req.Proto))

	// 请求头：Host 单独处理，确保排在第一位
	// go-mitmproxy 的 Header 里 Host 可能不存在，需要从 URL 里补上
	host := req.Header.Get("Host")
	if host == "" {
		host = req.URL.Host
	}
	sb.WriteString(fmt.Sprintf("Host: %s\r\n", host))

	// 其余请求头（跳过 Host，已经写过了）
	for k, vs := range req.Header {
		if strings.ToLower(k) == "host" {
			continue
		}
		for _, v := range vs {
			sb.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
		}
	}

	// 空行分隔头和体
	sb.WriteString("\r\n")

	// 请求体
	if len(req.Body) > 0 {
		sb.Write(req.Body)
	}

	return sb.String()
}

// NewCapturedFlowFromRequest 构建 CapturedFlow 的请求部分
// 所有 original* 参数都是修改前提前深拷贝好的快照
func NewCapturedFlowFromRequest(
	f *proxy.Flow,
	taskIde string,
	originalMethod string,
	originalURL string,
	originalProto string,
	originalHeader http.Header,
	originalBody []byte,
) *conf.HttpCapturedFlow {

	now := time.Now().UnixMilli()

	// 用快照数据构建修改前的完整请求包
	rawOriginal := buildRawRequestFromParts(originalMethod, originalURL, originalProto, originalHeader, originalBody)

	// 用当前 f.Request（已修改）构建修改后的完整请求包

	rawModified := buildRawRequestFromParts(
		f.Request.Method,
		f.Request.URL.String(),
		f.Request.Proto,
		f.Request.Header,
		f.Request.Body,
	)

	return &conf.HttpCapturedFlow{
		FlowID:             f.Id.String(), // 直接用 flow 的 uuid，和 map 的 key 保持一致
		TaskIde:            taskIde,
		RequestAt:          now,
		Method:             f.Request.Method,
		RemoteIp:           "",
		Domain:             common.GetDomain(f.Request.URL.String()),
		URL:                common.GetUrlAdd(f.Request.URL.String()),
		Proto:              f.Request.Proto,
		RequestHeadersRaw:  cloneHeaderToString(f.Request.Header),
		RequestBody:        cloneBytes(f.Request.Body),
		RawRequestOriginal: rawOriginal,
		RawRequestModified: rawModified,
		// 2026-12-14：改为 **不相等** 才算修改（原 bytes.Equal 把"没改"标成已修改）
		IsRequestModified: !bytes.Equal(rawOriginal, rawModified),
	}
}

// buildRawRequestFromParts 从各字段拼装完整 HTTP 请求（安全 byte 版本）
func buildRawRequestFromParts(method, rawURL, proto string, header http.Header, body []byte) []byte {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}

	var buf bytes.Buffer

	//  请求行
	requestURI := u.RequestURI()
	if requestURI == "" {
		requestURI = "/"
	}

	buf.WriteString(method)
	buf.WriteByte(' ')
	buf.WriteString(requestURI)
	buf.WriteByte(' ')
	buf.WriteString(proto)
	buf.WriteString("\r\n")

	//  Host 优先
	host := header.Get("Host")
	if host == "" {
		host = u.Host
	}

	buf.WriteString("Host: ")
	buf.WriteString(host)
	buf.WriteString("\r\n")

	//  其他 Header
	for k, vs := range header {
		if k == "Host" || k == "host" {
			continue
		}
		for _, v := range vs {
			buf.WriteString(k)
			buf.WriteString(": ")
			buf.WriteString(v)
			buf.WriteString("\r\n")
		}
	}

	//  空行
	buf.WriteString("\r\n")

	//  Body（关键：直接写 byte）
	if len(body) > 0 {
		buf.Write(body)
	}

	return buf.Bytes()
}

// BuildRawResponse 把 go-mitmproxy 的响应对象组装成完整的原始响应数据包字符串
// 格式：状态行\r\n协议头\r\n\r\n响应体
// BuildRawResponse 把响应组装成完整原始 HTTP 响应（byte 安全版）
func BuildRawResponse(resp *proxy.Response, proto string) []byte {
	if resp == nil {
		return nil
	}

	var buf bytes.Buffer

	//  协议默认
	if proto == "" {
		proto = "HTTP/1.1"
	}

	//  状态行
	statusText := http.StatusText(resp.StatusCode)

	buf.WriteString(proto)
	buf.WriteByte(' ')
	buf.WriteString(strconv.Itoa(resp.StatusCode))
	buf.WriteByte(' ')
	buf.WriteString(statusText)
	buf.WriteString("\r\n")

	// Header
	for k, vs := range resp.Header {
		for _, v := range vs {
			buf.WriteString(k)
			buf.WriteString(": ")
			buf.WriteString(v)
			buf.WriteString("\r\n")
		}
	}

	//  空行
	buf.WriteString("\r\n")

	//  Body（关键：必须原样写入）
	if len(resp.Body) > 0 {
		buf.Write(resp.Body)
	}

	return buf.Bytes()
}

// StartFlowCleanup 启动后台协程，定期清理超时的 CapturedFlow
// 在 createMITMInstance 里调用一次即可
func StartFlowCleanup() {
	safeGoLoop("flow-cleanup", func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now().UnixMilli()
			capturedFlowsMu.Range(func(key, value any) bool {
				cf, ok := value.(*conf.HttpCapturedFlow)
				if !ok {
					capturedFlowsMu.Delete(key)
					return true
				}
				// 超过 10 分钟还没被 Response 消费，直接删除
				if now-cf.RequestAt > 10*60*1000 {
					capturedFlowsMu.Delete(key)
				}
				return true
			})
		}
	})
}

// FillResponseIntoCapturedFlow 在 Response 回调里调用
// 把响应数据填充到已有的 CapturedFlow 里
// originalStatusCode / originalHeader / originalBody 是修改前提前保存的快照
func FillResponseIntoCapturedFlow(
	cf *conf.HttpCapturedFlow,
	f *proxy.Flow,
	originalStatusCode int,
	originalHeader http.Header,
	originalBody []byte,
) {
	if cf == nil || f.Response == nil {
		return
	}

	now := time.Now().UnixMilli()
	cf.ResponseAt = now
	cf.ElapsedMs = now - cf.RequestAt

	// 构建修改前的完整响应包
	originalResp := &proxy.Response{
		StatusCode: originalStatusCode,
		Header:     originalHeader,
		Body:       originalBody,
	}
	rawRespOriginal := BuildRawResponse(originalResp, cf.Proto)

	// 构建修改后的完整响应包
	rawRespModified := BuildRawResponse(f.Response, cf.Proto)

	// 判断是否被修改（2026-12-14 修复：原 bytes.Equal 把"没改"标成已修改）
	isModified := !bytes.Equal(rawRespOriginal, rawRespModified)

	// 填入响应相关字段
	cf.StatusCode = f.Response.StatusCode
	cf.ResponseHeadersRaw = T.ToStr(cloneHeaderToString(f.Response.Header))
	cf.ResponseBody = cloneBytes(f.Response.Body)
	cf.RawResponseOriginal = rawRespOriginal
	cf.RawResponseModified = rawRespModified
	cf.IsResponseModified = isModified
}

//==================================提取请求包End

func (c *peekConn) Read(b []byte) (int, error) {
	if len(c.peeked) > 0 {
		n := copy(b, c.peeked)
		c.peeked = c.peeked[n:]
		// ===== 关键修复：peeked消费完后，继续从底层读剩余数据填满b =====
		if n < len(b) {
			n2, err := c.Conn.Read(b[n:])
			return n + n2, err
		}
		return n, nil
	}
	return c.Conn.Read(b)
}

// Peek 返回连接开头 n 字节但不消费（不足时从底层补读），供 TLS/国密分流判断。
func (c *peekConn) Peek(n int) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	for len(c.peeked) < n {
		buf := make([]byte, n-len(c.peeked))
		nn, err := c.Conn.Read(buf)
		if nn > 0 {
			c.peeked = append(c.peeked, buf[:nn]...)
		}
		if err != nil {
			return c.peeked, err
		}
	}
	return c.peeked[:n], nil
}

func detectProtocol(conn net.Conn) (proxyProtocol, *peekConn, error) {
	buf := make([]byte, 1)
	_, err := io.ReadFull(conn, buf)
	if err != nil {
		return protoUnknown, nil, err
	}

	pc := &peekConn{Conn: conn, peeked: buf}

	switch buf[0] {
	case 0x04:
		return protoSOCKS4, pc, nil
	case 0x05:
		return protoSOCKS5, pc, nil
	case tlsRecordHandshake:
		// 直接 https://<代理地址>/ 时浏览器先发 TLS ClientHello（不是明文 HTTP）。
		// 用户要求下载页"最好同时兼容 https 协议"，故单独识别出来走 TLS 分支：
		// 用本机根证书即时签一张叶子证书做握手，再把请求当"访问代理自身"处理。
		return protoTLS, pc, nil
	default:
		// HTTP方法首字母都是大写ASCII: C(CONNECT) G(GET) P(POST/PUT) D(DELETE) H(HEAD) O(OPTIONS) T(TRACE)
		if buf[0] >= 0x41 && buf[0] <= 0x5A {
			return protoHTTP, pc, nil
		}
		return protoUnknown, pc, nil
	}
}

// ClientDisconnected 连接断开时，清理缓存，防止内存泄漏
func (a *MitmAddon) ClientDisconnected(client *proxy.ClientConn) {
	if client != nil && client.Conn != nil {
		addr := client.Conn.RemoteAddr().String()
		host, _, _ := net.SplitHostPort(addr)
		a.authCache.Delete(host)
	}
}

// 内部 go-mitmproxy 端口池（仅回环监听，不对外暴露）。
// 为什么单独划一段：它必须与用户填的"扫描节点代理端口"（常见 8080/88xx）天然错开 ——
// 一旦两者相等，浏览器把那个端口当代理时连到的是内部代理（能抓包但归属别的任务），
// 这正是 2026-10-20 修复的"扫描URL 恒空"事故根因之一，详见 createMITMInstance。
const (
	mitmInternalPortMin = 50000
	mitmInternalPortMax = 59999
)

// mitmPickInternalPort 内部 go-mitmproxy 端口分配器（测试可替换：便于断言"启动失败后不留监听"）
// mitmProxyReadyTimeout 内部 go-mitmproxy 启动就绪上限（2026-12-14，见 createMITMInstance）
const mitmProxyReadyTimeout = 20 * time.Second

var mitmPickInternalPort = func(avoid map[int]bool) (int, error) {
	port, err := GetAvailablePortExcluding(mitmInternalPortMin, mitmInternalPortMax, avoid)
	if err == nil {
		return port, nil
	}
	// 端口池整段都被占（极端情况）：退回全范围随机，仍然避让
	return GetAvailablePortExcluding(1, 65535, avoid)
}

// listenTCPWithRetry 绑定监听，失败时重试若干次（每次间隔 interval）。
//
// 用途：重新启动同一个任务的被动代理时，刚关闭的监听端口上可能还有 TIME_WAIT 连接，
// 立刻重绑在 Windows 上会失败（"Only one usage of each socket address..."）。
// 短暂重试把"改完设置点启动就报端口占用"这类假故障挡掉；真的被别的进程占用时
// 只是多等一小会儿，错误信息不变。
func listenTCPWithRetry(addr string, attempts int, interval time.Duration) (net.Listener, error) {
	var (
		ln  net.Listener
		err error
	)
	for i := 0; i < attempts; i++ {
		ln, err = net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		if i < attempts-1 {
			time.Sleep(interval)
		}
	}
	return nil, err
}

// GetAvailablePort 获取可用端口 在指定范围内随机获取可用端口（高性能）
// 如果范围内找不到，会 fallback 使用系统分配端口
func GetAvailablePort(minPort, maxPort int) (int, error) {
	return GetAvailablePortExcluding(minPort, maxPort, nil)
}

// GetAvailablePortExcluding 与 GetAvailablePort 相同，但跳过 avoid 里的端口。
//
// avoid 的用途：内部 go-mitmproxy 端口**绝不能**与"用户填的网关端口"或"其它实例在用端口"
// 撞上（2026-10-20）。撞上的后果不是简单报错：浏览器把那个端口当代理时连到的是内部代理，
// 能抓包但归属别的任务，GUI 按 TaskIde 过滤后整表为空（详见 MitmAddon.currentTaskConfig 注释）。
func GetAvailablePortExcluding(minPort, maxPort int, avoid map[int]bool) (int, error) {
	if minPort <= 0 || maxPort > 65535 || minPort > maxPort {
		return 0, errors.New("invalid port range")
	}

	const maxAttempts = 50 // 最大尝试次数（高性能关键）

	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	// ===== 随机探测 =====
	for i := 0; i < maxAttempts; i++ {
		port := r.Intn(maxPort-minPort+1) + minPort
		if avoid[port] {
			continue
		}

		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			ln.Close()
			return port, nil
		}
	}

	// ===== fallback：让系统分配 =====
	for i := 0; i < maxAttempts; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return 0, errors.New("failed to allocate port")
		}

		addr := ln.Addr().String()
		ln.Close()

		_, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return 0, errors.New("failed to parse allocated port")
		}

		port, _ := strconv.Atoi(portStr)
		if avoid[port] {
			continue // 系统分配的端口撞上避让表：再要一个
		}
		return port, nil
	}

	return 0, errors.New("failed to allocate port")
}

func (fun *ScanFunClient) MitmStop(conn net.Conn, tcpData conf.TcpDataType) {
	var newWebScanTask conf.NewWebScanTaskConfig
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &newWebScanTask)

	if err != nil {
		sendData, _ := conf.ToJson("newWebTaskStopListenErr", "", conf.MsgFail(500, conf.LangStr("scan.MitmStop-01", ""), err))
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-01"}, "", T.ToStr(tcpData.JsonCommandAndData.Data), err)
		errTcp := fun.SendTcpData(conn, "relayData", "newWebTaskStopListenErr", tcpData.Command4Str, "", sendData)
		if errTcp != nil {
			// 文案是 `%s 发送Tcp数据错误: %v`：`%s` 按同族约定填 TaskIde（同文件 MitmStop-04 就是这么传的）
			conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-02"}, "", newWebScanTask.TaskIde, errTcp)
		}
		return
	}

	// 端口兜底（2026-11-26）：载荷里的「扫描节点代理端口」用于"任务号在本节点查不到实例、
	// 但端口还被占着"的场景（停止指令发错节点 / 实例归属漂移）。见 stopMITMByTaskIdeWithPorts。
	fallbackPorts := mitmStopFallbackPorts(newWebScanTask)

	err = stopMITMByTaskIdeWithPorts(newWebScanTask.TaskIde, fallbackPorts)

	// 清理 TaskRun / PassiveTraffic（2026-11-26 修）：**无论停止是否完全成功都要清**。
	// 旧实现在 err != nil 时直接 return，把这两个表项留成"僵尸"——任务号下次启动时
	// 被当成"还在跑"，而实例其实已经不在，形成"既停不掉也起不来"的死结。
	conf.L.Lock()
	if conf.GConf.PassiveTraffic != nil { //防止
		delete(conf.GConf.PassiveTraffic, newWebScanTask.TaskIde)
	}
	conf.L.Unlock()

	conf.LTask.Lock()
	delete(conf.GConf.TaskRun, newWebScanTask.TaskIde)
	conf.LTask.Unlock()

	if err != nil {
		sendData, _ := conf.ToJson("newWebTaskStopListenErr", newWebScanTask.TaskIde, conf.MsgFail(500, conf.LangStr("scan.MitmStop-03", ""), err))
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-03"}, newWebScanTask.TaskIde, err)

		err = fun.SendTcpData(conn, "relayData", "newWebTaskStopListenErr", tcpData.Command4Str, "", sendData)
		if err != nil {
			conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-04"}, "", newWebScanTask.TaskIde, err)
		}
		return
	}

	conf.TaskInfo(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-05"}, newWebScanTask.TaskIde)

	sendData, _ := conf.ToJson("newWebTaskStopListenSuccess", newWebScanTask.TaskIde, conf.MsgOk(newWebScanTask.TaskIde+conf.LangStr("scan.MitmStop-05", "")))
	err = fun.SendTcpData(conn, "waitHandle", "newWebTaskStopListenSuccess", tcpData.Command4Str, "", sendData)

	if err != nil {
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStop-06"}, newWebScanTask.TaskIde, err)
	}
}

func (fun *ScanFunClient) MitmStart(conn net.Conn, tcpData conf.TcpDataType) {
	// ⭐⭐⭐ 新增：启动MITM代理（多实例模式） ⭐⭐⭐
	fmt.Println("\n===========================================")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-01"}, "")
	fmt.Println("===========================================")
	var newWebScanTask conf.NewWebScanTaskConfig
	//解析Tcp 发送的json数据
	err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &newWebScanTask)
	if err != nil {
		sendData, _ := conf.ToJson("newWebTaskStartListenErr", newWebScanTask.TaskIde, conf.MsgFail(500, conf.LangStr("scan.MitmStart-01", ""), err))
		fun.SendTcpData(conn, "relayData", "newWebTaskStartListenErr", tcpData.Command4Str, "", sendData)
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-01"}, "", newWebScanTask.TaskIde, err)
		return
	}

	conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-02"}, "", newWebScanTask.TaskIde)

	conf.LTask.Lock()
	tempTaskInfo := conf.GConf.TaskRun[newWebScanTask.TaskIde]
	tempTaskInfo.Config = newWebScanTask
	conf.GConf.TaskRun[newWebScanTask.TaskIde] = tempTaskInfo
	conf.LTask.Unlock()

	if newWebScanTask.HostsContent != "" {
		err = linuxMacWin.SetHosts(newWebScanTask.HostsContent)
		if err != nil {
			conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-03"}, "", newWebScanTask.HostsContent, err)
		}
	}

	//初始化全局被动流量存放数组
	conf.L.Lock()
	if conf.GConf.PassiveTraffic == nil {
		conf.GConf.PassiveTraffic = make(map[string]conf.CapMap)
	}

	taskConfTemp := conf.GConf.PassiveTraffic[newWebScanTask.TaskIde]
	if taskConfTemp.AllHttpCap == nil {
		taskConfTemp.AllHttpCap = make([]*conf.HttpCapturedFlow, 0)
	}

	taskConfTemp.TaskConfig = newWebScanTask
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = taskConfTemp
	conf.L.Unlock()

	// ★★ 系统代理探测（2026-10-17：取消自动填入，只提示）★★
	// 历史（2026-10-15）：探测到系统代理且用户没填下游代理时，把它**自动填进**
	// `CaptureDownProxyAddress`（GUI 同步显示）。用户 2026-10-17 明确要求取消：
	//   1. 「被动流量代理设置」是"用户想让下游走哪个代理"的意图表达，机器上碰巧存在的
	//      系统代理不是这个意图；自动填进去等于**替用户做决定**，用户会当成程序 bug，
	//      而且填进去的值还会被 GUI 采集进任务配置长期保存。
	//   2. ★回环风险（用户点名）★ 抓包时用户**本来就应该**把系统代理设成本 MITM 的 ip:端口；
	//      此时自动填入 = 把 `CaptureDownProxyAddress` 也指向 MITM 自己 ⇒
	//      **MITM 的下游代理指向 MITM 自己**，请求在代理上打转（回环）。
	//      所以"探测到的代理端口 == 本任务 MITM 端口"时**绝不能代填**，也不该提示。
	//   3. 真正要消除的风险不是"界面空着"，而是 go-mitmproxy 在 `Opts.Upstream` 为空时会回退到
	//      `http.ProxyFromEnvironment`（见 go-mitmproxy proxy/proxy.go getUpstreamProxyUrl）⇒
	//      节点机器上的 HTTP_PROXY **静默**变成下游出口。这个风险靠**一条提示**消除，不靠代填。
	//   4. 例外：用户把系统代理直接指向本 MITM 的监听端口 —— 那是抓包的**前提**，是正常操作，
	//      不提示（否则每次抓包都被当成异常报警）。判定见 SystemProxyInfo.IsOwnMitmPort。
	// ⚠️ 本段**不得**再写回 `newWebScanTask.CaptureDownProxyAddress`：下游代理完全由用户在 GUI 决定。
	sysProxy := DetectSystemProxy()
	ownMitmPortSpec := sysProxy.OwnMitmPortSpec(newWebScanTask.ScanNodeMitmProxyPort, newWebScanTask.ControllerProxyListenPort)
	if sysProxy.Found() && ownMitmPortSpec != "" {
		conf.TaskInfo(newWebScanTask.TaskIde,
			conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SystemProxy-02"},
			"", sysProxy.Address, ownMitmPortSpec)
	} else if sysProxy.Found() {
		conf.TaskInfo(newWebScanTask.TaskIde,
			conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.SystemProxy-01"},
			"", sysProxy.EnvName, sysProxy.Address)
	}

	err = fun.InitMITMProxy(newWebScanTask)

	//定时循环被动流量发送到Gui界面
	safeGo("forward-traffic", func() { StartForwardTraffic(newWebScanTask) })

	if err != nil {
		sendData, _ := conf.ToJson("newWebTaskStartListenErr", newWebScanTask.TaskIde, conf.MsgFail(500, conf.LangStr("scan.MitmStart-05", ""), err))
		fun.SendTcpData(conn, "relayData", "newWebTaskStartListenErr", tcpData.Command4Str, "", sendData)
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-04"}, "", newWebScanTask.TaskIde, newWebScanTask, err)
		return
	}

	conf.TaskInfo(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-06"}, "", newWebScanTask.TaskIde, newWebScanTask.ScanNodeMitmProxyPort)
	// 成功回包携带系统代理信息（GUI 据此**提示**用户"下游可能从系统代理出口发出"；
	// 节点侧不再自动填入「被动流量代理设置」，见上方 2026-10-17 说明）。
	// 注意：这是在原有的 `MsgOk(text)` 之外**新增字段**，旧 GUI 只会读 Data 文本、不受影响。
	startListenOk := conf.MsgOk(conf.LangStr("scan.MitmStart-07", "") + newWebScanTask.ScanNodeMitmProxyPort)
	startListenOk.SystemProxy = &conf.SystemProxyPayload{
		Detected:   sysProxy.Found(),
		Address:    sysProxy.Address,
		EnvName:    sysProxy.EnvName,
		Source:     sysProxy.Source,
		IsSelfMitm: ownMitmPortSpec != "",
	}
	sendData, _ := conf.ToJson("newWebTaskStartListenSuccess", newWebScanTask.TaskIde, startListenOk)
	err = fun.SendTcpData(conn, "waitHandle", "newWebTaskStartListenSuccess", tcpData.Command4Str, "", sendData)

	if err != nil {
		conf.TaskError(newWebScanTask.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmStart-08"}, "", newWebScanTask.TaskIde, err)
	}

	// 打印所有MITM实例状态
	//PrintAllMITMStatus()

	// 打印证书安装说明
	//PrintCertificateInfo()

	return
}

// isMitmIPAllowed IP白名单校验（支持CIDR）
func isMitmIPAllowed(clientAddr string, allowIPs []string) bool {
	host, _, err := net.SplitHostPort(clientAddr)
	if err != nil {
		host = clientAddr
	}

	clientIP := net.ParseIP(host)
	if clientIP == nil {
		return false
	}

	for _, allowedIP := range allowIPs {
		allowedIP = strings.TrimSpace(allowedIP)
		if allowedIP == "" {
			continue
		}
		if strings.Contains(allowedIP, "/") {
			_, ipNet, err := net.ParseCIDR(allowedIP)
			if err == nil && ipNet.Contains(clientIP) {
				return true
			}
		} else {
			if net.ParseIP(allowedIP).Equal(clientIP) {
				return true
			}
		}
	}
	return false
}

// NormalizeListenAddr 格式化监听地址
// return: normalizedAddr, host, port, error
func NormalizeListenAddr(input string) (string, string, int, error) {
	input = strings.TrimSpace(input)

	if input == "" {
		return "", "", 0, errors.New("input cannot be empty")
	}

	// ===== 情况1：纯端口（如 8080）=====
	if !strings.Contains(input, ":") {
		port, err := strconv.Atoi(input)
		if err != nil {
			return "", "", 0, errors.New("port must be a number")
		}

		if port < 1 || port > 65535 {
			return "", "", 0, errors.New("port must be between 1 and 65535")
		}

		host := "0.0.0.0"
		return net.JoinHostPort(host, strconv.Itoa(port)), host, port, nil
	}

	// ===== 情况2：host:port 或 :port =====
	host, portStr, err := net.SplitHostPort(input)
	if err != nil {
		return "", "", 0, errors.New("invalid address format, expected host:port")
	}

	// :8080 → 默认监听所有网卡
	if host == "" {
		host = "0.0.0.0"
	}

	port, err := strconv.Atoi(portStr)
	if err != nil {
		return "", "", 0, errors.New("port must be a number")
	}

	if port < 1 || port > 65535 {
		return "", "", 0, errors.New("port must be between 1 and 65535")
	}

	normalized := net.JoinHostPort(host, strconv.Itoa(port))
	return normalized, host, port, nil
}

// ParseProxyLoose 宽松解析代理
// 返回：addr(host:port), username, password
// 永不返回错误，有就提取，没有就返回空
// ParseProxyLoose 宽松解析代理
// 返回：scheme+addr(scheme://host:port), username, password
// 永不返回错误，有就提取，没有就返回空
func ParseProxyLoose(input string) (string, string, string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", ""
	}

	// ===== 尝试补协议 =====
	raw := input
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", "", ""
	}

	// ===== 提取协议头 =====
	scheme := u.Scheme
	if scheme == "" {
		scheme = "http"
	}

	// ===== 提取用户名密码 =====
	var username, password string
	if u.User != nil {
		username = u.User.Username()
		if pass, ok := u.User.Password(); ok {
			password = pass
		}
	}

	// ===== 提取 host:port =====
	hostPort := u.Host
	if hostPort == "" {
		return "", username, password
	}

	// ===== 尝试规范化 host:port =====
	host, port, err := net.SplitHostPort(hostPort)
	if err != nil {
		// 没有端口，直接拼协议返回
		return scheme + "://" + hostPort, username, password
	}

	// 端口合法性判断
	if p, err := strconv.Atoi(port); err == nil && p >= 1 && p <= 65535 {
		return scheme + "://" + net.JoinHostPort(host, port), username, password
	}

	// 端口异常 → 返回原始带协议
	return scheme + "://" + hostPort, username, password
}

// InitMITMProxy 初始化MITM代理引擎（支持多实例，注册表键=TaskIde）
func (fun *ScanFunClient) InitMITMProxy(task conf.NewWebScanTaskConfig) error {
	fmt.Println("\n===========================================")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-02"}, "")
	fmt.Println("===========================================")

	// 创建MITM实例
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-03"}, "", task.ScanNodeMitmProxyPort, task.ControllerProxyListenPort)
	proxyAdd, proxyUser, proxyPass := ParseProxyLoose(task.CaptureDownProxyAddress)
	if strings.Index(task.ControllerProxyListenPort, ":") == -1 {
		task.ControllerProxyListenPort = "0.0.0.0:" + task.ControllerProxyListenPort
	}

	if task.TaskIde == "" {
		// 注册表键为空会把所有任务挤到一个表项里（同 2026-10-20 修复的覆盖问题）。
		// 控制器侧本来就要求 TaskIde ≥8 字符，这里只作最后一道闸。
		return errors.New(conf.LangStr("scan.MitmStart-13", ""))
	}

	err := fun.createMITMInstance(task.TaskIde, task.ScanNodeMitmProxyPort, proxyAdd, proxyUser, proxyPass, task)

	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-04"}, "", err)
		return fmt.Errorf("[MITM] %v\n", err)
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-05"}, "")

	mitmEnginesLock.RLock()
	instanceCount := len(mitmEngines)
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-06"}, "", instanceCount)
	for taskIde, engine := range mitmEngines {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-07"}, "",
			taskIde, engine.gatewayPort, engine.mitmListenPort, engine.downstreamProxy, engine.isRunning)
	}
	mitmEnginesLock.RUnlock()

	if instanceCount == 0 {
		return fmt.Errorf("没有成功创建任何MITM实例")
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-08"}, "", instanceCount)
	fmt.Println("===========================================")

	return nil
}

func (g *ProxyAuthGateway) Start() error {
	ln, err := net.Listen("tcp", g.ListenAddr)
	if err != nil {
		return err
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-09"}, "", g.ListenAddr, g.BackendAddr)
	for {
		conn, err := ln.Accept()
		if err != nil {
			continue
		}
		safeGo("gateway-conn", func() { g.handleConn(conn) })
	}
}
func (g *ProxyAuthGateway) handleConn(clientConn net.Conn) {
	defer clientConn.Close()

	clientAddr := clientConn.RemoteAddr().String()

	// ===== 1. IP白名单 =====
	if len(g.AllowIPs) > 0 {
		if !isMitmIPAllowed(clientAddr, g.AllowIPs) {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-10"}, "", clientAddr)
			clientConn.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n"))
			return
		}
	}

	// ===== 2. 识别协议 =====
	proto, pc, err := detectProtocol(clientConn)
	if err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-07"}, "", clientAddr, err)
		return
	}

	switch proto {
	case protoHTTP:
		g.handleHTTP(pc, clientAddr)
	case protoTLS:
		g.handleTLS(pc, clientAddr)
	case protoSOCKS5:
		g.handleSOCKS5(pc, clientAddr)
	case protoSOCKS4:
		g.handleSOCKS4(pc, clientAddr)
	default:
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-12"}, "", clientAddr)
	}
}

// handleTLS 处理"以 https:// 直接访问代理端口"的连接。
//
// 为什么值得单独支持：用户要求下载页同时兼容 https。证书**尚未安装**时浏览器必然提示
// 证书不受信任——这正好是用户来下载页的目的，所以这里不追求"无警告"，只保证：
//  1. 协议能走通（浏览器会给出"继续访问"的入口，而不是直接连不上）；
//  2. 页面与 http 版完全一致（用户要求「http://tss 与 http://testsecscan/ 页面一样」）。
//
// 握手失败（本机还没有根证书）时直接关闭连接：此时也没有证书可下载，
// 用户按提示先启动一次被动流量监听即可。
func (g *ProxyAuthGateway) handleTLS(clientConn *peekConn, clientAddr string) {
	host := g.ListenAddr

	// 国密浏览器（TLCP ClientHello）：标准库无法握手，改走 gmtls + SM2 根证书。
	// 普通浏览器仍走下面的原有分支，行为完全不变。
	if isGMClientHelloOnConn(clientConn) {
		gmConn, err := handshakeGM(clientConn, host)
		if err != nil {
			return
		}
		defer gmConn.Close()
		g.serveCertPageOnConn(gmConn)
		return
	}

	ca := mitmca.Current()
	if ca == nil {
		loaded, err := mitmca.LoadCA(GetCertPath())
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmCert-01"}, "", clientAddr, err)
			return
		}
		ca = loaded
	}

	// 按 SNI 签发叶子证书；没有 SNI（直接访问 IP）时用连接本地地址兜底
	tlsConn := tls.Server(clientConn, &tls.Config{
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := hello.ServerName
			if name == "" {
				name = host
			}
			return ca.Leaf(name)
		},
		MinVersion: tls.VersionTLS12,
	})

	if err := tlsConn.Handshake(); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmCert-02"}, "", clientAddr, err)
		return
	}
	defer tlsConn.Close()

	g.serveCertPageOnConn(tlsConn)
}

// serveCertPageOnConn 在已握手的连接上读完整请求头并返回证书下载页。
// 普通 TLS 与国密 TLCP 共用。
func (g *ProxyAuthGateway) serveCertPageOnConn(conn net.Conn) {
	// 握手完成后按普通 HTTP 处理，但**必须跳过代理认证**：用户来这里就是为了拿证书，
	// 要求先输代理密码会把没配过密码的用户直接挡在门外。
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReaderSize(conn, 16*1024)

	// 必须读到空行（完整请求头）再回响应：只读一次很可能只拿到半个头，
	// 剩余字节留在内核缓冲区，Close 时 Windows 会直接发 RST，
	// 浏览器表现为"下载页没加载完/连接被重置"。
	firstLine := ""
	total := 0
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		total += len(line)
		if total > 1<<20 {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if firstLine == "" {
			firstLine = trimmed
		}
		if trimmed == "" {
			break
		}
	}
	_ = conn.SetReadDeadline(time.Time{})

	g.writeCertPage(conn, firstLine)
}

func isRequestToProxy(req *http.Request, listenAddr string) bool {
	reqHost := req.Host

	// 去掉端口
	if strings.Contains(reqHost, ":") {
		reqHost = strings.Split(reqHost, ":")[0]
	}

	// 代理监听地址
	proxyHost := listenAddr
	if strings.Contains(proxyHost, ":") {
		proxyHost = strings.Split(proxyHost, ":")[0]
	}

	// 1️⃣ 完全匹配（最重要）
	if reqHost == proxyHost {
		return true
	}

	// 2️⃣ localhost 场景
	if reqHost == "127.0.0.1" || reqHost == "localhost" {
		return true
	}

	return false
}

// proxySelfHostAliases 访问代理自身时**可用作 Host 的别名**（用户要求 http://tss 与
// http://testsecscan 均可打开证书下载页）。
//
// 这两个名字不对应任何真实 DNS 记录：用户需要在 hosts 文件里把它们指向代理所在机器
// （下载页与气球提示里都有说明）。之所以额外接受它们，是因为让用户记一串 IP:端口
// 容易出错——尤其多节点部署时，用户并不知道流量会被调度到哪台节点。
var proxySelfHostAliases = map[string]bool{
	"testsec":     true,
	"testsecscan": true,
	"tss":         true,
}

// isAccessingProxy 判断这次请求是不是"直接访问代理端口"（下载根证书的页面），
// 而不是经由代理访问业务站点。
//
// 2026-11-02 收紧（用户报障：通过代理访问本机 8080 上的站点时，目标一次都没收到请求，
// GUI「扫描URL」也恒空）：旧实现只要 Host 的**主机名**是 127.0.0.1/localhost 就返回下载页，
// 完全不看端口 ⇒ `GET / HTTP/1.1` + `Host: 127.0.0.1:8080` 也被当成访问代理自身。
// 现在必须同时满足"目标就是本代理"：
//   - Host/URL 是代理别名（tss/testsecscan/testsec）→ 是；
//   - origin-form：Host 的端口 == 代理监听端口 → 是（客户端直连的就是本代理）；
//   - absolute-form：URL 端口 == 代理监听端口，且主机是回环/监听地址/本机 IP → 是。
//
// 其余请求一律按业务流量处理；若是 origin-form，handleHTTP 会按 Host 补全为绝对 URL。
func (g *ProxyAuthGateway) isAccessingProxy(head *proxyRequestHead) bool {
	method, target, _, parsed := splitRequestLine(head.requestLine)
	if parsed && strings.EqualFold(method, "CONNECT") {
		return false // CONNECT 由 handleHTTP 的别名分支单独处理
	}

	hostHeader := head.header("Host")

	// 别名：hosts 里把 tss/testsecscan/testsec 指向本机时，浏览器/代理带来的 Host 就是别名。
	if proxySelfHostAliases[hostOnly(hostHeader)] {
		return true
	}

	// absolute-form：目标以 URL 的 host:port 为准（Host 头可能是旧值，不可信）。
	if parsed && isAbsoluteFormTarget(target) {
		u, err := url.Parse(target)
		if err != nil || u.Host == "" {
			return false
		}
		if proxySelfHostAliases[hostOnly(u.Host)] {
			return true
		}
		return g.isSelfListenAddr(u.Host, false)
	}

	// origin-form（或请求行无法解析）：Host 就是客户端直连的目标。
	if hostHeader == "" {
		return false
	}
	return g.isSelfListenAddr(hostHeader, true)
}

// isSelfListenAddr 判断 host:port 是否就是本网关的监听地址。
// originForm=true 表示请求行是相对路径（客户端直连本代理），此时端口一致即可认定；
// absolute-form 还要排除"远端目标恰好也用同一端口"的情况。
func (g *ProxyAuthGateway) isSelfListenAddr(hostport string, originForm bool) bool {
	host, port := splitHostPortLoose(hostport)
	host = strings.Trim(host, "[]")
	if host == "" {
		return false
	}
	if proxySelfHostAliases[strings.ToLower(host)] {
		return true
	}

	_, listenPort := splitHostPortLoose(g.ListenAddr)
	if port == "" {
		// 未写端口按 80 处理：只有代理本身监听 80 时才是访问自身。
		return listenPort == "80"
	}
	if port != listenPort {
		return false
	}
	if isLocalHost(host) {
		return true
	}

	listenHost, _ := splitHostPortLoose(g.ListenAddr)
	listenHost = strings.Trim(listenHost, "[]")
	if listenHost != "" && listenHost != "0.0.0.0" && listenHost != "::" {
		return strings.EqualFold(host, listenHost)
	}
	// 通配监听（0.0.0.0/::）：origin-form 的 Host 必然是客户端直连的本代理；
	// absolute-form 只认本机地址，避免把 `http://remote:同端口/` 误判成下载页。
	return originForm || isLocalHost(host)
}

func isLocalHost(host string) bool {
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.Equal(ip) {
			return true
		}
	}
	return false
}

func splitHostPortLoose(hostport string) (host, port string) {
	hostport = strings.TrimSpace(hostport)
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		return h, p
	}
	return strings.Trim(hostport, "[]"), ""
}

func hostOnly(hostport string) string {
	host, _ := splitHostPortLoose(hostport)
	return strings.ToLower(strings.Trim(host, "[]"))
}

func isAbsoluteFormTarget(target string) bool {
	low := strings.ToLower(target)
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

// isConnectToProxyAlias 判断 CONNECT 的目标是不是"代理自身别名"（tss / testsecscan / testsec）。
//
// 背景：浏览器配了这个代理后访问 `https://tss`，会发 `CONNECT tss:443`。
// 若不特判，这会被当成"要抓 tss 这个站点的流量"转发到后端 mitmproxy 去解析——
// 而 tss 只是 hosts 里的本地别名，根本不是真实站点，最终连接失败。
//
// 只对**别名**生效，不影响正常 CONNECT 外部站点（proxyHost/回环地址不在此列：
// 用户本来就可能通过代理访问本地服务）。
func (g *ProxyAuthGateway) isConnectToProxyAlias(connectLine string) bool {
	// "CONNECT tss:443 HTTP/1.1"
	parts := strings.SplitN(connectLine, " ", 3)
	if len(parts) < 2 {
		return false
	}
	host := parts[1]
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return proxySelfHostAliases[strings.ToLower(strings.Trim(host, "[]"))]
}

// handleProxyAliasConnect 处理"经代理访问 https://tss|https://testsecscan"。
//
// 做法：先回 `200 Connection Established`（浏览器据此认为隧道已建立），
// 然后在同一连接上做 TLS 服务端握手，之后按普通 HTTP 交给证书下载页。
// 这样无论用户用 http 还是 https 打开两个别名，看到的都是同一个下载页。
func (g *ProxyAuthGateway) handleProxyAliasConnect(clientConn *peekConn, pending *bufio.Reader, connectLine string) {
	// 从 CONNECT 目标取 SNI 候选（浏览器通常还会在 ClientHello 里带 ServerName）
	host := g.ListenAddr
	if parts := strings.SplitN(connectLine, " ", 3); len(parts) >= 2 {
		if h, _, err := net.SplitHostPort(parts[1]); err == nil {
			host = h
		} else {
			host = parts[1]
		}
	}

	if _, err := clientConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		return
	}

	// CONNECT 与随后的 TLS ClientHello 可能被上游一次性写入（Burp 等客户端会这样），
	// 那些字节已经被请求头解析用的 bufio.Reader 预读。不把它们放回读取路径，
	// 后面的 Peek/握手就永远等不到 ClientHello（表现为"CONNECT 200 后直接断开"）。
	if pending != nil {
		if n := pending.Buffered(); n > 0 {
			if b, err := pending.Peek(n); err == nil {
				clientConn.peeked = append(clientConn.peeked, b...)
			}
		}
	}

	// 国密浏览器访问 https://tss：CONNECT 之后是 TLCP ClientHello，标准库握手必然失败。
	if isGMClientHelloOnConn(clientConn) {
		gmConn, err := handshakeGM(clientConn, host)
		if err != nil {
			return
		}
		defer gmConn.Close()
		g.serveCertPageOnConn(gmConn)
		return
	}

	ca := mitmca.Current()
	if ca == nil {
		loaded, err := mitmca.LoadCA(GetCertPath())
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmCert-01"}, "", "CONNECT "+host, err)
			return
		}
		ca = loaded
	}

	tlsConn := tls.Server(clientConn, &tls.Config{
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := hello.ServerName
			if name == "" {
				name = host
			}
			return ca.Leaf(name)
		},
		MinVersion: tls.VersionTLS12,
	})
	if err := tlsConn.Handshake(); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmCert-02"}, "", "CONNECT "+host, err)
		return
	}
	defer tlsConn.Close()

	g.serveCertPageOnConn(tlsConn)
}

// ==================== HTTP代理处理（支持407握手）====================

// 请求头读取上限。与 net/http.Server 的默认 MaxHeaderBytes 一致：正常请求远小于它，
// 超过则回 431，避免慢速/超大头把节点内存拖垮。
const (
	proxyGatewayMaxHeadBytes = 1 << 20
	proxyGatewayHeadTimeout  = 30 * time.Second
)

var errProxyHeadTooLarge = errors.New("proxy request header too large")

// proxyRequestHead 是一次代理请求的头部（请求行 + 头字段，不含 body）。
// 保留逐行原文，转发时只做两处最小改写：去掉 Proxy-Authorization、必要时补全请求行。
type proxyRequestHead struct {
	requestLine string   // 不含 CRLF
	headerLines []string // 不含请求行、不含结尾空行
	// bareLF 头里有裸 LF 行尾（没有 CR）：net/http 会把它改写成 CRLF 再转发，
	// 属于"原样透传"的触发条件之一（见 rawRelay.go）。
	bareLF bool
	// rawLines 含行尾的原始行（请求行 + 头字段 + 结尾空行）：原样透传时发给目标的就是这份字节，
	// 裸 LF、头名大小写、行顺序都保持客户端原样（见 buildRawForwardHead）。
	rawLines []string
}

func (h *proxyRequestHead) header(name string) string {
	for _, line := range h.headerLines {
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(line[:idx]), name) {
			return strings.TrimSpace(line[idx+1:])
		}
	}
	return ""
}

// headerNames 返回头字段名（去重标记 dup），用于诊断非法/重复/缺失头；
// 不返回头值，避免把 Cookie/Authorization 写进日志。
func (h *proxyRequestHead) headerNames() []string {
	names := make([]string, 0, len(h.headerLines))
	seen := make(map[string]bool, len(h.headerLines))
	for _, line := range h.headerLines {
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			names = append(names, "<malformed>")
			continue
		}
		name := strings.TrimSpace(line[:idx])
		key := strings.ToLower(name)
		if seen[key] {
			name += "(dup)"
		}
		seen[key] = true
		names = append(names, name)
	}
	return names
}

// readProxyRequestHead 从 reader 读完整请求头（直到空行）。
//
// 旧实现只 Read 一次最多 8192 字节：请求头大于 8KB 时会截断；若截断点落在
// Proxy-Authorization 行中间，重组后会留下半行，内部 net/http 解析失败直接 400。
// 这里按行读到空行为止，保证头部完整（上限 proxyGatewayMaxHeadBytes）。
func readProxyRequestHead(r *bufio.Reader) (*proxyRequestHead, error) {
	var lines, rawLines []string
	total := 0
	bareLF := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		total += len(line)
		if total > proxyGatewayMaxHeadBytes {
			return nil, errProxyHeadTooLarge
		}
		rawLines = append(rawLines, line)
		if !strings.HasSuffix(line, "\r\n") {
			bareLF = true
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "" {
			break
		}
		lines = append(lines, trimmed)
	}
	if len(lines) == 0 {
		return nil, errors.New("empty proxy request head")
	}
	return &proxyRequestHead{requestLine: lines[0], headerLines: lines[1:], bareLF: bareLF, rawLines: rawLines}, nil
}

func splitRequestLine(line string) (method, target, proto string, ok bool) {
	parts := strings.SplitN(line, " ", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// buildForwardHead 重建发往内部 go-mitmproxy 的请求头。
// rewriteTarget=true 时，把 origin-form 请求行按 Host 补成 absolute-form：
// 内部 go-mitmproxy 只接受绝对 URL，否则直接回 400「此为代理服务器，不能直接发起请求」。
func (h *proxyRequestHead) buildForwardHead(rewriteTarget bool) []byte {
	var b strings.Builder
	if method, target, proto, ok := splitRequestLine(h.requestLine); ok {
		if rewriteTarget {
			if absTarget, changed := rewriteOriginFormTarget(method, target, h); changed {
				target = absTarget
			}
		}
		b.WriteString(method)
		b.WriteByte(' ')
		b.WriteString(target)
		b.WriteByte(' ')
		b.WriteString(proto)
		b.WriteString("\r\n")
	} else {
		b.WriteString(h.requestLine)
		b.WriteString("\r\n")
	}

	for _, line := range h.headerLines {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "proxy-authorization:") {
			continue // 代理认证头不能发给目标/内部代理
		}
		b.WriteString(line)
		b.WriteString("\r\n")
	}
	b.WriteString("\r\n")
	return []byte(b.String())
}

// buildRawForwardHead 原样透传用的请求头：逐行保留客户端发来的原始字节（行尾、头名大小写、
// 顺序都不动），只做与 buildForwardHead 相同的两处最小改写——去掉 Proxy-Authorization、
// 必要时把 origin-form 请求行补全为 absolute-form（行尾沿用原请求行的）。
func (h *proxyRequestHead) buildRawForwardHead(rewriteTarget bool) []byte {
	var b strings.Builder
	for i, line := range h.rawLines {
		if i == 0 && rewriteTarget {
			trimmed := strings.TrimRight(line, "\r\n")
			if method, target, proto, ok := splitRequestLine(trimmed); ok {
				if absTarget, changed := rewriteOriginFormTarget(method, target, h); changed {
					b.WriteString(method + " " + absTarget + " " + proto + line[len(trimmed):])
					continue
				}
			}
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "proxy-authorization:") {
			continue
		}
		b.WriteString(line)
	}
	return []byte(b.String())
}

// rewriteOriginFormTarget 把 `GET /path?q=1` 按 Host 补成 `GET http://host/path?q=1`。
// 只处理标准的 origin-form（以 / 开头、不是 CONNECT、不是 OPTIONS *）；
// Host 缺失或不合法时保持原样（仍会走内部代理的 400，与旧行为一致）。
func rewriteOriginFormTarget(method, target string, head *proxyRequestHead) (string, bool) {
	if strings.EqualFold(method, "CONNECT") {
		return "", false
	}
	if target == "*" || !strings.HasPrefix(target, "/") || isAbsoluteFormTarget(target) {
		return "", false
	}
	if strings.ContainsAny(target, " \t\r\n") {
		return "", false
	}
	host := head.header("Host")
	if !validHostHeader(host) {
		return "", false
	}
	// 走明文 HTTP 入口的请求只能是 http；https 会先走 CONNECT（在内部代理里解密）。
	return "http://" + host + target, true
}

func validHostHeader(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	for _, r := range host {
		if r <= ' ' || r == 0x7f || r == '/' || r == '\\' || r == '#' || r == '?' {
			return false
		}
	}
	return true
}

func (g *ProxyAuthGateway) handleHTTP(clientConn *peekConn, clientAddr string) {
	// 请求头改用 bufio.Reader 读：1) 完整读取，避免 8KB 截断；2) 预读到的 body
	// 在后半段从 reader 转发，不会从裸 clientConn 读而丢字节。
	reader := bufio.NewReader(clientConn)

	for attempt := 0; attempt < 2; attempt++ {
		_ = clientConn.SetReadDeadline(time.Now().Add(proxyGatewayHeadTimeout))
		head, err := readProxyRequestHead(reader)
		_ = clientConn.SetReadDeadline(time.Time{})
		if err != nil {
			if errors.Is(err, errProxyHeadTooLarge) {
				_, _ = clientConn.Write([]byte("HTTP/1.1 431 Request Header Fields Too Large\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
			}
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-07"}, "", clientAddr, err)
			return
		}

		firstLine := head.requestLine
		method, target, _, parsed := splitRequestLine(firstLine)
		isConnect := parsed && strings.EqualFold(method, "CONNECT")

		selfAccess := false
		if isConnect {
			selfAccess = g.isConnectToProxyAlias(firstLine)
		} else {
			selfAccess = g.isAccessingProxy(head)
		}
		// rewrite 与 buildForwardHead 的实际行为保持一致：CONNECT 永不改写。
		rewrite := !parsed || (!isConnect && !isAbsoluteFormTarget(target))

		if isConnect {
			if selfAccess {
				// 浏览器配了代理后访问 `https://tss` 会先发 `CONNECT tss:443`（Host 头指向别名，
				// 但走到的是 CONNECT 分支）。这里把它当作"直接访问代理自身"处理：
				// 用本机根证书即时签叶子证书做 TLS 握手，再回证书下载页——
				// 从而让"https 访问 tss/testsecscan"与 http 版页面完全一致（用户要求兼容 https）。
				g.handleProxyAliasConnect(clientConn, reader, firstLine)
				return
			}
		} else if selfAccess {
			g.handleCertPage(clientConn, firstLine)
			return
		}

		// ===== 认证校验 =====
		if g.AuthUser != "" && g.AuthPass != "" {
			clientIP, _, _ := net.SplitHostPort(clientAddr)

			if g.NoIPAuthCache || !g.isIPAuthed(clientIP) {
				authHeader := head.header("Proxy-Authorization")

				if authHeader == "" || !g.checkAuth(authHeader) {
					conf.LogInfo(conf.LogOption{LangKey: "scan.mitmProxyClient-13"}, "", clientAddr)

					// ===== 关键修复：不管CONNECT还是普通HTTP，都在同一连接等重试 =====
					_, _ = clientConn.Write([]byte(
						"HTTP/1.1 407 Proxy Authentication Required\r\n" +
							"Proxy-Authenticate: Basic realm=\"Proxy\"\r\n" +
							"Content-Length: 0\r\n" +
							"Proxy-Connection: keep-alive\r\n" +
							"Connection: keep-alive\r\n" +
							"\r\n",
					))

					// 等待浏览器在同一连接上重发带认证头的请求
					if attempt == 1 {
						return
					}
					conf.LogInfo(conf.LogOption{LangKey: "scan.mitmProxyClient-14"}, "", "retry", clientAddr)
					continue
				}

				// 认证成功，缓存IP（shared 模式下不缓存，见 NoIPAuthCache 说明）
				if !g.NoIPAuthCache {
					g.cacheIP(clientIP)
				}
				conf.LogInfo(conf.LogOption{LangKey: "scan.mitmProxyClient-17"}, "", clientIP)
			} else {
				conf.LogInfo(conf.LogOption{LangKey: "scan.mitmProxyClient-18"}, "", clientIP)
			}
		}

		// origin-form 兼容（2026-11-02）：把 `GET /path` 按 Host 补成绝对 URL 再交给
		// 内部 go-mitmproxy —— 它只接受 absolute-form，否则直接 400「此为代理服务器」。
		// 访问代理自身的请求已在上面分流，不会走到这里，下载页行为保持不变。
		forwardHead := head.buildForwardHead(rewrite)

		// 畸形 / 走私类请求（CL+TE、混淆 TE、不一致的 Content-Length、裸 LF…）：内层 net/http
		// 要么直接 400/501（抓不到），要么规范化后重新序列化（走私特征被拆掉）。这类连接
		// 按原始字节隧道到目标并整段录制（2026-12-27，见 rawRelay.go）。
		if reason := head.rawRelayReason(); reason != "" {
			g.handleRawRelay(clientConn, reader, head, head.buildRawForwardHead(rewrite), clientAddr, reason)
			return
		}

		backendConn, err := net.Dial("tcp", g.BackendAddr)
		if err != nil {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-05"}, "", g.BackendAddr, err)
			_, _ = clientConn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
			return
		}
		defer backendConn.Close()

		if _, err := backendConn.Write(forwardHead); err != nil {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-06"}, "", g.BackendAddr, err)
			return
		}
		pipeWithReader(clientConn, reader, backendConn, clientAddr)
		return
	}
}

// isIPAuthed 检查IP是否已认证且未过期

func (g *ProxyAuthGateway) isIPAuthed(ip string) bool {
	val, ok := g.authCache.Load(ip)
	if !ok {
		return false
	}
	expireAt, ok := val.(time.Time)
	if !ok {
		return false
	}
	if time.Now().After(expireAt) {
		g.authCache.Delete(ip)
		return false
	}
	return true
}

// cacheIP 缓存已认证的IP
func (g *ProxyAuthGateway) cacheIP(ip string) {
	g.authCache.Store(ip, time.Now().Add(24*time.Hour))
}

// handleCertPage 处理证书下载页面请求（明文 HTTP 路径）
func (g *ProxyAuthGateway) handleCertPage(clientConn net.Conn, requestLine string) {
	g.writeCertPage(clientConn, requestLine)
}

// writeCertPage 生成并写回证书下载页（http/https 两条路径共用，保证两种协议页面一致）。
//
// 证书文件名统一从 mitmca 取（root.cer / TestSecscan.pem），不再引用 go-mitmproxy 的
// mitmproxy-ca* 名字——那套文件在新实现下已不再生成。
func (g *ProxyAuthGateway) writeCertPage(clientConn net.Conn, requestLine string) {
	status := CurrentRootCertStatus()

	var body string
	if !status.Ready {
		body = buildCertNotReadyPage()
	} else {
		body = buildCertDownloadPage(status.CertPEM, g.ListenAddr, status.Fingerprint, status.Source, CurrentGMRootCertStatus())
	}

	resp := fmt.Sprintf(
		"HTTP/1.1 200 OK\r\n"+
			"Content-Type: text/html; charset=utf-8\r\n"+
			"Content-Length: %d\r\n"+
			"Connection: close\r\n"+
			"\r\n%s",
		len(body), body)
	_, _ = clientConn.Write([]byte(resp))
}

// ==================== SOCKS5处理 ====================

func (g *ProxyAuthGateway) handleSOCKS5(clientConn *peekConn, clientAddr string) {

	// peekConn已经把0x05放回去，ReadFull读到 [0x05, nMethods]
	header := make([]byte, 2)

	if _, err := io.ReadFull(clientConn, header); err != nil {
		return
	}
	//fmt.Printf("[Gateway][SOCKS5] 收到新连接，来自: %s, 初始字节: %x\n", clientAddr, header[0], header[1])
	// header[0]=0x05(版本), header[1]=nMethods
	nMethods := int(header[1])
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(clientConn, methods); err != nil {
		return
	}

	needAuth := g.AuthUser != "" && g.AuthPass != ""

	if needAuth {
		supportsUserPass := false
		supportsNoAuth := false
		for _, m := range methods {
			if m == 0x02 {
				supportsUserPass = true
			}
			if m == 0x00 {

				//获取被动流量新建web任务配置
				//newWebScanTask := GetNewWebScanTaskConfig(s.ControllerPort)
				// ===== 1. IP白名单校验 =====
				if len(g.AllowIPs) > 0 {
					if isMitmIPAllowed(clientAddr, g.AllowIPs) {
						supportsNoAuth = true
					} //这个分支不在白名单 IP
					/*fmt.Printf("[Socke5] ❌ IP不在白名单: %s\n", clientAddr)
					supportsNoAuth = false*/
				} else {
					supportsNoAuth = true
				}

			}
		}

		if supportsUserPass {
			// ===== 走标准用户名密码认证子协商 =====
			clientConn.Write([]byte{0x05, 0x02})

			authVer := make([]byte, 2)
			if _, err := io.ReadFull(clientConn, authVer); err != nil {
				return
			}
			// authVer[0]=0x01(子协商版本), authVer[1]=ulen
			ulen := int(authVer[1])
			uname := make([]byte, ulen)
			if _, err := io.ReadFull(clientConn, uname); err != nil {
				return
			}
			plenBuf := make([]byte, 1)
			if _, err := io.ReadFull(clientConn, plenBuf); err != nil {
				return
			}
			passwd := make([]byte, int(plenBuf[0]))
			if _, err := io.ReadFull(clientConn, passwd); err != nil {
				return
			}

			if string(uname) != g.AuthUser || string(passwd) != g.AuthPass {
				clientConn.Write([]byte{0x01, 0x01}) // 失败
				conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-20"}, "", string(uname), clientAddr)
				return
			}
			clientConn.Write([]byte{0x01, 0x00}) // 成功
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-21"}, "", string(uname), clientAddr)

		} else if supportsNoAuth {
			// ===== 客户端只支持0x00，依赖IP白名单放行 =====
			// （白名单已在handleConn最前面检查过）
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-22"}, "", clientAddr)
			//clientConn.Write([]byte{0x05, 0xFF}) // 0xFF 表示没有可接受的方法
			//clientConn.Write([]byte{0x05, 0x02}) // 选中账号密码认证
			clientConn.Write([]byte{0x05, 0x00}) //无需认证科继续

		} else {
			// 啥方法都不支持
			clientConn.Write([]byte{0x05, 0xFF})
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-23"}, "", clientAddr)
			return
		}
	} else {
		// 不需要认证，直接选0x00
		//clientConn.Write([]byte{0x05, 0x00})
		// 只有在完全不需要认证时，才选 0x00
		clientConn.Write([]byte{0x05, 0x00})
	}

	// ===== 读取CONNECT请求 =====
	reqHeader := make([]byte, 4)
	if _, err := io.ReadFull(clientConn, reqHeader); err != nil {
		return
	}
	// reqHeader[0]=0x05, [1]=CMD, [2]=RSV, [3]=ATYP
	if reqHeader[1] != 0x01 {
		clientConn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	var targetHost string
	switch reqHeader[3] {
	case 0x01: // IPv4
		addr := make([]byte, 4)
		io.ReadFull(clientConn, addr)
		targetHost = net.IP(addr).String()
	case 0x03: // 域名
		lenBuf := make([]byte, 1)
		io.ReadFull(clientConn, lenBuf)
		domain := make([]byte, int(lenBuf[0]))
		io.ReadFull(clientConn, domain)
		targetHost = string(domain)
	case 0x04: // IPv6
		addr := make([]byte, 16)
		io.ReadFull(clientConn, addr)
		targetHost = "[" + net.IP(addr).String() + "]"
	default:
		clientConn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	portBuf := make([]byte, 2)
	io.ReadFull(clientConn, portBuf)
	targetPort := int(portBuf[0])<<8 | int(portBuf[1])
	targetAddr := fmt.Sprintf("%s:%d", targetHost, targetPort)

	backendConn, err := net.Dial("tcp", g.BackendAddr)
	if err != nil {
		clientConn.Write([]byte{0x05, 0x04, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer backendConn.Close()

	httpConnect := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	backendConn.Write([]byte(httpConnect))

	respBuf := make([]byte, 512)
	rn, _ := backendConn.Read(respBuf)
	if !strings.Contains(string(respBuf[:rn]), "200") {
		clientConn.Write([]byte{0x05, 0x04, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	clientConn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-24"}, "", clientAddr, targetAddr)
	pipe(clientConn, backendConn)
}

// ==================== SOCKS4处理 ====================
func (g *ProxyAuthGateway) handleSOCKS4(clientConn *peekConn, clientAddr string) {
	header := make([]byte, 8)
	if _, err := io.ReadFull(clientConn, header); err != nil {
		return
	}

	cmd := header[1]
	if cmd != 0x01 {
		clientConn.Write([]byte{0x00, 0x5B, 0, 0, 0, 0, 0, 0})
		return
	}

	targetPort := int(header[2])<<8 | int(header[3])
	targetIP := net.IP(header[4:8]).String()

	// userid读掉但不用于认证（SOCKS4协议无密码，仅IP白名单兜底）
	userID := readUntilNull(clientConn)

	var targetHost string
	if header[4] == 0 && header[5] == 0 && header[6] == 0 && header[7] != 0 {
		targetHost = string(readUntilNull(clientConn)) // SOCKS4a域名
	} else {
		targetHost = targetIP
	}
	targetAddr := fmt.Sprintf("%s:%d", targetHost, targetPort)

	// SOCKS4无密码认证能力，IP白名单已在handleConn入口处校验
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-25"}, "",
		string(userID), targetAddr, clientAddr)

	backendConn, err := net.Dial("tcp", g.BackendAddr)
	if err != nil {
		clientConn.Write([]byte{0x00, 0x5B, 0, 0, 0, 0, 0, 0})
		return
	}
	defer backendConn.Close()

	httpConnect := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	backendConn.Write([]byte(httpConnect))

	respBuf := make([]byte, 512)
	rn, _ := backendConn.Read(respBuf)
	if !strings.Contains(string(respBuf[:rn]), "200") {
		clientConn.Write([]byte{0x00, 0x5B, 0, 0, 0, 0, 0, 0})
		return
	}

	clientConn.Write([]byte{0x00, 0x5A, 0, 0, 0, 0, 0, 0})
	pipe(clientConn, backendConn)
}

func pipe(a, b net.Conn) {
	// 每条浏览器连接一对转发协程：用 safeGo 保护，任一侧 panic 只结束该连接，
	// 不会带走整个扫描节点。唤醒放在 fn 内的 defer 里，保证等待方不被卡住。
	done := make(chan struct{}, 2)
	safeGo("gateway-pipe-client-to-backend", func() {
		defer func() { done <- struct{}{} }()
		_, _ = io.Copy(b, a)
	})
	safeGo("gateway-pipe-backend-to-client", func() {
		defer func() { done <- struct{}{} }()
		_, _ = io.Copy(a, b)
	})
	<-done
}

// pipeWithReader 与 pipe 相同，但"客户端 → 后端"方向从 reader 读。
// 请求头解析会把后续字节（body、keep-alive 的下一请求）预读进 bufio.Reader；
// 若这里继续从裸 clientConn 读，预读部分会丢失，表现为请求体被截断或下一请求丢字节。
func pipeWithReader(clientConn net.Conn, clientReader io.Reader, backendConn net.Conn, clientAddr string) {
	done := make(chan struct{}, 2)
	safeGo("gateway-pipe-client-to-backend", func() {
		defer func() { done <- struct{}{} }()
		_, err := io.Copy(backendConn, clientReader)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-09"}, "", clientAddr+"/client->backend", err)
	})
	safeGo("gateway-pipe-backend-to-client", func() {
		defer func() { done <- struct{}{} }()
		_, err := io.Copy(clientConn, backendConn)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-09"}, "", clientAddr+"/backend->client", err)
	})
	<-done
}

func readUntilNull(r io.Reader) []byte {
	var result []byte
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if buf[0] == 0x00 {
				break
			}
			result = append(result, buf[0])
		}
		if err != nil {
			break
		}
	}
	return result
}

func (g *ProxyAuthGateway) checkAuth(authHeader string) bool {
	if !strings.HasPrefix(authHeader, "Basic ") {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(authHeader, "Basic "))
	if err != nil {
		return false
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	return len(parts) == 2 && parts[0] == g.AuthUser && parts[1] == g.AuthPass
}

// initSingleMITMProxy 初始化单个MITM代理（兼容旧配置）
func (fun *ScanFunClient) initSingleMITMProxy(newWebScanTask conf.NewWebScanTaskConfig) error {
	captureDownproxyAdd, downstreamProxyUser, downstreamProxyPass := ParseProxyLoose(newWebScanTask.CaptureDownProxyAddress)

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-26"}, "")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-27"}, "")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-28"}, "", captureDownproxyAdd)

	return fun.createMITMInstance(newWebScanTask.TaskIde, newWebScanTask.ScanNodeMitmProxyPort, captureDownproxyAdd, downstreamProxyUser, downstreamProxyPass, newWebScanTask)
}

// createMITMInstance 创建单个MITM代理实例
//
// 入参 taskIde 是**注册表键**（一个任务一个实例，见 mitmEngines 注释）；
// gatewayListenPort 是**对外的多协议网关端口**（用户在 GUI 填的"扫描节点代理端口"，
// 形如 "8891" / "0.0.0.0:8891"），内部 go-mitmproxy 的端口另分配（mitmInternalPort）。
func (fun *ScanFunClient) createMITMInstance(
	taskIde string,
	gatewayListenPort string,
	downstreamProxy, proxyUser, proxyPass string,
	newWebScanTask conf.NewWebScanTaskConfig,
) error {

	// 被动流量表项初始化（2026-11-02）：不能只依赖 MitmStart 那条指令先跑一遍。
	// 测试/其它入口直接调 InitMITMProxy、或运行期 map 被重置时，Response 回调会
	// `assignment to entry in nil map` panic，被 recoverPanic 吞掉后响应不再回浏览器。
	conf.L.Lock()
	capMap := conf.EnsurePassiveTrafficLocked(taskIde)
	if capMap.AllHttpCap == nil {
		capMap.AllHttpCap = make([]*conf.HttpCapturedFlow, 0)
	}
	capMap.TaskConfig = newWebScanTask
	conf.GConf.PassiveTraffic[taskIde] = capMap
	conf.L.Unlock()

	// ===== 解析对外暴露的地址（网关监听）=====
	gatewayAddr, _, gatewayPort, err := NormalizeListenAddr(gatewayListenPort)
	if err != nil {
		return err
	}

	// ★★ 同任务重复启动 = 重启（2026-10-20）★★
	// 历史行为：直接再建一个实例，而注册表按"控制器端口"键控 ⇒ 前一个实例被覆盖成野实例，
	// 既不在表里（停止指令关不掉它）、两个端口还一直被占着。用户改完端口/规则再点「启动」
	// 就会踩到：新实例可能因端口被野实例占着而起不来，浏览器又仍打在野实例上
	// ⇒「扫描URL」列表恒空，点多少次都一样。
	// 放在这里（创建原语）而不是只放在 MitmStart：任何入口（启动指令 / 换证书重建 / 插件）
	// 都必须满足"一个任务最多一个实例"，否则漏一条路径就又是一次野实例事故。
	if old := mitmEngineByTaskIde(taskIde); old != nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmStart-11"}, "", taskIde, old.gatewayPort)
		if serr := stopMitmEngine(old); serr != nil {
			conf.LogError(conf.LogOption{LangKey: "scan.MitmStart-12"}, "", taskIde, serr)
		}
	}

	// ===== 内部 go-mitmproxy 端口：只绑定回环，从内部端口池里挑一个空闲的 =====
	//
	// 2026-10-20 起不再用"网关端口+1"。那个算法有两个真机事故：
	//  ① 用户把"扫描节点代理端口"从 8890 改成 8891 时，8891 正是上一个实例的内部端口
	//     ⇒ 新实例的网关绑定失败（Windows 直接 WSAEADDRINUSE），而浏览器代理恰好指向 8891
	//     —— 它连上的是**上一个实例的内部代理**：能抓包、但归属上一个任务，GUI 按 TaskIde
	//     过滤后「扫描URL」恒空，且点多少次"启动"都一样（那个端口一直被占着）；
	//  ② 端口池里没有避让逻辑时，两个实例的内部端口还可能互相抢。
	// 现在统一从内部端口池里挑，并显式避开"本次请求的网关端口 + 所有在跑实例的端口"。
	avoid := mitmBusyPorts()
	avoid[gatewayPort] = true
	mitmInternalPort, err := mitmPickInternalPort(avoid)
	if err != nil {
		return fmt.Errorf("无可用端口: %v", err)
	}

	mitmInternalAddr := fmt.Sprintf("127.0.0.1:%d", mitmInternalPort)

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-29"}, "", gatewayAddr)
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-30"}, "", mitmInternalAddr)

	// ===== 创建HTTP客户端 =====
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
			MaxIdleConns:          500,
			MaxIdleConnsPerHost:   100,
			MaxConnsPerHost:       0,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DisableKeepAlives:     false,
			DisableCompression:    false,
			ForceAttemptHTTP2:     false, //禁用http2 否则可能出现崩溃的现象
		},
		Timeout: 120 * time.Second,
	}

	//匹配和替换规则
	rulesArr := make([]conf.DefMatchReplacementRules, 0)
	for _, ruleTemp := range newWebScanTask.DefMatchReplacementRules {
		if ruleTemp.MatchRulesStatus == true { //只添加启用的规则
			rulesArr = append(rulesArr, ruleTemp)
		}
	}

	IsDomainBlack := make([]conf.DefDomainListBlackWhite, 0) //黑名单
	IsDomainWhite := make([]conf.DefDomainListBlackWhite, 0) //白名单
	for _, domainBlackWhiteTemp := range newWebScanTask.DefDomainListBlackWhite {
		if domainBlackWhiteTemp.IsEnabled == true { //只添加启用的规则
			if domainBlackWhiteTemp.IsBlacklist == true { //只添加黑名单
				domainBlackWhiteTemp.Editing = false
				IsDomainBlack = append(IsDomainBlack, domainBlackWhiteTemp)
			} else {
				domainBlackWhiteTemp.Editing = true
				IsDomainWhite = append(IsDomainWhite, domainBlackWhiteTemp)
			}

		}
	}

	if len(IsDomainWhite) > 0 { //存在白名单列表
		IsDomainBlack = make([]conf.DefDomainListBlackWhite, 0) //把黑名单清空掉
		IsDomainBlack = append(IsDomainBlack, IsDomainWhite...) //只保留白名单,同时存在它们是矛盾的
	}

	//在此处先查找启用的规则，避免后面重复查找影响性能
	newWebScanTask.DefMatchReplacementRules = rulesArr
	newWebScanTask.DefDomainListBlackWhite = IsDomainBlack

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-31"}, "", rulesArr)

	engine := &MITMProxyEngine{
		client:          client,
		scanClient:      fun,
		isRunning:       false,
		stopChan:        make(chan bool, 1),
		controllerPort:  newWebScanTask.ControllerProxyListenPort,
		mitmListenPort:  mitmInternalPort, // 注意：存的是内部端口
		gatewayPort:     gatewayPort,      // 对外端口（用户填的那个）
		downstreamProxy: downstreamProxy,
		taskIde:         taskIde,
		taskConfig:      newWebScanTask, // 存入完整 task任务配置
	}

	// ===== 启动失败必须清场（2026-10-20）=====
	// 内部 go-mitmproxy 是**先**起来的，网关/登记都在其后。历史实现在任一步失败时直接 return，
	// 于是内部代理活了下来：它不进注册表（任何"停止"指令都关不掉）、却在回环上开着代理端口。
	// 浏览器一旦指向那个端口就会被它抓包，而它查不到任务配置 ⇒ 回调 panic（被 recoverPanic 吞掉）
	// ⇒ 抓包静默消失。这里用 defer 保证"没走到登记成功就把内部代理关掉"。
	registered := false
	defer func() {
		if !registered && engine.proxy != nil {
			engine.isRunning = false
			if cerr := engine.proxy.Close(); cerr != nil {
				conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-53"}, "", cerr)
			}
		}
	}()

	// ===== 证书路径 =====
	// 固定为 <运行目录>/ScanConfig：证书目录归拢（TestSecTcpSec/tcpsec/certdir.go）明确把
	// mitm 代理证书排除在 certs/ 之外，老部署的证书也在这里。
	certPath := GetCertPath()
	os.MkdirAll(certPath, 0755)
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-32"}, "", certPath)

	// ===== 配置go-mitmproxy（只监听本地）=====
	// NewCaFunc 注入自研根证书（root.cer/TestSecscan.pem/TestSecscan.key，由控制器统一下发）：
	// 不注入的话库会各自生成 mitmproxy-ca*，多节点部署时每台机器的根证书都不同，
	// 用户只装了其中一台就会出现"有时候能抓包、有时候不能"（2026-09-23 修复）。
	// scanAddon 先于 opts 创建：OnResponseStreamed 回调要落到本实例的捕获逻辑上（见 3.1080）。
	scanAddonTemp := MitmAddon{engine: engine, ControllerPort: newWebScanTask.ControllerProxyListenPort}
	scanAddon := &scanAddonTemp
	opts := &proxy.Options{
		Addr:              mitmInternalAddr, // ← 关键：只绑定127.0.0.1
		StreamLargeBodies: 1024 * 1024 * 5,
		// 响应侧捕获缓冲上限 1MB（2026-11-12，见 CLAUDE.md 3.1080）：浏览器文件下载走响应
		// 方向，旧实现沿用 5MB 缓冲阈值——浏览器要等前 5MB 从上游到达才有任何字节，
		// 慢链路上"点了下载没反应"被当成 bug。超过 1MB 立即流式转发给浏览器，
		// 已读前缀经 OnResponseStreamed 建「截断捕获」的被动流量记录。
		ResponseCaptureLimit: 1024 * 1024,
		OnResponseStreamed:   scanAddon.onResponseStreamed,
		SslInsecure:          true,
		CaRootPath:           certPath, // 保留：库用它作为证书目录的兜底语义
		NewCaFunc:            newCAFunc(certPath),
		// 上游 TLS 握手失败（两次尝试都失败）时把真实原因写进节点日志：
		// 浏览器侧只会显示一句 SSL_ERROR_INTERNAL_ERROR_ALERT，没有这条日志无法排查
		// （2026-10-22：IP 目标无 SNI / 老旧套件站点报障）。
		OnTLSHandshakeError: func(host string, hsErr error) {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmTls-01"}, "", host, hsErr)
		},
		// 镜像客户端配置握手失败、放宽配置重试成功：记录一条提示，便于确认命中了老设备。
		OnTLSHandshakeRetry: func(host string, firstErr error) {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmTls-02"}, "", host, firstErr)
		},
		// 客户端（浏览器/Burp）与 MITM 的 TLS 握手诊断（2026-11-02）：
		// 旧实现握手失败只写 logrus/stderr，节点业务日志里看不到；用户侧表现为
		// "CONNECT 正常但一直没有请求进扫描URL"，无法区分证书信任问题与客户端未发请求。
		OnClientTLSHandshakeError: func(host string, hsErr error) {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmDiag-15"}, "", host, hsErr)
		},
		OnUpstreamRetry: func(url string, retryErr error) {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmDiag-19"}, "", url, retryErr)
		},
		// 「首开 502、刷新就好」排查链（2026-12-14）：这一组诊断回答三个问题——
		//   ① 浏览器到底协商的是 h2 还是 http/1.1（OnClientHello/OnClientTLSHandshakeOK）；
		//   ② 前置请求（preflight）走没走到 MITM（OnClientTLSHandshakeOK 无请求记录）；
		//   ③ CONNECT 阶段是否失败（HTTPConnectError，见 MitmHTTP.go）。
		OnClientHello: func(host string, protos []string) {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-20"}, "", host, strings.Join(protos, " "))
			if f := mitmTestOnClientHello; f != nil {
				f(host, protos)
			}
		},
		// ALPN 协商 h2、实际发 h1（2026-12-14）：「首开 502、刷新就好」的真实成因之一——
		// 旧实现直接把连接交给 http2.Server，被判 bogus greeting 断开。
		OnAlpnProtoMismatch: func(host, negotiated, firstLine string) {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmDiag-24"}, "", host, negotiated, firstLine)
		},
		OnClientTLSHandshakeOK: func(host, proto string) {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-21"}, "", host, proto)
			if f := mitmTestOnClientTLSOK; f != nil {
				f(host, proto)
			}
		},
		// 国密证书源（2026-11-03）：与 RSA 根证书同端口，按 ClientHello 自动分流。
		// 证书未下发时仍允许启动：普通 HTTPS 抓包不受影响，国密握手会报错并记日志。
		GMCert: newGMCertSource(certPath),
		// 普通浏览器访问只支持国密的站点：普通 TLS 两次失败后自动改走 SM2 握手成功。
		OnGMUpstreamFallback: func(host string, firstErr error) {
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmTls-05"}, "", host, firstErr)
		},
	}
	// 启动标识（2026-11-02）：确认运行中的节点确实加载了"客户端优先协商 h2"的版本。
	// 日志没有这一行 = 节点仍是旧二进制。
	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-18"}, "")

	// ===== 配置下游代理 =====
	if downstreamProxy != "" {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-33"}, "", downstreamProxy)
		if proxyUser != "" && proxyPass != "" {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-34"}, "", proxyUser)
			if !strings.Contains(downstreamProxy, "@") {
				if strings.HasPrefix(downstreamProxy, "http://") {
					downstreamProxy = fmt.Sprintf("http://%s:%s@%s",
						proxyUser, proxyPass,
						strings.TrimPrefix(downstreamProxy, "http://"))
				} else if strings.HasPrefix(downstreamProxy, "socks5://") {
					downstreamProxy = fmt.Sprintf("socks5://%s:%s@%s",
						proxyUser, proxyPass,
						strings.TrimPrefix(downstreamProxy, "socks5://"))
				}
			}
		}
		opts.Upstream = downstreamProxy
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-35"}, "")
	}

	// ===== 创建go-mitmproxy实例 =====
	engine.proxy, err = proxy.NewProxy(opts)
	if err != nil {
		return fmt.Errorf("创建代理实例失败: %w", err)
	}

	// ===== 只添加扫描插件，MitmAddon（认证交给网关处理）=====
	// 配置由 addon 直接读 **本实例**（engine.currentTaskConfig），不再按控制器端口查全局表
	//（scanAddon 已在 opts 之前创建——OnResponseStreamed 回调引用，2026-11-12）
	engine.proxy.AddAddon(scanAddon)

	// ===== 启动go-mitmproxy（内部，仅本地）=====
	// 就绪信号（2026-12-14 修复「启动后偶发 502」）：旧实现固定 sleep 1s 就当就绪，
	// 内部代理首启动（生成证书/机器繁忙）常超过 1s ⇒ 网关已在收流量、内部端口还没 listen。
	// 改用 fork 的 OnListening 回调（net.Listen 成功后、进入 Serve 前触发）。
	proxyReady := make(chan error, 1)
	opts.OnListening = func(addr string) {
		select {
		case proxyReady <- nil:
		default:
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-36"}, "", addr)
	}
	safeGo("mitm-proxy-start", func() {
		engine.startAt = time.Now()
		if err := engine.proxy.Start(); err != nil {
			select {
			case proxyReady <- fmt.Errorf("内部MITM代理启动失败: %w", err):
			default:
			}
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-37"}, "", err)
			engine.isRunning = false
		}
	})

	select {
	case perr := <-proxyReady:
		if perr != nil {
			return perr
		}
		engine.isRunning = true
	case <-time.After(mitmProxyReadyTimeout):
		engine.isRunning = false
		return fmt.Errorf("内部MITM代理 %s 内未就绪", mitmProxyReadyTimeout)
	}

	// ===== 启动TCP认证网关（对外暴露）=====
	// 解析网关监听的host部分（0.0.0.0 或指定IP）
	gwHost, _, _ := net.SplitHostPort(gatewayAddr)
	if gwHost == "" {
		gwHost = "0.0.0.0"
	}
	gwListenAddr := net.JoinHostPort(gwHost, fmt.Sprintf("%d", gatewayPort))

	// ===== 启动网关时保存 listener =====
	// 带重试：同任务"重启"（改设置/改端口后重新点启动）会先关掉自己的旧监听，
	// 而旧监听受理过的连接可能还处于 TIME_WAIT —— 立刻重绑同一个端口在 Windows 上会
	// 报 WSAEADDRINUSE。这里最多等 ~2 秒，避免"重启即失败"的假故障。
	gwListener, err := listenTCPWithRetry(gwListenAddr, 5, 400*time.Millisecond)
	if err != nil {
		// 端口占用要给"下一步怎么办"（2026-10-20）：以前只有裸的 bind 错误，
		// 用户只能看到"启动失败"，不知道是谁占着、该换端口还是去停别的任务。
		if ownerTask, role := mitmPortOwner(gatewayPort); ownerTask != "" {
			if role == "internal" {
				// 这种情况尤其要写清楚：占用者是**内部代理端口**（仅回环），用户从端口号上看不出来
				return fmt.Errorf(conf.LangStr("scan.MitmStart-14", ""), gatewayPort, ownerTask)
			}
			return fmt.Errorf(conf.LangStr("scan.MitmStart-09", ""), gatewayPort, ownerTask)
		}
		return fmt.Errorf(conf.LangStr("scan.MitmStart-10", ""), gatewayPort, err)
	}
	engine.gatewayListener = gwListener // ← 保存引用

	// shared 模式下浏览器流量由控制器经 TCP 管道原样送到节点，节点必须回连**多协议网关**
	// （而不是内部的 go-mitmproxy）：http/socks5/socks4 的协议解析与代理认证都在网关里，
	// 直连内部端口只认 HTTP 代理协议，SOCKS 会握手失败。
	// 网关可能绑定 0.0.0.0，回连时换成回环地址。
	dialHost := gwHost
	if dialHost == "" || dialHost == "0.0.0.0" || dialHost == "::" {
		dialHost = "127.0.0.1"
	}
	engine.gatewayDialAddr = net.JoinHostPort(dialHost, fmt.Sprintf("%d", gatewayPort))

	allowIPs := newWebScanTask.AllowSourceIPs
	if newWebScanTask.ProxyMode == "shared" && len(allowIPs) > 0 {
		// 白名单校验已经在控制器侧按浏览器来源 IP 做过；节点侧看到的来源恒为回环，
		// 这里补上回环，否则用户配了白名单就会把 shared 流量全部 403 掉。
		// 只在用户确实配了白名单时补——空白名单原本是"放行所有"，不能因为补回环而把网关白名单打开。
		allowIPs = UniqueStringsSorted(append(append([]string{}, allowIPs...), "127.0.0.1"))
	}

	gateway := &ProxyAuthGateway{
		ListenAddr:    gwListenAddr,
		BackendAddr:   mitmInternalAddr,
		AuthUser:      newWebScanTask.MitmProxyAuthUser,
		AuthPass:      newWebScanTask.MitmProxyAuthPass,
		AllowIPs:      allowIPs,
		TaskIde:       newWebScanTask.TaskIde,
		NoIPAuthCache: newWebScanTask.ProxyMode == "shared",
	}

	safeGo("gateway-accept", func() {
		// 改成用已有的 listener 启动，而不是在 Start() 内部 net.Listen
		if err = gateway.StartWithListener(gwListener); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-38"}, "", err)
		}
	})

	/*	go func() {
		if err = gateway.Start(); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-38"}, "", err)
		}
	}()*/

	// 等待网关启动
	time.Sleep(500 * time.Millisecond)

	StartFlowCleanup() //定期清理超时的 CapturedFlow

	// ===== 保存到全局管理器（键 = TaskIde，2026-10-20 起）=====
	mitmEnginesLock.Lock()
	mitmEngines[taskIde] = engine
	mitmEnginesLock.Unlock()
	registered = true // 走到这里才算"真的起来了"：defer 里的清场不再触发

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-39"}, "")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-40"}, "", gwListenAddr)
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-41"}, "", mitmInternalAddr)

	return err
}

// UniqueStringsSorted 去重处理
func UniqueStringsSorted(arr []string) []string {
	if len(arr) == 0 {
		return arr
	}

	sort.Strings(arr)

	result := []string{arr[0]}
	for i := 1; i < len(arr); i++ {
		if arr[i] != arr[i-1] {
			if arr[i] != "" {
				result = append(result, arr[i])
			}

		}
	}

	return result
}

// StartWithListener 使用外部传入的 listener 启动（便于外部关闭）
func (g *ProxyAuthGateway) StartWithListener(ln net.Listener) error {
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-09"}, "", g.ListenAddr, g.BackendAddr)
	num := 0
	t1 := time.Now()

	for {
		conn, err := ln.Accept()
		if err != nil {
			// listener 被关闭时会走到这里，正常退出
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-42"}, "", err)
			return err
		}
		num = num + 1

		if num == 1 { //第一个连接来自控制器需要放行，否则用户可能没办法使用代理功能
			t2 := time.Now()
			if len(g.AllowIPs) > 0 {
				if t2.Sub(t1) <= 2*time.Minute { //启动时间小于2分钟有连接进入

					_, remoteAddr, _, _ := NormalizeListenAddr(conn.RemoteAddr().String())
					conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-43"}, "", remoteAddr)
					if remoteAddr != "" {
						g.AllowIPs = append(g.AllowIPs, remoteAddr)
						g.AllowIPs = UniqueStringsSorted(g.AllowIPs) //去重处理
					}

				}

			}

		}

		safeGo("gateway-conn", func() { g.handleConn(conn) })
	}
}

// ==================== MITM代理动态管理 ====================

// stopMitmEngine 关掉单个实例（关网关监听 + 关内部代理 + 摘除注册表），幂等。
//
// 网关与内部代理都要关：只关网关会留下内部代理在回环上继续服务（历史真机事故），
// 浏览器一旦指到那个端口就会被它抓包，而它已经没有归属任务 ⇒ 抓包变成"看得见上网、看不见数据包"。
func stopMitmEngine(engine *MITMProxyEngine) error {
	if engine == nil {
		return nil
	}

	var lastErr error

	// MITM 停止：放行该任务所有挂起中的拦截包并清理拦截状态（2026-09-29 拦截功能）
	StopMitmInterceptByTaskIde(engine.taskIde)

	// 1. 关闭网关 TCP 监听
	if engine.gatewayListener != nil {
		if err := engine.gatewayListener.Close(); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-45"}, "", err)
			lastErr = err
		}
		engine.gatewayListener = nil
	}

	// 2. 关闭 go-mitmproxy
	if engine.proxy != nil {
		if err := engine.proxy.Close(); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-48"}, "", err)
			lastErr = err
		}
	}

	engine.isRunning = false

	// 3. 摘除注册表
	mitmEnginesLock.Lock()
	if cur, ok := mitmEngines[engine.taskIde]; ok && cur == engine {
		delete(mitmEngines, engine.taskIde)
	}
	mitmEnginesLock.Unlock()

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-49"}, "", engine.taskIde, engine.gatewayPort)

	return lastErr
}

// StopMITMByTaskIde 根据 TaskIde 停止对应的 MITM 实例
// source =0 关闭特定 1=关闭全部
// taskIde 填写all则关闭所有的被动代理监听端口
//
// 幂等语义（2026-11-26 用户报障：停止偶发失败后按钮卡死、也起不了新端口）：
//   · 该任务没有实例 ⇒ **不是错误**。旧实现这里 return error，`MitmStop` 收到后立刻回
//     `newWebTaskStopListenErr` 并跳过后面清 `PassiveTraffic`/`TaskRun`，GUI 停止失败分支又
//     不解锁按钮 ⇒ 用户既停不掉也启不了，只能重启 GUI。
//     现在按"目标状态"语义返回：实例不存在 = 已经停好了。
//   · 实例不存在但**端口还被本节点某个实例占着** ⇒ 按端口枚举兜底释放（见下方 fallbackPorts）。
//     这是"停止指令发到了错误的节点/任务归属漂移"时唯一能自愈的路径：否则端口永远无人回收。
func StopMITMByTaskIde(taskIde string) error {
	return stopMITMByTaskIdeWithPorts(taskIde, nil)
}

// stopMITMByTaskIdeWithPorts 按任务停实例；按任务查不到时，用 fallbackPorts（网关/内部端口）
// 枚举本节点实例兜底释放。
//
// fallbackPorts 来自停止指令载荷里的「扫描节点代理端口」——只有当**该任务在本节点没有实例**时
// 才启用，避免把另一个任务正在合法使用的端口误关（那时会写 Warn 日志，带上原属任务号）。
func stopMITMByTaskIdeWithPorts(taskIde string, fallbackPorts []int) error {
	mitmEnginesLock.RLock()
	targets := make([]*MITMProxyEngine, 0, len(mitmEngines))
	fallback := make([]*MITMProxyEngine, 0, 1)
	requested := make(map[int]bool, len(fallbackPorts))
	for _, p := range fallbackPorts {
		if p > 0 {
			requested[p] = true
		}
	}
	for _, engine := range mitmEngines {
		if engine == nil {
			continue
		}
		if taskIde == "all" || engine.taskIde == taskIde {
			targets = append(targets, engine)
			continue
		}
		// 按端口兜底：任务号对不上，但端口正是本次请求要停的那个
		if requested[engine.gatewayPort] || requested[engine.mitmListenPort] {
			fallback = append(fallback, engine)
		}
	}
	mitmEnginesLock.RUnlock()

	if len(targets) == 0 {
		if len(fallback) == 0 {
			// 没有任何实例承载这个任务、也没有端口残留 ⇒ 已经处于"已停止"状态。
			// 返回 nil（而不是 scan.MitmStop-07）：调用方据此走正常的清理 + 成功回包。
			conf.LogInfo(conf.LogOption{LangKey: "scan.MitmStop-08"}, "", taskIde)
			stopForwardTrafficIfIdle()
			return nil
		}
		// 端口兜底：先明确记一笔"谁被释放了"，便于事后追溯跨任务误停。
		for _, engine := range fallback {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmStop-09"}, "", taskIde, engine.gatewayPort, engine.taskIde)
		}
		targets = fallback
	}

	var lastErr error
	for _, engine := range targets {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-44"}, "", taskIde, engine.taskIde)
		if err := stopMitmEngine(engine); err != nil {
			lastErr = err
		}
	}

	stopForwardTrafficIfIdle()

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-47"}, "", taskIde, len(targets))
	return lastErr
}

// mitmStopFallbackPorts 从停止指令载荷里取"本次要停的端口"，供按任务查不到实例时兜底。
//
// 取两个来源（都解析成纯端口号，忽略 host 部分）：
//   · ScanNodeMitmProxyPort —— 用户填的网关端口（与实例 gatewayPort 对应）；
//   · ScanNodeTcpProxyPortMapping —— 旧字段，部分调用方只填这个。
// 解析不出就返回空切片（此时只做幂等，不做端口兜底）。
func mitmStopFallbackPorts(task conf.NewWebScanTaskConfig) []int {
	out := make([]int, 0, 2)
	for _, raw := range []string{task.ScanNodeMitmProxyPort, task.ScanNodeTcpProxyPortMapping} {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		_, _, port, err := NormalizeListenAddr(s)
		if err != nil || port <= 0 {
			continue
		}
		dup := false
		for _, p := range out {
			if p == port {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, port)
		}
	}
	return out
}

// stopForwardTrafficIfIdle 本节点已没有任何实例时停掉流量转发协程（无实例还转发=空转）
func stopForwardTrafficIfIdle() {
	if mitmEngineCount() != 0 {
		return
	}
	if conf.GConf.ChanStop.CapMapStopChan == nil {
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-46"}, "")
	close(conf.GConf.ChanStop.CapMapStopChan)
	conf.GConf.ChanStop.CapMapStopChan = nil
}

// mitmEngineAlive 判断实例是否**真的还活着**（2026-11-26）。
//
// 为什么不能只看 `isRunning`：那个布尔只在启动/停止路径里被赋值。
// 网关 accept 循环因 listener 被外部关闭而退出、内部 go-mitmproxy 自行崩掉、
// 或者启动走到一半失败，`isRunning` 都可能还停在 true ——
// 这就是"界面显示在监听、实际端口已死"的来源。
//
// 判据（任一成立即认为已死）：
//   · 没有网关 listener 或没有内部代理对象；
//   · listener 地址取不到（已被 Close，net.Listener 关闭后 Addr 实现不再保证有效）。
// 注意：本函数**不**主动拨号探测——拨号会在这台网关的日志里留下一条真实连接记录，
// 且自连 TCP 代理会进入 CONNECT 处理分支，副作用大于收益。
func mitmEngineAlive(engine *MITMProxyEngine) bool {
	if engine == nil {
		return false
	}
	if engine.gatewayListener == nil || engine.proxy == nil {
		return false
	}
	if engine.gatewayListener.Addr() == nil {
		return false
	}
	if !engine.isRunning {
		return false
	}
	// 2026-12-14：网关端口真实可达性探测（休眠/网络重置后句柄可能仍在而端口已死）
	return engine.gatewayDialProbe()
}

// gatewayDialProbe 短超时拨号探活网关端口（只建连、不写字节、立刻关闭）
func (engine *MITMProxyEngine) gatewayDialProbe() bool {
	addr := engine.gatewayDialAddr
	if addr == "" && engine.gatewayPort > 0 {
		addr = net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", engine.gatewayPort))
	}
	if addr == "" {
		return false
	}
	conn, err := net.DialTimeout("tcp", addr, mitmAliveProbeTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// mitmAliveProbeTimeout 探活拨号超时
const mitmAliveProbeTimeout = 800 * time.Millisecond

// mitmAliveEngines 当前**真正存活**的实例数（供状态展示/自检用，不复用 isRunning 布尔）
func mitmAliveEngines() int {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	n := 0
	for _, engine := range mitmEngines {
		if mitmEngineAlive(engine) {
			n++
		}
	}
	return n
}

// mitmEngineCount 当前在跑的实例数
func mitmEngineCount() int {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()
	return len(mitmEngines)
}

// StopMITMProxy 停止MITM代理
func (engine *MITMProxyEngine) StopMITMProxy() error {
	if engine == nil {
		return fmt.Errorf("MITM引擎未初始化")
	}

	if !engine.isRunning {
		return fmt.Errorf("MITM代理未运行")
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-48"}, "")

	// 关闭代理
	if engine.proxy != nil {
		engine.proxy.Close()
	}

	engine.isRunning = false

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-49"}, "")
	return nil
}

// StartMITMProxy 启动MITM代理
func (engine *MITMProxyEngine) StartMITMProxy() error {
	if engine == nil {
		return fmt.Errorf("MITM引擎未初始化")
	}

	if engine.isRunning {
		return fmt.Errorf("MITM代理已在运行")
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-50"}, "")

	// 重新启动代理服务
	safeGo("mitm-proxy-restart", func() {
		engine.isRunning = true
		engine.startAt = time.Now()

		if err := engine.proxy.Start(); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-51"}, "", err)
			engine.isRunning = false
		}
	})

	// 等待启动
	time.Sleep(2 * time.Second)

	if engine.isRunning {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-52"}, "")
		return nil
	}

	return fmt.Errorf("MITM代理启动失败")
}

// GetMITMStatus 获取MITM代理状态
func (engine *MITMProxyEngine) GetMITMStatus() map[string]interface{} {
	if engine == nil {
		return map[string]interface{}{
			"initialized": false,
			"running":     false,
		}
	}

	status := map[string]interface{}{
		"initialized": true,
		"running":     engine.isRunning,
	}

	if engine.isRunning {
		uptime := time.Since(engine.startAt).Round(time.Second)
		status["uptime"] = uptime.String()
		status["start_at"] = engine.startAt.Format("2006-01-02 15:04:05")
	}

	return status
}

// PrintMITMStatus 打印MITM代理状态
func (engine *MITMProxyEngine) PrintMITMStatus() {
	fmt.Println("\n===========================================")
	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-53"}, "")
	fmt.Println("===========================================")

	if engine == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-54"}, "")
		return
	}

	if engine.isRunning {
		uptime := time.Since(engine.startAt).Round(time.Second)
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-55"}, "")
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-56"}, "", uptime)
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-57"}, "", engine.startAt.Format("2006-01-02 15:04:05"))
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-58"}, "")
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-59"}, "")
	}

	fmt.Println("===========================================")
}

// GetMITMEngine 根据控制器端口获取MITM引擎实例
// 支持精确匹配和端口后缀匹配（"8899" 可匹配 "127.0.0.1:8899" 或 "0.0.0.0:8899"）
// GetMITMEngine 根据控制器端口获取MITM引擎实例（2026-10-20 起注册表键=TaskIde，
// 本函数保留给"按端口找实例"的调用方用；配置请走 MitmAddon.currentTaskConfig）
func GetMITMEngine(controllerPort string) *MITMProxyEngine {
	return mitmEngineByControllerPort(controllerPort)
}

// GetAllMITMEngines 获取所有MITM引擎实例（键=TaskIde）
func GetAllMITMEngines() map[string]*MITMProxyEngine {
	mitmEnginesLock.RLock()
	defer mitmEnginesLock.RUnlock()

	// 返回副本以避免并发问题
	engines := make(map[string]*MITMProxyEngine)
	for k, v := range mitmEngines {
		engines[k] = v
	}
	return engines
}

func (s *MitmAddon) ClientConnected(client *proxy.ClientConn) {
	defer recoverPanic("mitm-ClientConnected")
	if trafficLogVerbose() { // 每连接一条，默认关闭
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-60"}, "", client.Conn.RemoteAddr())
	}
}

func (s *MitmAddon) ServerConnected(ctx *proxy.ConnContext) {
	defer recoverPanic("mitm-ServerConnected")
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-61"}, "", ctx.ServerConn.Address)
	}
}

func (s *MitmAddon) ServerDisconnected(ctx *proxy.ConnContext) {
	defer recoverPanic("mitm-ServerDisconnected")
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-62"}, "", ctx.ServerConn.Address)
	}
}

func (s *MitmAddon) TlsEstablishedServer(ctx *proxy.ConnContext) {
	defer recoverPanic("mitm-TlsEstablishedServer")
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-63"}, "", ctx.ServerConn.Address)
	}
}

func (s *MitmAddon) Requestheaders(f *proxy.Flow) {
	defer recoverPanic("mitm-Requestheaders")
}

// ==================== 流式处理 ====================
func (s *MitmAddon) StreamRequestModifier(f *proxy.Flow, in io.Reader) (out io.Reader) {
	// panic 时退化成"原样透传"：这里必须给命名返回值兜底，
	// 否则恢复后返回 nil，go-mitmproxy 拿到 nil reader 会直接崩掉这条连接。
	out = in
	defer recoverPanic("mitm-StreamRequestModifier")
	// 大请求体流式处理（超过StreamLargeBodies阈值时触发）
	// 直接返回原始reader不做修改，如需修改可包装reader
	return in
}

// ==================== 错误处理 ====================
// 上游请求失败的处理见 MitmHTTP.go 的 RequestError（其中已补 TLS 错误日志，
// 覆盖"握手完成后才失败"的场景）。

/*func (s *ScanAddon) StreamResponseModifier(f *proxy.Flow, in io.Reader) io.Reader {
	body, _ := io.ReadAll(in)

	conf.LogDebug(conf.LogOption{LangKey: "scan.mitmProxyClient-64"}, "", string(body))

	return io.NopCloser(bytes.NewReader(body))
}*/
