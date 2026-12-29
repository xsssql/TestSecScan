package scanFun

// MitmIntercept.go —— MITM 拦截（Burp Intercept 同款，2026-09-29）
//
// 原理：go-mitmproxy 的 addon.Request / addon.Response 回调在该 flow 的处理 goroutine 里
// **同步调用**，且回调返回之后才组装上游请求 / 回写浏览器（attacker.go）。
// 因此在回调里阻塞等待 GUI 指令即可实现"暂停 flow"：
//
//	请求方向：Request 回调（规则/插件修改完成后）→ 组包推 GUI → 阻塞等待
//	          ├─ forward（带修改）→ 解析 GUI 修改后的报文写回 f.Request → 放行发往远端
//	          ├─ forward（无修改）→ 原样放行（GUI 的「下一个」）
//	          └─ drop            → 给 f.Response 赋占位响应，库会直接回浏览器、不再连远端
//	响应方向：Response 回调 → 同上，forward 时把修改后的报文写回 f.Response 回给浏览器
//
// 指令与结构体镜像说明见 confType/MitmIntercept.go 顶部注释。

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
)

// mitmInterceptMaxPending 单任务最大同时挂起包数：拦截开启后浏览器并发请求会全部挂起，
// 无上限的话一个大站能把内存与 GUI 列表同时打爆；超限的新包不拦截、直接放行。
const mitmInterceptMaxPending = 200

// mitmInterceptWaitTimeout 等待 GUI 放行的超时：GUI 关闭/断线/用户忘记处理时兜底放行，防止浏览器永久挂死。
// 不能太长：挂起期间上游 keep-alive 连接会被服务器空闲关闭，超时放行后必须换新连接（见 interceptRequest）
const mitmInterceptWaitTimeout = 2 * time.Minute

// mitmInterceptDropBody 丢弃动作回给浏览器的占位响应体
var mitmInterceptDropBody = []byte("TestSecScan: this packet was intercepted and dropped.")

// mitmInterceptDropHeaders 丢弃动作占位响应的协议头
func mitmInterceptDropHeaders() http.Header {
	return http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Cache-Control": {"no-store"}}
}

// ── 拦截状态（按 TaskIde 隔离）─────────────────────────────────────────────

type mitmInterceptItem struct {
	packet   conf.MitmInterceptPacket
	actionCh chan conf.MitmInterceptAction // 容量 1：GUI 放行信号
}

type mitmInterceptState struct {
	mu      sync.Mutex
	cfg     conf.MitmInterceptConfig
	pending map[string]*mitmInterceptItem // key = FlowId|Direction
}

var (
	mitmInterceptMu     sync.RWMutex
	mitmInterceptStates = make(map[string]*mitmInterceptState)
)

// getMitmInterceptState 取任务拦截状态，不存在返回 nil
func getMitmInterceptState(taskIde string) *mitmInterceptState {
	mitmInterceptMu.RLock()
	defer mitmInterceptMu.RUnlock()
	return mitmInterceptStates[taskIde]
}

// interceptPendingKey 挂起表 key：同一个 flow 的请求/响应可能先后都被拦截
func interceptPendingKey(flowId, direction string) string {
	return flowId + "|" + direction
}

// interceptCaptureOn 当前是否应拦截该方向（加锁读开关）
func (st *mitmInterceptState) interceptCaptureOn(direction string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !st.cfg.Enable {
		return false
	}
	if direction == conf.MitmInterceptDirRequest {
		return st.cfg.CaptureRequest
	}
	return st.cfg.CaptureResponse
}

// registerItem 登记挂起项；返回 false 表示超限或重复，调用方应直接放行
func (st *mitmInterceptState) registerItem(item *mitmInterceptItem, key string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.pending) >= mitmInterceptMaxPending {
		return false
	}
	if _, exists := st.pending[key]; exists {
		return false
	}
	st.pending[key] = item
	return true
}

// removeItem 移除挂起项（超时/放行后调用）
func (st *mitmInterceptState) removeItem(key string) {
	st.mu.Lock()
	delete(st.pending, key)
	st.mu.Unlock()
}

// resolveItem GUI 动作到达：投递信号并移除挂起项；返回 false = 没有这个挂起包（已超时放行/已停止拦截）
func (st *mitmInterceptState) resolveItem(action conf.MitmInterceptAction) bool {
	key := interceptPendingKey(action.FlowId, action.Direction)
	st.mu.Lock()
	item, ok := st.pending[key]
	if ok {
		delete(st.pending, key)
	}
	st.mu.Unlock()
	if !ok {
		return false
	}
	select { // 容量 1 且只投一次，default 防御性兜底
	case item.actionCh <- action:
	default:
	}
	return true
}

// releaseAll 放行全部挂起项（停止拦截/任务停止时调用），并可选择删除状态
func (st *mitmInterceptState) releaseAll(reason string, dropState bool) {
	st.mu.Lock()
	items := make([]*mitmInterceptItem, 0, len(st.pending))
	for k, item := range st.pending {
		items = append(items, item)
		delete(st.pending, k)
	}
	if dropState {
		st.cfg.Enable = false
	}
	st.mu.Unlock()

	for _, item := range items {
		select { // 原样放行（不带修改）
		case item.actionCh <- conf.MitmInterceptAction{Action: conf.MitmInterceptActForward}:
		default:
		}
	}
	if len(items) > 0 {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmIntercept-02"}, "", reason, len(items))
	}
}

// ── 对外：开关与清理 ─────────────────────────────────────────────────────

// SetMitmInterceptConfig GUI 开关指令落点：更新任务拦截状态；停止时放行所有挂起包
func SetMitmInterceptConfig(cfg conf.MitmInterceptConfig) {
	mitmInterceptMu.Lock()
	defer mitmInterceptMu.Unlock()

	if !cfg.Enable {
		// 停止拦截：放行全部挂起包并**删除状态**——状态必须彻底清掉，
		// 否则 cfg.Enable 残留 true，节点会继续拦截新包挂起（GUI 已清空队列无人处理，
		// 包只能等 5 分钟超时放行，浏览器表现为 502、过一会又正常）
		if st, ok := mitmInterceptStates[cfg.TaskIde]; ok {
			st.releaseAll("intercept-disabled", true)
			delete(mitmInterceptStates, cfg.TaskIde)
		}
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmIntercept-03"}, "", cfg.TaskIde)
		return
	}

	st := mitmInterceptStates[cfg.TaskIde]
	if st == nil {
		st = &mitmInterceptState{pending: make(map[string]*mitmInterceptItem)}
		mitmInterceptStates[cfg.TaskIde] = st
	}
	st.mu.Lock()
	st.cfg = cfg
	st.mu.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmIntercept-01"}, "", cfg.TaskIde, cfg.CaptureRequest, cfg.CaptureResponse)
}

// StopMitmInterceptByTaskIde 任务停止/删除时放行并清理拦截状态；taskIde="all" 清理全部
// 调用点：StopMITMByTaskIde（停止监听）、DeleteTaskClean（删除任务）
func StopMitmInterceptByTaskIde(taskIde string) {
	mitmInterceptMu.Lock()
	defer mitmInterceptMu.Unlock()

	if taskIde == "all" {
		for _, st := range mitmInterceptStates {
			st.releaseAll("mitm-stopped", true)
		}
		mitmInterceptStates = make(map[string]*mitmInterceptState)
		return
	}
	if st, ok := mitmInterceptStates[taskIde]; ok {
		st.releaseAll("mitm-stopped", true)
		delete(mitmInterceptStates, taskIde)
	}
}

// ── 对外：MitmAddon 挂起点 ───────────────────────────────────────────────

// interceptRequest 在 MitmAddon.Request 的预留挂起点调用（规则/插件修改完成后、发往远端之前）
//
// 返回 modified=true 表示用户在拦截面板改了报文（或切换了目标域名/协议）。
// 调用方据此把 CapturedFlow.IsRequestModified 置真，使「扫描URL」出现「修改后/原始」下拉框。
func (s *MitmAddon) interceptRequest(f *proxy.Flow, task conf.NewWebScanTaskConfig) (modified bool) {
	st := getMitmInterceptState(task.TaskIde)
	if st == nil || !st.interceptCaptureOn(conf.MitmInterceptDirRequest) {
		return false
	}

	raw := []byte(BuildRawRequest(f.Request))
	packet := conf.MitmInterceptPacket{
		TaskIde:    task.TaskIde,
		FlowId:     f.Id.String(),
		Direction:  conf.MitmInterceptDirRequest,
		Method:     f.Request.Method,
		URL:        f.Request.URL.String(),
		Host:       f.Request.URL.Host,
		TLS:        mitmInterceptTLS(f),
		RawRequest: raw,
		QueuedAt:   time.Now().UnixMilli(),
	}
	if f.Request.URL.Scheme == "https" {
		packet.TLS = "HTTPS"
	}

	act := s.interceptPause(st, packet, task)
	if act.Action == conf.MitmInterceptActDrop {
		// 赋值 f.Response 后 go-mitmproxy 直接回浏览器、不再连接远端（attacker.go Request 回调之后检查 f.Response != nil）
		f.Response = &proxy.Response{
			StatusCode: http.StatusBadGateway,
			Header:     mitmInterceptDropHeaders(),
			Body:       cloneBytes(mitmInterceptDropBody),
		}
		return false
	}
	if len(act.RawRequest) > 0 {
		// 只有"内容确实变了"才算修改：GUI 每次「发送」都会回传整包，原样再发不算改
		if !bytes.Equal(raw, act.RawRequest) {
			modified = true
		}
		if err := applyInterceptedRequest(f, act.RawRequest); err != nil {
			// 修改后的报文解析失败：原样放行并提示 GUI 侧日志（不能永久挂死浏览器）
			conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.MitmIntercept-05"}, "", f.Id.String(), err)
			modified = false
		}
	}
	// 挂起期间上游 keep-alive 连接很可能已被服务端空闲关闭；默认放行会复用这条绑定连接
	//（f.ConnContext.ServerConn.client），写入失败即 502。强制走独立连接池
	//（attacker.go: useSeparateClient=true 时用 a.client.Do，带 stale 连接检测与幂等重试）。
	f.UseSeparateClient = true
	// 工具栏「域名:端口(双击)」与「HTTP/HTTPS 切换」覆盖（2026-09-29）：在报文写回之后应用，
	// 改的是真实发往远端的目标——scheme/host 变化时 go-mitmproxy 也会自动走独立连接
	if act.NewHost != "" {
		if !strings.EqualFold(act.NewHost, f.Request.URL.Host) {
			modified = true
		}
		f.Request.URL.Host = act.NewHost
		f.Request.Header.Set("Host", act.NewHost)
	}
	if act.NewScheme != "" {
		if !strings.EqualFold(act.NewScheme, f.Request.URL.Scheme) {
			modified = true
		}
		f.Request.URL.Scheme = strings.ToLower(act.NewScheme)
	}
	return modified
}

// interceptResponse 在 MitmAddon.Response 的挂起点调用（规则/插件修改完成后、回给浏览器之前）
//
// 返回 modified=true 表示用户改了响应报文（口径同 interceptRequest）。
func (s *MitmAddon) interceptResponse(f *proxy.Flow, task conf.NewWebScanTaskConfig) (modified bool) {
	st := getMitmInterceptState(task.TaskIde)
	if st == nil || !st.interceptCaptureOn(conf.MitmInterceptDirResponse) {
		return false
	}

	rawResp := BuildRawResponse(f.Response, mitmInterceptProto(f))
	packet := conf.MitmInterceptPacket{
		TaskIde:     task.TaskIde,
		FlowId:      f.Id.String(),
		Direction:   conf.MitmInterceptDirResponse,
		Method:      f.Request.Method,
		URL:         f.Request.URL.String(),
		Host:        f.Request.URL.Host,
		StatusCode:  f.Response.StatusCode,
		TLS:         mitmInterceptTLS(f),
		RawRequest:  []byte(BuildRawRequest(f.Request)), // 带上请求上下文，GUI 端「请求内容」只读展示
		RawResponse: rawResp,
		QueuedAt:    time.Now().UnixMilli(),
	}

	act := s.interceptPause(st, packet, task)
	if act.Action == conf.MitmInterceptActDrop {
		f.Response.StatusCode = http.StatusBadGateway
		f.Response.Header = mitmInterceptDropHeaders()
		f.Response.Body = cloneBytes(mitmInterceptDropBody)
		return false
	}
	if len(act.RawResponse) > 0 {
		if !bytes.Equal(rawResp, act.RawResponse) {
			modified = true
		}
		if err := applyInterceptedResponse(f, act.RawResponse); err != nil {
			conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.MitmIntercept-06"}, "", f.Id.String(), err)
			modified = false
		}
	}
	return modified
}

// interceptPause 组包推送 GUI 并阻塞等待放行动作（Request/Response 共用）
// 推送失败（GUI 离线）或等待超时都原样放行，绝不挂死浏览器
func (s *MitmAddon) interceptPause(st *mitmInterceptState, packet conf.MitmInterceptPacket, task conf.NewWebScanTaskConfig) conf.MitmInterceptAction {
	item := &mitmInterceptItem{packet: packet, actionCh: make(chan conf.MitmInterceptAction, 1)}
	key := interceptPendingKey(packet.FlowId, packet.Direction)
	if !st.registerItem(item, key) {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmIntercept-08"}, "", packet.URL)
		return conf.MitmInterceptAction{Action: conf.MitmInterceptActForward}
	}

	if err := pushMitmInterceptPacket(task, &packet); err != nil {
		st.removeItem(key)
		conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.MitmIntercept-04"}, "", packet.URL, err)
		return conf.MitmInterceptAction{Action: conf.MitmInterceptActForward}
	}

	select {
	case act := <-item.actionCh:
		return act
	case <-time.After(mitmInterceptWaitTimeout):
		st.removeItem(key)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmIntercept-07"}, "", packet.URL)
		return conf.MitmInterceptAction{Action: conf.MitmInterceptActForward}
	}
}

// pushMitmInterceptPacket 把待拦截包推给发起 GUI（走 ProcessedTraffic 通道，控制器按 Command3 通用转发）
func pushMitmInterceptPacket(task conf.NewWebScanTaskConfig, packet *conf.MitmInterceptPacket) error {
	sendData, err := conf.ToJson("mitmInterceptData", task.TaskIde, packet)
	if err != nil {
		return err
	}
	return conf.Call.SendTcpData(nil, "ProcessedTraffic", "mitmInterceptData", task.SourceUUID, task.TargetUUID, sendData)
}

func mitmInterceptTLS(f *proxy.Flow) string {
	if f.Request != nil && f.Request.URL != nil && f.Request.URL.Scheme == "https" {
		return "HTTPS"
	}
	return "HTTP"
}

func mitmInterceptProto(f *proxy.Flow) string {
	if f.Request != nil && f.Request.Proto != "" {
		return f.Request.Proto
	}
	return "HTTP/1.1"
}

// ── 修改后的报文写回 ─────────────────────────────────────────────────────

// applyInterceptedRequest 把 GUI 修改后的完整请求报文写回 flow
func applyInterceptedRequest(f *proxy.Flow, raw []byte) error {
	req, err := http.ReadRequest(bufio.NewReader(bytes.NewReader(raw)))
	if err != nil {
		return err
	}
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return err
	}
	_ = req.Body.Close()

	// ReadRequest 的 URL 是相对形式（无 scheme/host），主机在 req.Host；
	// 用 ParseRequestURI 保留 path/query 的原始（未解码）形式
	u, uerr := url.ParseRequestURI(req.RequestURI)
	if uerr != nil || u == nil {
		return fmt.Errorf("invalid request uri: %q", req.RequestURI)
	}
	u.Scheme = f.Request.URL.Scheme
	if u.Host == "" {
		u.Host = req.Host
	}
	f.Request.URL = u
	f.Request.Method = req.Method
	f.Request.Proto = req.Proto
	f.Request.Header = req.Header
	f.Request.Body = body

	// 修改后长度可能变化，交由传输层按实际长度写（与规则替换后的清理逻辑一致）
	f.Request.Header.Del("Content-Length")
	f.Request.Header.Del("Content-Encoding")
	return nil
}

// applyInterceptedResponse 把 GUI 修改后的完整响应报文写回 flow
func applyInterceptedResponse(f *proxy.Flow, raw []byte) error {
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), nil)
	if err != nil {
		return err
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	f.Response.StatusCode = resp.StatusCode
	f.Response.Header = resp.Header
	f.Response.Body = body

	f.Response.Header.Del("Content-Length")
	f.Response.Header.Del("Content-Encoding")
	// 已解压明文回给浏览器；移除 Connection: close 防止浏览器连接被关（与现有 Response 回调口径一致）
	if strings.ToLower(f.Response.Header.Get("Connection")) == "close" {
		f.Response.Header.Del("Connection")
	}
	return nil
}

// ── 指令处理（TCPData.go handleCommand2 分发）───────────────────────────

// HandleMitmInterceptEnable GUI 开启/关闭拦截：relayData/mitmInterceptEnable
func HandleMitmInterceptEnable(conn net.Conn, tcpData conf.TcpDataType) {
	var cfg conf.MitmInterceptConfig
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &cfg); err != nil || cfg.TaskIde == "" {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmIntercept-09"}, "", string(tcpData.JsonCommandAndData.Data), err)
		replyMitmInterceptResult(tcpData, conf.MitmInterceptResult{OK: false, Message: "invalid mitmInterceptEnable payload"})
		return
	}
	SetMitmInterceptConfig(cfg)
	replyMitmInterceptResult(tcpData, conf.MitmInterceptResult{TaskIde: cfg.TaskIde, OK: true, Enable: cfg.Enable})
}

// HandleMitmInterceptAction GUI 放行/丢弃动作：relayData/mitmInterceptAction
// 动作不回执（高频）；找不到挂起包时回执失败，GUI 据此移除该行
func HandleMitmInterceptAction(conn net.Conn, tcpData conf.TcpDataType) {
	var act conf.MitmInterceptAction
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &act); err != nil || act.FlowId == "" {
		conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.MitmIntercept-10"}, "", string(tcpData.JsonCommandAndData.Data), err)
		return
	}
	st := getMitmInterceptState(act.TaskIde)
	if st == nil || !st.resolveItem(act) {
		replyMitmInterceptResult(tcpData, conf.MitmInterceptResult{TaskIde: act.TaskIde, OK: false, FlowId: act.FlowId, Direction: act.Direction, Message: "intercept item not found"})
	}
}

// replyMitmInterceptResult 回执发起 GUI（relayData 通道，控制器按 Command3 转发）
func replyMitmInterceptResult(tcpData conf.TcpDataType, result conf.MitmInterceptResult) {
	sendData, err := conf.ToJson("mitmInterceptResult", result.TaskIde, result)
	if err != nil {
		return
	}
	_ = conf.Call.SendTcpData(nil, "relayData", "mitmInterceptResult", tcpData.Command4Str, "", sendData)
}
