package scanVuln

import (
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// SQL 注入-布尔盲注检测（vuln-000010，2026-09-09 由原 vuln-000001 综合检测拆分）
// ============================================================
// 检测思路（布尔盲注标准检测法，随机数多轮对比确认，降低误报）：
//   1. 使用随机数构造恒真/恒假条件（如 ' AND '12345'='12345 与 ' AND '12345'='54321），
//      避免固定的 1=1/1=2 静态模式（更贴近真实攻击，且不易被简单 WAF 规则识别）；
//   2. 恒真(TRUE)响应与基线高度相似、恒假(FALSE)响应与基线明显不同 → 该参数存在布尔盲注；
//   3. 多轮对比中至少 2 次一致命中才判定；404 基线排除"条件无数据返回统一404页"的误报；
//   4. 命中后把注入的 TRUE/FALSE 条件值写入高亮数据（关键字出现在请求报文中，
//      GUI 漏洞详情请求包中金黄高亮；同时补充 URL 编码形态，命中编码后的 query/form 参数）。

// sqliBooleanBlindScan vuln-000010 SQL 布尔盲注检测入口
func (s *Scanner) sqliBooleanBlindScan() (int64, bool) {
	ps := s.sqliPayloadSet()

	// 1. 构造基础请求 + 建立404基线（booleanCompare 用其排除"条件无数据返回404页"的误报）
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	s.ensureNotFoundBaseline(baseReq)

	// 2. 提取可注入参数点
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-01"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 3. 建立基线请求（原始请求的响应），供布尔对比
	baselineResp, _ := s.sqliRequest(baseReq)
	if baselineResp == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-07"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}
	baselineBody := baselineResp.Body

	// 4. 逐参数点检测（随机数多轮对比确认），收集命中参数点明细
	found := false
	hitParams := make([]string, 0, len(targets))
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		ok, trueVal, falseVal := s.detectSqliBooleanBlind(baseReq, t, baselineBody, ps.boolRounds)
		if !ok {
			continue
		}
		found = true
		hitParams = append(hitParams, t.ParamType+":"+strings.Join(t.ParamPath, "."))
		// 命中关键字 = 注入的 TRUE/FALSE 条件值（出现在请求报文里，GUI 高亮请求包）
		s.addPrivHitKeyword(trueVal, falseVal)
	}

	// 5. 命中时填充匹配公式并打印任务日志
	if found {
		s.privHitMatchRule = "SQL布尔盲注：随机数 TRUE/FALSE 条件 payload 响应相似度比对（TRUE≈基线且 FALSE 显著不同，多轮一致确认），命中参数点：" + strings.Join(hitParams, ",")
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-02"}, "",
			s.baseURL, "布尔盲注", s.privReqNum)
	}
	return s.privReqNum, found
}

// detectSqliBooleanBlind 布尔型盲注检测（单参数点，随机数多轮对比确认）
// 每轮含 字符串型（' AND 'r1'='r1 / ' AND 'r1'='r2）与 数字型（AND r1=r1 / AND r1=r2）两组对比，
// 多轮中至少 2 组一致命中才判定（降低误报）。
// 返回：是否命中 + 最后一次确认命中的 TRUE/FALSE 条件值（供 GUI 高亮请求报文中的注入点）。
func (s *Scanner) detectSqliBooleanBlind(baseReq *T.HttpRequest, t *sqliTarget, baselineBody []byte, rounds int) (bool, string, string) {
	orig := t.ParamValue
	confirm := 0
	confirmedTrue, confirmedFalse := "", ""
	for round := 0; round < rounds; round++ {
		if s.isClosed.Load() {
			return false, "", ""
		}
		r1 := sqliRandInt()
		r2 := sqliRandInt()
		for r2 == r1 {
			r2 = sqliRandInt()
		}
		// 字符串型：' AND 'r1'='r1 (TRUE) vs ' AND 'r1'='r2 (FALSE)
		trueVal := orig + "' AND '" + r1 + "'='" + r1
		falseVal := orig + "' AND '" + r1 + "'='" + r2
		if s.booleanCompare(baseReq, t, baselineBody, trueVal, falseVal) {
			confirm++
			confirmedTrue, confirmedFalse = trueVal, falseVal
		}
		// 数字型： AND r1=r1 (TRUE) vs AND r1=r2 (FALSE)
		trueVal = orig + " AND " + r1 + "=" + r1
		falseVal = orig + " AND " + r1 + "=" + r2
		if s.booleanCompare(baseReq, t, baselineBody, trueVal, falseVal) {
			confirm++
			confirmedTrue, confirmedFalse = trueVal, falseVal
		}
	}
	// 至少 2 次一致命中才判定（降低误报）
	return confirm >= 2, confirmedTrue, confirmedFalse
}

// booleanCompare 对比两组注入请求的响应相似度，判断是否为布尔盲注
// 特征：TRUE 响应与基线高度相似（查询成立返回同样数据），FALSE 响应与基线明显不同（查询不成立）。
// 使用 404 基线排除"页面重定向到特定页面（登录/首页/统一404）"导致的误报：
// 若 TRUE 响应本身就是该域名的404页面（条件查询无数据 → 网站显示未找到页），则不判定为注入。
func (s *Scanner) booleanCompare(baseReq *T.HttpRequest, t *sqliTarget, baselineBody []byte, trueVal, falseVal string) bool {
	trueResp, _ := s.sqliRequest(s.buildInjectedReq(baseReq, t, trueVal))
	if trueResp == nil {
		return false
	}
	falseResp, _ := s.sqliRequest(s.buildInjectedReq(baseReq, t, falseVal))
	if falseResp == nil {
		return false
	}

	// TRUE 与基线高度相似，且 FALSE 与基线明显不同
	simTrue := bodySimilarity(trueResp.Body, baselineBody)
	simFalse := bodySimilarity(falseResp.Body, baselineBody)
	if simTrue < 0.85 || simFalse > 0.65 {
		// 补充：TRUE 与基线相似，且 TRUE 与 FALSE 之间显著不同
		simTF := bodySimilarity(trueResp.Body, falseResp.Body)
		if !(simTrue >= 0.85 && simTF <= 0.6) {
			return false
		}
	}

	// 404基线校验：若 TRUE 响应是该域名的404页面（条件查询无数据返回），排除误报
	if len(s.notFoundBaseline) > 0 && bodySimilarity(trueResp.Body, s.notFoundBaseline) >= 0.85 {
		return false
	}
	return true
}
