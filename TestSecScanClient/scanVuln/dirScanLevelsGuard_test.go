package scanVuln

// dirScanLevelsGuard_test.go —— 根路径/空路径 URL 的目录裂变护栏（2026-12-15）。
//
// 用户口径：批量导入的根路径行（http://10.10.10.10，URL 字段 = "/"）在 POC 扫描时
// 不得拼出 `http://10.10.10.10//thinkphp` 这种双斜杠地址。
//
// 拼接链约定（两处必须同源，改任何一处都要跑本文件）：
//   1. DirScanLevels（本文件锁形态）：URL="/" / "" → 只产出域名根一趟 ["/"]；
//      路径行 "/app/index.php" → ["/", "/app/"]（域名根 + 各级目录，自顶向下）。
//   2. Scanner.templateBaseURL / absolutizeRequestPath（scanner.go）：交界处只保留一个 '/'
//      —— baseDir="/" 经 TrimSuffix 变 ""，`scheme://host` + `/thinkphp` 恒为单斜杠。
//      yaml 引擎趟前缀、目录浏览引擎（base + TrimPrefix(dictPath, "/")）、GUI canonicalJoin
//      均同一口径；禁止任何调用点回退成"裸字符串相加"。

import "testing"

func TestDirScanLevelsRootPathStaysSingleSlash(t *testing.T) {
	for _, raw := range []string{"/", ""} {
		got := DirScanLevels(raw)
		if len(got) != 1 || got[0] != "/" {
			t.Errorf("DirScanLevels(%q) = %v，根路径/空路径只应产出域名根一趟 [\"/\"]（多趟会在根目录重复扫描）", raw, got)
		}
	}
}

func TestDirScanLevelsPathRowsUnchanged(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{"/app/index.php", []string{"/", "/app/"}},
		{"/a/b/c.jsp", []string{"/", "/a/", "/a/b/"}},
		{"/api/users", []string{"/", "/api/", "/api/users/"}},
	}
	for _, c := range cases {
		got := DirScanLevels(c.raw)
		if len(got) != len(c.want) {
			t.Fatalf("DirScanLevels(%q) = %v，期望 %v", c.raw, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("DirScanLevels(%q)[%d] = %q，期望 %q", c.raw, i, got[i], c.want[i])
			}
		}
		// 每一级都以单 "/" 开头、以 "/" 结尾——交界拼接点（TrimSuffix 后）不会产生 //
		for _, lv := range got {
			if !stringHasSingleLeadingSlash(lv) {
				t.Errorf("DirScanLevels(%q) 层级 %q 形态非法（必须以单个 / 开头）", c.raw, lv)
			}
		}
	}
}

func stringHasSingleLeadingSlash(s string) bool {
	if len(s) < 2 {
		return s == "/"
	}
	return s[0] == '/' && s[1] != '/' && s[len(s)-1] == '/'
}
