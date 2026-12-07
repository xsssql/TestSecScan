package scanVuln

// serviceUnauth_test.go 服务未授权访问「协议级」检测器护栏（2026-10-14，见 serviceUnauth.go）
//
// 每个用例都在本地起一个**假的协议服务**（net.Listen 随机端口），把检测器指向它，
// 断言"无认证时命中 / 有认证时不命中"。为什么必须这样测：
//   - 这类检测器不报错、只在握手细节上出错 —— 端口写错、判据取错一个字节，
//     表现是**永远不命中**（静默漏报），线上极难发现；
//   - 反向用例（服务要求认证时**不得**命中）同样重要：误报会让用户把正常服务当漏洞。
//
// 端口覆盖走模版专项规则 `port`（生产里用户在模版里改），测试用它把探针引到假服务上。

import (
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// newServiceScanner 构造一个只做协议探测的 Scanner：目标主机=127.0.0.1，端口由 SpecialRules 覆盖。
func newServiceScanner(t *testing.T, port int) *Scanner {
	t.Helper()
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	// 用一个本地 http 服务当"任务数据包来源"，baseHost 会解析成 127.0.0.1:<port>
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	t.Cleanup(srv.Close)

	sc, err := NewScanner(ScannerOption{
		VulnForm:  &conf.VulnFormYaml{VulnIde: "vuln-svc-test", Name: "服务未授权测试", Enabled: true, PrivilegeVuln: 1},
		Flow:      &conf.HttpCapturedFlow{URL: srv.URL + "/", Method: "GET"},
		TaskIde:   "svc-test",
		UUID:      "uuid-svc-test",
		Timeout:   5,
		HookRules: hookRules,
		SpecialRules: []conf.SpecialRule{
			{"port": strconv.Itoa(port), "describe": "测试用端口"},
		},
		SilentReport: true,
	})
	if err != nil {
		t.Fatalf("创建扫描器失败: %v", err)
	}
	return sc
}

// startTCPServer 起一个假 TCP 服务：每个连接交给 handler 处理（handler 内自行读写）。
func startTCPServer(t *testing.T, handler func(conn net.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起测试服务失败: %v", err)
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
				handler(c)
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func readLineFrom(conn net.Conn) string {
	buf := make([]byte, 0, 256)
	tmp := make([]byte, 1)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for len(buf) < 256 {
		n, err := conn.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[0])
			if tmp[0] == '\n' {
				break
			}
		}
		if err != nil {
			break
		}
	}
	return string(buf)
}

// TestServiceFTPAnonymous FTP：匿名登录成功（230）必须命中；拒绝（530）不得命中。
func TestServiceFTPAnonymous(t *testing.T) {
	allow := startTCPServer(t, func(c net.Conn) {
		_, _ = c.Write([]byte("220 (vsFTPd 3.0.3)\r\n"))
		_ = readLineFrom(c) // USER
		_, _ = c.Write([]byte("331 Please specify the password.\r\n"))
		_ = readLineFrom(c) // PASS
		_, _ = c.Write([]byte("230 Login successful.\r\n"))
	})
	if _, found := newServiceScanner(t, allow).ftpServiceScan(); !found {
		t.Fatal("匿名登录成功（230）应判定为未授权访问")
	}

	deny := startTCPServer(t, func(c net.Conn) {
		_, _ = c.Write([]byte("220 (vsFTPd 3.0.3)\r\n"))
		_ = readLineFrom(c)
		_, _ = c.Write([]byte("331 Please specify the password.\r\n"))
		_ = readLineFrom(c)
		_, _ = c.Write([]byte("530 Login incorrect.\r\n"))
	})
	if _, found := newServiceScanner(t, deny).ftpServiceScan(); found {
		t.Fatal("匿名被拒（530）不得判为未授权访问（误报）")
	}
}

// TestServiceRedisUnAuth Redis：无认证 +PONG 命中；-NOAUTH 不得命中。
func TestServiceRedisUnAuth(t *testing.T) {
	open := startTCPServer(t, func(c net.Conn) {
		_ = readLineFrom(c) // PING
		_, _ = c.Write([]byte("+PONG\r\n"))
		_ = readLineFrom(c) // INFO server
		_, _ = c.Write([]byte("# Server\r\nredis_version:7.0.5\r\nos:Linux\r\n"))
	})
	sc := newServiceScanner(t, open)
	if _, found := sc.redisServiceScan(); !found {
		t.Fatal("Redis 无认证（+PONG）应判定为未授权访问")
	}
	if !strings.Contains(strings.Join(sc.privHitKeywords, ","), "redis_version") {
		t.Fatalf("命中证据里应含 redis_version（版本旁证），实际 %v", sc.privHitKeywords)
	}

	locked := startTCPServer(t, func(c net.Conn) {
		_ = readLineFrom(c)
		_, _ = c.Write([]byte("-NOAUTH Authentication required.\r\n"))
	})
	if _, found := newServiceScanner(t, locked).redisServiceScan(); found {
		t.Fatal("Redis 要求认证（-NOAUTH）不得判为未授权访问（误报）")
	}
}

// TestServiceMemcachedStats Memcached：stats 返回 STAT 行即命中。
func TestServiceMemcachedStats(t *testing.T) {
	port := startTCPServer(t, func(c net.Conn) {
		_ = readLineFrom(c) // stats
		_, _ = c.Write([]byte("STAT pid 1234\r\nSTAT version 1.6.17\r\nSTAT uptime 999\r\nEND\r\n"))
		_ = readLineFrom(c) // version
		_, _ = c.Write([]byte("VERSION 1.6.17\r\n"))
	})
	if _, found := newServiceScanner(t, port).memcachedServiceScan(); !found {
		t.Fatal("Memcached stats 无认证可读应判定为未授权访问")
	}
}

// TestServiceZooKeeperFourLetterWord ZooKeeper：ruok→imok 命中。
func TestServiceZooKeeperFourLetterWord(t *testing.T) {
	port := startTCPServer(t, func(c net.Conn) {
		_ = readLineFrom(c) // ruok（无换行，读超时后按已读内容处理）
		_, _ = c.Write([]byte("imok"))
		time.Sleep(50 * time.Millisecond)
		_, _ = c.Write([]byte("Zookeeper version: 3.6.3--1, built on 03/30/2022\r\nMode: standalone\r\n"))
	})
	if _, found := newServiceScanner(t, port).zookeeperServiceScan(); !found {
		t.Fatal("ZooKeeper 四字命令可用（imok）应判定为未授权访问")
	}
}

// TestServiceVNCNoAuth VNC：安全类型含 1=None 命中；只给 2=VNC Auth 不得命中。
func TestServiceVNCNoAuth(t *testing.T) {
	none := startTCPServer(t, func(c net.Conn) {
		_, _ = c.Write([]byte("RFB 003.008\n"))
		buf := make([]byte, 12)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, _ = c.Read(buf)
		_, _ = c.Write([]byte{1, 1}) // 1 种安全类型 = None
	})
	if _, found := newServiceScanner(t, none).vncServiceScan(); !found {
		t.Fatal("VNC 安全类型为 None(1) 应判定为未授权访问")
	}

	auth := startTCPServer(t, func(c net.Conn) {
		_, _ = c.Write([]byte("RFB 003.008\n"))
		buf := make([]byte, 12)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, _ = c.Read(buf)
		_, _ = c.Write([]byte{1, 2}) // 1 种安全类型 = VNC Authentication
	})
	if _, found := newServiceScanner(t, auth).vncServiceScan(); found {
		t.Fatal("VNC 要求密码认证（类型 2）不得判为未授权访问（误报）")
	}
}

// TestServiceMongoNoAuth MongoDB：isMaster 免认证返回命中；返回 unauthorized 不得命中。
func TestServiceMongoNoAuth(t *testing.T) {
	reply := func(c net.Conn, extra string) {
		buf := make([]byte, 1024)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		_, _ = c.Read(buf)
		var doc []byte
		doc = append(doc, 0x10)
		doc = append(doc, []byte("ismaster\x00")...)
		v := make([]byte, 4)
		binary.LittleEndian.PutUint32(v, 1)
		doc = append(doc, v...)
		doc = append(doc, 0x10)
		doc = append(doc, []byte("maxBsonObjectSize\x00")...)
		v2 := make([]byte, 4)
		binary.LittleEndian.PutUint32(v2, 16777216)
		doc = append(doc, v2...)
		doc = append(doc, []byte(extra)...)
		doc = append(doc, 0x00)
		out := make([]byte, 0, len(doc)+8)
		ln := make([]byte, 4)
		binary.LittleEndian.PutUint32(ln, uint32(len(doc)+4))
		out = append(out, ln...)
		out = append(out, doc...)
		_, _ = c.Write(out)
	}
	open := startTCPServer(t, func(c net.Conn) { reply(c, "ok\x00\x01") })
	sc := newServiceScanner(t, open)
	if _, found := sc.mongodbServiceScan(); !found {
		t.Fatal("MongoDB isMaster 免认证返回应判定为未授权访问")
	}

	locked := startTCPServer(t, func(c net.Conn) { reply(c, "unauthorized\x00") })
	if _, found := newServiceScanner(t, locked).mongodbServiceScan(); found {
		t.Fatal("MongoDB 返回 unauthorized 不得判为未授权访问（误报）")
	}
}

// TestServiceCassandraNoAuth Cassandra：STARTUP→READY 命中；→AUTHENTICATE 不得命中。
func TestServiceCassandraNoAuth(t *testing.T) {
	serve := func(c net.Conn, startupOpcode byte) {
		buf := make([]byte, 256)
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, _ := c.Read(buf) // OPTIONS
		if n < 9 {
			return
		}
		ver := buf[0] & 0x7F
		_, _ = c.Write(cqlFrame(ver, 0x06, nil)) // SUPPORTED
		_, _ = c.Read(buf)                       // STARTUP
		_, _ = c.Write(cqlFrame(ver, startupOpcode, nil))
	}
	ready := startTCPServer(t, func(c net.Conn) { serve(c, 0x02) })
	if _, found := newServiceScanner(t, ready).cassandraServiceScan(); !found {
		t.Fatal("Cassandra STARTUP→READY 应判定为未授权访问")
	}

	auth := startTCPServer(t, func(c net.Conn) { serve(c, 0x03) })
	if _, found := newServiceScanner(t, auth).cassandraServiceScan(); found {
		t.Fatal("Cassandra 返回 AUTHENTICATE 不得判为未授权访问（误报）")
	}
}

// TestServiceTFTPRead TFTP：RRQ 拿到 DATA 命中（只读探测）；只回"文件不存在"不得命中。
func TestServiceTFTPRead(t *testing.T) {
	udpListen := func(t *testing.T, data []byte, withData bool) int {
		t.Helper()
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("起 UDP 测试服务失败: %v", err)
		}
		t.Cleanup(func() { _ = pc.Close() })
		go func() {
			buf := make([]byte, 1024)
			for {
				_, addr, err := pc.ReadFrom(buf)
				if err != nil {
					return
				}
				if withData {
					pkt := make([]byte, 0, 4+len(data))
					pkt = append(pkt, 0x00, 0x03) // DATA
					pkt = append(pkt, 0x00, 0x01) // block 1
					pkt = append(pkt, data...)
					_, _ = pc.WriteTo(pkt, addr)
					continue
				}
				// ERROR 1 = 文件不存在
				_, _ = pc.WriteTo([]byte{0x00, 0x05, 0x00, 0x01, 'x', 0x00}, addr)
			}
		}()
		return pc.LocalAddr().(*net.UDPAddr).Port
	}

	open := udpListen(t, []byte("default menu.c32\n"), true)
	if _, found := newServiceScanner(t, open).tftpServiceScan(); !found {
		t.Fatal("TFTP 可未授权读取文件（DATA）应判定为未授权访问")
	}

	closed := udpListen(t, nil, false)
	if _, found := newServiceScanner(t, closed).tftpServiceScan(); found {
		t.Fatal("TFTP 只回'文件不存在'不得判为未授权访问（误报）")
	}
}
