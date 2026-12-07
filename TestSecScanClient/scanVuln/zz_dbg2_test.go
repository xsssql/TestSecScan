package scanVuln

import (
	"regexp"
	"testing"
)

func TestZZDbgRegex(t *testing.T) {
	// 直接编译语料 4575 的正则，逐段定位哪条分支命中
	re := loadRepairedConfigRule(t)
	sample := `$.ajax({data: {"user_username": user_username, "user_password": user_password}});`
	t.Logf("整体命中=%v", re.MatchString(sample))

	// 逐分支探测
	R1 := `(?:password|passwd|pwd|db_password)[a-z0-9_]*['"\)\]` + "`" + `]*\s*[:,=]\s*(?:"[^"]{2,}"|'[^']{2,}'|[^\s'"<>{}]*[0-9$@!%*#?&/\-_.=+][^\s'"<>{}]*)`
	R2 := `(?:(?:db_[a-z0-9_]+|datasource|jdbc:|app_key|api_key|secret_key|access_key|private_key)[a-z0-9_]*['"\)\]` + "`" + `]*\s*[:,=]|(?:username|user)[a-z0-9_]*['"\)\]` + "`" + `]*\s*[:,=]\s*(?:"[^"]{2,}"|'[^']{2,}'|[^\s'"<>{}]*[0-9$@!%*#?&/\-_.=+][^\s'"<>{}]*))`
	r1, e1 := regexp.Compile("(?i)" + R1)
	r2, e2 := regexp.Compile("(?i)" + R2)
	if e1 != nil {
		t.Logf("R1 编译失败: %v", e1)
		return
	}
	if e2 != nil {
		t.Logf("R2 编译失败: %v", e2)
		return
	}
	if m := r1.FindString(sample); m != "" {
		t.Logf("R1 命中: %q", m)
	}
	if m := r2.FindString(sample); m != "" {
		t.Logf("R2 命中: %q", m)
	}
}
