package aiAgent

import (
	"context"
	"fmt"
	"strings"

	"github.com/AiAgent/aiAgent/knowledge"
)

// ============================================================================
// knowledge_lookup —— 内嵌 CWE / WSTG 查询工具（2026-12-19 新增，借鉴 ARTEX knowledge_lookup）
// ============================================================================
// 数据是编进二进制的知识包（见 knowledge/）：MITRE CWE 956 条 + OWASP WSTG 133 条。
// 只读、零网络、不触碰目标。用途：上报前确认 CWE 编号真实存在、按弱点类别取官方描述、
// 查某类测试对应的 WSTG 条目。描述是截断的短文本，全文见返回的 url。
// ============================================================================

func knowledgeLookupTool() *Tool {
	return &Tool{
		Name: "knowledge_lookup",
		Description: "查询内置的安全分类知识库（只读、不联网）：MITRE CWE 弱点分类（956 条）与 OWASP WSTG Web 安全测试指南（133 条）。" +
			"按编号精确查（如 CWE-89、WSTG-ATHN-01），或按关键词查名称/描述。返回编号、名称、类别、简短描述与官方链接。\n" +
			"【何时用】① report_vuln 填 cwe_id 前确认编号存在且类别对得上（库里核对不上的编号会被提示复核）；" +
			"② 需要某类弱点的标准定义来写漏洞描述或判断测试思路；③ 想知道某类测试在 WSTG 里的标准条目。\n" +
			"【不要用】它不返回利用方法、不含 CVE、不反映目标是否存在该弱点。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"source": map[string]any{"type": "string", "description": "cwe / wstg；留空两个来源都查"},
				"query":  map[string]any{"type": "string", "description": "编号（CWE-89、WSTG-ATHN-01）或关键词（如 sql、authentication）"},
				"limit":  map[string]any{"type": "integer", "description": "最多返回条数（默认 5，上限 20）"},
			},
			"required": []string{"query"},
		},
		Perm:    PermSafe,
		Execute: executeKnowledgeLookup,
	}
}

// executeKnowledgeLookup knowledge_lookup 工具入口
func executeKnowledgeLookup(_ context.Context, args map[string]any, _ *Session) ToolResult {
	query := strings.TrimSpace(argsGetString(args, "query"))
	if query == "" {
		return ToolResult{Success: false, Output: "错误: query 必填（编号如 CWE-89，或关键词如 sql）"}
	}
	source := strings.ToLower(strings.TrimSpace(argsGetString(args, "source")))
	if source != "" && source != "cwe" && source != "wstg" {
		return ToolResult{Success: false, Output: "错误: source 只能是 cwe、wstg 或留空"}
	}
	limit := argsGetInt(args, "limit", 5)
	if limit <= 0 {
		limit = 5
	}
	p, err := knowledge.Default()
	if err != nil {
		return ToolResult{Success: false, Output: "知识库不可用: " + err.Error()}
	}
	entries := p.Lookup(source, query, limit)
	if len(entries) == 0 {
		return ToolResult{Success: true, Output: fmt.Sprintf("知识库里没有匹配「%s」的条目。%s", query, knowledgeLookupHint(source))}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "共 %d 条：\n", len(entries))
	for _, e := range entries {
		sb.WriteString("- " + e.ID + " " + e.Name)
		if len(e.Category) > 0 {
			sb.WriteString("（" + strings.Join(e.Category, "/") + "）")
		}
		if e.Description != "" {
			sb.WriteString("：" + strings.ReplaceAll(e.Description, "\n", " "))
			if e.Truncated {
				sb.WriteString("…")
			}
		}
		if e.URL != "" {
			sb.WriteString("\n  " + e.URL)
		}
		sb.WriteString("\n")
	}
	return ToolResult{Success: true, Output: sb.String()}
}

func knowledgeLookupHint(source string) string {
	switch source {
	case "cwe":
		return "CWE 编号请写成 CWE-<数字>；可以只传数字或关键词。"
	case "wstg":
		return "WSTG 编号形如 WSTG-<类别>-<两位数字>，也可以传关键词。"
	}
	return "可以换关键词，或用 source 指定 cwe / wstg。"
}

// filterKnownCwe 把「CWE-89,CWE-2006」形式的标注拆成（内置库里有的, 没有的）。
// 库只是 CWE 视图 1000 的 956 条，"没有"不等于编号非法，调用方只做提示不做丢弃。
func filterKnownCwe(ids string) (known, unknown []string) {
	p, err := knowledge.Default()
	if err != nil {
		return strings.Split(ids, ","), nil // 知识库不可用时不做过滤，保持原样
	}
	for _, id := range strings.Split(ids, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if p.Has("cwe", id) {
			known = append(known, id)
		} else {
			unknown = append(unknown, id)
		}
	}
	return known, unknown
}
