package tcpsec

// errors.go —— 带语言键的错误（2026-09-19 新增）
//
// ============================================================================
// 为什么需要它
// ============================================================================
// 共享模块（本包）**不能内联展示文案**：四端各有独立语言包，切英文时内联中文会原样显示
// （工作区硬性要求，见 AGENTS.md「四端语言包同步」）。但本包又无法访问各端的语言包
// （它连 conf 都不 import，这是刻意的解耦）。
//
// 解法：本包只返回**语言键 + 参数**，由调用端用自己的语言包渲染。这样：
//   · 注册失败这类需要"详细操作指引"的长文案，可以随各端语言包翻译；
//   · 共享模块保持与四端配置/日志设施无关。

import "errors"

// KeyedError 携带语言键的错误。`Error()` 返回语言键本身作为兜底
// （调用端**应**用 `ErrKey` 取出键与参数，交给自己的语言包渲染，而不是直接用 Error()）。
type KeyedError struct {
	Key  string
	Args []any
}

func (e *KeyedError) Error() string { return e.Key }

// ErrKey 取出错误里的语言键与参数；不是 KeyedError 时返回 ok=false。
func ErrKey(err error) (key string, args []any, ok bool) {
	var ke *KeyedError
	if errors.As(err, &ke) {
		return ke.Key, ke.Args, true
	}
	return "", nil, false
}

// keyedErr 构造带键错误。
func keyedErr(key string, args ...any) error { return &KeyedError{Key: key, Args: args} }
