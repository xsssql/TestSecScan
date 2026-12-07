package confType

import "strings"

// DeepCopyVulnFormYamlList 通过漏洞Id直接深拷贝Poc，内部带锁conf.LTask
//
// ⚠️ 2026-09-20 修复：**必须判断 map 是否命中**。
// 原实现直接 `src := GConf.POC.GoPoc[v]` —— map 未命中时 Go 返回**零值结构体**（不报错、不为 nil），
// 而零值 `VulnFormYaml` 的 `Enabled=false` / `Name=""`，于是下游 `scanVuln.NewScanner` 会打印
// `POC [] 未启用，跳过扫描` —— 把「**本地库没有这个 POC**」伪装成「POC 被禁用」，
// 真实原因（POC 同步还没跑完 / 同步失败 / ID 对不上）被完全掩盖，用户无从下手。
// 实测场景：控制器刚下发 16 个 POC、节点本地库还是空的，扫描就开始跑
// → 15 个 yaml POC 全被静默跳过 → 扫完 0 漏洞，日志却只说"未启用"。
//
// 现在：未命中的 ID **跳过并汇总告警**（下游拿到零值表单本来也会被 NewScanner 拒绝，
// 行为等价但日志诚实），并点名缺了哪几个 ID。
func DeepCopyVulnFormYamlList(vulnIde []string) []VulnFormYaml {
	allPoc := make([]VulnFormYaml, 0, len(vulnIde))
	LTask.Lock()
	defer LTask.Unlock()

	var missing []string
	var disabled []string
	for _, v := range vulnIde {
		src, ok := GConf.POC.GoPoc[v]
		if !ok {
			missing = append(missing, v)
			continue
		}

		// 停用 POC 提前跳过（2026-11-22 联调）：控制器侧 GetScanPoc 已按 Enabled 过滤下发，
		// 这里兜底拦住旧任务配置/手工构造清单里残留的停用 ID——不再让它们流到 NewScanner
		// 逐条打 ERROR（实测一个任务 414 条"POC [...] 未启用"刷屏），汇总一条 WARN 即可。
		if !src.Enabled {
			disabled = append(disabled, v)
			continue
		}

		// 先复制结构体本身
		dst := src

		// 深拷贝 RequestConfigs
		if src.RequestConfigs != nil {
			dst.RequestConfigs = make([]RequestConfig, len(src.RequestConfigs))
			copy(dst.RequestConfigs, src.RequestConfigs)
		}

		// 深拷贝 MatchRules
		if src.MatchRules != nil {
			dst.MatchRules = make([]MatchRule, len(src.MatchRules))
			copy(dst.MatchRules, src.MatchRules)
		}

		allPoc = append(allPoc, dst)
	}

	if len(missing) > 0 {
		// 本地 POC 库缺少本任务要扫的 POC[%d/%d]个,已跳过;缺失ID: %s
		LogWarn(LogOption{LangKey: "scan.CopyData-01"}, "", len(missing), len(vulnIde), strings.Join(missing, ","))
	}

	if len(disabled) > 0 {
		// 本任务清单里有 %d 个处于停用状态的 POC,已跳过;停用ID: %s
		LogWarn(LogOption{LangKey: "scan.CopyData-02"}, "", len(disabled), strings.Join(disabled, ","))
	}

	return allPoc
}
