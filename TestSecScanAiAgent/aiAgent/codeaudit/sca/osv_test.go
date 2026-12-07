package sca

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeOSV 假 OSV 服务：querybatch 按 "name@version" 命中表返回漏洞 ID；
// getVuln 提供详情 JSON（按 ID）。
type fakeOSV struct {
	hit        map[string][]string // name@version → []osvID
	detail     map[string]string   // osvID → 详情 JSON
	batches    int32
	detailsHit int32
	failBatch  bool
}

func (f *fakeOSV) server(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/querybatch", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.batches, 1)
		if f.failBatch {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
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
		type result struct {
			Vulns []vulnRef `json:"vulns"`
		}
		out := struct {
			Results []result `json:"results"`
		}{}
		for _, q := range req.Queries {
			key := q.Package.Name + "@" + q.Version
			res := result{Vulns: []vulnRef{}}
			for _, id := range f.hit[key] {
				res.Vulns = append(res.Vulns, vulnRef{ID: id})
			}
			out.Results = append(out.Results, res)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("/v1/vulns/", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&f.detailsHit, 1)
		id := strings.TrimPrefix(r.URL.Path, "/v1/vulns/")
		body, ok := f.detail[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// 一条贴近真实 OSV 的详情（字段取自 api.osv.dev 实测：severity 为 CVSS 向量、评级在 database_specific）
const realShapeVuln = `{
  "id":"GHSA-69ch-w2m2-3vjp",
  "summary":"golang.org/x/text/language Denial of service",
  "details":"A vulnerability in ...",
  "aliases":["CVE-2022-32149","GO-2022-1059"],
  "severity":[{"type":"CVSS_V3","score":"CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H"}],
  "database_specific":{"cwe_ids":["CWE-772"],"severity":"HIGH"},
  "affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
    "ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.8"}]}],
    "database_specific":{"source":"https://github.com/github/advisory-database"}}],
  "references":[{"type":"ADVISORY","url":"https://example.test/advisory"},{"type":"WEB","url":"https://example.test/2"}]
}`

func TestQueryComponentsAndDetail(t *testing.T) {
	f := &fakeOSV{
		hit:    map[string][]string{"golang.org/x/text@0.3.6": {"GHSA-69ch-w2m2-3vjp"}},
		detail: map[string]string{"GHSA-69ch-w2m2-3vjp": realShapeVuln},
	}
	srv := f.server(t)
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}

	comps := []Component{
		{Ecosystem: "Go", Name: "golang.org/x/text", Version: "0.3.6"},
		{Ecosystem: "npm", Name: "express", Version: "4.17.1"},
	}
	ids, err := c.QueryComponents(context.Background(), comps)
	if err != nil {
		t.Fatalf("QueryComponents 失败: %v", err)
	}
	if len(ids) != 2 || len(ids[0]) != 1 || len(ids[1]) != 0 {
		t.Fatalf("ID 应与入参同序且无漏洞为空切片: %v", ids)
	}

	v, ok := c.VulnDetail(context.Background(), "GHSA-69ch-w2m2-3vjp")
	if !ok {
		t.Fatal("详情应能取到")
	}
	fd := toFinding(comps[0], v)
	if fd.DisplayId() != "CVE-2022-32149" {
		t.Errorf("应优先用 CVE 别名展示: %s", fd.DisplayId())
	}
	if fd.VulnId != "GHSA-69ch-w2m2-3vjp" || len(fd.Aliases) != 2 {
		t.Errorf("主 ID 与别名解析错误: %+v", fd)
	}
	if fd.Severity.Label != "HIGH" {
		t.Errorf("评级应取 database_specific.severity: %+v", fd.Severity)
	}
	if rank, ok := fd.Severity.Rank(); !ok || rank != 3 {
		t.Errorf("HIGH 应映射为等级 3，实际 %d/%v", rank, ok)
	}
	if len(fd.CweIds) != 1 || fd.CweIds[0] != "CWE-772" {
		t.Errorf("CWE 应解析出 CWE-772: %v", fd.CweIds)
	}
	if fd.Fixed != "0.3.8" {
		t.Errorf("修复版本应取 ranges.events.fixed: %q", fd.Fixed)
	}
	if len(fd.Refs) == 0 {
		t.Errorf("参考链接应带出: %v", fd.Refs)
	}
}

func TestQueryComponentsBatching(t *testing.T) {
	f := &fakeOSV{hit: map[string][]string{}}
	srv := f.server(t)
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client()}

	comps := make([]Component, 0, 250)
	for i := 0; i < 250; i++ {
		comps = append(comps, Component{Ecosystem: "npm", Name: fmt.Sprintf("pkg%d", i), Version: "1.0.0"})
	}
	if _, err := c.QueryComponents(context.Background(), comps); err != nil {
		t.Fatalf("批量查询失败: %v", err)
	}
	if got := atomic.LoadInt32(&f.batches); got != 3 { // 100 + 100 + 50
		t.Errorf("250 个组件应分 3 批，实际 %d 批", got)
	}
}

func TestVulnDetailFailureAndCache(t *testing.T) {
	f := &fakeOSV{
		hit:    map[string][]string{"a@1.0.0": {"GHSA-x"}},
		detail: map[string]string{"GHSA-x": `{"id":"GHSA-x","summary":"s"}`},
	}
	srv := f.server(t)
	cache := t.TempDir() + "/sca_cache.json"
	c := &Client{BaseURL: srv.URL, HTTP: srv.Client(), Cache: cache}

	if _, ok := c.VulnDetail(context.Background(), "not-exist"); ok {
		t.Error("404 详情应返回 ok=false（跳过该条而非报错）")
	}
	if _, ok := c.VulnDetail(context.Background(), "GHSA-x"); !ok {
		t.Fatal("首次详情应取到")
	}
	first := atomic.LoadInt32(&f.detailsHit)

	// 缓存后：服务端已关闭仍可命中，且不再新增请求
	srv.Close()
	if _, ok := c.VulnDetail(context.Background(), "GHSA-x"); !ok {
		t.Error("第二次应命中本地缓存（服务端已关闭）")
	}
	if atomic.LoadInt32(&f.detailsHit) != first {
		t.Error("命中缓存时不应再请求服务端")
	}
	// 缓存文件确实落盘且可被新客户端复用
	c2 := &Client{BaseURL: "http://127.0.0.1:1", HTTP: &http.Client{Timeout: time.Second}, Cache: cache}
	if _, ok := c2.VulnDetail(context.Background(), "GHSA-x"); !ok {
		t.Error("新客户端应从缓存文件读回详情")
	}
}

func TestSeverityRankFallbacks(t *testing.T) {
	cases := []struct {
		sev   Severity
		rank  int
		known bool
	}{
		{Severity{Label: "CRITICAL"}, 4, true},
		{Severity{Label: "high"}, 3, true},
		{Severity{Label: "MODERATE"}, 2, true},
		{Severity{Label: "LOW"}, 1, true},
		{Severity{Cvss: 9.8}, 4, true},
		{Severity{Cvss: 7.5}, 3, true},
		{Severity{Cvss: 5.0}, 2, true},
		{Severity{Cvss: 2.0}, 1, true},
		{Severity{}, 2, false}, // 未评级 → 中性默认，调用方需注明
	}
	for _, c := range cases {
		rank, known := c.sev.Rank()
		if rank != c.rank || known != c.known {
			t.Errorf("%+v → (%d,%v)，期望 (%d,%v)", c.sev, rank, known, c.rank, c.known)
		}
	}
}

func TestClipString(t *testing.T) {
	if got := clipString("  abc  ", 10); got != "abc" {
		t.Errorf("应去空白，实际 %q", got)
	}
	if got := clipString("abcdefghij", 4); got != "abcd…" {
		t.Errorf("应截断并加省略号，实际 %q", got)
	}
}
