package sca

// osvlocal_test.go —— 本地离线库版本匹配与 RawResolver 的单测（2026-10-24）
//
// 覆盖三块：
//  1. compareVersions 宽松点分数字比较（边界：v 前缀 / 后缀 / 段数不齐 / 非数字）；
//  2. versionAffected OSV affected 区间与精确版本列表匹配（introduced/fixed/last_affected）；
//  3. NewRawResolver 经 Scan 全链路：离线命中直接产出、库未命中在线兜底、
//     resolver 整体失败回退在线（内网兜底语义的三条分支）。

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"v1.2.3", "1.2.3", 0},       // v 前缀等价
		{"1.2.4", "1.2.3", 1},        // 数字比较而非字典序（4>3 且 10>9）
		{"1.10.0", "1.9.0", 1},       // 字典序会错判，数字段正确
		{"1.2", "1.2.0", 0},          // 段数不齐补 0
		{"1.2.3", "1.2.3-beta", 1},   // 无后缀 > 有后缀
		{"1.2.3-alpha", "1.2.3-beta", -1},
		{"0", "0.0.1", -1},
		{"3.7.0", "3.7.0", 0},
	}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// vulnFromJSON 构造 osvVuln 的测试辅助
func vulnFromJSON(t *testing.T, s string) *osvVuln {
	t.Helper()
	var v osvVuln
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("vuln JSON 解析失败: %v", err)
	}
	return &v
}

func TestVersionAffected(t *testing.T) {
	v := vulnFromJSON(t, `{
		"id":"GHSA-test-1",
		"affected":[
			{"package":{"name":"github.com/gin-gonic/gin","ecosystem":"Go"},
			 "ranges":[{"type":"SEMVER","events":[{"introduced":"3.7.0"},{"fixed":"4.17.19"}]}]},
			{"package":{"name":"left-pad","ecosystem":"npm"},
			 "versions":["1.3.0","1.3.1"]},
			{"package":{"name":"pkg-c","ecosystem":"npm"},
			 "ranges":[{"type":"GIT","events":[{"introduced":"0"}]}]}
		]
	}`)
	cases := []struct {
		comp Component
		want bool
	}{
		{Component{Ecosystem: "Go", Name: "github.com/gin-gonic/gin", Version: "v1.9.0"}, false}, // 区间前（<3.7.0 不受影响）
		{Component{Ecosystem: "Go", Name: "github.com/gin-gonic/gin", Version: "v1.9.0"}, false},
		{Component{Ecosystem: "Go", Name: "github.com/gin-gonic/gin", Version: "v3.7.0"}, true},  // 区间起点（含）
		{Component{Ecosystem: "Go", Name: "github.com/gin-gonic/gin", Version: "v4.17.18"}, true}, // fixed 前
		{Component{Ecosystem: "Go", Name: "github.com/gin-gonic/gin", Version: "v4.17.19"}, false}, // fixed 版本已修复
		{Component{Ecosystem: "npm", Name: "left-pad", Version: "1.3.1"}, true},  // 精确列表命中
		{Component{Ecosystem: "npm", Name: "left-pad", Version: "1.4.0"}, false}, // 精确列表未列
		{Component{Ecosystem: "npm", Name: "pkg-c", Version: "1.0.0"}, false},    // GIT 区间不判断（不猜）
		{Component{Ecosystem: "Go", Name: "other/pkg", Version: "1.0.0"}, false}, // 非同包
	}
	for i, c := range cases {
		if got := versionAffected(v, c.comp); got != c.want {
			t.Errorf("case %d versionAffected(%s@%s) = %v, want %v",
				i, c.comp.Name, c.comp.Version, got, c.want)
		}
	}
}

func TestVersionInEvents(t *testing.T) {
	// last_affected 含端点；多段区间（重新引入）
	v := vulnFromJSON(t, `{
		"id":"X",
		"affected":[{"package":{"name":"m","ecosystem":"Go"},
			"ranges":[{"type":"SEMVER","events":[
				{"introduced":"1.0.0"},{"fixed":"1.2.0"},
				{"introduced":"2.0.0"},{"last_affected":"2.3.5"}
			]}]}]
	}`)
	comp := Component{Ecosystem: "Go", Name: "m"}
	for ver, want := range map[string]bool{
		"0.9.0": false, "1.0.0": true, "1.1.9": true, "1.2.0": false,
		"1.9.0": false, "2.0.0": true, "2.3.5": true, "2.3.6": false, "3.0.0": false,
	} {
		c := comp
		c.Version = ver
		if got := versionAffected(v, c); got != want {
			t.Errorf("versionAffected(%s) = %v, want %v", ver, got, want)
		}
	}
}

// TestScanResolverPaths Scan 的三条 Resolver 分支（离线命中 / 部分未命中在线兜底 / 整体失败回退）
func TestScanResolverPaths(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n\nrequire github.com/unknown/pkg v1.0.0\n")

	offlineDetail := `{"id":"GO-offline-1","summary":"offline hit","database_specific":{"severity":"HIGH"},
		"affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
			"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.7"}]}]}]}`
	onlineDetail := `{"id":"GO-online-1","summary":"online hit","database_specific":{"severity":"MEDIUM"},
		"affected":[{"package":{"name":"github.com/unknown/pkg","ecosystem":"Go"},
			"ranges":[{"type":"SEMVER","events":[{"introduced":"0"}]}]}]}`

	f := &fakeOSV{
		hit: map[string][]string{
			"github.com/unknown/pkg@1.0.0": {"GO-online-1"}, // 只有未命中组件走在线
		},
		detail: map[string]string{"GO-online-1": onlineDetail},
	}
	srv := f.server(t)

	lookupComps := []Component(nil)
	resolver := NewRawResolver(func(_ context.Context, comps []Component) ([][]json.RawMessage, error) {
		lookupComps = comps
		out := make([][]json.RawMessage, len(comps))
		for i, c := range comps {
			if c.Name == "golang.org/x/text" {
				out[i] = []json.RawMessage{json.RawMessage(offlineDetail)}
			} // else nil = 库未命中
		}
		return out, nil
	})

	findings, st := Scan(context.Background(), []string{dir}, Options{
		Client:   &Client{BaseURL: srv.URL, HTTP: srv.Client()},
		Resolver: resolver,
	})
	if st.Err != "" {
		t.Fatalf("离线命中 + 在线兜底不应整体报错: %s", st.Err)
	}
	if st.Findings != 2 {
		t.Fatalf("应产出 2 条发现（离线 1 + 在线兜底 1），实际 %d", st.Findings)
	}
	if len(lookupComps) != 2 {
		t.Fatalf("Resolver 应收到 2 个组件（去重后），实际 %d", len(lookupComps))
	}
	foundOffline, foundOnline := false, false
	for _, fd := range findings {
		if fd.VulnId == "GO-offline-1" {
			foundOffline = true
		}
		if fd.VulnId == "GO-online-1" {
			foundOnline = true
		}
	}
	if !foundOffline || !foundOnline {
		t.Fatalf("应同时含离线与在线兜底发现（offline=%v online=%v）", foundOffline, foundOnline)
	}
}

// TestScanResolverErrorFallsBackOnline Resolver 整体失败（如控制器不可达）→ 回退纯在线
func TestScanResolverErrorFallsBackOnline(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module app\n\nrequire golang.org/x/text v0.3.6\n")

	f := &fakeOSV{
		hit:    map[string][]string{"golang.org/x/text@0.3.6": {"GO-online-2"}},
		detail: map[string]string{"GO-online-2": onlineShapeForTest},
	}
	srv := f.server(t)

	resolver := NewRawResolver(func(_ context.Context, _ []Component) ([][]json.RawMessage, error) {
		return nil, context.DeadlineExceeded
	})
	findings, st := Scan(context.Background(), []string{dir}, Options{
		Client:   &Client{BaseURL: srv.URL, HTTP: srv.Client()},
		Resolver: resolver,
	})
	if st.Err != "" {
		t.Fatalf("回退在线不应报错: %s", st.Err)
	}
	if len(findings) != 1 {
		t.Fatalf("回退在线应产出 1 条发现，实际 %d", len(findings))
	}
}

const onlineShapeForTest = `{"id":"GO-online-2","summary":"x","database_specific":{"severity":"LOW"},
	"affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
		"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.7"}]}]}]}`

// TestVersionAffectedDoesNotReportUnaffected 守卫：离线库"组件名命中但版本不受影响"不产出
// （版本过滤是离线链路防误报的核心——索引只按组件名组织）
func TestVersionAffectedDoesNotReportUnaffected(t *testing.T) {
	v := vulnFromJSON(t, `{"id":"GO-safe-1","summary":"affects only <0.3.4","database_specific":{"severity":"HIGH"},
		"affected":[{"package":{"name":"golang.org/x/text","ecosystem":"Go"},
			"ranges":[{"type":"SEMVER","events":[{"introduced":"0"},{"fixed":"0.3.4"}]}]}]}`)
	// x/text v0.3.6 高于修复版本 0.3.4：库里能查到该漏洞，但不得视为受影响
	comp := Component{Ecosystem: "Go", Name: "golang.org/x/text", Version: "v0.3.6"}
	if versionAffected(v, comp) {
		t.Fatalf("已修复版本不应命中离线库漏洞（防误报守卫被破坏）")
	}
	affected := comp
	affected.Version = "v0.3.3"
	if !versionAffected(v, affected) {
		t.Fatalf("受影响版本应命中")
	}
}
