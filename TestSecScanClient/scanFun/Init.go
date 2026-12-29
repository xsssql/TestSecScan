package scanFun

import (
	"fmt"
	"github.com/TestSecScanClient/ScanTask"
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	T "github.com/xsssql/tools/tools"
	"os"
	"runtime"
	"strings"
)

// ScanFunClient 实现接口,把部分函数需要给公共的 confType调用
type ScanFunClient struct {
	ConfT *conf.ConfClient
	// MITMEngine 字段已废弃，改用全局多实例管理器 mitmEngines
}

// Init 程序启动扫描初始化
func (fun *ScanFunClient) Init() {
	conf.GConf.YamlFile = conf.GetDIr() + "ScanConfig/ScanConfig.yaml" //初始化 控制器全局配置文件路径
	conf.Call.SendTcpDataJson = fun.SendTcpDataJson
	conf.Call.SendTcpData = fun.SendTcpData
	conf.Call.TcpServerReceivedData = fun.TcpServerReceivedData

	err := T.CreateDir(conf.GetDIr() + "ScanConfig")
	if err != nil {
		conf.LogFatal(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-01"}, conf.GetDIr()+"ScanConfig", err)
		return
	}

	conf.L.Lock()
	Language := conf.GetYamlStr("Language", "en")
	conf.GConf.Language = Language
	if conf.GConf.Language == "" || common.IsAlphaNumeric(conf.GConf.Language) == false { //IsAlphaNumeric防止目录遍历
		conf.GConf.Language = "en"
	}
	conf.L.Unlock()

	err = T.CreateDir(conf.PocYamlDir())
	if err != nil {
		conf.LogFatal(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-01"}, conf.PocYamlDir(), err)
		return
	}

	err = T.CreateDir(conf.PocRootDir() + "/go")
	if err != nil {
		conf.LogFatal(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-01"}, conf.PocRootDir()+"/go", err)
		return
	}
	_ = T.CreateDir(conf.PocRootDir() + "/plugin")
	// ── 加载应用插件（scan-poc/plugin/<uuid>/build/*.wasm）─────────────────────
	// 应用插件是常驻业务插件，通过「应用_」导出函数提供 TCP 收发 / 任务过滤 / MITM 流量处理等能力；
	// 只加载签名校验通过（或未签名但经控制器下发）的插件，编译与能力检测按需 lazy 进行。
	wasmApp.Manager.Reload()

	// ── 步骤初始化语言包和日志 ───────────────────────────────────────────
	// 2026-09-19：改用 LoadLangByCode（与控制器/AiAgent 一致）—— 原来手拼路径绕过了
	// "目标语言包缺失时回落默认语言"的保护，也不会触发"内嵌包写出 / 版本合并"就绪逻辑。
	if langFile, err := conf.LoadLangByCode(conf.GetDIr(), Language); err != nil {
		conf.LogError(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-02"}, "", err)
	} else {
		conf.LogDebug(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-02"}, "语言包已加载: %s", langFile)
	}
	// 加载扫描节点插件语言包：scan-poc/plugin/<uuid>/language-<lang>.json
	_ = conf.LoadPluginLanguages(conf.PocRootDir() + "/plugin")

	conf.GetDefaultLang()

	conf.InitLog(8192, conf.LevelDebug)
	if err := conf.FlushLang(); err != nil {
		conf.LogDebug(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-03"}, "", err)
	}

	// 被动流量超期清理（2026-10-09）：控制器只能通知**在线**节点，任务删除时本端恰好离线
	// 的那份缓存只能靠自己定时清（见 scanFun/passiveCleaner.go）。
	StartPassiveTrafficCleaner()
	StartTaskLogDirAuditor() // 任务日志目录空闲对账（每天 01:00，2026-11-12）

	// 2026-09-21：POC 根目录由 poc/ 改为 scan-poc/（见 conf.PocRootDir 的说明）。
	// 刻意**不做自动迁移**——控制器/扫描节点/AiAgent 可能同目录部署，迁移会把控制器的权威
	// POC 库（含 800+ 内置模版）整体搬走。这里只把"旧目录残留"从静默变成可见：
	// yaml POC 会由指纹同步（PocSync）自动补发，Go/WASM POC 不在同步范围内，需人工重发。
	// 位置有意放在 InitLog 之后：否则日志队列尚未初始化，告警只会进控制台、不进日志文件。
	if legacyPocDir := conf.GetDIr() + "poc"; T.IsFileDirExists(legacyPocDir) {
		conf.LogWarn(conf.LogOption{TargetUUID: "", LangKey: "scan.Init-04"}, "", legacyPocDir, conf.PocRootDir())
	}

	conf.ConfInit()
	//如果通信的Key是默认的值则需要使用默认的Key
	conf.GConf.TCPKey = conf.GetYamlStr("scan.TcpKey", "DvaDJlpm5VJRuy5ywyko9eHncH3oDCk4") //TCP通信Key
	if conf.GConf.TCPKey == "" {
		_ = conf.SetYaml("scan.TcpKey", conf.GConf.TCPKey)
	}

	conf.GConf.Conf.MinRandPort = T.ToInt(conf.GetYamlStr("scan.MinRandPort", 30000)) //最小随机端口范围
	conf.GConf.Conf.MaxRandPort = T.ToInt(conf.GetYamlStr("scan.MaxRandPort", 40000)) //最大随机端口范围

	//err = conf.InitJsonLanguage(conf.GetDIr() + "ScanConfig/cn-ctl.json")

	conf.GConf.Conf.MaxConcurrency = T.ToInt(conf.GetYamlStr("scan.MaxConcurrency", 50)) //最大并发数
	conf.GConf.Conf.CurrentConcurrency = 0                                               //当前并发数,启动时默认为0
	// 网站指纹过滤模式（2026-10-22）：off / dry-run / on；默认 dry-run（只统计不跳过）。
	conf.GConf.Conf.WebFingerprintMode = conf.GetYamlStr("scan.WebFingerprintMode", "dry-run")
	// 主动指纹探测（默认开启）：仅对被动证据不足的域名补首页/favicon/robots 三个 GET。
	conf.GConf.Conf.WebFingerprintActiveProbe = strings.EqualFold(
		strings.TrimSpace(conf.GetYamlStr("scan.WebFingerprintActiveProbe", "true")), "true")

	uuidTemp := conf.GetYaml("scan.UUID", "") //读取UUID配置
	conf.GConf.UUID = T.ToStr(uuidTemp)
	if len(conf.GConf.UUID) < 1 { //配置文件记录的UUID是空的
		uuid := T.RandStr(3, 12)
		conf.GConf.UUID = Md5Get([]byte(uuid + "TestSecScanNode"))
		conf.GConf.UUID = "scan-" + conf.GConf.UUID[24:] //取右边8个
		_ = conf.SetYaml("scan.UUID", conf.GConf.UUID)
	}

	key := conf.NormalizeAESKey([]byte(conf.GConf.TCPKey))
	fmt.Printf("%x\n", key)
	ScanTask.GetAllVulnYaml() //获取全部Yaml漏洞

	//读取本地保存的DnsLog配置文件数据,没有必要,程序启动的时候会自动从控制器发送过来
	fileData, _ := T.ReadFile(conf.GetDIr() + "/ScanConfig/dnsLogScan.yaml")
	_ = SaveDnsLogPluginConfig(fileData, "")

	// 全局扫描过滤规则（2026-09-21）：先按本地缓存恢复门禁，控制器随后会下发覆盖。
	// 不恢复的话，节点重启到控制器下发之间会有一段"无规则裸扫"窗口。
	LoadScanFilterFromDisk()

	// MITM 根证书（2026-09-23）：优先用控制器此前下发的本地副本；本地没有时**兜底自签**一套，
	// 保证代理启动不会因"证书未就绪"直接失败。控制器注册握手时会下发统一证书并覆盖它
	// （指纹一致则不动，避免每次注册都重启正在跑的代理）。
	InitMitmRootCert()
	// 国密根证书（2026-11-03）：与 RSA 那套相互独立；缺失不影响普通 HTTPS 抓包。
	InitMitmGMRootCert()

	//空闲任务检测,如果当前节点处于空闲状态则请求控制器下发扫描任务进行扫描
	safeGoLoop("task-scheduler", func() { ScanTask.RunningTasks() })

}

// NodeVersion 扫描节点版本号（2026-09-06 引擎节点管理列表展示；修改后随注册信息上报）
//
// 2026-09-25（见 CLAUDE.md 3.301）：由 `const` 改为 `var`，以便打包时用
// `-ldflags -X .../scanFun.NodeVersion=<版本>` 注入（见仓库根 build-release.bat）。
// 为什么必须是"可注入的 var"：自动升级以「本端版本 vs 清单目标版本」判断是否需要升级，
// 若版本号只能在源码里改，每次发版都要改代码，实际一定会出现"忘了改 → 升级判断失真"。
var NodeVersion = "1.0.0"

// GetClientInfo 获取客户端初始化信息并发送到控制器进行注册
func (fun *ScanFunClient) GetClientInfo() {
	conn := fun.GetTcpConn()
	if conn != nil {
		var info conf.RegScanInfo
		info.NodeMem = getMemoryInfo()
		info.NodeCPU = T.ToStr(runtime.NumCPU()) //获取CPU核心数
		info.CpusAge = GetSystemCPUUsageText()
		nodeName := conf.GetYaml("scan.NodeName", "")
		info.NodeName = T.ToStr(nodeName)
		info.Version = NodeVersion         //节点版本号
		info.HostApi = conf.HostApiVersion //wasm 插件宿主能力版本（控制器强制校验 minHostApi）
		// 外部工具运行时（java/python）目录随注册上报（2026-10-19）：上报**纯自动探测值**
		// （不含用户显式配置）—— 控制器把它与 GUI 保存的显式配置分开展示，
		// 界面才能说清"哪些是你填的、哪些是我探测到的"。没探测到就上报空串。
		toolEnv := wasmApp.DetectedToolEnv()
		info.JavaPath = toolEnv.JavaPath
		info.PythonPath = toolEnv.PythonPath
		// 压测能力（2026-10-30）：本机 VU/RPS 上限随注册上报，控制器按容量加权分片。
		info.StressCapable = true
		info.StressMaxVU = stressLocalMaxVUs()
		info.StressMaxRPS = stressLocalMaxRPS()
		// 被动流量批量补包协议能力（2026-12-17）：本节点能处理 ctlReRequest*DataBatch 帧。
		info.PassiveBatchApi = true
		var err error
		info.Hostname, err = os.Hostname()
		info.NodeStatus = "online"
		if err != nil {
			info.Hostname = "-"
			conf.LogDebug(conf.LogOption{LangKey: "scan.Init-Host-01"}, "", err)
		}
		LTcp.Lock()
		info.NodeUUID = conf.GConf.UUID
		LTcp.Unlock()

		fun.SendTcpDataJson(conn, "scan", "regClient", "", "", "regClient", info)

	}
}
