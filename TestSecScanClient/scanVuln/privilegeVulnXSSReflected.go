package scanVuln

import (
	"fmt"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// XSS 跨站脚本-反射型检测（vuln-000013，2026-09-10 由原 vuln-000002 综合检测拆分）
// ============================================================
// 检测思路（反射型 XSS 标准检测法，上下文可执行性判定降误报）：
//   1. 向每个可注入参数注入"含唯一随机标记的 HTML 执行 payload"，如 <script>alert(随机数)</script>；
//   2. 若响应中"完整、原样"地反射出该 payload（未被 HTML 实体编码 / 标签过滤 / 破坏上下文），
//      且反射位置处于「可执行上下文」——HTML 正文、或 payload 自带引号+>完成属性逃逸——
//      则说明该参数存在可执行的反射型 XSS；
//   3. 反射 ≠ 可执行：value="<script>..." 这类处于引号属性值内部的反射是典型误报
//      （浏览器把 <script> 当作属性文本），已由状态机上下文判定排除；
//   4. 随机标记避免命中页面原有静态内容，完整 payload 原样反射是"可执行"的有力证据；
//   5. 命中后把反射的 payload 写入高亮数据（GUI 响应包金黄高亮，与敏感信息检测同款链路）。
// 网络请求复用 sqliRequest()：自动带代理/超时、自动 Hook、保存全部证明数据包。

// xssReflectedScan vuln-000013 反射型 XSS 检测入口
func (s *Scanner) xssReflectedScan() (int64, bool) {
	// 构造基础请求（带代理/超时等任务配置）
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	// 建立该域名的404基线（随机访问不存在的页面），供反射上下文对比使用
	s.ensureNotFoundBaseline(baseReq)

	// 提取可注入参数点（与 SQLi 共用同一参数提取逻辑）
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-01"}, "", s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}
	// 记录待检测参数点明细
	paramNames := make([]string, 0, len(targets))
	for _, t := range targets {
		paramNames = append(paramNames, t.ParamType+":"+strings.Join(t.ParamPath, "."))
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-03"}, "",
		s.baseURL, len(targets), strings.Join(paramNames, ","))

	payloads := s.xssPayloadsForSeed()
	found := false
	hitParam := ""
	jsonEndpoint := false
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		paramName := t.ParamType + ":" + strings.Join(t.ParamPath, ".")
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-04"}, "",
			s.baseURL, paramName)
		payload, snippet, isJSON := s.detectReflectedXSS(baseReq, t, payloads)
		if isJSON {
			// 响应是 JSON 接口：浏览器不会渲染为 HTML，payload 原样回显也不构成 XSS。
			// 同一 URL 的全部参数点响应格式一致，直接结束本次检测（不必再发包）。
			jsonEndpoint = true
			break
		}
		if payload == "" {
			continue
		}
		found = true
		hitParam = paramName
		// 命中关键字金黄高亮（2026-09-10，与敏感信息/SQLi 同款链路）：
		// 关键字 = 被完整原样反射且处于可执行上下文的 payload（响应包高亮反射位置；
		// 补充 URL 编码形态命中请求包注入值）
		s.addPrivHitKeyword(payload)
		if snippet != "" {
			s.setPrivHitText(snippet, []string{payload}, 200)
		}
		break
	}

	if found {
		s.privHitMatchRule = "XSS反射检测：含唯一随机标记的 HTML 执行 payload 被【完整原样】反射，且反射位置处于可执行上下文（HTML 正文/属性逃逸成功；已排除引号属性值内与纯文本容器内的 inert 反射），命中参数点：" + hitParam
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-02"}, "", s.baseURL, hitParam, s.privReqNum)
	}
	if jsonEndpoint {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-05"}, "", s.baseURL)
	}
	return s.privReqNum, found
}

// detectReflectedXSS 检测单个参数点的反射型 XSS（上下文可执行性判定 + JSON 响应闸门）
// 命中判定：任意 1 个 payload 被响应"完整原样"反射，且反射位置可执行
// （xssReflectionExecutable：排除注释/纯文本容器/引号属性值内的 inert 反射）。
// JSON 响应（xssResponseIsJSON）一律不判定——浏览器不会把 JSON 当 HTML 渲染，
// JSON 里回显 payload 不构成 XSS。
// 返回：确认命中时的 payload + 该反射位置的上下文片段（供 GUI 高亮），未命中返回 ""；
// isJSON=true 表示该参数点的响应是 JSON 接口，调用方可据此结束整个目标的检测。
func (s *Scanner) detectReflectedXSS(baseReq *T.HttpRequest, t *sqliTarget, payloads []string) (payload string, snippet string, isJSON bool) {
	// 唯一随机标记：避免命中页面原有静态内容，保证反射的可信度
	marker := sqliRandInt()
	for _, template := range payloads {
		if s.isClosed.Load() {
			return "", "", false
		}
		pl := fmt.Sprintf(template, marker)
		req := s.buildInjectedReq(baseReq, t, pl)
		resp, _ := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		body := s.respBodyText(resp) // 任务级页面编码：反射 XSS 需按站点编码解码后判反射
		if xssResponseIsJSON(resp, body) {
			return "", "", true
		}
		if pos := xssReflectionExecutable(body, pl); pos >= 0 {
			return pl, xssSnippetAround(body, pos, len(pl), 200), false
		}
	}
	return "", "", false
}

// xssSnippetAround 提取 body 中 [pos-margin, pos+length+margin] 的原文片段
func xssSnippetAround(body string, pos, length, margin int) string {
	start := pos - margin
	if start < 0 {
		start = 0
	}
	end := pos + length + margin
	if end > len(body) {
		end = len(body)
	}
	return body[start:end]
}
