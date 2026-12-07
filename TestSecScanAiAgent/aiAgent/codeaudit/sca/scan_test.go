package sca

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestScanEndToEnd 清单 → 组件 → OSV → 发现 全链路（假服务，不联网）
func TestScanEndToEnd(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	writeFile(t, dir, "web/package-lock.json",
		`{"lockfileVersion":3,"packages":{"node_modules/express":{"version":"4.17.1"},"node_modules/safe-pkg":{"version":"1.0.0"}}}`)
	// 同一组件出现在两个清单里 → 只查一次（去重按 生态|名|版本）
	writeFile(t, dir, "sub/go.mod", "module sub\n\nrequire golang.org/x/text v0.3.6\n")

	f := &fakeOSV{
		hit: map[string][]string{
			"golang.org/x/text@0.3.6": {"GHSA-69ch-w2m2-3vjp"},
			"express@4.17.1":          {"GHSA-express-1", "GHSA-express-2"},
		},
		detail: map[string]string{
			"GHSA-69ch-w2m2-3vjp": realShapeVuln,
			"GHSA-express-1":      `{"id":"GHSA-express-1","summary":"e1","database_specific":{"severity":"MODERATE","cwe_ids":["CWE-1333"]}}`,
			"GHSA-express-2":      `{"id":"GHSA-express-2","summary":"e2","database_specific":{"severity":"CRITICAL"}}`,
		},
	}
	srv := f.server(t)

	findings, st := Scan(context.Background(), []string{dir}, Options{
		Client: &Client{BaseURL: srv.URL, HTTP: srv.Client()},
	})
	if st.Err != "" {
		t.Fatalf("不应报错: %s", st.Err)
	}
	if st.Manifests != 3 {
		t.Errorf("清单数应为 3（go.mod ×2 + package-lock.json），实际 %d", st.Manifests)
	}
	if st.Components != 3 {
		t.Errorf("去重后组件应为 3（x/text + express + safe-pkg），实际 %d", st.Components)
	}
	if st.Vulns != 3 || st.Findings != 3 {
		t.Errorf("应 3 个漏洞 / 3 条发现，实际 %d / %d", st.Vulns, st.Findings)
	}
	if st.WithVulns != 2 {
		t.Errorf("命中的组件应为 2 个（x/text 与 express），实际 %d", st.WithVulns)
	}
	// 排序：CRITICAL(4) → HIGH(3) → MODERATE(2)
	wantOrder := []string{"GHSA-express-2", "GHSA-69ch-w2m2-3vjp", "GHSA-express-1"}
	for i, w := range wantOrder {
		if findings[i].VulnId != w {
			t.Errorf("第 %d 条应为 %s，实际 %s（完整顺序 %v）", i, w, findings[i].VulnId, ids(findings))
		}
	}
	// 组件归属与清单定位
	for _, fd := range findings {
		if fd.Component.Ecosystem == "" || fd.Component.Version == "" {
			t.Errorf("发现应带生态与精确版本: %+v", fd.Component)
		}
		if fd.Component.Manifest == "" {
			t.Errorf("发现应带清单路径: %+v", fd.Component)
		}
	}
}

func ids(fs []Finding) []string {
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.VulnId)
	}
	return out
}

// TestScanCapsAndFilters 生态白名单与组件上限
func TestScanCapsAndFilters(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire (\n\texample.com/a v1.0.0\n\texample.com/b v1.0.0\n)\n")
	writeFile(t, dir, "web/package-lock.json",
		`{"lockfileVersion":3,"packages":{"node_modules/p":{"version":"1.0.0"}}}`)

	f := &fakeOSV{hit: map[string][]string{}}
	srv := f.server(t)

	// ① 只允许 npm → Go 组件被过滤
	_, st := Scan(context.Background(), []string{dir}, Options{
		Client:            &Client{BaseURL: srv.URL, HTTP: srv.Client()},
		AllowedEcosystems: []string{"npm"},
	})
	if st.Components != 1 {
		t.Errorf("生态白名单应只留 npm 组件，实际 %d", st.Components)
	}
	if st.Filtered != 2 {
		t.Errorf("应记录 2 个被过滤组件，实际 %d", st.Filtered)
	}

	// ② 组件上限 1 → 只分析 1 个，其余计入 Filtered
	_, st2 := Scan(context.Background(), []string{dir}, Options{
		Client:        &Client{BaseURL: srv.URL, HTTP: srv.Client()},
		MaxComponents: 1,
	})
	if st2.Components != 1 || st2.Filtered != 2 {
		t.Errorf("组件上限应生效：Components=%d Filtered=%d", st2.Components, st2.Filtered)
	}
}

// TestScanNoManifest 无清单 → 无发现且不报错（不能因为"没有依赖"就打扰主流程）
func TestScanNoManifest(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "main.go", "package main\n")
	findings, st := Scan(context.Background(), []string{dir}, Options{})
	if len(findings) != 0 || st.Err != "" || st.Manifests != 0 {
		t.Errorf("无清单应静默返回：%+v %v", st, findings)
	}
}

// TestScanQueryFailureDegrades 漏洞库查询失败 → 记录原因、不产出发现、不 panic
func TestScanQueryFailureDegrades(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")
	f := &fakeOSV{failBatch: true}
	srv := f.server(t)

	findings, st := Scan(context.Background(), []string{dir}, Options{
		Client: &Client{BaseURL: srv.URL, HTTP: srv.Client()},
	})
	if len(findings) != 0 {
		t.Errorf("查询失败时不应产出发现（不能凭猜测报漏洞）: %+v", findings)
	}
	if st.Err == "" {
		t.Error("应把失败原因写入 Stats.Err 供日志/GUI 说明")
	}
	if st.Components != 1 {
		t.Errorf("组件解析仍应完成，实际 %d", st.Components)
	}
}

// TestScanDetailFailureSkipsItem 详情抓取失败 → 跳过该条，其余照常产出
func TestScanDetailFailureSkipsItem(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire (\n\texample.com/ok v1.0.0\n\texample.com/bad v1.0.0\n)\n")
	f := &fakeOSV{
		hit: map[string][]string{
			"example.com/ok@1.0.0":  {"GHSA-ok"},
			"example.com/bad@1.0.0": {"GHSA-missing"}, // 详情服务不提供 → 404
		},
		detail: map[string]string{"GHSA-ok": `{"id":"GHSA-ok","summary":"ok","database_specific":{"severity":"HIGH"}}`},
	}
	srv := f.server(t)

	findings, st := Scan(context.Background(), []string{dir}, Options{
		Client: &Client{BaseURL: srv.URL, HTTP: srv.Client()},
	})
	if len(findings) != 1 || findings[0].VulnId != "GHSA-ok" {
		t.Errorf("只应产出详情可取的发现: %v", ids(findings))
	}
	if st.DetailFails != 1 {
		t.Errorf("应记录 1 条详情失败，实际 %d", st.DetailFails)
	}
}
