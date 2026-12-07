package confType

// log_callsite_test.go —— 扫描节点侧「日志参数个数 ↔ 文案占位符个数」静态校验（2026-09-20）
//
// ============================================================================
// 为什么补这条护栏
// ============================================================================
// 控制器侧早有同口径护栏（`TestSecController/common/log_callsite_test.go`，2026-09-15），
// 但**扫描节点一直没有** —— 于是同类缺陷只在这一端漏了出来。
//
// 真实事故（用户实测）：`scanVuln/scanner.go` 的
//
//	TaskError(opt.TaskIde, LogOption{LangKey: "scan.NewScanner-02"}, fn, err)
//
// 而该键文案是 `POC扫描器初始化跳过: POC [%s] 未启用 %v`（**两个**占位符），实参只有 1 个
// （第三个参数 `fn` 被当作 msg 模板消耗掉）⇒ 日志出现
// `POC [] 未启用，跳过扫描 %!v(MISSING)`：既暴露了 `%!v(MISSING)` 噪声，
// 又因为 `%s` 吃到的是 err 文本（POC 名为空时就是 `POC [] 未启用，跳过扫描`）
// 导致用户完全看不出是哪个 POC、也看不出到底出了什么事。
//
// ============================================================================
// 判据（与控制器侧严格同口径）
// ============================================================================
//   - LangKey 非空：可填充参数 = len(args)。**msg 不参与填充** —— LangKey 非空时
//     resolveMsg 用 LangStr(LangKey, LangKey) 当格式串，msg 只出现在 `Func[<LangKey>]-` 前缀里
//     （2026-10-15 修正：旧版本把"msg 非空"也算作一个可填充参数、msg 是变量时整条跳过，
//     于是 `scan.Scanner.Run-02`（文案 2 个占位符、实参 1 个、msg 是常量 `fn`）两处都躲过了护栏）；
//   - **占位符数 > 可填充参数数 → 违规**（占位符填不满，细节被静默丢弃并打印 `%!v(MISSING)`）；
//   - **多余参数不算违规**：本项目既有风格是"文本无占位符 + 追加 err/详情"，日志层按空格追加；
//   - **无法静态判定的一律跳过**（LangKey 为变量、`args...` 转发、entry 由变量传入）：
//     护栏一旦误报就会被无视，比没有护栏更糟。

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// scanLogEntryFns 扫描节点统一的日志入口。
//
// 它们签名一致：`(…前置参数…, opt LogOption, msg string, args ...interface{})`
// —— 因此无需像控制器那样维护"每个函数参数下标"的形状表，只要在实参里找到那个
// `LogOption` 复合字面量即可定位 opt / msg / args。
var scanLogEntryFns = map[string]bool{
	"LogDebug":  true,
	"LogInfo":   true,
	"LogWarn":   true,
	"LogError":  true,
	"TaskDebug": true,
	"TaskInfo":  true,
	"TaskWarn":  true,
	"TaskError": true,
}

// countScanVerbs 数格式串里的占位符个数（`%%` 不计，跳过修饰符只认动词）。
// 与控制器 `common.countVerbs` 同口径。
func countScanVerbs(format string) int {
	n := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		if i+1 < len(format) && format[i+1] == '%' {
			i++
			continue
		}
		n++
		for j := i + 1; j < len(format); j++ {
			c := format[j]
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '%' {
				i = j
				break
			}
		}
	}
	return n
}

// scanStringLit 取字符串字面量的值（含相邻字面量拼接）；取不到返回 "", false
func scanStringLit(e ast.Expr) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(v.Value)
		if err != nil {
			return "", false
		}
		return s, true
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		l, ok1 := scanStringLit(v.X)
		r, ok2 := scanStringLit(v.Y)
		if !ok1 || !ok2 {
			return "", false
		}
		return l + r, true
	}
	return "", false
}

// scanOptLangKey 从 `LogOption{...}` 复合字面量里取 LangKey 的静态值。
//
// 判据：实参是复合字面量且其类型名以 `LogOption` 结尾（兼容 `LogOption{}` 与 `conf.LogOption{}`）。
func scanOptLangKey(e ast.Expr) (key string, isOpt bool, ok bool) {
	lit, isLit := e.(*ast.CompositeLit)
	if !isLit {
		return "", false, false
	}
	switch t := lit.Type.(type) {
	case *ast.Ident:
		if t.Name != "LogOption" {
			return "", false, false
		}
	case *ast.SelectorExpr:
		if t.Sel.Name != "LogOption" {
			return "", false, false
		}
	default:
		return "", false, false
	}
	for _, elt := range lit.Elts {
		kv, isKV := elt.(*ast.KeyValueExpr)
		if !isKV {
			continue
		}
		id, isID := kv.Key.(*ast.Ident)
		if !isID || id.Name != "LangKey" {
			continue
		}
		if v, isLit := scanStringLit(kv.Value); isLit {
			return v, true, true
		}
		return "", true, false // LangKey 是变量 → 无法静态判定
	}
	return "", true, false // 没写 LangKey
}

// scanLogCallSitesInSource 分析一份源码里的日志调用点，返回违规描述（纯函数，便于单测）。
func scanLogCallSitesInSource(src string, texts map[string]string) []string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "x.go", src, 0)
	if err != nil {
		return nil
	}
	var out []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, isCall := n.(*ast.CallExpr)
		if !isCall {
			return true
		}
		// 函数名：`LogWarn(...)`（同包）或 `conf.LogWarn(...)`（本模块 confType 的标准别名）。
		// **必须限定包名**：只按最后一段标识符匹配会把 `other.LogInfo(...)` 这类别的包的
		// 同名函数也算进来（单测 `非日志函数不参与` 就是钉这一条）。
		var name string
		switch f := call.Fun.(type) {
		case *ast.Ident:
			name = f.Name
		case *ast.SelectorExpr:
			if x, ok := f.X.(*ast.Ident); !ok || x.Name != "conf" {
				return true
			}
			name = f.Sel.Name
		}
		if !scanLogEntryFns[name] {
			return true
		}

		// 定位 LogOption 实参
		optIdx := -1
		var langKey string
		for i, a := range call.Args {
			if k, isOpt, ok := scanOptLangKey(a); isOpt {
				optIdx = i
				if ok {
					langKey = k
				}
				break
			}
		}
		if optIdx < 0 || langKey == "" {
			return true // 静态判不出来 → 跳过
		}
		text, found := texts[langKey]
		if !found {
			return true // 键不在包里 → 另有护栏管，这里不重复报
		}

		// msg = opt 之后一个实参；args = 再往后
		msgIdx := optIdx + 1
		if msgIdx >= len(call.Args) {
			return true
		}
		// `args...` 转发：Go 把省略号记在 CallExpr.Ellipsis（位置字段），**不是**一个实参节点，
		// 所以只能查这个字段（写成 `a.(*ast.Ellipsis)` 永远不成立 —— 单测 `args... 转发 → 跳过` 钉这一条）。
		if call.Ellipsis.IsValid() {
			return true
		}
		// 可填充参数 = len(args)。**msg 不参与填充**：LangKey 非空时 resolveMsg 用
		// LangStr(LangKey, LangKey) 取格式串，msg 只是"调用点标签"，既不进格式串也不进 args
		//（日志行前缀 `Func[<LangKey>]-…` 就是它，见 confType/Log.go 的 resolveMsg）。
		// 旧版本这里把"msg 非空"也算作一个可填充参数、msg 是变量时整条跳过 —— 真实缺陷
		// `scan.Scanner.Run-02` 正是从这两处漏过去的：文案 2 个占位符、实参 1 个（msg=`fn`），
		// 用户日志里表现为
		//   `第 &{%!d(string=第 1 个请求执行失败: …) 13311421911424} 个请求错误 %!v(MISSING)`。
		avail := len(call.Args) - (msgIdx + 1)

		if need := countScanVerbs(text); need > avail {
			pos := fset.Position(call.Pos())
			out = append(out, "line "+strconv.Itoa(pos.Line)+": "+name+
				" LangKey="+langKey+" 需要 "+strconv.Itoa(need)+" 个占位符实参, 只有 "+strconv.Itoa(avail)+" 个")
		}
		return true
	})
	sort.Strings(out)
	return out
}

// TestScanLogCallSiteArgArity 全模块日志调用点：占位符不得多于可填充实参。
func TestScanLogCallSiteArgArity(t *testing.T) {
	// 复用 lang_pack_test.go 的 flatScanPack：它读的就是运行时 cn 包，
	// 与"实际渲染的文案"同源（Go 默认值只是兜底，另有护栏管两者漂移）。
	texts, _ := flatScanPack(t, "../ScanConfig/cn-scan.json")
	root := scanPkgFile("..") // 模块根（TestSecScanClient/）

	var violations []string
	checked := 0
	err := filepath.Walk(root, func(path string, info os.FileInfo, werr error) error {
		if werr != nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			// 跳过 Go 工具链忽略的目录与测试数据
			if base == "vendor" || base == "testdata" || strings.HasPrefix(base, "_") || strings.HasPrefix(base, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		for _, v := range scanLogCallSitesInSource(string(src), texts) {
			violations = append(violations, filepath.ToSlash(rel)+" "+v)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatalf("遍历模块源码失败: %v", err)
	}
	if checked < 50 {
		t.Fatalf("只检查了 %d 个 .go 文件，护栏可能未生效（路径解析错了？）", checked)
	}

	if len(violations) > 0 {
		t.Errorf("以下日志调用点的文案占位符多于实参（会打印 %%!v(MISSING) 并静默丢信息）:\n%s\n"+
			"修法：要么补齐实参，要么把语言包/Go 默认值里的多余占位符删掉（三处同改：SetDefaultLang.go + cn-scan.json + en-scan.json）。",
			strings.Join(violations, "\n"))
	}
}

// TestScanLogCallSiteArityDetectsDefects 反向验证：护栏必须真的能抓到缺陷。
//
// 没有这条用例时，一个"永远返回空"的分析器也能让上面那条测试通过 —— 那就等于没护栏。
// 判据口径与控制器侧一致（多余参数不算违规）。
func TestScanLogCallSiteArityDetectsDefects(t *testing.T) {
	texts := map[string]string{
		"K.need2": "需要两个 %s 和 %v",
		"K.need1": "需要一个 %s",
		"K.none":  "没有任何占位符",
	}
	cases := []struct {
		name string
		src  string
		want int
	}{
		{"占位符多于实参 → 违规", `package p

func f() { LogInfo(LogOption{LangKey: "K.need2"}, "", 1) }`, 1},
		{"msg 非空不参与填充 → 仍按实参算", `package p

func f() { LogInfo(LogOption{LangKey: "K.need2"}, "msg", 1) }`, 1},
		{"msg 是变量也不跳过（scan.Scanner.Run-02 的真实形状）", `package p

func f(err error) { TaskError("t", LogOption{LangKey: "K.need2"}, fn, err) }`, 1},
		{"实参够 → 合规", `package p

func f() { LogInfo(LogOption{LangKey: "K.need2"}, "", 1, 2) }`, 0},
		{"多余实参不算违规", `package p

func f() { LogWarn(LogOption{LangKey: "K.none"}, "", err) }`, 0},
		{"带包名前缀同样识别", `package p

func f() { conf.TaskError("t1", conf.LogOption{LangKey: "K.need2"}, "", 1) }`, 1},
		{"LangKey 是变量 → 跳过", `package p

func f(k string) { LogInfo(LogOption{LangKey: k}, "", 1) }`, 0},
		{"键不在包里 → 跳过（另有护栏管）", `package p

func f() { LogInfo(LogOption{LangKey: "K.unknown"}, "", 1) }`, 0},
		{"args... 转发 → 跳过", `package p

func f(args []interface{}) { LogInfo(LogOption{LangKey: "K.need2"}, "", args...) }`, 0},
		{"非日志函数不参与", `package p

func f() { other.LogInfo(other.LogOption{LangKey: "K.need2"}, "", 1) }`, 0},
	}
	for _, c := range cases {
		got := len(scanLogCallSitesInSource(c.src, texts))
		if got != c.want {
			t.Errorf("[%s] 违规数 = %d, 期望 %d", c.name, got, c.want)
		}
	}
}
