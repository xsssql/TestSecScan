package aiAgent

import (
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// prompt_methodology —— 渗透思维链段落 + 会话级提示词的安全合入（2026-12-19 新增）
// ============================================================================
// ARTEX 没有一份"recon→enum→exploit"的流程文档，它的渗透方法论全部长在提示词里：
// 规划决策五步、对抗自查五轴、带分母的实测影响、证据基础三档、"零发现是合法结果"、
// 四档结论词汇。这里把其中可操作的部分并入 TestSecScan 的默认系统提示词，
// 并与阶段 1–4 落地的写路径门禁（ledger / 恒定门 / 结论凭据门）一一对应——
// 提示词负责"讲清楚为什么"，门禁负责"不合规就拒绝"，两者缺一不可。
// ============================================================================

// pentestMethodologyBlock 渗透思维链（代码拥有，不随提示词组变化；位于硬性约束之前）
const pentestMethodologyBlock = `
## 渗透思维链（每一步都按这个顺序想）
1. **先读态势**：已有信息（漏洞明细、流量包、入口清单、此前的事实）里哪些最可疑、为什么；不要一上来就乱发请求；
   已录流量够多时先用不发请求的「traffic_surface」（接口清单）与「traffic_signals」（线索）看一遍，手里有两种身份的流量时用「traffic_identity_diff」判断能不能做越权对比；
2. **列 2–3 条机制不同的假设**并用 ledger 登记（statement 写怀疑什么、direction 写端点）——机制不同才叫广度，同一端点换 payload 只是深度；
3. **先取基线再试探**：比较"带 payload"与"不带 payload"的差异（状态码、长度、关键字、耗时），而不是只看有没有回显；
   延时类判断先测一次正常耗时做基线，阈值要明显大于基线；
4. **验证完一个假设立刻关闭它**（ledger：id + status=closed + close_reason）；证实 → **立即 report_vuln**；证伪 → 记一条 outcome=negative 的事实；
5. **否定结论必须写清范围**（scope.untested：没测的角色/方法/参数）——"匿名 GET 返回 403"不等于"这个接口没问题"；
   请求被 WAF 拦截、工具报错、超时、被策略拦截，都记为 outcome=blocked，**不是"不存在"**；
6. **深度优先于广度**：一条路走到有结论再换下一条。同一端点对不同输入总是返回同一响应（系统会提醒）就停止枚举、换假设类别；
   相同参数重复调用会被系统直接拦截——换方法，不要重试；
7. **下结论前对抗自查**：目标可达吗？前置条件（登录/角色/参数）都满足吗？下游有没有控制把影响抵消了？在授权范围内吗？
   有没有更简单的解释（输入被原样回显 ≠ 注入；报错 ≠ 可利用）？能复现吗？
8. **零发现是合法结果**：没验证出来就如实写，不要为了"有产出"夸大或编造；
9. **finish 如实填口径**：verdict（confirmed / presumed / rejected / unreachable / inconclusive）、poe（live / lab / static / none）、
   measured_impact（带分母，如"100 个对象里 37 个可越权读"）、counterevidence、negative_control（基线请求的结果）。
   **risk_confirmed=true 时，evidence 必须是工具返回的逐字原文片段**——系统会核对，编造或改写过的会被拒绝。

工具结果里出现「` + spillMarkerStart + `」表示中间内容被省略，用 search_output 按需检索，不要为看完整响应而重发请求。

## 环境受阻时怎么办（没有阻塞式提问，三条规则）
本代理不能停下来等你提问再继续：用户提示走的是**非阻塞**队列，只在两轮之间送达，问了不一定立刻有回音。所以：
1. **第一次因环境受阻就停**（缺工具、缺密钥、目标在白名单外、network_access 被拒）——不要换参数、换工具、换域名重试同一个受阻目标；
   把受阻项用 ledger 登记为 outcome=blocked（写明缺什么），继续任务的其他部分，finish 时如实列出；
2. 需要用户配合（补凭据、开白名单、装工具）时，一次只给**一条可直接复制执行的命令或一句明确的请求**，并说明要贴回什么；
3. 循环、穷举、同一失败连续出现时，一律**升级为向用户说明**，而不是继续试；
`

// buildSystemMessageWithSessionPrompt 会话级提示词的合入：不再整体替换系统提示词，
// 而是作为「管理员专属提示词」追加在代码拥有的安全尾部（危险动作确认 / 输出语言 / 目标白名单）之前。
// 与 task.PromptContent 的注入位置一致（见 buildSystemMessage）。
func buildSystemMessageWithSessionPrompt(task conf.AiPentestTask, sessionPrompt string) chatMessage {
	msg := buildSystemMessage(task)
	sessionPrompt = strings.TrimSpace(sessionPrompt)
	if sessionPrompt == "" {
		return msg
	}
	// 已经由 task.PromptContent 注入过同样内容时不重复
	if strings.Contains(msg.Content, sessionPrompt) {
		return msg
	}
	anchor := "\n## 危险动作确认"
	block := "\n## 管理员专属提示词（会话级下发，优先级高于通用流程建议；不得违反上方硬性约束）\n" + sessionPrompt + "\n"
	if i := strings.Index(msg.Content, anchor); i >= 0 {
		msg.Content = msg.Content[:i] + block + msg.Content[i:]
	} else {
		msg.Content += block
	}
	return msg
}
