//go:build windows

// Windows 控制台输出编码：cmd/ping 等系统程序按 OEM/GBK(CP936) 输出中文，
// Go 按字节原样读进来直接当 UTF-8 存就是乱码。这里按行做「合法 UTF-8 → 原样
// 通过；非法 UTF-8 → 按 GBK 解码」的启发式转换（Go 程序自己打印的 UTF-8 日志
// 不受影响）。解码用 kernel32.MultiByteToWideChar，纯标准库，不引第三方包。
package main

import (
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

const cpGBK = 936

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	procMB2WC    = kernel32.NewProc("MultiByteToWideChar")
	mbErrInvalid = uintptr(8) // MB_ERR_INVALID_CHARS
)

// decodeConsoleLine：一行控制台输出的编码归一。
func decodeConsoleLine(b []byte) string {
	if len(b) == 0 || utf8.Valid(b) {
		return string(b)
	}
	if s, ok := gbkToUTF8(b); ok {
		return s
	}
	return string(b) // 解不开就原样保留，绝不吞行
}

func gbkToUTF8(b []byte) (string, bool) {
	if procMB2WC.Find() != nil {
		return "", false
	}
	n, _, _ := procMB2WC.Call(
		uintptr(cpGBK), mbErrInvalid,
		uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)),
		0, 0,
	)
	if n == 0 {
		return "", false
	}
	buf := make([]uint16, n)
	procMB2WC.Call(
		uintptr(cpGBK), mbErrInvalid,
		uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(n),
	)
	return string(utf16.Decode(buf)), true
}
