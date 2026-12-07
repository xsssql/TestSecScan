//go:build !pprof

package gopoc

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/traefik/yaegi/stdlib"
)

// TestReleaseBuildHasNoPprofExposure 发布构建（无 pprof 标签）的运行时护栏：
//   - 解释器符号表里没有 net/http/pprof（POC 无法 import）；
//   - http.DefaultServeMux 上没有 /debug/pprof 处理器（即使误用默认 mux 也不暴露）。
func TestReleaseBuildHasNoPprofExposure(t *testing.T) {
	if _, ok := stdlib.Symbols["net/http/pprof/pprof"]; ok {
		t.Fatal("发布构建的解释器符号表仍包含 net/http/pprof —— POC 可 import 调试包")
	}
	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	if _, pattern := http.DefaultServeMux.Handler(req); pattern != "" {
		t.Fatalf("发布构建的 http.DefaultServeMux 仍注册了 pprof 处理器（pattern=%q）", pattern)
	}
}
