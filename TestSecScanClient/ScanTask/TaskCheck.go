package ScanTask

import (
	"github.com/TestSecScanClient/common"
	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	"github.com/TestSecScanClient/scanVuln/wasmScan"
	"github.com/TestSecTcpSec/tcpsec"
	T "github.com/xsssql/tools/tools"
	"net"
	"strings"
	"time"
)

// RunningTasks 运行空闲任务检测,程序启动的时候就开始进行检测,如果当前节点处于空闲状态则直接到扫描节点去拿对应的任务
// 2026-09-05 节点管理：节点被控制器停用（Available=false）时退出拉取——不再主动请求任务扫描，
// 直到控制器下发恢复（ctrlSetAvailable{Available:true}）。
func RunningTasks() {
	for {
		time.Sleep(time.Second * 6) //每60秒到控制器请求一次是否有新任务要扫描的
		if !conf.GConf.Available.Load() {
			continue // 不可用：不主动请求任务扫描
		}
		conf.LTask.Lock()
		maxConcurrency := conf.GConf.Conf.MaxConcurrency         //最大任务数
		currentConcurrency := conf.GConf.Conf.CurrentConcurrency //当前运行任务数
		conn := conf.GConf.TcpConn
		conf.LTask.Unlock()
		// 压测期间活跃 VU 计入负载（2026-10-30）：节点被压测打满时不再拉新扫描任务，
		// 否则两边互相抢 CPU/连接，压测指标与扫描都不可信。
		currentConcurrency += int(conf.StressActiveVUs())

		if maxConcurrency-5 > currentConcurrency {
			conf.LogDebug(conf.LogOption{LangKey: "scan.TaskCheck-01"}, "")
			// 随拉任务载荷上报本地全局扫描过滤规则指纹（2026-09-21）：控制器比对不一致
			// 会在派单前先重传规则，这就是"每次任务扫描前的 hash 比对门禁"。
			// 字段名 ScanFilterHash 与控制器 common.ScanFilterSyncCheck 逐字镜像。
			_ = conf.Call.SendTcpDataJson(conn, "scan", "RequestTask", "", "", "RequestTask",
				scanFilterSyncPayload())
		}

		time.Sleep(time.Second * 60) //每60秒到控制器请求一次是否有新任务要扫描的

	}

}

// scanFilterSyncPayload 构造随 RequestTask 上报的全局扫描过滤规则指纹载荷。
//
// 字段名 ScanFilterHash 与控制器 common.ScanFilterSyncCheck 逐字镜像（改一侧必须改另一侧）。
func scanFilterSyncPayload() map[string]string {
	return map[string]string{"ScanFilterHash": conf.ScanFilterHash()}
}

// GetAllVulnYaml 获取全部Yaml漏洞
func GetAllVulnYaml() {
	_ = T.CreateDir(conf.PocRootDir())
	_ = T.CreateDir(conf.PocRootDir() + "/plugin")
	_ = T.CreateDir(conf.PocYamlDir()) //yaml POC 落当前语言目录 poc/<语言>/yaml/（2026-09-08）

	allFile, err := T.ListAllFilesByModTime(conf.PocYamlDir(), []string{".yaml"})
	if err != nil {
		// 文案是 `...错误: %s %v`（目录 + 错误）：原先只传了 err，目录被 `%!s(MISSING)` 顶掉
		conf.LogError(conf.LogOption{TargetUUID: "", LangKey: "scan.GetAllVulnYaml-01"}, "", conf.PocYamlDir(), err)
		return
	}

	//从配置文件里面获取保存的Key
	key := conf.GetYamlStr("scan.pocAesKey", "")
	ok := false
	if key == "" {
		key, ok = T.HashCalc(conf.UUID(""), 1, 4)
		if ok == false {
			key = conf.UUID("")
		}
		_ = conf.SetYaml("scan.pocAesKey", key)
	}

	conf.LTask.Lock()
	conf.GConf.POC.Key = key
	conf.GConf.POC.GoPoc = make(map[string]conf.VulnFormYaml)
	conf.GConf.POC.AllVulnIde = ""
	yamlHashes := make(map[string]string) //方案A POC 同步：本机 yaml POC 内容指纹（2026-09-07）
	// 安全软件拦截的模板（2026-11-02，3.950）：读失败不代表模板坏了，**绝不能删**——
	// 删掉后控制器会重发，而重发的新文件同样会被杀软拦，最后模板永久缺失。
	blockedByAV := make([]string, 0)
	for _, v := range allFile {
		var onePoc conf.VulnFormYaml
		err = conf.YamlPocRead(v, &onePoc, []byte(key))
		if err == nil {
			if onePoc.VulnIde != "" {
				//多语言规范化（2026-09-27）：旧版单语言模版兼容迁移 + DefaultLanguage 归一。
				//指纹口径含 DL|DefaultLanguage，必须先规范化再算指纹，否则两侧指纹对不上。
				onePoc.NormalizeMultiLang()
				// 扫描类别兜底（2026-11-21）：控制器装载（InitStart.go GetAllVulnYaml）与本节点
				// AddVuln 增量链路（VulnList.go）都做 NormalizeScanCategory，唯独这里漏了——
				// 旧模版 ScanCategory 为空时，启动算出的指纹（SC|空）与控制器（SC|web）永远对不上，
				// 每次**节点重启**都会对这批 POC 产生一轮假差异（全量误判为需下发），白白重推。
				onePoc.NormalizeScanCategory()
				onePoc.NormalizeDetectMethod() //检测方式兜底（空归一 real-poc；与指纹口径对齐）
				yamlHashes[onePoc.VulnIde] = conf.PocFingerprintOf(onePoc)
				onePoc.SearchText = common.SearchVulnText(onePoc)
				conf.GConf.POC.GoPoc[onePoc.VulnIde] = onePoc
				conf.GConf.POC.AllVulnIde = conf.GConf.POC.AllVulnIde + onePoc.VulnIde + ","
			}
		} else if tcpsec.IsAVBlocked(err) {
			blockedByAV = append(blockedByAV, v)
		} else { //可能是解密错误，或者其他原因直接把这个poc删除,控制台在建立完TCP连接的时候会重新发送
			_ = T.DeleteFileOrDir(v)
		}
	}
	conf.GConf.POC.YamlHashes = yamlHashes

	// 加载 Go 热加载 POC（本地为 AES 密文，扩展名 .gopoc；2026-09-13 起不再用 .go 以免污染 go build）
	_ = T.CreateDir(conf.PocRootDir() + "/go")
	if n := gopoc.MigrateLegacyStore(conf.PocRootDir() + "/go"); n > 0 {
		conf.LogInfo(conf.LogOption{TargetUUID: "", LangKey: "scan.GetAllVulnYaml-01"}, "", "Go POC 存储扩展名迁移完成(.go->.gopoc):", n)
	}
	goForms := gopoc.LoadGoPocDir(conf.PocRootDir()+"/go", []byte(key))
	for _, form := range goForms {
		if form.VulnIde == "" {
			continue
		}
		form.SearchText = common.SearchVulnText(form)
		conf.GConf.POC.GoPoc[form.VulnIde] = form
		if strings.Index(conf.GConf.POC.AllVulnIde, form.VulnIde) == -1 {
			conf.GConf.POC.AllVulnIde = conf.GConf.POC.AllVulnIde + form.VulnIde + ","
		}
	}

	// 加载 WASM POC（仅签名验证通过的才加载执行，防恶意文件）
	_ = T.CreateDir(conf.PocRootDir() + "/wasm")
	wasmVerified, wasmSkipped := wasmScan.LoadWasmPocDir(conf.PocRootDir() + "/wasm")
	for _, wp := range wasmVerified {
		var form conf.VulnFormYaml
		form.PocType = "wasm"
		form.VulnIde = wp.VulnIde
		form.Name = wp.Name
		form.Level = wp.Level
		form.WasmDirPath = conf.PocRootDir() + "/wasm/" + wp.VulnIde
		form.SignStatus = wasmScan.SignVerified
		form.SearchText = common.SearchVulnText(form)
		conf.GConf.POC.GoPoc[form.VulnIde] = form
		if strings.Index(conf.GConf.POC.AllVulnIde, form.VulnIde) == -1 {
			conf.GConf.POC.AllVulnIde = conf.GConf.POC.AllVulnIde + form.VulnIde + ","
		}
	}
	if len(wasmSkipped) > 0 {
		conf.LogDebug(conf.LogOption{LangKey: "scan.TaskCheck-02"}, "", wasmSkipped)
	}
	conf.LTask.Unlock()

	// 杀软拦截汇总（2026-11-02，3.950）：文件已保留，提示运维把 POC 目录加白名单，
	// 下次启动即可正常加载；不逐文件刷 ERROR。
	if len(blockedByAV) > 0 {
		sample := blockedByAV
		if len(sample) > 3 {
			sample = sample[:3]
		}
		conf.LogWarn(conf.LogOption{TargetUUID: "", LangKey: "scan.TaskCheck-03"}, "",
			len(blockedByAV), conf.PocYamlDir(), strings.Join(sample, ", "))
	}

}

// SetLogLevel 控制器下发日志级别（Command2="SetLogLevel"，2026-10-09 开发者模式）。
//
// 语义：Level=debug → 本端 Debug 级日志**实时推送** GUI「日志 > 日志信息」；其它值 → 关掉推送。
//
// 为什么不改 minLevel：本端 InitLog 的 minLevel 就是 LevelDebug（见 scanFun.Init.go，
// 所有级别都落文件）。若在关闭时把 minLevel 抬到 LevelInfo，会把**文件里的 debug 行一起抹掉**
// —— 那是"关掉实时推送"，不是"降低日志级别"，两者不是一回事（用户要的只是前者）。
func SetLogLevel(tcpData conf.TcpDataType) {
	level := strings.ToLower(strings.TrimSpace(T.JsonGetByPathStr(tcpData.Data, "Data.Level")))
	on := level == "debug"
	conf.SetDebugToGui(on)
	// 回执：让用户在 GUI 日志里能确认指令确实到了本节点（否则"没反应"无从判断是
	// 控制器没下发、还是节点没收到、还是根本没有 debug 日志产生）
	conf.LogInfo(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.LogLevel-01"}, "", level)
}

// ChangeLanguage 用户切换显示语言（控制器转发 GUI 的切语言指令，Command2="ChangeLanguage"）
func ChangeLanguage(conn net.Conn, tcpData conf.TcpDataType) {
	Language := T.JsonGetByPathStr(tcpData.Data, "Data")
	if Language == "" || common.IsAlphaNumeric(Language) == false { //IsAlphaNumeric防止目录遍历
		Language = "en"
	}
	applyLanguage(conn, Language, tcpData.Command4Str)
}

// ApplyControllerLanguage 收到控制器回报的当前语言后**对齐本端**（Command2="LanguageInfo"，2026-09-22）。
//
// 为什么需要：本节点可能在"GUI 切语言的那次广播"之后才连上来，那时语言指令已经过去，本端会一直按
// 自己配置里那份（可能过期的）语言跑，日志语言与界面/控制器不一致。故注册成功后主动查一次
// （见 scanFun.TcpSecClient 的 AskControllerLanguage），这里负责按结果对齐。
//
// **只在不一致时才切**：切换语言会重载语言包 + 重载插件语言 + 重读全部 POC（yaml POC 目录按语言隔离）
// + 上报 PocSync，代价不小；一致时什么都不做。
func ApplyControllerLanguage(conn net.Conn, tcpData conf.TcpDataType) {
	code := T.JsonGetByPathStr(tcpData.Data, "Data")
	if code == "" || common.IsAlphaNumeric(code) == false {
		return
	}
	conf.L.Lock()
	same := conf.GConf.Language == code
	conf.L.Unlock()
	if same {
		conf.LogDebug(conf.LogOption{LangKey: "scan.LanguageSync-03"}, "", code)
		return
	}
	conf.LogInfo(conf.LogOption{LangKey: "scan.LanguageSync-02"}, "", conf.GConf.Language, code)
	applyLanguage(conn, code, tcpData.Command4Str)
}

// applyLanguage 把语言切到 code 并完成全部副作用（ChangeLanguage 与 ApplyControllerLanguage 共用）。
func applyLanguage(conn net.Conn, code string, targetUUID string) {
	conf.L.Lock()
	conf.GConf.Language = code
	conf.L.Unlock()

	err := conf.SetYaml("Language", code)
	if err == nil {
		// 2026-09-19：改用 LoadLangByCode（含缺失回落 + 内嵌包就绪），与启动路径一致
		_, _ = conf.LoadLangByCode(conf.GetDIr(), code)
		_ = conf.LoadPluginLanguages(conf.PocRootDir() + "/plugin")
	}

	//用户%s设置显示语言,但保存默认启动语言失败:%v
	if err != nil {
		_ = conf.LogError(conf.LogOption{LangKey: "Ctl.ChangeLanguage-01", TargetUUID: targetUUID}, "", targetUUID, err)
	}

	//重新读取本地全局Poc
	GetAllVulnYaml()

	//语言切换后 yaml POC 目录变化（scan-poc/<语言>/yaml/，2026-09-08）：立即上报指纹，
	//让控制器按新语言目录的库内容重新同步（补发缺失/删除多余）
	_ = conf.Call.SendTcpDataJson(conn, "other", "PocSync", "", "", "PocSync", conf.BuildPocSyncRequest())

	//请求控制器发送 路径扫描模版
	common.SendLocalPathScanTplFileHash(conn)

	conf.LogInfo(conf.LogOption{LangKey: "scan.LanguageSync-01", TargetUUID: targetUUID}, "", code)
}
