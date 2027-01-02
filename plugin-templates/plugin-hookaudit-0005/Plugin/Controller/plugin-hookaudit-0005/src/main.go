//go:build ignore

package main

func init() {
	SetInfo("Hook 流量审计", "1.0.0")
	Subscribe("", "", "HookAudit")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "HookAudit" {
			res := Command("GetHookRulesList", `{}`)
			SendTCP("MainGui", "HookAuditResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
