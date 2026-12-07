package gopoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// TestParseMeta 验证 @meta 注释头解析
func TestParseMeta(t *testing.T) {
	src := `// @meta:Name=SQL 注入检测
// @meta:Level=high
// @meta:CVEId=CVE-2024-0001

package main

func main() {}`
	meta := ParseMeta(src)
	if meta["Name"] != "SQL 注入检测" {
		t.Errorf("Name 解析错误: got %q, want 中文名", meta["Name"])
	}
	if meta["Level"] != "high" {
		t.Errorf("Level 解析错误: got %q", meta["Level"])
	}
	if meta["CVEId"] != "CVE-2024-0001" {
		t.Errorf("CVEId 解析错误: got %q", meta["CVEId"])
	}
}

// TestMetaToVulnForm 验证元数据填充 VulnFormYaml
func TestMetaToVulnForm(t *testing.T) {
	src := `// @meta:Name=Test Vuln
// @meta:Level=critical
// @meta:Confidence=90
// @meta:Solution=使用参数化查询

package main

func main() {}`
	form := MetaToVulnForm(src, "vuln-abc")
	if form.PocType != "go" {
		t.Errorf("PocType 错误: got %q", form.PocType)
	}
	if form.VulnIde != "vuln-abc" {
		t.Errorf("VulnIde 错误: got %q", form.VulnIde)
	}
	if form.Name != "Test Vuln" {
		t.Errorf("Name 错误: got %q", form.Name)
	}
	if form.Level != "critical" {
		t.Errorf("Level 错误: got %q", form.Level)
	}
	if form.Confidence != 90 {
		t.Errorf("Confidence 错误: got %d", form.Confidence)
	}
	if form.Solution != "使用参数化查询" {
		t.Errorf("Solution 错误: got %q", form.Solution)
	}
	if form.TestDepth != "pack" {
		t.Errorf("TestDepth 默认值错误: got %q", form.TestDepth)
	}
	if form.GoSource != src {
		t.Errorf("GoSource 未保留源码")
	}
}

// TestExtractPackage 验证 package 提取
func TestExtractPackage(t *testing.T) {
	if p := ExtractPackage("package main\nfunc main(){}"); p != "main" {
		t.Errorf("ExtractPackage 错误: got %q", p)
	}
	if p := ExtractPackage("// 注释\npackage scanx\n"); p != "scanx" {
		t.Errorf("ExtractPackage 错误: got %q", p)
	}
	if p := ExtractPackage("not a go file"); p != "" {
		t.Errorf("ExtractPackage 应返回空: got %q", p)
	}
}

// TestLoadGoPocDir 验证目录加载
func TestLoadGoPocDir(t *testing.T) {
	dir := t.TempDir()
	src := "// @meta:Name=Temp\npackage main\nfunc main(){}"
	if err := os.WriteFile(filepath.Join(dir, "vuln-t1.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	forms := LoadGoPocDir(dir, nil)
	if len(forms) != 1 {
		t.Fatalf("应加载 1 个 Go POC, got %d", len(forms))
	}
	if forms[0].VulnIde != "vuln-t1" {
		t.Errorf("VulnIde 应为文件名 vuln-t1, got %q", forms[0].VulnIde)
	}
	if forms[0].Name != "Temp" {
		t.Errorf("Name 解析错误: got %q", forms[0].Name)
	}
}

// TestRunGoPoc 验证 yaegi 执行一个简单 Go POC（无 HTTP，使用 scan.Log/scan.Report/scan.Flow）
func TestRunGoPoc(t *testing.T) {
	src := `package main

import "scan"

func main() {
	scan.Log("hello from poc")
	scan.Report(scan.VulnFinding{
		Name:   "Test Finding",
		Detail: "detail text",
		Level:  "high",
		URL:    scan.Flow.URL,
	})
}`
	flow := &conf.HttpCapturedFlow{
		URL:    "https://example.com/admin",
		Method: "GET",
	}
	findings, logs, httpCount, err := RunGoPoc(src, flow, GoPocRunOpts{Timeout: 0})
	if err != nil {
		t.Fatalf("RunGoPoc 执行失败: %v", err)
	}
	if httpCount != 0 {
		t.Errorf("不应发起 HTTP 请求, got %d", httpCount)
	}
	if len(findings) != 1 {
		t.Fatalf("应发现 1 个漏洞, got %d", len(findings))
	}
	if findings[0].Name != "Test Finding" {
		t.Errorf("漏洞名称错误: got %q", findings[0].Name)
	}
	if findings[0].URL != "https://example.com/admin" {
		t.Errorf("漏洞 URL 应从 Flow 注入: got %q", findings[0].URL)
	}
	found := false
	for _, l := range logs {
		if strings.Contains(l, "hello from poc") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("缺少 scan.Log 输出, logs=%v", logs)
	}
}

// TestRunGoPocError 验证执行错误返回
func TestRunGoPocError(t *testing.T) {
	// 非法 Go 源码（语法错误）
	src := `package main

func main() {
	undefined_function(
}`
	_, _, _, err := RunGoPoc(src, nil, GoPocRunOpts{})
	if err == nil {
		t.Errorf("非法源码应返回错误")
	}
}

// TestParseMetaMultiline 验证 @meta Key+= 多行追加
func TestParseMetaMultiline(t *testing.T) {
	src := `// @meta:Name=多行测试
// @meta:Description=第一行描述
// @meta:Description+=第二行描述
// @meta:Solution=修复建议第一行
// @meta:Solution+=修复建议第二行
// @meta:Solution+=修复建议第三行

package main

func main() {}`
	meta := ParseMeta(src)
	if meta["Description"] != "第一行描述\n第二行描述" {
		t.Errorf("多行 Description 解析错误: %q", meta["Description"])
	}
	if meta["Solution"] != "修复建议第一行\n修复建议第二行\n修复建议第三行" {
		t.Errorf("三行 Solution 解析错误: %q", meta["Solution"])
	}
	if meta["Name"] != "多行测试" {
		t.Errorf("Name 解析错误: %q", meta["Name"])
	}
}
