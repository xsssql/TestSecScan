// Package main —— TestSecScanUpdater：免安装版升级的「替换执行者」。
//
// # 为什么必须有一个独立进程
//
// GUI 运行时，`TestSecScanGui.exe`、`resources/app.asar`、Chromium 的 dll/pak 全部被操作系统锁定。
// Windows 的语义是：**运行中的 exe 可以改名，但不能被覆盖或删除**，而 `app.asar` 被 mmap 之后
// 连改名都可能失败（见 md/自动升级方案.md 6.5.2）。所以「GUI 自己覆盖自己」不可靠。
//
// 本程序**不联网、不解析 zip**，只做文件搬运：GUI 已经把包体校验并解压到 `.update/staging`，
// 这里只负责「等 GUI 退出 → 替换文件 → 清理 → 重启」。攻击面被压到最小。
//
// # 为什么它自己被复制到临时目录再运行
//
// 若直接运行 `<root>/TestSecScanUpdater.exe`，它自身就占用了安装根目录的文件。
// GUI 侧的做法是：**先把 staging 里的更新器复制到 %TEMP% 再启动** —— 既避开"替换自己"的循环，
// 又顺带实现了更新器自升级（staging 里带的通常就是新版本）。见 eleMain/update/portable.ts。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// exitCode 让调用方（人/Script）能区分失败类型
const (
	exitOK            = 0
	exitBadArgs       = 1
	exitWaitFailed    = 2
	exitPlanFailed    = 3
	exitApplyFailed   = 4
	exitRestartFailed = 5
)

func main() {
	var (
		rootPath    = flag.String("root", "", "安装根目录（必填）")
		stagingPath = flag.String("staging", "", "已解压的暂存目录（必填）")
		pendingPath = flag.String("pending", "", "GUI 写下的 pending.json（可选，仅用于日志）")
		waitPID     = flag.Int("wait-pid", 0, "等待该进程退出后再替换（通常为 GUI 的 PID）")
		waitTimeout = flag.Int("timeout", 90, "等待进程退出的超时秒数，超时则强制结束")
		restartExe  = flag.String("restart", "", "替换完成后要拉起的程序绝对路径")
		stopList    = flag.String("stop", "", "替换前要停止的进程名，逗号分隔")
		startList   = flag.String("start", "", "替换后要启动的进程名，逗号分隔（相对 --root 查找）")
		dryRun      = flag.Bool("dry-run", false, "只打印将要执行的替换计划，不落盘（排障用）")
	)
	flag.Parse()

	if strings.TrimSpace(*rootPath) == "" || strings.TrimSpace(*stagingPath) == "" {
		fmt.Fprintln(os.Stderr, "用法：TestSecScanUpdater --root=<安装根> --staging=<暂存目录> [--wait-pid=N] [--restart=<exe>]")
		os.Exit(exitBadArgs)
	}

	root, err := filepath.Abs(*rootPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析 --root 失败: %v\n", err)
		os.Exit(exitBadArgs)
	}
	staging, err := filepath.Abs(*stagingPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析 --staging 失败: %v\n", err)
		os.Exit(exitBadArgs)
	}
	if _, err := os.Stat(staging); err != nil {
		fmt.Fprintf(os.Stderr, "暂存目录不存在: %v\n", err)
		os.Exit(exitBadArgs)
	}

	// 日志写到 <root>/.update/updater.log：升级失败后用户能直接把文件发过来
	logger, logPath, logErr := newUpdaterLogger(root)
	started := time.Now()
	if logErr == nil {
		defer logger.Close()
		logger.Printf("=== 开始升级 root=%s staging=%s waitPID=%d dryRun=%v ===", root, staging, *waitPID, *dryRun)
	} else {
		fmt.Fprintf(os.Stderr, "警告：日志文件不可写（%v），仅输出到 stderr\n", logErr)
	}
	logf := func(format string, args ...interface{}) {
		fmt.Printf(format+"\n", args...)
		if logger != nil {
			logger.Printf(format, args...)
		}
	}

	// ① 等 GUI 退出
	if *waitPID > 0 {
		logf("等待进程 %d 退出（最多 %d 秒）…", *waitPID, *waitTimeout)
		if err := waitForExit(*waitPID, time.Duration(*waitTimeout)*time.Second); err != nil {
			logf("等待进程退出失败：%v", err)
			os.Exit(exitWaitFailed)
		}
		logf("进程 %d 已退出", *waitPID)
	}

	// ② 停止需要停机的进程（同机部署时的 Go 三端）
	for _, name := range splitList(*stopList) {
		if err := stopProcess(name); err != nil {
			// 停不掉不是致命错误：进程没在跑时也会报错，继续尝试替换
			logf("停止进程 %s：%v（继续）", name, err)
		} else {
			logf("已停止进程 %s", name)
		}
	}

	// ③ 生成替换计划
	plan, err := BuildPlan(staging, root)
	if err != nil {
		logf("生成替换计划失败：%v", err)
		os.Exit(exitPlanFailed)
	}
	logf("替换计划：新建 %d 个、覆盖 %d 个、跳过（内容相同）%d 个，共 %d 字节",
		len(plan.Create), len(plan.Replace), len(plan.Skip), plan.TotalBytes())
	for _, f := range plan.Replace {
		logf("  覆盖 %s (%d 字节)", f.Rel, f.Size)
	}
	for _, f := range plan.Create {
		logf("  新建 %s (%d 字节)", f.Rel, f.Size)
	}

	if *dryRun {
		logf("dry-run 模式：不执行任何写操作，退出")
		os.Exit(exitOK)
	}

	// ④ 执行替换
	result, err := ApplyPlan(plan, ApplyOptions{})
	if err != nil {
		logf("替换失败：%v", err)
		writeError(root, "replace", err)
		// 失败也不能把临时让位的 .trash 永久留在安装目录（不保留备份，见 replace.go 头注释）
		cleanupTrash(result.Trash, logf)
		os.Exit(exitApplyFailed)
	}
	logf("替换完成：新建 %d、覆盖 %d、跳过 %d，写入 %d 字节，临时文件 %d 个",
		result.Created, result.Replaced, result.Skipped, result.Bytes, len(result.Trash))

	// ⑤ 写 applied.json（GUI 下次启动据此判断"升级已完成"并清理残留）
	if err := writeApplied(root, result, plan); err != nil {
		logf("写入 applied.json 失败（不影响升级结果）：%v", err)
	}

	// ⑥ 清理：staging、包体、pending、.trash 临时文件
	cleanup(root, staging, *pendingPath, result.Trash, logf)

	// ⑦ 启动进程并重启 GUI
	for _, name := range splitList(*startList) {
		exe := name
		if !filepath.IsAbs(exe) {
			exe = filepath.Join(root, name)
		}
		if err := startDetached(exe, root, nil); err != nil {
			logf("启动进程 %s 失败：%v", exe, err)
		} else {
			logf("已启动进程 %s", exe)
		}
	}
	if strings.TrimSpace(*restartExe) != "" {
		if err := startDetached(*restartExe, root, nil); err != nil {
			logf("重启 GUI 失败：%v", err)
			writeError(root, "restart", err)
			os.Exit(exitRestartFailed)
		}
		logf("已重新启动 %s", *restartExe)
	}

	logf("=== 升级完成，耗时 %s ===", time.Since(started).Round(time.Millisecond))
	if logPath != "" {
		logf("日志：%s", logPath)
	}
	os.Exit(exitOK)
}

// splitList 解析逗号分隔列表（去空白、去空项）。
func splitList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// waitForExit 轮询等待进程退出；超时则强制结束并再等一小会儿。
func waitForExit(pid int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			return nil
		}
		time.Sleep(300 * time.Millisecond)
	}
	// 超时：强制结束，避免升级卡死（GUI 若在保存配置可能慢一点，故先给足超时）
	if err := killProcess(pid); err != nil {
		return fmt.Errorf("进程 %d 未在 %s 内退出，且强制结束失败：%w", pid, timeout, err)
	}
	for i := 0; i < 20; i++ {
		if !processAlive(pid) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("进程 %d 强制结束后仍未退出", pid)
}

// updaterLogger 简易文件日志（同时保留 stderr 输出）。
type updaterLogger struct {
	f *os.File
}

func newUpdaterLogger(root string) (*updaterLogger, string, error) {
	dir := filepath.Join(root, ".update")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	p := filepath.Join(dir, "updater.log")
	// 上一轮日志滚动保留一份，便于对比两次升级
	if data, err := os.ReadFile(p); err == nil && len(data) > 0 {
		_ = os.WriteFile(p+".1", data, 0o644)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, p, err
	}
	return &updaterLogger{f: f}, p, nil
}

func (l *updaterLogger) Printf(format string, args ...interface{}) {
	if l == nil || l.f == nil {
		return
	}
	_, _ = fmt.Fprintf(l.f, "%s "+format+"\n", append([]interface{}{time.Now().Format("2006-01-02 15:04:05.000")}, args...)...)
	_ = l.f.Sync()
}

func (l *updaterLogger) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	return l.f.Close()
}
