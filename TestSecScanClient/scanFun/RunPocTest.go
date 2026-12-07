package scanFun

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecScanClient/scanVuln/gopoc"
	"github.com/TestSecScanClient/scanVuln/wasmScan"
)

// RunPocTest 扫描节点执行统一测试验证（测试验证标签页，yaml/go 共用）
// GUI → 控制器 → 扫描节点：解析请求包构造 Flow，按 PocType 分发执行，回传 RunPocTestResult
func RunPocTest(conn net.Conn, tcpData conf.TcpDataType) {
	var req conf.PocTestRequest
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &req); err != nil {
		sendPocTestResult(conn, tcpData, conf.PocTestResult{
			VulnIde: req.VulnIde, Success: false, Error: fmt.Sprintf("解析测试请求失败: %v", err),
		})
		return
	}

	result := conf.PocTestResult{VulnIde: req.VulnIde}

	// 解析请求包 → Flow（未填请求包时用 TargetURL）
	flow := buildTestFlowFromRequest(&req)
	if flow == nil || flow.URL == "" {
		result.Success = false
		result.Error = "未提供有效的请求包或目标 URL"
		sendPocTestResult(conn, tcpData, result)
		return
	}
	// go/wasm 模板不经过 yaml 引擎：把「请求包配置 > 附加协议头」在测试验证时也合并进流量包，
	// 与任务扫描口径一致（yaml 由 Scanner 按步骤合并，不能在这里预合并，否则后续步骤的头会串到前面的步骤）。
	if req.VulnForm != nil && isNonYamlPocType(req.PocType) {
		scanVuln.MergePocAdditionalHeaders(flow, req.VulnForm)
	}

	timeout := time.Duration(req.Timeout) * time.Second
	if req.Timeout <= 0 {
		timeout = 30 * time.Second
	}

	// 全流程计时（2026-11-10）：GUI 运行结果信息栏展示"总用时"
	runStart := time.Now()

	switch strings.ToLower(req.PocType) {
	case "go":
		// GO 模板：yaegi 解释执行
		opts := gopoc.GoPocRunOpts{
			Config:         map[string]string{"target": flow.URL},
			Timeout:        timeout,
			IgnoreCertErrs: true,
			AllowRedirects: true,
		}
		findings, logs, httpCount, err := gopoc.RunGoPoc(req.GoSource, flow, opts)
		result.Findings = findings
		result.Logs = logs
		result.HttpCount = httpCount
		result.Found = len(findings) > 0
		if err != nil {
			result.Success = false
			result.Error = err.Error()
		} else {
			result.Success = true
		}

	case "wasm":
		// WASM 模板：wazero 运行时执行（从本地已加载的 verified wasm POC 取二进制）
		form, ok := conf.GConf.POC.GoPoc[req.VulnIde]
		if !ok || form.WasmDirPath == "" {
			result.Success = false
			result.Error = "本地未找到该 WASM POC 或未通过签名验证"
			sendPocTestResult(conn, tcpData, result)
			return
		}
		poc, lerr := wasmScan.LoadOneWasmPoc(form.WasmDirPath)
		if lerr != nil || poc.SignStatus != wasmScan.SignVerified {
			result.Success = false
			result.Error = "WASM POC 签名验证未通过，禁止执行"
			sendPocTestResult(conn, tcpData, result)
			return
		}
		rr := wasmScan.RunWasmPoc(poc, *gopoc.FlowToGoFlow(flow), wasmScan.RunOpts{
			Timeout: timeout,
		})
		result.Findings = rr.Findings
		result.Logs = rr.Logs
		result.HttpCount = rr.HttpCount
		result.Found = len(rr.Findings) > 0
		if rr.Error != "" {
			result.Success = false
			result.Error = rr.Error
		} else {
			result.Success = true
		}

	case "yaml", "":
		// YAML 模板：走 Scanner 引擎（静默模式，不向控制器上报，结果回传测试）
		if req.VulnForm == nil {
			result.Success = false
			result.Error = "yaml 类型缺少漏洞模板"
			sendPocTestResult(conn, tcpData, result)
			return
		}
		var hookRules *conf.HookRules = new(conf.HookRules)
		hookRules.Rules = make([]conf.HookList, 0)
		scanVuln.DeepCopyHookRules(hookRules)

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		scanner, err := scanVuln.NewScanner(scanVuln.ScannerOption{
			ParentCtx:        ctx,
			VulnForm:         req.VulnForm,
			Flow:             flow,
			TaskIde:          "poctest-" + req.VulnIde,
			UUID:             tcpData.Command4Str,
			Timeout:          req.Timeout,
			MaxRetry:         0,
			Proxy:            strings.TrimSpace(req.Proxy), // 任务安全测试代理（AI 派单时由控制器注入）
			HookRules:        hookRules,
			IgnoreCertErrors: true,
			AllowRedirects:   true,
			SilentReport:     true, // 测试验证不写入漏洞库
			MaxPayloads:      req.MaxPayloads,
		})
		if err != nil {
			result.Success = false
			result.Error = fmt.Sprintf("创建扫描器失败: %v", err)
			sendPocTestResult(conn, tcpData, result)
			return
		}
		packageNum, found, runErr := scanner.Run()
		result.HttpCount = packageNum
		result.Found = found
		result.HitPayload = scanner.HitPayload()
		if runErr != nil {
			result.Success = false
			result.Error = runErr.Error()
		} else {
			result.Success = true
		}
		// 逐包回传（AI 派单 / GUI 测试验证 WantExchanges=true）：带上每一步的真实请求/响应原文，
		// 让调用方能"自己看响应做判定"，而不是只收到一个 true/false。
		if req.WantExchanges {
			result.Exchanges = buildPocTestExchanges(scanner, req.MaxExchangeBytes)
		}
		// 判定过程回传（2026-11-10）：逐条匹配规则留痕 + 命中高亮关键字，
		// GUI 运行结果据此渲染"匹配第几组规则是否成功 / 判断条件 / 对比值"胶囊与返回包金黄高亮。
		result.MatchEvidence = scanner.MatchEvidence()
		result.HitKeywords = scanner.PocHitKeywords()
		if packageNum == 0 && runErr == nil {
			// 一次请求都没发出（模板没有请求步骤 / 执行条件不满足 / 全部步骤被门禁拦截）：
			// 只回 Success=true + HttpCount=0 会让用户完全不知道"为什么 0"，这里补一条说明进日志。
			result.Logs = append(result.Logs, "本次未发出任何 HTTP 请求：请检查模板的请求步骤配置（RequestConfigs）或步骤执行条件（ExecuteCondition）。")
		}
		// 读取静默模式捕获的命中明细
		if detail := scanner.LastFoundDetail(); detail != nil {
			result.Findings = append(result.Findings, conf.GoVulnFinding{
				Name:     detail.VulnName,
				Detail:   detail.IssueDescription,
				Evidence: detail.URL,
				Level:    rankToLevelText(detail.Rank),
				URL:      detail.URL,
			})
		}

	default:
		result.Success = false
		result.Error = "暂不支持该模板类型: " + req.PocType
	}

	result.TotalMs = time.Since(runStart).Milliseconds()
	sendPocTestResult(conn, tcpData, result)
}

// buildTestFlowFromRequest 从测试请求构造 Flow：
//  1. 优先解析请求包 RequestData（用户编辑后的原始报文）
//  2. 其次用选中的请求步骤 RequestConfigs[RequestIndex]（GUI"请求包"下拉同步的索引）
//  3. 最后用 TargetURL 兜底
func buildTestFlowFromRequest(req *conf.PocTestRequest) *conf.HttpCapturedFlow {
	if strings.TrimSpace(req.RequestData) != "" {
		return ParseRawRequestToFlow(req.RequestData, req.ForceHttps)
	}
	// 按 GUI 下发的请求步骤索引，从 yaml 模板取对应 RequestConfig 构造流量
	if req.VulnForm != nil && req.RequestIndex >= 0 && req.RequestIndex < len(req.VulnForm.RequestConfigs) {
		rc := req.VulnForm.RequestConfigs[req.RequestIndex]
		raw := buildRawRequestFromConfig(rc)
		if strings.TrimSpace(raw) != "" {
			flow := ParseRawRequestToFlow(raw, req.ForceHttps)
			// 2026-10-27 根修：模板的 RequestConfig.Url 通常是相对路径，且解析出的连接地址可能
			// 来自模板自带的 Host 头（如 CVE-2024-55591 的 Host: 127.0.0.1 本地绕过）——该头只是
			// 协议语义，不能当连接目标（会把请求打到 80 端口丢掉 TargetURL 的端口）。
			// TargetURL 提供时无条件以其 scheme://host:port 为连接基座，Host 头原样保留。
			if flow != nil {
				if base := strings.TrimSpace(req.TargetURL); base != "" {
					if bu, err := url.Parse(base); err == nil && bu.Host != "" {
						if u, err := url.Parse(flow.URL); err == nil {
							// 用 EscapedPath 而非 Path：Path 会把 %01 等百分号编码解码成原始控制字节，
							// 拼回 URL 字符串后对端/解析器无法还原（CVE-2006-3392 的 ..%01 穿越即因此打不出去）。
							p := u.EscapedPath()
							if p == "" {
								p = "/"
							}
							flow.URL = bu.Scheme + "://" + bu.Host + p
							if u.RawQuery != "" {
								flow.URL += "?" + u.RawQuery
							}
							flow.Domain = bu.Hostname()
						}
					}
				}
			}
			return flow
		}
	}
	if strings.TrimSpace(req.TargetURL) != "" {
		return &conf.HttpCapturedFlow{URL: req.TargetURL, Method: "GET"}
	}
	return nil
}

// buildRawRequestFromConfig 从 RequestConfig 构造原始请求报文（请求行 + 头 + 空行 + Body）
func buildRawRequestFromConfig(rc conf.RequestConfig) string {
	method := strings.TrimSpace(rc.Method)
	if method == "" {
		method = "GET"
	}
	urlPath := strings.TrimSpace(rc.Url)
	if urlPath == "" {
		urlPath = "/"
	}
	var sb strings.Builder
	sb.WriteString(method + " " + urlPath + " HTTP/1.1\n")
	// 附加协议头
	for _, line := range strings.Split(rc.Headers, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) != "" {
			sb.WriteString(line + "\n")
		}
	}
	sb.WriteString("\n")
	sb.WriteString(rc.PostData)
	return sb.String()
}

// rankToLevelText 数字等级转文本等级（4严重/3高危/2中危/1低危）
func rankToLevelText(rank string) string {
	switch strings.TrimSpace(rank) {
	case "4":
		return "critical"
	case "3":
		return "high"
	case "2":
		return "medium"
	case "1":
		return "low"
	}
	return "medium"
}

// isNonYamlPocType 非 yaml 引擎的模板类型（go 热加载 / wasm 插件）
func isNonYamlPocType(pocType string) bool {
	switch strings.ToLower(strings.TrimSpace(pocType)) {
	case "go", "wasm":
		return true
	}
	return false
}

// sendPocTestResult 回传测试验证结果给控制器，由控制器转发 GUI
func sendPocTestResult(conn net.Conn, tcpData conf.TcpDataType, result conf.PocTestResult) {
	_ = conf.Call.SendTcpDataJson(nil, "scan", "RunPocTestResult", "", tcpData.Command4Str, "RunPocTestResult", result)
}

// buildPocTestExchanges 把扫描器快照转成可回传的"逐包请求/响应原文"。
//
// 为什么要截断：一个模板可能有多步、每步响应可能几 MB；不截断会把 TCP 载荷与 AI 上下文
// 一起撑爆（AI 只需要看到足够判定的片段）。默认 8KB/报文，调用方可指定上限。
// 失败的步骤（Response=nil）也回传请求原文 —— "请求发了但没响应"本身就是判定依据。
func buildPocTestExchanges(scanner *scanVuln.Scanner, maxBytes int) []conf.PocTestExchange {
	snaps := scanner.Snapshots()
	if len(snaps) == 0 {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = defaultExchangeBytes
	}
	out := make([]conf.PocTestExchange, 0, len(snaps))
	for i, snap := range snaps {
		reqRaw := scanVuln.BuildRawRequestText(snap, "")
		ex := conf.PocTestExchange{
			Index:    i,
			URL:      snap.RequestURL,
			Method:   snap.RequestMethod,
			TimeMs:   snap.ElapsedMs,
			Request:  clipText(reqRaw, maxBytes),
			ReqBytes: len(reqRaw),
		}
		if snap.Response != nil {
			respRaw := scanVuln.BuildRawResponseText(snap.Response)
			ex.Response = clipText(respRaw, maxBytes)
			ex.StatusCode = snap.Response.StatusCode
			ex.RespBytes = len(respRaw)
		}
		out = append(out, ex)
	}
	return out
}

// defaultExchangeBytes 单个请求/响应报文的默认回传上限（字节）
const defaultExchangeBytes = 8 * 1024

// clipText 按字节截断（附截断标记）；已合法则原样返回
func clipText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := s[:max]
	// 回退到合法 UTF-8 边界，避免把多字节字符切一半（下游 JSON 编码会出替换符）
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "\n...(已截断，原文 " + strconv.Itoa(len(s)) + " 字节)"
}
