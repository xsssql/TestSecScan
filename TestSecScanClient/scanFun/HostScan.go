package scanFun

// ============================================================================
// HostScan.go —— 主机扫描任务执行器（2026-10-24）
//
// 任务链路：控制器 SaveTask（ScanCategory=host）→ RequestTask 派单 → QueueTask 下发
//   → QueueTaskInit（webTaskHttp.go）生命周期（BeginTaskExecution/并发计数/任务日志）
//   → 本文件 RunHostScan 分流执行 → 资产分批 HostScanResultPush 回传 + TaskScanCompleted 收尾。
//
// 与 Web 扫描的差异：主机任务没有被动流量包与 POC，QueueTaskInit 里数据包补齐/爬虫/
// 过滤钩子对它全部空转（无害），本函数在 StartScanPoc 之前被分流。
//
// 能力边界（第一版，如实标注）：
//   - 端口扫描：TCP Connect 全连接（net.Dialer，无特权要求）；ScanMode=syn 用**纯 Go
//     原始套接字实现**（HostScanSyn.go，零外部依赖：Linux/macOS 需 root，Windows 受系统
//     限制不可用），不可用自动回退 TCP 并打任务日志；
//   - 存活探测：系统 ping 命令（Windows -n / Linux -c -W）；
//   - 服务识别：Banner 抓取（首块阻塞 + 150ms 续读）+ 端口→服务名映射兜底；
//   - Web 指纹：对 HTTP 开放端口取首页样本调 webfingerprint.BuildProfile（结论写资产 Extra）；
//   - 弱口令：redis（AUTH）/ ftp（USER/PASS）/ httpbasic（Basic Auth）真实凭据尝试；
//     mongodb / memcached 第一版不做凭据爆破（协议复杂），仅由 serviceUnauth 的
//     未授权探测覆盖（vuln-svc-006 / vuln-svc-003），勾选时打任务日志说明。
// ============================================================================

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecTcpSec/webfingerprint"
	"regexp"
)

// 默认参数（HostScanConf 对应字段为 0 时的兜底，与控制器 NormalizeHostScanTask 的钳制口径一致）
const (
	hostScanDefaultPortWorkers = 500
	hostScanDefaultPortTimeout = 2
	hostScanDefaultWeakWorkers = 20
	hostScanDefaultWeakTimeout = 3
	hostScanPingTimeout        = 4 * time.Second
	hostScanBannerTail         = 150 * time.Millisecond // Banner 首块后续读窗口
	hostScanMaxBannerBytes     = 512                    // Banner 截断存储上限
	hostScanMaxRowsPerPush     = 200                    // 单次资产上报行数上限
	hostScanBigRangeHint       = 65536                  // 段剩余超此值打一条"耗时较长"提示（2026-10-25 起段不展开、无上限，仅提示不截断）
	hostScanWeakTries          = 40                     // 单服务弱口令组合数上限（内置字典，笛卡尔后截断）
	hostScanWeakTriesCustom    = 4000                   // 自定义字典时的组合数上限（用户意图明确，放宽；2026-10-30 从 500 上调：GUI 预填默认字典 ~140 用户 × ~400 密码，500 组合会被"外层用户名/内层密码"的循环截到前 1-2 个用户名，4000 ≈ 前 10 个用户名各试全量密码表，配合 WeakConcurrency 20 与 3s 超时单服务最坏约 10 分钟、常态秒级应答远快于此）
	hostScanWorkerHosts        = 8                      // 主机级并发（主机间并行度，与端口级并发独立）
)

// hostTop100 端口预设 top100（业界常用 TOP100 端口清单口径）
var hostTop100 = []int{
	7, 20, 21, 22, 23, 25, 26, 37, 53, 79, 80, 81, 88, 106, 110, 111, 113, 119, 135, 139,
	143, 144, 179, 199, 389, 427, 443, 444, 445, 465, 513, 514, 515, 543, 544, 548, 554, 587, 631, 646,
	706, 749, 750, 751, 754, 760, 771, 782, 783, 787, 799, 800, 801, 808, 843, 873, 880, 888, 898, 900,
	901, 902, 903, 911, 912, 981, 987, 990, 992, 993, 995, 999, 1000, 1001, 1022, 1023, 1024, 1025, 1026, 1027,
	1028, 1029, 1030, 1031, 1032, 1033, 1034, 1035, 1036, 1037, 1038, 1039, 1040, 1041, 1042, 1043, 1044, 1045, 1046, 1047,
	1048, 1049, 1050, 1053, 1054, 1055, 1056, 1057, 1058, 1059, 1080, 1099, 1433, 1521, 1723, 2049, 2121, 2181, 2375, 2376,
	3000, 3128, 3306, 3389, 3690, 4444, 5000, 5432, 5555, 5601, 5672, 5900, 5984, 6379, 6443, 7001, 7002, 8009, 8080, 8081,
	8443, 8848, 8899, 9000, 9042, 9092, 9200, 9300, 9999, 10250, 11211, 15672, 27017, 27018, 50070, 61616,
}

// hostCommonExtra 常用端口预设 common 在 top100 之上的补充（运维/中间件高频端口）
var hostCommonExtra = []int{
	1099, 1521, 1723, 2049, 2181, 2375, 2376, 2377, 3000, 3128, 3306, 3389, 3690, 4444, 5000, 5432, 5555,
	5601, 5672, 5900, 5984, 6379, 6443, 7001, 7002, 8009, 8080, 8081, 8443, 8848, 8899, 9000, 9042, 9092,
	9200, 9300, 9999, 10250, 11211, 15672, 27017, 27018, 50070, 61616,
}

// hostServiceNames 常见端口 → 服务名（识别的兜底基线，Banner 判定优先于该表）
var hostServiceNames = map[int]string{
	20: "ftp-data", 21: "ftp", 22: "ssh", 23: "telnet", 25: "smtp", 53: "dns", 69: "tftp",
	79: "finger", 80: "http", 81: "http", 88: "kerberos", 110: "pop3", 111: "rpcbind", 113: "ident",
	119: "nntp", 123: "ntp", 135: "msrpc", 139: "netbios-ssn", 143: "imap", 161: "snmp",
	389: "ldap", 443: "https", 445: "smb", 465: "smtps", 514: "syslog", 515: "printer",
	548: "afp", 554: "rtsp", 587: "submission", 631: "ipp", 636: "ldaps", 873: "rsync",
	993: "imaps", 995: "pop3s", 1080: "socks", 1433: "mssql", 1521: "oracle", 1723: "pptp",
	1883: "mqtt", 2049: "nfs", 2181: "zookeeper", 2375: "docker", 2376: "docker-tls",
	3000: "http", 3128: "squid", 3268: "ldap-gc", 3306: "mysql", 3389: "rdp", 4444: "http",
	5000: "http", 5432: "postgresql", 5555: "adb", 5601: "kibana", 5672: "amqp", 5900: "vnc",
	5984: "couchdb", 6379: "redis", 6443: "kubernetes", 7001: "weblogic", 8000: "http",
	8009: "ajp", 8080: "http", 8081: "http", 8443: "https", 8848: "nacos", 8888: "http",
	9000: "http", 9042: "cassandra", 9092: "kafka", 9200: "elasticsearch", 9300: "elasticsearch",
	10250: "kubelet", 11211: "memcached", 15672: "rabbitmq-mgmt", 27017: "mongodb",
	27018: "mongodb", 50070: "hadoop-namenode", 61616: "activemq",
}

// 弱口令字典（内置精简版；协议爆破第一版只做 redis/ftp/httpbasic）
var hostWeakUsernames = []string{"root", "admin", "test", "guest", "user", "ftp", "www", "oracle", "mysql", "postgres"}
var hostWeakPasswords = []string{
	"123456", "admin", "root", "password", "12345678", "admin123", "123456789", "000000",
	"test", "test123", "guest", "toor", "pass123", "qwe123", "1qaz2wsx", "abc123",
	"admin@123", "P@ssw0rd", "123123", "88888888", "66666666", "111111", "12345", "1234",
}

// 主机扫描自定义漏洞模板 ID（与内置 vuln-svc-XXX 风格一致；SaveScanVuln 按 VulnID 直接入库，
// 不要求漏洞库预存在同 ID 模板）
const (
	hostVulnWeakRedis      = "vuln-host-weak-redis"
	hostVulnWeakFtp        = "vuln-host-weak-ftp"
	hostVulnWeakHTTPBasic  = "vuln-host-weak-httpbasic"
	hostVulnWeakSSH        = "vuln-host-weak-ssh" // 2026-10-25 第二批
	hostVulnWeakMySQL      = "vuln-host-weak-mysql"
	hostVulnWeakPostgreSQL = "vuln-host-weak-postgresql"
	hostVulnWeakTelnet     = "vuln-host-weak-telnet"
	hostVulnWeakSNMP       = "vuln-host-weak-snmp"
)

// hostTarget 解析后的主机目标
type hostTarget struct {
	Host string // 用户输入形态（IP/域名；CIDR 已展开为单 IP）
	IP   string // 解析出的 IP（域名解析失败为空，端口扫描按域名拨号兜底）
}

// hostScanEntry 一台主机的扫描结果
type hostScanEntry struct {
	target    hostTarget
	openPorts []int
	proto     string // 实际使用的扫描方式（tcp；syn 成功时为 syn）
}

// ============================================================================
// 两阶段执行（2026-10-28）：端口扫描先行
// ============================================================================
// 需求：混合任务勾选「启用自动爬虫」时，主机扫描发现的 HTTP 端口也要被爬虫爬取并加入扫描。
// 爬虫在 Web 扫描之前执行，而原 RunHostScan 是 Web 扫描之后串行整体执行 —— 时序上拿不到端口。
// 因此把主机扫描拆成两阶段：
//
//	阶段一 RunHostScanPortPhase：目标解析 → 端口扫描 → 服务识别/Web 指纹/组件探测（含 CVE 规则）
//	        → 资产分批上报 → 收集 HTTP 端点（混合任务据此注入爬虫起点与扫描目标）；
//	阶段二 RunHostScanDeepPhase：弱口令尝试 + UDP 组件探测 → finishHostScan 收尾。
//
// 纯主机任务 = 两阶段连续执行（行为与拆分前一致：资产行在阶段一上报，弱口令/UDP 在阶段二；
// UDP 发现的新端口行在阶段二对该主机补一次覆盖上报）。
// ============================================================================

// hostScanPortRecord 端口阶段一台主机的产物（deep 阶段复用，避免二次端口扫描/二次识别）
type hostScanPortRecord struct {
	target hostTarget
	rows   []conf.HostScanResultRow // 端口阶段组装的资产行（含服务/Banner/指纹/组件 Extra）
}

// hostHttpEndpoint 端口阶段识别出的 HTTP 服务端点（已被 HTTP 首页探测确认有响应）
type hostHttpEndpoint struct {
	URL  string // scheme://host:port/（来自首页探测样本，含正确 scheme）
	Host string // 目标主机（日志用）
	// 首页响应样本（用于构造注入流量包：请求/响应原文、状态码、响应头）
	StatusCode   int
	HeaderText   string
	ResponseBody []byte
}

// hostScanPhaseResult 端口扫描阶段的产物（deep 阶段入参）
type hostScanPhaseResult struct {
	records       []hostScanPortRecord
	httpEndpoints []hostHttpEndpoint
	weakSet       map[string]bool     // 参与弱口令尝试的服务集合（阶段二使用）
	udpCompTpls   []conf.VulnFormYaml // UDP 组件模板（阶段二使用）
}

// RunHostScan 主机扫描任务执行入口（QueueTaskInit 在 StartScanPoc 之前分流）。
// 前置：QueueTaskInit 已完成 BeginTaskExecution/并发计数/任务日志注册；本函数只负责扫描与上报，
// 完成后调 scanVuln.TaskScanEnd 发 TaskScanCompleted，控制器收尾任务状态。
//
// 2026-10-28 起拆为「端口阶段 + 深层阶段」两步连续执行（见上方两阶段说明）：
// 纯主机任务语义不变；混合任务在 QueueTaskInit 里单独调用两个阶段以插入爬虫/Web 扫描。
func RunHostScan(task conf.NewWebScanTaskConfig) {
	res := RunHostScanPortPhase(task)
	if res == nil {
		// 目标解析为空/端口清单为空：阶段一已打任务日志，这里直接收尾（与拆分前一致）
		finishHostScan(task)
		return
	}
	RunHostScanDeepPhase(task, res)
}

// RunHostScanPortPhase 阶段一：端口扫描 + 服务识别 + 指纹/组件探测（含 CVE 规则）+ 资产上报。
// 返回 nil 表示任务无法继续（配置缺失/目标为空/端口清单为空/已停止），调用方负责收尾。
// 返回非 nil 时任务**尚未完成**：调用方必须再调 RunHostScanDeepPhase 完成弱口令/UDP 与收尾。
func RunHostScanPortPhase(task conf.NewWebScanTaskConfig) *hostScanPhaseResult {
	hs := task.HostScanConf
	if hs == nil || task.TaskIde == "" {
		return nil
	}
	src := task.SourceUUID

	// ── 目标解析：URL/IP/域名 → 单台清单；IP 段/CIDR → 区间（流式逐台产出，无上限）──
	tset, parseNotes := resolveHostTargets(hs.Targets, hs.ExcludeTargets)
	for _, n := range parseNotes {
		conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-01"}, "", n)
	}
	if tset.Len() == 0 {
		//主机扫描任务 [%s] 目标解析结果为空（全部被排除或输入为空），任务结束
		conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-02"}, "", task.TaskName)
		return nil
	}
	//主机扫描任务启动：目标 %d 个，端口预设 %s，扫描方式 %s
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-03"}, "",
		task.TaskName, tset.Len(), hs.PortPreset, hs.ScanMode)

	// ── 端口清单展开 ──
	ports := expandHostPorts(hs)
	// 排除端口（2026-10-28）：表达式（80,81,88-91）对任何预设都生效，从最终清单剔除
	if excl := expandPortExprList(hs.ExcludePorts); len(excl) > 0 {
		before := len(ports)
		ports = subtractPortList(ports, excl)
		if removed := before - len(ports); removed > 0 {
			//主机扫描排除端口生效: 表达式 %s 剔除 %d 个端口（剩余 %d 个）
			conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-16"}, "",
				hs.ExcludePorts, removed, len(ports))
		}
	}
	if len(ports) == 0 {
		if strings.TrimSpace(hs.ExcludePorts) != "" {
			//主机扫描排除端口后端口清单为空（排除表达式 %s），任务结束
			conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-19"}, "", hs.ExcludePorts)
		} else {
			//主机扫描任务 [%s] 端口清单为空（预设与自定义表达式均未解析出端口），任务结束
			conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-04"}, "", task.TaskName)
		}
		return nil
	}

	// ── SYN 模式：纯 Go raw socket 能力探测（HostScanSyn.go）；不可用回退 TCP ──
	scanMode := conf.HostScanModeTCP
	synAvailable := false
	if hs.ScanMode == conf.HostScanModeSYN {
		synAvailable = GoSynSupported()
		if synAvailable {
			scanMode = conf.HostScanModeSYN
		} else {
			//任务 %s 扫描方式已选 SYN，但本节点原始套接字不可用（%v），已自动回退 TCP Connect 全连接扫描
			conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-05"}, "", task.TaskName, goSynUnavailableReason())
		}
	}

	portTimeout := hs.PortTimeout
	if portTimeout <= 0 {
		portTimeout = hostScanDefaultPortTimeout
	}
	portWorkers := hs.PortWorkers
	if portWorkers <= 0 {
		portWorkers = hostScanDefaultPortWorkers
	}

	// ── 探测参数（2026-10-28）：重试/两级限速/探测超时；任务结束清理节点级登记 ──
	probe := newHostScanPacketOpts(hs, task.TaskIde)
	defer releaseHostScanRate(task.TaskIde)
	//任务 %s 探测参数: 最大重试 %d 次、节点限速 %d pps、任务限速 %d pps、探测超时 %d 秒
	conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-20"}, "",
		task.TaskName, probe.retries, probe.nodePPS, probe.taskPPS, int(probe.timeout/time.Second))

	// ── 弱口令服务集合与"暂不支持"提示（mongodb/memcached 第一版不做凭据爆破）──
	weakSet := map[string]bool{}
	if hs.WeakBrute {
		for _, s := range hs.WeakServices {
			weakSet[s] = true
		}
		if weakSet[conf.HostWeakSvcMongoDB] || weakSet[conf.HostWeakSvcMemcached] {
			//弱口令尝试暂不支持 MongoDB/Memcached 凭据爆破（协议复杂），这两个服务由内置未授权探测覆盖
			conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-11"}, "", task.TaskName)
		}
		// ── 主机弱口令模板启停联动（2026-10-24）：「POC模板列表 > 主机漏洞模板」禁用对应模板
		//    ⇒ 本任务剔除该服务的弱口令尝试（每服务提示一次）。本地 POC 缓存缺失该 VulnIde
		//    （旧控制器未同步模板）保持启用，不破坏既有行为。
		for _, svc := range []struct{ Svc, VulnID string }{
			{conf.HostWeakSvcRedis, hostVulnWeakRedis},
			{conf.HostWeakSvcFtp, hostVulnWeakFtp},
			{conf.HostWeakSvcHTTPBasic, hostVulnWeakHTTPBasic},
		} {
			if weakSet[svc.Svc] && !hostWeakTplEnabled(svc.VulnID) {
				delete(weakSet, svc.Svc)
				//任务 %s 弱口令模板 %s 已在模板库禁用，跳过该服务的弱口令尝试
				conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-12"}, "", task.TaskName, svc.VulnID)
			}
		}
	}

	// ── 主机组件模板（2026-10-24）：启用的组件模板（TCP 按开放端口探测 / UDP 按建议端口直发）──
	tcpCompTpls, udpCompTpls := hostComponentTemplates()

	// ── 存活探测（可选；2026-10-25 起挪进 worker 逐台判断）──
	// 原先解析后全量 pingFilterAlive（每目标一个 goroutine）——IP 段无上限后会瞬间爆协程。
	// 现在每台在 worker 内 ping：不通则只推进度、不产行；进度分母含不存活主机（语义：
	// "已处理 N/总 M 台"，存活过滤是"处理"的一部分而非预剔除）。
	pingFirst := hs.PingBeforeScan

	// ── ARP 存活探测（2026-10-28）：ICMP 被禁时的补充判定，只对同网段目标有效 ──
	arpDetect := hs.ARPDetect
	if arpDetect {
		if err := arpProbeSupported(); err != nil {
			arpDetect = false
			//任务 %s 的 ARP 存活探测不可用（%v），存活判定按 ICMP/ping 结果执行
			conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-18"}, "", task.TaskName, err)
		} else {
			//任务 %s 已开启 ARP 存活探测：ICMP 不通时通过广播 ARP 请求判定同网段主机存活
			conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: src, LangKey: "scan.HostScan-17"}, "", task.TaskName)
		}
	}

	// ── 主机级并发流水线（主机内端口扫描另有并发）──
	total := int64(tset.Len()) // uint64 Len → int64（42.9 亿全段在 64 位平台无损）
	var done int64
	jobCh := make(chan hostTarget, hostScanWorkerHosts)
	var wg sync.WaitGroup
	res := &hostScanPhaseResult{weakSet: weakSet, udpCompTpls: udpCompTpls}
	var resMu sync.Mutex // records/httpEndpoints 并发收集

	for i := 0; i < hostScanWorkerHosts; i++ {
		wg.Add(1)
		safeGo("hostscan-worker", func() {
			defer wg.Done()
			for tgt := range jobCh {
				if hostScanStopped(task.TaskIde) {
					return
				}
				if !hostScanAliveCheck(task, tgt, pingFirst, arpDetect, probe) {
					// 不存活：不扫端口不产行，但推进进度（分母含它，见上方说明）
					atomic.AddInt64(&done, 1)
					continue
				}
				entry := scanOneHost(task, tgt, ports, scanMode, synAvailable, portWorkers, portTimeout, probe)
				rows, endpoints := buildHostRowsPorts(task, tgt, entry, hs, tcpCompTpls)
				atomic.AddInt64(&done, 1)
				pushHostScanRows(task, tgt.Host, rows, atomic.LoadInt64(&done), total)
				resMu.Lock()
				res.records = append(res.records, hostScanPortRecord{target: tgt, rows: rows})
				res.httpEndpoints = append(res.httpEndpoints, endpoints...)
				resMu.Unlock()
			}
		})
	}

	// 喂入：流式逐台产出（IP 段惰性展开），内存恒定
	tset.Each(func(tgt hostTarget) bool {
		if hostScanStopped(task.TaskIde) {
			return false
		}
		select {
		case jobCh <- tgt:
			return true
		case <-time.After(60 * time.Second):
			return false
		}
	})
	close(jobCh)
	wg.Wait()

	return res
}

// RunHostScanDeepPhase 阶段二：弱口令尝试 + UDP 组件探测（端口阶段的结果复用），最后统一收尾。
// res 为 nil 时只做收尾（阶段一已在日志里说明无法继续的原因）。
func RunHostScanDeepPhase(task conf.NewWebScanTaskConfig, res *hostScanPhaseResult) {
	hs := task.HostScanConf
	if res != nil && hs != nil && len(res.records) > 0 {
		for _, rec := range res.records {
			if hostScanStopped(task.TaskIde) {
				break
			}
			host := hostIfIP(rec.target)
			// 弱口令尝试（安全问题走 SaveScanVuln，不入资产表）
			if hs.WeakBrute {
				for _, row := range rec.rows {
					if row.Port <= 0 || hostScanStopped(task.TaskIde) {
						continue
					}
					hostWeakBrute(task, host, row.Port, row.Service, res.weakSet)
				}
			}
			// UDP 组件探测：命中即 CVE 匹配上报；资产行仅在 TCP 行未占用同号端口时新增，
			// 新增行 append 后对该主机**补一次覆盖上报**（ReplaceHostScanResults 按主机覆盖，幂等）。
			if hs.UdpProbe && len(res.udpCompTpls) > 0 {
				added := runHostUdpProbe(task, rec, res.udpCompTpls)
				if len(added) > 0 {
					rec.rows = append(rec.rows, added...)
					// 补一次覆盖上报（按主机覆盖写，幂等）；进度传 1/1：本轮端口阶段已结束
					pushHostScanRows(task, rec.target.Host, rec.rows, 1, 1)
				}
			}
		}
	}
	finishHostScan(task)
}

// hostWeakTplEnabled 主机弱口令模板是否启用（本地 POC 缓存缺失该 VulnIde 时视为启用——
// 兼容模板尚未同步到节点的旧控制器，避免误关全部弱口令尝试）。
// 2026-10-26 与 hostComponentTemplates 同步改读 POC.GoPoc（YamlPoc 在节点侧无写入点恒空）。
func hostWeakTplEnabled(vulnID string) bool {
	conf.LTask.Lock()
	p, ok := conf.GConf.POC.GoPoc[vulnID]
	conf.LTask.Unlock()
	if !ok {
		return true
	}
	return p.Enabled
}

// hostScanStopped 任务停止/暂停标记（复用 POC 扫描的停止标志，暂停/停止指令对主机任务同样生效）。
func hostScanStopped(taskIde string) bool { return scanVuln.IsTaskStopped(taskIde) }

// finishHostScan 主机扫描收尾：进度置满 + TaskScanCompleted 上报（控制器收尾任务状态）。
func finishHostScan(task conf.NewWebScanTaskConfig) {
	conf.LTask.Lock()
	if cur, ok := conf.GConf.TaskRun[task.TaskIde]; ok && cur.Config.TaskIde != "" {
		if !hostScanStopped(task.TaskIde) {
			cur.Config.ScanProgress = "100"
			conf.GConf.TaskRun[task.TaskIde] = cur
		}
	}
	conf.LTask.Unlock()
	scanVuln.TaskScanEnd(task)
}

// hostPingProbeWarned 存活探测不可用的任务级提示去重（每个任务只打一条 warning）。
var hostPingProbeWarned sync.Map

// hostScanAliveCheck 存活判定（2026-10-28 并入 ARP）：
//   - 只开 ping：ping 明确不通 = 不存活；**ping 不可用/执行失败 = 无法判定，照扫**；
//   - ping + ARP：ping 通 → 存活；ping 不通再试 ARP（仅同网段适用），ARP 有应答 → 存活，
//     ARP 明确无应答 → 不存活；ARP 不适用（跨网段/平台不支持）→ 沿用 ping 结论；
//   - 只开 ARP：ARP 适用且无应答 → 不存活；ARP 不适用 → 照扫（不预筛）。
//
// fail-open 的原因（2026-10-28 真机）：节点由 IDE/服务方式启动时 PATH 可能不含
// %SystemRoot%\System32，exec.LookPath("ping") 直接失败。原实现把"命令根本没跑起来"
// 当成"主机不存活"，于是 PingBeforeScan=true 的任务对 127.0.0.1 这类目标零结果
// （任务 6ms 结束、资产表为空、漏洞列表没有任何端口/指纹信息）。存活探测只是优化，
// 拿不到结论时必须继续扫，不能把目标整台判死。
func hostScanAliveCheck(task conf.NewWebScanTaskConfig, tgt hostTarget, pingFirst, arpDetect bool, probe *hostScanPacketOpts) bool {
	if !pingFirst && !arpDetect {
		return true
	}
	host := hostIfIP(tgt)
	pingConclusive := false
	if pingFirst {
		alive, conclusive, err := hostPingAlive(host)
		if alive {
			return true
		}
		pingConclusive = conclusive
		if !conclusive {
			// 同一任务只提示一次，避免 IP 段扫描刷屏
			if _, loaded := hostPingProbeWarned.LoadOrStore(task.TaskIde, struct{}{}); !loaded {
				//任务 %s 存活探测不可用（%v），跳过存活预筛并按存活处理继续扫描
				conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-21"}, "", task.TaskName, err)
			}
		}
	}
	if arpDetect {
		if alive, applicable := hostArpAlive(host, probe); applicable {
			return alive
		}
	}
	if pingFirst && pingConclusive {
		return false // ping 明确不通且 ARP 不可用：判定不存活
	}
	// ping 未开启，或 ping 无法判定且 ARP 不可用：不预筛，照扫
	return true
}

// scanOneHost 扫描单台主机：端口扫描（SYN 走纯 Go raw socket，失败/未启用回退 TCP Connect）。
// probe 携带重试/限速/探测超时（2026-10-28），nil 时按默认参数执行。
func scanOneHost(task conf.NewWebScanTaskConfig, tgt hostTarget, ports []int, scanMode string, synAvailable bool,
	workers, timeout int, probe *hostScanPacketOpts) hostScanEntry {
	entry := hostScanEntry{target: tgt, proto: conf.HostScanModeTCP}
	host := hostIfIP(tgt)

	if scanMode == conf.HostScanModeSYN && synAvailable {
		if open, err := goSynScan(host, ports, probe); err == nil {
			entry.openPorts = open
			entry.proto = conf.HostScanModeSYN
			return entry
		} else if hostScanStopped(task.TaskIde) {
			return entry // 任务被停止/暂停：不回退、不刷告警
		} else {
			//主机 %s SYN 扫描失败（%v），回退 TCP Connect
			conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-08"}, "", tgt.Host, err)
		}
	}
	entry.openPorts = tcpConnectScan(host, ports, workers, timeout, probe,
		func() bool { return hostScanStopped(task.TaskIde) })
	return entry
}

// buildHostRowsPorts 端口阶段：组装一台主机的资产行并收集 HTTP 端点。
// 对每个开放端口做服务识别、（可选）Web 指纹与组件模板探测（含 CVE 规则匹配）。
// 弱口令尝试与 UDP 组件探测**不在这里**（阶段二 RunHostScanDeepPhase 执行，2026-10-28 拆分）——
// 端口阶段必须尽快结束，混合任务才能把发现的 HTTP 端点交给自动爬虫。
func buildHostRowsPorts(task conf.NewWebScanTaskConfig, tgt hostTarget, entry hostScanEntry, hs *conf.HostScanConf,
	tcpCompTpls []conf.VulnFormYaml) ([]conf.HostScanResultRow, []hostHttpEndpoint) {
	now := time.Now().Format("2006-01-02 15:04:05")

	if len(entry.openPorts) == 0 {
		// 无开放端口：保留一行 Port=0 的"已探测"记录（PingBeforeScan 开启时即存活行）
		return []conf.HostScanResultRow{{
			TaskIde: task.TaskIde, Host: tgt.Host, IP: tgt.IP, Port: 0,
			Protocol: entry.proto, Service: "no-open-port", UpdateTime: now,
		}}, nil
	}

	rows := make([]conf.HostScanResultRow, 0, len(entry.openPorts))
	endpoints := make([]hostHttpEndpoint, 0, 4)
	host := hostIfIP(tgt)
	for _, pt := range entry.openPorts {
		if hostScanStopped(task.TaskIde) {
			break
		}
		svc, banner, httpSample := identifyHostService(host, pt, hostScanDefaultPortTimeout)
		extra := ""
		if hs != nil && hs.WebFingerprint && httpSample != nil {
			extra = hostWebFingerprint(host, pt, httpSample)
		}
		// HTTP 端点收集（2026-10-28）：首页探测成功即视为 HTTP 服务，供自动爬虫与扫描注入。
		// 用样本自带的 URL（含正确 scheme，https 端口自动是 https）。
		if httpSample != nil && strings.TrimSpace(httpSample.URL) != "" {
			endpoints = append(endpoints, hostHttpEndpoint{
				URL: httpSample.URL, Host: tgt.Host,
				StatusCode: httpSample.StatusCode, HeaderText: httpSample.HeaderText,
				ResponseBody: httpSample.Body,
			})
		}
		// ── 组件模板探测（2026-10-24，模板结论优先于硬编码兜底识别）──
		// 零步纯读模板直接复用已读 banner 免重连；带发送/多步/TLS 的模板真连探测。
		if len(tcpCompTpls) > 0 {
			rawGuess := append([]byte{}, []byte(banner)...)
			if httpSample != nil {
				rawGuess = append(rawGuess, []byte(httpSample.HeaderText)...)
			}
			for _, tpl := range tcpCompTpls {
				// 端口/服务预筛（2026-10-28）：37 份模板逐个真连探测时，不匹配的模板
				// 要等满读超时（2s/步），一台主机就能卡几分钟且资产行迟迟不上报。
				// 规则：模板 Ports 命中该端口，或模板 ServiceName 与已识别服务一致才探测；
				// Ports 为空的模板视为通用模板（不受端口限制）。
				if !hostProbePortMatches(tpl.HostProbe, pt) && tpl.HostProbe.ServiceName != svc {
					continue
				}
				var oc ProbeOutcome
				if len(tpl.HostProbe.Steps) == 0 && probeSendHexOf(tpl.HostProbe) == "" {
					oc = matchProbeAgainstRaw(tpl.HostProbe, rawGuess)
				} else {
					oc = probeHostOnce(host, pt, tpl.HostProbe)
				}
				if !oc.Identified {
					continue
				}
				svc = tpl.HostProbe.ServiceName
				extra = mergeHostExtra(extra, tpl.HostProbe.ServiceName, oc.Version)
				// 探针收发数据进 Extra（2026-11-07）：控制器 CVE 库匹配命中时随漏洞填充请求/响应 Hex 展示
				extra = mergeHostProbeData(extra, hostProbeAllSendHexOf(tpl.HostProbe), oc.Raw)
				//任务 %s 组件模板 %s：主机 %s:%d 识别组件=%s 版本=%s
				conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-13"}, "",
					task.TaskName, tpl.VulnIde, tgt.Host, pt, oc.Component, oc.Version)
				matchHostCveRules(task, tpl, host, pt, oc.Version, oc.Raw, "tcp")
				// 主机 Go POC 执行（2026-10-31）：组件识别成功后按 comp-<svc> 标签匹配
				// ScanCategory=host 的 Go 热加载 POC 做协议级探测（MS17-010/MS08-067 等），
				// 见 HostScanGoPoc.go。识别循环 break 前执行，每 host:port 恰一次。
				runHostGoPocs(task, host, pt, tpl.HostProbe.ServiceName)
				break // 一个端口只取第一个命中的组件模板（避免多模板重复上报）
			}
		}
		rows = append(rows, conf.HostScanResultRow{
			TaskIde: task.TaskIde, Host: tgt.Host, IP: tgt.IP, Port: pt,
			Protocol: entry.proto, Service: svc, Banner: truncateBanner(banner), Extra: extra, UpdateTime: now,
		})
	}
	return rows, endpoints
}

// runHostUdpProbe 阶段二：UDP 组件探测（2026-10-24 起不做 UDP 端口扫描）。
// 目标 × UDP 模板建议端口直发；命中即 CVE 匹配上报；资产行仅在 TCP 行未占用同号端口时新增
// （表唯一键 TaskIde+Host+Port 不含协议）。返回新增的资产行（调用方负责覆盖上报）。
func runHostUdpProbe(task conf.NewWebScanTaskConfig, rec hostScanPortRecord, udpCompTpls []conf.VulnFormYaml) []conf.HostScanResultRow {
	if hostScanStopped(task.TaskIde) {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	taken := map[int]bool{}
	for _, r := range rec.rows {
		taken[r.Port] = true
	}
	var added []conf.HostScanResultRow
	for _, tpl := range udpCompTpls {
		for _, pt := range expandPortExprList(tpl.HostProbe.Ports) {
			if hostScanStopped(task.TaskIde) {
				return added
			}
			oc := probeHostOnce(hostIfIP(rec.target), pt, tpl.HostProbe)
			if !oc.Identified {
				continue
			}
			matchHostCveRules(task, tpl, hostIfIP(rec.target), pt, oc.Version, oc.Raw, "udp")
			// UDP 组件识别成功同样挂主机 Go POC（POC 经 scan.TargetHost/Port 自选 UDP/TCP 探测）
			runHostGoPocs(task, hostIfIP(rec.target), pt, tpl.HostProbe.ServiceName)
			if !taken[pt] {
				taken[pt] = true
				added = append(added, conf.HostScanResultRow{
					TaskIde: task.TaskIde, Host: rec.target.Host, IP: rec.target.IP, Port: pt,
					Protocol: "udp", Service: tpl.HostProbe.ServiceName, Banner: truncateBanner(printablePreview(oc.Raw)),
					Extra: mergeHostProbeData(mergeHostExtra("", tpl.HostProbe.ServiceName, oc.Version),
						hostProbeAllSendHexOf(tpl.HostProbe), oc.Raw), // 探针收发 hex（2026-11-07）
					UpdateTime: now,
				})
			}
		}
	}
	return added
}

// hostProbePortMatches 组件模板是否面向该端口：模板声明了 Ports 且不含该端口 → 不匹配；
// Ports 为空视为通用模板（返回 true，保留兜底能力）。表达式复用端口展开口径（逗号/区间）。
func hostProbePortMatches(p *conf.HostProbe, port int) bool {
	if p == nil || strings.TrimSpace(p.Ports) == "" {
		return true
	}
	for _, x := range expandPortExprList(p.Ports) {
		if x == port {
			return true
		}
	}
	return false
}

// probeSendHexOf 探针首个步骤的发送内容（判断零步/纯读模板用）。
func probeSendHexOf(p *conf.HostProbe) string {
	if p == nil || len(p.Steps) == 0 {
		return ""
	}
	return p.Steps[0].SendHex
}

// matchProbeAgainstRaw 对已有原始响应执行探针的 Identify/VersionExtract（零连接开销路径）。
func matchProbeAgainstRaw(probe *conf.HostProbe, raw []byte) ProbeOutcome {
	out := ProbeOutcome{Network: conf.HostProbeNetTCP, Raw: raw}
	if probe.Identify != "" {
		if re, err := compileProbeRegex(probe.Identify); err == nil && re.MatchString(probeLatin1(raw)) {
			out.Identified = true
			out.Component = probe.ServiceName
		}
	} else if len(raw) > 0 {
		out.Identified = true
		out.Component = probe.ServiceName
	}
	if out.Identified && probe.VersionExtract != "" {
		if re, err := regexp.Compile(probe.VersionExtract); err == nil {
			if m := re.FindStringSubmatch(probeLatin1(raw)); len(m) >= 2 {
				out.Version = string(m[1])
			}
		}
	}
	return out
}

// matchHostCveRules 组件 CVE 区间匹配（版本取不到时：仅"无区间规则"命中——组件存在即漏洞）。
// raw=本端口探针的全部步骤响应拼接（2026-10-26）：规则带 Match 产品特征正则时先对 raw 做
// 字节级匹配（与 Identify 同引擎），不命中则跳过该条——多产品共用模板（如 http）区分产品用。
// proto=探测网络层（tcp/udp，2026-10-31）：漏洞 URL 的 scheme 随之（udp 组件如 SNMP/DNS/NTP
// 的命中此前误写 tcp://，URL 与真实协议不符）。
// 2026-11-07 追加：sendHex/raw 随漏洞入库（Requests[].Protocol=tcp/udp，GUI Hex 展示
// "实际发送/收到的协议数据"——用户需求），并写入资产行 Extra 供控制器 CVE 库匹配复用。
func matchHostCveRules(task conf.NewWebScanTaskConfig, tpl conf.VulnFormYaml, host string, port int, version string, raw []byte, proto string) {
	sendHex := hostProbeAllSendHexOf(tpl.HostProbe)
	for _, r := range tpl.HostRules {
		if r.Match != "" {
			re, err := compileProbeRegex(r.Match)
			if err != nil || !re.MatchString(probeLatin1(raw)) {
				continue // Match 非命中（或正则非法）：本条规则不参与判定
			}
		}
		hit := false
		if r.MinVer == "" && r.MaxVer == "" {
			hit = true // 无区间：组件识别命中即命中（如默认配置类漏洞）
		} else {
			hit = scanVuln.VersionInRange(version, r.MinVer, r.MaxVer)
		}
		if hit {
			reportHostCveVuln(task, tpl.VulnIde, r, host, port, version, proto, tpl.DetectMethod, sendHex, raw)
		}
	}
}

// hostProbeAllSendHexOf 模板全部步骤的发送数据 hex 拼接（GUI Hex 展示的"请求"侧；
// 零步纯读模板返回空——连接后直读 banner，无主动发送数据）。
func hostProbeAllSendHexOf(p *conf.HostProbe) string {
	if p == nil {
		return ""
	}
	var sb strings.Builder
	for _, step := range p.Steps {
		sb.WriteString(strings.TrimSpace(step.SendHex))
	}
	return sb.String()
}

// reportHostCveVuln 组件 CVE 命中 → SaveScanVuln 入库（Rank 按 Level；证据=组件+版本+区间）。
// proto=漏洞 URL 的网络层 scheme（"tcp"/"udp"，2026-10-31 起协议真实；空按 tcp 兼容旧调用）。
// detectMethod=模板的检测方式（2026-11-01）：组件 CVE 区间匹配为版本指纹式判定，随明细上报供 GUI 标注。
// sendHex/raw（2026-11-07）：探针实际发送/收到的协议数据（hex），随 Requests 上报——
// GUI 数据包页按 Protocol=tcp/udp 走 Hex 展示（用户需求：主机扫描漏洞请求/响应显示真实收发数据）。
func reportHostCveVuln(task conf.NewWebScanTaskConfig, vulnIde string, r conf.HostVulnRule, host string, port int, version string, proto string, detectMethod string, sendHex string, raw []byte) {
	rank := "2"
	switch strings.ToLower(strings.TrimSpace(r.Level)) {
	case "critical":
		rank = "4"
	case "high":
		rank = "3"
	case "medium":
		rank = "2"
	case "low":
		rank = "1"
	}
	name := strings.TrimSpace(r.Title)
	if name == "" {
		name = vulnIde + " " + r.CVEId
	}
	rangeDesc := "全版本"
	if r.MinVer != "" || r.MaxVer != "" {
		rangeDesc = "[" + r.MinVer + ", " + r.MaxVer + ")"
	}
	fix := strings.TrimSpace(r.FixedHint)
	if fix == "" && r.MaxVer != "" {
		fix = "升级到 " + r.MaxVer + " 及以上版本（修复版本）"
	} else if fix == "" {
		fix = "参考官方通告修复并限制来源访问"
	}
	// 推荐修复版本（2026-10-31）：模板规则区间为 [MinVer, MaxVer) 右开 → 上界即修复版本。
	// 空 MaxVer（"组件存在即漏洞"类规则）无版本语义，留空由 fix 文本兜底。
	fixVersion := ""
	if r.MaxVer != "" {
		fixVersion = ">=" + r.MaxVer
	}
	hash := sha256.Sum256([]byte(task.TaskIde + "|" + vulnIde + "|" + host + "|" + strconv.Itoa(port) + "|" + r.CVEId))
	if proto != "udp" {
		proto = "tcp" // 归一：空/未知/误传按 tcp（兼容旧调用方）
	}
	detail := conf.VulnerabilityDetail{
		VulnIde:           conf.UUID("vuln-"),
		TaskIde:           task.TaskIde,
		ScanNodeUUID:      conf.GConf.UUID,
		VulnHash:          hex.EncodeToString(hash[:]),
		DomainName:        host,
		VulnID:            vulnIde,
		VulnName:          name,
		Rank:              rank,
		CurrentRank:       rank,
		Confidence:        95,
		URL:               proto + "://" + net.JoinHostPort(host, strconv.Itoa(port)),
		HttpMethod:        "HOST-SCAN",
		CveID:             r.CVEId,
		AffectedProduct:   vulnIde,
		FixVersion:        fixVersion,
		IssueDescription:  fmt.Sprintf("主机 %s 端口 %d 组件版本 %s 落在受影响区间 %s（%s）。依据主机组件模板的协议解析结果做版本区间匹配。", host, port, version, rangeDesc, r.CVEId),
		FixRecommendation: fix,
		HitPayload:        version,
		DetectMethod:      detectMethod, //检测方式（版本区间匹配=version-fingerprint，随模板值上报）
		// 探针收发数据（2026-11-07）：hex 文本 + 协议标记 → GUI Hex 查看器直接展示
		Requests: []conf.RequestData{{
			RequestID:    conf.UUID("pkt-"),
			Index:        0,
			RequestData:  truncateHostProbeHex(sendHex),
			ResponseData: truncateHostProbeHex(hex.EncodeToString(raw)),
			Protocol:     proto,
		}},
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	//主机 %s:%d 组件 CVE 命中：%s %s（版本 %s）
	conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-14"}, "", host, port, r.CVEId, name, version)
}

// hostProbeHexMax 探针收发 hex 的入库上限（字符；两侧各 16KB 字节量的 hex）。
const hostProbeHexMax = 32 * 1024

// truncateHostProbeHex 探针 hex 截断（防超长报文撑爆明细；超长截断不影响漏洞判定本身）。
func truncateHostProbeHex(s string) string {
	if len(s) > hostProbeHexMax {
		return s[:hostProbeHexMax]
	}
	return s
}

// mergeHostExtra 合并资产行 Extra（保留已有指纹结论，附组件/版本 JSON）。
func mergeHostExtra(existing, component, version string) string {
	m := map[string]interface{}{}
	if existing != "" {
		_ = json.Unmarshal([]byte(existing), &m)
	}
	m["component"] = component
	if version != "" {
		m["version"] = version
	}
	out, _ := json.Marshal(m)
	return string(out)
}

// mergeHostProbeData 把探针收发 hex 塞进资产行 Extra JSON（键 probeReq/probeResp）——
// 控制器 CVE 库匹配（CveLibHostMatch）据此给版本匹配漏洞填充请求/响应 Hex 展示（2026-11-07）。
// sendHex 为模板步骤 SendHex 拼接（已 hex），respHex 为探针原始回包字节；已有值优先保留
// （多次探测不互相覆盖；同一 host:port 的探针结论一致）。
func mergeHostProbeData(existing, sendHex string, respHex []byte) string {
	if strings.TrimSpace(sendHex) == "" && len(respHex) == 0 {
		return existing
	}
	m := map[string]interface{}{}
	if existing != "" {
		_ = json.Unmarshal([]byte(existing), &m)
	}
	if _, ok := m["probeReq"]; !ok && sendHex != "" {
		m["probeReq"] = truncateHostProbeHex(sendHex)
	}
	if _, ok := m["probeResp"]; !ok && len(respHex) > 0 {
		m["probeResp"] = truncateHostProbeHex(hex.EncodeToString(respHex))
	}
	out, _ := json.Marshal(m)
	return string(out)
}

// expandPortExprList 端口表达式展开（"53,161,123" / 多行 / 区间；复用 splitPortRange 语义；
// 区别于按预设展开的 expandHostPorts）。2026-10-28 起分隔符兼容逗号/分号/换行/空白，
// 与 GUI 排除端口 textarea 的多行输入口径一致。
func expandPortExprList(expr string) []int {
	set := map[int]bool{}
	for _, part := range strings.FieldsFunc(expr, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if lo, hi, ok := splitPortRange(part); ok {
			for p := lo; p <= hi; p++ {
				set[p] = true
			}
			continue
		}
		if p, err := strconv.Atoi(part); err == nil && p >= 1 && p <= 65535 {
			set[p] = true
		}
	}
	out := make([]int, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

func hostIfIP(tgt hostTarget) string {
	if tgt.IP != "" {
		return tgt.IP
	}
	return tgt.Host
}

// resolveHostTargets 目标解析（2026-10-25 流式化）：URL/IP/域名 → 单台清单；IP 段与 CIDR →
// 区间（**不展开**，减掉排除区间后保留子段，逐台惰性产出——内存恒定，段大小无上限）。
// 排除三形态：IP 段/CIDR/单 IP 统一归一为区间做减法；域名/URL 排除按主机字符串过滤单台目标。
func resolveHostTargets(targets, excludes []string) (hostTargetSet, []string) {
	var notes []string
	exclHosts := map[string]bool{}
	exclIntervals := []hostIPRange{} // 排除区间合集（段/CIDR/单 IP 归一）
	for _, e := range excludes {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if r, ok, reversed := parseHostIPRange(e); ok {
			if reversed {
				notes = append(notes, fmt.Sprintf("排除 IP 段 %s 起点大于终点，已忽略", e))
				continue
			}
			exclIntervals = append(exclIntervals, r)
			continue
		}
		if _, ipnet, err := net.ParseCIDR(e); err == nil {
			exclIntervals = append(exclIntervals, cidrToIPRange(ipnet))
			continue
		}
		if iv, ok := ipToInterval(net.ParseIP(e)); ok {
			// 单 IP 排除走区间减法（对段目标同样生效）；原文也留在 exclHosts（对单台路径零成本）
			exclIntervals = append(exclIntervals, iv)
			exclHosts[strings.ToLower(e)] = true
			continue
		}
		exclHosts[strings.ToLower(hostFromInput(e))] = true
	}

	set := hostTargetSet{}
	seen := map[string]bool{}
	add := func(t hostTarget) {
		key := strings.ToLower(t.Host)
		if t.Host == "" || seen[key] {
			return
		}
		if exclHosts[key] {
			notes = append(notes, fmt.Sprintf("%s（命中排除清单，已跳过）", t.Host))
			return
		}
		// 单台 IP 同样受排除网段/IP 段约束（区间覆盖判断，等价旧的 exclNets+exclRanges 两查）
		if iv, ok := ipToInterval(net.ParseIP(t.IP)); ok {
			for _, r := range exclIntervals {
				if r.contains(iv.start) {
					notes = append(notes, fmt.Sprintf("%s（命中排除网段/IP段 %s，已跳过）", t.Host, r.expr))
					return
				}
			}
		}
		seen[key] = true
		set.singles = append(set.singles, t)
	}
	// addRange 段入集：区间减法应用排除；被挖掉的量与剩余量分别汇总提示
	addRange := func(r hostIPRange, label string) {
		remain := subtractIPRange(r, exclIntervals)
		var remainN, cutN uint64
		for _, s := range remain {
			remainN += s.size()
		}
		cutN = r.size() - remainN
		if cutN > 0 {
			notes = append(notes, fmt.Sprintf("%s %s 命中排除区间，跳过 %d 台", label, r.expr, cutN))
		}
		if remainN == 0 {
			notes = append(notes, fmt.Sprintf("%s %s 全部被排除，已跳过", label, r.expr))
			return
		}
		if remainN > hostScanBigRangeHint {
			notes = append(notes, fmt.Sprintf("%s %s 共 %d 台（无上限流式扫描，耗时较长，可随时停止）", label, r.expr, remainN))
		}
		set.ranges = append(set.ranges, remain...)
	}

	for _, raw := range targets {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		// CIDR：转区间，不展开（/8 /16 大网段同样流式，不再截断）。
		// ⚠️ 必须在 hostFromInput **之前**对原文判定——hostFromInput 会剥掉 "/24" 路径段，
		// 导致 CIDR 被误当单台 IP（存量 bug，2026-10-25 顺手修复：此前 10.0.0.0/8 只扫 10.0.0.0 一台）。
		if _, ipnet, err := net.ParseCIDR(raw); err == nil {
			addRange(cidrToIPRange(ipnet), "网段")
			continue
		}
		host := hostFromInput(raw)
		if host == "" {
			continue
		}
		// IP 段：转区间，不展开
		if r, ok, reversed := parseHostIPRange(host); ok {
			if reversed {
				notes = append(notes, fmt.Sprintf("IP 段 %s 起点大于终点，已跳过", host))
				continue
			}
			addRange(r, "IP 段")
			continue
		}
		if ip := net.ParseIP(host); ip != nil {
			add(hostTarget{Host: host, IP: ip.String()})
			continue
		}
		// 域名：解析首个地址（解析失败仍保留域名，端口扫描按域名拨号由系统解析兜底）
		if ips, err := net.LookupIP(host); err == nil && len(ips) > 0 {
			add(hostTarget{Host: host, IP: ips[0].String()})
		} else {
			add(hostTarget{Host: host})
		}
	}
	return set, notes
}

// hostFromInput 输入行取主机部分：URL（scheme://host:port/path）剥协议与路径；host:port 取 host。
func hostFromInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		return h
	}
	return s
}

// （incIP 已删：CIDR 不再逐台展开，改 cidrToIPRange 区间 + hostTargetSet.Each 流式产出，2026-10-25）

// hostIPRange IPv4 范围段（含两端；主机序数值比较）。
type hostIPRange struct {
	start, end uint32
	expr       string // 原始输入（提示用）
}

func (r hostIPRange) contains(u uint32) bool { return u >= r.start && u <= r.end }

func (r hostIPRange) size() uint64 { return uint64(r.end) - uint64(r.start) + 1 }

// hostTargetSet 解析后的目标集合（2026-10-25 流式化）：
// 单台目标（IP/域名/URL）保留为清单；IP 段与 CIDR **不展开**，减掉排除区间后保留为
// 不相交子段——Each 逐台惰性产出，内存恒定，段大小无上限（用户要求 IP 无上限；
// 42.9 亿全段的扫描时间自然受限，随时可停止）。
type hostTargetSet struct {
	singles []hostTarget
	ranges  []hostIPRange // 升序不相交，已应用排除区间减法
}

// Len 目标总台数（进度分母）。
func (s *hostTargetSet) Len() uint64 {
	n := uint64(len(s.singles))
	for _, r := range s.ranges {
		n += r.size()
	}
	return n
}

// Each 逐台产出目标；fn 返回 false 时终止（停止/暂停任务用）。
// 段产出顺序：先单台清单，后各段内升序。产出 hostTarget{Host: ip, IP: ip}。
func (s *hostTargetSet) Each(fn func(hostTarget) bool) {
	for _, t := range s.singles {
		if !fn(t) {
			return
		}
	}
	for _, r := range s.ranges {
		for u := r.start; ; u++ {
			ip := uint32ToIPv4(u)
			if !fn(hostTarget{Host: ip.String(), IP: ip.String()}) {
				return
			}
			if u == r.end { // u==0xFFFFFFFF 时 u++ 回绕，显式终止
				break
			}
		}
	}
}

// cidrToIPRange CIDR → 区间 [网络号, 广播地址]（含两端，主机序）。
func cidrToIPRange(ipnet *net.IPNet) hostIPRange {
	base := ipv4ToUint32(ipnet.IP.Mask(ipnet.Mask))
	mask := ipv4ToUint32(net.IP(ipnet.Mask).To4())
	return hostIPRange{start: base, end: base | ^mask}
}

// ipToInterval 单 IP → 单点区间（非 IPv4 返回 ok=false）。
func ipToInterval(ip net.IP) (hostIPRange, bool) {
	if ip == nil || ip.To4() == nil {
		return hostIPRange{}, false
	}
	u := ipv4ToUint32(ip)
	return hostIPRange{start: u, end: u}, true
}

// subtractIPRange 区间减法：从 target 中挖掉 holes（相交部分），返回剩余的升序不相交子段。
// holes 无需有序/不相交（先归一排序再扫一遍切分）。
func subtractIPRange(target hostIPRange, holes []hostIPRange) []hostIPRange {
	if len(holes) == 0 {
		return []hostIPRange{target}
	}
	sorted := append([]hostIPRange(nil), holes...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })
	var out []hostIPRange
	cur := target.start
	for _, h := range sorted {
		switch {
		case h.end < cur || h.start > target.end:
			// 与 [cur, target.end] 不相交
		case h.start <= cur:
			if h.end >= target.end {
				return out // 洞尾已达/超目标尾：无剩余（同时避免 h.end+1 在 0xFFFFFFFF 处回绕）
			}
			cur = h.end + 1
		default:
			if h.start-1 >= cur {
				out = append(out, hostIPRange{start: cur, end: h.start - 1})
			}
			if h.end >= target.end {
				return out
			}
			cur = h.end + 1
		}
	}
	if cur <= target.end {
		out = append(out, hostIPRange{start: cur, end: target.end})
	}
	return out
}

// ipv4ToUint32 IPv4 → 主机序数值（非 IPv4 / 转换失败返回 0；0.0.0.0 场景由调用方保证不依赖）。
func ipv4ToUint32(ip net.IP) uint32 {
	b := ip.To4()
	if b == nil {
		return 0
	}
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// uint32ToIPv4 主机序数值 → IPv4。
func uint32ToIPv4(u uint32) net.IP {
	return net.IPv4(byte(u>>24), byte(u>>16), byte(u>>8), byte(u))
}

// parseHostIPRange 解析 IP 段表达式（2026-10-25）：
//   - 完整形式：A.B.C.D-E.F.G.H（两段均为合法 IPv4）
//   - 尾段简写：A.B.C.D-N（N 为 0~255 数字，等价 A.B.C.D-A.B.C.N）
//
// ok=false：不是 IP 段（交由后续 CIDR/IP/域名分支）；reversed=true：起点大于终点（调用方记提示后跳过）。
// 域名含连字符（my-host.example.com）天然不匹配：两侧都无法整体解析为 IPv4/纯数字尾段。
func parseHostIPRange(s string) (r hostIPRange, ok bool, reversed bool) {
	i := strings.LastIndex(s, "-")
	if i <= 0 || i == len(s)-1 {
		return hostIPRange{}, false, false
	}
	left, right := s[:i], s[i+1:]
	li := net.ParseIP(left)
	if li == nil || li.To4() == nil {
		return hostIPRange{}, false, false
	}
	lu := ipv4ToUint32(li)
	var ru uint32
	if rip := net.ParseIP(right); rip != nil && rip.To4() != nil {
		ru = ipv4ToUint32(rip)
	} else if tail, err := strconv.Atoi(right); err == nil && len(right) <= 3 && tail >= 0 && tail <= 255 {
		// 尾段简写：替换左段末字节
		ru = (lu & 0xFFFFFF00) | uint32(tail)
	} else {
		return hostIPRange{}, false, false
	}
	if lu > ru {
		return hostIPRange{start: lu, end: ru, expr: s}, true, true
	}
	return hostIPRange{start: lu, end: ru, expr: s}, true, false
}

// expandHostPorts 端口清单展开：预设（top100/common/all）+ 自定义表达式（可叠加）。
func expandHostPorts(hs *conf.HostScanConf) []int {
	if hs == nil {
		return nil
	}
	set := map[int]bool{}
	addExpr := func(expr string) {
		// 2026-10-25：GUI 端口表达式改多行 textarea——分隔符兼容逗号/分号/换行/空白
		for _, part := range strings.FieldsFunc(expr, func(r rune) bool {
			return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
		}) {
			if part == "" {
				continue
			}
			if lo, hi, ok := splitPortRange(part); ok {
				for p := lo; p <= hi; p++ {
					set[p] = true
				}
				continue
			}
			if p, err := strconv.Atoi(part); err == nil && p >= 1 && p <= 65535 {
				set[p] = true
			}
		}
	}
	switch hs.PortPreset {
	case conf.HostPortPresetTop100:
		for _, p := range hostTop100 {
			set[p] = true
		}
	case conf.HostPortPresetTop1000:
		// 常用端口 1000（2026-10-27）：1-1024 全保留端口 + 中间件高频端口（与 nmap top1000
		// 的统计口径近似，但保证低段全覆盖），去重后约 1068 个
		for p := 1; p <= 1024; p++ {
			set[p] = true
		}
		for _, p := range hostCommonExtra {
			set[p] = true
		}
	case conf.HostPortPresetCommon:
		for _, p := range hostTop100 {
			set[p] = true
		}
		for _, p := range hostCommonExtra {
			set[p] = true
		}
	case conf.HostPortPresetAll:
		out := make([]int, 0, 65535)
		for p := 1; p <= 65535; p++ {
			out = append(out, p)
		}
		return out
	default: // custom / 空
		addExpr(hs.Ports)
	}
	// 自定义表达式叠加在任何预设上
	if strings.TrimSpace(hs.Ports) != "" {
		addExpr(hs.Ports)
	}
	out := make([]int, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// subtractPortList 从端口清单中剔除排除集合（保持升序；2026-10-28 排除端口）。
func subtractPortList(ports, excludes []int) []int {
	if len(excludes) == 0 {
		return ports
	}
	ex := make(map[int]bool, len(excludes))
	for _, p := range excludes {
		ex[p] = true
	}
	out := make([]int, 0, len(ports))
	for _, p := range ports {
		if !ex[p] {
			out = append(out, p)
		}
	}
	return out
}

// tcpConnectScan TCP Connect 并发端口扫描（结构化结果；excPingTelnet.tcpPortScan 是文本输出不满足资产行需要）。
// 2026-10-28：每次拨号前取限速令牌；仅对**超时**做重试（connection refused 是明确关闭，重试无意义）。
func tcpConnectScan(host string, ports []int, workers, timeoutSec int, probe *hostScanPacketOpts,
	stopFn func() bool) []int {
	if workers <= 0 {
		workers = hostScanDefaultPortWorkers
	}
	timeout := time.Duration(timeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	attempts := 1
	if probe != nil {
		attempts += probe.retries
	}
	sem := make(chan struct{}, workers)
	var mu sync.Mutex
	var open []int
	var wg sync.WaitGroup
	for _, pt := range ports {
		if stopFn() {
			break
		}
		wg.Add(1)
		safeGo("hostscan-port", func() {
			defer wg.Done()
			pt := pt
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-time.After(60 * time.Second):
				return
			}
			addr := net.JoinHostPort(host, strconv.Itoa(pt))
			for attempt := 0; attempt < attempts; attempt++ {
				if probe != nil && probe.acquire != nil && !probe.acquire() {
					return
				}
				conn, err := net.DialTimeout("tcp", addr, timeout)
				if err == nil {
					_ = conn.Close()
					mu.Lock()
					open = append(open, pt)
					mu.Unlock()
					return
				}
				if attempt+1 >= attempts || !hostDialTimedOut(err) {
					return // 明确关闭（refused/unreachable）或重试耗尽
				}
			}
		})
	}
	wg.Wait()
	sort.Ints(open)
	return open
}

// hostDialTimedOut 判断拨号错误是否为超时（只有超时值得重试；拒绝连接是确定性结论）。
func hostDialTimedOut(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// （pingFilterAlive 已删：2026-10-25 目标流式化后存活探测挪进 worker 逐台判断——
//  原先每目标一个 goroutine 的全量预 ping，在无上限 IP 段下会瞬间爆协程）

// hostPingAlive 系统命令 ping（Windows -n 1 / Linux -c 1 -W 2），进程退出码即结果。
// hostPingLookup 解析 ping 可执行文件（包级变量便于单测注入"ping 不可用"场景）。
var hostPingLookup = hostPingExecutable

// hostPingAlive 系统命令 ping（Windows -n 1 / Linux -c 1 -W 2）。
//
// 返回值语义（2026-10-28 三态化）：
//   - (true,  true,  nil)   ping 成功 → 明确存活；
//   - (false, true,  nil)   ping 命令执行了且退出码非 0 → 明确不存活；
//   - (false, false, err)   **无法判定**（找不到 ping 可执行文件 / 启动失败 / 执行超时）。
//
// 第三种情况的调用方必须"照扫"——把"探测工具没跑起来"当成"主机不存活"会让整台
// 目标零结果（真机：节点 PATH 缺 System32 时 PingBeforeScan 任务 6ms 空跑）。
func hostPingAlive(host string) (alive bool, conclusive bool, err error) {
	exe, err := hostPingLookup()
	if err != nil {
		return false, false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), hostScanPingTimeout)
	defer cancel()
	var binArgs []string
	if runtime.GOOS == "windows" {
		binArgs = []string{"-n", "1", "-w", "2000", host}
	} else {
		binArgs = []string{"-c", "1", "-W", "2", host}
	}
	err = exec.CommandContext(ctx, exe, binArgs...).Run()
	if err == nil {
		return true, true, nil
	}
	var exitErr *exec.ExitError
	// 超时被杀同样返回 ExitError，但 ctx.Err() 非空 ⇒ 属于"无法判定"而非"目标不应答"
	if errors.As(err, &exitErr) && ctx.Err() == nil {
		return false, true, nil
	}
	return false, false, err
}

// hostPingExecutable 解析 ping 可执行文件：Windows 优先系统 System32 的 ping.exe，
// 其他平台走 PATH；两者都不可用时返回错误（调用方按"无法判定 → 照扫"处理）。
//
// 为什么 Windows 不能直接用 exec.LookPath（2026-10-28 真机复现）：
// PATH 里存在 `P:\...\Python\Scripts\ping.py` 时，LookPath 按 PATH 顺序 + PATHEXT
// 会先命中这个同名脚本，执行时直接报 "not a valid Win32 application"——
// 于是"主机存活探测"永远失败，主机扫描任务对 127.0.0.1 6ms 空跑、零结果。
func hostPingExecutable() (string, error) {
	if runtime.GOOS == "windows" {
		root := strings.TrimSpace(os.Getenv("SystemRoot"))
		if root == "" {
			root = `C:\Windows`
		}
		p := filepath.Join(root, "System32", "ping.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	if p, err := exec.LookPath("ping"); err == nil {
		// Windows 上同名 .py/.bat 脚本不能直接执行，拒绝这类解析结果
		if runtime.GOOS != "windows" || strings.EqualFold(filepath.Ext(p), ".exe") {
			return p, nil
		}
	}
	return "", errors.New("ping 可执行文件不可用")
}

// identifyHostService 服务识别：端口表兜底 + HTTP 首页样本 + 非 HTTP 首 Banner（首块阻塞 + 150ms 续读）。
func identifyHostService(host string, port, timeoutSec int) (string, string, *webfingerprint.Sample) {
	timeout := time.Duration(timeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	svc := hostServiceNames[port]
	if svc == "" {
		svc = "unknown"
	}

	// HTTP 系：GET / 取头与正文样本（https 按端口判断）
	//
	// 2026-10-28：**未知服务端口也做 HTTP 探测**。原先只探已知 http 端口 + 443/8443，
	// 自定义端口（9001/18080…）永远识别不到 Web 站点 —— 混合任务的自动爬虫就发现不了它们。
	// 顺序：先按端口表推断的协议探；unknown 端口 http 失败后再试 https（自定义 TLS 端口）。
	if strings.HasPrefix(svc, "http") || svc == "unknown" {
		tls := strings.Contains(svc, "https") || port == 443 || port == 8443
		if sample, ok := hostHTTPSample(host, port, tls, timeout); ok {
			if svc == "unknown" {
				svc = "http" // 非标准端口的 Web 服务：按实际探测结果标服务名
				if tls {
					svc = "https"
				}
			}
			return svc, sample.HeaderText, sample
		}
		if svc == "unknown" && !tls {
			// 未知端口的 http 探测失败 → 再试 https（如 9443/18081 之类的 TLS 端口）
			if sample, ok := hostHTTPSample(host, port, true, timeout); ok {
				return "https", sample.HeaderText, sample
			}
		}
	}

	// 非 HTTP：连接后读 Banner（FTP/SSH/SMTP/Redis/MySQL/MongoDB 等服务首包即 banner）
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return svc, "", nil
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	br := bufio.NewReader(conn)
	first := make([]byte, hostScanMaxBannerBytes)
	n, _ := br.Read(first)
	banner := string(first[:n])
	if strings.TrimSpace(banner) == "" {
		// 静默协议再给 150ms 续读窗口
		_ = conn.SetReadDeadline(time.Now().Add(hostScanBannerTail))
		n2, _ := br.Read(first)
		banner = string(first[:n2])
	}
	b := strings.ToUpper(banner)
	switch {
	case strings.HasPrefix(b, "SSH-"):
		svc = "ssh"
	case strings.Contains(b, "FTP"):
		svc = "ftp"
	case strings.Contains(b, "REDIS"):
		svc = "redis"
	case strings.Contains(b, "MYSQL"):
		svc = "mysql"
	case strings.Contains(b, "SMTP"):
		svc = "smtp"
	case strings.Contains(b, "MONGODB"):
		svc = "mongodb"
	}
	return svc, banner, nil
}

// hostHTTPSample HTTP 端口首页样本（GET /；失败 ok=false 走 Banner 兜底）。
func hostHTTPSample(host string, port int, tls bool, timeout time.Duration) (*webfingerprint.Sample, bool) {
	scheme := "http"
	if tls {
		scheme = "https"
	}
	base := fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, strconv.Itoa(port)))
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(base + "/")
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	body := make([]byte, 64*1024)
	n, _ := resp.Body.Read(body)
	return &webfingerprint.Sample{
		URL:         base + "/",
		StatusCode:  resp.StatusCode,
		HeaderText:  dumpHostHeader(resp),
		ContentType: resp.Header.Get("Content-Type"),
		Body:        body[:n],
	}, true
}

// dumpHostHeader 响应头原文（含状态行）。
func dumpHostHeader(resp *http.Response) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\r\n", resp.Proto, resp.Status)
	for k, vs := range resp.Header {
		for _, v := range vs {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	return b.String()
}

// hostWebFingerprint 调用站点指纹引擎给 HTTP 样本画像（结论写资产 Extra；库未加载/无命中返回空串）。
func hostWebFingerprint(host string, port int, sample *webfingerprint.Sample) string {
	_, vocab, rules := conf.FingerLibCurrent()
	if rules == nil || vocab == nil {
		return ""
	}
	profile := webfingerprint.BuildProfile(fmt.Sprintf("http://%s", net.JoinHostPort(host, strconv.Itoa(port))),
		[]webfingerprint.Sample{*sample}, rules, vocab)
	if profile == nil {
		return ""
	}
	techs := make([]string, 0, 8)
	for _, seg := range []map[string]*webfingerprint.Score{profile.Apps, profile.Servers, profile.Oses, profile.Wafs} {
		names := make([]string, 0, len(seg))
		for name, sc := range seg {
			if sc != nil && sc.Value > 0 {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		techs = append(techs, names...)
	}
	if len(techs) == 0 {
		return ""
	}
	out, _ := json.Marshal(map[string]interface{}{"fingerprint": techs})
	return string(out)
}

// truncateBanner Banner 截断（去不可见控制字符，保留前 hostScanMaxBannerBytes 字节）。
func truncateBanner(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return r
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if len(s) > hostScanMaxBannerBytes {
		return s[:hostScanMaxBannerBytes]
	}
	return s
}

// pushHostScanRows 资产分批回传（scan/HostScanResultPush；发送失败只记任务日志，不重试）。
func pushHostScanRows(task conf.NewWebScanTaskConfig, host string, rows []conf.HostScanResultRow, done, total int64) {
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	if len(rows) > hostScanMaxRowsPerPush {
		rows = rows[:hostScanMaxRowsPerPush]
	}
	batch := conf.HostScanResultPush{
		TaskIde: task.TaskIde, Rows: rows,
		ProgressDone: int(done), ProgressTotal: int(total), // 协议 int（64 位平台无损；21 亿+ 台进度显示溢出属可接受）
		Finished: total > 0 && done >= total,
	}
	if err := conf.Call.SendTcpDataJson(nil, "scan", "HostScanResultPush", "", conf.GConf.UUID, task.TaskIde, batch); err != nil {
		conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-09"}, "", host, err)
	}
}

// ============================================================================
// 弱口令尝试（安全问题 → SaveScanVuln 漏洞链路；不入资产表）
// ============================================================================

// hostWeakDicts 任务自定义弱口令字典（2026-10-25）：HostScanConf.WeakUserDict/WeakPassDict
// 非空时用之（GUI/模板每行一条，控制器已清洗），否则回落节点内置精简字典。
// 返回字典同时给出组合数上限：自定义字典放宽到 hostScanWeakTriesCustom（用户意图明确），
// 内置字典维持 hostScanWeakTries（230 组全试太慢，内置本就是"精简保底"）。
func hostWeakDicts(hs *conf.HostScanConf) (users, passes []string, maxTries int) {
	users, passes, maxTries = hostWeakUsernames, hostWeakPasswords, hostScanWeakTries
	if hs == nil {
		return
	}
	if len(hs.WeakUserDict) > 0 {
		users = hs.WeakUserDict
		maxTries = hostScanWeakTriesCustom
	}
	if len(hs.WeakPassDict) > 0 {
		passes = hs.WeakPassDict
		maxTries = hostScanWeakTriesCustom
	}
	return
}

// hostWeakBrute 单端口弱口令尝试（WeakServices 白名单内；命中即 SaveScanVuln）。
// 字典：任务带自定义用户名/密码字典（WeakUserDict/WeakPassDict）优先，空=内置精简字典。
func hostWeakBrute(task conf.NewWebScanTaskConfig, host string, port int, svc string, weakSet map[string]bool) {
	weakTimeout := hostScanDefaultWeakTimeout
	if task.HostScanConf != nil && task.HostScanConf.WeakTimeout > 0 {
		weakTimeout = task.HostScanConf.WeakTimeout
	}
	timeout := time.Duration(weakTimeout) * time.Second
	users, passes, maxTries := hostWeakDicts(task.HostScanConf)

	// HTTP/HTTPS 端口：HTTP Basic 组合尝试
	if svc == "http" || svc == "https" {
		if weakSet[conf.HostWeakSvcHTTPBasic] && httpBasicTry(host, port, svc == "https", timeout, users, passes, maxTries) {
			reportHostWeakVuln(task, hostVulnWeakHTTPBasic, "HTTP Basic 认证弱口令", host, port)
		}
		return
	}
	switch svc {
	case "redis":
		if !weakSet[conf.HostWeakSvcRedis] {
			return
		}
		for _, pass := range passes {
			if hostScanStopped(task.TaskIde) {
				return
			}
			if redisAuthTry(host, port, pass, timeout) {
				reportHostWeakVuln(task, hostVulnWeakRedis, "Redis 服务弱口令", host, port)
				return
			}
		}
	case "ftp":
		if !weakSet[conf.HostWeakSvcFtp] {
			return
		}
		tries := 0
		for _, user := range users {
			for _, pass := range passes {
				if tries >= maxTries || hostScanStopped(task.TaskIde) {
					return
				}
				tries++
				if ftpAuthTry(host, port, user, pass, timeout) {
					reportHostWeakVuln(task, hostVulnWeakFtp, "FTP 服务弱口令", host, port)
					return
				}
			}
		}
	case "ssh", "mysql", "postgresql", "telnet":
		// 第二批凭据爆破（2026-10-25，HostScanWeak.go）：四服务同构 users×passes 笛卡尔
		var okFunc func(string, int, string, string, time.Duration) bool
		var vulnID, vulnTitle string
		switch svc {
		case "ssh":
			if !weakSet[conf.HostWeakSvcSSH] {
				return
			}
			okFunc, vulnID, vulnTitle = sshAuthTry, hostVulnWeakSSH, "SSH 服务弱口令"
		case "mysql":
			if !weakSet[conf.HostWeakSvcMySQL] {
				return
			}
			okFunc, vulnID, vulnTitle = mysqlAuthTry, hostVulnWeakMySQL, "MySQL 服务弱口令"
		case "postgresql":
			if !weakSet[conf.HostWeakSvcPostgreSQL] {
				return
			}
			okFunc, vulnID, vulnTitle = pgAuthTry, hostVulnWeakPostgreSQL, "PostgreSQL 服务弱口令"
		default: // telnet
			if !weakSet[conf.HostWeakSvcTelnet] {
				return
			}
			okFunc, vulnID, vulnTitle = telnetAuthTry, hostVulnWeakTelnet, "Telnet 服务弱口令"
		}
		tries := 0
		for _, user := range users {
			for _, pass := range passes {
				if tries >= maxTries || hostScanStopped(task.TaskIde) {
					return
				}
				tries++
				if okFunc(host, port, user, pass, timeout) {
					reportHostWeakVuln(task, vulnID, vulnTitle, host, port)
					return
				}
			}
		}
	case "snmp":
		// SNMP 弱团体字：community 走密码字典（用户名字典无意义），命中=收到任何响应
		if !weakSet[conf.HostWeakSvcSNMP] {
			return
		}
		for _, pass := range passes {
			if hostScanStopped(task.TaskIde) {
				return
			}
			if snmpCommunityTry(host, port, pass, timeout) {
				reportHostWeakVuln(task, hostVulnWeakSNMP, "SNMP 弱团体字", host, port)
				return
			}
		}
	}
	// mongodb / memcached / 其他服务：第一版不做凭据爆破（见文件头能力边界），
	// 未授权探测由 scanVuln/serviceUnauth 的 vuln-svc-006 / vuln-svc-003 在 POC 阶段覆盖。
}

// redisAuthTry Redis AUTH 尝试（+OK=认证成功）。
func redisAuthTry(host string, port int, pass string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	fmt.Fprintf(conn, "AUTH %s\r\n", pass)
	buf := make([]byte, 128)
	n, _ := conn.Read(buf)
	return strings.HasPrefix(string(buf[:n]), "+OK")
}

// ftpAuthTry FTP USER/PASS 尝试（230=登录成功）。
func ftpAuthTry(host string, port int, user, pass string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	buf := make([]byte, 256)
	_, _ = conn.Read(buf) // 吃掉 220 banner
	fmt.Fprintf(conn, "USER %s\r\n", user)
	n, _ := conn.Read(buf)
	if !strings.HasPrefix(string(buf[:n]), "3") { // 331=需要密码；530/其他=用户名直接拒绝
		return false
	}
	fmt.Fprintf(conn, "PASS %s\r\n", pass)
	n, _ = conn.Read(buf)
	return strings.HasPrefix(string(buf[:n]), "230")
}

// httpBasicTry HTTP Basic 弱口令组合尝试（先确认目标返回 401，再组合命中非 401）。
// users/passes/maxTries 由 hostWeakDicts 给出（任务自定义字典优先，空=内置精简字典）。
func httpBasicTry(host string, port int, tls bool, timeout time.Duration, users, passes []string, maxTries int) bool {
	scheme := "http"
	if tls {
		scheme = "https"
	}
	base := fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(host, strconv.Itoa(port)))
	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(base + "/")
	if err != nil {
		return false
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		return false // 未开启 Basic 认证，无需尝试
	}
	tries := 0
	for _, user := range users {
		for _, pass := range passes {
			if tries >= maxTries {
				return false
			}
			tries++
			req, err := http.NewRequest(http.MethodGet, base+"/", nil)
			if err != nil {
				return false
			}
			req.SetBasicAuth(user, pass)
			r, err := client.Do(req)
			if err != nil {
				continue
			}
			r.Body.Close()
			if r.StatusCode != http.StatusUnauthorized {
				return true
			}
		}
	}
	return false
}

// reportHostWeakVuln 弱口令命中 → SaveScanVuln 漏洞入库（构造最小 VulnerabilityDetail）。
// URL/HttpMethod 口径（2026-10-31）：主机扫描端口级 tcp://host:port + HOST-SCAN——此前写
// http(s)://host:port + "TCP"，GUI「主机扫描/Web扫描」来源标签按条判定时会把弱口令发现
// 误标成 Web扫描；VulnHash 不含 URL，去重与既有结果不受影响。
func reportHostWeakVuln(task conf.NewWebScanTaskConfig, vulnID, vulnName, host string, port int) {
	targetURL := "tcp://" + net.JoinHostPort(host, strconv.Itoa(port))
	hash := sha256.Sum256([]byte(task.TaskIde + "|" + vulnID + "|" + host + "|" + strconv.Itoa(port)))
	detail := conf.VulnerabilityDetail{
		VulnIde:           conf.UUID("vuln-"),
		TaskIde:           task.TaskIde,
		ScanNodeUUID:      conf.GConf.UUID,
		VulnHash:          hex.EncodeToString(hash[:]),
		DomainName:        host,
		VulnID:            vulnID,
		VulnName:          vulnName,
		Rank:              "3",
		CurrentRank:       "3",
		Confidence:        100,
		URL:               targetURL,
		HttpMethod:        "HOST-SCAN",
		IssueDescription:  fmt.Sprintf("主机 %s 端口 %d 使用内置弱口令字典命中可登录凭据。主机扫描任务 %s 在弱口令尝试中确认该服务可被弱口令登录。", host, port, task.TaskName),
		FixRecommendation: "立即修改该服务的认证口令，使用高强度口令并限制来源访问；建议结合防火墙/安全组仅放行可信网段。",
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	//主机 %s 端口 %d 弱口令命中：%s
	conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostScan-10"}, "", host, port, vulnName)
}
