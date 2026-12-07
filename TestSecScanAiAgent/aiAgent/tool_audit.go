package aiAgent

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// tool_audit —— 代码审计包只读浏览/搜索工具（2026-08-29 新增，阶段3）
// ============================================================================
// 用途：让 AI 在被动流量 + 漏洞验证之外，能在用户上传的源代码包内检索
// 关键路径/函数/接口，定位漏洞的业务代码源头。
// 设计原则：
//   - 全部只读：不修改任何文件、不写任何日志、不执行任何代码；
//   - 严格路径沙箱：所有路径必须在 s.Task.AuditPackageDirs 内（绝对路径解析
//     后做 HasPrefix 校验），拒绝 ../、绝对路径、符号链接逃逸；
//   - 危险级别统一为安全（read-only），不需 GUI 人工确认；
//   - 输出经 truncateText 截断，防止 token 爆炸；返回行号便于精确定位。
// ============================================================================

const (
	// auditMaxLineCount 单次 read_audit_file 返回的最大行数（默认 200，硬上限 500）
	auditMaxLineCount     = 500
	auditDefaultLineCount = 200
	// auditMaxSearchResults search_audit_code 跨文件搜索的最大返回条数
	auditMaxSearchResults = 50
	// auditMaxFileBytes 单文件读取大小上限（按字节计）
	auditMaxFileBytes = 5 * 1024 * 1024
)

// auditTools 代码审计工具组
func auditTools() []*Tool {
	return []*Tool{
		{
			Name: "list_audit_files",
			Description: "列出代码审计包内的文件树（相对路径，按字母排序）。可传 subdir 指定子目录（相对审计包根），留空=全部。\n" +
				"当本任务有用户上传的源码/审计包时使用，定位关键文件后再用 read_audit_file 精读。\n" +
				"【沙箱】仅限本任务随行的代码审计包；沙盒外路径拒绝；跳过 .git/node_modules/vendor/.idea/.vscode 等大目录。\n\n" +
				"【调用示例】\n" +
				"  全部：`{\"subdir\":\"\"}`\n" +
				"  限定子目录：`{\"subdir\":\"src/main/java/com/xx/app/controller\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subdir": map[string]any{"type": "string", "description": "相对审计包根的子目录（空=全部），如 `src/main/java`；不能含 `..` 或绝对路径"},
				},
			},
			Danger:  false,
			Execute: executeListAuditFiles,
		},
		{
			Name: "read_audit_file",
			Description: "读取代码审计包内指定文件的一段内容（按行切片，默认 200 行，上限 500 行，带行号输出）。\n" +
				"用于精读关键源码文件，结合漏洞上下文定位问题根因。仅在 list_audit_files 列举过的文件可访问。\n" +
				"【单文件上限】5MB（超出直接拒绝读取）。\n\n" +
				"【调用示例】\n" +
				"  读前 200 行：`{\"path\":\"src/main/java/UserController.java\"}`\n" +
				"  读 100-150 行：`{\"path\":\"src/main/java/UserController.java\",\"startLine\":100,\"lineCount\":50}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":      map[string]any{"type": "string", "description": "文件相对审计包根的路径，如 `src/main/java/UserController.java`"},
					"startLine": map[string]any{"type": "integer", "description": "起始行号（1-based，默认 1）"},
					"lineCount": map[string]any{"type": "integer", "description": "返回行数（默认 200，上限 500）"},
				},
				"required": []string{"path"},
			},
			Danger:  false,
			Execute: executeReadAuditFile,
		},
		{
			Name: "search_audit_code",
			Description: "在代码审计包内跨文件搜索，返回最多 50 条匹配（含 `文件:行号:内容`）。\n" +
				"【两种模式】\n" +
				"  1) 默认分词关键字模式：把 pattern 按空格/逗号自动分词，同一行须命中全部分词（AND，顺序无关、不区分大小写）。\n" +
				"     例：`pattern=\"exec sql user\"` 只返回同时包含三个词的行；\n" +
				"  2) `is_regex=true` 正则模式：按 Go RE2 整段匹配。\n" +
				"【用途】快速定位函数定义、SQL 拼接点、权限校验、敏感信息硬编码、危险 API 调用等。\n" +
				"【后缀过滤】extensions=\".java,.py\" 只搜指定后缀；空=全部文本文件（自动跳过二进制）。\n\n" +
				"【调用示例】\n" +
				"  找 SQL 拼接：`{\"pattern\":\"Statement executeQuery sql\"}`\n" +
				"  找硬编码密钥：`{\"pattern\":\"password = api_key\"}`\n" +
				"  找危险函数（正则）：`{\"pattern\":\"Runtime\\\\.getRuntime\\\\.exec|ProcessBuilder\",\"is_regex\":true}`\n" +
				"  只看 Java 文件：`{\"pattern\":\"@RequestMapping\",\"extensions\":\".java\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern":    map[string]any{"type": "string", "description": "搜索内容：默认分词关键字（空格/逗号分隔，AND 语义）；`is_regex=true` 时为 Go RE2 正则"},
					"is_regex":   map[string]any{"type": "boolean", "description": "可选，true=按 Go 正则匹配；缺省 false=分词关键字 AND 匹配"},
					"extensions": map[string]any{"type": "string", "description": "可选，限定文件后缀（多个用逗号分隔），如 `.java,.py`；空=全部"},
				},
				"required": []string{"pattern"},
			},
			Danger:  false,
			Execute: executeSearchAuditCode,
		},
		{
			Name: "audit_findings",
			Description: "操作代码审计粗筛发现列表（每条 finding 含 id/规则/等级/文件/行/Snippet 证据）。\n" +
				"【action 列表】\n" +
				"  - list：概览所有 finding（不传 id）；返回每条的 id/规则/等级/文件:行/状态；\n" +
				"  - detail：读取单条详情（必传 id）；返回规则描述/CWE/语言/位置/Snippet/Match 全文/AiNote；\n" +
				"  - update：回写验证结论（必传 id + status，可选 note 与**实测证据**）；status 三态：\n" +
				"      confirmed（真实存在）/ false_positive（误报）/ need_more_info（需进一步验证，等价写法 uncertain）。\n" +
				"      【重点】confirmed **不等于**已进扫描结果：扫描结果只收录「有真实发送并抓取到 POC 报文」的漏洞，\n" +
				"      所以标 confirmed 之后还需要**实测 POC**（跑通后才由系统自动推送，或你调用 report_vuln 上报）。\n" +
				"      【必须回填实测报文】你若已用 http_request / browser_* / batch_request 实测过这条 finding，\n" +
				"      请把那次**真实发出的请求与收到的响应**一并回填（poc_url/poc_method/poc_request/poc_response/poc_status，\n" +
				"      确证可利用再加 poc_verified=true）。不回填的后果：结果面板「请求报文/响应报文」两个页签全空、\n" +
				"      「POC 验证结论」显示「未构建 POC」——用户无法复现、也无法判断是否误报，而你的结论明明是实测得来的。\n" +
				"      纯源码判定（未实测）时不要回填 poc_* 字段，note 里写明「仅源码判定，未实测」。\n" +
				"      请确认一条就立刻 update 一条，不要攒到最后（会话可能随时结束）。\n" +
				"【系统联动】任务结束时把全部 finding 随结果上报给控制器/供 GUI 展示。\n\n" +
				"【调用示例】\n" +
				"  概览：`{\"action\":\"list\"}`\n" +
				"  看单条：`{\"action\":\"detail\",\"id\":\"f-0001\"}`\n" +
				"  标记误报：`{\"action\":\"update\",\"id\":\"f-0003\",\"status\":\"false_positive\",\"note\":\"已 review，是用户输入校验\"}`\n" +
				"  实测后确认（带回填报文）：`{\"action\":\"update\",\"id\":\"f-0001\",\"status\":\"confirmed\",\"note\":\"id 参数可注入，布尔盲注确认\",\"poc_url\":\"http://t/p.php?id=1 AND 1=1\",\"poc_method\":\"GET\",\"poc_request\":\"GET /p.php?id=1 AND 1=1 HTTP/1.1\\nHost: t\\n\\n\",\"poc_response\":\"HTTP/1.1 200 OK\\n\\n...\",\"poc_status\":200,\"poc_verified\":true}`\n" +
				"  仅源码判定：`{\"action\":\"update\",\"id\":\"f-0002\",\"status\":\"confirmed\",\"note\":\"仅源码判定，未实测：参数直达 sink 且调用链可达\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "description": "list / detail / update"},
					"id":     map[string]any{"type": "string", "description": "finding id（detail/update 必填），如 `f-0001`"},
					"status": map[string]any{"type": "string", "description": "update 时填写：confirmed / false_positive / need_more_info（存疑也可写 uncertain）"},
					"note":   map[string]any{"type": "string", "description": "update 时可选：备注说明（如 PoC 思路 / 误报原因）"},
					// 实测证据回填（2026-09-20）：把 AI 自己发出去的请求与收到的响应落到 finding 上，
					// 否则结果面板只能显示空报文 +「未构建 POC」（详见 verify_common.go 该节）。
					"poc_url":      map[string]any{"type": "string", "description": "update 时可选：实测时真实请求的目标 URL（含参数与载荷），如 http://10.0.0.1/p.php?id=1"},
					"poc_method":   map[string]any{"type": "string", "description": "update 时可选：HTTP 方法（GET/POST…）；tcp/udp 目标留空"},
					"poc_request":  map[string]any{"type": "string", "description": "update 时可选：实测时真实发出的完整请求报文（请求行 + 头 + 体），供结果面板复现"},
					"poc_response": map[string]any{"type": "string", "description": "update 时可选：目标真实返回的响应报文（可截断，保留可确证利用的关键片段）"},
					"poc_status":   map[string]any{"type": "integer", "description": "update 时可选：响应状态码（如 200）"},
					"poc_verified": map[string]any{"type": "boolean", "description": "update 时可选：该响应是否确证可利用（true=实测成功）。必须同时给 poc_request，否则按未验证成功记录"},
				},
				"required": []string{"action"},
			},
			Danger:  false,
			Execute: executeAuditFindings,
		},
	}
}

// auditRoots 返回本会话可用的所有审计包根目录（绝对路径），用于路径沙箱
func (s *Session) auditRoots() []string {
	out := make([]string, 0, len(s.Task.AuditPackageDirs))
	for _, d := range s.Task.AuditPackageDirs {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		// 直接信任控制器下发的绝对路径（来自 common.GetDIr()/audit/<TaskIde>/<Hash>）
		out = append(out, filepath.Clean(d))
	}
	return out
}

// resolveAuditPath 校验 relPath 必须落在任一 audit root 内，返回首个匹配的 (root, absPath)
// 拒绝 ../、绝对路径（与 root 不在同一前缀下）、符号链接逃逸、不存在的路径
func resolveAuditPath(relPath string, roots []string) (string, string, error) {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return "", "", fmt.Errorf("路径为空")
	}
	// 显式拒绝绝对路径（Windows 下 filepath.IsAbs 只识别盘符开头的路径，
	// 用统一检查 root 前缀的方式更稳）
	if filepath.IsAbs(relPath) {
		return "", "", fmt.Errorf("拒绝绝对路径: %s", relPath)
	}
	// 拒绝明显穿越
	cleaned := filepath.Clean(relPath)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("拒绝路径穿越: %s", relPath)
	}

	for _, root := range roots {
		abs := filepath.Join(root, cleaned)
		// 路径必须落在 root 下
		if !strings.HasPrefix(filepath.Clean(abs), root) {
			continue
		}
		// 文件必须存在（lstat，符号链接不跟随）
		if _, err := os.Lstat(abs); err != nil {
			continue
		}
		// 解析符号链接后再校验前缀（防止 link 逃逸）
		absResolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			continue
		}
		rootResolved, _ := filepath.EvalSymlinks(root)
		if rootResolved == "" {
			rootResolved = filepath.Clean(root)
		}
		if !strings.HasPrefix(absResolved, rootResolved) {
			continue
		}
		return root, absResolved, nil
	}
	return "", "", fmt.Errorf("路径不在审计包内或不存在: %s", relPath)
}

// collectAuditFiles 递归收集 audit 根下的所有文件（按字母排序），可按 subdir 限定
func collectAuditFiles(root, subdir string) ([]string, error) {
	start := root
	if subdir = strings.TrimSpace(subdir); subdir != "" {
		// 同样的安全校验
		cleaned := filepath.Clean(subdir)
		if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("拒绝 subdir 路径穿越: %s", subdir)
		}
		if filepath.IsAbs(cleaned) {
			return nil, fmt.Errorf("拒绝 subdir 绝对路径: %s", subdir)
		}
		start = filepath.Join(root, cleaned)
		if !strings.HasPrefix(filepath.Clean(start), root) {
			return nil, fmt.Errorf("subdir 越界: %s", subdir)
		}
	}
	if _, err := os.Stat(start); err != nil {
		return nil, err
	}
	out := make([]string, 0)
	err := filepath.Walk(start, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return nil // 跳过错误文件继续
		}
		if info.IsDir() {
			// 跳过常见的大型目录与二进制
			name := info.Name()
			if name == ".git" || name == "node_modules" || name == "vendor" || name == ".idea" || name == ".vscode" {
				return filepath.SkipDir
			}
			return nil
		}
		// 跳过我方解压完成标记（2026-09-14，非业务文件，勿让 AI 当成源码）
		if info.Name() == auditExtractMarker {
			return nil
		}
		// 跳过超大文件
		if info.Size() > auditMaxFileBytes {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "" {
			return nil
		}
		// 统一用正斜杠（模型友好）
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// executeListAuditFiles list_audit_files 工具
func executeListAuditFiles(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.auditRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "提示: 本任务未关联代码审计包（任务下发的 AuditPackageDirs 为空）。如需审计包，请在任务高级设置上传源码压缩包。"}
	}
	subdir := argsGetString(args, "subdir")

	var sb strings.Builder
	for i, root := range roots {
		files, err := collectAuditFiles(root, subdir)
		if err != nil {
			sb.WriteString(fmt.Sprintf("=== 审计包 #%d: %s ===\n(子目录 %q 读取失败: %v)\n\n", i+1, root, subdir, err))
			continue
		}
		relRoot, _ := filepath.Rel(filepath.Dir(root), root)
		if relRoot == "" {
			relRoot = filepath.Base(root)
		}
		sb.WriteString(fmt.Sprintf("=== 审计包 #%d: %s (共 %d 个文件) ===\n", i+1, relRoot, len(files)))
		// 截断 8KB 防止 token 爆炸
		sb.WriteString(truncateText(strings.Join(files, "\n"), maxObservationBody))
		sb.WriteString("\n\n")
	}
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
}

// executeReadAuditFile read_audit_file 工具（按行切片）
func executeReadAuditFile(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.auditRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "提示: 本任务未关联代码审计包"}
	}
	relPath := argsGetString(args, "path")
	if relPath == "" {
		return ToolResult{Success: false, Output: "错误: path 参数为空"}
	}
	_, abs, err := resolveAuditPath(relPath, roots)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}

	startLine := 1
	if v, ok := args["startLine"]; ok {
		if n, ok := v.(float64); ok && n > 0 {
			startLine = int(n)
		} else if n, ok := v.(int); ok && n > 0 {
			startLine = n
		}
	}
	lineCount := auditDefaultLineCount
	if v, ok := args["lineCount"]; ok {
		if n, ok := v.(float64); ok && n > 0 {
			lineCount = int(n)
		} else if n, ok := v.(int); ok && n > 0 {
			lineCount = n
		}
	}
	if lineCount > auditMaxLineCount {
		lineCount = auditMaxLineCount
	}
	if startLine < 1 {
		startLine = 1
	}

	// 检查文件大小
	fi, err := os.Stat(abs)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 读取文件失败 " + err.Error()}
	}
	if fi.Size() > auditMaxFileBytes {
		return ToolResult{Success: false, Output: fmt.Sprintf("错误: 文件过大（%d 字节 > %d 字节），拒绝读取", fi.Size(), auditMaxFileBytes)}
	}
	if fi.IsDir() {
		return ToolResult{Success: false, Output: "错误: 路径指向目录（请使用 list_audit_files 列出）"}
	}

	f, err := os.Open(abs)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 打开文件失败 " + err.Error()}
	}
	defer f.Close()

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("文件: %s（%d 字节，起始行 %d，行数 %d）\n", relPath, fi.Size(), startLine, lineCount))
	sb.WriteString("---\n")

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	cur := 0
	emitted := 0
	for scanner.Scan() {
		cur++
		if cur < startLine {
			continue
		}
		if emitted >= lineCount {
			sb.WriteString(fmt.Sprintf("...（已达返回行数上限 %d，后续内容可用 startLine=%d 继续读取）\n", lineCount, startLine+lineCount))
			break
		}
		sb.WriteString(fmt.Sprintf("%d\t%s\n", cur, scanner.Text()))
		emitted++
	}
	if err := scanner.Err(); err != nil {
		sb.WriteString(fmt.Sprintf("\n(读取中断: %v)\n", err))
	}
	if emitted == 0 {
		sb.WriteString("(起始行超出文件总行数)\n")
	}
	return ToolResult{Success: true, Output: sb.String()}
}

// tokenizeQuery 搜索分词（2026-09-01）：按空格/逗号/制表符切分、转小写、去重、丢弃单字符噪声词。
// 返回空切片表示无可用的关键字（调用方回退整串匹配）。
func tokenizeQuery(q string) []string {
	fields := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '，' || r == '\n' || r == '\r'
	})
	seen := make(map[string]struct{}, len(fields))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	return out
}

// lineMatchesTokens 判断一行是否命中全部分词（AND 语义，不区分大小写）
func lineMatchesTokens(lineLower string, tokens []string) bool {
	for _, t := range tokens {
		if !strings.Contains(lineLower, t) {
			return false
		}
	}
	return true
}

// executeSearchAuditCode search_audit_code 工具（跨文件搜索：默认分词关键字 AND，is_regex=true 时正则）
func executeSearchAuditCode(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.auditRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "提示: 本任务未关联代码审计包"}
	}
	pattern := argsGetString(args, "pattern")
	if pattern == "" {
		return ToolResult{Success: false, Output: "错误: pattern 参数为空"}
	}

	// 匹配器：默认分词关键字（自动 AND），is_regex=true 时按 Go 正则
	useRegex := argsGetBool(args, "is_regex", false)
	var re *regexp.Regexp
	var tokens []string
	if useRegex {
		var err error
		re, err = regexp.Compile(pattern)
		if err != nil {
			return ToolResult{Success: false, Output: "错误: 正则无效 " + err.Error()}
		}
	} else {
		tokens = tokenizeQuery(pattern)
		if len(tokens) == 0 {
			// 分词结果为空（极端情况）：回退为整串小写包含匹配
			tokens = []string{strings.ToLower(pattern)}
		}
	}

	// 行匹配闭包（统一入口，扫描循环不感知模式差异）
	matchLine := func(line string) bool {
		if useRegex {
			return re.MatchString(line)
		}
		return lineMatchesTokens(strings.ToLower(line), tokens)
	}
	modeDesc := fmt.Sprintf("分词关键字 AND %v", tokens)
	if useRegex {
		modeDesc = "正则 " + pattern
	}

	extFilter := map[string]bool{}
	if exts := strings.TrimSpace(argsGetString(args, "extensions")); exts != "" {
		for _, e := range strings.Split(exts, ",") {
			e = strings.TrimSpace(e)
			if e == "" {
				continue
			}
			if !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			extFilter[strings.ToLower(e)] = true
		}
	}

	type hit struct {
		file    string
		lineNo  int
		content string
	}
	hits := make([]hit, 0, auditMaxSearchResults)
	totalMatches := 0
	var truncated bool

scanLoop:
	for _, root := range roots {
		_ = filepath.Walk(root, func(p string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if info.IsDir() {
				name := info.Name()
				if name == ".git" || name == "node_modules" || name == "vendor" || name == ".idea" || name == ".vscode" {
					return filepath.SkipDir
				}
				return nil
			}
			if info.Size() > auditMaxFileBytes {
				return nil
			}
			if len(extFilter) > 0 {
				if !extFilter[strings.ToLower(filepath.Ext(p))] {
					return nil
				}
			}
			rel, _ := filepath.Rel(root, p)
			if rel == "" {
				return nil
			}
			// 二进制文件启发式：含 NUL 字节即视为二进制，跳过
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer f.Close()
			scanner := bufio.NewScanner(f)
			scanner.Buffer(make([]byte, 64*1024), 1024*1024)
			lineNo := 0
			for scanner.Scan() {
				lineNo++
				line := scanner.Text()
				if matchLine(line) {
					totalMatches++
					if len(hits) < auditMaxSearchResults {
						hits = append(hits, hit{file: filepath.ToSlash(rel), lineNo: lineNo, content: line})
					} else {
						truncated = true
					}
				}
			}
			return nil
		})
		if truncated {
			break scanLoop
		}
	}

	if len(hits) == 0 {
		return ToolResult{Success: true, Output: fmt.Sprintf("无匹配（模式: %s；可尝试减少分词/换用更常见的关键字）", modeDesc)}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("共 %d 命中（%s）", totalMatches, modeDesc))
	if truncated {
		sb.WriteString(fmt.Sprintf("（仅展示前 %d 条）", auditMaxSearchResults))
	}
	sb.WriteString(":\n")
	for _, h := range hits {
		sb.WriteString(fmt.Sprintf("%s:%d: %s\n", h.file, h.lineNo, truncateText(h.content, 500)))
	}
	return ToolResult{Success: true, Output: sb.String()}
}

// executeAuditFindings audit_findings 工具：list / detail / update 三种 action
// update 时回写 Status/AiNote；随结果上报供 GUI 展示
func executeAuditFindings(_ context.Context, args map[string]any, s *Session) ToolResult {
	findings := s.auditFindingsSnapshot()
	if len(findings) == 0 {
		return ToolResult{Success: false, Output: "提示: 本任务无代码审计粗筛发现（AuditFindings 为空）。"}
	}
	action := argsGetString(args, "action")
	switch action {
	case "list":
		return auditFindingsList(findings)
	case "detail":
		id := argsGetString(args, "id")
		if id == "" {
			return ToolResult{Success: false, Output: "错误: detail action 必填 id"}
		}
		return auditFindingsDetail(findings, id)
	case "update":
		id := argsGetString(args, "id")
		status := argsGetString(args, "status")
		if id == "" || status == "" {
			return ToolResult{Success: false, Output: "错误: update action 必填 id 与 status"}
		}
		return auditFindingsUpdate(s, id, status, argsGetString(args, "note"), auditPocEvidence{
			Method:   argsGetString(args, "poc_method"),
			URL:      argsGetString(args, "poc_url"),
			Request:  argsGetString(args, "poc_request"),
			Response: argsGetString(args, "poc_response"),
			Status:   argsGetInt(args, "poc_status", 0),
			Verified: argsGetBool(args, "poc_verified", false),
		})
	default:
		return ToolResult{Success: false, Output: "错误: action 必须是 list / detail / update"}
	}
}

func auditFindingsList(findings []conf.AiAuditFinding) ToolResult {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("共 %d 条代码审计候选（按等级倒序）：\n", len(findings)))
	for _, f := range findings {
		level := "?"
		switch f.RiskLevel {
		case 4:
			level = "严重"
		case 3:
			level = "高危"
		case 2:
			level = "中危"
		case 1:
			level = "低危"
		}
		status := f.Status
		if status == "" {
			status = conf.AiAuditFindingPending
		}
		sb.WriteString(fmt.Sprintf("- id=%s [%s] 规则=%s 文件=%s:%d 状态=%s\n", f.Id, level, f.RuleName, f.File, f.Line, status))
	}
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
}

func auditFindingsDetail(findings []conf.AiAuditFinding, id string) ToolResult {
	for _, f := range findings {
		if f.Id == id {
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("=== Finding %s ===\n", f.Id))
			sb.WriteString(fmt.Sprintf("规则: %s (%s)\n", f.RuleName, f.RuleIde))
			level := fmt.Sprintf("%d", f.RiskLevel)
			switch f.RiskLevel {
			case 4:
				level = "严重(4)"
			case 3:
				level = "高危(3)"
			case 2:
				level = "中危(2)"
			case 1:
				level = "低危(1)"
			}
			sb.WriteString(fmt.Sprintf("等级: %s\n", level))
			if f.CweId != "" {
				sb.WriteString(fmt.Sprintf("CWE: %s\n", f.CweId))
			}
			sb.WriteString(fmt.Sprintf("语言: %s\n", f.Language))
			sb.WriteString(fmt.Sprintf("位置: %s:%d-%d\n", f.File, f.Line, f.EndLine))
			sb.WriteString(fmt.Sprintf("状态: %s\n", f.Status))
			if f.AiNote != "" {
				sb.WriteString(fmt.Sprintf("备注: %s\n", f.AiNote))
			}
			sb.WriteString(fmt.Sprintf("Snippet: %s\n", f.Snippet))
			if f.MatchText != "" && f.MatchText != f.Snippet {
				sb.WriteString(fmt.Sprintf("Match: %s\n", f.MatchText))
			}
			return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
		}
	}
	return ToolResult{Success: false, Output: fmt.Sprintf("错误: 找不到 id=%s 的 finding", id)}
}

func auditFindingsUpdate(s *Session, id, status, note string, ev auditPocEvidence) ToolResult {
	// 状态词归一（2026-09-17）：协议常量是 uncertain（conf.AiAuditFindingUncertain），而 GUI 的发现
	// 列表按 need_more_info 渲染「存疑」。两个写法都接受，统一落库为 GUI 认识的 need_more_info，
	// 避免"模型写 uncertain → 界面显示成未完成/已完成"的静默错位。
	switch strings.TrimSpace(status) {
	case "uncertain":
		status = "need_more_info"
		fallthrough
	case "confirmed", "false_positive", "need_more_info":
	default:
		return ToolResult{Success: false, Output: "错误: status 必须是 confirmed / false_positive / need_more_info（存疑等价写法 uncertain）"}
	}
	ok := s.updateAuditFinding(id, status, note)
	if !ok {
		return ToolResult{Success: false, Output: fmt.Sprintf("错误: 找不到 id=%s 的 finding", id)}
	}
	out := fmt.Sprintf("OK: id=%s 状态已置 %s", id, status)
	// 实测证据回填（2026-09-20）：AI 用 http_request 等工具实测后把真实请求/响应一并回传，
	// 写入 finding 的 Poc* 字段（详见 verify_common.go 该节）。**必须在下面 hasPacket 判定之前**，
	// 否则刚回填的报文不参与"是否立即上报"的判断。
	if ev.given() {
		if !s.setAuditFindingEvidence(id, ev) {
			return ToolResult{Success: false, Output: fmt.Sprintf("错误: 找不到 id=%s 的 finding（证据未回填）", id)}
		}
		if f, found := s.findAuditFinding(id); found {
			switch {
			case f.PocVerified == 1:
				out += "；已回填实测报文（实测成功，面板可复现）"
			case auditFindingHasPacket(f):
				out += "；已回填实测报文（未确证可利用，面板可复现；按未验证成功记录）"
			default:
				// 只给了 URL/状态码没给请求报文：不足以复现，如实说明而不是假装有证据
				out += "；已记录实测信息，但**未提供 poc_request**，报文页签仍为空（请补 poc_request 才能复现）"
			}
		}
	}
	// 发现即上报已移除（2026-09-16 收紧口径）：标记 confirmed 的瞬间 POC 必然还没跑，
	// 此时上报**没有任何报文**——扫描结果树里会出现「代码审计发现未包含 HTTP 报文」的条目，
	// 用户无法据此复现、也无法判断是否误报（用户实测反馈）。
	//
	// 现在进扫描结果的唯一前提是**有真实发送并抓取到的 POC 报文**，因此 confirmed 不再触发上报：
	//   · 任务级自动 POC → 验证成功后由控制器 aiPushVerifiedAuditFindings 自动推送（带报文）；
	//   · 手动「AI 验证」→ CaVerifyResult 回传后推送（带报文）；
	//   · 会话收尾 reconcile → 对「已实测且有报文」的 confirmed 发现补报。
	// 未实测的 confirmed 发现保留在「代码审计结果」面板，人工可先跑 AI 验证构建 POC 再推送。
	if status == "confirmed" {
		if f, found := s.findAuditFinding(id); found && auditFindingHasPacket(f) {
			// 已带真实报文（例如 AI 先跑了 POC 再标 confirmed）→ 立即上报，避免会话提前终止时丢失
			if done, info := reportAuditFindingNow(s, f, "代码审计 POC 已实测（AI 标记 confirmed）"); done {
				out += "；已上报扫描结果 → " + info
			} else {
				out += "；上报扫描结果失败：" + info
			}
		} else {
			// 无报文的 confirmed = **仅源码判定**。措辞必须点明这一点并给出补齐办法：
			// 用户看到的就是这条结论，含糊的"暂不入扫描结果"会被读成"系统漏了报文"。
			out += "；已标记确认（**仅源码判定，无实测报文**：结果面板的请求/响应页签会显示为空，" +
				"且按「扫描结果只收录可复现漏洞」口径暂不入扫描结果。" +
				"若你已实测过这条，请带 poc_url/poc_request/poc_response 重新 update 一次；" +
				"否则可让用户在面板点「AI 验证」构建 POC）"
		}
	}
	return ToolResult{Success: true, Output: out}
}
