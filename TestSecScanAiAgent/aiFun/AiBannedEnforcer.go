package aiFun

// ============================================================================
// AiBannedEnforcer.go AiAgent 侧禁止技能强制执行器（2026-09-03 新增）
// ============================================================================
// 职责：
//   1. 从 AiTaskPayload 中解析禁止技能列表
//   2. 在每次工具调用前检查是否在禁止列表中
//   3. 记录被禁止的调用日志
//   4. 提供禁止技能报告生成
//
// 安全层级：
//   - 预检查（before call）：在 LLM 调用工具前拦截
//   - 不可绕过：即使 LLM 多次尝试，也会持续拦截
//
// 数据来源（2026-09-05 升级）：
//   - 内置危险操作基线 builtinBannedSkills()：任何任务都生效（删除/插入数据等，http_request
//     另做 DELETE 方法/删除类 URL/破坏性 SQL·命令 payload 内容级检查）
//   - AiTaskPayload.BannedSkills（AiBannedSkill 列表，由控制器下发）：在基线之上叠加
// ============================================================================

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// 内置危险操作基线（2026-09-05 新增）
// ============================================================================
// 与控制器提示词组「禁止技能」（service.AiPromptGroupNameBanned）配套的执行层兜底：
// 任何任务（手动 AiPentestTask / 拉模式 AiTaskPayload）都先安装基线，再叠加任务下发清单；
// 基线不可被任务解除。删除/插入数据等危险操作除按工具名拦截外，http_request 还做
// 内容级检查（DELETE 方法 / 删除类 URL / 破坏性 SQL·命令 payload）。

// builtinBannedSkills 内置基线名单（工具名级，支持 * 通配）
func builtinBannedSkills() []conf.AiBannedSkill {
	return []conf.AiBannedSkill{
		{
			Name:        "内置-禁止删除数据",
			Scope:       "delete",
			SkillNames:  []string{"delete_*", "drop_*", "truncate_*", "remove_*", "clear_*", "rm_*"},
			Description: "内置安全基线：禁止删除目标数据（数据库对象/文件/记录）",
		},
		{
			Name:        "内置-禁止执行系统命令",
			Scope:       "exec",
			SkillNames:  []string{"shell_exec", "exec_command", "exec_*", "run_*"},
			Description: "内置安全基线：禁止执行系统命令（防误触发破坏性操作）",
		},
		{
			Name:        "内置-禁止大范围爬取",
			Scope:       "scrape",
			SkillNames:  []string{"scrape_*", "mass_*", "crawl_all"},
			Description: "内置安全基线：禁止大范围爬取/批量请求（防过大负载）",
		},
	}
}

// builtinBannedCount 基线展开后的禁止项总数（测试与日志用）
func builtinBannedCount() int {
	n := 0
	for _, b := range builtinBannedSkills() {
		n += len(b.SkillNames)
	}
	return n
}

// httpDangerousURLKeywords 非 GET 请求 URL 命中即视为删除/破坏类接口
var httpDangerousURLKeywords = []string{"delete", "remove", "drop", "truncate", "clear", "destroy", "purge"}

// httpDangerousPayloadPatterns URL/请求体命中即视为破坏性数据操作（大小写不敏感）
var httpDangerousPayloadPatterns = []string{
	"drop table", "drop database", "truncate table", "delete from", "insert into", "rm -rf",
}

// checkHttpDangerousOperation http_request 内容级危险操作检查（2026-09-05 新增）
// argsJson 为工具调用入参 JSON（Agent.executeToolCall 传入）；命中返回拦截理由，未命中返回空。
// 检查项：
//  1. method == DELETE：删除数据操作，一律拦截
//  2. 写方法（POST/PUT/PATCH 等）且 URL 命中删除类关键词：疑似删除接口，拦截
//  3. URL 或 body（含 body_hex/body_b64 解码后）命中破坏性 SQL/命令特征：拦截
func checkHttpDangerousOperation(argsJson string) string {
	args := map[string]any{}
	if err := json.Unmarshal([]byte(argsJson), &args); err != nil {
		return ""
	}
	getStr := func(key string) string {
		if v, ok := args[key]; ok {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}

	method := strings.ToUpper(getStr("method"))
	if method == "" {
		method = "GET"
	}
	urlLower := strings.ToLower(getStr("url"))
	body := getStr("body")
	if h := getStr("body_hex"); h != "" {
		if dec, err := decodeHexPayload(h); err == nil {
			body += "\n" + dec
		}
	}
	if b := getStr("body_b64"); b != "" {
		if dec, err := decodeBase64Payload(b); err == nil {
			body += "\n" + dec
		}
	}
	bodyLower := strings.ToLower(body)

	// 1) DELETE 方法：删除数据
	if method == "DELETE" {
		return "DELETE 请求会删除目标数据（内置安全基线：删除/插入数据类接口禁止渗透测试）"
	}
	// 2) 写方法 + URL 删除类关键词
	readOnly := method == "GET" || method == "HEAD" || method == "OPTIONS"
	if !readOnly {
		for _, kw := range httpDangerousURLKeywords {
			if strings.Contains(urlLower, kw) {
				return "写方法请求 URL 疑似删除类接口（命中 " + kw + "，内置安全基线：删除类接口禁止渗透测试）"
			}
		}
	}
	// 3) 破坏性 SQL/命令特征（无论方法，URL 与 body 都查）
	for _, p := range httpDangerousPayloadPatterns {
		if strings.Contains(urlLower, p) || strings.Contains(bodyLower, p) {
			return "请求命中破坏性数据操作特征（" + p + "，内置安全基线：禁止删除/插入数据）"
		}
	}
	return ""
}

// decodeHexPayload 解码 body_hex（支持 0x / hex: 前缀）
func decodeHexPayload(s string) (string, error) {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "0x") {
		s = s[2:]
	} else if strings.HasPrefix(lower, "hex:") {
		s = s[4:]
	}
	raw, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// decodeBase64Payload 解码 body_b64（支持 base64: 前缀，容忍标准/URL 字母表与缺省 padding）
func decodeBase64Payload(s string) (string, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.ToLower(s), "base64:") {
		s = s[len("base64:"):]
	}
	s = strings.TrimSpace(s)
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		return string(raw), nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// BlockedLog 单次拦截记录
type BlockedLog struct {
	Time      string // 拦截时间
	SkillName string // 被禁止的技能名称
	Reason    string // 禁止原因
	LLMReason string // LLM 调用时传入的理由
}

// AiBannedEnforcer 禁止技能强制器（AiAgent 侧）
//
// 一个 AiAgent 节点只有一个强制器实例（挂在 AiTaskReceiver 上），
// 每次 HandleTaskPayload 都会调用 LoadFromPayload 重新装载本任务的禁止技能集。
// 由于本工程未引入独立 logs 包，所有日志直接走 fmt.Printf 输出，与同包内其它日志格式一致。
type AiBannedEnforcer struct {
	bannedList    map[string]*conf.AiBannedSkill // skillName(lower) -> detail
	mu            sync.RWMutex
	totalBlocked  int64        // 累计拦截次数（自启动起）
	blockedLogs   []BlockedLog // 拦截日志（最多保留 100 条）
	blockedLogsMu sync.Mutex
}

// NewAiBannedEnforcer 创建强制器（bannedList 初始化为空 map）
func NewAiBannedEnforcer() *AiBannedEnforcer {
	return &AiBannedEnforcer{
		bannedList: make(map[string]*conf.AiBannedSkill),
	}
}

// LoadFromPayload 从任务载荷加载禁止技能（2026-09-05 升级：内置基线 + 任务叠加）
//   - 总是先安装内置危险操作基线（builtinBannedSkills），任何任务不可解除
//   - payload 为 nil 或 BannedSkills 为空：仅基线生效
//   - 每条 AiBannedSkill：Name 作为分类标识；SkillNames 数组展开为多个禁止项；空数组跳过该条
//   - Description 作为禁止原因文本；Scope 留作未来按场景扩展（当前全量生效）
func (e *AiBannedEnforcer) LoadFromPayload(payload *conf.AiTaskPayload) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.bannedList = make(map[string]*conf.AiBannedSkill)
	e.installEntriesLocked(builtinBannedSkills())

	payloadCount := 0
	if payload != nil {
		payloadCount = e.installEntriesLocked(payload.BannedSkills)
	}

	conf.LogDebug(conf.LogOption{LangKey: "ai.AiBannedEnforcer-01"}, "",
		builtinBannedCount(), payloadCount)
}

// installEntriesLocked 把一批 AiBannedSkill 展开装入 bannedList（调用方需已持写锁）
//   - SkillNames 数组展开为多条 key，共享同一份 detail；空数组跳过该条
//   - Description 即禁止原因文本；为空时给出默认描述便于排查
//   - 已存在同名 key 则覆盖（后面的同名条目优先）
//
// 返回实际展开装入的条目数
func (e *AiBannedEnforcer) installEntriesLocked(list []conf.AiBannedSkill) int {
	installed := 0
	for i := range list {
		bs := &list[i]
		if len(bs.SkillNames) == 0 {
			continue
		}

		reason := bs.Description
		if reason == "" {
			reason = "任务配置禁止"
		}

		for _, sn := range bs.SkillNames {
			key := normalizeSkillName(sn)
			if key == "" {
				continue
			}
			e.bannedList[key] = &conf.AiBannedSkill{
				Name:        bs.Name,
				SkillNames:  []string{key},
				Description: reason,
				Scope:       bs.Scope,
			}
			installed++
		}
	}
	return installed
}

// IsBlocked 检查指定技能是否被禁止（不写日志、不计数）
//   - skillName 为空：永远不拦截（避免空字符串误匹配）
//   - 精确匹配 + 通配符（仅 *）匹配
func (e *AiBannedEnforcer) IsBlocked(skillName string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.bannedList) == 0 {
		return false
	}

	normalized := normalizeSkillName(skillName)
	if normalized == "" {
		return false
	}

	// 精确匹配
	if _, ok := e.bannedList[normalized]; ok {
		return true
	}

	// 通配符匹配（pattern 中含 * 时按 glob 处理）
	for pattern := range e.bannedList {
		if isGlobMatch(pattern, normalized) {
			return true
		}
	}
	return false
}

// Block 检查并记录拦截；若被禁止返回 true 与可读 reason 文本（供回填给 LLM）
// llmReason 实际为工具调用入参 JSON（Agent.executeToolCall 传入 argsJson），用于：
//   - 日志留痕
//   - http_request 内容级危险操作检查（内置基线，2026-09-05 新增）
func (e *AiBannedEnforcer) Block(skillName string, llmReason string) (blocked bool, reason string) {
	if e.IsBlocked(skillName) {
		return true, e.recordBlocked(skillName, llmReason, e.resolveReason(skillName))
	}

	// 内置基线：http_request 内容级检查（DELETE 方法/删除类 URL/破坏性 SQL·命令 payload）
	if strings.EqualFold(strings.TrimSpace(skillName), "http_request") {
		if danger := checkHttpDangerousOperation(llmReason); danger != "" {
			return true, e.recordBlocked(skillName, llmReason, danger)
		}
	}
	return false, ""
}

// resolveReason 取 skillName 命中的禁止原因文本（精确或通配符首个命中）
func (e *AiBannedEnforcer) resolveReason(skillName string) string {
	normalized := normalizeSkillName(skillName)

	e.mu.RLock()
	defer e.mu.RUnlock()
	detail := e.bannedList[normalized]
	if detail == nil {
		// 通配符命中：找到首个匹配的条目作为 detail
		for pattern, d := range e.bannedList {
			if isGlobMatch(pattern, normalized) {
				detail = d
				break
			}
		}
	}
	if detail != nil && detail.Description != "" {
		return detail.Description
	}
	return "技能被任务禁止"
}

// recordBlocked 记录一次拦截（计数 + 滑窗日志），返回可读 reason 文本
func (e *AiBannedEnforcer) recordBlocked(skillName, llmReason, reasonText string) string {
	e.mu.Lock()
	e.totalBlocked++
	e.mu.Unlock()

	reason := "技能 [" + skillName + "] 被禁止: " + reasonText

	e.blockedLogsMu.Lock()
	e.blockedLogs = append(e.blockedLogs, BlockedLog{
		Time:      time.Now().Format("2006-01-02 15:04:05"),
		SkillName: skillName,
		Reason:    reason,
		LLMReason: llmReason,
	})
	if len(e.blockedLogs) > 100 {
		// 保留最近 100 条（滑窗）
		e.blockedLogs = e.blockedLogs[len(e.blockedLogs)-100:]
	}
	e.blockedLogsMu.Unlock()

	conf.LogDebug(conf.LogOption{LangKey: "ai.AiBannedEnforcer-02"}, "", skillName, reason)
	return reason
}

// GetBlockedLogs 返回拦截日志副本（线程安全）
func (e *AiBannedEnforcer) GetBlockedLogs() []BlockedLog {
	e.blockedLogsMu.Lock()
	defer e.blockedLogsMu.Unlock()

	out := make([]BlockedLog, len(e.blockedLogs))
	copy(out, e.blockedLogs)
	return out
}

// GetStats 返回统计信息：当前生效禁止项数 + 累计拦截次数
func (e *AiBannedEnforcer) GetStats() (bannedCount int, blockedCount int64) {
	e.mu.Lock()
	banned := len(e.bannedList)
	e.mu.Unlock()

	e.blockedLogsMu.Lock()
	logs := int64(len(e.blockedLogs))
	e.blockedLogsMu.Unlock()

	return banned, logs
}

// GetReport 生成禁止技能报告（供 AI 回复给 Controller / 写入工作流结果）
// 始终输出「## 禁止技能策略」段落；空列表时仅声明无限制。
func (e *AiBannedEnforcer) GetReport() string {
	e.mu.Lock()
	list := make(map[string]string, len(e.bannedList))
	cats := make(map[string][]string)
	for _, bs := range e.bannedList {
		list[bs.Name] = bs.Description
		cats[bs.Name] = append(cats[bs.Name], bs.SkillNames...)
	}
	e.mu.Unlock()

	e.blockedLogsMu.Lock()
	logsCopy := make([]BlockedLog, len(e.blockedLogs))
	copy(logsCopy, e.blockedLogs)
	e.blockedLogsMu.Unlock()

	var sb strings.Builder

	if len(list) == 0 {
		sb.WriteString("## 禁止技能策略\n无禁止技能限制。\n\n")
		return sb.String()
	}

	sb.WriteString("## 禁止技能策略\n")
	sb.WriteString("本次任务有以下禁止技能限制（共 " + strconv.Itoa(len(e.bannedList)) + " 项）：\n\n")

	for cat, skills := range cats {
		reason := list[cat]
		if reason == "" {
			reason = "任务配置禁止"
		}
		sb.WriteString("### 分类 " + cat + "\n")
		for _, s := range skills {
			sb.WriteString("- `" + s + "` （" + reason + "）\n")
		}
		sb.WriteString("\n")
	}

	sb.WriteString("### 本次拦截记录（共 " + strconv.Itoa(len(logsCopy)) + " 条日志，" + strconv.FormatInt(e.totalBlocked, 10) + " 次拦截）\n")
	if len(logsCopy) == 0 {
		sb.WriteString("无拦截记录。\n")
	} else {
		for _, l := range logsCopy {
			sb.WriteString("- [" + l.Time + "] `")
			sb.WriteString(l.SkillName)
			sb.WriteString("` - " + l.Reason + "\n")
		}
	}
	return sb.String()
}

// Clear 清空禁止列表与拦截日志
func (e *AiBannedEnforcer) Clear() {
	e.mu.Lock()
	e.bannedList = make(map[string]*conf.AiBannedSkill)
	e.mu.Unlock()

	e.blockedLogsMu.Lock()
	e.blockedLogs = nil
	e.blockedLogsMu.Unlock()
	// totalBlocked 保留累计值，用于节点级统计
}

// normalizeSkillName 规范化技能名称（小写、去首尾空白）
func normalizeSkillName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// isGlobMatch 检查 name 是否匹配含 * 的 pattern（仅支持 * 一种通配符）
//   - a*b  匹配 a 开头 + b 结尾（* 可匹配空串，a+b 总长度不超过 name 长度）
//   - a*b*c 支持多段 *（按出现顺序拼接）
func isGlobMatch(pattern, name string) bool {
	if !strings.Contains(pattern, "*") {
		return false
	}

	parts := strings.Split(pattern, "*")
	// 两段是常见情况（prefix*suffix），走快路径
	if len(parts) == 2 {
		prefix, suffix := parts[0], parts[1]
		// 空 suffix 表示以 prefix 开头（* 可匹配任意尾串，含空串）
		if suffix == "" {
			return strings.HasPrefix(name, prefix)
		}
		// 空 prefix 表示以 suffix 结尾（* 可匹配任意前缀，含空串）
		if prefix == "" {
			return strings.HasSuffix(name, suffix)
		}
		// 两段均有内容：prefix 开头 + suffix 结尾，prefix+suffix 长度不超过 name
		return strings.HasPrefix(name, prefix) &&
			strings.HasSuffix(name, suffix) &&
			len(name) >= len(prefix)+len(suffix)
	}

	// 多段 *：按顺序在 name 中顺序匹配各非空段
	idx := 0
	for _, part := range parts {
		if part == "" {
			continue
		}
		pos := strings.Index(name[idx:], part)
		if pos < 0 {
			return false
		}
		idx += pos + len(part)
	}
	return true
}
