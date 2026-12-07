package aiAgent

// tool_oob_offline_test.go —— AI 离线（oracle）模式的结论口径护栏（2026-10-08）
//
// 背景：控制器在平台 HTTP 不可达时会切到离线 oracle 通道（域名由本地前缀+内置根域生成，
// 命中判定靠 `v<标记>.<根域>` 反查）。该通道的硬约束是平台 marker 窗口**约 2 分钟**：
// 距生成回调域名超过窗口后，"未命中"**不能**作为否定证据（目标可能早已回连、平台已不记得）。
// 本文件钉住"超窗/未登记的未命中不得授权否定结论"，避免 AI 把真漏洞判成不存在。

import (
	"net"
	"strings"
	"testing"
	"time"

	conf "github.com/AiAgent/confType"
)

// stubOobHitsEnvelope 用指定信封应答 OOB 查询（reqID 经 command3 回传），并在用例结束后复原全局态。
func stubOobHitsEnvelope(t *testing.T, payload string) {
	t.Helper()
	saved := conf.Call.SendTcpDataJson
	conf.Call.SendTcpDataJson = func(_ net.Conn, _ string, _ string, command3Str string, _ string, _ string, _ any) error {
		ResolveOobResponse(command3Str, []byte(payload))
		return nil
	}
	// 进用例前先清全局态：避免上一个用例残留的域名缓存/标签时间影响"模式漂移"判定
	oobDomainMu.Lock()
	oobDomainValue = nil
	oobDomainMu.Unlock()
	oobTagMu.Lock()
	oobTagGenAt = make(map[string]time.Time)
	oobTagMu.Unlock()
	t.Cleanup(func() {
		conf.Call.SendTcpDataJson = saved
		oobTagMu.Lock()
		oobTagGenAt = make(map[string]time.Time)
		oobTagMu.Unlock()
		oobDomainMu.Lock()
		oobDomainValue = nil
		oobDomainMu.Unlock()
	})
}

func TestOobOfflineHitWindowGate(t *testing.T) {
	// 离线信封（控制器 offline:true）且无命中
	stubOobHitsEnvelope(t, `{"success":true,"total":0,"offline":true,"data":[]}`)

	// ① 未登记生成时间的 tag（AI 隔了很久才查 / 进程重启过）→ **不得**下否定结论
	r := executeOobCheckHits(t.Context(), map[string]any{"tag": "earlytag"}, &Session{})
	if !r.Success {
		t.Fatalf("查询成功但无命中不应判失败: %s", r.Output)
	}
	if !strings.Contains(r.Output, "离线") || !strings.Contains(r.Output, "不能") {
		t.Fatalf("离线超窗/未登记必须明确拒绝否定结论:\n%s", r.Output)
	}
	if strings.Contains(r.Output, "**可以作为该带外通道未被触发的否定证据**") {
		t.Fatalf("超窗时不得授权否定结论（会把真漏洞判成不存在）:\n%s", r.Output)
	}

	// ② 窗口内（刚生成过 payload）→ 授权否定结论，且必须写明窗口
	oobNoteTagGenerated("freshtag")
	r = executeOobCheckHits(t.Context(), map[string]any{"tag": "freshtag"}, &Session{})
	if !strings.Contains(r.Output, "**可以作为该带外通道未被触发的否定证据**") {
		t.Fatalf("窗口内应授权否定结论:\n%s", r.Output)
	}
	if !strings.Contains(r.Output, "2 分钟") {
		t.Fatalf("离线口径必须写明命中窗口:\n%s", r.Output)
	}

	// ③ 空 tag（离线不支持"查全部"）→ 控制器报错 ⇒ 必须按"能力缺失"口径，绝不判否定
	stubOobHitsEnvelope(t, `{"success":false,"offline":true,"error":"离线反连模式不支持查询「全部记录」，请传入具体 tag"}`)
	r = executeOobCheckHits(t.Context(), map[string]any{"tag": ""}, &Session{})
	if r.Success {
		t.Fatalf("空 tag 在离线模式应判失败: %s", r.Output)
	}
	if !strings.Contains(r.Output, "不代表目标没有回连") {
		t.Fatalf("链路错误必须按能力缺失口径措辞:\n%s", r.Output)
	}
}

// TestOobTagAgeOK 生成时间登记与窗口判定
func TestOobTagAgeOK(t *testing.T) {
	if oobTagAgeOK("never-seen") {
		t.Fatal("未登记的 tag 应视为窗口外（保守：宁可不判否定）")
	}
	oobNoteTagGenerated("t1")
	if !oobTagAgeOK("t1") {
		t.Fatal("刚生成的 tag 应在窗口内")
	}
	oobTagMu.Lock()
	oobTagGenAt["t1"] = time.Now().Add(-oobOfflineHitWindow - time.Second)
	oobTagMu.Unlock()
	if oobTagAgeOK("t1") {
		t.Fatal("超出窗口的 tag 应判为窗口外")
	}
}

// TestOobOnlineNoWindowConstraint 在线模式不受离线窗口约束（老口径回归）
func TestOobOnlineNoWindowConstraint(t *testing.T) {
	stubOobHitsEnvelope(t, `{"success":true,"total":0,"data":[]}`)
	r := executeOobCheckHits(t.Context(), map[string]any{"tag": "earlytag"}, &Session{})
	if !r.Success {
		t.Fatalf("在线无命中应返回成功: %s", r.Output)
	}
	if !strings.Contains(r.Output, "**可以作为该带外通道未被触发的否定证据**") {
		t.Fatalf("在线模式应保持原否定口径:\n%s", r.Output)
	}
	if strings.Contains(r.Output, "离线反连模式") {
		t.Fatalf("在线模式不应出现离线口径文案:\n%s", r.Output)
	}
}

// TestOobDomainModeDrift 控制器反连模式切换后，旧前缀的域名必须废弃并清缓存
// （否则"平台按当前模式对不上号"会被当成"目标没回连" = 假阴性）。
func TestOobDomainModeDrift(t *testing.T) {
	// ① 缓存是"在线签发"的域名，控制器已切离线 → 漂移，且必须清缓存
	oobDomainMu.Lock()
	oobDomainValue = &oobDomainInfo{TempDomain: "aip.dns.secscan.cn", Prefix: "aip*", Offline: false}
	oobDomainMu.Unlock()
	if !oobDomainModeDrift(true) {
		t.Fatal("在线缓存 + 当前离线应判为漂移")
	}
	oobDomainMu.Lock()
	cached := oobDomainValue
	oobDomainMu.Unlock()
	if cached != nil {
		t.Fatal("漂移后必须清掉域名缓存（否则永远拿旧前缀）")
	}
	// ② 无缓存不算漂移
	if oobDomainModeDrift(true) {
		t.Fatal("无缓存不应判漂移")
	}
	// ③ 模式一致不算漂移
	oobDomainMu.Lock()
	oobDomainValue = &oobDomainInfo{Prefix: "ail*", Offline: true}
	oobDomainMu.Unlock()
	if oobDomainModeDrift(true) {
		t.Fatal("模式一致不应判漂移")
	}
	t.Cleanup(func() {
		oobDomainMu.Lock()
		oobDomainValue = nil
		oobDomainMu.Unlock()
	})
}

// TestOobCheckHitsModeDriftRefusesConclusion 模式漂移 + 无命中 ⇒ 必须报"结果不可用"并要求重发
func TestOobCheckHitsModeDriftRefusesConclusion(t *testing.T) {
	stubOobHitsEnvelope(t, `{"success":true,"total":0,"offline":true,"data":[]}`)
	oobDomainMu.Lock()
	oobDomainValue = &oobDomainInfo{TempDomain: "aip.dns.secscan.cn", Prefix: "aip*", Offline: false}
	oobDomainMu.Unlock()

	r := executeOobCheckHits(t.Context(), map[string]any{"tag": "ssrf1"}, &Session{})
	if r.Success {
		t.Fatalf("模式漂移时必须判失败（不得给出可被当结论的输出）: %s", r.Output)
	}
	for _, want := range []string{"模式已切换", "不代表目标没有回连", "oob_generate_payload"} {
		if !strings.Contains(r.Output, want) {
			t.Fatalf("漂移文案缺少 %q:\n%s", want, r.Output)
		}
	}
}
