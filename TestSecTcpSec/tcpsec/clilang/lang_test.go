package clilang

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"":              "",
		"C":             "",
		"POSIX":         "",
		"cn":            "cn",
		"CN":            "cn",
		"zh":            "cn",
		"zh-CN":         "cn",
		"zh_CN.UTF-8":   "cn",
		"zh-Hans-CN":    "cn",
		"zh-TW":         "cn",
		"zh-Hant":       "cn",
		"en":            "en",
		"en-US":         "en",
		"en_GB.UTF-8":   "en",
		"ja-JP":         "ja",
		"ja_JP.UTF-8":   "ja",
		"fr-FR":         "fr",
		"  cn  ":        "cn",
		`"en"`:          "en",
		"'zh_CN.UTF-8'": "cn",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolvePrecedence(t *testing.T) {
	t.Setenv(EnvLang, "")
	if got := Resolve("en"); got != "en" {
		t.Fatalf("Resolve(en) = %q", got)
	}
	if got := Resolve("zh-CN"); got != "cn" {
		t.Fatalf("Resolve(zh-CN) = %q", got)
	}
	// 环境变量优先级最高
	t.Setenv(EnvLang, "cn")
	if got := Resolve("en"); got != "cn" {
		t.Fatalf("env override: Resolve(en) = %q, want cn", got)
	}
	// 系统探测必须返回一个非空语言代码（具体是 cn/en 取决于执行机器，
	// Windows 走 API、不受 LANG=C 影响，故这里不断言具体值）。
	t.Setenv(EnvLang, "")
	if got := Detect(); got == "" {
		t.Fatal("Detect() returned empty")
	}
	// 环境变量可以强制覆盖系统探测
	t.Setenv(EnvLang, "en")
	if got := Detect(); got != "en" {
		t.Fatalf("Detect() with %s=en = %q", EnvLang, got)
	}
}

func TestHelpLang(t *testing.T) {
	for _, code := range []string{"cn", "zh-TW", "zh_CN.UTF-8"} {
		if got := HelpLang(code); got != "cn" {
			t.Fatalf("HelpLang(%q) = %q, want cn", code, got)
		}
	}
	for _, code := range []string{"en", "ja", "fr", ""} {
		if got := HelpLang(code); got != "en" {
			t.Fatalf("HelpLang(%q) = %q, want en", code, got)
		}
	}
}

func TestReadLanguage(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	cases := []struct {
		name string
		path string
		want string
	}{
		{"top level", write("top.yaml", "Language: cn\nctl:\n  x: 1\n"), "cn"},
		{"top level quoted", write("quoted.yaml", "Language: \"en\"\n"), "en"},
		{"nested ai", write("nested.yaml", "ai:\n  Language: en\n  TcpKey: x\n"), "en"},
		{"flat ai", write("flat.yaml", "ai.Language: cn\n"), "cn"},
		{"missing", write("missing.yaml", "ctl:\n  x: 1\n"), ""},
		{"malformed", write("bad.yaml", "a: [\n"), ""},
		{"not exists", filepath.Join(dir, "nope.yaml"), ""},
	}
	for _, c := range cases {
		if got := ReadLanguage(c.path); got != c.want {
			t.Fatalf("%s: ReadLanguage() = %q, want %q", c.name, got, c.want)
		}
	}
}
