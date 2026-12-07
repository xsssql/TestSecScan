package scanVuln

// ============================================================================
// builtinDetect.go —— 内置漏洞检测的**对外入口**（2026-09-17 新增，供 AI 派发）
// ============================================================================
// 背景（用户诉求）：
//   "扫描节点本身已经内置了注入、XSS、DNSLog、目录扫描的漏洞，当 AI 在测试这类漏洞的时候
//    直接调用扫描节点使用内置的方法进行测试，并告诉 AI 内置了哪些 Payload，
//    让 AI 来决定针对当前这个漏洞是否要增加 Payload 再扫描验证……
//    扫描节点使用固定的 Payload 测试完成之后直接告诉 AI 使用这个内置的漏洞验证方法
//    是否存在漏洞，存在漏洞的再让 AI 验证。"
//
// 为什么放在节点侧：内置检测器（SQLi 四型 / XSS 三型 / DNSLog / 目录浏览 / 目录扫描探测 /
// 未授权）与分级 payload 集都在本包内，且已有"按参数位置（query/form/json/formjson）自动替换"的机制。
// AI 手搓逐个 payload 的请求既慢又容易漏参数位置，故这里把既有能力**原样暴露**出去：
//   - BuiltinVulnCatalog：告诉 AI "有哪些内置类型 / 内置 payload 清单 / 会注入哪些位置"；
//   - RunBuiltinDetect：对**给定请求**跑一次内置检测（静默模式，只取结论不写漏洞库）。
//
// 两条硬约束（用户明确要求）：
//   1. **代理必须透传**：任务的"安全测试代理设置"由调用方（控制器按任务配置）注入，
//      本文件原样交给 ScannerOption.Proxy；调用方传空即表示该任务未配代理；
//   2. **只给结论、不落库**：SilentReport=true，命中明细从 LastFoundDetail 读取后
//      转成给 AI 看的摘要——"存在漏洞的再让 AI 验证"由 AI 决定，节点不替它上报。

import (
	"strings"

	conf "github.com/TestSecScanClient/confType"
)

// BuiltinVulnType 一个内置检测类型的**元信息**（清单与实际检测共用同一份定义）
type BuiltinVulnType struct {
	Key         string   // 传给 API 的类型 key（稳定标识，勿改）
	Name        string   // 中文名
	VulnIde     string   // 节点内置检测器的分发 id（runPrivilegeVulnScan 的 switch 键）
	ParamHosts  []string // 会被自动替换 payload 的参数位置
	DynamicNote string   // 动态生成的 payload 说明（非固定清单的部分）
	Description string   // 检测原理与局限（写给 AI 看，避免"没命中=不存在"的误判）
}

// builtinParamHosts 注入类检测覆盖的参数位置（与 buildSqliTargets 的实现一一对应）
var (
	builtinInjectHosts = []string{"query", "form", "json", "formjson"}
	builtinURLOnlyHost = []string{"url"}
)

// builtinVulnTypes 内置检测类型表（2026-09-17）。
//
// VulnIde 必须与 runPrivilegeVulnScan 的 switch 分支一一对应，否则 Scanner.Run() 会走
// "未实现"分支只记一条 warn、返回未命中——表现为 AI 拿到"无漏洞"的假结论（最坏的一种错）。
// 故本表由 TestBuiltinCatalogMatchesDetectors 逐项断言（见 builtin_detect_test.go）。
var builtinVulnTypes = []BuiltinVulnType{
	{
		Key: "sqli_error", Name: "SQL 注入（报错型）", VulnIde: "vuln-000009",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "无（全部为固定 payload 清单）",
		Description: "向各参数注入 SQL 元字符，命中响应中的数据库报错特征即判定存在；命中特征必须是**注入后才出现**的（与不带 payload 的原始包响应比对，原始包已存在的关键字不计入），且 db2/jdbc/sql server 这类宽泛单词需同时有数据库错误上下文。局限：不报错的目标（如已关闭错误回显）不会命中，需改用布尔/时间盲注。",
	},
	{
		Key: "sqli_bool", Name: "SQL 注入（布尔盲注）", VulnIde: "vuln-000010",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "按轮数动态构造真假条件对（`' AND 'x'='x` / `' AND 'x'='y`，数字型同理），轮数随扫描深度 2→3",
		Description: "对每个参数构造「真/假」两次请求，比较响应差异判定存在。局限：页面本身随机变化（时间戳/验证码）时会误判，需要 AI 复核。",
	},
	{
		Key: "sqli_union", Name: "SQL 注入（联合查询）", VulnIde: "vuln-000011",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "动态枚举列数 1..5 并注入 `' UNION SELECT REPLACE('sqli-<随机数字>','-','')-- -`（标记为数据库计算值，接口回显提交内容伪造不出），按拼接后的标记是否回显判定",
		Description: "尝试用 UNION SELECT 把数据库计算标记拼进响应：接口原样回显提交内容不会误判（回显里只有带分隔符的参数形态），随机标记若已存在于原始包响应则自动更换。局限：需要目标回显查询结果且 SQL 支持 REPLACE；列数 >5 的目标不覆盖。",
	},
	{
		Key: "sqli_time", Name: "SQL 注入（时间盲注）", VulnIde: "vuln-000012",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "按数据库方言动态生成延时语句：`AND SLEEP(5)-- -`（MySQL）/ `pg_sleep(5)`（PG）/ `WAITFOR DELAY '0:0:5'`（MSSQL）/ `sleep(5)#` 等",
		Description: "注入延时语句，按响应耗时判定存在。局限：检测较慢（每条要等延时），网络抖动会影响判断。",
	},
	{
		Key: "xss_reflected", Name: "XSS（反射型）", VulnIde: "vuln-000013",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "payload 中的 `%s` 运行时替换为随机标记，并按响应上下文（HTML 文本/属性/脚本内）判断反射是否**可执行**；JSON 响应（Content-Type 为 application/json / *+json）不判定",
		Description: "注入 HTML 标签类 payload，检查是否**完整反射且处于可执行上下文**（不只是「出现」）。JSON 接口原样回显 payload 不算 XSS（浏览器不会把 JSON 渲染为 HTML，除非前端另有 sink，黑盒无法证明）。局限：存储型/需要交互的场景不命中。",
	},
	{
		Key: "xss_stored", Name: "XSS（存储型）", VulnIde: "vuln-000014",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "同反射型（标记 + 上下文判断），命中判定基于写入后的回读；回读响应为 JSON 接口时不判定",
		Description: "把 payload 提交进目标（表单/评论等），随后回读页面确认是否被持久化并处于可执行上下文。回读响应是 JSON 接口时不算（浏览器不把 JSON 渲染为 HTML）。局限：需要目标存在可回读的写入点。",
	},
	{
		Key: "xss_dom", Name: "XSS（DOM 型）", VulnIde: "vuln-000015",
		ParamHosts:  builtinURLOnlyHost,
		DynamicNote: "无固定 payload：按内置 DOM sink 关键字表扫描页面脚本（eval/document.write/innerHTML/location.href… 共 11 项）；JSON 响应不判定",
		Description: "静态检查页面脚本里的危险 DOM sink。JSON 接口的响应体里即使出现 <script> 文本也只是数据，不参与判定。局限：属于**线索**而非利用证明（sink 存在不等于可注入），需要 AI 用浏览器实测确认。",
	},
	{
		Key: "dnslog", Name: "DNSLog / 反连（命令注入·SSRF·XXE 等带外）", VulnIde: "vuln-000008",
		ParamHosts:  builtinInjectHosts,
		DynamicNote: "每条 payload 注入唯一反连子域标记（`*` 位置替换为 {任务尾3}x{请求序号}y{参数序号}），按反连平台是否收到解析判定",
		Description: "把带外 payload 注入各参数，靠反连平台命中确认。局限：① 反连平台未连接时退化为延时+oracle 离线模式（置信度较低）；② payload 必须含 `*` 或 `TestSecScan` 占位，否则该条被跳过。",
	},
	{
		Key: "dir_browse", Name: "目录浏览 / 敏感路径", VulnIde: "vuln-000004",
		ParamHosts:  builtinURLOnlyHost,
		DynamicNote: "无 payload 概念：按目录字典拼接路径请求，命中目录列表特征（`index of /`、`to parent directory` 等 7 项）判定",
		Description: "请求常见敏感目录/文件路径并检查目录列表特征。局限：字典由控制器下发（`PathScanAllTpl`），本地无字典时不扫描（会返回「未命中」而非「无漏洞」）。",
	},
	{
		Key: "dir_scan", Name: "目录扫描探测", VulnIde: "vuln-000016",
		ParamHosts:  builtinURLOnlyHost,
		DynamicNote: "无 payload 概念：与 dir_browse 同一套目录字典探测引擎，但字典**零配置**取自「内置全量目录扫描模版」（按固定编号绑定，调用方无需传模版标识符）",
		Description: "按内置全量目录扫描模版的字典逐层探测目录，命中目录列表特征判定。与 dir_browse 的差别只在模版绑定方式：dir_browse 要求在漏洞模板的附加参数里填 PathTplIde，本类型默认就用内置全量模版（控制器启动时保证其存在且编号固定）。局限：字典规模 = 该模版里勾选的路径数（真机全量字典可达上万条），请求量大；该模版字典为空时不扫描（返回「未命中」而非「无漏洞」）。",
	},
	{
		Key: "file_read", Name: "任意文件读取", VulnIde: "vuln-000017",
		ParamHosts: builtinInjectHosts,
		DynamicNote: "payload = 文件路径清单：内置清单写在漏洞模板的「专项漏洞规则」里（match=fileread 的 keyword，用户可在 GUI 增删）；" +
			"AI 可用 extra_payloads **临时增删**——普通项=本次追加（如 `../../../../../../etc/passwd`），前缀 `-` 的项=本次排除（如 `-/etc/shadow`）；" +
			"两种操作都只影响本次调用，**不改模板、不落库**",
		Description: "把文件路径注入每个参数位置（query/form/json/formjson），按响应中的文件内容特征判定：" +
			"已知文件用强特征（passwd 的 root:x:0:0:、shadow 的 root:$、hosts 的 127.0.0.1+localhost、environ 的 PATH=、win.ini 的 [fonts]、boot.ini 的 [boot loader]）；" +
			"AI 临时追加的未知路径用通用判定（响应与 404 基线不同且不是 HTML 文档），命中会在匹配公式里标注「通用判定」建议人工复核。" +
			"局限：① 内置清单默认覆盖 1~6 层 ../ 与绝对路径，深层/自定义路径请用 extra_payloads 追加；" +
			"② 参数被二次编码或有白名单校验时可能读不到；③ 无回显（盲读）不在本检测范围内。",
	},
	{
		Key: "unauthorized", Name: "未授权访问", VulnIde: "vuln-000003",
		ParamHosts:  builtinURLOnlyHost,
		DynamicNote: "无 payload：按内置认证头/参数名表（13 个头 + 16 个 body 键）尝试去除/伪造认证",
		Description: "对比「带认证 vs 不带认证」的响应，判定是否存在未授权访问。局限：需要基线请求带认证信息，否则无法对比。",
	},
}

// BuiltinVulnCatalog 返回内置检测类型清单（对外 API；拷贝返回，调用方不可改内部表）
func BuiltinVulnCatalog() []BuiltinVulnType {
	out := make([]BuiltinVulnType, len(builtinVulnTypes))
	copy(out, builtinVulnTypes)
	return out
}

// BuiltinVulnTypeOf 按 key 查类型（ok=false 表示未知 key，调用方须拒绝而不是猜）
func BuiltinVulnTypeOf(key string) (BuiltinVulnType, bool) {
	k := strings.TrimSpace(key)
	for _, t := range builtinVulnTypes {
		if t.Key == k {
			return t, true
		}
	}
	return BuiltinVulnType{}, false
}

// BuiltinPayloads 某类型在给定扫描深度下的**实际内置 payload**（含 AI 追加项）。
//
// 与实际检测共用同一份来源（sqliErrorPayloadsForSeed / xssBuiltinPayloadsForSeed /
// DNSLog 配置 / 目录字典）——避免"清单与实际跑的不一致"让 AI 误判够不够用。
func BuiltinPayloads(t BuiltinVulnType, seed int64, extra []string) []string {
	if seed <= 0 {
		seed = 2
	}
	var list []string
	switch t.Key {
	case "sqli_error":
		list = sqliErrorPayloadsForSeed(seed)
	case "xss_reflected", "xss_stored":
		list = xssBuiltinPayloadsForSeed(seed)
	case "dnslog":
		list = dnsLogConfiguredPayloads()
	case "file_read":
		// 生效清单 = 模板专项规则里的内置文件清单 + 本次临时增删（extra 里 `-` 前缀=排除）
		// 复用与检测同一套合并逻辑，保证"清单说会跑这些"与"实际跑这些"一致
		base := fileReadTemplatePaths(builtinLocalVulnFormPtr("vuln-000017"))
		list, _, _ = mergeFileReadPayloads(base, extra)
		return dedupeStrings(list)
	default:
		// 布尔/联合/时间盲注、DOM XSS、目录浏览/目录扫描探测、未授权：payload 是运行时动态构造
		// 或按字典枚举，没有可枚举的固定清单，故返回 nil（由 DynamicNote 说明）。
		return nil
	}
	return dedupeStrings(append(append([]string{}, list...), extra...))
}

// dnsLogConfiguredPayloads 反连平台配置的内置 payload（读全局配置，拷贝返回）
func dnsLogConfiguredPayloads() []string {
	cfg := conf.GConf.POC.DnsLogPluginConfig
	if len(cfg.Payloads) == 0 {
		return nil
	}
	return append([]string{}, cfg.Payloads...)
}

// BuiltinPayloadReport 生成给 AI 的清单（单类型；类型未知或 key 为空则给全量类型概览）
func BuiltinPayloadReport(vulnType string, seed int64, extra []string) ([]conf.BuiltinVulnTypeInfo, error) {
	if seed <= 0 {
		seed = 2
	}
	build := func(t BuiltinVulnType) conf.BuiltinVulnTypeInfo {
		return conf.BuiltinVulnTypeInfo{
			Key:         t.Key,
			Name:        t.Name,
			VulnIde:     t.VulnIde,
			ParamHosts:  append([]string{}, t.ParamHosts...),
			Payloads:    BuiltinPayloads(t, seed, extra),
			DynamicNote: t.DynamicNote,
			Description: t.Description,
		}
	}
	if k := strings.TrimSpace(vulnType); k != "" {
		t, ok := BuiltinVulnTypeOf(k)
		if !ok {
			return nil, errUnknownBuiltinType(k)
		}
		return []conf.BuiltinVulnTypeInfo{build(t)}, nil
	}
	out := make([]conf.BuiltinVulnTypeInfo, 0, len(builtinVulnTypes))
	for _, t := range builtinVulnTypes {
		out = append(out, build(t))
	}
	return out, nil
}

// builtinScannerVulnForm 组装内置检测用的漏洞模板（合成模板）。
//
// 正常情况只需 VulnIde/Name/PrivilegeVuln（PrivilegeVuln=1 是 runPrivilegeVulnScan 的分发条件），
// 但 **dir_scan（vuln-000016）例外**：它的目录扫描模版是"按编号绑定"的，编号写在模板的
// 专项规则里（GUI「专项漏洞规则」的 PathScanTplId，默认 1 = 内置全量目录扫描模版）。
// 这里把本机同 VulnIde 模板的专项规则带过来，让 **AI 调用与任务扫描用同一份配置**——
// 否则用户在 GUI 里把编号改成自建模版后，AI 调用的目录扫描仍会用内置全量模版（静默不一致）。
// 本机没有该模板时留空，节点侧会回落到内置全量模版（仍可用，只是不跟随用户配置）。
func builtinScannerVulnForm(t BuiltinVulnType) *conf.VulnFormYaml {
	form := &conf.VulnFormYaml{
		VulnIde:       t.VulnIde,
		Name:          t.Name,
		PrivilegeVuln: 1, // 内置检测器的分发条件（runPrivilegeVulnScan 只认 1）
		Enabled:       true,
	}
	if t.Key != "dir_scan" {
		return form
	}
	if local, ok := builtinLocalVulnForm(t.VulnIde); ok {
		form.MatchRules = local.MatchRules
	}
	return form
}

// builtinLocalVulnFormPtr 取本机已加载模板的指针（不存在返回 nil）——供清单类工具读取模板内配置
func builtinLocalVulnFormPtr(vulnIde string) *conf.VulnFormYaml {
	if form, ok := builtinLocalVulnForm(vulnIde); ok {
		return &form
	}
	return nil
}

// builtinLocalVulnForm 取本机已加载的同 VulnIde 漏洞模板（节点启动/同步时落在 GConf.POC.GoPoc）
func builtinLocalVulnForm(vulnIde string) (conf.VulnFormYaml, bool) {
	if vulnIde == "" {
		return conf.VulnFormYaml{}, false
	}
	conf.LTask.Lock()
	defer conf.LTask.Unlock()
	form, ok := conf.GConf.POC.GoPoc[vulnIde]
	return form, ok
}

// RunBuiltinDetect 对给定请求跑一次内置检测（对外 API）。
//
// 入参 req 由调用方（控制器）组装：其中 Proxy/Cookies/Headers 来自**任务配置**，
// ExtraPayloads 来自 AI（可为空）。返回结果只描述"检测跑完了没、命中了没、用了哪些 payload"，
// **不落漏洞库**（SilentReport）——是否上报由 AI 判断后用 report_vuln 决定。
func RunBuiltinDetect(req conf.BuiltinDetectRequest) conf.BuiltinDetectResult {
	res := conf.BuiltinDetectResult{ReqId: req.ReqId, VulnType: req.VulnType, Rank: "none"}
	seed := req.ScanSeed
	if seed <= 0 {
		seed = 2
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = 15
	}

	t, ok := BuiltinVulnTypeOf(req.VulnType)
	if !ok {
		res.Error = "未知的内置检测类型: " + req.VulnType + "（可用类型见内置 payload 清单）"
		return res
	}
	res.VulnIde = t.VulnIde
	res.Name = t.Name
	res.ParamHosts = append([]string{}, t.ParamHosts...)
	res.PayloadsUsed = BuiltinPayloads(t, seed, req.ExtraPayloads)

	flow, err := flowFromDetectRequest(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	// 深拷贝全局 Hook 规则（与正式扫描/漏洞验证保持一致：内置检测也要走同一套 Hook 流量策略）
	hookRules := new(conf.HookRules)
	hookRules.Rules = make([]conf.HookList, 0)
	DeepCopyHookRules(hookRules)
	scanner, err := NewScanner(ScannerOption{
		VulnForm:         builtinScannerVulnForm(t),
		Flow:             flow,
		TaskIde:          req.TaskIde,
		UUID:             req.ReqId,
		Timeout:          timeout,
		MaxRetry:         0,
		Proxy:            strings.TrimSpace(req.Proxy), // 任务安全测试代理（用户硬性要求）
		HookRules:        hookRules,
		IgnoreCertErrors: true,
		AllowRedirects:   true,
		ScanSeed:         seed,
		SilentReport:     true, // 只取结论，不写漏洞库
		ExtraPayloads:    req.ExtraPayloads,
	})
	if err != nil {
		res.Error = "创建扫描器失败: " + err.Error()
		return res
	}

	httpCount, found, runErr := scanner.Run()
	res.HttpCount = httpCount
	res.Success = true
	if runErr != nil {
		// 检测跑完但有网络/超时错误：仍返回 Success=true + 已发出的请求数，
		// 由 AI 判断"是目标不可达还是确实没有漏洞"（比直接报失败更有信息量）
		res.Error = "扫描执行出错: " + runErr.Error()
	}
	res.Found = found
	if found {
		if d := scanner.LastFoundDetail(); d != nil {
			res.Rank = strings.TrimSpace(d.Rank)
			if res.Rank == "" {
				res.Rank = "unknown"
			}
			res.Evidence = builtinEvidenceFromDetail(d)
		} else {
			res.Rank = "unknown"
		}
	}
	return res
}

// builtinEvidenceFromDetail 从命中的漏洞明细里提取**给 AI 看的证据摘要**。
//
// 只取"能证明命中"的最小集合（URL/方法/命中参数/请求响应片段），并把长度压到可控范围：
// 详情里的完整报文可能几十 KB，全塞进 observation 会挤爆上下文（AI 只需要据此决定是否
// 用 http_request 去实测复现）。
func builtinEvidenceFromDetail(d *conf.VulnerabilityDetail) string {
	if d == nil {
		return ""
	}
	var sb strings.Builder
	if d.VulnName != "" {
		sb.WriteString("漏洞：" + d.VulnName + "；")
	}
	if d.URL != "" {
		sb.WriteString("目标：" + compactForAI(d.URL, 300) + "；")
	}
	if d.HttpMethod != "" {
		sb.WriteString("方法：" + d.HttpMethod + "；")
	}
	if len(d.Requests) > 0 {
		req := d.Requests[0]
		if req.RequestData != "" {
			sb.WriteString("命中请求（前 600 字符）：" + compactForAI(req.RequestData, 600) + "；")
		}
		if req.ResponseData != "" {
			sb.WriteString("响应（前 600 字符）：" + compactForAI(req.ResponseData, 600))
		}
	}
	return strings.TrimRight(sb.String(), "；")
}

// compactForAI 压平换行并截断（给 AI 的单行证据）
func compactForAI(s string, max int) string {
	t := strings.Join(strings.Fields(strings.ReplaceAll(s, "\r\n", "\n")), " ")
	if max > 0 && len(t) > max {
		return t[:max] + "…"
	}
	return t
}

// errUnknownBuiltinType 未知类型错误（集中一处，保证文案一致）
func errUnknownBuiltinType(key string) error {
	return &builtinTypeError{key: key}
}

type builtinTypeError struct{ key string }

func (e *builtinTypeError) Error() string {
	return "未知的内置检测类型: " + e.key
}

// flowFromDetectRequest 把 AI 给的请求（原始报文或 URL）还原成检测用的流量包。
//
// 与 VerifyVuln 的 rebuildVerifyFlow 同构（都是"burp 风格原始报文 → HttpCapturedFlow"），
// 差别只在数据来源：这边来自 AI 的请求参数，那边来自库里的漏洞明细。
func flowFromDetectRequest(req conf.BuiltinDetectRequest) (*conf.HttpCapturedFlow, error) {
	raw := strings.TrimSpace(req.RawRequest)
	url := strings.TrimSpace(req.URL)
	method := strings.ToUpper(strings.TrimSpace(req.Method))

	flow := conf.HttpCapturedFlow{}
	if raw != "" {
		// 归一换行：AI 给的多半是 \n（从 observation 里复制），统一成 \r\n 再按空行切
		normalized := strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", "\r\n")
		parts := strings.SplitN(normalized, "\r\n\r\n", 2)
		lines := strings.Split(parts[0], "\r\n")
		if len(lines) > 0 {
			// 请求行：METHOD PATH HTTP/1.1 —— 取方法与路径，配合 URL 字段拼完整地址
			reqLine := strings.Fields(strings.TrimSpace(lines[0]))
			if len(reqLine) >= 2 {
				if method == "" {
					method = strings.ToUpper(reqLine[0])
				}
				if url == "" {
					url = reqLine[1]
				}
			}
			if len(lines) > 1 {
				flow.RequestHeadersRaw = []byte(strings.Join(lines[1:], "\r\n"))
			}
		}
		if len(parts) > 1 {
			flow.RequestBody = []byte(parts[1])
		}
	}
	if url == "" {
		return nil, &builtinTypeError{key: "缺少目标：RawRequest 与 URL 至少给一个"}
	}
	// 相对路径：从协议头里取 Host 补全（AI 常直接贴 burp 报文，请求行只有 /path）
	if !strings.Contains(url, "://") && flow.RequestHeadersRaw != nil {
		host := headerValueOf(string(flow.RequestHeadersRaw), "Host")
		if host != "" {
			url = "http://" + host + url
		}
	}
	if method == "" {
		method = "GET"
	}
	flow.URL = url
	flow.Method = method
	if strings.HasPrefix(strings.ToLower(url), "https://") {
		flow.TLS = "HTTPS"
	} else {
		flow.TLS = "HTTP"
	}
	return &flow, nil
}

// headerValueOf 从协议头文本里取某个头的值（大小写不敏感；取不到返回空串）
func headerValueOf(headersText, name string) string {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, line := range strings.Split(strings.ReplaceAll(headersText, "\r\n", "\n"), "\n") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		if strings.ToLower(strings.TrimSpace(line[:idx])) == want {
			return strings.TrimSpace(line[idx+1:])
		}
	}
	return ""
}
