package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/AiAgent/aiAgent"
	"github.com/AiAgent/aiAgent/pluginHost"
	aiFun "github.com/AiAgent/aiFun"
	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/tcpsec"
	"github.com/TestSecTcpSec/tcpsec/clilang"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// AiAgent —— AI 渗透代理 节点入口
// ============================================================================
// 定位：与扫描节点(Source=2)同级的独立进程（TcpServerMap.Source=3），
//      持有 LLM 调用、浏览器自动化(chromedp)与工具执行能力，
//      接收控制器下发的「AI 分析/渗透验证漏洞」任务，过程事件实时回传 GUI 展示。
// 部署：可部署在用户电脑（有外网调 LLM API）或 DMZ（能触达内网目标），
//      支持多实例，GUI 按任务选择目标 AiAgent。
// 用法：AiAgent.exe [控制器地址:端口]（默认 127.0.0.1:8812，也可用配置文件 ai.ControllerAddr）
// ============================================================================

func main() {
	// Windows 控制台默认代码页 936，中文帮助/日志在 cmd 下会乱码；先切 UTF-8。
	clilang.SetupConsoleUTF8()
	// 命令行帮助（2026-11-02）：必须在日志/配置初始化之前 —— 新机器第一次部署时配置可能
	// 还不存在，用户就是靠 help 学会怎么用 -controller/-token 接入控制器。
	// 语言按「TSS_CLI_LANG > AiAgent.yaml 的 Language > 系统语言」解析（2026-11-04）。
	if tcpsec.IsHelpArg(os.Args[1:]) {
		lang := clilang.Resolve(clilang.ReadLanguage(conf.GetDIr() + "AiConfig/AiAgent.yaml"))
		tcpsec.PrintNodeCLIHelp(tcpsec.NodeCLIHelpInfo{
			RoleCN:     "AiAgent",
			RoleEN:     "AiAgent",
			ConfigFile: "AiConfig/AiAgent.yaml",
			AddrKey:    "ai.ControllerAddr",
			TokenKey:   "ai.TcpSec.EnrollToken",
			CertDirKey: "ai.TcpSec.CertDir",
			CertDir:    "certs/aiagent",
		}, tcpsec.HelpLanguage(lang))
		return
	}
	// 分布式接入参数（-controller / -token）：解析在此、写配置在配置初始化之后。
	nodeCLI := tcpsec.ParseNodeCLI(os.Args[1:])

	// 重启拉起的子进程（CREATE_NEW_CONSOLE）启动时把 stdout/stderr 挂回自己的控制台窗口，
	// 否则 Go exec.Cmd 会将其指向 NUL，窗口空白（2026-09-06）
	aiFun.AttachConsoleOutput()

	// ── 0. 文件日志初始化（2026-09-15 新增）────────────────────────
	// 必须在 AttachConsoleOutput **之后**：先让 stdout/stderr 指向真实控制台，分流器再接管，
	// 这样"控制台可见的每一行"都会同时落进 log/system/aiagent-system-<日期>.log。
	// 放在最前面是为了让下面的启动日志本身也进文件（否则启动阶段出的问题同样无从回溯）。
	conf.InitLogFiles()
	defer conf.ShutdownLogFiles()

	// 崩溃兜底（2026-09-21）：把 fd 2 直接指向系统日志文件。
	// AiAgent 原有的 stdout/stderr 分流是"管道 + 队列"，进程 panic 退出时可能来不及落盘；
	// 运行时打印未捕获 panic（含全部 goroutine 栈）是直接写 fd 2 的，指到文件就一定落盘。
	// RecoverCrash 再兜 main 协程：记录 panic 值 + 堆栈、刷盘后以非 0 码退出。
	conf.SetupCrashLog()
	defer conf.RecoverCrash()

	// 自替换（2026-09-25）：GUI 推送的更新包在**下次启动**时生效。
	// 位置：日志初始化之后（失败原因要能落进系统日志）、其余初始化之前（替换成功即退出，
	// 越晚调用越可能"已连控制器、已起任务协程"再退）。
	aiFun.TrySelfSwap()

	fmt.Println("==============================================")
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-01"}, "")
	fmt.Println("==============================================")
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-02"}, "", conf.SystemLogPath())
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-03"}, "", conf.LogDir())

	// ── 1. 初始化本地配置与全局状态 ────────────────────────────────
	conf.GConf.YamlFile = conf.GetDIr() + "AiConfig/AiAgent.yaml"
	_ = T.CreateDir(conf.GetDIr() + "AiConfig")
	// 首次启动生成带中文注释的默认配置（含出厂默认通讯密钥）；缺键自动补默认值
	conf.EnsureDefaultConfig()
	conf.ConfInit()
	conf.ApplyLogConfig() // 2026-09-12：初始化日志详细度（配置/环境变量 AIAGENT_VERBOSE 可覆盖）

	// ── 语言包初始化（2026-09-18）──────────────────────────────────
	// 按持久化的语言加载 AiConfig/<code>-ai.json（cn/en，后续语言放文件即生效）。
	// 位置有意放在这里：InitLogFiles 之后（这几行本身也进系统日志），
	// 且在后续所有业务日志之前 —— 否则启动阶段那批日志会用错语言。
	langFile := conf.InitLanguagePack()
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-04"}, "", langFile, "(language="+conf.GConf.Language+")")
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-05"}, "", conf.GConf.YamlFile)

	// 分布式接入参数落盘（-controller / -token）：写进 AiConfig/AiAgent.yaml，
	// 后续 GetYaml 与 TcpSec 客户端每轮重连都会读到；节点被控制器重启/自替换后仍生效。
	applyNodeCLI(nodeCLI)

	// 通信密钥：与控制器/扫描节点使用同一默认值；
	// 控制器下发（GetSetConfig 广播）后覆盖内存并持久化到 ai.TcpKey（见 aiFun/TCPData.go）
	conf.GConf.TCPKey = conf.GetYaml("ai.TcpKey", conf.DefaultTCPKey)
	if conf.GConf.TCPKey == conf.DefaultTCPKey {
		conf.LogDebug(conf.LogOption{LangKey: "ai.main-06"}, "")
		conf.LogDebug(conf.LogOption{LangKey: "ai.main-07"}, "")
	}

	// 节点 UUID：首次启动随机生成并持久化（与扫描节点 scan-xxx 命名规则区分，前缀 ai-）
	conf.GConf.UUID = conf.GetYaml("ai.UUID", "")
	if len(conf.GConf.UUID) < 1 {
		conf.GConf.UUID = "ai-" + T.RandStr(1, 12) + T.ToStr(time.Now().UnixNano()%100000)
		_ = conf.SetYaml("ai.UUID", conf.GConf.UUID)
	}

	// 打印本进程 会话/窗口站/桌面（重启后任务管理器可见性排查，2026-09-06）
	aiFun.PrintWindowStationInfo()

	// ── 2. 依赖注入：把 TCP 收发能力注入给业务包（aiAgent 引擎用） ──
	client := &aiFun.AiFunClient{}
	aiFun.SetClient(client) // 2026-09-05 节点管理：ctrlRestartNode 软重启需要断开连接句柄
	conf.Call.SendTcpData = client.SendTcpData
	conf.Call.SendTcpDataJson = client.SendTcpDataJson
	conf.Call.SendTaskEventToController = func(command2Str string, dataValue any) error {
		// 引擎上报事件/结果的统一快捷通道：一级指令固定 aiagent、目标为控制器（Command3Str 空）
		return client.SendTcpDataJson(nil, conf.AiChannel, command2Str, "", "", command2Str, dataValue)
	}

	// ── 3. 初始化 AI 引擎（会话管理/浏览器/工具注册表） ─────────────
	aiAgent.Manager.Init()

	// ── 3.2 预加载代码审计规则本地缓存（2026-08-30） ────────────────
	// 控制器注册后全量下发规则（SetCaRules，含聚合哈希）；有本地缓存且哈希未变时直接读缓存，
	// 规则变更时控制器全量重传并覆盖缓存。启动即加载保证控制器尚未下发前粗筛也有规则可用。
	aiAgent.LoadCaRulesCache()

	// ── 3.2.1 预加载全局扫描过滤规则本地缓存（2026-09-21） ──────────
	// 控制器注册后全量下发（SaveScanFilterRules），之后每次拉 AI 任务按指纹比对补发；
	// 启动即加载保证控制器尚未下发前，发包门禁也按上一份规则生效（不裸跑）。
	aiAgent.LoadScanFilterCache()

	// ── 3.2.15 预加载插件目录沙箱注册表（2026-10-13） ───────────────
	// 控制器注册后全量下发（PluginFsSandbox），之后授权变更即推送。启动即加载保证
	// 控制器尚未下发前，本机 hosts 能力门禁也按上一份授权生效（fail-closed：读不到=无条目=拒绝）。
	aiFun.LoadFsSandboxFromDisk()

	// ── 3.2.16 初始化 AiAgent 插件宿主（2026-10-13 新增）────────────────
	// 此前本端插件"只落盘不执行"；现补上 wasm 插件运行时（订阅式，与控制器同构）。
	// 位置在沙箱注册表加载之后、TCP 建链之前：插件加载只读磁盘，不依赖网络。
	aiFun.InitPluginHostFsGate(pluginHost.DefaultRoot())

	// ── 3.2.2 预加载内置工具多语言目录本地缓存（2026-09-29） ────────
	// 控制器注册后全量下发（SetAiToolCatalog，含聚合哈希）；哈希未变直接读缓存不落盘。
	// 启动即加载保证控制器尚未下发前，工具目录上报也按上一份多语言数据合并（GUI 不闪中文）。
	aiAgent.LoadToolCatalogCache()

	// ── 3.3 释放并预热代码审计 AST 引擎（2026-09-14） ────────────────
	// tree-sitter 编译的 wasm 经 go:embed 打进二进制；此处释放到 AiConfig/auditwasm/<版本>/
	// 并预热 wazero 运行时（纯 Go，无 CGo），使代码审计首次执行无需等待 wasm 编译。
	// 资源升级/重编见 tools/build_audit_wasm.md。
	aiAgent.InitCodeAudit()
	defer aiAgent.CloseCodeAudit()

	// ── 3.4 加载外部工具（2026-09-19 新增）──────────────────────────
	// 用户经 GUI 下发、由控制器签名验证通过的外部技能。启动即扫描
	// AiConfig/externaltools/：只有验签通过的工具进入工具注册表（AI 才看得到、调得动）；
	// 未签名/被篡改的目录不加载，但会被记录并在注册后上报控制器，GUI 据此提示
	// "这些工具没有签名、可能是恶意工具"并询问是否授权自动签名。
	// 控制器公钥在注册成功后由控制器下发（AiExternalToolSetKey），届时会重扫生效。
	aiAgent.InitExternalTools()

	// ── 3.5 启动心跳上报（2026-08-29 阶段4 P4-T2） ─────────────────
	// 周期上报 CPU/Mem/运行中任务数；节点失联判定依赖此心跳。间隔可在 AiAgent.yaml 配置
	hbSec := conf.GetYamlInt("ai.HeartbeatSec", 10)
	stopHB := aiAgent.StartHeartbeat(conf.GConf.UUID, "aiAgent-"+conf.GConf.UUID, time.Duration(hbSec)*time.Second)
	defer stopHB()

	// ── 3.6 启动 RequestAiTask 轮询（2026-08-30 新增）────────────────
	// 节点空闲时定期主动向控制器拉取 AI 任务，复用扫描节点 RequestTask 模式。
	// 空闲判定: RunningSessions() < Agent.MaxConcurrency；间隔可在 AiAgent.yaml 配置。
	// 控制器侧: dispatch.RequestAiTask。
	pollSec := conf.GetYamlInt("ai.RequestTaskSec", 60)
	go aiFun.AiAgentRequestTaskLoop(client, time.Duration(pollSec)*time.Second)

	// ── 3.7 初始化任务接收器并注册（2026-09-04 新增）────────────────
	// AiTaskReceiver 负责拉取 workflow 任务、消费用户提示队列。
	// SetTaskReceiver 将实例注入 TCPData 分发层，使其能处理 sendUserHint 指令。
	taskReceiver := aiFun.NewAiTaskReceiver(client)
	aiFun.SetTaskReceiver(taskReceiver)
	go taskReceiver.RunPullLoop()

	// ── 3.8 注入禁止技能检查器（2026-09-05 新增）────────────────────
	// 启动即全局生效：手动任务（AiPentestTask）与拉模式任务（AiTaskPayload）共用
	// taskReceiver 的 enforcer。enforcer 内置危险操作基线（删除/插入数据等危险接口
	// 一律拦截，http_request 另做 DELETE 方法/删除类 URL/破坏性 SQL payload 内容级检查），
	// 拉模式任务收到 payload 时在基线上叠加任务级禁止项。会话创建时取检查器快照，
	// 所有工具调用在白名单校验之后、权限分级之前经过此检查。
	aiAgent.SetToolBlockChecker(taskReceiver.BanBlock)

	// ── 4. 连接控制器并常驻（内部含断线重连） ─────────────────────
	// 地址优先级：-controller / 位置参数 > ai.ControllerAddr > 本地默认。
	// 命令行值已在上面写进配置；这里再优先一次是为了"配置写失败也能连上"（显式参数优先）。
	addr := nodeCLI.ControllerAddr
	if addr == "" {
		addr = conf.GetYaml("ai.ControllerAddr", "127.0.0.1:8812")
	}
	fmt.Println("[AiAgent] UUID:", conf.GConf.UUID)
	conf.LogDebug(conf.LogOption{LangKey: "ai.main-08"}, "", addr)

	// v2 传输（TLS 1.3 双向认证 + HTTP/2）由 ai.TcpSec.Enable 控制（2026-09-19）
	// v1 已删除（2026-09-19）：**v2（TLS 1.3 双向认证）是唯一传输**
	client.StartTcpSec(addr) // 永不返回
}

// applyNodeCLI 把 -controller / -token 持久化到 AiConfig/AiAgent.yaml。
//
// 必须在 EnsureDefaultConfig/InitLanguagePack 之后调用（此时配置路径与默认键已就绪）。
// 写盘而不是只用内存：节点会被控制器重启/自替换拉起，只有配置文件能保证下次启动仍连同一台控制器。
func applyNodeCLI(cli tcpsec.NodeCLIOptions) {
	if cli.ControllerAddr != "" {
		if err := conf.SetYaml("ai.ControllerAddr", cli.ControllerAddr); err != nil {
			fmt.Fprintln(os.Stderr, "[CLI] failed to write ai.ControllerAddr:", err)
		} else {
			fmt.Println("[CLI] ai.ControllerAddr =", cli.ControllerAddr, "(saved)")
		}
	}
	if cli.EnrollToken != "" {
		if err := conf.SetYaml("ai.TcpSec.EnrollToken", cli.EnrollToken); err != nil {
			fmt.Fprintln(os.Stderr, "[CLI] failed to write ai.TcpSec.EnrollToken:", err)
		} else {
			fmt.Println("[CLI] ai.TcpSec.EnrollToken =", maskToken(cli.EnrollToken), "(saved)")
			// 与控制器下发 v2 升级指令时的写法一致：有令牌即启用 v2
			_ = conf.SetYaml("ai.TcpSec.Enable", "true")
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
