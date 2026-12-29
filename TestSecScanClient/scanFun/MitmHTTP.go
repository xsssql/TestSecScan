package scanFun

import (
	"fmt"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	T "github.com/xsssql/tools/tools"
	"net/url"
	"strings"
	"time"
)

// Request 拦截请求（go-mitmproxy回调）
func (s *MitmAddon) Request(f *proxy.Flow) {
	defer recoverPanic("mitm-Request")
	// 诊断（2026-11-02）：能走到这里说明内层 go-mitmproxy 已成功解析请求头；
	// 若网关日志有"转发"而这里没有对应 flow，400 就发生在内层解析阶段。
	if f != nil && f.Request != nil && f.Request.URL != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-10"}, "", f.Id.String(), f.Request.Method, f.Request.URL.String())
	} else {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-10"}, "", "nil", "nil", "nil")
	}
	//遇到SSE请求服务端不要返回gzip压缩后的数据
	if strings.Contains(f.Request.URL.String(), "sse") ||
		strings.Contains(f.Request.Header.Get("Accept"), "event-stream") {

		f.Request.Header.Set("Accept-Encoding", "identity")
	}
	//  关键：在任何修改操作之前，先保存原始数据快照
	originalMethod := f.Request.Method
	originalURL := f.Request.URL.String()
	originalProto := f.Request.Proto
	originalHeader := cloneHeader(f.Request.Header)

	//解压gzip数据包
	originalBody, err := common.DecompressPayload(f.Request.Header, cloneBytes(f.Request.Body))
	if err == nil {
		f.Request.Body = originalBody
	} else {
		fmt.Printf("Error decompressing payload:%v\n", err)
	}

	// 先做规则匹配和替换
	//获取被动流量新建web任务配置
	//	newWebScanTask := s.engine.GetNewWebScanTaskConfig()
	newWebScanTask := s.currentTaskConfig()

	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-01"}, "", newWebScanTask.DefMatchReplacementRules)
	}
	edit := ApplyRequestRules(f, newWebScanTask.DefMatchReplacementRules) //匹配和替换规则

	// 2. 合并自定义 Cookie 和请求头（在替换规则之后执行，优先级最高）
	editTemp := ApplyCustomHeaders(f, newWebScanTask)
	if editTemp == true { //匹配和规则里面虽然没有替换,但是附加协议头里面进行了替换了
		edit = editTemp
	}

	// ── 应用插件 MITM 钩子：HTTP 请求（可修改/替换）────────────────────
	// 插件通过「应用_OnMitmHttpRequest」接收/修改请求；只有实现了该钩子的插件才会被调用。
	if wasmApp.Manager.HasAnyCapability(wasmApp.HookMitmHttpRequest) {
		remoteIp := ""
		if f.ConnContext != nil && f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}
		tls := "HTTP"
		if f.Request.URL.Scheme == "https" {
			tls = "HTTPS"
		}
		reqSnapshot := &wasmApp.MitmHttpRequest{
			TaskIde:  newWebScanTask.TaskIde,
			Method:   f.Request.Method,
			URL:      f.Request.URL.String(),
			Proto:    f.Request.Proto,
			Host:     f.Request.URL.Host,
			Headers:  f.Request.Header,
			Body:     string(f.Request.Body),
			RemoteIP: remoteIp,
			TLS:      tls,
		}
		modify := wasmApp.Manager.MitmHttpRequestHook(reqSnapshot)
		// 把插件修改写回 go-mitmproxy 的请求对象
		if modify.Method != "" && modify.Method != f.Request.Method {
			f.Request.Method = modify.Method
			edit = true
		}
		if modify.URL != "" && modify.URL != f.Request.URL.String() {
			if u, uerr := url.Parse(modify.URL); uerr == nil {
				f.Request.URL = u
				// go-mitmproxy 的 Request 没有独立 Host 字段，Host 在 Header 里
				f.Request.Header.Set("Host", u.Host)
				edit = true
			}
		}
		if len(modify.Headers) > 0 {
			f.Request.Header = modify.Headers
			edit = true
		}
		if modify.Body != "" && modify.Body != string(f.Request.Body) {
			f.Request.Body = []byte(modify.Body)
			edit = true
		}
	}

	if err == nil { //防止用户直接在请求协议头里面添加压缩字段，导致服务器解码失败
		if edit == true {
			// 解压成功后，必须清理 Header
			// 1. 移除 Content-Encoding，防止客户端二次解压报错
			f.Request.Header.Del("Content-Encoding")
			// 2. 移除 Content-Length，因为解压后体积变化，如果不删会导致长链接阻塞或截断
			f.Request.Header.Del("Content-Length")
		}
	}

	// 3. 暂停拦截（2026-09-29 MITM 拦截功能）：GUI 开启拦截且勾选"捕获请求"时，
	// 在这里组包推给 GUI 并阻塞等待「发送/丢弃/下一个」动作——回调同步阻塞即挂起该 flow，
	// 放行后用户修改过的请求才会发往远端服务器
	// 2026-12-14：拦截面板的编辑也要计入 edit，否则改过的包 IsRequestModified=false，
	// 「扫描URL」不会出现「修改后/原始」下拉框。
	if s.interceptRequest(f, newWebScanTask) {
		edit = true
	}

	// 构建 CapturedFlow（修改前快照 vs 修改后的 f.Request）
	// 构建 CapturedFlow 请求部分
	cf := NewCapturedFlowFromRequest(
		f,
		newWebScanTask.TaskIde,
		originalMethod,
		originalURL,
		originalProto,
		originalHeader,
		originalBody,
	)

	cf.ReqMIME = common.ExtractMIME(f.Request.Header)

	cf.IsRequestModified = edit
	if f.ConnContext.ServerConn != nil {
		cf.RemoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
	}

	//fmt.Printf("请求包:%+v:", cf)
	// 用 flow 的 uuid 作为 key 存起来，Response 回调来取
	storeCapturedFlow(f.Id.String(), cf)
	// 把 cf 挂到 flow 的上下文里，方便 Response 回调取用
	// go-mitmproxy 的 Flow 支持自定义上下文存储

	//fmt.Printf("\n[MITM-Request] ========================================\n")
	/*	fmt.Printf("[MITM-Request] 🔍 拦截到请求\n")
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-02"}, "", f.Request.Method)*/

	fmt.Printf("[MITM-Request] URL: %s\n", f.Request.URL.String())
	//fmt.Printf("[MITM-Request] 协议: %s\n", f.Request.Proto)

	// 打印请求头
	//fmt.Printf("[MITM-Request] 📋 请求头:\n")
	for key, values := range f.Request.Header {
		for _, value := range values {
			fmt.Printf("  %s: %s\n", key, value)
		}
	}

	// 打印请求体（前30字节）
	if len(f.Request.Body) > 0 {
		//fmt.Printf("[MITM-Request] 📦 请求体大小: %d 字节\n", len(f.Request.Body))

		// 打印前30字节
		bodyPreview := f.Request.Body
		if len(bodyPreview) > 30 {
			bodyPreview = bodyPreview[:30]
		}

		// 尝试打印为字符串（如果是可打印字符）
		isPrintable := true
		for _, b := range bodyPreview {
			if b < 32 && b != 9 && b != 10 && b != 13 { // 排除制表符、换行符、回车符
				isPrintable = false
				break
			}
		}

		if isPrintable {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-03"}, "", string(bodyPreview))
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-04"}, "", bodyPreview)
		}
	}
	//fmt.Printf("[MITM-Request] ========================================\n")

	// TODO: 在这里添加被动扫描逻辑
	// 例如：检测SQL注入、XSS等
}

// Response 响应内容
func (s *MitmAddon) Response(f *proxy.Flow) {
	defer recoverPanic("mitm-Response")
	// 诊断（2026-11-02）：记录内层响应；若只有 Request 没有 Response，说明上游没返回/回调中途失败。
	if f != nil && f.Response != nil && f.Request != nil && f.Request.URL != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-11"}, "", f.Id.String(), f.Response.StatusCode, f.Request.URL.String())
	}
	//获取被动流量新建web任务配置
	newWebScanTask := s.currentTaskConfig()
	/*	if strings.Contains(f.Response.Header.Get("Content-Type"), "text/event-stream") {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-05"}, "")

		go s.HandleSSEStream(f)
		return // ❗ 直接退出，不要再往下走
	}*/

	// ⭐ 关键：在修改前先保存响应快照
	originalStatusCode := f.Response.StatusCode
	originalRespHeader := cloneHeader(f.Response.Header)

	//解压gzip数据包
	originalRespBody, err := common.DecompressPayload(f.Response.Header, cloneBytes(f.Response.Body))
	// 第二个参数原先传的是 []byte，与文案里的"长度: %d"对不上（%d 会渲染成 %!d([]uint8=...)），改为传长度
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-06"}, "", f.Request.URL, len(originalRespBody))
	}

	if err == nil {
		f.Response.Body = originalRespBody
	} else {
		fmt.Printf("Error decompressing payload:%v\n", err)
	}

	edit := ApplyResponseRules(f, newWebScanTask.DefMatchReplacementRules)

	// ── 应用插件 MITM 钩子：HTTP 响应（可修改/替换）────────────────────
	// 插件通过「应用_OnMitmHttpResponse」接收/修改响应；只有实现了该钩子的插件才会被调用。
	if wasmApp.Manager.HasAnyCapability(wasmApp.HookMitmHttpResponse) {
		remoteIp := ""
		if f.ConnContext != nil && f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}
		tls := "HTTP"
		if f.Request != nil && f.Request.URL != nil && f.Request.URL.Scheme == "https" {
			tls = "HTTPS"
		}
		respSnapshot := &wasmApp.MitmHttpResponse{
			TaskIde:    newWebScanTask.TaskIde,
			URL:        "",
			Method:     "",
			StatusCode: f.Response.StatusCode,
			Headers:    f.Response.Header,
			Body:       string(f.Response.Body),
			RemoteIP:   remoteIp,
			TLS:        tls,
		}
		if f.Request != nil {
			respSnapshot.URL = f.Request.URL.String()
			respSnapshot.Method = f.Request.Method
		}
		modify := wasmApp.Manager.MitmHttpResponseHook(respSnapshot)
		// 把插件修改写回 go-mitmproxy 的响应对象
		if modify.StatusCode > 0 && modify.StatusCode != f.Response.StatusCode {
			f.Response.StatusCode = modify.StatusCode
			edit = true
		}
		if len(modify.Headers) > 0 {
			f.Response.Header = modify.Headers
			edit = true
		}
		if modify.Body != "" && modify.Body != string(f.Response.Body) {
			f.Response.Body = []byte(modify.Body)
			edit = true
		}
	}

	if err == nil { //防止用户直接在返回协议头里面添加压缩字段，导致服务器解码失败
		if edit == true {
			// 解压成功后，必须清理 Header
			// 1. 移除 Content-Encoding，防止客户端二次解压报错
			f.Response.Header.Del("Content-Encoding")
			// 2. 移除 Content-Length，因为解压后体积变化，如果不删会导致长链接阻塞或截断
			f.Response.Header.Del("Content-Length")
		}
	}

	// 响应明细（规则、拦截提示、URL、状态码）每个响应一条，默认关闭：会刷屏并和控制面抢带宽
	if trafficLogVerbose() {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-07"}, "", newWebScanTask.DefMatchReplacementRules)
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-08"}, "")
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-09"}, "", f.Response.StatusCode)
		fmt.Printf("\n[MITM-Response] ========================================\n")
		fmt.Printf("[MITM-Response] URL: %s\n", f.Request.URL.String())
	}

	// 暂停拦截（2026-09-29 MITM 拦截功能）：GUI 开启拦截且勾选"捕获响应"时，
	// 在这里组包推给 GUI 并阻塞等待动作；放行后用户修改过的响应才回给浏览器
	if s.interceptResponse(f, newWebScanTask) {
		edit = true
	}

	// 从上下文取出 Request 阶段创建的 CapturedFlow

	// 取出 Request 阶段存的 CapturedFlow
	cf, ok := loadAndDeleteCapturedFlow(f.Id.String())
	if !ok {
		// 极少数情况：Request 回调没有执行（直接被拦截的 CONNECT 等）
		cf = &conf.HttpCapturedFlow{
			FlowID:    f.Id.String(),
			TaskIde:   newWebScanTask.TaskIde,
			RequestAt: f.StartTime.UnixMilli(),
		}

		if f.Request != nil {
			cf = &conf.HttpCapturedFlow{
				Method:            f.Request.Method,
				URL:               f.Request.URL.String(),
				Proto:             f.Request.Proto,
				RequestHeadersRaw: cloneHeaderToString(f.Request.Header),
			}
		}

	}

	cf.ResMIME = common.ExtractMIME(f.Response.Header)

	if f.Request != nil {
		if f.Request.URL.Scheme == "https" {
			cf.TLS = "HTTPS"
		} else {
			cf.TLS = "HTTP"
		}
	}

	cf.IsRequestSuccess = f.Response.StatusCode > 0
	// 填充响应数据
	FillResponseIntoCapturedFlow(cf, f, originalStatusCode, originalRespHeader, originalRespBody)
	cf.IdeTraffic = conf.UUID("capHttp-")
	cf.IsResponseModified = edit
	//放入全局数组，等待投递数据到控制器

	if f.ConnContext.ServerConn != nil {
		cf.RemoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
	}

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	cf.SendSuss = false
	passiveeTra.AllHttpCap = append(passiveeTra.AllHttpCap, cf)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	totalCaptured := len(passiveeTra.AllHttpCap)
	conf.L.Unlock()
	// info 级（2026-12-14）：这是判定"502 是否经过 MITM"的关键证据——
	// 浏览器报 502 但这里**有**记录 ⇒ 502 来自上游/目标；**没有**记录 ⇒ 请求根本没进来
	// （证书未被信任 / CONNECT 失败，见 MitmDiag-22）。
	conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-23"}, "", cf.Method, cf.URL)
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-13"}, "", newWebScanTask.TaskIde, f.Id.String(), totalCaptured)

	// cf 已完整，可以入库或推送
	// 此时 cf 已经是完整的请求+响应数据，可以入库、推送给前端等
	/*	fmt.Printf("[CapturedFlow] 完整流量: %s %s → %d 耗时=%dms 请求修改=%v 响应修改=%v\n",
		cf.Method, cf.URL, cf.StatusCode, cf.ElapsedMs,
		cf.IsRequestModified, cf.IsResponseModified)*/

	for key, values := range f.Response.Header {
		for _, value := range values {
			fmt.Printf("  %s: %s\n", key, value)
		}
	}

	if len(f.Response.Body) > 0 {
		if trafficLogVerbose() {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-10"}, "", len(f.Response.Body))
		}
		bodyPreview := f.Response.Body
		if len(bodyPreview) > 30 {
			bodyPreview = bodyPreview[:30]
		}
		if isPrintableBytes(bodyPreview) {
			//fmt.Printf("[MITM-Response] 📄 响应体预览(文本): %s\n", string(bodyPreview))
		} else {
			//fmt.Printf("[MITM-Response] 📄 响应体预览(十六进制): %x\n", bodyPreview)
		}
	}
	//fmt.Printf("[MITM-Response] ========================================\n")

	// 移除Connection: close防止连接被关闭
	if strings.ToLower(f.Response.Header.Get("Connection")) == "close" {
		f.Response.Header.Del("Connection")
		//fmt.Printf("[MITM-Response] ⚠️  移除了Connection: close头\n")
	}

	// TODO: 响应分析逻辑
}

// onResponseStreamed 响应超过捕获上限、转流式转发时的「截断捕获」（2026-11-12，见 CLAUDE.md 3.1080）。
// 由 go-mitmproxy OnResponseStreamed 回调（fork PATCH.md #9）：响应体超过 ResponseCaptureLimit
// （1MB）时真实字节立即流式回给浏览器（下载进度条马上出现），这里只把已读前缀建成被动流量
// 记录（标记 RespTruncated），保证大文件下载在「扫描URL」列表仍可见。
// 与 Response 钩子的差异：不跑规则/插件/拦截（流式 body 无法整体修改），Body 为截断前缀。
func (s *MitmAddon) onResponseStreamed(f *proxy.Flow, prefix []byte) {
	defer recoverPanic("mitm-ResponseStreamed")
	if f == nil || f.Response == nil || f.Request == nil || f.Request.URL == nil {
		return
	}
	newWebScanTask := s.currentTaskConfig()

	// 取出 Request 钩子存的 CapturedFlow（请求体小、必然全量缓冲，钩子已正常执行）
	cf, ok := loadAndDeleteCapturedFlow(f.Id.String())
	if !ok {
		// 兜底：Request 回调没执行（异常路径）——按当前请求重建请求侧
		cf = NewCapturedFlowFromRequest(
			f,
			newWebScanTask.TaskIde,
			f.Request.Method,
			f.Request.URL.String(),
			f.Request.Proto,
			cloneHeader(f.Request.Header),
			cloneBytes(f.Request.Body),
		)
	}

	// 响应侧（截断口径）：Body=已读前缀，头为流式响应的真实头（未修改）
	FillResponseIntoCapturedFlow(cf, f, f.Response.StatusCode, cloneHeader(f.Response.Header), prefix)
	cf.RespTruncated = true
	cf.ResMIME = common.ExtractMIME(f.Response.Header)
	if f.Request.URL.Scheme == "https" {
		cf.TLS = "HTTPS"
	} else {
		cf.TLS = "HTTP"
	}
	cf.IsRequestSuccess = f.Response.StatusCode > 0
	cf.IdeTraffic = conf.UUID("capHttp-")
	if f.ConnContext.ServerConn != nil {
		cf.RemoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
	}

	// 放入全局数组，等待投递数据到控制器（与 Response 钩子同口径）
	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	cf.SendSuss = false
	passiveeTra.AllHttpCap = append(passiveeTra.AllHttpCap, cf)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.L.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmDiag-13"}, "", newWebScanTask.TaskIde, f.Id.String(), "streamed")
}

// RequestError 请求失败时的处理
func (s *MitmAddon) RequestError(f *proxy.Flow, err error) {
	defer recoverPanic("mitm-RequestError")
	if f != nil && f.Request != nil && f.Request.URL != nil {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-12"}, "", f.Id.String(), f.Request.URL.String(), err)
	} else {
		conf.LogInfo(conf.LogOption{LangKey: "scan.MitmDiag-12"}, "", "nil", "nil", err)
	}

	// 上游 TLS 在握手**之后**才失败（典型：TLS1.3 下目标拒绝客户端证书、目标握手完成后
	// 立刻发 alert）不会走 OnTLSHandshakeError；这里把真实原因升到 warn，
	// 否则浏览器侧只剩一句 SSL_ERROR_INTERNAL_ERROR_ALERT，无法排查（2026-10-22）。
	if err != nil {
		host := ""
		if f != nil && f.Request != nil && f.Request.URL != nil {
			host = f.Request.URL.Host
		}
		msg := err.Error()
		if strings.Contains(msg, "tls:") || strings.Contains(msg, "x509:") {
			conf.LogWarn(conf.LogOption{LangKey: "scan.MitmTls-03"}, "", host, msg)
		} else if trafficLogVerbose() {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmTls-04"}, "", host, msg)
		}
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-11"}, "")
	if f != nil && f.Request != nil && f.Request.URL != nil {
		fmt.Printf("[Scan] URL: %s\n", f.Request.URL.String())
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-12"}, "", err)

	// ⭐ 新增：从存储中取出 CapturedFlow 并标记请求失败
	cf, ok := loadAndDeleteCapturedFlow(f.Id.String())
	if ok {
		cf.IsRequestSuccess = false

		newWebScanTask := s.currentTaskConfig()
		cf.IdeTraffic = conf.UUID("capHttp-")

		conf.L.Lock()
		passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
		cf.SendSuss = false
		passiveeTra.AllHttpCap = append(passiveeTra.AllHttpCap, cf)
		conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
		conf.L.Unlock()
	}
}

// HTTPConnectError CONNECT隧道失败时的处理
//
// 2026-12-14：原来整条链路用 **debug 级** 输出，默认日志级别下用户只看得到浏览器里的
// 「502 Bad Gateway」，节点日志一条线索都没有。改为 warn 级并带上目标主机——
// 这是"首开 502、刷新就好"这类问题唯一的现场证据。
func (s *MitmAddon) HTTPConnectError(f *proxy.Flow, err error) {
	defer recoverPanic("mitm-HTTPConnectError")
	host := ""
	if f != nil && f.Request != nil && f.Request.URL != nil {
		host = f.Request.URL.Host
	}
	conf.LogWarn(conf.LogOption{LangKey: "scan.MitmDiag-22"}, "", host, err)
	if f != nil && f.Request != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-14"}, "", f.Request.URL.String())
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-12"}, "", err)

	// ⭐ 新增：从存储中取出 CapturedFlow 并标记请求失败
	if f != nil {
		cf, ok := loadAndDeleteCapturedFlow(f.Id.String())
		if ok {
			cf.IsRequestSuccess = false

			newWebScanTask := s.currentTaskConfig()
			cf.IdeTraffic = conf.UUID("capHttp-")

			conf.L.Lock()
			passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
			cf.SendSuss = false
			passiveeTra.AllHttpCap = append(passiveeTra.AllHttpCap, cf)
			conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
			conf.L.Unlock()
		}
	}
}

// StartForwardTraffic 流量转发到扫描节点函数，只需要启动一次。
func StartForwardTraffic(newTask conf.NewWebScanTaskConfig) {
	conf.L.Lock()
	// 只做状态判断 + 赋值
	if conf.GConf.ChanStop.CapMapStopChan != nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-15"}, "")
		conf.L.Unlock()
		return
	}

	stopChan := make(chan struct{})
	conf.GConf.ChanStop.CapMapStopChan = stopChan
	conf.L.Unlock() // 提前释放锁（关键）

	safeGo("traffic-forward-watch", func() {
		stop := stopChan
		for {
			select {
			case <-stop:
				conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-16"}, "")
				return
			default:
				ForTraffic()
				time.Sleep(time.Millisecond * 500)
			}
		}
	})

	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-17"}, "")
}

// ForTraffic 循环发送被动流量（HTTP + WebSocket + SSE）到扫描节点。
//
// 2026-09-21：加了"无待发包就直接返回"的短路——此前这个循环每 500ms 无条件打印一行
// （浏览器全关了也照样刷屏），且每次都遍历全量 map。同时给单次 flush 加了字节预算，
// 避免一批大响应体把与控制面共用的这条 TLS 连接（以及编码 CPU）全占满、拖慢被动代理本身。
func ForTraffic() {
	pending := countPendingTraffic()
	if pending == 0 {
		return // 没有待发流量：不打印、不遍历（关闭浏览器后日志不再刷屏）
	}
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-18"}, "", pending)

	budget := mirrorBytesPerTick()
	sent := 0
	// 预算用完后，本轮不再发后面的包（留到下一次 flush）；但**本轮已发过至少一个包**才允许置位，
	// 否则头部那个超预算的包会把整个镜像永久卡死（2026-10-16，见下方三处循环里的"进度保证"）。
	budgetExhausted := false

	for index, v := range conf.GConf.PassiveTraffic {

		// 被动流量超期清理的"活跃"信号（2026-10-09，见 scanFun/passiveCleaner.go）：
		// 单点挂钩 —— 本函数是本端被动流量唯一的消费/推送点，比在 MitmHTTP/MitmSSE 的
		// 若干处 append 点各加一行可靠（漏一处就是"某类流量永远不算活跃、到点被误清"）。
		conf.TouchPassiveTraffic(v.TaskConfig.TaskIde)

		// ---- 循环发送 HTTP 流量包 ----
		for index2, capData := range v.AllHttpCap {
			if capData.SendSuss == false {
				flowBytes := estimateHttpFlowBytes(capData)
				// 进度保证（2026-10-16 修复）：本轮**一个包都还没发**时必须照发，哪怕它超预算。
				// 否则首个超预算的包会把镜像永久卡死 —— 它每轮都在切片头部被判超预算而 continue，
				// 既不发送也不置 SendSuss ⇒ pending 永不为 0、控制器一条数据包都收不到
				// （真机事故：GUI「新建Web任务 > 扫描URL」表格恒空；回归测试
				// TestForTrafficAlwaysMakesProgressOnOversizedFlow）。大包由 v2 的大负载流承载，不占控制流。
				if budget > 0 && sent > 0 && sent+flowBytes > budget {
					budgetExhausted = true // 本次预算用完：这个包留到下一次 flush，且不做后面的解析/编码开销
				}
				if budgetExhausted {
					continue
				}
				if budget > 0 && sent == 0 && flowBytes > budget {
					conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-19"}, "", flowBytes, budget, capData.IdeTraffic)
				}
				sent += flowBytes
				if capData.RemoteIp == "" {
					capData.RemoteIp = common.GetOneIP(capData.Domain)
				}
				// 长度/标题口径（2026-12-14 纠正）：请求长度恒为实际发出的请求体；
				// 响应长度/标题取"实际回给浏览器"的报文（修改过就是 RawResponseModified）。
				capData.RequestLength = len(capData.RequestBody)
				if capData.IsResponseModified && len(capData.RawResponseModified) > 0 {
					capData.ResponseLength = len(capData.RawResponseModified)
					capData.Title = common.GetTitleFromRawPacket(capData.RawResponseModified, capData.ResponseHeadersRaw)
				} else {
					capData.ResponseLength = len(capData.ResponseBody)
					capData.Title = common.GetTitleFromRawPacket(capData.ResponseBody, capData.ResponseHeadersRaw)
				}

				if capData.Hash == "" {
					capData.Hash = T.CalcRequestPackHash(capData.Method, capData.URL, common.ParseHeaders(T.ToStr(capData.RequestHeadersRaw)), capData.RequestBody)
				}

				sendData, _ := conf.ToJson("proxyHttpData", v.TaskConfig.TaskIde, capData)
				// 实时敏感信息匹配（2026-10-09）：任务开关打开时，按 vuln-000007 规则匹配响应体。
				// 放在这里（而非 MitmAddon.Response）的原因见 scanFun/passiveSensitiveHook.go 文件头。
				checkPassiveSensitiveHTTP(v.TaskConfig, capData)
				err := conf.Call.SendTcpData(nil, "ProcessedTraffic", "proxyHttpData", v.TaskConfig.SourceUUID, v.TaskConfig.TargetUUID, sendData)

				if err == nil {
					capData.SendSuss = true
					v.AllHttpCap[index2] = capData
				} else {
					_ = conf.TaskError(v.TaskConfig.TaskIde, conf.LogOption{TargetUUID: v.TaskConfig.SourceUUID, LangKey: "scan.ForTraffic-01"}, "", capData.IdeTraffic, err)
					time.Sleep(time.Millisecond * 500)
				}
			}
		}

		// ---- 循环发送 WebSocket 流量包 ----
		for index2, wsData := range v.AllWebsocketCap {
			if wsData.SendSuss == false {
				flowBytes := estimateWsFlowBytes(wsData)
				// 进度保证同 HTTP 循环（见上方注释）：
				if budget > 0 && sent > 0 && sent+flowBytes > budget {
					budgetExhausted = true
				}
				if budgetExhausted {
					continue
				}
				if budget > 0 && sent == 0 && flowBytes > budget {
					conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-19"}, "", flowBytes, budget, wsData.IdeTraffic)
				}
				sent += flowBytes
				if wsData.RemoteIp == "" {
					wsData.RemoteIp = common.GetOneIP(wsData.Domain)
				}

				if wsData.Hash == "" {
					wsData.Hash = T.CalcRequestPackHash(wsData.Method, wsData.URL, common.ParseHeaders(T.ToStr(wsData.RawRequestOriginal)), wsData.WebSocketSendMessage)
				}

				sendData, _ := conf.ToJson("proxyWebsocketData", wsData.TaskIde, wsData)
				// 实时敏感信息匹配（2026-10-09）：任务开关打开时，按 vuln-000007 规则匹配 WS 接收帧
				// （放在发送前：即使这轮推送失败，命中结果也已经上报，不会丢）
				checkPassiveSensitiveWS(v.TaskConfig, wsData)
				err := conf.Call.SendTcpData(nil, "ProcessedTraffic", "proxyWebsocketData", v.TaskConfig.SourceUUID, v.TaskConfig.TargetUUID, sendData)
				if err == nil {
					wsData.SendSuss = true
					v.AllWebsocketCap[index2] = wsData
				} else {
					conf.TaskError(v.TaskConfig.TaskIde, conf.LogOption{TargetUUID: v.TaskConfig.SourceUUID, LangKey: "scan.ForTraffic-02"}, "", wsData.IdeTraffic, err)
					time.Sleep(time.Millisecond * 500)
				}
			}
		}

		// ---- 循环发送 SSE 流量包 ----
		for index2, sseData := range v.AllSSECap {
			if sseData.SendSuss == false {
				flowBytes := estimateSseFlowBytes(sseData)
				// 进度保证同 HTTP 循环（见上方注释）：
				if budget > 0 && sent > 0 && sent+flowBytes > budget {
					budgetExhausted = true
				}
				if budgetExhausted {
					continue
				}
				if budget > 0 && sent == 0 && flowBytes > budget {
					conf.LogDebug(conf.LogOption{LangKey: "scan.MitmHTTP-19"}, "", flowBytes, budget, sseData.IdeTraffic)
				}
				sent += flowBytes
				if sseData.RemoteIp == "" {
					sseData.RemoteIp = common.GetOneIP(sseData.Domain)
				}

				if sseData.Hash == "" {
					sseData.Hash = T.CalcRequestPackHash(sseData.Method, sseData.URL, common.ParseHeaders(T.ToStr(sseData.RawRequestOriginal)), []byte(sseData.SSEEventData))
				}

				// CommandA 固定为 "proxySSEData"，前端 switch-case 需对应处理
				sendData, _ := conf.ToJson("proxySSEData", sseData.TaskIde, sseData)
				// 实时敏感信息匹配（2026-10-09）：任务开关打开时，按 vuln-000007 规则匹配 SSE 事件 data
				checkPassiveSensitiveSSE(v.TaskConfig, sseData)
				err := conf.Call.SendTcpData(nil, "ProcessedTraffic", "proxySSEData", v.TaskConfig.SourceUUID, v.TaskConfig.TargetUUID, sendData)
				if err == nil {
					sseData.SendSuss = true
					v.AllSSECap[index2] = sseData
				} else {
					_ = conf.TaskError(v.TaskConfig.TaskIde, conf.LogOption{TargetUUID: v.TaskConfig.SourceUUID, LangKey: "scan.ForTraffic-03"}, "", sseData.IdeTraffic, err)
					time.Sleep(time.Millisecond * 500)
				}
			}
		}

		conf.GConf.PassiveTraffic[index] = v
	}
}
