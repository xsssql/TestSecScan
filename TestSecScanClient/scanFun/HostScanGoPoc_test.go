package scanFun

// 主机 Go POC 链路单测（2026-10-31）：
// 1) SMB1 模拟服务按状态机回包，验证 vuln-go-ms17-010 / vuln-go-ms08067 两个真实 POC 源码
//    （gopoc.RunGoPoc 解释执行）的字节构造、会话链推进与判定逻辑：
//    未打补丁命中上报 / 已打补丁不报 / SMB2-only 静默跳过。
// 2) hostGoPocsForService 的 ScanCategory+Tags 匹配与 Enabled 过滤。
// POC 源码从控制器工程读取（../../TestSecController/poc/go/），跨模块相对路径仅测试可用。
//
// 坐标约定（两套，勿混）：
//   - 「SMB 包」= 去 NetBIOS 4 字节头后的 SMB 报文：header 32B，cmd@4、TID@24、UID@28（header 内偏移）；
//     mock 收到的请求与发出的响应 body 均为此形态。
//   - POC 侧 readNbs 返回「NBT + SMB 包」：POC 取 TID@28、UID@32（= SMB 包内偏移 +4）。

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
)

// smb1Mock 模拟 SMB1 服务状态机（每连接一个 goroutine）。
// transStatus：PeekNamedPipe（MS17-010 探测）回的 NT status；
// npRet：NetPathCompare（MS08-067）stub 返回值；smb2Only：negotiate 回 SMB2 响应。
type smb1Mock struct {
	transStatus uint32
	npRet       uint32
	smb2Only    bool
}

const mockUID = 0x0401
const mockTID = 0x0800
const mockFID = 0x4000

func u16t(v uint16) []byte { return []byte{byte(v), byte(v >> 8)} }
func u32t(v uint32) []byte {
	return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)}
}

// smb1Resp 构造完整 SMB1 响应报文（SMB 包形态，不含 NBT 头）。
// words 必须为偶数长度；tail 为 ByteCount 后的字节区。
func smb1Resp(cmd byte, status uint32, tid, uid uint16, words []byte, tail []byte) []byte {
	b := []byte{0xff, 'S', 'M', 'B', cmd}
	b = append(b, u32t(status)...)
	b = append(b, 0x18)               // Flags
	b = append(b, 0x01, 0x28)         // Flags2
	b = append(b, 0, 0)               // PIDHigh
	b = append(b, make([]byte, 8)...) // Signature
	b = append(b, 0, 0)               // Reserved
	b = append(b, u16t(tid)...)
	b = append(b, 0xff, 0xfe) // PID
	b = append(b, u16t(uid)...)
	b = append(b, 0x01, 0x00)         // MID
	b = append(b, byte(len(words)/2)) // WordCount
	b = append(b, words...)
	b = append(b, u16t(uint16(len(tail)))...)
	b = append(b, tail...)
	return b
}

func (m smb1Mock) serve(t *testing.T, conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 4)
	for {
		if _, err := readFullTest(conn, buf); err != nil {
			return
		}
		n := int(buf[1])<<16 | int(buf[2])<<8 | int(buf[3])
		if n <= 0 || n > 64*1024 {
			return
		}
		pkt := make([]byte, n) // SMB 包（不含 NBT 头）
		if _, err := readFullTest(conn, pkt); err != nil {
			return
		}
		if len(pkt) < 33 {
			return
		}
		cmd := pkt[4]
		uid := uint16(pkt[28]) | uint16(pkt[29])<<8 // SMB 包内 UID@28
		tid := uint16(pkt[24]) | uint16(pkt[25])<<8 // SMB 包内 TID@24
		switch cmd {
		case 0x72: // negotiate → WordCount=1 + DialectIndex=0（NT LM 0.12 选中）
			var resp []byte
			if m.smb2Only {
				resp = append([]byte{0xfe, 'S', 'M', 'B'}, make([]byte, 60)...)
			} else {
				resp = smb1Resp(0x72, 0, 0, 0, []byte{0x00, 0x00}, nil)
			}
			writeNbtTest(conn, resp)
		case 0x73: // Session Setup AndX → 成功 + UID（响应 WordCount=3）
			resp := smb1Resp(0x73, 0, 0, mockUID, []byte{0xff, 0x00, 0x00, 0x00, 0x00, 0x00}, nil)
			writeNbtTest(conn, resp)
		case 0x75: // Tree Connect → 成功 + TID（响应 WordCount=2）
			resp := smb1Resp(0x75, 0, mockTID, mockUID, []byte{0xff, 0x00, 0x00, 0x00}, nil)
			writeNbtTest(conn, resp)
		case 0xA2: // NT Create AndX → 成功 + FID（words=AndX4+Oplock1+FID2+pad1=8B）
			w := []byte{0xff, 0x00, 0x00, 0x00, 0x00, byte(mockFID & 0xff), byte(mockFID >> 8), 0x00}
			resp := smb1Resp(0xA2, 0, mockTID, mockUID, w, make([]byte, 8))
			writeNbtTest(conn, resp)
		case 0x25: // Transaction
			data := transDataOf(pkt)
			if len(data) == 0 {
				// MS17-010 PeekNamedPipe（\PIPE\ 名，无 DCERPC 数据）：header-only 响应
				resp := smb1Resp(0x25, m.transStatus, tid, uid, make([]byte, 20), nil)
				writeNbtTest(conn, resp)
				return
			}
			// DCERPC over named pipe：BIND → ack(type 12)；REQUEST → RESPONSE(type 12, stub 尾=npRet)
			var payload []byte
			if len(data) >= 16 && data[2] == 11 { // BIND
				payload = append([]byte{0x05, 0x00, 12, 0x03}, []byte{0x10, 0x00, 0x00, 0x00}...)
				payload = append(payload, u16t(uint16(16+10))...)
				payload = append(payload, u16t(0)...)
				payload = append(payload, u32t(1)...)
				payload = append(payload, u16t(0x0FA0)...)
				payload = append(payload, u16t(0x0FA0)...)
				payload = append(payload, u32t(0)...)
				payload = append(payload, 0x00, 0x00) // secondary addr len=0
			} else { // REQUEST → RESPONSE，stub 尾 4 字节 = npRet
				payload = append([]byte{0x05, 0x00, 12, 0x03}, []byte{0x10, 0x00, 0x00, 0x00}...)
				payload = append(payload, u16t(uint16(16+8+4))...)
				payload = append(payload, u16t(0)...)
				payload = append(payload, u32t(2)...)
				payload = append(payload, u32t(4)...)       // alloc hint
				payload = append(payload, u16t(0)...)       // p_cont_id
				payload = append(payload, u16t(0x20)...)    // opnum
				payload = append(payload, u32t(m.npRet)...) // stub 返回值（尾 4 字节）
			}
			// Trans 响应（SMB 包内）：wc@32，words@33-52，ByteCount@53-54，data@55
			// → DataOffset（相对 header）= 55 = 0x37
			words := make([]byte, 20)
			words[2], words[3] = byte(len(payload)), byte(len(payload)>>8)   // TotalDataCount
			words[12], words[13] = byte(len(payload)), byte(len(payload)>>8) // DataCount
			words[14], words[15] = 0x37, 0x00                                // DataOffset=55
			resp := smb1Resp(0x25, 0, tid, uid, words, payload)
			writeNbtTest(conn, resp)
			// 不立即关连接：POC 需要读完本响应（立即 Close 会 RST 中断未读数据）
		default:
			return
		}
	}
}

// transDataOf 从 Trans 请求（SMB 包形态，不含 NBT）提取 data 段。
// 请求 word 区与响应不同（含 4 字节 Timeout）：TotalParam@33 TotalData@35 MaxParam@37
// MaxData@39 MaxSetup@41 Flags@43 Timeout@45(4B) Res2@49 ParamCount@51 ParamOffset@53
// DataCount@55 DataOffset@57 SetupCount@59 Setup@61。
func transDataOf(pkt []byte) []byte {
	if len(pkt) < 66 {
		return nil
	}
	cnt := int(pkt[55]) | int(pkt[56])<<8
	off := int(pkt[57]) | int(pkt[58])<<8
	if cnt <= 0 || off <= 0 || off+cnt > len(pkt) {
		return nil
	}
	return pkt[off : off+cnt]
}

func writeNbtTest(conn net.Conn, body []byte) {
	head := []byte{0x00, 0x00, byte(len(body) >> 8), byte(len(body))}
	conn.Write(head)
	conn.Write(body)
}

func readFullTest(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if n > 0 {
			total += n
		}
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// startSmb1Mock 启动模拟器，返回端口
func startSmb1Mock(t *testing.T, m smb1Mock) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动 SMB1 模拟器失败: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(10 * time.Second))
			go m.serve(t, conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// loadHostPocSource 读取控制器工程的主机 Go POC 源码
func loadHostPocSource(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../TestSecController/poc/go/" + name)
	if err != nil {
		t.Skipf("读取 POC 源码失败（跳过，不影响 CI）: %v", err)
	}
	return string(data)
}

func runHostPoc(t *testing.T, name string, host string, port int) ([]conf.GoVulnFinding, []string, error) {
	t.Helper()
	source := loadHostPocSource(t, name)
	opts := gopoc.GoPocRunOpts{
		TaskIde:    "t-test-host-gopoc",
		Timeout:    20 * time.Second,
		HostTarget: host,
		PortTarget: port,
		Config:     map[string]string{"component": "smb"},
	}
	findings, logs, _, err := gopoc.RunGoPoc(source, nil, opts)
	return findings, logs, err
}

// TestHostGoPoc_MS17010_Vulnerable 未打补丁（0xC0000205）→ 命中 1 条
func TestHostGoPoc_MS17010_Vulnerable(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{transStatus: 0xC0000205})
	findings, logs, err := runHostPoc(t, "vuln-go-ms17-010.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v\nlogs=%v", err, logs)
	}
	if len(findings) != 1 {
		t.Fatalf("期望命中 1 条，实际 %d 条\nlogs=%v", len(findings), logs)
	}
	f := findings[0]
	if f.Level != "high" || !strings.Contains(f.CVEId, "CVE-2017-0144") {
		t.Fatalf("命中字段异常: level=%s cve=%s", f.Level, f.CVEId)
	}
	if !strings.Contains(f.Evidence, "C0000205") {
		t.Fatalf("证据未含状态码: %s", f.Evidence)
	}
}

// TestHostGoPoc_MS17010_Patched 已打补丁（0xC0000022）→ 不报
func TestHostGoPoc_MS17010_Patched(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{transStatus: 0xC0000022})
	findings, logs, err := runHostPoc(t, "vuln-go-ms17-010.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v\nlogs=%v", err, logs)
	}
	if len(findings) != 0 {
		t.Fatalf("已打补丁场景不应命中，实际 %d 条", len(findings))
	}
}

// TestHostGoPoc_MS17010_SMB2Only SMB2-only（\xfeSMB）→ 静默跳过不报
func TestHostGoPoc_MS17010_SMB2Only(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{smb2Only: true})
	findings, _, err := runHostPoc(t, "vuln-go-ms17-010.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("SMB2-only 场景不应命中，实际 %d 条", len(findings))
	}
}

// TestHostGoPoc_MS08067_Vulnerable NetPathCompare 返回 0 → 命中 critical
func TestHostGoPoc_MS08067_Vulnerable(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{npRet: 0x00000000})
	findings, logs, err := runHostPoc(t, "vuln-go-ms08067.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v\nlogs=%v", err, logs)
	}
	if len(findings) != 1 {
		t.Fatalf("期望命中 1 条，实际 %d 条\nlogs=%v", len(findings), logs)
	}
	if findings[0].Level != "critical" || !strings.Contains(findings[0].CVEId, "CVE-2008-4250") {
		t.Fatalf("命中字段异常: level=%s cve=%s", findings[0].Level, findings[0].CVEId)
	}
}

// TestHostGoPoc_MS08067_Patched 返回 WERR_INVALID_NAME（0x7B）→ 不报
func TestHostGoPoc_MS08067_Patched(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{npRet: 0x0000007B})
	findings, logs, err := runHostPoc(t, "vuln-go-ms08067.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v\nlogs=%v", err, logs)
	}
	if len(findings) != 0 {
		t.Fatalf("已打补丁场景不应命中，实际 %d 条\nlogs=%v", len(findings), logs)
	}
}

// TestHostGoPoc_MS08067_Conficker 返回 WERR_INVALID_PARAMETER（0x57）→ Conficker 变体命中
func TestHostGoPoc_MS08067_Conficker(t *testing.T) {
	port := startSmb1Mock(t, smb1Mock{npRet: 0x00000057})
	findings, _, err := runHostPoc(t, "vuln-go-ms08067.go", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("POC 执行失败: %v", err)
	}
	if len(findings) != 1 || !strings.Contains(findings[0].Name, "Conficker") {
		t.Fatalf("Conficker 变体应命中且名称含 Conficker，实际 %v", findings)
	}
}

// TestHostGoPocsForService 匹配过滤：comp-<svc> 标签 + ScanCategory=host + Enabled
func TestHostGoPocsForService(t *testing.T) {
	orig := conf.GConf.POC.GoPoc
	defer func() { conf.GConf.POC.GoPoc = orig }()
	conf.GConf.POC.GoPoc = map[string]conf.VulnFormYaml{
		"vuln-host-smb-ok": {VulnIde: "vuln-host-smb-ok", ScanCategory: "host", Enabled: true,
			Tags: []string{"host-scan", "comp-smb"}, GoSource: "package main"},
		"vuln-web-smb": {VulnIde: "vuln-web-smb", ScanCategory: "web", Enabled: true,
			Tags: []string{"comp-smb"}, GoSource: "package main"},
		"vuln-host-pg": {VulnIde: "vuln-host-pg", ScanCategory: "host", Enabled: true,
			Tags: []string{"comp-pgsql"}, GoSource: "package main"},
		"vuln-host-disabled": {VulnIde: "vuln-host-disabled", ScanCategory: "host", Enabled: false,
			Tags: []string{"comp-smb"}, GoSource: "package main"},
	}
	got := hostGoPocsForService("SMB")
	if len(got) != 1 || got[0].VulnIde != "vuln-host-smb-ok" {
		t.Fatalf("期望仅命中 vuln-host-smb-ok，实际 %v", got)
	}
	if got2 := hostGoPocsForService("unknown-svc"); len(got2) != 0 {
		t.Fatalf("未知服务不应命中 POC，实际 %v", got2)
	}
}
