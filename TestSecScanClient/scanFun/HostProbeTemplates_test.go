package scanFun

// HostProbeTemplates_test.go —— 主机组件模板回归 + 探针引擎全链路测试（2026-10-25）
//
// 覆盖 TestSecController/poc/yaml/vuln-host-comp-*.yaml 全部种子（37 份）：
//   1. YAML 可解析、ScanCategory=host、HostProbe 非空、Identify/VersionExtract 正则可编译、SendHex 合法 hex；
//   2. 探针行为：对 mock 协议服务（按各协议真实回包构造）执行 probeHostOnce（与主机扫描执行器
//      「协议解析 > 测试」完全同口径的引擎函数），断言组件识别与版本提取；
//   3. 本机真实服务联调（端口开放才断言，未开放打日志跳过）：MySQL/PostgreSQL/RDP/SMB/HTTP。
//
// mock 响应按协议规格构造（不是任意字符串），命中即证明探针字节与正则字节级正确。

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"gopkg.in/yaml.v3"
)

// hostCompTplDir 控制器种子模板目录（仓库根/TestSecController/poc/yaml）
const hostCompTplDir = "../../TestSecController/poc/yaml"

// loadHostCompTemplate 读取一份主机组件模板（明文 yaml，测试不走加密通道）
func loadHostCompTemplate(t *testing.T, path string) conf.VulnFormYaml {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	var form conf.VulnFormYaml
	if err := yaml.Unmarshal(data, &form); err != nil {
		t.Fatalf("解析 %s 失败: %v", path, err)
	}
	return form
}

// validateHostProbe 静态校验：类别/探针非空、正则可编译、SendHex 全部为合法 hex
func validateHostProbe(t *testing.T, ide string, p *conf.HostProbe) {
	t.Helper()
	if p.ServiceName == "" {
		t.Fatalf("%s: ServiceName 为空", ide)
	}
	if _, err := compileProbeRegex(p.Identify); err != nil {
		t.Fatalf("%s: Identify 正则非法: %v", ide, err)
	}
	if _, err := compileProbeRegex(p.VersionExtract); err != nil {
		t.Fatalf("%s: VersionExtract 正则非法: %v", ide, err)
	}
	for i, st := range p.Steps {
		if strings.TrimSpace(st.SendHex) != "" && len(decodeHexOrEmpty(st.SendHex)) == 0 {
			t.Fatalf("%s: 第 %d 步 SendHex 非合法 hex: %q", ide, i+1, st.SendHex)
		}
	}
}

// startMockProbeServer 起 mock TCP 服务：accept 循环，每次连接写入 resp。
// TLSMode=auto 的模板会先试 TLS（失败）再回退重连明文——必须循环 accept 才能覆盖重连。
func startMockProbeServer(t *testing.T, resp []byte) (port int) {
	return startMockStepServer(t, [][]byte{resp})
}

// startMockStepServer 分步 mock：每收到对端一次写入就按序回 resp[i]（超出取最后一个）。
// 覆盖两步链协议（pgsql SSLRequest→FATAL、mongodb isMaster→buildInfo）与 TLS auto 重连。
func startMockStepServer(t *testing.T, resps [][]byte) (port int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("mock 监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(6 * time.Second))
				// 连接建立即回第 1 包（覆盖 banner 型零步模板：服务端连接即发；带步骤模板的第一步读
				// 到同一包不受影响），后续包按"每收到一次请求回一包"推进
				if len(resps) > 0 {
					if _, err := c.Write(resps[0]); err != nil {
						return
					}
				}
				for i := 1; ; i++ {
					buf := make([]byte, 4096)
					if _, err := c.Read(buf); err != nil {
						return // 对端关闭/无更多请求
					}
					r := resps[len(resps)-1]
					if i < len(resps) {
						r = resps[i]
					}
					if _, err := c.Write(r); err != nil {
						return
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// hostCompMockExpect 各模板的 mock 响应与期望（version="" 表示断言提取不到/不断言版本）
type hostCompExpect struct {
	Resp       []byte   // mock 回包（nil=跳过 mock，仅静态校验）
	StepResps  [][]byte // 分步回包（非空时优先于 Resp：每收到一次请求按序回一包）
	ZeroStep   bool     // true=用 matchProbeAgainstRaw 走零步复用路径（与主机扫描 banner 复用同口径）
	Identified bool
	Version    string
}

// afpPstr AFP pascal string（1 字节长度 + 内容）
func afpPstr(s string) []byte { return append([]byte{byte(len(s))}, []byte(s)...) }

// afpOpenSessionReply DSI OpenSession 回包（flags=0 cmd=4）
func afpOpenSessionReply() []byte {
	return []byte{0x00, 0x04, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
}

// afpGetSrvrInfoReply DSI GetStatus 回包 + FPGetSrvrInfo 载荷（Netatalk 采样结构）
func afpGetSrvrInfoReply() []byte {
	body := afpPstr("Netatalk3.1") // machine type
	versions := append([]byte{3}, afpPstr("AFPVersion 2.2")...)
	versions = append(versions, afpPstr("AFPVersion 3.1")...)
	versions = append(versions, afpPstr("AFPX 2.2")...)
	body = append(body, versions...)
	uams := append([]byte{3}, afpPstr("Cleartxt Passwrd")...)
	uams = append(uams, afpPstr("Randnum exchange")...)
	uams = append(uams, afpPstr("2-Way Randnum exchange")...)
	body = append(body, uams...)
	body = append(body, 0x00, 0x00) // icon 占位
	body = append(body, 0x00, 0x01) // server flags
	body = append(body, afpPstr("MockAFP")...)
	body = append(body, make([]byte, 16)...)          // server signature
	body = append(body, 0x00, 0x04, 127, 0, 0, 1)     // network address
	hdr := []byte{0x00, 0x03, 0x00, 0x02, 0, 0, 0, 0, // flags=0 cmd=3 id=2 offset=0
		byte(len(body) >> 24), byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}
	hdr = append(hdr, 0, 0, 0, 0) // reserved
	return append(hdr, body...)
}

func hostCompMockTable() map[string]hostCompExpect {
	// BSON 文档（OP_REPLY body）：{ok:1, ismaster:true, version:"7.0.14"}
	bsonHello := []byte{
		0x10, 'o', 'k', 0x00, 0x01, 0x00, 0x00, 0x00, // ok:1 (int32)
		0x08, 'i', 's', 'm', 'a', 's', 't', 'e', 'r', 0x00, 0x01, // ismaster:true (bool)
		0x02, 'v', 'e', 'r', 's', 'i', 'o', 'n', 0x00, 0x07, 0x00, 0x00, 0x00,
		'7', '.', '0', '.', '1', '4', 0x00, // version:"7.0.14" (string, len 含 \0)
		0x00, // 终止符
	}
	bsonHello[0] = 0x10
	docLen := 4 + len(bsonHello)
	doc := append([]byte{byte(docLen), 0x00, 0x00, 0x00}, bsonHello...)

	mongoReply := func() []byte { // OP_REPLY（opcode=1）包住上面的文档
		body := []byte{0x00, 0x00, 0x00, 0x00}      // responseFlags
		body = append(body, make([]byte, 8)...)     // cursorId
		body = append(body, 0x00, 0x00, 0x00, 0x00) // startingFrom
		body = append(body, 0x01, 0x00, 0x00, 0x00) // numberReturned=1
		body = append(body, doc...)
		total := 16 + len(body)
		head := []byte{byte(total), 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00}
		return append(head, body...)
	}()

	// CQL v4 SUPPORTED：string map {CQL_VERSION:"3.4.6"}
	cqlSupported := append([]byte{0x06, 0x00, 0x00, 0x00, 0x2e, 0x00, 0x00, 0x00, 0x02},
		[]byte{0x00, 0x0b, 'C', 'Q', 'L', '_', 'V', 'E', 'R', 'S', 'I', 'O', 'N', 0x00, 0x05,
			'3', '.', '4', '.', '6'}...)

	// SMB2 negotiate response：NetBIOS(len) + SMB2 头(\xfeSMB) + 最小 body
	smb2Resp := func() []byte {
		hdr := []byte{0xfe, 'S', 'M', 'B', 0x40, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
			0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}
		body := make([]byte, 72) // 结构体剩余字段（识别只看 \xfeSMB）
		pkt := append(hdr, body...)
		return append([]byte{0x00, 0x00, byte(len(pkt) >> 8), byte(len(pkt))}, pkt...)
	}()

	// X.224 Connection Confirm + RDP_NEG_RSP——Windows 10/11 真机实测回包（flags=0x1f，selectedProtocol=HYBRID）
	rdpResp := []byte{0x03, 0x00, 0x00, 0x13, 0x0e, 0xd0, 0x00, 0x00, 0x12, 0x34, 0x00,
		0x02, 0x1f, 0x08, 0x00, 0x02, 0x00, 0x00, 0x00}

	return map[string]hostCompExpect{
		// ── 2026-10-24 既有种子 ──
		"redis": {Resp: []byte("$34\r\nredis_version:7.2.4\r\nredis_mode:standalone\r\n"), Identified: true, Version: "7.2.4"},
		"mysql": {Resp: append([]byte{0x0a}, []byte("8.0.36\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x00\x00")...), Identified: true, Version: "8.0.36"},
		// pgsql 两步链：① SSLRequest → "N"（续发条件）② 非法 StartupMessage → FATAL 错误响应
		"pgsql": {StepResps: [][]byte{[]byte("N"), []byte("EFATAL\x00VFATAL\x00C08P01\x00Minvalid startup message\x00")}, Identified: true, Version: ""},
		"ftp":   {Resp: []byte("220 (vsFTPd 3.0.3)\r\n"), Identified: true, Version: "3.0.3"},
		"ssh":   {Resp: []byte("SSH-2.0-OpenSSH_9.6\r\n"), Identified: true, Version: "OpenSSH_9.6"},
		"http":  {Resp: []byte("HTTP/1.1 200 OK\r\nServer: nginx/1.24.0\r\nContent-Length: 0\r\n\r\n"), Identified: true, Version: "1.24.0"},
		// dns/snmp/ntp 为 UDP 模板（无端口扫描语义，mock 走 UDP 伪连接价值有限）→ 仅静态校验
		"dns":  {Identified: false},
		"snmp": {Identified: false},
		"ntp":  {Identified: false},
		// ── 2026-10-25 新增 28 份 ──
		"memcached":     {Resp: []byte("VERSION 1.6.22\r\n"), Identified: true, Version: "1.6.22"},
		"mongodb":       {Resp: mongoReply, Identified: true, Version: "7.0.14"},
		"mssql":         {Resp: []byte{0x04, 0x01, 0x00, 0x20, 0x00, 0x00, 0x01, 0x00, 0x04, 0x00, 0x01, 0x00, 0x26, 0x00, 0x06, 0x00, 0x00, 0x00, 0x00, 0x00}, Identified: true, Version: ""},
		"cassandra":     {Resp: cqlSupported, Identified: true, Version: ""},
		"zookeeper":     {Resp: []byte("Zookeeper version: 3.8.4--8084a9f9df, built on 02/28/2024\nLatency min/avg/max: 0/0.0/0\n"), Identified: true, Version: "3.8.4"},
		"kafka":         {Resp: []byte{0x00, 0x00, 0x13, 0x37, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02}, Identified: true, Version: ""},
		"rabbitmq":      {Resp: []byte("AMQP\x00\x00\x09\x01"), Identified: true, Version: ""},
		"smb":           {Resp: smb2Resp, Identified: true, Version: ""},
		"rdp":           {Resp: rdpResp, Identified: true, Version: ""},
		"vnc":           {Resp: []byte("RFB 003.008\n"), Identified: true, Version: ""},
		"telnet":        {Resp: []byte("\xff\xfb\x18\xff\xfb\x1flogin: "), Identified: true, Version: ""},
		"smtp":          {Resp: []byte("220 mail.example.com ESMTP Postfix (Ubuntu)\r\n"), Identified: true, Version: ""},
		"pop3":          {Resp: []byte("+OK Dovecot ready.\r\n"), Identified: true, Version: ""},
		"imap":          {Resp: []byte("* OK [CAPABILITY IMAP4rev1] Dovecot ready.\r\n"), Identified: true, Version: ""},
		"svn":           {Resp: []byte("( success ( 2 1 ( ) ( ) ) ) "), Identified: true, Version: ""},
		"rsync":         {Resp: []byte("@RSYNCD: 31.0\r\n"), Identified: true, Version: ""},
		"elasticsearch": {Resp: []byte("HTTP/1.1 200 OK\r\nX-elastic-product: Elasticsearch\r\ncontent-type: application/json\r\n\r\n{\"name\":\"n1\",\"cluster_name\":\"c1\",\"version\":{\"number\":\"8.11.0\",\"build_flavor\":\"default\"},\"tagline\":\"You Know, for Search\"}"), Identified: true, Version: "8.11.0"},
		"docker":        {Resp: []byte("HTTP/1.1 200 OK\r\nApi-Version: 1.43\r\nContent-Type: application/json\r\n\r\n{\"Version\":\"24.0.7\",\"ApiVersion\":\"1.43\",\"Os\":\"linux\"}"), Identified: true, Version: "24.0.7"},
		"etcd":          {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"etcdserver\":\"3.5.12\",\"etcdcluster\":\"3.5.0\"}"), Identified: true, Version: "3.5.12"},
		"consul":        {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"Config\":{\"Datacenter\":\"dc1\",\"NodeName\":\"n1\",\"Version\":\"1.17.0\"},\"DebugConfig\":{}}"), Identified: true, Version: "1.17.0"},
		"grafana":       {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"commit\":\"x\",\"database\":\"ok\",\"version\":\"10.2.2\"}"), Identified: true, Version: "10.2.2"},
		"kibana":        {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"name\":\"n1\",\"uuid\":\"u\",\"version\":{\"number\":\"8.11.3\",\"buildHash\":\"abc\"},\"status\":{}}"), Identified: true, Version: "8.11.3"},
		"jenkins":       {Resp: []byte("HTTP/1.1 200 OK\r\nX-Jenkins: 2.426.3\r\nX-Jenkins-Session: abc\r\n\r\n<html></html>"), Identified: true, Version: "2.426.3"},
		"couchdb":       {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"couchdb\":\"Welcome\",\"version\":\"3.3.2\",\"git_sha\":\"x\"}"), Identified: true, Version: "3.3.2"},
		"influxdb":      {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"name\":\"influxdb\",\"message\":\"ready for queries and writes\",\"status\":\"pass\"}"), Identified: true, Version: ""},
		"minio":         {Resp: []byte("HTTP/1.1 403 Forbidden\r\nServer: MinIO\r\nContent-Type: application/xml\r\n\r\n<?xml version=\"1.0\"?><Error><Code>AccessDenied</Code></Error>"), Identified: true, Version: ""},
		"prometheus":    {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"status\":\"success\",\"data\":{\"version\":\"2.48.1\",\"buildDate\":\"20231122\",\"goVersion\":\"go1.21.4\"}}"), Identified: true, Version: "2.48.1"},
		"weblogic":      {Resp: []byte("HELO:10.3.6.0.false\n"), Identified: true, Version: "10.3.6.0"},
		// ── 2026-10-26 新增 20 份（真实服务协议回包采样）──
		// LDAP 两步链：① 匿名 bind → bindResponse(result=0) ② rootDSE 查询 → entry(supportedLDAPVersion:"3")+done
		"ldap": {StepResps: [][]byte{
			{0x30, 0x0c, 0x02, 0x01, 0x01, 0x61, 0x07, 0x0a, 0x01, 0x00, 0x04, 0x00, 0x04, 0x00},
			{0x30, 0x24, 0x02, 0x01, 0x02, 0x64, 0x1f, 0x04, 0x00, 0x30, 0x1b, 0x30, 0x19, 0x04, 0x14,
				's', 'u', 'p', 'p', 'o', 'r', 't', 'e', 'd', 'L', 'D', 'A', 'P', 'V', 'e', 'r', 's', 'i', 'o', 'n',
				0x31, 0x01, 0x04, 0x01, '3',
				0x30, 0x0c, 0x02, 0x01, 0x02, 0x65, 0x07, 0x0a, 0x01, 0x00, 0x04, 0x00, 0x04, 0x00},
		}, Identified: true, Version: ""},
		"mqtt":       {Resp: []byte{0x20, 0x02, 0x00, 0x00}, Identified: true, Version: ""}, // CONNACK 接受
		"clickhouse": {Resp: []byte{0x02, 23, 8, 10, 'C', 'l', 'i', 'c', 'k', 'H', 'o', 'u', 's', 'e', 0x9d, 0xa9, 0x03, 3, 'U', 'T', 'C', 5, 'l', 'o', 'c', 'a', 'l', 1}, Identified: true, Version: ""},
		"cvs":        {Resp: []byte("Concurrent Versions System (CVS) 1.11.22 (client/server)\r\n"), Identified: true, Version: "1.11.22"},
		// AFP 两步链：① DSI OpenSession reply ② DSI GetStatus + FPGetSrvrInfo（machine type "Netatalk3.1"）
		"afp":            {StepResps: [][]byte{afpOpenSessionReply(), afpGetSrvrInfoReply()}, Identified: true, Version: "3.1"},
		"tarantool":      {ZeroStep: true, Resp: append([]byte("Tarantool 2.11.2 (Binary) 00000000-0000-0000-0000-000000000000      \n"), make([]byte, 44)...), Identified: true, Version: "2.11.2"},
		"ceph":           {ZeroStep: true, Resp: []byte("ceph v17.2.7 (747ba8aabc48daa2c0f9d1a1e9f0d1a1a1e9f0d) quincy (stable)\n"), Identified: true, Version: "17.2.7"},
		"nfs":            {Resp: []byte{0x12, 0x34, 0xab, 0xcd, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}, Identified: true, Version: ""},
		"rpcbind":        {Resp: []byte{0x12, 0x34, 0xab, 0xcd, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}, Identified: true, Version: ""},
		"socks":          {Resp: []byte{0x05, 0x00}, Identified: true, Version: ""},
		"kubelet":        {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"kind\":\"PodList\",\"apiVersion\":\"v1\",\"metadata\":{},\"items\":[]}"), Identified: true, Version: ""},
		"kube-apiserver": {Resp: []byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n{\"major\":\"1\",\"minor\":\"28\",\"gitVersion\":\"v1.28.2\",\"gitCommit\":\"89a4ea27d\",\"platform\":\"linux/amd64\"}"), Identified: true, Version: "1.28.2"},
		"pptp": {Resp: append([]byte{0x00, 0x9c, 0x00, 0x01, 0x1a, 0x2b, 0x3c, 0x4d, 0x00, 0x02, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			append([]byte("WIN-PPTP"), make([]byte, 56)...)...), Identified: true, Version: ""},
		"modbus": {Resp: []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x20, 0x01, 0x2b, 0x0e, 0x01, 0x81, 0x00, 0x00, 0x02,
			0x00, 0x12, 'S', 'c', 'h', 'n', 'e', 'i', 'd', 'e', 'r', ' ', 'E', 'l', 'e', 'c', 't', 'r', 'i', 'c',
			0x01, 0x07, 'M', '2', '5', '1', '-', 'M', 'E'}, Identified: true, Version: ""},
		"xmpp":     {Resp: []byte("<?xml version='1.0'?><stream:stream from='localhost' id='abc123' xmlns='jabber:client' version='1.0'>"), Identified: true, Version: ""},
		"zabbix":   {Resp: []byte{'Z', 'B', 'X', 'D', 0x01, 19, 0, 0, 0, 0, 0, 0, 0, '{', '"', 'v', 'e', 'r', 's', 'i', 'o', 'n', '"', ':', '"', '6', '.', '0', '.', '1', '5', '"', '}'}, Identified: true, Version: "6.0.15"},
		"activemq": {Resp: []byte("ACTIVEMQ\x00\x00\x00\x00\x0c\x01\x00\x00\x00\x0c\x00\x00\x00\x00\x00"), Identified: true, Version: ""},
		// sip / mssql-browser / ssdp 为 UDP 模板 → 仅静态校验（与 dns/snmp/ntp 同口径）
		"sip":           {Identified: false},
		"mssql-browser": {Identified: false},
		"ssdp":          {Identified: false},
		// ── 2026-10-27 第三批 8 份（实战型补充）──
		"nacos":      {Resp: []byte(`{"console_ui_enabled":"true","enableAuth":false,"version":"2.2.3"}`), Identified: true, Version: "2.2.3"},
		"solr":       {Resp: []byte(`{"lucene":{"lucene-impl-version":"8.11.1"},"solr":{"solr-impl-version":"8.11.2 7c5a3a0"},"jvm":{}}`), Identified: true, Version: "8.11.2"},
		"springboot": {Resp: []byte(`{"_links":{"self":{"href":"http://127.0.0.1/actuator"},"health":{"href":"http://127.0.0.1/actuator/health"},"env":{"href":"http://127.0.0.1/actuator/env"}}}`), Identified: true, Version: ""},
		"ajp":        {Resp: []byte{0x41, 0x42, 0x00, 0x01, 0x09}, Identified: true, Version: ""}, // Pong
		// bacnet 为 UDP 模板 → 仅静态校验
		"bacnet": {Identified: false},
		"dnp3":   {Resp: []byte{0x05, 0x64, 0x05, 0x8b, 0x0b, 0x01}, Identified: true, Version: ""}, // STARTDT_CON_FUN
		"ethernetip": {Resp: []byte{0x63, 0x00, 0x2c, 0x00, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
			0x01, 0x00, 0x0c, 0x00, 0x28, 0x00}, Identified: true, Version: ""},
		"fins": {Resp: []byte{'F', 'I', 'N', 'S', 0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x0a}, Identified: true, Version: ""},
		// ── 2026-10-27 第四批 9 份 ──
		"opensearch": {Resp: []byte(`{"name":"node-1","cluster_name":"opensearch-cluster","version":{"distribution":"opensearch","number":"2.11.1","build_flavor":"default"},"tagline":"The OpenSearch Project: https://opensearch.org"}`), Identified: true, Version: "2.11.1"},
		"nats":       {ZeroStep: true, Resp: []byte("INFO {\"server_id\":\"NDXTSS\",\"version\":\"2.10.7\",\"go\":\"go1.21.5\",\"auth_required\":false}\r\n"), Identified: true, Version: "2.10.7"},
		"trino":      {Resp: []byte(`{"uptime":"1.20d","externalAddress":"127.0.0.1:8080","nodeVersion":{"version":"429"},"environment":"production"}`), Identified: true, Version: "429"},
		"druid":      {Resp: []byte(`{"service":"druid/coordinator","version":"25.0.0","modules":[]}`), Identified: true, Version: "25.0.0"},
		"kong":       {Resp: []byte(`{"tagline":"Welcome to Kong","version":"3.6.1","configuration":"..."}`), Identified: true, Version: "3.6.1"},
		"apisix":     {Resp: []byte(`{"count":0,"action":"get","node":{"key":"\/apisix\/routes","nodes":{}}}`), Identified: true, Version: ""},
		// docker-registry 两步链：① /v2/ → Docker-Distribution 头 ② /v2/_catalog → repositories JSON
		"docker-registry": {StepResps: [][]byte{
			[]byte("HTTP/1.1 200 OK\r\nDocker-Distribution-API-Version: registry/2.8.3\r\nContent-Length: 2\r\n\r\n{}"),
			[]byte("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 30\r\n\r\n{\"repositories\":[\"app/web\"]}"),
		}, Identified: true, Version: ""},
		"niagara-fox": {Resp: []byte("fox a 5.0 - 5.0 fox hello\r\n\r\n"), Identified: true, Version: ""},
		"neo4j":       {Resp: []byte{0x00, 0x00, 0x00, 0x07}, Identified: true, Version: ""}, // Bolt 握手协商结果
		// ── 2026-10-27 第五批 10 份 ──
		"nsq":             {Resp: []byte(`{"version":"1.2.1","broadcast_address":"127.0.0.1","hostname":"n1","topics":[]}`), Identified: true, Version: "1.2.1"},
		"beanstalkd":      {Resp: []byte("OK 90\r\n---\ncurrent-jobs-urgent: 0\ncurrent-jobs-ready: 0\nversion: 1.12\n"), Identified: true, Version: "1.12"},
		"alertmanager":    {Resp: []byte(`{"cluster":{"status":"disabled"},"versionInfo":{"branch":"HEAD","buildDate":"20240101","version":"0.26.0"}}`), Identified: true, Version: "0.26.0"},
		"vault":           {Resp: []byte(`{"initialized":true,"sealed":false,"standby":false,"version":"1.15.0","cluster_name":"vault-cluster"}`), Identified: true, Version: "1.15.0"},
		"nomad":           {Resp: []byte(`{"config":{"Region":"global","Version":"1.6.2","Datacenter":"dc1"},"member":{"Name":"n1"}}`), Identified: true, Version: "1.6.2"},
		"argocd":          {Resp: []byte(`{"Version":"v2.8.4","BuildDate":"2024-01-01T00:00:00Z","GitCommit":"abc123"}`), Identified: true, Version: "2.8.4"},
		"portainer":       {Resp: []byte(`{"Status":"up","Version":"2.19.4","InstanceID":"abc"}`), Identified: true, Version: "2.19.4"},
		"sonarqube":       {Resp: []byte(`{"id":"ABC","version":"10.3.0","status":"UP"}`), Identified: true, Version: "10.3.0"},
		"hadoop-namenode": {Resp: []byte(`{"beans":[{"name":"Hadoop:service=NameNode,name=NameNodeInfo","Version":"3.3.6","ClusterId":"cid"}]}`), Identified: true, Version: "3.3.6"},
		"yarn-rm":         {Resp: []byte(`{"clusterInfo":{"id":"cid","startedOn":1,"hadoopVersion":"3.3.6","state":"RUNNING"}}`), Identified: true, Version: "3.3.6"},
	}
}

// TestHostComponentTemplates_ParseAndProbe 全部种子：静态校验 + mock 服务探针行为断言
func TestHostComponentTemplates_ParseAndProbe(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(hostCompTplDir, "vuln-host-comp-*.yaml"))
	if err != nil {
		t.Fatalf("枚举种子目录失败: %v", err)
	}
	if len(files) != 84 {
		t.Fatalf("主机组件模板应 84 份（9 既有 + 28 扩充 + 20 真实服务 + 8 实战补充 + 9 第四批 + 10 第五批），实际 %d", len(files))
	}
	table := hostCompMockTable()
	for _, f := range files {
		base := strings.TrimSuffix(filepath.Base(f), ".yaml")
		ide := strings.TrimPrefix(base, "vuln-host-comp-")
		t.Run(ide, func(t *testing.T) {
			form := loadHostCompTemplate(t, f)
			if form.ScanCategory != "host" {
				t.Fatalf("ScanCategory=%q，应为 host", form.ScanCategory)
			}
			if form.HostProbe == nil {
				t.Fatalf("HostProbe 为空")
			}
			if form.VulnIde != base {
				t.Fatalf("VulnIde=%s 与文件名不一致", form.VulnIde)
			}
			validateHostProbe(t, ide, form.HostProbe)

			exp, ok := table[ide]
			if !ok {
				t.Fatalf("mock 期望表缺少模板 %s（新增模板必须同步补 mock）", ide)
			}
			var out ProbeOutcome
			switch {
			case exp.ZeroStep: // 零步纯读模板：与主机扫描 banner 复用路径同口径
				out = matchProbeAgainstRaw(form.HostProbe, exp.Resp)
			case exp.StepResps != nil:
				port := startMockStepServer(t, exp.StepResps)
				out = probeHostOnce("127.0.0.1", port, form.HostProbe)
			case exp.Resp != nil:
				port := startMockProbeServer(t, exp.Resp)
				out = probeHostOnce("127.0.0.1", port, form.HostProbe)
			default:
				t.Logf("%s: UDP/无响应类模板，跳过 mock 探测（仅静态校验）", ide)
				return
			}
			if !exp.ZeroStep && !out.OK {
				t.Fatalf("连接失败: %s", out.Err)
			}
			if out.Err != "" {
				t.Fatalf("探测报错: %s", out.Err)
			}
			if out.Identified != exp.Identified {
				t.Fatalf("Identified=%v（期望 %v），原始响应: %q", out.Identified, exp.Identified, printablePreview(out.Raw))
			}
			if out.Version != exp.Version {
				t.Fatalf("Version=%q（期望 %q），原始响应: %q", out.Version, exp.Version, printablePreview(out.Raw))
			}
		})
	}
}

// TestHostComponentTemplates_LiveLocalServices 本机真实服务联调（端口开放才断言，未开放跳过）
// 2026-10-25 联调环境实测：MySQL 3306 / PostgreSQL 5432 / RDP 3389 / SMB 445 / HTTP 80 全部识别通过。
func TestHostComponentTemplates_LiveLocalServices(t *testing.T) {
	cases := []struct {
		ide        string
		port       int
		identified bool
	}{
		{"mysql", 3306, true},
		{"pgsql", 5432, true},
		{"rdp", 3389, true},
		{"smb", 445, true},
		{"http", 80, true},
	}
	byIde := map[string]*conf.VulnFormYaml{}
	for _, ide := range []string{"mysql", "pgsql", "rdp", "smb", "http"} {
		form := loadHostCompTemplate(t, filepath.Join(hostCompTplDir, "vuln-host-comp-"+ide+".yaml"))
		byIde[ide] = &form
	}
	for _, c := range cases {
		t.Run(c.ide, func(t *testing.T) {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", itoa(c.port)), 2*time.Second)
			if err != nil {
				t.Skipf("本机 %d 端口未开放，跳过真实服务联调: %v", c.port, err)
			}
			_ = conn.Close()
			out := probeHostOnce("127.0.0.1", c.port, byIde[c.ide].HostProbe)
			t.Logf("真实服务 %s:%d → OK=%v Identified=%v Component=%s Version=%q Raw=%q",
				"127.0.0.1", c.port, out.OK, out.Identified, out.Component, out.Version, printablePreview(out.Raw))
			if !out.OK {
				t.Fatalf("连接失败: %s", out.Err)
			}
			if out.Identified != c.identified {
				t.Fatalf("Identified=%v（期望 %v）", out.Identified, c.identified)
			}
		})
	}
}

// itoa 简单 int → string（避免仅为测试引入 strconv 别名冲突）
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// TestHostVulnRules_MatchAndRange 漏洞级 HostRules 判定（2026-10-26）：
// ① http 模板（5 规则带 Match 产品区分）——Apache 2.4.49 响应只命中 Apache 两条
// 区间规则，nginx/IIS 规则因 Match 不中而跳过、旧版本区间不误报；
// ② redis 模板（无区间未授权规则）——组件识别成功即命中上报。
func TestHostVulnRules_MatchAndRange(t *testing.T) {
	// 捕获 SaveScanVuln 上报（引擎经 conf.Call.SendTcpDataJson 送出）
	var mu sync.Mutex
	var reported []conf.VulnerabilityDetail
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(conn net.Conn, c1, c2, c3, c4, cj string, data any) error {
		if c2 == "SaveScanVuln" {
			if d, ok := data.(conf.VulnerabilityDetail); ok {
				mu.Lock()
				reported = append(reported, d)
				mu.Unlock()
			}
		}
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })

	task := conf.NewWebScanTaskConfig{TaskIde: "t-host-rules-test"}

	// ① http：Apache 2.4.49 → 命中 CVE-2021-41773 与 CVE-2021-42013 两条
	httpTpl := loadHostCompTemplate(t, filepath.Join(hostCompTplDir, "vuln-host-comp-http.yaml"))
	if len(httpTpl.HostRules) != 5 {
		t.Fatalf("http 模板应内置 5 条规则，实际 %d", len(httpTpl.HostRules))
	}
	raw := []byte("HTTP/1.1 403 Forbidden\r\nServer: Apache/2.4.49 (Unix)\r\n\r\n")
	matchHostCveRules(task, httpTpl, "10.0.0.1", 80, "2.4.49", raw, "tcp")
	if n := len(reported); n != 2 {
		t.Fatalf("Apache 2.4.49 应命中 2 条（41773/42013），实际 %d：%v", n, ruleTitles(reported))
	}
	for _, d := range reported {
		if d.CveID != "CVE-2021-41773" && d.CveID != "CVE-2021-42013" {
			t.Fatalf("命中了错误规则：%s", d.CveID)
		}
		if d.Rank != "4" && d.Rank != "3" {
			t.Fatalf("critical/high 应映射 Rank=4/3，实际 %s", d.Rank)
		}
	}

	// nginx 新版本（已修复）→ 不命中（版本区间 + Match 双保险）
	reported = nil
	matchHostCveRules(task, httpTpl, "10.0.0.2", 80, "1.24.0",
		[]byte("HTTP/1.1 200 OK\r\nServer: nginx/1.24.0\r\n\r\n"), "tcp")
	if n := len(reported); n != 0 {
		t.Fatalf("nginx 1.24.0 不应命中任何规则，实际 %d：%v", n, ruleTitles(reported))
	}

	// ② redis：无区间未授权规则——组件识别即命中 1 条
	redisTpl := loadHostCompTemplate(t, filepath.Join(hostCompTplDir, "vuln-host-comp-redis.yaml"))
	reported = nil
	matchHostCveRules(task, redisTpl, "10.0.0.3", 6379, "7.2.4",
		[]byte("redis_version:7.2.4\r\n"), "tcp")
	if n := len(reported); n != 1 {
		t.Fatalf("redis 未授权规则应命中 1 条，实际 %d", n)
	}
	if reported[0].VulnID != "vuln-host-comp-redis" || reported[0].HitPayload != "7.2.4" {
		t.Fatalf("上报字段异常：%+v", reported[0])
	}

	// ③ SMB：当前 vuln-host-comp-smb.yaml 只做组件识别，不再内置 HostRules——
	// SMBv1/MS17-010 由 Go POC（vuln-01a19578-13ff-...）做协议级探测；这里只断言模板可加载。
	smbTpl := loadHostCompTemplate(t, filepath.Join(hostCompTplDir, "vuln-host-comp-smb.yaml"))
	if len(smbTpl.HostRules) != 0 {
		t.Fatalf("smb 模板当前不应内置 HostRules（SMBv1 由 Go POC 负责），实际 %d", len(smbTpl.HostRules))
	}
}

func ruleTitles(ds []conf.VulnerabilityDetail) []string {
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.CveID+" "+d.VulnName)
	}
	return out
}
