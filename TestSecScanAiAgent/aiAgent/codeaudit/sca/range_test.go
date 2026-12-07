package sca

// range_test.go —— 版本区间清单（下界推导）测试（2026-09-14）
//
// 覆盖：下界推导的各种生态写法、非版本声明一律跳过、四类区间清单解析、
// 以及 scan 层"精确项吸收区间候选"的规则。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLowerBound(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		// 精确
		{"1.2.3", "1.2.3", true},
		{"=1.2.3", "1.2.3", true},
		{"v1.2.3", "1.2.3", true},
		// npm
		{"^1.2.3", "1.2.3", true},
		{"~1.2.3", "1.2.3", true},
		{"~1.2", "1.2.0", true},
		{"~1", "1.0.0", true},
		{">=1.2.3", "1.2.3", true},
		{">1.2.3", "1.2.3", true},
		{"1.2.x", "1.2.0", true},
		{"1.x", "1.0.0", true},
		{"1.2.*", "1.2.0", true},
		{"1.2.3 - 2.0.0", "1.2.3", true},
		// Python / Ruby
		{"~=1.4.2", "1.4.2", true},
		{"~> 1.2", "1.2.0", true},
		{">= 3.0", "3.0.0", true},
		// Maven 区间与 Gradle 通配
		{"[1.0,2.0)", "1.0.0", true},
		{"[1.5,)", "1.5.0", true},
		{"1.2.3+", "1.2.3", true},
		{"1.2.+", "1.2.0", true},
		// 预发布/构建后缀只取数字核心
		{"^1.2.3-beta.1", "1.2.3", true},
		{"1.2.3.RELEASE", "1.2.3", true},
		// 无版本语义 → 必须跳过（不是漏报：这些声明本来就没有可比对的版本）
		{"", "", false},
		{"*", "", false},
		{"latest", "", false},
		{"^", "", false},
		{"file:../local", "", false},
		{"workspace:*", "", false},
		{"git+https://github.com/a/b.git", "", false},
		{"https://example.com/a.tgz", "", false},
		{"npm:other-pkg@1.0.0", "", false},
		{"(?i)1.0", "", false},
		{"(,2.0]", "", false}, // 只有上界，无法定下界
	}
	for _, c := range cases {
		got, ok := LowerBound(c.in)
		if ok != c.ok || (c.ok && got != c.want) {
			t.Errorf("LowerBound(%q) = (%q, %v)，期望 (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParsePackageJSONRange(t *testing.T) {
	src := `{
  "name": "app",
  "dependencies": {
    "lodash": "^4.17.11",
    "express": "4.16.0",
    "local-lib": "file:../local",
    "wild": "*"
  },
  "devDependencies": { "jest": "~26.0.0" }
}`
	got := compKeys(ParseManifest("package.json", []byte(src)))
	if !got["npm|lodash|4.17.11|range"] {
		t.Errorf("^4.17.11 应产出区间候选（下界 4.17.11）: %v", got)
	}
	if !got["npm|jest|26.0.0|range"] {
		t.Errorf("devDependencies 的 ~26.0.0 应产出区间候选: %v", got)
	}
	// 精确写法不带 range 标记（可信度不同，必须区分去重键）
	if !got["npm|express|4.16.0"] {
		t.Errorf("精确版本不应带 range 标记: %v", got)
	}
	if got["npm|local-lib|0.0.0|range"] || got["npm|wild|0.0.0|range"] {
		t.Errorf("file:/通配声明不应产出候选: %v", got)
	}
	// 行号应能定位到声明所在行（package.json 是 JSON，按文本首现行）
	for _, c := range ParseManifest("package.json", []byte(src)) {
		if c.Name == "lodash" && c.Line != 4 {
			t.Errorf("lodash 行号应为 4，实际 %d", c.Line)
		}
	}
}

func TestParseComposerJSONRange(t *testing.T) {
	src := `{"require":{"php":">=7.4","monolog/monolog":"^2.0","ext-json":"*"},"require-dev":{"phpunit/phpunit":"~9.0"}}`
	got := compKeys(ParseManifest("composer.json", []byte(src)))
	if !got["Packagist|monolog/monolog|2.0.0|range"] || !got["Packagist|phpunit/phpunit|9.0.0|range"] {
		t.Errorf("composer.json 依赖未解析: %v", got)
	}
	if got["Packagist|php|7.4.0|range"] || got["Packagist|ext-json|0.0.0|range"] {
		t.Errorf("平台包(php/ext-*)不应产出候选: %v", got)
	}
}

func TestParseGemfileAndGradleRange(t *testing.T) {
	got := compKeys(ParseManifest("Gemfile", []byte("source 'https://rubygems.org'\ngem 'rails', '~> 6.0'\ngem 'rack' # 无版本\n")))
	if !got["RubyGems|rails|6.0.0|range"] {
		t.Errorf("Gemfile 应产出 rails 区间候选: %v", got)
	}
	if len(got) != 1 {
		t.Errorf("无版本声明的 gem 不应产出候选: %v", got)
	}

	gradle := "dependencies {\n  implementation 'com.google.guava:guava:30.1-jre'\n  implementation \"org.apache.logging.log4j:log4j-core:2.14.1\"\n}"
	got2 := compKeys(ParseManifest("build.gradle", []byte(gradle)))
	if !got2["Maven|org.apache.logging.log4j:log4j-core|2.14.1"] {
		t.Errorf("build.gradle 依赖未解析: %v", got2)
	}
	if !got2["Maven|com.google.guava:guava|30.1-jre"] {
		t.Errorf("精确写法应原样保留（不补零、不降级为区间候选）: %v", got2)
	}
}

func TestParseRequirementsRange(t *testing.T) {
	src := "requests==2.25.0\nflask>=1.1.2\nurllib3~=1.26.5\ndjango>3.0\n-e .\n# 注释\n"
	got := compKeys(ParseManifest("requirements.txt", []byte(src)))
	if !got["PyPI|requests|2.25.0"] {
		t.Errorf("== 精确应保持不带 range: %v", got)
	}
	if !got["PyPI|flask|1.1.2|range"] || !got["PyPI|urllib3|1.26.5|range"] || !got["PyPI|django|3.0.0|range"] {
		t.Errorf(">= / ~= / > 应产出区间候选: %v", got)
	}
}

// 端到端：锁文件在场时，package.json 的同名区间候选必须被吸收（只剩精确项）
func TestScanExactAbsorbsRange(t *testing.T) {
	fake := &fakeOSV{hit: map[string][]string{}}
	srv := fake.server(t)
	defer srv.Close()

	dir := t.TempDir()
	writeFile(t, dir, "package-lock.json", `{"lockfileVersion":3,"packages":{"":{"name":"app"},"node_modules/lodash":{"version":"4.17.20"}}}`)
	writeFile(t, dir, "package.json", `{"dependencies":{"lodash":"^4.17.11","other":"^1.0.0"}}`)

	cfg := Options{ApiBase: srv.URL, Client: NewClient(srv.URL, "", 5*time.Second, "")}
	_, st := Scan(context.Background(), []string{dir}, cfg)
	if st.RangeAbsorbed != 1 {
		t.Errorf("lodash 的区间候选应被精确项吸收，实际吸收 %d", st.RangeAbsorbed)
	}
	if st.RangeDerived != 1 {
		t.Errorf("other 无精确来源，应保留 1 个区间候选，实际 %d", st.RangeDerived)
	}
}

// 端到端：区间候选命中漏洞库时，产出的 Finding 必须带 RangeDerived 与原始区间声明
func TestScanRangeDerivedFindingMarked(t *testing.T) {
	fake := &fakeOSV{
		hit:    map[string][]string{"lodash@4.17.11": {"GHSA-range-1"}},
		detail: map[string]string{"GHSA-range-1": `{"id":"GHSA-range-1","summary":"s","database_specific":{"severity":"HIGH"}}`},
	}
	srv := fake.server(t)
	defer srv.Close()

	dir := t.TempDir()
	writeFile(t, dir, "package.json", `{"dependencies":{"lodash":"^4.17.11"}}`)

	fs, st := Scan(context.Background(), []string{dir}, Options{Client: NewClient(srv.URL, "", 5*time.Second, "")})
	if st.RangeDerived != 1 || len(fs) != 1 {
		t.Fatalf("应产出 1 条区间候选发现，实际 st=%+v fs=%d", st, len(fs))
	}
	if !fs[0].Component.RangeDerived || fs[0].Component.VersionRange != "^4.17.11" {
		t.Errorf("发现应标记 RangeDerived 并保留原始区间：%+v", fs[0].Component)
	}
	if fs[0].Component.Version != "4.17.11" {
		t.Errorf("查询版本应为区间下界 4.17.11，实际 %s", fs[0].Component.Version)
	}
}

// fakeOSV/hit 支持按 "name@version" 命中：确认区间候选是按**下界版本**查询的
func TestRangeDerivedQueriesLowerBound(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/querybatch") {
			var req struct {
				Queries []struct {
					Package struct {
						Name string `json:"name"`
					} `json:"package"`
					Version string `json:"version"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			for _, q := range req.Queries {
				seen = append(seen, q.Package.Name+"@"+q.Version)
			}
			_, _ = w.Write([]byte(`{"results":[{}]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	writeFile(t, dir, "package.json", `{"dependencies":{"lodash":"^4.17.11","express":"~4.16"}}`)
	if _, st := Scan(context.Background(), []string{dir}, Options{Client: NewClient(srv.URL, "", 5*time.Second, "")}); st.Components != 2 {
		t.Fatalf("应有 2 个组件，实际 %d", st.Components)
	}
	joined := strings.Join(seen, ",")
	if !strings.Contains(joined, "lodash@4.17.11") || !strings.Contains(joined, "express@4.16.0") {
		t.Errorf("应按区间下界查询（补零到三段），实际查询: %s", joined)
	}
}
