package scanFun

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln"
	"github.com/TestSecScanClient/scanVuln/wasmApp"
	T "github.com/xsssql/tools/tools"
)

// VerifyVuln 扫描节点收到控制器下发的"漏洞验证"请求
// 通过漏洞模板ID(VulnID)从本地 POC 库加载漏洞模板，重建目标流量包后重新执行一次 POC 扫描，
// 判断该漏洞当前是否仍然存在，并把验证结果(conf.VulnVerifyResult)回传给控制器，由控制器转发给 GUI。
func VerifyVuln(conn net.Conn, tcpData conf.TcpDataType) {
	const fn = "VerifyVuln"

	// 1. 解析控制器下发的漏洞明细
	var detail conf.VulnerabilityDetail
	if err := json.Unmarshal(tcpData.JsonCommandAndData.Data, &detail); err != nil {
		//漏洞验证请求解析漏洞明细json错误: %v 数据: %s
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-01"}, "", err, T.ToStr(tcpData.JsonCommandAndData.Data))
		return
	}

	// 2. 构建验证结果基础字段
	result := conf.VulnVerifyResult{
		TaskIde:  detail.TaskIde,
		VulnHash: detail.VulnHash,
		VulnName: detail.VulnName,
	}

	// 2.5 版本匹配类漏洞（VulnID=vuln-cvelib，2026-11-07）：本地 CVE 库版本区间匹配命中，
	// **不在 POC 库里**（此前点"验证漏洞"报"本地不存在该 POC"，用户报障）。验证语义 =
	// 重新探测目标、识别当前版本：节点本地没有 CVE 漏洞库（受影响区间在控制器），无法
	// 自证结论，只回传组件→版本观测值（VersionRecheck），最终判定由控制器重跑版本区间匹配。
	if strings.EqualFold(detail.VulnID, conf.CveLibVulnIde) {
		verifyCveLibVuln(conn, tcpData, detail, result)
		return
	}

	// 3. 从本地 POC 库加载漏洞模板（索引键为漏洞唯一标识符 VulnIde）
	conf.LTask.Lock()
	poc, ok := conf.GConf.POC.GoPoc[detail.VulnID]
	conf.LTask.Unlock()
	if !ok {
		// 2026-10-23：本地没有该 POC（典型场景：控制器上刚被删除）**不能**当成"未命中/已修复"——
		// 那是"没验证"而不是"验证后不存在"。回 ErrorCode，控制器跳过状态更新，GUI 明确提示。
		// 2026-11-07：POC 库没有 ≠ 无可验证——**插件产出**的漏洞（sqlmap/exttool 等，VulnID
		// 是插件自报标识）走插件重验证路径（见 verifyByPlugin）；插件也匹配不到才回 poc_missing。
		verr := verifyByPlugin(conn, tcpData, detail)
		if verr != pluginVerifyNotApplicable {
			return // 插件路径已给出结论（无论成功与否），不再走 POC 逻辑
		}
		result.ErrorCode = conf.VerifyErrPocMissing
		result.ErrorMessage = conf.LangStr("scan.VerifyVuln-06", "本地不存在该 POC（可能已被删除）")
		sendVerifyResult(conn, tcpData, result)
		return
	}
	// 特权漏洞（PrivilegeVuln=1）使用内置检测逻辑，允许没有 yaml 请求配置；
	// Go/WASM 模板（PocType=go/wasm，2026-11-07 新增支持）走各自的解释器/运行时执行，
	// 同样没有 yaml 请求配置——三类都不走下方 yaml 引擎路径；
	// 普通 yaml 漏洞则必须有请求步骤才能验证（缺配置同样属于"无法验证"，不是"已修复"）
	if poc.PrivilegeVuln != 1 {
		pocType := strings.ToLower(strings.TrimSpace(poc.PocType))
		if pocType == "go" || pocType == "wasm" {
			// Go 热加载 / WASM 模板：用重建的目标流量包把模板重跑一遍（与扫描同链路）
			flow := rebuildVerifyFlow(detail)
			found, vErr := scanVuln.VerifyPocOnce(poc, flow, detail.TaskIde, tcpData.Command4Str,
				taskSecTestProxy(detail.TaskIde), 15, 3)
			if vErr != nil {
				//验证没跑成 ≠ 已修复
				result.ErrorCode = conf.VerifyErrFailed
				result.ErrorMessage = vErr.Error()
				sendVerifyResult(conn, tcpData, result)
				return
			}
			if found {
				result.Found = true
				result.Rank = detail.Rank
				if result.Rank == "" {
					result.Rank = "4"
				}
			} else {
				result.Found = false
				result.Rank = "fixed"
			}
			//任务[%s]验证漏洞[%s]目标[%s]完成,命中结果: %s
			conf.TaskInfo(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-04"}, "", detail.VulnName, detail.URL, T.ToStr(found))
			sendVerifyResult(conn, tcpData, result)
			return
		}
		// 主机组件模板漏洞（vuln-host-comp-*，2026-11-07 用户需求）：模板无 yaml 请求配置，
		// 验证语义 = 按 HostProbe 对目标重新探针 + 模板规则预演（识别/产品特征/版本区间）。
		// 节点本地有完整模板与判定规则，可直接给出结论（与 cvelib 复检不同，无需控制器判定）。
		if poc.HostProbe != nil && strings.HasPrefix(strings.ToLower(detail.VulnID), "vuln-host-comp-") {
			verifyHostCompVuln(conn, tcpData, detail, result, poc)
			return
		}
		if len(poc.RequestConfigs) == 0 {
			result.ErrorCode = conf.VerifyErrPocUnavailable
			result.ErrorMessage = conf.LangStr("scan.VerifyVuln-07", "该 POC 缺少请求配置，无法重新执行验证")
			sendVerifyResult(conn, tcpData, result)
			return
		}
	}

	// 4. 根据漏洞明细重建目标流量包（还原 URL/方法/域名/协议头/Body）
	flow := rebuildVerifyFlow(detail)

	// 5. 深拷贝全局 Hook 规则（与正式扫描保持一致）
	var hookRules *conf.HookRules = new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	scanVuln.DeepCopyHookRules(hookRules)

	// 6. 创建扫描器并重新执行一次 POC 扫描
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	scanner, err := scanVuln.NewScanner(scanVuln.ScannerOption{
		ParentCtx: ctx,
		VulnForm:  &poc,
		Flow:      &flow,
		TaskIde:   detail.TaskIde,
		UUID:      tcpData.Command4Str, // 回信UUID，用于日志推送目标
		Timeout:   15,                  // 验证请求超时时间（秒）
		MaxRetry:  0,                   // 验证不重试，保持快速响应
		// 任务"安全测试代理设置"（2026-09-17 修复）：此前硬编码空串 = **绕过任务代理直连**。
		// 目标只有经代理可达时（内网/白名单场景），直连会失败并被判成"漏洞已修复"——
		// 与用户明确要求（"只要跟这个任务有关的所有网络请求必须使用这个"）直接冲突。
		Proxy:            taskSecTestProxy(detail.TaskIde),
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		ScanSeed:         3, // 验证时使用中等扫描深度，保证检测充分又不至于过慢
		// VerifyMode（2026-11-07）：验证只发一针，反连回包到达延迟相对显著——
		// DNSLog 等反连类特权检测放宽等待窗口（命中等待 4s→10s、确认轮 3→5），
		// 降低"目标还在但窗口内没等到回连"的误判（真机报障：验证 DNSLog 反连检测误报已修复）
		VerifyMode: true,
		// SilentReport（2026-11-07，验证数据包需求）：命中不上报 SaveScanVuln（验证结论由
		// VerifyVulnResult 通道回传），改为 LastFoundDetail().Requests 取本次验证实际收发的
		// 数据包，随验证结果回传控制器落"验证漏洞数据包"（GUI 下拉切换展示）
		SilentReport: true,
	})
	if err != nil {
		//任务[%s]创建验证扫描器失败,漏洞[%s]错误: %v
		_ = conf.TaskError(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-02"}, fn, detail.VulnName, err)
		// 创建不出扫描器 = 验证没跑，不能落"已修复"
		result.ErrorCode = conf.VerifyErrFailed
		result.ErrorMessage = err.Error()
		sendVerifyResult(conn, tcpData, result)
		return
	}

	// 7. 执行扫描，根据命中结果填充验证状态
	_, found, runErr := scanner.Run()
	// 验证数据包（2026-11-07）：SilentReport 模式下命中时 LastFoundDetail 携带本次验证
	// 实际收发的请求/响应（含反连等待后的最终包）；未命中时 Scanner 无快照，数据包留空
	if d := scanner.LastFoundDetail(); d != nil && len(d.Requests) > 0 {
		result.VerifyRequests = d.Requests
	}
	if runErr != nil {
		//任务[%s]验证漏洞[%s]扫描执行错误: %v
		_ = conf.TaskError(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-03"}, fn, detail.VulnName, runErr)
		// 执行异常且没命中：没有"未再命中"这个结论，回 ErrorCode 让控制器别把漏洞改成已修复。
		if !found {
			result.ErrorCode = conf.VerifyErrFailed
			result.ErrorMessage = runErr.Error()
			sendVerifyResult(conn, tcpData, result)
			return
		}
	}

	if found {
		// 漏洞仍存在：恢复为原始风险等级
		result.Found = true
		result.Rank = detail.Rank
		if result.Rank == "" {
			result.Rank = "4" // 兜底，无法确认时按严重处理
		}
	} else {
		// 漏洞已修复
		result.Found = false
		result.Rank = "fixed"
	}

	//任务[%s]验证漏洞[%s]目标[%s]完成,命中结果: %s
	conf.TaskInfo(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-04"}, "", detail.VulnName, detail.URL, T.ToStr(found))

	sendVerifyResult(conn, tcpData, result)
}

// sendVerifyResult 将漏洞验证结果回传给控制器
// Command4Str 为发起验证的 GUI 节点 UUID，控制器收到后据此把结果转发给对应的 GUI。
func sendVerifyResult(conn net.Conn, tcpData conf.TcpDataType, result conf.VulnVerifyResult) {
	err := conf.Call.SendTcpDataJson(conn, "scan", "VerifyVulnResult", "", tcpData.Command4Str, "VerifyVulnResult", result)
	if err != nil {
		//漏洞[%s]验证结果回传控制器失败: %v
		_ = conf.LogError(conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-05"}, "", result.VulnName, err)
	}
}

// verifyCveLibVuln 版本匹配类漏洞（VulnID=vuln-cvelib）的重新验证（2026-11-07，见 CLAUDE.md 3.x）：
// 漏洞明细的 HttpMethod 区分两条复检链路——
//   - WEB-FINGERPRINT（控制器 Web 画像 × CVE 库匹配）：对目标域名重跑一次轻量指纹探测
//     （scanVuln.WebCveLibRecheck，与主动指纹探测同路径口径）；
//   - HOST-SCAN（主机资产组件 × CVE 库匹配）：解析 tcp://host:port 后按组件模板重探测
//     （与 buildHostRowsPorts 组件探测同链路）。
//
// 两条链路都只回传"组件→版本"观测值（VersionRecheck + ErrorCode=cve_lib_recheck），
// 结论由控制器按本地 CVE 库重跑版本区间匹配得出；探测不出任何版本 → 同样回中间态
// （空观测值），控制器按"无法确认"处理，绝不误标"已修复"。
func verifyCveLibVuln(conn net.Conn, tcpData conf.TcpDataType, detail conf.VulnerabilityDetail, result conf.VulnVerifyResult) {
	observed := map[string]string{}
	var verifyPkts []conf.RequestData
	if strings.EqualFold(strings.TrimSpace(detail.HttpMethod), "WEB-FINGERPRINT") {
		// Web 画像链路：detail.URL 即域名（http://host:port），复检代理沿用任务安全测试代理
		observed, verifyPkts = scanVuln.WebCveLibRecheckPackets(detail.TaskIde, detail.URL, taskSecTestProxy(detail.TaskIde), 0)
	} else {
		observed, verifyPkts = hostCveLibRecheckPackets(detail)
	}
	result.VerifyRequests = verifyPkts

	//任务[%s]版本匹配漏洞[%s]复检: 目标[%s] 观测组件版本 %v
	conf.TaskInfo(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-10"}, "",
		detail.VulnName, detail.URL, observed)

	result.ErrorCode = conf.VerifyErrCveLibRecheck
	result.VersionRecheck = observed
	sendVerifyResult(conn, tcpData, result)
}

// truncateVerifyHex 验证数据包 hex 截断（单包上限 32KB 字节量的 hex；防超长撑爆明细）。
func truncateVerifyHex(s string) string {
	if len(s) > 64*1024 {
		return s[:64*1024]
	}
	return s
}

// hostCveLibRecheckPackets 主机组件版本复检（带数据包采集，2026-11-07）：
// 与 hostCveLibRecheck 同链路，逐模板探测时把收发数据（hex + 协议）攒进数据包列表
// （上限 5 包，防多模板大响应撑爆验证结果）。
func hostCveLibRecheckPackets(detail conf.VulnerabilityDetail) (map[string]string, []conf.RequestData) {
	rawURL := strings.TrimSpace(detail.URL)
	if rawURL == "" {
		return nil, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil, nil
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil, nil
	}
	isUDP := strings.EqualFold(u.Scheme, "udp")
	host := u.Hostname()

	tcpTpls, udpTpls := hostComponentTemplates()
	templates := tcpTpls
	if isUDP {
		templates = udpTpls
	}
	if len(templates) == 0 {
		return nil, nil
	}
	proto := "tcp"
	if isUDP {
		proto = "udp"
	}

	observed := map[string]string{}
	packets := make([]conf.RequestData, 0, 4)
	addPacket := func(sendHex string, raw []byte) {
		if len(packets) >= 5 {
			return
		}
		if strings.TrimSpace(sendHex) == "" && len(raw) == 0 {
			return
		}
		packets = append(packets, conf.RequestData{
			RequestID:    conf.UUID("pkt-"),
			Index:        len(packets),
			RequestData:  truncateVerifyHex(sendHex),
			ResponseData: truncateVerifyHex(hex.EncodeToString(raw)),
			Protocol:     proto,
		})
	}

	if isUDP {
		for _, tpl := range templates {
			if !hostProbePortMatches(tpl.HostProbe, port) {
				continue
			}
			oc := probeHostOnce(host, port, tpl.HostProbe)
			addPacket(hostProbeAllSendHexOf(tpl.HostProbe), oc.Raw)
			if oc.Identified {
				observed[tpl.HostProbe.ServiceName] = oc.Version
			}
		}
		return observed, packets
	}

	// TCP：先服务识别拿 banner/HTTP 样本，再按端口/服务预筛逐模板探测
	svc, banner, httpSample := identifyHostService(host, port, hostScanDefaultPortTimeout)
	rawGuess := append([]byte{}, []byte(banner)...)
	if httpSample != nil {
		rawGuess = append(rawGuess, []byte(httpSample.HeaderText)...)
	}
	for _, tpl := range templates {
		if !hostProbePortMatches(tpl.HostProbe, port) && tpl.HostProbe.ServiceName != svc {
			continue
		}
		var oc ProbeOutcome
		if len(tpl.HostProbe.Steps) == 0 && probeSendHexOf(tpl.HostProbe) == "" {
			// 零步纯读模板直接复用已读 banner 免重连（与 buildHostRowsPorts 同口径）
			oc = matchProbeAgainstRaw(tpl.HostProbe, rawGuess)
		} else {
			oc = probeHostOnce(host, port, tpl.HostProbe)
		}
		addPacket(hostProbeAllSendHexOf(tpl.HostProbe), oc.Raw)
		if oc.Identified {
			observed[tpl.HostProbe.ServiceName] = oc.Version
		}
	}
	return observed, packets
}

// verifyHostCompVuln 主机组件模板漏洞（vuln-host-comp-*）的重新验证（2026-11-07，用户需求）：
// 按 detail.URL（tcp://host:port / udp://host:port）对目标**重新探针**（probeHostOnce，与
// 主机扫描同链路），再按模板规则预演（产品特征 Match + 版本区间，与 matchHostCveRules 同口径）：
//   - 任一规则命中 → Found=true（漏洞仍存在，恢复等级）；
//   - 规则均未命中 → Found=false（标记已修复——组件已升级/特征消失）；
//   - 探测不通（连接失败/目标无响应）→ verify_inconclusive（**绝不误标已修复**）。
//
// 与 cvelib 复检不同：模板与判定规则都在节点本地，无需控制器二次判定。
func verifyHostCompVuln(conn net.Conn, tcpData conf.TcpDataType, detail conf.VulnerabilityDetail, result conf.VulnVerifyResult, poc conf.VulnFormYaml) {
	host, port, isUDP, perr := hostPortOfVulnURL(detail.URL)
	if perr != nil {
		result.ErrorCode = conf.VerifyErrFailed
		result.ErrorMessage = perr.Error()
		sendVerifyResult(conn, tcpData, result)
		return
	}
	if isUDP {
		poc.HostProbe.Network = conf.HostProbeNetUDP
	} else {
		poc.HostProbe.Network = conf.HostProbeNetTCP
	}
	oc := probeHostOnce(host, port, poc.HostProbe)
	// 探针收发数据随验证结果回传（2026-11-07，用户需求）：hex + 协议标记 → GUI Hex 展示
	proto := "tcp"
	if isUDP {
		proto = "udp"
	}
	result.VerifyRequests = []conf.RequestData{{
		RequestID:    conf.UUID("pkt-"),
		Index:        0,
		RequestData:  truncateVerifyHex(hostProbeAllSendHexOf(poc.HostProbe)),
		ResponseData: truncateVerifyHex(hex.EncodeToString(oc.Raw)),
		Protocol:     proto,
	}}
	if !oc.OK && oc.Err != "" {
		// 目标不可达/无响应：无法得出"仍存在"或"已修复"的结论，状态保持不变
		result.ErrorCode = conf.VerifyErrInconclusive
		result.ErrorMessage = conf.LangStr("scan.VerifyVuln-14",
			"目标探针不通（连接失败或无响应），无法验证，漏洞状态保持不变") + ": " + oc.Err
		sendVerifyResult(conn, tcpData, result)
		return
	}

	// 规则预演（与 matchHostCveRules/hostProbeTestRun 同口径）：识别 + 产品特征 Match + 版本区间
	found := false
	for _, r := range poc.HostRules {
		if r.Match != "" {
			re, err := compileProbeRegex(r.Match)
			if err != nil || !re.MatchString(probeLatin1(oc.Raw)) {
				continue
			}
		}
		if r.MinVer == "" && r.MaxVer == "" {
			found = true // 无区间规则：组件识别命中即命中
		} else if scanVuln.VersionInRange(oc.Version, r.MinVer, r.MaxVer) {
			found = true
		}
		if found {
			break
		}
	}
	if found {
		result.ErrorCode = ""
		result.Found = true
		result.Rank = detail.Rank
		if result.Rank == "" {
			result.Rank = "4"
		}
	} else {
		result.ErrorCode = ""
		result.Found = false
		result.Rank = "fixed"
	}
	//任务[%s]验证主机组件漏洞[%s]目标[%s]完成, 识别=%v 版本=%s 命中结果: %s
	conf.TaskInfo(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-15"}, "",
		detail.VulnName, detail.URL, oc.Identified, oc.Version, T.ToStr(found))
	sendVerifyResult(conn, tcpData, result)
}

// hostPortOfVulnURL 从主机漏洞 URL（tcp://host:port / udp://host:port）解析目标与网络层。
func hostPortOfVulnURL(rawURL string) (host string, port int, isUDP bool, err error) {
	u, e := url.Parse(strings.TrimSpace(rawURL))
	if e != nil || u.Hostname() == "" {
		return "", 0, false, fmt.Errorf("主机漏洞 URL 无法解析: %s", rawURL)
	}
	port, e = strconv.Atoi(u.Port())
	if e != nil || port <= 0 {
		return "", 0, false, fmt.Errorf("主机漏洞 URL 缺少端口: %s", rawURL)
	}
	return u.Hostname(), port, strings.EqualFold(u.Scheme, "udp"), nil
}

// hostCveLibRecheck 主机组件版本复检（2026-11-07）：从漏洞 URL（tcp://host:port /
// udp://host:port）解析目标，按组件模板（与主机扫描 buildHostRowsPorts 同链路）重新
// 探测，返回 ServiceName→版本 观测值。探测不出返回空 map。
func hostCveLibRecheck(detail conf.VulnerabilityDetail) map[string]string {
	rawURL := strings.TrimSpace(detail.URL)
	if rawURL == "" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port <= 0 {
		return nil
	}
	isUDP := strings.EqualFold(u.Scheme, "udp")
	host := u.Hostname()

	tcpTpls, udpTpls := hostComponentTemplates()
	templates := tcpTpls
	if isUDP {
		templates = udpTpls
	}
	if len(templates) == 0 {
		return nil
	}

	observed := map[string]string{}
	if isUDP {
		// UDP 模板按建议端口直发（与 runHostUdpProbe 同口径；复检端口取漏洞记录里的端口）
		for _, tpl := range templates {
			if !hostProbePortMatches(tpl.HostProbe, port) {
				continue
			}
			oc := probeHostOnce(host, port, tpl.HostProbe)
			if oc.Identified {
				observed[tpl.HostProbe.ServiceName] = oc.Version
			}
		}
		return observed
	}

	// TCP：先服务识别拿 banner/HTTP 样本，再按端口/服务预筛逐模板探测
	svc, banner, httpSample := identifyHostService(host, port, hostScanDefaultPortTimeout)
	rawGuess := append([]byte{}, []byte(banner)...)
	if httpSample != nil {
		rawGuess = append(rawGuess, []byte(httpSample.HeaderText)...)
	}
	for _, tpl := range templates {
		if !hostProbePortMatches(tpl.HostProbe, port) && tpl.HostProbe.ServiceName != svc {
			continue
		}
		var oc ProbeOutcome
		if len(tpl.HostProbe.Steps) == 0 && probeSendHexOf(tpl.HostProbe) == "" {
			// 零步纯读模板直接复用已读 banner 免重连（与 buildHostRowsPorts 同口径）
			oc = matchProbeAgainstRaw(tpl.HostProbe, rawGuess)
		} else {
			oc = probeHostOnce(host, port, tpl.HostProbe)
		}
		if oc.Identified {
			observed[tpl.HostProbe.ServiceName] = oc.Version
		}
	}
	return observed
}

// pluginVerifyNotApplicable verifyByPlugin 的哨兵返回值：该漏洞与节点上任何插件都不匹配，
// 调用方应回落到 POC 路径的 poc_missing 提示。
var pluginVerifyNotApplicable = errors.New("no plugin matches this vuln")

// 插件验证窗口（重触发插件检测后观察 SaveScanVuln 再命中的等待时长）。
// 轻量插件（纯 wasm 检测）秒级出结果；sqlmap 这类外部工具是异步队列，窗口内大概率
// 给不出结论——此时回 verify_inconclusive（状态保持不变），绝不误标"已修复"。
const pluginVerifyWindow = 10 * time.Second

// verifyByPlugin 插件产出漏洞的重新验证（2026-11-07，见 CLAUDE.md 3.999）：
// 按约定 VulnID 反查产出它的插件（"plugin-"+VulnID）→ 重触发 应用_OnTaskPacket 检测
// → 窗口内观察 SaveScanVuln 是否再次命中同一 VulnHash（插件产出的 VulnHash 是确定性
// 哈希）。命中=漏洞仍在（恢复等级）；未命中=verify_inconclusive（状态保持不变）。
// 返回 pluginVerifyNotApplicable 表示节点上没有匹配插件（调用方回落 POC 路径）。
func verifyByPlugin(conn net.Conn, tcpData conf.TcpDataType, detail conf.VulnerabilityDetail) error {
	plugin := wasmApp.Manager.FindPluginByVulnID(detail.VulnID)
	if plugin == nil {
		return pluginVerifyNotApplicable
	}

	flow := rebuildVerifyFlow(detail)
	result := conf.VulnVerifyResult{
		TaskIde:  detail.TaskIde,
		VulnHash: detail.VulnHash,
		VulnName: detail.VulnName,
	}

	//任务[%s]验证插件漏洞[%s]: 重触发插件[%s]检测, 目标[%s]
	conf.TaskInfo(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-09"}, "", detail.VulnName, plugin.UUID, detail.URL)

	wasmApp.StartPluginVerifyWatch(detail.VulnHash, pluginVerifyWindow)
	runErr := wasmApp.Manager.RunPluginTaskPacket(plugin, detail.TaskIde, wasmApp.TaskPacketFlow{
		Method:     flow.Method,
		URL:        flow.URL,
		Domain:     flow.Domain,
		ReqHeaders: string(flow.RequestHeadersRaw),
		ReqBody:    string(flow.RequestBody),
	})
	if runErr != nil {
		//插件重验证触发失败 → 结论未知，不落"已修复"
		_ = conf.TaskError(detail.TaskIde, conf.LogOption{TargetUUID: tcpData.Command4Str, LangKey: "scan.VerifyVuln-02"}, "verifyByPlugin", detail.VulnName, runErr)
		result.ErrorCode = conf.VerifyErrFailed
		result.ErrorMessage = runErr.Error()
		sendVerifyResult(conn, tcpData, result)
		return nil
	}

	// 等待观察窗口：插件在钩子内（或随后的异步上报里）再次命中即置 found。
	// 窗口结束后无论结论如何都收观察器（TakeResult 幂等清零）。
	deadline := time.Now().Add(pluginVerifyWindow)
	for time.Now().Before(deadline) {
		if wasmApp.PluginVerifyPeek() {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if wasmApp.PluginVerifyTakeResult() {
		// 漏洞仍存在：恢复为原始风险等级（与 POC 路径同语义）
		result.Found = true
		result.Rank = detail.Rank
		if result.Rank == "" {
			result.Rank = "4"
		}
	} else {
		// 未在窗口内再次命中：**不能**得出"已修复"——插件检测异步且耗时不可控
		// （sqlmap 单目标可达数分钟），只如实告知"已重触发、暂未再命中"。
		result.ErrorCode = conf.VerifyErrInconclusive
		result.ErrorMessage = conf.LangStr("scan.VerifyVuln-08", "插件重验证已触发，暂未再次命中；漏洞状态保持不变（插件检测异步执行，结果将以新漏洞上报体现）")
	}
	sendVerifyResult(conn, tcpData, result)
	return nil
}

// rebuildVerifyFlow 根据漏洞明细重建用于重新验证的目标流量包
// 优先从第一个请求数据包中还原协议头与 Body，URL/方法/域名取自漏洞明细字段。
func rebuildVerifyFlow(detail conf.VulnerabilityDetail) conf.HttpCapturedFlow {
	flow := conf.HttpCapturedFlow{
		URL:    detail.URL,
		Domain: detail.DomainName,
		Method: detail.HttpMethod,
	}

	// 根据 URL 协议判断 TLS 类型
	if strings.HasPrefix(strings.ToLower(detail.URL), "https://") {
		flow.TLS = "HTTPS"
	} else {
		flow.TLS = "HTTP"
	}

	// 从第一个请求数据包文本还原请求头与 Body
	// 请求包格式：请求行 + 协议头 + 空行 + Body
	if len(detail.Requests) > 0 {
		raw := detail.Requests[0].RequestData
		parts := strings.SplitN(raw, "\r\n\r\n", 2)
		headPart := parts[0]
		if len(parts) > 1 {
			flow.RequestBody = []byte(parts[1])
		}
		// 去掉请求行，其余为协议头
		lines := strings.Split(headPart, "\r\n")
		if len(lines) > 1 {
			flow.RequestHeadersRaw = []byte(strings.Join(lines[1:], "\r\n"))
		}
	}
	return flow
}
