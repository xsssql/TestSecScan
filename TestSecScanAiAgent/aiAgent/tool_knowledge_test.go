package aiAgent

import (
	"strings"
	"testing"
)

// 内嵌 CWE/WSTG（第三轮 T4）：工具可查、白名单强制保留、report_vuln 提示库里核对不上的 CWE。
func TestKnowledgeLookupTool(t *testing.T) {
	if knowledgeLookupTool().Perm != PermSafe {
		t.Fatal("knowledge_lookup 应为 PermSafe（不触碰目标）")
	}
	r := executeKnowledgeLookup(nil, map[string]any{"query": "CWE-89"}, nil)
	if !r.Success || !strings.Contains(r.Output, "CWE-89") || !strings.Contains(r.Output, "SQL") {
		t.Fatalf("按编号查失败: %+v", r)
	}
	r = executeKnowledgeLookup(nil, map[string]any{"source": "wstg", "query": "WSTG-ATHN"}, nil)
	if !r.Success || !strings.Contains(r.Output, "WSTG-ATHN-01") {
		t.Fatalf("按 WSTG 前缀查失败: %+v", r)
	}
	if r = executeKnowledgeLookup(nil, map[string]any{"query": ""}, nil); r.Success {
		t.Fatal("空 query 应报错")
	}
	if r = executeKnowledgeLookup(nil, map[string]any{"source": "attack", "query": "x"}, nil); r.Success {
		t.Fatal("未知 source 应报错")
	}
	r = executeKnowledgeLookup(nil, map[string]any{"source": "cwe", "query": "no-such-weakness-xyz"}, nil)
	if !r.Success || !strings.Contains(r.Output, "没有匹配") {
		t.Fatalf("无匹配应成功返回提示: %+v", r)
	}
}

func TestFilterKnownCwe(t *testing.T) {
	known, unknown := filterKnownCwe("CWE-89,CWE-99999,CWE-79")
	if strings.Join(known, ",") != "CWE-89,CWE-79" || strings.Join(unknown, ",") != "CWE-99999" {
		t.Fatalf("known=%v unknown=%v", known, unknown)
	}
	// 内置库不是全集：我方示例编号 CWE-2006 也查不到——所以调用方只提示、不丢弃
	if known, unknown = filterKnownCwe("CWE-2006"); len(known) != 0 || len(unknown) != 1 {
		t.Fatalf("CWE-2006 应落在 unknown: %v %v", known, unknown)
	}
	if known, unknown = filterKnownCwe("CWE-142748"); len(known) != 0 || len(unknown) != 1 {
		t.Fatalf("库里没有时应全部落在 unknown: %v %v", known, unknown)
	}
}

// 技能白名单下 knowledge_lookup 必须保留（否则技能限定任务里模型看不到它）
func TestKnowledgeLookupAlwaysAllowed(t *testing.T) {
	if getToolByName(filterToolsByWhitelist(buildToolRegistry(), []string{"http_request"}), "knowledge_lookup") == nil {
		t.Fatal("knowledge_lookup 应被白名单强制保留")
	}
}

func TestKnowledgeLookupInRegistry(t *testing.T) {
	for _, tool := range buildToolRegistry() {
		if tool.Name == "knowledge_lookup" {
			return
		}
	}
	t.Fatal("工具表里没有 knowledge_lookup")
}
