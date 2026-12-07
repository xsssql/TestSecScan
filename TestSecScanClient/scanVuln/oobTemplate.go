package scanVuln

// ============================================================
// 模板级 OOB（反连）能力（2026-09-20 新增）
// ============================================================
//
// 定位：引擎此前无法判定"交互式/无回显"漏洞——Log4Shell 无回显、盲命令注入、SSRF、XXE 外带等。
// 仓库里其实已有完整的反连链路（vuln-000008 特权检测器）：
//   TestSecVulnService 反连平台 → 控制器（注册/临时域名/WS 实时命中）→ 广播 DnsLogPluginConfig
//   → 扫描节点按"标记"匹配最近命中记录。
// 本文件把这套能力**开放给 yaml 模板**，并保持两种部署形态都能用：
//
//	① 平台可达（含内网自建平台）：按 token 查全局 Hits（控制器 WS 实时推送，通常 3~5 秒到达）；
//	② 平台不可达/离线（内网节点连不上平台 443/WS）：走 **v 前缀 oracle 校验** ——
//	   查询 v{token}.{root} 的 A 记录，应答 10.10.10.2 表示"服务端 2 分钟内见过该 token"，
//	   这是**服务端侧的强证据**，不依赖控制器与平台的实时连接；
//	③ 两者都不成立时，模板可另配 `MatchType: time` 的**延时**规则兜底（内网盲注场景）。
//	   oob 与 time 用 MatchRule.Logic 串成 or 即可：内网拿不到回连时由延时判定接手。
//
// 标记（token）约定：
//   - 每次 Run() 生成**一个** token（不是每个 payload 一个）：DNS 命中天然有 3~5 秒延迟，
//     按"整次模版执行"分配 token，后续 payload 趟次也能看到前面趟次到达的命中；
//   - token 为 10 位 DNS 友好随机串，且**不以 v 开头**（v 开头是平台给 oracle check 通道保留的前缀，
//     见 freshDnsLogMarker 的注释）；
//   - token 以模板变量注入：$oobToken / $oobDomain / $oobURL —— 请求渲染阶段与匹配阶段**都注入**，
//     因此"命中"天然与这一次模版执行关联：域名里带着本次执行的 token，按 token 反查命中即可确认
//     是哪个模板、哪个目标触发的（证据同时写进漏洞明细与日志）。

import (
	"fmt"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

const (
	// oobDefaultWaitMs 默认等待回连的时间（毫秒）：平台命中通常 3~5 秒到达，故默认 5 秒；
	// 模板可用 MatchRule.OobWaitMs 覆盖（慢速链路/多级转发可调到 10000~15000）。
	oobDefaultWaitMs = 5000
	// oobPollInterval 轮询全局命中记录的间隔
	oobPollInterval = 700 * time.Millisecond
	// oobTokenLen token 随机部分长度（DNS 标签上限 63，10 位足够且不撑长域名）
	oobTokenLen = 10
)

// initOobForRun 为本次 Run() 准备 OOB 执行上下文（token / 反连域名 / oracle 根域名）。
//
// 只生成 token（纯内存随机串，零成本）；域名与根域名依赖反连平台配置，
// 未配置时留空——此时 $oobDomain 渲染为空串，模板可用 ExecuteCondition 跳过该步骤
// （或让 oob 规则直接判否，由 time 规则兜底）。
func (s *Scanner) initOobForRun() {
	if s.oobToken != "" {
		return
	}
	// freshDnsLogMarker 保证不以 v 开头（避免落进 oracle check 通道）
	s.oobToken = freshDnsLogMarker(oobTokenLen)

	cfg := s.currentDnsLogConfig()
	star := oobStarTemplateOf(cfg)
	if star == "" {
		return
	}
	s.oobDomain = buildDnsLogDomain(star, s.oobToken)
	// oracle 根域名：取 * 之后的域名部分（与离线检测同一口径）
	s.oobOracleRoot = extractDnsLogRootFromPlatformUrl(star)
}

// oobStarTemplateOf 取"带 * 的反连域名模板"，口径与特权检测器 vuln-000008 完全一致：
//   - 内置平台（Platform=="DNSLog"）→ DnsLogPluginConfig.DnsLogUrl（如 asedfg*.dns.secscan.cn）
//   - 其它平台 → DnsLogPluginConfig.PlatformUrl（去掉 http:// 或 https://）
//
// 两处共用同一口径很重要：同一份反连配置下，模版探测与特权检测器的域名形态必须一致，
// 否则平台侧看到的查询长得不一样，排障时会互相干扰。
//
// 兜底（2026-10-08，见 CLAUDE.md 3.545）：上面两个字段**都只在控制器曾连上平台之后才有值**
// ——纯内网（控制器连不上平台 ⇒ 申请不到域名）时它们为空，此前 $oobDomain 直接渲染成空串、
// OOB 判定恒否。现在回退到控制器下发的**内置根域**拼 `*.<root>`，离线环境也能生成反连域名，
// 由 v 前缀 oracle 反查做判定。
func oobStarTemplateOf(cfg conf.DnsLogPluginConfig) string {
	host := strings.TrimSpace(cfg.DnsLogUrl)
	if !strings.EqualFold(cfg.Platform, "DNSLog") {
		host = stripDnsLogScheme(cfg.PlatformUrl)
	}
	if strings.Contains(host, "*") {
		return host
	}
	return dnslogStarFromRoot(cfg)
}

// markOobSent 记录"本次执行的反连域名确实发出去了"（由 executeRequest 在渲染后调用）。
//
// 为什么要这个标记：matchOob 需要等待回连（默认 5 秒），而 payload 枚举场景里大部分趟次
// 用的并不是 OOB 载荷（比如 sleep 载荷）——那些趟次没有任何回连可等，白等会把扫描成倍拖慢。
// 只有"域名真的出现在请求里"时才值得等。
func (s *Scanner) markOobSent(parts ...string) {
	if s.oobSent || s.oobDomain == "" {
		return
	}
	for _, p := range parts {
		if p != "" && strings.Contains(p, s.oobDomain) {
			s.oobSent = true
			return
		}
	}
}

// injectOobVars 把 OOB 变量注入模板上下文（请求渲染与匹配两个阶段都要注入）。//
// 为什么必须是变量而不是函数：token 在 Run() 开始时生成一次，而匹配阶段的上下文
// （evalMatchRules 里新建的那个）与请求渲染阶段的上下文是两个对象——用变量注入两边都能拿到，
// 用函数则只能拿到其中一边。
func (s *Scanner) injectOobVars(ctx *TemplateContext) {
	if ctx == nil {
		return
	}
	ctx.set("oobToken", s.oobToken)
	ctx.set("oobDomain", s.oobDomain)
	if s.oobDomain != "" {
		ctx.set("oobURL", "http://"+s.oobDomain+"/")
	} else {
		ctx.set("oobURL", "")
	}
}

// matchOob 执行 MatchType="oob" 判定：本次模版执行的 token 是否收到了回连。
//
// 判定顺序（与文件头的三种形态对应）：
//  1. 轮询全局命中记录（平台可达时的主判据），最多等 rule.OobWaitMs（默认 5 秒）；
//  2. 仍未命中且能拿到 oracle 根域名时，做一次 **v 前缀 oracle 校验**（内网/离线强证据）；
//  3. 都不成立 → 返回 false，交由模板里 or 串联的 time 规则（延时兜底）决定。
//
// Content 可选：非空时要求命中记录的 QName 或 Payload 里**同时**包含该子串
// （用于区分"确实是我们的载荷触发的"而不是同域名的其它流量）。
//
// 第二个返回值是**判定留痕证据**（2026-10-16）：收到回连的域名，随 MatchEvidence.Evidence
// 上报给 GUI 展示（OOB 命中的证据不在响应文本里，就是这个域名）。
func (s *Scanner) matchOob(rule conf.MatchRule, content string) (bool, string) {
	token := strings.TrimSpace(s.oobToken)
	if token == "" {
		return false, ""
	}
	// 反连域名压根没发出去（模板未引用 $oobDomain / 平台未配置 / 本趟不是 OOB 载荷）时直接判否：
	// 否则每个非 OOB 载荷趟次都要白等一个 OobWaitMs —— payload 枚举场景下会成倍拖慢扫描。
	if !s.oobSent {
		return false, ""
	}
	waitMs := rule.OobWaitMs
	if waitMs <= 0 {
		waitMs = oobDefaultWaitMs
	}
	deadline := time.Now().Add(time.Duration(waitMs) * time.Millisecond)

	// ① 平台命中（含内网自建平台）
	for {
		if hit := findOobHitByMarker(token, content); hit != nil {
			s.recordOobEvidence("platform", hit.QName, hit.SourceIP, hit.CreatedAt, hit.Kind)
			return true, hit.QName
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(oobPollInterval)
	}

	// ② 内网/离线：v{token}.{root} oracle 校验（服务端侧强证据）
	if s.oobOracleRoot != "" && dnsLogOracleSeen(token, s.oobOracleRoot) {
		oracleDomain := "v" + token + "." + s.oobOracleRoot
		s.recordOobEvidence("oracle", oracleDomain, "", "", "dnslog")
		return true, oracleDomain
	}

	// ③ 未命中：不报错、不阻断——模板若配了 time 规则（延时兜底）会继续参与判定
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.oob-02"}, "",
		token, waitMs, s.oobDomain)
	return false, ""
}

// findOobHitByMarker 在全局命中记录里按 token（可选附加子串）查找命中。
// 命中条件与既有链路一致：QName 或 Payload 包含 token。
func findOobHitByMarker(marker, mustContain string) *conf.DnsLogHit {
	if strings.TrimSpace(marker) == "" {
		return nil
	}
	conf.LTask.Lock()
	hits := conf.GConf.POC.DnsLogPluginConfig.Hits
	conf.LTask.Unlock()
	mustContain = strings.TrimSpace(mustContain)
	for i := range hits {
		h := hits[i]
		if !strings.Contains(h.QName, marker) && !strings.Contains(h.Payload, marker) {
			continue
		}
		if mustContain != "" && !strings.Contains(h.QName, mustContain) && !strings.Contains(h.Payload, mustContain) {
			continue
		}
		cp := h
		return &cp
	}
	return nil
}

// recordOobEvidence 记录 OOB 命中证据：写进漏洞明细（供 GUI 高亮展示）并打日志。
//
// 证据三要素（域名 / 来源 IP / 时间）是"目标确实发起了回连"的证明，
// 也是与本次模版执行关联的凭据：域名里带着本次执行的 token。
func (s *Scanner) recordOobEvidence(source, domain, srcIP, at, kind string) {
	if strings.TrimSpace(kind) == "" {
		kind = "dnslog"
	}
	s.addPrivHitKeyword("OOB:" + kind + " " + domain)
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("OOB 反连命中（%s）\n域名: %s\n", source, domain))
	if srcIP != "" {
		sb.WriteString("来源IP: " + srcIP + "\n")
	}
	if at != "" {
		sb.WriteString("命中时间: " + at + "\n")
	}
	sb.WriteString("关联标记: " + s.oobToken + "（本次模版执行唯一）")
	s.setPrivHitText(sb.String(), []string{domain}, 0)
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.oob-01"}, "",
		kind, domain, srcIP, at)
}
