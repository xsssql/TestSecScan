// termrun.go —— 在运行配置的内嵌终端里执行一条命令并收集输出（POST /api/term/run）。
// 给 MCP 的 terminal_run 工具用：外部 AI 没有 WebSocket 终端，需要"发一条命令、拿到输出"的
// 请求/响应语义。复用 TerminalManager 的常驻会话（与网页终端是同一个 shell，输出互相可见）。
//
// 输出结束的判定：shell 是管道实现、没有"命令执行完"的信号，只能按"静默"推断——
// 连续 quietMs 没有新输出即认为命令结束；总时长受 timeoutMs 约束（常驻程序会被截断并标记）。
package main

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

const (
	termRunDefaultTimeoutMs = 20000
	termRunMaxTimeoutMs     = 120000
	termRunDefaultQuietMs   = 500
	termRunMaxQuietMs       = 10000
	termRunOutputCap        = 256 * 1024 // 收集输出上限（字节），超出部分丢弃并标记 truncated
	termRunFreshWait        = 5 * time.Second
)

type termRunRequest struct {
	ID        string `json:"id"`
	Command   string `json:"command"`
	TimeoutMs int    `json:"timeoutMs"`
	QuietMs   int    `json:"quietMs"`
}

type termRunResult struct {
	Output      string `json:"output"`
	TimedOut    bool   `json:"timedOut"`    // 到达 timeoutMs 仍在输出（命令未结束或为常驻程序）
	Truncated   bool   `json:"truncated"`   // 输出超过上限被截断
	Overflow    bool   `json:"overflow"`    // 订阅缓冲溢出 / shell 中途退出，输出可能不完整
	ShellExited bool   `json:"shellExited"` // shell 在执行期间退出
}

// ansiRe 匹配 CSI / OSC 等 ANSI 转义序列（终端输出里的颜色、清屏、光标移动）。
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)|\x1b[@-Z\\\\-_]")

func stripANSI(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "")
}

// runInTerminal 确保 id 的终端会话存在，逐行写入命令，收集输出直到静默 / 超时 / shell 退出。
func (a *WebApp) runInTerminal(ctx context.Context, req termRunRequest) (interface{}, error) {
	command := strings.ReplaceAll(strings.TrimSpace(req.Command), "\r\n", "\n")
	if command == "" {
		return nil, errors.New("缺少 command")
	}
	comp := a.pm.Comp(req.ID)
	if comp == nil {
		return nil, errors.New("配置 " + req.ID + " 不存在")
	}
	if req.TimeoutMs <= 0 {
		req.TimeoutMs = termRunDefaultTimeoutMs
	}
	if req.TimeoutMs > termRunMaxTimeoutMs {
		req.TimeoutMs = termRunMaxTimeoutMs
	}
	if req.QuietMs <= 0 {
		req.QuietMs = termRunDefaultQuietMs
	}
	if req.QuietMs > termRunMaxQuietMs {
		req.QuietMs = termRunMaxQuietMs
	}

	if err := a.tm.Ensure(req.ID, comp.Name, comp.WorkDir, comp.Env, comp.Shell); err != nil {
		return nil, err
	}
	sub, ok := a.tm.Subscribe(req.ID)
	if !ok || sub.C == nil {
		return nil, errors.New("终端会话不可用（shell 已退出），请重试")
	}
	defer sub.unsub()

	// 新建会话可能还没打印提示符（powershell 启动慢）：命令写早了会丢。先等首个输出块。
	if sub.backlog == "" {
		waitFirst := time.NewTimer(termRunFreshWait)
		defer waitFirst.Stop()
	firstWait:
		for {
			select {
			case _, ok := <-sub.C: // 首个输出块（提示符）：丢弃即可，会话缓冲里仍有一份
				if !ok {
					return nil, errors.New("终端会话已退出")
				}
				break firstWait
			case <-waitFirst.C:
				break firstWait
			case <-sub.done:
				return nil, errors.New("终端 shell 立即退出")
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}

	// 终端里还有程序在跑（上一条命令没结束，或网页端正跑着东西）：新命令只会排在它后面，
	// 既拿不到自己的输出，也打断不了它。直接拒绝，让调用方先等待或发 Ctrl+C。
	if a.tm.Busy(req.ID) {
		return nil, errors.New("终端里还有程序在运行（上一条命令未结束）：请等它结束，或发送 Ctrl+C 结束它后再执行")
	}

	res := &termRunResult{}
	collect := func(chunk string) {
		n := len(chunk)
		// 仿真行编辑把每个击键单独回显成一个块，这里必须逐块累计而不是按文本去重
		if len(res.Output)+n > termRunOutputCap {
			keep := termRunOutputCap - len(res.Output)
			res.Output += chunk[:max(keep, 0)]
			res.Truncated = true
			return
		}
		res.Output += chunk
	}
	quiet := time.NewTimer(time.Duration(req.QuietMs) * time.Millisecond)
	defer quiet.Stop()
	kick := func() { // 有新输出：重新开始计静默
		if !quiet.Stop() {
			select {
			case <-quiet.C:
			default:
			}
		}
		quiet.Reset(time.Duration(req.QuietMs) * time.Millisecond)
	}
	timeout := time.NewTimer(time.Duration(req.TimeoutMs) * time.Millisecond)
	defer timeout.Stop()

	for _, line := range strings.Split(command, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		mark := len(res.Output) // 本行回显的起点
		if err := a.tm.Write(req.ID, line+"\r"); err != nil {
			return nil, err
		}
		kick()
	waiting:
		for {
			select {
			case chunk, ok := <-sub.C:
				if !ok {
					res.Overflow = true
					break waiting
				}
				collect(chunk)
				kick()
			case <-quiet.C:
				// 输出暂时停了不等于命令结束（ping 两次回复间隔 1 秒 > 默认静默 500ms）：
				// shell 下还有子进程 ⇒ 命令在跑，继续等到它退出或超时。
				// Busy 要起一次 PowerShell（约 1 秒），必须异步做：同步阻塞的话这期间
				// 到达的输出会留在通道里没被读走就返回了（联调实测 ping 输出整段丢失）。
				busy := make(chan bool, 1)
				go func() { busy <- a.tm.Busy(req.ID) }()
				select {
				case stillRunning := <-busy:
					if stillRunning {
						continue // 命令还在跑：静默计时器不重启，下次有输出 kick 再重新计
					}
				case chunk, ok := <-sub.C: // 检查期间又有输出：作废这次判定，回去继续收
					if !ok {
						res.Overflow = true
						break waiting
					}
					collect(chunk)
					kick()
					continue
				case <-timeout.C:
					res.TimedOut = true
				case <-sub.done:
					res.ShellExited = true
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				break waiting
			case <-timeout.C:
				res.TimedOut = true
				break waiting
			case <-sub.done:
				res.ShellExited = true
				break waiting
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		// 补读通道里剩余的块（退出等待的那一刻可能还有没 select 到的输出）
	drain:
		for {
			select {
			case chunk, ok := <-sub.C:
				if ok {
					collect(chunk)
				}
			default:
				break drain
			}
		}
		// 去掉本行命令回显（仿真行编辑回显原文 + CRLF）和随后的下一帧提示符，只留命令输出
		res.Output = trimTrailingPrompt(stripEcho(res.Output, mark, line))
		if res.TimedOut || res.ShellExited {
			break
		}
	}
	res.Output = strings.TrimLeft(stripANSI(res.Output), "\n")
	return res, nil
}

// trimTrailingPrompt 去掉末尾的 shell 提示符（cmd 的 `C:\path>`、PowerShell 的 `PS C:\path> `）。
// 命令结束后 shell 会立刻打印下一帧提示符，对调用方是噪音。只认"最后一行（无换行结尾）
// 且以 > 结尾"的短行，其它输出原样保留。
func trimTrailingPrompt(s string) string {
	i := strings.LastIndexByte(s, '\n')
	last := s[i+1:]
	if last == "" || len(last) > 1024 || !strings.HasSuffix(strings.TrimRight(last, " "), ">") {
		return s
	}
	return s[:i+1]
}

// stripEcho 去掉从 mark 开始的命令回显（回显内容 = 命令原文，可能被拆成多个块拼在一起）。
// 回显最多出现两遍：第一遍来自本进程的仿真行编辑（shell 没有控制台，不会自己回显）；
// 第二遍来自 PowerShell —— 它在 stdin 被重定向时会自己再把输入行原样打印一次（cmd 不会）。
func stripEcho(out string, mark int, line string) string {
	if mark > len(out) {
		return out
	}
	head, tail := out[:mark], out[mark:]
	echo := line + "\r\n"
	for i := 0; i < 2 && strings.HasPrefix(tail, echo); i++ {
		tail = tail[len(echo):]
	}
	if strings.HasPrefix(tail, line) { // 还没等到回显后的换行（静默期内没输出）
		tail = tail[len(line):]
	}
	return head + tail
}
