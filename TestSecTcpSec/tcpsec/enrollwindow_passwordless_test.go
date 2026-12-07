package tcpsec

// enrollwindow_passwordless_test.go —— 「免注册口令注册」窗口（2026-11-10 新增）
//
// 这条特性的全部风险都在窗口本身：开着的时候**任何能连到控制器端口的机器都能拿到证书**。
// 所以护栏重点不是"能不能开"，而是：
//  ① 只能是 10 分钟（默认与上限都是），不给"永久敞开"的口子；
//  ② 口令模式与免口令模式**互斥**（同一个窗口槽位），切模式必须吊销旧窗口令牌；
//  ③ 关掉/到期之后立刻不再放行（一次性，不能变成长期后门）；
//  ④ 磁盘上那枚"命令行开的"窗口令牌**不能**被当成免口令窗口放行。

import (
	"testing"
	"time"
)

// newWindowTestServer 造一个只带令牌库与日志的最小 Server：
// 窗口逻辑不需要 PKI / 监听端口，这样测试不会去碰 t.TempDir 之外的资源。
func newWindowTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatalf("加载令牌库失败: %v", err)
	}
	return &Server{tokens: store, log: nopLogger{}}
}

// windowTokenCount 当前令牌库里**可用**的窗口令牌（kind=window）数量。
//
// 只数可用的：吊销是打标记而不是删记录（审计要求），把已吊销的也算进来会让"旧口令是否
// 真的失效"这件事测不出来。
func windowTokenCount(srv *Server) int {
	now := time.Now()
	n := 0
	for _, tk := range srv.tokens.List() {
		if tk.Kind == TokenKindWindow && tk.Usable(now) == nil {
			n++
		}
	}
	return n
}

func TestPasswordlessWindowLifecycle(t *testing.T) {
	srv := newWindowTestServer(t)

	st, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, Reason: "测试"})
	if err != nil {
		t.Fatalf("打开免口令窗口失败: %v", err)
	}
	if !st.Open || !st.Passwordless {
		t.Fatalf("窗口应处于免口令开放中，实际 %+v", st)
	}
	// 免口令模式**不生成口令**：Secret 必须为空，否则界面会显示一枚没人要的令牌
	if st.Secret != "" {
		t.Fatalf("免口令模式不应生成口令明文，实际 %q", st.Secret)
	}
	if n := windowTokenCount(srv); n != 0 {
		t.Fatalf("免口令模式不应创建窗口令牌，实际 %d 条", n)
	}
	// 默认时长 = 10 分钟（给两端留 5s 误差，避免调度抖动导致偶发红）
	if d := time.Until(st.ExpiresAt); d > MaxPasswordlessEnrollTTL+time.Second || d < MaxPasswordlessEnrollTTL-5*time.Second {
		t.Fatalf("默认时长应约 %s，实际 %s", MaxPasswordlessEnrollTTL, d)
	}
	// 传更长的 TTL 必须被夹到上限——这里是"不许把窗口开成永久敞开"的唯一闸门
	if st, err = srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, TTL: 5 * time.Hour, Force: true}); err != nil {
		t.Fatalf("重开免口令窗口失败: %v", err)
	}
	if d := time.Until(st.ExpiresAt); d > MaxPasswordlessEnrollTTL+time.Second {
		t.Fatalf("免口令窗口时长必须被夹到 %s，实际 %s", MaxPasswordlessEnrollTTL, d)
	}
	if !srv.PasswordlessEnrollOpen() {
		t.Fatal("窗口开着时 PasswordlessEnrollOpen 应为真")
	}
}

func TestPasswordlessWindowIsIdempotentUnlessForced(t *testing.T) {
	srv := newWindowTestServer(t)
	if _, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true}); err != nil {
		t.Fatal(err)
	}
	// 幂等：不 Force 时即使传了更短的 TTL 也不重建（否则重复点开关会把窗口不断缩短）
	b, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, TTL: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(b.ExpiresAt); d < 5*time.Minute {
		t.Fatalf("未 Force 时应保持原窗口（约 10 分钟），实际只剩 %s", d)
	}
	// Force 必须重建：GUI「重新生成口令」依赖它（命令行开的窗口只能靠重建拿到明文）
	c, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, TTL: 2 * time.Minute, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Until(c.ExpiresAt); d > 2*time.Minute+time.Second || d < 2*time.Minute-5*time.Second {
		t.Fatalf("Force=true 必须按新 TTL 重建窗口（期望约 2 分钟），实际 %s", d)
	}
}

func TestPasswordlessAndTokenModesAreMutuallyExclusive(t *testing.T) {
	srv := newWindowTestServer(t)

	// 口令模式 → 免口令：旧口令必须被吊销（否则"免口令开着、旧口令还能用"= 双开敞口）
	tokSt, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{TTL: time.Hour, Reason: "口令"})
	if err != nil {
		t.Fatalf("打开口令窗口失败: %v", err)
	}
	if tokSt.Secret == "" {
		t.Fatal("口令模式必须生成口令明文")
	}
	if n := windowTokenCount(srv); n != 1 {
		t.Fatalf("口令模式应有 1 条窗口令牌，实际 %d", n)
	}
	if _, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true}); err != nil {
		t.Fatal(err)
	}
	if n := windowTokenCount(srv); n != 0 {
		t.Fatalf("切到免口令模式必须吊销旧窗口令牌，实际仍有 %d 条", n)
	}
	if !srv.PasswordlessEnrollOpen() {
		t.Fatal("切到免口令模式后应处于免口令开放中")
	}

	// 免口令 → 口令：必须退出免口令模式（否则窗口内仍可无口令注册）
	st, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{TTL: time.Hour, Reason: "又切口令"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Passwordless {
		t.Fatal("切回口令模式后 Passwordless 必须为假")
	}
	if srv.PasswordlessEnrollOpen() {
		t.Fatal("切回口令模式后不得再放行无口令注册")
	}
}

func TestPasswordlessWindowExpiresAndCloses(t *testing.T) {
	srv := newWindowTestServer(t)
	if _, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true}); err != nil {
		t.Fatal(err)
	}
	// 到期：把到期时间挪到过去（等价于"10 分钟到了"），状态必须立刻变成关闭
	srv.win.mu.Lock()
	srv.win.expiresAt = time.Now().Add(-time.Second)
	srv.win.mu.Unlock()

	if srv.PasswordlessEnrollOpen() {
		t.Fatal("窗口到期后不得再放行无口令注册")
	}
	if st := srv.EnrollWindowStatus(); st.Open {
		t.Fatalf("窗口到期后状态应为关闭，实际 %+v", st)
	}
	// 到期后再关一次不应报错（幂等），也不应把状态搞得半开
	if err := srv.CloseEnrollWindow("幂等关闭"); err != nil {
		t.Fatalf("关闭已到期的窗口不应报错: %v", err)
	}

	// 正常关闭同样要彻底关掉
	if _, err := srv.OpenEnrollWindowEx(EnrollWindowOptions{Passwordless: true, Force: true}); err != nil {
		t.Fatal(err)
	}
	if err := srv.CloseEnrollWindow("测试关闭"); err != nil {
		t.Fatalf("关闭窗口失败: %v", err)
	}
	if srv.PasswordlessEnrollOpen() {
		t.Fatal("关闭后不得再放行无口令注册")
	}
	if st := srv.EnrollWindowStatus(); st.Open {
		t.Fatalf("关闭后状态应为关闭，实际 %+v", st)
	}
}

// TestDiskWindowTokenIsNotPasswordless 磁盘上的窗口令牌（命令行 `enroll open` 建的）属于
// **口令模式**：它绝不能被当成"免口令窗口"放行——否则只开过一次 2 小时口令窗口的控制器，
// 会在整个令牌有效期内允许任何人无口令注册。
func TestDiskWindowTokenIsNotPasswordless(t *testing.T) {
	srv := newWindowTestServer(t)
	_, tok, err := srv.tokens.CreateWithKind("", time.Hour, 0, "命令行开放注册", TokenKindWindow)
	if err != nil {
		t.Fatal(err)
	}
	if srv.PasswordlessEnrollOpen() {
		t.Fatal("磁盘窗口令牌是口令模式，不得被当作免口令窗口")
	}
	st := srv.EnrollWindowStatus()
	if !st.Open {
		t.Fatal("磁盘上有可用窗口令牌时，状态应为开放中（GUI 要显示实际状态）")
	}
	if st.Passwordless {
		t.Fatal("磁盘窗口令牌的 Passwordless 必须为假")
	}
	if st.Secret != "" {
		t.Fatal("外部窗口的明文不在本进程，Secret 必须为空")
	}
	_ = tok
}
