package scanVuln

import (
	"encoding/json"
	"net/url"
	"strings"

	conf "github.com/TestSecScanClient/confType"
	T "github.com/xsssql/tools/tools"
)

// ============================================================
// 未授权访问检测引擎（vuln-000003）
// ============================================================
// ============================================================
// 未授权访问检测（vuln-000003）
// ============================================================

// authHeaderNames 常见认证相关协议头（移除这些头后重放请求判断是否仍可访问）
var authHeaderNames = []string{
	"Authorization", "Cookie", "X-Token", "X-Auth-Token", "Token",
	"X-Access-Token", "X-Api-Key", "API-Key", "ApiKey", "Session",
	"X-Session-Id", "X-Request-Token", "X-CSRF-Token",
}

// authBodyKeys 常见认证相关 Body 参数（form 或 JSON 字段）
var authBodyKeys = []string{
	"token", "access_token", "accessToken", "api_key", "apiKey", "apikey",
	"auth", "auth_token", "session", "sessionid", "password", "pwd",
	"csrf", "_token", "authenticity_token", "sid",
}

// unauthorizedAccessScan 检测未授权访问漏洞
// 检测思路：
//  1. 携带认证信息（token/cookie/auth头等）的原始请求 → 记录认证响应；
//  2. 移除/清空协议头、Cookie、Body 中的认证信息后重放 → 记录无认证响应；
//  3. 两侧响应必须都是 200 且响应体非空：401/403 是服务端拒绝访问（鉴权生效）的证据，
//     3xx/5xx 也没有可比的业务内容，一律不判定；
//  4. 若"无认证响应"与"认证响应"高度相似（返回同样的业务数据），则存在未授权访问；
//  5. 排除"无认证时返回404页"的情况（站点刻意隐藏接口，属于有鉴权）；
//  6. 认证响应本身是404页时无有效内容可对比，也不判定。
func (s *Scanner) unauthorizedAccessScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	// 建立该域名404基线（随机访问不存在的页面），用于排除"隐藏接口返回404"的误报
	s.ensureNotFoundBaseline(baseReq)

	// 1. 带认证的原始请求 → 基线响应（保存证明快照）
	authResp, _ := s.sqliRequest(baseReq)
	if authResp == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-03"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 2. 移除认证信息后重放
	noAuthReq := s.stripAuthFromRequest(baseReq)
	noChange := noAuthReq == nil ||
		(noAuthReq.Headers == baseReq.Headers &&
			noAuthReq.Cookie == baseReq.Cookie &&
			string(noAuthReq.PostData) == string(baseReq.PostData))
	if noChange {
		// 请求中没有任何认证信息可移除，无法检测
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-01"}, "", s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}
	noAuthResp, _ := s.sqliRequest(noAuthReq)
	if noAuthResp == nil {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-03"}, "",
			s.baseURL, baseReq.Method+"(无认证)")
		return s.privReqNum, false
	}

	// 3. 状态码闸门：仅"认证/无认证两侧都是 200 且响应体非空"才允许进入相似度对比。
	//    401/403 本身就是服务端拒绝访问（鉴权生效）的证据，必须先于相似度对比排除——
	//    否则某些站点对未认证请求返回统一的 401 提示页，两侧内容高度相似时会被误报为未授权访问。
	if !unauthorizedRespEligible(authResp) || !unauthorizedRespEligible(noAuthResp) {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-06"}, "",
			s.baseURL, authResp.StatusCode, noAuthResp.StatusCode)
		return s.privReqNum, false
	}

	// 4. 相似度对比：无认证响应 ≈ 认证响应 → 未授权访问
	sim := bodySimilarity(noAuthResp.Body, authResp.Body)
	conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-04"}, "",
		s.baseURL, len(authResp.Body), len(noAuthResp.Body), sim)
	if sim < 0.85 {
		// 无认证时内容明显不同 → 存在鉴权
		return s.privReqNum, false
	}

	// 5. 排除"无认证返回404页"（站点刻意隐藏接口，属于有鉴权）
	if s.isNotFoundBody(noAuthResp.Body) {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-05"}, "",
			s.baseURL, "无认证返回404页,判定为有鉴权")
		return s.privReqNum, false
	}
	// 6. 认证响应本身是404页 → 无有效内容可对比，不判定
	if s.isNotFoundBody(authResp.Body) {
		conf.TaskDebug(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-05"}, "",
			s.baseURL, "认证响应为404页,无有效内容对比")
		return s.privReqNum, false
	}

	// 命中未授权访问
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.unauthorized-02"}, "", s.baseURL, s.privReqNum)
	return s.privReqNum, true
}

// unauthorizedRespEligible 未授权访问检测的响应准入条件（2026-10-30）：
// 只有状态码 200 且响应体非空的响应才参与"认证 vs 无认证"的相似度对比。
//
// 为什么必须限制状态码：
//   - 401/403 是服务端明确拒绝访问的证据，本身就是"有鉴权"的判定依据。若放行，
//     同一站点对认证/未认证请求返回同一张 401 提示页时，相似度会很高而被误报；
//   - 3xx（跳登录页）、5xx 等同样没有可比的业务数据，不属于"未授权即可访问"；
//   - 响应体为空（如 204）会让 bodySimilarity 恒等于 1，必须排除以免误报。
func unauthorizedRespEligible(resp *T.HttpResponse) bool {
	return resp != nil && resp.StatusCode == 200 && len(resp.Body) > 0
}

// stripAuthFromRequest 移除请求中的认证信息（协议头 + Cookie + Body 参数）
// 用于未授权访问检测：把 token/cookie/auth 等替换为空后重放请求。
func (s *Scanner) stripAuthFromRequest(req *T.HttpRequest) *T.HttpRequest {
	newReq := new(T.HttpRequest)
	*newReq = *req

	// 1. 移除认证相关协议头
	if req.Headers != "" {
		var kept []string
		for _, line := range strings.Split(req.Headers, "\n") {
			line = strings.TrimRight(line, "\r")
			idx := strings.IndexByte(line, ':')
			name := ""
			if idx > 0 {
				name = strings.TrimSpace(line[:idx])
			}
			if name != "" && isAuthHeaderName(name) {
				continue // 移除认证头
			}
			kept = append(kept, line)
		}
		newReq.Headers = strings.Join(kept, "\n")
	}

	// 2. Cookie 清空（会话标识）
	newReq.Cookie = ""

	// 3. 移除 Body 中的认证参数（form 或 JSON）
	if len(req.PostData) > 0 {
		lowerHeaders := strings.ToLower(req.Headers)
		bodyStr := string(req.PostData)
		if strings.Contains(lowerHeaders, "content-type: application/json") {
			// JSON Body：删除认证字段
			var m map[string]interface{}
			if json.Unmarshal(req.PostData, &m) == nil {
				changed := false
				for _, k := range authBodyKeys {
					if _, ok := m[k]; ok {
						delete(m, k)
						changed = true
					}
				}
				if changed {
					if b, err := json.Marshal(m); err == nil {
						newReq.PostData = b
					}
				}
			}
		} else if strings.Contains(bodyStr, "=") && !strings.Contains(bodyStr, " ") {
			// 表单 Body：删除认证参数
			if values, err := url.ParseQuery(bodyStr); err == nil {
				for _, k := range authBodyKeys {
					values.Del(k)
				}
				newReq.PostData = []byte(values.Encode())
			}
		}
	}

	return newReq
}

// isAuthHeaderName 判断协议头名是否为认证相关
func isAuthHeaderName(name string) bool {
	lower := strings.ToLower(name)
	for _, h := range authHeaderNames {
		if strings.EqualFold(lower, strings.ToLower(h)) {
			return true
		}
	}
	// 兜底：包含 token/auth/session/key 等关键字的头视为认证相关
	return strings.Contains(lower, "token") ||
		strings.Contains(lower, "auth") ||
		strings.Contains(lower, "session") ||
		strings.Contains(lower, "apikey") ||
		strings.Contains(lower, "api-key")
}
