package scanFun

// ============================================================================
// HostScanWeak.go —— 主机扫描弱口令协议客户端（2026-10-25 第二批）
// ============================================================================
// 在第一批 redis/ftp/httpbasic（HostScan.go）之上补 5 个高频服务，全部纯 Go（CGO_ENABLED=0）：
//   ssh        22     x/crypto/ssh 客户端 Password 认证（依赖已在 go.mod）
//   mysql      3306   手写 Handshake v10：mysql_native_password 与 caching_sha2_password 的
//                     fast-auth 应答（XOR 掩码），OK 包=成功；AuthSwitch 按新盐重算一次
//   postgresql 5432   StartupMessage → AuthenticationMD5Password(md5(md5(pwd+user)+salt))；
//                     SASL/SCRAM（PG10+ 默认）不支持，静默失败
//   telnet     23     交互式脚本：等 login:/user: 发用户名，等 assword 发密码，
//                     响应含 shell 提示符特征（#/$/>）即成功
//   snmp       161    UDP SNMPv2c GET sysDescr.0——任何响应（含 noSuchName）都证明 community
//                     有效；弱团体字走密码字典（用户名字典对 snmp 无意义）
//mongodb/memcached/mssql/smb 协议成本高（SCRAM-SHA/二进制 SASL/TDS/NTLM），仍由内置未授权探测覆盖。
// ============================================================================

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// ── ssh ─────────────────────────────────────────────────────────────────────

// sshAuthTry SSH 密码认证尝试（x/crypto/ssh 客户端）。
// Dial 成功即密码正确（认证失败会以 ssh.AuthFailureError / "unable to authenticate" 报错）。
func sshAuthTry(host string, port int, user, pass string, timeout time.Duration) bool {
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(pass)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 弱口令探测不校验主机指纹
		Timeout:         timeout,
	}
	cli, err := ssh.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), cfg)
	if err != nil {
		return false
	}
	_ = cli.Close()
	return true
}

// ── mysql ───────────────────────────────────────────────────────────────────

// mysqlReadPacket 读一个 MySQL 协议包（4 字节头：3 长度 + 1 序号）。
func mysqlReadPacket(conn net.Conn, timeout time.Duration) ([]byte, error) {
	_ = conn.SetDeadline(time.Now().Add(timeout))
	head := make([]byte, 4)
	if _, err := ioReadFull(conn, head); err != nil {
		return nil, err
	}
	n := int(head[0]) | int(head[1])<<8 | int(head[2])<<16
	if n <= 0 || n > 1<<20 {
		return nil, fmt.Errorf("mysql 包长异常 %d", n)
	}
	body := make([]byte, n)
	if _, err := ioReadFull(conn, body); err != nil {
		return nil, err
	}
	return body, nil
}

// mysqlWritePacket 写一个 MySQL 协号包（seq 指定序号）。
func mysqlWritePacket(conn net.Conn, seq byte, body []byte) error {
	head := []byte{byte(len(body)), byte(len(body) >> 8), byte(len(body) >> 16), seq}
	if _, err := conn.Write(append(head, body...)); err != nil {
		return err
	}
	return nil
}

func ioReadFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// mysqlNativePassword mysql_native_password 应答：SHA1(pwd) XOR SHA1(salt + SHA1(SHA1(pwd)))
func mysqlNativePassword(pwd string, salt []byte) []byte {
	h1 := sha1.Sum([]byte(pwd))
	h2 := sha1.Sum(h1[:])
	hs := sha1.New()
	hs.Write(salt)
	hs.Write(h2[:])
	mask := hs.Sum(nil)
	out := make([]byte, 20)
	for i := range out {
		out[i] = h1[i] ^ mask[i]
	}
	return out
}

// mysqlCachingSha2Fast caching_sha2_password fast-auth 应答：XOR(SHA256(pwd), SHA256(SHA256(SHA256(pwd))+salt))
// （完整认证需 TLS/明文 RSA 通道，fast path 够判定"密码正确时服务器会回 fast-auth-success → OK"）
func mysqlCachingSha2Fast(pwd string, salt []byte) []byte {
	h1 := sha256.Sum256([]byte(pwd))
	h2 := sha256.Sum256(h1[:])
	hs := sha256.New()
	hs.Write(h2[:])
	hs.Write(salt)
	mask := hs.Sum(nil)
	out := make([]byte, 32)
	for i := range out {
		out[i] = h1[i] ^ mask[i]
	}
	return out
}

// mysqlAuthTry MySQL 密码认证尝试（Handshake v10；native/caching-sha2 fast path）。
func mysqlAuthTry(host string, port int, user, pass string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	greet, err := mysqlReadPacket(conn, timeout)
	if err != nil || len(greet) < 2 || greet[0] != 10 {
		return false // 不是 Handshake v10（可能是老协议/代理）
	}
	salt, plugin := parseMysqlGreeting(greet)
	if len(salt) < 20 {
		return false
	}
	_ = plugin // 首 packet 的 plugin 名可能被 AuthSwitch 覆盖，认证循环里动态处理

	caps := uint32(1<<9 | 1<<3 | 1) // CLIENT_PROTOCOL_41 | CLIENT_SECURE_CONNECTION | CLIENT_LONG_PASSWORD
	auth := mysqlNativePassword(pass, salt[:20])
	if plugin == "caching_sha2_password" {
		auth = mysqlCachingSha2Fast(pass, salt[:20])
	}
	resp := buildMysqlHandshake41(user, auth, caps)
	if err := mysqlWritePacket(conn, 1, resp); err != nil {
		return false
	}
	return mysqlAuthLoop(conn, pass, salt, timeout)
}

// mysqlAuthLoop 认证应答循环：OK=成功；AuthSwitchRequest 换插件/换盐重算；其余失败。
func mysqlAuthLoop(conn net.Conn, pass string, salt []byte, timeout time.Duration) bool {
	for i := 0; i < 4; i++ {
		pkt, err := mysqlReadPacket(conn, timeout)
		if err != nil || len(pkt) == 0 {
			return false
		}
		switch pkt[0] {
		case 0x00: // OK
			return true
		case 0xff: // ERR
			return false
		case 0x01: // AuthMoreData：caching_sha2 fast-auth-success=0x01 0x03（下一包 OK）；0x04=要求完整认证（放弃）
			if len(pkt) >= 2 && pkt[1] == 0x03 {
				continue
			}
			return false
		case 0xfe: // AuthSwitchRequest：plugin\0 + 新盐，按新插件重算应答
			if len(pkt) < 2 {
				return false
			}
			nul := strings.IndexByte(string(pkt[1:]), 0)
			if nul < 0 || 1+nul+1 >= len(pkt) {
				continue // AuthMoreData 形态，读下一包
			}
			newPlugin := string(pkt[1 : 1+nul])
			newSalt := trimSalt(pkt[1+nul+1:])
			var auth []byte
			switch newPlugin {
			case "caching_sha2_password":
				auth = mysqlCachingSha2Fast(pass, newSalt)
			case "mysql_native_password", "":
				auth = mysqlNativePassword(pass, newSalt)
			case "mysql_clear_password":
				auth = append([]byte(pass), 0)
			default:
				return false
			}
			if err := mysqlWritePacket(conn, byte(i+2), auth); err != nil {
				return false
			}
		}
	}
	return false
}

// trimSalt MySQL 盐固定 20 字节（native）/32（caching_sha2），按插件补齐/截取。
func trimSalt(s []byte) []byte {
	if len(s) >= 32 {
		return s[:32]
	}
	if len(s) >= 20 {
		return s[:20]
	}
	return s
}

// parseMysqlGreeting 从 Handshake v10 抽 salt（salt1(8)+salt2(<=12) 拼接）与 auth plugin 名。
func parseMysqlGreeting(greet []byte) (salt []byte, plugin string) {
	p := 1 // 跳过协议版本
	vEnd := strings.IndexByte(string(greet[p:]), 0)
	if vEnd < 0 {
		return nil, ""
	}
	p += vEnd + 1
	p += 4 // connection id
	if p+8 > len(greet) {
		return nil, ""
	}
	salt1 := greet[p : p+8]
	p += 8 + 1                  // filler 0
	p += 2 + 1 + 2 + 2 + 1 + 10 // cap(2)+charset(1)+status(2)+capHi(2)+authPlLen(1)+保留(10)
	k := p
	for k < len(greet) && greet[k] != 0 && k-p < 13 {
		k++
	}
	salt = append(salt, salt1...)
	salt = append(salt, greet[p:k]...)
	if k < len(greet) && greet[k] == 0 {
		k++
	}
	if k < len(greet) {
		pEnd := strings.IndexByte(string(greet[k:]), 0)
		if pEnd > 0 {
			plugin = string(greet[k : k+pEnd])
		}
	}
	return salt, plugin
}

// buildMysqlHandshake41 HandshakeResponse41：cap(4) + maxpkt(4) + charset(1) + 保留(23) +
// user\0 + len(auth)(1) + auth
func buildMysqlHandshake41(user string, auth []byte, caps uint32) []byte {
	buf := make([]byte, 0, 36+len(user)+len(auth))
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], caps)
	buf = append(buf, b[:]...)
	binary.LittleEndian.PutUint32(b[:], 1<<24) // max packet 16MB
	buf = append(buf, b[:]...)
	buf = append(buf, 0x21) // charset utf8_general_ci
	buf = append(buf, make([]byte, 23)...)
	buf = append(buf, user...)
	buf = append(buf, 0)
	buf = append(buf, byte(len(auth)))
	buf = append(buf, auth...)
	return buf
}

// ── postgresql ──────────────────────────────────────────────────────────────

// pgAuthTry PostgreSQL 密码认证尝试（仅 md5 challenge；SCRAM 静默放弃）。
func pgAuthTry(host string, port int, user, pass string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	// StartupMessage：len(4) + protocol(196608) + "user\0<user>\0database\0postgres\0\0"
	// （唯一无类型字节的消息；其余常规消息由 pgWriteMsg 写为 type+len+body）
	var msg []byte
	msg = append(msg, []byte{0, 3, 0, 0}...)
	msg = append(msg, []byte("user\x00")...)
	msg = append(msg, []byte(user)...)
	msg = append(msg, 0)
	msg = append(msg, []byte("database\x00postgres\x00")...)
	msg = append(msg, 0)
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(msg)+4))
	if _, err := conn.Write(append(head[:], msg...)); err != nil {
		return false
	}
	for i := 0; i < 4; i++ {
		typ, body, err := pgRead(conn, timeout)
		if err != nil {
			return false
		}
		switch typ {
		case 'R': // AuthenticationRequest
			if len(body) < 4 {
				return false
			}
			kind := binary.BigEndian.Uint32(body[:4])
			switch kind {
			case 0: // AuthenticationOk
				continue
			case 3, 5: // cleartext / md5
				var pw []byte
				if kind == 3 {
					pw = append([]byte(pass), 0)
				} else {
					if len(body) < 8 {
						return false
					}
					salt := body[4:8]
					pw = append([]byte("md5"), []byte(pgMD5Pass(user, pass, salt))...)
					pw = append(pw, 0)
				}
				if err := pgWriteMsg(conn, 'p', pw); err != nil {
					return false
				}
			default: // SASL(SCRAM)/GSS 等：不支持
				return false
			}
		case 'E': // ErrorResponse
			return false
		case 'Z': // ReadyForQuery（认证通过）
			return true
		}
	}
	return false
}

// pgMD5Pass postgres md5 口令：'md5' + hex(md5(hex(md5(pwd+user)) + salt))
func pgMD5Pass(user, pass string, salt []byte) string {
	inner := md5.Sum([]byte(pass + user))
	outer := md5.Sum(append([]byte(fmt.Sprintf("%x", inner)), salt...))
	return fmt.Sprintf("%x", outer)
}

// pgWriteMsg 写常规前端消息：type(1) + len(4, 含自身) + body。
func pgWriteMsg(conn net.Conn, typ byte, body []byte) error {
	frame := make([]byte, 5, 5+len(body))
	frame[0] = typ
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(body)+4))
	frame = append(frame, body...)
	_, err := conn.Write(frame)
	return err
}

func pgRead(conn net.Conn, timeout time.Duration) (byte, []byte, error) {
	_ = conn.SetDeadline(time.Now().Add(timeout))
	head := make([]byte, 5)
	if _, err := ioReadFull(conn, head); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint32(head[1:5])) - 4
	if n < 0 || n > 1<<20 {
		return 0, nil, fmt.Errorf("pg 包长异常 %d", n)
	}
	body := make([]byte, n)
	if _, err := ioReadFull(conn, body); err != nil {
		return 0, nil, err
	}
	return head[0], body, nil
}

// ── telnet ──────────────────────────────────────────────────────────────────

// telnetAuthTry telnet 交互登录尝试：等 login 提示→用户名→等密码提示→密码→判 shell 提示符。
func telnetAuthTry(host string, port int, user, pass string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()

	readUntil := func(markers []string) string {
		_ = conn.SetDeadline(time.Now().Add(timeout))
		buf := make([]byte, 0, 256)
		chunk := make([]byte, 256)
		for { // 超时由 SetDeadline 保证（Read 返回 err 退出）
			n, err := conn.Read(chunk)
			if n > 0 {
				buf = append(buf, chunk[:n]...)
				low := strings.ToLower(string(buf))
				for _, m := range markers {
					if strings.Contains(low, m) {
						return string(buf)
					}
				}
			}
			if err != nil {
				return string(buf)
			}
		}
	}

	readUntil([]string{"login:", "user:", "account:"}) // 等 login 提示
	_, _ = conn.Write([]byte(user + "\r\n"))           //nolint:errcheck
	out := readUntil([]string{"assword"})              // 等 password 提示
	if !strings.Contains(strings.ToLower(out), "assword") {
		return false
	}
	_, _ = conn.Write([]byte(pass + "\r\n")) //nolint:errcheck
	resp := readUntil([]string{"#", "$", ">", "last login", "incorrect", "failed", "invalid"})
	low := strings.ToLower(resp)
	if strings.Contains(low, "incorrect") || strings.Contains(low, "failed") || strings.Contains(low, "invalid") {
		return false
	}
	for _, okMark := range []string{"#", "$", ">", "last login"} {
		if strings.Contains(low, okMark) {
			return true
		}
	}
	return false
}

// ── snmp ────────────────────────────────────────────────────────────────────

// snmpCommunityTry SNMPv2c GET(sysDescr.0)——收到任何响应即 community 有效（含 noSuchName）。
// UDP 无连接：超时无响应视为失败（community 错多数设备静默丢弃）。
func snmpCommunityTry(host string, port int, community string, timeout time.Duration) bool {
	pkt := buildSnmpV2cGet(community)
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := net.DialTimeout("udp", addr, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(pkt); err != nil {
		return false
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil || n <= 0 {
		return false
	}
	return true
}

// buildSnmpV2cGet 构造 SNMPv2c GET 报文（community + sysDescr.0，request id=1）。
// BER 手工编码：SEQUENCE{ INTEGER version(1=v2c) OCTET STRING community
//
//	GetRequest PDU{ INTEGER reqid(1) INTEGER error(0) INTEGER error-index(0)
//	  VARBINDLIST{ VARBIND{ OID 1.3.6.1.2.1.1.1.0 NULL } } } }
func buildSnmpV2cGet(community string) []byte {
	oid := []byte{0x2b, 6, 1, 2, 1, 1, 1, 0} // 1.3.6.1.2.1.1.1.0（1.3=0x2b）
	varbind := berTLV(0x30, append(berTLV(0x06, oid), berTLV(0x05, nil)...))
	varbindList := berTLV(0x30, varbind)
	pduBody := append(berTLV(0x02, []byte{1}), berTLV(0x02, []byte{0})...) // reqid=1, error=0
	pduBody = append(pduBody, berTLV(0x02, []byte{0})...)                  // error-index=0
	pduBody = append(pduBody, varbindList...)
	pdu := berTLV(0xa0, pduBody)                                                   // GetRequest-PDU [0] IMPLICIT
	msgBody := append(berTLV(0x02, []byte{1}), berTLV(0x04, []byte(community))...) // version=1(v2c)
	msgBody = append(msgBody, pdu...)
	return berTLV(0x30, msgBody)
}

// berTLV BER TLV 编码（短格式长度足够：本用例载荷 < 127 字节）。
func berTLV(tag byte, content []byte) []byte {
	out := []byte{tag, byte(len(content))}
	return append(out, content...)
}
