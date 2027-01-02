//go:build ignore

package main

func init() {
	SetInfo("漏洞去重助手", "1.0.0")
	Subscribe("", "", "Dedupe")
	Capability("tcp.handle")
	Handle(func(msg Msg) bool {
		if msg.CommandA == "Dedupe" {
			res := Command("GetVulnList", `{"page":1,"pageSize":200}`)
			Log("Dedupe 查询完成")
			SendTCP("MainGui", "DedupeResult", msg.Command4, "", res)
			return true
		}
		return false
	})
}
