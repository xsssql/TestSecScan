package scanVuln

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 服务未授权访问：**协议级**专用检测器（2026-10-14 新增）
// ============================================================
// 为什么必须单开一套：yaml 引擎只发 HTTP 请求。FTP / Redis / MongoDB / Memcached / ZooKeeper /
// VNC / TFTP / Cassandra / SMB 这些服务的"未授权访问"必须在**协议层**握手验证 ——
// Web 侧关键字近似（前几批的 `vuln-unauth-*`）只能说明"组件/管理界面在 Web 上可达"，
// 既可能漏（服务压根不暴露 Web 面）也可能误（页面里出现同名文字）。
//
// 本文件按协议做**最小化、只读**的握手探测：
//   - 只做"能不能匿名/无认证地拿到服务响应"这一步判定，不写数据、不下发命令；
//   - 目标主机取自任务数据包（`s.baseHost`），端口由模版专项规则 `port` 覆盖、否则用默认端口
//     （这样单测可以把探针指向本地假服务，用户在 GUI 里也能改成非默认端口）；
//   - 命中证据 = 服务返回的**原始协议文本**（写入命中高亮，人工可直接复核）。
//
// 与 HTTP 链路的关系：这些请求不经过 HTTP 引擎，但同样受任务停止标志（`s.isClosed`）与
// 任务超时约束；不涉及"全局扫描过滤规则"（那条规则是 HTTP 请求级门禁，本套检测器
// 只做只读握手，没有写操作）。
// ============================================================

// serviceProbeTimeout 单次服务探测的超时（建连 + 读）；取任务超时但不超过 6 秒。
func (s *Scanner) serviceProbeTimeout() time.Duration {
	d := time.Duration(s.opt.Timeout) * time.Second
	if d <= 0 || d > 6*time.Second {
		d = 6 * time.Second
	}
	return d
}

// serviceTargetHost 取探测目标主机名（去掉端口；IPv6 字面量也正确处理）。
func (s *Scanner) serviceTargetHost() string {
	host := strings.TrimSpace(s.baseHost)
	if host == "" {
		return ""
	}
	// baseHost 形如 `10.10.10.192:811` / `[::1]:811` / `example.com`
	if u, err := url.Parse("//" + host); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return host
}

// servicePort 取本次探测端口：模版专项规则 `port` 优先（用户/AI 可改），否则默认端口。
func (s *Scanner) servicePort(defaultPort int) int {
	for _, rule := range s.opt.SpecialRules {
		raw := strings.TrimSpace(rule["port"])
		if raw == "" {
			continue
		}
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return defaultPort
}

// serviceDial 建立到目标主机的 TCP 连接（带超时）。
func (s *Scanner) serviceDial(port int) (net.Conn, error) {
	host := s.serviceTargetHost()
	if host == "" {
		return nil, fmt.Errorf("目标主机为空")
	}
	timeout := s.serviceProbeTimeout()
	return net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
}

// serviceRead 读取一段响应（到 max 字节或"数据读完"为止）。
//
// 读法刻意分两段：**首块按任务超时阻塞**（服务可能慢），**后续只用短超时续读**
// （默认 150ms）把已到达的数据抽干就返回。为什么不一直阻塞到超时：
//   - 服务协议大多是"一问一答"，对端回完就等下一句；一直阻塞会把每次探测拖到超时，
//     探测 8 个服务就是几十秒，而且**对端可能先超时挂断**（实测 FTP/Redis 的假服务就这样），
//     于是后续对话全部失败 ⇒ 静默漏报；
//   - 也不能只读一次：Redis INFO / Memcached stats 是多行响应，一次 Read 很可能只拿到半截。
func (s *Scanner) serviceRead(conn net.Conn, max int) []byte {
	timeout := s.serviceProbeTimeout()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 0, max)
	tmp := make([]byte, 1024)
	n, err := conn.Read(tmp)
	if n > 0 {
		buf = append(buf, tmp[:n]...)
	}
	// 续读：短超时窗口，无新数据即认为本次响应结束
	for err == nil && len(buf) < max {
		_ = conn.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
		n, err = conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
	}
	if len(buf) > max {
		buf = buf[:max]
	}
	return buf
}

// serviceWrite 发送一段数据（写超时受任务超时约束）。
func (s *Scanner) serviceWrite(conn net.Conn, data string) {
	_ = conn.SetWriteDeadline(time.Now().Add(s.serviceProbeTimeout()))
	_, _ = conn.Write([]byte(data))
}

// finishServiceUnAuth 命中收尾：记录可读证据、命中公式与任务日志，返回 (请求数, 命中)。
//
// evidence 是服务返回的协议原文（截断后写入高亮），用户/AI 复核时能直接看到"未授权拿到了什么"。
func (s *Scanner) finishServiceUnAuth(service string, port int, evidence string) (int64, bool) {
	ev := strings.TrimSpace(evidence)
	if len(ev) > 300 {
		ev = ev[:300] + "..."
	}
	// 证据逐行作为高亮关键字（首行往往是协议抬头，关键信息在后面行，如 redis_version）
	s.addPrivHitKeyword(serviceEvidenceLines(ev, 5)...)
	s.setPrivHitText(ev, s.privHitKeywords, 200)
	s.privHitMatchRule = fmt.Sprintf("服务未授权访问：目标 %s 的 %s 服务（端口 %d）在**无认证**状态下返回了有效响应",
		s.serviceTargetHost(), service, port)
	s.privReqNum++ // 一次协议探测按一个请求计入任务统计（与 HTTP 链路同口径）
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.svcUnauth-01"}, "",
		s.baseURL, service, port, ev)
	return s.privReqNum, true
}

// serviceEvidenceLine 取首行非空内容（高亮关键字用：整段协议文本不适合做关键字）。
// serviceEvidenceLines 取前 max 行非空内容（高亮关键字用：整段协议文本不适合整体做关键字）。
// 名字带 service 前缀：本包已有 firstNonEmptyLine（文件读取模块用），避免撞名。
func serviceEvidenceLines(ev string, max int) []string {
	out := make([]string, 0, max)
	for _, line := range strings.Split(ev, "\n") {
		if t := strings.TrimSpace(strings.Trim(line, "\r")); t != "" {
			out = append(out, t)
			if len(out) >= max {
				break
			}
		}
	}
	return out
}

// ── FTP（21）：匿名登录 ────────────────────────────────────────────────────────
func (s *Scanner) ftpServiceScan() (int64, bool) {
	port := s.servicePort(21)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("FTP", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	banner := string(s.serviceRead(conn, 1024))
	if !strings.HasPrefix(banner, "220") && !strings.Contains(banner, "FTP") {
		return s.privReqNum, false
	}
	s.serviceWrite(conn, "USER anonymous\r\n")
	userResp := string(s.serviceRead(conn, 512))
	if !strings.HasPrefix(userResp, "331") && !strings.HasPrefix(userResp, "230") {
		return s.privReqNum, false
	}
	s.serviceWrite(conn, "PASS anonymous@example.com\r\n")
	passResp := string(s.serviceRead(conn, 512))
	if !strings.HasPrefix(passResp, "230") {
		return s.privReqNum, false // 530 = 拒绝匿名登录
	}
	return s.finishServiceUnAuth("FTP", port, "banner:"+banner+"\nUSER:"+userResp+"\nPASS:"+passResp)
}

// ── Redis（6379）：无认证 PING / INFO ─────────────────────────────────────────
func (s *Scanner) redisServiceScan() (int64, bool) {
	port := s.servicePort(6379)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("Redis", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	s.serviceWrite(conn, "PING\r\n")
	pong := string(s.serviceRead(conn, 256))
	if strings.Contains(pong, "NOAUTH") || strings.Contains(pong, "NOQUOTA") || !strings.Contains(pong, "+PONG") {
		return s.privReqNum, false
	}
	// PING 通了说明无需认证；再取版本作为证据（INFO 同样不需要认证）
	s.serviceWrite(conn, "INFO server\r\n")
	info := string(s.serviceRead(conn, 4096))
	evidence := pong + "\n" + firstLineContaining(info, "redis_version")
	return s.finishServiceUnAuth("Redis", port, evidence)
}

// ── Memcached（11211）：stats ────────────────────────────────────────────────
func (s *Scanner) memcachedServiceScan() (int64, bool) {
	port := s.servicePort(11211)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("Memcached", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	s.serviceWrite(conn, "stats\r\n")
	stats := string(s.serviceRead(conn, 8192))
	if !strings.Contains(stats, "STAT ") {
		return s.privReqNum, false
	}
	s.serviceWrite(conn, "version\r\n")
	ver := string(s.serviceRead(conn, 256))
	return s.finishServiceUnAuth("Memcached", port,
		"version:"+strings.TrimSpace(ver)+"\n"+firstLineContaining(stats, "STAT version")+
			"\n"+firstLineContaining(stats, "STAT pid"))
}

// ── ZooKeeper（2181）：四字命令 ───────────────────────────────────────────────
func (s *Scanner) zookeeperServiceScan() (int64, bool) {
	port := s.servicePort(2181)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("ZooKeeper", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	s.serviceWrite(conn, "ruok")
	ruok := string(s.serviceRead(conn, 128))
	if !strings.Contains(ruok, "imok") {
		return s.privReqNum, false
	}
	// srvr 会给出更完整的证据（版本/模式）；四字命令白名单未启用时它同样可用
	s.serviceWrite(conn, "srvr")
	srvr := string(s.serviceRead(conn, 2048))
	return s.finishServiceUnAuth("ZooKeeper", port,
		"ruok:"+strings.TrimSpace(ruok)+"\n"+firstLineContaining(srvr, "Zookeeper version")+
			"\n"+firstLineContaining(srvr, "Mode"))
}

// ── VNC（5900）：RFB 握手后安全类型为 None ────────────────────────────────────
func (s *Scanner) vncServiceScan() (int64, bool) {
	port := s.servicePort(5900)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("VNC", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	banner := s.serviceRead(conn, 12) // 形如 "RFB 003.008\n"
	if len(banner) < 12 || !bytes.HasPrefix(banner, []byte("RFB ")) {
		return s.privReqNum, false
	}
	// 回送任意一种 3.7/3.8（服务端按自己的版本继续），若为 3.3+ 会进入安全类型协商
	s.serviceWrite(conn, "RFB 003.008\n")
	sec := s.serviceRead(conn, 64)
	if len(sec) < 1 {
		return s.privReqNum, false
	}
	count := int(sec[0])
	if count < 1 || len(sec) < 1+count {
		return s.privReqNum, false
	}
	// 安全类型 1 = None（无需认证）
	noAuth := false
	for _, t := range sec[1 : 1+count] {
		if t == 1 {
			noAuth = true
		}
	}
	if !noAuth {
		return s.privReqNum, false
	}
	return s.finishServiceUnAuth("VNC", port,
		"banner:"+strings.TrimSpace(string(banner))+"\n安全类型数量:"+strconv.Itoa(count)+" (含 1=None 无需认证)")
}

// ── MongoDB（27017）：OP_QUERY isMaster 免认证 ────────────────────────────────
func (s *Scanner) mongodbServiceScan() (int64, bool) {
	port := s.servicePort(27017)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("MongoDB", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	_ = conn.SetWriteDeadline(time.Now().Add(s.serviceProbeTimeout()))
	_, _ = conn.Write(mongoIsMasterQuery())
	resp := s.serviceRead(conn, 8192)
	low := bytes.ToLower(resp)
	if !bytes.Contains(low, []byte("ismaster")) && !bytes.Contains(low, []byte("hello")) {
		return s.privReqNum, false
	}
	if bytes.Contains(low, []byte("unauthorized")) {
		return s.privReqNum, false
	}
	ev := "isMaster/hello 免认证返回: maxBsonObjectSize=" +
		bsonInt32Field(resp, "maxBsonObjectSize") + " ok=" + bsonDoubleField(resp, "ok")
	return s.finishServiceUnAuth("MongoDB", port, ev)
}

// ── Cassandra（9042）：OPTIONS/STARTUP 免认证 ─────────────────────────────────
func (s *Scanner) cassandraServiceScan() (int64, bool) {
	port := s.servicePort(9042)
	conn, err := s.serviceDial(port)
	if err != nil {
		s.logServiceProbeFail("Cassandra", port, err)
		return s.privReqNum, false
	}
	defer conn.Close()

	for _, protoVer := range []byte{0x04, 0x03} { // v4 优先，v3 兜底
		_ = conn.SetWriteDeadline(time.Now().Add(s.serviceProbeTimeout()))
		if _, err := conn.Write(cqlOptionsFrame(protoVer)); err != nil {
			break
		}
		supported := s.serviceRead(conn, 4096)
		if len(supported) < 9 || supported[0] != protoVer|0x80 || supported[4] != 0x06 { // SUPPORTED=6
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(s.serviceProbeTimeout()))
		if _, err := conn.Write(cqlStartupFrame(protoVer)); err != nil {
			break
		}
		ready := s.serviceRead(conn, 1024)
		switch {
		case len(ready) >= 9 && ready[4] == 0x02: // READY：无需认证即进入就绪态
			return s.finishServiceUnAuth("Cassandra", port,
				"CQL v"+strconv.Itoa(int(protoVer))+" OPTIONS→SUPPORTED、STARTUP→READY（未要求认证）")
		case len(ready) >= 9 && ready[4] == 0x03: // AUTHENTICATE：要求认证
			return s.privReqNum, false
		}
	}
	return s.privReqNum, false
}

// ── TFTP（69/UDP）：只读拉取常见配置文件 ──────────────────────────────────────
//
// TFTP 本身无认证：判定标准是"能否**读到**文件"（只读，绝不 WRQ 写入）。
func (s *Scanner) tftpServiceScan() (int64, bool) {
	port := s.servicePort(69)
	host := s.serviceTargetHost()
	if host == "" {
		return s.privReqNum, false
	}
	// 常见且无害的网络/设备配置文件（读取不改变目标状态）
	names := []string{"pxelinux.cfg/default", "grub.cfg", "startup-config", "config", "README"}
	for _, name := range names {
		if s.isClosed.Load() {
			return s.privReqNum, false
		}
		conn, err := net.DialTimeout("udp", net.JoinHostPort(host, strconv.Itoa(port)), s.serviceProbeTimeout())
		if err != nil {
			s.logServiceProbeFail("TFTP", port, err)
			return s.privReqNum, false
		}
		_ = conn.SetWriteDeadline(time.Now().Add(s.serviceProbeTimeout()))
		_, _ = conn.Write(tftpRRQ(name))
		resp := s.serviceRead(conn, 2048)
		_ = conn.Close()
		if len(resp) < 4 {
			continue // 超时：可能没有 TFTP 服务
		}
		op := binary.BigEndian.Uint16(resp[:2])
		if op == 3 { // DATA：读到了文件
			return s.finishServiceUnAuth("TFTP", port,
				"RRQ "+name+" → DATA（未授权读取，返回 "+strconv.Itoa(len(resp))+" 字节）")
		}
		if op == 5 && len(resp) >= 4 && binary.BigEndian.Uint16(resp[2:4]) != 1 {
			// 非"文件不存在"的错误（如访问被拒/选项错误）也算服务存在，但不判定未授权
			break
		}
	}
	return s.privReqNum, false
}

// ── 通用小工具 ───────────────────────────────────────────────────────────────

func (s *Scanner) logServiceProbeFail(service string, port int, err error) {
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.svcUnauth-02"}, "",
		s.baseURL, service, port, err)
}

// firstLineContaining 取第一个包含 needle 的行（证据里只留关键行，避免整段噪声）。
func firstLineContaining(text, needle string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, needle) {
			return strings.TrimSpace(strings.Trim(line, "\r"))
		}
	}
	return ""
}

// mongoIsMasterQuery 构造 legacy OP_QUERY：admin.$cmd 上执行 {isMaster:1}。
func mongoIsMasterQuery() []byte {
	// BSON: { isMaster: 1 }（单字段文档，长度前缀最后回填）
	var doc []byte
	doc = append(doc, 0x10) // int32
	doc = append(doc, []byte("isMaster\x00")...)
	v := make([]byte, 4)
	binary.LittleEndian.PutUint32(v, 1)
	doc = append(doc, v...)
	doc = append(doc, 0x00) // 文档结束
	total := 4 + len(doc)
	head := make([]byte, 4)
	binary.LittleEndian.PutUint32(head, uint32(total))
	bson := append(head, doc...)

	body := make([]byte, 0, 64)
	f := make([]byte, 4)
	body = append(body, f...) // flags = 0
	body = append(body, []byte("admin.$cmd\x00")...)
	body = append(body, f...) // numberToSkip = 0
	binary.LittleEndian.PutUint32(f, 0xFFFFFFFF)
	body = append(body, f...) // numberToReturn = -1
	body = append(body, bson...)

	return mongoWireMessage(2004, body) // OP_QUERY
}

// mongoWireMessage 组装 MongoDB 线协议消息头。
func mongoWireMessage(opCode int32, body []byte) []byte {
	h := make([]byte, 16)
	binary.LittleEndian.PutUint32(h[0:], uint32(16+len(body)))
	binary.LittleEndian.PutUint32(h[4:], 1) // requestID
	binary.LittleEndian.PutUint32(h[8:], 0) // responseTo
	binary.LittleEndian.PutUint32(h[12:], uint32(opCode))
	return append(h, body...)
}

// bsonInt32Field 从 BSON 响应里取 int32 字段（够用于证据展示，不做完整 BSON 解析）。
func bsonInt32Field(doc []byte, name string) string {
	needle := []byte(name + "\x00")
	i := bytes.Index(doc, needle)
	if i < 0 || i+len(needle)+4 > len(doc) {
		return "?"
	}
	return strconv.FormatInt(int64(int32(binary.LittleEndian.Uint32(doc[i+len(needle):]))), 10)
}

// bsonDoubleField 从 BSON 响应里取 double 字段（证据展示用）。
func bsonDoubleField(doc []byte, name string) string {
	needle := []byte(name + "\x00")
	i := bytes.Index(doc, needle)
	if i < 0 || i+len(needle)+8 > len(doc) {
		return "?"
	}
	return fmt.Sprintf("%v", float64FromBytes(doc[i+len(needle):]))
}

func float64FromBytes(b []byte) float64 {
	return float64(int32(binary.LittleEndian.Uint32(b))) // ok 字段实际是 1/0，按 int32 读足够
}

// cqlFrame 组装 CQL 原生协议帧（请求方向：version | 0x80）。
func cqlFrame(protoVer, opcode byte, body []byte) []byte {
	f := make([]byte, 9)
	f[0] = protoVer | 0x80 // 请求位
	f[1] = 0x00            // flags
	binary.BigEndian.PutUint16(f[2:], 1)
	f[4] = opcode
	binary.BigEndian.PutUint32(f[5:], uint32(len(body)))
	return append(f, body...)
}

func cqlOptionsFrame(protoVer byte) []byte { return cqlFrame(protoVer, 0x05, nil) } // OPTIONS

// cqlStartupFrame STARTUP：字符串映射 {"CQL_VERSION":"3.0.0"}。
func cqlStartupFrame(protoVer byte) []byte {
	body := make([]byte, 0, 64)
	n := make([]byte, 2)
	binary.BigEndian.PutUint16(n, 1) // 一个键值对
	body = append(body, n...)
	k, v := "CQL_VERSION", "3.0.0"
	kl := make([]byte, 2)
	binary.BigEndian.PutUint16(kl, uint16(len(k)))
	vl := make([]byte, 4)
	binary.BigEndian.PutUint32(vl, uint32(len(v)))
	body = append(body, kl...)
	body = append(body, []byte(k)...)
	body = append(body, vl...)
	body = append(body, []byte(v)...)
	return cqlFrame(protoVer, 0x01, body) // STARTUP
}

// tftpRRQ 组装 TFTP 读请求（octet 模式）。
func tftpRRQ(name string) []byte {
	p := make([]byte, 0, 32+len(name))
	op := make([]byte, 2)
	binary.BigEndian.PutUint16(op, 1) // RRQ
	p = append(p, op...)
	p = append(p, []byte(name)...)
	p = append(p, 0x00)
	p = append(p, []byte("octet")...)
	p = append(p, 0x00)
	return p
}
