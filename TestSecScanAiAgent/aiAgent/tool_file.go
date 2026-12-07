package aiAgent

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// tool_file —— 沙盒文件工具组（2026-09-01 新增）
// ============================================================================
// 用途：让 AI 具备通用的文件查找/读取/上下文定位/写入能力，覆盖两类场景：
//   1. 代码审计包（AuditPackageDirs，任务随行源码包）内的检索与精读；
//   2. 会话专属沙盒目录（GetDIr()/ai_sandbox/<SessionId>/），可读可写，
//      供 AI 落地中间产物（payload 脚本、提取结果、笔记等）。
// 安全约束：
//   - 读范围 = 审计包根 + 会话沙盒目录（resolveAuditPath 前缀校验，拒绝穿越/符号链接逃逸）；
//   - 写范围 = 仅会话沙盒目录（file_write，完全用户确认级 PermConfirm）；
//   - 输出统一 truncateText 截断防 token 爆炸；返回相对路径（正斜杠，模型友好）。
// ============================================================================

// fileMaxWriteBytes 单次 file_write 写入内容上限（与读取上限一致，防刷盘）
const fileMaxWriteBytes = 5 * 1024 * 1024

// fileTools 文件工具组（注册进 buildToolRegistry）
func fileTools() []*Tool {
	return []*Tool{
		{
			Name: "file_list",
			Description: "列出本会话可访问的全部文件（代码审计包 + 会话沙盒目录）的相对路径树，按字母排序。\n" +
				"可传 subdir 限定子目录（相对沙盒根）。用于了解审计包/沙盒结构、找到目标文件后用 file_read 精读。\n" +
				"【沙盒根】= 任务随行的代码审计包目录 + 本会话专属沙盒目录 `ai_sandbox/<SessionId>/`。\n" +
				"【跳过】`.git` `node_modules` `vendor` `.idea` `.vscode` 等大目录；单文件 >5MB 跳过。\n\n" +
				"【调用示例】\n" +
				"  列出全部：`{\"subdir\":\"\"}`\n" +
				"  限定子目录：`{\"subdir\":\"src/main/java\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"subdir": map[string]any{"type": "string", "description": "可选，相对沙盒根的子目录（空=全部），如 `src/main/java`；不能含 `..` 或绝对路径"},
				},
			},
			Perm:    PermSafe, // 只读
			Execute: executeFileList,
		},
		{
			Name: "file_search",
			Description: "按文件名分词查找沙盒内文件（不搜内容）。\n" +
				"【分词】pattern 自动按空格/逗号切分；文件相对路径须命中全部分词（AND，不区分大小写），如 `controller login java` 匹配 `LoginController.java`。\n" +
				"【返回】最多 50 条相对路径，截断时返回提示。\n\n" +
				"【调用示例】\n" +
				"  找 Spring 控制器：`{\"pattern\":\"Controller java\"}`\n" +
				"  找数据库连接配置：`{\"pattern\":\"database yml config\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern": map[string]any{"type": "string", "description": "文件名分词关键字（空格/逗号分隔，AND 语义）"},
				},
				"required": []string{"pattern"},
			},
			Perm:    PermSafe, // 只读
			Execute: executeFileSearch,
		},
		{
			Name: "file_read",
			Description: "读取沙盒内指定文件的一段内容（按行切片，默认 200 行，上限 500 行，带行号输出）。\n" +
				"【path】必须先经 file_list/file_search 拿到的相对路径；拒绝绝对路径与 `..` 穿越。\n" +
				"【单文件上限】5MB（超出直接拒绝读取）。\n\n" +
				"【调用示例】\n" +
				"  读前 200 行：`{\"path\":\"src/main/java/UserController.java\"}`\n" +
				"  读 100-150 行：`{\"path\":\"src/main/java/UserController.java\",\"startLine\":100,\"lineCount\":50}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":      map[string]any{"type": "string", "description": "文件相对路径（file_list/file_search 返回的路径）"},
					"startLine": map[string]any{"type": "integer", "description": "起始行号（1-based，默认 1）"},
					"lineCount": map[string]any{"type": "integer", "description": "返回行数（默认 200，上限 500）"},
				},
				"required": []string{"path"},
			},
			Perm:    PermSafe, // 只读
			Execute: executeFileRead,
		},
		{
			Name: "file_context",
			Description: "读取指定文件的某一行上下文（前后各 contextLines 行，默认 10，上限 50，带行号）。\n" +
				"用于在 search_audit_code / file_search 命中后快速看命中点周边代码，不必整段 file_read。\n\n" +
				"【调用示例】\n" +
				"  看 123 行前后 10 行：`{\"path\":\"src/main/java/UserController.java\",\"line\":123}`\n" +
				"  看 456 行前后 30 行：`{\"path\":\"src/main/java/UserController.java\",\"line\":456,\"contextLines\":30}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":         map[string]any{"type": "string", "description": "文件相对路径"},
					"line":         map[string]any{"type": "integer", "description": "中心行号（1-based）"},
					"contextLines": map[string]any{"type": "integer", "description": "前后各取行数（默认 10，上限 50）"},
				},
				"required": []string{"path", "line"},
			},
			Perm:    PermSafe, // 只读
			Execute: executeFileContext,
		},
		{
			Name: "file_write",
			Description: "把文本内容写入本会话专属沙盒目录（**仅限** `ai_sandbox/<SessionId>/` 内，不可写审计包与沙盒外路径）。\n" +
				"用于落地中间产物：payload 列表、提取结果、笔记、脚本草稿等。写审计包或沙盒外路径会被拒绝。\n" +
				"【危险动作】写操作 = 完全用户确认级（开启人工确认时需用户批准；无人值守任务按 unattendedPolicy 处理）。\n" +
				"【大小上限】单次 5MB。\n" +
				"【content 格式】支持三种模式（优先级：content_hex > content_b64 > content）：\n" +
				"  1) content_hex='0x414243' / content_hex='hex:414243' : 十六进制字节（推荐，零转义）\n" +
				"  2) content_b64='base64:SGVsbG8=' : base64 编码（中文字符友好）\n" +
				"  3) content='UTF-8 文本' : 普通文本；可写代码/JSON 等。\n\n" +
				"【调用示例】\n" +
				"  写报告草稿：`{\"path\":\"notes/findings.md\",\"content\":\"# 漏洞分析\\n...\"}`\n" +
				"  写 POC 脚本（hex 编码避免转义）：`{\"path\":\"scripts/poc.js\",\"content_hex\":\"0x636f6e736f6c652e6c6f672827746573742729\"}`\n" +
				"  追加 payload 列表：`{\"path\":\"notes/payloads.txt\",\"content\":\"' OR 1=1--\\nadmin'--\\n\",\"append\":true}`" +
				ContentToolCallFallbackHint,
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":        map[string]any{"type": "string", "description": "目标相对路径（相对会话沙盒根，如 `notes/findings.md`）；父目录不存在会自动创建"},
					"content":     map[string]any{"type": "string", "description": "要写入的文本内容（UTF-8，上限 5MB）；与 content_hex/content_b64 互斥（hex/b64 优先）"},
					"content_hex": map[string]any{"type": "string", "description": "可选，content 的十六进制字节编码（推荐用于二进制/复杂脚本，零转义问题）。支持 '0x' 或 'hex:' 前缀；优先级最高"},
					"content_b64": map[string]any{"type": "string", "description": "可选，content 的 base64 编码（中文字符友好）。前缀必须为 'base64:'；优先级低于 content_hex"},
					"append":      map[string]any{"type": "boolean", "description": "可选，true=追加到文件末尾；缺省 false=覆盖"},
				},
				"required": []string{"path"},
			},
			Perm:    PermConfirm,
			Execute: executeFileWrite,
		},
	}
}

// fileSandboxRoots 本会话可读的根目录列表（审计包根 + 会话沙盒目录）
// 会话沙盒目录不存在时惰性创建（首次调用任何文件工具时落地）。
func (s *Session) fileSandboxRoots() []string {
	roots := s.auditRoots()
	sandbox := s.fileSandboxDir()
	if sandbox != "" {
		_ = os.MkdirAll(sandbox, 0o755) // 已存在时为 no-op
		roots = append(roots, sandbox)
	}
	return roots
}

// fileSandboxDir 会话专属沙盒目录（绝对路径，空=取目录失败）
func (s *Session) fileSandboxDir() string {
	if strings.TrimSpace(s.Task.SessionId) == "" {
		return ""
	}
	return filepath.Join(conf.GetDIr(), "ai_sandbox", s.Task.SessionId)
}

// executeFileList file_list 工具（复用审计包文件树收集，扩大到沙盒根）
func executeFileList(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.fileSandboxRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "错误: 无可访问的文件根目录（未关联审计包且沙盒目录不可用）"}
	}
	subdir := argsGetString(args, "subdir")

	var sb strings.Builder
	total := 0
	for i, root := range roots {
		files, err := collectAuditFiles(root, subdir)
		if err != nil {
			sb.WriteString(fmt.Sprintf("=== 根 #%d: %s ===\n(读取失败: %v)\n\n", i+1, root, err))
			continue
		}
		total += len(files)
		sb.WriteString(fmt.Sprintf("=== 根 #%d: %s (共 %d 个文件) ===\n", i+1, root, len(files)))
		sb.WriteString(truncateText(strings.Join(files, "\n"), maxObservationBody))
		sb.WriteString("\n\n")
	}
	if total == 0 {
		sb.WriteString("(沙盒内暂无文件)")
	}
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
}

// executeFileSearch file_search 工具（按文件名分词查找，不读文件内容）
func executeFileSearch(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.fileSandboxRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "错误: 无可访问的文件根目录"}
	}
	pattern := argsGetString(args, "pattern")
	if pattern == "" {
		return ToolResult{Success: false, Output: "错误: pattern 参数为空"}
	}
	tokens := tokenizeQuery(pattern)
	if len(tokens) == 0 {
		tokens = []string{strings.ToLower(pattern)}
	}

	type nameHit struct {
		root string
		rel  string
	}
	hits := make([]nameHit, 0, auditMaxSearchResults)
	var truncated bool
scanLoop:
	for _, root := range roots {
		files, err := collectAuditFiles(root, "")
		if err != nil {
			continue
		}
		for _, rel := range files {
			// 相对路径整体（含目录）做分词 AND 匹配，让 "controller login" 也能命中子路径
			if lineMatchesTokens(strings.ToLower(rel), tokens) {
				if len(hits) < auditMaxSearchResults {
					hits = append(hits, nameHit{root: root, rel: rel})
				} else {
					truncated = true
					break scanLoop
				}
			}
		}
	}

	if len(hits) == 0 {
		return ToolResult{Success: true, Output: fmt.Sprintf("无匹配文件（分词: %v）。可尝试减少关键字或用 file_list 浏览全部文件", tokens)}
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("共 %d 个匹配文件（分词: %v）", len(hits), tokens))
	if truncated {
		sb.WriteString(fmt.Sprintf("（仅展示前 %d 条）", auditMaxSearchResults))
	}
	sb.WriteString(":\n")
	for _, h := range hits {
		sb.WriteString(h.rel + "\n")
	}
	return ToolResult{Success: true, Output: strings.TrimRight(sb.String(), "\n")}
}

// executeFileRead file_read 工具（跨审计包+沙盒的按行读取）
func executeFileRead(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.fileSandboxRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "错误: 无可访问的文件根目录"}
	}
	relPath := argsGetString(args, "path")
	if relPath == "" {
		return ToolResult{Success: false, Output: "错误: path 参数为空"}
	}
	_, abs, err := resolveAuditPath(relPath, roots)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error() + "（先用 file_list/file_search 确认路径）"}
	}

	startLine, lineCount := fileReadRange(args)
	out, err := readFileLines(abs, relPath, startLine, lineCount)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	return ToolResult{Success: true, Output: out}
}

// executeFileContext file_context 工具（取某行前后 N 行上下文）
func executeFileContext(_ context.Context, args map[string]any, s *Session) ToolResult {
	roots := s.fileSandboxRoots()
	if len(roots) == 0 {
		return ToolResult{Success: false, Output: "错误: 无可访问的文件根目录"}
	}
	relPath := argsGetString(args, "path")
	center := argsGetInt(args, "line", 0)
	if relPath == "" || center < 1 {
		return ToolResult{Success: false, Output: "错误: path 与 line(≥1) 参数必填"}
	}
	ctxLines := argsGetInt(args, "contextLines", 10)
	if ctxLines <= 0 {
		ctxLines = 10
	}
	if ctxLines > 50 {
		ctxLines = 50
	}

	_, abs, err := resolveAuditPath(relPath, roots)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	startLine := center - ctxLines
	if startLine < 1 {
		startLine = 1
	}
	lineCount := ctxLines*2 + 1
	out, err := readFileLines(abs, relPath, startLine, lineCount)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: " + err.Error()}
	}
	header := fmt.Sprintf("=== %s 第 %d 行前后 %d 行上下文 ===\n", relPath, center, ctxLines)
	return ToolResult{Success: true, Output: header + out}
}

// executeFileWrite file_write 工具（仅限会话沙盒目录内，完全用户确认级）
func executeFileWrite(_ context.Context, args map[string]any, s *Session) ToolResult {
	relPath := strings.TrimSpace(argsGetString(args, "path"))
	if relPath == "" {
		return ToolResult{Success: false, Output: "错误: path 参数为空"}
	}

	// 2026-09-02 v2：content 解析支持三种模式（content_hex > content_b64 > content）
	var content string
	if hexStr := strings.TrimSpace(argsGetString(args, "content_hex")); hexStr != "" {
		decoded, ok := ParseHexOrBase64(hexStr)
		if !ok {
			return ToolResult{Success: false, Output: "错误: content_hex 格式无效（必须以 0x 或 hex: 开头）"}
		}
		content = decoded
	} else if b64Str := strings.TrimSpace(argsGetString(args, "content_b64")); b64Str != "" {
		decoded, ok := ParseHexOrBase64(b64Str)
		if !ok {
			return ToolResult{Success: false, Output: "错误: content_b64 格式无效（必须以 base64: 开头）"}
		}
		content = decoded
	} else {
		content = argsGetString(args, "content")
	}
	if len(content) > fileMaxWriteBytes {
		return ToolResult{Success: false, Output: fmt.Sprintf("错误: 内容过大（%d 字节 > %d 字节上限）", len(content), fileMaxWriteBytes)}
	}

	sandbox := s.fileSandboxDir()
	if sandbox == "" {
		return ToolResult{Success: false, Output: "错误: 会话沙盒目录不可用（SessionId 为空）"}
	}
	// 仅允许写入沙盒目录内（复用路径校验，拒绝 ../、绝对路径、符号链接逃逸）
	_, abs, err := resolveAuditPath(relPath, []string{sandbox})
	if err != nil {
		return ToolResult{Success: false, Output: "错误: path 必须是相对会话沙盒根的子路径（不可写审计包与沙盒外）: " + err.Error()}
	}

	// 目标父目录不存在则创建（仍在沙盒内，安全）
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return ToolResult{Success: false, Output: "错误: 创建目录失败 " + err.Error()}
	}

	appendMode := argsGetBool(args, "append", false)
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if appendMode {
		flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
	}
	f, err := os.OpenFile(abs, flags, 0o644)
	if err != nil {
		return ToolResult{Success: false, Output: "错误: 打开文件失败 " + err.Error()}
	}
	defer f.Close()

	if _, err := f.WriteString(content); err != nil {
		return ToolResult{Success: false, Output: "错误: 写入失败 " + err.Error()}
	}
	action := "写入"
	if appendMode {
		action = "追加"
	}
	return ToolResult{Success: true, Output: fmt.Sprintf("已%s %d 字节到沙盒文件 %s", action, len(content), relPath)}
}

// fileReadRange 解析 file_read 的 startLine/lineCount 参数（默认 1/200，行数上限 auditMaxLineCount）
func fileReadRange(args map[string]any) (startLine, lineCount int) {
	startLine = argsGetInt(args, "startLine", 1)
	lineCount = argsGetInt(args, "lineCount", auditDefaultLineCount)
	if lineCount > auditMaxLineCount {
		lineCount = auditMaxLineCount
	}
	if lineCount < 1 {
		lineCount = auditDefaultLineCount
	}
	if startLine < 1 {
		startLine = 1
	}
	return startLine, lineCount
}

// readFileLines 按行读取文件切片（带行号输出，统一大小/目录校验）
func readFileLines(abs, relPath string, startLine, lineCount int) (string, error) {
	fi, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("读取文件失败 %v", err)
	}
	if fi.IsDir() {
		return "", fmt.Errorf("路径指向目录（请用 file_list 列出）")
	}
	if fi.Size() > auditMaxFileBytes {
		return "", fmt.Errorf("文件过大（%d 字节 > %d 字节），拒绝读取", fi.Size(), auditMaxFileBytes)
	}

	f, err := os.Open(abs)
	if err != nil {
		return "", fmt.Errorf("打开文件失败 %v", err)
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
	return sb.String(), nil
}
