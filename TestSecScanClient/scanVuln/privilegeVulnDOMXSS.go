package scanVuln

import (
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// XSS 跨站脚本-DOM 型检测（vuln-000015，2026-09-10 由原 vuln-000002 综合检测拆分）
// ============================================================
// 检测思路（DOM 型 XSS 黑盒启发式：payload 落入 JS 上下文 + 危险 sink 同块共存）：
//   1. 向每个可注入参数注入唯一随机标记（纯字母数字 token，模拟用户可控输入进入页面）；
//   2. 提取响应中全部内联 <script> 文本块；
//   3. 若标记 token 出现在某个脚本块内（说明该参数值未经编码直接进入了 JS 上下文），
//      且同一脚本块内存在危险 sink（eval / document.write / innerHTML / outerHTML /
//      location.href= / setTimeout("...") 等）——可控输入进入 JS 后将被该 sink 执行，
//      判定 DOM 型 XSS；
//   4. 命中后把标记 token 写入高亮数据（GUI 响应包金黄高亮），上下文为该脚本块片段。
//
// 已知局限（模板描述同步说明）：纯前端 DOM XSS（payload 走 #fragment 不经过服务端、
// 页面脚本从 location.hash 读取后进 sink）在黑盒下无法通过响应确认执行，不做上报，
// 避免仅凭"页面存在 source+sink"的高误报启发式。

// xssDOMScan vuln-000015 DOM 型 XSS 检测入口
func (s *Scanner) xssDOMScan() (int64, bool) {
	// 构造基础请求（带代理/超时等任务配置）
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}

	// 提取可注入参数点（与 SQLi/反射型 XSS 共用同一参数提取逻辑）
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-01"}, "", s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 唯一随机标记：纯字母数字 token，落入 JS 上下文时不会被编码破坏，可精确定位
	marker := "domxss" + sqliRandInt()

	found := false
	hitParam := ""
	jsonEndpoint := false
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		paramName := t.ParamType + ":" + strings.Join(t.ParamPath, ".")
		req := s.buildInjectedReq(baseReq, t, marker)
		resp, _ := s.sqliRequest(req)
		if resp == nil {
			continue
		}
		body := s.respBodyText(resp) // 任务级页面编码：DOM XSS 的 sink 特征要先解码为 UTF-8
		// JSON 接口不会渲染为 HTML：JSON 字符串里的 <script> 只是数据，不是可执行脚本块
		if xssResponseIsJSON(resp, body) {
			jsonEndpoint = true
			break
		}
		for _, script := range extractInlineScripts(body) {
			idx := strings.Index(script, marker)
			if idx < 0 {
				continue
			}
			// 标记进入 JS 上下文 + 同块存在危险 sink → 可控输入将被执行
			if xssHasDOMSink(script) {
				found = true
				hitParam = paramName
				// 命中关键字金黄高亮：标记 token 在脚本块中的落点（补充 URL 编码形态高亮请求包）
				s.addPrivHitKeyword(marker)
				start := idx - 200
				if start < 0 {
					start = 0
				}
				end := idx + len(marker) + 200
				if end > len(script) {
					end = len(script)
				}
				s.privHitText = script[start:end]
				s.privHitMatchRule = "XSS DOM检测：参数值未经编码直接进入内联 <script> 的 JS 上下文，且同一脚本块内存在危险 sink（eval/document.write/innerHTML/location.href= 等），可控输入将被 sink 执行，命中参数点：" + hitParam
				break
			}
		}
		if found {
			break
		}
	}

	if found {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-02"}, "", s.baseURL, hitParam, s.privReqNum)
	}
	if jsonEndpoint {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-05"}, "", s.baseURL)
	}
	return s.privReqNum, found
}
