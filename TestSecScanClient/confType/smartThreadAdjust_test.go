package confType

// smartThreadAdjust_test.go —— 「智能调节线程」开关的跨版本/旧数据兼容护栏（2026-10-21）
//
// 关键约束：该开关只存任务 JsonText，**不新增数据库列**。旧部署/旧任务/旧控制器下发的
// JsonText 都没有这个字段，反序列化后为 nil —— 必须按「开启」处理（与历史行为一致），
// 否则升级后所有旧任务会突然变成固定并发。显式 false 才是关闭。

import (
	"encoding/json"
	"testing"
)

func TestSmartThreadAdjustDefaultsOnForOldTaskJSON(t *testing.T) {
	// 旧任务：JsonText 里没有 SmartThreadAdjust
	var oldTask NewWebScanTaskConfig
	if err := json.Unmarshal([]byte(`{"TaskIde":"t-old","ScanConcurrency":10}`), &oldTask); err != nil {
		t.Fatalf("旧任务 JSON 解析失败: %v", err)
	}
	if oldTask.SmartThreadAdjust != nil {
		t.Fatalf("旧任务该字段应为 nil，实际 %v", *oldTask.SmartThreadAdjust)
	}
	if !oldTask.SmartThreadAdjustEnabled() {
		t.Fatal("旧任务缺少字段时必须默认开启（与升级前行为一致）")
	}

	// 显式 true / false
	var onTask NewWebScanTaskConfig
	if err := json.Unmarshal([]byte(`{"SmartThreadAdjust":true}`), &onTask); err != nil {
		t.Fatal(err)
	}
	if !onTask.SmartThreadAdjustEnabled() {
		t.Fatal("显式 true 应启用")
	}
	var offTask NewWebScanTaskConfig
	if err := json.Unmarshal([]byte(`{"SmartThreadAdjust":false}`), &offTask); err != nil {
		t.Fatal(err)
	}
	if offTask.SmartThreadAdjustEnabled() {
		t.Fatal("显式 false 应关闭（任务使用固定并发）")
	}
}
