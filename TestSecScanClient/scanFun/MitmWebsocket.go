package scanFun

import (
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	"strings"
)

// WebSocketStart 建立 WebSocket 连接时触发（StatusType=0）。
// 此时握手请求/响应头完整，将其存入被动流量列表并推送给前端。
func (s *MitmAddon) WebSocketStart(f *proxy.Flow) {
	defer recoverPanic("mitm-WebSocketStart")
	// ---- 1. 初始化流量结构体 ----
	newWebScanTask := s.currentTaskConfig()
	traffic := conf.WebSocketTraffic{
		IdeTraffic: conf.UUID("capWs-"),
		MIME:       "websocket",
		TaskIde:    newWebScanTask.TaskIde,
		StatusType: 0, // 建立连接
	}

	// ---- 2. 提取请求信息 ----
	// 2026-12-27：握手请求/响应已先经 Request / Response 钩子进 HTTP 列表（101，与 Burp 一致）；
	// 这里补齐 WebSocket 页的建连记录：请求带请求行，响应取上游真实的握手响应头。
	if f.Request != nil {
		head := cloneHeader(f.Request.Header)
		host := head.Get("Host")

		//拼接原始请求协议头字符串（不含请求行）
		var sb strings.Builder
		for k, vs := range head {
			for _, v := range vs {
				if strings.ToLower(k) == "host" {
					host = v
				}
				sb.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
			}
		}

		if host == "" {
			host = f.Request.URL.Host
		}

		// 完整 URL（与消息帧记录同口径：ws:// / wss://）
		urlAdd := buildWSUrl(f, host)

		// 获取远端 IP
		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		traffic.Id = fmt.Sprintf("%s", f.Id)
		traffic.Domain = host
		traffic.URL = urlAdd
		traffic.Method = f.Request.Method
		traffic.Proto = f.Request.Proto
		traffic.RemoteIp = remoteIp
		traffic.StatusCode = 101 // WebSocket 握手成功状态码
		// 请求行 + 协议头 + 空行（getRawRequestHeader）
		traffic.RawRequestOriginal = getRawRequestHeader(f.Request)
		// 握手阶段通常没有请求 Body，但保留字段以防万一
		traffic.WebSocketSendMessage = cloneBytes(f.Request.Body)
		traffic.RequestLength = int64(len(traffic.RawRequestOriginal))
	}

	// ---- 3. 提取响应信息（握手响应头）----
	// 响应首行 HTTP/1.1 101 Switching Protocols 由前端拼接，此处只存 Header 部分。
	// fork 的握手透传/handleWSS 会把上游真实响应头放进 f.Response（2026-12-27）；拿不到时留空。
	if f.Response != nil {
		var respSb strings.Builder
		for key, values := range f.Response.Header {
			for _, val := range values {
				respSb.WriteString(fmt.Sprintf("%s: %s\r\n", key, val))
			}
		}
		traffic.RawResponseOriginal = respSb.String()
		if f.Response.StatusCode > 0 {
			traffic.StatusCode = f.Response.StatusCode
		}
		traffic.ResponseLength = int64(len(traffic.RawResponseOriginal))
	}

	fmt.Printf("[MITM-Websocket] WebSocketStart IdeTraffic=%s Domain=%s URL=%s\n",
		traffic.IdeTraffic, traffic.Domain, traffic.URL)

	// ---- 4. 获取任务配置并写入全局被动流量列表 ----

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	traffic.SendSuss = false
	passiveeTra.AllWebsocketCap = append(passiveeTra.AllWebsocketCap, &traffic)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmWebsocket-01"}, "", len(passiveeTra.AllWebsocketCap))
	conf.L.Unlock()
}

func buildWSUrl(f *proxy.Flow, host string) string {
	if f == nil || f.Request == nil || f.Request.URL == nil {
		return ""
	}

	// 2. 判断 ws / wss（关键）
	scheme := "ws"
	if f.ConnContext != nil &&
		f.ConnContext.ServerConn != nil &&
		f.ConnContext.ServerConn.TlsState() != nil {
		scheme = "wss"
	}

	// 3. path
	path := f.Request.URL.RequestURI()
	if path == "" {
		path = "/"
	}

	return fmt.Sprintf("%s://%s%s", scheme, host, path)
}

// WebSocketMessage WebSocket 消息帧触发（StatusType=1发送 / StatusType=2接收）。
// 每收到一帧消息就追加一条新记录，携带本帧的内容和方向标识。
// 注意：为了让前端表格能显示 Domain/URL 等基础信息，每条消息记录都需要携带这些字段。
func (s *MitmAddon) WebSocketMessage(f *proxy.Flow) {
	defer recoverPanic("mitm-WebSocketMessage")
	// 2026-09-05 修复：字段名拼写错误 WebScoket → WebSocket（go-mitmproxy v1.9.3 Flow.WebSocket）
	if f.WebSocket == nil || len(f.WebSocket.Messages) == 0 {
		return
	}

	// 取最后一条消息帧
	msg := f.WebSocket.Messages[len(f.WebSocket.Messages)-1]

	// ---- 1. 初始化消息记录，携带基础连接信息（表格需要显示） ----
	msgRecord := conf.WebSocketTraffic{
		IdeTraffic: conf.UUID("capWs-"),
		MIME:       "websocket",
	}

	// ---- 2. 从 f.Request 提取基础连接信息（Domain/URL/Method 等）----
	// 每条消息都要携带这些字段，否则前端表格对应列会显示为空
	if f.Request != nil {
		head := cloneHeader(f.Request.Header)
		host := head.Get("Host")

		var sb strings.Builder
		for k, vs := range head {
			for _, v := range vs {
				if strings.ToLower(k) == "host" {
					host = v
				}
				sb.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
			}
		}

		if host == "" {
			host = f.Request.URL.Host
		}

		urlAdd := buildWSUrl(f, host)

		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		msgRecord.Id = fmt.Sprintf("%s", f.Id)
		msgRecord.Domain = host
		msgRecord.URL = urlAdd
		msgRecord.Method = f.Request.Method
		msgRecord.Proto = f.Request.Proto
		msgRecord.RemoteIp = remoteIp
		// 握手请求头（前端在 StatusType=1/2 时不显示，但存储供参考）
		msgRecord.RawRequestOriginal = sb.String()
	}

	// ---- 3. 根据消息方向设置 StatusType 和消息内容 ----
	if msg.FromClient {
		// 客户端 → 服务器：发送数据
		msgRecord.StatusType = 1
		msgRecord.WebSocketSendMessage = msg.Content
		msgRecord.RequestLength = int64(len(msg.Content))
	} else {
		// 服务器 → 客户端：接收数据
		msgRecord.StatusType = 2
		msgRecord.WebSocketResponseMessage = msg.Content
		msgRecord.ResponseLength = int64(len(msg.Content))
	}

	// ---- 4. 补充响应状态码（如有）----
	if f.Response != nil {
		msgRecord.StatusCode = f.Response.StatusCode
	}

	// ── 应用插件 MITM 钩子：WebSocket 消息 ─────────────────────────────
	// 插件通过「应用_OnMitmWsMessage」接收/修改消息内容；只有实现了该钩子的插件才会被调用。
	wsApplyPluginHook(&msgRecord, msg.FromClient, msg.Content)

	fmt.Printf("[MITM-Websocket] WebSocketMessage IdeTraffic=%s StatusType=%d MsgLen=%d\n",
		msgRecord.IdeTraffic, msgRecord.StatusType, len(msg.Content))

	// ---- 5. 写入全局被动流量列表 ----
	newWebScanTask := s.currentTaskConfig()
	if msgRecord.TaskIde == "" {
		msgRecord.TaskIde = newWebScanTask.TaskIde
	}

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	msgRecord.SendSuss = false
	passiveeTra.AllWebsocketCap = append(passiveeTra.AllWebsocketCap, &msgRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmWebsocket-01"}, "", len(passiveeTra.AllWebsocketCap))
	conf.L.Unlock()
}

// wsApplyPluginHook 调用应用插件的 WebSocket 消息钩子，并把插件修改写回消息记录。
// 注意：go-mitmproxy 的消息帧在回调时可能已转发，插件修改优先作用于记录/后续帧，
// 如需对已转发帧生效需由代理库配合（当前版本以记录同步为准）。
func wsApplyPluginHook(record *conf.WebSocketTraffic, fromClient bool, content []byte) {
	if !wasmApp.Manager.HasAnyCapability(wasmApp.HookMitmWsMessage) {
		return
	}
	evt := &wasmApp.MitmWsMessage{
		TaskIde:    record.TaskIde,
		URL:        record.URL,
		Domain:     record.Domain,
		FromClient: fromClient,
		StatusType: record.StatusType,
		Content:    string(content),
	}
	modify := wasmApp.Manager.MitmWsMessageHook(evt)
	if modify.Content == "" || modify.Content == string(content) {
		return
	}
	// 同步更新消息记录中的内容字段与长度
	if record.StatusType == 1 {
		record.WebSocketSendMessage = []byte(modify.Content)
		record.RequestLength = int64(len(modify.Content))
	} else {
		record.WebSocketResponseMessage = []byte(modify.Content)
		record.ResponseLength = int64(len(modify.Content))
	}
}

// WebSocketEnd WebSocket 连接关闭时触发（StatusType=3）。
// 追加一条「关闭连接」记录，前端表格显示关闭状态并展示提示面板。
func (s *MitmAddon) WebSocketEnd(f *proxy.Flow) {
	defer recoverPanic("mitm-WebSocketEnd")
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmWebsocket-02"}, "", f.Request.URL.String())
	// ---- 1. 构建关闭连接记录 ----
	closeRecord := conf.WebSocketTraffic{
		IdeTraffic: conf.UUID("capWs-"),
		MIME:       "websocket",
		StatusType: 3, // 关闭连接
	}

	// ---- 2. 提取基础连接信息（Domain/URL 等，前端表格显示需要）----
	if f.Request != nil {
		head := cloneHeader(f.Request.Header)
		host := head.Get("Host")

		for k, vs := range head {
			for _, v := range vs {
				if strings.ToLower(k) == "host" {
					host = v
				}
			}
		}

		if host == "" {
			host = f.Request.URL.Host
		}

		urlAdd := f.Request.URL.String()
		/*	if f.Request.URL.Path != "" && f.Request.URL.Path != "/" {
			urlAdd = urlAdd + f.Request.URL.Path
		}*/

		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		closeRecord.Id = fmt.Sprintf("%s", f.Id)
		closeRecord.Domain = host
		closeRecord.URL = urlAdd
		closeRecord.Method = f.Request.Method
		closeRecord.Proto = f.Request.Proto
		closeRecord.RemoteIp = remoteIp
	}

	// ---- 3. 写入全局被动流量列表 ----
	newWebScanTask := s.currentTaskConfig()
	if closeRecord.TaskIde == "" {
		closeRecord.TaskIde = newWebScanTask.TaskIde
	}

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	closeRecord.SendSuss = false
	passiveeTra.AllWebsocketCap = append(passiveeTra.AllWebsocketCap, &closeRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmWebsocket-03"}, "", len(passiveeTra.AllWebsocketCap))
	conf.L.Unlock()
}

// getRawRequestHeader 将 Request 对象拼接为原始请求行 + 协议头字符串。
func getRawRequestHeader(req *proxy.Request) string {
	if req == nil {
		return ""
	}
	// 拼接首行: GET /path?query HTTP/1.1
	raw := fmt.Sprintf("%s %s %s\r\n", req.Method, req.URL.RequestURI(), req.Proto)
	// 遍历拼接 Header
	for key, values := range req.Header {
		for _, val := range values {
			raw += fmt.Sprintf("%s: %s\r\n", key, val)
		}
	}
	raw += "\r\n"
	return raw
}
