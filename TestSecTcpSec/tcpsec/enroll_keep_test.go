package tcpsec

// enroll_keep_test.go —— 令牌库跨进程写/保留指定窗口令牌（2026-11-04 新增）
//
// 背景：控制器运行期间运维用命令行新增/吊销令牌，命令行是**另一个进程**。
// 旧实现所有 mutator 都不 reload 就整表落盘，后写者会把先写者新增的令牌覆盖掉。
// 这里钉住：改动前必须感知外部变化；启动清理要能只保留指定 ID。

import (
	"testing"
	"time"
)

func TestRevokeAllOfKindExceptKeepsID(t *testing.T) {
	store, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, keep, err := store.CreateWithKind("", time.Hour, 0, "keep", TokenKindWindow)
	if err != nil {
		t.Fatal(err)
	}
	_, drop, err := store.CreateWithKind("", time.Hour, 0, "drop", TokenKindWindow)
	if err != nil {
		t.Fatal(err)
	}
	_, otherKind, err := store.CreateWithKind("", time.Hour, 0, "token", "")
	if err != nil {
		t.Fatal(err)
	}

	n := store.RevokeAllOfKindExcept(TokenKindWindow, keep.ID)
	if n != 1 {
		t.Fatalf("RevokeAllOfKindExcept 应吊销 1 条，实际 %d", n)
	}
	if !store.UsableByID(keep.ID) {
		t.Fatal("被保留的窗口令牌不应被吊销")
	}
	if store.UsableByID(drop.ID) {
		t.Fatal("其它窗口令牌应被吊销")
	}
	if !store.UsableByID(otherKind.ID) {
		t.Fatal("不同 kind 的令牌不应被误吊销")
	}
}

func TestUsableByID(t *testing.T) {
	store, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, tok, err := store.CreateWithKind("", time.Hour, 0, "x", "")
	if err != nil {
		t.Fatal(err)
	}
	if !store.UsableByID(tok.ID) {
		t.Fatal("新令牌应可用")
	}
	if store.UsableByID("nope") || store.UsableByID("") {
		t.Fatal("不存在的 ID 不应可用")
	}
	if err := store.Revoke(tok.ID); err != nil {
		t.Fatal(err)
	}
	if store.UsableByID(tok.ID) {
		t.Fatal("已吊销令牌不应可用")
	}
}

// TestMutatorsReloadExternalChanges 模拟两个进程共享 enroll.json：
// A 先启动并创建 t1；B 后启动创建 t2；A 再吊销 t1 时不能把 t2 覆盖掉。
func TestMutatorsReloadExternalChanges(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, t1, err := a.CreateWithKind("", time.Hour, 0, "t1", "")
	if err != nil {
		t.Fatal(err)
	}

	// B 是另一个"进程"（独立 TokenStore 实例），启动时磁盘上已有 t1
	b, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, t2, err := b.CreateWithKind("", time.Hour, 0, "t2", "")
	if err != nil {
		t.Fatal(err)
	}

	// A 的内存里还没有 t2；吊销 t1 时若不 reload，会把 t2 整表覆盖掉
	if err := a.Revoke(t1.ID); err != nil {
		t.Fatal(err)
	}

	c, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.UsableByID(t1.ID) {
		t.Fatal("t1 应已被吊销")
	}
	if !c.UsableByID(t2.ID) {
		t.Fatal("t2 被 A 的旧快照覆盖，跨进程写丢令牌")
	}
}

// TestConsumeReloadsExternalChanges 注册消费（Consume）同样不能覆盖外部新增令牌。
func TestConsumeReloadsExternalChanges(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, t1, err := a.CreateWithKind("", time.Hour, 2, "t1", "")
	if err != nil {
		t.Fatal(err)
	}

	b, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, t2, err := b.CreateWithKind("", time.Hour, 0, "t2", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := a.Consume(t1.ID); err != nil {
		t.Fatal(err)
	}
	c, err := LoadOrCreateTokenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !c.UsableByID(t2.ID) {
		t.Fatal("t2 被 Consume 的旧快照覆盖")
	}
}

func TestEnrollWindowStatusFindsDiskWindow(t *testing.T) {
	store, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, tok, err := store.CreateWithKind("", time.Hour, 0, "命令行开放注册", TokenKindWindow)
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{tokens: store}
	st := srv.EnrollWindowStatus()
	if !st.Open {
		t.Fatal("磁盘上有可用窗口令牌时，GUI 状态不应显示已关闭")
	}
	if st.Secret != "" {
		t.Fatal("外部窗口的明文不在本进程，Secret 必须为空")
	}
	if st.Reason != "命令行开放注册" {
		t.Fatalf("Reason = %q", st.Reason)
	}

	_ = store.Revoke(tok.ID)
	if st := srv.EnrollWindowStatus(); st.Open {
		t.Fatal("令牌吊销后窗口状态应为关闭")
	}
}

// OwnsSecret（2026-11-15）：只回答"这枚明文令牌是不是本库签发的"，不论可用性/角色。
// 控制器补写循环用它保护运维自建的每节点令牌（见 controller dispatch/TcpSecBootstrap.go）。
func TestOwnsSecret(t *testing.T) {
	store, err := LoadOrCreateTokenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret, tok, err := store.Create(RoleScan, time.Hour, 0, "own")
	if err != nil {
		t.Fatal(err)
	}
	if !store.OwnsSecret(secret) {
		t.Fatal("本库签发的明文令牌应判定为 owns")
	}
	// 吊销后仍算"我签发的"（语义与 Validate 的可用性判断解耦）
	if tokErr := store.Revoke(tok.ID); tokErr != nil {
		t.Fatalf("吊销失败: %v", tokErr)
	}
	if !store.OwnsSecret(secret) {
		t.Fatal("已吊销的本库令牌仍应判定为 owns（保护运维意志）")
	}
	if store.OwnsSecret("tss1_not_ours_not_ours_not_ours_not_ours12") {
		t.Fatal("外来令牌不得判定为 owns")
	}
	if store.OwnsSecret("") || store.OwnsSecret("   ") {
		t.Fatal("空令牌不得判定为 owns")
	}
}
