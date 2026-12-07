package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	scan "github.com/TestSecScanClient/scanFun"
	"github.com/TestSecTcpSec/tcpsec"
	"github.com/TestSecTcpSec/tcpsec/clilang"
)

// pprofEnabled 仅当以 `-tags pprof` 构建时由 pprof_dev.go 的 init 置为 true。
// startPprof 定义在 main 文件里，兼容 GoLand“单文件 go build”（不会包含同包其它文件）。
var pprofEnabled bool

// startPprof 发布构建空操作；开发构建 -tags pprof 才监听 127.0.0.1:6061。
func startPprof() {
	if !pprofEnabled {
		return
	}
	go func() {
		_ = http.ListenAndServe("127.0.0.1:6061", nil)
	}()
}

func main() {
	// Windows 控制台默认代码页 936，中文帮助/日志在 cmd 下会乱码；先切 UTF-8。
	clilang.SetupConsoleUTF8()
	// 命令行帮助（2026-11-02）：必须在自替换/日志/配置初始化之前 —— 新机器第一次部署时
	// 配置文件可能还不存在，用户就是靠 help 学会怎么用 -controller/-token 接入控制器。
	// 语言按「TSS_CLI_LANG > ScanConfig.yaml 的 Language > 系统语言」解析（2026-11-04）。
	if tcpsec.IsHelpArg(os.Args[1:]) {
		lang := clilang.Resolve(clilang.ReadLanguage(conf.GetDIr() + "ScanConfig/ScanConfig.yaml"))
		tcpsec.PrintNodeCLIHelp(tcpsec.NodeCLIHelpInfo{
			RoleCN:     "扫描节点",
			RoleEN:     "Scan Node",
			ConfigFile: "ScanConfig/ScanConfig.yaml",
			AddrKey:    "scan.ControllerAddr",
			TokenKey:   "scan.TcpSec.EnrollToken",
			CertDirKey: "scan.TcpSec.CertDir",
			CertDir:    "certs/scannode",
		}, tcpsec.HelpLanguage(lang))
		return
	}
	// 分布式接入参数（-controller / -token）：解析在此、写配置在 Init 之后
	// （Init 才设置 conf.GConf.YamlFile；提前写会落到空路径）。
	nodeCLI := tcpsec.ParseNodeCLI(os.Args[1:])

	// 自替换（2026-09-25）：GUI 推送的更新包在**下次启动**时生效。
	// 必须是 main 的第一件事 —— 运行中的 exe 无法覆盖自身，替换只能发生在启动期；
	// 替换成功会立刻 os.Exit(0) 并拉起新进程，越晚调用就越可能"已连控制器、已起任务协程"再退。
	scan.TrySelfSwap()

	// 重启拉起的子进程（CREATE_NEW_CONSOLE）启动时把 stdout/stderr 挂回自己的控制台窗口，
	// 否则 Go exec.Cmd 会将其指向 NUL，窗口空白（2026-09-06）
	scan.AttachConsoleOutput()
	scanFun := &scan.ScanFunClient{}
	scanFun.Init() //程序启动 扫描初始化
	applyNodeCLI(nodeCLI)
	//打印本进程 会话/窗口站/桌面（重启后任务管理器可见性排查，2026-09-06）
	scan.PrintWindowStationInfo()
	//初始化Tcp收到数据工作线程池
	scan.InitClientWorker()
	// 控制器地址改为配置项（scan.ControllerAddr），未配置时回落到本机默认端口。
	// 这解掉了 v1 时代"扫描节点装到别的机器必须改代码重编译"的硬约束（见 CLAUDE.md 3.189）。
	// 控制器地址：命令行显式指定优先（并已写进配置），否则读 ScanConfig.yaml
	ctrlAddr := nodeCLI.ControllerAddr
	if ctrlAddr == "" {
		ctrlAddr = scan.TcpSecAddr("")
	}
	// v1 已删除（2026-09-19）：**v2（TLS 1.3 双向认证）是唯一传输**
	go scanFun.StartTcpSec(ctrlAddr)

	// pprof 仅开发构建启用（`-tags pprof`）：
	//   http://127.0.0.1:6061/debug/pprof/goroutine?debug=2
	// 发布构建不编译 pprof_dev.go，二进制内不含 net/http/pprof，也不监听 6061。
	startPprof()

	// 崩溃兜底（2026-09-21）：
	//   SetupCrashLog 把 stderr 重定向到 log/system/scan-system-<日期>.log——**任意协程**未捕获的
	//   panic 由运行时直接写 fd 2，只有这样才能保证崩溃现场（含全部 goroutine 栈）落盘；
	//   RecoverCrash 是 main 协程的兜底：记录 panic 值 + 堆栈、刷盘后以非 0 码退出。
	conf.SetupCrashLog()
	defer conf.RecoverCrash()
	defer conf.ShutdownLog()
	select {}
	//系统保留端口查询
	//netsh interface ipv4 show excludedportrange protocol=tcp
	//删除系统保留端口
	//net stop winnat
	//netsh interface ipv4 delete excludedportrange protocol=tcp startport=8984 numberofports=100
}

// applyNodeCLI 把 -controller / -token 持久化到 ScanConfig/ScanConfig.yaml。
//
// 必须在 scanFun.Init() 之后调用：Init 才设置 conf.GConf.YamlFile；提前写会落到空路径。
// 写盘而不是只用内存，是因为节点可能被控制器重启/自替换拉起——只有配置文件能保证下次
// 启动仍然连同一台控制器；令牌也一样（getSecClient 每轮重连都从配置重读）。
func applyNodeCLI(cli tcpsec.NodeCLIOptions) {
	if cli.ControllerAddr != "" {
		if err := conf.SetYaml("scan.ControllerAddr", cli.ControllerAddr); err != nil {
			fmt.Fprintln(os.Stderr, "[CLI] failed to write scan.ControllerAddr:", err)
		} else {
			fmt.Println("[CLI] scan.ControllerAddr =", cli.ControllerAddr, "(saved)")
		}
	}
	if cli.EnrollToken != "" {
		if err := conf.SetYaml("scan.TcpSec.EnrollToken", cli.EnrollToken); err != nil {
			fmt.Fprintln(os.Stderr, "[CLI] failed to write scan.TcpSec.EnrollToken:", err)
		} else {
			fmt.Println("[CLI] scan.TcpSec.EnrollToken =", maskToken(cli.EnrollToken), "(saved)")
			// 与控制器下发 v2 升级指令时的写法一致：有令牌即启用 v2
			_ = conf.SetYaml("scan.TcpSec.Enable", true)
		}
	}
}

// maskToken 终端回显时遮蔽口令（避免密码被终端历史/截图带走）。
func maskToken(token string) string {
	token = strings.TrimSpace(token)
	if len(token) <= 10 {
		return "***"
	}
	return token[:5] + "***" + token[len(token)-4:]
}
