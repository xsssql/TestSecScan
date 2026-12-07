package gopoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// TestShippedGoPocs 验证控制器 poc/go（当前目录，ReadGoPocDir 加载源）与历史 poc/cn/go 下
// 全部实战 POC 能被 yaegi 编译执行（2026-11-08：poc/go 目录此前无护栏覆盖，
// 存量旧 API POC（双返回值）在当前引擎必报错而无人发现）
func TestShippedGoPocs(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "..", "TestSecController", "poc", "go", "*.go"))
	legacy, _ := filepath.Glob(filepath.Join("..", "..", "..", "TestSecController", "poc", "cn", "go", "vuln-go-*.go"))
	files = append(files, legacy...)
	if len(files) == 0 {
		t.Skipf("控制器 poc 目录无 Go POC")
	}
	flow := &conf.HttpCapturedFlow{URL: "http://127.0.0.1:1/", Method: "GET"}
	ok, fail := 0, 0
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".go")
		src, err := os.ReadFile(f)
		if err != nil {
			t.Errorf("读取 %s 失败: %v", id, err)
			continue
		}
		_, _, _, runErr := RunGoPoc(string(src), flow, GoPocRunOpts{Timeout: 2 * time.Second})
		if runErr != nil {
			fail++
			t.Errorf("%s 无法被 yaegi 执行: %v", id, runErr)
		} else {
			ok++
		}
	}
	t.Logf("共 %d 个 Go POC，%d 执行成功，%d 失败", ok+fail, ok, fail)
}

// TestShippedPocMetaComplete 验证生成的 @meta 头包含 Name/Level/CVEId（抽样）
func TestShippedPocMetaComplete(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "TestSecController", "poc", "cn", "go")
	src, err := os.ReadFile(filepath.Join(dir, "vuln-go-1001.go"))
	if err != nil {
		t.Skipf("无法读取: %v", err)
	}
	s := string(src)
	for _, key := range []string{"Name=", "Level=", "CVEId=", "Solution="} {
		if !strings.Contains(s, "@meta:"+key) {
			t.Errorf("@meta 头缺少 %s", key)
		}
	}
}
