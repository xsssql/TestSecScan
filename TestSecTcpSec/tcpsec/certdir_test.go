package tcpsec

// certdir_test.go —— 证书目录归拢与迁移（2026-09-22 新增）
//
// 为什么要有这些护栏：证书目录迁移**失败不会报错**，只会让控制器把 CA 私钥当成"不存在"
// 重新生成一套 CA —— 所有节点证书当场失效、必须重新注册。所以"旧目录必须被搬过去"这件事
// 必须由测试钉死。

import (
	"os"
	"path/filepath"
	"testing"
)

// TestResolveCertDirUsesRunDirForRelative 相对路径必须按运行目录解析（修掉"相对 CWD 漂移"）。
func TestResolveCertDirUsesRunDirForRelative(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)
	got := ResolveCertDir(runDir, "mycerts/node", "scannode", "ScanConfig/certs")
	want := filepath.Join(runDir, "mycerts", "node")
	if got != want {
		t.Fatalf("自定义相对目录应按运行目录解析：期望 %s，实际 %s", want, got)
	}
}

// TestResolveCertDirAbsoluteKeptAsIs 绝对路径是运维显式指定，必须原样保留、不迁移。
func TestResolveCertDirAbsoluteKeptAsIs(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "explicit-certs")
	if got := ResolveCertDir("D:/whatever/", abs, "tcpsec", "CtlConfig/pki"); got != abs {
		t.Fatalf("绝对路径应原样使用：期望 %s，实际 %s", abs, got)
	}
}

// TestResolveCertDirEmptyUsesNewDefault 配置为空 → 新默认 <runDir>/certs/<服务>。
func TestResolveCertDirEmptyUsesNewDefault(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)
	got := ResolveCertDir(runDir, "", "tcpsec", "CtlConfig/pki")
	want := filepath.Join(runDir, "certs", "tcpsec")
	if got != want {
		t.Fatalf("空配置应落到新默认目录：期望 %s，实际 %s", want, got)
	}
}

// TestResolveCertDirLegacyDefaultMigrated 历史默认值必须被识别为"未自定义"并**把旧目录搬过去**。
//
// 这是本次最关键的一条：控制器 PKI 目录里有 CA 私钥，搬不过去就等于换了一套 CA。
func TestResolveCertDirLegacyDefaultMigrated(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)

	// 造出"旧版本留下的" PKI 目录与文件
	oldDir := filepath.Join(runDir, "CtlConfig", "pki")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(oldDir, "ca.key")
	if err := os.WriteFile(caFile, []byte("CA-PRIVATE-KEY"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 老 yaml 里存的正是历史默认值 → 应被识别为未自定义
	got := ResolveCertDir(runDir, "CtlConfig/pki", "tcpsec", "CtlConfig/pki")
	want := filepath.Join(runDir, "certs", "tcpsec")
	if got != want {
		t.Fatalf("历史默认值应改用新默认目录：期望 %s，实际 %s", want, got)
	}

	// ① CA 私钥必须还在（内容不变）
	moved, err := os.ReadFile(filepath.Join(want, "ca.key"))
	if err != nil {
		t.Fatalf("旧目录未被迁移到新位置（CA 私钥丢失会让所有节点证书失效）: %v", err)
	}
	if string(moved) != "CA-PRIVATE-KEY" {
		t.Fatalf("迁移后 CA 私钥内容被改动: %q", moved)
	}
	// ② 旧目录不应再存在（是 rename 不是 copy）
	if _, err := os.Stat(oldDir); err == nil {
		t.Fatal("迁移应是 rename（旧目录不该继续存在）")
	}
}

// TestResolveCertDirLegacyDefaultWithDotSlash "./CtlConfig/apiHttpsCert" 这类带 ./ 的历史默认值
// 也要能识别（filepath.Clean 归一）。
func TestResolveCertDirLegacyDefaultWithDotSlash(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)
	oldDir := filepath.Join(runDir, "CtlConfig", "apiHttpsCert")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "server.crt"), []byte("CERT"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := ResolveCertDir(runDir, "./CtlConfig/apiHttpsCert", "apiHttps", "./CtlConfig/apiHttpsCert")
	want := filepath.Join(runDir, "certs", "apiHttps")
	if got != want {
		t.Fatalf("带 ./ 的历史默认值应改用新默认目录：期望 %s，实际 %s", want, got)
	}
	if b, err := os.ReadFile(filepath.Join(want, "server.crt")); err != nil || string(b) != "CERT" {
		t.Fatalf("旧目录未被迁移: err=%v", err)
	}
}

// TestResolveCertDirDoesNotOverwriteExistingNewDir 新目录已存在时不得覆盖（宁可让运维手工合并）。
func TestResolveCertDirDoesNotOverwriteExistingNewDir(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)
	newDir := filepath.Join(runDir, "certs", "tcpsec")
	if err := os.MkdirAll(newDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "ca.key"), []byte("NEW-CA"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldDir := filepath.Join(runDir, "CtlConfig", "pki")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "ca.key"), []byte("OLD-CA"), 0o600); err != nil {
		t.Fatal(err)
	}

	_ = ResolveCertDir(runDir, "", "tcpsec", "CtlConfig/pki")

	if b, _ := os.ReadFile(filepath.Join(newDir, "ca.key")); string(b) != "NEW-CA" {
		t.Fatalf("新目录已存在时不得被旧目录覆盖，实际内容 %q", b)
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Fatal("新目录已存在时不应动旧目录")
	}
}

// TestResolveCertDirNewDefaultAlsoMigrates 生产调用点传进来的往往是**新默认值**（不是空串）：
//
//	ResolveCertDir(runDir, GetYamlStr("ctl.TcpSec.PKIDir", CertDirRel("tcpsec")), "tcpsec", "CtlConfig/pki")
//
// —— YAML 里没有该键时 GetYamlStr 就返回 "certs/tcpsec"。它必须与空串一样被当成"未自定义"，
// 否则迁移永不执行、控制器会重新生成一套 CA。
//
// 回归：2026-09-22 真实事故 —— 老部署升级后 `CtlConfig/pki` 原样留着，控制器在 `certs/tcpsec`
// 生成了新 CA，GUI 报 `unable to verify the first certificate`（手里还是旧 CA）；
// 扫描节点/AiAgent 因为新目录为空而自动重新注册（引导令牌稳定），于是只有 GUI 连不上。
func TestResolveCertDirNewDefaultAlsoMigrates(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)

	oldDir := filepath.Join(runDir, "CtlConfig", "pki")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "ca.key"), []byte("OLD-CA-PRIVATE-KEY"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 传"新默认值"（= CertDirRel(service)），而不是空串
	got := ResolveCertDir(runDir, CertDirRel("tcpsec"), "tcpsec", "CtlConfig/pki")
	want := filepath.Join(runDir, "certs", "tcpsec")
	if got != want {
		t.Fatalf("新默认值应落到同一目录：期望 %s，实际 %s", want, got)
	}
	if b, err := os.ReadFile(filepath.Join(want, "ca.key")); err != nil || string(b) != "OLD-CA-PRIVATE-KEY" {
		t.Fatalf("传新默认值时旧目录也必须被迁移（否则等于换了一套 CA）: err=%v 内容=%q", err, b)
	}
	if _, err := os.Stat(oldDir); err == nil {
		t.Fatal("迁移应是 rename（旧目录不该继续存在）")
	}

	// API HTTPS 同款：带 ./ 的历史默认值 + 传新默认值
	runDir2 := t.TempDir() + string(filepath.Separator)
	oldAPI := filepath.Join(runDir2, "CtlConfig", "apiHttpsCert")
	if err := os.MkdirAll(oldAPI, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldAPI, "server.crt"), []byte("API-CERT"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = ResolveCertDir(runDir2, CertDirRel("apiHttps"), "apiHttps", "./CtlConfig/apiHttpsCert", "CtlConfig/apiHttpsCert")
	if b, err := os.ReadFile(filepath.Join(runDir2, "certs", "apiHttps", "server.crt")); err != nil || string(b) != "API-CERT" {
		t.Fatalf("apiHttps 传新默认值时旧目录也必须被迁移: err=%v 内容=%q", err, b)
	}
}

// TestResolveCertDirCustomRelativeStillNotMigrated 真正的自定义相对路径（既不是历史默认值、
// 也不是新默认值）不得触发迁移 —— 运维显式指定时要原样使用。
func TestResolveCertDirCustomRelativeStillNotMigrated(t *testing.T) {
	runDir := t.TempDir() + string(filepath.Separator)
	oldDir := filepath.Join(runDir, "CtlConfig", "pki")
	if err := os.MkdirAll(oldDir, 0o700); err != nil {
		t.Fatal(err)
	}
	got := ResolveCertDir(runDir, "myown/certs", "tcpsec", "CtlConfig/pki")
	if want := filepath.Join(runDir, "myown", "certs"); got != want {
		t.Fatalf("自定义相对路径应原样解析：期望 %s，实际 %s", want, got)
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Fatal("自定义路径不得搬动历史目录")
	}
}

// TestCertDirRel 目录命名契约：certs/<服务>（服务名是四端共享的约定，改了要四端同步）。
func TestCertDirRel(t *testing.T) {
	cases := map[string]string{
		"tcpsec":   "certs/tcpsec",
		"apiHttps": "certs/apiHttps",
		"wasm":     "certs/wasm",
		"scannode": "certs/scannode",
		"aiagent":  "certs/aiagent",
		"gui":      "certs/gui",
	}
	for service, want := range cases {
		if got := CertDirRel(service); got != want {
			t.Errorf("CertDirRel(%q) = %q，期望 %q", service, got, want)
		}
	}
}
