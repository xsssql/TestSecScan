package aiAgent

import (
	"encoding/json"
	"os"
	"sync"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// CaRulesStore —— 代码审计规则集的本地缓存与内存态（2026-08-30 新增）
// ============================================================================
// 设计目标：代码审计粗筛在 AiAgent 内完成，规则不应依赖每次任务随行才有——
//   1. 控制器在 AiAgent 注册成功后与规则增/删/改后全量下发（conf.AiCmdCaRules="SetCaRules"，
//      载荷 conf.CaRulesSync{RulesHash, RuleSet}）；
//   2. AiAgent 比对 RulesHash 与本地缓存（AiConfig/ca_rules_cache.json）：
//      哈希一致 → 规则没变，直接从缓存读入内存（不重复落盘）；
//      哈希变化或内存为空 → 用新数据覆盖缓存文件并更新内存；
//   3. 进程启动时预加载缓存，控制器尚未下发前也能拿到上一份规则；
//   4. 任务快照（task.AuditRuleSet）优先级高于本缓存：快照是任务级固化，缓存是节点级兜底。
// ============================================================================

// caRulesMu 保护 caRulesMemory（规则集内存态）
var caRulesMu sync.Mutex

// caRulesMemory 当前生效的规则集（注册下发/缓存加载；nil=尚未拿到）
var caRulesMemory *conf.AiAuditRuleSet

// caRulesHashPath 本地缓存文件路径（GetDIr()+"AiConfig/ca_rules_cache.json"）
var caRulesHashPath = ""

// LoadCaRulesCache 进程启动时预加载本地规则缓存（文件不存在/损坏静默忽略）
func LoadCaRulesCache() {
	caRulesHashPath = conf.GetDIr() + "AiConfig/ca_rules_cache.json"
	data, err := os.ReadFile(caRulesHashPath)
	if err != nil {
		return // 首次运行无缓存，等控制器下发
	}
	var cache conf.CaRulesSync
	if err := json.Unmarshal(data, &cache); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.CaRulesStore-01"}, "", err)
		return
	}
	if cache.RuleSet == nil || len(cache.RuleSet.Rules) == 0 {
		return
	}
	caRulesMu.Lock()
	caRulesMemory = cache.RuleSet
	caRulesMu.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "ai.CaRulesStore-02"}, "",
		len(cache.RuleSet.Rules), shortHash(cache.RulesHash))
}

// ApplyCaRulesSync 处理控制器下发的规则集同步（aiFun/TCPData.go 转发）
// RulesHash 是控制器对规则集内容计算的聚合指纹（内容不变→哈希不变）：
// 与本地缓存哈希一致且内存已有 → 规则没变化，直接用缓存/内存；
// 否则全量更新内存并落盘新缓存。传输完整性由 TCP 帧 CRC32 保证。
func ApplyCaRulesSync(data []byte) {
	var syncData conf.CaRulesSync
	if err := json.Unmarshal(data, &syncData); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.CaRulesStore-03"}, "", err)
		return
	}
	if syncData.RulesHash == "" || syncData.RuleSet == nil {
		return // 控制器组装失败等异常载荷，忽略
	}

	caRulesMu.Lock()
	defer caRulesMu.Unlock()

	// 哈希与缓存/内存一致 → 规则没变化，无需任何动作（"没变化就不重传落盘"的语义）
	if caRulesMemory != nil && caRulesHash == syncData.RulesHash {
		return
	}

	changed := caRulesMemory == nil || caRulesHash != syncData.RulesHash
	caRulesMemory = syncData.RuleSet
	caRulesHash = syncData.RulesHash

	// 全量落盘新缓存（下次启动直接读缓存，无需等待控制器）
	if changed {
		if err := writeCaRulesCache(syncData); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.CaRulesStore-04"}, "", err)
		}
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.CaRulesStore-05"}, "",
		len(syncData.RuleSet.Rules), len(syncData.RuleSet.Suppress), shortHash(syncData.RulesHash))
}

// GetCaRulesSnapshot 返回当前生效的规则集快照（nil=尚未拿到；返回副本切片引用由调用方只读使用）
// 用途：任务未随行规则快照时的节点级兜底（audit 引擎任务快照优先）。
func GetCaRulesSnapshot() *conf.AiAuditRuleSet {
	caRulesMu.Lock()
	defer caRulesMu.Unlock()
	return caRulesMemory
}

// caRulesHash 当前内存规则集对应的哈希（caRulesMu 保护）
var caRulesHash = ""

// writeCaRulesCache 把同步载荷整体写入本地缓存 JSON
func writeCaRulesCache(syncData conf.CaRulesSync) error {
	if caRulesHashPath == "" {
		caRulesHashPath = conf.GetDIr() + "AiConfig/ca_rules_cache.json"
	}
	_ = os.MkdirAll(conf.GetDIr()+"AiConfig", 0o755)
	data, err := json.Marshal(syncData)
	if err != nil {
		return err
	}
	return os.WriteFile(caRulesHashPath, data, 0o644)
}

// shortHash 哈希缩略展示（日志用）
func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}
