//go:build windows

package mitmca

// trust_windows.go —— Windows 信任库安装（2026-09-23 新增；2026-10-16 改为**全程无 UI**）
//
// ============================================================================
// 为什么不再碰「当前用户 Root」（2026-10-16 用户实机报障）
// ============================================================================
// 用户在 Windows 上看到系统弹出的"是否信任该证书/安全警告"确认框，且**一部分用户看不到这个框**
// （框被挡在其它窗口之后 / 无桌面会话）——表现就是"点了自动安装，然后一直失败"。
//
// 该确认框的来源是**向当前用户 Root 存储写入证书**：Windows 要求用户逐张确认写入自己信任库的
// 根证书（确认过的根会被放进 ProtectedRoots 存储）。旧实现"本机级被拒 → 退当前用户"正好踩中它。
// 现在**只写本机级**（LocalMachine\Root：系统级信任库，写入不需要任何用户确认），
// 权限不足就明确报"需要管理员"，由 GUI 提示用户以管理员身份运行 —— 不再用会弹框的路径兜底。
//
// ============================================================================
// 两条路径（都只写本机级、都没有任何 UI）
// ============================================================================
//  1. **cryptoapi**（首选）：CertOpenStore + CertAddEncodedCertificateToStore，
//     即"导入证书向导"背后的同一组 API，但不带 CryptUI（不弹向导/确认框）；
//     返回值能精确区分"权限不足"。用 CERT_STORE_ADD_REPLACE_EXISTING 保证幂等。
//  2. **certutil**（兜底）：`certutil -addstore -f Root <证书>` —— 微软文档给出的自动化导入
//     方式（命令行非交互）。**不能**带 `-user`（那会回到用户级弹框），也**没有** `-silent`
//     （本机 certutil 实测：`certutil -silent -?` 报"异常的 -Silent 选项"），`-f` 即强制覆盖。
//
// 为什么强调 LocalMachine\Root：Chrome/Edge 在 Windows 上读的就是系统存储。

import (
	"encoding/pem"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// crypt32.dll 中未被 x/sys 包装的函数（其余用 x/sys 现成的封装）
var (
	crypt32                = windows.NewLazySystemDLL("crypt32.dll")
	procCertAddEncodedCert = crypt32.NewProc("CertAddEncodedCertificateToStore")
)

const (
	// CERT_STORE_PROV_SYSTEM_W：以"系统存储名"打开存储（para 传宽字符串 "ROOT"）
	certStoreProvSystemW = 10
	// CERT_SYSTEM_STORE_LOCAL_MACHINE：本机级存储（所有用户）。
	// ⚠️ 不要引入 CERT_SYSTEM_STORE_CURRENT_USER(0x00010000)：用户级 Root 会弹系统确认框。
	certStoreLocalMachine = 0x00020000

	x509AsnEncoding  = 0x00000001
	pkcs7AsnEncoding = 0x00010000

	// CERT_STORE_ADD_REPLACE_EXISTING：已存在则替换（幂等安装的关键）
	certStoreAddReplaceExisting = 3
)

// Windows 三条结局的兜底文案（GUI 优先按 Code 渲染本地化文案；这里供节点日志与旧 GUI 展示）
const (
	msgWinInstalled = "已安装到「受信任的根证书颁发机构（本地计算机）」，所有用户与所有浏览器（Chrome/Edge/新版 Firefox）均生效"
	msgWinNeedAdmin = "安装失败：需要管理员权限。请右键「以管理员身份运行」扫描节点程序后重试，" +
		"或点击下载页手动导入证书（导入到「受信任的根证书颁发机构」）"
	msgWinFailed = "安装失败：系统拒绝写入证书存储。请以管理员身份重试，或点击下载页手动导入证书"
)

func installWindows(certPath string) *InstallResult {
	res := &InstallResult{Method: "cryptoapi"}

	der, err := readCertDER(certPath)
	if err != nil {
		res.Code = CodeFailed
		res.Message = fmt.Sprintf("读取根证书失败: %v", err)
		return res
	}

	// ① 本机级（所有用户）——写入不需要用户确认，不会弹任何框
	err = addCertToStore(der, certStoreLocalMachine, "ROOT")
	if err == nil {
		res.OK = true
		res.Code = CodeOK
		res.Message = msgWinInstalled
		res.Tried = append(res.Tried, "LocalMachine\\Root")
		return res
	}
	res.Tried = append(res.Tried, "LocalMachine\\Root: "+err.Error())
	res.NeedRoot = isPermissionErr(err, err.Error())

	// ② certutil 兜底：同一本机级存储、命令行非交互（-f 强制覆盖；不带 -user）
	res.Method = "certutil"
	out, cerr := runQuiet("certutil", "-addstore", "-f", "Root", certPath)
	if cerr == nil {
		res.OK = true
		res.Code = CodeOK
		res.Message = msgWinInstalled
		res.Tried = append(res.Tried, "certutil -addstore -f Root")
		return res
	}
	res.Tried = append(res.Tried, "certutil -addstore -f Root: "+out)
	if !res.NeedRoot {
		res.NeedRoot = isPermissionErr(cerr, out)
	}

	// ③ 两条路都失败：按"能否靠提权解决"给可操作结论（GUI 侧同代码有本地化文案）
	if res.NeedRoot {
		res.Code = CodeNeedRoot
		res.Message = msgWinNeedAdmin
	} else {
		res.Code = CodeFailed
		res.Message = msgWinFailed
	}
	return res
}

// addCertToStore 把 DER 证书加入指定系统存储（幂等：已存在则替换）。
func addCertToStore(der []byte, storeFlag uintptr, storeName string) error {
	namePtr, err := windows.UTF16PtrFromString(storeName)
	if err != nil {
		return err
	}

	store, err := windows.CertOpenStore(
		uintptr(certStoreProvSystemW),
		0,
		0,
		uint32(storeFlag),
		uintptr(unsafe.Pointer(namePtr)),
	)
	if err != nil || store == 0 {
		return fmt.Errorf("打开证书存储 %s 失败: %v", storeName, err)
	}
	defer windows.CertCloseStore(store, 0)

	if len(der) == 0 {
		return fmt.Errorf("证书内容为空")
	}

	ret, _, callErr := procCertAddEncodedCert.Call(
		uintptr(store),
		uintptr(x509AsnEncoding|pkcs7AsnEncoding),
		uintptr(unsafe.Pointer(&der[0])),
		uintptr(len(der)),
		uintptr(certStoreAddReplaceExisting),
		0,
	)
	if ret == 0 {
		return fmt.Errorf("向 %s 写入证书失败: %v", storeName, callErr)
	}
	return nil
}

// readCertDER 读 PEM 证书并解出 DER（cryptoapi 只接受 DER）
func readCertDER(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if block, _ := pem.Decode(raw); block != nil {
		return block.Bytes, nil
	}
	// 也可能是裸 DER（极少数手工放置的文件）
	if len(raw) > 0 && raw[0] == 0x30 {
		return raw, nil
	}
	return nil, fmt.Errorf("%s 不是合法的 PEM/DER 证书", path)
}
