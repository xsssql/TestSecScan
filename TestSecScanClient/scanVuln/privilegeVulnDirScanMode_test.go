package scanVuln

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestDirScanModeDefaultsToWebRoot 目录扫描模式默认口径（2026-10-20 用户需求）：
// 模板全部未显式设置 ScanMode 时回退「网站根目录」，与 GUI/控制器内置模版默认值保持一致；
// 用户显式选过 recursive 的模板必须原样使用。
func TestDirScanModeDefaultsToWebRoot(t *testing.T) {
	if got := dirScanMode(nil); got != "webRoot" {
		t.Fatalf("无模板时应回退 webRoot，实际 %q", got)
	}

	empty := []conf.PathScanTemplate{
		{ConfigPathData: conf.PathScanConfig{ScanMode: ""}},
		{ConfigPathData: conf.PathScanConfig{ScanMode: "  "}},
	}
	if got := dirScanMode(empty); got != "webRoot" {
		t.Fatalf("模板模式全空时应回退 webRoot，实际 %q", got)
	}

	// 用户显式调整过的模式优先（第一个非空）
	explicit := []conf.PathScanTemplate{
		{ConfigPathData: conf.PathScanConfig{ScanMode: ""}},
		{ConfigPathData: conf.PathScanConfig{ScanMode: "recursive"}},
	}
	if got := dirScanMode(explicit); got != "recursive" {
		t.Fatalf("显式 recursive 不应被默认值覆盖，实际 %q", got)
	}
}
