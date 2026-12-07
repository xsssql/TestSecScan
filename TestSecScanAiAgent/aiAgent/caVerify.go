package aiAgent

// ============================================================================
// caVerify —— 代码审计发现 AI 验证执行器（2026-08-30 第二期）
// ============================================================================
// 控制器把待验证发现（含审计包 base64）随 CaVerifyTask 下发到空闲 AiAgent：
//   1) 审计包落盘解压（复用 saveAndExtractAuditPackages）；
//   2) 逐条发现读取命中文件上下文（命中行 ±60 行，≤120KB）；
//   3) 单条 LLM 判定（JSON 输出：status/ai_note/fix_advice）；
//   4) 结论经 CaVerifyResult 回传控制器（更新 ca_finding 并转发 GUI）。
// 逐条串行调用、单条失败不中断整批。
// ============================================================================

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	conf "github.com/AiAgent/confType"
	"github.com/TestSecTcpSec/taskcharset"
)

// RunCaVerify 验证任务执行入口（aiFun 解析 tcpData 后转调；内部异步运行）
func RunCaVerify(vt conf.CaVerifyTask) {
	if vt.SessionId == "" || len(vt.Findings) == 0 {
		return
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.caVerify-01"}, "", vt.SessionId, "条数=", len(vt.Findings))
	go runCaVerify(vt)
}

// readFileForVerify 读取发现对应文件的上下文窗口（命中行 ±60 行，≤120KB）。
//
// 2026-09-14：relPath 先精确匹配，再逐级去掉前导目录段重试——兼容历史 `ca_finding.File`
// 带 `127.0.0.1/` 等前缀的记录（统一平铺解压前入库的旧数据），避免这些发现验证时拿不到代码上下文。
func readFileForVerify(dirs []string, relPath string, lineNo int) string {
	relPath = strings.TrimSpace(filepath.ToSlash(relPath))
	if relPath == "" || strings.Contains(relPath, "..") {
		return ""
	}
	cands := []string{relPath}
	segs := strings.Split(relPath, "/")
	for i := 1; i < len(segs); i++ {
		cands = append(cands, strings.Join(segs[i:], "/"))
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, cand := range cands {
			if cand == "" || strings.Contains(cand, "..") {
				continue
			}
			full := filepath.Join(dir, filepath.FromSlash(cand))
			rel, err := filepath.Rel(dir, full)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue // 路径穿越防护
			}
			data, err := os.ReadFile(full)
			if err != nil || len(data) > 120*1024 {
				continue
			}
			allLines := strings.Split(string(data), "\n")
			lo := lineNo - 60
			if lo < 1 {
				lo = 1
			}
			hi := lineNo + 60
			if hi > len(allLines) {
				hi = len(allLines)
			}
			if lineNo > len(allLines) {
				return strings.Join(allLines, "\n")
			}
			return strings.Join(allLines[lo-1:hi], "\n")
		}
	}
	return ""
}

// caVerifyFailPrefix AI 验证**执行失败**（会话/网络/token/输出解析）时写在 AiNote 前的稳定标记。
//
// 契约（镜像约束）：GUI `src/components/js/utils/caFindingDedup.ts` 的 `CA_VERIFY_FAIL_PREFIX` 必须与本值逐字一致。
// 这类发现 Status 仍保持 `pending`（不擅自判成漏洞或误报），界面据前缀显示「AI判定错误」标签，
// 提示"未完成验证"而非"无问题"，供人工一键标记处理。
const caVerifyFailPrefix = "[AI验证失败] "

// runCaVerify 验证主流程（串行逐条，单条失败不中断整批）
func runCaVerify(vt conf.CaVerifyTask) {
	// 0) 任务级页面编码（2026-10-11）：本链路是控制器**独立派发**的（GUI 右键「AI 验证」/
	//    「AI 构建 POC」），**可能没有**同 TaskIde 的会话 ⇒ 没有会话注册表可用，
	//    必须用下发报文里带的 PageEncoding 建一份。
	//
	//    `RegisterSpecIfAbsent` 而非 `RegisterSpec`：会话若已登记就沿用它那份 ——
	//    那份可能已经探测并固定了站点编码，覆盖等于把探测结果丢掉（见 taskcharset 包注释）。
	//    POC 链路的取值处见 caVerifyPoc.go `taskcharset.Get(vt.TaskIde)`。
	taskcharset.RegisterSpecIfAbsent(vt.TaskIde, vt.PageEncoding)

	// 1) 审计包落盘解压（供读取命中文件上下文）
	dirs := make([]string, 0, 2)
	if len(vt.AuditPackages) > 0 {
		mini := conf.AiPentestTask{TaskIde: vt.TaskIde, AuditPackages: vt.AuditPackages}
		if ds, err := saveAndExtractAuditPackages(&mini); err == nil {
			dirs = append(dirs, ds...)
		} else {
			conf.LogDebug(conf.LogOption{LangKey: "ai.caVerify-02"}, "", err)
		}
	}

	// 2) LLM 客户端与配置
	llm := newLLMClient()
	cfg := Manager.GetConfig()
	provider := cfg.Provider
	// 调用器（2026-09-16）：手动「AI 验证」没有会话，故只接重试策略与日志；
	// 服务商业务错误同样会按配置重试（默认 10 次 × 6 秒），不再是"一次失败就整条验证失败"。
	caller := newLLMCaller(llm, cfg.Agent, provider, nil, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	result := conf.CaVerifyResult{SessionId: vt.SessionId}
	sysPrompt := verifySourceSysPrompt

	for _, f := range vt.Findings {
		verdict := conf.CaVerifyVerdict{FindingId: f.Id, Status: "pending"}
		// 单条发现的 LLM 调用预算（2026-09-13，2026-09-23 改由轮数推导）：
		// 用户界面上填的是「单缺陷分析轮数」（ai.agent.auditPerFindingTurns），
		// 引擎扣减的是调用次数 —— 换算见 effectiveAuditCallBudget。
		// 若 yaml 里显式配了 auditVerifyMaxCalls（>0）则以它为准（高级用法/兼容旧配置）。
		budget := newCaCallBudget(effectiveAuditCallBudget(
			cfg.Agent.AuditVerifyMaxCalls, cfg.Agent.AuditPerFindingTurns, true))
		codeCtx := ""
		if f.File != "" {
			codeCtx = readFileForVerify(dirs, f.File, f.Line)
		}
		if codeCtx == "" && f.Snippet != "" {
			codeCtx = f.Snippet
		}

		// 「直接构建 POC」模式（2026-09-16）：GUI 右键「AI构建POC」/「未验证一键AI构建POC」。
		// 用户针对的是**从未验证过**的发现（PocAttempted=0），意图是"直接试构建并发出去"，
		// 故跳过源码级 LLM 判定这一步（省 1 次调用），直接进入 POC 构建 → 发送 → 判定。
		//
		// 目标 URL 缺失时 verifyFindingWithPoc 会自行填 PocError（"任务无可用目标 URL…"），
		// 结论仍会回传，界面显示"验证未成功 + 原因"，不会静默。
		if vt.DirectPoc {
			// 刻意**不预扣额度**：普通路径那次 take() 对应"源码判定"这一次真实 LLM 调用，
			// 本模式跳过了它，就不该扣——否则等于白烧一次额度（默认预算 3 次，
			// 扣掉后只剩 1 轮 POC；不扣则 1 整轮 + 余 1 次）。
			// 额度不足的情形由 verifyFindingWithPoc 自己处理（它会在 take() 失败时写 PocError）。
			//
			// envHint：与自动审计链路一样先探一次目标平台，让载荷能匹配系统
			// （2026-09-15 的教训：不探平台会把 Linux 路径打到 Windows 目标上）。
			// 直接构建模式下用户没有"源码判定"这一步可依赖，环境提示价值更大。
			envHint := caTargetEnvHint(vt.TaskProxy, vt.TaskCookies, vt.TaskHeaders, vt.TargetURLs)
			verifyFindingWithPoc(ctx, caller, f, codeCtx, vt, &verdict, budget,
				"", cfg.Agent.AuditPerFindingTurns, envHint, nil, nil)
			// 本模式没有源码判定结论：POC 成功即视为 confirmed（与自动审计链路
			// "pending 起步、POC 验证成功才 confirmed" 的口径不同——这里用户的诉求就是构建 POC）。
			if verdict.PocVerified {
				verdict.Status = "confirmed"
			}
			verdicts_append(&result, verdict)
			continue
		}

		userPrompt := buildVerifySourcePrompt(f, codeCtx)
		// 源码级判定消耗 1 次额度；额度为 0（理论不可能，配置已收敛到 >=1）时跳过该条
		if !budget.take() {
			verdict.Status = "pending"
			verdict.AiNote = caVerifyFailPrefix + "配置限制：LLM 调用额度为 0，未执行源码判定"
			verdicts_append(&result, verdict)
			continue
		}
		resp, _, err := caller.CallNoTools(ctx, []chatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		}, nil, nil)
		if err != nil {
			conf.LogDebug(conf.LogOption{LangKey: "ai.caVerify-03"}, "", f.Id, err)
			result.FailCnt++
			verdict.AiNote = caVerifyFailPrefix + "LLM 调用失败: " + err.Error()
			verdicts_append(&result, verdict)
			continue
		}
		st, note, advice := parseVerifyJSON(resp.Content)
		verdict.Status = st
		verdict.AiNote = note
		verdict.FixAdvice = advice
		if st == "" {
			verdict.Status = "pending"
			verdict.AiNote = caVerifyFailPrefix + "LLM 输出无法解析: " + truncStr(resp.Content, 200)
		} else {
			result.OkCnt++
		}
		// 源码判定为 confirmed 时，进一步「AI 构建 POC → 真实发送 → 抓包 → 判定」（受预算约束）；
		// 产出可复现报文，PocVerified=true 的发现由控制器回写扫描结果。失败只记 PocError。
		if verdict.Status == "confirmed" {
			// 手动「AI 验证」链路（CaVerifyTask）没有会话事件流，故不传流式回调（nil）
			// 手动验证链路：无会话事件流（onDelta=nil），也不做目标环境探测（envHint 空）
			verifyFindingWithPoc(ctx, caller, f, codeCtx, vt, &verdict, budget, "", cfg.Agent.AuditPerFindingTurns, "", nil, nil)
		}
		verdicts_append(&result, verdict)
	}

	// 3) 回传控制器
	if conf.Call.SendTaskEventToController != nil {
		_ = conf.Call.SendTaskEventToController(conf.AiCmdCaVerifyResult, result)
	}
	conf.LogDebug(conf.LogOption{LangKey: "ai.caVerify-04"}, "", result.OkCnt, "失败", result.FailCnt)
}

func verdicts_append(r *conf.CaVerifyResult, v conf.CaVerifyVerdict) {
	r.Verdicts = append(r.Verdicts, v)
}

// parseVerifyJSON 从 LLM 输出中提取判定 JSON（容忍 ```json 包裹与前后杂文本）
func parseVerifyJSON(text string) (status, note, advice string) {
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return
	}
	var out struct {
		Status    string `json:"status"`
		AiNote    string `json:"ai_note"`
		FixAdvice string `json:"fix_advice"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return
	}
	status = strings.TrimSpace(out.Status)
	if status != "confirmed" && status != "false_positive" && status != "pending" {
		status = ""
	}
	return status, strings.TrimSpace(out.AiNote), strings.TrimSpace(out.FixAdvice)
}

func truncStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
