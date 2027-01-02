//go:build ignore

// @meta:Name=MS17-010 SMBv1 远程代码执行漏洞（EternalBlue 补丁缺失探测）
// @meta:Name.en=MS17-010 SMBv1 Remote Code Execution (EternalBlue Patch Probe)
// @meta:CVEId=CVE-2017-0144
// @meta:CweId=CWE-20
// @meta:CvssScore=8.1
// @meta:Level=high
// @meta:DefaultLanguage=cn
// @meta:Description=目标在 IPC$ 匿名会话上对 \PIPE\ 执行 SMB_COM_TRANSACTION PeekNamedPipe（FID=0）探测，返回 STATUS_INSUFF_SERVER_RESOURCES (0xC0000205)，表明系统启用 SMBv1 且未安装 MS17-010（EternalBlue，CVE-2017-0144/0145/0146/0148）补丁。攻击者可利用该漏洞在无需认证的情况下远程执行任意代码（WannaCry/NotPetya 勒索利用链）。检测方式为只读事务探测（nmap smb-vuln-ms17-010 / Metasploit auxiliary/scanner/smb/smb_ms17_010 同款 safe 判定），不发送利用载荷，不会导致目标崩溃。
// @meta:Description.en=An anonymous IPC$ session probing \PIPE\ with an SMB_COM_TRANSACTION PeekNamedPipe (FID=0) returns STATUS_INSUFF_SERVER_RESOURCES (0xC0000205), which indicates SMBv1 is enabled and the MS17-010 (EternalBlue, CVE-2017-0144/0145/0146/0148) patch is missing. Attackers can exploit this for unauthenticated remote code execution (the WannaCry/NotPetya exploit chain). The check is a read-only transaction probe (same safe detection as nmap smb-vuln-ms17-010 and Metasploit auxiliary/scanner/smb/smb_ms17_010) and does not send any exploit payload.
// @meta:Solution=立即安装 MS17-010 安全补丁（Windows Update 或 KB4013389 等对应系统补丁包）；禁用 SMBv1（控制面板「启用或关闭 Windows 功能」取消 SMB 1.0，或通过组策略/注册表关闭）；在边界防火墙阻断 445/TCP 外部访问。
// @meta:Solution.en=Apply the MS17-010 security patch immediately (Windows Update or the KB4013389 rollup for your OS); disable SMBv1 (uninstall SMB 1.0 via "Turn Windows features on or off" or by Group Policy/registry); block inbound TCP 445 at the perimeter firewall.
// @meta:AffectedProducts=Windows XP, Windows Server 2003, Windows Vista, Windows Server 2008, Windows 7, Windows Server 2008 R2（未安装 MS17-010 补丁且启用 SMBv1）
// @meta:AffectedProducts.en=Windows XP, Windows Server 2003, Windows Vista, Windows Server 2008, Windows 7, Windows Server 2008 R2 (SMBv1 enabled without the MS17-010 patch)
// @meta:References=https://learn.microsoft.com/en-us/security-updates/securitybulletins/2017/ms17-010
// @meta:References+=https://github.com/nmap/nmap/blob/master/scripts/smb-vuln-ms17-010.nse
// @meta:Verification=true
// @meta:Confidence=90
// @meta:DetectMethod=real-poc
// @meta:ScanCategory=host
// @meta:Tags=host-scan,comp-smb

// MS17-010 补丁缺失探测（主机扫描 Go POC，SMBv1 协议级探测）。
// 执行条件：主机扫描在识别出 SMB 组件的端口（Tags=comp-smb）上运行。
// 目标经 scan.TargetHost()/scan.TargetPort() 注入；SMB1 会话链用标准库 net 手工收发。
// 判定逻辑与 nmap smb-vuln-ms17-010.nse / Metasploit smb_ms17_010 一致：
//   negotiate(SMB1) → 匿名 Session Setup → Tree Connect \\<ip>\IPC$ →
//   SMB_COM_TRANSACTION（PeekNamedPipe opcode 0x23，FID=0，\PIPE\）→
//   响应 NT status：
//     0xC0000205 STATUS_INSUFF_SERVER_RESOURCES → 未打补丁（命中上报）
//     0xC0000022 STATUS_ACCESS_DENIED / 0xC0000008 STATUS_INVALID_HANDLE → 已打补丁（不报）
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

// NT status 常量（SMB header Status 字段，小端 4 字节）
const (
	statusInsuffServerResources = 0xC0000205
	statusAccessDenied          = 0xC0000022
	statusInvalidHandle         = 0xC0000008
)

// u16/u32 小端编码（string 承载原始字节，POC 沙箱内无需 unsafe）
func u16(v uint16) string { return string([]byte{byte(v), byte(v >> 8)}) }
func u32(v uint32) string {
	return string([]byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)})
}

// smbHeader 构造 32 字节 SMB1 header（NT status 模式：Flags2 含 0x2000+0x0800+0x0001，与 nmap/msf 一致）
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
	if n <= 0 || n > 16*1024 {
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
	conn.SetDeadline(time.Now().Add(20 * time.Second))

	// ── 1. SMB1 negotiate（含 NT LM 0.12 + SMB 2.x dialect）──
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
		// SMB2/3-only 系统（\xfeSMB）不受 MS17-010 影响，直接静默跳过
		scan.Log("目标非 SMB1（SMB2/3 或非 SMB 服务），跳过 —— MS17-010 仅影响启用 SMBv1 的系统")
		return
	}

	// ── 2. 匿名 Session Setup AndX（legacy 空凭据 null session）──
	body := "\xff\x00\x00\x00" + // AndXCommand=0xff, Reserved, AndXOffset=0
		u16(0xFFFF) + u16(2) + u16(0) + u32(0) + // MaxBuffer, MaxMpx, VcNumber, SessionKey
		u16(0) + u16(0) + u16(0) // CaseInsensitivePwdLen, CaseSensitivePwdLen, Reserved
	rest := "\x00" + "\x00" + "Windows 2000 2195\x00" + "Windows 2000 5.0\x00"
	ss := smbHeader(0x73, 0, 0xFEFF, 0, 2) +
		"\x0a" + body + u16(uint16(len(rest))) + rest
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
	// TID/UID 提取（resp 为去 NBT 头的 SMB 报文，header 内 TID@24-25、UID@28-29）
	uid := uint16(resp[28]) | uint16(resp[29])<<8

	// ── 3. Tree Connect AndX 到 \\<host>\IPC$ ──
	path := "\\\\" + host + "\\IPC$"
	tbody := "\xff\x00\x00\x00" + u16(0) + u16(1) // AndX, Flags, PasswordLen=1
	trest := "\x00" + path + "\x00" + "IPC\x00"
	tc := smbHeader(0x75, 0, 0xFEFF, uid, 3) +
		"\x04" + tbody + u16(uint16(len(trest))) + trest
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
	tid := uint16(resp[24]) | uint16(resp[25])<<8

	// ── 4. SMB_COM_TRANSACTION：\PIPE\ PeekNamedPipe（opcode 0x23，FID=0）──
	// 参数区与 nmap smb-vuln-ms17-010.nse 完全一致（WordCount=16，ParameterOffset/DataOffset=0x4a）
	trans := smbHeader(0x25, tid, 0xFEFF, uid, 4) +
		"\x10" + // WordCount=16
		u16(0) + u16(0) + u16(0xFFFF) + u16(0xFFFF) + // TotalParam/TotalData/MaxParam/MaxData
		"\x00\x00" + u16(0) + u32(0) + u16(0) + // MaxSetupCount, Reserved, Flags, Timeout
		u16(0) + u16(0x004A) + u16(0) + u16(0x004A) + // ParamCount/Offset, DataCount/Offset
		"\x02\x00" + u16(0x0023) + u16(0x0000) + // SetupCount=2, PeekNamedPipe + FID=0
		u16(7) + "\\PIPE\\\x00"
	if _, err := conn.Write([]byte(nbsWrap(trans))); err != nil {
		scan.Log("发送 transaction 失败: " + err.Error())
		return
	}
	resp, err = readNbs(conn)
	if err != nil {
		scan.Log("读取 transaction 响应失败: " + err.Error())
		return
	}
	status := smbStatus(resp)
	evidence := "PeekNamedPipe(FID=0) on \\PIPE\\ via IPC$ null session, NT status=0x" + hexStatus(status)
	switch status {
	case statusInsuffServerResources:
		scan.Log(evidence + " → STATUS_INSUFF_SERVER_RESOURCES，未安装 MS17-010 补丁")
		scan.Report(scan.VulnFinding{
			Name:     "MS17-010 SMBv1 远程代码执行漏洞（EternalBlue 补丁缺失）",
			Detail:   "目标在 IPC$ 匿名会话上对 \\PIPE\\ PeekNamedPipe 探测返回 STATUS_INSUFF_SERVER_RESOURCES (0xC0000205)，表明系统启用 SMBv1 且未安装 MS17-010 补丁，可被 EternalBlue（WannaCry/NotPetya 利用链）无需认证远程代码执行。",
			Evidence: evidence + "; 响应头 hex=" + hexPreview(resp),
			Level:    "high",
			CVEId:    "CVE-2017-0144",
			Request:  hexPreview(trans),
			Response: hexPreview(resp),
		})
	case statusAccessDenied, statusInvalidHandle:
		// 已打补丁/现代系统的正常拒绝：明确不算漏洞
		scan.Log(evidence + " → 已安装 MS17-010 补丁（或系统已修复），不构成漏洞")
	default:
		scan.Log(evidence + " → 状态无法判定补丁情况，不上报")
	}
}

// hexPreview 原始报文 hex（前 96 字节，证据留痕）
func hexPreview(s string) string {
	if len(s) > 96 {
		s = s[:96]
	}
	return hex.EncodeToString([]byte(s))
}

// hexStatus NT status 16 进制（固定 8 位）
func hexStatus(v uint32) string {
	return fmt.Sprintf("%08X", v)
}
