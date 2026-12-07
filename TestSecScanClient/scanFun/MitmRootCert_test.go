package scanFun

// MitmRootCert_test.go —— 节点侧 MITM 根证书链路的回归守卫（2026-09-23）
//
// 覆盖三类"错了会静默出问题"的点：
//  1. **下载页只认新文件名**：root.cer / TestSecscan.pem / TestSecscan.key 是用户指定的，
//     改名会同时影响下载页与系统信任库安装（有回归价值）；
//  2. **ApplyRootCert 幂等**：节点每次注册都会收到同一条下发指令，指纹一致时
//     不能再写盘/重启代理（否则用户会看到"节点一上线被动代理就断一下"）；
//  3. **坏证书必须被拒**：证书与私钥不匹配若被接受，代理能起来但握手全失败，
//     现场表现为"装成功了却抓不到包"，比直接失败难查得多。

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TestSecTcpSec/mitmca"
)

// withTempCertDir 把 mitm 证书目录临时指向 t.TempDir()。
//
// GetCertPath() 读的是运行目录下的 ScanConfig，测试不能往仓库目录写证书，
// 故通过改运行目录 + 还原的方式隔离（T.GetRunPath 依赖 CWD）。
func withTempCertDir(t *testing.T) string {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		mitmca.Reset()
		_ = os.Chdir(orig)
	})
	return filepath.Join(dir, "ScanConfig")
}

func TestApplyRootCertRejectsBadBundle(t *testing.T) {
	withTempCertDir(t)

	// 证书与私钥不匹配：必须拒绝且不落盘
	a, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	other, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	bad := &mitmca.Bundle{CertPEM: a.CertPEM, KeyPEM: other.KeyPEM}

	applied, restart, err := ApplyRootCert(bad)
	if err == nil {
		t.Fatal("证书与私钥不匹配的 Bundle 应被拒绝")
	}
	if applied || restart {
		t.Fatalf("被拒绝的证书不应改变状态: applied=%v restart=%v", applied, restart)
	}
}

func TestApplyRootCertIdempotent(t *testing.T) {
	dir := withTempCertDir(t)

	bundle, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}

	applied, _, err := ApplyRootCert(bundle)
	if err != nil {
		t.Fatalf("首次应用失败: %v", err)
	}
	if !applied {
		t.Fatal("首次应用本地没有证书时应返回 applied=true")
	}

	// 第二次收到同一张：不应再应用（节点每次注册都会收到同一条指令）
	applied2, restart2, err := ApplyRootCert(bundle)
	if err != nil {
		t.Fatalf("二次应用失败: %v", err)
	}
	if applied2 || restart2 {
		t.Fatalf("指纹一致时不应重复应用/重启: applied=%v restart=%v", applied2, restart2)
	}

	// 磁盘上三个文件都应存在（下载页与信任库安装依赖它们）
	for _, name := range []string{mitmca.CertFileCer, mitmca.CertFilePEM, mitmca.KeyFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("应用后应存在 %s: %v", name, err)
		}
	}

	// 指纹应记录为"控制器下发"
	if src := getCertSource(); src != "controller" {
		t.Fatalf("应用控制器下发证书后来源应为 controller，实际 %q", src)
	}
}

func TestApplyRootCertReplacesDifferentCert(t *testing.T) {
	withTempCertDir(t)

	first, _ := mitmca.Generate()
	if applied, _, err := ApplyRootCert(first); err != nil || !applied {
		t.Fatalf("首次应用失败: applied=%v err=%v", applied, err)
	}

	second, _ := mitmca.Generate()
	applied, _, err := ApplyRootCert(second)
	if err != nil {
		t.Fatalf("换证书失败: %v", err)
	}
	if !applied {
		t.Fatal("换成另一张证书时应返回 applied=true")
	}
	if got := mitmca.CurrentFingerprint(); got != second.Fingerprint() {
		t.Fatalf("换证书后当前指纹应为 %s，实际 %s", second.Fingerprint(), got)
	}
}

func TestCurrentRootCertStatusReady(t *testing.T) {
	withTempCertDir(t)

	// 未初始化：Ready 必须为 false（下载页据此显示"证书尚未生成"）
	mitmca.Reset()
	if st := CurrentRootCertStatus(); st.Ready {
		t.Fatal("本地无证书时 Ready 应为 false")
	}

	bundle, _ := mitmca.Generate()
	if _, _, err := ApplyRootCert(bundle); err != nil {
		t.Fatal(err)
	}

	st := CurrentRootCertStatus()
	if !st.Ready {
		t.Fatal("已应用证书后 Ready 应为 true")
	}
	if st.Fingerprint != bundle.Fingerprint() {
		t.Fatalf("状态指纹应为 %s，实际 %s", bundle.Fingerprint(), st.Fingerprint)
	}
	if len(st.CertPEM) == 0 {
		t.Fatal("状态里应带证书 PEM（下载页需要）")
	}
}

func TestProxySelfHostAliases(t *testing.T) {
	// 用户要求的入口：http://tss 与 http://testsecscan 必须都被识别为"访问代理自身"
	for _, host := range []string{"tss", "testsecscan", "testsec", "TSS", "TestSecScan"} {
		if !proxySelfHostAliases[toLowerASCII(host)] {
			t.Fatalf("别名 %s 未被识别为访问代理自身", host)
		}
	}
	if proxySelfHostAliases["example.com"] {
		t.Fatal("普通域名不应被当成访问代理自身")
	}
}

// toLowerASCII 只处理 ASCII（别名都是 ASCII，不引 strings 以避免与生产代码风格分叉）
func toLowerASCII(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'A' && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
	return string(b)
}

func TestProxyHostOnlyNormalizesWildcard(t *testing.T) {
	cases := map[string]string{
		"0.0.0.0:8891":      "127.0.0.1", // 通配地址不能在 hosts 里指向
		"127.0.0.1:8891":    "127.0.0.1",
		"192.168.1.10:8891": "192.168.1.10",
		"[::]:8891":         "127.0.0.1",
	}
	for in, want := range cases {
		if got := proxyHostOnly(in); got != want {
			t.Fatalf("proxyHostOnly(%q) 应为 %q，实际 %q", in, want, got)
		}
	}
}

func TestCertDownloadPageUsesNewFileNames(t *testing.T) {
	bundle, _ := mitmca.Generate()
	html := buildCertDownloadPage(bundle.CertPEM, "0.0.0.0:8891", bundle.Fingerprint(), "controller", GMRootCertStatus{})

	// 下载文件名必须是用户指定的两个名字
	for _, want := range []string{"root.cer", "TestSecscan.pem"} {
		if !containsStr(html, want) {
			t.Fatalf("下载页应包含文件名 %s", want)
		}
	}
	// 旧的硬编码名字不得再出现
	for _, bad := range []string{"TestSecScan-CA.crt", "TestSecScan-CA.pem", "mitmproxy-ca"} {
		if containsStr(html, bad) {
			t.Fatalf("下载页不应再出现旧文件名 %s", bad)
		}
	}
	// 用户要求的 tss / testsecscan 入口说明必须在页面上
	for _, want := range []string{"http://tss", "http://testsecscan", "hosts"} {
		if !containsStr(html, want) {
			t.Fatalf("下载页应包含别名说明 %s", want)
		}
	}
	// RHEL 系的刷新命令（用户环境可能是 CentOS/统信/麒麟）
	if !containsStr(html, "update-ca-trust") {
		t.Fatal("下载页应包含 update-ca-trust 备选步骤")
	}
}

// TestCertDownloadPageAndroidZeroFile 守卫 Android 页签的 .0 证书下载（2026-10-28）。
//
// Android 系统证书库只认 <subject_hash_old>.0 这个文件名，旧流程要用户装 openssl 再改名。
// 这里钉死：文件名由当前证书自动算出、下载内容与 root.cer 完全一致、页面给出放置路径。
func TestCertDownloadPageAndroidZeroFile(t *testing.T) {
	bundle, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	want, err := mitmca.AndroidCertFileName(bundle.CertPEM)
	if err != nil {
		t.Fatalf("计算 Android 证书文件名失败: %v", err)
	}

	html := buildCertDownloadPage(bundle.CertPEM, "0.0.0.0:8890", bundle.Fingerprint(), "controller", GMRootCertStatus{})

	// Sprintf 参数错位会在这类大模板里静默产出 %!s(MISSING)，必须拦住
	if containsStr(html, "%!") {
		t.Fatal("下载页存在 fmt 占位符替换失败（%!...）")
	}

	if !containsStr(html, `id="download-android"`) {
		t.Fatal("Android 页签应有 .0 证书下载按钮")
	}
	if !containsStr(html, `bind('download-android'`) {
		t.Fatal(".0 下载按钮必须绑定下载动作")
	}
	// 文件名（按钮文案 + 下载文件名）必须是自动算出的 <hash>.0
	if !containsStr(html, "⬇ "+want) || !containsStr(html, `"`+want+`"`) {
		t.Fatalf("页面应展示并下载自动计算的文件名 %s", want)
	}

	// 三个按钮下载的是**同一份证书**（.0 只是换名字，内容不转码）
	certB64 := base64.StdEncoding.EncodeToString(bundle.CertPEM)
	if n := strings.Count(html, certB64); n < 3 {
		t.Fatalf("root.cer / TestSecscan.pem / .0 应携带同一份证书内容，实际 base64 出现 %d 次", n)
	}

	// 系统证书库路径必须写清楚（否则用户拿到 .0 也不知道放哪）
	for _, wantPath := range []string{"/system/etc/security/cacerts/", "/apex/com.android.conscrypt/cacerts/"} {
		if !containsStr(html, wantPath) {
			t.Fatalf("Android 安装步骤应包含系统证书库路径 %s", wantPath)
		}
	}
}

func TestCertNotReadyPage(t *testing.T) {
	html := buildCertNotReadyPage()
	if !containsStr(html, "证书尚未生成") || !containsStr(html, "Certificate Not Generated") {
		t.Fatal("未就绪页面应含中英双语提示")
	}
}

func containsStr(hay, needle string) bool {
	return len(needle) == 0 || indexOfStr(hay, needle) >= 0
}

func indexOfStr(hay, needle string) int {
	n, m := len(hay), len(needle)
	if m == 0 {
		return 0
	}
	for i := 0; i+m <= n; i++ {
		if hay[i:i+m] == needle {
			return i
		}
	}
	return -1
}

// TestMitmCertSyncCommandNames 与控制器 dispatch/MitmRootCert.go 的常量逐字一致。
func TestMitmCertSyncCommandNames(t *testing.T) {
	if cmdMitmCertNeedUpload != "MitmCertNeedUpload" {
		t.Errorf("cmdMitmCertNeedUpload = %q，期望 MitmCertNeedUpload", cmdMitmCertNeedUpload)
	}
	if cmdUploadMitmRootCert != "UploadMitmRootCert" {
		t.Errorf("cmdUploadMitmRootCert = %q，期望 UploadMitmRootCert", cmdUploadMitmRootCert)
	}
	if cmdSaveMitmGMRootCert != "SaveMitmGMRootCert" {
		t.Errorf("cmdSaveMitmGMRootCert = %q，期望 SaveMitmGMRootCert", cmdSaveMitmGMRootCert)
	}
}

// TestCertDownloadPageGM 守卫国密根证书下载区块（2026-11-03）。
//
// 国密站点使用独立信任链：下载页必须同时提供 GMroot.cer / TestSecscan-GM.pem，
// 且两张证书的内容不能张冠李戴（各自 base64 至少出现 2 次：两个按钮）。
func TestCertDownloadPageGM(t *testing.T) {
	rsaBundle, err := mitmca.Generate()
	if err != nil {
		t.Fatal(err)
	}
	gmBundle, err := mitmca.GenerateGM()
	if err != nil {
		t.Fatal(err)
	}
	gmAndroid, err := mitmca.GMAndroidCertFileName(gmBundle.CertPEM)
	if err != nil {
		t.Fatalf("计算国密 Android 证书文件名失败: %v", err)
	}
	gmStatus := GMRootCertStatus{
		Ready:       true,
		Fingerprint: gmBundle.Fingerprint(),
		CertPEM:     gmBundle.CertPEM,
		Source:      "controller",
	}

	html := buildCertDownloadPage(rsaBundle.CertPEM, "0.0.0.0:8892", rsaBundle.Fingerprint(), "controller", gmStatus)
	if containsStr(html, "%!") {
		t.Fatal("下载页存在 fmt 占位符替换失败（%!...）")
	}
	for _, want := range []string{"GMroot.cer", "TestSecscan-GM.pem", "download-gm-crt", "download-gm-pem", "download-gm-android", gmAndroid, gmStatus.Fingerprint} {
		if !containsStr(html, want) {
			t.Fatalf("国密下载区块应包含 %s", want)
		}
	}
	gmB64 := base64.StdEncoding.EncodeToString(gmBundle.CertPEM)
	if n := strings.Count(html, gmB64); n < 3 {
		// 两个按钮 + Android（.0）共用同一份证书内容
		t.Fatalf("国密下载按钮应携带同一份证书，实际 base64 出现 %d 次", n)
	}
	rsaB64 := base64.StdEncoding.EncodeToString(rsaBundle.CertPEM)
	if !strings.Contains(html, rsaB64) {
		t.Fatal("普通根证书下载内容丢失")
	}
	if gmB64 == rsaB64 {
		t.Fatal("国密证书与普通证书不应是同一份")
	}
}
