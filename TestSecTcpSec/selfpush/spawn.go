package selfpush

import (
	"os"
	"path/filepath"
)

// spawn.go —— 拉起新进程的公共部分（平台差异见 spawn_windows.go / spawn_unix.go）

// DefaultSpawn 默认的进程拉起实现（各端可用自己的实现替换，例如复用各自的
// restartSelfProcess 日志约定；注入点存在是为了单测不真起进程）。
var DefaultSpawn SpawnFunc = SpawnDetached

// DefaultLogPath 子进程输出的默认落点：`<exe 所在目录>/log/<exe 名>.restart.log`。
//
// 为什么要重定向而不是继承 stdio：自替换发生在启动最早期，此时父进程可能已经被
// 启动器（GoLand / 任务计划 / systemd）接管着管道，父进程一退出管道就断，
// 新进程的输出会写到坏掉的管道上（表现为"替换后没有任何日志"）。
// 落文件是唯一稳的做法，也让"替换后起没起来"有据可查。
func DefaultLogPath(exe string) string {
	dir := filepath.Join(filepath.Dir(exe), "log")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, filepath.Base(exe)+".restart.log")
}
