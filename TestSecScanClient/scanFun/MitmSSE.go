package scanFun

import (
	"fmt"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	"github.com/lqqyt2423/go-mitmproxy/proxy"
	"strconv"
	"strings"
)

type SSEEvent struct {
	Event string
	ID    string
	Data  string
	Retry int
}

type SSEParser struct {
	buffer string
}

func (p *SSEParser) Feed(chunk string) []SSEEvent {
	p.buffer += chunk
	var events []SSEEvent

	for {
		// SSE 事件以 \n\n 结尾
		idx := strings.Index(p.buffer, "\n\n")
		if idx == -1 {
			break
		}

		raw := p.buffer[:idx]
		p.buffer = p.buffer[idx+2:]

		event := parseOneEvent(raw)
		if event.Data != "" {
			events = append(events, event)
		}
	}

	return events
}

func parseOneEvent(raw string) SSEEvent {
	lines := strings.Split(raw, "\n")
	var evt SSEEvent

	var dataLines []string

	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "event:") {
			evt.Event = strings.TrimSpace(line[6:])
		} else if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(line[5:]))
		} else if strings.HasPrefix(line, "id:") {
			evt.ID = strings.TrimSpace(line[3:])
		} else if strings.HasPrefix(line, "retry:") {
			r, _ := strconv.Atoi(strings.TrimSpace(line[6:]))
			evt.Retry = r
		}
	}

	evt.Data = strings.Join(dataLines, "\n")

	if evt.Event == "" {
		evt.Event = "message"
	}

	return evt
}

func (s *MitmAddon) HandleSSEStream(f *proxy.Flow) {
	defer recoverPanic("mitm-HandleSSEStream")
	fmt.Println("Body len:", len(f.Response.Body))
	if f.Response == nil {
		return
	}

	ct := f.Response.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/event-stream") {
		return
	}

	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-01"}, "", f.Request.URL.String())

	// 关键：禁用压缩（否则你读到的是 gzip）
	f.Request.Header.Set("Accept-Encoding", "identity")
	fmt.Printf("Body len: %d\n", len(f.Response.Body))
	fmt.Printf("BodyReader nil? %v\n", f.Response.BodyReader == nil)
	if f.Response.BodyReader == nil {
		return
	}

	reader := f.Response.BodyReader
	if reader == nil {
		conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-02"}, "")
		return
	}

	parser := &SSEParser{}

	buf := make([]byte, 4096)

	for {
		n, err := reader.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])

			// 调试用
			fmt.Println("[SSE RAW CHUNK]:", chunk)

			events := parser.Feed(chunk)

			for _, evt := range events {
				fmt.Printf("[SSE EVENT] event=%s id=%s data=%s\n",
					evt.Event, evt.ID, evt.Data)

				// 👉 在这里替代你的 SSEMessage
				s.handleSSEEvent(f, evt)
			}
		}

		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-03"}, "", err)
			break
		}
	}
}

func (s *MitmAddon) handleSSEEvent(f *proxy.Flow, msg SSEEvent) {
	defer recoverPanic("mitm-handleSSEEvent")
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-04"}, "")
	newWebScanTask := s.currentTaskConfig()
	eventRecord := conf.SSETraffic{
		IdeTraffic: conf.UUID("capSSE-"),
		TaskIde:    newWebScanTask.TaskIde,
		MIME:       "text/event-stream",
		StatusType: 1,
	}

	if f.Request != nil {
		eventRecord.URL = f.Request.URL.String()
		eventRecord.Method = f.Request.Method
		eventRecord.Domain = f.Request.URL.Host
	}

	eventRecord.SSEEventType = msg.Event
	eventRecord.SSEEventID = msg.ID
	eventRecord.SSEEventData = msg.Data
	eventRecord.SSERetry = int64(msg.Retry)

	// ── 应用插件 MITM 钩子：SSE 事件（可替换事件数据）──────────────────
	sseApplyPluginHook(&eventRecord)

	fmt.Printf("[MITM-SSE-REAL] %s\n", msg.Data)

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	eventRecord.SendSuss = false
	passiveeTra.AllSSECap = append(passiveeTra.AllSSECap, &eventRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.L.Unlock()
}

// ==================== SSE (Server-Sent Events) ====================
//
// SSETraffic 对应 Vue 前端 SSETab 所需字段，建议在 confType 包中定义：
//

// SSEStart SSE 连接建立时触发（StatusType=0）。
// 此时握手请求/响应头完整，记录连接信息并推送给前端。
func (s *MitmAddon) SSEStart(f *proxy.Flow) {
	defer recoverPanic("mitm-SSEStart")
	fmt.Println("Content-Type:", f.Response.Header.Get("Content-Type"))
	fmt.Println("Transfer-Encoding:", f.Response.Header.Get("Transfer-Encoding"))
	fmt.Println("Content-Encoding:", f.Response.Header.Get("Content-Encoding"))

	newWebScanTask := s.currentTaskConfig()
	// ---- 1. 初始化流量结构体 ----
	sseRecord := conf.SSETraffic{
		IdeTraffic: conf.UUID("capSSE-"),
		MIME:       "text/event-stream",
		TaskIde:    newWebScanTask.TaskIde,
		StatusType: 0, // 建立连接
	}

	// ---- 2. 提取请求信息 ----
	if f.Request != nil {
		head := cloneHeader(f.Request.Header)
		host := head.Get("Host")

		// 拼接原始请求协议头（不含请求行）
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

		// 完整 URL
		urlAdd := f.Request.URL.String()
		/*	if f.Request.URL.Path != "" && f.Request.URL.Path != "/" {
			urlAdd = urlAdd + f.Request.URL.Path
		}*/

		// 远端 IP
		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		rawHeader := sb.String()

		sseRecord.Id = fmt.Sprintf("%s", f.Id)
		sseRecord.Domain = host
		sseRecord.URL = urlAdd
		sseRecord.SSEUrl = urlAdd
		sseRecord.Method = f.Request.Method
		sseRecord.Proto = f.Request.Proto
		sseRecord.RemoteIp = remoteIp
		sseRecord.RawRequestOriginal = rawHeader
		sseRecord.SSEHeader = rawHeader // SSEHeader 与请求头一致
		sseRecord.RequestLength = int64(len(rawHeader))
	}

	// ---- 3. 提取响应信息（建立连接时的响应头）----
	if f.Response != nil {
		var respSb strings.Builder
		for key, values := range f.Response.Header {
			for _, val := range values {
				respSb.WriteString(fmt.Sprintf("%s: %s\r\n", key, val))
			}
		}
		sseRecord.RawResponseOriginal = respSb.String()
		sseRecord.StatusCode = f.Response.StatusCode

		// 提取 TLS 版本（如有）
		if f.ConnContext.ClientConn != nil && f.ConnContext.ClientConn.Tls {
			sseRecord.TLS = "TLS"
		}
	}

	fmt.Printf("[MITM-SSE] SSEStart IdeTraffic=%s Domain=%s URL=%s\n",
		sseRecord.IdeTraffic, sseRecord.Domain, sseRecord.URL)

	// ---- 4. 写入全局被动流量列表 ----

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	sseRecord.SendSuss = false
	passiveeTra.AllSSECap = append(passiveeTra.AllSSECap, &sseRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-05"}, "", len(passiveeTra.AllSSECap))
	conf.L.Unlock()
}

// SSEMessage 收到 SSE 事件帧时触发（StatusType=1）。
// 每个事件追加一条新记录，携带事件类型/ID/数据等字段。
// 注意：为让前端表格能显示 Domain/URL 等基础信息，每条记录都需携带这些字段。
func (s *MitmAddon) SSEMessage(f *proxy.Flow) {
	defer recoverPanic("mitm-SSEMessage")
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-06"}, "", f)
	if f.SSE == nil || len(f.SSE.Events) == 0 {
		return
	}
	newWebScanTask := s.currentTaskConfig()
	// 取最后一个事件
	msg := f.SSE.Events[len(f.SSE.Events)-1]

	// ---- 1. 初始化事件记录 ----
	eventRecord := conf.SSETraffic{
		IdeTraffic: conf.UUID("capSSE-"),
		MIME:       "text/event-stream",
		TaskIde:    newWebScanTask.TaskIde,
		StatusType: 1, // SSE 事件
	}

	// ---- 2. 从 f.Request 提取基础连接信息（表格列需要）----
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

		urlAdd := f.Request.URL.String()
		/*	if f.Request.URL.Path != "" && f.Request.URL.Path != "/" {
			urlAdd = urlAdd + f.Request.URL.Path
		}*/

		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		rawHeader := sb.String()

		eventRecord.Id = fmt.Sprintf("%s", f.Id)
		eventRecord.Domain = host
		eventRecord.URL = urlAdd
		eventRecord.SSEUrl = urlAdd
		eventRecord.Method = f.Request.Method
		eventRecord.Proto = f.Request.Proto
		eventRecord.RemoteIp = remoteIp
		eventRecord.RawRequestOriginal = rawHeader
		eventRecord.SSEHeader = rawHeader
	}

	// ---- 3. 填充 SSE 事件字段 ----
	eventRecord.SSEEventType = msg.Event    // event: 字段（空则为默认 "message"）
	eventRecord.SSEEventID = msg.ID         // id: 字段
	eventRecord.SSEEventData = msg.Data     // data: 字段（纯字符串，前端直接显示）
	eventRecord.SSERetry = int64(msg.Retry) // retry: 字段（毫秒）
	eventRecord.ResponseLength = int64(len(msg.Data))

	// ── 应用插件 MITM 钩子：SSE 事件（可替换事件数据）──────────────────
	sseApplyPluginHook(&eventRecord)

	// ---- 4. 补充响应状态码 ----
	if f.Response != nil {
		eventRecord.StatusCode = f.Response.StatusCode
	}

	fmt.Printf("[MITM-SSE] SSEMessage IdeTraffic=%s Event=%s DataLen=%d\n",
		eventRecord.IdeTraffic, eventRecord.SSEEventType, len(msg.Data))

	// ---- 5. 写入全局被动流量列表 ----

	conf.L.Lock()
	passiveeTra := conf.EnsurePassiveTrafficLocked(newWebScanTask.TaskIde)
	eventRecord.SendSuss = false
	passiveeTra.AllSSECap = append(passiveeTra.AllSSECap, &eventRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-05"}, "", len(passiveeTra.AllSSECap))
	conf.L.Unlock()
}

// sseApplyPluginHook 调用应用插件的 SSE 事件钩子，并把插件修改写回事件记录。
func sseApplyPluginHook(record *conf.SSETraffic) {
	if !wasmApp.Manager.HasAnyCapability(wasmApp.HookMitmSseEvent) {
		return
	}
	evt := &wasmApp.MitmSseEvent{
		TaskIde: record.TaskIde,
		URL:     record.URL,
		Event:   record.SSEEventType,
		ID:      record.SSEEventID,
		Data:    record.SSEEventData,
		Retry:   int(record.SSERetry),
	}
	modify := wasmApp.Manager.MitmSseEventHook(evt)
	if modify.Data == "" || modify.Data == record.SSEEventData {
		return
	}
	record.SSEEventData = modify.Data
	record.ResponseLength = int64(len(modify.Data))
}

// SSEEnd SSE 连接关闭时触发（StatusType=3）。
// 追加一条「关闭连接」记录，前端显示关闭提示面板。
func (s *MitmAddon) SSEEnd(f *proxy.Flow) {
	defer recoverPanic("mitm-SSEEnd")
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-07"}, "", f.Request.URL.String())

	// ---- 1. 构建关闭连接记录 ----
	closeRecord := conf.SSETraffic{
		IdeTraffic: conf.UUID("capSSE-"),
		MIME:       "text/event-stream",
		StatusType: 3, // 关闭连接
	}

	// ---- 2. 提取基础连接信息 ----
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
		remoteIp := ""
		if f.ConnContext.ServerConn != nil {
			remoteIp = f.ConnContext.ServerConn.Conn.RemoteAddr().String()
		}

		closeRecord.Id = fmt.Sprintf("%s", f.Id)
		closeRecord.Domain = host
		closeRecord.URL = urlAdd
		closeRecord.SSEUrl = urlAdd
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
	passiveeTra.AllSSECap = append(passiveeTra.AllSSECap, &closeRecord)
	conf.GConf.PassiveTraffic[newWebScanTask.TaskIde] = passiveeTra
	conf.LogDebug(conf.LogOption{LangKey: "scan.MitmSSE-08"}, "", len(passiveeTra.AllSSECap))
	conf.L.Unlock()
}
