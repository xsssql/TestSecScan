package pluginHost

// host_api_version_test.go —— AiAgent 插件宿主「能力版本」护栏（2026-10-13 新增）
//
// 为什么需要（与扫描端 scanVuln/wasmApp/host_api_version_test.go 同一动机）：
// 插件的 wasm 是**静态导入**宿主导出函数的 —— "给 host.go 加一个 Export(...) 却不递增
// confType.HostApiVersion" 这种疏忽人眼查不出来（编译、单测全绿），后果却是老 AiAgent
// 静默收下插件后加载失败（`module[env] not instantiated`）。
//
// 判据：把 host.go 里 Export("name") 的函数集合与「当前版本应有的集合」逐字比对；
// 不一致就失败并给出应改成的新版本号，强制"改导出必改版本"。

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

var exportRe = regexp.MustCompile(`\.Export\("([a-z_0-9]+)"\)`)

func hostExportsInSource(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("host.go")
	if err != nil {
		t.Fatalf("读取 host.go 失败: %v", err)
	}
	seen := map[string]bool{}
	for _, m := range exportRe.FindAllStringSubmatch(string(raw), -1) {
		seen[m[1]] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string{}, in...)
	sort.Strings(out)
	return out
}

// currentExportsForVersion 当前版本号对应应有集合
func currentExportsForVersion() []string {
	switch conf.HostApiVersion {
	case 1:
		return conf.HostApiVersion1Exports
	case 2:
		return conf.HostApiVersion2Exports
	case 3:
		return conf.HostApiVersion3Exports
	}
	return nil
}

// TestHostApiVersionMatchesExports 当前版本对应的黄金集合必须与实际导出一致。
//
// 失败时怎么办：
//  1. 若**新增/删除**了宿主导出函数 → 在 confType/HostApi.go 追加新版本常量
//     （HostApiVersionNExports = 上一版 + 新函数），并把 HostApiVersion +1；
//     **不要**改历史版本集合（那是老端的既成事实）。
//  2. 重命名函数 → 同上（对老端而言就是"少了一个导出"）。
func TestHostApiVersionMatchesExports(t *testing.T) {
	actual := hostExportsInSource(t)
	if len(actual) == 0 {
		t.Fatalf("未能从 host.go 解析出任何 Export(...)，护栏本身失效（正则或文件结构变了）")
	}
	want := currentExportsForVersion()
	if want == nil {
		t.Fatalf("confType.HostApiVersion = %d 没有对应的导出集合常量（新增版本时必须补 HostApiVersion%dExports）",
			conf.HostApiVersion, conf.HostApiVersion)
	}
	w := sortedCopy(want)
	if len(w) != len(actual) || strings.Join(w, ",") != strings.Join(actual, ",") {
		t.Errorf("宿主导出与版本不匹配：\n  HostApiVersion=%d 期望 %v\n  实际（host.go）   %v\n"+
			"→ 新增/删除导出后必须：① 在 confType/HostApi.go 追加 HostApiVersion%dExports；② HostApiVersion +1",
			conf.HostApiVersion, w, actual, conf.HostApiVersion+1)
	}
}

// TestHostApiVersionHistoryConsistent 版本史单调递增（能力只增不减）——
// 老插件依赖旧导出，删掉任一个都会让它们在老端加载失败。
func TestHostApiVersionHistoryConsistent(t *testing.T) {
	v1 := sortedCopy(conf.HostApiVersion1Exports)
	v2 := sortedCopy(conf.HostApiVersion2Exports)
	v3 := sortedCopy(conf.HostApiVersion3Exports)
	for _, name := range v1 {
		if !contains(v2, name) {
			t.Errorf("导出 %s 在 v1 有、v2 却没有 —— 能力集合只增不减（老插件会加载失败）", name)
		}
	}
	for _, name := range v2 {
		if !contains(v3, name) {
			t.Errorf("导出 %s 在 v2 有、v3 却没有 —— 能力集合只增不减", name)
		}
	}
	if len(v2) <= len(v1) {
		t.Errorf("v2 的导出数（%d）应大于 v1（%d）—— 否则这个版本号白涨", len(v2), len(v1))
	}
	if len(v3) <= len(v2) {
		t.Errorf("v3 的导出数（%d）应大于 v2（%d）", len(v3), len(v2))
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
