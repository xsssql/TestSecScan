package scanVuln

import (
	conf "github.com/TestSecScanClient/confType"
	"strconv"
	"testing"
)

// TestPocRequestWeight POC 工作量权重：普通 POC 按请求步骤数，特权漏洞按基准表 × ScanSeed
func TestPocRequestWeight(t *testing.T) {
	normal := conf.VulnFormYaml{VulnIde: "poc-normal-1", RequestConfigs: make([]conf.RequestConfig, 3)}
	if w := pocRequestWeight(normal, 1); w != 3 {
		t.Fatalf("普通 POC 权重应为请求步骤数 3, 实际 %d", w)
	}

	empty := conf.VulnFormYaml{VulnIde: "poc-normal-2"}
	if w := pocRequestWeight(empty, 1); w != 1 {
		t.Fatalf("无请求步骤的普通 POC 权重兜底应为 1, 实际 %d", w)
	}

	sqli := conf.VulnFormYaml{VulnIde: "vuln-000001", PrivilegeVuln: 1}
	if w := pocRequestWeight(sqli, 1); w != 150 {
		t.Fatalf("SQLi ScanSeed=1 权重应为 150, 实际 %d", w)
	}
	if w := pocRequestWeight(sqli, 3); w != 450 {
		t.Fatalf("SQLi ScanSeed=3 权重应为 450, 实际 %d", w)
	}

	unknown := conf.VulnFormYaml{VulnIde: "vuln-000099", PrivilegeVuln: 1}
	if w := pocRequestWeight(unknown, 2); w != 20 {
		t.Fatalf("未登记特权漏洞权重应为基准 10×2=20, 实际 %d", w)
	}
}

// TestEstimateTaskWorkUnits 总工作量：数据包×POC 加权，断点续传 POC 不计，WASM 按原始包数
func TestEstimateTaskWorkUnits(t *testing.T) {
	packs := makeTestPacks(4) //4 个不同 URL 的原始包
	normalPoc := conf.VulnFormYaml{VulnIde: "poc-n", RequestConfigs: make([]conf.RequestConfig, 2)}
	sqliPoc := conf.VulnFormYaml{VulnIde: "vuln-000001", PrivilegeVuln: 1}
	wasmPoc := conf.VulnFormYaml{VulnIde: "poc-w", PocType: "wasm"}

	weightByPocId, total := estimateTaskWorkUnits(
		conf.NewWebScanTaskConfig{ScanSeed: 1},
		packs, []conf.VulnFormYaml{normalPoc}, []conf.VulnFormYaml{wasmPoc},
		map[string]bool{},
	)
	//normal: 2×4=8 + wasm: 1×4=4（wasm 无请求步骤权重=1）→ 12
	if total != 12 {
		t.Fatalf("总工作量应为 12, 实际 %d", total)
	}
	if weightByPocId["poc-n"] != 2 || weightByPocId["poc-w"] != 1 {
		t.Fatalf("权重表异常: %+v", weightByPocId)
	}

	//SQLi 权重 150×1 × 4 包 = 600
	_, total2 := estimateTaskWorkUnits(
		conf.NewWebScanTaskConfig{ScanSeed: 1},
		packs, []conf.VulnFormYaml{sqliPoc}, nil, map[string]bool{},
	)
	if total2 != 600 {
		t.Fatalf("SQLi 总工作量应为 600(=150×4包), 实际 %d —— 特权漏洞必须显著加权", total2)
	}

	//断点续传：已扫完的 POC 不产生工作量
	_, total3 := estimateTaskWorkUnits(
		conf.NewWebScanTaskConfig{ScanSeed: 1},
		packs, []conf.VulnFormYaml{normalPoc}, nil,
		map[string]bool{"poc-n": true},
	)
	if total3 != 0 {
		t.Fatalf("断点续传已扫完 POC 的工作量应为 0, 实际 %d", total3)
	}
}

// TestEstimateTaskWorkUnitsSingleDomain single-domain 裁剪后去重：同域名包收敛为 1 个目标
func TestEstimateTaskWorkUnitsSingleDomain(t *testing.T) {
	packs := makeTestPacks(4) //同域名不同路径
	poc := conf.VulnFormYaml{VulnIde: "poc-sd", TestDepth: "single-domain"}

	_, total := estimateTaskWorkUnits(
		conf.NewWebScanTaskConfig{ScanSeed: 1},
		packs, []conf.VulnFormYaml{poc}, nil, map[string]bool{},
	)
	if total != 1 {
		t.Fatalf("single-domain 同域 4 包应收敛为 1 个去重目标(权重1) → 总工作量 1, 实际 %d", total)
	}
}

// TestMergeStringSlices 满分包累计合并去重
func TestMergeStringSlices(t *testing.T) {
	base := []string{"a", "b"}
	add := []string{"b", "c", ""}
	merged := mergeStringSlices(base, add)
	if len(merged) != 3 || merged[0] != "a" || merged[1] != "b" || merged[2] != "c" {
		t.Fatalf("合并结果异常: %v", merged)
	}
	if got := mergeStringSlices(nil, nil); len(got) != 0 {
		t.Fatalf("空合并应为空切片: %v", got)
	}
}

// makeTestPacks 构造 N 个同域名不同路径的测试数据包
func makeTestPacks(n int) []conf.HttpCapturedFlow {
	packs := make([]conf.HttpCapturedFlow, 0, n)
	for i := 0; i < n; i++ {
		packs = append(packs, conf.HttpCapturedFlow{
			Method: "GET",
			Domain: "example.com",
			URL:    "http://example.com/path" + strconv.Itoa(i),
		})
	}
	return packs
}
