package scanVuln

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// DNSlog 离线检测（ConnectSuccess=false，内网/控制器无法连接反连平台 443/WS）
// ============================================================
// 检测链路（2026-11-18 改造，对齐"每参数独立子域 + 15 秒后批量反查"口径）：
//   1. 批量探针（主信号一，oracle 强证据）：对当前包的**每个注入点**各发一个探针，
//      每个参数生成一个全新的 6 位以上随机子域（`<8位marker>.<根域>`）填进参数值——
//      上层路由会缓存 DNS，解析过的域名不会再到反连服务器查询，所以每个请求都必须
//      用全新域名做缓存穿透。探针发出后登记进内存队列，**15 秒后**异步反查
//      `v<首标签>.<随机nonce>.<根域>` 的 A 记录，应答 10.10.10.2 = 平台见过该标记。
//      反查名里插入每次全新的随机 nonce 标签：很多上游路由/企业 resolver 无视 TTL=0
//      强制最小 TTL 缓存，同一查询名第二次起会命中缓存里的"没见过"应答，oracle
//      永远判否（内网漏检实测根因）；服务端 oracle 只取**首标签**，nonce 不改语义。
//      命中走 3 轮全新域名确认后上报。反查不阻塞扫描主流程；
//      批量检查（每 100 个包 / 任务结束）仍保留作兜底。
//   2. 延时检测（主信号二，与 oracle 任一成立都算证据）：首批探针请求耗时 > 3 秒
//      则疑似，重新实时测无 payload 基线，差值 >= 3 秒判定延时；命中后更换全新域名
//      至少 8 轮，全部保持延时才入候选队列（任务结束后复确认，置信度 30）。
//   3. 跨平台 DNS 查询用 net.Resolver{PreferGo:true}（Win/Linux/macOS 一致，不走系统缓存）。

const (
	dnsLogOfflineDelayThreshold = 3 * time.Second // 延时判定阈值
	dnsLogOfflineMinRounds      = 8               // 延时检测至少轮数（每轮全新域名）
	dnsLogOracleBatchEvery      = 100             // 每扫完 N 个包批量查一次 oracle
	dnsLogOracleSeenIP          = "10.10.10.2"    // oracle check 应答：见过该 marker
	dnsLogOracleNotSeenIP       = "127.0.0.1"     // oracle check 应答：没见过该 marker
	dnsLogOfflineConfidence     = 30              // 仅延时命中上报的置信度
	dnsLogOracleSeenWindow      = 2 * time.Minute // 服务端 marker 记录有效窗口（与 TestSecVulnService 一致）

	// dnsLogOracleQueueCap 待反查队列上限：满了直接丢弃本次（任务结束的批量检查仍会兜底）
	dnsLogOracleQueueCap = 8192
)

// 离线 oracle 延迟反查（2026-11-03 新增；2026-11-18 改造）
//
// 背景：离线（ConnectSuccess=false）时平台命中记录不会经 WS 广播到节点，只能靠
// `v<首标签>.<根域>` 的 A 记录判定（10.10.10.2=平台见过）。此前只在"每 100 个包"
// 批量检查一次，且首轮无延时时整包直接返回——Log4j/SSRF 这类**快速 DNS 回调**
// 根本等不到反查，内网即使存在漏洞也报不出来。
//
// 现在探针发出即登记"15 秒后反查"，且**首批对每个注入点各发一个独立子域探针**
// （每参数全新域名，DNS 缓存穿透）：等待目标完成 DNS 解析（上游路由/解析链路可能
// 很慢，5 秒不够）后逐个反查 oracle，命中即走既有的 3 轮确认 + 上报流程；
// 延时判定保持原样（两者任一成立都算证据）。
//
// 用变量而非常量：单测可调小等待窗口，避免每个用例真等 15 秒。
var (
	// dnsLogOracleWait 探针发出后等待目标完成 DNS 解析、再做 oracle 反查的时间。
	// 2026-11-18 由 5 秒放宽到 15 秒：内网解析链路（目标 resolver → 上游路由 →
	// 反连服务器）耗时不稳定，过早反查会得到"没见过"；用户实测口径为至少 15 秒。
	dnsLogOracleWait = 15 * time.Second
	// dnsLogOracleWorkers 并发反查协程数（同一时刻最多这么多个 DNS 查询在飞）
	dnsLogOracleWorkers = 8
	// confirmDnsLogOracleProbeFn 命中后的确认函数挂载点（单测替换，生产见 confirmDnsLogOracleProbeDeferred）
	confirmDnsLogOracleProbeFn = confirmDnsLogOracleProbeDeferred
)

// dnsLogPacketsScanned 已扫描数据包计数（每 100 触发一次批量 oracle 检查）
var dnsLogPacketsScanned atomic.Int64

// dnsLogBumpPacketCounter 每扫描一个数据包递增，每 100 个包异步触发一次批量 oracle 检查
func dnsLogBumpPacketCounter() {
	n := dnsLogPacketsScanned.Add(1)
	if n%dnsLogOracleBatchEvery == 0 {
		go dnsLogCheckOracleBatch()
	}
}

// extractDnsLogRootFromPlatformUrl 从 GUI 平台 URL 配置提取根域名：从第一个 * 后面开始取。
// 例：http://ak04tm*.dns.secscan.cn → dns.secscan.cn；http://t*.dns.secscan.cn:81/aaa* → dns.secscan.cn
func extractDnsLogRootFromPlatformUrl(platformUrl string) string {
	idx := strings.IndexByte(platformUrl, '*')
	if idx < 0 {
		return ""
	}
	rest := platformUrl[idx+1:]
	rest = strings.TrimLeft(rest, ".")
	var sb strings.Builder
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' {
			sb.WriteByte(c)
		} else {
			break
		}
	}
	return strings.Trim(strings.ToLower(sb.String()), ".-")
}

// platformDnsLogHost 无根域名时的退化域名：取平台 URL 的主机部分（去 scheme/端口/路径）
func platformDnsLogHost(platformUrl string) string {
	u := strings.TrimSpace(platformUrl)
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimPrefix(u, "https://")
	if i := strings.IndexAny(u, "/:"); i >= 0 {
		u = u[:i]
	}
	return strings.TrimSpace(u)
}

// dnslogRootDomainOf 取反连**根域名**（离线 oracle 探测 / 模板 OOB 兜底共用）：
//
//	① DnsLogUrl（平台可达时自动申请的 `<前缀>*.dns.secscan.cn`，最精确）
//	② PlatformUrl（用户自定义平台地址，含 `*` 才能提根域）
//	③ cfg.DnslogRoot（**控制器下发的内置/平台根域**，纯内网唯一可用来源）
//
// 为什么需要 ③（2026-10-08）：前两者都只在"控制器曾成功连上平台"之后才有值。纯内网部署
// （控制器连不上平台 ⇒ 申请不到域名）时 DnsLogUrl/PlatformUrl 全空，此前会直接
// `scan.dnsLog-02 反连域名为空，跳过` —— 整段离线 DNSLog 检测（延时 + oracle）全废。
// 内置根域由控制器启动时写入并随 DnsLogPluginConfig 下发，**不依赖平台连通**。
//
// ③ 只在 ①② 都拿不到根域时生效。若用户实际选的是第三方平台且连地址都没填，探测会落到
// **内置平台**域名上：对第三方平台本就无法做 oracle（该检查通道只在内置平台存在），
// 而落到内置平台既能被记录、也能走 oracle 判定 —— 比"整段跳过检测"更可取。
func dnslogRootDomainOf(cfg conf.DnsLogPluginConfig) string {
	for _, raw := range []string{cfg.DnsLogUrl, cfg.PlatformUrl} {
		if root := extractDnsLogRootFromPlatformUrl(raw); root != "" {
			return root
		}
	}
	return normalizeDnslogRootDomain(cfg.DnslogRoot)
}

// normalizeDnslogRootDomain 归一化控制器下发的根域：去空格/首尾点、转小写；
// 容错地也接受 `<前缀>*.根域` 或 `http://<前缀>*.根域:端口/路径` 形态
// （控制器侧已归一成纯根域，这里只是防御性兜底）。
func normalizeDnslogRootDomain(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.IndexByte(s, '*'); i >= 0 {
		s = strings.TrimLeft(s[i+1:], ".") // <前缀>*.根域 → 根域
	} else {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "http://"), "https://")
		s = strings.TrimLeft(s, ".")
	}
	if i := strings.IndexAny(s, "/:"); i >= 0 { // 去掉端口/路径
		s = s[:i]
	}
	return strings.Trim(s, ".-")
}

// dnslogStarFromRoot 由根域名构造带 `*` 的反连模板（`*.<root>`），供 payload 占位替换。
// 无根域时返回空串（调用方按"未配置"处理）。
func dnslogStarFromRoot(cfg conf.DnsLogPluginConfig) string {
	if root := dnslogRootDomainOf(cfg); root != "" {
		return "*." + root
	}
	return ""
}

// dnsLogLookupIP 跨平台查询域名的 A 记录 IP（Linux/Windows/macOS 一致，PreferGo 不走系统缓存）
func dnsLogLookupIP(domain string) ([]string, error) {
	r := &net.Resolver{PreferGo: true}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return r.LookupHost(ctx, domain)
}

// dnsLogLookupIPFn 解析函数挂载点：默认就是 dnsLogLookupIP。
// 单独留一个变量是为了让单元测试能替换掉真实 DNS 解析——
// 否则"内网 oracle 校验"这条链路的测试会依赖外网 DNS 与真实反连平台，无法在 CI/离线环境跑。
var dnsLogLookupIPFn = dnsLogLookupIP

// freshDnsLogMarker 生成离线探测 marker：保证不以 v 开头（v 为 oracle check 通道保留前缀，
// 服务端把首标签以 v 开头的查询当作 check 处理，探测域名不能落入该通道）
func freshDnsLogMarker(n int) string {
	for {
		s := freshDnsLogRandom(n)
		if !strings.HasPrefix(s, "v") {
			return s
		}
	}
}

// dnsLogOracleSeen 查询 v{marker}.{nonce}.{root} 的应答 IP 是否命中"见过"标记。
//
// 2026-11-18 关键改造（内网漏检根因）：在 marker 与根域之间插入**每次查询全新**的
// 随机 nonce 第二标签。原因：上层路由/企业 resolver 常无视 TTL=0 强制最小 TTL 缓存，
// 同一查询名（v{marker}.{root}）第一次反查得到"没见过"（127.0.0.1）后被缓存，
// 后续轮询/批量兜底全部命中缓存应答——即使平台后来见到了 marker 也永远判否，
// 表现就是"内网根本检测不出来"。反连平台 oracle 只取查询名**首标签**（v{marker}）
// 判定，nonce 标签不改变服务端语义，但每次查询都是全新名字，中间缓存必然失效。
func dnsLogOracleSeen(marker, root string) bool {
	if strings.TrimSpace(marker) == "" || strings.TrimSpace(root) == "" {
		return false
	}
	checkName := "v" + marker + "." + freshDnsLogRandom(6) + "." + root
	ips, err := dnsLogLookupIPFn(checkName)
	if err != nil {
		return false
	}
	for _, ip := range ips {
		if strings.EqualFold(ip, dnsLogOracleSeenIP) {
			return true
		}
	}
	return false
}

// dnsLogFirstLabel 取域名的首标签：平台 oracle 只按**首个标签**登记/查询
// （TestSecVulnService/buildservice/dnslog.go 的 oracleAnswer(first)），
// 因此探针域名为 `foo.<marker>.<root>` 时 oracle 标记是 `foo` 而不是 marker。
func dnsLogFirstLabel(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))
	if domain == "" {
		return ""
	}
	if i := strings.IndexByte(domain, '.'); i >= 0 {
		return domain[:i]
	}
	return domain
}

// ============================================================
// 离线 oracle 延迟反查队列（每探针 15 秒后检查一次）
// ============================================================

// dnsLogOracleTask 一条待反查任务：
//   - ProbeMarker  用于回溯最近 500 条探测记录（确认/上报用）
//   - OracleMarker 探针域名的**首标签**（平台按首标签记录 marker）
//   - DueAt        到期时间（探针发出 + dnsLogOracleWait）
type dnsLogOracleTask struct {
	ProbeMarker  string
	OracleMarker string
	Root         string
	DueAt        time.Time
}

var (
	dnsLogOracleOnce sync.Once
	dnsLogOracleCh   = make(chan dnsLogOracleTask, dnsLogOracleQueueCap)
)

// dnsLogScheduleOracleCheck 登记一次延迟 oracle 反查（非阻塞）。
//
// 队列满时静默丢弃：任务结束时的 dnsLogCheckOracleBatch 仍会扫最近 500 条兜底，
// 不能因为一次反查排队失败就拖慢/阻断扫描主流程。
func dnsLogScheduleOracleCheck(probeMarker, oracleMarker, root string) {
	probeMarker = strings.TrimSpace(probeMarker)
	oracleMarker = strings.TrimSpace(oracleMarker)
	root = strings.TrimSpace(root)
	if probeMarker == "" || oracleMarker == "" || root == "" {
		return
	}
	dnsLogOracleOnce.Do(func() {
		for i := 0; i < dnsLogOracleWorkers; i++ {
			go dnsLogOracleWorker()
		}
	})
	task := dnsLogOracleTask{
		ProbeMarker:  probeMarker,
		OracleMarker: oracleMarker,
		Root:         root,
		DueAt:        time.Now().Add(dnsLogOracleWait),
	}
	select {
	case dnsLogOracleCh <- task:
	default:
	}
}

// dnsLogOracleWorker 反查工作协程：等到到期时间后查一次 oracle
func dnsLogOracleWorker() {
	for task := range dnsLogOracleCh {
		if d := time.Until(task.DueAt); d > 0 {
			time.Sleep(d)
		}
		dnsLogRunOracleCheck(task)
	}
}

// dnsLogRunOracleCheck 执行一次反查：命中则抢占确认权并异步跑 3 轮确认 + 上报。
// 未命中**不**标记 Checked：目标可能异步/延迟发起 DNS 查询，留给任务结束前的批量
// oracle 检查（listUncheckedDnsLogProbes）在 2 分钟窗口内再兜底查一次。
func dnsLogRunOracleCheck(task dnsLogOracleTask) {
	rec := findDnsLogProbeByMarker(task.ProbeMarker)
	if rec == nil || rec.Reported || rec.ConfirmStarted {
		return
	}
	seen := dnsLogOracleSeen(task.OracleMarker, task.Root)
	if !seen {
		return
	}
	markDnsLogProbeChecked(task.ProbeMarker, true)
	if !tryStartDnsLogConfirm(task.ProbeMarker) {
		return
	}
	//离线oracle反查命中(标记[%s])，执行3轮确认
	conf.TaskInfo(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-19"}, "",
		task.OracleMarker)
	go confirmDnsLogOracleProbeFn(rec)
}

// dnsLogScheduleProbeOracle 探针发出后登记 15 秒反查：
// 从探针实际域名取首标签，兼容 payload 里带前缀的写法（如 `foo.TestSecScan`）。
func dnsLogScheduleProbeOracle(probeMarker, starTpl, root string) {
	if strings.TrimSpace(root) == "" {
		return
	}
	domain := buildDnsLogDomain(starTpl, probeMarker)
	dnsLogScheduleOracleCheck(probeMarker, dnsLogFirstLabel(domain), root)
}

// listUncheckedDnsLogProbes 列出最近 500 条中未做 oracle 检查的初始探测。
// 只返回"已经过了 dnsLogOracleWait 等待窗口"的探针：刚发出的探针目标可能尚未完成
// DNS 解析，提前反查会得到"没见过"并误标 Checked——延迟反查队列会负责它们。
func listUncheckedDnsLogProbes() []*DnsLogProbeRecord {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	var out []*DnsLogProbeRecord
	now := time.Now()
	for i := range dnsLogProbeStore.items {
		rec := &dnsLogProbeStore.items[i]
		if rec.Phase != dnsLogPhaseProbe || rec.Checked || rec.Reported {
			continue
		}
		if now.Sub(rec.ReqAt) < dnsLogOracleWait {
			continue
		}
		cp := *rec
		cp.ParamPath = append([]string{}, rec.ParamPath...)
		if rec.FlowSnap != nil {
			fs := *rec.FlowSnap
			cp.FlowSnap = &fs
		}
		out = append(out, &cp)
	}
	return out
}

// markDnsLogProbeChecked 标记探测已做 oracle 检查，并记录命中结果
func markDnsLogProbeChecked(marker string, seen bool) {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			dnsLogProbeStore.items[i].Checked = true
			if seen {
				dnsLogProbeStore.items[i].Hit = true
			}
			return
		}
	}
}

// markDnsLogProbeDelayHit 标记探测为离线延时命中（候选，待任务结束复确认）
func markDnsLogProbeDelayHit(marker string) {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			dnsLogProbeStore.items[i].DelayHit = true
			return
		}
	}
}

// ============================================================
// 离线延时候选队列（任务维度），任务扫描结束后统一复确认
// ============================================================
var offlineDelayCandidates = struct {
	sync.Mutex
	items map[string][]*DnsLogProbeRecord
}{items: make(map[string][]*DnsLogProbeRecord)}

func queueOfflineDelayCandidate(rec *DnsLogProbeRecord) {
	if rec == nil {
		return
	}
	offlineDelayCandidates.Lock()
	defer offlineDelayCandidates.Unlock()
	offlineDelayCandidates.items[rec.TaskIde] = append(offlineDelayCandidates.items[rec.TaskIde], rec)
}

func takeOfflineDelayCandidates(taskIde string) []*DnsLogProbeRecord {
	offlineDelayCandidates.Lock()
	defer offlineDelayCandidates.Unlock()
	recs := offlineDelayCandidates.items[taskIde]
	delete(offlineDelayCandidates.items, taskIde)
	return recs
}

// ============================================================
// 离线延时检测（每包）
// ============================================================

// dnsLogScanOffline 离线（ConnectSuccess=false）DNSlog 检测入口：
// 延时命中后登记候选队列，不立即上报；oracle 强证据由批量检查负责。
func (s *Scanner) dnsLogScanOffline() (int64, bool) {
	cfg := s.currentDnsLogConfig()
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-04"}, "",
			s.baseURL)
		return s.privReqNum, false
	}

	// 根域名：DnsLogUrl → PlatformUrl → 控制器下发的内置根域（纯内网唯一可用来源）
	root := dnslogRootDomainOf(cfg)
	probeBase := root
	if probeBase == "" {
		probeBase = platformDnsLogHost(cfg.PlatformUrl)
	}
	if probeBase == "" {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-02"}, "")
		return s.privReqNum, false
	}

	// 构造带 * 模板：TestSecScan → *.{probeBase}，每轮把 * 替换为全新 marker。
	// ping/icmp 类载荷改走 ICMP 通道（ICMP 根域被平台服务时），见 dnslogIcmp.go。
	starTpl := ""
	for _, raw := range cfg.Payloads {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		tpl := strings.ReplaceAll(raw, "TestSecScan", dnslogHostForPayload(raw, "*."+probeBase, cfg))
		if strings.Contains(tpl, "*") {
			starTpl = tpl
			break
		}
	}
	if starTpl == "" {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-05"}, "",
			strings.Join(cfg.Payloads, ","))
		return s.privReqNum, false
	}

	// 先用被动流量记时（数据包捕获自带的耗时）作初始基线
	passiveBase := time.Duration(0)
	if s.opt.Flow != nil && s.opt.Flow.ElapsedMs > 0 {
		passiveBase = time.Duration(s.opt.Flow.ElapsedMs) * time.Millisecond
	}

	// ── 第一批：批量探针（2026-11-18 改造）──────────────────────────────────
	// 对**每个注入点**各发一个探针，每个参数生成一个全新的 8 位随机子域填进参数值
	// （上层路由会缓存 DNS，解析过的域名不会再到反连服务器查询，每个请求必须全新
	// 域名做缓存穿透）。全部登记进内存队列，15 秒后异步批量反查 oracle——
	// 不阻塞扫描主流程；延时判定与反查互相独立，任一成立都算证据。
	var firstElapsed time.Duration
	// 首批探针 marker（验证模式同步 oracle 判定用）
	firstBatchMarkers := make([]string, 0, len(targets))
	for i, t := range targets {
		if s.isClosed.Load() {
			break
		}
		marker := freshDnsLogMarker(8)
		finalPayload := strings.ReplaceAll(starTpl, "*", marker)
		req := s.buildInjectedReq(baseReq, t, finalPayload)
		// 登记最近 500 条存储（供批量 oracle 检查；保存带 * 模板与数据包快照）
		s.newDnsLogScanProbe(marker, starTpl, finalPayload, t, req.URL)
		firstBatchMarkers = append(firstBatchMarkers, marker)
		_, elapsed := s.sqliRequest(req)
		// 每个探针发出后都登记"15 秒后 oracle 反查"——不再依赖"先有延时"才检查：
		// Log4j/SSRF 这类快速 DNS 回调的响应耗时与正常请求无异，延时判定必然判否。
		// 验证模式（GUI 测试验证）不登记异步反查：found 由下方同步判定返回，
		// 异步链路在验证结束后才命中会绕过 SilentReport 静默闸门（见 reportDnsLogOffline）。
		if !s.verifyMode {
			dnsLogScheduleProbeOracle(marker, starTpl, root)
		}
		if i == 0 {
			firstElapsed = elapsed
		}
	}

	// ── 验证模式（VerifyVuln / GUI 测试验证）：同步等 oracle，否则验证瞬间判"未命中"────
	// VerifyVuln 同步消费 Run() 返回的 found；离线 oracle 命中原本是异步链路
	// （15 秒反查 → 3 轮确认 → 上报），同步返回恒 false ⇒ 内网 GUI 测试验证
	// 永远检测不出 vuln-000008。验证模式在本函数内完成"等窗口→反查→确认"。
	if s.verifyMode {
		return s.privReqNum, s.verifyOfflineDnsLogSync(firstBatchMarkers, root)
	}

	// ── 延时判定（用首批首个探针的耗时）────────────────────────────────────
	// 探针请求小于 3 秒（且与被动基线差不足 3 秒）→ 无延时，无需 8 轮复验；
	// 批量 oracle 反查已在队列里，返回等异步结果即可。
	if firstElapsed < dnsLogOfflineDelayThreshold &&
		(passiveBase <= 0 || firstElapsed-passiveBase < dnsLogOfflineDelayThreshold) {
		return s.privReqNum, false
	}
	// 疑似延时：重新实时记时（发一次无 payload 基线请求）
	var realBase time.Duration
	if baseReq2 := s.buildBaseRequest(); baseReq2 != nil {
		_, realBase = s.sqliRequest(baseReq2)
	}
	if firstElapsed-realBase < dnsLogOfflineDelayThreshold {
		return s.privReqNum, false
	}

	// ── 8 轮延时复验（每轮全新域名，轮换注入点；全部保持延时才入候选）──────
	var firstRec *DnsLogProbeRecord
	delayRounds := 0
	for round := 1; round <= dnsLogOfflineMinRounds; round++ {
		if s.isClosed.Load() {
			break
		}
		marker := freshDnsLogMarker(8)
		finalPayload := strings.ReplaceAll(starTpl, "*", marker)
		t := targets[(round-1)%len(targets)]
		req := s.buildInjectedReq(baseReq, t, finalPayload)
		s.newDnsLogScanProbe(marker, starTpl, finalPayload, t, req.URL)
		_, elapsed := s.sqliRequest(req)
		dnsLogScheduleProbeOracle(marker, starTpl, root)

		if elapsed-realBase < dnsLogOfflineDelayThreshold {
			// 某一轮延时不成立 → 不算命中
			return s.privReqNum, false
		}

		delayRounds++
		if firstRec == nil {
			firstRec = findDnsLogProbeByMarker(marker)
		}
	}

	// 至少 8 轮全部保持延时 → 命中，登记候选（不立即上报）
	if delayRounds >= dnsLogOfflineMinRounds && firstRec != nil {
		markDnsLogProbeDelayHit(firstRec.Marker)
		queueOfflineDelayCandidate(firstRec)
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-14"}, "",
			s.baseURL, firstRec.Marker)
	}
	return s.privReqNum, false
}

// ============================================================
// 批量 oracle 检查（每 100 个包触发）
// ============================================================

// dnsLogCheckOracleBatch 对最近 500 条已发出满 15 秒、未检查的探测批量 dig
// `v<探针域名首标签>.{root}`：应答 10.10.10.2 = 服务端见过该标记 → 异步 3 轮 oracle 确认后上报。
// 主判定是每个探针发出 15 秒后的延迟反查（dnsLogScheduleOracleCheck）；本函数是兜底。
func dnsLogCheckOracleBatch() {
	cfg := currentDnsLogConfigGlobal()
	if cfg.ConnectSuccess {
		return // 在线模式走 WS 命中推送，无需 oracle
	}
	root := dnslogRootDomainOf(cfg)
	if root == "" {
		return // 无根域：oracle 不可用
	}
	recs := listUncheckedDnsLogProbes()
	if len(recs) == 0 {
		return
	}
	hitCount := 0
	for _, rec := range recs {
		// 平台按探针域名的**首标签**记录 marker（payload 带前缀时首标签不是 rec.Marker）
		seen := dnsLogOracleSeen(dnsLogFirstLabel(rec.DnsLogDomain), root)
		markDnsLogProbeChecked(rec.Marker, seen)
		if seen && !rec.Reported && tryStartDnsLogConfirm(rec.Marker) {
			hitCount++
			go confirmDnsLogOracleProbeDeferred(rec)
		}
	}
	if hitCount > 0 {
		conf.TaskInfo(recs[0].TaskIde, conf.LogOption{TargetUUID: recs[0].TargetUUID, LangKey: "scan.dnsLog-15"}, "",
			len(recs), hitCount)
	}
}

// confirmDnsLogOracleProbeDeferred 批量检查命中的 3 轮 oracle 确认（异步）
func confirmDnsLogOracleProbeDeferred(rec *DnsLogProbeRecord) {
	ok := false
	defer func() {
		finishDnsLogConfirm(rec.Marker, ok)
	}()
	scanner, err := newScannerFromDnsLogRecord(rec)
	if err != nil {
		conf.TaskError(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-12"}, "",
			rec.Marker, err)
		return
	}
	defer scanner.Close()
	if scanner.confirmDnsLogOracle(rec) {
		scanner.reportDnsLogOffline(rec, 0) // 0 = 用模板默认置信度
		ok = true
		conf.TaskInfo(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-16"}, "",
			rec.Marker)
	}
}

// confirmDnsLogOracle 3 轮 oracle 确认：每轮全新域名，反查 v{首标签}.{root} 全部"见过"才认定。
// 首标签从确认轮实际域名提取：payload 若写成 `foo.TestSecScan`，平台记录的是 `foo`。
func (s *Scanner) confirmDnsLogOracle(rec *DnsLogProbeRecord) bool {
	root := dnslogRootDomainOf(s.currentDnsLogConfig())
	if root == "" {
		return false
	}
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return false
	}
	for round := 1; round <= s.dnsLogConfirmRoundsFor(); round++ {
		if s.isClosed.Load() {
			return false
		}
		fresh := freshDnsLogMarker(8)
		confirmPayload := strings.ReplaceAll(rec.StarTemplate, "*", fresh)
		target := &sqliTarget{ParamType: rec.ParamType, ParamPath: rec.ParamPath}
		req := s.buildInjectedReq(baseReq, target, confirmPayload)
		s.sqliRequest(req)
		oracleMarker := dnsLogFirstLabel(buildDnsLogDomain(rec.StarTemplate, fresh))
		if !s.waitDnsLogOracleSeen(oracleMarker, root, dnsLogOracleWait) {
			return false
		}
	}
	return true
}

// waitDnsLogOracleSeen 轮询 v{marker}.{root} 直到"见过"或超时
func (s *Scanner) waitDnsLogOracleSeen(marker, root string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if dnsLogOracleSeen(marker, root) {
			return true
		}
		if s.isClosed.Load() {
			return false
		}
		select {
		case <-time.After(dnsLogPollInterval):
		case <-s.ctx.Done():
			return false
		}
	}
	return dnsLogOracleSeen(marker, root)
}

// ============================================================
// 验证模式（VerifyVuln / GUI 测试验证）：离线 oracle 同步判定
// ============================================================

// verifyOfflineDnsLogSync 验证模式（VerifyMode）下的离线 DNSLog 同步判定。
//
// 为什么需要：VerifyVuln（GUI 测试验证/重新验证）同步消费 Run() 返回的 found，
// 而任务扫描链路的离线 oracle 命中是异步的（探针发出 15 秒后反查 → 3 轮确认 → 上报），
// 同步返回恒 false ⇒ 内网（ConnectSuccess=false）GUI 测试验证永远判"未命中/已修复"。
//
// 流程（2026-11-19，用户口径：POC 发送完成之后至少 15 秒才检测 v 通道解析结果）：
//  1. 先静默等 dnsLogOracleWait（15 秒）——POC 已发送完成，整条 DNS 回调链路
//     （目标 resolver → 上游路由 → 反连服务器）需要这个窗口；
//  2. 之后每 dnsLogPollInterval 轮询反查每个探针的 `v{首标签}.{nonce}.{root}`，
//     任一应答 10.10.10.2（平台见过该 marker）→ 同步跑确认轮
//     （dnsLogConfirmRoundsFor，验证模式 5 轮、每轮全新域名）；
//  3. 确认全部命中 → 返回 true（found=true 由 runPrivilegeVulnScan 走 onVulnFound，
//     验证模式（SilentReport）下自动存 lastFoundDetail 供验证结果回传数据包）。
//  4. 总等待上限 dnsLogOracleWait+30 秒：探针域名解析链路异常慢也不无限死等。
//
// 早期反查得到"没见过"不会污染后续判定：反查名带每次全新的随机 nonce 标签
// （dnsLogOracleSeen），上游路由/企业 resolver 对旧应答的缓存无法命中新名字。
func (s *Scanner) verifyOfflineDnsLogSync(markers []string, root string) bool {
	if root == "" || len(markers) == 0 {
		return false
	}
	// 判定结束把本批探针全部标记"已检查"：防止任务结束的批量 oracle 兜底
	// 对未命中探针再跑异步确认——验证流量不该再进任务上报链路（SilentReport 语义）。
	defer func() {
		for _, m := range markers {
			markDnsLogProbeChecked(m, false)
		}
	}()
	// 先等满 15 秒窗口（POC 发送完成之后的口径），再开始轮询
	select {
	case <-time.After(dnsLogOracleWait):
	case <-s.ctx.Done():
		return false
	}
	if s.isClosed.Load() {
		return false
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		if s.isClosed.Load() {
			return false
		}
		for _, m := range markers {
			rec := findDnsLogProbeByMarker(m)
			if rec == nil || rec.Reported || rec.ConfirmStarted {
				continue
			}
			if !dnsLogOracleSeen(dnsLogFirstLabel(rec.DnsLogDomain), root) {
				continue
			}
			// oracle 强证据成立：同步确认轮（验证模式 5 轮、每轮全新域名重新触发回连）
			markDnsLogProbeChecked(m, true)
			if !tryStartDnsLogConfirm(m) {
				continue
			}
			ok := s.confirmDnsLogOracle(rec)
			finishDnsLogConfirm(m, ok)
			if ok {
				conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-16"}, "",
					rec.Marker)
				return true
			}
			// 任一探针"见过"但确认轮失败：同一注入点的证据等价，不再轮询其它探针
			return false
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-time.After(dnsLogPollInterval):
		case <-s.ctx.Done():
			return false
		}
	}
}

// ============================================================
// 任务结束复确认（仅延时命中 → 置信度 30）
// ============================================================

// ReconfirmOfflineDnsLogCandidates 任务扫描结束后对"仅延时命中"候选再确认一遍，
// 确认存在才上报（置信度 30）。
func ReconfirmOfflineDnsLogCandidates(taskIde string) {
	recs := takeOfflineDelayCandidates(taskIde)
	if len(recs) == 0 {
		return
	}
	for _, rec := range recs {
		if rec == nil || rec.Reported || !tryStartDnsLogConfirm(rec.Marker) {
			continue
		}
		ok := confirmOfflineDelayProbe(rec)
		finishDnsLogConfirm(rec.Marker, ok)
	}
}

// confirmOfflineDelayProbe 单个候选的离线复确认 + 上报（置信度 30）
func confirmOfflineDelayProbe(rec *DnsLogProbeRecord) bool {
	scanner, err := newScannerFromDnsLogRecord(rec)
	if err != nil {
		conf.TaskError(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-12"}, "",
			rec.Marker, err)
		return false
	}
	defer scanner.Close()
	if scanner.confirmOfflineDelayOnce(rec) {
		scanner.reportDnsLogOffline(rec, dnsLogOfflineConfidence)
		conf.TaskInfo(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-17"}, "",
			rec.Marker)
		return true
	}
	return false
}

// confirmOfflineDelayOnce 离线复确认：实时无 payload 基线 + 新域名探测，差值 >= 3 秒判定成立
func (s *Scanner) confirmOfflineDelayOnce(rec *DnsLogProbeRecord) bool {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return false
	}
	target := &sqliTarget{ParamType: rec.ParamType, ParamPath: rec.ParamPath}
	_, baseElapsed := s.sqliRequest(baseReq)
	fresh := freshDnsLogMarker(8)
	confirmPayload := strings.ReplaceAll(rec.StarTemplate, "*", fresh)
	req := s.buildInjectedReq(baseReq, target, confirmPayload)
	_, probeElapsed := s.sqliRequest(req)
	if probeElapsed < dnsLogOfflineDelayThreshold {
		return false
	}
	return probeElapsed-baseElapsed >= dnsLogOfflineDelayThreshold
}

// ============================================================
// 公共辅助
// ============================================================

// currentDnsLogConfigGlobal 读取全局 DnsLogPluginConfig（LTask 锁保护）
func currentDnsLogConfigGlobal() conf.DnsLogPluginConfig {
	conf.LTask.Lock()
	defer conf.LTask.Unlock()
	return conf.GConf.POC.DnsLogPluginConfig
}

// newScannerFromDnsLogRecord 从探测记录重建 Scanner（离线确认/批量检查复用）
func newScannerFromDnsLogRecord(rec *DnsLogProbeRecord) (*Scanner, error) {
	if rec == nil || rec.FlowSnap == nil {
		return nil, fmt.Errorf("探测记录缺少数据包快照")
	}
	form, ok := currentDnsLogVulnForm(rec.VulnIde)
	if !ok {
		return nil, fmt.Errorf("漏洞模板[%s]不存在", rec.VulnIde)
	}
	flow := rec.FlowSnap.ToFlow()
	hookRules := &conf.HookRules{Rules: make([]conf.HookList, 0)}
	return NewScanner(ScannerOption{
		VulnForm:         &form,
		Flow:             &flow,
		HookRules:        hookRules,
		TaskIde:          rec.TaskIde,
		UUID:             rec.TargetUUID,
		Proxy:            rec.Proxy,
		Timeout:          rec.Timeout,
		MaxResponseSize:  20 * 1024 * 1024,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
	})
}

// reportDnsLogOffline 上报离线 DNSlog 漏洞；confidence>0 时覆盖置信度（仅延时命中=30）
func (s *Scanner) reportDnsLogOffline(rec *DnsLogProbeRecord, confidence int) {
	// 静默模式（验证 SilentReport）防线（2026-11-19）：批量兜底/延迟反查等异步链路
	// 可能在验证结论已回传之后才命中——绝不能绕过静默闸门给控制器发 SaveScanVuln
	//（否则 GUI 验证判"未命中"、结果库却多出漏洞条目，两边矛盾）。仅存明细供读取。
	if s.opt.SilentReport {
		if detail := s.buildVulnDetail(); detail != nil {
			s.lastFoundDetail = detail
		}
		return
	}
	detail := s.buildVulnDetail()
	if detail == nil {
		return
	}
	if confidence > 0 {
		detail.Confidence = confidence
		detail.IssueDescription = "【离线DNSlog检测-仅延时命中，置信度低】" + detail.IssueDescription

		//2026-09-25：任务级 404 基线误报闸门——仅对"仅延时命中"的低置信度猜测比对：
		//真实回连命中的证据是 DNS 回连本身（与响应页无关），套页面相似度会错杀真实 OOB 漏洞；
		//而"仅延时命中"本就是易误报的猜测，响应页与 404 基线高度相似时放弃上报。
		if body := s.lastResponseBody(); len(body) > 0 {
			if sim, hasBaseline, suppress := suppressByTaskBaselines(s.opt.TaskIde, s.baseHost, body); hasBaseline && suppress {
				//漏洞[%s]响应页与任务404基线相似度[%.2f]超过阈值[%.2f],判定误报不上报 URL[%s]
				conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.FpFilter-03"}, "",
					detail.VulnName, sim, fpBaselineSimilarity, detail.URL)
				return
			}
		}
	}
	err := conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	if err != nil {
		conf.TaskError(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-18"}, "",
			rec.DnsLogDomain, err)
	}
}
