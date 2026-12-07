//go:build !windows

package tcpsec

import (
	"os"

	"golang.org/x/sys/unix"
)

// redirectStderr 把本进程的 fd 2 指向 f 对应的文件（类 Unix 用 dup2）。
func redirectStderr(f *os.File) error {
	return unix.Dup2(int(f.Fd()), 2)
}
