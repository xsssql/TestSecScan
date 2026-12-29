// main.go —— TSS 开发启动器入口（HTTP + WebSocket 架构，浏览器渲染）。
//
// 架构（2026-12-19 终版）：
//   - Go 进程：本机 HTTP 服务（127.0.0.1）承载 Vue3 静态资源 + REST 控制面 +
//     WebSocket 数据面（日志流 /api/ws/log、终端双向流 /api/ws/term）；
//   - 渲染在用户自己的浏览器（Chrome/Edge），与本机 WebView2 故障完全无关；
//   - 启动时自动打开浏览器；托盘常驻（打开网页 / 退出）；
//   - 终端命令交互实时：xterm 击键 → WebSocket → ConPTY stdin 即时写入，
//     ConPTY 输出即时回推（无轮询）。
//   - 外部 AI 工具入口：`TssLauncherConsole.exe mcp`（stdio MCP 桥，转成上面的 REST 请求，
//     见 mcp.go）；`mcp-config` 打印 MCP 客户端配置。两个子命令都不进托盘、不开监听。
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"time"

	"github.com/getlantern/systray"
)

//go:embed all:frontend/dist
var distFS embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

// buildTime：build.bat 通过 -ldflags -X 注入的构建时间戳（页面 header 显示）。
var buildTime = "dev-build"

// defaultPort：默认监听端口（-port 可覆盖）
var defaultPort = 18799

// -no-browser：启动后不自动打开浏览器（脚本/测试用）
var noBrowser = false

func init() {
	flag.BoolVar(&noBrowser, "no-browser", false, "启动后不自动打开浏览器")
	flag.IntVar(&defaultPort, "port", defaultPort, "监听端口")
}

// logFatal 致命错误落盘 + 系统消息框（windowsgui 无控制台，错误必须可见）。
func logFatal(format string, args ...interface{}) {
	msg := time.Now().Format("2006-01-02 15:04:05") + " " + fmt.Sprintf(format, args...) + "\n"
	if f, err := os.OpenFile("launcher-error.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = f.WriteString(msg)
		_ = f.Close()
	}
	messageBox("TssLauncher 启动失败", msg)
	log.Print(msg)
}

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	// 子命令：`mcp` = stdio MCP 服务（外部 AI 工具的入口，不进托盘、不开 HTTP 监听）；
	// `mcp-config` = 打印可粘贴进 MCP 客户端的配置 JSON。均须在 NewProcManager 之前返回：
	// 否则首跑会在 exe 目录生成 launcher.json。
	// ★子命令的参数写在子命令之后（`mcp --port 18811`），而标准 flag.Parse 遇到第一个非 flag
	// 参数就停、根本看不到后面的 --port ⇒ 静默连到默认端口（曾因此把联调写到正式实例上）。
	// 所以这里单独用一个 FlagSet 解析子命令之后的参数。
	if len(os.Args) > 1 && (os.Args[1] == "mcp" || os.Args[1] == "mcp-config") {
		fs := flag.NewFlagSet(os.Args[1], flag.ContinueOnError)
		fs.SetOutput(os.Stderr)
		port := fs.Int("port", defaultPort, "启动器 HTTP 监听端口")
		key := fs.String("key", "", "MCP API Key（也可用环境变量 "+mcpKeyEnv+"）")
		if err := fs.Parse(os.Args[2:]); err != nil {
			os.Exit(2)
		}
		if fs.NArg() > 0 {
			fmt.Fprintf(os.Stderr, "mcp: 无法识别的参数 %v\n", fs.Args())
			os.Exit(2)
		}
		if os.Args[1] == "mcp" {
			os.Exit(runMCP(*port, *key))
		}
		printMCPConfig(*port, *key)
		return
	}
	flag.Parse()

	pm := NewProcManager()
	pm.Init() // 读取/首跑生成 launcher.json
	tm := NewTerminalManager(pm.ExeDir())

	// 监听端口取值顺序：命令行 -port > 设置页保存的端口 > 默认 18799。
	// 命令行给过就认命令行（测试/临时换端口用）；没给就用设置里的，这样「设置 → 端口」重启后生效。
	portFromCLI := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portFromCLI = true
		}
	})
	if !portFromCLI {
		defaultPort = pm.GetSettings(defaultPort).Port
	}
	app := NewWebApp(pm, tm, buildTime, defaultPort)

	addr := fmt.Sprintf("127.0.0.1:%d", defaultPort)
	url := "http://" + addr + "/"

	// ★先占端口再起服务：重复双击 exe 时，旧版会在后台 goroutine 里 ListenAndServe 失败 →
	// 弹"启动失败"消息框并僵死成第二个托盘进程。现在检测到已在运行就直接打开网页退出。
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if isAddrInUse(err) {
			if !noBrowser {
				openBrowser(url)
			}
			log.Printf("已有实例在运行（%s 已被占用），直接打开网页后退出: %v", addr, err)
			return
		}
		logFatal("HTTP 端口监听失败: %v", err)
		return
	}
	srv := &http.Server{Handler: app.routes(distFS)}

	go func() {
		log.Printf("TSS 开发启动器: http://%s/", addr)
		log.Printf("配置文件: %s", pm.CfgPath())
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			logFatal("HTTP 服务退出: %v", err)
		}
	}()

	if !noBrowser {
		openBrowser(url)
	}

	// 托盘常驻（阻塞）：菜单「打开网页」重新拉起浏览器，「退出」真正结束
	// 退出：先把启动器拉起来的东西全部停掉——终端里跑的程序、各配置的进程树——再关服务。
	// 只杀父进程会留一堆孤儿（Electron / vite / go run 的孙进程），所以都走进程树终止。
	quit := func() {
		tm.CloseAll()
		pm.StopAll()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	// 托盘「退出」与 Ctrl+C / 控制台关闭信号走同一条清理路径
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, os.Signal(syscall.Signal(21))) // Windows 上 Ctrl+Break 走 SIGBREAK
	go func() {
		<-sig
		quit()
		os.Exit(0)
	}()
	runTray(func() { openBrowser(url) }, quit)

	log.Println("已退出")
}

// isAddrInUse 判断监听错误是否为"端口已被占用"（Windows: WSAEADDRINUSE = 10048；syscall 包未导出该常量）。
func isAddrInUse(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		var sysErr syscall.Errno
		if errors.As(opErr.Err, &sysErr) {
			return sysErr == 10048 || sysErr == syscall.EADDRINUSE
		}
	}
	return strings.Contains(err.Error(), "address already in use") ||
		strings.Contains(err.Error(), "通常每个套接字地址")
}

func openBrowser(url string) {
	// rundll32 打开用户默认浏览器（浏览器渲染，与本进程零依赖）
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// runTray 系统托盘常驻：打开网页 / 退出。
func runTray(onOpen func(), onExit func()) {
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTitle("TSS Dev Launcher")
		mOpen := systray.AddMenuItem("打开网页", "Open in browser")
		systray.AddSeparator()
		mExit := systray.AddMenuItem("退出", "Quit")
		for {
			select {
			case <-mOpen.ClickedCh:
				onOpen()
			case <-mExit.ClickedCh:
				onExit()
				return
			}
		}
	}, func() {})
}
