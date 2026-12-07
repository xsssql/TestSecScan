package scanVuln

// ============================================================================
// privilegeVulnAuthz.go —— 越权访问检测（vuln-000019，2026-10-16 新增）
// ============================================================================
//
// 用户口径（原话）：
//
//	"如果用户标记了 高权限账户同时标记低权限账户至少一个数据包的时候，需要将低权限数据包里面的
//	 请求头里面的 Cookie、token、key 等常见的认证方式替换到高权限账户的数据包里面请求一次，
//	 然后对比相似度，如果相似度超过 80% 也说明可能存在越权漏洞；但是还需要同时将 Cookie、token 等
//	 认证方式清空再请求一次，如果和替换后的低权限数据包相似度也超过 80% 说明这个是误报 ——
//	 也就是同一接口既可以用高权限访问也能低权限访问还能不带认证方式访问说明他们不需要权限认证；
//	 但是上面的这些越权问题需要排除 js、css 等资源文件。"
//
// ── 三个请求（每次对比 = 3 个包，全部作为证据上报）────────────────────────────
//
//	r0 基线：高权限数据包**原样**（原会话）请求一次 → 高权限应有的响应
//	r1 换认证：把 r0 的认证类头部（Cookie/Token/Key…）**整组换成低权限包的** 再请求一次
//	r2 清认证：把 r0 的认证类头部**全部清空** 再请求一次
//
// ── 判定（两步，第二步是"防误报闸门"）──────────────────────────────────────
//
//	① 疑似越权：sim(r1, r0) ≥ 阈值（默认 80%）且 r1/r0 状态码一致且 r0 为 2xx
//	   —— 低权限会话拿到了与高权限**同样的内容**。
//	② 误报闸门：sim(r2, r1) ≥ 阈值 ⇒ **不上报**。
//	   语义：不用任何认证也能拿到同一份内容 ⇒ 这个接口本来就不需要权限（或三个响应都是登录页/
//	   404/统一错误页这类"因为都一样而误判相似"的情形）⇒ 不是越权。
//
// 为什么第 ② 步能同时兜住"会话过期"这类噪声：高权限会话过期时 r0 也是登录页，r1/r2 同为登录页，
// sim(r2,r1) 必然 ≥ 阈值 → 被闸门拦下，不会报出"低权限能访问"的假结论。
//
// ── 扫描范围（谁被测试）────────────────────────────────────────────────────
//	· 驱动方 = **高权限标记包**：本检测器只对"当前数据包被标记为 high"的任务作业生效
//	  （作业模型是 每数据包 × 每模板，故用标记过滤即可，不需要额外的任务级调度）；
//	· 对比方 = 任务里**全部低权限标记包**（同一任务内不重复测同一个高权限包，见 tested）
//	· 资源文件（.js/.css/图片/字体/媒体）一律跳过（用户明确要求）。
//
// ── 与"标记"的衔接（见 CLAUDE.md 3.665 / 3.666）────────────────────────────
//	任务配置里的 HttpAuthzMarks（数据包标识 → high/low）由 GUI「扫描URL」表格右键「标记」写入，
//	控制器原样存进任务 JsonText 并随任务下发；节点侧在 scanInit 组装 ScannerOption 时按标记取出
//	高/低权限数据包（AuthzMarks / AuthzLowFlows），本检测器只读不改。

import (
	"strings"
	"sync"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

const (
	// authzDefaultSimilarityPct 相似度阈值（百分比）：用户口径 80%
	authzDefaultSimilarityPct = 80
	// authzDefaultMaxLowPerHigh 每个高权限包最多对比几个低权限包（防"标了几十个包"时请求量爆炸）
	authzDefaultMaxLowPerHigh = 8
	// authzMinBodyLen 太短的响应体不参与相似度判定（"空/一行错误"页天然互相相似）
	authzMinBodyLen = 32
)

// authzStaticExts 静态资源扩展名（用户要求排除 js/css 等资源文件；含图片/字体/媒体/源码映射）
var authzStaticExts = []string{
	".js", ".mjs", ".cjs", ".css", ".map",
	".png", ".jpg", ".jpeg", ".gif", ".bmp", ".webp", ".avif", ".svg", ".ico",
	".woff", ".woff2", ".ttf", ".otf", ".eot",
	".mp3", ".mp4", ".webm", ".avi", ".mov", ".wav", ".ogg",
	".pdf", ".zip", ".gz", ".rar", ".7z",
}

// authzTestedHighs 任务级去重：`任务号|高权限包标识` → true。
// 作业是"每数据包 × 每模板"，同一个高权限包理论上只被投递一次（分发层按包 Hash 去重），
// 但补扫/重跑会把同一份作业再投一次；这里兜一层，避免重复发 3 个包、重复上报同一条漏洞
// （控制器侧虽有 (任务,漏洞哈希) 去重，但重复发包本身是实打实的浪费与噪声）。
var authzTestedHighs sync.Map

// isAuthCredentialHeader 判断协议头名是否属于"认证凭据类"（越权对比要替换/清空的就是这些）。
//
// 口径与 stripAuthHeaders（404 基线采样用）**同一份实现**：精确名 + 名称含 token/auth/apikey/api-key
// /session 的模式 + `*-key`/`*_key` 结尾（用户口径里的"key 等常见认证方式"，如 X-App-Key）。
// 唯一的例外是 `Sec-WebSocket-Key`：它是 WebSocket 握手的一次性随机值，不是凭据 ——
// 清掉它会让 WS 升级请求直接失败（404 基线采样也会因此失真）。
func isAuthCredentialHeader(name string) bool {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return false
	}
	if key == "sec-websocket-key" {
		return false
	}
	switch key {
	case "cookie", "authorization", "auth", "token", "key", "apikey", "api-key", "session",
		"sessionid", "session-id", "jwt", "access-token", "x-auth":
		return true
	}
	return strings.Contains(key, "token") ||
		strings.Contains(key, "auth") ||
		strings.Contains(key, "apikey") ||
		strings.Contains(key, "api-key") ||
		strings.Contains(key, "session") ||
		strings.HasSuffix(key, "-key") ||
		strings.HasSuffix(key, "_key")
}

// authzSplitFlowAuth 把一个流量包的请求头拆成「非认证头文本 + Cookie + 认证头文本」。
//
// Cookie 单独拿出来是因为 T.ToHttpRequest 的 Cookie 参数与协议头是两条路径
// （headersMapToText 也会主动跳过 Cookie 行），拆开后三种变体才好各自拼装。
func authzSplitFlowAuth(flow *conf.HttpCapturedFlow) (plain, authHeaders, cookie string, authNames []string) {
	raw := T.ToStr(flow.RequestHeadersRaw)
	var plainLines, authLines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			plainLines = append(plainLines, line)
			continue
		}
		name := strings.TrimSpace(line[:idx])
		if strings.EqualFold(name, "Cookie") {
			cookie = strings.TrimSpace(line[idx+1:])
			authNames = append(authNames, name)
			continue
		}
		if isAuthCredentialHeader(name) {
			authLines = append(authLines, line)
			authNames = append(authNames, name)
			continue
		}
		plainLines = append(plainLines, line)
	}
	return strings.Join(plainLines, "\n"), strings.Join(authLines, "\n"), cookie, authNames
}

// authzCloneRequest 复制一个请求（改 Cookie/Headers 前先克隆，避免污染基线请求）
func authzCloneRequest(req *T.HttpRequest) *T.HttpRequest {
	if req == nil {
		return nil
	}
	cp := new(T.HttpRequest)
	*cp = *req
	if len(req.PostData) > 0 {
		cp.PostData = append([]byte(nil), req.PostData...)
	}
	return cp
}

// authzIsStaticResourceURL 静态资源判定（按路径扩展名；忽略 query 与大小写）
func authzIsStaticResourceURL(rawURL string) bool {
	path := rawURL
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		path = path[i+1:]
	}
	path = strings.ToLower(path)
	for _, ext := range authzStaticExts {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// ── URL 去重（2026-10-16 用户口径）──────────────────────────────────────────
// "当标记为低权限账户时需要和高权限账户的 URL 进行去重：高低权限的 URL 一致的情况不需要进行越权测试。"
// 理由：同一 URL 已在两个会话下各抓过一次，再拿高权限包去换低权限认证重放属于重复测试
// （低权限会话对该 URL 的响应用户其实已经抓到了）。
//
// 口径与 GUI 侧 authzURLKey（HTTP_ScanUrl.vue）**同一份规则**——两侧不一致会出现
// "GUI 没让标、节点照样测"这种自相矛盾的行为：
//
//	键 = 主机（忽略 scheme 与大小写）+ 请求目标（path 与 query，**保留 query**、去掉 fragment）
//
// 为什么保留 query：`/api/list?type=admin` 与 `/api/list?type=user` 是**不同请求目标**，
// 拿低权限会话去打 admin 那个仍是有价值的检测，不该因为"path 相同"被丢掉。
func authzNormHost(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:] // 去 scheme
	}
	return strings.TrimRight(s, "/")
}

// authzURLKeyOf 计算"主机 + 请求目标"去重键（两者皆空时返回空串 = 无法比较）
func authzURLKeyOf(domain, rawURL string) string {
	target := strings.TrimSpace(rawURL)
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target = target[:i] // fragment 不会发到服务端，不参与比较
	}
	// 偶发脏数据：URL 字段本身是完整地址 ⇒ 拆出主机，避免"主机+完整地址"与"主机+路径"比不中
	host := authzNormHost(domain)
	if i := strings.Index(target, "://"); i >= 0 {
		rest := target[i+3:]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			if host == "" {
				host = authzNormHost(rest[:j])
			}
			target = rest[j:]
		} else {
			if host == "" {
				host = authzNormHost(rest)
			}
			target = "/"
		}
	}
	if host == "" && target == "" {
		return ""
	}
	return host + target
}

// authzFlowURLKey 流量包的 URL 去重键
func authzFlowURLKey(flow *conf.HttpCapturedFlow) string {
	if flow == nil {
		return ""
	}
	return authzURLKeyOf(T.ToStr(flow.Domain), T.ToStr(flow.URL))
}

// authzThresholdPct 相似度阈值（模板专项规则可覆盖：`similarity: "80"`）
func (s *Scanner) authzThresholdPct() int {
	return s.authzSpecialRuleInt("similarity", authzDefaultSimilarityPct)
}

// authzMaxLowPerHigh 每个高权限包最多对比的低权限包数（模板专项规则可覆盖：`maxlow: "8"`）
func (s *Scanner) authzMaxLowPerHigh() int {
	n := s.authzSpecialRuleInt("maxlow", authzDefaultMaxLowPerHigh)
	if n <= 0 {
		n = authzDefaultMaxLowPerHigh
	}
	return n
}

// authzSpecialRuleInt 读取模板专项规则里的整数键（形如 `- similarity: "80"`），缺省或非法时返回 def
func (s *Scanner) authzSpecialRuleInt(key string, def int) int {
	if s.opt.VulnForm == nil {
		return def
	}
	for _, mr := range s.opt.VulnForm.MatchRules {
		for _, rule := range mr.SpecialRules {
			for k, v := range rule {
				if !strings.EqualFold(strings.TrimSpace(k), key) {
					continue
				}
				if n := parseIntList(v); len(n) > 0 && n[0] > 0 && n[0] <= 100 {
					return n[0]
				}
			}
		}
	}
	return def
}

// authzCompareScan 越权检测入口（vuln-000019）
//
// 返回值与其它特权检测器一致：(请求包数, 是否命中)。命中由调用方 onVulnFound 上报。
func (s *Scanner) authzCompareScan() (int64, bool) {
	var reqNum int64
	if s.opt.VulnForm == nil || s.opt.Flow == nil {
		return 0, false
	}

	// ── 前置条件 1：当前数据包必须是**高权限标记包** ──────────────────────────
	// 作业模型是"每数据包 × 每模板"：低权限包、未标记包都会各跑一次本检测器。
	// 那些作业必须**零请求**快速返回（否则一个任务会把每对高低权限组合重复测 N 遍）。
	highMark := strings.TrimSpace(s.opt.AuthzMarks[s.opt.Flow.IdeTraffic])
	if !strings.EqualFold(highMark, "high") {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-01"}, "",
			s.opt.Flow.URL)
		return 0, false
	}

	// ── 前置条件 2：必须存在低权限标记包（用户口径：高低都要标）──────────────
	lowFlows := s.opt.AuthzLowFlows
	if len(lowFlows) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-02"}, "",
			s.opt.Flow.URL)
		return 0, false
	}

	// ── 前置条件 3：资源文件排除（js/css/图片/字体…）─────────────────────────
	if authzIsStaticResourceURL(s.opt.Flow.URL) {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-06"}, "",
			s.opt.Flow.URL)
		return 0, false
	}

	// ── 前置条件 4：同一任务里同一个高权限包只测一次 ────────────────────────
	dedupeKey := s.opt.TaskIde + "|" + s.opt.Flow.IdeTraffic
	if _, loaded := authzTestedHighs.LoadOrStore(dedupeKey, true); loaded {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-09"}, "",
			s.opt.Flow.URL)
		return 0, false
	}

	// ── 前置条件 5：先筛出"可用于换认证"的低权限包 ──────────────────────────
	// 必须在发**任何**请求之前筛：没有可对比的低权限包时连高权限基线都不该发
	// （用户只标了高权限没标低权限时，这一趟请求是纯浪费；单测覆盖了这个口径）。
	highKey := authzFlowURLKey(s.opt.Flow)
	usable := make([]conf.HttpCapturedFlow, 0, len(lowFlows))
	skippedSameURL := 0
	for i := range lowFlows {
		low := lowFlows[i]
		if low.IdeTraffic != "" && low.IdeTraffic == s.opt.Flow.IdeTraffic {
			continue // 同一个包不可能既高又低（脏数据防御）
		}
		// 同 URL 去重（2026-10-16 用户口径）：高低权限 URL 一致 ⇒ 这一对不做越权对比
		if highKey != "" && authzFlowURLKey(&low) == highKey {
			skippedSameURL++
			continue
		}
		if authzIsStaticResourceURL(low.URL) {
			continue
		}
		_, lowAuth, lowCookie, _ := authzSplitFlowAuth(&low)
		if strings.TrimSpace(lowAuth) == "" && strings.TrimSpace(lowCookie) == "" {
			continue // 低权限包本身没有认证信息（没勾到登录后的包）→ 换认证无从谈起
		}
		usable = append(usable, low)
	}
	if skippedSameURL > 0 {
		//越权检测: 同URL的低权限标记包不参与对比(高低权限URL一致无需越权对比) URL[%s] 跳过[%d]个
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-12"}, "",
			s.opt.Flow.URL, skippedSameURL)
	}
	if len(usable) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-02"}, "",
			s.opt.Flow.URL)
		return 0, false
	}

	// ── 构造 r0（高权限原样）──────────────────────────────────────────────
	base := s.buildRequestFromFlow(s.opt.Flow)
	if base == nil {
		return 0, false
	}
	// DELETE 明确破坏性、不适合重放三次；GET/HEAD/OPTIONS/POST/PUT/PATCH 按原方法重放
	// （扫描过滤规则门禁在 sqliRequest 内对每个请求生效，必要时可在「扫描过滤规则」里拦掉）。
	if strings.EqualFold(base.Method, "DELETE") {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-08"}, "",
			s.opt.Flow.URL, base.Method)
		return 0, false
	}

	_, _, highCookie, highAuthNames := authzSplitFlowAuth(s.opt.Flow)
	// 高权限包的"非认证头"：三种变体都以它为底（只替换/清空认证凭据，其余头部一个字不动）
	highPlain, _, _, _ := authzSplitFlowAuth(s.opt.Flow)
	simPct := s.authzThresholdPct()
	threshold := float64(simPct) / 100.0
	maxLow := s.authzMaxLowPerHigh()

	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-10"}, "",
		s.opt.Flow.URL, len(usable), len(highAuthNames))

	// ── r0 基线：高权限原会话 ──────────────────────────────────────────────
	baselineResp, _ := s.sqliRequest(authzCloneRequest(base))
	reqNum++
	if baselineResp == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-07"}, "",
			s.opt.Flow.URL, "high-baseline")
		return reqNum, false
	}
	// 基线必须是"有内容的成功响应"：登录页/错误页/空体都不会提供可信的对比基准
	if baselineResp.StatusCode < 200 || baselineResp.StatusCode >= 300 || len(baselineResp.Body) < authzMinBodyLen {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-11"}, "",
			s.opt.Flow.URL, baselineResp.StatusCode, len(baselineResp.Body))
		return reqNum, false
	}

	// ── 逐个低权限包：换认证 → 清认证 → 两步判定 ────────────────────────────
	tested := 0
	for i := range usable {
		if s.isClosed.Load() {
			break
		}
		if tested >= maxLow {
			break
		}
		low := &usable[i]
		_, lowAuth, lowCookie, lowAuthNames := authzSplitFlowAuth(low)
		tested++

		// r1：高权限请求 + 低权限认证（高权限原有的认证头**整组替换**，不是叠加）
		withLow := authzCloneRequest(base)
		withLow.Headers = mergeHeadersDedupe(highPlain, lowAuth)
		withLow.Cookie = lowCookie
		respWithLow, _ := s.sqliRequest(withLow)
		reqNum++
		if respWithLow == nil {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-07"}, "",
				s.opt.Flow.URL, "low-auth")
			continue
		}

		// 判定 ①：低权限会话拿到了与高权限**同样的内容**？
		simLowToHigh := bodySimilarity(respWithLow.Body, baselineResp.Body)
		if respWithLow.StatusCode != baselineResp.StatusCode || simLowToHigh < threshold {
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-05"}, "",
				s.opt.Flow.URL, simLowToHigh*100, simPct)
			continue
		}

		// r2：清空全部认证（Cookie + 认证头）
		noAuth := authzCloneRequest(base)
		noAuth.Headers = stripAuthHeaders(highPlain)
		noAuth.Cookie = ""
		respNoAuth, _ := s.sqliRequest(noAuth)
		reqNum++
		if respNoAuth == nil {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-07"}, "",
				s.opt.Flow.URL, "no-auth")
			continue
		}

		// 判定 ②（误报闸门）：无认证也拿到同一份内容 ⇒ 该接口本就不需要权限 ⇒ 不上报
		simNoAuthToLow := bodySimilarity(respNoAuth.Body, respWithLow.Body)
		if simNoAuthToLow >= threshold {
			conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-04"}, "",
				s.opt.Flow.URL, simNoAuthToLow*100, simPct)
			continue
		}

		// ── 判定成立：填命中证据并返回（本次作业上报一条）──────────────────
		// 高亮关键字：相似度数字 + 实际参与替换的认证头名（GUI 会在请求/响应原文里金黄高亮）
		s.addPrivHitKeyword(
			simPctLabel(simLowToHigh),
			simPctLabel(simNoAuthToLow),
		)
		for _, nm := range append(append([]string{}, highAuthNames...), lowAuthNames...) {
			s.addPrivHitKeyword(nm)
		}
		s.privHitMatchRule = strings.Join([]string{
			"高权限基线 vs 低权限认证替换：相似度 " + simPctLabel(simLowToHigh) + "（阈值 " + itoaPct(simPct) + "）",
			"低权限认证替换 vs 无认证：相似度 " + simPctLabel(simNoAuthToLow) + "（低于阈值 ⇒ 该接口确实需要认证）",
			"高权限认证头：" + strings.Join(highAuthNames, ", ") + "；替换为低权限认证头：" + strings.Join(lowAuthNames, ", "),
			"排除静态资源：.js/.css/图片/字体等一律不参与（见 authzStaticExts）",
		}, "\n")
		s.setPrivHitText(buildAuthzEvidenceText(s.opt.Flow.URL, simLowToHigh, simNoAuthToLow, highAuthNames, lowAuthNames, highCookie != ""), append(s.privHitKeywords, low.URL), 200)

		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.PrivilegeAuthz-03"}, "",
			s.opt.Flow.URL, simLowToHigh*100, simPct, simNoAuthToLow*100)
		return reqNum, true
	}

	return reqNum, false
}

// simPctLabel 相似度百分比标签（命中高亮与判定依据共用，保留一位小数便于复核）
func simPctLabel(sim float64) string {
	v := sim * 100
	whole := int(v + 0.5)
	return "相似度 " + itoaPct(whole)
}

// itoaPct 整数百分比（拼进判定依据文本，避免再引 fmt 造成格式串与语言包占位符混淆）
func itoaPct(v int) string {
	if v == 0 {
		return "0%"
	}
	neg := ""
	if v < 0 {
		neg, v = "-", -v
	}
	var b [8]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return neg + string(b[i:]) + "%"
}

// buildAuthzEvidenceText 命中证据摘要（GUI 漏洞详情"命中内容高亮"区展示）
func buildAuthzEvidenceText(url string, simLowToHigh, simNoAuthToLow float64, highAuth, lowAuth []string, highHasCookie bool) string {
	var sb strings.Builder
	sb.WriteString("越权访问（高/低权限会话对比）\n")
	sb.WriteString("接口：" + url + "\n")
	sb.WriteString("高权限基线 vs 低权限认证替换：" + simPctLabel(simLowToHigh) + "（≥ 阈值 ⇒ 低权限会话拿到了与高权限相同的内容）\n")
	sb.WriteString("低权限认证替换 vs 无认证：" + simPctLabel(simNoAuthToLow) + "（< 阈值 ⇒ 该接口确实需要认证，排除「无需认证」误报）\n")
	if highHasCookie {
		sb.WriteString("高权限认证头（含 Cookie）：" + strings.Join(highAuth, ", ") + "\n")
	} else {
		sb.WriteString("高权限认证头：" + strings.Join(highAuth, ", ") + "\n")
	}
	sb.WriteString("替换为低权限认证头：" + strings.Join(lowAuth, ", ") + "\n")
	sb.WriteString("说明：本次对比共 3 个请求（高权限原样 / 换低权限认证 / 清空认证），三个数据包均已随本漏洞上报。")
	return sb.String()
}
