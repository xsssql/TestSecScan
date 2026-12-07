package scanVuln

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

// privilegeVulnDirScan_test.go 目录扫描探测（vuln-000016）「按编号绑定目录扫描模版」护栏（2026-09-17）
//
// 背景：vuln-000016 的目录扫描模版不再写在 RequestConfigs[].AdditionalParams（那是 vuln-000004
// 的口径），而是取自「专项漏洞规则」里的 PathScanTplId **编号**——因为模版名称走语言键
// （"内置全量目录扫描模版"会随语言变化），按名称绑定切语言即失效。
//
// 该链路任何一处出错都不会报错，只会"静默不扫"或"扫错模板"，故把三件事钉住：
//   1. 规则解析：PathScanTplId 支持多值/中文逗号/非法值回落；缺省 = 内置全量模版编号；
//   2. 按编号定位模版文件（loadPathScanTemplatesById）；
//   3. vuln-000004 不因本次改造获得"未配置也扫全量字典"的新行为（回落开关只对 000016 打开）。

// cleanupTestPocDir 用例结束后清理本包目录下的测试夹具
// 防御性：只有当 scan-poc/ 下**只剩**我们自己创建的 pathScanTemplate 时才删——万一 GetDIr()
// 指向了模块根（其 poc/ 下是真实资源 cn/en/go/plugin），绝不能误删。
// 2026-09-21：夹具根目录由 poc/ 改为 scan-poc/（节点 POC 根目录加组件标识，
// 见 confType.PocRootDir 的说明），此处必须与生产代码同源，否则用例会假通过。
func cleanupTestPocDir(t *testing.T) {
	t.Helper()
	pocDir := conf.PocRootDir()
	t.Cleanup(func() {
		entries, err := os.ReadDir(pocDir)
		if err == nil && len(entries) == 1 && entries[0].Name() == "pathScanTemplate" {
			_ = os.RemoveAll(pocDir)
		}
	})
}

// TestDefaultPathScanTplIdMirroredWithController 固定编号必须与控制器的 common.DefaultPathScanTpl*
// **两侧一致**——这是"按编号绑定"的跨工程契约（控制器写文件、节点按编号找文件），
// 只改一侧不会报错，只会静默绑到别的模板/绑不上，故用源码级断言钉住。
// 找不到控制器源码（例如节点模块被单独拷出去离线测试）时跳过，不误报失败。
func TestDefaultPathScanTplIdMirroredWithController(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "TestSecController", "common", "PathScanTemplate.go"))
	if err != nil {
		t.Skipf("未找到控制器源码（离线测试），跳过镜像一致性校验: %v", err)
	}

	want := func(name string) string {
		re := regexp.MustCompile(name + `\s*=\s*("?[^"\n]+"?)`)
		m := re.FindStringSubmatch(string(src))
		if m == nil {
			t.Fatalf("控制器源码里找不到常量 %s", name)
		}
		return strings.Trim(m[1], `"`)
	}
	if got := want("DefaultPathScanTplIde"); got != conf.DefaultPathScanTplIde {
		t.Fatalf("内置模版标识符两侧不一致：控制器=%s 节点=%s", got, conf.DefaultPathScanTplIde)
	}
	if got := want("DefaultPathScanTplId"); got != strconv.Itoa(conf.DefaultPathScanTplId) {
		t.Fatalf("内置模版固定编号两侧不一致：控制器=%s 节点=%d", got, conf.DefaultPathScanTplId)
	}
}

// buildScannerWithRules 构造一个只带专项规则的 Scanner（不做任何网络请求）
func buildScannerWithRules(rules []conf.SpecialRule) *Scanner {
	return &Scanner{
		opt: ScannerOption{
			TaskIde: "task-test",
			UUID:    "uuid-test",
			VulnForm: &conf.VulnFormYaml{
				VulnIde:    "vuln-000016",
				MatchRules: []conf.MatchRule{{SpecialRules: rules}},
			},
		},
	}
}

func TestPathScanTplIdsFromSpecialRules(t *testing.T) {
	// ① 正常单值
	s := buildScannerWithRules([]conf.SpecialRule{{"match": "pathscan", "PathScanTplId": "3"}})
	if got, ok := s.pathScanTplIdsFromSpecialRules(); !ok || len(got) != 1 || got[0] != 3 {
		t.Fatalf("单值解析失败: %v (configured=%v)", got, ok)
	}

	// ② 多值（英文/中文逗号、空格、分号混用）+ 去重 + 忽略非数字
	s = buildScannerWithRules([]conf.SpecialRule{{"PathScanTplId": "2，3, 3;4 abc"}})
	got, ok := s.pathScanTplIdsFromSpecialRules()
	if !ok || len(got) != 3 || got[0] != 2 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("多值解析/去重失败: %v", got)
	}

	// ③ 非法值 → 回落内置全量模版编号（不能静默失效），但仍算"已配置"
	s = buildScannerWithRules([]conf.SpecialRule{{"PathScanTplId": "abc"}})
	got, ok = s.pathScanTplIdsFromSpecialRules()
	if !ok || len(got) != 1 || got[0] != conf.DefaultPathScanTplId {
		t.Fatalf("非法值应回落内置全量模版编号 %d，实际 %v", conf.DefaultPathScanTplId, got)
	}

	// ④ 未配置该键 → configured=false（由调用方决定是否兜底到内置全量模版）：
	//    这是 vuln-000004 与 vuln-000016 行为分流的关键（前者未配置就不扫）
	s = buildScannerWithRules([]conf.SpecialRule{{"match": "keyword", "keyword": "secret"}})
	if got, ok = s.pathScanTplIdsFromSpecialRules(); ok || len(got) != 0 {
		t.Fatalf("未配置时不应返回编号，实际 %v (configured=%v)", got, ok)
	}

	// ⑤ 无模板（防御性）
	s = &Scanner{opt: ScannerOption{}}
	if got, ok = s.pathScanTplIdsFromSpecialRules(); ok || len(got) != 0 {
		t.Fatalf("无模板时不应返回编号，实际 %v (configured=%v)", got, ok)
	}
}

func TestParseIntList(t *testing.T) {
	if got := parseIntList(""); len(got) != 0 {
		t.Fatalf("空串应返回空列表: %v", got)
	}
	if got := parseIntList("0,-1,x"); len(got) != 0 {
		t.Fatalf("0/负数/非数字都应被忽略: %v", got)
	}
	if got := parseIntList("10,10,2"); len(got) != 2 || got[0] != 10 || got[1] != 2 {
		t.Fatalf("去重失败: %v", got)
	}
}

// TestLoadPathScanTemplatesById 按编号定位节点本地的目录扫描模版文件
//
// 2026-10-03 根解析接入后的隔离要求：GetDIr 不再指向包目录（打包态=exe 同目录、
// 开发态=仓库布局），必须用 TSS_ROOT 把 PocRootDir 隔离到一次性临时目录——否则测试
// 会写进模块根共享的 scan-poc/，与真实运行节点同步下来的同 Id 模版（如全量字典）
// 混在一起，按 Id 取会命中多份导致断言失败。
func TestLoadPathScanTemplatesById(t *testing.T) {
	t.Setenv("TSS_ROOT", t.TempDir())
	pocDir := conf.PocRootDir()
	cleanupTestPocDir(t)

	dir := filepath.Join(pocDir, "pathScanTemplate")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("创建模板目录失败: %v", err)
	}
	writeTpl := func(file string, tpl conf.PathScanTemplate) {
		data, _ := json.Marshal(tpl)
		if err := os.WriteFile(filepath.Join(dir, file), data, 0644); err != nil {
			t.Fatalf("写模板失败: %v", err)
		}
	}
	writeTpl("default.json", conf.PathScanTemplate{Id: conf.DefaultPathScanTplId, PathTplIde: conf.DefaultPathScanTplIde,
		ConfigPathData: conf.PathScanConfig{Paths: []conf.Paths{{Selected: true, Path: "/admin", DictType: "dir"}}}})
	writeTpl("path-custom.json", conf.PathScanTemplate{Id: 7, PathTplIde: "path-custom",
		ConfigPathData: conf.PathScanConfig{Paths: []conf.Paths{{Selected: true, Path: "/backup", DictType: "dir"}}}})

	s := buildScannerWithRules(nil)
	// ① 按内置固定编号取到内置模版
	tpls := s.loadPathScanTemplatesById([]int{conf.DefaultPathScanTplId})
	if len(tpls) != 1 || tpls[0].PathTplIde != conf.DefaultPathScanTplIde {
		t.Fatalf("按编号 %d 未能取到内置全量模版: %+v", conf.DefaultPathScanTplId, tpls)
	}
	// ② 按用户编号取到自建模版（证明"专项规则里改成别的编号"确实生效）
	tpls = s.loadPathScanTemplatesById([]int{7})
	if len(tpls) != 1 || tpls[0].PathTplIde != "path-custom" {
		t.Fatalf("按编号 7 未能取到自建模版: %+v", tpls)
	}
	// ③ 多编号合并
	if tpls = s.loadPathScanTemplatesById([]int{conf.DefaultPathScanTplId, 7}); len(tpls) != 2 {
		t.Fatalf("多编号应合并取到 2 份模版: %+v", tpls)
	}
	// ④ 不存在的编号 → 空（调用方据此回落）
	if tpls = s.loadPathScanTemplatesById([]int{999}); len(tpls) != 0 {
		t.Fatalf("不存在编号应返回空: %+v", tpls)
	}
	// ⑤ 编号非法/为空 → 空
	if tpls = s.loadPathScanTemplatesById(nil); len(tpls) != 0 {
		t.Fatalf("空编号应返回空: %+v", tpls)
	}
}

// TestResolveDirScanTemplatesFallbackSwitch 回落开关只对 vuln-000016 打开：
// vuln-000004（目录浏览）未配置标识符时不应突然用内置全量字典开扫（保持改造前行为）
func TestResolveDirScanTemplatesFallbackSwitch(t *testing.T) {
	pocDir := conf.PocRootDir()
	cleanupTestPocDir(t)
	dir := filepath.Join(pocDir, "pathScanTemplate")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("创建模板目录失败: %v", err)
	}
	data, _ := json.Marshal(conf.PathScanTemplate{Id: conf.DefaultPathScanTplId, PathTplIde: conf.DefaultPathScanTplIde,
		ConfigPathData: conf.PathScanConfig{Paths: []conf.Paths{{Selected: true, Path: "/admin", DictType: "dir"}}}})
	_ = os.WriteFile(filepath.Join(dir, "default.json"), data, 0644)

	// 未配置任何模板标识符/规则：vuln-000004 口径 → 空
	s := &Scanner{opt: ScannerOption{TaskIde: "t", UUID: "u", VulnForm: &conf.VulnFormYaml{VulnIde: "vuln-000004"}}}
	if tpls := s.resolveDirScanTemplates(false); len(tpls) != 0 {
		t.Fatalf("vuln-000004 未配置标识符时不应解析出模板（避免突然全量扫描）: %+v", tpls)
	}
	// vuln-000016 口径 → 回落内置全量模版
	if tpls := s.resolveDirScanTemplates(true); len(tpls) != 1 {
		t.Fatalf("vuln-000016 未配置编号时应回落内置全量模版: %+v", tpls)
	}
}
