package knowledge

import "testing"

func TestPackLoadsAndLooksUp(t *testing.T) {
	p, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	srcs := p.Sources()
	if len(srcs) != 2 || srcs[0].Source != "cwe" || srcs[0].Entries != 956 || srcs[1].Entries != 133 {
		t.Fatalf("sources=%+v", srcs)
	}
	// ID 精确命中
	got := p.Lookup("cwe", "cwe-89", 5)
	if len(got) != 1 || got[0].ID != "CWE-89" {
		t.Fatalf("cwe-89 lookup=%+v", got)
	}
	// 纯数字按编号匹配
	if got = p.Lookup("", "79", 5); len(got) != 1 || got[0].ID != "CWE-79" {
		t.Fatalf("79 lookup=%+v", got)
	}
	// 关键词：名称命中在前；limit 生效
	got = p.Lookup("wstg", "auth", 3)
	if len(got) != 3 {
		t.Fatalf("wstg auth len=%d", len(got))
	}
	if got = p.Lookup("cwe", "the product", 500); len(got) != Limit {
		t.Fatalf("limit 应截到 %d，实际 %d", Limit, len(got))
	}
	// Has
	for _, c := range [][2]string{{"cwe", "89"}, {"", "wstg-apit-01"}, {"", "CWE-142748"}, {"wstg", "cwe-89"}} {
		want := c[1] != "CWE-142748" && !(c[0] == "wstg" && c[1] == "cwe-89")
		if p.Has(c[0], c[1]) != want {
			t.Errorf("Has(%q,%q) 应为 %v", c[0], c[1], want)
		}
	}
	if got = p.Lookup("attack", "x", 5); got != nil {
		t.Fatal("未知来源应返回 nil")
	}
	if got = p.Lookup("cwe", "", 5); got != nil {
		t.Fatal("空查询应返回 nil")
	}
}
