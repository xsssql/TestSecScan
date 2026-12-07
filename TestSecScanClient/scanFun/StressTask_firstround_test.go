package scanFun

// 首轮明细边界测试（2026-11-02）：cycle 持续施压模式下只有全局序号 < RoundSize 的请求
// 采集明细（列表仅显示第一轮），后续轮次照常施压/计数但不进结果表。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

func TestStressWithinFirstRound(t *testing.T) {
	// roundSize=0：不限制（total/even 模式）
	tk := &stressTask{}
	if !tk.withinFirstRound(1_000_000) {
		t.Fatal("roundSize=0 时应恒为第一轮")
	}

	// 单分片：seq 1..N 属于第一轮，N+1 起不属于
	tk = &stressTask{roundSize: 100, plan: conf.StressNodePlan{ShardIndex: 0, ShardTotal: 1}}
	if !tk.withinFirstRound(1) || !tk.withinFirstRound(100) {
		t.Fatal("单分片 seq<=100 应为第一轮")
	}
	if tk.withinFirstRound(101) {
		t.Fatal("单分片 seq=101 不应为第一轮")
	}

	// 多分片（2 分片）：全局号 g=(seq-1)*2+shardIdx，roundSize=100 → 每分片 50 行
	tk = &stressTask{roundSize: 100, plan: conf.StressNodePlan{ShardIndex: 0, ShardTotal: 2}}
	if !tk.withinFirstRound(50) || tk.withinFirstRound(51) {
		t.Fatal("分片0 应为 seq<=50")
	}
	tk = &stressTask{roundSize: 100, plan: conf.StressNodePlan{ShardIndex: 1, ShardTotal: 2}}
	if !tk.withinFirstRound(50) || tk.withinFirstRound(51) {
		t.Fatal("分片1 应为 seq<=50")
	}
}
