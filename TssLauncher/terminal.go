// terminal.go —— 内嵌交互终端（匿名管道 + 仿真行编辑，不再使用 ConPTY）。
// 每个运行配置一个常驻 shell 会话：cmd / powershell，stdin/stdout/stderr 全部接匿名管道。
//
// 为什么不用 ConPTY（2026-12-20）：本机实测 ConPTY 下 Ctrl+C 无法终止 pnpm/vite 这类常驻
// 程序、shell 退出后输出管道不回收、pnpm dev 行为异常。管道实现里"停止"就是直接结束 shell
// 下的子进程树，确定、可验证。代价是 shell 没有控制台，不会自己回显/行编辑——这部分由
// TerminalSession 的仿真行编辑（feed）完成：回显、退格、上下方向键历史、Ctrl+C。
// 输出写入会话缓冲并广播给订阅者（WebSocket /api/ws/term 实时推给前端 xterm.js）。
package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	termBufChunks  = 400  // 输出块缓冲上限（切 Tab/重连回放）
	termSubBufSize = 4096 // 单个订阅者通道容量；打满说明消费者卡死 ⇒ 断开让其重连重放
	termHistoryMax = 200
)

type TerminalSession struct {
	id       string
	cmd      *exec.Cmd
	stdin    *os.File // shell 的 stdin 写端
	shellPid int
	exited   bool
	exitText string
	done     chan struct{} // shell 退出后关闭

	mu     sync.Mutex
	buf    []string             // 输出块缓冲（切 Tab/重连回放）
	subs   map[chan string]bool // 实时订阅者（WebSocket）
	once   sync.Once            // 关闭 done
	closed sync.Once            // 结束会话（只做一次）

	decMu sync.Mutex
	hold  []byte // 跨读取块被截断的多字节序列（半个 GBK 字 / 半个 UTF-8 字），留到下一块再解

	// 仿真行编辑状态（feed 及其子函数在 edMu 下串行修改）
	edMu      sync.Mutex
	line      []rune
	history   []string
	histIdx   int    // == len(history) 表示正在输入新行
	promptLen int    // 最近一次提示符的显示宽度（擦除历史行时要把光标移回提示符之后）
	tail      string // 自上一个换行以来的输出尾巴（用来识别提示符）
}

type TerminalManager struct {
	mu       sync.Mutex
	sessions map[string]*TerminalSession
	exeDir   string
}

func NewTerminalManager(exeDir string) *TerminalManager {
	return &TerminalManager{sessions: map[string]*TerminalSession{}, exeDir: exeDir}
}

// shellArgv 按 shell 类型给出 argv（不用单字符串，避免引号解析差异）。
func shellArgv(shell string) []string {
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "powershell":
		return []string{"powershell.exe", "-NoLogo", "-NoProfile"}
	case "pwsh":
		return []string{"pwsh.exe", "-NoLogo", "-NoProfile"}
	default:
		return []string{"cmd.exe", "/Q", "/K"} // /K 保持常驻；回显由仿真行编辑负责
	}
}

// Ensure 惰性创建/复用会话。shell 可选 cmd(默认)/powershell/pwsh；
// 工作目录与环境变量取自运行配置——省去来回 cd（GoLand 式快捷终端）。
func (tm *TerminalManager) Ensure(id, name, workDir string, env []string, shell string) error {
	if s := tm.get(id); s != nil && !s.isExited() {
		return nil // 会话活着，直接复用
	}
	if strings.TrimSpace(workDir) == "" {
		workDir = tm.exeDir
	}
	if st, err := os.Stat(workDir); err != nil || !st.IsDir() {
		return fmt.Errorf("工作目录不存在: %s", workDir)
	}
	fullEnv := mergeEnv(os.Environ(), env)

	// 双检：并发连接同一配置时只建一个会话
	tm.mu.Lock()
	if s := tm.sessions[id]; s != nil && !s.isExited() {
		tm.mu.Unlock()
		return nil
	}
	if old := tm.sessions[id]; old != nil {
		log.Printf("终端 %s：旧会话(pid=%d)已结束，重建", id, old.shellPid)
	}
	tm.mu.Unlock()

	s, err := startSession(id, shell, workDir, fullEnv)
	if err != nil {
		return err
	}
	tm.mu.Lock()
	tm.sessions[id] = s
	tm.mu.Unlock()
	log.Printf("终端 %s：新建会话 pid=%d", id, s.shellPid)
	return nil
}

// startSession 拉起 shell。带"无窗口"标志启动可能被安全软件拦（进程秒退），
// 所以先试带标志，600ms 内就退出则退回不带标志再启动一次。
func startSession(id, shell, workDir string, env []string) (*TerminalSession, error) {
	argv := shellArgv(shell)
	lastErr := fmt.Errorf("shell 启动失败")
	for attempt := 0; attempt < 2; attempt++ {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = workDir
		cmd.Env = env
		setTermProcAttr(cmd, attempt == 0)

		stdinR, stdinW, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		stdoutR, stdoutW, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		stderrR, stderrW, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdinR, stdoutW, stderrW
		if err := cmd.Start(); err != nil {
			lastErr = err
			break
		}
		// 父进程自己持有的写端副本必须关掉：子进程退出后读端才会 EOF
		stdinR.Close()
		stdoutW.Close()
		stderrW.Close()

		s := &TerminalSession{id: id, cmd: cmd, stdin: stdinW, shellPid: cmd.Process.Pid,
			subs: map[chan string]bool{}, done: make(chan struct{}), histIdx: 0}
		waited := make(chan error, 1)
		go func() {
			// 手工 os.Pipe：Wait 不会去关读端，可以安全地在读循环之外等待
			err := cmd.Wait()
			s.markExited(err)
			waited <- err
		}()
		go s.pump(stdoutR)
		go s.pump(stderrR)

		select {
		case err := <-waited:
			s.closePipes() // 被拦/秒退：清掉这次残留，退回不带标志重试
			log.Printf("终端 %s：shell(pid=%d) 启动后 600ms 内退出(%v)，退回不带隐藏标志重试", id, cmd.Process.Pid, err)
			lastErr = fmt.Errorf("shell 立即退出: %v", err)
			continue
		case <-time.After(600 * time.Millisecond):
		}
		return s, nil
	}
	return nil, fmt.Errorf("终端启动失败: %w", lastErr)
}

func (tm *TerminalManager) get(id string) *TerminalSession {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return tm.sessions[id]
}

func (s *TerminalSession) isExited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exited
}

// pump 把一条输出管道的内容推给会话（stdout/stderr 各一条 goroutine）。
func (s *TerminalSession) pump(r *os.File) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := s.decode(buf[:n]) // 管道是原始字节（GBK/UTF-8 混杂）⇒ 转成 UTF-8 再推
			s.noteOutput(chunk)
			s.broadcast(chunk)
		}
		if err != nil {
			return
		}
	}
}

// decode 把一条输出管道刚读到的字节转成 UTF-8。
// ★管道不像 ConPTY 会自动转码：cmd/ping 等系统程序输出 GBK，原样塞进 WebSocket 文本帧
// 会被浏览器判为非法 UTF-8 并直接断连（实测 1006）。按行处理：合法 UTF-8 原样通过，
// 否则按 GBK 解码（decodeConsoleLine）；尾部不完整的多字节序列先扣住。
func (s *TerminalSession) decode(b []byte) string {
	s.decMu.Lock()
	defer s.decMu.Unlock()
	data := make([]byte, 0, len(s.hold)+len(b))
	data = append(data, s.hold...)
	data = append(data, b...)
	s.hold = nil
	if len(data) == 0 {
		return ""
	}
	cut := len(data)
	if !utf8.Valid(data) {
		// 扣住尾部不完整的 UTF-8 序列
		i := len(data) - 1
		for i >= 0 && i > len(data)-utf8.UTFMax && !utf8.RuneStart(data[i]) {
			i--
		}
		if i >= 0 && utf8.RuneStart(data[i]) && !utf8.FullRune(data[i:]) {
			cut = i
		} else if last := data[len(data)-1]; last >= 0x81 && last <= 0xFE {
			cut = len(data) - 1 // GBK 双字节的首字节落在块尾：等下一个字节
		}
	}
	s.hold = append([]byte(nil), data[cut:]...)
	data = data[:cut]
	if len(data) == 0 {
		return ""
	}
	if utf8.Valid(data) {
		return string(data)
	}
	lines := strings.Split(string(data), "\n")
	for i, ln := range lines {
		lines[i] = decodeConsoleLine([]byte(ln))
	}
	return strings.Join(lines, "\n")
}

// markExited shell 进程结束：置位、回收它留下的子进程与管道、关闭 done。
// ★不在缓冲里写"会话已结束"之类的人造文案——重连回放会把它当真实终端内容重复画出来。
func (s *TerminalSession) markExited(waitErr error) {
	s.mu.Lock()
	s.exited = true
	if waitErr != nil {
		s.exitText = waitErr.Error()
	}
	s.mu.Unlock()
	log.Printf("终端 %s 的 shell(pid=%d) 已结束: %v", s.id, s.shellPid, waitErr)
	killChildren(s.shellPid)
	s.closePipes()
	s.once.Do(func() { close(s.done) })
}

// broadcast 输出块 → 缓冲 + 全部订阅者（绝不阻塞读取）。
// 订阅者缓冲打满（消费者卡死）⇒ 关通道，handler 那边断开让前端重连重放；
// "静默丢块"会让终端画面从中间缺一段且无法恢复。
func (s *TerminalSession) broadcast(chunk string) {
	s.mu.Lock()
	s.buf = append(s.buf, chunk)
	if len(s.buf) > termBufChunks {
		s.buf = s.buf[len(s.buf)-termBufChunks:]
	}
	for ch := range s.subs {
		select {
		case ch <- chunk:
		default:
			delete(s.subs, ch)
			close(ch)
		}
	}
	s.mu.Unlock()
}

func (s *TerminalSession) closePipes() {
	s.closed.Do(func() {
		if s.stdin != nil {
			_ = s.stdin.Close()
		}
	})
}

// ============================================================ 仿真行编辑
// shell 没有控制台，不会自己回显/处理退格与方向键。这里在最前面做一层"哑终端"行编辑：
// 可打印字符回显并缓存；回车才把整行 + CRLF 写进 shell 的 stdin；Ctrl+C 结束 shell 下的
// 子进程树（常驻程序如 pnpm dev / go run 就是这样停掉的）。

// feed 处理前端击键（xterm onData 原样透传，含 ANSI 控制序列）。
func (s *TerminalSession) feed(data string) {
	rs := []rune(data)
	s.edMu.Lock()
	defer s.edMu.Unlock()
	for i := 0; i < len(rs); i++ {
		switch r := rs[i]; {
		case r == '\n':
			if i > 0 && rs[i-1] == '\r' {
				continue // CRLF 只算一次回车（粘贴的多行文本）
			}
			s.submitLocked()
		case r == '\r':
			s.submitLocked()
		case r == 3: // Ctrl+C
			s.interruptLocked()
		case r == 8 || r == 127: // Backspace / Ctrl+H
			if len(s.line) > 0 {
				s.line = s.line[:len(s.line)-1]
				s.echoLocked("\b \b")
			}
		case r == 27: // ESC 序列（方向键等）
			i += s.escapeLocked(rs, i)
		case r == '\t', r == 7:
			// Tab 补全 / 响铃：管道模式下无法补全，忽略
		case r >= 32:
			s.line = append(s.line, r)
			s.echoLocked(string(r))
		}
	}
}

// escapeLocked 处理从 rs[i] 开始的 CSI 序列，返回额外消耗的字符数。
func (s *TerminalSession) escapeLocked(rs []rune, i int) int {
	if i+1 >= len(rs) || rs[i+1] != '[' {
		return 0
	}
	j := i + 2
	for j < len(rs) && ((rs[j] >= '0' && rs[j] <= '9') || rs[j] == ';') {
		j++
	}
	if j >= len(rs) {
		return len(rs) - 1 - i
	}
	switch rs[j] {
	case 'A': // ↑ 上一条
		s.historyLocked(-1)
	case 'B': // ↓ 下一条
		s.historyLocked(1)
	}
	return j - i
}

func (s *TerminalSession) historyLocked(delta int) {
	if len(s.history) == 0 {
		return
	}
	n := s.histIdx + delta
	if n < 0 || n > len(s.history) {
		return
	}
	if n == s.histIdx {
		return
	}
	s.histIdx = n
	s.line = nil
	if n < len(s.history) {
		s.line = []rune(s.history[n])
	}
	s.redrawLocked()
}

func (s *TerminalSession) redrawLocked() {
	move := ""
	if s.promptLen > 0 {
		move = "\x1b[" + strconv.Itoa(s.promptLen) + "C"
	}
	s.echoLocked("\r" + move + "\x1b[K" + string(s.line))
}

// submitLocked 回车：整行 + CRLF 写进 shell stdin。
func (s *TerminalSession) submitLocked() {
	text := string(s.line)
	s.echoLocked("\r\n")
	s.line = nil
	if text = strings.TrimSpace(text); text != "" {
		if n := len(s.history); n == 0 || s.history[n-1] != text {
			s.history = append(s.history, text)
			if len(s.history) > termHistoryMax {
				s.history = s.history[len(s.history)-termHistoryMax:]
			}
		}
	}
	s.histIdx = len(s.history)
	_, _ = s.stdin.Write([]byte(text + "\r\n"))
}

// interruptLocked Ctrl+C：丢掉当前未提交的输入行，并结束 shell 下的全部子进程。
// 管道里没有"控制信号"可传，所以停止常驻程序只能靠结束进程——这正是放弃 ConPTY 的原因之一。
func (s *TerminalSession) interruptLocked() {
	if len(s.line) > 0 {
		s.echoLocked("^C")
	}
	s.echoLocked("\r\n")
	s.line = nil
	s.histIdx = len(s.history)
	pid := s.shellPid
	go killChildren(pid)
}

func (s *TerminalSession) echoLocked(text string) {
	s.broadcast(text)
}

// noteOutput 记录自上一个换行以来的输出尾巴；cmd 的提示符以 ">" 结尾，据此得到提示符宽度
// （历史键擦除整行时要先把光标移回提示符后面）。识别不到就按 0 处理，只是擦除位置略有偏差。
func (s *TerminalSession) noteOutput(chunk string) {
	s.edMu.Lock()
	defer s.edMu.Unlock()
	t := s.tail + chunk
	if i := strings.LastIndexByte(t, '\n'); i >= 0 {
		t = t[i+1:]
	}
	if len(t) > 2048 {
		t = t[len(t)-2048:]
	}
	s.tail = t
	tr := strings.TrimRight(t, " ")
	if strings.HasSuffix(tr, ">") {
		s.promptLen = cellWidth(tr)
	}
}

// cellWidth 估算终端显示宽度（CJK 等宽字符占 2 格）。
func cellWidth(s string) int {
	w := 0
	for _, r := range s {
		if r >= 0x1100 && !(r >= 0xFF61 && r <= 0xFF9F) {
			w += 2
		} else {
			w++
		}
	}
	return w
}

// ============================================================ 订阅 / 控制

// termSub 一次订阅的句柄。
type termSub struct {
	C       <-chan string   // 实时输出（nil = 未订阅，如会话已退出）
	backlog string          // 订阅那一刻的积压
	done    <-chan struct{} // 会话 shell 退出时关闭
	unsub   func()
}

// Subscribe 订阅实时输出：「登记订阅 + 拷贝积压」在同一把锁内完成（两步分开会丢中间的输出块）。
func (tm *TerminalManager) Subscribe(id string) (*termSub, bool) {
	s := tm.get(id)
	if s == nil {
		return nil, false
	}
	ch := make(chan string, termSubBufSize)
	s.mu.Lock()
	backlog := strings.Join(s.buf, "")
	live := !s.exited // 已退出的旧会话：不给订阅，让 handler 断开、前端重连时 Ensure 新建
	if live {
		s.subs[ch] = true
	}
	s.mu.Unlock()
	sub := &termSub{backlog: backlog, done: s.done, unsub: func() { s.unsubscribe(ch) }}
	if live {
		sub.C = ch
	}
	return sub, true
}

// Backlog 返回会话输出缓冲（前端重连/切 Tab 回放用）。
func (tm *TerminalManager) Backlog(id string) string {
	s := tm.get(id)
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Join(s.buf, "")
}

func (s *TerminalSession) unsubscribe(ch chan string) {
	s.mu.Lock()
	delete(s.subs, ch)
	s.mu.Unlock()
}

// Write 前端键盘输入 → 仿真行编辑 → shell stdin。
func (tm *TerminalManager) Write(id, data string) error {
	s := tm.get(id)
	if s == nil || s.isExited() {
		return fmt.Errorf("终端会话不存在")
	}
	s.feed(data)
	return nil
}

// Resize 管道实现里 shell 不感知终端尺寸，无需处理（保留接口给前端调用）。
func (tm *TerminalManager) Resize(id string, cols, rows int) error { return nil }

// Stop 关闭并移除会话：先结束 shell 下的子进程树，再结束 shell 本身。
func (tm *TerminalManager) Stop(id string) {
	tm.mu.Lock()
	s := tm.sessions[id]
	delete(tm.sessions, id)
	tm.mu.Unlock()
	if s != nil {
		s.terminate()
	}
}

func (s *TerminalSession) terminate() {
	killChildren(s.shellPid)
	if s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	s.closePipes()
}

// CloseAll 退出时全部回收。
func (tm *TerminalManager) CloseAll() {
	tm.mu.Lock()
	sessions := tm.sessions
	tm.sessions = map[string]*TerminalSession{}
	tm.mu.Unlock()
	for _, s := range sessions {
		s.terminate()
	}
}

// consoleHosts：控制台宿主进程名。每个控制台进程（cmd / powershell）下面都常驻一个宿主子进程，
// 它不是"用户在终端里跑的程序"，枚举 shell 子进程时必须排除：
//   - 当成在跑的程序 ⇒ 任何会话都会被判成"忙"；
//   - 把它杀掉 ⇒ 宿主没了，shell 进程还活着、内建命令（echo/ver）还能用，但之后任何外部程序
//     （ping / cmd /c …）都不再有任何输出，会话实际已废（2026-12-26 实测，Ctrl+C 之后必现）。
var consoleHosts = "@('conhost.exe','OpenConsole.exe')" // PowerShell 数组字面量，拼进下方查询

// childPids 返回 pid 的全部直接子进程号，不含控制台宿主（见 consoleHosts）。
// 查询失败按"没有子进程"处理：调用方（killChildren / 代执行）都以此为保守值。
func childPids(pid int) []string {
	if pid <= 0 {
		return nil
	}
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_Process -Filter 'ParentProcessId="+strconv.Itoa(pid)+
			"' | Where-Object { "+consoleHosts+" -notcontains $_.Name } | ForEach-Object { $_.ProcessId }").
		Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

// killChildren 结束 pid 的全部直接子进程（连同各自的子进程树）。
// 终端里跑起来的 pnpm/vite/go run 都是 shell 的子孙进程；shell 本身（及其控制台宿主）不动。
func killChildren(pid int) {
	for _, p := range childPids(pid) {
		_ = exec.Command("taskkill", "/PID", p, "/T", "/F").Run()
	}
}

// Busy 判断 id 的终端 shell 下是否还有程序在跑（会话不存在 = 不忙）。
// 代执行（/api/term/run）用它区分「命令输出暂时停了」和「命令已经结束」。
func (tm *TerminalManager) Busy(id string) bool {
	s := tm.get(id)
	if s == nil || s.isExited() {
		return false
	}
	return len(childPids(s.shellPid)) > 0
}
