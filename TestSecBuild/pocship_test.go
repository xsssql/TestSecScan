package main

// pocship_test.go —— 「发布包随包带内置 POC 模板库」的护栏（2026-10-20，见 pocship.go / CLAUDE.md 3.695）
//
// 由来：自举（控制器内嵌整库 + 空目录才释放）已按用户要求下线，改为"发布包带 poc/yaml、
// 内网部署直接拷贝 poc 目录"。这两条最容易在后续重构里静默失效：
//   ① 有人把 stagePocYaml 的调用挪到 sanitizeStage 之后 → 刚拷进去的模板被清理步骤删掉；
//   ② 有人把 `Controller/poc/yaml` 加进「暂不打包」清单 → 包里有目录没内容（同样是空库）。

import (
	"os"
	"path/filepath"
	"testing"
)

// TestStagePocYamlCopiesTree 拷贝必须递归完整（含子目录）且落在 Controller/poc/yaml
func TestStagePocYamlCopiesTree(t *testing.T) {
	repo := t.TempDir()
	stage := t.TempDir()
	src := filepath.Join(repo, filepath.FromSlash(pocYamlRepoRel))
	for _, rel := range []string{"vuln-000007.yaml", "cve/vuln-cve-2021-44228.yaml", "unauth/vuln-unauth-001.yaml"} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("VulnIde: x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	n, err := stagePocYaml(repo, stage)
	if err != nil {
		t.Fatalf("拷贝失败: %v", err)
	}
	if n != 3 {
		t.Errorf("拷贝文件数应为 3，实际 %d", n)
	}
	for _, rel := range []string{"vuln-000007.yaml", "cve/vuln-cve-2021-44228.yaml", "unauth/vuln-unauth-001.yaml"} {
		p := filepath.Join(stage, filepath.FromSlash(pocYamlStageRel), filepath.FromSlash(rel))
		if !fileExists(p) {
			t.Errorf("发布包内缺少 %s", p)
		}
	}
}

// TestStagePocYamlRefusesEmptyLibrary 库缺失/为空必须**构建失败**，不允许打出没有模板的包
func TestStagePocYamlRefusesEmptyLibrary(t *testing.T) {
	repo := t.TempDir()
	stage := t.TempDir()
	if _, err := stagePocYaml(repo, stage); err == nil {
		t.Error("内置库不存在时应报错（宁可构建失败，也不要打出没有模板的控制器）")
	}
	if err := os.MkdirAll(filepath.Join(repo, filepath.FromSlash(pocYamlRepoRel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := stagePocYaml(repo, stage); err == nil {
		t.Error("内置库为空目录时应报错")
	}
}

// TestPocYamlNotInExcludeList 「随包带」与「暂不打包」清单不能冲突（否则拷完就被删）
func TestPocYamlNotInExcludeList(t *testing.T) {
	for _, p := range notPackagedYetPaths {
		if p == pocYamlStageRel {
			t.Fatalf("「暂不打包」清单里不该出现 %s：stagePocYaml 刚拷进去就会被清理步骤删掉（包里有目录没内容）", p)
		}
	}
	// 目录字典仍应留在清单里（启动时自建，不需要进包）——防"顺手全放开"
	found := false
	for _, p := range notPackagedYetPaths {
		if p == "Controller/poc/pathScanTemplate" {
			found = true
		}
	}
	if !found {
		t.Error("Controller/poc/pathScanTemplate 应继续留在「暂不打包」清单（目录字典由控制器启动时自建）")
	}
}

// TestStageComponentsStagesPocBeforeSanitize 源码级护栏：拷贝必须发生在清理之前
//
// 顺序反了不会报任何错，只会让发布包里的 poc/yaml 空空如也（用户装机后 POC 列表为空）。
func TestStageComponentsStagesPocBeforeSanitize(t *testing.T) {
	src, err := os.ReadFile("guibuild.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	copyIdx := indexOf(s, "stagePocYaml(")
	cleanIdx := indexOf(s, "sanitizeStage(stageDir)")
	if copyIdx < 0 || cleanIdx < 0 {
		t.Fatalf("找不到 stagePocYaml/sanitizeStage 调用（实现被重构了？同步本护栏）: copy=%d clean=%d", copyIdx, cleanIdx)
	}
	if copyIdx > cleanIdx {
		t.Error("stagePocYaml 必须在 sanitizeStage 之前调用：清理是按清单删除，顺序反了会把刚拷进去的模板删掉")
	}
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
