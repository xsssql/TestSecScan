package aiAgent

// caPocRaw_test.go —— 代码审计 POC 的 TCP/UDP 协议支撑（2026-09-16）
//
// 覆盖四组：
//  ① 协议归一与目标归一（http 补 scheme / tcp/udp 用 host:port 且**绝不**补 http://）；
//  ② 载荷解析三模式（hex > b64 > 转义文本，含分隔符容错）；
//  ③ 危险载荷黑名单（Redis/Memcached 写操作必须被拦；只读探测必须放行）；
//  ④ 报文文本构造（hex 与文本双视图、无载荷时说明"仅连接"）。
//
// 背景（用户诉求）：代码审计链路此前是**纯 HTTP 单路径**，Redis/Memcached 等非 HTTP
// 发现无法验证——本文件守住刚补上的协议化能力。

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

func specHTTP() caPocSpec {
	return caPocSpec{URL: "10.0.0.1:811/x", Method: "GET", Reason: "http"}
}

func specRedis() caPocSpec {
	return caPocSpec{Protocol: "tcp", URL: "tcp://10.0.0.1:6379", PayloadHex: "2a310d0a24340d0a50494e470d0a", Reason: "redis unauth"}
}

// ── ① 协议归一与目标归一 ────────────────────────────────────────────────────

func TestNormalizePocProtocolByURLScheme(t *testing.T) {
	// 未给 protocol 时按 URL scheme 推断（向后兼容：旧提示词没有 protocol 字段）
	if got := normalizePocProtocol(caPocSpec{URL: "tcp://h:6379"}); got != "tcp" {
		t.Errorf("tcp:// 应推断为 tcp，实际 %q", got)
	}
	if got := normalizePocProtocol(caPocSpec{URL: "udp://h:11211"}); got != "udp" {
		t.Errorf("udp:// 应推断为 udp，实际 %q", got)
	}
	if got := normalizePocProtocol(caPocSpec{URL: "http://h/x"}); got != "http" {
		t.Errorf("http:// 应推断为 http，实际 %q", got)
	}
	// 显式 protocol 优先于 scheme 推断
	if got := normalizePocProtocol(caPocSpec{Protocol: "tcp", URL: "http://h/x"}); got != "tcp" {
		t.Errorf("显式 protocol 应优先，实际 %q", got)
	}
	// 空/未知回落 http（关键兼容性）
	for _, s := range []caPocSpec{{}, {Protocol: "https"}, {Protocol: "gopher"}} {
		if got := normalizePocProtocol(s); got != "http" {
			t.Errorf("未知协议应回落 http，输入 %+v 实际 %q", s, got)
		}
	}
}

func TestNormalizePocTargetHTTPUnchanged(t *testing.T) {
	// HTTP 分支行为必须与改造前一致（补 http://）
	proto, addr, u, err := normalizePocTarget(specHTTP())
	if err != nil || proto != "http" || addr != "" {
		t.Fatalf("http 分支不应有 addr/err，实际 proto=%q addr=%q err=%v", proto, addr, err)
	}
	if u != "http://10.0.0.1:811/x" {
		t.Errorf("http 缺 scheme 应补 http://，实际 %q", u)
	}
	// 已带 https 不重复补
	_, _, u2, _ := normalizePocTarget(caPocSpec{URL: "https://h/x"})
	if u2 != "https://h/x" {
		t.Errorf("https 不应被改写，实际 %q", u2)
	}
}

func TestNormalizePocTargetRawProtocols(t *testing.T) {
	// tcp：addr 为 host:port，URL 为伪协议，**绝不能**出现 http://
	proto, addr, u, err := normalizePocTarget(specRedis())
	if err != nil {
		t.Fatalf("tcp POC 不应报错: %v", err)
	}
	if proto != "tcp" || addr != "10.0.0.1:6379" {
		t.Errorf("tcp 归一错误: proto=%q addr=%q", proto, addr)
	}
	if u != "tcp://10.0.0.1:6379" {
		t.Errorf("URL 应为 tcp:// 伪协议，实际 %q", u)
	}
	if strings.Contains(u, "http://") {
		t.Error("tcp 目标不得被补成 http://（Redis 6379 不是 HTTP 服务）")
	}
	// udp
	_, addr2, u2, _ := normalizePocTarget(caPocSpec{Protocol: "udp", Host: "10.0.0.2", Port: "11211"})
	if addr2 != "10.0.0.2:11211" || u2 != "udp://10.0.0.2:11211" {
		t.Errorf("udp 由 host+port 归一错误: addr=%q url=%q", addr2, u2)
	}
	// 裸 host:port（无伪协议前缀）+ protocol=tcp 也应正确
	_, addr3, u3, _ := normalizePocTarget(caPocSpec{Protocol: "tcp", URL: "10.0.0.3:3306"})
	if addr3 != "10.0.0.3:3306" || u3 != "tcp://10.0.0.3:3306" {
		t.Errorf("裸 host:port 归一错误: addr=%q url=%q", addr3, u3)
	}
	// 无任何目标 → 报错（不静默发出错误请求）
	if _, _, _, err := normalizePocTarget(caPocSpec{Protocol: "tcp"}); err == nil {
		t.Error("tcp POC 无目标应报错")
	}
}

// ── ② 载荷解析三模式 ───────────────────────────────────────────────────────

func TestBuildRawPocPayloadModes(t *testing.T) {
	// hex（含 0x 前缀与分隔符容错）
	p, err := buildRawPocPayload(caPocSpec{PayloadHex: "0x50 49 4e 47 0d 0a"})
	if err != nil || string(p) != "PING\r\n" {
		t.Errorf("hex 载荷解析错误: %q err=%v", string(p), err)
	}
	// hex 冒号分隔（Wireshark 风格）
	p2, _ := buildRawPocPayload(caPocSpec{PayloadHex: "50:49:4e:47"})
	if string(p2) != "PING" {
		t.Errorf("冒号分隔 hex 解析错误: %q", string(p2))
	}
	// base64（可带 base64: 前缀）
	p3, err := buildRawPocPayload(caPocSpec{PayloadB64: "base64:UElORw0K"})
	if err != nil || string(p3) != "PING\r\n" {
		t.Errorf("b64 载荷解析错误: %q err=%v", string(p3), err)
	}
	// 文本转义
	p4, _ := buildRawPocPayload(caPocSpec{Payload: `PING\r\n`})
	if string(p4) != "PING\r\n" {
		t.Errorf("转义文本解析错误: %q", string(p4))
	}
	// 优先级 hex > b64 > text
	p5, _ := buildRawPocPayload(caPocSpec{PayloadHex: "4142", PayloadB64: "base64:Q0Q=", Payload: "EF"})
	if string(p5) != "AB" {
		t.Errorf("hex 应优先，实际 %q", string(p5))
	}
	// 空载荷合法（TCP 可只连读横幅）
	p6, err := buildRawPocPayload(caPocSpec{})
	if err != nil || len(p6) != 0 {
		t.Errorf("空载荷应合法返回空，实际 %q err=%v", p6, err)
	}
	// 非法 hex 报错（不静默发空包）
	if _, err := buildRawPocPayload(caPocSpec{PayloadHex: "zz"}); err == nil {
		t.Error("非法 hex 应报错")
	}
}

// ── ③ 危险载荷黑名单（安全边界）────────────────────────────────────────────

func TestPocRawPayloadGuardBlocksWrites(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		// Redis RESP 形态：命令名与参数被长度前缀分隔，黑名单必须用"多关键词共现"才认得出
		{"Redis CONFIG SET", "*4\r\n$6\r\nCONFIG\r\n$3\r\nSET\r\n$3\r\ndir\r\n$4\r\n/tmp\r\n"},
		{"Redis SLAVEOF", "*3\r\n$7\r\nSLAVEOF\r\n$1\r\n1\r\n$4\r\n1234\r\n"},
		{"Redis REPLICAOF", "*3\r\n$9\r\nREPLICAOF\r\n$1\r\n1\r\n$4\r\n1234\r\n"},
		{"Redis FLUSHALL", "*1\r\n$8\r\nFLUSHALL\r\n"},
		{"Redis FLUSHDB", "*1\r\n$7\r\nFLUSHDB\r\n"},
		{"Redis CONFIG REWRITE", "*2\r\n$6\r\nCONFIG\r\n$7\r\nREWRITE\r\n"},
		{"Memcached flush_all", "flush_all\r\n"},
		{"shutdown", "SHUTDOWN\r\n"},
		{"fork bomb", ":(){ :|:& };:"},
		{"rm -rf", "rm -rf /tmp/x"},
	}
	for _, c := range cases {
		if err := pocRawPayloadGuard("tcp", []byte(c.payload)); err == nil {
			t.Errorf("%s 应被拦截，实际放行", c.name)
		} else if !strings.Contains(err.Error(), "危险操作") {
			t.Errorf("%s 拦截原因应说明危险操作，实际 %q", c.name, err.Error())
		}
	}
}

func TestPocRawPayloadGuardAllowsReadOnly(t *testing.T) {
	// 只读探测必须放行（否则功能不可用）
	allowed := []string{
		"*1\r\n$4\r\nPING\r\n",              // Redis PING
		"*2\r\n$4\r\nINFO\r\n$3\r\nall\r\n", // Redis INFO（只读）
		"stats\r\n",                         // Memcached stats
		"version\r\n",                       // Memcached version
		"get foo\r\n",                       // Memcached get（读）
		"",                                  // 空载荷（仅连接读横幅）
	}
	for _, p := range allowed {
		if err := pocRawPayloadGuard("tcp", []byte(p)); err != nil {
			t.Errorf("只读载荷 %q 不应被拦截，实际 %v", p, err)
		}
	}
}

// ── ④ 报文文本构造 ─────────────────────────────────────────────────────────

func TestBuildRawPocRequestText(t *testing.T) {
	got := buildRawPocRequestText("tcp", "10.0.0.1:6379", []byte("PING\r\n"), "+OK banner")
	for _, want := range []string{"# 协议: TCP", "10.0.0.1:6379", "50494e470d0a", "横幅"} {
		if !strings.Contains(got, want) {
			t.Errorf("请求文本应含 %q，实际：\n%s", want, got)
		}
	}
	// 无载荷时说明"仅建立连接读横幅"（避免用户以为漏发了载荷）
	empty := buildRawPocRequestText("udp", "h:11211", nil, "")
	if !strings.Contains(empty, "未发送载荷") {
		t.Errorf("无载荷应说明仅连接，实际：\n%s", empty)
	}
}

func TestBuildRawPocResponseText(t *testing.T) {
	got := buildRawPocResponseText("tcp", "+PONG\r\n")
	if !strings.Contains(got, "# 协议: TCP") {
		t.Error("响应文本应标注协议")
	}
	// hex 与文本双视图都必须有（hex 是权威证据，文本便于人读）
	hex := ""
	for _, ln := range strings.Split(got, "\n") {
		if strings.HasPrefix(ln, "# 响应(hex): ") {
			hex = strings.TrimPrefix(ln, "# 响应(hex): ")
		}
	}
	if !strings.HasPrefix(hex, "2b504f4e47") {
		t.Errorf("响应 hex 视图错误：%q（完整：\n%s）", hex, got)
	}
	if !strings.Contains(got, "+PONG") {
		t.Errorf("响应文本视图应含 +PONG，实际：\n%s", got)
	}
	// 无响应时明确说明（不等于"不存在"）
	if noResp := buildRawPocResponseText("udp", ""); !strings.Contains(noResp, "无响应") {
		t.Errorf("空响应应说明，实际：\n%s", noResp)
	}
}

func TestBuildRawPocJudgePromptCarriesProtocol(t *testing.T) {
	f := caPocFinding()
	got := buildRawPocJudgePrompt(f, "tcp", "10.0.0.1:6379", specRedis(),
		"# 载荷(hex): 50494e47", "# 响应(hex): 2b504f4e47\n# 响应(文本): +PONG")
	for _, want := range []string{"TCP", "10.0.0.1:6379", "hex", "+PONG", "端口开放"} {
		if !strings.Contains(got, want) {
			t.Errorf("判定提示词应含 %q，实际：\n%s", want, got)
		}
	}
}

// caPocFinding 构造一条用于提示词断言的发现
func caPocFinding() conf.AiAuditFinding {
	return conf.AiAuditFinding{
		RuleIde: "audit-rule-redis-unauth", RuleName: "Redis 未授权访问",
		CweId: "CWE-306", File: "app/Config.php", Line: 12,
		MatchText: `new Redis("127.0.0.1", 6379)`,
	}
}
