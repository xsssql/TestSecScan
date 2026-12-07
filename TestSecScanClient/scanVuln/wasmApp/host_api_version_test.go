package wasmApp

// host_api_version_test.go —— 宿主能力版本护栏（2026-09-27 新增）
//
// 为什么需要这个测试：插件的 wasm 是**静态导入**宿主导出函数的。"给 host.go 加一个
// Export(...) 却不递增 confType.HostApiVersion" 这种疏忽人眼查不出来（编译、单测全绿），
// 后果却是老节点静默收下插件后加载失败 —— 用户报的正是这个问题。
//
// 判据：把 host.go 里 Export("name") 的函数集合与「当前版本应有的集合」逐字比对；
// 若 host.go 多了/少了函数而 HostApiVersion 没同步改，测试直接失败并给出应改成的新版本号。

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	conf "github.com/TestSecScanClient/confType"
)

var exportRe = regexp.MustCompile(`\.Export\("([a-z_0-9]+)"\)`)

// hostExportsInSource 解析 host.go 中实际导出到 wasm 的宿主函数名集合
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

// TestHostApiVersionMatchesExports 当前 HostApiVersion 的黄金集合必须与实际导出一致。
//
// 失败时怎么办：
//  1. 若你**新增/删除**了宿主导出函数 → 在 confType/HostApi.go 里追加新版本常量
//     （HostApiVersion3Exports = HostApiVersion2Exports + 新函数），并把 HostApiVersion +1；
//     **不要**改历史版本的集合（它是老节点的既成事实）。
//  2. 若只是重命名函数 → 同上，因为对老节点而言就是"少了一个导出"。
func TestHostApiVersionMatchesExports(t *testing.T) {
	actual := hostExportsInSource(t)
	if len(actual) == 0 {
		t.Fatalf("未能从 host.go 解析出任何 Export(...)，护栏本身失效（正则或文件结构变了）")
	}

	goldenByVersion := map[int][]string{
		1: conf.HostApiVersion1Exports,
		2: conf.HostApiVersion2Exports,
		3: conf.HostApiVersion3Exports,
		4: conf.HostApiVersion4Exports,
		5: conf.HostApiVersion5Exports,
	}
	golden, ok := goldenByVersion[conf.HostApiVersion]
	if !ok {
		t.Fatalf("confType.HostApiVersion=%d 在护栏里没有黄金集合 —— 新增版本时必须同时登记 HostApiVersion%dExports",
			conf.HostApiVersion, conf.HostApiVersion)
	}

	want := sortedCopy(golden)
	if strings.Join(want, ",") == strings.Join(actual, ",") {
		return
	}

	// 计算"比上一版本多了什么"，直接给出建议的新版本集合
	prev := sortedCopy(goldenByVersion[conf.HostApiVersion-1])
	added, removed := diffStrings(actual, prev)
	t.Fatalf("宿主导出函数与 HostApiVersion=%d 的黄金集合不一致。\n"+
		"  实际导出(%d): %s\n  黄金集合(%d): %s\n"+
		"  相比上一版本(v%d) 新增: %v  移除: %v\n"+
		"修复：在 confType/HostApi.go 里新增 HostApiVersion%dExports（= v%d + 新增函数，去掉已移除的），"+
		"并把 HostApiVersion 改为 %d（插件侧 minHostApi 才能正确拒绝老节点）。",
		conf.HostApiVersion,
		len(actual), strings.Join(actual, ", "),
		len(want), strings.Join(want, ", "),
		conf.HostApiVersion-1, added, removed,
		conf.HostApiVersion+1, conf.HostApiVersion, conf.HostApiVersion+1)
}

// diffStrings 返回 a 相对 b 多出的元素与 a 少掉的元素（均排序，便于报错阅读）
func diffStrings(a, b []string) (added, removed []string) {
	inB := map[string]bool{}
	for _, s := range b {
		inB[s] = true
	}
	inA := map[string]bool{}
	for _, s := range a {
		inA[s] = true
	}
	for _, s := range a {
		if !inB[s] {
			added = append(added, s)
		}
	}
	for _, s := range b {
		if !inA[s] {
			removed = append(removed, s)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return
}

// TestHostApiVersionHistoryConsistent 版本史自洽：每一版的集合必须是上一版的超集（能力只增不减）。
// 只有"新增导出"才算能力升级；如果确实需要删除导出，说明插件生态有破坏性变更，
// 该场景要连带处理（而不是偷偷删掉历史集合里的名字）。
func TestHostApiVersionHistoryConsistent(t *testing.T) {
	// 能力只增不减：每一版都必须是上一版的超集。写成链式的版本表，新增版本时只需
	// 往 chain 里追加一项（此前只写了 v1/v2 两条，加 v3 时差点漏 —— 顺手改成链式）。
	chain := []struct {
		name string
		list []string
	}{
		{"v1", sortedCopy(conf.HostApiVersion1Exports)},
		{"v2", sortedCopy(conf.HostApiVersion2Exports)},
		{"v3", sortedCopy(conf.HostApiVersion3Exports)},
		{"v4", sortedCopy(conf.HostApiVersion4Exports)},
	}
	for i := 1; i < len(chain); i++ {
		prev, cur := chain[i-1], chain[i]
		missing := map[string]bool{}
		for _, s := range prev.list {
			missing[s] = true
		}
		for _, s := range cur.list {
			delete(missing, s)
		}
		if len(missing) > 0 {
			gaps := make([]string, 0, len(missing))
			for k := range missing {
				gaps = append(gaps, k)
			}
			sort.Strings(gaps)
			t.Fatalf("%s 不是 %s 的超集，缺失: %v", cur.name, prev.name, gaps)
		}
	}
	// 每一版的集合本身也不能有重复项（复制粘贴易错）
	for _, v := range chain {
		seen := map[string]bool{}
		for _, s := range v.list {
			if seen[s] {
				t.Fatalf("%s 集合里有重复项: %s", v.name, s)
			}
			seen[s] = true
		}
	}
}
