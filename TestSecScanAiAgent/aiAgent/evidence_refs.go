package aiAgent

import (
	"fmt"
	conf "github.com/AiAgent/confType"
	"strings"
)

// ============================================================================
// evidence_refs —— 发现 ↔ 流量证据绑定（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R2）
// ============================================================================
// 借鉴 ARTEX 的 traffic_refs（agent/tools.go:1908、docs/vulnerability-traffic-evidence.md）：
// 上报发现时用 {seq, role, note} 引用**本会话观察日志里的真实交互**（工具返回值里带 seq，不用猜），
// 角色四选一：baseline（基线）/ proof（证明）/ verification（复验）/ supporting（佐证）。
//   - 绑定可选，但要么全成功要么全失败：引用了不存在的 seq 整个上报被拒（防止编造证据）；
//   - 角色齐全性是**降级不是拒绝**：没绑 proof 角色时在 EvidenceNote 里写明"未绑定证明流量"；
//     proof 的输出与 baseline 完全相同时点名"证明流量与基线相同"；
//   - 被引用的交互由代理侧从观察日志复制进报告（截断 32KB），控制器按内容哈希存成快照文件，
//     漏洞记录里只留哈希——流量被修剪后证据仍在。
// 与阶段 4 的报文溯源是两层：溯源回答"你发的吗"，绑定回答"证据在哪"。
// ============================================================================

const evidenceRefOutputMax = 32 * 1024 // 单条证据输出进入报告的上限（字节）

var evidenceRefRoles = map[string]bool{"baseline": true, "proof": true, "verification": true, "supporting": true}

// parseEvidenceRefs 解析并校验 evidence_refs；任何一条不合法都返回错误（全有或全无）
func parseEvidenceRefs(s *Session, args map[string]any) ([]conf.AiEvidenceRef, error) {
	raw, ok := args["evidence_refs"]
	if !ok || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, nil
	}
	refs := make([]conf.AiEvidenceRef, 0, len(list))
	obs := s.getObservations()
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("evidence_refs[%d] 不是对象（应为 {seq, role, note}）", i)
		}
		role := strings.ToLower(strings.TrimSpace(argsGetString(m, "role")))
		if !evidenceRefRoles[role] {
			return nil, fmt.Errorf("evidence_refs[%d].role 无效：%q（允许 baseline / proof / verification / supporting）", i, role)
		}
		seqFloat, ok := m["seq"].(float64)
		if !ok || seqFloat <= 0 {
			return nil, fmt.Errorf("evidence_refs[%d].seq 缺失或非法（填工具返回值里的 seq）", i)
		}
		seq := int64(seqFloat)
		rec, found := obs.get(seq)
		if !found {
			return nil, fmt.Errorf("evidence_refs[%d] 引用的 seq=%d 不在本会话的观察日志里——只能引用工具实际返回过的 seq", i, seq)
		}
		refs = append(refs, conf.AiEvidenceRef{
			Seq: seq, Role: role, Note: truncateRunes(strings.TrimSpace(argsGetString(m, "note")), 200),
			Tool: rec.Tool, URL: rec.URL, Success: rec.Success,
			Output: truncateBytes(rec.Output, evidenceRefOutputMax),
		})
	}
	return refs, nil
}

func truncateBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// evidenceRoleNote 角色齐全性检查：返回要写进 EvidenceNote 的提示（空串 = 没有问题）
func evidenceRoleNote(refs []conf.AiEvidenceRef) string {
	if len(refs) == 0 {
		return ""
	}
	var proof, baseline *conf.AiEvidenceRef
	for i := range refs {
		switch refs[i].Role {
		case "proof":
			if proof == nil {
				proof = &refs[i]
			}
		case "baseline":
			if baseline == nil {
				baseline = &refs[i]
			}
		}
	}
	if proof == nil {
		return "未绑定证明流量（evidence_refs 缺 proof 角色）"
	}
	if baseline != nil && proof.Output != "" && proof.Output == baseline.Output {
		return "证明流量与基线相同（proof 与 baseline 的工具输出一致，请确认探测请求确实带上了载荷）"
	}
	return ""
}

// autoBindEvidenceRefs 模型没给 evidence_refs 时代为绑定（2026-12-19 真机联调发现：同一模型有时带 3 条
// 证据、有时一条不带，靠提示词约束不稳定）。规则是确定性的：取上报请求行里的「路径?查询」，
// 在观察日志里找工具入参含同一目标的调用——最近一条成功的是 proof；同一路径、查询不同且输出不同的
// 最近一条是 baseline（没有就不硬凑）。只绑定系统自己核对上的真实交互，不会凭空造证据。
func autoBindEvidenceRefs(s *Session, protocol, reqText string) []conf.AiEvidenceRef {
	if strings.EqualFold(strings.TrimSpace(protocol), "tcp") || strings.EqualFold(strings.TrimSpace(protocol), "udp") {
		return nil
	}
	first := strings.TrimSpace(strings.SplitN(reqText, "\n", 2)[0])
	parts := strings.Fields(first)
	if len(parts) < 2 {
		return nil
	}
	target := normForMatch(parts[1])
	if target == "" || target == "/" {
		return nil
	}
	path := target
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	obs := s.getObservations().all()
	ref := func(rec observation, role, note string) conf.AiEvidenceRef {
		return conf.AiEvidenceRef{Seq: rec.Seq, Role: role, Note: note, Tool: rec.Tool, URL: rec.URL,
			Success: rec.Success, Output: truncateBytes(rec.Output, evidenceRefOutputMax)}
	}
	var proof, baseline *conf.AiEvidenceRef
	var proofOut string
	for i := len(obs) - 1; i >= 0; i-- {
		rec := obs[i]
		if !rec.Success || rec.Tool == "report_vuln" || rec.Tool == "ledger" {
			continue
		}
		args := normForMatch(rec.Args)
		if proof == nil {
			if strings.Contains(args, target) {
				r := ref(rec, "proof", "系统自动绑定：入参与上报请求一致")
				proof, proofOut = &r, rec.Output
			}
			continue
		}
		// 基线：同一路径、入参不含证明目标、输出与证明不同
		if strings.Contains(args, path) && !strings.Contains(args, target) && normForMatch(rec.Output) != normForMatch(proofOut) {
			r := ref(rec, "baseline", "系统自动绑定：同一路径的另一次请求")
			baseline = &r
			break
		}
	}
	if proof == nil {
		return nil
	}
	refs := []conf.AiEvidenceRef{}
	if baseline != nil {
		refs = append(refs, *baseline)
	}
	return append(refs, *proof)
}
