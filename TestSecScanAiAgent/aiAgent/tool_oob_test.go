package aiAgent

import (
	"errors"
	"net"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestOobRootDomain tempDomain → 根域名提取
func TestOobRootDomain(t *testing.T) {
	cases := map[string]string{
		"ai3f9k2m8xq1w.dns.secscan.cn": "dns.secscan.cn",
		"abc.example.com":              "example.com",
		"nolabel":                      "nolabel",
		"":                             "",
	}
	for in, want := range cases {
		if got := oobRootDomain(in); got != want {
			t.Errorf("oobRootDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestOobPrefixHost 通配前缀去 *
func TestOobPrefixHost(t *testing.T) {
	cases := map[string]string{
		"ai3f9k2m8xq1w*": "ai3f9k2m8xq1w",
		"plainprefix":    "plainprefix",
		"":               "",
	}
	for in, want := range cases {
		if got := oobPrefixHost(in); got != want {
			t.Errorf("oobPrefixHost(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestExecuteOobGeneratePayload payload 生成与 tag 校验
func TestExecuteOobGeneratePayload(t *testing.T) {
	//注入模拟控制器应答（reqID 经 command3 回传）
	savedCall := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, _ string, command3Str string, _ string, _ string, _ any) error {
		ResolveOobResponse(command3Str, []byte(`{"tempDomain":"ai3f9k2m8xq1w.dns.secscan.cn","prefix":"ai3f9k2m8xq1w*","expiresAt":"2026-08-29 23:59:59"}`))
		return nil
	}
	defer func() {
		conf.Call.SendTcpDataJson = savedCall
		oobDomainMu.Lock()
		oobDomainValue = nil
		oobDomainMu.Unlock()
	}()

	//正常：payload = 前缀去* + tag + . + 根域名（单首标签，符合平台 matchDnslogOwner）
	r := executeOobGeneratePayload(t.Context(), map[string]any{
		"tag": "ssrf1",
	}, &Session{})
	if !r.Success {
		t.Fatalf("期望成功, got: %s", r.Output)
	}
	if !strings.Contains(r.Output, "ai3f9k2m8xq1wssrf1.dns.secscan.cn") {
		t.Errorf("payload 拼装错误: %s", r.Output)
	}

	//缺 tag
	r = executeOobGeneratePayload(t.Context(), map[string]any{}, &Session{})
	if r.Success {
		t.Error("缺 tag 应失败")
	}

	//非法字符（DNS 标签安全）
	for _, bad := range []string{"a-b", "a.b", "a_b", "a b", "标签"} {
		r = executeOobGeneratePayload(t.Context(), map[string]any{"tag": bad}, &Session{})
		if r.Success {
			t.Errorf("tag %q 应被拒绝", bad)
		}
	}

	//超长
	r = executeOobGeneratePayload(t.Context(), map[string]any{"tag": strings.Repeat("a", 33)}, &Session{})
	if r.Success {
		t.Error("超长 tag 应被拒绝")
	}
}

// TestOobPendingResolve 请求-应答挂起/唤醒机制
func TestOobPendingResolve(t *testing.T) {
	reqID := "oob-test-1"
	oobMu.Lock()
	p := &oobPending{ch: make(chan []byte, 1)}
	oobWaiters[reqID] = p
	oobMu.Unlock()
	defer func() {
		oobMu.Lock()
		delete(oobWaiters, reqID)
		oobMu.Unlock()
	}()

	ResolveOobResponse(reqID, []byte(`{"success":true}`))
	select {
	case data := <-p.ch:
		if string(data) != `{"success":true}` {
			t.Errorf("应答数据不匹配: %s", data)
		}
	default:
		t.Fatal("唤醒后 channel 应有数据")
	}

	//未知 reqID 不 panic、不投递
	ResolveOobResponse("no-such-req", []byte(`{}`))
}

// TestOobToolsRegistered 工具已注册且全部安全
func TestOobToolsRegistered(t *testing.T) {
	tools := buildToolRegistry()
	want := map[string]bool{"oob_get_domain": false, "oob_generate_payload": false, "oob_check_hits": false}
	for _, tool := range tools {
		if _, ok := want[tool.Name]; ok {
			want[tool.Name] = true
			if tool.Danger {
				t.Errorf("%s 应为安全工具", tool.Name)
			}
			if tool.DynamicDanger != nil {
				t.Errorf("%s 不应有动态危险判定", tool.Name)
			}
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("工具 %s 未注册", name)
		}
	}
}

// oobHitsStub 用"平台真实信封"应答 OOB 查询（reqID 经 command3 回传）
func oobHitsStub(t *testing.T, payload string) func() {
	t.Helper()
	saved := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, _ string, command3Str string, _ string, _ string, _ any) error {
		ResolveOobResponse(command3Str, []byte(payload))
		return nil
	}
	return func() { conf.Call.SendTcpDataJson = saved }
}

// TestOobQueryHitsPlatformEnvelope 反连命中必须能解析平台**真实信封**（2026-09-17 用户实测缺陷的回归护栏）
//
// 缺陷原貌：平台 `/api/v1/dnslog/records` 返回的记录数组在 `data` 键下（见平台 handleDnslogRecords），
// 而 AiAgent 只解析 `list`/`records` → 永远 0 条且不报错 → "平台明明有回连记录，AI 却回暂无命中"，
// 把 SSRF/XXE/无回显 RCE 判成不可利用。
func TestOobQueryHitsPlatformEnvelope(t *testing.T) {
	// ① 平台生产信封：{success,total,page,data:[...]}
	restore := oobHitsStub(t, `{"success":true,"total":1,"page":1,"data":[{"id":9,"domain":"dns.secscan.cn","qname":"aibmqdgu2uwp9yssrfwebhook.dns.secscan.cn","payload":"ssrfwebhook","qtype":"A","sourceIp":"1.2.3.4","createdAt":"2026-09-17 02:40:16","pushed":0}]}`)
	hits, _, err := oobQueryHits("ssrfwebhook")
	restore()
	if err != nil {
		t.Fatalf("解析平台信封失败: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("应解析出 1 条命中（记录在 data 键下），实际 %d 条", len(hits))
	}
	if hits[0].QName != "aibmqdgu2uwp9yssrfwebhook.dns.secscan.cn" || hits[0].Payload != "ssrfwebhook" ||
		hits[0].SourceIP != "1.2.3.4" || hits[0].QType != "A" || hits[0].CreatedAt == "" {
		t.Fatalf("命中字段解析错位: %+v", hits[0])
	}

	// ② 历史信封（list/records）仍兼容
	restore = oobHitsStub(t, `{"success":true,"list":[{"qname":"x.dns.secscan.cn","payload":"t1"}]}`)
	hits, _, err = oobQueryHits("t1")
	restore()
	if err != nil || len(hits) != 1 {
		t.Fatalf("历史 list 信封应兼容: hits=%d err=%v", len(hits), err)
	}

	// ③ 真无命中：total=0 + data 空 → 返回空且不报错
	restore = oobHitsStub(t, `{"success":true,"total":0,"page":1,"data":[]}`)
	hits, _, err = oobQueryHits("nothing")
	restore()
	if err != nil || len(hits) != 0 {
		t.Fatalf("真无命中应返回空列表: hits=%d err=%v", len(hits), err)
	}

	// ④ total>0 却一条都解析不出来（信封变更）→ 必须报错，不能静默当"没有命中"
	restore = oobHitsStub(t, `{"success":true,"total":3,"page":1,"items":[{"qname":"x"}]}`)
	_, _, err = oobQueryHits("t")
	restore()
	if err == nil {
		t.Fatal("平台声称有 3 条却解析不出记录时必须报错（否则 AI 会把解析失败当成没有回连）")
	}
	if !strings.Contains(err.Error(), "解析失败") {
		t.Fatalf("错误信息应说明解析失败: %v", err)
	}
}

// TestOobUnavailableOutput 平台不可用必须是"能力缺失"结论，而不是"没有回连"
func TestOobUnavailableOutput(t *testing.T) {
	out := oobUnavailableOutput(errors.New("反连平台返回 502: bad gateway"))
	for _, want := range []string{"不可用", "502", "不代表目标没有回连", "不要", "finish"} {
		if !strings.Contains(out, want) {
			t.Fatalf("不可用文案缺少关键信息 %q:\n%s", want, out)
		}
	}
}

// TestOobToolDescriptionsStateWildcardRule 三个工具的说明必须写清"只能替换通配前缀里的 *"
// （用户诉求：AI 自己随机造域名 → 平台不知道推给谁 → 后台显示未推送、AI 查不到）
func TestOobToolDescriptionsStateWildcardRule(t *testing.T) {
	tools := map[string]string{}
	for _, tl := range oobTools() {
		tools[tl.Name] = tl.Description
	}
	gen := tools["oob_generate_payload"]
	if !strings.Contains(gen, "前缀") || !strings.Contains(gen, "*") {
		t.Fatalf("oob_generate_payload 说明未讲清通配前缀规则:\n%s", gen)
	}
	if !strings.Contains(gen, "不要自己") && !strings.Contains(gen, "不要自造") {
		t.Fatalf("oob_generate_payload 未禁止自造域名:\n%s", gen)
	}
	get := tools["oob_get_domain"]
	if !strings.Contains(get, "*") || !strings.Contains(get, "不可用") {
		t.Fatalf("oob_get_domain 说明应包含通配前缀规则与不可用结论:\n%s", get)
	}
	chk := tools["oob_check_hits"]
	if !strings.Contains(chk, "不可用") || !strings.Contains(chk, "不能") {
		t.Fatalf("oob_check_hits 说明应区分「没命中」与「查不了」:\n%s", chk)
	}
}

// TestOobToolDescriptionsStateHardRule 三个工具的说明必须写死「前缀硬规则」（2026-09-17 加强）
//
// 用户诉求：**明确写死规则**——前缀形如 ai3f9k2m8xq1w5t7r*、只有 * 可替换、前缀一个字都不能改；
// 且必须讲清"前缀是每个部署各自生成的、示例不可照抄"（控制器由多人分别部署，写死一个前缀会串号）。
func TestOobToolDescriptionsStateHardRule(t *testing.T) {
	tools := map[string]string{}
	for _, tl := range oobTools() {
		tools[tl.Name] = tl.Description
	}
	get, gen, chk := tools["oob_get_domain"], tools["oob_generate_payload"], tools["oob_check_hits"]

	// ① 形状示例 + 只有 * 可替换 + 前缀不能改
	if !strings.Contains(get, "ai3f9k2m8xq1w5t7r*") {
		t.Fatalf("oob_get_domain 应给出前缀形状示例（ai3f9k2m8xq1w5t7r*）:\n%s", get)
	}
	for _, want := range []string{"只有末尾的 `*` 是可替换部分", "一个字都不能改"} {
		if !strings.Contains(get, want) || !strings.Contains(gen, want) {
			t.Fatalf("get/generate 说明应含硬规则 %q:\n--- get ---\n%s\n--- gen ---\n%s", want, get, gen)
		}
	}
	// ② 前缀是"每个部署各不相同"，示例不可照抄（否则多人部署会串号/照抄示例必然不匹配）
	for _, want := range []string{"每个部署", "不要照抄"} {
		if !strings.Contains(get, want) {
			t.Fatalf("oob_get_domain 必须说明前缀每部署不同且示例不可照抄（缺 %q）:\n%s", want, get)
		}
	}
	// ③ 自检通过 ⇒ 未命中可作否定证据；不可用/解析失败 ⇒ 不能
	for _, want := range []string{"否定证据", "自检"} {
		if !strings.Contains(chk, want) {
			t.Fatalf("oob_check_hits 说明应给出「未命中可作否定证据」的口径（缺 %q）:\n%s", want, chk)
		}
	}
	for _, want := range []string{"反连平台当前不可用", "反连记录解析失败"} {
		if !strings.Contains(chk, want) {
			t.Fatalf("oob_check_hits 应列出不能下否定结论的情形（缺 %q）:\n%s", want, chk)
		}
	}
	// ④ 自检保留标签要告知（否则 AI 用 selftest 当 tag，命中会被系统过滤、白测一轮）
	if !strings.Contains(gen, oobSelfTestTagPrefix) || !strings.Contains(chk, oobSelfTestTagPrefix) {
		t.Fatalf("生成/查询说明都应提示 %s 是保留标签", oobSelfTestTagPrefix)
	}
}

// TestRemoveOobTools 反连不可用时 oob_* 三件套必须从工具注册表移除（真禁用，而非只声明）
func TestRemoveOobTools(t *testing.T) {
	before := buildToolRegistry()
	if len(filterToolsByName(before, oobToolNames())) != 3 {
		t.Fatal("前置条件：全量注册表应含 oob_* 三件套")
	}
	after := removeOobTools(before)
	if got := filterToolsByName(after, oobToolNames()); len(got) != 0 {
		t.Fatalf("移除后不应再有 oob_*: %v", got)
	}
	if len(after) != len(before)-3 {
		t.Fatalf("只应移除 3 个工具：before=%d after=%d", len(before), len(after))
	}
	// 收尾工具等不能被误删（否则任务无法结束）
	if len(filterToolsByName(after, []string{"finish", "http_request"})) != 2 {
		t.Fatal("移除 OOB 不得影响其它工具（尤其 finish）")
	}
}

// filterToolsByName 取指定名字的工具（测试辅助）
func filterToolsByName(tools []*Tool, names []string) []string {
	index := map[string]bool{}
	for _, t := range tools {
		index[t.Name] = true
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if index[n] {
			out = append(out, n)
		}
	}
	return out
}

// TestNewSessionDropsOobToolsWhenUnavailable 会话创建：任务带不可用原因 → 注册表里没有 oob_*
func TestNewSessionDropsOobToolsWhenUnavailable(t *testing.T) {
	// 不可用：三个工具都不在会话工具表里（模型看不到 → 不会调用 → 不会拿未命门下结论）
	s := newSession(conf.AiPentestTask{
		SkillToolNames: []string{"http_request", "oob_get_domain", "oob_check_hits"},
		OobUnavailable: "反连平台自检未通过: 解析自检域名失败",
	}, conf.AiConfig{}, nil, "")
	if got := filterToolsByName(s.Tools, oobToolNames()); len(got) != 0 {
		t.Fatalf("OOB 不可用时不应注册 oob_* 工具: %v", got)
	}
	if got := filterToolsByName(s.Tools, []string{"http_request"}); len(got) != 1 {
		t.Fatal("其它白名单工具不能被误删")
	}

	// 可用：三个工具都在（照常提供）
	s2 := newSession(conf.AiPentestTask{SkillToolNames: []string{"oob_get_domain", "oob_check_hits"}},
		conf.AiConfig{}, nil, "")
	if got := filterToolsByName(s2.Tools, oobToolNames()); len(got) != 2 {
		t.Fatalf("OOB 可用时工具应在表里: %v", got)
	}
}

// TestOobDisabledGuardBlocksCalls 会话级禁用时，三个工具直接给出"能力已禁用"结论，不发请求
func TestOobDisabledGuardBlocksCalls(t *testing.T) {
	// 刻意把 TCP 通道置空：若守卫失效，工具会走到发请求路径并 panic/报别的错
	saved := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = nil
	defer func() { conf.Call.SendTcpDataJson = saved }()

	reason := "反连平台自检未通过: 自检域名解析成功但平台未返回对应回连记录"
	s := &Session{Task: conf.AiPentestTask{OobUnavailable: reason}}
	cases := []struct {
		name string
		fn   func() ToolResult
	}{
		{"oob_get_domain", func() ToolResult { return executeOobGetDomain(t.Context(), map[string]any{}, s) }},
		{"oob_generate_payload", func() ToolResult {
			return executeOobGeneratePayload(t.Context(), map[string]any{"tag": "ssrf1"}, s)
		}},
		{"oob_check_hits", func() ToolResult { return executeOobCheckHits(t.Context(), map[string]any{"tag": "ssrf1"}, s) }},
	}
	for _, c := range cases {
		r := c.fn()
		if r.Success {
			t.Fatalf("%s 在禁用状态下不应成功", c.name)
		}
		for _, want := range []string{"已被系统禁用", reason, "不代表目标没有回连", "finish"} {
			if !strings.Contains(r.Output, want) {
				t.Fatalf("%s 禁用文案缺少 %q:\n%s", c.name, want, r.Output)
			}
		}
	}
}

// TestOobGeneratePayloadRejectsSelfTestTag 自检保留标签必须被拒（否则命中会被系统过滤、白测一轮）
func TestOobGeneratePayloadRejectsSelfTestTag(t *testing.T) {
	savedCall := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, _ string, command3Str string, _ string, _ string, _ any) error {
		ResolveOobResponse(command3Str, []byte(`{"tempDomain":"ai3f9k2m8xq1w.dns.secscan.cn","prefix":"ai3f9k2m8xq1w*","expiresAt":"2026-08-29 23:59:59"}`))
		return nil
	}
	defer func() {
		conf.Call.SendTcpDataJson = savedCall
		oobDomainMu.Lock()
		oobDomainValue = nil
		oobDomainMu.Unlock()
	}()

	r := executeOobGeneratePayload(t.Context(), map[string]any{"tag": oobSelfTestTagPrefix + "abc"}, &Session{})
	if r.Success || !strings.Contains(r.Output, "保留标签") {
		t.Fatalf("selftest 前缀的 tag 应被拒绝并说明原因: %+v", r)
	}
}

// TestOobSelfTestRecordsFiltered 控制器自检流量不得算作 AI 的命中，也不得触发"解析失败"报错
func TestOobSelfTestRecordsFiltered(t *testing.T) {
	// ① 平台上同时有自检记录与真实记录：只返回真实那条
	restore := oobHitsStub(t, `{"success":true,"total":2,"page":1,"data":[`+
		`{"qname":"aibmqdgu2uwp9ysselftestabcd1234.dns.secscan.cn","payload":"selftestabcd1234","qtype":"A","sourceIp":"127.0.0.1","createdAt":"2026-09-17 03:00:00"},`+
		`{"qname":"aibmqdgu2uwp9ysssrf1.dns.secscan.cn","payload":"ssrf1","qtype":"A","sourceIp":"10.0.0.9","createdAt":"2026-09-17 03:00:05"}]}`)
	hits, _, err := oobQueryHits("")
	restore()
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(hits) != 1 || hits[0].Payload != "ssrf1" {
		t.Fatalf("自检记录必须被过滤，只留真实命中: %+v", hits)
	}

	// ② 只有自检记录：结果是"真无命中"（不能报错，也不能把自检当成目标回连）
	restore = oobHitsStub(t, `{"success":true,"total":1,"page":1,"data":[`+
		`{"qname":"aibmqdgu2uwp9ysselftestabcd1234.dns.secscan.cn","payload":"selftestabcd1234"}]}`)
	hits, _, err = oobQueryHits("")
	restore()
	if err != nil || len(hits) != 0 {
		t.Fatalf("只有自检记录时应视为无命中: hits=%d err=%v", len(hits), err)
	}

	// ③ 信封变更（total>0 但一条都解析不出来）仍必须报错——过滤不能掩盖该保护
	restore = oobHitsStub(t, `{"success":true,"total":3,"page":1,"items":[{"qname":"x"}]}`)
	_, _, err = oobQueryHits("")
	restore()
	if err == nil || !strings.Contains(err.Error(), "解析失败") {
		t.Fatalf("信封变更仍须报错（自检过滤不得削弱该护栏）: %v", err)
	}
}

// TestOobCheckHitsNoHitAllowsNegativeConclusion 未命中时的返回文案必须授权"否定证据"口径
func TestOobCheckHitsNoHitAllowsNegativeConclusion(t *testing.T) {
	restore := oobHitsStub(t, `{"success":true,"total":0,"page":1,"data":[]}`)
	r := executeOobCheckHits(t.Context(), map[string]any{"tag": "ssrf1"}, &Session{})
	restore()
	if !r.Success {
		t.Fatalf("查询成功但无命中不应判失败: %s", r.Output)
	}
	for _, want := range []string{"暂无反连命中", "否定证据", "已做带外验证且未命中", "禁止 DNS"} {
		if !strings.Contains(r.Output, want) {
			t.Fatalf("未命中文案缺少 %q:\n%s", want, r.Output)
		}
	}
}

// TestOobDisabledOutput oobDisabledOutput 文案：禁用原因 + 不得下否定结论 + 替代手段
func TestOobDisabledOutput(t *testing.T) {
	out := oobDisabledOutput("反连平台自检未通过: 解析自检域名失败")
	for _, want := range []string{"已被系统禁用", "解析自检域名失败", "未命中", "不代表目标没有回连", "时间延迟", "finish"} {
		if !strings.Contains(out, want) {
			t.Fatalf("禁用文案缺少 %q:\n%s", want, out)
		}
	}
	// 空原因也要给出可读文案（不能出现"（）："这类空洞句）
	if out := oobDisabledOutput("  "); !strings.Contains(out, "未返回具体原因") {
		t.Fatalf("空原因应回退为可读说明:\n%s", out)
	}
}
