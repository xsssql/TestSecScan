package scanFun

// HostScanWeak_test.go —— 第二批弱口令协议客户端单测（2026-10-25）。
// mysql/postgresql/telnet 用本地假服务做真实往返（greeting→应答→OK 的每一步都过真实字节流）；
// ssh 用 x/crypto/ssh 起 in-process 服务端；snmp 用假 UDP 回包验证"任何响应=community 有效"。

import (
	"crypto/ed25519"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// generateTestHostKey 生成 ed25519 SSH 主机密钥（in-process 服务端用）。
func generateTestHostKey() (ssh.Signer, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(priv)
}

func md5SumHex(s string) string      { h := md5.Sum([]byte(s)); return fmt.Sprintf("%x", h) }
func md5SumHexBytes(b []byte) string { h := md5.Sum(b); return fmt.Sprintf("%x", h) }

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("取空闲端口失败: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// TestSSHAuthTryRoundTrip in-process SSH 服务端密码认证往返。
func TestSSHAuthTryRoundTrip(t *testing.T) {
	port := freePort(t)
	cfg := &ssh.ServerConfig{
		NoClientAuth: false,
		PasswordCallback: func(conn ssh.ConnMetadata, pwd []byte) (*ssh.Permissions, error) {
			if conn.User() == "root" && string(pwd) == "toor" {
				return &ssh.Permissions{}, nil
			}
			return nil, fmt.Errorf("auth failed")
		},
	}
	// 动态自签主机密钥
	key, err := generateTestHostKey()
	if err != nil {
		t.Skipf("生成测试主机密钥失败（跳过，不影响其余用例）: %v", err)
	}
	cfg.AddHostKey(key)

	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer listener.Close()
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				sconn, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for range chans { // 不接受会话通道，认证成功即足够
				}
				_ = sconn.Close()
			}(c)
		}
	}()

	timeout := 3 * time.Second
	if !sshAuthTry("127.0.0.1", port, "root", "toor", timeout) {
		t.Fatalf("正确凭据应认证成功")
	}
	if sshAuthTry("127.0.0.1", port, "root", "wrong", timeout) {
		t.Fatalf("错误凭据不应成功")
	}
	if sshAuthTry("127.0.0.1", port, "admin", "toor", timeout) {
		t.Fatalf("错误用户不应成功")
	}
}

// TestMySQLAuthTryRoundTrip 假 MySQL 服务往返：greeting（native_password）→ 读应答验证 → OK/ERR。
func TestMySQLAuthTryRoundTrip(t *testing.T) {
	salt := []byte("12345678901234567890")[:20]
	port := freePort(t)
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer listener.Close()

	type round struct {
		user, pass string
		ok         bool
	}
	rounds := []round{{"root", "P@ss", true}, {"root", "bad", false}}
	ri := 0

	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := rounds[ri]
				ri++
				// greeting: ver(1) "5.7.28\0" connid(4) salt1(8) 0 cap(2) charset(1)
				// status(2) caphi(2) pllen(1) 保留(10) salt2(12) 0 plugin\0
				greet := []byte{10}
				greet = append(greet, []byte("5.7.28\x00")...)
				greet = append(greet, 1, 0, 0, 0)
				greet = append(greet, salt[:8]...)
				greet = append(greet, 0)
				greet = append(greet, 0xff, 0xc7) // capabilities
				greet = append(greet, 0x21)
				greet = append(greet, 2, 0)
				greet = append(greet, 0x0f, 0x80) // cap high（含 PLUGIN_AUTH）
				greet = append(greet, 21)
				greet = append(greet, make([]byte, 10)...)
				greet = append(greet, salt[8:20]...)
				greet = append(greet, 0)
				greet = append(greet, []byte("mysql_native_password\x00")...)
				_ = mysqlWritePacket(c, 0, greet)

				pkt, err := mysqlReadPacket(c, 3*time.Second)
				if err != nil {
					return
				}
				// 解 HandshakeResponse41 验证 auth 值
				user := extractHandshakeUser(pkt)
				auth := extractHandshakeAuth(pkt)
				want := mysqlNativePassword(r.pass, salt)
				match := user == r.user && len(auth) == 20 && string(auth) == string(want)
				if match && r.ok {
					_ = mysqlWritePacket(c, 2, []byte{0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00}) // OK
				} else {
					// ERR 包：0xff + 错误码小端 1045（0x0415）+ SQLSTATE 标记 + 文案
					_ = mysqlWritePacket(c, 2, append([]byte{0xff, 0x15, 0x04, 0x23, 0x28, 0x30, 0x30, 0x30, 0x30}, []byte("Access denied")...))
				}
			}(c)
		}
	}()

	timeout := 3 * time.Second
	if !mysqlAuthTry("127.0.0.1", port, "root", "P@ss", timeout) {
		t.Fatalf("正确凭据应认证成功")
	}
	if mysqlAuthTry("127.0.0.1", port, "root", "bad", timeout) {
		t.Fatalf("错误凭据不应成功")
	}
}

// extractHandshakeUser 从 HandshakeResponse41 抽用户名（cap4+maxpkt4+charset1+保留23 之后）。
func extractHandshakeUser(pkt []byte) string {
	i := 4 + 4 + 1 + 23
	if i >= len(pkt) {
		return ""
	}
	for j := i; j < len(pkt); j++ {
		if pkt[j] == 0 {
			return string(pkt[i:j])
		}
	}
	return ""
}

// extractHandshakeAuth 抽 auth 应答（user\0 后 1 字节长度 + 数据）。
func extractHandshakeAuth(pkt []byte) []byte {
	i := 4 + 4 + 1 + 23
	for j := i; j < len(pkt); j++ {
		if pkt[j] == 0 {
			p := j + 1
			if p >= len(pkt) {
				return nil
			}
			n := int(pkt[p])
			if p+1+n > len(pkt) {
				return pkt[p+1:]
			}
			return pkt[p+1 : p+1+n]
		}
	}
	return nil
}

// TestPgAuthTryRoundTrip 假 PostgreSQL 服务往返：Startup → md5 challenge → 校验 → ReadyForQuery。
func TestPgAuthTryRoundTrip(t *testing.T) {
	salt := []byte{0xaa, 0xbb, 0xcc, 0xdd}
	port := freePort(t)
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer listener.Close()

	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				// StartupMessage 无消息类型字节（len(4) + protocol(4) + params），
				// 不能走 pgRead——单独读长度头 + 体
				lenHead := make([]byte, 4)
				if _, err := ioReadFull(c, lenHead); err != nil {
					return
				}
				n := int(binary.BigEndian.Uint32(lenHead)) - 4
				if n < 0 || n > 4096 {
					return
				}
				body := make([]byte, n)
				if _, err := ioReadFull(c, body); err != nil {
					return
				}
				if len(body) < 4 || binary.BigEndian.Uint32(body[:4]) != 196608 {
					return // 不是 StartupMessage
				}
				// md5 challenge：'R' + len(12) + code(5) + salt(4)
				challenge := make([]byte, 13)
				challenge[0] = 'R'
				binary.BigEndian.PutUint32(challenge[1:5], 12)
				binary.BigEndian.PutUint32(challenge[5:9], 5)
				copy(challenge[9:13], salt)
				if _, err := c.Write(challenge); err != nil {
					return
				}
				typ, body, err := pgRead(c, 3*time.Second)
				if err != nil || typ != 'p' || len(body) < 3+32 {
					return
				}
				want := "md5" + pgMD5Pass("postgres", "secret", salt)
				if string(body[:len(body)-1]) == want { // 去掉结尾 \0
					// AuthenticationOk + ReadyForQuery（帧已含类型字节，直接写）
					okMsg := make([]byte, 9)
					okMsg[0] = 'R'
					binary.BigEndian.PutUint32(okMsg[1:5], 8)
					_, _ = c.Write(okMsg)
					_, _ = c.Write([]byte{'Z', 0, 0, 0, 5, 'I'})
				} else {
					_, _ = c.Write([]byte{'E', 0, 0, 0, 20, 'F', 'A', 'T', 'A', 'L', 0, 'x', 0, 0, 0, 0, 0, 0, 0})
				}
			}(c)
		}
	}()

	timeout := 3 * time.Second
	if !pgAuthTry("127.0.0.1", port, "postgres", "secret", timeout) {
		t.Fatalf("正确凭据应认证成功")
	}
	if pgAuthTry("127.0.0.1", port, "postgres", "wrong", timeout) {
		t.Fatalf("错误凭据不应成功")
	}
}

// TestTelnetAuthTryRoundTrip 假 telnet 服务脚本化交互。
func TestTelnetAuthTryRoundTrip(t *testing.T) {
	port := freePort(t)
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	defer listener.Close()

	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("Welcome\r\nlogin: "))
				buf := make([]byte, 128)
				n, _ := c.Read(buf)
				user := string(buf[:n])
				_, _ = c.Write([]byte("Password: "))
				n, _ = c.Read(buf)
				pass := string(buf[:n])
				if user == "admin\r\n" && pass == "123456\r\n" {
					_, _ = c.Write([]byte("Last login: today\r\n# "))
				} else {
					_, _ = c.Write([]byte("Login incorrect\r\n"))
				}
			}(c)
		}
	}()

	timeout := 3 * time.Second
	if !telnetAuthTry("127.0.0.1", port, "admin", "123456", timeout) {
		t.Fatalf("正确凭据应登录成功")
	}
	if telnetAuthTry("127.0.0.1", port, "admin", "bad", timeout) {
		t.Fatalf("错误凭据不应成功")
	}
}

// TestSNMPCommunityTry 假 UDP 服务：community 匹配回响应，否则静默（模拟真机行为）。
func TestSNMPCommunityTry(t *testing.T) {
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("监听 UDP 失败: %v", err)
	}
	defer udp.Close()
	port := udp.LocalAddr().(*net.UDPAddr).Port

	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := udp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			// 解 community：报文里 "public"/"private" 字面量判断（测试简化）
			pkt := string(buf[:n])
			if stringsContains(pkt, "private") {
				_, _ = udp.WriteToUDP([]byte{0x30, 0x03, 0x02, 0x01, 0x00}, addr) // 任意响应
			}
			// community 错误：静默丢弃（真机主流行为）
		}
	}()

	timeout := time.Second
	if !snmpCommunityTry("127.0.0.1", port, "private", timeout) {
		t.Fatalf("正确 community 应收到响应")
	}
	if snmpCommunityTry("127.0.0.1", port, "public", timeout) {
		t.Fatalf("错误 community 不应有响应")
	}
}

func stringsContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestBuildSnmpV2cGet 报文结构：BER 序列化后 community 与 OID 字面量可定位。
func TestBuildSnmpV2cGet(t *testing.T) {
	pkt := buildSnmpV2cGet("public")
	if len(pkt) < 30 || pkt[0] != 0x30 {
		t.Fatalf("应为 SEQUENCE 包头，实际 % x", pkt[:4])
	}
	if !stringsContains(string(pkt), "public") {
		t.Fatalf("community 未编入报文: % x", pkt)
	}
	// sysDescr.0 OID 1.3.6.1.2.1.1.1.0（1.3 编码为 0x2b）
	oid := []byte{0x2b, 6, 1, 2, 1, 1, 1, 0}
	found := false
	for i := 0; i+len(oid) <= len(pkt); i++ {
		if string(pkt[i:i+len(oid)]) == string(oid) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("sysDescr.0 OID 未编入报文")
	}
}

// TestPgMD5Pass 公式自洽：'md5' + hex(md5(hex(md5(pwd+user)) + salt))。
func TestPgMD5Pass(t *testing.T) {
	got := pgMD5Pass("u", "p", []byte{1, 2, 3, 4})
	if len(got) != 32 {
		t.Fatalf("md5 hex 应 32 字符，实际 %d", len(got))
	}
	// 与手工串联重算一致
	inner := md5SumHex("pu")
	if got != md5SumHexBytes(append([]byte(inner), 1, 2, 3, 4)) {
		t.Fatalf("公式不一致: %s", got)
	}
}
