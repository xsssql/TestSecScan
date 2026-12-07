package gopoc

import (
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// TestRunGoPocHTTPNilArg 验证 POC 中 scan.HTTP(url, nil, "") nil map 参数可被 yaegi 接受
func TestRunGoPocHTTPNilArg(t *testing.T) {
	src := `package main

import "scan"

func main() {
	// 无效 URL 会立即返回错误响应，不会 panic
	resp := scan.HTTP("GET", "http://127.0.0.1:1/", nil, "")
	scan.Log(resp.Body)
}`
	_, logs, _, err := RunGoPoc(src, &conf.HttpCapturedFlow{URL: "http://127.0.0.1:1/"}, GoPocRunOpts{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("scan.HTTP nil map 参数执行失败: %v", err)
	}
	_ = logs
}
