package aiAgent

// 任务级审计「自动构建 POC」（2026-09-13 新增）
//
// 背景：粗筛（runAuditScan）只做模式匹配，产出的候选发现**没有 LLM 判定、也没有 POC 报文**；
// 之前只有用户在「代码审计结果」里手动点「AI 验证」才会走 CaVerifyTask 流程构建并发送 POC，
// 于是审计推送进扫描结果的漏洞"请求/响应都是空的"（实测 352 条 PocAttempted 全为 0）。
//
// 本文件让任务级审计会话在粗筛后**自动**对高等级候选执行：
//   源码级 LLM 判定（1 次调用） → confirmed 则构建 POC 并真实发送抓包（每轮 2 次调用）
// 结论（Status/AiNote/FixAdvice + Poc* 证据）写回 finding，随 AiTaskResult.AuditFindings 回传，
// 由控制器落库到 ca_finding；PocVerified 的发现自动推送扫描结果并绑定可复现报文。
//
// 开销控制：候选按等级过滤（默认高危及以上）+ 每轮上限（默认 20 条）+ 单条预算沿用
// ai.agent.auditVerifyMaxCalls（默认 3：1 次判定 + 1 轮 POC）。会话取消/超时立即停止。

import (
	"fmt"
	"sort"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
)

const (
	// defaultAuditAutoPocMax 未配置（负数/缺省）时的每轮自动验证上限
	defaultAuditAutoPocMax = 50
)

// effectiveAuditAutoPocMax 计算生效的「代码审计自动构建 POC 上限」（纯函数，便于单测）：
//   - 0  → 0（**无上限**：全部候选都自动验证）
//   - >0 → 原值（不再有 200 硬上限，避免截断几百条发现的审计任务）
//   - <0 → defaultAuditAutoPocMax(50)
//
// 传 0 给 pickAuditAutoPocCandidates 即表示不做截断（候选已按等级过滤 + 去重，条数天然有界）。
func effectiveAuditAutoPocMax(configured int) int {
	if configured < 0 {
		return defaultAuditAutoPocMax
	}
	return configured
}

// auditAutoVerify 对粗筛发现做「自动判定 + POC 验证」，就地改写 findings 元素
func auditAutoVerify(s *Session, findings []conf.AiAuditFinding) {
	if s == nil || len(findings) == 0 {
		return
	}
	cfg := s.currentConfig()

	// 0) 先自动去重并告知 AI 全貌（2026-09-13，用户要求）：
	//    同一处代码的多变体/带主机前缀路径会重复计数，去重后才是"实际待验证的问题数"。
	//    摘要同时用于：日志、进度事件（用户可见）、以及后续判定/POC 提示词（让 AI 知道全貌）。
	reps := auditDedupRepresentatives(findings)
	deduped := make([]conf.AiAuditFinding, 0, len(reps))
	for _, i := range reps {
		deduped = append(deduped, findings[i])
	}
	summary := auditSummaryText(len(findings), len(deduped), deduped)
	s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-01"}, "", s.Task.SessionId, summary)
	// 埋点（2026-09-17）：关键点①——去重完成。GUI 的工作流思维导图直接由这些埋点构建，
	// 不再靠正则解析下面这句话；Content 仍保留原文（会话过程页签照旧展示）。
	s.SendMilestone(conf.AiEventInfo, conf.AiMsAuditDedup, "代码审计去重完成："+summary, "",
		map[string]any{"total": len(findings), "deduped": len(deduped)})

	if !cfg.Agent.AuditAutoPoc {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-02"}, "", s.Task.SessionId)
		return
	}
	minRank := cfg.Agent.AuditAutoPocMinRank
	if minRank < 1 || minRank > 4 {
		minRank = 3 // 默认高危及以上
	}
	// 上限语义（2026-09-14 调整，用户要求）：
	//   0 = **无上限**（去重后符合等级的候选全部自动构建 POC）；
	//   > 0 = 最多验证该条数；
	//   < 0 / 未配置 = 默认 defaultAuditAutoPocMax(50)。
	// 注意：不再设"硬上限 200"——旧上限会把几百条发现的审计任务截断（用户实测被砍到 20 条）。
	// 安全性由候选池本身保证：候选已按等级过滤（默认高危及以上）且经去重，条数天然有界。
	maxN := effectiveAuditAutoPocMax(cfg.Agent.AuditAutoPocMax)

	// 候选：从**去重后的代表**里选（跳过已判定/低等级，按等级降序，上限截断）
	idxs := pickAuditAutoPocCandidates(findings, reps, minRank, maxN)
	if len(idxs) == 0 {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-03"}, "",
			minRank, len(deduped), s.Task.SessionId)
		return
	}
	limitText := "不限"
	if maxN > 0 {
		limitText = fmt.Sprintf("%d", maxN)
	}
	s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-04"}, "",
		s.Task.SessionId, len(idxs), minRank, limitText)
	// 埋点（2026-09-17）：关键点②——开始逐条构建 POC。这条埋点的 total 就是导图里
	// "N 个漏洞分支"的总数（用户原话："对 50 个代码审计漏洞进行 poc 构建"）。
	// target 一并带上：审计会话是**任务级**的，task 记录里没有 URL（见 AiTaskRecord），
	// 导图根节点要显示"任务名称(域名)"只能靠埋点带过去。
	s.SendMilestone(conf.AiEventInfo, conf.AiMsVerifyStart,
		fmt.Sprintf("自动验证：对 %d 条高等级发现构建 POC 并真实发送（无需手动操作）…", len(idxs)), "",
		map[string]any{"total": len(idxs), "target": auditFirstTarget(s), "minRank": minRank, "limit": limitText})

	// 服务商取**会话当前生效值**（2026-09-15）：此前用创建时的 cfg.Provider 快照，
	// 用户在 GUI 改了服务商或做了会话级模型切换，这一阶段仍在打旧服务商（用户实测
	// 「配置已热更新到 A，POC 阶段仍请求 B」的直接原因之一）。
	provider := s.EffectiveProvider()
	// 会话级调用器（2026-09-16）：本阶段的三次 LLM 调用与主循环共用同一套重试，
	// 重试期间切换模型/停止会话立即生效（见 llm_retry.go）。
	caller := s.newLLMCaller(provider)
	// POC 所需网络上下文与任务级 AI 会话同源（目标 URL = 任务种子；代理/Cookie/自定义头随任务）
	vt := conf.CaVerifyTask{
		SessionId: s.Task.SessionId, TaskIde: s.Task.TaskIde,
		TargetURLs:  s.Task.SeedUrls,
		TaskProxy:   s.Task.TaskProxy,
		TaskCookies: s.Task.TaskCookies,
		TaskHeaders: s.Task.TaskHeaders,
	}

	// 目标环境探测（2026-09-15 新增）：一次只读请求取 Server / X-Powered-By，供 POC 提示词判断目标平台。
	// 动因是真机缺陷——审计阶段跑在爬取之前且无工具，提示词里没有任何平台信息，
	// 于是 AI 把 Linux 的 /etc/passwd 打到了 Windows 目标上（响应头 Apache/2.4.39 (Win64) 已明示），
	// 必然 include 失败并判"未验证成功"。探测失败不阻断（envHint 为空即退化为原行为）。
	envHint := caTargetEnvHint(s.Task.TaskProxy, s.Task.TaskCookies, s.Task.TaskHeaders, vt.TargetURLs)
	if envHint != "" {
		s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-05"}, "", caOneLine(envHint, 300))
		s.SendProgress(conf.AiEventInfo, conf.LangStr("ai.audit_auto_pocEv-01", "目标环境探测（用于选择匹配平台的 POC 载荷）：")+caOneLine(envHint, 300),
			"", "", "", "", "")
	}

	confirmedCnt, fpCnt, failCnt, pocOK := 0, 0, 0, 0
	// llmFailCnt：其中**因 LLM 调用失败**而未完成的条数（failCnt 还含解析失败/额度为 0）
	llmFailCnt := 0
	// aborted：因 LLM 连续失败熔断而提前结束（区别于"额度用尽/正常跑完"）
	aborted := false
	// 标注阶段名：错误文案里显示"卡在哪一步"，用户不必再翻日志猜测（见 llm_failure.go）
	s.SetLLMPhase("代码审计自动验证")
	start := time.Now()
	for n, idx := range idxs {
		// 2026-09-16：改用 stopSignal —— 优雅停止不取消 ctx，只置位标志，故必须单独判。
		// 命中即"当前这条已处理完、下一条开始前退出"，不打断在途请求。
		if stop, _ := s.stopSignal(); stop {
			s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-06"}, "",
				s.Task.SessionId, n, len(idxs))
			break
		}
		f := &findings[idx]
		// 单条发现的 LLM 调用预算：由「单缺陷分析轮数」推导（1 次源码判定 + 2 次/轮）；
		// yaml 里显式配了 auditVerifyMaxCalls（>0）时以它为准（见 effectiveAuditCallBudget）。
		budget := newCaCallBudget(effectiveAuditCallBudget(
			cfg.Agent.AuditVerifyMaxCalls, cfg.Agent.AuditPerFindingTurns, true))
		codeCtx := readFileForVerify(s.Task.AuditPackageDirs, f.File, f.Line)
		if codeCtx == "" {
			codeCtx = f.Snippet
		}

		// 1) 源码级判定（1 次额度）
		if !budget.take() {
			f.Status = conf.AiAuditFindingPending
			f.AiNote = caVerifyFailPrefix + "配置限制：LLM 调用额度为 0，未执行源码判定"
			failCnt++
			// 埋点：**失败路径也要发一条 finding_done**。否则该发现不会出现在工作流导图里
			//（表现为"50 条候选只画出 40 个分支"，用户无从知道少的那 10 条发生了什么）。
			s.sendAuditFindingDone(f, n+1, len(idxs), "未执行源码判定（LLM 调用额度为 0）")
			continue
		}
		// 流式回调（2026-09-15）：源码判定的 AI 推理过程实时推给 GUI。
		// 此前这里传 nil → 审计阶段（本任务最耗时的部分）完全没有打字机效果，
		// 用户「看不到 AI 在实时思考」。回调内部已按 streamEnabled 门控，未开启推送时零开销。
		resp, _, err := s.chatLLM(s.Ctx, provider, []chatMessage{
			{Role: "system", Content: verifySourceSysPrompt},
			{Role: "user", Content: buildVerifySourcePrompt(*f, codeCtx) + "\n\n【本次代码审计全貌（已去重）】\n" + summary},
		}, nil, s.streamDeltaCB(), s.streamReasoningCB())
		if err != nil {
			// 停止信号优先（2026-09-16）：用户主动停止/超时导致的 ctx 取消不是服务商故障，
			// 不该冒充"LLM 调用失败"、更不该附"请检查服务商配置"的误导提示。
			// 命中即收尾退出（剩余候选保持 pending，由收尾对账与报告如实说明）。
			if stop, _ := s.stopSignal(); stop {
				s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-07"}, "",
					s.Task.SessionId, n, len(idxs))
				break
			}
			f.Status = conf.AiAuditFindingPending
			f.AiNote = caVerifyFailPrefix + "LLM 调用失败: " + err.Error()
			failCnt++
			llmFailCnt++
			s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-08"}, "", f.Id, err)
			// 首条 LLM 失败**立即冒泡到会话**（2026-09-15）：
			// 此前这里静默 `continue`，用户实测「50 条全部失败、耗时 10 分钟，界面一条报错都没有，
			// 只看到三条进度消息后就没后续了」——失败原因必须当场可见，不能等阶段结束的汇总。
			if llmFailCnt == 1 {
				s.SendProgress(conf.AiEventError, fmt.Sprintf(
					conf.LangStr("ai.audit_auto_pocEv-02", "代码审计自动验证：第 %d/%d 条的 LLM 调用失败，本阶段共 %d 条候选待验证。\n错误：%s\n%s"),
					n+1, len(idxs), len(idxs), truncateText(err.Error(), 300), llmRetryHintFor(err.Error())),
					"", "", "", "", "")
			}
			// 埋点：本条以"未完成"收尾（原因如实带上），导图分支据此标红/标灰而不是凭空消失。
			s.sendAuditFindingDone(f, n+1, len(idxs), "LLM 调用失败："+truncateText(err.Error(), 200))
			// 连续失败已熔断（服务商持续不可用 / 认证类错误；阈值见 llm_failure.go）：
			// 继续逐条打下去只会把剩余候选全部烧成"未验证"，且用户界面毫无反馈 → 立即停止。
			if s.LLMAbortReason() != "" {
				aborted = true
				s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-09"}, "",
					len(idxs)-n-1)
				break
			}
			continue
		}
		st, note, advice := parseVerifyJSON(resp.Content)
		if st == "" {
			f.Status = conf.AiAuditFindingPending
			f.AiNote = caVerifyFailPrefix + "LLM 输出无法解析: " + truncStr(resp.Content, 200)
			failCnt++
			// 2026-09-16：此前这里是**静默 continue** —— 该条在事件流里只体现为"进度少了一条"，
			// 用户无从知道它为何没有结论（信息量缺口）。补一条事件如实说明。
			// 2026-09-17：改用 finding_done 埋点（同一句话，同时供工作流导图画出该分支）。
			s.sendAuditFindingDone(f, n+1, len(idxs), "LLM 输出无法解析，本条未得出结论")
			continue
		}
		f.Status, f.AiNote, f.FixAdvice = st, note, advice

		// 思考过程可见性（2026-09-15）：源码级判定返回的"判定依据"就是本阶段 AI 的实际推理内容，
		// 此前它只被塞进 finding.AiNote，事件流里看不到 → 用户误以为"AI 什么都没做"。
		if strings.TrimSpace(note) != "" {
			s.SendProgress(conf.AiEventThought,
				fmt.Sprintf("[%s] %s", f.RuleName, note), "", "", "", "", "")
		}

		// 2) confirmed → 构建 POC 并真实发送（受剩余额度约束）
		if st == conf.AiAuditFindingConfirmed {
			confirmedCnt++
			verdict := conf.CaVerifyVerdict{FindingId: f.Id, Status: st, AiNote: note, FixAdvice: advice}
			verifyFindingWithPoc(s.Ctx, caller, *f, codeCtx, vt, &verdict, budget, summary, cfg.Agent.AuditPerFindingTurns, envHint, s.streamDeltaCB(), s.streamReasoningCB())
			applyPocToAuditFinding(f, &verdict)
			// 动作/观察可见性（2026-09-15）：本阶段会**真实发送 HTTP POC**，但此前完全不产生
			// action/observation 事件 —— 用户在会话过程里只看到一行行 info 汇总，
			// 「AI 调用工具 / 看到响应」全部不可见。这里把"构造并发送"与"响应要点"补上
			//（POC 是本阶段的真实外发动作，与 ReAct 循环的工具调用同级重要）。
			//
			// 注意：**只有真发出去才报 action**。构造 POC 的 LLM 调用失败 / 未给出 URL 时
			// `PocAttempted` 仍为 true 但 `PocURL` 为空，此前会打出一条
			// 「构建并真实发送 POC： 」的空动作，误导用户以为发起了请求。
			if verdict.PocAttempted && strings.TrimSpace(verdict.PocURL) != "" {
				// tool 填**真实动词** http_request（2026-09-16）：本阶段确实用任务网络配置
				// 发了一次真实 HTTP 请求，与 ReAct 侧的 http_request 同性质，
				// 复用同名可让图标/命名一致，排查时也不会误以为"没发请求"。
				// kind 标为 audit_poc，让 GUI 把它与模型主动选工具区分开（渲染「构建 POC」）。
				// 2026-09-17：改走 SendProgressRef —— 额外带上 Ref（本条发现的 Id），
				// 工作流导图据此把这个「构建 POC」动作挂到**对应的漏洞分支**下
				//（此前只能按事件位置区间猜归属，多条发现交错时必然错配）。
				s.SendProgressRef(conf.AiEventAction,
					fmt.Sprintf(conf.LangStr("ai.audit_auto_pocEv-03", "构建并真实发送 POC：%s %s"), verdict.PocMethod, verdict.PocURL),
					"http_request", auditPocActionArgs(&verdict), verdict.PocURL,
					conf.AiEventKindAuditPoc, f.Id)
			}
			// 观察结果：把"未验证成功的原因"一并显示（2026-09-15）。
			// 此前只在**完全没拿到响应**时显示 PocError；而"已发送但判定未通过"的场景只显示响应，
			// 用户看到一串 HTTP 200 却不知道为何判失败（常见原因是额度用尽、只跑了 1 轮）。
			switch {
			case strings.TrimSpace(verdict.PocResponse) != "" && f.PocVerified == 0:
				reason := strings.TrimSpace(verdict.PocError)
				if reason == "" {
					reason = "判定未通过（响应中未见可确证的利用证据）"
				}
				// Ref 带上发现 Id：这三条 observation（POC 结果）与上面的 action 同属一条发现。
				// 注意这里 Args 被**完整响应报文**占满，无法再塞结构化载荷，故只能靠 Ref 归组。
				s.SendProgressRef(conf.AiEventObservation,
					fmt.Sprintf(conf.LangStr("ai.audit_auto_pocEv-04", "HTTP %d｜%s\n—— 未通过判定：%s"),
						verdict.PocStatusCode, auditPocRespSummary(&verdict), reason),
					"", verdict.PocResponse, verdict.PocURL, "", f.Id)
			case strings.TrimSpace(verdict.PocResponse) != "":
				s.SendProgressRef(conf.AiEventObservation,
					fmt.Sprintf("HTTP %d｜%s", verdict.PocStatusCode, auditPocRespSummary(&verdict)),
					"", verdict.PocResponse, verdict.PocURL, "", f.Id)
			case strings.TrimSpace(verdict.PocError) != "":
				s.SendProgressRef(conf.AiEventObservation,
					conf.LangStr("ai.audit_auto_pocEv-05", "POC 未取得响应：")+verdict.PocError, "", "", verdict.PocURL, "", f.Id)
			}
			if f.PocVerified == 1 {
				pocOK++
			}
		} else {
			fpCnt++
		}
		// 埋点（2026-09-17）：本条发现验证完成 —— 进度行**升级为里程碑**（同一句话、
		// 同一个事件位置，额外带上 Kind/Ref/载荷），会话过程页签的观感不变，
		// 而工作流导图可直接按 Ref 把这条发现画成一个分支并标出 POC 成败。
		// 进度行**带上文件:行**（2026-09-16）：此前只有规则名，而同一规则在一轮里常有几十条命中
		//（如 "PHP SQL 注入：mysqli_query（直接调用）" × 15），用户看到一长串**一模一样**的行，
		// 无法判断进度、也无法对到具体代码——这正是"批量脚本产生的会话信息量天生偏少"的主因之一。
		// 定位格式与收尾对账（reconcile.go 的 auditFindingName）保持一致。
		s.sendAuditFindingDone(f, n+1, len(idxs), "")
	}

	doneSummary := fmt.Sprintf("自动验证完成：候选 %d 条，判定确认 %d / 误报 %d / 未完成 %d，POC 验证成功 %d 条（耗时 %s）",
		len(idxs), confirmedCnt, fpCnt, failCnt, pocOK, time.Since(start).Round(time.Second))
	if llmFailCnt > 0 {
		doneSummary += fmt.Sprintf("｜其中 %d 条因 LLM 调用失败未完成", llmFailCnt)
	}
	if aborted {
		// 熔断中止必须显式告知 GUI（否则用户看到的是"跑完了但一堆未验证"，与真因无关）
		doneSummary += "｜**已中途中止**：LLM 连续失败判定服务商不可用，" + llmRetryHintFor("")
	}
	s.LogInfo(conf.LogOption{LangKey: "ai.AuditPoc-10"}, "", s.Task.SessionId, doneSummary)
	// 埋点（2026-09-17）：关键点④——汇总。这条载荷是导图上"候选/判定确认/误报/POC 成功"
	// 这些数字的来源（阶段节点与根节点直接读它，不再去正则匹配上面那句话）。
	donePayload := map[string]any{
		"candidates": len(idxs),
		"confirmed":  confirmedCnt,
		"falsePos":   fpCnt,
		"unfinished": failCnt,
		"pocOk":      pocOK,
		"llmFail":    llmFailCnt,
		"aborted":    aborted,
	}
	// 失败面大的汇总必须用 **error 级别**（红色、与普通进度区分开）：
	// 此前无论结果如何都推 info，用户实测"50 条全失败"看起来和"正常跑完"一模一样。
	// 判定：熔断中止，或未完成占比过半（说明这一阶段基本没跑成）。
	if aborted || (len(idxs) > 0 && failCnt*2 >= len(idxs)) {
		s.SendMilestone(conf.AiEventError, conf.AiMsVerifyDone, doneSummary, "", donePayload)
		return
	}
	s.SendMilestone(conf.AiEventInfo, conf.AiMsVerifyDone, doneSummary, "", donePayload)
}

// pickAuditAutoPocCandidates 从**给定的候选下标集合**（通常是去重后的代表）中筛出自动验证目标：
// 跳过已判定（confirmed/false_positive）的、跳过等级低于 minRank 的，按等级降序（严重优先）排列，
// 再按 maxN 截断。**maxN <= 0 表示不限制（全部自动验证）**。同等级保持候选原顺序（SliceStable）。
//
// 2026-09-13 两次调整：① 原按粗筛产出顺序取前 N，高危候选多于上限时可能漏掉更严重的 → 改等级降序；
// ② 候选先经 auditDedupRepresentatives 去重，避免同类变体重复占用上限。
func pickAuditAutoPocCandidates(findings []conf.AiAuditFinding, candIdx []int, minRank, maxN int) []int {
	idxs := make([]int, 0, len(candIdx))
	for _, i := range candIdx {
		if i < 0 || i >= len(findings) {
			continue
		}
		f := findings[i]
		if f.Status == conf.AiAuditFindingConfirmed || f.Status == conf.AiAuditFindingFalsePositive {
			continue
		}
		// 区间推断的依赖候选不参与自动 POC（2026-09-14）：版本只是区间下界、实际安装版本未知，
		// 拿"可能受影响"去对目标发请求既无依据也浪费预算；人工确认版本后再验证才有意义。
		if isScaRangeDerivedFinding(f) {
			continue
		}
		if f.RiskLevel < minRank {
			continue
		}
		idxs = append(idxs, i)
	}
	// 等级降序；同等级时**源码发现优先于依赖（SCA）发现**（SliceStable 保持其余原顺序）：
	// 依赖漏洞通常无法用"对目标发 HTTP POC"的方式验证，不应挤占源码发现的自动验证预算；
	// 预算有余时它们仍会被验证（2026-09-14）。
	sort.SliceStable(idxs, func(a, b int) bool {
		fa, fb := findings[idxs[a]], findings[idxs[b]]
		if fa.RiskLevel != fb.RiskLevel {
			return fa.RiskLevel > fb.RiskLevel
		}
		return !isScaFinding(fa) && isScaFinding(fb)
	})
	if maxN > 0 && len(idxs) > maxN {
		idxs = idxs[:maxN]
	}
	return idxs
}

// auditFindingPos 发现的"文件:行"定位（进度行/说明事件用）。
//
// 存在的意义：同一规则在一轮里常有几十条命中，只报规则名时**事件流无法与具体代码对应**。
// 格式与收尾对账的 auditFindingName 一致（`(file:line)`），便于交叉核对。
func auditFindingPos(f *conf.AiAuditFinding) string {
	if f == nil {
		return ""
	}
	file := strings.TrimSpace(f.File)
	if file == "" {
		if f.Line > 0 {
			return fmt.Sprintf("L%d", f.Line)
		}
		return ""
	}
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", file, f.Line)
	}
	return file
}

// ============================================================================
// 里程碑埋点（2026-09-17）—— 工作流思维导图的数据源
// ============================================================================
// 埋点理念（用户原话）："相当于是在关键的地方加上埋点，然后通过埋点自动构建这个思维图"。
//
// 由此确定的规则：埋点只加在**流水线关键点**上（去重完成 / 开始逐条构建 POC /
// 单条发现结论 / 汇总 / POC 真实发送与响应），且每条埋点都同时满足两件事：
//   - 人看得懂：Content 是一句完整的中文（会话过程页签照旧展示，不因埋点而变难读）；
//   - 机器看得懂：Ref 指出"这条属于哪个发现"，载荷 JSON 给出结构化字段。
// GUI 侧（utils/workflowMindmap.ts）优先按埋点画图，拿不到埋点的旧会话才回退到文本解析。

// auditFirstTarget 本会话的目标（导图根节点"任务名称(域名)"里域名的来源）。
//
// 为什么必须由埋点带过去：审计会话是**任务级**的，控制器下发给 GUI 的会话记录里
// 没有目标 URL 字段（见 GUI 的 AiTaskRecord），GUI 只能从事件流里取。
func auditFirstTarget(s *Session) string {
	if s == nil {
		return ""
	}
	if u := strings.TrimSpace(s.Task.VulnDetail.URL); u != "" {
		return u
	}
	for _, u := range s.Task.SeedUrls {
		if t := strings.TrimSpace(u); t != "" {
			return t
		}
	}
	return ""
}

// auditFindingStatusText 发现状态 → 中文短标签（进度行与导图分支共用同一口径）。
// 未识别的状态一律显示"未完成"（不编造结论）。
func auditFindingStatusText(status string) string {
	switch strings.TrimSpace(status) {
	case conf.AiAuditFindingConfirmed:
		return "已确认"
	case conf.AiAuditFindingFalsePositive:
		return "误报"
	case conf.AiAuditFindingUncertain, "need_more_info":
		// need_more_info 是工具写入的等价写法（见 tool_audit.go auditFindingsUpdate 的归一说明）
		return "存疑"
	default:
		return "未完成"
	}
}

// auditFindingDonePayload 单条发现结论的埋点载荷。
// `verdict` 是 GUI 判定"该漏洞构建 POC 是否成功"的**唯一依据**（不再解析文案）：
// poc_ok=实测通过 / poc_fail=发了但未通过 / poc_dry_run=危险操作未发送 / no_poc=未构建。
func auditFindingDonePayload(f *conf.AiAuditFinding, index, total int, reason string) map[string]any {
	m := map[string]any{"index": index, "total": total}
	if f == nil {
		return m
	}
	if f.Id != "" {
		m["ref"] = f.Id
	}
	if f.RuleName != "" {
		m["rule"] = f.RuleName
	}
	// loc 与进度行同格式（file:line）：GUI 的旧文本解析路径也认这个形状，两条路径口径一致
	if pos := auditFindingPos(f); pos != "" {
		m["loc"] = pos
	}
	if f.RiskLevel > 0 {
		m["risk"] = f.RiskLevel
	}
	m["status"] = f.Status
	m["pocAttempted"] = f.PocAttempted
	m["pocVerified"] = f.PocVerified
	m["pocDryRun"] = f.PocDryRun
	if f.PocStatusCode > 0 {
		m["http"] = f.PocStatusCode
	}
	switch {
	case f.PocVerified == 1:
		m["verdict"] = "poc_ok"
	case f.PocDryRun == 1:
		m["verdict"] = "poc_dry_run"
	case f.PocAttempted == 1:
		m["verdict"] = "poc_fail"
	default:
		m["verdict"] = "no_poc"
	}
	if reason != "" {
		m["reason"] = reason
	}
	// 判定依据（"凭什么说成功"）：用户 2026-09-16 明确要求展示，此处一并进载荷供气泡详情用
	if ev := pocEvidenceOf(f.AiNote); ev != "" {
		m["evidence"] = truncStr(ev, 300)
	}
	return m
}

// sendAuditFindingDone 发「单条发现验证完成」埋点（进度行**升级**而来，不是新增一行）。
//
// 三条路径（额度为 0 / LLM 失败 / 正常收尾）都调用本方法，保证**凡处理过的发现都有一条埋点**：
// 否则导图会出现"50 条候选只画出 40 个分支"，而用户无从知道其余 10 条发生了什么。
func (s *Session) sendAuditFindingDone(f *conf.AiAuditFinding, index, total int, reason string) {
	if f == nil {
		return
	}
	pos := auditFindingPos(f)
	if pos != "" {
		pos = "(" + pos + ")"
	}
	text := fmt.Sprintf("自动验证 %d/%d：%s%s → %s%s",
		index, total, f.RuleName, pos, auditFindingStatusText(f.Status), auditPocSuffix(f))
	if reason != "" {
		text += "｜" + reason
	}
	s.SendMilestone(conf.AiEventInfo, conf.AiMsFindingDone, text, f.Id,
		auditFindingDonePayload(f, index, total, reason))
}

// auditRefFromToolArgs 从工具参数里取"本次调用针对的审计发现 Id"（2026-09-17）。
//
// 用途：AI 在 ReAct 循环里针对某条审计发现调工具（如 audit_findings 的 detail/update，
// 参数里带 `id: f-0001`）时，工作流导图把这次调用挂到**该漏洞分支**下。
//
// 严格只认 `f-<数字>` 形状：其它工具的 id 参数（任务 Id / 节点 UUID 等）与漏洞分支无关，
// 误当成 Ref 会把工具调用挂到错误分支——那比不挂更糟（用户会据此误判 AI 干了什么）。
// 无法识别就返回空串（该动作按"会话级工具调用"处理）。
func auditRefFromToolArgs(args map[string]any) string {
	id := strings.TrimSpace(argsGetString(args, "id"))
	if len(id) < 3 || id[0] != 'f' || id[1] != '-' {
		return ""
	}
	for _, c := range id[2:] {
		if c < '0' || c > '9' {
			return ""
		}
	}
	return id
}

// pocJudgeMarker POC 判定依据在 AiNote 里的行首标记（见 caVerifyPoc.go 的写入处）。
// 之所以按标记找而不是取整个 AiNote：AiNote 还含源码级判定的结论，
// 而"凭什么说 POC 验证成功"只由**判定那一轮的理由**回答。
const pocJudgeMarker = "[POC 验证 第"

// pocEvidenceOf 从 AiNote 里提取 POC 判定的**客观依据**（"[POC 验证 第N轮] <依据>"）。
//
// 背景（2026-09-16 用户反馈）：界面上只有"（POC 验证成功）"这个 LLM 生成的标签，
// 没有"凭什么说成功"。判定依据其实一直写在 AiNote 里，只是**没展示到事件流**。
// 多轮尝试时取**最后一轮**（成功的判定必然来自最后一轮，见 verifyFindingWithPoc 的
// "verified 即 return"），故倒序找第一条命中即可。
func pocEvidenceOf(aiNote string) string {
	lines := strings.Split(aiNote, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		idx := strings.Index(line, pocJudgeMarker)
		if idx < 0 {
			continue
		}
		// 跳过 "…第N轮] " 前缀，取后面的依据正文
		if j := strings.Index(line[idx:], "] "); j >= 0 {
			if ev := strings.TrimSpace(line[idx+j+2:]); ev != "" {
				return ev
			}
		}
	}
	return ""
}

// auditPocSuffix 进度文案里的 POC 结果后缀。
//
// 2026-09-16：验证成功时**附上判定依据**——用户反馈"只有一个 LLM 生成的标签、
// 没有凭什么说成功"，而依据本就在 AiNote 里（此前只落库不展示）。
// 依据截断到 120 字：进度行是"一行摘要"，完整依据仍可在发现详情/报文页签查看。
func auditPocSuffix(f *conf.AiAuditFinding) string {
	if f.PocVerified == 1 {
		if ev := pocEvidenceOf(f.AiNote); ev != "" {
			return "（POC 验证成功，已附可复现报文｜判定依据：" + truncStr(ev, 120) + "）"
		}
		return "（POC 验证成功，已附可复现报文）"
	}
	// 危险操作「已构建但未发送」（2026-09-16）：不能说"未验证成功"——请求根本没发出去，
	// 那样会误导用户以为是发出去后失败了（与 3.125/3.126 的口径保持一致）。
	if f.PocDryRun == 1 {
		return "（POC 已构建但未发送·危险操作，需人工确认后手动发起）"
	}
	if f.PocAttempted == 1 {
		return "（POC 未验证成功）"
	}
	return ""
}

// auditPocActionArgs action 事件参数（GUI「调用工具」胶囊下的一行摘要）。
// 复用 GUI 已识别的 method/url 字段，使其与 ReAct 循环的 http_request 动作展示一致。
func auditPocActionArgs(v *conf.CaVerifyVerdict) string {
	if v == nil {
		return ""
	}
	m := strings.ToUpper(strings.TrimSpace(v.PocMethod))
	if m == "" {
		m = "GET"
	}
	return fmt.Sprintf(`{"method":%q,"url":%q,"note":"代码审计自动验证：为已确认的源码漏洞构造并真实发送 POC"}`, m, v.PocURL)
}

// auditPocRespSummary observation 事件的要点摘要（响应体前若干行）。
// 完整响应放在事件的 Args 里（GUI 观察气泡默认折叠、可展开查看），摘要用于一眼看清结果。
func auditPocRespSummary(v *conf.CaVerifyVerdict) string {
	if v == nil {
		return ""
	}
	body := strings.TrimSpace(v.PocResponse)
	if body == "" {
		return "（空响应体）"
	}
	lines := strings.Split(body, "\n")
	kept := lines
	if len(kept) > 6 {
		kept = kept[:6]
	}
	out := strings.TrimSpace(strings.Join(kept, " "))
	if len(out) > 240 {
		out = out[:240] + "…"
	}
	if len(lines) > len(kept) {
		out += fmt.Sprintf("（共 %d 行，展开可看完整报文）", len(lines))
	}
	return out
}
