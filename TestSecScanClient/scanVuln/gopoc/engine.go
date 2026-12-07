package gopoc

import (
	"reflect"

	"github.com/traefik/yaegi/interp"
	"github.com/traefik/yaegi/stdlib"
)

// ============================================================
// yaegi 解释器封装
// ============================================================
// 使用 traefik/yaegi 在进程内直接解释执行 .go 源码 POC，无需外部 Go 工具链。
// 纯 Go 实现，兼容 win/mac/linux。
//
// 注入命名空间 "scan"（全部符号见 scanSymbols）：
//   import "scan" 后可使用 scan.Flow / scan.HTTP() / scan.Report() / scan.Log()
//   scan.RegexExtract() / scan.JSONGet() / scan.MD5() 等 40+ 内置函数。

// newInterpreter 创建 yaegi 解释器并注册标准库 + "scan" API 符号
func newInterpreter(symbols map[string]reflect.Value) (*interp.Interpreter, error) {
	i := interp.New(interp.Options{})

	// 注册 Go 标准库（fmt/strings/regexp/net/http/encoding/json 等）
	if err := i.Use(stdlib.Symbols); err != nil {
		return nil, err
	}

	// 注册自定义 "scan" API 包。
	// yaegi Symbols 键格式为 "importpath/packagename"（如 "bufio/bufio"），
	// 因此使用 "scan/scan"：脚本 import "scan" 后以 scan.Flow / scan.Report() 访问。
	if err := i.Use(map[string]map[string]reflect.Value{
		"scan/scan": symbols,
	}); err != nil {
		return nil, err
	}

	// 使 Use 注册的符号包可在脚本中 import
	i.ImportUsed()

	return i, nil
}
