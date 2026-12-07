package confType

// log_langkey_test.go —— AiAgent 日志/打印文案「必须走语言键」护栏（2026-09-18）
//
// 背景（用户实测）：界面切英文后 **AiAgent 的 `fmt.Print*` 直写仍是中文**。根因与扫描节点同源：
// **`fmt.Printf/Println` 绕过日志层** —— 既不翻译、也不进日志文件、还没有级别。
// 全模块 **164 处生效调用**（`aiFun/TCPData.go` 39、`aiFun/TcpClient.go` 17、`aiAgent/Manager.go` 15 …）。
//
// 判据：
//   - 只看非测试 `.go`，跳过 `_` 前缀目录；
//   - **A 类**：`fmt.Print*/log.Print*/println` 的**调用自身文本**含中文 → 违规
//     （必须用**括号配平**取调用自身文本，不能用"行窗口"：窗口会把后续行的中文算进来，
//      把纯英文调用误报成违规 —— 扫描节点那轮踩过，报出 21 处假阳性）；
//   - **B 类**：日志入口（`LogDebug/Info/Warn/Error/Fatal`、`Task*`、`AiLogf/AiLogKeyf/AiTaskLogf/AiTaskLogKeyf`）
//     语句窗口内无 `LangKey:` 且格式串含中文 → 违规；
//   - **豁免 `confType/ailog.go` / `confType/ailogfile.go`**：那是**日志层自身的兜底输出**
//     （`os.Stdout` 分流、日志目录/管道创建失败告警），改成 `LogDebug` 会**递归**，必须保留 `fmt.Print`。

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var (
	// 打印到 stdout 的入口。**不含 `fmt.Fprintf/Fprintln`** —— 那两个的第一个参数是 `io.Writer`，
	// writer 为 `strings.Builder`/`bytes.Buffer`/文件时是**组装文案**而非打印，
	// 其文案同样要进语言包（已用 `conf.LangStr(...)` 包住），故不算"直写打印"违规。
	// （踩过：还原 22 处被误改的 `Fprintf(&b, …)` 后，护栏把它们全报成了违规。）
	aiPrintRe = regexp.MustCompile(`(?:fmt\.(?:Println|Printf|Print)|log\.(?:Println|Printf|Print)|println)\s*\(`)
	// Fprint* 只在写入 stdout/stderr 时才算"打印"
	aiFprintRe = regexp.MustCompile(`fmt\.Fprint(?:ln|f)?\s*\(\s*os\.(?:Stdout|Stderr)\s*,`)
	aiLogRe    = regexp.MustCompile(`(?:LogDebug|LogInfo|LogWarn|LogError|LogFatal|TaskDebug|TaskInfo|TaskWarn|TaskError|AiLogf|AiLogKeyf|AiTaskLogf|AiTaskLogKeyf)\s*\(`)
	aiKeyMark  = regexp.MustCompile(`LangKey:`)
	aiLitRe    = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
)

// aiLogLayerFiles 日志层自身文件：其 fmt.Print 是兜底输出，改 LogDebug 会递归
var aiLogLayerFiles = map[string]bool{
	"confType/ailog.go":     true,
	"confType/ailogfile.go": true,
}

func aiPkgRel(rel string) string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), filepath.FromSlash(rel))
}

// aiMatchParen 括号配平（按字符串/裸串/字符状态机跳过括号）
func aiMatchParen(src string, openIdx int) int {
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
// 基线 **0**：这类文案切英文后必然输出中文（用户实测缺陷的直接成因）。
func TestNoInlineChinesePrintOrLogWithoutLangKey(t *testing.T) {
	root := aiPkgRel("..")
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
		if aiLogLayerFiles[rel] {
			return nil // 日志层兜底输出，保留 fmt.Print（改 LogDebug 会递归）
		}
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		src := string(raw)

		// A 类：fmt.Print* / println 直写（按调用自身文本判中文）
		for _, pm := range append(aiPrintRe.FindAllStringIndex(src, -1), aiFprintRe.FindAllStringIndex(src, -1)...) {
			closeIdx := aiMatchParen(src, pm[1]-1)
			if closeIdx < 0 {
				continue
			}
			callText := src[pm[0] : closeIdx+1]
			lineStart := strings.LastIndex(src[:pm[0]], "\n") + 1
			if strings.Contains(src[lineStart:pm[0]], "//") {
				continue
			}
			if strings.LastIndex(src[:pm[0]], "/*") > strings.LastIndex(src[:pm[0]], "*/") {
				continue
			}
			scanned++
			if cjkRe.MatchString(callText) {
				first := callText
				if nl := strings.IndexByte(first, '\n'); nl >= 0 {
					first = first[:nl]
				}
				lineNo := strings.Count(src[:pm[0]], "\n") + 1
				printOffenders = append(printOffenders, rel+":"+strconv.Itoa(lineNo)+"  "+strings.TrimSpace(first))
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
			lm := aiLogRe.FindStringIndex(code)
			if lm == nil {
				continue
			}
			end := i + 4
			if end > len(lines) {
				end = len(lines)
			}
			window := strings.Join(lines[i:end], "\n")
			scanned++
			if aiKeyMark.MatchString(window) {
				continue
			}
			lit := ""
			if sm := aiLitRe.FindStringSubmatch(window[lm[1]:]); sm != nil {
				lit = sm[1]
			}
			if lit != "" && cjkRe.MatchString(lit) {
				logOffenders = append(logOffenders, rel+":"+strconv.Itoa(i+1)+"  "+trimmed)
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
			"修法：`fmt.Printf(\"中文…%%s\\n\", a)` → `LogDebug(LogOption{LangKey: \"ai.Xxx-01\"}, \"\", a)`；\n"+
			"      键要同时补 confType/SetDefaultLang.go 与 AiConfig/{cn,en}-ai.json。",
			len(printOffenders), strings.Join(aiClip(printOffenders), "\n"))
	}
	if len(logOffenders) > 0 {
		t.Errorf("有 %d 处日志调用带中文却没填 LangKey（切英文后仍是中文）:\n%s",
			len(logOffenders), strings.Join(aiClip(logOffenders), "\n"))
	}
	t.Logf("打印/日志语言键覆盖：扫描 %d 个调用点，Print 违规 %d 处，Log 违规 %d 处",
		scanned, len(printOffenders), len(logOffenders))
}

// TestNoInlineChineseEventWithoutLangKey 禁止 GUI 事件文案（`SendProgress*` 的 content）是含中文的裸字面量。
//
// 背景：AiAgent 推给 GUI 的事件文案（会话过程页签 + 工作流导图）此前全是内联中文，42 处含中文；
// 已全部改为 `conf.LangStr("ai.XxxEv-01", "原文")`（保持 `+` 拼接 / `fmt.Sprintf` 结构不变）。
//
// **为什么可以安全翻译（关键论证）**：GUI 的 `workflowMindmap.ts` 有两条路径 ——
// ① 埋点路径（`buildMilestoneMindmap`，按 `Kind='ms.*'` 结构化事件构建，2026-09-17 起为默认）；
// ② 文本解析兜底（`buildLegacyMindmap`，靠 `includes('中文…')` + 正则），**仅用于埋点上线前录制的旧会话**。
// 翻译只影响**新产生**的事件（新数据一律走 ①）；旧会话的 content 存在 `ai_history` 文件里、
// **仍是当时录制的中文**，故 ② 对旧数据依然有效 —— 两者互不干扰，**无功能损失**。
//
// 判据：`SendProgress/SendProgressRef/SendProgressKind` 语句窗口内既无 `LangStr(` 又含中文字面量 → 违规。
func TestNoInlineChineseEventWithoutLangKey(t *testing.T) {
	root := aiPkgRel("..")
	var offenders []string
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
		raw, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if !eventCallRe.MatchString(line) {
				continue
			}
			end := i + 6
			if end > len(lines) {
				end = len(lines)
			}
			window := strings.Join(lines[i:end], "\n")
			scanned++
			if strings.Contains(window, "LangStr(") {
				continue // 已走语言键
			}
			// **只看 content 参数位置**的字面量：
			//   `SendProgress(type, "字面量"` 或 `SendProgress(type, fmt.Sprintf("格式串"`
			// 不能用"窗口内任意字面量"：content 是变量（`result.Output`/`delta`/`hint`/`finalErrMsg`）
			// 时那是**数据**（工具输出/流式增量/用户提示），窗口里别处的字面量会造成假阳性。
			m := eventContentRe.FindStringSubmatch(window)
			if m == nil {
				continue
			}
			if cjkRe.MatchString(m[1]) {
				offenders = append(offenders, rel+":"+strconv.Itoa(i+1)+"  "+trimmed)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("遍历源码失败: %v", walkErr)
	}
	if scanned < 20 {
		t.Fatalf("只扫到 %d 个事件调用点，护栏可能未生效", scanned)
	}
	sort.Strings(offenders)
	if len(offenders) > 0 {
		t.Errorf("有 %d 处 GUI 事件文案是含中文的裸字面量（切英文后界面仍显示中文）:\n%s\n\n"+
			"修法：`SendProgress(t, \"中文…\", …)` → `SendProgress(t, conf.LangStr(\"ai.XxxEv-01\", \"中文…\"), …)`；\n"+
			"      键要同时补 confType/SetDefaultLang.go 与 AiConfig/{cn,en}-ai.json。",
			len(offenders), strings.Join(aiClip(offenders), "\n"))
	}
	t.Logf("事件文案语言键覆盖：扫描 %d 个事件调用点，违规 %d 处", scanned, len(offenders))
}

var eventCallRe = regexp.MustCompile(`SendProgress(?:Ref|Kind)?\s*\(`)

// eventContentRe 取 content（第 2 个参数）位置的字符串字面量：
//
//	SendProgress(type, "文案"            → 捕获组 = 文案
//	SendProgress(type, fmt.Sprintf("文案" → 捕获组 = 文案
//
// content 为变量时不匹配（那是数据，不翻译）。
var eventContentRe = regexp.MustCompile(`SendProgress(?:Ref|Kind)?\s*\(\s*[^,]+,\s*(?:fmt\.Sprintf\()?"((?:[^"\\]|\\.)*)"`)

func aiClip(ss []string) []string {
	if len(ss) > 25 {
		return append(ss[:25:25], "...(其余省略)")
	}
	return ss
}
