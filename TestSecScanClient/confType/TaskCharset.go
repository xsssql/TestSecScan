package confType

// TaskCharset.go —— 任务级「页面编码」在本端的接线（2026-10-11）
//
// 只做一件事：把共享包 `taskcharset` 的"编码名无法识别 ⇒ 降级 UTF-8"这条
// **静默退化**接到本端日志上。
//
// 为什么放在 confType：
//   - 它被 scanFun 与 scanVuln **共同**依赖，注册一次两处生效，不必每个包各写一份；
//   - `LogError` 就在本包，回调里不需要再引别的日志包；
//   - 本包已有同类先例（ScanFilter.go 引 TestSecTcpSec/scanfilter）。

import "github.com/TestSecTcpSec/taskcharset"

func init() {
	// 无法识别的编码名 ⇒ 实际按 UTF-8 跑。必须留痕：否则"用户在高级设置里选了某个编码、
	// 扫描却毫无变化"完全无从察觉（这是本功能最容易出现的退化形态）。
	taskcharset.OnUnsupported = func(spec string) {
		_ = LogError(LogOption{LangKey: "scan.TaskCharset-02"}, "", spec)
	}
}
