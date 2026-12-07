package selfpush

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// swap.go —— 启动期自替换（本包最关键的一段）
//
// 时序（④ 步在**下次启动**才做，这是"文件占用"的必然结果）：
//
//	推送到达 → 写 <exe>.new（见 receive.go）
//	下次启动 → CleanupResiduals（尽力删上次的 .trash 与旧版遗留的 .old）
//	         → InspectPending（校验 .new 的 sha256）
//	         → ① <exe> → <exe>.trash.<时间戳>  改名运行中的自己（Windows 允许，覆盖/删除不允许）
//	         → ② <exe>.new → <exe>             名字空出来了，放新二进制
//	         → ③ 拉起新 <exe>，本进程随即退出
//
// **不保留 .old 备份**（2026-11-10 用户要求）：官方升级服务支持下载指定版本，保留旧二进制
// 没有回滚价值，反而会因"上一轮 .old 还在被占用"让替换逻辑复杂化。旧文件只在本次替换的
// 瞬间以 .trash.<时间戳> 存在 —— 这是释放文件名的**必要手段**，不是备份：
//   - 替换成功后立即尝试删除；旧进程仍在运行时删不掉，由下一次启动的 CleanupResiduals 清理；
//   - 拉起新进程失败时把它改名回 <exe>（只为保证服务不中断，不是长期备份）；
//   - 旧版遗留的 <exe>.old* 也会被 CleanupResiduals 一并清掉。
//
// **为什么不能"收到就替换"**：那等于运行中覆盖自己。Windows 上目标文件被映射时
// 写/删都会失败（Linux 上是 ETXTBSY），这不是权限问题，是操作系统的既定语义。
// 也不能"改完名就算完成"——真正让新版生效的是 ③ 拉起新进程，而新进程要占住 <exe> 这个
// 名字，所以旧进程必须先让位并退出。

// SpawnFunc 拉起新进程的注入点（测试替换成假实现，避免真起进程）。
type SpawnFunc func(exe string, args []string, logPath string) error

// ErrNoPending 没有待应用包（正常情况，不属于错误）。
var ErrNoPending = errors.New("没有待应用包")

// PendingState 待应用包的状态快照。
type PendingState struct {
	Exists bool
	Meta   *Meta
	// SHA256 / Size 是**实际读到**的 .new 的哈希与大小
	SHA256 string
	Size   int64
	// Verified 与实际内容一致（meta 缺失时无法判定，视为 false 但 Reason 会说明）
	Verified bool
	Reason   string
}

// InspectPending 检查待应用包：存在性 + 实际哈希 + 与状态记录是否一致。
func InspectPending(exe string) PendingState {
	st := PendingState{}
	p := PathsFor(exe)
	fi, err := os.Stat(p.New)
	if err != nil || !fi.Mode().IsRegular() {
		if err == nil {
			st.Reason = "待应用包不是普通文件"
		}
		return st
	}
	st.Exists = true
	st.Size = fi.Size()
	if fi.Size() == 0 {
		st.Reason = "待应用包为空文件"
		return st
	}
	sha, _, err := HashFile(p.New)
	if err != nil {
		st.Reason = "计算待应用包校验值失败：" + err.Error()
		return st
	}
	st.SHA256 = sha

	meta, _ := ReadMeta(exe)
	st.Meta = meta
	if meta == nil || meta.SHA256 == "" {
		st.Reason = "缺少状态记录（无法确认来源，拒绝替换）"
		return st
	}
	if meta.SHA256 != sha {
		st.Reason = fmt.Sprintf("待应用包与状态记录不一致：期望 %s 实际 %s", meta.SHA256, sha)
		return st
	}
	st.Verified = true
	return st
}

// isResidualName 文件名是否是替换残留：旧版 <base>.old[.时间戳] 或本版 <base>.trash.<时间戳>。
func isResidualName(name, base string) bool {
	return strings.HasPrefix(name, base+".old") || strings.HasPrefix(name, base+".trash.")
}

// CleanupResiduals 尽力删除替换残留（旧版 .old* 与本版 .trash.*）。
//
// **删不掉不是错误**：刚完成替换时旧进程可能还没退出或 Windows 尚未释放句柄，
// 此时删除必然失败；下次启动再清即可。返回删除成功的文件名（用于日志）。
func CleanupResiduals(exe string) []string {
	dir := filepath.Dir(exe)
	base := filepath.Base(exe)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var removed []string
	for _, e := range entries {
		name := e.Name()
		if !isResidualName(name, base) {
			continue
		}
		full := filepath.Join(dir, name)
		if os.Remove(full) == nil {
			removed = append(removed, name)
		}
	}
	sort.Strings(removed)
	return removed
}

// CleanupOld 兼容旧调用名：语义等同 CleanupResiduals（同时清理 .old 与 .trash）。
func CleanupOld(exe string) []string {
	return CleanupResiduals(exe)
}

// hasResiduals 是否还存在删不掉的替换残留（决定后台重试是否继续）。
func hasResiduals(exe string) bool {
	dir := filepath.Dir(exe)
	base := filepath.Base(exe)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if isResidualName(e.Name(), base) {
			return true
		}
	}
	return false
}

// cleanupResidualsLater 在后台再清几次。
//
// 新进程启动时，上一轮替换留下的 <exe>.trash.* 往往还被"正在退出的旧进程"占用
// （Windows 句柄释放有滞后）；只清一次会把它留到下次重启，用户会看到一堆临时文件。
func cleanupResidualsLater(exe string) {
	go func() {
		for i := 0; i < 12; i++ {
			time.Sleep(500 * time.Millisecond)
			CleanupResiduals(exe)
			if !hasResiduals(exe) {
				return
			}
		}
	}()
}

// pickTrashName 选一个本次替换专用的临时名（用于让出 <exe> 文件名）。
//
// 固定带时间戳，天然避开上一轮残留 —— 旧实现"固定 .old 被占用就换时间戳名"的分支
// 不再需要，也就不存在"已存在 .old 文件时改名失败"的复杂情况。
func pickTrashName(exe string) string {
	return fmt.Sprintf("%s.trash.%d", exe, time.Now().UnixNano())
}

// ApplySwap 执行替换（不做存在性/校验判断，调用方用 InspectPending 判断）。
//
// 失败路径都**自动回滚**：这个函数一旦把 <exe> 改走又放不回新的，服务就彻底起不来了，
// 所以"回滚"不是可选项而是这个函数的核心责任。回滚用的就是本次的 .trash 临时文件，
// 成功后不会保留任何长期备份。
func ApplySwap(exe string, args []string, logPath string, spawn SpawnFunc) error {
	p := PathsFor(exe)

	// 先算出新包哈希（提交状态记录要用，且改名后就算不出来了）
	newSHA, _, err := HashFile(p.New)
	if err != nil {
		return fmt.Errorf("计算待应用包校验值失败: %w", err)
	}
	meta, _ := ReadMeta(exe)
	if meta == nil {
		meta = &Meta{}
	}

	trash := pickTrashName(exe)
	if err := os.Rename(exe, trash); err != nil {
		return fmt.Errorf("改名自身失败（%s → %s）: %w", exe, trash, err)
	}
	if err := os.Rename(p.New, exe); err != nil {
		// 回滚：把旧文件放回原位，服务保持可用
		if rbErr := os.Rename(trash, exe); rbErr != nil {
			RecordError(exe, fmt.Sprintf("替换失败且回滚失败：%v / %v", err, rbErr))
			return fmt.Errorf("放入新包失败（%v），且回滚失败（%v）—— 需人工恢复 %s", err, rbErr, trash)
		}
		return fmt.Errorf("放入新包失败（已回滚，服务仍用旧版本）: %w", err)
	}

	if err := spawn(exe, args, logPath); err != nil {
		// 拉起新进程失败：把新包**隔离**（改名 .bad）再回滚旧文件。
		// 为什么不放回 .new：否则下次启动会拿同一个起不来的包再试一次，
		// 变成"无限重启失败"——那比升级失败严重得多。
		quarantine := p.New + ".bad"
		_ = os.Remove(quarantine)
		qErr := os.Rename(exe, quarantine)
		rbErr := os.Rename(trash, exe)
		msg := fmt.Sprintf("拉起新进程失败: %v", err)
		if qErr != nil || rbErr != nil {
			RecordError(exe, fmt.Sprintf("%s；隔离/回滚异常: %v / %v", msg, qErr, rbErr))
			return fmt.Errorf("%s；隔离或回滚异常 —— 需人工恢复 %s", msg, trash)
		}
		meta.SHA256 = newSHA
		meta.Error = msg + "（该包已隔离为 " + filepath.Base(quarantine) + "，不会自动重试）"
		_ = writeMeta(exe, meta)
		return fmt.Errorf("%s（已回滚为旧版本）", msg)
	}

	// 成功：旧二进制不再需要。旧进程通常还在退出过程中，Windows 上删不掉；
	// 删不掉不算失败，由下一次启动的 CleanupResiduals 清掉。
	_ = os.Remove(trash)

	// 状态记录改为"已应用"（此后 SHA256 指的是正在运行的这个文件）
	meta.SHA256 = newSHA
	if fi, err := os.Stat(exe); err == nil {
		meta.Size = fi.Size()
	}
	meta.AppliedAt = nowISO()
	meta.Error = ""
	_ = writeMeta(exe, meta)
	return nil
}

// ApplyAtStartup 启动期入口：清理 → 检查 → 替换。
//
// 返回 (applied, err)：
//   - applied=true 且 err==nil：**替换已完成且新进程已拉起**，调用方必须立刻 os.Exit(0)
//   - 其余情况都返回 false：服务按当前版本继续正常运行（这正是我们要的降级行为）
func ApplyAtStartup(exe string, args []string, logPath string, spawn SpawnFunc) (bool, error) {
	CleanupResiduals(exe)
	// 旧进程可能还没退干净，后台再清几次（不阻塞启动）
	cleanupResidualsLater(exe)

	st := InspectPending(exe)
	if !st.Exists {
		return false, ErrNoPending
	}
	if !st.Verified {
		// 不可用的待应用包：隔离掉，避免每次启动都重复走一遍失败路径
		quarantine := PathsFor(exe).New + ".bad"
		_ = os.Remove(quarantine)
		_ = os.Rename(PathsFor(exe).New, quarantine)
		RecordError(exe, "待应用包校验未通过："+st.Reason)
		return false, fmt.Errorf("待应用包不可用（%s），已隔离为 %s", st.Reason, filepath.Base(quarantine))
	}

	if err := ApplySwap(exe, args, logPath, spawn); err != nil {
		return false, err
	}
	return true, nil
}
