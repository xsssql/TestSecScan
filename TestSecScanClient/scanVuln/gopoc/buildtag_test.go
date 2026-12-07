package gopoc

import (
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestRunGoPocWithBuildIgnore 验证 yaegi 忽略 //go:build ignore 约束，仍能解释执行 POC
func TestRunGoPocWithBuildIgnore(t *testing.T) {
	src := `//go:build ignore

// @meta:Name=BuildTagTest
// @meta:Level=low

package main

import "scan"

func main() {
	scan.Report(scan.VulnFinding{Name: "tag-test", Level: "low", URL: scan.Flow.URL})
}`
	findings, _, _, err := RunGoPoc(src, &conf.HttpCapturedFlow{URL: "https://x.com/"}, GoPocRunOpts{})
	if err != nil {
		t.Fatalf("yaegi 未忽略 build tag 或执行失败: %v", err)
	}
	if len(findings) != 1 || findings[0].Name != "tag-test" {
		t.Errorf("结果错误: %+v", findings)
	}
}
