package aiAgent

// ============================================================================
// caPocRaw —— 代码审计 POC 的「原始协议」（TCP/UDP）支撑（2026-09-16）
// ============================================================================
// 背景：代码审计的「AI 构建 POC」链路此前是**纯 HTTP 单路径**——`caPocSpec` 只有
// url/method/headers/body，发送只有 `T.HttpUrl`。因此 Redis 未授权、Memcached 未授权、
// SNMP 等**非 HTTP 服务类发现**在审计链路里**无法验证**（LLM 即使想构造 TCP POC，
// 也没有字段放 hex 载荷，URL 还会被强制补成 `http://host:port` 生成语义错误的 HTTP 地址）。
//
// 本文件补齐该能力，口径与已在 `report_vuln` 链路跑通的协议化范式**完全一致**
// （见 `dispatch/AiFinding.go` 的 `ensureSchemeWithProtocol` 与 `confType.AiReportFinding.Protocol`）：
//   - `protocol` ∈ {http, tcp, udp}（空 → 依 URL scheme 推断，仍空 → http，保持向后兼容）；
//   - tcp/udp：目标为 `host:port`，报文为 **hex**，落库 `ca_finding.PocProtocol`，
//     推送扫描结果时透传 `RequestData.Protocol`，GUI 提示「TCP/UDP 对应 POC 数据（Hex）」。
//
// 发送能力复用 `tool_net.go` 的 `netSendRaw`（与 tcp_request/udp_send 工具同一套
// dial/deadline/读取上限），避免两份实现漂移。
// ============================================================================

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
)

const (
	// caPocRawMaxReadBytes 原始协议 POC 单次读取上限（比 HTTP 的 8MB 小得多）：
	// TCP/UDP 服务的应答（banner/协议响应）通常只有几十字节到几 KB，
	// 32KB 足够判定，且避免 hex 展开后（2 倍体积）把报文列撑得过大。
	caPocRawMaxReadBytes = 32 * 1024
	// caPocRawTimeoutSec 原始协议 POC 的单次收发超时（秒）。
	// 与 netProbeTimeoutSec(10s) 同量级：非 HTTP 服务无响应是常态，不值得长等。
	caPocRawTimeoutSec = 10
	// caPocDryRunVariants 「只构建不发送」模式下最多产出几组 POC 变体（2026-09-16）。
	//
	// 用户诉求："可以让 AI 直接给构建好的请求，可以给出**多组** POC 请求来"——
	// 同一漏洞常有多种可利用形态（不同参数、不同注入位置、不同编码），
	// 多给几组能让人工验证时有更多选择。上限 3 组是为控制 LLM 调用成本
	// （每组 1 次构造调用；不发送故没有判定调用）。
	caPocDryRunVariants = 3
)

// ============================================================================
// HTTP POC 的危险操作判定（2026-09-16）——「只构建不发送」的触发依据
// ============================================================================
// 背景（用户实测诉求）：代码审计链路对**危险操作**类漏洞（
// 可能导致数据库脏数据、或向服务器大量写文件）**不应真实发送** POC，
// 而应"把 AI 构建好的具体请求给出来，交人工确认后手动发起"。
// 此前这类发现要么被 LLM 提示词自觉约束（不可靠），要么给出带
// `<参数名>=<测试值>` 占位符的骨架（用户明确反馈"根本不知道该填什么"）。
//
// **镜像约束（必须保持一致）**：本判定与 `aiFun/AiBannedEnforcer.go` 的
// `checkHttpDangerousOperation` 是**同一口径的两份实现**——`aiFun` 依赖 `aiAgent`
// （反向 import 会成环），故无法直接复用。修改任一侧的判定口径时**必须同步另一侧**，
// 并跑 `caPocRaw_test.go` 与 `aiFun/AiBannedEnforcer_test.go`。
//
// 判定项（与 aiFun 同口径）：
//  1. method == DELETE：删除数据操作；
//  2. 写方法（非 GET/HEAD/OPTIONS）且 URL 命中删除类关键词：疑似删除接口；
//  3. URL 或 body 命中破坏性 SQL/命令特征：破坏性数据操作。
var httpDangerousURLKeywords = []string{"delete", "remove", "drop", "truncate", "clear", "destroy", "purge"}

// httpDangerousPayloadPatterns 破坏性数据操作特征（**与 aiFun 镜像的核心集**）：
// 这六项在 `aiFun/AiBannedEnforcer.go` 中同样存在，两边必须一致（有镜像测试锁住）。
var httpDangerousPayloadPatterns = []string{
	"drop table", "drop database", "truncate table", "delete from", "insert into", "rm -rf",
}

// pocExtraWriteOps POC 链路**额外**的"写操作"特征（2026-09-16）。
//
// 为什么需要额外一组（真机验证发现的漏判）：用户明确把"向服务器**大量写文件**"列为危险操作，
// 但文件上传型 POC（`POST /upload.php` + `Content-Disposition: form-data; filename="shell.php"`
// 的 multipart 体）既不命中 URL 关键词、也不命中上面的破坏性 SQL/命令特征——
// 实测该形态被**放行**，会在目标服务器落地文件。故补充写文件/写库特征。
//
// 匹配口径：`all` 中**所有**关键词都出现（小写、任意顺序）才算命中。
// 用共现而不是单词匹配，是为了避免误伤：`set`/`update`/`filename` 这类词在正常业务载荷里
// 也很常见（如搜索表单的 "last update"），单词匹配会让大量只读 POC 被误判为危险。
//
// **不作为镜像要求**：`aiFun` 的 `checkHttpDangerousOperation` 作用于 ReAct 工具调用
// （硬拦截，AI 无法继续），扩展它会改变普通渗透任务的工具可用性，超出本次范围。
// 本表只用于 POC 链路的"是否自动发送"判定（软处理：构建但交人工确认）。
var pocExtraWriteOps = []struct {
	all []string
	why string
}{
	{[]string{"content-disposition: form-data", "filename="}, "multipart 文件上传（会在服务器落地文件）"},
	{[]string{"move_uploaded_file"}, "文件上传处理函数（move_uploaded_file）"},
	{[]string{"file_put_contents"}, "文件写入函数（file_put_contents）"},
	{[]string{"fwrite(", "fopen("}, "文件写入（fwrite/fopen）"},
	{[]string{"update", "set"}, "SQL 写操作（UPDATE … SET 会改数据）"},
	{[]string{"chmod "}, "权限修改（chmod）"},
	{[]string{"wget ", "-o"}, "远程下载落地文件（wget -O）"},
	{[]string{"curl ", "-o "}, "远程下载落地文件（curl -o）"},
}

// pocHTTPDangerReason 判定一个 HTTP POC 是否属于"危险操作"（命中返回原因，未命中返回空串）。
//
// 未命中即可安全发送；命中则**不发送**，改为把构造好的请求作为证据记录（dry-run）。
func pocHTTPDangerReason(method, rawURL, body string) string {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == "" {
		m = "GET"
	}
	urlLower := strings.ToLower(strings.TrimSpace(rawURL))
	bodyLower := strings.ToLower(body)

	// 1) DELETE 方法：删除数据
	if m == "DELETE" {
		return "DELETE 请求会删除目标数据"
	}
	// 2) 写方法 + URL 删除类关键词
	if readOnly := m == "GET" || m == "HEAD" || m == "OPTIONS"; !readOnly {
		for _, kw := range httpDangerousURLKeywords {
			if strings.Contains(urlLower, kw) {
				return "写方法请求 URL 疑似删除/破坏类接口（命中 " + kw + "）"
			}
		}
	}
	// 3) URL 或请求体命中破坏性 SQL/命令特征
	for _, p := range httpDangerousPayloadPatterns {
		if strings.Contains(urlLower, p) {
			return "请求 URL 含破坏性数据操作特征（" + p + "）"
		}
		if bodyLower != "" && strings.Contains(bodyLower, p) {
			return "请求体含破坏性数据操作特征（" + p + "）"
		}
	}
	// 4) POC 链路额外写操作特征（写文件/写库；共现判定，见 pocExtraWriteOps 注释）
	if m == "PUT" {
		return "PUT 请求通常用于写入/上传（可能覆盖或落地文件）"
	}
	// 上传/写文件特征在 URL 与 body 上合并检查（multipart 的 boundary 常在 header，
	// 但 CLI/表单类载荷可能把 filename 放在 query 上）
	hay := urlLower + "\n" + bodyLower
	for _, op := range pocExtraWriteOps {
		hit := true
		for _, kw := range op.all {
			if !strings.Contains(hay, kw) {
				hit = false
				break
			}
		}
		if hit {
			return op.why
		}
	}
	return ""
}

// buildDryRunPocNote dry-run 的说明文案（同时用于 PocError 与数据包 Error，
// 让用户在结果面板/报告/扫描结果三处都能看到"为什么没有响应"）。
func buildDryRunPocNote(reason string) string {
	return "【危险操作·已构建但未发送】" + reason +
		"。为避免造成目标数据脏写或大量文件写入，本次**未向目标发送任何请求**（故无响应报文）；" +
		"以下请求为按审计规则构建的可复现 POC，请人工确认目标与影响后手动发起。"
}

// caDangerousRawOps 原始协议 POC 的**危险载荷黑名单**。
//
// 为什么必须有（安全边界）：POC 链路**不经过工具层的权限判定**——`classifyToolPerm` /
// `isDangerousHTTPMethod`（SafeGuard.go）只作用于 ReAct 工具调用，而 `verifyFindingWithPoc`
// 直连发送，对载荷的唯一约束原本只有提示词里的"只读"条款。HTTP 侧还有 method 级限制可借力，
// **TCP/UDP 一旦开放，写操作（Redis CONFIG SET 可写任意文件、SLAVEOF 劫持主从、
// FLUSHALL 清空数据）在协议层没有任何拦截**。故在发送前做命令级黑名单。
//
// 匹配口径：`all` 中**所有**关键词都出现（小写、任意顺序）才算命中。
// 之所以不是"整串匹配"：Redis 请求是 RESP 数组（`*3\r\n$6\r\nCONFIG\r\n$3\r\nSET\r\n`），
// 命令名与参数之间夹着长度前缀，`strings.Contains(payload, "config set")` 永远匹配不到。
//
// 取舍（如实记录）：本黑名单是**启发式**的，覆盖文本型协议（Redis/Memcached/常见 shell 破坏命令），
// **不做 SNMP set-request 的 BER 字节级识别**（需解析 ASN.1 结构，实现复杂且极易误判，
// 得不偿失）——该风险由提示词明确禁止 + 本条记录共同兜底。
var caDangerousRawOps = []struct {
	proto string   // 限定协议（空=两者都查）
	all   []string // 必须全部出现（小写）
	why   string
}{
	{"", []string{"config", "set"}, "Redis CONFIG SET（可写任意文件/改配置）"},
	{"", []string{"config", "rewrite"}, "Redis CONFIG REWRITE（覆写配置文件）"},
	{"", []string{"slaveof"}, "Redis SLAVEOF（主从劫持）"},
	{"", []string{"replicaof"}, "Redis REPLICAOF（主从劫持）"},
	{"", []string{"flushall"}, "Redis FLUSHALL（清空全部数据）"},
	{"", []string{"flushdb"}, "Redis FLUSHDB（清空当前库）"},
	{"", []string{"flush_all"}, "Memcached flush_all（清空全部缓存）"},
	{"", []string{"shutdown"}, "SHUTDOWN（关停服务）"},
	{"", []string{"module", "load"}, "MODULE LOAD（加载外部模块）"},
	{"", []string{"debug", "sleep"}, "DEBUG SLEEP（阻塞服务）"},
	{"", []string{"rm", "-rf"}, "删除文件（rm -rf）"},
	{"", []string{"mkfs"}, "格式化文件系统（mkfs）"},
	{"", []string{"dd", "of=/dev/"}, "裸设备写入（dd of=/dev/…）"},
	{"", []string{":(){", "};:"}, "fork 炸弹"},
}

// normalizePocProtocol 归一 LLM 给出的协议。空值依 URL scheme 推断，仍无法判定时回落 http
// （向后兼容：旧提示词/旧控制器产出的 spec 没有 protocol 字段）。
func normalizePocProtocol(spec caPocSpec) string {
	switch p := strings.ToLower(strings.TrimSpace(spec.Protocol)); p {
	case "tcp", "udp":
		return p
	case "http", "https":
		return "http"
	}
	u := strings.ToLower(strings.TrimSpace(spec.URL))
	switch {
	case strings.HasPrefix(u, "tcp://"):
		return "tcp"
	case strings.HasPrefix(u, "udp://"):
		return "udp"
	}
	return "http"
}

// normalizePocTarget 协议感知的目标归一（取代原先"一律补 http://"的硬编码）。
//
// 返回 (proto, addr, rawURL, err)：
//   - http → addr 为空，rawURL 是补全 scheme 的完整 URL（与原逻辑一致）；
//   - tcp/udp → addr 是 `host:port`，rawURL 是 `tcp://host:port` / `udp://host:port` 伪协议
//     （**绝不补 http://** —— 那会给 Redis 6379 生成语义错误的 HTTP 地址）。
//
// 目标取值优先级：spec.URL 里的 host:port → spec.Host + spec.Port。
func normalizePocTarget(spec caPocSpec) (proto, addr, rawURL string, err error) {
	proto = normalizePocProtocol(spec)
	raw := strings.TrimSpace(spec.URL)

	if proto == "http" {
		if raw == "" {
			return proto, "", "", fmt.Errorf("缺少 url")
		}
		if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
			raw = "http://" + raw
		}
		return proto, "", raw, nil
	}

	// tcp/udp：剥掉伪协议前缀与尾部斜杠，得到 host:port
	if raw != "" {
		hostPort := raw
		if i := strings.Index(hostPort, "://"); i >= 0 {
			hostPort = hostPort[i+3:]
		}
		hostPort = strings.TrimSuffix(strings.TrimSpace(hostPort), "/")
		if hostPort != "" {
			addr = hostPort
		}
	}
	if addr == "" {
		host := strings.TrimSpace(spec.Host)
		port := strings.TrimSpace(spec.Port)
		if host != "" && port != "" {
			addr = net.JoinHostPort(host, port)
		}
	}
	if addr == "" {
		return proto, "", "", fmt.Errorf("%s POC 必须给出目标 `url`（如 tcp://127.0.0.1:6379）或 `host` + `port`", proto)
	}
	return proto, addr, proto + "://" + addr, nil
}

// buildRawPocPayload 解析原始协议的发送载荷，三模式（hex > base64 > 转义文本），
// 优先级与 `tool_net.go` 的 `netParsePayload` 一致，LLM 学到的写法可直接复用。
//
// 允许返回空载荷：TCP 可以只连接读横幅（用于"端口开放/服务识别"类验证）。
func buildRawPocPayload(spec caPocSpec) ([]byte, error) {
	if h := strings.TrimSpace(spec.PayloadHex); h != "" {
		h = strings.TrimPrefix(strings.TrimPrefix(h, "0x"), "0X")
		// 容错：去掉空格/换行/冒号等分隔符（LLM 常按 Wireshark 风格分组书写）
		h = strings.NewReplacer(" ", "", "\n", "", "\r", "", "\t", "", ":", "").Replace(h)
		b, err := hex.DecodeString(h)
		if err != nil {
			return nil, fmt.Errorf("payload_hex 解析失败: %v", err)
		}
		return b, nil
	}
	if b64 := strings.TrimSpace(spec.PayloadB64); b64 != "" {
		b64 = strings.TrimPrefix(b64, "base64:")
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil {
			return nil, fmt.Errorf("payload_b64 解析失败: %v", err)
		}
		return b, nil
	}
	if p := spec.Payload; p != "" {
		return []byte(netUnescapePayload(p)), nil
	}
	return nil, nil
}

// pocRawPayloadGuard 发送前的危险载荷拦截（见 caDangerousRawOps 说明）。
func pocRawPayloadGuard(proto string, payload []byte) error {
	if len(payload) == 0 {
		return nil
	}
	low := strings.ToLower(string(payload))
	for _, d := range caDangerousRawOps {
		if d.proto != "" && d.proto != proto {
			continue
		}
		hit := true
		for _, kw := range d.all {
			if !strings.Contains(low, kw) {
				hit = false
				break
			}
		}
		if hit {
			return fmt.Errorf("载荷命中危险操作「%s」，已阻止发送（POC 只允许只读验证）", d.why)
		}
	}
	return nil
}

// buildRawPocRequestText 原始协议 POC 的"请求报文"文本。
//
// 与 HTTP 的 `buildPocRequestText` 不同，这里**没有请求行/状态行**概念，
// 因此以注释头 + hex 载荷的形式记录，既可作为数据包证据展示，也能被用户直接复制
// 到 `report_vuln`（其 tcp/udp 上报要求 `request` 为 hex）。
func buildRawPocRequestText(proto, addr string, payload []byte, banner string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# 协议: %s\n# 目标: %s\n", strings.ToUpper(proto), addr))
	if strings.TrimSpace(banner) != "" {
		sb.WriteString("# 连接后横幅: " + caOneLine(banner, 200) + "\n")
	}
	if len(payload) == 0 {
		sb.WriteString("# （未发送载荷：仅建立连接读取服务横幅）\n")
		return sb.String()
	}
	sb.WriteString(fmt.Sprintf("# 发送 %d 字节\n", len(payload)))
	sb.WriteString("# 载荷(hex): " + hex.EncodeToString(payload) + "\n")
	if txt := caOneLine(string(payload), 500); txt != "（空）" {
		sb.WriteString("# 载荷(文本): " + txt + "\n")
	}
	return sb.String()
}

// buildRawPocResponseText 原始协议 POC 的"响应报文"文本（hex + 可打印文本双视图）。
//
// 之所以给双视图：hex 是**权威证据**（判定与上报都以它为准），而文本视图便于人快速看懂
// （如 Redis 的 `+PONG`、Memcached 的 `STAT version …`）。
func buildRawPocResponseText(proto, resp string) string {
	if resp == "" {
		return fmt.Sprintf("# 协议: %s\n# （超时内无响应）\n", strings.ToUpper(proto))
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# 协议: %s\n# 响应 %d 字节\n", strings.ToUpper(proto), len(resp)))
	sb.WriteString("# 响应(hex): " + hex.EncodeToString([]byte(resp)) + "\n")
	if txt := caOneLine(resp, 800); txt != "（空）" {
		sb.WriteString("# 响应(文本): " + txt + "\n")
	}
	return sb.String()
}
