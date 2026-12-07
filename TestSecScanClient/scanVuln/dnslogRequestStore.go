package scanVuln

import (
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// DNSLog 探测请求存储（最近 500 条）与命中查询
// ============================================================
// 背景：
//   - DNSLog 命中到达服务端通常有 3~5 秒延迟，控制器把命中记录（Hits）广播给
//     扫描节点时，节点需要能回溯"最近发过哪些 DNSlog 请求"来关联命中；
//   - 存储上限 500 条，新记录插入头部，超限淘汰最旧；
//   - 每条记录同时保存【构造前带 * 的模板】与【构造后的完整内容】：
//     DNSlog 有特性：刚访问过的域名会直接走本地路由表/DNS 缓存解析，
//     再次请求同一域名时反连平台收不到查询，因此确认阶段必须用新域名重发，
//     此时需要"带 * 模板"来生成全新域名。

const (
	dnsLogProbeStoreCap = 500  // 最近探测请求存储上限
	dnsLogSeenHitCap    = 2000 // 已处理命中记录指纹去重上限
)

// 探测阶段标识
const (
	dnsLogPhaseProbe   = "probe"   // 初始探测（收到命中后触发 3 轮确认）
	dnsLogPhaseConfirm = "confirm" // 确认轮（自身命中不再触发二次确认）
)

// DnsLogProbeRecord 一条已发出的 DNSlog 探测请求记录
type DnsLogProbeRecord struct {
	ID           string    // 探测唯一 ID（newDnsLogProbe 返回值）
	Marker       string    // 关联标记：{任务尾3字符}x{请求序号}y{注入点序号}，确认轮为随机串
	StarTemplate string    // 构造前带 * 的模板（TestSecScan 已替换为反连域名，* 未替换）
	Constructed  string    // 构造后的完整 Payload（* 已替换为标记）
	DnsLogDomain string    // 构造后的反连域名（命中匹配用）
	TaskIde      string    // 所属任务
	TargetURL    string    // 实际请求 URL
	ParamType    string    // query / form / json / formjson
	ParamPath    []string  // 注入参数路径
	ReqAt        time.Time // 发送时间
	Hit          bool      // 是否已观察到命中

	// ---- 延迟确认（控制器转发命中记录后异步 3 轮确认）----
	Phase          string          // probe=初始探测 confirm=确认轮
	FlowSnap       *DnsLogFlowSnap // 原始数据包快照（重建请求用）
	VulnIde        string          // 触发探测的漏洞模板 ID（延迟确认时现查模板，支持用户自定义 DNSlog 模板）
	TargetUUID     string          // 目标/来源 UUID
	Proxy          string          // 任务代理
	Timeout        int             // 请求超时（秒）
	ConfirmStarted bool            // 确认是否已启动（CAS 防并发重复确认）
	Reported       bool            // 是否已确认并上报
	Checked        bool            // 离线 oracle 反查是否已完成（探针发出 5 秒后逐条查 v{首标签}）
	DelayHit       bool            // 离线延时检测是否命中（8 轮延时成立，待任务结束复确认）
}

// DnsLogFlowSnap 延迟确认所需的最小数据包快照
type DnsLogFlowSnap struct {
	URL               string
	Method            string
	Domain            string
	TLS               string
	IdeTraffic        string
	RequestHeadersRaw []byte
	RequestBody       []byte
	RequestAt         int64
}

// ToFlow 还原为 HttpCapturedFlow（供 NewScanner / buildBaseRequest 使用）
func (f *DnsLogFlowSnap) ToFlow() conf.HttpCapturedFlow {
	if f == nil {
		return conf.HttpCapturedFlow{}
	}
	return conf.HttpCapturedFlow{
		URL:               f.URL,
		Method:            f.Method,
		Domain:            f.Domain,
		TLS:               f.TLS,
		IdeTraffic:        f.IdeTraffic,
		RequestHeadersRaw: f.RequestHeadersRaw,
		RequestBody:       f.RequestBody,
		RequestAt:         f.RequestAt,
	}
}

// dnsLogProbeStore 全局最近探测存储（线程安全）
var dnsLogProbeStore = struct {
	sync.Mutex
	items []DnsLogProbeRecord
}{}

// storeDnsLogProbe 登记一条探测记录，返回其 ID
func storeDnsLogProbe(rec DnsLogProbeRecord) string {
	if rec.ID == "" {
		rec.ID = conf.UUID("dnslog-")
	}
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	dnsLogProbeStore.items = append([]DnsLogProbeRecord{rec}, dnsLogProbeStore.items...)
	if len(dnsLogProbeStore.items) > dnsLogProbeStoreCap {
		dnsLogProbeStore.items = dnsLogProbeStore.items[:dnsLogProbeStoreCap]
	}
	return rec.ID
}

// newDnsLogProbe 探测构造函数：登记一条 DNSlog 探测并返回唯一 ID。
// 同时保留构造前带 * 的模板与构造后的完整内容，供命中回溯与确认重发使用。
func newDnsLogProbe(marker, starTemplate, constructed, taskIde, targetURL, paramType string, paramPath []string) string {
	rec := DnsLogProbeRecord{
		Marker:       marker,
		StarTemplate: starTemplate,
		Constructed:  constructed,
		DnsLogDomain: buildDnsLogDomain(starTemplate, marker),
		TaskIde:      taskIde,
		TargetURL:    targetURL,
		ParamType:    paramType,
		ParamPath:    append([]string{}, paramPath...),
		ReqAt:        time.Now(),
		Phase:        dnsLogPhaseConfirm, // 简单构造函数用于确认轮（命中不再次触发确认）
	}
	return storeDnsLogProbe(rec)
}

// findDnsLogProbeByMarker 按关联标记查询最近探测记录
func findDnsLogProbeByMarker(marker string) *DnsLogProbeRecord {
	if strings.TrimSpace(marker) == "" {
		return nil
	}
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			cp := dnsLogProbeStore.items[i]
			cp.ParamPath = append([]string{}, dnsLogProbeStore.items[i].ParamPath...)
			if dnsLogProbeStore.items[i].FlowSnap != nil {
				fs := *dnsLogProbeStore.items[i].FlowSnap
				cp.FlowSnap = &fs
			}
			return &cp
		}
	}
	return nil
}

// findDnsLogProbeByID 按 ID 查询最近探测记录
func findDnsLogProbeByID(id string) *DnsLogProbeRecord {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].ID == id {
			cp := dnsLogProbeStore.items[i]
			cp.ParamPath = append([]string{}, dnsLogProbeStore.items[i].ParamPath...)
			if dnsLogProbeStore.items[i].FlowSnap != nil {
				fs := *dnsLogProbeStore.items[i].FlowSnap
				cp.FlowSnap = &fs
			}
			return &cp
		}
	}
	return nil
}

// dnsLogProbeStoreLen 当前存储条数（测试用）
func dnsLogProbeStoreLen() int {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	return len(dnsLogProbeStore.items)
}

// markDnsLogProbeHit 将指定标记的探测标记为已命中
func markDnsLogProbeHit(marker string) {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			dnsLogProbeStore.items[i].Hit = true
			return
		}
	}
}

// matchDnsLogProbeByHit 拿一条命中记录（dnslog/icmp/tcp/udp）去最近 500 条探测中
// 回溯"是哪个包发的"：命中条件为 QName 或 Payload 包含该探测的标记。
// 返回最新匹配的初始探测记录；未匹配返回 nil。
func matchDnsLogProbeByHit(hit conf.DnsLogHit) *DnsLogProbeRecord {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		rec := &dnsLogProbeStore.items[i]
		if rec.Marker == "" {
			continue
		}
		if strings.Contains(hit.QName, rec.Marker) || strings.Contains(hit.Payload, rec.Marker) {
			cp := *rec
			cp.ParamPath = append([]string{}, rec.ParamPath...)
			if rec.FlowSnap != nil {
				fs := *rec.FlowSnap
				cp.FlowSnap = &fs
			}
			return &cp
		}
	}
	return nil
}

// tryStartDnsLogConfirm CAS 抢占确认权：已上报或已开始确认的探测返回 false
func tryStartDnsLogConfirm(marker string) bool {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			if dnsLogProbeStore.items[i].Reported || dnsLogProbeStore.items[i].ConfirmStarted {
				return false
			}
			dnsLogProbeStore.items[i].ConfirmStarted = true
			return true
		}
	}
	return false
}

// finishDnsLogConfirm 结束确认：ok=true 标记已上报，否则释放确认权供重试
func finishDnsLogConfirm(marker string, ok bool) {
	dnsLogProbeStore.Lock()
	defer dnsLogProbeStore.Unlock()
	for i := range dnsLogProbeStore.items {
		if dnsLogProbeStore.items[i].Marker == marker {
			dnsLogProbeStore.items[i].ConfirmStarted = false
			if ok {
				dnsLogProbeStore.items[i].Reported = true
				dnsLogProbeStore.items[i].Hit = true
			}
			return
		}
	}
}

// dnsLogSeenHits 已处理过的命中记录指纹（去重，防止同一命中重复触发确认）
var dnsLogSeenHits = struct {
	sync.Mutex
	items []string
}{}

// dnsLogHitFingerprint 命中记录指纹
func dnsLogHitFingerprint(h conf.DnsLogHit) string {
	return strings.Join([]string{
		h.Kind, h.SourceIP, h.QName, h.Payload, strconv.Itoa(h.Port), h.CreatedAt,
	}, "|")
}

// markSeenDnsLogHit 记录已处理指纹；首次返回 true，重复返回 false
func markSeenDnsLogHit(fp string) bool {
	dnsLogSeenHits.Lock()
	defer dnsLogSeenHits.Unlock()
	for _, s := range dnsLogSeenHits.items {
		if s == fp {
			return false
		}
	}
	dnsLogSeenHits.items = append([]string{fp}, dnsLogSeenHits.items...)
	if len(dnsLogSeenHits.items) > dnsLogSeenHitCap {
		dnsLogSeenHits.items = dnsLogSeenHits.items[:dnsLogSeenHitCap]
	}
	return true
}

// queryDnsLogHit 按标记查询全局 DnsLogPluginConfig.Hits 是否存在命中。
// Hits 由控制器实时广播到扫描节点，命中条件：QName 或 Payload 包含标记。
func queryDnsLogHit(marker string) bool {
	if strings.TrimSpace(marker) == "" {
		return false
	}
	conf.LTask.Lock()
	hits := conf.GConf.POC.DnsLogPluginConfig.Hits
	conf.LTask.Unlock()
	for _, h := range hits {
		if strings.Contains(h.QName, marker) || strings.Contains(h.Payload, marker) {
			return true
		}
	}
	return false
}

// queryDnsLogHitByID 按探测 ID 查询全局 DnsLogPluginConfig.Hits 是否存在命中：
// 先由 ID 找到最近探测记录，再按记录中的标记匹配命中。
func queryDnsLogHitByID(id string) bool {
	rec := findDnsLogProbeByID(id)
	if rec == nil {
		return false
	}
	return queryDnsLogHit(rec.Marker)
}

// ProcessIncomingDnsLogHits 扫描节点收到控制器转发的命中记录时调用：
//   - 控制器经 WebSocket 从 TestSecVulnService 收到 dnslog/icmp/tcp/udp 记录，
//     更新全局 DnsLogPluginConfig.Hits 后广播给全部扫描节点（SaveDnsLogPluginConfig）；
//   - 本函数拿"新到达"的记录去最近 500 条探测存储中回溯是哪个包发的；
//   - 回溯命中后异步执行 3 轮确认（每轮新随机域名），全部命中才上报漏洞。
//
// newHits / oldHits 分别为本次广播与上次广播的命中列表，用于过滤重复记录。
func ProcessIncomingDnsLogHits(newHits, oldHits []conf.DnsLogHit) {
	oldSet := make(map[string]bool, len(oldHits))
	for _, h := range oldHits {
		oldSet[dnsLogHitFingerprint(h)] = true
	}
	for _, h := range newHits {
		fp := dnsLogHitFingerprint(h)
		if oldSet[fp] {
			continue
		}
		if !markSeenDnsLogHit(fp) {
			continue
		}
		rec := matchDnsLogProbeByHit(h)
		if rec == nil || rec.Phase != dnsLogPhaseProbe {
			continue
		}
		if rec.Reported || !tryStartDnsLogConfirm(rec.Marker) {
			continue
		}
		conf.TaskInfo(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-11"}, "",
			h.Kind, rec.Marker)
		// 异步确认，避免阻塞 TCP 配置广播处理
		go confirmDnsLogProbeDeferred(rec)
	}
}

// confirmDnsLogProbeDeferred 延迟确认：扫描已完成/未等待的场景下，收到命中后
// 用保存的数据包快照重建请求，执行 3 轮确认；全部命中则上报漏洞。
func confirmDnsLogProbeDeferred(rec *DnsLogProbeRecord) {
	ok := false
	defer func() {
		finishDnsLogConfirm(rec.Marker, ok)
	}()
	if rec == nil || rec.FlowSnap == nil {
		return
	}
	// 最近500包 > VulnIde > 查询漏洞模板：支持用户自定义 DNSlog YAML 模板，
	// 命中后以当前加载的模板元数据重建请求并上报，避免"不知道是哪个漏洞触发的"。
	form, ok := currentDnsLogVulnForm(rec.VulnIde)
	if !ok {
		conf.TaskError(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-13"}, "",
			rec.VulnIde, rec.Marker)
		return
	}
	flow := rec.FlowSnap.ToFlow()
	hookRules := &conf.HookRules{Rules: make([]conf.HookList, 0)}
	scanner, err := NewScanner(ScannerOption{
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
	if err != nil {
		conf.TaskError(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-12"}, "",
			rec.Marker, err)
		return
	}
	defer scanner.Close()

	ok = scanner.confirmDnsLogProbe(rec)
	if ok {
		scanner.onVulnFound()
		conf.TaskInfo(rec.TaskIde, conf.LogOption{TargetUUID: rec.TargetUUID, LangKey: "scan.dnsLog-10"}, "",
			rec.DnsLogDomain, rec.Marker)
	}
}

// currentDnsLogVulnForm 按 VulnIde 查询当前加载的漏洞模板（扫描节点全局 POC 列表）
func currentDnsLogVulnForm(vulnIde string) (conf.VulnFormYaml, bool) {
	conf.LTask.Lock()
	defer conf.LTask.Unlock()
	f, ok := conf.GConf.POC.GoPoc[vulnIde]
	return f, ok
}

// taskDnsLogMarkerPrefix 生成任务级标记前缀：取 TaskIde 末尾 3 个字母数字字符（小写）。
// 用于防止多个任务同时扫描时 DNSlog 命中无法区分（多节点/多任务并发场景）。
func taskDnsLogMarkerPrefix(taskIde string) string {
	var sb strings.Builder
	for _, r := range taskIde {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	s := sb.String()
	if len(s) > 3 {
		s = s[len(s)-3:]
	}
	if s == "" {
		s = "t"
	}
	return strings.ToLower(s)
}

// freshDnsLogRandom 生成新随机字符（确认轮替换 * 生成全新域名，绕过目标侧 DNS 缓存）。
// 排除易混淆字符 0/O/1/I/L/l/o，保持小写字母数字，DNS 友好。
const dnsLogRandChars = "abcdefghjkmnpqrstuvwxyz23456789"

func freshDnsLogRandom(n int) string {
	if n <= 0 {
		n = 6
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = dnsLogRandChars[rand.Intn(len(dnsLogRandChars))]
	}
	return string(b)
}

// stripDnsLogScheme 去除反连平台 URL 的 http:// 或 https:// 前缀
func stripDnsLogScheme(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "http://")
	raw = strings.TrimPrefix(raw, "https://")
	return strings.TrimSpace(raw)
}

// buildDnsLogDomain 从带 * 模板提取反连域名并把 * 替换为标记。
// 以第一个 * 为中心向两侧扩展到 [a-zA-Z0-9._-] 范围，得到域名/主机串。
func buildDnsLogDomain(starTemplate, marker string) string {
	star := strings.IndexByte(starTemplate, '*')
	if star < 0 {
		return ""
	}
	left := star
	for left > 0 && isDnsHostChar(starTemplate[left-1]) {
		left--
	}
	right := star
	for right+1 < len(starTemplate) && isDnsHostChar(starTemplate[right+1]) {
		right++
	}
	token := starTemplate[left : right+1]
	// 清理首尾的 . 与 -
	token = strings.Trim(token, ".-")
	return strings.ReplaceAll(token, "*", marker)
}

// isDnsHostChar 域名主机片段允许的字符
func isDnsHostChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_'
}
