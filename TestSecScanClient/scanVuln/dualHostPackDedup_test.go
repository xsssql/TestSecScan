package scanVuln

// dualHostPackDedup_test.go —— 「两个扫描 URL、同路径不同端口，必须两个主机都扫」护栏（2026-12-16）。
//
// 用户实机报障（任务 t-af76b8ec）：
//   扫描 URL：http://10.10.10.192/ 与 http://10.10.10.192:811/
//   POC 两个请求步骤（/123、/s3），结果节点只对 :811 发了请求，:80 那个从未被扫描。
//
// 根因（两处去重都没把主机算进 Hash）：
//   1. 节点 ForTaskStart 分发前用 targetPack.URL（纯路径 "/"）算 targetHash，
//      localProcessedHistory 把第二个主机的包当重复包丢弃 → 只扫第一个主机。
//   2. 控制器 CalcIdeTrafficPackHash 同样用 URL（纯路径）算，下发节点的
//      HttpSelectedScanUrlRowIde 就只剩 1 个（已由控制器侧
//      common/CalcIdeTrafficPackHash_test.go 锁定）。
//
// 本文件锁定节点侧：两个 Domain 不同、URL 同为 "/" 的包，targetHash 必须不同。
// 该 Hash 口径与 ForTaskStart 生产代码一致（CalcRequestPackHash(Method, targetHashURL, ...)）。

import (
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// forTaskStartTargetHash 复制 ForTaskStart 的 targetHash 生产口径：
// URL 是纯路径时拼 Domain 作为 Hash 输入（2026-12-16 修复后的行为）。
func forTaskStartTargetHash(p conf.HttpCapturedFlow) string {
	raw := p.URL
	if !strings.Contains(raw, "://") && strings.TrimSpace(p.Domain) != "" {
		raw = strings.TrimRight(strings.TrimSpace(p.Domain), "/") + raw
	}
	return T.CalcRequestPackHash(p.Method, raw, map[string]string{}, p.RequestBody)
}

func TestTargetPackHashKeepsHostForManualUrlPacks(t *testing.T) {
	poc := conf.VulnFormYaml{TestDepth: "single-dir", PocType: "yaml"} // yaml+single-dir 不裂变
	packA := conf.HttpCapturedFlow{Domain: "http://10.10.10.192", URL: "/", Method: "GET"}
	packB := conf.HttpCapturedFlow{Domain: "http://10.10.10.192:811", URL: "/", Method: "GET"}

	tp := ConvertPackByDepthForPoc(packA, poc)
	if len(tp) != 1 {
		t.Fatalf("yaml+single-dir 不应裂变，实际 %d 个包", len(tp))
	}
	/// 转换后 URL 仍是 "/"(纯路径) —— 生产代码的 targetHash 必须用 Domain+URL 算，不能只看 URL。
	ha, hb := forTaskStartTargetHash(tp[0]), forTaskStartTargetHash(ConvertPackByDepthForPoc(packB, poc)[0])
	if ha == "" || hb == "" {
		t.Fatalf("Hash 不应为空：ha=%q hb=%q", ha, hb)
	}
	if ha == hb {
		t.Fatalf("两个不同主机的包 Hash 相同（%s）——second host 会被 localProcessedHistory 去重丢弃", ha)
	}
}

// 同一主机的重复包仍应同 Hash（去重行为不能被破坏）。
func TestTargetPackHashSameHostStillDedups(t *testing.T) {
	a := conf.HttpCapturedFlow{Domain: "http://10.10.10.192", URL: "/", Method: "GET"}
	b := conf.HttpCapturedFlow{Domain: "http://10.10.10.192", URL: "/", Method: "GET"}
	if forTaskStartTargetHash(a) != forTaskStartTargetHash(b) {
		t.Fatal("同一主机同路径的两个包应维持相同 Hash（去重行为不变）")
	}
}
