package confType

// passiveClean_test.go —— 扫描节点「被动流量超期判定」单元测试（2026-10-09）
//
// 只测**纯判定**（不碰文件系统 / 不碰 GConf）：`ExpiredPassiveTaskIdes` 是本端定时器的核心口径，
// 它错了就会"该清的没清"或"不该清的清掉"，两者都不报错、只表现为磁盘/内存异常。
//
// 运行：cd TestSecScanClient && GOWORK=off go test ./confType/ -run PassiveClean

import (
	"testing"
	"time"
)

func TestPassiveDaysRoundTrip(t *testing.T) {
	defer SetPassiveDays(passiveDefaultDays) // 复位，避免污染同包其它用例

	SetPassiveDays(3)
	if got := PassiveDays(); got != 3 {
		t.Fatalf("PassiveDays 应为 3，实际 %d", got)
	}
	SetPassiveDays(0)
	if got := PassiveDays(); got != 0 {
		t.Fatalf("PassiveDays 应为 0（<=0 表示不自动清理），实际 %d", got)
	}
}

func TestExpiredPassiveTaskIdes(t *testing.T) {
	defer func() {
		SetPassiveDays(passiveDefaultDays)
		passiveTouchMu.Lock()
		passiveTouch = make(map[string]int64)
		passiveTouchMu.Unlock()
	}()

	SetPassiveDays(7)

	passiveTouchMu.Lock()
	passiveTouch = make(map[string]int64)
	// "老任务"：30 天没动过 ⇒ 必然超期
	passiveTouch["old-task"] = time.Now().AddDate(0, 0, -30).Unix()
	passiveTouchMu.Unlock()

	TouchPassiveTraffic("fresh-task") // 刚刚活跃 ⇒ 不应超期
	TouchPassiveTraffic("")           // 空 TaskIde 不登记

	got := ExpiredPassiveTaskIdes(time.Now())
	if len(got) != 1 || got[0] != "old-task" {
		t.Fatalf("超期列表应为 [old-task]，实际 %v", got)
	}

	// 保留期 <=0：一律不清理（用户在设置页显式关掉）
	SetPassiveDays(0)
	if expired := ExpiredPassiveTaskIdes(time.Now()); len(expired) != 0 {
		t.Fatalf("保留期 <=0 时不应清理，实际 %v", expired)
	}
	SetPassiveDays(-1)
	if expired := ExpiredPassiveTaskIdes(time.Now()); len(expired) != 0 {
		t.Fatalf("保留期 -1 时不应清理，实际 %v", expired)
	}
}

func TestForgetPassiveTouchRemovesEntry(t *testing.T) {
	defer func() {
		passiveTouchMu.Lock()
		passiveTouch = make(map[string]int64)
		passiveTouchMu.Unlock()
	}()

	TouchPassiveTraffic("t-x")
	ForgetPassiveTouch("t-x")

	passiveTouchMu.Lock()
	_, ok := passiveTouch["t-x"]
	passiveTouchMu.Unlock()
	if ok {
		t.Fatal("ForgetPassiveTouch 未清掉登记（该任务的被动流量已被整体清理，再留着会被误判为活跃）")
	}
}
