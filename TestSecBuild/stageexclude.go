// stageexclude.go —— 发布包「暂不打包」清单与清理（2026-10-04 新增）
//
// 【需求背景（用户原话）】全局扫描过滤规则「打包的时候这些规则暂时先不打包进去，
// 后续我改完再打包进去」。
//
// 【现状事实】`stageComponents` 只把三端**可执行文件** + manifest 拷进 staging 目录，
// 控制器 `CtlConfig/scanFilterRules.json`、扫描节点 `ScanConfig/scanFilterRules.json`、
// 以及云端规则同步产生的 `CtlConfig/filterRule/cloud_archive.json` 本来就不会进包
// （发布 zip 实测只有三个 exe + manifest）。
//
// 【为什么还要这份显式清单】"本来就不会进包"是**隐式**结论，靠的是"拷贝范围恰好很窄"。
// 一旦将来有人为了预置配置把 `CtlConfig/`、`ScanConfig/` 整目录拷进 staging（或新增
// extraResources/extraFiles 映射），规则文件就会**静默**进入发布包——而用户此刻明确要求
// **不要**打包。故把这条约束变成显式的、打包前强制执行的删除步骤 + 回归测试（
// TestScanFilterRulesNotPackaged），让"改坏了"在构建期就暴露，而不是等用户在安装包
// 里看到一坨规则文件。
//
// 【后续要打包进去时怎么做】
//  1. 从 notPackagedYetPaths 里删掉对应条目；
//  2. 若还需要"出厂即带一份整理好的规则"，改成显式预置：
//     把整理好的规则文件放进仓库受控目录，在 stageComponents 里显式 copyFile 到
//     `Controller/CtlConfig/scanFilterRules.json`（节点侧会在注册时按指纹从控制器同步，
//     无需各自预置），并同步更新 TestScanFilterRulesNotPackaged。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// notPackagedYetPaths 相对 staging 根目录的「暂不打包」路径。
//
// 每一项可以是文件（精确匹配）或目录（整目录删除）。匹配时统一用 `/` 分隔的斜杠路径比较，
// 与宿主无关；大小写按 Windows 口径忽略（打包在 Windows 上最常用，且这些文件名都是固定小写）。
var notPackagedYetPaths = []string{
	// 控制器：本地全局扫描过滤规则（用户/云端同步得到，属运行态数据）
	"Controller/CtlConfig/scanFilterRules.json",
	// 控制器：云端规则同步缓存与已同步版本元数据（运行态）
	"Controller/CtlConfig/filterRule",
	// 扫描节点：本地规则缓存（注册时由控制器按指纹下发，不应预置）
	"ScanNode/ScanConfig/scanFilterRules.json",
	// AiAgent：本地规则缓存（同上）
	"AiAgent/AiConfig/scanFilterRules.json",
	// 控制器：云端目录字典同步缓存（同类运行态数据，同样不预置）
	"Controller/CtlConfig/dirDict",
	// 控制器：目录字典内置全量模版（启动时自动重建，属运行态）
	"Controller/poc/pathScanTemplate",
	// 控制器：云端代码审计规则同步缓存与已同步版本元数据（运行态）
	"Controller/CtlConfig/caRule",
	// 控制器：云端误报（抑制）规则同步缓存与已同步版本元数据（运行态）
	"Controller/CtlConfig/caSuppress",
	// 控制器：云端提示词组同步缓存与已同步版本元数据（运行态）
	"Controller/CtlConfig/promptGroup",
	// 控制器：云端技能库同步缓存与已同步版本元数据（运行态）
	"Controller/CtlConfig/skill",
	// AiAgent：代码审计规则集本地缓存（注册时由控制器下发，属运行态）
	"AiAgent/AiConfig/ca_rules_cache.json",
	// AiAgent：代码审计 WASM 运行时释放目录（启动时按需释放，属运行态）
	"AiAgent/AiConfig/auditwasm",
}

// sanitizeStage 删除 staging 目录下「暂不打包」的文件/目录，返回实际删除的条目数。
//
// 幂等：路径不存在时跳过（当前 staging 只放 exe，本步骤为 0 删除是预期结果）。
// 任何删除失败都返回错误——宁可构建失败，也不要打出一个混入运行态数据的包。
func sanitizeStage(stageRoot string) (int, error) {
	removed := 0
	for _, rel := range notPackagedYetPaths {
		target := filepath.Join(stageRoot, filepath.FromSlash(rel))
		st, err := os.Stat(target)
		if err != nil {
			if os.IsNotExist(err) {
				continue // 本就不存在（当前常态）：无需处理
			}
			return removed, fmt.Errorf("检查暂不打包路径失败 %s: %w", rel, err)
		}
		if err := os.RemoveAll(target); err != nil {
			return removed, fmt.Errorf("删除暂不打包路径失败 %s: %w", rel, err)
		}
		kind := "文件"
		if st.IsDir() {
			kind = "目录"
		}
		fmt.Printf("  [pack] 按「暂不打包」清单移除%s: %s\n", kind, rel)
		removed++
	}
	return removed, nil
}

// isNotPackagedYet 判断某个相对路径是否命中「暂不打包」清单（供回归测试使用）。
// 命中规则：与该条目完全相等，或位于该条目目录之下。
func isNotPackagedYet(rel string) bool {
	norm := strings.ToLower(strings.TrimPrefix(filepath.ToSlash(rel), "/"))
	for _, item := range notPackagedYetPaths {
		want := strings.ToLower(strings.Trim(item, "/"))
		if norm == want || strings.HasPrefix(norm, want+"/") {
			return true
		}
	}
	return false
}
