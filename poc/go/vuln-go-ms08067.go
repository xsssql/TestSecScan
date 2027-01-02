//go:build ignore

// @meta:Name=MS08-067 Server 服务远程代码执行漏洞（NetrPathCanonicalize 路径规范化溢出）
// @meta:Name.en=MS08-067 Server Service Remote Code Execution (NetPathCanonicalize Overflow)
// @meta:CVEId=CVE-2008-4250
// @meta:CweId=CWE-119
// @meta:CvssScore=9.3
// @meta:Level=critical
// @meta:DefaultLanguage=cn
// @meta:Description=目标开放 SMB 并可匿名访问 \BROWSER 管道，对 SRVSVC NetPathCompare（opnum 0x20，与 NetrPathCanonicalize 同走漏洞路径规范化函数）发送含 "\AAA…A\..\n" 的探测路径返回 0（调用成功），表明 Server 服务未安装 MS08-067（CVE-2008-4250）补丁。该漏洞可被 Conficker 蠕虫利用，在无需认证的情况下远程执行任意代码。检测为 nmap smb-vuln-ms08-067.nse 同款探测路径（不含溢出载荷形态）；注意：按 nmap 官方分类本检测属 intrusive，对极个别畸形系统仍存在崩溃可能，请在授权评估时使用。
// @meta:Description.en=The target exposes SMB with anonymous access to the \BROWSER pipe; probing SRVSVC NetPathCompare (opnum 0x20, sharing the vulnerable path-canonicalization routine with NetrPathCanonicalize) with a "\AAA…A\..\n" probe path returns 0 (call succeeds), which indicates the Server service lacks the MS08-067 (CVE-2008-4250) patch. The vulnerability is exploited by the Conficker worm for unauthenticated remote code execution. The probe uses the same crash-safe path shape as nmap smb-vuln-ms08-067.nse (no overflow payload); note that nmap classifies this check as intrusive and a crash remains possible on rare malformed systems — use only in authorized assessments.
// @meta:Solution=立即安装 MS08-067 补丁（KB958644）；关闭 Server 服务的匿名命名管道访问（限制匿名枚举）；在边界阻断 445/TCP；对已停用的老系统（XP/Server 2003）尽快下线替换。
// @meta:Solution.en=Apply the MS08-067 patch (KB958644) immediately; restrict anonymous named-pipe access to the Server service; block TCP 445 at the perimeter; retire legacy XP/Server 2003 hosts as soon as possible.
// @meta:AffectedProducts=Windows 2000, Windows XP, Windows Server 2003（未安装 MS08-067 补丁）；Windows Vista/Server 2008 需认证场景受影响
// @meta:AffectedProducts.en=Windows 2000, Windows XP, Windows Server 2003 (without the MS08-067 patch); Windows Vista/Server 2008 affected in authenticated scenarios
// @meta:References=https://learn.microsoft.com/en-us/security-updates/securitybulletins/2008/ms08-067
// @meta:References+=https://github.com/nmap/nmap/blob/master/scripts/smb-vuln-ms08-067.nse
// @meta:Verification=true
// @meta:Confidence=85
// @meta:DetectMethod=real-poc
// @meta:ScanCategory=host
// @meta:Tags=host-scan,comp-smb

// MS08-067 Server 服务补丁缺失探测（主机扫描 Go POC，SRVSVC 协议级探测）。
// 执行条件：主机扫描在识别出 SMB 组件的端口（Tags=comp-smb）上运行。
// 检测链与 nmap smb-vuln-ms08-067.nse 一致：
//   negotiate(SMB1) → 匿名 Session Setup → Tree Connect \\<ip>\IPC$ →
//   NT_CREATE_ANDX 打开 \BROWSER 管道 → DCERPC BIND(SRVSVC) →
//   NetPathCompare（opnum 0x20，NDR：server_unc=\\<ip>、path1="\AAA×37\..\n"、
//   path2="\n"、pathtype=1、pathflags=0）→ stub 返回值判定：
//     0x00000000 → 未打补丁（NetPathCompare 接受非法路径，命中上报）
//     0x00000057 WERR_INVALID_PARAMETER → Conficker 感染变体（同样命中，附说明）
//     0x0000007B WERR_INVALID_NAME → 已打补丁（不报）
//     其余/断连/非 SMB1 → 无法判定（不报）
package main

import (
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"

	scan "scan"
)

const (
	statusSuccessWerr  = 0x00000000
	werrInvalidParam   = 0x00000057
	werrInvalidName    = 0x0000007B
	srvsvcBindUUID     = "\xb8\x4f\x32\x4c\x70\x16\xd3\x01\x12\x78\x5a\x47\xbf\x6e\xe1\x88" // 4b324fc8-1670-01d3-1278-5a47bf6ee188
	ndrTransferSyntax  = "\x04\x5d\x88\x8a\xeb\x1c\xc9\x11\x9f\xe8\x08\x00\x2b\x10\x48\x60" // 8a885d04-1ceb-11c9-9fe8-08002b104860
	probePath1         = "\\AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\\..\\n"                  // nmap 同款 crash-safe 探测路径（37 个 A）
	probePath2         = "\\n"
	dcetypeBindAckResp = 12
	dcetypeFault       = 13
)

func u16(v uint16) string { return string([]byte{byte(v), byte(v >> 8)}) }
func u32(v uint32) string {
	return string([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}

func smbHeader(cmd byte, tid, pid, uid, mid uint16) string {
	return "\xffSMB" + string([]byte{cmd}) + u32(0) + string([]byte{0x18}) + u16(0x2801) +
		u16(0) + "\x00\x00\x00\x00\x00\x00\x00\x00" + u16(0) + u16(tid) + u16(pid) + u16(uid) + u16(mid)
}

// nbsWrap 加 NetBIOS 会话头（4 字节：type=0 + 24 位**大端**长度）
func nbsWrap(payload string) string {
	n := len(payload)
	return "\x00" + string([]byte{byte(n >> 16), byte(n >> 8), byte(n)}) + payload
}

// readNbs 读一个 NetBIOS 会话包，返回去掉 4 字节 NBT 头后的 SMB 报文
func readNbs(conn net.Conn) (string, error) {
	head := make([]byte, 4)
	if _, err := readFull(conn, head); err != nil {
		return "", err
	}
	n := int(head[1])<<16 | int(head[2])<<8 | int(head[3])
	if n <= 0 || n > 32*1024 {
		return "", fmt.Errorf("NetBIOS 包长度异常: %d", n)
	}
	body := make([]byte, n)
	if _, err := readFull(conn, body); err != nil {
		return "", err
	}
	return string(body), nil
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, fmt.Errorf("连接被对端关闭")
		}
		total += n
	}
	return total, nil
}

// smbStatus 取 SMB header 的 4 字节 NT status（SMB 签名占 0-3、cmd@4、status@5-8，小端）
func smbStatus(resp string) uint32 {
	if len(resp) < 9 {
		return 0xFFFFFFFF
	}
	b := []byte(resp)
	return uint32(b[5]) | uint32(b[6])<<8 | uint32(b[7])<<16 | uint32(b[8])<<24
}

// ndrUniqueStr 编码 NDR [unique][string]（UTF-16LE，referent 固定非零）
func ndrUniqueStr(referent uint32, s string) string {
	wchars := utf16Len(s) // 含结尾 \0 的 uint16 个数
	body := ""
	for _, r := range s {
		if r < 0x10000 {
			body += u16(uint16(r))
		}
	}
	body += u16(0)
	return u32(referent) + u32(wchars) + u32(0) + u32(wchars) + body
}

// utf16Len 计算字符串编码为 UTF-16LE（含结尾 \0）后的 uint16 个数（BMP 内每 rune 一个）
func utf16Len(s string) uint32 {
	n := uint32(1)
	for range s {
		n++
	}
	return n
}

// dcerpcHeader 构造 16 字节 DCERPC PDU 头（小端整数表示）
func dcerpcHeader(pduType byte, fragLen uint16, callID uint32) string {
	return "\x05\x00" + string([]byte{pduType, 0x03}) + "\x10\x00\x00\x00" +
		u16(fragLen) + u16(0) + u32(callID)
}

// transNamedPipe 发送 SMB_COM_TRANSACTION TransactNamedPipe（SetupCount=2：0x26 + FID），data=PDU，
// 返回响应 data 段（对端管道回写的 PDU）
func transNamedPipe(conn net.Conn, tid, uid, fid uint16, mid uint16, data string) (string, error) {
	wc := u16(0) + u16(uint16(len(data))) + // TotalParamCount=0, TotalDataCount=len
		u16(0xFFFF) + u16(0xFFFF) + // MaxParam, MaxData
		"\x00\x00" + u16(0) + u32(0) + u16(0) + // MaxSetupCount, Reserved, Flags, Timeout
		u16(0) + u16(0x0043) + // ParamCount=0, ParamOffset=0x43
		u16(uint16(len(data))) + u16(0x0043) + // DataCount, DataOffset=0x43（4+32+1+32+2 → 相对 header 67）
		"\x02\x00" + u16(0x0026) + u16(fid) // SetupCount=2, TransactNamedPipe + FID
	pkt := smbHeader(0x25, tid, 0xFEFF, uid, mid) + "\x10" + wc + u16(uint16(len(data))) + data
	if _, err := conn.Write([]byte(nbsWrap(pkt))); err != nil {
		return "", err
	}
	resp, err := readNbs(conn)
	if err != nil {
		return "", err
	}
	if len(resp) < 36 || resp[4] != 0x25 {
		return "", fmt.Errorf("transaction 响应异常（cmd=0x%X len=%d）", byteAt(resp, 4), len(resp))
	}
	if smbStatus(resp) != 0 {
		return "", fmt.Errorf("transaction 失败（status=0x%08X）", smbStatus(resp))
	}
	// Trans 响应（resp 为去 NBT 头的 SMB 报文）：wc@32，10 words@33-52：
	// DataCount@45-46、DataOffset@47-48（相对 SMB header 起点，data 即绝对位置）
	if len(resp) < 56 {
		return "", fmt.Errorf("transaction 响应过短")
	}
	b := []byte(resp)
	dataCnt := int(b[45]) | int(b[46])<<8
	dataOff := int(b[47]) | int(b[48])<<8
	if dataOff+dataCnt > len(resp) || dataCnt <= 0 {
		return "", fmt.Errorf("transaction 响应 data 段越界（offset=%d count=%d）", dataOff, dataCnt)
	}
	return resp[dataOff : dataOff+dataCnt], nil
}

func byteAt(s string, i int) byte {
	if i < 0 || i >= len(s) {
		return 0
	}
	return s[i]
}

func main() {
	host := scan.TargetHost()
	port := scan.TargetPort()
	if host == "" || port == 0 {
		return
	}
	// 端口无需白名单：执行侧已按 comp-smb 标签限定识别为 SMB 的端口；
	// 非 SMB 服务在第一步 negotiate 就不会返回 \xffSMB，静默跳过，无副作用。

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		scan.Log("连接失败: " + addr + " " + err.Error())
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(25 * time.Second))

	// ── 1. SMB1 negotiate（非 SMB1 直接跳过：MS08-067 靶子只有 SMBv1 时代的系统）──
	neg := smbHeader(0x72, 0, 0xFEFF, 0, 1) + "\x00" +
		"\x02NT LM 0.12\x00\x02SMB 2.002\x00\x02SMB 2.???\x00"
	if _, err := conn.Write([]byte(nbsWrap(neg))); err != nil {
		scan.Log("发送 negotiate 失败: " + err.Error())
		return
	}
	resp, err := readNbs(conn)
	if err != nil {
		scan.Log("读取 negotiate 响应失败: " + err.Error())
		return
	}
	if !strings.HasPrefix(resp, "\xffSMB") {
		scan.Log(fmt.Sprintf("目标非 SMB1（响应头 hex=%x），跳过 —— MS08-067 仅影响 SMBv1 时代的 Windows", resp[:minInt(8, len(resp))]))
		return
	}

	// ── 2. 匿名 Session Setup（null session）──
	ssBody := "\xff\x00\x00\x00" + u16(0xFFFF) + u16(2) + u16(0) + u32(0) + u16(0) + u16(0) + u16(0)
	ssRest := "\x00" + "\x00" + "Windows 2000 2195\x00" + "Windows 2000 5.0\x00"
	ss := smbHeader(0x73, 0, 0xFEFF, 0, 2) + "\x0a" + ssBody + u16(uint16(len(ssRest))) + ssRest
	if _, err := conn.Write([]byte(nbsWrap(ss))); err != nil {
		scan.Log("发送 session setup 失败: " + err.Error())
		return
	}
	resp, err = readNbs(conn)
	if err != nil {
		scan.Log("读取 session setup 响应失败: " + err.Error())
		return
	}
	if len(resp) < 32 || resp[4] != 0x73 || smbStatus(resp) != 0 {
		scan.Log(fmt.Sprintf("匿名会话建立失败（status=0x%08X），无法判定补丁状态", smbStatus(resp)))
		return
	}
	// TID/UID 提取：resp 前 4 字节是 NetBIOS 头，SMB header 内 TID@24-25、UID@28-29 → 绝对偏移 +4
	uid := uint16(resp[32]) | uint16(resp[33])<<8

	// ── 3. Tree Connect IPC$ ──
	path := "\\\\" + host + "\\IPC$"
	tcBody := "\xff\x00\x00\x00" + u16(0) + u16(1)
	tcRest := "\x00" + path + "\x00" + "IPC\x00"
	tc := smbHeader(0x75, 0, 0xFEFF, uid, 3) + "\x04" + tcBody + u16(uint16(len(tcRest))) + tcRest
	if _, err := conn.Write([]byte(nbsWrap(tc))); err != nil {
		scan.Log("发送 tree connect 失败: " + err.Error())
		return
	}
	resp, err = readNbs(conn)
	if err != nil {
		scan.Log("读取 tree connect 响应失败: " + err.Error())
		return
	}
	if len(resp) < 32 || resp[4] != 0x75 || smbStatus(resp) != 0 {
		scan.Log(fmt.Sprintf("IPC$ 匿名连接失败（status=0x%08X），无法判定补丁状态", smbStatus(resp)))
		return
	}
	tid := uint16(resp[28]) | uint16(resp[29])<<8

	// ── 4. NT_CREATE_ANDX 打开 \BROWSER 管道 ──
	name := "\\BROWSER"
	ncBody := "\xff\x00\x00\x00" + "\x00" + u16(uint16(len(name))) +
		u32(0) + u32(0) + u32(0x0012019F) + u64(0) + u32(0) +
		u32(3) + u32(1) + u32(0) + u32(3) + "\x00"
	nc := smbHeader(0xA2, tid, 0xFEFF, uid, 4) + "\x18" + ncBody + u16(uint16(len(name)+1)) + name + "\x00"
	if _, err := conn.Write([]byte(nbsWrap(nc))); err != nil {
		scan.Log("发送 NT create 失败: " + err.Error())
		return
	}
	resp, err = readNbs(conn)
	if err != nil {
		scan.Log("读取 NT create 响应失败: " + err.Error())
		return
	}
	if len(resp) < 40 || resp[4] != 0xA2 || smbStatus(resp) != 0 {
		scan.Log(fmt.Sprintf("打开 \\BROWSER 管道失败（status=0x%08X），无法判定补丁状态", smbStatus(resp)))
		return
	}
	// FID（resp 为去 NBT 头的 SMB 报文）：wc@32 + AndX@33-36 + OplockLevel@37 → FID@38-39
	fid := uint16(resp[38]) | uint16(resp[39])<<8

	// ── 5. DCERPC BIND（SRVSVC v3.0）──
	bindTail := u16(0x0FA0) + u16(0x0FA0) + u32(0) + // max_xmit, max_recv, assoc_group
		"\x01\x00\x00\x00" + // p_cnt_elements=1, reserved
		u16(0) + "\x01\x00" + // p_cont_id=0, n_transfer_syn=1, reserved
		srvsvcBindUUID + u16(3) + // abstract syntax: SRVSVC v3.0
		ndrTransferSyntax + u32(2) // transfer syntax: NDR v2
	bind := dcerpcHeader(11, uint16(16+len(bindTail)), 1) + bindTail
	bindResp, err := transNamedPipe(conn, tid, uid, fid, 5, bind)
	if err != nil {
		scan.Log("BIND 失败: " + err.Error())
		return
	}
	if len(bindResp) < 16 || bindResp[2] != dcetypeBindAckResp {
		scan.Log(fmt.Sprintf("BIND 响应异常（type=0x%X）", byteAt(bindResp, 2)))
		return
	}

	// ── 6. NetPathCompare（opnum 0x20）NDR 请求 ──
	unc := "\\\\" + host
	stub := ndrUniqueStr(0x00020000, unc) +
		ndrUniqueStr(0x00020004, probePath1) +
		ndrUniqueStr(0x00020008, probePath2) +
		u32(1) + u32(0) // pathtype=1, pathflags=0
	req := dcerpcHeader(0, uint16(16+8+len(stub)), 2) + u32(uint32(len(stub))) + u16(0) + u16(0x20) + stub
	reqResp, err := transNamedPipe(conn, tid, uid, fid, 6, req)
	if err != nil {
		scan.Log("NetPathCompare 调用失败: " + err.Error())
		return
	}

	evidence := fmt.Sprintf("SRVSVC NetPathCompare(opnum 0x20) over \\BROWSER, path1=%q status", probePath1)
	var ret uint32
	if len(reqResp) >= 24 && reqResp[2] == dcetypeFault {
		// FAULT PDU：header(16) + reserved(4) + fault status(4)
		ret = uint32(reqResp[20]) | uint32(reqResp[21])<<8 | uint32(reqResp[22])<<16 | uint32(reqResp[23])<<24
		scan.Log(evidence + fmt.Sprintf("=DCERPC fault 0x%08X（老系统无此 opnum 或被安全策略拦截），无法判定", ret))
		return
	}
	if len(reqResp) < 24 || reqResp[2] != dcetypeBindAckResp {
		scan.Log(fmt.Sprintf("NetPathCompare 响应异常（type=0x%X）", byteAt(reqResp, 2)))
		return
	}
	// REQUEST 响应 stub 尾 4 字节 = 返回值（NDR 尾部 DWORD）
	ret = uint32(reqResp[len(reqResp)-4]) | uint32(reqResp[len(reqResp)-3])<<8 |
		uint32(reqResp[len(reqResp)-2])<<16 | uint32(reqResp[len(reqResp)-1])<<24

	switch ret {
	case statusSuccessWerr:
		scan.Log(evidence + fmt.Sprintf("=0x%08X → 调用成功，未安装 MS08-067 补丁", ret))
		scan.Report(scan.VulnFinding{
			Name:  "MS08-067 Server 服务远程代码执行漏洞（补丁缺失）",
			Detail: "目标 SRVSVC NetPathCompare（与 NetrPathCanonicalize 同走漏洞路径规范化函数）接受非法探测路径并返回 0，表明 Server 服务未安装 MS08-067 (CVE-2008-4250) 补丁，可被 Conficker 蠕虫等利用实现无需认证的远程代码执行。",
			Evidence: evidence + "=0x00000000; 响应 PDU hex=" + hexPreview(reqResp),
			Level:    "critical",
			CVEId:    "CVE-2008-4250",
			Request:  hexPreview(req),
			Response: hexPreview(reqResp),
		})
	case werrInvalidParam:
		// nmap 判定：WERR_INVALID_PARAMETER → Conficker 感染变体（服务被蠕虫改写，同样确认未修复）
		scan.Log(evidence + fmt.Sprintf("=0x%08X → Conficker 感染变体", ret))
		scan.Report(scan.VulnFinding{
			Name:  "MS08-067 Server 服务远程代码执行漏洞（Conficker 感染变体）",
			Detail: "目标 SRVSVC NetPathCompare 返回 WERR_INVALID_PARAMETER，与 Conficker 蠕虫改写后的 Server 服务行为一致，表明系统未安装 MS08-067 (CVE-2008-4250) 补丁且疑似已被蠕虫感染，建议隔离处置。",
			Evidence: evidence + "=0x00000057; 响应 PDU hex=" + hexPreview(reqResp),
			Level:    "critical",
			CVEId:    "CVE-2008-4250",
			Request:  hexPreview(req),
			Response: hexPreview(reqResp),
		})
	case werrInvalidName:
		scan.Log(evidence + fmt.Sprintf("=0x%08X → WERR_INVALID_NAME，已安装 MS08-067 补丁，不构成漏洞", ret))
	default:
		scan.Log(evidence + fmt.Sprintf("=0x%08X → 状态无法判定补丁情况，不上报", ret))
	}
}

func u64(v uint64) string {
	return string([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24), byte(v >> 32), byte(v >> 40), byte(v >> 48), byte(v >> 56)})
}

// minInt 取小值（诊断用）
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func hexPreview(s string) string {
	if len(s) > 96 {
		s = s[:96]
	}
	return hex.EncodeToString([]byte(s))
}
