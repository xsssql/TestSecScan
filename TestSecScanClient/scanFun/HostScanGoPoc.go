package scanFun

// 主机扫描 Go POC 执行链路（2026-10-31）
//
// 背景：主机扫描此前只有「组件模板探测 + HostRules 版本区间匹配」（纯协议解析，无主动探测），
// RDP/PostgreSQL/SMB2 等协议在无认证阶段不泄露版本，区间匹配保守跳过（正确设计），导致
// MS17-010/MS08-067 这类可直接协议探测的知名漏洞没有产出。本次开放：Go 热加载 POC 可声明
// ScanCategory=host + Tags=comp-<服务名>，主机扫描在组件识别成功后对匹配的 Go POC 执行
// 协议级探测（yaegi 已注入全量 Go 标准库，POC 内 import "net" 做原始 TCP；目标经
// scan.TargetHost()/scan.TargetPort() 注入）。
//
// 执行时机：组件探测循环识别命中后（每 host:port 恰一次，见 HostScan.go 挂接点）。
// 去重：控制器按 VulnHash（task|vulnIde|host|port）去重，同任务同目标只入库一次。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	conf "github.com/TestSecScanClient/confType"
	"github.com/TestSecScanClient/scanVuln/gopoc"
)

// hostGoPocTagPrefix 组件标签前缀：POC @meta:Tags=comp-smb 表示只在识别出 smb 组件的端口执行
const hostGoPocTagPrefix = "comp-"

// hostGoPocsForService 取与识别组件匹配的主机 Go POC 清单。
// 匹配条件：ScanCategory=host、Enabled != false、Tags 含 comp-<svc>（不区分大小写）。
func hostGoPocsForService(svc string) []conf.VulnFormYaml {
	svc = strings.ToLower(strings.TrimSpace(svc))
	if svc == "" {
		return nil
	}
	tag := hostGoPocTagPrefix + svc
	matched := make([]conf.VulnFormYaml, 0, 2)
	conf.LTask.Lock()
	for _, form := range conf.GConf.POC.GoPoc {
		if form.ScanCategory != conf.ScanCategoryHost || !form.Enabled {
			continue
		}
		for _, tg := range form.Tags {
			if strings.EqualFold(strings.TrimSpace(tg), tag) {
				matched = append(matched, form)
				break
			}
		}
	}
	conf.LTask.Unlock()
	return matched
}

// runHostGoPocs 主机扫描组件识别成功后执行匹配的主机 Go POC（阻塞执行，识别循环内串行）。
// raw 为该端口探针响应拼接，POC 可经 scan.Config 取 component/dnslog 等配置。
func runHostGoPocs(task conf.NewWebScanTaskConfig, host string, port int, svc string) {
	matched := hostGoPocsForService(svc)
	// 端口 %d 服务 %s 匹配到 %d 个主机 Go POC（可观测性：0 条也可由此区分"未识别组件"与"无匹配 POC"）
	conf.TaskDebug(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostGoPoc-05"}, "",
		port, strings.ToLower(strings.TrimSpace(svc)), len(matched))
	if len(matched) == 0 {
		return
	}
	timeout := 30 * time.Second
	if task.Timeout > 0 {
		timeout = time.Duration(task.Timeout) * time.Second
	}
	for _, form := range matched {
		if hostScanStopped(task.TaskIde) {
			return
		}
		if strings.TrimSpace(form.GoSource) == "" {
			continue
		}
		opts := gopoc.GoPocRunOpts{
			TaskIde:    task.TaskIde,
			TargetUUID: task.SourceUUID,
			Config: map[string]string{
				"taskIde":   task.TaskIde,
				"component": strings.ToLower(strings.TrimSpace(svc)),
			},
			Timeout:    timeout,
			HostTarget: host,
			PortTarget: port,
		}
		findings, logs, _, err := gopoc.RunGoPoc(form.GoSource, nil, opts)
		if err != nil {
			//主机 Go POC [%s] 执行失败（主机 %s:%d）: %v
			conf.TaskError(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostGoPoc-01"}, "",
				form.VulnIde, host, port, err)
			continue
		}
		for _, logLine := range logs {
			//主机 Go POC [%s] 日志: %s（截断到 500 字符，防止协议探测的 hex dump 刷屏）
			conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostGoPoc-02"}, "",
				form.VulnIde, truncateLogLine(logLine, 500))
		}
		for _, f := range findings {
			reportHostGoPocFinding(task, form, f, host, port)
		}
		//主机 Go POC [%s] 执行完成：主机 %s:%d 命中 %d 条
		conf.TaskInfo(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostGoPoc-03"}, "",
			form.VulnIde, host, port, len(findings))
	}
}

// reportHostGoPocFinding 主机 Go POC 命中上报（字段口径对齐 reportHostCveVuln：URL=tcp://host:port、
// HttpMethod=HOST-SCAN；Languages 快照随明细上报供 GUI 按查看者语言渲染）。
func reportHostGoPocFinding(task conf.NewWebScanTaskConfig, form conf.VulnFormYaml, f conf.GoVulnFinding, host string, port int) {
	rank := hostGoPocRank(f.Level)
	if rank == "" {
		rank = hostGoPocRank(form.Level)
	}
	if rank == "" {
		rank = "2" // 等级缺失兜底中危
	}
	name := strings.TrimSpace(f.Name)
	if name == "" {
		name = form.Name
	}
	if name == "" {
		name = form.VulnIde
	}
	desc := strings.TrimSpace(f.Detail)
	if desc == "" {
		desc = form.Description
	}
	cve := strings.TrimSpace(f.CVEId)
	if cve == "" {
		cve = form.CVEId
	}
	evidence := strings.TrimSpace(f.Evidence)
	if evidence == "" {
		evidence = strings.TrimSpace(f.Response)
	}

	hash := sha256.Sum256([]byte(task.TaskIde + "|" + form.VulnIde + "|" + host + "|" + strconv.Itoa(port)))
	confidence := form.Confidence
	if confidence <= 0 || confidence > 100 {
		confidence = 80
	}
	detail := conf.VulnerabilityDetail{
		VulnIde:           conf.UUID("vuln-"),
		TaskIde:           task.TaskIde,
		ScanNodeUUID:      conf.GConf.UUID,
		VulnHash:          hex.EncodeToString(hash[:]),
		DomainName:        host,
		VulnID:            form.VulnIde,
		VulnName:          name,
		Rank:              rank,
		CurrentRank:       rank,
		Confidence:        confidence,
		URL:               "tcp://" + net.JoinHostPort(host, strconv.Itoa(port)),
		HttpMethod:        "HOST-SCAN",
		CveID:             cve,
		CvssScore:         form.CvssScore,
		AffectedProduct:   form.AffectedProducts,
		IssueDescription:  desc,
		FixRecommendation: form.Solution,
		HitPayload:        truncateLogLine(evidence, 1024),
		DefaultLanguage:   form.DefaultLanguage,
		Languages:         form.Languages,
		DetectMethod:      form.DetectMethod, //检测方式（2026-11-01）：随模板上报，GUI 标注版本指纹类发现
	}
	if conf.Call.SendTcpDataJson == nil {
		return
	}
	_ = conf.Call.SendTcpDataJson(nil, "scan", "SaveScanVuln", "", "", "SaveScanVuln", detail)
	//主机 Go POC 命中：主机 %s:%d %s（%s）
	conf.TaskWarn(task.TaskIde, conf.LogOption{TargetUUID: task.SourceUUID, LangKey: "scan.HostGoPoc-04"}, "",
		host, port, name, cve)
}

// hostGoPocRank 等级文本 → Rank 数字（与 reportHostCveVuln 同口径）
func hostGoPocRank(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return "4"
	case "high":
		return "3"
	case "medium":
		return "2"
	case "low":
		return "1"
	}
	return ""
}

// truncateLogLine 截断日志/证据文本（防协议探测的原始 hex dump 撑爆任务日志）
func truncateLogLine(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return fmt.Sprintf("%s...(截断，共 %d 字节)", s[:max], len(s))
}
