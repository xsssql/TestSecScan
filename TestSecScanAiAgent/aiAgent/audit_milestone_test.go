package aiAgent

// ============================================================================
// audit_milestone_test.go —— 工作流导图「里程碑埋点」契约（2026-09-17）
// ============================================================================
// 由来（用户诉求）：GUI「AI 渗透代理 → 工作流日志」此前靠**正则解析中文自由文本**画思维导图，
// 文案一改就失效，且一条发现下还挂着"构建 POC N 个 → 每条 POC 明细"等中间节点，导图爆炸。
// 用户指定的做法："相当于是在关键的地方加上埋点，然后通过埋点自动构建这个思维图"，
// 目标结构："任务名称(域名) > 代码审计 > 50 个分支 > 每个分支下面 AI 调用了哪些工具
// > 每个漏洞 构建 POC 是否成功"。
//
// 本文件盯住三件最容易静默失效的事：
//  1. **三端常量镜像**：Kind 取值/Ref 字段任一端漏了，GUI 认不出埋点（表现为导图缺分支，且不报错）；
//  2. **载荷判定口径**：`verdict` 是 GUI 判断"POC 是否成功"的唯一依据，
//     它的四态映射必须有行为测试（不是读源码猜）；
//  3. **关键点确实发了埋点**：每个关键点漏发一条，导图就少一层（同样不报错）。
// ============================================================================

import (
	"os"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestMilestoneConstantsMirror 三端里程碑常量必须逐字一致，且统一 ms. 前缀
func TestMilestoneConstantsMirror(t *testing.T) {
	if conf.AiMsPrefix != "ms." {
		t.Errorf("AiMsPrefix 应为 ms.，实际 %q——GUI 按前缀判定里程碑，改了就全认不出", conf.AiMsPrefix)
	}
	want := map[string]string{
		"AiMsSession":     "ms.session",
		"AiMsAuditScan":   "ms.audit_scan",
		"AiMsAuditDedup":  "ms.audit_dedup",
		"AiMsVerifyStart": "ms.verify_start",
		"AiMsFindingDone": "ms.finding_done",
		"AiMsVerifyDone":  "ms.verify_done",
	}
	got := map[string]string{
		"AiMsSession":     conf.AiMsSession,
		"AiMsAuditScan":   conf.AiMsAuditScan,
		"AiMsAuditDedup":  conf.AiMsAuditDedup,
		"AiMsVerifyStart": conf.AiMsVerifyStart,
		"AiMsFindingDone": conf.AiMsFindingDone,
		"AiMsVerifyDone":  conf.AiMsVerifyDone,
	}
	for name, v := range want {
		if got[name] != v {
			t.Errorf("%s 取值应为 %q，实际 %q", name, v, got[name])
		}
		if !strings.HasPrefix(got[name], conf.AiMsPrefix) {
			t.Errorf("%s=%q 缺 %s 前缀，GUI 不会把它当里程碑", name, got[name], conf.AiMsPrefix)
		}
	}
	// 跨模块读源码（读不到则跳过，适配不同检出布局）
	paths := map[string]string{
		"控制器": "../../TestSecController/config/AiAgent.go",
		"GUI": "../../TestSecScanGui/src/components/js/utils/workflowMindmap.ts",
	}
	for name, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Logf("%s 源码不可读，跳过：%v", name, err)
			continue
		}
		src := string(b)
		for _, v := range want {
			if !strings.Contains(src, v) {
				t.Errorf("%s 侧未声明里程碑 %q —— 三端镜像断裂，导图会缺分支且不报错", name, v)
			}
		}
	}
}

// TestAuditFindingDonePayloadVerdict verdict 四态是 GUI 判定"POC 是否成功"的唯一依据
func TestAuditFindingDonePayloadVerdict(t *testing.T) {
	cases := []struct {
		name string
		f    conf.AiAuditFinding
		want string
	}{
		{
			name: "实测通过",
			f:    conf.AiAuditFinding{Id: "f-0007", Status: conf.AiAuditFindingConfirmed, PocAttempted: 1, PocVerified: 1, PocStatusCode: 200},
			want: "poc_ok",
		},
		{
			name: "已发送但未通过",
			f:    conf.AiAuditFinding{Id: "f-0008", Status: conf.AiAuditFindingConfirmed, PocAttempted: 1, PocVerified: 0, PocStatusCode: 200},
			want: "poc_fail",
		},
		{
			// 危险操作 dry-run：请求根本没发出去，不能算"失败"（与 auditPocSuffix 的口径一致）
			name: "危险操作未发送",
			f:    conf.AiAuditFinding{Id: "f-0009", Status: conf.AiAuditFindingConfirmed, PocAttempted: 1, PocDryRun: 1},
			want: "poc_dry_run",
		},
		{
			name: "未构建 POC（误报）",
			f:    conf.AiAuditFinding{Id: "f-0010", Status: conf.AiAuditFindingFalsePositive},
			want: "no_poc",
		},
	}
	for _, c := range cases {
		pay := auditFindingDonePayload(&c.f, 3, 50, "")
		if pay["verdict"] != c.want {
			t.Errorf("%s：verdict 应为 %s，实际 %v", c.name, c.want, pay["verdict"])
		}
		if pay["index"] != 3 || pay["total"] != 50 {
			t.Errorf("%s：序号/总数未进载荷（导图分支顺序与「N/总数」要靠它）：%v", c.name, pay)
		}
		if pay["ref"] != c.f.Id {
			t.Errorf("%s：载荷 ref 应为 %s，实际 %v（GUI 按 Ref 归组）", c.name, c.f.Id, pay["ref"])
		}
	}

	// 规则名/文件行/风险等级：分支标签与定位靠它们（缺了只能退回解析文案）
	f := conf.AiAuditFinding{Id: "f-0001", RuleName: "PHP 命令注入", File: "ping.php", Line: 7, RiskLevel: 4}
	pay := auditFindingDonePayload(&f, 1, 50, "LLM 调用失败：boom")
	if pay["rule"] != "PHP 命令注入" || pay["loc"] != "ping.php:7" || pay["risk"] != 4 {
		t.Errorf("载荷缺分支标签字段：%v", pay)
	}
	if pay["reason"] != "LLM 调用失败：boom" {
		t.Errorf("失败原因未进载荷：%v", pay["reason"])
	}
	// nil 发现不得 panic（收尾对账路径可能传 nil）
	if got := auditFindingDonePayload(nil, 1, 2, ""); got["verdict"] != nil {
		t.Errorf("nil 发现应只回序号，实际 %v", got)
	}
}

// TestAuditFindingStatusText 进度行/分支标签的中文口径
func TestAuditFindingStatusText(t *testing.T) {
	cases := map[string]string{
		conf.AiAuditFindingConfirmed:     "已确认",
		conf.AiAuditFindingFalsePositive: "误报",
		conf.AiAuditFindingUncertain:     "存疑",
		conf.AiAuditFindingPending:       "未完成",
		"":                               "未完成",
	}
	for in, want := range cases {
		if got := auditFindingStatusText(in); got != want {
			t.Errorf("auditFindingStatusText(%q) 应为 %q，实际 %q", in, want, got)
		}
	}
}

// TestAuditRefFromToolArgs 只认 f-<数字>：别的 id（任务/节点 UUID）误当 Ref 会把工具挂错分支
func TestAuditRefFromToolArgs(t *testing.T) {
	ok := []map[string]any{
		{"id": "f-0001"},
		{"id": " f-0042 "},
		{"id": "f-1", "action": "detail"},
	}
	for _, m := range ok {
		if got := auditRefFromToolArgs(m); got == "" {
			t.Errorf("应识别为发现 Id：%v", m)
		}
	}
	bad := []map[string]any{
		{},
		{"id": ""},
		{"id": "t-0001"},            // 任务 Id
		{"id": "f-"},                // 只有前缀
		{"id": "f-abc"},             // 非数字
		{"id": "f-0001x"},           // 尾巴有字符
		{"id": "550e8400-e29b"},     // 其它工具的 id
		{"url": "http://a/f-0001"},  // 字段名不对
		{"id": "f-000123456789012"}, // 超长（仍应接受：格式合法即可）
	}
	for _, m := range bad[:8] {
		if got := auditRefFromToolArgs(m); got != "" {
			t.Errorf("%v 不应识别为发现 Id，得到 %q", m, got)
		}
	}
	if got := auditRefFromToolArgs(bad[8]); got == "" {
		t.Error("格式合法的长 Id 应被接受（只校验形状，不校验长度）")
	}
}

// TestAuditPipelineEmitsMilestones 关键点必须**真的有埋点**——漏一条，导图就少一层且不报错。
//
// 用源码级断言：这些点要构造 verdict/发现列表才能跑到，行为测试成本极高，
// 而"漏发"正是本类缺陷的唯一形态（形态断言足够拦住回归）。
func TestAuditPipelineEmitsMilestones(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s: %v", p, err)
		}
		return string(b)
	}
	audit := read("audit_auto_poc.go")
	manager := read("Manager.go")
	agent := read("Agent.go")

	sites := []struct {
		file string
		src  string
		kind string
		why  string
	}{
		{"audit_auto_poc.go", audit, "conf.AiMsAuditDedup", "去重完成（阶段详情的 N→M 条）"},
		{"audit_auto_poc.go", audit, "conf.AiMsVerifyStart", "开始逐条构建 POC（= 导图分支总数）"},
		{"audit_auto_poc.go", audit, "conf.AiMsFindingDone", "单条发现结论（每条发现一个分支 + POC 成败）"},
		{"audit_auto_poc.go", audit, "conf.AiMsVerifyDone", "汇总（确认/误报/未完成/POC 成功）"},
		{"Manager.go", manager, "conf.AiMsAuditScan", "粗筛完成（这个任务扫出多少条）"},
		{"Agent.go", agent, "conf.AiMsSession", "会话开始（根节点的目标域名来源）"},
	}
	for _, s := range sites {
		if !strings.Contains(s.src, s.kind) {
			t.Errorf("%s 未发里程碑 %s —— %s 在导图上会缺失（且不会报错）", s.file, s.kind, s.why)
		}
	}

	// 每条发现都要有埋点：三条收尾路径（额度为 0 / LLM 失败 / 正常）都必须调 sendAuditFindingDone，
	// 否则导图会出现"50 条候选只画出 40 个分支"
	if n := strings.Count(audit, "s.sendAuditFindingDone("); n < 4 {
		t.Errorf("sendAuditFindingDone 调用点应为 4 处（1 处定义说明 + 3 条收尾路径），实际 %d 处", n)
	}
	// POC 外发与结果必须带 Ref（导图据此挂到对应漏洞分支，而不是按位置猜）
	if !strings.Contains(audit, "conf.AiEventKindAuditPoc, f.Id") {
		t.Error("审计 POC 的 action 未带 Ref(f.Id) —— 导图无法把该动作挂到对应漏洞分支")
	}
	if n := strings.Count(audit, "verdict.PocResponse, verdict.PocURL, \"\", f.Id"); n < 2 {
		t.Errorf("POC 结果的 observation 未全部带 Ref：匹配到 %d 处（应为 2 处有响应的分支）", n)
	}
	// ReAct 工具调用：针对某条发现调工具时要带 Ref
	if !strings.Contains(agent, "auditRefFromToolArgs(args)") {
		t.Error("ReAct 工具调用未带 Ref —— AI 对某条发现的工具调用会挂到错误分支")
	}
}

// TestMilestoneSenderCarriesRefAndPayload 发射入口必须真的把 Ref/载荷/Kind 填进事件
func TestMilestoneSenderCarriesRefAndPayload(t *testing.T) {
	b, err := os.ReadFile("Session.go")
	if err != nil {
		t.Fatalf("读取 Session.go: %v", err)
	}
	src := string(b)
	for _, need := range []string{
		"func (s *Session) SendMilestone(",
		"func (s *Session) SendProgressRef(",
		"Ref:     ref,",
		"json.Marshal(payload)",
	} {
		if !strings.Contains(src, need) {
			t.Errorf("Session.go 缺少 %q —— 埋点传了也不会生效", need)
		}
	}
	// 三个发射入口（SendProgressKind / SendProgressRef / SendMilestone）都必须经过 sendEvent——
	// 绕过它就会漏填 Seq/CreateTime，事件在 GUI 侧排序错乱（Seq<=0 会被当作"直接追加"）。
	if n := strings.Count(src, "s.sendEvent("); n != 3 {
		t.Errorf("sendEvent 调用点应为 3 处（三个发射入口各一），实际 %d 处——有入口绕过了公共填充逻辑", n)
	}
}
