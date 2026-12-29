package aiAgent

import (
	"context"
	"encoding/json"
	"strings"

	conf "github.com/AiAgent/confType"
)

// ============================================================================
// network_access —— 范围申请工具（2026-12-19 新增，AI-ARTEX融合设计方案-第二轮 R4）
// ============================================================================
// 借鉴 ARTEX 的 network_access（docs/network-access.md）：目标越界时不再只是"静默拒绝"，而是
// 让模型显式申请——工具**不做 DNS、不发请求**，只返回三种状态：
//   in_scope          在范围内（控制器按任务的**当前**目标实时判定；任务目标被扩充后立即生效，
//                     并把该 host 加进本会话的白名单，后续请求直接放行）；
//   approval_pending  不在范围内：控制器登记一条待批准申请并投递到会话事件流，等管理员把
//                     该 host 加入任务目标后再次调用即可；期间应先做不依赖它的工作，不要轮询；
//   denied            云元数据 / 链路本地地址，永不放行。
// 批准方式沿用现有流程（管理员在任务里加目标），本期不新增 GUI 审批面板；申请记录落在
// 控制器 CtlConfig/ai/scope_requests.json。
// ============================================================================

type networkAccessReply struct {
	Status  string `json:"Status"` // in_scope / approval_pending / denied
	Host    string `json:"Host"`
	Message string `json:"Message,omitempty"`
}

func networkAccessTool() *Tool {
	return &Tool{
		Name: "network_access",
		Description: "申请访问一个不在任务白名单内的主机。不做 DNS、不发请求，只返回状态：" +
			"in_scope（已批准或本就在范围内，可以访问）/ approval_pending（已登记申请，等管理员把该主机加入任务目标；" +
			"期间先做不依赖它的工作，不要反复查询）/ denied（云元数据等永不放行的地址）。\n" +
			"【何时用】请求被「不在授权范围内」拒绝、且这个主机确实是验证所必需时（比如漏洞要跳到另一个内网主机才能证实）。" +
			"【不要用】不要拿它试探白名单外有多少主机可达；被拒绝后换协议、换 IP 写法重试没有意义。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"host":   map[string]any{"type": "string", "description": "要访问的主机名或 IP（不带协议与路径）"},
				"reason": map[string]any{"type": "string", "description": "为什么需要它：要验证什么、与哪个发现相关（一句话）"},
			},
			"required": []string{"host", "reason"},
		},
		Perm:    PermSafe,
		Execute: executeNetworkAccess,
	}
}

// executeNetworkAccess network_access 工具入口
func executeNetworkAccess(_ context.Context, args map[string]any, s *Session) ToolResult {
	if s == nil {
		return ToolResult{Success: false, Output: "会话不可用"}
	}
	host := strings.ToLower(strings.TrimSpace(argsGetString(args, "host")))
	host = strings.Trim(host, "[]")
	reason := strings.TrimSpace(argsGetString(args, "reason"))
	if host == "" || reason == "" {
		return ToolResult{Success: false, Output: "错误: host 与 reason 都必填（reason 用一句话说明为什么需要访问它）"}
	}
	if reasonErr := deniedHostReason(host, s.Task.TargetScope); reasonErr != "" {
		return ToolResult{Success: true, Output: networkAccessText(networkAccessReply{Status: "denied", Host: host, Message: reasonErr})}
	}
	// 控制器判定：任务目标可能在会话开始后被扩充，以控制器为准
	reply := networkAccessReply{Status: "approval_pending", Host: host}
	if data, err := oobSendRequest(conf.AiCmdNetworkAccess, map[string]string{
		"SessionId": s.Task.SessionId, "TaskIde": s.Task.TaskIde, "Host": host, "Reason": truncateRunes(reason, 300),
	}); err == nil {
		var r networkAccessReply
		if json.Unmarshal(data, &r) == nil && r.Status != "" {
			reply = r
		}
	} else {
		reply.Message = "控制器应答失败：" + err.Error()
	}
	if reply.Status == "in_scope" {
		s.mu.Lock()
		if !scopeContains(s.Task.TargetScope, host) {
			s.Task.TargetScope = append(s.Task.TargetScope, host)
		}
		s.mu.Unlock()
	}
	return ToolResult{Success: true, Output: networkAccessText(reply)}
}

// scopeContains 白名单是否已包含 host（逐字或父域后缀）
func scopeContains(scope []string, host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	for _, item := range scope {
		item = strings.ToLower(strings.TrimSpace(item))
		if item != "" && (host == item || strings.HasSuffix(host, "."+item)) {
			return true
		}
	}
	return false
}

func networkAccessText(r networkAccessReply) string {
	switch r.Status {
	case "in_scope":
		return "in_scope：" + r.Host + " 在授权范围内，可以访问。"
	case "denied":
		return "denied：" + firstNonEmpty(r.Message, "该地址永不放行")
	default:
		return "approval_pending：已登记对 " + r.Host + " 的访问申请，等待管理员把它加入任务目标。" +
			"【下一步】先继续不依赖它的工作；完成其它验证后再调用一次本工具查看是否已批准——不要轮询，" +
			"也不要尝试用别的写法访问它。任务结束前仍未批准的，在结论里记为 blocked（受阻未能验证）并写明原因。" +
			firstNonEmpty(prefixIf(r.Message != "", "（", r.Message, "）"))
	}
}

func prefixIf(cond bool, pre, s, post string) string {
	if !cond {
		return ""
	}
	return pre + s + post
}
