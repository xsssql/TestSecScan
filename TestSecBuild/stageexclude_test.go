// stageexclude_test.go —— 「暂不打包」护栏（2026-10-04 新增）
//
// 背景见 stageexclude.go 顶部注释：用户明确要求全局扫描过滤规则「暂时先不打包进去」。
// 这两条测试把该约束钉死：
//  1. sanitizeStage 真的会把规则文件/目录从 staging 里删掉（且不误删可执行文件）；
//  2. 清单本身覆盖了"将来最可能被顺带拷进包"的那几个位置（控制器/节点/AiAgent + 目录字典）。

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSanitizeStageRemovesNotPackagedFiles 清理动作本身：删规则文件与目录，保留二进制。
func TestSanitizeStageRemovesNotPackagedFiles(t *testing.T) {
	stage := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("建目录失败: %v", err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件失败: %v", err)
		}
	}
	write("Controller/TestSecController.exe", "MZ fake exe")
	write("Controller/CtlConfig/scanFilterRules.json", `{"Enabled":true}`)
	write("Controller/CtlConfig/filterRule/cloud_archive.json", `{"hash":"x"}`)
	write("Controller/CtlConfig/filterRule/cloud.json", `{"hash":"x"}`)
	write("ScanNode/ScanConfig/scanFilterRules.json", `{"Enabled":true}`)
	write("AiAgent/AiConfig/scanFilterRules.json", `{"Enabled":true}`)
	write("Controller/CtlConfig/dirDict/cloud_archive.json", `{"hash":"y"}`)
	write("Controller/poc/pathScanTemplate/default.json", `{"Id":1}`)
	write("Controller/CtlConfig/keepme.yaml", "keep")

	removed, err := sanitizeStage(stage)
	if err != nil {
		t.Fatalf("清理失败: %v", err)
	}
	if removed == 0 {
		t.Fatal("应至少删除一条（规则文件/目录）")
	}

	// 应被删除
	for _, rel := range []string{
		"Controller/CtlConfig/scanFilterRules.json",
		"Controller/CtlConfig/filterRule", // 整目录
		"ScanNode/ScanConfig/scanFilterRules.json",
		"AiAgent/AiConfig/scanFilterRules.json",
		"Controller/CtlConfig/dirDict",
		"Controller/poc/pathScanTemplate",
	} {
		if _, err := os.Stat(filepath.Join(stage, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("应已删除: %s", rel)
		}
	}
	// 不应被删除
	for _, rel := range []string{
		"Controller/TestSecController.exe",
		"Controller/CtlConfig/keepme.yaml",
	} {
		if _, err := os.Stat(filepath.Join(stage, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("不应被删除: %s (%v)", rel, err)
		}
	}

	// 幂等：再跑一次不应报错
	if _, err := sanitizeStage(stage); err != nil {
		t.Fatalf("重复清理应幂等: %v", err)
	}
}

// TestScanFilterRulesNotPackaged 清单覆盖度：规则文件（含嵌套目录内的）必须命中。
func TestScanFilterRulesNotPackaged(t *testing.T) {
	mustCover := []string{
		"Controller/CtlConfig/scanFilterRules.json",
		"Controller/CtlConfig/filterRule/cloud_archive.json",
		"Controller/CtlConfig/filterRule/cloud.json",
		"ScanNode/ScanConfig/scanFilterRules.json",
		"AiAgent/AiConfig/scanFilterRules.json",
		"Controller/CtlConfig/dirDict/cloud_archive.json",
		"Controller/poc/pathScanTemplate/default.json",
	}
	for _, rel := range mustCover {
		if !isNotPackagedYet(rel) {
			t.Errorf("未命中「暂不打包」清单（会把运行态规则带进发布包）: %s", rel)
		}
	}
	// 反向：三端可执行文件不能被误判（否则构建产物会被清空）
	for _, rel := range []string{
		"Controller/TestSecController.exe",
		"ScanNode/TestSecScanClient.exe",
		"AiAgent/TestSecScanAiAgent.exe",
		"manifest.json",
		"Controller/CtlConfig/instance.json",
	} {
		if isNotPackagedYet(rel) {
			t.Errorf("被误判为「暂不打包」（会导致发布包缺文件）: %s", rel)
		}
	}
}

// TestNotPackagedYetPathsAreRelative 清单项必须是相对路径（绝对路径会删到 staging 之外）。
func TestNotPackagedYetPathsAreRelative(t *testing.T) {
	for _, rel := range notPackagedYetPaths {
		if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
			t.Errorf("「暂不打包」清单项必须为相对路径: %s", rel)
		}
		if rel != filepath.ToSlash(rel) {
			t.Errorf("「暂不打包」清单项必须用 `/` 分隔: %s", rel)
		}
	}
}

// TestCodeAuditRulesNotPackaged 代码审计规则相关的运行态文件必须在「暂不打包」清单里。
//
// 2026-10-04 用户要求："打包的时候这些规则暂时先不打包进去，后续我改完再打包进去"。
// 除了运行态文件（这里），内置规则包本身由构建标签 `no_audit_pack` 排除
// （见 TestControllerExcludesBuiltinAuditPack 与 TestSecController/service/auditpack/auditpack_nopack.go）。
func TestCodeAuditRulesNotPackaged(t *testing.T) {
	mustCover := []string{
		"Controller/CtlConfig/caRule/cloud_archive.json",
		"Controller/CtlConfig/caRule/cloud.json",
		"Controller/CtlConfig/caSuppress/cloud_archive.json",
		"Controller/CtlConfig/caSuppress/cloud.json",
		"Controller/CtlConfig/promptGroup/cloud_archive.json",
		"Controller/CtlConfig/promptGroup/cloud.json",
		"Controller/CtlConfig/skill/cloud_archive.json",
		"Controller/CtlConfig/skill/cloud.json",
		"AiAgent/AiConfig/ca_rules_cache.json",
		"AiAgent/AiConfig/auditwasm/1.2.3/tsaudit.wasm",
	}
	for _, rel := range mustCover {
		if !isNotPackagedYet(rel) {
			t.Errorf("未命中「暂不打包」清单（会把代码审计规则/运行态资源带进发布包）: %s", rel)
		}
	}
	// 反向：三端二进制与 manifest 不能被误判
	for _, rel := range []string{"Controller/TestSecController.exe", "AiAgent/TestSecScanAiAgent.exe", "manifest.json"} {
		if isNotPackagedYet(rel) {
			t.Errorf("被误判为「暂不打包」: %s", rel)
		}
	}
}

// TestControllerExcludesBuiltinAuditPack 控制器组件必须带 `no_audit_pack` 构建标签
// （发布包不内置 3MB 代码审计规则包），且**其它组件不得**带该标签。
//
// 这条护栏的意义：删掉那一行就会静默把规则包重新打进发布包；给别的组件加上则毫无作用
// 却会让读者以为"规则包已被排除"。两者都应在构建期暴露。
func TestControllerExcludesBuiltinAuditPack(t *testing.T) {
	// 控制器必须带这两个"暂不内置"标签；其它组件一概不得带（带了毫无作用却会误导读者）
	required := []string{"no_audit_pack", "no_prompt_pack", "no_skill_pack"}
	tagSet := map[string]bool{}
	for _, tg := range required {
		tagSet[tg] = true
	}
	for _, c := range goComponents {
		if c.Name == CompController {
			for _, tg := range required {
				if !containsStr(c.BuildTags, tg) {
					t.Fatalf("控制器组件必须带构建标签 %s（否则发布包会重新内置规则/提示词数据）", tg)
				}
			}
			continue
		}
		for _, tg := range c.BuildTags {
			if tagSet[tg] {
				t.Errorf("组件 %s 不该带构建标签 %s（该标签只对控制器生效）", c.Name, tg)
			}
		}
	}
}

func containsStr(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
