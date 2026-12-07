package scanVuln

// matcherEvidenceWire_test.go —— 判定留痕的线协议字段名护栏（2026-10-16）
//
// 为什么单开一个文件：GUI（ScanResult.vue / js/utils/vulnJudge.ts）按这些**大驼峰键名**读取
// 判定依据，控制器按同一结构体序列化进 scan_vuln_result.JsonText。字段改名不报错、不写日志，
// 只会让界面里「判定规则」区块**恒空**（更糟的是旧结果仍能显示、新结果永远显示不出来）。
// 故把键名钉死——与 matcherEvidence_test.go 的行为护栏分开，便于并发修改互不干扰。

import (
	"encoding/json"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestMatchEvidenceWireFieldNames 漏洞明细 JSON 必须带 MatchEvidence 及其子字段的约定键名
func TestMatchEvidenceWireFieldNames(t *testing.T) {
	detail := conf.VulnerabilityDetail{
		VulnName: "线协议",
		MatchEvidence: []conf.MatchEvidence{{
			Index: 1, MatchType: "text", Target: "body", Condition: "contains",
			Content: "abc", Logic: "or", ResponseIndex: 0, HitResponseIndex: 0, Hit: true, Evidence: "abc",
		}},
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	for _, key := range []string{
		`"MatchEvidence"`, `"Index"`, `"MatchType"`, `"Target"`, `"Condition"`,
		`"Content"`, `"Logic"`, `"ResponseIndex"`, `"HitResponseIndex"`, `"Hit"`, `"Evidence"`,
	} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("漏洞明细 JSON 缺少字段 %s（GUI 按该键名读取判定规则）：%s", key, raw)
		}
	}

	// 反序列化同样要能读回（控制器从 JsonText 还原后原样下发）
	var back conf.VulnerabilityDetail
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if len(back.MatchEvidence) != 1 || back.MatchEvidence[0].Evidence != "abc" || !back.MatchEvidence[0].Hit ||
		back.MatchEvidence[0].HitResponseIndex != 0 {
		t.Fatalf("往返后判定留痕丢失/错位: %+v", back.MatchEvidence)
	}
}
