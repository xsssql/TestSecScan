package aiAgent

import "testing"

// R7：report_vuln 的 cwe_id 规整
func TestNormalizeCweID(t *testing.T) {
	cases := map[string]string{
		"CWE-89":                   "CWE-89",
		"cwe-89":                   "CWE-89",
		"89":                       "CWE-89",
		"89, 2006 | cwe-22；CWE-89": "CWE-89,CWE-2006,CWE-22",
		"  ":                       "",
		"CWE-abc, 795, --":         "CWE-795",
	}
	for in, want := range cases {
		if got := normalizeCweID(in); got != want {
			t.Errorf("normalizeCweID(%q) = %q, want %q", in, got, want)
		}
	}
	// 工具 schema 与处理函数都带上 cwe_id
	present := false
	for p := range reportVulnTool().Parameters["properties"].(map[string]any) {
		if p == "cwe_id" {
			present = true
		}
	}
	if !present {
		t.Error("report_vuln schema 缺 cwe_id")
	}
}
