package selfpush

// restart_helper.go —— 控制器「不依赖 systemd/服务托管」的自重启 helper（2026-11-05）
//
// # 为什么需要它
//
// 控制器升级完成后必须重启自身，而运行中的 exe 不能覆盖自己。原先依赖外部守护
// （单机 GUI supervisor / 分布式 systemd、Windows 服务）在控制器退出后拉起新进程；
// 分布式裸机部署没有守护时，控制器一退就再也不回来。
//
// # 做法（与 GUI 的 TestSecScanUpdater 同思路，但不引入额外产物）
//
//	1. 控制器把新包写成 selfpush 的 `<exe>.new` + meta；
//	2. 把**当前控制器 exe** 复制到临时目录，以 `--self-restart-helper=<base64 json>` 启动；
//	3. 控制器随后优雅停机并退出；
//	4. helper 等父 PID 退出 → ApplyAtStartup 应用 `.new` 并拉起新控制器；
//	   没有待应用包时也直接拉起当前 exe（保证“至少回到原版本”）。
//
// helper 进程只做文件搬运与拉起，不监听端口、不读配置，攻击面最小。

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// RestartHelperFlag 内部 helper 模式参数（用户不需要手动使用）。
const RestartHelperFlag = "--self-restart-helper"

type restartHelperPayload struct {
	ParentPID int      `json:"parentPid"`
	Exe       string   `json:"exe"`
	Args      []string `json:"args"`
	LogPath   string   `json:"logPath"`
}

// RunRestartHelper 若当前进程是 helper 模式则执行并返回 true（调用方应立即 return）。
//
// 必须放在 main 的**最前面**：helper 是旧控制器 exe 的副本，不能让它继续走正常启动
// （会抢端口、连数据库）。
func RunRestartHelper(args []string) bool {
	if len(args) < 2 || args[0] != RestartHelperFlag {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(args[1])
	if err != nil {
		return true // 参数坏了也不能继续正常启动
	}
	var p restartHelperPayload
	if json.Unmarshal(raw, &p) != nil || p.Exe == "" {
		return true
	}
	if p.LogPath == "" {
		p.LogPath = DefaultLogPath(p.Exe)
	}
	if p.ParentPID > 0 {
		waitProcessExit(p.ParentPID, 120*time.Second)
	}
	applied, aerr := ApplyAtStartup(p.Exe, p.Args, p.LogPath, DefaultSpawn)
	if applied {
		return true
	}
	// 没有待应用包 / 替换失败：至少把控制器拉起来，避免“升级后服务消失”。
	_ = aerr
	_ = DefaultSpawn(p.Exe, p.Args, p.LogPath)
	return true
}

// LaunchRestartHelper 复制当前 exe 到临时目录并分离启动 helper。
//
// 返回值只代表“helper 已成功启动”，调用方应随后优雅停机并退出；helper 会在父进程
// 退出后完成替换/拉起。
func LaunchRestartHelper(exe string, args []string, logPath string) error {
	src, err := os.Open(exe)
	if err != nil {
		return fmt.Errorf("打开控制器 exe 失败：%w", err)
	}
	defer src.Close()

	dir, err := os.MkdirTemp("", "tss-ctl-restart-")
	if err != nil {
		return fmt.Errorf("创建 helper 临时目录失败：%w", err)
	}
	name := "restart-helper" + filepath.Ext(exe)
	dst := filepath.Join(dir, name)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("创建 helper 失败：%w", err)
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		return fmt.Errorf("复制 helper 失败：%w", err)
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chmod(dst, 0o755)

	payload, _ := json.Marshal(restartHelperPayload{
		ParentPID: os.Getpid(), Exe: exe, Args: args, LogPath: logPath,
	})
	encoded := base64.StdEncoding.EncodeToString(payload)
	if err := DefaultSpawn(dst, []string{RestartHelperFlag, encoded}, logPath); err != nil {
		return fmt.Errorf("启动 helper 失败：%w", err)
	}
	return nil
}
