package wasmApp

// ============================================================
// plugin-sqlmap 结果收割 / 漏洞上报 / 计数不归零 护栏（2026-10-15 新增）
//
// 两条真机报障，都是"sqlmap 明明测出来了、平台上却什么都没有"：
//
//	① 「SqlmapApi 面板上的检测数据全变 0」——插件在任务被重新下发时无条件重建状态文件，
//	   把提交/完成/发现的计数清零，最后一次收口就把这份全零状态累加进 totals 并上报；
//	② 「同一个 URL 手工 sqlmap 能测出注入、插件里没测出来」——**不是检测问题，是回收问题**：
//	   · harvestOnce 只认 status ∈ {succeeded, failed}，而 sqlmapapi 只返回
//	     running / terminated / not running（tools/sqlmap/lib/utils/api.py:557-577）
//	     ⇒ 永远判"仍在跑"、一个结果都不收割（真机实测 664 次 status 轮询、0 次 data 拉取）；
//	   · 执行位因此永远占满（MaxConcurrent=8），后续数据包全部卡在待提交队列里从未提交；
//	   · 即便收割到，extractFindings 读的字段名也不对（应答是 {status,type,value}，
//	     注入点在 value 里、title/payload 在注入对象的 data 字典里）⇒ 发现数恒为 0、
//	     SaveScanVuln 从不调用。
//
// 本组护栏跑**真实 wasm 产物**（同 sqlmapProxyWiring_test.go 的假 sqlmapapi），
// 断言"必须去取结果、必须把它变成 SaveScanVuln、必须不被重新启动清零"。
// ============================================================

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	conf "github.com/TestSecScanClient/confType"
)

// readSqlmapState 读任务状态文件（不存在/非法 JSON 直接失败）
func readSqlmapState(t *testing.T, root, taskIde string) map[string]any {
	t.Helper()
	p := filepath.Join(root, "plugin-sqlmap", "data", "sqlmap-state-"+taskIde+".json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读任务状态失败（%s）: %v", p, err)
	}
	var st map[string]any
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("任务状态不是合法 JSON: %v（%s）", err, string(b))
	}
	return st
}

func stateNum(t *testing.T, st map[string]any, key string) float64 {
	t.Helper()
	if v, ok := st[key].(float64); ok {
		return v
	}
	t.Fatalf("状态里缺少数值字段 %q（实际: %v）", key, st)
	return 0
}

func stateListLen(t *testing.T, st map[string]any, key string) int {
	t.Helper()
	v, ok := st[key].([]any)
	if !ok {
		t.Fatalf("状态里 %q 不是数组（实际: %v）", key, st[key])
	}
	return len(v)
}

// writeSqlmapPluginConfig 写插件配置：Enabled=true（否则 OnTaskStart 直接返回不处理）
// 且 Host/Port 指向假 sqlmapapi ⇒ 就绪探测成功、走**复用**分支，测试不会真去拉起 python。
func writeSqlmapPluginConfig(t *testing.T, root string, stub *sqlmapStub) {
	t.Helper()
	cfg := map[string]string{
		"Enabled": "true", "Host": stub.host, "Port": fmt.Sprintf("%d", stub.port),
		"Level": "1", "Risk": "1", "Technique": "", "Threads": "1",
		"TaskTimeout": "60", "MaxConcurrent": "8", "AdminToken": "", "CloseOnTaskEnd": "true",
	}
	b, _ := json.Marshal(cfg)
	p := filepath.Join(root, "plugin-sqlmap", "plugin.config.json")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatalf("写插件配置失败（%s）: %v", p, err)
	}
}

// captureTcpSends 把插件发往宿主的 TCP 指令录下来（SaveScanVuln 走的正是这条通道）
func captureTcpSends(t *testing.T) *[]map[string]any {
	t.Helper()
	captured := make([]map[string]any, 0, 4)
	orig := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, c1, c2, c3, c4, cA string, data any) error {
		b, _ := json.Marshal(data)
		var m map[string]any
		if json.Unmarshal(b, &m) != nil {
			m = map[string]any{}
		}
		m["__commandA"] = cA
		captured = append(captured, m)
		return nil
	}
	t.Cleanup(func() { conf.Call.SendTcpDataJson = orig })
	return &captured
}

// ── ⑤ 收割：terminated + **real 形态的 /data**（value 是 Python repr 字符串）→ 必须上报漏洞 ──
//
// fixture 逐字来自 2026-10-15 联机复现：把 sqlmapapi 拉起来扫同一个 URL，然后**直查它的 IPC
// 数据库**（`SELECT value FROM data`）与 `/scan/<id>/data`，拿到的就是下面这两个字符串
// —— `value` 是**字符串**，内容是 injections 的 Python repr（单引号、None、字典整数键 {5: ...}）。
//
// 这条断言就是本次报障的回归：按 JSON 解析（value 当数组）⇒ 解析恒空 ⇒ findings 永远 0
// ⇒ SaveScanVuln 从不调用 ⇒ "sqlmap 明明测出注入、平台一条都没有"。
func TestSqlmapHarvestsResultAndReportsVuln(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	// value[0]：TARGET 行；value[1]：TECHNIQUES 行（注入点数据）——都是 Python repr 字符串
	const targetRepr = "{'url': 'http://10.10.10.192:811/sqli_blind.php', 'query': 'id=1', 'data': None}"
	const techniquesRepr = "[{'place': 'GET', 'parameter': 'id', 'ptype': 1, 'prefix': '', 'suffix': '', " +
		"'clause': [1, 2, 3, 8, 9], 'notes': [], " +
		"'data': {5: {'title': 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)', " +
		"'payload': 'id=1 AND (SELECT 9909 FROM (SELECT(SLEEP([SLEEPTIME])))pbAP)', 'where': 1, " +
		"'vector': 'AND (SELECT [RANDNUM] FROM (SELECT(SLEEP([SLEEPTIME]-(IF([INFERENCE],0,[SLEEPTIME])))))[RANDSTR])', " +
		"'comment': '', 'templatePayload': None, 'matchRatio': None, 'trueCode': 200, 'falseCode': None}}, " +
		"'conf': {'textOnly': None, 'titles': None}, 'dbms': 'MySQL', 'dbms_version': ['>= 5.0.12'], 'os': None}]"

	dataBody, _ := json.Marshal(map[string]any{
		"success": true,
		"data": []any{
			map[string]any{"status": 1, "type": 0, "value": targetRepr},
			map[string]any{"status": 1, "type": 1, "value": techniquesRepr},
		},
		"error": []any{},
	})
	stub.setResponses(`{"success":true,"status":"terminated","returncode":0}`, string(dataBody))

	const seedURL = "http://10.10.10.192:811/sqli_blind.php?id=1"
	// 预置 1 个在途任务（真机上=已提交给 sqlmap、等收割的那个包）；maxConcurrent=1
	// ⇒ 本次新数据包只会进待提交队列，不干扰收割断言。
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-harvest": {
			"maxConcurrent": 1,
			"submitted":     1,
			"tasks": []any{map[string]any{
				"id": "seed-1", "url": seedURL, "method": "GET", "started": time.Now().Unix(),
			}},
		},
	})
	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	m.TaskPacketHook("t-harvest", "GET", "http://10.10.10.192:811/index.php", "10.10.10.192:811", "", "")

	// ① 必须真的把结果取回来（旧实现只轮询 status，从不调 /data）
	if trace := stub.callTrace(); !strings.Contains(trace, "GET /scan/seed-1/data") {
		t.Fatalf("没有收割结果：调用序列里看不到 GET /scan/<id>/data。\n"+
			"sqlmapapi 的 status 只返回 running/terminated/not running，成功与否看 returncode ——\n"+
			"按 \"succeeded\"/\"failed\" 判定会把已结束的扫描永远当成\"仍在跑\"。\n序列: %s", trace)
	}

	// ② 必须变成漏洞上报（SaveScanVuln）——value 是 Python repr 也要能解出来
	var vuln map[string]any
	for _, s := range *sent {
		if s["__commandA"] == "SaveScanVuln" {
			vuln = s
		}
	}
	if vuln == nil {
		t.Fatalf("sqlmap 已确认注入（time-based blind，/data 的 value 是 Python repr 字符串），"+
			"插件却一条 SaveScanVuln 都没发。上报通道报文: %v", *sent)
	}
	if got, _ := vuln["URL"].(string); got != seedURL {
		t.Errorf("上报的漏洞 URL 不对：got %q want %q", got, seedURL)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	if !strings.Contains(desc, "time-based blind") {
		t.Errorf("漏洞描述里没带上 sqlmap 命中的技术（time-based blind）——"+
			"说明 title 没从注入点的 data 字典里取到。实际: %s", desc)
	}
	if !strings.Contains(desc, "参数: id") {
		t.Errorf("漏洞描述里没带上注入参数 id。实际: %s", desc)
	}
	if !strings.Contains(desc, "[SLEEPTIME]") {
		t.Errorf("漏洞描述里没带上 sqlmap 的 payload 证据。实际: %s", desc)
	}
	if got, _ := vuln["Rank"].(string); got != "3" {
		t.Errorf("SQL 注入应按高危上报（Rank=3），实际 Rank=%v", vuln["Rank"])
	}
	if strings.TrimSpace(fmt.Sprintf("%v", vuln["VulnHash"])) == "" {
		t.Error("VulnHash 为空：控制器会拒绝入库（SaveScanVulnDetail-02）")
	}

	// ③ 状态必须前移：已完成 +1、发现 +1、任务离开执行队列
	//    （任务不走 ⇒ 执行位永远占满 ⇒ 后续数据包再也提交不上去）
	st := readSqlmapState(t, root, "t-harvest")
	if got := stateNum(t, st, "done"); got != 1 {
		t.Errorf("收割后「已完成」应为 1，实际 %v（状态: %v）", got, st)
	}
	if got := stateNum(t, st, "findings"); got != 1 {
		t.Errorf("收割后「发现注入」应为 1，实际 %v（状态: %v）", got, st)
	}
	if n := stateListLen(t, st, "tasks"); n != 0 {
		t.Errorf("已结束的任务必须离开执行队列（否则执行位永远占满、后面的包提交不上去），实际还剩 %d 个", n)
	}
}

// ── ⑤c 证据数据包：请求必须是**可重放的原始 HTTP 报文**、响应要带真实内容与耗时，
//
//	并按命中 payload 附上一组"构造好的 POC"（用户要求：多组数据包 + 纯文本证据） ──
func TestSqlmapBuildsReplayableEvidencePackets(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	// 目标站点 stub：回放会真的打到它上面（取证响应来自这里）
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Target", "sqli-blind")
		time.Sleep(30 * time.Millisecond) // 让回放耗时可测（断言 TimeMs 真的测到了时间，而不是恒 0）
		_, _ = w.Write([]byte("<html><body><h1>id=" + r.URL.Query().Get("id") + "</h1></body></html>"))
	}))
	t.Cleanup(target.Close)

	// /data 给一条真实形态（Python repr 字符串）的 time-based blind 命中
	stub.setResponses(`{"success":true,"status":"terminated","returncode":0}`,
		`{"success":true,"data":[{"status":1,"type":1,"value":"[{'place': 'GET', 'parameter': 'id', 'data': {5: {'title': 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)', 'payload': 'id=1 AND (SELECT 9909 FROM (SELECT(SLEEP([SLEEPTIME])))pbAP)'}}, 'dbms': 'MySQL'}]"}],"error":[]}`)

	seedURL := target.URL + "/sqli_blind.php?id=1"
	opts := `{"url":"` + seedURL + `","method":"GET","cookie":"sid=abc123",` +
		`"headers":"X-Test: 1\nUser-Agent: sqlmap-plugin"}`
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-evidence": {
			"maxConcurrent": 1, "submitted": 1,
			"captureEvidence": true, // 取证回放开（配置 EvidenceReplay 的默认值）
			"tasks": []any{map[string]any{
				"id": "seed-ev", "url": seedURL, "method": "GET",
				"started": time.Now().Unix(), "data": opts,
			}},
		},
	})
	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	m.TaskPacketHook("t-evidence", "GET", target.URL+"/index.php", "", "", "")

	var vuln map[string]any
	for _, s := range *sent {
		if s["__commandA"] == "SaveScanVuln" {
			vuln = s
		}
	}
	if vuln == nil {
		t.Fatalf("未上报漏洞，证据链断了。上报通道报文: %v", *sent)
	}

	// ① 命中 payload 要单独带出来（GUI 漏洞详情「命中 Payload」行靠它）
	if got, _ := vuln["HitPayload"].(string); !strings.Contains(got, "SLEEP") {
		t.Errorf("HitPayload 没带上 sqlmap 的 payload 原文：%q", got)
	}

	// ② 请求/响应必须是**多组**：第 1 组原始请求、第 2 组按 payload 构造的 POC
	reqs, _ := vuln["Requests"].([]any)
	if len(reqs) < 2 {
		t.Fatalf("证据数据包只有 %d 组，期望 ≥2 组（原始请求 + 构造好的 POC）。Requests=%v", len(reqs), vuln["Requests"])
	}
	pktAt := func(i int) map[string]any {
		p, _ := reqs[i].(map[string]any)
		return p
	}

	// ③ 第 1 组：可重放的原始 HTTP 报文（请求行 + Host + 协议头 + Cookie），响应是真实回放结果
	p0Req, _ := pktAt(0)["RequestData"].(string)
	if !strings.HasPrefix(p0Req, "GET /sqli_blind.php?id=1 HTTP/1.1\r\n") {
		t.Errorf("第 1 组请求不是原始 HTTP 报文（应以请求行开头）：%q", p0Req)
	}
	if !strings.Contains(p0Req, "Host: ") || !strings.Contains(p0Req, "Cookie: sid=abc123") ||
		!strings.Contains(p0Req, "X-Test: 1") {
		t.Errorf("第 1 组报文缺少 Host/Cookie/原始协议头：%q", p0Req)
	}
	p0Resp, _ := pktAt(0)["ResponseData"].(string)
	if !strings.HasPrefix(p0Resp, "HTTP/1.1 ") || !strings.Contains(p0Resp, "sqli-blind") &&
		!strings.Contains(p0Resp, "<html>") {
		t.Errorf("第 1 组响应不是回放取得的原始响应报文：%q", p0Resp)
	}
	if tm, _ := pktAt(0)["TimeMs"].(float64); tm < 20 {
		t.Errorf("第 1 组耗时没被真实测量（目标故意延时 30ms，期望 >=20）：TimeMs=%v", pktAt(0)["TimeMs"])
	}

	// ④ 第 2 组：按 payload 构造的 POC —— 占位符已渲染成可发送值、请求行里能看出 payload
	p1Req, _ := pktAt(1)["RequestData"].(string)
	if !strings.Contains(p1Req, "SLEEP(5)") {
		t.Errorf("第 2 组 POC 没有把 [SLEEPTIME] 渲染成 5 秒：%q", p1Req)
	}
	if strings.Contains(p1Req, "[SLEEPTIME]") {
		t.Errorf("第 2 组 POC 里仍残留模板占位符：%q", p1Req)
	}
	if !strings.Contains(p1Req, "AND%20(SELECT") {
		t.Errorf("第 2 组 POC 的查询串没有按请求行规范转义空格（%%20）：%q", p1Req)
	}
	if p1Resp, _ := pktAt(1)["ResponseData"].(string); !strings.HasPrefix(p1Resp, "HTTP/1.1 ") {
		t.Errorf("第 2 组没有回放取得的响应原文：%q", p1Resp)
	}
	if tm, _ := pktAt(1)["TimeMs"].(float64); tm < 20 {
		t.Errorf("第 2 组耗时没被真实测量（目标故意延时 30ms，期望 >=20）：TimeMs=%v", pktAt(1)["TimeMs"])
	}

	// ⑤ 描述里要说明有几组证据包（人工一眼知道去哪看）
	if desc := fmt.Sprintf("%v", vuln["IssueDescription"]); !strings.Contains(desc, "证据: 请求/响应共") {
		t.Errorf("漏洞描述里没有证据包说明：%s", desc)
	}
}

// "GET parameter 'id' appears to be '…' injectable" 也要把漏洞报出来 ──
func TestSqlmapFallsBackToScanLog(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	// /data 内容故意不可解析（模拟 sqlmap 再换格式）
	stub.setResponses(`{"success":true,"status":"terminated","returncode":0}`,
		`{"success":true,"data":[{"status":1,"type":1,"value":"### 不可解析的内容 ###"}],"error":[]}`)
	// /log 是 sqlmapapi 真实返回格式（time/level/message 数组）
	stub.setLogBody(`{"success":true,"log":[` +
		`{"time":"15:30:19","level":"INFO","message":"testing 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)'"},` +
		`{"time":"15:30:47","level":"INFO","message":"GET parameter 'id' appears to be 'MySQL >= 5.0.12 AND time-based blind (query SLEEP)' injectable "},` +
		`{"time":"15:31:11","level":"INFO","message":"the back-end DBMS is MySQL"}]}`)

	const seedURL = "http://10.10.10.192:811/sqli_blind.php?id=1"
	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-logfb": {
			"maxConcurrent": 1, "submitted": 1,
			"tasks": []any{map[string]any{
				"id": "seed-log", "url": seedURL, "method": "GET", "started": time.Now().Unix(),
			}},
		},
	})
	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	m.TaskPacketHook("t-logfb", "GET", "http://10.10.10.192:811/index.php", "10.10.10.192:811", "", "")

	if trace := stub.callTrace(); !strings.Contains(trace, "GET /scan/seed-log/log") {
		t.Fatalf("/data 解析不出时应当去拉 /scan/<id>/log 兜底。调用序列: %s", trace)
	}
	var vuln map[string]any
	for _, s := range *sent {
		if s["__commandA"] == "SaveScanVuln" {
			vuln = s
		}
	}
	if vuln == nil {
		t.Fatalf("/log 里明明写着 \"GET parameter 'id' appears to be '…' injectable\"，"+
			"插件仍一条 SaveScanVuln 都没发。上报通道报文: %v", *sent)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	for _, want := range []string{"time-based blind", "参数: id", "MySQL"} {
		if !strings.Contains(desc, want) {
			t.Errorf("兜底解析出的漏洞描述缺少 %q。实际: %s", want, desc)
		}
	}
	st := readSqlmapState(t, root, "t-logfb")
	if got := stateNum(t, st, "findings"); got != 1 {
		t.Errorf("兜底路径也要计入发现数：findings=%v（状态: %v）", got, st)
	}
}

// ── ⑥ 结束状态判定：returncode != 0 视为失败，且不得把结果当成功 ────────────────
func TestSqlmapFailedScanIsNotReportedAsVuln(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	stub.setResponses(
		`{"success":true,"status":"terminated","returncode":9}`,
		`{"success":true,"data":[{"status":1,"type":1,"value":[{"place":"GET","parameter":"id","dbms":"MySQL",`+
			`"data":{"5":{"title":"MySQL >= 5.0.12 AND time-based blind (query SLEEP)","payload":"x"}}}]}],"error":[]}`)

	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-fail": {
			"maxConcurrent": 1, "submitted": 1,
			"tasks": []any{map[string]any{
				"id": "seed-9", "url": "http://10.10.10.192:811/broken.php?id=1", "method": "GET",
				"started": time.Now().Unix(),
			}},
		},
	})
	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)

	m.TaskPacketHook("t-fail", "GET", "http://10.10.10.192:811/index.php", "10.10.10.192:811", "", "")

	if trace := stub.callTrace(); strings.Contains(trace, "/scan/seed-9/data") {
		t.Errorf("退出码非 0（引擎异常结束）不该去取结果并当成功上报。序列: %s", trace)
	}
	for _, s := range *sent {
		if s["__commandA"] == "SaveScanVuln" {
			t.Errorf("引擎异常结束的扫描不得上报漏洞，实际上报: %v", s)
		}
	}
	st := readSqlmapState(t, root, "t-fail")
	if n := stateListLen(t, st, "tasks"); n != 0 {
		t.Errorf("失败的扫描也必须离开执行队列（否则执行位被永久占住），实际还剩 %d 个", n)
	}
	if got := stateNum(t, st, "findings"); got != 0 {
		t.Errorf("失败的扫描不该计入发现数，实际 findings=%v", got)
	}
}

// ── ⑦ 同一任务被重新下发时，累计计数不得被清零 ────────────────────────────────
// 真机报障："检测完成之后面板数据全变 0"。插件旧实现在每次 应用_OnTaskStart 都重建状态文件
// （提交/完成/发现归零），而控制器重下发同一个任务会让节点反复走这个钩子 ——
// 最后一次收口就把全零状态累加进 totals 并上报，面板 5 项全 0（含「累计提交」）。
func TestSqlmapRestartKeepsCounters(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)

	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		"t-again": {
			"submitted": 5, "done": 3, "findings": 2, "queueCap": 16,
			"pending": []any{map[string]any{"url": "http://10.10.10.192:811/wait.php?id=1", "method": "GET", "data": "{}", "attempts": 0}},
			"tasks": []any{map[string]any{
				"id": "keep-1", "url": "http://10.10.10.192:811/slow.php?id=1", "method": "GET",
				"started": time.Now().Unix(),
			}},
		},
	})
	writeSqlmapPluginConfig(t, root, stub)
	m := newTestManagerWithRoot(t, root)

	req, _ := json.Marshal(map[string]any{"taskIde": "t-again", "taskName": "重复下发测试", "secTestProxy": ""})
	if _, err := m.invoke(m.Plugins()[0], HookTaskStart, req); err != nil {
		t.Fatalf("调用 应用_OnTaskStart 失败: %v", err)
	}

	st := readSqlmapState(t, root, "t-again")
	if got := stateNum(t, st, "submitted"); got != 5 {
		t.Errorf("同一任务重新启动后「累计提交」被清零：got %v want 5（状态: %v）\n"+
			"这正是"+"面板数据全变 0"+"的根因：收口时把刚重建的全零状态累加进了 totals", got, st)
	}
	if got := stateNum(t, st, "done"); got != 3 {
		t.Errorf("同一任务重新启动后「已完成」被清零：got %v want 3", got)
	}
	if got := stateNum(t, st, "findings"); got != 2 {
		t.Errorf("同一任务重新启动后「发现注入」被清零：got %v want 2", got)
	}
	// 复用同一个 sqlmapapi 实例 ⇒ 在途任务 id 仍有效，继续跟踪（能照常收割）
	if n := stateListLen(t, st, "tasks"); n != 1 {
		t.Errorf("复用实例时应继续跟踪在途任务，实际 %d 个", n)
	}
	// 待提交队列任何情况下都不能丢（用户明确要求"绝不丢包"）
	if n := stateListLen(t, st, "pending"); n != 1 {
		t.Errorf("重新启动丢失了待提交队列（丢包！），实际 %d 个", n)
	}
	if got := stateNum(t, st, "queueCap"); got < 16 {
		t.Errorf("重新启动后队列容量回退（%v < 16），可能触发无谓的重复扩容日志", got)
	}
	// 程序状态（2026-10-21）：复用已运行的 sqlmapapi 后必须落盘为 running，
	// GUI 顶部状态灯据此显示“正常”。
	if got, _ := st["procState"].(string); got != "running" {
		t.Errorf("复用 sqlmapapi 后 procState = %q，期望 running", got)
	}
}

// ── ⑥ 2026-10-21：POC 构造按 place 分派（URI / User-Agent / Host / 无 payload）──
//
// 用户报障："扫描结果里的请求/响应根本没有实际构建真正的 POC；/abc/ccc/1 没有查询参数
// 却报注入；协议头注入用手工 sqlmap -r 又复现不了"。
// 根因：旧 pocRequest 把 URI 当查询串（拼成 ?payload），协议头位置直接返回 false，
// 而且 extraHeaders 丢掉了 Host。下面四条分别钉住修复后的真实报文。

// sqlmapHit 证据回放打到目标站的一次请求快照
type sqlmapHit struct {
	Method string
	URI    string
	Host   string
	UA     string
}

// recordingSqlmapTarget 目标站：记录每次回放的请求，并正常返回 200。
func recordingSqlmapTarget(t *testing.T) (*httptest.Server, func() []sqlmapHit) {
	t.Helper()
	var mu sync.Mutex
	hits := make([]sqlmapHit, 0, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, sqlmapHit{
			Method: r.Method,
			URI:    r.URL.RequestURI(),
			Host:   r.Host,
			UA:     r.Header.Get("User-Agent"),
		})
		mu.Unlock()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []sqlmapHit {
		mu.Lock()
		defer mu.Unlock()
		return append([]sqlmapHit(nil), hits...)
	}
}

// runSqlmapFindingCase 预置一个已完成的 sqlmap 任务 → 触发收割 → 返回 SaveScanVuln 报文。
// dataValue 是 /scan/<id>/data 里 type=1 条目的 value（Python repr 字符串）。
func runSqlmapFindingCase(t *testing.T, stub *sqlmapStub, taskID, seedURL, method, opts, dataValue string, capture bool) map[string]any {
	t.Helper()
	stub.setResponses(`{"success":true,"status":"terminated","returncode":0}`,
		`{"success":true,"data":[{"status":1,"type":1,"value":"`+dataValue+`"}],"error":[]}`)

	root := sqlmapPluginDir(t, stub, map[string]map[string]any{
		taskID: {
			"maxConcurrent": 1, "submitted": 1, "captureEvidence": capture,
			"tasks": []any{map[string]any{
				"id": "seed-" + taskID, "url": seedURL, "method": method,
				"started": time.Now().Unix(), "data": opts,
			}},
		},
	})
	m := newTestManagerWithRoot(t, root)
	sent := captureTcpSends(t)
	m.TaskPacketHook(taskID, method, seedURL, "", "", "")

	var vuln map[string]any
	for _, s := range *sent {
		if s["__commandA"] == "SaveScanVuln" {
			vuln = s
		}
	}
	if vuln == nil {
		t.Fatalf("未上报漏洞（SaveScanVuln）。上报通道: %v", *sent)
	}
	return vuln
}

func vulnRequests(t *testing.T, vuln map[string]any) []map[string]any {
	t.Helper()
	raw, _ := vuln["Requests"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, r := range raw {
		m, _ := r.(map[string]any)
		out = append(out, m)
	}
	return out
}

func TestSqlmapPocEvidenceURIPath(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	target, hits := recordingSqlmapTarget(t)
	seedURL := target.URL + "/abc/ccc/1"
	opts := `{"url":"` + seedURL + `","method":"GET"}`

	// sqlmap 的 URI payload 是**整条 URL**（agent.payload 实测），不是查询串
	payloadURL := seedURL + " AND 1=1-- -"
	dataValue := "[{'place': 'URI', 'parameter': '#1*', 'data': {5: {'title': 'Oracle AND time-based blind', 'payload': '" + payloadURL + "'}}}]"
	vuln := runSqlmapFindingCase(t, stub, "t-uri", seedURL, "GET", opts, dataValue, true)

	reqs := vulnRequests(t, vuln)
	if len(reqs) < 2 {
		t.Fatalf("URI 注入应产出 2 组证据（原始 + POC），实际 %d 组: %v", len(reqs), reqs)
	}
	p1, _ := reqs[1]["RequestData"].(string)
	if !strings.HasPrefix(p1, "GET /abc/ccc/1%20AND%201=1--%20- HTTP/1.1\r\n") {
		t.Errorf("URI POC 请求行不是注入后的路径（不能把整条 URL 塞进查询串）：%q", p1)
	}
	if strings.Contains(p1, "?http://") || strings.Contains(p1, "?/abc") {
		t.Errorf("URI POC 仍被拼成了查询串：%q", p1)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	if !strings.Contains(desc, "URL 路径") {
		t.Errorf("URI 注入描述未说明这是 URL 路径注入：%s", desc)
	}
	if strings.Contains(desc, "参数: #1*") {
		t.Errorf("URI 的 #1* 仍被称作参数：%s", desc)
	}
	if !strings.Contains(desc, "共 2 组") {
		t.Errorf("描述未按实际证据组数写 2 组：%s", desc)
	}
	found := false
	for _, h := range hits() {
		if strings.Contains(h.URI, "/abc/ccc/1%20AND%201=1--%20-") {
			found = true
		}
	}
	if !found {
		t.Errorf("目标站未收到路径注入的 POC 回放，实际请求: %+v", hits())
	}
}

func TestSqlmapPocEvidenceUserAgent(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	target, hits := recordingSqlmapTarget(t)
	seedURL := target.URL + "/index.php"
	opts := `{"url":"` + seedURL + `","method":"GET","headers":"User-Agent: Mozilla/5.0"}`
	payload := "Mozilla/5.0 AND 1=1-- -"
	dataValue := "[{'place': 'User-Agent', 'parameter': 'User-Agent', 'data': {5: {'title': 'MySQL AND time-based blind', 'payload': '" + payload + "'}}}]"
	vuln := runSqlmapFindingCase(t, stub, "t-ua", seedURL, "GET", opts, dataValue, true)

	reqs := vulnRequests(t, vuln)
	if len(reqs) < 2 {
		t.Fatalf("User-Agent 注入应产出 2 组证据，实际 %d 组", len(reqs))
	}
	p1, _ := reqs[1]["RequestData"].(string)
	if !strings.Contains(p1, "User-Agent: "+payload) {
		t.Errorf("User-Agent POC 未覆盖对应请求头：%q", p1)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	if !strings.Contains(desc, "请求头 User-Agent") {
		t.Errorf("User-Agent 注入描述未写成请求头：%s", desc)
	}
	found := false
	for _, h := range hits() {
		if h.UA == payload {
			found = true
		}
	}
	if !found {
		t.Errorf("目标站收到的 User-Agent 里没有 POC payload，实际请求: %+v", hits())
	}
}

func TestSqlmapPocEvidenceHost(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	target, hits := recordingSqlmapTarget(t)
	seedURL := target.URL + "/index.php"
	opts := `{"url":"` + seedURL + `","method":"GET","headers":"Host: vhost.example\nUser-Agent: agent"}`
	payload := "poc.example"
	dataValue := "[{'place': 'Host', 'parameter': 'Host', 'data': {5: {'title': 'Oracle AND time-based blind', 'payload': '" + payload + "'}}}]"
	vuln := runSqlmapFindingCase(t, stub, "t-host", seedURL, "GET", opts, dataValue, true)

	reqs := vulnRequests(t, vuln)
	if len(reqs) < 2 {
		t.Fatalf("Host 注入应产出 2 组证据，实际 %d 组", len(reqs))
	}
	p0, _ := reqs[0]["RequestData"].(string)
	if !strings.Contains(p0, "Host: vhost.example") {
		t.Errorf("原始证据报文未保留抓包里的 Host（虚拟主机）：%q", p0)
	}
	p1, _ := reqs[1]["RequestData"].(string)
	if !strings.Contains(p1, "Host: "+payload) {
		t.Errorf("Host POC 未覆盖 Host 请求头：%q", p1)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	if !strings.Contains(desc, "请求头 Host") {
		t.Errorf("Host 注入描述未写成请求头：%s", desc)
	}
	found := false
	for _, h := range hits() {
		if h.Host == payload {
			found = true
		}
	}
	if !found {
		t.Errorf("目标站收到的 Host 里没有 POC payload（app_http_replay 未设置 http.Request.Host），实际请求: %+v", hits())
	}
}

func TestSqlmapNoPayloadReportsSingleEvidenceGroup(t *testing.T) {
	requireSqlmapPlugin(t)
	stub := newSqlmapStub(t)
	target, _ := recordingSqlmapTarget(t)
	seedURL := target.URL + "/index.php?id=1"
	opts := `{"url":"` + seedURL + `","method":"GET"}`
	// /data 能解析出注入（有 title），但没有 payload ⇒ 不可能构造 POC
	dataValue := "[{'place': 'GET', 'parameter': 'id', 'data': {5: {'title': 'MySQL AND time-based blind', 'payload': ''}}}]"
	vuln := runSqlmapFindingCase(t, stub, "t-nopayload", seedURL, "GET", opts, dataValue, false)

	reqs := vulnRequests(t, vuln)
	if len(reqs) != 1 {
		t.Fatalf("无 payload 时只能有原始请求 1 组，实际 %d 组: %v", len(reqs), reqs)
	}
	desc := fmt.Sprintf("%v", vuln["IssueDescription"])
	if !strings.Contains(desc, "仅 1 组原始请求") {
		t.Errorf("描述未按实际组数写「仅 1 组原始请求」：%s", desc)
	}
	if !strings.Contains(desc, "无法构造 POC") {
		t.Errorf("描述未说明 payload 为空导致无法构造 POC：%s", desc)
	}
	if strings.Contains(desc, "第 2 组") {
		t.Errorf("只有 1 组时不得再宣称有第 2 组 POC：%s", desc)
	}
}
