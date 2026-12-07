package scanVuln

import (
	"fmt"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// XSS 跨站脚本-存储型检测（vuln-000014，2026-09-10 由原 vuln-000002 综合检测拆分）
// ============================================================
// 检测思路（存储型 XSS 标准检测法：提交 → 二次访问验证持久化）：
//   1. 向每个可注入参数提交含唯一随机标记的 HTML 执行 payload；
//   2. 随后**重新请求原始页面（本次请求不带任何 payload）**；
//   3. 若 payload 在二次响应中被"完整原样"反射且处于可执行上下文——由于二次请求根本
//      没有携带 payload，它不可能来自 URL 回显，只能是提交时被服务端持久化后再输出——
//      即证明存储型 XSS；
//   4. 命中后把持久化输出的 payload 写入高亮数据（GUI 响应包金黄高亮）。
// 证明强度：二次响应中的反射与本次注入请求无关，误报率远低于单次反射判定。

// xssStoredScan vuln-000014 存储型 XSS 检测入口
func (s *Scanner) xssStoredScan() (int64, bool) {
	// 构造基础请求（带代理/超时等任务配置）
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	s.ensureNotFoundBaseline(baseReq)

	// 提取可注入参数点（与 SQLi/反射型 XSS 共用同一参数提取逻辑）
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-01"}, "", s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	payloads := s.xssPayloadsForSeed()
	// 存储型验证成本高（会在目标站点留下持久化内容）：每个参数点最多尝试 2 个 payload，
	// 优先 <script>（正文上下文）与 "><script>（属性逃逸上下文）两种形态
	probePayloads := make([]string, 0, 2)
	for _, template := range payloads {
		if strings.HasPrefix(template, "<script>") || strings.HasPrefix(template, `">`) {
			probePayloads = append(probePayloads, template)
		}
		if len(probePayloads) >= 2 {
			break
		}
	}
	if len(probePayloads) == 0 {
		probePayloads = payloads[:1]
	}

	found := false
	hitParam := ""
	jsonEndpoint := false
	marker := sqliRandInt()
loop:
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		paramName := t.ParamType + ":" + strings.Join(t.ParamPath, ".")
		for _, template := range probePayloads {
			payload := fmt.Sprintf(template, marker)
			// 1. 提交 payload（写入服务端）
			submitReq := s.buildInjectedReq(baseReq, t, payload)
			if resp, _ := s.sqliRequest(submitReq); resp == nil {
				continue
			}
			// 2. 重新请求原始页面（本次请求不带任何 payload）
			revisitReq := s.buildBaseRequest()
			if revisitReq == nil {
				break loop
			}
			resp2, _ := s.sqliRequest(revisitReq)
			if resp2 == nil {
				continue
			}
			// 3. 二次响应中原样出现且可执行 → 服务端持久化输出 → 存储型 XSS
			body := string(resp2.Body)
			// JSON 接口（含 Content-Type 缺失但 body 为合法 JSON）不会渲染为 HTML：
			// payload 被持久化后回显在 JSON 字段里不构成 XSS，整轮检测直接结束
			if xssResponseIsJSON(resp2, body) {
				jsonEndpoint = true
				break loop
			}
			if pos := xssReflectionExecutable(body, payload); pos >= 0 {
				found = true
				hitParam = paramName
				// 命中关键字金黄高亮：持久化输出的 payload（补充 URL 编码形态高亮提交请求包）
				s.addPrivHitKeyword(payload)
				s.setPrivHitText(body, []string{payload}, 200)
				break loop
			}
		}
	}

	if found {
		s.privHitMatchRule = "XSS存储检测：提交唯一标记 payload 后，重新请求原始页面（本次请求不带 payload），payload 仍被完整原样输出且处于可执行上下文——输出与本次请求无关，证明 payload 已被服务端持久化，命中参数点：" + hitParam
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-02"}, "", s.baseURL, hitParam, s.privReqNum)
	}
	if jsonEndpoint {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.xss-05"}, "", s.baseURL)
	}
	return s.privReqNum, found
}
