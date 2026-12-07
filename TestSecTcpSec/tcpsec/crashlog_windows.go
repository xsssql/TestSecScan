//go:build windows

package tcpsec

import (
	"os"

	"golang.org/x/sys/windows"
)

// redirectStderr 把本进程的 stderr 句柄指向 f 对应的文件（Windows 用 SetStdHandle）。
func redirectStderr(f *os.File) error {
	return windows.SetStdHandle(windows.STD_ERROR_HANDLE, windows.Handle(f.Fd()))
}
