package scanVuln

import (
	"math/rand"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// SQL 注入-联合注入检测（vuln-000011，2026-09-09 由原 vuln-000001 综合检测拆分）
// ============================================================
// 检测思路（UNION 联合查询注入标准检测法）：
//   1. 向参数注入 UNION SELECT，从 1 列到 5 列逐级尝试，自动适配查询列数；
//   2. **标记必须是数据库计算值（2026-10-30）**：注入 REPLACE('sqli-<随机数字>','-','')，
//      在响应里查找拼接后的 sqli<随机数字>。原写法直接注入 'marker'，凡"提交什么就原样
//      返回什么"的接口（搜索回显、JSON 原样回包、调试页回显请求体）都会让响应出现 marker
//      → 被误判为联合注入（用户报障）。REPLACE 的**计算结果**只可能由数据库产生：
//      接口回显提交内容时，响应里出现的是带分隔符的 sqli-<数字>，不会命中拼接后的标记；
//      同时该表达式在各主流数据库（MySQL/PG/SQLite/MSSQL/Oracle/DB2/H2）都受支持；
//   3. **标记与原始包响应校验**：原始请求（不带 payload）的响应里已经存在该标记，说明是页面
//      固有内容，不能作为注入证据 → 换一个随机标记重试（用户要求"确保返回包中没有这个数字"）；
//   4. 命中后把标记写入高亮数据：拼接后的标记（响应侧回显）+ REPLACE 参数形态（请求侧原文）
//      都会金黄高亮，并提取命中上下文片段。

// sqliUnionBaseline 联合注入的原始包基线（同一流量包只建立一次）
type sqliUnionBaseline struct {
	loaded bool
	text   string // 原始请求响应的文本视图（任务级页面编码解码后）
}

// sqliUnionMarkerAttempts 随机标记与原始包响应重复时的重试次数
const sqliUnionMarkerAttempts = 3

// sqliUnionColumnRange 联合注入探测的列数上限（1~5 列逐级尝试）
const sqliUnionColumnRange = 5

// sqliUnionBasedScan vuln-000011 SQL 联合注入检测入口
func (s *Scanner) sqliUnionBasedScan() (int64, bool) {
	// 1. 构造基础请求
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 2. 提取可注入参数点
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-01"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 3. 逐参数点检测（列数 1~5 逐级探测数据库计算标记回显）
	baseline := &sqliUnionBaseline{}
	found := false
	hitParams := make([]string, 0, len(targets))
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		marker, confirmBody := s.detectSqliUnionBased(baseReq, t, baseline)
		if marker == "" {
			continue
		}
		found = true
		hitParams = append(hitParams, t.ParamType+":"+strings.Join(t.ParamPath, "."))
		// 命中关键字 = 拼接后的标记（响应包回显）+ REPLACE 参数形态（请求包原文）
		s.addPrivHitKeyword(marker, unionReplaceArg(marker))
		// 命中内容片段 = 确认响应中包含标记的上下文（前后各 200 字符）
		s.setPrivHitText(confirmBody, []string{marker}, 200)
	}

	// 4. 命中时填充匹配公式并打印任务日志
	if found {
		s.privHitMatchRule = "SQL联合注入：UNION SELECT 注入数据库计算标记（REPLACE 拼接随机数字，响应中回显拼接结果；原始包响应已含该标记则更换标记重试），命中参数点：" + strings.Join(hitParams, ",")
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.sqlInjection-02"}, "",
			s.baseURL, "联合注入", s.privReqNum)
	}
	return s.privReqNum, found
}

// detectSqliUnionBased 联合注入检测（单参数点）
//
// 只在响应里查找**拼接后**的标记（数据库 REPLACE 的计算结果）。找出候选命中后，
// 还要与原始包响应比对：原始包响应里已有该标记说明是页面固有内容，换一个随机标记重试。
// 返回：确认命中时的标记 + 触发确认的响应体文本（供提取命中上下文），未命中返回 ""。
func (s *Scanner) detectSqliUnionBased(baseReq *T.HttpRequest, t *sqliTarget, baseline *sqliUnionBaseline) (string, string) {
	for attempt := 0; attempt < sqliUnionMarkerAttempts; attempt++ {
		marker := "sqli" + sqliRandDigits(10)
		hitBody := ""
		for cols := 1; cols <= sqliUnionColumnRange; cols++ {
			if s.isClosed.Load() {
				return "", ""
			}
			req := s.buildInjectedReq(baseReq, t, buildUnionPayload(t.ParamValue, marker, cols))
			resp, _ := s.sqliRequest(req)
			if resp == nil {
				continue
			}
			text := s.respBodyText(resp) // 任务级页面编码：标记比对走解码视图
			if strings.Contains(text, marker) {
				hitBody = text
				break
			}
		}
		if hitBody == "" {
			// 该参数点列数探测全部未命中：不是标记撞车问题，换标记重试没有意义
			return "", ""
		}
		// 命中候选：确认标记不是原始包页面的固有内容（页面自带该标记时不能作为注入证据）
		s.ensureSqliUnionBaseline(baseReq, baseline)
		if baseline != nil && baseline.text != "" && strings.Contains(baseline.text, marker) {
			continue // 页面固有内容 → 换一个随机标记重试
		}
		return marker, hitBody
	}
	return "", ""
}

// ensureSqliUnionBaseline 惰性建立原始包基线：发送**不带 payload 的原始请求**，记录响应文本。
//
// 惰性原因：绝大多数目标不会出现标记回显，提前发基线包纯属浪费请求；
// 只有出现候选命中时才需要判断"标记是页面本来就有的，还是注入产生的"。
// 基线请求失败（被过滤规则拦截/网络错误）时 text 为空 → 退化为不做页面固有内容校验。
func (s *Scanner) ensureSqliUnionBaseline(baseReq *T.HttpRequest, b *sqliUnionBaseline) {
	if b == nil || b.loaded {
		return
	}
	b.loaded = true
	resp, _ := s.sqliRequest(baseReq)
	if resp == nil {
		return
	}
	b.text = s.respBodyText(resp)
}

// buildUnionPayload 构造联合注入 payload（N 列，每列注入同一个数据库计算标记）
//
// 2026-10-30：标记由字面量改为 REPLACE 计算值（第一参数形如 sqli-<数字>，把其中的 "-" 替换为空）。
// 原写法在"接口原样回显提交内容"时会让响应出现 marker → 误报；REPLACE 的**计算结果**
// 只可能由数据库产生，回显 SQL 原文时出现的是带分隔符的参数形态，不会命中拼接后的标记。
func buildUnionPayload(orig, marker string, cols int) string {
	expr := "REPLACE('" + unionReplaceArg(marker) + "','-','')"
	vals := make([]string, cols)
	for i := range vals {
		vals[i] = expr
	}
	return orig + "' UNION SELECT " + strings.Join(vals, ",") + "-- -"
}

// unionReplaceArg 把标记拆成 REPLACE 的第一参数形态：sqli1234567890 → sqli-1234567890。
//
// 分隔符必须插在标记**内部**，不能放在开头：`-sqli123` 本身就包含 `sqli123`，
// 接口回显参数原文时仍会误命中；`sqli-123` 不含拼接后的 `sqli123`。
func unionReplaceArg(marker string) string {
	const prefix = "sqli"
	if strings.HasPrefix(marker, prefix) && len(marker) > len(prefix) {
		return prefix + "-" + marker[len(prefix):]
	}
	if len(marker) < 2 {
		return marker + "-"
	}
	half := len(marker) / 2
	return marker[:half] + "-" + marker[half:]
}

// sqliRandDigits 生成指定长度的随机数字串（联合注入标记的后半段）
func sqliRandDigits(n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(n)
	for i := 0; i < n; i++ {
		b.WriteByte(byte('0' + rand.Intn(10)))
	}
	return b.String()
}
