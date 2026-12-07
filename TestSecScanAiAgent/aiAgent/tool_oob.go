package aiAgent

// ============================================================================
// tool_oob —— 反连平台（OOB）工具（2026-08-29 新增；2026-09-17 文案重写）
// ============================================================================
// 为盲注类漏洞（SSRF/XXE/无回显 RCE/盲 SQLi 带外通道）提供带外回调确认能力：
//   oob_get_domain       取 AI 专用反连域名（懒注册 + 本节点缓存）
//   oob_generate_payload 按标签生成唯一回调子域名（<前缀去*><tag>.<根域名>）
//   oob_check_hits       查询反连命中（可轮询等待，等命中立即返回）
//
// 安全性：三个工具全部只读（不发任何流量到目标站），静态 Safe。
//
// 【域名硬规则（2026-09-17 用户实测反馈后写死）】三个工具的说明必须让模型明确：
//  1. 通配前缀形如 `ai3f9k2m8xq1w5t7r*`（= `ai` + 随机串 + `*`），由平台**按归属动态生成**，
//     **每个控制器部署各不相同**——所以这个字符串**只能**从 oob_get_domain 的返回值取，
//     说明里的示例**不要照抄**（照抄必然前缀不匹配，回连平台不推送、本任务查不到）。
//  2. **只有末尾的 `*` 可以替换**（换成自己的标签）；前缀部分（`*` 之前）**一个字都不能改**。
//     回调域名必须由 oob_generate_payload 产出，**绝不要自己拼域名**、不要把 `*` 留在 payload 里。
//  3. 控制器已对平台做过**端到端自检**（随机替换 `*` → 解析域名 → 读回该条回连记录）：
//     - 自检通过 → OOB 可用，且 **「暂无反连命中」可以作为否定证据**（有前提，见下）；
//     - 自检未通过 → 控制器已**动态禁用**本技能：这三个工具不会出现在工具表里，
//       若仍返回「不可用」文案，**不得**据此判定漏洞不存在（那是查询链路问题，不是目标没回连）。
//
// 【能力状态与提示词的分工】本文件的说明是"模型随时看得见"的常驻约束；自检结论经
// AiPentestTask.OobUnavailable 下发，Prompt.go 会据此追加「能力限制」或「已自检通过」段落。
// ============================================================================

import (
	"context"
	"fmt"
	conf "github.com/AiAgent/confType"
	"sort"
	"strings"
	"time"
)

// oobToolNames OOB 三件套工具名（【三端镜像】控制器 dispatch/aiOobToolNames 同名集合）
func oobToolNames() []string {
	return []string{"oob_get_domain", "oob_generate_payload", "oob_check_hits"}
}

// removeOobTools 从工具注册表中移除 OOB 三件套。
//
// 用途（2026-09-17）：控制器自检未通过/申请不到反连域名时，任务里带 OobUnavailable 原因，
// 会话启动即把这三个工具摘掉——**技能是被真正禁用**（模型在工具表里看不到），
// 而不是只在提示词里声明"不可用"（实测：只声明时模型仍会尝试调用，浪费轮次）。
func removeOobTools(tools []*Tool) []*Tool {
	drop := make(map[string]struct{}, len(oobToolNames()))
	for _, n := range oobToolNames() {
		drop[n] = struct{}{}
	}
	out := make([]*Tool, 0, len(tools))
	for _, t := range tools {
		if _, ok := drop[t.Name]; ok {
			continue
		}
		out = append(out, t)
	}
	return out
}

// oobTools 注册到 buildToolRegistry
func oobTools() []*Tool {
	return []*Tool{
		{
			Name: "oob_get_domain",
			Description: "获取本任务可用的反连平台（OOB/DNSLog）域名与**通配前缀**。用于盲注类漏洞验证：让目标服务器主动回连我们控制的域名以确认漏洞存在。\n" +
				"【通配前缀｜硬规则，违反必然漏判漏洞】\n" +
				"  - 返回的前缀形如 `ai3f9k2m8xq1w5t7r*`（= `ai` + 随机串 + 末尾 `*`）。**这是本控制器部署自己的值**：" +
				"每个部署由平台按归属动态生成，互相不同，**本说明里的示例字符串不要照抄**；\n" +
				"  - **只有末尾的 `*` 是可替换部分**（换成你自己的随机字母数字/标签）；`*` 之前的字符是" +
				"**平台归属前缀**，**一个字都不能改**；\n" +
				"  - 回调域名 = 前缀去掉末尾 `*` + 你的标签，连成一个首标签：" +
				"`ai3f9k2m8xq1w5t7r` + `ssrf1` → `ai3f9k2m8xq1w5t7rssrf1.<根域名>`（不是子域名）。" +
				"请直接用 oob_generate_payload 生成，不要手工拼；\n" +
				"  - 反连平台按「注册前缀」把回连记录归属到本控制器：前缀不匹配的回连平台**不推送**、" +
				"本任务也查不到（后台显示「未推送」），会让你把明明回连成功的漏洞判成不存在（已实测踩过）；\n" +
				"  - 不要把 `*` 写进 payload（`*` 不是合法 DNS 字符），也不要自己另造一个像域名的字符串。\n" +
				"【用途场景】SSRF 确认（内网服务回连 DNS/HTTP）、XXE 外带（外部实体引用回调域名）、" +
				"无回显 RCE（curl/wget/ping 触发 DNS）、盲 SQLi 带外通道（DNS 解码数据）等。\n" +
				"【权限】全部只读，不发任何流量到目标站。\n" +
				"【可用性】本工具能返回域名 ⇒ 控制器已完成端到端自检（随机替换 `*` → 解析域名 → 读回回连记录），" +
				"因此 OOB 链路可信、**「暂无反连命中」可以作为否定证据**（见 oob_check_hits 说明的前提）。" +
				"若控制器自检未通过，OOB 三件套会被**系统动态禁用**（不在工具表里）；" +
				"若运行中平台掉线，本工具会返回「反连平台当前不可用」——此时**不要**用 OOB 下否定结论，" +
				"改用回显/延时/响应差异验证，并在报告里注明未能做带外确认。\n\n" +
				"【调用示例】`{}`",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
			Danger:  false,
			Execute: executeOobGetDomain,
		},
		{
			Name: "oob_generate_payload",
			Description: "生成一个唯一的反连回调域名（形如 `<通配前缀去掉 *><你的标签>.<根域名>`，**单个首标签**）。\n" +
				"把它放进发给目标的 payload 中（如 SSRF 的 URL、XXE 的 SYSTEM 地址、无回显 RCE 的 curl 目标），" +
				"目标触发后用 oob_check_hits 查询是否回连。不同测试用不同标签便于区分来源。\n" +
				"【域名硬规则｜必须遵守】回调域名 = 平台通配前缀（去末尾 `*`）+ 你的标签；" +
				"**只有末尾的 `*` 是可替换部分**，前缀部分（`*` 之前）**一个字都不能改**，" +
				"也**绝不要自己拼域名**（自造的前缀平台认不出来 → 记录不归属本任务 → " +
				"回连了也查不到，会把已存在的漏洞判成不存在）。\n" +
				"  正确：`{\"tag\":\"ssrf1\"}` → 返回 `<本部署前缀>ssrf1.<根域名>`，整串原样拿去用；\n" +
				"  错误：自己写 `mydomain.com`、把前缀改成别的、把 `*` 留在 payload 里、把标签写成带 `-`/`_`/`.` 的形式。\n" +
				"【标签规则】仅允许字母数字（≤32 字符），禁止 `-` `_` `.` 等 DNS 标签不安全字符；" +
				"标签不要以 `selftest` 开头（那是控制器自检保留标签，这类记录会被系统过滤掉）。\n" +
				"【用途场景】\n" +
				"  - SSRF：`url=http://<payload>` 放进去\n" +
				"  - XXE：`<!ENTITY xxe SYSTEM \"http://<payload>/\">`\n" +
				"  - RCE（Linux）：`curl http://<payload>/` 或 `ping -c 1 <payload>`\n" +
				"  - RCE（Windows）：`powershell -c \"Invoke-WebRequest http://<payload>\"`\n\n" +
				"【调用示例】\n" +
				"  SSRF 测试：`{\"tag\":\"ssrf1\"}`\n" +
				"  XXE 测试：`{\"tag\":\"xxe2\"}`\n" +
				"  RCE 测试：`{\"tag\":\"rce3\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tag": map[string]any{"type": "string", "description": "标签（仅字母数字，≤32 字符），如 `ssrf1`、`xxetest2`、`rce3`；用于区分不同测试点，回连后可溯源"},
				},
				"required": []string{"tag"},
			},
			Danger:  false,
			Execute: executeOobGeneratePayload,
		},
		{
			Name: "oob_check_hits",
			Description: "查询反连平台命中记录（目标是否回连了我们的域名）。\n" +
				"【轮询等待】可指定 wait_seconds 轮询等待：目标收到 payload 后往往需要几秒到几十秒才发起 DNS 解析，" +
				"建议先 wait_seconds=30 等一次，无命中再继续其它动作。\n" +
				"【命中即确认】命中记录 = 目标服务器确实向我们的域名发起了请求，可作为盲注/无回显漏洞的确认证据（写入 finish 报告）。\n" +
				"【未命中怎么下结论｜重要】控制器已对反连平台做过端到端自检（随机替换通配前缀的 `*` → 解析域名 → " +
				"读回该条回连记录），因此**本工具可用 ⇒ OOB 链路可信**，满足下列前提时「暂无反连命中」" +
				"**可以作为否定证据**，据此可判定该带外通道未被触发（如 SSRF 不出网 / XXE 实体未展开 / 命令未执行）：\n" +
				"  ① payload 确实发给了目标（http_request 返回成功或目标已执行你的命令）；\n" +
				"  ② 回调域名由 oob_generate_payload 生成、**前缀未被改动**；\n" +
				"  ③ 已按 wait_seconds≥30 轮询过（必要时连查 2-3 次），并在报告里写明「已做带外验证且未命中」。\n" +
				"  提醒：目标出口禁止 DNS/仅允许白名单出网时，未命中**不代表漏洞不存在**——请用回显/报错/延时等手段交叉验证，" +
				"并把该不确定性写进结论。\n" +
				"【不能下否定结论的情况】返回「反连平台当前不可用」「反连记录解析失败」「OOB 已被系统禁用」" +
				"属于**查询链路**问题，**不能**据此判定漏洞不存在。\n" +
				"【标签保留字】`selftest` 开头是控制器自检保留标签，平台记录里这类条目会被系统过滤，不要用它当测试标签。\n" +
				"【权限】只读，不发任何流量到目标站。\n\n" +
				"【调用示例】\n" +
				"  立即查询：`{\"tag\":\"ssrf1\"}`\n" +
				"  等待 30 秒：`{\"tag\":\"ssrf1\",\"wait_seconds\":30}`\n" +
				"  查全部：`{\"tag\":\"\"}`",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tag":          map[string]any{"type": "string", "description": "可选，只查该标签的命中（生成 payload 时用的标签），空=查全部"},
					"wait_seconds": map[string]any{"type": "integer", "description": "可选，无命中时轮询等待的秒数（0-60，默认 0=立即返回当前结果）；目标执行payload需要时间，建议等待"},
				},
			},
			Danger:  false,
			Execute: executeOobCheckHits,
		},
	}
}

// oobRootDomain 从 tempDomain 提取根域名部分（首个标签之后的内容）
// tempDomain = <前缀去*>.<根域名>，如 ai3f9k2m8xq1w5t7r.dns.secscan.cn → dns.secscan.cn
func oobRootDomain(tempDomain string) string {
	idx := strings.Index(tempDomain, ".")
	if idx < 0 {
		return tempDomain
	}
	return tempDomain[idx+1:]
}

// oobPrefixHost 通配前缀去 *（首标签前缀部分）
func oobPrefixHost(prefix string) string {
	return strings.TrimSuffix(prefix, "*")
}

// oobDisabledReason 本任务级 OOB 是否已被控制器动态禁用（非空=禁用原因）
//
// 为什么工具里还要再挡一次：注册表已移除（模型看不到），但模型仍可能凭技能正文/历史消息
// **幻觉出工具名**发起调用；此时不应真去请求平台（省一次往返），直接回"能力已禁用"的结论。
func (s *Session) oobDisabledReason() string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(s.Task.OobUnavailable)
}

// oobUnavailableOutput 反连平台不可用时的统一结论文案
//
// 为什么单独构造：平台不可用属于"**能力缺失**"，不是"目标没有回连"。若只回一句原始错误，
// 模型很容易把它当成"查询失败/没有命中"，进而把漏洞判成不存在（用户实测过这类误判）。
// 故明确三段：① 不可用（附原因）；② 不要再用 OOB 下结论；③ 改用哪些替代手段。
func oobUnavailableOutput(err error) string {
	reason := "未知原因"
	if err != nil {
		reason = err.Error()
	}
	return "反连平台当前不可用（" + reason + "）。\n" +
		"这表示**带外验证能力不可用**，不代表目标没有回连：请不要再使用 oob_generate_payload / oob_check_hits 判断漏洞，" +
		"改用回显验证、响应差异、时间延迟（如 SQLi 时间盲注）等替代手段，" +
		"并在 finish 报告里注明「OOB 反连平台不可用，未能做带外确认」。"
}

// oobDisabledOutput 任务级动态禁用时的结论文案（控制器自检未通过 / 申请不到反连域名）
//
// 与 oobUnavailableOutput 的差异：这里是**任务开始前就判定不可用**（控制器自检未通过），
// 因此还要说明"本任务不应再尝试 OOB"，避免模型反复换招重试。
func oobDisabledOutput(reason string) string {
	if strings.TrimSpace(reason) == "" {
		reason = "未返回具体原因"
	}
	return "OOB 反连能力在本任务中已被系统禁用（" + reason + "）。\n" +
		"原因说明：控制器启动/运行时的端到端自检（随机替换通配前缀的 * → 解析域名 → 读回回连记录）未通过，" +
		"此时「未命中」不可信——**不代表目标没有回连**。\n" +
		"要求：不要调用 oob_* 工具、不要用 OOB 下否定结论；改用回显验证、响应差异、时间延迟等替代手段，" +
		"并在 finish 报告里注明「OOB 不可用（控制器自检未通过），未能做带外确认」。"
}

// oobOfflineNote 离线（oracle）模式的公共说明。
//
// 离线模式（控制器连不上反连平台 HTTP 接口，但 DNS 通）下，命中判定改为
// 「目标解析过该回调域名」的 oracle 反查，而平台对探测标记的记忆窗口约 2 分钟。
// 这段说明必须同时出现在 get_domain / generate_payload / check_hits 三处：
// 只在其中一处说明时，模型会因为"工具表里没写"而按在线口径下否定结论（用户实测过这类误判）。
func oobOfflineNote() string {
	return "【离线反连模式】控制器当前**连不上反连平台 HTTP 接口**（内网/断网部署），已自动切换到" +
		"内置反连根域 + oracle 反查：回调域名仍形如 `<前缀去*><tag>.<根域>`，命中判定靠" +
		"「目标是否解析过该域名」。\n" +
		"  - **有效窗口约 2 分钟**：平台只记得最近约 2 分钟被解析过的标记。请把 payload 发给目标后" +
		"**尽快（2 分钟内）**调用 oob_check_hits（建议 wait_seconds=30）；\n" +
		"  - **超窗后的「暂无反连命中」不能作否定证据**：目标可能早已回连、只是平台不再记得该标记。" +
		"此时请重新调用 oob_generate_payload 换新标签、重发 payload 后立即复查，再下结论；\n" +
		"  - 命中记录**不带来源 IP**（oracle 只能确认该标记被解析过，无法给出解析者 IP）。"
}

// executeOobGetDomain oob_get_domain 执行
func executeOobGetDomain(ctx context.Context, args map[string]any, s *Session) ToolResult {
	if reason := s.oobDisabledReason(); reason != "" {
		return ToolResult{Success: false, Output: oobDisabledOutput(reason)}
	}
	info, err := getOobDomain()
	if err != nil {
		return ToolResult{Success: false, Output: oobUnavailableOutput(err)}
	}
	out := fmt.Sprintf("反连平台域名: %s\n通配前缀: %s\n有效期至: %s\n"+
		"【说明】上面这个前缀是**本控制器部署自己的**（每个部署都不一样，已由控制器端到端自检验证可用），"+
		"不要照抄任何文档/示例里的前缀字符串。\n"+
		"【域名硬规则】回调域名 = 通配前缀去掉末尾 `*` + 你的标签（连成一个首标签）：**前缀部分一个字都不能改**"+
		"（平台按前缀把回连归属到本任务，前缀不匹配的回连平台不推送、本任务也查不到）；"+
		"不要把 `*` 写进 payload，也不要自己另造域名。用 oob_generate_payload 生成，别手工拼。\n"+
		"【未命中可作否定证据】本任务 OOB 链路已通过控制器自检，满足 oob_check_hits 说明里的三个前提时，"+
		"「暂无反连命中」可作为该带外通道未触发的否定证据。",
		info.TempDomain, info.Prefix, info.ExpiresAt)
	if info.Offline {
		out += "\n" + oobOfflineNote()
	}
	return ToolResult{Success: true, Output: out}
}

// executeOobGeneratePayload oob_generate_payload 执行
func executeOobGeneratePayload(ctx context.Context, args map[string]any, s *Session) ToolResult {
	if reason := s.oobDisabledReason(); reason != "" {
		return ToolResult{Success: false, Output: oobDisabledOutput(reason)}
	}
	tag := strings.TrimSpace(argsGetString(args, "tag"))
	if tag == "" {
		return ToolResult{Success: false, Output: "缺少 tag 参数（字母数字标签，用于区分不同测试）"}
	}
	if len(tag) > 32 {
		return ToolResult{Success: false, Output: "tag 过长（最多 32 字符）"}
	}
	for _, r := range tag {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return ToolResult{Success: false, Output: "tag 只允许字母和数字（DNS 标签安全，不允许 - _ . 等字符）"}
		}
	}
	if strings.HasPrefix(strings.ToLower(tag), oobSelfTestTagPrefix) {
		return ToolResult{Success: false, Output: "tag 不能以 " + oobSelfTestTagPrefix +
			" 开头（控制器自检保留标签，这类记录会被系统过滤，会导致你的命中查询看不到结果）；请换一个标签"}
	}
	info, err := getOobDomain()
	if err != nil {
		return ToolResult{Success: false, Output: oobUnavailableOutput(err)}
	}
	// 平台归属要求：回调域名 = 通配前缀去 * + 标签（整个域名是单个首标签），不要自己拼域名
	payload := oobPrefixHost(info.Prefix) + tag + "." + oobRootDomain(info.TempDomain)
	// 登记生成时间：离线模式下 oob_check_hits 用它判断"是否已超出 2 分钟 oracle 窗口"
	// （超出后的"未命中"不能作否定证据，见 oobOfflineHitWindow）。
	oobNoteTagGenerated(tag)
	out := fmt.Sprintf("回调域名: %s\n标签: %s\n"+
		"【域名硬规则】该域名已带本部署的平台通配前缀（前缀部分一个字都不能改）：请把**整串直接**放进 payload，"+
		"不要自己另拼域名、不要把前缀改成别的字符串、也不要把 `*` 写进去。"+
		"（前缀不匹配时平台不推送该回连、本任务也查不到，会把已存在的漏洞判成不存在。）\n"+
		"用法示例: http://%s/（SSRF 目标地址）、<!ENTITY xxe SYSTEM \"http://%s/\">（XXE）、curl http://%s/（RCE 外带）。\n"+
		"发送 payload 后用 oob_check_hits(tag=\"%s\") 查询命中（建议 wait_seconds=30；本任务 OOB 已通过自检，"+
		"在 payload 确实送达并等待足够时间后仍未命中，可作为该带外通道未触发的否定证据）。",
		payload, tag, payload, payload, payload, tag)
	if info.Offline {
		out += "\n" + oobOfflineNote()
	}
	return ToolResult{Success: true, Output: out}
}

// executeOobCheckHits oob_check_hits 执行（可选轮询等待命中）
func executeOobCheckHits(ctx context.Context, args map[string]any, s *Session) ToolResult {
	if reason := s.oobDisabledReason(); reason != "" {
		return ToolResult{Success: false, Output: oobDisabledOutput(reason)}
	}
	tag := strings.TrimSpace(argsGetString(args, "tag"))
	waitSec := argsGetInt(args, "wait_seconds", 0)
	if waitSec > 60 {
		waitSec = 60
	}

	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	var hits []oobHitRecord
	var offline bool
	var err error
	for {
		hits, offline, err = oobQueryHits(tag)
		if err != nil {
			return ToolResult{Success: false, Output: oobUnavailableOutput(err)}
		}
		if len(hits) > 0 || waitSec <= 0 {
			break
		}
		//无命中且要求等待：sleep 轮询间隔后重查（尊重任务取消）
		select {
		case <-ctx.Done():
			return ToolResult{Success: false, Output: "任务已取消"}
		case <-time.After(oobHitPollInterval):
		}
		if time.Now().After(deadline) {
			break
		}
	}

	if len(hits) == 0 {
		// 模式漂移：控制器在「在线/离线反连」之间切换过 ⇒ 之前发出的 payload 用的是旧模式前缀，
		// 平台按**当前**模式归属/反查必然对不上号 ⇒ 本次结果不可用（极可能是假阴性）。
		// 必须让模型换新域名重发，绝不能把"对不上号"当成"目标没回连"。
		if oobDomainModeDrift(offline) {
			return ToolResult{Success: false, Output: "【反连通道模式已切换，本次查询结果不可用】" +
				"控制器刚刚在「在线反连」与「离线（oracle）反连」之间切换，你之前生成回调域名用的前缀属于旧模式，" +
				"平台按当前模式归属/反查时对不上号 —— 这**不代表目标没有回连**。\n" +
				"请重新调用 oob_get_domain（如已缓存会自动刷新）与 oob_generate_payload 生成**新标签**的回调域名，" +
				"把 payload 重新发给目标，然后再用 oob_check_hits 查询。"}
		}
		out := "暂无反连命中"
		if tag != "" {
			out += fmt.Sprintf("（标签 %s）", tag)
		}
		if waitSec > 0 {
			out += fmt.Sprintf("（已等待 %d 秒）", waitSec)
		}
		if offline {
			// 离线模式：结论口径取决于"是否还在 oracle 有效窗口内"
			// （窗口从生成回调域名算起，保守上界；见 oobOfflineHitWindow）。
			if tag == "" || !oobTagAgeOK(tag) {
				out += "。\n【结论口径｜本轮**不能**据此判否定】" + oobOfflineNote() +
					"\n  ⇒ 本次查询要么未带 tag、要么距生成回调域名已超过窗口，**不得**把这条" +
					"「暂无反连命中」写成\"漏洞不存在\"。请重新生成新标签的 payload、重发给目标，" +
					"然后立刻用 wait_seconds=30 复查；仍未命中才可按下面的口径下结论。"
				return ToolResult{Success: true, Output: out}
			}
			out += "。\n【怎么下结论（离线模式）】" + oobOfflineNote() +
				"\n  ⇒ 本次查询发生在有效窗口内（距生成回调域名的间隔在窗口内），" +
				"因此在「payload 确实已送达目标 + 回调域名前缀未被改动 + 已轮询过」的前提下，" +
				"本条结果**可以作为该带外通道未被触发的否定证据**（如 SSRF 不出网/XXE 实体未展开/命令未执行），" +
				"请在报告里写明「已做带外验证且未命中」；" +
				"若目标网络出口禁止 DNS 解析或只允许白名单出网，则未命中不能作为漏洞不存在的依据，" +
				"请用回显/报错/时间延迟等手段交叉验证，并把该不确定性写进结论。"
			return ToolResult{Success: true, Output: out}
		}
		// 否定结论口径（2026-09-17）：本工具可用 ⇒ 控制器端到端自检已通过 ⇒ 链路可信，
		// 因此"未命中"在满足前提时可以下否定结论；但仍要提示目标侧出网限制这一不确定性，
		// 避免 AI 把"目标出口禁 DNS"当成"漏洞不存在"（用户实测过的误判方向）。
		out += "。\n【怎么下结论】本任务 OOB 链路已通过控制器端到端自检（解析域名→读回记录均正常），" +
			"因此在「payload 确实已送达目标 + 回调域名前缀未被改动 + 已等待/轮询过」的前提下，" +
			"本条结果**可以作为该带外通道未被触发的否定证据**（如 SSRF 不出网/XXE 实体未展开/命令未执行），" +
			"请在报告里写明「已做带外验证且未命中」；" +
			"若目标网络出口禁止 DNS 解析或只允许白名单出网，则未命中不能作为漏洞不存在的依据，" +
			"请用回显/报错/时间延迟等手段交叉验证，并把该不确定性写进结论。"
		return ToolResult{Success: true, Output: out}
	}

	//新命中在前（按时间倒序），最多展示 20 条
	sort.Slice(hits, func(i, j int) bool {
		return hits[i].CreatedAt > hits[j].CreatedAt
	})
	if len(hits) > 20 {
		hits = hits[:20]
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, conf.LangStr("ai.tool_oob-01", "收到 %d 条反连命中（确认目标已回连）："), len(hits))
	for _, h := range hits {
		fmt.Fprintf(&sb, conf.LangStr("ai.tool_oob-02", "- 时间: %s | 查询域名: %s | 类型: %s | 来源IP: %s | 标签: %s"),
			h.CreatedAt, h.QName, h.QType, h.SourceIP, h.Payload)
	}
	sb.WriteString("命中即证明目标服务器发起了对回调域名的请求，可作为盲注/无回显漏洞的确认证据，请写入报告。")
	return ToolResult{Success: true, Output: truncateText(sb.String(), maxObservationBody)}
}
