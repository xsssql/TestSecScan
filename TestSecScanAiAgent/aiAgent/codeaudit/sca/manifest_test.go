package sca

import (
	"os"
	"path/filepath"
	"testing"
)

func compKeys(cs []Component) map[string]bool {
	m := map[string]bool{}
	for _, c := range cs {
		// 用 Component.Key()：区间推导项带 `|range` 后缀，测试需要能区分两种来源
		// （精确项与区间项的 Key 不同是刻意的，见 component.go 的说明）。
		m[c.Key()] = true
	}
	return m
}

func TestParseGoMod(t *testing.T) {
	src := `module example.com/app

go 1.21

require (
	github.com/gin-gonic/gin v1.9.0
	github.com/golang-jwt/jwt v3.2.2+incompatible // indirect
	github.com/local/pseudo v0.0.0-00010101000000-000000000000
)

require golang.org/x/text v0.14.0

replace github.com/foo/bar => ./local/bar
`
	got := compKeys(ParseManifest("go.mod", []byte(src)))
	want := []string{
		"Go|github.com/gin-gonic/gin|1.9.0",
		"Go|github.com/golang-jwt/jwt|3.2.2",
		"Go|golang.org/x/text|0.14.0",
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("缺少组件 %s（实际 %v）", w, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("组件数应为 %d，实际 %d: %v", len(want), len(got), got)
	}
	// 本地 replace 占位版本不得入库
	for k := range got {
		if k == "Go|github.com/local/pseudo|0.0.0-00010101000000-000000000000" {
			t.Error("本地 replace 占位版本不应入库")
		}
	}
}

func TestParsePackageLockV3AndV1(t *testing.T) {
	v3 := `{"lockfileVersion":3,"packages":{
	  "":{"name":"app","version":"1.0.0"},
	  "node_modules/express":{"version":"4.17.1"},
	  "node_modules/a/node_modules/deep":{"version":"2.0.0"},
	  "node_modules/linked":{"link":true}
	}}`
	got := compKeys(ParseManifest("package-lock.json", []byte(v3)))
	if !got["npm|express|4.17.1"] {
		t.Errorf("v3 顶层包未解析: %v", got)
	}
	if !got["npm|deep|2.0.0"] {
		t.Errorf("v3 嵌套包名应取最后一段 node_modules/: %v", got)
	}
	if len(got) != 2 {
		t.Errorf("v3 应 2 个组件（根与 link 不算），实际 %d: %v", len(got), got)
	}

	v1 := `{"lockfileVersion":1,"dependencies":{
	  "express":{"version":"4.17.1","dependencies":{"accepts":{"version":"1.3.8"}}}
	}}`
	gotV1 := compKeys(ParseManifest("package-lock.json", []byte(v1)))
	if !gotV1["npm|express|4.17.1"] || !gotV1["npm|accepts|1.3.8"] {
		t.Errorf("v1 递归依赖未解析: %v", gotV1)
	}
}

func TestParseComposerLock(t *testing.T) {
	src := `{"packages":[
	  {"name":"Monolog/Monolog","version":"2.3.5"},
	  {"name":"phpunit/phpunit","version":"dev-main"}
	],"packages-dev":[{"name":"symfony/console","version":"v5.4.0"}]}`
	got := compKeys(ParseManifest("composer.lock", []byte(src)))
	if !got["Packagist|monolog/monolog|2.3.5"] {
		t.Errorf("应解析正式版本（包名小写、去 v 前缀）: %v", got)
	}
	if !got["Packagist|symfony/console|5.4.0"] {
		t.Errorf("packages-dev 也应解析: %v", got)
	}
	if len(got) != 2 {
		t.Errorf("dev-main 非发布版本不应入库，实际 %d: %v", len(got), got)
	}
}

func TestParseRequirementsTxt(t *testing.T) {
	src := `# 注释
-r base.txt
flask==2.0.1
requests[security]==2.25.1
django>=3.2
numpy~=1.21
noversion
httpx==0.23.0  # 行尾注释
`
	cs := ParseManifest("requirements.txt", []byte(src))
	got := compKeys(cs)
	for _, w := range []string{"PyPI|flask|2.0.1", "PyPI|requests|2.25.1", "PyPI|httpx|0.23.0"} {
		if !got[w] {
			t.Errorf("缺少 %s: %v", w, got)
		}
	}
	// 2026-09-14 起 `>=`/`~=` 也纳入（下界候选，带 |range 标记）：无锁文件的工程此前
	// 整个依赖维度空白，现给低置信线索 + 标注"需人工确认"（见 range.go）。
	for _, w := range []string{"PyPI|django|3.2.0|range", "PyPI|numpy|1.21.0|range"} {
		if !got[w] {
			t.Errorf("区间写法应产出下界候选 %s: %v", w, got)
		}
	}
	if len(cs) != 5 {
		t.Errorf("== 精确 3 条 + 区间候选 2 条，应 5 条，实际 %d: %v", len(cs), got)
	}
	// 行号应指向清单内真实行
	for _, c := range cs {
		if c.Name == "flask" && c.Line != 3 {
			t.Errorf("flask 行号应为 3，实际 %d", c.Line)
		}
	}
}

func TestParseGemfileLock(t *testing.T) {
	src := `GEM
  remote: https://rubygems.org/
  specs:
    actioncable (7.0.4)
      actionpack (= 7.0.4)
    nokogiri (1.13.9-x86_64-linux)
    rake (13.0.6)

PLATFORMS
  x86_64-linux

DEPENDENCIES
  rails (= 7.0.4)
`
	got := compKeys(ParseManifest("Gemfile.lock", []byte(src)))
	if !got["RubyGems|actioncable|7.0.4"] {
		t.Errorf("specs 段 4 空格条目未解析: %v", got)
	}
	if !got["RubyGems|nokogiri|1.13.9"] {
		t.Errorf("平台后缀应剥离为 1.13.9: %v", got)
	}
	if got["RubyGems|actionpack|7.0.4"] || got["RubyGems|rails|7.0.4"] {
		t.Errorf("6 空格子依赖与 DEPENDENCIES 段不应计入: %v", got)
	}
	if len(got) != 3 { // actioncable / nokogiri / rake 都是 specs 段的直接依赖
		t.Errorf("应 3 个组件，实际 %d: %v", len(got), got)
	}
	if !got["RubyGems|rake|13.0.6"] {
		t.Errorf("specs 段条目应全部解析: %v", got)
	}
}

func TestParsePom(t *testing.T) {
	src := `<?xml version="1.0"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <dependencyManagement><dependencies>
    <dependency><groupId>org.managed</groupId><artifactId>only-declared</artifactId><version>9.9.9</version></dependency>
  </dependencies></dependencyManagement>
  <dependencies>
    <dependency><groupId>org.apache.logging.log4j</groupId><artifactId>log4j-core</artifactId><version>2.14.1</version></dependency>
    <dependency><groupId>org.placeholder</groupId><artifactId>from-property</artifactId><version>${x.version}</version></dependency>
  </dependencies>
  <build><plugins><plugin><groupId>org.apache.maven.plugins</groupId><artifactId>maven-surefire-plugin</artifactId><version>3.0.0</version></plugin></plugins></build>
</project>`
	got := compKeys(ParseManifest("pom.xml", []byte(src)))
	if !got["Maven|org.apache.logging.log4j:log4j-core|2.14.1"] {
		t.Errorf("普通 dependency 未解析: %v", got)
	}
	if got["Maven|org.managed:only-declared|9.9.9"] {
		t.Errorf("dependencyManagement 内的声明不应算实际依赖: %v", got)
	}
	if got["Maven|org.placeholder:from-property|${x.version}"] {
		t.Errorf("占位版本不应入库: %v", got)
	}
	if len(got) != 1 {
		t.Errorf("应 1 个组件，实际 %d: %v", len(got), got)
	}
}

func TestParseNuGet(t *testing.T) {
	cfg := `<?xml version="1.0"?><packages>
	  <package id="Newtonsoft.Json" version="13.0.1" targetFramework="net472" />
	  <package id="NoVersion" />
	</packages>`
	got := compKeys(ParseManifest("packages.config", []byte(cfg)))
	if !got["NuGet|Newtonsoft.Json|13.0.1"] || len(got) != 1 {
		t.Errorf("packages.config 解析错误: %v", got)
	}

	csproj := `<Project Sdk="Microsoft.NET.Sdk">
	  <ItemGroup>
	    <PackageReference Include="Serilog" Version="2.12.0" />
	    <PackageReference Include="ChildVersionPkg">
	      <Version>1.2.3</Version>
	    </PackageReference>
	  </ItemGroup>
	</Project>`
	got2 := compKeys(ParseManifest("App.csproj", []byte(csproj)))
	if !got2["NuGet|Serilog|2.12.0"] || !got2["NuGet|ChildVersionPkg|1.2.3"] {
		t.Errorf("csproj PackageReference 解析错误: %v", got2)
	}
}

func TestParseNuGetLock(t *testing.T) {
	src := `{"version":1,"dependencies":{"net6.0":{"Newtonsoft.Json":{"type":"Direct","resolved":"13.0.1"}}}}`
	got := compKeys(ParseManifest("packages.lock.json", []byte(src)))
	if !got["NuGet|Newtonsoft.Json|13.0.1"] {
		t.Errorf("packages.lock.json 未解析: %v", got)
	}
}

func TestIsManifestAndVersionShape(t *testing.T) {
	for _, p := range []string{"go.mod", "sub/package-lock.json", "a/b/composer.lock",
		"requirements.txt", "Gemfile.lock", "pom.xml", "packages.config", "x/y.csproj",
		// 区间类清单（2026-09-14 起受支持：产出 RangeDerived 候选，无锁文件时兜底）
		"package.json", "sub/composer.json", "Gemfile", "android/build.gradle", "build.gradle.kts"} {
		if !IsManifest(p) {
			t.Errorf("%s 应被识别为清单", p)
		}
	}
	// 非清单：源码与备份文件
	for _, p := range []string{"main.go", "index.js", "pom.xml.bak", "package.json.bak", "composer.lock.bak"} {
		if IsManifest(p) {
			t.Errorf("%s 不应被识别为清单", p)
		}
	}
	for _, v := range []string{"1.2.3", "v2.0.0", "1.0"} {
		if !looksLikeVersion(v) {
			t.Errorf("%s 应为合法版本", v)
		}
	}
	for _, v := range []string{"", "${x}", "1.*", "^1.2.3", "dev-main", ">=2.0"} {
		if looksLikeVersion(v) {
			t.Errorf("%s 不应被视为精确版本", v)
		}
	}
}

func TestDiscoverWalksAndSkips(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\nrequire example.com/a v1.0.0\n")
	write("web/package-lock.json", `{"packages":{"node_modules/left-pad":{"version":"1.3.0"}}}`)
	// 应被跳过：vendor / node_modules / .git
	write("vendor/go.mod", "module v\nrequire example.com/skip v9.9.9\n")
	write("node_modules/pkg/package-lock.json", `{"packages":{"node_modules/skip":{"version":"9.9.9"}}}`)
	write(".git/go.mod", "module g\nrequire example.com/skip2 v9.9.9\n")
	write("main.go", "package main\n")

	cs := Discover(dir)
	got := compKeys(cs)
	if !got["Go|example.com/a|1.0.0"] || !got["npm|left-pad|1.3.0"] {
		t.Errorf("应解析出两处清单组件: %v", got)
	}
	if len(cs) != 2 {
		t.Errorf("vendor/node_modules/.git 下的清单不应计入，实际 %d: %v", len(cs), got)
	}
	for _, c := range cs {
		if c.Manifest == "" {
			t.Error("Manifest 相对路径不应为空")
		}
	}
}
