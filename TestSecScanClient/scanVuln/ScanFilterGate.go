package scanVuln

import (
	"errors"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecTcpSec/scanfilter"
	T "github.com/xsssql/tools/tools"
)

// ============================================================================
// 全局扫描过滤规则 —— 扫描引擎门禁（2026-09-21 新增）
// ============================================================================
// 落点（两条汇聚链路，覆盖全部对目标发包的扫描流量）：
//  1. yaml/go POC 引擎：scanner.go executeRequest，请求参数组装完成、发送之前；
//  2. 特权漏洞引擎：privilegeVuln.go sqliRequest（SQLi/XSS/未授权/目录浏览/文件读取/
//     DNSLog/S3/敏感信息等 27 处调用共用）与 probeRequest（404 基线探测）。
//
// 命中规则的请求【不发送】——这是"扫描前门禁"的核心语义：不是发出去再丢弃响应，
// 而是根本不产生这个请求，从而彻底避免对目标数据库的写操作。
//
// 门禁判定的实现在共享模块 confType.GateBlocked（底层 scanfilter.Blocked），
// 规则为空/总开关关闭时一律放行，与"未配置该功能"的历史行为一致。
// ============================================================================

// errScanFilterBlocked 门禁跳过哨兵错误：调用方据此把"被过滤"与"执行失败"区分开，
// 前者不算扫描错误（不打 TaskError），只是本 POC 不适用。
var errScanFilterBlocked = errors.New("请求命中全局扫描过滤规则,已跳过")

// scanFilterGateLogInterval 同一规则命中日志的节流间隔。
// 一次大批量扫描可能命中上万次，逐条 Info 会把任务日志刷爆；
// 因此同一规则每 5 秒最多一条 Info，其余降级 Debug（仍落文件，便于事后统计）。
const scanFilterGateLogInterval = 5 * time.Second

var (
	scanFilterGateLogMu   sync.Mutex
	scanFilterGateLastLog = make(map[string]time.Time) // 索引键为规则 Id
)

// gateAllowRequest 门禁判定：返回 false 表示命中规则、调用方必须跳过该请求（不发送）。
//
// vulnRef 是"哪个漏洞在发这个请求"的标识（漏洞 Ide + 名称，如 `vuln-000123 SQL注入`）：
// 用户报障"节点日志只有请求 URL，看不出是哪个漏洞，出问题很难排查"，故门禁日志必须带上它。
// 没有漏洞上下文时（如 404 基线探测）传空串，日志按"未标注"呈现，不阻断判定。
//
// req 为 nil 时放行（无请求可判定）。
func gateAllowRequest(taskIde, uuid, vulnRef string, req *T.HttpRequest) bool {
	if req == nil {
		return true
	}
	// 任务级页面编码（2026-10-11）：`req` 里的 URL/Body/Headers 已经**按站点编码转成字节**
	// （见 scanner.go 第 8 步），而规则关键字是 UTF-8 存储的。若不先解码回来，
	// GBK 站点上"含中文的请求体/URL"将永远匹配不上规则 ⇒ 门禁静默失效
	// （本该拦下的写操作请求会被放出去，这是最危险的一类漏判）。
	// 恒等（UTF-8 站点）时 Decode 是逐字节原样返回，行为零改动。
	cs := charsetOf(taskIde)
	rule, blocked := conf.GateBlocked(
		cs.Decode([]byte(req.URL)),
		req.Method,
		cs.Decode([]byte(req.Headers)),
		cs.Decode(req.PostData),
	)
	if !blocked {
		return true
	}
	if vulnRef == "" {
		vulnRef = vulnRefUnknown
	}
	//全局扫描过滤规则命中,已跳过请求:%s 漏洞:%s 规则:%s
	opt := conf.LogOption{TargetUUID: uuid, LangKey: "scan.ScanFilter-03"}
	desc := scanfilter.Describe(rule)
	if scanFilterGateShouldLog(rule.Id) {
		conf.TaskDebug(taskIde, opt, "", req.URL, vulnRef, desc)
	} else {
		conf.TaskDebug(taskIde, opt, "", req.URL, vulnRef, desc)
	}
	return false
}

// vulnRefUnknown 无漏洞上下文时的占位（如 404 基线探测）：日志里要能一眼看出"不是某个 POC 打的"。
const vulnRefUnknown = "-"

// scanFilterGateShouldLog 同规则命中日志节流：同一规则每 scanFilterGateLogInterval 最多一条 Info
func scanFilterGateShouldLog(ruleId string) bool {
	scanFilterGateLogMu.Lock()
	defer scanFilterGateLogMu.Unlock()
	now := time.Now()
	if last, ok := scanFilterGateLastLog[ruleId]; ok && now.Sub(last) < scanFilterGateLogInterval {
		return false
	}
	scanFilterGateLastLog[ruleId] = now
	return true
}
