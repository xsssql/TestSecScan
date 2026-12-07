package aiAgent

// ============================================================================
// ToolCatalogStore —— 内置工具多语言目录的本地缓存与内存态（2026-09-29 新增）
// ============================================================================
// 背景：内置工具的描述原文内嵌在本工程 buildToolRegistry（只有中文），GUI「内置工具」页
// 英文界面会显示中文；示例入参此前从未上报（GUI 的 '{}' 只是空值兜底）。
// 数据链路（与 CaRulesStore 审计规则缓存同构）：
//   1. 控制器把多语言事实源（CtlConfig/aiTools/aiTools.json）在本端注册成功后全量下发
//      （conf.AiCmdSetToolCatalog="SetAiToolCatalog"，载荷 conf.AiToolCatalogSync{CatalogHash, Tools}）；
//   2. 本端比对 CatalogHash 与本地缓存（AiConfig/ai_tools_cache.json）：
//      哈希一致且内存已有 → 目录没变，不做任何动作（不重复落盘）；
//      哈希变化或内存为空 → 更新内存表并落盘新缓存；
//   3. 进程启动时预加载缓存：控制器尚未下发（或短暂离线）时也能按上一份目录上报；
//   4. ToolCatalog()（上报 GUI 的工具目录）按工具名合并多语言描述/示例入参；
//      LLM 侧工具描述（llmSchema）不受影响，仍用源码内嵌文本。
// 容错：控制器侧加载失败会下发空 Tools（CatalogHash 为空）——空载荷不覆盖本地缓存，
// 保证已有缓存不被误清（多语言展示是增强能力，宁可保留旧数据）。
// ============================================================================

import (
	"encoding/json"
	"os"
	"sync"

	conf "github.com/AiAgent/confType"
)

// toolCatalogMu 保护 toolCatalogMemory / toolCatalogHash
var toolCatalogMu sync.Mutex

// toolCatalogMemory 多语言目录内存态（键=工具名；nil=尚未拿到）
var toolCatalogMemory map[string]conf.AiToolInfo

// toolCatalogHash 当前内存目录对应的哈希（toolCatalogMu 保护）
var toolCatalogHash = ""

// toolCatalogPath 本地缓存文件路径（GetDIr()+"AiConfig/ai_tools_cache.json"）
var toolCatalogPath = ""

// LoadToolCatalogCache 进程启动时预加载本地目录缓存（文件不存在/损坏静默忽略）
func LoadToolCatalogCache() {
	toolCatalogPath = conf.GetDIr() + "AiConfig/ai_tools_cache.json"
	data, err := os.ReadFile(toolCatalogPath)
	if err != nil {
		return // 首次运行无缓存，等控制器下发
	}
	var syncData conf.AiToolCatalogSync
	if err := json.Unmarshal(data, &syncData); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.ToolCatalogStore-01"}, "", err)
		return
	}
	if len(syncData.Tools) == 0 {
		return
	}
	m := make(map[string]conf.AiToolInfo, len(syncData.Tools))
	for _, t := range syncData.Tools {
		if t.Name == "" {
			continue
		}
		m[t.Name] = t
	}
	toolCatalogMu.Lock()
	toolCatalogMemory = m
	toolCatalogHash = syncData.CatalogHash
	toolCatalogMu.Unlock()
	conf.LogDebug(conf.LogOption{LangKey: "ai.ToolCatalogStore-02"}, "", len(m), shortHash(syncData.CatalogHash))
}

// ApplyToolCatalogSync 处理控制器下发的多语言目录同步（aiFun/TCPData.go 转发）。
// CatalogHash 是控制器对 tools 数组内容计算的聚合指纹（内容不变→哈希不变）：
// 与本地缓存/内存哈希一致 → 无变化，直接返回；哈希变化或内存为空 → 全量更新并落盘。
// 传输完整性由 TCP 帧 CRC32 保证。
func ApplyToolCatalogSync(data []byte) {
	var syncData conf.AiToolCatalogSync
	if err := json.Unmarshal(data, &syncData); err != nil {
		conf.LogDebug(conf.LogOption{LangKey: "ai.ToolCatalogStore-03"}, "", err)
		return
	}
	// 空载荷（控制器侧加载失败/空目录）：不覆盖本地缓存，保留上一份可用数据
	if syncData.CatalogHash == "" || len(syncData.Tools) == 0 {
		return
	}

	m := make(map[string]conf.AiToolInfo, len(syncData.Tools))
	for _, t := range syncData.Tools {
		if t.Name == "" {
			continue
		}
		m[t.Name] = t
	}

	toolCatalogMu.Lock()
	defer toolCatalogMu.Unlock()

	// 哈希与缓存/内存一致 → 目录没变化，无需任何动作（"没变化就不重传落盘"的语义）
	if toolCatalogMemory != nil && toolCatalogHash == syncData.CatalogHash {
		return
	}

	changed := toolCatalogMemory == nil || toolCatalogHash != syncData.CatalogHash
	toolCatalogMemory = m
	toolCatalogHash = syncData.CatalogHash

	// 全量落盘新缓存（下次启动直接读缓存，无需等待控制器）
	if changed {
		if err := writeToolCatalogCache(syncData); err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.ToolCatalogStore-04"}, "", err)
		}
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.ToolCatalogStore-05"}, "", len(m), shortHash(syncData.CatalogHash))
}

// toolCatalogExtrasFor 取某工具的多语言增强（示例入参 + 各语言描述块）；
// 无缓存或未命中返回 ok=false（调用方保持 AiToolInfo 原样 = 源码内嵌中文描述、无示例入参）
func toolCatalogExtrasFor(name string) (exampleArgs string, langs map[string]conf.AiToolLangText, ok bool) {
	toolCatalogMu.Lock()
	defer toolCatalogMu.Unlock()
	if toolCatalogMemory == nil {
		return "", nil, false
	}
	t, hit := toolCatalogMemory[name]
	if !hit {
		return "", nil, false
	}
	return t.ExampleArgs, t.Languages, true
}

// writeToolCatalogCache 把同步载荷整体写入本地缓存 JSON
func writeToolCatalogCache(syncData conf.AiToolCatalogSync) error {
	if toolCatalogPath == "" {
		toolCatalogPath = conf.GetDIr() + "AiConfig/ai_tools_cache.json"
	}
	_ = os.MkdirAll(conf.GetDIr()+"AiConfig", 0o755)
	data, err := json.Marshal(syncData)
	if err != nil {
		return err
	}
	return os.WriteFile(toolCatalogPath, data, 0o644)
}
