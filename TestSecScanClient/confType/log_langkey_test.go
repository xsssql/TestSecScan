package confType

// log_langkey_test.go —— 扫描节点日志文案「必须走语言键」护栏（2026-09-18）
//
// 背景（用户实测）：界面切成英文后**扫描节点日志里仍大量中文**。根因不是翻译缺失，而是
// **文案根本没进语言包**：
//
//  1. **`fmt.Printf/Println` 直写中文** —— 全模块 **346 处生效调用**（`ClientHttpsWeb.go` 106、
//     `mitmProxyClient.go` 64 …），完全绕过日志层：既不翻译、也不进日志文件、还没有级别。
//     这是本轮的主因。
//  2. 少量日志入口调用带中文却**没填 `LangKey`**（如 `LogDebug(LogOption{}, "WASM POC 跳过…")`）。
//
// 语言包本身是齐的 —— 3.173 的 `...CoversCodeKeys` 只校验"代码用到的键在不在包里"，
// **管不到"有没有用键"**。故本用例的判据是"文案有没有进语言包"，与它互补。
//
// 判据：
//   - 只看非测试 `.go`，跳过 `_` 前缀目录（Go 工具链忽略）；
//   - **A 类**：`fmt.Print*/log.Print*/println` 的调用文本含中文 → 违规（应改 `LogDebug(LogOption{LangKey})`）；
//   - **B 类**：日志入口（`LogDebug/Info/Warn/Error/Fatal`、`Task*`、`ScanLog`）语句窗口内无
//     `LangKey:` 且格式串含中文 → 违规；
//   - 排除 `confType/Log.go`：那是**日志层自身的兜底输出**（打开/写日志文件失败），
//     改成 `LogDebug` 会**递归**，必须保留 `fmt.Printf`。
//
// 为什么统一用 `LogDebug` 而不是 `LogInfo`：`submit` 里 `LevelDebug` 只写文件+控制台、
// **不推送 GUI**，与原来 `fmt.Print*`（只到 stdout）行为等价；用 `LogInfo` 会凭空产生
// 数百处 GUI 推送（刷屏）——那是行为变更，不是本次目的。

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

var (
	printCallRe = regexp.MustCompile(`(?:fmt\.(?:Println|Printf|Print|Fprintln|Fprintf)|log\.(?:Println|Printf|Print)|println)\s*\(`)
	logEntryRe  = regexp.MustCompile(`(?:LogDebug|LogInfo|LogWarn|LogError|LogFatal|TaskDebug|TaskInfo|TaskWarn|TaskError|ScanLog)\s*\(`)
	langKeyMark = regexp.MustCompile(`LangKey:`)
	firstLitRe2 = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
)

func scanPkgFileRel(rel string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), filepath.FromSlash(rel))
}

// matchParenFrom 从 src[openIdx]（必须是 '('）开始做括号配平，返回右括号下标；失败返回 -1。
// 必须按**字符串/字符/裸串**状态机跳过括号，否则 `fmt.Printf("%s)", x)` 这类会提前收尾。
func matchParenFrom(src string, openIdx int) int {
	depth, esc := 0, false
	inStr, inRaw, inRune := false, false, false
	for i := openIdx; i < len(src); i++ {
		ch := src[i]
		if esc {
			esc = false
			continue
		}
		if inStr {
			if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if inRaw {
			if ch == '`' {
				inRaw = false
			}
			continue
		}
		if inRune {
			if ch == '\\' {
				esc = true
			} else if ch == '\'' {
				inRune = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '`':
			inRaw = true
		case '\'':
			inRune = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// TestNoInlineChinesePrintOrLogWithoutLangKey 禁止"带中文却不在语言包里"的打印/日志。
// 基线为 **0**：这类文案切英文后必然输出中文（3.176/3.177 用户实测缺陷的直接成因）。
func TestNoInlineChinesePrintOrLogWithoutLangKey(t *testing.T) {
	root := scanPkgFileRel("..")
	var printOffenders, logOffenders []string
	scanned := 0

	walkErr := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == "node_modules" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == "confType/Log.go" {
			return nil // 日志层自身兜底输出，保留 fmt.Printf（改成 LogDebug 会递归）
		}
		if strings.HasPrefix(rel, "cmd/") {
			return nil // cmd/ 下是开发者自用的独立 CLI 工具（控制台输出，不进产品界面/运行日志，2026-11-01）
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		src := string(raw)

		// A 类：fmt.Print* / println 直写 —— 用**括号配平取该调用自身文本**判中文。
		// 不能用"行窗口"：那样会把后续行的中文算进来，把纯英文调用误报成违规（第一版就踩了）。
		for _, pm := range printCallRe.FindAllStringIndex(src, -1) {
			openIdx := pm[1] - 1
			closeIdx := matchParenFrom(src, openIdx)
			if closeIdx < 0 {
				continue
			}
			callText := src[pm[0] : closeIdx+1]
			lineNo := strings.Count(src[:pm[0]], "\n") + 1
			// 跳过注释内的调用（`//` 行内注释 / `/* */` 块注释）
			lineStart := strings.LastIndex(src[:pm[0]], "\n") + 1
			if strings.Contains(src[lineStart:pm[0]], "//") {
				continue
			}
			if blockOpen := strings.LastIndex(src[:pm[0]], "/*"); blockOpen > strings.LastIndex(src[:pm[0]], "*/") {
				continue
			}
			scanned++
			if cjkRe.MatchString(callText) {
				firstLine := callText
				if nl := strings.IndexByte(firstLine, '\n'); nl >= 0 {
					firstLine = firstLine[:nl]
				}
				printOffenders = append(printOffenders, rel+":"+itoaLineNum(lineNo)+"  "+strings.TrimSpace(firstLine))
			}
		}

		// B 类：日志入口未带语言键
		lines := strings.Split(src, "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			code := line
			if idx := strings.Index(code, "//"); idx >= 0 {
				code = code[:idx]
			}
			lm := logEntryRe.FindStringIndex(code)
			if lm == nil {
				continue
			}
			end := i + 4
			if end > len(lines) {
				end = len(lines)
			}
			window := strings.Join(lines[i:end], "\n")
			scanned++
			if langKeyMark.MatchString(window) {
				continue // 已带键
			}
			lit := ""
			if sm := firstLitRe2.FindStringSubmatch(window[lm[1]:]); sm != nil {
				lit = sm[1]
			}
			if lit != "" && cjkRe.MatchString(lit) {
				logOffenders = append(logOffenders, rel+":"+itoaLineNum(i+1)+"  "+trimmed)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("遍历源码失败: %v", walkErr)
	}
	if scanned < 100 {
		t.Fatalf("只扫到 %d 个打印/日志调用点，护栏可能未生效", scanned)
	}
	sort.Strings(printOffenders)
	sort.Strings(logOffenders)
	if len(printOffenders) > 0 {
		t.Errorf("有 %d 处 `fmt.Print*` 直写中文（绕过语言包：不翻译、不进日志文件、无级别）:\n%s\n\n"+
			"修法：`fmt.Printf(\"中文…%%s\\n\", a)` → `LogDebug(LogOption{LangKey: \"scan.Xxx-01\"}, \"\", a)`；\n"+
			"      键要同时补 confType/SetDefaultLang.go 与 ScanConfig/{cn,en}-scan.json。",
			len(printOffenders), strings.Join(clipScan(printOffenders), "\n"))
	}
	if len(logOffenders) > 0 {
		t.Errorf("有 %d 处日志调用带中文却没填 LangKey（切英文后仍是中文）:\n%s",
			len(logOffenders), strings.Join(clipScan(logOffenders), "\n"))
	}
	t.Logf("打印/日志语言键覆盖：扫描 %d 个调用点，Print 违规 %d 处，Log 违规 %d 处",
		scanned, len(printOffenders), len(logOffenders))
}

func clipScan(ss []string) []string {
	if len(ss) > 25 {
		return append(ss[:25:25], "...(其余省略)")
	}
	return ss
}

func itoaLineNum(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
