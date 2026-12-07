package aiAgent

// poc_verified_requires_packet_test.go —— 「POC 成功 ⇒ 必有报文」不变式守卫（2026-09-16）
//
// 用户实测提问（代码审计结果面板）："左侧树里的标签写着 POC成功1，既然 POC 是成功的，
// 那就一定有请求报文；没有请求报文，怎么认定这个请求成功或失败呢？"
//
// 核对结论：**不变式成立**。PocVerified 只在 `verifyFindingWithPoc`（caVerifyPoc.go）里被置位，
// 且必须依次经过：
//
//	① `T.HttpUrl(...)` 真实发送请求并拿到响应（失败即 return，不进判定）；
//	② `verdict.PocRequest = buildPocRequestText(...)` / `verdict.PocResponse = buildPocResponseText(hr)`
//	   与 `appendPocPacket(...)` 落报文（含发送失败分支，那里只记请求无响应）；
//	③ `verdict.PocVerified = parsePocJudge(jr.Content)` 由判定 LLM 的结论决定。
//
// 即"先有报文、后有成功标记"。若后人把②挪到③之后、或在没发请求的分支里直接置位
// （例如"AI 说自己验证成功"就标记成功），界面上就会出现用户描述的那种自相矛盾
// —— 这类回归**不会报错、不会有日志**，只会让标签说谎，故用源码级守卫固化。
//
// 手法同 `poc_stream_fix_test.go` / `poc_platform_retry_test.go`。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// 读取 aiAgent 包下的源码（自动跳过 _test.go，避免把断言语句本身当成证据）
func readAgentSrc(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", name, err)
	}
	return string(raw)
}

func TestPocVerifiedRequiresPacketOrder(t *testing.T) {
	src := readAgentSrc(t, "caVerifyPoc.go")

	send := strings.Index(src, "T.HttpUrl(")
	req := strings.Index(src, "verdict.PocRequest = buildPocRequestText(")
	verified := strings.Index(src, "verdict.PocVerified = verified")
	if send < 0 || req < 0 || verified < 0 {
		t.Fatalf("caVerifyPoc.go 结构已变：send=%d req=%d verified=%d（守卫需同步）", send, req, verified)
	}
	if !(send < req && req < verified) {
		t.Errorf("顺序被破坏：必须先真实发送(①) → 落报文(②) → 才判定成功(③)，"+
			"实际 send=%d req=%d verified=%d —— 否则会出现「标记成功却没有报文」", send, req, verified)
	}
	// 判定成功的唯一来源是判定 LLM 的输出（parsePocJudge），不能由别的字段推出来
	judge := strings.Index(src, "parsePocJudge(")
	if judge < 0 || judge > verified {
		t.Errorf("PocVerified 必须来自 parsePocJudge 的返回（judge=%d verified=%d）", judge, verified)
	}
}

// 两个协议分支（HTTP / TCP/UDP）各有一处置位，**每一处之前都必须真的发过请求并记过报文**。
// 只检查第一处（HTTP）会漏掉 TCP/UDP 分支——那正是"新增协议"时最容易忘记带上报文的路径。
func TestPocVerifiedInBothProtocolBranchesFollowsPacket(t *testing.T) {
	src := readAgentSrc(t, "caVerifyPoc.go")
	const marker = "verdict.PocVerified = verified"

	sites := 0
	for idx := 0; ; {
		i := strings.Index(src[idx:], marker)
		if i < 0 {
			break
		}
		abs := idx + i
		before := src[:abs]
		// 该置位点之前必须已记录请求报文（HTTP: PocRequest = buildPocRequestText；
		// TCP/UDP: PocRequest = reqText）
		if !strings.Contains(before, "verdict.PocRequest = ") {
			t.Errorf("第 %d 处置位（偏移 %d）之前没有任何报文写入记录 —— 没发出去的/没抓包的请求不能标记成功", sites+1, abs)
		}
		// 且必须真的调用过发送函数
		if !strings.Contains(before, "T.HttpUrl(") && !strings.Contains(before, "netSendRaw(") {
			t.Errorf("第 %d 处置位（偏移 %d）之前没有发送调用（T.HttpUrl/netSendRaw）", sites+1, abs)
		}
		sites++
		idx = abs + 1
	}
	if sites != 2 {
		t.Errorf("应为 2 处置位（HTTP 与 TCP/UDP 分支各一），实际 %d 处 —— 新增协议分支时须同步本守卫", sites)
	}
}

// 全模块范围内 PocVerified 只允许出现在上述两个判定点 + verify_common.go 的透传回写，
// 防止新增链路绕过"先发请求"直接标记成功。
func TestPocVerifiedAssignedInKnownPlacesOnly(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("列举源码失败: %v", err)
	}
	type hit struct {
		file string
		line int
	}
	var hits []hit
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if !strings.Contains(string(raw), "PocVerified") {
			continue
		}
		for i, line := range strings.Split(string(raw), "\n") {
			// 只认真正的赋值/置位（跳过比较与注释）
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			if strings.Contains(line, "PocVerified = ") {
				hits = append(hits, hit{f, i + 1})
			}
		}
	}
	// 允许的置位点（按文件收敛，而不是写死总行数——本轮就在 verify_common 里从 1 处变 2 处：
	// 成功置 1 / 本次未成功归 0，两者都必须留在同一处受控逻辑内）：
	//   caVerifyPoc.go   ×2：HTTP 与 TCP/UDP 两个协议分支的判定结果
	//   verify_common.go ×4：applyPocToAuditFinding 由 verdict 透传（仅在 PocAttempted 为真时）
	//                        的「成功置 1 / 本次未成功归 0」，以及 applyAuditPocEvidence
	//                        （2026-09-20 会话内 AI 自行实测的证据回填）的同构两处。
	//                        后者同样受"先有报文"约束：置 1 的前置条件是 `ev.Verified && PocRequest != ""`
	//                        —— 见下方 TestAuditPocEvidenceVerifiedGateIsPinned 的正面钉死。
	allow := map[string]int{"caVerifyPoc.go": 2, "verify_common.go": 4}
	byFile := map[string]int{}
	for _, h := range hits {
		byFile[h.file]++
	}
	for file, want := range allow {
		if byFile[file] != want {
			t.Errorf("%s 的 PocVerified 置位点应为 %d 处，实际 %d 处", file, want, byFile[file])
		}
	}
	for file, n := range byFile {
		if _, ok := allow[file]; !ok {
			t.Errorf("%s 出现了 PocVerified 置位（%d 处）—— 新增链路必须自证满足「先发送+记报文 → 再判定成功」，并在此登记", file, n)
		}
	}
	// 透传回写必须整体位于 PocAttempted 判定**之内**（没尝试过就没有成功可言）
	common := readAgentSrc(t, "verify_common.go")
	attempted := strings.Index(common, "if !v.PocAttempted {")
	assign := strings.Index(common, "f.PocVerified = 1")
	if attempted < 0 || assign < 0 || assign < attempted {
		t.Error("verify_common.go 的 PocVerified 回写未受 PocAttempted 约束 —— 未尝试 POC 的发现也可能被标成功")
	}
}

// TestAuditPocEvidenceVerifiedGateIsPinned 证据回填（applyAuditPocEvidence）的置位闸门必须仍在。
//
// 2026-09-20 新增：会话内 AI 用 http_request 实测后经 `audit_findings update` 回填报文
// （修的是"AI 判成漏洞、面板报文却全空"）。这条链路允许模型自报 poc_verified=true，
// 所以"成功 ⇒ 必有请求报文"的不变式**必须在代码里强制**，而不是指望模型自觉：
// 闸门一旦被后人删掉，界面立刻回到"标成功却无报文"的自相矛盾。
func TestAuditPocEvidenceVerifiedGateIsPinned(t *testing.T) {
	common := readAgentSrc(t, "verify_common.go")
	// 只在 applyAuditPocEvidence 的函数体内比较位置：同文件前面的 applyPocToAuditFinding
	// 也有同名置位点，全文 Index 会串到另一个函数上去（这正是本守卫第一次写错的地方）。
	fn := strings.Index(common, "func applyAuditPocEvidence(")
	if fn < 0 {
		t.Fatal("verify_common.go 缺少 applyAuditPocEvidence")
	}
	body := common[fn:]
	const gate = `if ev.Verified && strings.TrimSpace(f.PocRequest) != "" {`
	if !strings.Contains(body, gate) {
		t.Fatalf("applyAuditPocEvidence 缺少「verified 必须伴随非空请求报文」的闸门：%s", gate)
	}
	// 且置 0 必须在前（先无条件归零，再按闸门置 1），否则会粘住上一次的成功
	zero := strings.Index(body, "f.PocVerified = 0")
	one := strings.Index(body, "f.PocVerified = 1")
	if zero < 0 || one < 0 || zero > one {
		t.Errorf("applyAuditPocEvidence 必须先无条件置 0 再按闸门置 1（zero=%d one=%d）", zero, one)
	}
}

// PocVerified 必须描述"本次尝试"，不得粘住上一次的成功标记。
//
// 场景（用户提问的不变式的边界）：对已 POC 成功的发现再点一次「AI 验证」——
// 第二次若失败，PocRequest/PocResponse/PocPackets 都会被本次尝试覆盖，
// 此时若 PocVerified 仍为 1，界面就会出现"标签写 POC 成功、报文是失败那次"的矛盾。
func TestApplyPocToAuditFindingResetsVerifiedOnFailedRetry(t *testing.T) {
	// ① 首次：真实发送并验证成功（报文齐全）
	first := conf.AiAuditFinding{}
	applyPocToAuditFinding(&first, &conf.CaVerifyVerdict{
		PocAttempted: true, PocVerified: true,
		PocMethod: "GET", PocURL: "http://t/x", PocRequest: "GET /x HTTP/1.1", PocResponse: "HTTP/1.1 200 OK",
	})
	if first.PocVerified != 1 || first.PocRequest == "" {
		t.Fatalf("前置条件不成立：verified=%d request=%q", first.PocVerified, first.PocRequest)
	}

	// ② 重试失败（发出去但判定未通过）：报文被本次覆盖 ⇒ 成功标记必须一并归零
	retry := first
	applyPocToAuditFinding(&retry, &conf.CaVerifyVerdict{
		PocAttempted: true, PocVerified: false,
		PocMethod: "POST", PocURL: "http://t/x2", PocRequest: "POST /x2 HTTP/1.1", PocResponse: "HTTP/1.1 404 Not Found",
		PocError: "判定未通过",
	})
	if retry.PocVerified != 0 {
		t.Errorf("重试失败后 PocVerified 仍为 %d —— 标签会说谎（成功标记 + 失败报文）", retry.PocVerified)
	}
	if retry.PocRequest != "POST /x2 HTTP/1.1" {
		t.Errorf("报文应为本次尝试的：%q", retry.PocRequest)
	}

	// ③ 未尝试（PocAttempted=false 早退）：不得动既有结论（旧报文仍配套，保持原样）
	untouched := first
	applyPocToAuditFinding(&untouched, &conf.CaVerifyVerdict{PocAttempted: false, PocError: "无目标 URL"})
	if untouched.PocVerified != 1 || untouched.PocRequest == "" {
		t.Errorf("未尝试的分支不应清掉既有成功结论：verified=%d request=%q", untouched.PocVerified, untouched.PocRequest)
	}
}
