package scanFun

// ============================================================================
// StressTask_test.go —— 压测节点侧纯逻辑/引擎单测（2026-10-30）
// ============================================================================

import (
	"context"
	"syscall"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

func TestStressStatusAllowed(t *testing.T) {
	cases := []struct {
		status int
		spec   string
		want   bool
	}{
		{200, "", true},
		{302, "", true},
		{404, "", false},
		{404, "200-399,404", true},
		{500, "200,201,204", false},
		{204, "200,201,204", true},
		{0, "200-399", false},
	}
	for _, c := range cases {
		if got := stressStatusAllowed(c.status, c.spec); got != c.want {
			t.Errorf("status=%d spec=%q got=%v want=%v", c.status, c.spec, got, c.want)
		}
	}
}

func TestStressLatencyAndStatusIndex(t *testing.T) {
	if i := stressLatencyIndex(0.5); i != 0 {
		t.Errorf("0.5ms 应落第 0 桶，实际 %d", i)
	}
	if i := stressLatencyIndex(3); i != 2 { // 2 < 3 <= 5
		t.Errorf("3ms 应落第 2 桶，实际 %d", i)
	}
	if i := stressLatencyIndex(999999); i != conf.StressLatencyBucketCount-1 {
		t.Errorf("超大延迟应落溢出桶，实际 %d", i)
	}
	if i := stressStatusIndex(404); stressStatusCodeLabels[i] != "404" {
		t.Errorf("404 索引错误: %d", i)
	}
	if i := stressStatusIndex(418); i != len(stressStatusCodeLabels) {
		t.Errorf("未知状态码应落 other，实际 %d", i)
	}
	if stressErrKindIndex("timeout") != 0 {
		t.Error("timeout 索引错误")
	}
	if stressErrKindIndex("no-such-kind") != len(stressErrKindLabels)-1 {
		t.Error("未知错误分类应落 other")
	}
}

func TestStressTemplateHasVars(t *testing.T) {
	if has, hasRand := stressTemplateHasVars("", "", []string{"http://a/${seq}"}); !has || hasRand {
		t.Errorf("seq 变量识别错误 has=%v hasRand=%v", has, hasRand)
	}
	if has, hasRand := stressTemplateHasVars("X-Test: ${rand:1-9}", "", []string{"http://a"}); !has || !hasRand {
		t.Errorf("rand 变量识别错误 has=%v hasRand=%v", has, hasRand)
	}
	if has, _ := stressTemplateHasVars("", "plain body", []string{"http://a"}); has {
		t.Error("无变量却识别为有变量")
	}
}

func TestParseStressHeaders(t *testing.T) {
	h, host := parseStressHeaders("Host: example.com:8443\r\nCookie: a=1\r\nX-Test: ${seq}\r\n")
	if host != "example.com:8443" {
		t.Errorf("host=%q", host)
	}
	if h.Get("Cookie") != "a=1" || h.Get("X-Test") != "${seq}" {
		t.Errorf("headers=%v", h)
	}
	if h.Get("Host") != "" {
		t.Error("Host 不应留在普通 Header 里（应写入 req.Host）")
	}
}

func TestStressErrKind(t *testing.T) {
	if got := stressErrKind(context.DeadlineExceeded); got != "timeout" {
		t.Errorf("DeadlineExceeded → %s", got)
	}
	if got := stressErrKind(syscall.ECONNREFUSED); got != "refused" {
		t.Errorf("ECONNREFUSED → %s", got)
	}
	if got := stressErrKind(syscall.ECONNRESET); got != "reset" {
		t.Errorf("ECONNRESET → %s", got)
	}
}

func TestStressRateLimiter(t *testing.T) {
	l := newStressRateLimiter(200) // 200/s，burst 4
	start := time.Now()
	for i := 0; i < 10; i++ {
		if !l.wait(func() bool { return false }) {
			t.Fatal("不应被停止")
		}
	}
	elapsed := time.Since(start)
	// 前 4 个走 burst，其余 6 个约 30ms；给足宽松上限
	if elapsed < 20*time.Millisecond {
		t.Errorf("限速未生效，10 个令牌仅耗时 %v", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Errorf("限速过慢，耗时 %v", elapsed)
	}
	l.setRate(0)
	for i := 0; i < 100; i++ {
		if !l.wait(func() bool { return false }) {
			t.Fatal("不限速时不应被停止")
		}
	}
}

func TestStressPhaseAndDuration(t *testing.T) {
	task := &stressTask{
		plan: conf.StressNodePlan{Conf: conf.StressConf{
			DurationSec: 60, VUs: 100, TargetRPS: 0,
			RampUpSec: 10, IntervalMode: true, WorkSec: 5, RestSec: 5, Cycles: 2,
		}},
		baseVUs: 100,
		phase:   conf.StressPhaseWork,
	}
	// 循环 2 次 = 20s < 60s，时长上限应取 20s
	if d := task.durationLimit(); d != 20*time.Second {
		t.Errorf("durationLimit=%v want 20s", d)
	}
	// 第 0 秒：渐进期（RampUpSec=10 > 0）
	if phase, _, _ := task.phaseAndTargets(0); phase != conf.StressPhaseRamp {
		t.Errorf("0s phase=%s want ramp", phase)
	}
	// 第 11 秒：推进结束且仍在工作窗口
	if phase, _, _ := task.phaseAndTargets(11 * time.Second); phase != conf.StressPhaseWork {
		t.Errorf("11s phase=%s want work", phase)
	}
	// 第 6 秒：休息期
	if phase, vus, _ := task.phaseAndTargets(6 * time.Second); phase != conf.StressPhaseRest || vus != 0 {
		t.Errorf("6s phase=%s vus=%d", phase, vus)
	}
	// 渐进结束前后的目标 VU 应逐步增长
	_, vusEarly, _ := task.phaseAndTargets(2 * time.Second)
	if vusEarly <= 0 || vusEarly >= 100 {
		t.Errorf("渐进期 VU 应介于 1..99，实际 %d", vusEarly)
	}

	// 阶段表优先于 VU/RPS
	task.plan.Conf.Stages = []conf.StressStage{
		{DurationSec: 5, VUs: 10},
		{DurationSec: 5, VUs: 20},
	}
	if phase, vus, _ := task.phaseAndTargets(6 * time.Second); phase != conf.StressPhaseWork || vus != 20 {
		t.Errorf("阶段表第二阶段 phase=%s vus=%d", phase, vus)
	}
	if phase, _, _ := task.phaseAndTargets(11 * time.Second); phase != conf.StressPhaseStopping {
		t.Errorf("阶段结束后应为 stopping，实际 %s", phase)
	}
}

func TestNewStressTaskNormalizes(t *testing.T) {
	plan := conf.StressNodePlan{
		TaskIde: "st-test", NodeUUID: "node-1",
		Targets: []string{"example.com", "https://b.example/x"},
		VUs:     10, TargetRPS: 0,
		Conf: conf.StressConf{
			Method: "", DurationSec: 5, TimeoutMs: 1000,
			SuccessStatusCodes: "200-299",
		},
	}
	task, err := newStressTask(plan, "gui-1")
	if err != nil {
		t.Fatalf("newStressTask: %v", err)
	}
	if len(task.targets) != 2 || task.targets[0] != "http://example.com" {
		t.Errorf("目标归一错误: %v", task.targets)
	}
	if task.method != "GET" {
		t.Errorf("method=%s", task.method)
	}
	if task.baseVUs != 10 {
		t.Errorf("baseVUs=%d", task.baseVUs)
	}
	// GET 不应保留 body
	if len(task.body) != 0 {
		t.Errorf("GET body 应为空")
	}
}

// TestStressSuccessKeywordMultiLine 成功关键字多行 OR（2026-10-30 压测并入爆破列表）：
// GUI 把③返回包处理里勾了「成功」的关键字逐行拼进 SuccessKeyword，任一命中即成功。
func TestStressSuccessKeywordMultiLine(t *testing.T) {
	task := &stressTask{plan: conf.StressNodePlan{Conf: conf.StressConf{
		SuccessStatusCodes: "200-399",
		SuccessKeyword:     "login success\nwelcome back\r\nadmin panel",
	}}}
	if !task.isSuccess(stressAssertResp{Status: 200, Body: []byte("hello welcome back world")}) {
		t.Fatal("第二行成功关键字应命中")
	}
	if !task.isSuccess(stressAssertResp{Status: 200, Body: []byte("admin panel loaded")}) {
		t.Fatal("第三行成功关键字应命中")
	}
	if task.isSuccess(stressAssertResp{Status: 500, Body: []byte("login success")}) {
		t.Fatal("状态码不在成功区间时不应成功")
	}
	if task.isSuccess(stressAssertResp{Status: 200, Body: []byte("nothing matched")}) {
		t.Fatal("全部关键字未命中时不应成功")
	}
	// 空关键字 = 只看状态码（旧语义）
	task2 := &stressTask{plan: conf.StressNodePlan{Conf: conf.StressConf{SuccessStatusCodes: "200-399"}}}
	if !task2.isSuccess(stressAssertResp{Status: 200, Body: []byte("anything")}) {
		t.Fatal("无成功关键字时按状态码判定")
	}
}

// TestStressSuccessRules 成功断言规则（2026-10-31，GUI ③「成功认定标记符」逐行下发）：
// 非空时按 OR 语义逐条判定（任一命中即成功），并覆盖 状态码/响应包/协议头/完整包 四个匹配位置。
func TestStressSuccessRules(t *testing.T) {
	task := &stressTask{plan: conf.StressNodePlan{Conf: conf.StressConf{
		// 旧字段故意设成与规则矛盾的值：规则非空时必须被忽略
		SuccessStatusCodes: "500",
		SuccessKeyword:     "never-matches",
		SuccessRules: []conf.StressSuccessRule{
			{Text: "200", Target: "status"},
			{Text: "welcome", Target: ""},
			{Text: "Content-Type: application/json", Target: "headers", CaseInsensitive: true},
			{Text: `HTTP/1\.1 \d{3}[\s\S]*X-Powered-By`, Target: "full", UseRegex: true},
		},
	}}}
	// 状态码规则：旧字段要求 500，但规则非空 → 200 命中即成功
	if !task.isSuccess(stressAssertResp{Status: 200, Body: []byte("nothing")}) {
		t.Fatal("状态码规则应命中（旧字段被忽略）")
	}
	// 响应包（响应体）规则
	if !task.isSuccess(stressAssertResp{Status: 404, Body: []byte("welcome to admin")}) {
		t.Fatal("响应包规则应命中")
	}
	if task.isSuccess(stressAssertResp{Status: 404, Body: []byte("nothing here")}) {
		t.Fatal("全部规则未命中时不应成功")
	}
	// 协议头区规则：大小写不敏感
	if !task.isSuccess(stressAssertResp{
		Status: 404,
		Header: []byte("HTTP/1.1 404 Not Found\r\ncontent-type: Application/JSON\r\n"),
	}) {
		t.Fatal("协议头区规则应命中（大小写不敏感）")
	}
	// 完整包规则：正则跨状态行+响应头
	if !task.isSuccess(stressAssertResp{
		Status: 200,
		Header: []byte("HTTP/1.1 200 OK\r\nX-Powered-By: go\r\n"),
		Body:   []byte("ok"),
		Whole:  []byte("HTTP/1.1 200 OK\r\nX-Powered-By: go\r\n\r\nok"),
	}) {
		t.Fatal("完整包正则规则应命中")
	}
	// 空规则 = 回落旧字段 AND 语义
	task2 := &stressTask{plan: conf.StressNodePlan{Conf: conf.StressConf{
		SuccessStatusCodes: "200-399",
		SuccessKeyword:     "ok",
	}}}
	if !task2.isSuccess(stressAssertResp{Status: 200, Body: []byte("it is ok")}) {
		t.Fatal("空规则回落旧字段：状态码+关键字应命中")
	}
	if task2.isSuccess(stressAssertResp{Status: 200, Body: []byte("no keyword")}) {
		t.Fatal("空规则回落旧字段：关键字未命中不应成功")
	}
}

// TestStressRuleHitCaseInsensitive 非法正则降级为文本包含（与爆破关键字匹配同口径）。
func TestStressRuleHitCaseInsensitive(t *testing.T) {
	rule := &conf.StressSuccessRule{Text: "(?P<未闭合", UseRegex: true, CaseInsensitive: true, Target: ""}
	if !stressMatchRuleText(rule, []byte("SEE (?P<未闭合 HERE")) {
		t.Fatal("非法正则应降级为文本包含（大小写不敏感）")
	}
}

// TestStressPayloadVars 压测载荷变量渲染（2026-10-31 用户需求：压测必须支持 ②的 Payload
// 变量 —— 服务器有缓存时必须替换请求参数）：循环模式按里程表进制取值，单变量 = g%条数
// 纯轮转（多节点按「分片号错开 + 步长=分片总数」均匀覆盖）；均分模式按 g*条数/总量 等距展开。
func TestStressPayloadVars(t *testing.T) {
	mk := func(shardIndex, shardTotal int64) *stressTask {
		return &stressTask{
			plan: conf.StressNodePlan{
				Conf:       conf.StressConf{Vars: []conf.StressVar{{Name: "id", Payloads: []string{"v1", "v2", "v3"}}}},
				ShardIndex: int(shardIndex), ShardTotal: int(shardTotal),
			},
			varNames: []string{"id"}, varVals: [][]string{{"v1", "v2", "v3"}},
			payloadMode: conf.StressPayloadCycle,
		}
	}
	// 单节点：纯轮转 seq=1..4 → v1,v2,v3,v1
	single := mk(0, 1)
	for i, want := range []string{"v1", "v2", "v3", "v1"} {
		if got := single.substitute("id=§id§&x=1", int64(i+1)); got != "id="+want+"&x=1" {
			t.Fatalf("seq=%d got %q want id=%s", i+1, got, want)
		}
	}
	// 未出现的 token 不动；无关模板原样
	if got := single.substitute("plain", 1); got != "plain" {
		t.Fatalf("无变量模板应原样: %q", got)
	}
	// 两分片：分片0 seq=1,2,3 → g=0,2,4 → 下标 0,2,1；分片1 → g=1,3,5 → 1,0,2（并集均匀覆盖）
	s0, s1 := mk(0, 2), mk(1, 2)
	want0 := []string{"v1", "v3", "v2"}
	want1 := []string{"v2", "v1", "v3"}
	for i := 0; i < 3; i++ {
		if got := s0.substitute("§id§", int64(i+1)); got != want0[i] {
			t.Fatalf("分片0 seq=%d got %q want %s", i+1, got, want0[i])
		}
		if got := s1.substitute("§id§", int64(i+1)); got != want1[i] {
			t.Fatalf("分片1 seq=%d got %q want %s", i+1, got, want1[i])
		}
	}
	// 多变量：里程表进制（低位先走）—— g=2 → id 下标 2%2=0，uid 下标 (2/2)%3=1
	multi := &stressTask{
		plan:     conf.StressNodePlan{Conf: conf.StressConf{Vars: []conf.StressVar{{Name: "id", Payloads: []string{"1", "2"}}, {Name: "uid", Payloads: []string{"a", "b", "c"}}}}, ShardIndex: 0, ShardTotal: 1},
		varNames: []string{"id", "uid"}, varVals: [][]string{{"1", "2"}, {"a", "b", "c"}},
		payloadMode: conf.StressPayloadCycle,
	}
	if got := multi.substitute("§id§-§uid§", 3); got != "1-b" {
		t.Fatalf("多变量里程表取值错误: %q", got)
	}
	// 均分：总量 6、载荷 3 条 → g=0..5 每条载荷各 2 发（等距展开）
	even := &stressTask{
		plan:     conf.StressNodePlan{Conf: conf.StressConf{Vars: []conf.StressVar{{Name: "id", Payloads: []string{"v1", "v2", "v3"}}}, TotalRequests: 6}, ShardIndex: 0, ShardTotal: 1},
		varNames: []string{"id"}, varVals: [][]string{{"v1", "v2", "v3"}},
		payloadMode: conf.StressPayloadEven, totalReqs: 6,
	}
	for seq, want := range map[int64]string{1: "v1", 2: "v1", 3: "v2", 4: "v2", 5: "v3", 6: "v3"} {
		if got := even.substitute("§id§", seq); got != want {
			t.Fatalf("均分 seq=%d got %q want %s", seq, got, want)
		}
	}
	// 均分：总量 2 < 载荷 3 条 → 等距抽样（g=0→v1，g=1→v2）
	evenLess := &stressTask{
		plan:     conf.StressNodePlan{Conf: conf.StressConf{Vars: []conf.StressVar{{Name: "id", Payloads: []string{"v1", "v2", "v3"}}}, TotalRequests: 2}, ShardIndex: 0, ShardTotal: 1},
		varNames: []string{"id"}, varVals: [][]string{{"v1", "v2", "v3"}},
		payloadMode: conf.StressPayloadEven, totalReqs: 2,
	}
	if got := evenLess.substitute("§id§", 1); got != "v1" {
		t.Fatalf("均分抽样 seq=1 got %q want v1", got)
	}
	if got := evenLess.substitute("§id§", 2); got != "v2" {
		t.Fatalf("均分抽样 seq=2 got %q want v2", got)
	}
}

// TestStressResultRowCap 逐请求结果行采集上限（2026-10-31：压测结果回填爆破列表）：
// 超过单分片上限后丢弃并置 truncated，drainRows 按帧限量取行、余量保留。
func TestStressResultRowCap(t *testing.T) {
	// 行上限用测试小值（默认 200 万行会跑百万次）；行数/字节上限逻辑与生产同一份代码
	const capN = 3000
	tk := &stressTask{rowsMaxTotal: capN}
	for i := 0; i < capN+10; i++ {
		tk.appendRow(conf.StressResultRow{Seq: int64(i + 1), Status: 200})
	}
	rows, truncated := tk.drainRows(stressRowPerFrame, stressRowFrameMaxBytes)
	if len(rows) != stressRowPerFrame {
		t.Fatalf("首帧应取 %d 行，got %d", stressRowPerFrame, len(rows))
	}
	if rows[0].Seq != 1 || rows[len(rows)-1].Seq != int64(stressRowPerFrame) {
		t.Fatalf("首帧行序错误: %d..%d", rows[0].Seq, rows[len(rows)-1].Seq)
	}
	if !truncated {
		t.Fatal("超限后应置 truncated")
	}
	// 倒空：首帧已取 5000，剩余连同总量上限一起取完后缓冲为空
	total := len(rows)
	for {
		rows, _ := tk.drainRows(stressRowFinalFrame, stressRowFrameMaxBytes)
		if len(rows) == 0 {
			break
		}
		total += len(rows)
		if total > stressRowMaxTotal+100 {
			t.Fatal("倒空循环失控")
		}
	}
	if total != capN {
		t.Fatalf("应恰好采集上限 %d 行（超出丢弃），got %d", capN, total)
	}
}
