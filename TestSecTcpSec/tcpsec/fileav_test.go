package tcpsec

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestIsAVBlocked(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"病毒拦截错误码", &os.PathError{Op: "open", Path: "x.yaml", Err: syscall.Errno(225)}, true},
		{"已隔离错误码", &os.PathError{Op: "open", Path: "x.yaml", Err: syscall.Errno(226)}, true},
		{"文件不存在", &os.PathError{Op: "open", Path: "x.yaml", Err: os.ErrNotExist}, false},
		{"英文拦截文案", errors.New("open x.yaml: Operation did not complete successfully because the file contains a virus or potentially unwanted software."), true},
		{"中文拦截文案", errors.New("open x.yaml: 操作无法完成，因为文件包含病毒或潜在的垃圾软件。"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := IsAVBlocked(c.err); got != c.want {
				t.Fatalf("IsAVBlocked(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}
