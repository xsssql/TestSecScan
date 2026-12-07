package aiAgent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// SCA 接入审计流程测试（2026-09-14）
// ============================================================================
// 用假 OSV 服务（httptest）覆盖：发现映射、开关、无清单静默、联网失败降级。
// 不走互联网，避免测试依赖外网与第三方漏洞库可用性。
// ============================================================================

// scaTestServer 假漏洞库：/v1/querybatch 对 golang.org/x/text@0.3.6 返回一条 GHSA。
func scaTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Queries []struct {
				Version string `json:"version"`
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
			} `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		type vulnRef struct {
			ID string `json:"id"`
		}
		out := map[string]any{"results": []any{}}
		results := []map[string]any{}
		for _, q := range req.Queries {
			vulns := []vulnRef{}
			if q.Package.Name == "golang.org/x/text" && q.Version == "0.3.6" {
				vulns = append(vulns, vulnRef{ID: "GHSA-69ch-w2m2-3vjp"})
			}
			results = append(results, map[string]any{"vulns": vulns})
		}
		out["results"] = results
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/v1/vulns/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
		  "id":"GHSA-69ch-w2m2-3vjp",
		  "summary":"golang.org/x/text/language Denial of service",
		  "aliases":["CVE-2022-32149"],
		  "severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H"}],
		  "database_specific":{"cwe_ids":["CWE-772"],"severity":"HIGH"},
		  "affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.8"}]}]}],
		  "references":[{"type":"ADVISORY","url":"https://example.test/adv"}]
		}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	// 缓存落到临时目录，避免写进包目录
	old := scaCachePath
	scaCachePath = func() string { return t.TempDir() + "/sca_cache.json" }
	t.Cleanup(func() { scaCachePath = old })
	return srv
}

// scaRangeTestServer 假漏洞库：对 npm lodash@4.17.11（区间清单推导出的下界）返回一条 GHSA。
// 与 scaTestServer 分开，避免改动既有断言（那条用 go.mod 精确版本，本条验证区间通道）。
func scaRangeTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Queries []struct {
				Version string `json:"version"`
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
			} `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		type vulnRef struct {
			ID string `json:"id"`
		}
		results := []map[string]any{}
		for _, q := range req.Queries {
			vulns := []vulnRef{}
			if q.Package.Name == "lodash" && q.Version == "4.17.11" {
				vulns = append(vulns, vulnRef{ID: "GHSA-range-0001"})
			}
			results = append(results, map[string]any{"vulns": vulns})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	})
	mux.HandleFunc("/v1/vulns/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
		  "id":"GHSA-range-0001",
		  "summary":"lodash prototype pollution",
		  "aliases":["CVE-2019-10744"],
		  "database_specific":{"severity":"HIGH","cwe_ids":["CWE-1321"]},
		  "affected":[{"package":{"name":"lodash","ecosystem":"npm"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"4.17.12"}]}]}]
		}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old := scaCachePath
	scaCachePath = func() string { return t.TempDir() + "/sca_cache.json" }
	t.Cleanup(func() { scaCachePath = old })
	return srv
}

// TestScaFindingsForSessionMapsToAuditFinding SCA 发现应映射为可落库的审计发现
func TestScaFindingsForSessionMapsToAuditFinding(t *testing.T) {
	srv := scaTestServer(t)
	dir := t.TempDir()
	writeEngineFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = srv.URL

	fid := 0
	fs := scaFindingsForSession(s, &fid)
	if len(fs) != 1 {
		t.Fatalf("应产出 1 条依赖发现，实际 %d: %+v", len(fs), fs)
	}
	f := fs[0]
	if f.Id != "f-0001" || fid != 1 {
		t.Errorf("发现 Id 应与规则命中同序号（f-0001），实际 %q fid=%d", f.Id, fid)
	}
	if !strings.HasPrefix(f.RuleIde, scaRuleIdePrefix) {
		t.Errorf("规则号应带 SCA 前缀便于识别来源，实际 %q", f.RuleIde)
	}
	if f.RiskLevel != 3 { // HIGH
		t.Errorf("HIGH 应映射为高危 3，实际 %d", f.RiskLevel)
	}
	if f.CweId != "CWE-772" {
		t.Errorf("应带 CWE-772，实际 %q", f.CweId)
	}
	if f.Language != "other" {
		t.Errorf("依赖清单非源码语言，应为 other，实际 %q", f.Language)
	}
	if f.File != "go.mod" || !strings.HasPrefix(f.MatchText, "golang.org/x/text@0.3.6") {
		t.Errorf("应带清单路径与组件标识，实际 File=%q MatchText=%q", f.File, f.MatchText)
	}
	if f.Confidence != scaConfidenceMatched {
		t.Errorf("精确版本命中应为高置信 %d，实际 %d", scaConfidenceMatched, f.Confidence)
	}
	if f.Status != conf.AiAuditFindingPending {
		t.Errorf("应初始为 pending（可继续 AI 验证），实际 %q", f.Status)
	}
	if !strings.Contains(f.AiNote, "CVE-2022-32149") {
		t.Errorf("注记应列出 CVE 号，实际 %q", f.AiNote)
	}
	if !strings.Contains(f.RuleName, "推荐 ≥0.3.8") || !strings.Contains(f.RuleName, "1 个漏洞") {
		t.Errorf("展示名应带组件级推荐版本与漏洞数，实际 %q", f.RuleName)
	}
	if !strings.Contains(f.FixAdvice, "0.3.8") {
		t.Errorf("修复建议应给修复版本，实际 %q", f.FixAdvice)
	}
	if !strings.Contains(f.AiNote, "OSV") || !strings.Contains(f.AiNote, "修复版本") {
		t.Errorf("注记应说明来源与修复版本，实际 %q", f.AiNote)
	}
}

// TestScaFindingsDisabledSwitch 开关关闭时不产出（也不联网）
func TestScaFindingsDisabledSwitch(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	s := &Session{}
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = false
	// ApiBase 故意指向不可达地址：若仍发起请求会超时，从而暴露开关未生效
	s.Config.Agent.AuditScaApiBase = "http://127.0.0.1:1"

	fid := 0
	if fs := scaFindingsForSession(s, &fid); len(fs) != 0 {
		t.Errorf("开关关闭应不产出，实际 %+v", fs)
	}
}

// TestScaFindingsNoManifestSilent 无依赖清单 → 静默返回（不报错、不打扰审计）
func TestScaFindingsNoManifestSilent(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "main.go", "package main\n")
	s := &Session{}
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = "http://127.0.0.1:1"

	fid := 0
	if fs := scaFindingsForSession(s, &fid); len(fs) != 0 {
		t.Errorf("无清单应静默，实际 %+v", fs)
	}
}

// TestScaFindingsNetworkFailureDegrades 漏洞库不可达 → 不产出发现（不能凭猜测报漏洞），且不 panic
func TestScaFindingsNetworkFailureDegrades(t *testing.T) {
	dir := t.TempDir()
	writeEngineFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	s := &Session{}
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = "http://127.0.0.1:1"
	s.Config.Agent.AuditScaTimeoutSec = 2

	fid := 0
	if fs := scaFindingsForSession(s, &fid); len(fs) != 0 {
		t.Errorf("联网失败应不产出（宁可不报不猜），实际 %+v", fs)
	}
}

// TestEffectiveScaDefaults 默认值语义（未配置时也应有安全兜底）
func TestEffectiveScaDefaults(t *testing.T) {
	if effectiveScaMaxComponents(0) != scaDefaultMaxComponents || effectiveScaMaxComponents(-1) != scaDefaultMaxComponents {
		t.Error("组件上限缺省应回退默认值")
	}
	if effectiveScaMaxComponents(120) != 120 {
		t.Error("组件上限显式值应生效")
	}
	if effectiveScaTimeoutSec(0) != scaDefaultTimeoutSec || effectiveScaTimeoutSec(-5) != scaDefaultTimeoutSec {
		t.Error("超时缺省应回退默认值")
	}
}

// TestSanitizeRuleIde 规则号只保留 a-z0-9-（真实 OSV 号形如 GHSA-69ch-w2m2-3vjp / CVE-2022-32149）
func TestSanitizeRuleIde(t *testing.T) {
	cases := map[string]string{
		"GHSA-69ch-w2m2-3vjp": "ghsa-69ch-w2m2-3vjp",
		"CVE-2022-32149":      "cve-2022-32149",
		"OSV-2021.1234":       "osv-20211234", // 非 [a-z0-9-] 一律丢弃，保证规则号稳定可检索
	}
	for in, want := range cases {
		if got := sanitizeRuleIde(in); got != want {
			t.Errorf("sanitizeRuleIde(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestPickAutoPocCandidatesPrefersSourceOverSca 自动构建 POC 的候选优先序：
// 同等级时源码发现排在依赖（SCA）发现之前，避免依赖漏洞挤占可真实验证的预算。
func TestPickAutoPocCandidatesPrefersSourceOverSca(t *testing.T) {
	findings := []conf.AiAuditFinding{
		{Id: "f-0001", RuleIde: scaRuleIdePrefix + "cve-2021-44228", RuleName: "依赖漏洞", RiskLevel: 4, Status: conf.AiAuditFindingPending},
		{Id: "f-0002", RuleIde: "audit-rule-php-direct-system", RuleName: "命令注入", RiskLevel: 4, Status: conf.AiAuditFindingPending},
		{Id: "f-0003", RuleIde: scaRuleIdePrefix + "cve-2022-0001", RuleName: "依赖漏洞", RiskLevel: 3, Status: conf.AiAuditFindingPending},
		{Id: "f-0004", RuleIde: "audit-rule-java-direct", RuleName: "SQL注入", RiskLevel: 3, Status: conf.AiAuditFindingPending},
	}
	idx := pickAuditAutoPocCandidates(findings, []int{0, 1, 2, 3}, 3, 0)
	// 期望：严重级里源码(f-0002)在 SCA(f-0001) 前；高危级里源码(f-0004)在 SCA(f-0003) 前
	want := []string{"f-0002", "f-0001", "f-0004", "f-0003"}
	if len(idx) != len(want) {
		t.Fatalf("候选数应为 %d，实际 %d", len(want), len(idx))
	}
	for i, w := range want {
		if findings[idx[i]].Id != w {
			t.Errorf("第 %d 个候选应为 %s，实际 %s", i, w, findings[idx[i]].Id)
		}
	}
}

// TestScaRangeDerivedCandidateMapping 区间候选的映射口径（2026-09-14）：
// 低置信 + 专用规则号前缀 + 注记写明"区间推断·需人工确认" + MatchText 保留原始区间声明。
func TestScaRangeDerivedCandidateMapping(t *testing.T) {
	srv := scaRangeTestServer(t)
	dir := t.TempDir()
	// 只有 package.json（无 package-lock.json）→ 走区间推导路径
	writeEngineFile(t, dir, "package.json", `{"dependencies":{"lodash":"^4.17.11"}}`)
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = srv.URL

	fid := 0
	fs := scaFindingsForSession(s, &fid)
	if len(fs) != 1 {
		t.Fatalf("区间清单应产出 1 条候选，实际 %d: %+v", len(fs), fs)
	}
	f := fs[0]
	if !isScaRangeDerivedFinding(f) {
		t.Errorf("规则号应为区间候选前缀（%s），实际 %q", scaRuleIdeRangePrefix, f.RuleIde)
	}
	if !isScaFinding(f) {
		t.Error("区间候选仍属 SCA 来源（isScaFinding 也应为真）")
	}
	if f.Confidence != scaConfidenceRangeDerived {
		t.Errorf("区间候选置信度应为 %d（显著低于精确命中 %d），实际 %d",
			scaConfidenceRangeDerived, scaConfidenceMatched, f.Confidence)
	}
	if !strings.Contains(f.AiNote, "区间推断") || !strings.Contains(f.AiNote, "需人工确认") {
		t.Errorf("注记必须写明区间推断与需人工确认，实际 %q", f.AiNote)
	}
	if !strings.Contains(f.AiNote, "^4.17.11") {
		t.Errorf("注记应保留原始区间声明，实际 %q", f.AiNote)
	}
	if !strings.HasPrefix(f.MatchText, "lodash@^4.17.11") {
		t.Errorf("命中文本应带原始区间（便于列表一眼识别），实际 %q", f.MatchText)
	}
}

// TestRangeDerivedExcludedFromAutoPoc 区间候选不参与自动构建 POC
// （版本只是下界、实际安装版本未知，拿"可能受影响"去发请求无依据且浪费预算）。
func TestRangeDerivedExcludedFromAutoPoc(t *testing.T) {
	findings := []conf.AiAuditFinding{
		af("src", 4, conf.AiAuditFindingPending),
		{RuleIde: scaRuleIdeRangePrefix + "cve-2021-1", RiskLevel: 4, Status: conf.AiAuditFindingPending},
		{RuleIde: scaRuleIdePrefix + "cve-2020-2", RiskLevel: 4, Status: conf.AiAuditFindingPending}, // 精确 SCA 仍参与
	}
	got := pickAuditAutoPocCandidates(findings, allIdx(len(findings)), 3, 10)
	for _, i := range got {
		if isScaRangeDerivedFinding(findings[i]) {
			t.Fatalf("区间候选（下标 %d）不应进入自动 POC 候选：%v", i, got)
		}
	}
	if len(got) != 2 {
		t.Errorf("源码发现 + 精确 SCA 发现应入选（2 条），实际 %v", got)
	}
}

// scaMultiVulnTestServer 假漏洞库：同一组件返回两个 CVE（不同严重度/修复版本），
// 用于验证"同组件多 CVE 聚合为一条发现 + 推荐版本取最高 fixed"。
func scaMultiVulnTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Queries []struct {
				Version string `json:"version"`
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
			} `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		type vulnRef struct {
			ID string `json:"id"`
		}
		results := []map[string]any{}
		for _, q := range req.Queries {
			vulns := []vulnRef{}
			if q.Package.Name == "golang.org/x/text" && q.Version == "0.3.6" {
				vulns = append(vulns, vulnRef{ID: "GHSA-low-0001"}, vulnRef{ID: "GHSA-high-0002"})
			}
			results = append(results, map[string]any{"vulns": vulns})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	})
	mux.HandleFunc("/v1/vulns/GHSA-low-0001", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
		  "id":"GHSA-low-0001","summary":"low issue","aliases":["CVE-2020-0001"],
		  "database_specific":{"severity":"MODERATE","cwe_ids":["CWE-400"]},
		  "affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.7"}]}]}]
		}`))
	})
	mux.HandleFunc("/v1/vulns/GHSA-high-0002", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
		  "id":"GHSA-high-0002","summary":"high issue","aliases":["CVE-2022-32149"],
		  "database_specific":{"severity":"HIGH","cwe_ids":["CWE-772"]},
		  "affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.8"}]}]}]
		}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old := scaCachePath
	scaCachePath = func() string { return t.TempDir() + "/sca_cache.json" }
	t.Cleanup(func() { scaCachePath = old })
	return srv
}

// TestScaSameComponentMultipleCvesAggregated 同一组件多条 CVE 必须合成一条发现，
// 推荐版本取所有 CVE 修复版本的最大值（0.3.7 与 0.3.8 → ≥0.3.8）。
func TestScaSameComponentMultipleCvesAggregated(t *testing.T) {
	srv := scaMultiVulnTestServer(t)
	dir := t.TempDir()
	writeEngineFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = srv.URL

	fid := 0
	fs := scaFindingsForSession(s, &fid)
	if len(fs) != 1 {
		t.Fatalf("同组件 2 个 CVE 应聚合为 1 条发现，实际 %d: %+v", len(fs), fs)
	}
	f := fs[0]
	if !strings.HasPrefix(f.RuleIde, scaRuleIdePrefix) || !strings.Contains(f.RuleIde, "golang") {
		t.Errorf("规则号应按组件生成，实际 %q", f.RuleIde)
	}
	if f.RiskLevel != 3 {
		t.Errorf("组件级等级应取最高（HIGH=3），实际 %d", f.RiskLevel)
	}
	if f.Confidence != scaConfidenceMatched {
		t.Errorf("精确版本聚合仍应为高置信 %d，实际 %d", scaConfidenceMatched, f.Confidence)
	}
	if !strings.Contains(f.RuleName, "2 个漏洞") || !strings.Contains(f.RuleName, "推荐 ≥0.3.8") {
		t.Errorf("展示名应带漏洞数与推荐版本，实际 %q", f.RuleName)
	}
	if !strings.Contains(f.FixAdvice, "0.3.8") || !strings.Contains(f.FixAdvice, "2 个已知漏洞") {
		t.Errorf("修复建议应给出覆盖全部 CVE 的推荐版本，实际 %q", f.FixAdvice)
	}
	for _, want := range []string{"CVE-2020-0001", "CVE-2022-32149", "推荐版本：>= 0.3.8"} {
		if !strings.Contains(f.AiNote, want) {
			t.Errorf("注记缺少 %q，实际 %q", want, f.AiNote)
		}
	}
	if f.CweId != "CWE-772" {
		t.Errorf("CWE 应取最高风险 CVE 的，实际 %q", f.CweId)
	}
	if !strings.HasPrefix(f.MatchText, "golang.org/x/text@0.3.6") ||
		!strings.Contains(f.MatchText, "CVE-2020-0001") || !strings.Contains(f.MatchText, "推荐版本：≥ 0.3.8") {
		t.Errorf("命中文本应含组件、全部 CVE 与推荐版本，实际 %q", f.MatchText)
	}
}

// TestScaSameComponentCvesStructuredPayload 同一组件多 CVE 的结构化明细（2026-11-08 用户需求）：
// ScaCvesJson 必须携带组件身份、全部 CVE 编号（无 CVE 用漏洞库 ID）、摘要、修复版本与
// 组件级推荐版本——控制器解析后填 VulnerabilityDetail.ScaComponent/ScaCves/FixVersion，
// GUI 详情按卡片渲染全部 CVE，验证漏洞按组件身份本地复检。
func TestScaSameComponentCvesStructuredPayload(t *testing.T) {
	srv := scaMultiVulnTestServer(t)
	dir := t.TempDir()
	writeEngineFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = srv.URL

	fid := 0
	fs := scaFindingsForSession(s, &fid)
	if len(fs) != 1 || fs[0].ScaCvesJson == "" {
		t.Fatalf("SCA 发现应携带 ScaCvesJson，实际 %+v", fs)
	}
	var payload conf.ScaCvesPayload
	if err := json.Unmarshal([]byte(fs[0].ScaCvesJson), &payload); err != nil {
		t.Fatalf("ScaCvesJson 应为合法 JSON: %v", err)
	}
	if !strings.EqualFold(payload.Component.Ecosystem, "go") || payload.Component.Name != "golang.org/x/text" || payload.Component.Version != "0.3.6" {
		t.Errorf("组件身份三元组不完整: %+v", payload.Component)
	}
	if len(payload.Cves) != 2 {
		t.Fatalf("应携带全部 2 个 CVE 明细，实际 %d", len(payload.Cves))
	}
	ids := map[string]bool{}
	for _, c := range payload.Cves {
		if c.CveId != "" {
			ids[c.CveId] = true
		} else {
			ids[c.VulnId] = true
		}
		if c.Severity == "" || c.Summary == "" {
			t.Errorf("逐 CVE 明细缺严重级别或摘要: %+v", c)
		}
	}
	for _, want := range []string{"CVE-2020-0001", "CVE-2022-32149"} {
		if !ids[want] {
			t.Errorf("结构化明细缺少 %s: %v", want, ids)
		}
	}
	if payload.RecommendOp != "≥" || payload.RecommendVer != "0.3.8" {
		t.Errorf("组件级推荐版本应随明细携带（多 CVE 汇聚结果；文本口径 ≥，控制器解析时归一 >=），实际 %s%s", payload.RecommendOp, payload.RecommendVer)
	}
	// 修复建议的逐 CVE 区间对比与汇聚说明（防"只修一个 CVE 还撞另一个"）
	if !strings.Contains(fs[0].FixAdvice, "CVE-2020-0001 修复于") ||
		!strings.Contains(fs[0].FixAdvice, "最大值") {
		t.Errorf("修复建议应逐 CVE 列区间并说明汇聚口径，实际 %q", fs[0].FixAdvice)
	}
}

// scaLastAffectedTestServer：一个 CVE 有 fixed，另一个只有 last_affected（无 fixed）。
// 推荐版本必须取"高于 last_affected"（0.6），不能被较低的 fixed（0.3.7）带偏。
func scaLastAffectedTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Queries []struct {
				Version string `json:"version"`
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
			} `json:"queries"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		type vulnRef struct {
			ID string `json:"id"`
		}
		results := []map[string]any{}
		for _, q := range req.Queries {
			vulns := []vulnRef{}
			if q.Package.Name == "lodash" && q.Version == "0.5.0" {
				vulns = append(vulns, vulnRef{ID: "GHSA-fixed-0001"}, vulnRef{ID: "GHSA-last-0002"})
			}
			results = append(results, map[string]any{"vulns": vulns})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	})
	mux.HandleFunc("/v1/vulns/GHSA-fixed-0001", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"GHSA-fixed-0001","aliases":["CVE-2021-0001"],
		  "database_specific":{"severity":"HIGH"},
		  "affected":[{"package":{"name":"lodash","ecosystem":"npm"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.7"}]}]}]}`))
	})
	mux.HandleFunc("/v1/vulns/GHSA-last-0002", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"GHSA-last-0002","aliases":["CVE-2022-0002"],
		  "database_specific":{"severity":"HIGH"},
		  "affected":[{"package":{"name":"lodash","ecosystem":"npm"},
		    "ranges":[{"type":"SEMVER","events":[{"introduced":"0.2.0"},{"last_affected":"0.6"}]}]}]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old := scaCachePath
	scaCachePath = func() string { return t.TempDir() + "/sca_cache.json" }
	t.Cleanup(func() { scaCachePath = old })
	return srv
}

// TestScaRecommendationUsesLastAffected 无 fixed 但有 last_affected 时，推荐版本必须 >0.6。
func TestScaRecommendationUsesLastAffected(t *testing.T) {
	srv := scaLastAffectedTestServer(t)
	dir := t.TempDir()
	writeEngineFile(t, dir, "package-lock.json", `{"lockfileVersion":2,"packages":{"":{"name":"app"},"node_modules/lodash":{"version":"0.5.0"}}}`)
	s := &Session{}
	s.Task.AuditEnabled = true
	s.Task.AuditPackageDirs = []string{dir}
	s.Config.Agent.AuditScaEnabled = true
	s.Config.Agent.AuditScaApiBase = srv.URL

	fid := 0
	fs := scaFindingsForSession(s, &fid)
	if len(fs) != 1 {
		t.Fatalf("应聚合为 1 条发现，实际 %d: %+v", len(fs), fs)
	}
	f := fs[0]
	if !strings.Contains(f.RuleName, "推荐 >0.6") {
		t.Errorf("推荐版本应高于 last_affected 0.6，实际 %q", f.RuleName)
	}
	if !strings.Contains(f.FixAdvice, "高于 0.6") {
		t.Errorf("修复建议应说明升级到高于 0.6，实际 %q", f.FixAdvice)
	}
	if !strings.Contains(f.MatchText, "推荐版本：> 0.6") {
		t.Errorf("命中文本应带推荐版本 >0.6，实际 %q", f.MatchText)
	}
	for _, want := range []string{"受影响至 0.6", "推荐版本：> 0.6", "部分漏洞未给出 fixed 版本"} {
		if !strings.Contains(f.AiNote, want) {
			t.Errorf("注记缺少 %q，实际 %q", want, f.AiNote)
		}
	}
}
