package aiAgent

// ============================================================================
// OobClient —— AiAgent 反连平台（OOB）客户端（2026-08-29 新增）
// ============================================================================
// 经控制器代理访问反连平台（AiAgent 不直连平台、不需要平台账号）：
//   oobGetDomain()  → 控制器 AiOobGetDomain → 平台 /api/v1/dnslog/ai
//   oobCheckHits()  → 控制器 AiOobCheckHits → 平台 /api/v1/dnslog/records
//
// 请求-应答模型：发起时注册 pending chan（key=请求ID，经 Command3Str 携带），
// 控制器应答（AiOobGetDomainResult / AiOobCheckHitsResult）由 aiFun.TCPData 分发到
// ResolveOobResponse 唤醒等待者。
// ============================================================================

import (
	"errors"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	oobRequestTimeout  = 30 * time.Second //单次 OOB 请求超时（含控制器调平台的往返）
	oobDomainCacheTTL  = 30 * time.Minute //域名缓存：平台 ai 注册 8h 有效，缓存 30min 足够
	oobHitPollInterval = 2 * time.Second  //check_hits 内部轮询间隔（AI 调用一次即返回当前命中）

	// oobSelfTestTagPrefix 控制器自检标签前缀（**三端镜像**：控制器侧为
	// dispatch.AiOobStatus.go 的 aiOobSelfTestTagPrefix）。控制器启动/复检时会随机替换通配前缀里的
	// `*` 解析一次域名以验证反连平台可用——那会产生一条真实的回连记录，必须在这里**过滤掉**：
	// 否则"未命中"的结论会被系统自检流量污染（查到的是自己探活的记录，却被当成目标回连）。
	oobSelfTestTagPrefix = "selftest"

	// oobOfflineHitWindow 离线（平台 HTTP 不可达）命中判定的有效窗口。
	//
	// 离线模式由控制器改走 `v<前缀去*><tag>.<根域>` 的 A 记录反查（oracle），
	// 而平台对探测标记的记忆窗口约 2 分钟（TestSecVulnService 的 dnslogMarkerWindow）。
	// ⇒ 距**生成回调域名**超过该窗口后仍查不到命中，**不能**当作否定证据
	// （目标可能在我们查询之前的窗口内已经回连过）。这里取略保守于平台窗口的值。
	oobOfflineHitWindow = 100 * time.Second
)

// oobPending 单次挂起请求
type oobPending struct {
	ch chan []byte
}

var (
	oobMu      sync.Mutex
	oobWaiters = make(map[string]*oobPending) //reqID → waiter
	oobReqSeq  uint64
)

// oobDomainCache AI 反连域名缓存（本节点一份；平台按控制器归属幂等）
type oobDomainInfo struct {
	TempDomain string `json:"tempDomain"` //如 ai3f9k2m8xq1w5t7r.dns.secscan.cn
	Prefix     string `json:"prefix"`     //如 ai3f9k2m8xq1w5t7r*（含通配符）
	ExpiresAt  string `json:"expiresAt"`
	// Offline 控制器是否处于**离线 oracle 模式**（平台 HTTP 不可达，域名由控制器本地生成，
	// 命中判定靠 `v<标记>.<根域>` 反查）。该标记会透传到工具输出：离线模式下"未命中"
	// 只在 oobOfflineHitWindow 内可信（见该常量说明）。
	Offline bool `json:"offline"`
}

var (
	oobDomainMu    sync.Mutex
	oobDomainValue *oobDomainInfo
	oobDomainAt    time.Time
)

// oobTagGenAt 近期生成过的 tag → 生成时间（离线模式判定"是否已超 oracle 窗口"用）。
//
// 为什么需要：离线模式的"未命中"只有在 <2 分钟窗口内才能作为否定证据，而窗口是从
// **目标解析回调域名**那一刻算起；我们用"生成 payload 的时间"作保守上界（生成必然早于送达）。
var (
	oobTagMu    sync.Mutex
	oobTagGenAt = make(map[string]time.Time)
)

// oobNoteTagGenerated 登记一次回调域名的生成时间（离线模式结论把关用）
func oobNoteTagGenerated(tag string) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return
	}
	oobTagMu.Lock()
	oobTagGenAt[tag] = time.Now()
	if len(oobTagGenAt) > 512 { // 防无界增长：清掉远超窗口的旧条目
		for k, t := range oobTagGenAt {
			if time.Since(t) > oobOfflineHitWindow*4 {
				delete(oobTagGenAt, k)
			}
		}
	}
	oobTagMu.Unlock()
}

// oobTagAgeOK 该 tag 是否仍在离线 oracle 窗口内（未知的 tag 视为**不可信**：
// 宁可让 AI 重发/重查，也不要让它拿一个无法界定时间窗的"未命中"下否定结论）
func oobTagAgeOK(tag string) bool {
	oobTagMu.Lock()
	defer oobTagMu.Unlock()
	t, ok := oobTagGenAt[strings.TrimSpace(tag)]
	if !ok {
		return false
	}
	return time.Since(t) <= oobOfflineHitWindow
}

// oobDomainModeDrift 检测"控制器反连模式切换"造成的域名前缀错位，并清掉域名缓存。
//
// 场景：控制器在「在线（平台签发前缀）」与「离线（本地前缀 + oracle）」之间切换后，
// AI 缓存的回调域名（TTL 30 分钟）仍来自**旧模式的前缀** ⇒ 平台按当前模式归属/反查时
// 对不上号 ⇒ 明明回连了也查不到（**假阴性**，会把真漏洞判成不存在）。
//
// 返回 true 表示已发生漂移（调用方必须要求模型重新生成域名与 payload，绝不能按"未命中"下结论）。
func oobDomainModeDrift(offline bool) bool {
	oobDomainMu.Lock()
	defer oobDomainMu.Unlock()
	if oobDomainValue == nil || oobDomainValue.Offline == offline {
		return false
	}
	oobDomainValue = nil
	return true
}

// oobSendRequest 发送 OOB 请求到控制器并等待应答（同步阻塞，超时返回错误）
func oobSendRequest(command string, payload any) ([]byte, error) {
	return oobSendRequestTimeout(command, payload, oobRequestTimeout)
}

// oobSendRequestTimeout 同 oobSendRequest，但**自定义等待时长**（2026-09-17 新增）。
//
// 用途：内置漏洞检测要真发请求（几十条 payload × 多个参数位置），耗时远超默认 30s——
// 用默认超时会让 AI 在"节点其实还在扫"时拿到"等待控制器应答超时"，从而误判检测失败。
// 调用方按自己的上限传（`builtin_detect` 工具把它与控制器侧等待时长对齐）。
func oobSendRequestTimeout(command string, payload any, timeout time.Duration) ([]byte, error) {
	if conf.Call.SendTcpDataJson == nil {
		return nil, fmt.Errorf("TCP 通道未初始化")
	}
	if timeout <= 0 {
		timeout = oobRequestTimeout
	}
	oobMu.Lock()
	oobReqSeq++
	reqID := fmt.Sprintf("oob-%d-%d", time.Now().UnixNano(), oobReqSeq)
	p := &oobPending{ch: make(chan []byte, 1)}
	oobWaiters[reqID] = p
	oobMu.Unlock()

	defer func() {
		oobMu.Lock()
		delete(oobWaiters, reqID)
		oobMu.Unlock()
	}()

	if err := conf.Call.SendTcpDataJson(nil, conf.AiChannel, command, reqID, "", command, payload); err != nil {
		return nil, fmt.Errorf("发送 %s 失败: %w", command, err)
	}
	select {
	case data := <-p.ch:
		return data, nil
	case <-time.After(timeout):
		return nil, fmt.Errorf("%s 等待控制器应答超时（%d 秒）: %w", command, int(timeout.Seconds()), errOobReplyTimeout)
	}
}

// errOobReplyTimeout 控制器在等待时长内没有回执（2027-01-02）。调用方用 errors.Is 区分"没人裁决"与
// "通道不可用"——流量拦截审批对前者按超时拒绝并撤回登记，对后者退回确认弹窗。
var errOobReplyTimeout = errors.New("oob reply timeout")

// ResolveOobResponse 控制器应答入口（aiFun.TCPData 分发调用；reqID=Command3Str 回传值）
func ResolveOobResponse(reqID string, data []byte) {
	oobMu.Lock()
	p, ok := oobWaiters[reqID]
	oobMu.Unlock()
	if ok && p != nil {
		select {
		case p.ch <- data:
		default:
		}
	}
}

// getOobDomain 取 AI 反连域名（带缓存；失败返回错误）
func getOobDomain() (*oobDomainInfo, error) {
	oobDomainMu.Lock()
	if oobDomainValue != nil && time.Since(oobDomainAt) < oobDomainCacheTTL {
		v := oobDomainValue
		oobDomainMu.Unlock()
		return v, nil
	}
	oobDomainMu.Unlock()

	data, err := oobSendRequest(conf.AiCmdOobDomain, nil)
	if err != nil {
		return nil, err
	}
	var info oobDomainInfo
	if err := json.Unmarshal(data, &info); err != nil || info.TempDomain == "" {
		return nil, fmt.Errorf("反连域名应答解析失败: %v", err)
	}
	oobDomainMu.Lock()
	oobDomainValue = &info
	oobDomainAt = time.Now()
	oobDomainMu.Unlock()
	return &info, nil
}

// oobHitRecord 反连命中记录（平台 records 列表条目的宽松解析）
type oobHitRecord struct {
	QName     string `json:"qname"`     //完整查询域名
	Payload   string `json:"payload"`   //匹配前缀后的 tag 部分
	SourceIP  string `json:"sourceIp"`  //发起解析的来源 IP
	CreatedAt string `json:"createdAt"` //命中时间
	QType     string `json:"qtype"`     //A/AAAA/TXT...
}

// oobQueryHits 查询命中记录（tag 为空=全部本节点归属记录）
//
// 响应信封（2026-09-17 修复）：平台 `/api/v1/dnslog/records` 返回的是
// `{success, total, page, data:[...]}`（见 TestSecVulnService/buildservice/dnslog.go 的
// handleDnslogRecords），**记录数组在 `data` 键下**。此前这里只解析 `list`/`records` 两个键
// （控制器只是原样透传平台 JSON，不重命名）→ 永远解析出 0 条且不报错，于是"平台明明有反连命中，
// AI 却回「暂无反连命中」"，把 SSRF/XXE/无回显 RCE 判成不可利用（用户实测：记录在平台上存在，
// 但 AI 检测不出来）。故：主键改 `data`，保留 list/records 作历史兼容，
// 并在"平台说有 N 条却一条都没解析出来"时**报错**而不是返回空列表。
//
// 返回值 offline（2026-10-08 新增）：控制器处于离线 oracle 模式。离线模式**只按 tag 逐条反查**，
// 没有"查全部"的语义（控制器对空 tag 会直接报错），且"未命中"只在窗口内可信 —— 调用方据此
// 调整结论口径（见 tool_oob.go）。
func oobQueryHits(tag string) (hits []oobHitRecord, offline bool, err error) {
	data, err := oobSendRequest(conf.AiCmdOobHits, map[string]string{"tag": tag})
	if err != nil {
		return nil, false, err
	}
	var resp struct {
		Success bool              `json:"success"`
		Error   string            `json:"error"`
		Total   int               `json:"total"`
		Offline bool              `json:"offline"`
		Data    []json.RawMessage `json:"data"`
		List    []json.RawMessage `json:"list"`    //历史兼容：旧信封
		Records []json.RawMessage `json:"records"` //历史兼容：旧信封
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, false, fmt.Errorf("命中应答解析失败: %v", err)
	}
	if !resp.Success {
		return nil, resp.Offline, fmt.Errorf("%s", resp.Error)
	}
	offline = resp.Offline
	raw := resp.Data
	if len(raw) == 0 {
		raw = resp.List
	}
	if len(raw) == 0 {
		raw = resp.Records
	}
	// 一致性兜底：平台声称有记录却没解析出来 = 信封/字段变了，必须报错（不能静默当"没有命中"）
	if len(raw) == 0 && resp.Total > 0 {
		return nil, offline, fmt.Errorf("反连记录解析失败：平台返回 total=%d 但未解析出任何记录（响应信封可能已变更），请反馈该问题以免漏判漏洞", resp.Total)
	}
	hits = make([]oobHitRecord, 0, len(raw))
	for _, r := range raw {
		var h oobHitRecord
		if err := json.Unmarshal(r, &h); err != nil {
			continue
		}
		// 控制器自检流量不算"命中"（见 oobSelfTestTagPrefix 注释）：必须在**一致性兜底之后**过滤，
		// 这样"平台声称有 N 条却一条都解析不出来"仍会报错（信封变更），而自检记录不会污染命中列表。
		if oobIsSelfTestRecord(h) {
			continue
		}
		hits = append(hits, h)
	}
	return hits, offline, nil
}

// oobIsSelfTestRecord 该记录是否来自控制器反连自检（标签前缀匹配 payload 或完整查询域名）
func oobIsSelfTestRecord(h oobHitRecord) bool {
	return strings.Contains(strings.ToLower(h.Payload), oobSelfTestTagPrefix) ||
		strings.Contains(strings.ToLower(h.QName), oobSelfTestTagPrefix)
}
