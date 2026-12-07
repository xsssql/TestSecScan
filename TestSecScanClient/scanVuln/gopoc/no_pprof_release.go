//go:build !pprof

package gopoc

import (
	"net/http"

	"github.com/traefik/yaegi/stdlib"
)

// 发布构建的 pprof 运行时护栏（2026-11-02）。
//
// 背景：扫描节点的 Go POC 解释器依赖 `github.com/traefik/yaegi/stdlib` 暴露完整标准库；
// 该包为保证 `import "net/http/pprof"` 可解释，生成代码会**传递链接** net/http/pprof
// （其 init 会向 http.DefaultServeMux 注册 /debug/pprof 处理器）。我们不能为了这一点
// 去 fork 整个 yaegi 标准库（19MB 生成代码），因此在发布构建里做两道运行时隔离：
//
//  1. 从解释器符号表删除 net/http/pprof：POC 脚本无法 import 该调试包；
//  2. 重置 http.DefaultServeMux：即使将来有人误用 `http.ListenAndServe(..., nil)`，
//     默认 mux 上也不存在 /debug/pprof 处理器（扫描节点自身也不监听任何 HTTP 调试端口）。
//
// 开发构建（`-tags pprof`）不编译本文件，pprof 仍可由 cmd 的 6061 端口使用。
func init() {
	delete(stdlib.Symbols, "net/http/pprof/pprof")
	http.DefaultServeMux = http.NewServeMux()
}
