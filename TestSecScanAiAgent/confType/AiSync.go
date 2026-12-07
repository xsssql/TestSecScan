package confType

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// ============================================================================
// AiSync —— 注册后同步辅助（2026-09-01）
// ============================================================================
// 提示词组统一存放在控制器（CtlConfig.yaml ai.promptGroupsJson）。AiAgent 注册成功后
// 上报本地提示词组聚合哈希（PromptSyncCheck），控制器比对自身哈希：不一致才全量下发
// SetAiConfig——多机部署协同作战时由控制器统一收敛提示词，一致则省去重复下发大配置包。
// 哈希口径必须与控制器 dispatch.aiLocalPromptGroupsHash 一致：sha256(json.Marshal(groups)) hex。
// ============================================================================

// ComputePromptGroupsHash 计算提示词组聚合哈希（sha256(json.Marshal(groups)) 十六进制）
func ComputePromptGroupsHash(groups []AiPromptGroup) string {
	data, err := json.Marshal(groups)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
