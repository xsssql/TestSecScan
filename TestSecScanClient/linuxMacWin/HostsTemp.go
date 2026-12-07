package linuxMacWin

// HostsTemp.go —— 「临时 Hosts 叠层」：定时刷新 Cookie 期间临时叠加任务 Hosts（2026-10-27）
//
// 背景：任务「高级设置」勾选「定时刷新Cookie」后，控制器每 10 分钟经 ReRequest 链路让节点
// 随机重访该任务的若干数据包。刷新必须使用**任务自己的 Hosts**（GUI > 新建Web任务 >
// 任务设置3），否则：
//   - 任务还没真正开始扫描时（等待调度/排队），节点上根本没应用过该任务的 Hosts，刷新打到
//     公网真实域名；
//   - 多个任务的 Hosts 域名互相冲突（如任务A `127.0.0.1 a.com`、任务B `10.10.10.188 a.com`），
//     刷新若沿用节点当前 Hosts，会访问到别的任务映射的地址。
//
// 但刷新只是"访问几个页面保活"，**不能长期占用/改写用户的 Hosts**：任务扫描期间的同名域名
// 冲突本来就要求串行扫描，而刷新的窗口很短。因此这里采用「备份 → 叠加 → 执行 → 还原」：
//  1. 读出用户 hosts **原始全文**（逐字节快照，注释/空行/别名/行内注释全部保留）；
//  2. 把任务 Hosts 的数据行写到**最顶部**（头部连续注释块之后、原有数据行之前），并删除
//     原有文件中与任务域名冲突的数据行（保证解析器命中任务条目）；
//  3. 执行刷新；
//  4. 无论成功/失败/ panic 都还原：窗口内无人改动时逐字节写回原始全文（原文件此前不存在则
//     删除我们创建的文件）；窗口内有其它写入时按"快照 + 新增条目"对账（见下文并发口径）。
//
// 并发口径（两层锁 + 写入日志回放）：
//   - tempHostsMu：多个任务同时刷新时串行化整个"叠层→执行→还原"窗口，避免 A 还原时把 B 的
//     叠层一起抹掉；
//   - hostsMu：**只在"快照+叠加"与"还原"两段短临界区持有**，不跨越 fn 里的 HTTP 请求。
//     原因：重访可能因目标不可达而重试很久（线程池 30s×3 次×多包），若整窗口持锁，会长时间
//     阻塞任务启动 SetHosts / 配置广播（反而严重干扰用户）。
//   - 窗口内其它链路写入（任务启动 SetHosts / 配置广播 / 插件整文保存 / ClearHosts）照常
//     合并进"叠加后"的文件，同时被 `recordHostsOp` **记录成操作日志**；还原时以"原始快照 +
//     按序回放这些操作"作为最终内容 —— 精确等价于"没有本次叠层时那些写入应得到的结果"，
//     不会丢失窗口内的新条目（包括与任务条目完全相同的条目）。
//   - 外部进程在窗口内直接改 hosts 不经过本包：不记入日志，还原时会被快照覆盖（窗口=一次
//     刷新时长；与"整窗口持锁"方案的取舍相同）。

import (
	"fmt"
	"os"
	"strings"
	"sync"
)

// tempHostsMu 串行化所有「临时 Hosts 会话」（同一节点同一时刻只允许一个刷新窗口）。
var tempHostsMu sync.Mutex

// hostsOpKind 窗口内其它链路对 hosts 的写入类型（会话结束后按序回放）。
type hostsOpKind int

const (
	hostsOpSet   hostsOpKind = iota // SetHosts：合并新条目
	hostsOpWhole                    // WriteHostsContent：整文覆盖
	hostsOpClear                    // ClearHosts：清数据行、保留注释/回环
)

// hostsOp 一次窗口内写入（content 语义随 kind 变化）。
type hostsOp struct {
	kind    hostsOpKind
	content string
}

// tempHostsSession 一次临时 Hosts 会话期间捕获的其它写入。
// 由 hostsMu 保护（tempHostsMu 已保证同一时刻最多一个活跃会话）。
type tempHostsSession struct {
	ops []hostsOp
}

// activeTempSession 当前活跃的临时会话；nil = 不在窗口内。
var activeTempSession *tempHostsSession

// recordHostsOp 记录窗口内的其它 hosts 写入（调用方必须持有 hostsMu）。
// 窗口外调用 = no-op（绝大多数写入走这里返回）。
func recordHostsOp(kind hostsOpKind, content string) {
	if activeTempSession == nil {
		return
	}
	activeTempSession.ops = append(activeTempSession.ops, hostsOp{kind: kind, content: content})
}

// HostsRestoreError 表示临时 Hosts 会话的**还原阶段**失败（刷新本身已经执行完）。
//
// 调用方用 errors.As 区分：还原失败时任务 Hosts 可能残留在系统 hosts 里，需要以更高
// 等级提示运维；而叠层失败（本类型之外的 error）表示刷新已被跳过，系统 hosts 未受影响。
type HostsRestoreError struct{ Err error }

func (e *HostsRestoreError) Error() string { return "还原用户 hosts 失败: " + e.Err.Error() }

// Unwrap 支持 errors.Is / errors.As 继续向底层错误追溯。
func (e *HostsRestoreError) Unwrap() error { return e.Err }

// WithTemporaryHosts 在系统 hosts 上临时叠加 entries（任务 Hosts 原文），执行 fn 后原样还原。
//
// entries 为空/纯注释时直接执行 fn（不触碰 hosts）。任何叠层失败都**不会**执行 fn：
// 宁可跳过本轮 Cookie 刷新，也不能带着错误的域名映射去请求（可能把任务 Cookie 发到错误主机）。
func WithTemporaryHosts(entries string, fn func()) error {
	return withTemporaryHostsAt(hostsPath(), entries, fn)
}

// withTemporaryHostsAt 是 WithTemporaryHosts 的实现体（path 可注入，便于单测）。
func withTemporaryHostsAt(path, entries string, fn func()) (err error) {
	if strings.TrimSpace(entries) == "" {
		fn()
		return nil
	}

	tempHostsMu.Lock()
	defer tempHostsMu.Unlock()

	// ── 临界区 1：快照 + 叠加写（短）────────────────────────────────────
	hostsMu.Lock()
	original, existed, readErr := readHostsStrict(path)
	if readErr != nil {
		hostsMu.Unlock()
		return fmt.Errorf("读取 hosts 失败，已跳过本次刷新: %w", readErr)
	}
	overlaid, applied := overlayHosts(original, entries)
	if applied == 0 {
		// 任务 Hosts 里没有有效数据行（全是注释/空行）：等价于不改动
		hostsMu.Unlock()
		fn()
		return nil
	}
	if strings.TrimSpace(overlaid) == "" {
		hostsMu.Unlock()
		return fmt.Errorf("临时 hosts 结果为空，已跳过本次刷新")
	}
	// 注册会话（自这一刻起的其它写入会被 recordHostsOp 记录），再写叠加内容。
	session := &tempHostsSession{}
	activeTempSession = session
	if writeErr := writeHostsAtomic(path, overlaid); writeErr != nil {
		activeTempSession = nil
		hostsMu.Unlock()
		return fmt.Errorf("写入临时 hosts 失败，已跳过本次刷新: %w", writeErr)
	}
	hostsMu.Unlock()

	// ── 执行刷新（不持锁，允许其它 hosts 写入进行）────────────────────────
	// 还原放在 defer：fn 返回、提前 return、甚至 panic 都能恢复用户 hosts。
	defer func() {
		if restoreErr := restoreHostsAfterSession(path, original, existed, session); restoreErr != nil {
			err = &HostsRestoreError{Err: restoreErr}
		}
	}()

	fn()
	return nil
}

// restoreHostsAfterSession 在临时会话结束后还原用户 hosts。
//
// 最终内容 = 原始快照 + 按序回放窗口内记录的其它写入（SetHosts 合并 / 整文覆盖 / 清空）。
// 无记录时逐字节还原快照（原文件不存在则删除本次创建的文件）。
func restoreHostsAfterSession(path, original string, existed bool, session *tempHostsSession) error {
	hostsMu.Lock()
	defer hostsMu.Unlock()

	// 先注销会话：本函数自己的写入不得再被记录。
	if activeTempSession == session {
		activeTempSession = nil
	}

	target := original
	for _, op := range session.ops {
		switch op.kind {
		case hostsOpSet:
			target = mergeHosts(target, op.content)
		case hostsOpWhole:
			target = op.content
		case hostsOpClear:
			target = clearHostsContent(target)
		}
	}

	if len(session.ops) == 0 {
		if existed {
			return writeHostsAtomic(path, original)
		}
		return removeHostsFile(path)
	}
	// 窗口内确有写入：落盘"原文 + 回放结果"。即使其中某个 ClearHosts 把内容清空，
	// 也按它真实的语义落地（与那次调用在当前文件上的效果一致）。
	return writeHostsAtomic(path, target)
}

// removeHostsFile 删除本次会话创建的 hosts（原文件本就不存在）。
func removeHostsFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// overlayHosts 生成「任务条目置顶 + 去掉冲突旧行」的临时 hosts 内容。
//
// 返回 (叠加后的全文, 实际写入的任务条目行数)。行数为 0 表示 entries 中没有有效数据行
// （注释/空行会被忽略，与系统 hosts 语义一致），调用方不应写文件。
//
// 任务条目按系统 hosts 格式解析：`IP 主机名 [别名...] [# 行内注释]`，一行可映射多个主机名；
// 写入时保留全部别名（不像 mergeHosts 只取第一个域名），因为任务 Hosts 可能用
// `127.0.0.1 a.com www.a.com` 这种写法。
func overlayHosts(existing, entries string) (string, int) {
	type taskEntry struct {
		line  string   // 写出行：IP + TAB + 主机名（空格分隔）
		names []string // 小写主机名，用于与原有行判冲突
	}
	var taskEntries []taskEntry
	mapped := make(map[string]bool)

	for _, raw := range splitLines(entries) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if idx := strings.Index(trimmed, "#"); idx != -1 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		names := make([]string, 0, len(fields)-1)
		for _, host := range fields[1:] {
			names = append(names, strings.ToLower(host))
			mapped[strings.ToLower(host)] = true
		}
		taskEntries = append(taskEntries, taskEntry{
			line:  fields[0] + "\t" + strings.Join(fields[1:], " "),
			names: names,
		})
	}
	if len(taskEntries) == 0 {
		return existing, 0
	}

	existingLines := splitLines(existing)

	// 头部连续注释/空行块（与 mergeHosts 同一口径）：任务条目插在它之后、数据行之前。
	headerEndIdx := 0
	for i, line := range existingLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			headerEndIdx = i + 1
		} else {
			break
		}
	}

	var body []string
	for _, line := range existingLines[headerEndIdx:] {
		if conflictsWithHosts(line, mapped) {
			continue
		}
		body = append(body, line)
	}

	var segs []string
	if header := strings.Join(existingLines[:headerEndIdx], "\n"); strings.TrimSpace(header) != "" {
		segs = append(segs, header)
	}
	taskLines := make([]string, 0, len(taskEntries))
	for _, entry := range taskEntries {
		taskLines = append(taskLines, entry.line)
	}
	segs = append(segs, strings.Join(taskLines, "\n"))
	if b := strings.Join(body, "\n"); strings.TrimSpace(b) != "" {
		segs = append(segs, b)
	}
	return strings.TrimRight(strings.Join(segs, "\n"), "\n") + "\n", len(taskEntries)
}

// conflictsWithHosts 判断一行 hosts 是否映射了 mapped 中的任一主机名。
// 注释/空行/非数据行一律不冲突（原样保留）。
func conflictsWithHosts(line string, mapped map[string]bool) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	if idx := strings.Index(trimmed, "#"); idx != -1 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	fields := strings.Fields(trimmed)
	if len(fields) < 2 {
		return false
	}
	for _, host := range fields[1:] {
		if mapped[strings.ToLower(host)] {
			return true
		}
	}
	return false
}
