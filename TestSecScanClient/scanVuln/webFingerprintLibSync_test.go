package scanVuln

// webFingerprintLibSync_test.go —— 任务级 POC 过滤使用同步指纹库的联调（2026-10-24）。
//
// 铁证设计：站点样本只含**同步库独有**的标记（内置 27207 条库不认识 sync-app-marker/
// syncserver），同步库确认 syncapp 并经 implies 确认 php。断言：
//   - java POC 被跳过（内置库下确认集为空 → unknown-fallback 不跳；只有同步库接线生效才会跳）；
//   - php / syncapp POC 照常适用。
// 这证明 runWebFingerprintFilter 实际消费的是控制器同步下来的库而非仅内置库。

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/webfingerprint"
)

// applyMiniSyncLib 种一个最小同步库（只认 sync-app-marker）。
func applyMiniSyncLib(t *testing.T) {
	t.Helper()
	payload := conf.FingerLibSyncPayload{
		Version: "mini0001", Hash: "minihash0001",
		Vocab: []byte(`{"version":2,"langs":[{"id":"php","nameCn":"PHP"},{"id":"java","nameCn":"Java"}],"techs":[` +
			`{"id":"syncapp","category":"app","implies":["php"],"nameCn":"同步库演示应用"}]}`),
		Rules: []byte(`{"version":2,"rules":[` +
			`{"id":"usr-syncapp-1","dim":"app","tech":"syncapp","source":"body","match":"contains","value":"sync-app-marker","weight":90}]}`),
	}
	libJSON := []byte(`{"Version":"mini0001","Hash":"minihash0001","Vocab":` + string(payload.Vocab) +
		`,"Rules":` + string(payload.Rules) + `}`)
	if err := conf.FingerLibApplyBytes(libJSON); err != nil {
		t.Fatalf("种同步库失败: %v", err)
	}
	t.Cleanup(conf.FingerLibResetForTest) // 测试隔离：不污染同包后续用例
}

func TestRunWebFingerprintFilterUsesSyncedLib(t *testing.T) {
	applyMiniSyncLib(t)

	packs := []conf.HttpCapturedFlow{{
		IdeTraffic: "cap-1", Domain: "http://sync.example", URL: "http://sync.example/",
		Method: "GET", ResMIME: "text/html", RootPath: "/",
		RequestHeadersRaw:  []byte("Host: sync.example\r\n"),
		ResponseHeadersRaw: "HTTP/1.1 200 OK\r\nContent-Type: text/html\r\n",
		ResponseBody:       []byte("<html>sync-app-marker</html>"),
	}}
	allPocs := []conf.VulnFormYaml{
		{VulnIde: "poc-php", Lang: []string{"php"}, TestDepth: "single-domain"},
		{VulnIde: "poc-java", Lang: []string{"java"}, TestDepth: "single-domain"},
		{VulnIde: "poc-syncapp", Tech: []string{"syncapp"}, TestDepth: "single-domain"},
	}
	task := conf.NewWebScanTaskConfig{TaskIde: "fp-filter-1", FingerprintFilterMode: "on"}

	plan := runWebFingerprintFilter(task, packs, allPocs, allPocs, nil, map[string]bool{}, map[string]int64{
		"poc-php": 1, "poc-java": 1, "poc-syncapp": 1,
	})
	if plan == nil {
		t.Fatalf("mode=on 应返回过滤计划")
	}
	if !plan.On {
		t.Fatalf("任务级 on 未生效: %+v", plan.Stats)
	}
	domain := "http://sync.example"
	if !plan.allows(domain, "poc-php") {
		t.Fatalf("php POC 应适用（同步库 implies 确认 php）")
	}
	if !plan.allows(domain, "poc-syncapp") {
		t.Fatalf("syncapp POC 应适用（同步库直发命中）")
	}
	// 铁证：同步库确认 php → java POC 跳过。若过滤仍在用内置库，确认集为空 → java 不会被跳过。
	if plan.allows(domain, "poc-java") {
		t.Fatalf("java POC 应被跳过（任务过滤未使用同步库）: %+v", plan.Stats)
	}
	if plan.Stats.Skip < 1 {
		t.Fatalf("跳过统计异常: %+v", plan.Stats)
	}
	_ = webfingerprint.MustVocab // 保持共享包引用（BuildProfile 内部使用）
}
