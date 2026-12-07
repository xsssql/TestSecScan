package scanVuln

import (
	"sort"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// SQL 注入-报错注入检测（vuln-000009，2026-09-09 由原 vuln-000001 综合检测拆分）
// ============================================================
// 检测思路（错误型注入标准检测法）：
//   1. 向每个可注入参数注入引号/闭合类 payload，使 SQL 语句语法出错；
//   2. 若响应体出现数据库报错特征（如 MySQL "you have an error in your sql syntax"），
//      说明注入内容进入了 SQL 语法层，且应用把数据库错误回显到了页面；
//   3. **基线过滤（2026-10-30）**：命中特征必须"注入后才出现"——先发一次不带 payload 的
//      原始请求，其响应里已经存在的报错特征（页面本身提到 DB2、内嵌 JS 报 SyntaxError 等）
//      属于页面固有内容，直接剔除，不计入命中；
//   4. 同一参数点至少 2 个不同 payload 触发**新增**报错特征才确认，显著降低误报；
//   5. 命中后把实际命中的报错关键字（响应原文子串，保留原大小写）写入高亮数据，
//      GUI 漏洞详情响应包中金黄高亮展示（与敏感信息检测同款链路）。
//
// 为什么需要基线过滤（用户报障）：原逻辑只看注入响应里有没有签名，页面本身含 "db2"
// 这类单词时，任意 payload 的响应都能匹配到同一关键字 → "两个 payload 都触发报错" 成立
// → 误报。签名表也同步分级：裸 "db2" 降为弱特征（需数据库错误上下文），DB2 报错报文
// 改用 "db2 sql error" / "com.ibm.db2" / "[db2" / "sqlcode" 等强特征。

// sqliErrorBaseline 报错注入的原始请求基线（同一流量包只建立一次）
type sqliErrorBaseline struct {
	loaded   bool            // 是否已尝试建立（失败也算，避免反复发基线包）
	patterns map[string]bool // 基线响应中已存在的报错特征（小写特征串）
}

// sqliErrorBasedScan vuln-000009 SQL 报错注入检测入口
// 对每个可注入参数点执行错误型注入检测，任一参数点确认即命中（其余参数点继续检测，收集全部证据）。
func (s *Scanner) sqliErrorBasedScan() (int64, bool) {
	ps := s.sqliPayloadSet()

	// 1. 构造基础请求（带代理/超时等任务配置）
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 2. 提取可注入参数点（URL Query / 表单 / JSON 嵌套 / 表单内嵌JSON）
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-01"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 3. 逐参数点检测（至少 2 个 payload 触发新增报错特征才确认），收集命中参数点明细
	baseline := &sqliErrorBaseline{}
	found := false
	hitParams := make([]string, 0, len(targets))
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		sigs, confirmBody := s.detectSqliErrorBased(baseReq, t, ps, baseline)
		if len(sigs) == 0 {
			continue
		}
		found = true
		hitParams = append(hitParams, t.ParamType+":"+strings.Join(t.ParamPath, "."))
		// 命中关键字 = 实际命中的报错签名子串（响应原文），GUI 高亮响应包中的报错位置
		s.addPrivHitKeyword(sigs...)
		// 命中内容片段 = 确认响应中包含全部命中签名的上下文（前后各 200 字符）
		s.setPrivHitText(confirmBody, sigs, 200)
	}

	// 4. 命中时填充匹配公式并打印任务日志
	if found {
		s.privHitMatchRule = "SQL报错注入：同一参数点至少 2 个注入 payload 触发数据库报错特征（响应体命中数据库错误签名，且该特征不在原始包响应中），命中参数点：" + strings.Join(hitParams, ",")
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-02"}, "",
			s.baseURL, "报错注入", s.privReqNum)
	}
	return s.privReqNum, found
}

// detectSqliErrorBased 错误型注入检测（单参数点，强化确认）
// 逐个发送错误型 payload，响应命中**新增**数据库报错签名累计计数，达到 2 个 payload 确认命中。
// 返回：
//   - sigs        确认命中时为实际命中的报错签名子串列表（响应原文、去重），未命中返回 nil；
//   - confirmBody 触发确认（第 2 次命中）的响应体原文，供提取命中上下文片段。
func (s *Scanner) detectSqliErrorBased(baseReq *T.HttpRequest, t *sqliTarget, ps *sqliPayloadSet, baseline *sqliErrorBaseline) ([]string, string) {
	hit := 0
	var sigs []string
	for _, p := range ps.errorPayloads {
		if s.isClosed.Load() {
			return nil, ""
		}
		req := s.buildInjectedReq(baseReq, t, p)
		resp, _ := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		bodyText := s.respBodyText(resp) // 任务级页面编码：SQL 报错特征含中文时需解码
		matches := matchSQLErrorDetails(bodyText)
		if len(matches) == 0 {
			continue
		}
		// 基线过滤：原始请求（不带 payload）响应里已经存在的报错特征属于页面固有内容，
		// 不能作为注入证据（用户报障：页面本身含 "db2" 时每个 payload 都会"命中"）。
		s.ensureSqliErrorBaseline(baseReq, baseline)
		matches = filterNewSQLSigMatches(matches, baseline.patterns)
		if len(matches) == 0 {
			continue
		}
		hit++
		for _, m := range matches {
			sigs = appendUniqueStr(sigs, m.Text)
		}
		if hit >= 2 {
			return sigs, bodyText
		}
	}
	return nil, ""
}

// ensureSqliErrorBaseline 惰性建立原始请求基线：发送**不带 payload 的原始请求**，
// 记录其响应中已经存在的报错特征。
//
// 惰性原因：绝大多数目标不会命中任何签名，提前发基线包纯属浪费请求；
// 只有注入响应出现签名时才需要判断"这个签名是注入造成的，还是页面本来就有的"。
// 基线请求失败（被过滤规则拦截/网络错误）时 patterns 为空 → 退化为不过滤（保持改造前行为）。
func (s *Scanner) ensureSqliErrorBaseline(baseReq *T.HttpRequest, b *sqliErrorBaseline) {
	if b == nil || b.loaded {
		return
	}
	b.loaded = true
	resp, _ := s.sqliRequest(baseReq)
	if resp == nil {
		return
	}
	b.patterns = make(map[string]bool)
	for _, m := range matchSQLErrorDetails(s.respBodyText(resp)) {
		b.patterns[m.Pattern] = true
	}
	if len(b.patterns) > 0 {
		//SQL注入检测: 目标[%s] 原始包响应已含数据库报错特征[%s],注入后出现相同特征不计入命中
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-11"}, "",
			s.baseURL, strings.Join(sortedKeys(b.patterns), ","))
	}
}

// filterNewSQLSigMatches 过滤掉基线响应中已存在的报错特征，只保留"注入后才出现"的特征。
// 这是 vuln-000009 的误报闸门（2026-10-30）：站点页面本身就含 "db2" 这类关键字时，
// 每个 payload 的响应都能匹配到同一关键字，原逻辑会把它当成"多个 payload 都触发了报错"。
func filterNewSQLSigMatches(matches []sqlErrorMatch, baselinePatterns map[string]bool) []sqlErrorMatch {
	if len(baselinePatterns) == 0 {
		return matches
	}
	out := make([]sqlErrorMatch, 0, len(matches))
	for _, m := range matches {
		if baselinePatterns[m.Pattern] {
			continue
		}
		out = append(out, m)
	}
	return out
}

// sortedKeys 返回 map 键的有序副本（日志输出稳定，便于多次扫描对比）
func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
