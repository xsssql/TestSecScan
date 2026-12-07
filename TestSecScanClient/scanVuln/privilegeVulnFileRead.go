package scanVuln

import (
	"strconv"
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// ============================================================
// 任意文件读取检测（vuln-000017，2026-09-17 新增）
// ============================================================
// 检测思路：把"要读的文件路径"作为 payload 注入请求里的每个参数位置（query / form / json 嵌套 /
// 表单内嵌 JSON），若响应里回显出该文件的内容特征，即判定存在任意文件读取。
//
// **payload 的两个来源**（用户要求：内置清单放专项规则里方便增删，同时必须留接口给 AI 临时操纵）：
//  1. 漏洞模板的「专项漏洞规则」里 match=fileread 的 keyword：换行分隔的文件路径清单，
//     用户在 GUI「专项漏洞规则」面板直接增删（改模板本身）；
//  2. `ScannerOption.ExtraPayloads`：**仅本次调用生效**的临时增删（AI 经 builtin_detect 的
//     extra_payloads 传入）——前缀 `-` 表示"本次排除该路径"（临时删），其余为"追加"（临时增）；
//     两条路径都**不落库、不改模板**（ExtraPayloads 是每次调用的入参，见 conf.BuiltinDetectRequest）。
//
// 命中判定：
//   - 已知文件用强特征（passwd 的 root:x:0:0:、shadow 的 root:$、hosts 的 127.0.0.1+localhost、
//     environ 的 PATH=、win.ini 的 [fonts]、boot.ini 的 [boot loader]）；
//   - 未知路径（多为 AI 临时追加）走通用判定：与 404 基线不同 + 响应不是 HTML 文档 + 有实际内容，
//     命中关键字取响应正文首个非空行，匹配公式里标注"通用判定"便于人工复核。
//
// 与其他特权检测一致：命中后把实际命中的特征子串写入高亮数据，完整请求/响应作为证明数据包上报。

// fileReadScan vuln-000017 任意文件读取检测入口
func (s *Scanner) fileReadScan() (int64, bool) {
	baseReq := s.buildBaseRequest()
	if baseReq == nil {
		return s.privReqNum, false
	}
	// 建立该域名 404 基线（排除误报：把"任何参数都返回同一个页面"的情况挡掉）
	s.ensureNotFoundBaseline(baseReq)

	// 1. 生效 payload 清单 = 模板专项规则（内置清单） + 本次临时增删
	payloads, added, removed := s.fileReadPayloads()
	if len(payloads) == 0 {
		conf.TaskWarn(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-01"}, "",
			s.baseURL)
		return s.privReqNum, false
	}
	conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-02"}, "",
		s.baseURL, fileReadHintForLog(payloads, 6), fileReadHintForLog(added, 6), fileReadHintForLog(removed, 6))

	// 2. 提取可注入参数点
	targets := s.buildSqliTargets(baseReq)
	if len(targets) == 0 {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-03"}, "",
			s.baseURL, baseReq.Method)
		return s.privReqNum, false
	}

	// 3. 逐参数点 × 逐 payload 探测（参数点确认一个即换下一个参数点）
	found := false
	hitParams := make([]string, 0, len(targets))
	hitFiles := make([]string, 0, len(payloads))
	for _, t := range targets {
		if s.isClosed.Load() {
			break
		}
		for _, payload := range payloads {
			if s.isClosed.Load() {
				break
			}
			req := s.buildInjectedReq(baseReq, t, payload)
			resp, _ := s.sqliRequest(req)
			if resp == nil {
				continue
			}
			// 与 404 基线相似 → 不是文件内容（应用统一错误页/回首页）
			if s.isNotFoundBody(resp.Body) {
				continue
			}
			body := s.respBodyText(resp) // 任务级页面编码：文件读取的敏感内容特征需按站点编码解码
			keys, ruleNote := fileReadHitSignature(payload, body)
			if len(keys) == 0 {
				continue
			}
			found = true
			hitParams = append(hitParams, t.ParamType+":"+strings.Join(t.ParamPath, "."))
			hitFiles = append(hitFiles, payload)
			s.addPrivHitKeyword(keys...)
			s.setPrivHitText(body, keys, 200)
			s.privHitMatchRule = "任意文件读取：参数[" + t.ParamType + ":" + strings.Join(t.ParamPath, ".") +
				"] 注入路径[" + payload + "] 后响应回显文件内容特征[" + strings.Join(keys, ",") + "]" + ruleNote
			conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-04"}, "",
				s.baseURL, payload)
			break
		}
	}

	if found {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-05"}, "",
			s.baseURL, strings.Join(hitFiles, ","), strings.Join(hitParams, ","), s.privReqNum)
	} else {
		conf.TaskInfo(s.opt.TaskIde, conf.LogOption{TargetUUID: s.opt.UUID, LangKey: "scan.fileRead-06"}, "",
			s.baseURL, s.privReqNum)
	}
	return s.privReqNum, found
}

// fileReadPayloads 计算本次生效的文件路径清单
// 返回 (生效清单, 本次临时新增, 本次临时排除)
func (s *Scanner) fileReadPayloads() ([]string, []string, []string) {
	base := fileReadTemplatePaths(s.opt.VulnForm)
	return mergeFileReadPayloads(base, s.opt.ExtraPayloads)
}

// fileReadTemplatePaths 提取漏洞模板「专项漏洞规则」里的内置文件清单
// 约定：match=fileread 的规则，keyword 为换行分隔的文件路径；isOpen=false 的规则跳过。
func fileReadTemplatePaths(form *conf.VulnFormYaml) []string {
	var paths []string
	if form == nil {
		return paths
	}
	for _, mr := range form.MatchRules {
		for _, rule := range mr.SpecialRules {
			if !strings.EqualFold(strings.TrimSpace(rule["match"]), "fileread") {
				continue
			}
			if !ruleOpen(rule) {
				continue
			}
			for _, line := range strings.Split(rule["keyword"], "\n") {
				if p := strings.TrimSpace(line); p != "" {
					paths = append(paths, p)
				}
			}
		}
	}
	return paths
}

// mergeFileReadPayloads 合并"模板内置清单"与"本次临时增删"（纯函数，便于单测）
//
// extra 约定（AI 侧接口）：
//   - 普通项 = 临时追加该路径；
//   - 以 `-` 开头（如 `-/etc/shadow`、`-../../etc/passwd`）= 本次临时**排除**该路径
//     （按去掉 `-` 后的原文精确匹配；`-` 不是合法路径开头，故不会与真实路径冲突）；
//   - 两种操作都只影响本次调用，不修改模板、不落库。
func mergeFileReadPayloads(base, extra []string) (list, added, removed []string) {
	// 先算排除集合（临时删）
	exclude := map[string]bool{}
	for _, e := range extra {
		e = strings.TrimSpace(e)
		if strings.HasPrefix(e, "-") && len(e) > 1 {
			exclude[strings.TrimSpace(e[1:])] = true
		}
	}
	seen := map[string]bool{}
	push := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] || exclude[p] {
			return
		}
		seen[p] = true
		list = append(list, p)
	}
	for _, p := range base {
		if strings.TrimSpace(p) != "" && exclude[strings.TrimSpace(p)] {
			removed = append(removed, strings.TrimSpace(p))
			continue
		}
		push(p)
	}
	for _, p := range extra {
		e := strings.TrimSpace(p)
		if e == "" || strings.HasPrefix(e, "-") {
			continue
		}
		if !seen[e] {
			added = append(added, e)
		}
		push(e)
	}
	return dedupeStrings(list), dedupeStrings(added), dedupeStrings(removed)
}

// fileReadHitSignature 判定响应是否回显了目标文件的内容特征
// 返回 (命中关键字列表[响应原文字串，用于高亮], 匹配公式补充说明)；未命中返回 (nil, "")
func fileReadHitSignature(payload, body string) ([]string, string) {
	lp := strings.ToLower(strings.TrimSpace(payload))
	lb := strings.ToLower(body)
	known := true // payload 是否命中"已知文件"分支（未命中才允许走通用判定，避免把已知文件的异常响应误判为命中）

	switch {
	case strings.Contains(lp, "passwd"):
		if strings.Contains(body, "root:x:0:0:") {
			return []string{"root:x:0:0:"}, ""
		}
		if strings.Contains(lb, ":/bin/") && strings.Contains(lb, "nologin") {
			return []string{":/bin/", "nologin"}, ""
		}
	case strings.Contains(lp, "shadow"):
		if strings.Contains(body, "root:$") {
			return []string{"root:$"}, ""
		}
	case strings.Contains(lp, "hosts"):
		if strings.Contains(body, "127.0.0.1") && strings.Contains(lb, "localhost") {
			return []string{"127.0.0.1", "localhost"}, ""
		}
	case strings.Contains(lp, "environ"):
		hasPath := strings.Contains(body, "PATH=")
		hasEnv := strings.Contains(body, "HOSTNAME=") || strings.Contains(body, "HTTP_") || strings.Contains(body, "PWD=")
		if hasPath && hasEnv {
			return []string{"PATH="}, ""
		}
	case strings.Contains(lp, "win.ini"):
		if strings.Contains(lb, "[fonts]") {
			return []string{"[fonts]"}, ""
		}
		if strings.Contains(lb, "for 16-bit app support") {
			return []string{"for 16-bit app support"}, ""
		}
	case strings.Contains(lp, "boot.ini"):
		if strings.Contains(lb, "[boot loader]") {
			return []string{"[boot loader]"}, ""
		}
		if strings.Contains(lb, "multi(0)disk(0)") {
			return []string{"multi(0)disk(0)"}, ""
		}
	default:
		known = false
	}
	if known {
		return nil, ""
	}

	// 通用判定（AI 临时追加的未知路径）：非 HTML 文档 + 有实际内容
	// 说明：与 404 基线的比对由调用方完成；这里只判"看起来是文件内容而不是应用页面"。
	head := lb
	if len(head) > 512 {
		head = head[:512]
	}
	if strings.Contains(head, "<html") || strings.Contains(head, "<!doctype") || strings.Contains(head, "<head") {
		return nil, ""
	}
	line := firstNonEmptyLine(body)
	if len(strings.TrimSpace(line)) < 8 {
		return nil, ""
	}
	return []string{line}, "（AI 临时追加路径，通用判定：响应非 HTML 文档且与 404 基线不同——建议人工复核）"
}

// firstNonEmptyLine 取正文首个非空行（截断到 60 字符），作为通用判定的高亮关键字
func firstNonEmptyLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			r := []rune(line)
			if len(r) > 60 {
				return string(r[:60])
			}
			return line
		}
	}
	return ""
}

// fileReadHintForLog 供日志/工具输出展示的清单摘要（截断，避免把上百条路径全打到日志里）
func fileReadHintForLog(list []string, max int) string {
	if max <= 0 || len(list) <= max {
		return strings.Join(list, ",")
	}
	return strings.Join(list[:max], ",") + "...(共" + strconv.Itoa(len(list)) + "条)"
}
