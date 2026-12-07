package mitmca

// trust_test.go —— 信任库安装的口径护栏（2026-10-16）
//
// 用户实机报障：Windows 上安装根证书时会弹系统"是否信任该证书"确认框，一部分用户看不到这个框
// ⇒ 点了自动安装却永远失败。该确认框的来源是**向当前用户 Root 存储写入**根证书
// （Windows 对用户级根证书要求逐张确认）。现在只写本机级（写入不需要确认，也没有任何 UI）。
//
// 这类「路径选择错了」不报错、只表现为现场弹框，因此用**源码级护栏**钉住；
// 权限判定（把"需要管理员"与其它失败区分开）与短代码契约用常规单测。

import (
	"os"
	"strings"
	"testing"
)

// TestWindowsInstallerOnlyWritesMachineStore Windows 安装器只写本机级存储、且无任何 UI 路径
func TestWindowsInstallerOnlyWritesMachineStore(t *testing.T) {
	raw, err := os.ReadFile("trust_windows.go")
	if err != nil {
		t.Fatalf("读取 trust_windows.go 失败: %v", err)
	}
	src := string(raw)

	// ① 必须写本机级
	if !strings.Contains(src, "addCertToStore(der, certStoreLocalMachine") {
		t.Fatal("必须向 LocalMachine\\Root 写入（系统级信任库，所有用户生效）")
	}
	// ② 不得再写用户级：用户级 Root 会弹系统确认框（用户报障的根因）
	if strings.Contains(src, "certStoreCurrentUser") {
		t.Fatal("trust_windows.go 不得引用 certStoreCurrentUser —— 用户级 Root 写入会弹「是否信任该证书」确认框")
	}
	// ③ certutil 兜底必须是非交互的强制安装：-addstore -f Root，且**不能**带 -user
	if !strings.Contains(src, `"-addstore", "-f", "Root"`) {
		t.Fatal("certutil 兜底必须带 -f（强制覆盖）且写本机 Root")
	}
	if strings.Contains(src, `"-user"`) {
		t.Fatal("certutil 不得带 -user（用户级会弹确认框）")
	}
	// ④ 不得带 -silent：certutil 不支持该选项（实测 `certutil -silent -?` 报"异常的 -Silent 选项"），
	//    带上会让整条命令直接失败
	if strings.Contains(src, `"-silent"`) {
		t.Fatal("certutil 没有 -silent 选项（实测报错），静默性由 -addstore 本机级本身保证")
	}
	// ⑤ 权限不足的结论必须可操作（用户口径：提示以管理员权限运行）
	if !strings.Contains(src, "以管理员身份运行") {
		t.Fatal("权限不足的说明必须包含「以管理员身份运行」的操作指引")
	}
	// ⑥ 三种结局都要带短代码（GUI 按代码渲染本地化文案）
	for _, code := range []string{"res.Code = CodeOK", "res.Code = CodeNeedRoot", "res.Code = CodeFailed"} {
		if !strings.Contains(src, code) {
			t.Fatalf("Windows 安装器缺少结果短代码赋值 %q", code)
		}
	}
}

// TestInstallCodeConstantsStable 短代码取值是**跨端契约**（GUI 按这些值映射语言键），不得随手改
func TestInstallCodeConstantsStable(t *testing.T) {
	want := map[string]string{
		CodeOK:        "ok",
		CodeOKPartial: "ok-partial",
		CodeOKUser:    "ok-user",
		CodeNeedRoot:  "need-root",
		CodeFailed:    "failed",
		CodeNoCert:    "no-cert",
	}
	for got, expect := range want {
		if got != expect {
			t.Fatalf("短代码取值变更会打断 GUI 文案映射（Tests/certInstallCode.test.ts 会失败）：%q != %q", got, expect)
		}
	}
}

// TestIsPermissionErrMatchesLocalizedOutputs 权限判定：英文/中文/本地化输出都要认出来
//
// 为什么要专门测：把它误判成"普通失败"，用户就看不到"请以管理员/root 运行"这条**可操作**指引。
func TestIsPermissionErrMatchesLocalizedOutputs(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want bool
	}{
		{"windows 英文拒绝访问", "CertUtil: -addstore command FAILED: 0x80070005 (WIN32: 5 ERROR_ACCESS_DENIED) Access is denied.", true},
		{"windows 中文拒绝访问", "拒绝访问。", true},
		{"linux 权限不足", "cp: cannot create regular file '/usr/local/share/ca-certificates/x.crt': Permission denied", true},
		{"需要管理员（本地化关键词）", "需要管理员权限才能写入证书存储", true},
		{"非权限类失败（证书格式错）", "certutil: 该证书文件无效或已损坏", false},
	}
	for _, c := range cases {
		if got := isPermissionErr(errNoop{}, c.out); got != c.want {
			t.Errorf("%s: isPermissionErr()=%v, want %v", c.name, got, c.want)
		}
	}
	if isPermissionErr(nil, "") {
		t.Error("err 为 nil 时不应判为权限错误")
	}
}

// errNoop 非 nil、非 os.ErrPermission 的普通错误（用于驱动关键词分支）
type errNoop struct{}

func (errNoop) Error() string { return "some failure" }

// TestInstallSystemRootWithoutCertReturnsNoCertCode 本机没有根证书文件时给出 no-cert 代码
// （GUI 据此提示"先启动一次被动流量监听生成证书"，而不是笼统的"安装失败"）
func TestInstallSystemRootWithoutCertReturnsNoCertCode(t *testing.T) {
	res := InstallSystemRoot(t.TempDir())
	if res == nil {
		t.Fatal("InstallSystemRoot 任何时候都不该返回 nil")
	}
	if res.OK || res.Code != CodeNoCert {
		t.Fatalf("缺证书文件时应为 no-cert 失败，实际 OK=%v Code=%q Message=%q", res.OK, res.Code, res.Message)
	}
}
