package aiAgent

import (
	"strings"
	"testing"

	conf "github.com/AiAgent/confType"
)

// TestSystemToolsRegistry 校验 5 个系统融合工具都已注册到工具表（2026-09-01）
func TestSystemToolsRegistry(t *testing.T) {
	tools := systemTools()
	wantNames := []string{
		"get_vuln_list",
		"get_vuln_detail",
		"list_scan_nodes",
		"request_vuln_verify",
		"list_audit_rules",
	}
	got := make(map[string]*Tool)
	for _, tool := range tools {
		got[tool.Name] = tool
	}
	for _, n := range wantNames {
		if _, ok := got[n]; !ok {
			t.Errorf("系统融合工具缺失: %s", n)
		}
	}
	// 校验关键字段填充
	for _, tool := range tools {
		if tool.Execute == nil {
			t.Errorf("工具 %s 缺 Execute", tool.Name)
		}
		if tool.Description == "" {
			t.Errorf("工具 %s 缺 Description", tool.Name)
		}
		// 系统工具统一 PermSafe（只读/派单）
		if tool.Perm != PermSafe {
			t.Errorf("工具 %s 应为 PermSafe，实际 %d", tool.Name, tool.Perm)
		}
		// 必须含示例（Description 含"调用示例"或"示例"）
		if !strings.Contains(tool.Description, "示例") {
			t.Errorf("工具 %s 描述缺少调用示例", tool.Name)
		}
		// list_scan_nodes / 类似无参工具可以 properties 为空，其他工具必须有 properties
		params, _ := tool.Parameters["properties"].(map[string]any)
		if len(params) == 0 && tool.Name != "list_scan_nodes" {
			t.Errorf("工具 %s Parameters.properties 为空", tool.Name)
		}
	}
}

// TestSystemToolsInBuildToolRegistry 校验 buildToolRegistry 已注册系统融合工具
func TestSystemToolsInBuildToolRegistry(t *testing.T) {
	all := buildToolRegistry()
	got := make(map[string]bool)
	for _, tool := range all {
		got[tool.Name] = true
	}
	for _, n := range []string{"get_vuln_list", "get_vuln_detail", "list_scan_nodes", "request_vuln_verify", "list_audit_rules"} {
		if !got[n] {
			t.Errorf("buildToolRegistry 未注册系统工具: %s", n)
		}
	}
}

// TestSystemQueryConstants 校验 AiSystemQuery 常量与控制器侧镜像一致
func TestSystemQueryConstants(t *testing.T) {
	// 与 TestSecController/config/AiAgent.go 的 AiSysQryXxx 完全一致
	if conf.AiSysQryVulnList != "vuln_list" {
		t.Errorf("AiSysQryVulnList 期望 vuln_list，实际 %s", conf.AiSysQryVulnList)
	}
	if conf.AiSysQryVulnDetail != "vuln_detail" {
		t.Errorf("AiSysQryVulnDetail 期望 vuln_detail，实际 %s", conf.AiSysQryVulnDetail)
	}
	if conf.AiSysQryScanNodeList != "scan_node_list" {
		t.Errorf("AiSysQryScanNodeList 期望 scan_node_list，实际 %s", conf.AiSysQryScanNodeList)
	}
	if conf.AiSysQryRequestVerify != "request_verify" {
		t.Errorf("AiSysQryRequestVerify 期望 request_verify，实际 %s", conf.AiSysQryRequestVerify)
	}
	if conf.AiSysQryAuditRules != "audit_rules" {
		t.Errorf("AiSysQryAuditRules 期望 audit_rules，实际 %s", conf.AiSysQryAuditRules)
	}
	// 指令常量校验
	if conf.AiCmdSystemQuery != "AiSystemQuery" {
		t.Errorf("AiCmdSystemQuery 期望 AiSystemQuery，实际 %s", conf.AiCmdSystemQuery)
	}
	if conf.AiCmdSystemQueryResult != "AiSystemQueryResult" {
		t.Errorf("AiCmdSystemQueryResult 期望 AiSystemQueryResult，实际 %s", conf.AiCmdSystemQueryResult)
	}
}
