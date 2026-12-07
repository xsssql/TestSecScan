package scanVuln

import (
	"fmt"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// DNSLog 反连漏洞检测（vuln-000008，特权漏洞）
// ============================================================
// 检测思路：
//   1. Payload 来源：GUI PrivilegePluginConfig.vue 保存的 DnsLogPluginConfig.Payloads
//      （已随配置广播同步到扫描节点），形如 ${jndi:ldap://TestSecScan/index}；
//   2. 把 Payload 中 TestSecScan 替换为反连域名：
//        - 内置平台（Platform=="DNSLog"）→ DnsLogPluginConfig.DnsLogUrl
//        - 其它平台 → DnsLogPluginConfig.PlatformUrl（去掉 http:// 或 https://）
//      得到"带 * 模板"；
//   3. 对当前数据包的每个可注入参数（query/form/json/formjson）把 * 替换为唯一标记
//      {任务尾3字符}x{请求序号}y{注入点序号}，发送请求并登记到最近 500 条存储；
//   4. 命中查询：读全局 DnsLogPluginConfig.Hits（控制器实时广播），按标记匹配；
//      默认不等待；仅当探测已疑似命中时才等待 4 秒补收延迟到达的命中；
//   5. 确认：对疑似命中的探测，用新随机字符替换 * 生成全新域名（绕过目标侧
//      DNS 缓存，否则重发同一域名不会触发反连平台查询），固定 3 轮、
//      每轮都命中才认定漏洞并上报。

const (
	dnsLogConfirmRounds = 3               // 确认轮数（固定 3 轮，全部命中才认定）
	dnsLogHitDelay      = 4 * time.Second // 疑似命中后等待 DNSlog 延迟到达的时间
	dnsLogPollInterval  = 800 * time.Millisecond
)

// dnsLogHitDelayFor / dnsLogConfirmRoundsFor 验证模式放宽等待窗口（2026-11-07，VerifyMode）：
// 扫描是批量流量，反连回包在批量窗口内自然到达；验证只发一针，反连回包的到达延迟
// （DNS TTL / 反连平台转发）相对更显著——命中等待 4s→10s、确认轮 3→5，降低"目标还在
// 但窗口内没等到回连"的误判（真机报障：验证 DNSLog 反连检测误报"已修复"）。
func (s *Scanner) dnsLogHitDelayFor() time.Duration {
	if s.verifyMode {
		return 10 * time.Second
	}
	return dnsLogHitDelay
}

func (s *Scanner) dnsLogConfirmRoundsFor() int {
	if s.verifyMode {
		return 5
	}
	return dnsLogConfirmRounds
}

// dnsLogScan vuln-000008 DNSLog 反连检测（ConnectSuccess=true 路径）
func (s *Scanner) dnsLogScan() (int64, bool) {
	cfg := s.currentDnsLogConfig()
	if !cfg.ConnectSuccess {
		// 反连平台未连接（内网/离线模式）：延时检测 + 每探针 5 秒 oracle 反查
		return s.dnsLogScanOffline()
	}

	// 确定反连域名
	dnslogHost := strings.TrimSpace(cfg.DnsLogUrl)
	if !strings.EqualFold(cfg.Platform, "DNSLog") {
		dnslogHost = stripDnsLogScheme(cfg.PlatformUrl)
	}
	if dnslogHost == "" {
		// 兜底（2026-10-08）：在线但自动申请尚未完成（DnsLogUrl 空）时，用控制器下发的
		// 内置/平台根域拼 `*.<root>`，避免整段检测被"反连域名为空"挡掉。
		dnslogHost = dnslogStarFromRoot(cfg)
	}
	if dnslogHost == "" {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-02"}, "")
		return s.privReqNum, false
	}
	if len(cfg.Payloads) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-03"}, "")
		return s.privReqNum, false
	}

	// oracle 反查根域（2026-11-19 命中兜底通道，见下方"命中兜底"注释）
	oracleRoot := dnslogRootDomainOf(cfg)

	// 基础请求与注入点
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

	markerPrefix := taskDnsLogMarkerPrefix(s.opt.TaskIde)
	// payload 集合 = 反连平台配置的内置 payload + 调用方（AI 派发内置检测）追加的 payload
	//（2026-09-17）。追加项同样必须含 `*` 占位（唯一反连子域）或 `TestSecScan`（会被替换成反连域名），
	// 否则下方 replace 后不含 `*` 会被跳过——该约束在工具描述里已告知 AI。
	dnsPayloads := dedupeStrings(append(append([]string{}, cfg.Payloads...), s.opt.ExtraPayloads...))
	sentMarkers := make([]string, 0, len(dnsPayloads)*len(targets))
	reqNo := 0 // 本次检测发出的第几个请求（x{请求序号}）

	for _, rawPayload := range dnsPayloads {
		rawPayload = strings.TrimSpace(rawPayload)
		if rawPayload == "" {
			continue
		}
		// 反连主机：ping/icmp 类载荷改走 **ICMP 通道**（ICMP 根域确实被平台服务时），
		// 其余载荷维持 DNSLog 通道——详见 dnslogIcmp.go 的通道选择与回退说明。
		host := dnslogHostForPayload(rawPayload, dnslogHost, cfg)
		// TestSecScan → 反连域名，得到带 * 模板
		starTpl := strings.ReplaceAll(rawPayload, "TestSecScan", host)
		if !strings.Contains(starTpl, "*") {
			// 无法生成唯一反连子域，跳过（该 Payload 不含可替换的 *）
			conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-05"}, "",
				rawPayload)
			continue
		}
		reqNo++

		if cfg.MergeParams {
			// 多参数合并为一个请求：所有注入点并入同一请求，各自独立标记
			req := baseReq
			paramNo := 0
			for _, t := range targets {
				if s.isClosed.Load() {
					return s.privReqNum, false
				}
				paramNo++
				marker := fmt.Sprintf("%sx%dy%d", markerPrefix, reqNo, paramNo)
				finalPayload := strings.ReplaceAll(starTpl, "*", marker)
				req = s.buildInjectedReq(req, t, finalPayload)
				s.newDnsLogScanProbe(marker, starTpl, finalPayload, t, req.URL)
				sentMarkers = append(sentMarkers, marker)
			}
			s.sqliRequest(req)
			// 命中兜底（2026-11-19）：探针域名是根域兜底形态（DnsLogUrl 空）时平台无从
			// 归属、永远不会推送命中，推送链路故障时同样等不到——oracle 反查兜底。
			// 验证模式不登记异步反查（found 由下方同步判定/在线命中等待返回）。
			if !s.verifyMode {
				for _, m := range sentMarkers {
					dnsLogScheduleProbeOracle(m, starTpl, oracleRoot)
				}
			}
			continue
		}

		// 默认：每个注入点一个请求
		paramNo := 0
		for _, t := range targets {
			if s.isClosed.Load() {
				return s.privReqNum, false
			}
			paramNo++
			marker := fmt.Sprintf("%sx%dy%d", markerPrefix, reqNo, paramNo)
			finalPayload := strings.ReplaceAll(starTpl, "*", marker)
			injectedReq := s.buildInjectedReq(baseReq, t, finalPayload)
			s.newDnsLogScanProbe(marker, starTpl, finalPayload, t, injectedReq.URL)
			sentMarkers = append(sentMarkers, marker)
			s.sqliRequest(injectedReq)
			// 命中兜底（2026-11-19）：见上方合并参数分支同注释——WS 推送等不到时
			// 由 oracle 反查兜底判定（任务模式异步；验证模式走末尾同步判定）。
			if !s.verifyMode {
				dnsLogScheduleProbeOracle(marker, starTpl, oracleRoot)
			}
		}
	}

	if len(sentMarkers) == 0 {
		return s.privReqNum, false
	}

	// ---- 疑似命中检查（默认不等待）----
	candidates := s.collectDnsLogCandidates(sentMarkers)
	if len(candidates) > 0 {
		// 已触发疑似命中：等待 4 秒补收延迟到达的命中，再复查
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-06"}, "",
			s.baseURL, len(candidates))
		s.waitDnsLogHits(sentMarkers, s.dnsLogHitDelayFor())
		candidates = s.collectDnsLogCandidates(sentMarkers)
	}

	// ---- 确认：固定 3 轮、新随机域名、全部命中才认定 ----
	for _, rec := range candidates {
		if s.isClosed.Load() {
			break
		}
		if !tryStartDnsLogConfirm(rec.Marker) {
			continue
		}
		ok := s.confirmDnsLogProbe(rec)
		finishDnsLogConfirm(rec.Marker, ok)
		if ok {
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-09"}, "",
				s.baseURL, rec.Marker)
			return s.privReqNum, true
		}
	}
	// ---- 命中兜底（2026-11-19）：WS 推送等不到 → oracle 反查通道 ----
	// 在线命中判定靠平台按"注册前缀"归属推送（DnsLogUrl 的临时域前缀）；探针域名是
	// 根域兜底形态（DnsLogUrl 空，未申请到 DNSLog 记录）时平台收到查询也无从归属
	// （ownerID 空），**永远不会推送命中**——内网/半在线部署（ConnectSuccess=true 但
	// 未申请记录）由此永远检测不出。任务模式每个探针已登记 15 秒后异步 oracle 反查
	// （见探针循环），命中走与离线一致的确认+上报；验证模式在此同步转 oracle 判定，
	// 不再瞬间判"未命中"（等待窗口/轮询口径见 verifyOfflineDnsLogSync）。
	if s.verifyMode && oracleRoot != "" && len(sentMarkers) > 0 {
		return s.privReqNum, s.verifyOfflineDnsLogSync(sentMarkers, oracleRoot)
	}
	return s.privReqNum, false
}

// newDnsLogScanProbe 登记一条初始探测（Phase=probe）：
// 保存构造前带 * 模板、构造后完整内容、注入点、数据包快照与漏洞模板元数据，
// 供命中后（扫描中或控制器转发记录到达后）重建请求执行 3 轮确认。
func (s *Scanner) newDnsLogScanProbe(marker, starTpl, finalPayload string, t *sqliTarget, reqURL string) string {
	rec := DnsLogProbeRecord{
		Marker:       marker,
		StarTemplate: starTpl,
		Constructed:  finalPayload,
		DnsLogDomain: buildDnsLogDomain(starTpl, marker),
		TaskIde:      s.opt.TaskIde,
		TargetURL:    reqURL,
		ParamType:    t.ParamType,
		ParamPath:    append([]string{}, t.ParamPath...),
		ReqAt:        time.Now(),
		Phase:        dnsLogPhaseProbe,
		TargetUUID:   s.opt.UUID,
		Proxy:        s.opt.Proxy,
		Timeout:      s.opt.Timeout,
	}
	if s.opt.VulnForm != nil {
		rec.VulnIde = s.opt.VulnForm.VulnIde
	}
	if s.opt.Flow != nil {
		rec.FlowSnap = &DnsLogFlowSnap{
			URL:               s.opt.Flow.URL,
			Method:            s.opt.Flow.Method,
			Domain:            s.opt.Flow.Domain,
			TLS:               s.opt.Flow.TLS,
			IdeTraffic:        s.opt.Flow.IdeTraffic,
			RequestHeadersRaw: s.opt.Flow.RequestHeadersRaw,
			RequestBody:       s.opt.Flow.RequestBody,
			RequestAt:         s.opt.Flow.RequestAt,
		}
	}
	return storeDnsLogProbe(rec)
}

// currentDnsLogConfig 读取全局 DnsLogPluginConfig（LTask 锁保护）
func (s *Scanner) currentDnsLogConfig() conf.DnsLogPluginConfig {
	conf.LTask.Lock()
	defer conf.LTask.Unlock()
	return conf.GConf.POC.DnsLogPluginConfig
}

// collectDnsLogCandidates 收集已存在命中的探测记录（按标记查全局 Hits）
func (s *Scanner) collectDnsLogCandidates(markers []string) []*DnsLogProbeRecord {
	var candidates []*DnsLogProbeRecord
	seen := make(map[string]bool)
	for _, m := range markers {
		if seen[m] || !queryDnsLogHit(m) {
			continue
		}
		seen[m] = true
		if rec := findDnsLogProbeByMarker(m); rec != nil {
			markDnsLogProbeHit(m)
			candidates = append(candidates, rec)
		}
	}
	return candidates
}

// waitDnsLogHits 轮询等待指定标记全部命中或超时（仅疑似命中后调用）
func (s *Scanner) waitDnsLogHits(markers []string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.isClosed.Load() {
			return
		}
		allHit := true
		for _, m := range markers {
			if !queryDnsLogHit(m) {
				allHit = false
				break
			}
		}
		if allHit {
			return
		}
		select {
		case <-time.After(dnsLogPollInterval):
		case <-s.ctx.Done():
			return
		}
	}
}

// waitDnsLogHit 轮询等待单个标记命中，返回是否命中
func (s *Scanner) waitDnsLogHit(marker string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if queryDnsLogHit(marker) {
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
	return queryDnsLogHit(marker)
}

// confirmDnsLogProbe 对单个疑似命中探测执行 3 轮确认。
// 每轮用新随机字符替换 * 生成全新域名（绕过目标侧 DNS 缓存），重发到同一注入点，
// 轮询等待该轮域名命中（≤4 秒）；任意一轮未命中即不认定漏洞。
func (s *Scanner) confirmDnsLogProbe(rec *DnsLogProbeRecord) bool {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return false
	}
	for round := 1; round <= s.dnsLogConfirmRoundsFor(); round++ {
		if s.isClosed.Load() {
			return false
		}
		fresh := freshDnsLogRandom(6)
		confirmPayload := strings.ReplaceAll(rec.StarTemplate, "*", fresh)
		target := &sqliTarget{ParamType: rec.ParamType, ParamPath: rec.ParamPath}
		req := s.buildInjectedReq(baseReq, target, confirmPayload)
		newDnsLogProbe(fresh, rec.StarTemplate, confirmPayload, s.opt.TaskIde, req.URL, rec.ParamType, rec.ParamPath)
		s.sqliRequest(req)
		if !s.waitDnsLogHit(fresh, s.dnsLogHitDelayFor()) {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-08"}, "",
				s.baseURL, round, fresh)
			return false
		}
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.dnsLog-07"}, "",
			s.baseURL, round, fresh)
	}
	return true
}
